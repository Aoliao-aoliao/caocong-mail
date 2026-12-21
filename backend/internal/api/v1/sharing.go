package v1

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	maxShareRequestBytes = 64 * 1024
	maxShareScopeItems   = 100
	maxSharesPerMailbox  = 100
)

var allowedShareSystemFolders = map[string]struct{}{
	"inbox": {}, "sent": {}, "flagged": {}, "archived": {},
	"snoozed": {}, "drafts": {}, "trash": {}, "spam": {},
}

type sharingStore interface {
	Begin(context.Context) (pgx.Tx, error)
	Exec(context.Context, string, ...interface{}) (pgconn.CommandTag, error)
	Query(context.Context, string, ...interface{}) (pgx.Rows, error)
	QueryRow(context.Context, string, ...interface{}) pgx.Row
}

type SharingHandler struct{ db sharingStore }

func NewSharingHandler(db *pgxpool.Pool) *SharingHandler { return &SharingHandler{db: db} }

type shareAllowedFolders struct {
	System []string `json:"system"`
	Custom []string `json:"custom"`
}

type shareScopeInput struct {
	AllowedFolders *shareAllowedFolders `json:"allowedFolders"`
	AllowedTags    []string             `json:"allowedTags"`
}

type createShareRequest struct {
	MailboxID      string               `json:"mailboxId"`
	GranteeID      string               `json:"granteeId"`
	AllowedFolders *shareAllowedFolders `json:"allowedFolders"`
	AllowedTags    []string             `json:"allowedTags"`
}

type updateShareScopeRequest struct {
	AllowedFolders *shareAllowedFolders `json:"allowedFolders"`
	AllowedTags    []string             `json:"allowedTags"`
}

type revokeAllSharesRequest struct {
	MailboxID string `json:"mailboxId"`
}

// decodeStrictShareRequest keeps label_filter predictable for every reader
// that enforces selective access.
func decodeStrictShareRequest(body []byte, dst interface{}) error {
	if len(body) == 0 || len(body) > maxShareRequestBytes {
		return errors.New("invalid request")
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return errors.New("invalid request")
	}
	var extra interface{}
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("invalid request")
	}
	return nil
}

func normalizeShareScope(input shareScopeInput) (shareScopeInput, error) {
	normalized := shareScopeInput{AllowedFolders: &shareAllowedFolders{}}
	if input.AllowedFolders != nil {
		if len(input.AllowedFolders.System) > len(allowedShareSystemFolders) {
			return shareScopeInput{}, errors.New("系统文件夹范围无效")
		}
		seen := make(map[string]struct{}, len(input.AllowedFolders.System))
		for _, raw := range input.AllowedFolders.System {
			name := strings.ToLower(strings.TrimSpace(raw))
			if _, ok := allowedShareSystemFolders[name]; !ok {
				return shareScopeInput{}, fmt.Errorf("不支持的系统文件夹：%s", raw)
			}
			if _, duplicate := seen[name]; duplicate {
				return shareScopeInput{}, errors.New("文件夹范围不能重复")
			}
			seen[name] = struct{}{}
			normalized.AllowedFolders.System = append(normalized.AllowedFolders.System, name)
		}

		custom, err := normalizeShareUUIDs(input.AllowedFolders.Custom, "自定义文件夹")
		if err != nil {
			return shareScopeInput{}, err
		}
		normalized.AllowedFolders.Custom = custom
	}

	tags, err := normalizeShareUUIDs(input.AllowedTags, "标签")
	if err != nil {
		return shareScopeInput{}, err
	}
	normalized.AllowedTags = tags
	if len(normalized.AllowedFolders.System)+len(normalized.AllowedFolders.Custom)+len(normalized.AllowedTags) > maxShareScopeItems {
		return shareScopeInput{}, fmt.Errorf("共享范围最多包含 %d 项", maxShareScopeItems)
	}
	return normalized, nil
}

