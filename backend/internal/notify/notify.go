// Package notify writes per-user notifications that surface in the app's
// notification bell. Announcements are not handled here: those are a single
// global row plus per-user read receipts (see the announcements table).
package notify

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"
)

// Notification types. Kept as constants so the frontend can switch on a stable
// value for icons.
const (
	TypeMailboxTransfer = "mailbox_transfer"
	TypeSubscription    = "subscription"
	TypeMailRule        = "mail_rule"
)

// Push stores one notification. A non-empty dedupeKey makes the write
// idempotent for that user, which is what lets the hourly billing pass re-run
// without spamming the same reminder; pass "" for events that should always
// produce a new entry.
//
// Delivery is best-effort: a failure here must never abort the business action
// that triggered it, so the error is logged and swallowed.
func Push(ctx context.Context, db *pgxpool.Pool, userID, typ, title, body, link, dedupeKey string) {
	if userID == "" || title == "" {
		return
	}
	var key interface{}
	if dedupeKey != "" {
		key = dedupeKey
	}
	_, err := db.Exec(ctx, `
		INSERT INTO notifications (user_id, type, title, body, link, dedupe_key)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT DO NOTHING
	`, userID, typ, title, body, link, key)
	if err != nil {
		log.Error().Err(err).Str("user", userID).Str("type", typ).Msg("[通知] 写入失败")
	}
}

// PushOrgManagers notifies every active owner/admin of an organization. Used for
// org-level events that have no single obvious recipient, such as an expiring
// subscription.
func PushOrgManagers(ctx context.Context, db *pgxpool.Pool, orgID, typ, title, body, link, dedupeKey string) {
	if orgID == "" {
		return
	}
	rows, err := db.Query(ctx, `
		SELECT user_id::text FROM org_members
		WHERE org_id = $1 AND status = 'active' AND role IN ('owner', 'admin')
		  AND user_id IS NOT NULL
	`, orgID)
	if err != nil {
		log.Error().Err(err).Str("org", orgID).Msg("[通知] 查询组织管理员失败")
		return
	}
	defer rows.Close()

	var userIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			userIDs = append(userIDs, id)
		}
	}
	for _, id := range userIDs {
		Push(ctx, db, id, typ, title, body, link, dedupeKey)
	}
}
