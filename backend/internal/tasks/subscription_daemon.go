package tasks

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/notify"
	"github.com/nodemail/backend/internal/orgbilling"
	"github.com/nodemail/backend/internal/payment"
	"github.com/rs/zerolog/log"
)

const (
	reconcileInterval = 2 * time.Minute
	lifecycleInterval = 1 * time.Hour
	// NodeLoc orders auto-expire after 30 minutes; give a little slack.
	orderStaleAfter = 35 * time.Minute
	// CNY cashiers (especially on-chain USDT) stay open much longer.
	fiatOrderStaleAfter = 3 * time.Hour
)

// StartBillingDaemon runs two loops: a frequent payment reconciliation poll
// (because the NodeLoc callback is an unreliable browser redirect) and an
// hourly subscription lifecycle pass (active → grace → suspended → cleanup).
func StartBillingDaemon(db *pgxpool.Pool) {
	log.Info().Msg("[企业计费] 守护进程启动：对账每 2 分钟、生命周期每 1 小时")
	go func() {
		time.Sleep(45 * time.Second)
		reconcilePendingOrders(db)
		reconcilePendingTopups(db)
		runLifecycle(db)
		recon := time.NewTicker(reconcileInterval)
		life := time.NewTicker(lifecycleInterval)
		defer recon.Stop()
		defer life.Stop()
		for {
			select {
			case <-recon.C:
				reconcilePendingOrders(db)
				reconcilePendingTopups(db)
			case <-life.C:
				runLifecycle(db)
			}
		}
	}()
}

// reconcilePendingOrders polls the gateways for the status of pending orders and
// fulfills/expires them, covering callbacks that never arrived.
func reconcilePendingOrders(db *pgxpool.Pool) {
	ctx := context.Background()
	cfg := payment.LoadConfig(ctx, db)
	fiat := payment.LoadFiatConfig(ctx, db)

	rows, err := db.Query(ctx, `
		SELECT order_id, COALESCE(transaction_id,''), created_at, currency, provider
		FROM orders
		WHERE status='pending' AND created_at > NOW() - interval '24 hours'
	`)
	if err != nil {
		return
	}
	type pend struct {
		orderID  string
		txnID    string
		created  time.Time
		currency string
		provider string
	}
	var list []pend
	for rows.Next() {
		var p pend
		if err := rows.Scan(&p.orderID, &p.txnID, &p.created, &p.currency, &p.provider); err == nil {
			list = append(list, p)
		}
	}
	rows.Close()

	for _, p := range list {
		if p.currency == "cny" {
			reconcileFiatOrder(ctx, db, fiat, p.orderID, p.provider, p.created)
			continue
		}
		stale := time.Since(p.created) > orderStaleAfter
		if !cfg.Configured() || p.txnID == "" {
			if stale {
				markOrder(ctx, db, p.orderID, "expired")
			}
			continue
		}
		res, err := cfg.Query(ctx, p.txnID)
		if err != nil {
			if stale {
				markOrder(ctx, db, p.orderID, "expired")
			}
			continue
		}
		switch res.Status {
		case "completed":
			if err := orgbilling.FulfillPaidOrder(ctx, db, p.orderID, p.txnID); err != nil {
				log.Error().Err(err).Str("order", p.orderID).Msg("[企业计费] 对账履约失败")
			} else {
				log.Info().Str("order", p.orderID).Msg("[企业计费] 对账补单成功")
			}
		case "failed", "cancelled", "refunded":
			markOrder(ctx, db, p.orderID, "failed")
		default: // pending / processing
			if res.Expired || stale {
				markOrder(ctx, db, p.orderID, "expired")
			}
		}
	}
}

// reconcileFiatOrder settles a pending CNY order. 易支付 exposes an order-query
// API, so it can be polled; BEpusdt only pushes callbacks, so those orders are
// left to the callback and simply expire once the cashier window has passed.
func reconcileFiatOrder(ctx context.Context, db *pgxpool.Pool, fiat payment.FiatConfig, orderID, provider string, created time.Time) {
	stale := time.Since(created) > fiatOrderStaleAfter
	if provider == payment.ProviderEpay && fiat.EpayConfigured() {
		paid, tradeNo, err := fiat.EpayOrderPaid(ctx, orderID)
		if err == nil && paid {
			if err := orgbilling.FulfillPaidOrder(ctx, db, orderID, tradeNo); err != nil {
				log.Error().Err(err).Str("order", orderID).Msg("[企业计费] 易支付对账履约失败")
			} else {
				log.Info().Str("order", orderID).Msg("[企业计费] 易支付对账补单成功")
			}
			return
		}
	}
	if stale {
		markOrder(ctx, db, orderID, "expired")
	}
}