func normalizeShareUUIDs(values []string, label string) ([]string, error) {
	if len(values) > maxShareScopeItems {
		return nil, fmt.Errorf("%s数量过多", label)
	}
	out := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, raw := range values {
		parsed, err := uuid.Parse(strings.TrimSpace(raw))
		if err != nil {
			return nil, fmt.Errorf("%s ID 无效", label)
		}
		id := parsed.String()
		if _, duplicate := seen[id]; duplicate {
			return nil, fmt.Errorf("%s不能重复", label)
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out, nil
}

func encodeShareScope(scope shareScopeInput) (*string, error) {
	foldersEmpty := scope.AllowedFolders == nil || (len(scope.AllowedFolders.System) == 0 && len(scope.AllowedFolders.Custom) == 0)
	if foldersEmpty && len(scope.AllowedTags) == 0 {
		return nil, nil
	}
	body, err := json.Marshal(scope)
	if err != nil {
		return nil, err
	}
	encoded := string(body)
	return &encoded, nil
}

type shareScopeQueryRower interface {
	QueryRow(context.Context, string, ...interface{}) pgx.Row
}

func validateShareScopeReferences(ctx context.Context, db shareScopeQueryRower, mailboxID, ownerID string, scope shareScopeInput) error {
	if scope.AllowedFolders != nil && len(scope.AllowedFolders.Custom) > 0 {
		var count int
		if err := db.QueryRow(ctx, `
			SELECT COUNT(*) FROM folders
			WHERE mailbox_id=$1 AND id::text=ANY($2::text[])
			  AND upper(name) NOT IN ('INBOX','SENT','DRAFTS','JUNK','TRASH','ARCHIVE')
		`, mailboxID, scope.AllowedFolders.Custom).Scan(&count); err != nil {
			return fiber.NewError(500, "无法验证共享文件夹")
		}
		if count != len(scope.AllowedFolders.Custom) {
			return fiber.NewError(400, "自定义文件夹不属于该邮箱")
		}
	}
	if len(scope.AllowedTags) > 0 {
		var count int
		if err := db.QueryRow(ctx, `SELECT COUNT(*) FROM labels WHERE user_id=$1 AND id::text=ANY($2::text[])`, ownerID, scope.AllowedTags).Scan(&count); err != nil {
			return fiber.NewError(500, "无法验证共享标签")
		}
		if count != len(scope.AllowedTags) {
			return fiber.NewError(400, "标签不属于邮箱所有者")
		}
	}
	return nil
}

func decodeStoredShareScope(raw *string) (interface{}, interface{}, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, nil, nil
	}
	var input shareScopeInput
	decoder := json.NewDecoder(strings.NewReader(*raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		return nil, nil, err
	}
	var extra interface{}
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, nil, errors.New("invalid stored share scope")
	}
	normalized, err := normalizeShareScope(input)
	if err != nil {
		return nil, nil, err
	}
	if normalized.AllowedFolders == nil || (len(normalized.AllowedFolders.System) == 0 && len(normalized.AllowedFolders.Custom) == 0 && len(normalized.AllowedTags) == 0) {
		return nil, nil, nil
	}
	return normalized.AllowedFolders, normalized.AllowedTags, nil
}

func (h *SharingHandler) ListGranted(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	rows, err := h.db.Query(c.Context(), `
		SELECT ms.id::text, ms.mailbox_id::text, mb.address, u.username,
		       ms.permission, ms.label_filter, ms.created_at
		FROM mailbox_shares ms
		JOIN mailboxes mb ON mb.id = ms.mailbox_id
		JOIN users u ON u.id = ms.shared_with_user_id
		WHERE mb.user_id = $1 AND ms.permission='read'
		ORDER BY ms.created_at DESC
	`, userID)
	if err != nil {
		return fiber.NewError(500, "无法加载已授权共享")
	}
	defer rows.Close()

	result := []fiber.Map{}
	for rows.Next() {
		var id, mailboxID, mailboxAddress, granteeName, permission string
		var labelFilter *string
		var createdAt time.Time
		if err := rows.Scan(&id, &mailboxID, &mailboxAddress, &granteeName, &permission, &labelFilter, &createdAt); err != nil {
			return fiber.NewError(500, "无法读取共享记录")
		}
		allowedFolders, allowedTags, err := decodeStoredShareScope(labelFilter)
		if err != nil {
			return fiber.NewError(500, "共享范围数据无效")
		}
		result = append(result, fiber.Map{
			"id": id, "mailboxId": mailboxID, "mailboxAddress": mailboxAddress,
			"granteeName": granteeName, "permission": permission, "status": "approved",
			"createdAt": createdAt, "expiresAt": nil,
			"allowedFolders": allowedFolders, "allowedTags": allowedTags,
		})
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "无法加载已授权共享")
	}
	return c.JSON(result)
}

