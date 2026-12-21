package tasks

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/storage"
	"github.com/rs/zerolog/log"
)

// CleanupDaemon 会定时扫描并物理删除过期邮件及其附件占用的磁盘文件。
// 判定标准（满足任一即删除）：
//   1. 邮件在回收站 (is_deleted=true) 或垃圾邮件 (is_junk=true)，
//      且距接收时间已超过系统设置的 cleanup_days（默认 180 天）。
//   2. 邮件设置了定时销毁时间 (cleanup_at)，且该时间已到。
//
// 执行流程：
//   先收集关联附件对象路径 → 删除物理对象 → DELETE FROM mails（级联删除 attachments）
//
// 采用分批模式（每批 500 封），避免一次性加载大量数据撑爆内存。

const (
	defaultCleanupDays     = 180
	cleanupBatchSize       = 500
	cleanupInterval        = 12 * time.Hour
	attachmentCleanupBatch = 500
)

func StartCleanupDaemon(db *pgxpool.Pool) {
	log.Info().Msg("[清理引擎] 定时过期邮件销毁守护进程已启动，每 12 小时执行一次")
	go func() {
		// 启动后稍等 30 秒，给主服务器初始化留出时间，再立即执行一次
		time.Sleep(30 * time.Second)
		runCleanup(db)

		ticker := time.NewTicker(cleanupInterval)
		defer ticker.Stop()
		for range ticker.C {
			runCleanup(db)
		}
	}()
}

func runCleanup(db *pgxpool.Pool) {
	ctx := context.Background()
	startTime := time.Now()

	// 从 settings 读取管理员设定的容忍天数
	days := readCleanupDays(ctx, db)
	cutoff := time.Now().AddDate(0, 0, -days)

	log.Info().
		Int("retention_days", days).
		Str("cutoff_before", cutoff.Format("2006-01-02")).
		Msg("[清理引擎] 开始本轮扫描")

	totalMails := 0
	totalFiles := 0
	totalBytes := int64(0)
	cleanupQuotaReservations(ctx, db)
	cleanupExpiredQuarantine(ctx, db, cutoff)

	for {
		// 分批拉取需要删除的邮件 ID及大小
		type mailRow struct {
			id        string
			sizeBytes int64
		}
		rows, err := db.Query(ctx, `
			SELECT id, COALESCE(size_bytes, 0)
			FROM mails
			WHERE (
				(is_deleted = true OR is_junk = true)
				AND received_at < $1
				AND keep_forever = false
			) OR (
				cleanup_at IS NOT NULL
				AND cleanup_at <= NOW()
				AND keep_forever = false
			)
			LIMIT $2
		`, cutoff, cleanupBatchSize)

		if err != nil {
			log.Error().Err(err).Msg("[清理引擎] 查询过期邮件失败")
			break
		}

		var batch []mailRow
		for rows.Next() {
			var r mailRow
			if err := rows.Scan(&r.id, &r.sizeBytes); err != nil {
				rows.Close()
				log.Error().Err(err).Msg("[清理引擎] 读取过期邮件失败")
				return
			}
			batch = append(batch, r)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			log.Error().Err(err).Msg("[清理引擎] 遍历过期邮件失败")
			return
		}
		rows.Close()

		if len(batch) == 0 {
			break // 本轮扫描结束
		}

		// 构造参数化 ID 列表，避免拼接 SQL。
		ids := make([]string, len(batch))
		for i, r := range batch {
			ids[i] = r.id
		}

		// 先取出所有关联附件的磁盘路径，准备物理删除
		attRows, err := db.Query(ctx,
			`SELECT storage_path FROM attachments WHERE mail_id::text = ANY($1)`, ids)
		if err == nil {
			for attRows.Next() {
				var storagePath string
				if err := attRows.Scan(&storagePath); err != nil {
					log.Warn().Err(err).Msg("[清理引擎] 读取附件对象失败")
					continue
				}
				if storagePath == "" {
					continue
				}
				if removeErr := storage.DeleteAttachment(ctx, db, storagePath); removeErr == nil {
					totalFiles++
				} else {
					log.Warn().Str("path", storagePath).Err(removeErr).Msg("[清理引擎] 附件对象删除失败")
				}
			}
			if err := attRows.Err(); err != nil {
				log.Warn().Err(err).Msg("[清理引擎] 遍历附件对象失败")
			}
			attRows.Close()
		} else {
			log.Warn().Err(err).Msg("[清理引擎] 查询附件对象失败")
		}

		// 从数据库中物理删除这批邮件（attachments 通过 ON DELETE CASCADE 自动级联删除）
		result, err := db.Exec(ctx, `DELETE FROM mails WHERE id::text = ANY($1)`, ids)
		if err != nil {
			log.Error().Err(err).Msg("[清理引擎] 删除邮件记录失败")
			break
		}

		deleted := result.RowsAffected()
		totalMails += int(deleted)

		for _, r := range batch {
			totalBytes += r.sizeBytes
		}

		log.Info().
			Int("batch_deleted", int(deleted)).
			Int("total_so_far", totalMails).
			Msg("[清理引擎] 本批次完成")

		// 批次间短暂休眠，避免大量 DELETE 把数据库打挂
		time.Sleep(200 * time.Millisecond)
	}

	attachmentRetentionDays := storage.AttachmentRetentionDays(ctx, db)
	if attachmentRetentionDays > 0 {
		files, err := cleanupExpiredAttachments(ctx, db, attachmentRetentionDays)
		if err != nil {
			log.Warn().Err(err).Msg("[清理引擎] 过期附件清理失败")
		}
		totalFiles += files
	}

	elapsed := time.Since(startTime).Round(time.Millisecond)
	log.Info().
		Int("total_mails_deleted", totalMails).
		Int("total_files_removed", totalFiles).
		Str("disk_freed", formatBytes(totalBytes)).
		Str("elapsed", elapsed.String()).
		Msg("[清理引擎] 本轮扫描完成")
}