func markOrder(ctx context.Context, db *pgxpool.Pool, orderID, status string) {
	db.Exec(ctx, `UPDATE orders SET status=$1 WHERE order_id=$2 AND status='pending'`, status, orderID)
}

// reconcilePendingTopups does the same polling/补单 for wallet energy top-ups.
func reconcilePendingTopups(db *pgxpool.Pool) {
	ctx := context.Background()
	cfg := payment.LoadConfig(ctx, db)
	rows, err := db.Query(ctx, `
		SELECT order_id, COALESCE(transaction_id,''), created_at
		FROM wallet_topups
		WHERE status='pending' AND created_at > NOW() - interval '2 hours'
	`)
	if err != nil {
		return
	}
	type pend struct {
		orderID string
		txnID   string
		created time.Time
	}
	var list []pend
	for rows.Next() {
		var p pend
		if err := rows.Scan(&p.orderID, &p.txnID, &p.created); err == nil {
			list = append(list, p)
		}
	}
	rows.Close()

	for _, p := range list {
		stale := time.Since(p.created) > orderStaleAfter
		if !cfg.Configured() || p.txnID == "" {
			if stale {
				markTopup(ctx, db, p.orderID, "expired")
			}
			continue
		}
		res, err := cfg.Query(ctx, p.txnID)
		if err != nil {
			if stale {
				markTopup(ctx, db, p.orderID, "expired")
			}
			continue
		}
		switch res.Status {
		case "completed":
			if _, err := orgbilling.FulfillWalletTopup(ctx, db, p.orderID, p.txnID); err != nil {
				log.Error().Err(err).Str("order", p.orderID).Msg("[企业计费] 充值对账履约失败")
			} else {
				log.Info().Str("order", p.orderID).Msg("[企业计费] 充值对账补单成功")
			}
		case "failed", "cancelled", "refunded":
			markTopup(ctx, db, p.orderID, "failed")
		default:
			if res.Expired || stale {
				markTopup(ctx, db, p.orderID, "expired")
			}
		}
	}
}

func markTopup(ctx context.Context, db *pgxpool.Pool, orderID, status string) {
	db.Exec(ctx, `UPDATE wallet_topups SET status=$1 WHERE order_id=$2 AND status='pending'`, status, orderID)
}