func (h *SharingHandler) ListReceived(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	rows, err := h.db.Query(c.Context(), `
		SELECT ms.id::text, ms.mailbox_id::text, mb.address, u.username,
		       ms.permission, ms.label_filter, ms.created_at
		FROM mailbox_shares ms
		JOIN mailboxes mb ON mb.id = ms.mailbox_id
		JOIN users u ON u.id = mb.user_id
		WHERE ms.shared_with_user_id = $1 AND ms.permission='read'
		ORDER BY ms.created_at DESC
	`, userID)
	if err != nil {
		return fiber.NewError(500, "无法加载收到的共享")
	}
	defer rows.Close()

	result := []fiber.Map{}
	for rows.Next() {
		var id, mailboxID, mailboxAddress, ownerName, permission string
		var labelFilter *string
		var createdAt time.Time
		if err := rows.Scan(&id, &mailboxID, &mailboxAddress, &ownerName, &permission, &labelFilter, &createdAt); err != nil {
			return fiber.NewError(500, "无法读取共享记录")
		}
		allowedFolders, allowedTags, err := decodeStoredShareScope(labelFilter)
		if err != nil {
			return fiber.NewError(500, "共享范围数据无效")
		}
		result = append(result, fiber.Map{
			"id": id, "mailboxId": mailboxID, "mailboxAddress": mailboxAddress,
			"ownerName": ownerName, "permission": permission, "status": "approved",
			"createdAt": createdAt, "expiresAt": nil,
			"allowedFolders": allowedFolders, "allowedTags": allowedTags,
		})
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "无法加载收到的共享")
	}
	return c.JSON(result)
}

// Shares use direct approval, so this count is intentionally always zero.
func (h *SharingHandler) PendingCount(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"count": 0})
}

func (h *SharingHandler) CreateInvitation(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var req createShareRequest
	if err := decodeStrictShareRequest(c.Body(), &req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	mailboxUUID, err := uuid.Parse(strings.TrimSpace(req.MailboxID))
	if err != nil {
		return fiber.NewError(400, "邮箱 ID 无效")
	}
	granteeUUID, err := uuid.Parse(strings.TrimSpace(req.GranteeID))
	if err != nil {
		return fiber.NewError(400, "共享用户 ID 无效")
	}
	ownerUUID, err := uuid.Parse(userID)
	if err != nil {
		return fiber.NewError(401, "invalid session")
	}
	req.MailboxID, req.GranteeID = mailboxUUID.String(), granteeUUID.String()
	userID = ownerUUID.String()
	if req.GranteeID == userID {
		return fiber.NewError(400, "请选择其他有效用户")
	}
	scope, err := normalizeShareScope(shareScopeInput{AllowedFolders: req.AllowedFolders, AllowedTags: req.AllowedTags})
	if err != nil {
		return fiber.NewError(400, err.Error())
	}
	labelFilter, err := encodeShareScope(scope)
	if err != nil {
		return fiber.NewError(500, "无法保存共享范围")
	}

	tx, err := h.db.Begin(c.Context())
	if err != nil {
		return fiber.NewError(500, "无法创建共享")
	}
	defer tx.Rollback(c.Context())
	var mailboxOwnerID string
	if err := tx.QueryRow(c.Context(), `SELECT user_id::text FROM mailboxes WHERE id=$1 FOR UPDATE`, req.MailboxID).Scan(&mailboxOwnerID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(404, "邮箱不存在")
		}
		return fiber.NewError(500, "无法验证邮箱")
	}
	if mailboxOwnerID != userID {
		return fiber.NewError(403, "forbidden")
	}
	var granteeActive bool
	if err := tx.QueryRow(c.Context(), `SELECT is_active FROM users WHERE id=$1 FOR SHARE`, req.GranteeID).Scan(&granteeActive); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(400, "共享用户不存在或已停用")
		}
		return fiber.NewError(500, "无法验证共享用户")
	}
	if !granteeActive {
		return fiber.NewError(400, "共享用户不存在或已停用")
	}
	if err := validateShareScopeReferences(c.Context(), tx, req.MailboxID, userID, scope); err != nil {
		return err
	}
	var existing bool
	var shareCount int
	if err := tx.QueryRow(c.Context(), `
		SELECT EXISTS(SELECT 1 FROM mailbox_shares WHERE mailbox_id=$1 AND shared_with_user_id=$2),
		       COUNT(*) FROM mailbox_shares WHERE mailbox_id=$1
	`, req.MailboxID, req.GranteeID).Scan(&existing, &shareCount); err != nil {
		return fiber.NewError(500, "无法检查共享数量")
	}
	if !existing && shareCount >= maxSharesPerMailbox {
		return fiber.NewError(409, fmt.Sprintf("每个邮箱最多共享给 %d 位用户", maxSharesPerMailbox))
	}
	var shareID string
	if err := tx.QueryRow(c.Context(), `
		INSERT INTO mailbox_shares (mailbox_id, shared_with_user_id, permission, label_filter)
		VALUES ($1, $2, 'read', $3)
		ON CONFLICT (mailbox_id, shared_with_user_id)
		DO UPDATE SET permission='read', label_filter=EXCLUDED.label_filter
		RETURNING id::text
	`, req.MailboxID, req.GranteeID, labelFilter).Scan(&shareID); err != nil {
		return fiber.NewError(500, "无法创建共享")
	}
	if err := tx.Commit(c.Context()); err != nil {
		return fiber.NewError(500, "无法创建共享")
	}
	return c.Status(201).JSON(fiber.Map{"id": shareID, "status": "approved", "permission": "read"})
}