// cleanupExpiredQuarantine applies the same administrator-selected retention
// period to intercepted raw messages. Quarantine rows have no external storage
// objects, so deleting the row is the complete physical cleanup operation.
func cleanupExpiredQuarantine(ctx context.Context, db *pgxpool.Pool, cutoff time.Time) {
	affected, err := deleteExpiredQuarantineRows(ctx, db, cutoff)
	if err != nil {
		log.Warn().Err(err).Msg("[清理引擎] 过期拦截邮件清理失败")
		return
	}
	if affected > 0 {
		log.Info().Int64("rows", affected).Msg("[清理引擎] 过期拦截邮件清理完成")
	}
}

type quarantineCleanupExecer interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

func deleteExpiredQuarantineRows(ctx context.Context, db quarantineCleanupExecer, cutoff time.Time) (int64, error) {
	result, err := db.Exec(ctx, `
		DELETE FROM blocked_mails
		WHERE received_at < $1 AND status <> 'releasing'
	`, cutoff)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected(), nil
}

func cleanupExpiredAttachments(ctx context.Context, db *pgxpool.Pool, retentionDays int) (int, error) {
	cutoff := time.Now().AddDate(0, 0, -retentionDays)
	rows, err := db.Query(ctx, `
		SELECT id, storage_path
		FROM attachments
		WHERE created_at < $1
		  AND (
		      mail_id IS NULL
		      OR EXISTS (
		          SELECT 1 FROM mails
		          WHERE mails.id = attachments.mail_id
		            AND mails.received_at < $1
		            AND mails.keep_forever = false
		      )
		  )
		LIMIT $2
	`, cutoff, attachmentCleanupBatch)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	type attachmentRow struct {
		id          string
		storagePath string
	}
	attachments := []attachmentRow{}
	for rows.Next() {
		var item attachmentRow
		if err := rows.Scan(&item.id, &item.storagePath); err != nil {
			return 0, err
		}
		attachments = append(attachments, item)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(attachments) == 0 {
		return 0, rows.Err()
	}

	removed := 0
	for _, item := range attachments {
		if err := storage.DeleteAttachment(ctx, db, item.storagePath); err != nil {
			log.Warn().Str("attachment_id", item.id).Err(err).Msg("[清理引擎] 过期附件对象删除失败")
			continue
		}
		if _, err := db.Exec(ctx, `DELETE FROM attachments WHERE id=$1`, item.id); err != nil {
			log.Warn().Str("attachment_id", item.id).Err(err).Msg("[清理引擎] 过期附件记录删除失败")
			continue
		}
		removed++
	}
	if removed > 0 {
		log.Info().Int("attachment_retention_days", retentionDays).Int("attachments_removed", removed).Msg("[清理引擎] 过期附件清理完成")
	}
	return removed, rows.Err()
}

// cleanupQuotaReservations bounds tables used to bridge network I/O and a
// later database commit. Old pending send rows remain conservatively charged
// because the remote server may have accepted them before a process crash.
func cleanupQuotaReservations(ctx context.Context, db *pgxpool.Pool) {
	steps := []struct {
		name  string
		query string
	}{
		{"expired storage reservations", `DELETE FROM storage_quota_reservations WHERE expires_at <= NOW()`},
		{"stale channel reservations", `DELETE FROM send_channel_quota_reservations WHERE created_at < NOW() - INTERVAL '2 days'`},
		{"stale pending send reservations", `
			UPDATE user_send_quota_reservations
			SET delivered_recipients=reserved_recipients,
			    refunded_points=0,
			    status='finalized',
			    finalized_at=NOW()
			WHERE status='pending'
			  AND usage_day < (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date
			  AND created_at < NOW() - INTERVAL '24 hours'
		`},
		{"stale pending organization send reservations", `
			UPDATE organization_send_quota_reservations
			SET delivered_recipients=reserved_recipients,
			    status='finalized',
			    finalized_at=NOW()
			WHERE status='pending'
			  AND usage_day < (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date
			  AND created_at < NOW() - INTERVAL '24 hours'
		`},
		{"old finalized send reservations", `DELETE FROM user_send_quota_reservations WHERE status='finalized' AND finalized_at < NOW() - INTERVAL '90 days'`},
		{"old finalized organization send reservations", `DELETE FROM organization_send_quota_reservations WHERE status='finalized' AND finalized_at < NOW() - INTERVAL '90 days'`},
		{"old daily send usage", `DELETE FROM user_send_daily_usage WHERE usage_day < (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date - 90`},
		{"old organization daily send usage", `DELETE FROM organization_send_daily_usage WHERE usage_day < (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date - 90`},
	}
	for _, step := range steps {
		result, err := db.Exec(ctx, step.query)
		if err != nil {
			log.Warn().Err(err).Str("step", step.name).Msg("[清理引擎] 配额预留清理失败")
			continue
		}
		if affected := result.RowsAffected(); affected > 0 {
			log.Info().Str("step", step.name).Int64("rows", affected).Msg("[清理引擎] 配额预留清理完成")
		}
	}
}

// readCleanupDays 从 settings 表读取 cleanup_days，默认 180 天。
// 管理接口只接受至少 1 天；这里仍保留安全回退以兼容历史脏数据。
func readCleanupDays(ctx context.Context, db *pgxpool.Pool) int {
	var val string
	db.QueryRow(ctx, `SELECT value FROM settings WHERE key='cleanup_days'`).Scan(&val)
	val = strings.Trim(val, `"`) // settings.value 存的是 JSON 字符串
	if days, err := strconv.Atoi(val); err == nil && days > 0 {
		return days
	}
	return defaultCleanupDays
}

func formatBytes(b int64) string {
	if b < 1024 {
		return fmt.Sprintf("%d B", b)
	} else if b < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(b)/1024)
	} else if b < 1024*1024*1024 {
		return fmt.Sprintf("%.1f MB", float64(b)/1024/1024)
	}
	return fmt.Sprintf("%.2f GB", float64(b)/1024/1024/1024)
}