// runLifecycle transitions subscriptions and organizations through
// active → grace → suspended based on expiry, and deletes organizations that
// have stayed suspended past the retention window.
func runLifecycle(db *pgxpool.Pool) {
	ctx := context.Background()
	graceDays := readIntSetting(ctx, db, "org_grace_days", 7)
	retentionDays := readIntSetting(ctx, db, "org_retention_days", 30)

	// 1) Recompute subscription status from expiry (skip cancelled).
	db.Exec(ctx, `
		WITH calc AS (
			SELECT id,
				CASE
					WHEN expires_at > NOW() THEN 'active'
					WHEN expires_at > NOW() - ($1 || ' days')::interval THEN 'grace'
					ELSE 'expired'
				END AS ns
			FROM subscriptions WHERE status <> 'cancelled'
		)
		UPDATE subscriptions s SET status = c.ns
		FROM calc c WHERE c.id = s.id AND s.status <> c.ns
	`, fmt.Sprintf("%d", graceDays))

	// 2) Sync each org's status from its latest subscription; only touch rows
	//    that actually change so updated_at marks the transition time.
	db.Exec(ctx, `
		WITH latest AS (
			SELECT DISTINCT ON (org_id) org_id, expires_at
			FROM subscriptions WHERE org_id IS NOT NULL ORDER BY org_id, expires_at DESC
		),
		calc AS (
			SELECT org_id,
				CASE
					WHEN expires_at > NOW() THEN 'active'
					WHEN expires_at > NOW() - ($1 || ' days')::interval THEN 'grace'
					ELSE 'suspended'
				END AS ns
			FROM latest
		)
		UPDATE organizations o SET status = c.ns, updated_at = NOW()
		FROM calc c WHERE c.org_id = o.id AND o.status <> c.ns
	`, fmt.Sprintf("%d", graceDays))

	// 3) Expiry reminders. Runs before the retention sweep so a subscription
	//    still exists when we notify about it.
	notifyExpiring(ctx, db)

	// 4) Retention cleanup: organizations suspended longer than the retention
	//    window are deleted (cascades domains, mailboxes, mail). Logged.
	rows, err := db.Query(ctx, `
		SELECT id::text, name FROM organizations
		WHERE status='suspended' AND updated_at < NOW() - ($1 || ' days')::interval
	`, fmt.Sprintf("%d", retentionDays))
	if err != nil {
		return
	}
	var doomed [][2]string
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err == nil {
			doomed = append(doomed, [2]string{id, name})
		}
	}
	rows.Close()
	for _, d := range doomed {
		if _, err := db.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, d[0]); err != nil {
			log.Error().Err(err).Str("org", d[0]).Msg("[企业计费] 保留期清理删除失败")
			continue
		}
		log.Warn().Str("org_id", d[0]).Str("name", d[1]).Int("retention_days", retentionDays).
			Msg("[企业计费] 组织超过保留期，已清理全部数据")
	}
}

// notifyExpiring pushes "expiring soon" and "expired" reminders once each per
// subscription period. The dedupe key carries the expiry date, so renewing to a
// new date makes the next period's reminders eligible again while the hourly
// pass never repeats one it already sent.
func notifyExpiring(ctx context.Context, db *pgxpool.Pool) {
	rows, err := db.Query(ctx, `
		SELECT s.id::text, COALESCE(s.user_id::text, ''), COALESCE(s.org_id::text, ''),
		       COALESCE(p.name, '套餐'), s.expires_at,
		       (s.expires_at <= NOW()) AS has_expired
		FROM subscriptions s
		LEFT JOIN plans p ON p.id = s.plan_id
		WHERE s.status <> 'cancelled'
		  AND s.expires_at <= NOW() + INTERVAL '7 days'
		  AND s.expires_at > NOW() - INTERVAL '30 days'
	`)
	if err != nil {
		log.Error().Err(err).Msg("[通知] 查询到期订阅失败")
		return
	}
	defer rows.Close()

	type reminder struct {
		subID, userID, orgID, planName string
		expiresAt                      time.Time
		hasExpired                     bool
	}
	var due []reminder
	for rows.Next() {
		var r reminder
		if err := rows.Scan(&r.subID, &r.userID, &r.orgID, &r.planName, &r.expiresAt, &r.hasExpired); err == nil {
			due = append(due, r)
		}
	}

	for _, r := range due {
		day := r.expiresAt.Format("2006-01-02")
		var stage, title, body string
		if r.hasExpired {
			stage = "expired"
			title = r.planName + " 已到期"
			body = "你的「" + r.planName + "」已于 " + day + " 到期，续订后配额会立即恢复。"
		} else {
			stage = "expiring"
			title = r.planName + " 即将到期"
			body = "你的「" + r.planName + "」将于 " + day + " 到期，请及时续订以免影响使用。"
		}
		key := "sub_" + stage + ":" + r.subID + ":" + day

		if r.userID != "" {
			notify.Push(ctx, db, r.userID, notify.TypeSubscription, title, body, "/manage/plan", key)
			continue
		}
		if r.orgID != "" {
			notify.PushOrgManagers(ctx, db, r.orgID, notify.TypeSubscription, title, body, "/manage/organizations", key)
		}
	}
}

func readIntSetting(ctx context.Context, db *pgxpool.Pool, key string, def int) int {
	var raw string
	if err := db.QueryRow(ctx, `SELECT value FROM settings WHERE key=$1`, key).Scan(&raw); err != nil {
		return def
	}
	var n int
	if json.Unmarshal([]byte(raw), &n) == nil {
		return n
	}
	return def
}