func (h *SharingHandler) RevokeAll(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var req revokeAllSharesRequest
	if err := decodeStrictShareRequest(c.Body(), &req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	parsedID, err := uuid.Parse(strings.TrimSpace(req.MailboxID))
	if err != nil {
		return fiber.NewError(400, "邮箱 ID 无效")
	}
	req.MailboxID = parsedID.String()
	tx, err := h.db.Begin(c.Context())
	if err != nil {
		return fiber.NewError(500, "无法撤销邮箱共享")
	}
	defer tx.Rollback(c.Context())
	var ownerID string
	if err := tx.QueryRow(c.Context(), `SELECT user_id::text FROM mailboxes WHERE id=$1 FOR UPDATE`, req.MailboxID).Scan(&ownerID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(404, "邮箱不存在")
		}
		return fiber.NewError(500, "无法验证邮箱")
	}
	if ownerID != userID {
		return fiber.NewError(404, "邮箱不存在")
	}
	cmd, err := tx.Exec(c.Context(), `DELETE FROM mailbox_shares WHERE mailbox_id=$1`, req.MailboxID)
	if err != nil {
		return fiber.NewError(500, "无法撤销邮箱共享")
	}
	if err := tx.Commit(c.Context()); err != nil {
		return fiber.NewError(500, "无法撤销邮箱共享")
	}
	return c.JSON(fiber.Map{"message": "all_revoked", "revokedCount": cmd.RowsAffected()})
}

func (h *SharingHandler) Revoke(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id, err := canonicalShareID(c.Params("id"))
	if err != nil {
		return err
	}
	cmd, execErr := h.db.Exec(c.Context(), `
		DELETE FROM mailbox_shares WHERE id=$1
		AND mailbox_id IN (SELECT id FROM mailboxes WHERE user_id=$2)
	`, id, userID)
	if execErr != nil {
		return fiber.NewError(500, "无法撤销共享")
	}
	if cmd.RowsAffected() == 0 {
		return fiber.NewError(404, "共享记录不存在")
	}
	return c.JSON(fiber.Map{"message": "revoked"})
}

// Direct shares are already approved. Validate the recipient before confirming.
func (h *SharingHandler) Accept(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id, err := canonicalShareID(c.Params("id"))
	if err != nil {
		return err
	}
	var exists bool
	if err := h.db.QueryRow(c.Context(), `SELECT EXISTS(
		SELECT 1 FROM mailbox_shares WHERE id=$1 AND shared_with_user_id=$2 AND permission='read'
	)`, id, userID).Scan(&exists); err != nil {
		return fiber.NewError(500, "无法验证共享记录")
	}
	if !exists {
		return fiber.NewError(404, "共享记录不存在")
	}
	return c.JSON(fiber.Map{"id": id, "status": "approved", "permission": "read", "directApproval": true})
}

func (h *SharingHandler) Reject(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id, err := canonicalShareID(c.Params("id"))
	if err != nil {
		return err
	}
	cmd, execErr := h.db.Exec(c.Context(), `DELETE FROM mailbox_shares WHERE id=$1 AND shared_with_user_id=$2 AND permission='read'`, id, userID)
	if execErr != nil {
		return fiber.NewError(500, "无法移除共享")
	}
	if cmd.RowsAffected() == 0 {
		return fiber.NewError(404, "共享记录不存在")
	}
	return c.JSON(fiber.Map{"message": "rejected"})
}

func (h *SharingHandler) UpdateScope(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id, err := canonicalShareID(c.Params("id"))
	if err != nil {
		return err
	}
	var req updateShareScopeRequest
	if err := decodeStrictShareRequest(c.Body(), &req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	scope, err := normalizeShareScope(shareScopeInput{AllowedFolders: req.AllowedFolders, AllowedTags: req.AllowedTags})
	if err != nil {
		return fiber.NewError(400, err.Error())
	}
	labelFilter, err := encodeShareScope(scope)
	if err != nil {
		return fiber.NewError(500, "无法保存共享范围")
	}
	tx, err := h.db.Begin(c.Context())
	if err != nil {
		return fiber.NewError(500, "无法更新共享范围")
	}
	defer tx.Rollback(c.Context())
	var mailboxID, ownerID string
	if err := tx.QueryRow(c.Context(), `
		SELECT ms.mailbox_id::text, mb.user_id::text
		FROM mailbox_shares ms JOIN mailboxes mb ON mb.id=ms.mailbox_id
		WHERE ms.id=$1 AND mb.user_id=$2 AND ms.permission='read'
		FOR UPDATE OF ms, mb
	`, id, userID).Scan(&mailboxID, &ownerID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(404, "共享记录不存在")
		}
		return fiber.NewError(500, "无法读取共享记录")
	}
	if err := validateShareScopeReferences(c.Context(), tx, mailboxID, ownerID, scope); err != nil {
		return err
	}
	cmd, err := tx.Exec(c.Context(), `UPDATE mailbox_shares SET permission='read', label_filter=$1 WHERE id=$2`, labelFilter, id)
	if err != nil {
		return fiber.NewError(500, "无法更新共享范围")
	}
	if cmd.RowsAffected() == 0 {
		return fiber.NewError(404, "共享记录不存在")
	}
	if err := tx.Commit(c.Context()); err != nil {
		return fiber.NewError(500, "无法更新共享范围")
	}
	return c.JSON(fiber.Map{"message": "updated"})
}

func (h *SharingHandler) GetActivity(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id, err := canonicalShareID(c.Params("id"))
	if err != nil {
		return err
	}
	var uniqueMails, totalReads int64
	var lastActive *time.Time
	err = h.db.QueryRow(c.Context(), `
		SELECT COUNT(DISTINCT e.mail_id), COUNT(e.id), MAX(e.created_at)
		FROM mailbox_shares s
		JOIN mailboxes mb ON mb.id=s.mailbox_id
		LEFT JOIN mailbox_share_reads e ON e.share_id=s.id
		WHERE s.id=$1 AND mb.user_id=$2 AND s.permission='read'
		GROUP BY s.id
	`, id, userID).Scan(&uniqueMails, &totalReads, &lastActive)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(404, "共享记录不存在")
		}
		return fiber.NewError(500, "无法加载共享活动")
	}
	return c.JSON(fiber.Map{"summary": fiber.Map{
		"uniqueMails": uniqueMails, "totalReads": totalReads, "lastActive": lastActive,
	}})
}

func canonicalShareID(raw string) (string, error) {
	parsed, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", fiber.NewError(400, "共享记录 ID 无效")
	}
	return parsed.String(), nil
}
