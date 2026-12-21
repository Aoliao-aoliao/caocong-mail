package sendpolicy

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/energy"
	"github.com/nodemail/backend/internal/userquota"
)

const DisabledMessage = "当前发件邮箱所在域名已禁止发信"

var ErrUnauthorized = errors.New("mailbox not found or unauthorized")
var ErrSendDisabled = errors.New(DisabledMessage)

// ErrInsufficientEnergy is returned by ChargeSendEnergy when the user's wallet
// balance is too low to cover a send that goes past the free daily quota.
var ErrInsufficientEnergy = errors.New("insufficient sending energy")

// ErrQuotaExceeded is returned by ChargeSendEnergy when the daily send quota is
// used up and there is no energy pricing configured to pay past it (or the
// mailbox is exempt from energy charging altogether, e.g. admins and
// energy-free domains). Enterprise mailboxes use their organization's separate
// plan cap and return the same sentinel at its boundary.
var ErrQuotaExceeded = errors.New("daily send quota exceeded")

// energyCostPerEmail reads the admin setting email_cost_points (energy charged
// per recipient sent beyond the free daily quota). 0 = disabled (free).
func energyCostPerEmail(ctx context.Context, db *pgxpool.Pool) int {
	return energy.IntSetting(ctx, db, "email_cost_points")
}

// SendReservation is the durable claim made before any recipient is handed to
// a remote server. FinalizeSendReservation releases failed recipients and
// refunds their paid portion exactly once.
type SendReservation struct {
	ID               string
	OrganizationID   string
	Requested        int
	FreeRecipients   int
	PaidRecipients   int
	CostPerRecipient int
	ChargedPoints    int
}

// ReserveSendEnergy atomically reserves recipient-based daily usage. Personal
// mailboxes can charge energy beyond the free allowance; organization mailboxes
// use only the business plan's separate hard cap. This is shared by web compose
// and authenticated SMTP submission so concurrent requests cannot each observe
// the same remaining quota.
func ReserveSendEnergy(ctx context.Context, db *pgxpool.Pool, userID, mailboxID string, recipientCount int, isAdmin bool) (*SendReservation, int, error) {
	if recipientCount <= 0 || mailboxID == "" || userID == "" {
		return nil, 0, nil
	}

	tx, err := db.Begin(ctx)
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback(ctx)
	if err := userquota.LockUser(ctx, tx, userID); err != nil {
		return nil, 0, err
	}

	// Revalidate ownership inside the reservation transaction and retain a key
	// share lock until commit. A concurrent mailbox transfer/deletion must then
	// finish first or wait, so a stale authenticated session cannot reserve send
	// capacity for a mailbox it no longer owns.
	var mailboxOrgID, domainOrgID *string
	var energyFree bool
	if err := tx.QueryRow(ctx, `
		SELECT mb.organization_id::text, d.organization_id::text, COALESCE(d.energy_free, false)
		FROM mailboxes mb
		JOIN domains d ON d.id=mb.domain_id
		WHERE mb.id=$1 AND mb.user_id=$2
		FOR KEY SHARE OF mb
	`, mailboxID, userID).Scan(&mailboxOrgID, &domainOrgID, &energyFree); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, 0, ErrUnauthorized
		}
		return nil, 0, err
	}
	if mailboxOrgID != nil && strings.TrimSpace(*mailboxOrgID) != "" {
		return reserveOrganizationSend(ctx, tx, strings.TrimSpace(*mailboxOrgID), userID, mailboxID, recipientCount)
	}
	exempt := isAdmin || domainExemptFromEnergy(domainOrgID, energyFree)
	limit := userquota.Resolve(ctx, tx, userID).SendPerDay
	cost, err := energy.IntSettingChecked(ctx, tx, "email_cost_points")
	if err != nil {
		return nil, 0, err
	}
	usageDay := time.Now().UTC().Format("2006-01-02")
	if _, err := tx.Exec(ctx, `
		INSERT INTO user_send_daily_usage (user_id, usage_day, recipient_count)
		VALUES ($1,$2::date,0) ON CONFLICT (user_id, usage_day) DO NOTHING
	`, userID, usageDay); err != nil {
		return nil, 0, err
	}
	var used int64
	if err := tx.QueryRow(ctx, `
		SELECT recipient_count FROM user_send_daily_usage
		WHERE user_id=$1 AND usage_day=$2::date FOR UPDATE
	`, userID, usageDay).Scan(&used); err != nil {
		return nil, 0, err
	}

	freeRecipients := recipientCount
	paidRecipients := 0
	if limit > 0 {
		remaining := int64(limit) - used
		if remaining < 0 {
			remaining = 0
		}
		if int64(freeRecipients) > remaining {
			freeRecipients = int(remaining)
		}
		paidRecipients = recipientCount - freeRecipients
	}
	if paidRecipients > 0 && (exempt || cost <= 0) {
		return nil, 0, ErrQuotaExceeded
	}
	chargedPoints := paidRecipients * cost
	if paidRecipients > 0 && chargedPoints/cost != paidRecipients {
		return nil, int(^uint(0) >> 1), ErrInsufficientEnergy
	}
	if chargedPoints > 0 {
		if err := energy.Charge(ctx, tx, userID, chargedPoints, "send_charge",
			fmt.Sprintf("超出每日免费配额发信预扣（%d 个收件人）", paidRecipients)); err != nil {
			if errors.Is(err, energy.ErrInsufficient) {
				return nil, chargedPoints, ErrInsufficientEnergy
			}
			return nil, chargedPoints, err
		}
	}
	if _, err := tx.Exec(ctx, `
		UPDATE user_send_daily_usage
		SET recipient_count=recipient_count+$1, updated_at=NOW()
		WHERE user_id=$2 AND usage_day=$3::date
	`, recipientCount, userID, usageDay); err != nil {
		return nil, 0, err
	}
	reservationID := uuid.New()
	if _, err := tx.Exec(ctx, `
		INSERT INTO user_send_quota_reservations
			(id, user_id, mailbox_id, usage_day, reserved_recipients, free_recipients,
			 cost_per_recipient, charged_points)
		VALUES ($1,$2,$3,$4::date,$5,$6,$7,$8)
	`, reservationID, userID, mailboxID, usageDay, recipientCount, freeRecipients, cost, chargedPoints); err != nil {
		return nil, 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, 0, err
	}
	return &SendReservation{
		ID: reservationID.String(), Requested: recipientCount,
		FreeRecipients: freeRecipients, PaidRecipients: paidRecipients,
		CostPerRecipient: cost, ChargedPoints: chargedPoints,
	}, 0, nil
}

// reserveOrganizationSend reserves an enterprise mailbox's recipients against
// the organization plan. The organization/day row is the serialization point
// shared by every member, and no personal usage or energy balance is touched.
func reserveOrganizationSend(ctx context.Context, tx pgx.Tx, organizationID, userID, mailboxID string, recipientCount int) (*SendReservation, int, error) {
	limits, err := userquota.ResolveOrganization(ctx, tx, organizationID)
	if err != nil {
		return nil, 0, err
	}
	if !limits.Active {
		return nil, 0, ErrQuotaExceeded
	}
	usageDay := time.Now().UTC().Format("2006-01-02")
	if _, err := tx.Exec(ctx, `
		INSERT INTO organization_send_daily_usage (organization_id, usage_day, recipient_count)
		VALUES ($1,$2::date,0) ON CONFLICT (organization_id, usage_day) DO NOTHING
	`, organizationID, usageDay); err != nil {
		return nil, 0, err
	}
	var used int64
	if err := tx.QueryRow(ctx, `
		SELECT recipient_count FROM organization_send_daily_usage
		WHERE organization_id=$1 AND usage_day=$2::date FOR UPDATE
	`, organizationID, usageDay).Scan(&used); err != nil {
		return nil, 0, err
	}
	if organizationQuotaExceeded(used, recipientCount, limits.SendPerDay) {
		return nil, 0, ErrQuotaExceeded
	}
	if _, err := tx.Exec(ctx, `
		UPDATE organization_send_daily_usage
		SET recipient_count=recipient_count+$1, updated_at=NOW()
		WHERE organization_id=$2 AND usage_day=$3::date
	`, recipientCount, organizationID, usageDay); err != nil {
		return nil, 0, err
	}
	reservationID := uuid.New()
	if _, err := tx.Exec(ctx, `
		INSERT INTO organization_send_quota_reservations
			(id, organization_id, actor_user_id, mailbox_id, usage_day, reserved_recipients)
		VALUES ($1,$2,$3,$4,$5::date,$6)
	`, reservationID, organizationID, userID, mailboxID, usageDay, recipientCount); err != nil {
		return nil, 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, 0, err
	}
	return &SendReservation{
		ID: reservationID.String(), OrganizationID: organizationID,
		Requested: recipientCount, FreeRecipients: recipientCount,
	}, 0, nil
}

func organizationQuotaExceeded(used int64, requested, limit int) bool {
	if limit <= 0 {
		return false
	}
	return used > int64(limit) || int64(requested) > int64(limit)-used
}

// FinalizeSendReservation records the number actually delivered, releases the
// unused daily quota, and refunds the unused paid portion. Row locking and the
// finalized state make retries safe.
func FinalizeSendReservation(ctx context.Context, db *pgxpool.Pool, reservation *SendReservation, delivered int) error {
	if reservation == nil || strings.TrimSpace(reservation.ID) == "" {
		return nil
	}
	if strings.TrimSpace(reservation.OrganizationID) != "" {
		return finalizeOrganizationSendReservation(ctx, db, reservation.ID, delivered)
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var userID, usageDay, status string
	var requested, freeRecipients, cost int
	var chargedPoints int64
	if err := tx.QueryRow(ctx, `
		SELECT user_id::text, usage_day::text, reserved_recipients, free_recipients,
		       cost_per_recipient, charged_points, status
		FROM user_send_quota_reservations WHERE id=$1 FOR UPDATE
	`, reservation.ID).Scan(&userID, &usageDay, &requested, &freeRecipients, &cost, &chargedPoints, &status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// Migration 065 moves any still-pending organization reservation out
			// of the user table. Falling through to the organization ledger keeps
			// finalization safe across a rolling deployment as well.
			_ = tx.Rollback(ctx)
			return finalizeOrganizationSendReservation(ctx, db, reservation.ID, delivered)
		}
		return err
	}
	if status == "finalized" {
		return tx.Commit(ctx)
	}
	if delivered < 0 {
		delivered = 0
	}
	if delivered > requested {
		delivered = requested
	}
	failed := requested - delivered
	if _, err := tx.Exec(ctx, `
		UPDATE user_send_daily_usage
		SET recipient_count=GREATEST(0, recipient_count-$1), updated_at=NOW()
		WHERE user_id=$2 AND usage_day=$3::date
	`, failed, userID, usageDay); err != nil {
		return err
	}
	deliveredPaid := delivered - freeRecipients
	if deliveredPaid < 0 {
		deliveredPaid = 0
	}
	wantedCharge := int64(deliveredPaid) * int64(cost)
	refund := chargedPoints - wantedCharge
	if refund < 0 {
		refund = 0
	}
	if refund > 0 {
		if refund > int64(^uint(0)>>1) {
			return fmt.Errorf("send reservation refund overflow")
		}
		if err := energy.RefundChecked(ctx, tx, userID, int(refund), "发信未送达退费"); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `
		UPDATE user_send_quota_reservations
		SET delivered_recipients=$1, refunded_points=$2, status='finalized', finalized_at=NOW()
		WHERE id=$3
	`, delivered, refund, reservation.ID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func finalizeOrganizationSendReservation(ctx context.Context, db *pgxpool.Pool, reservationID string, delivered int) error {
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var organizationID, usageDay, status string
	var requested int
	if err := tx.QueryRow(ctx, `
		SELECT organization_id::text, usage_day::text, reserved_recipients, status
		FROM organization_send_quota_reservations WHERE id=$1 FOR UPDATE
	`, reservationID).Scan(&organizationID, &usageDay, &requested, &status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	if status == "finalized" {
		return tx.Commit(ctx)
	}
	if delivered < 0 {
		delivered = 0
	}
	if delivered > requested {
		delivered = requested
	}
	if failed := requested - delivered; failed > 0 {
		if _, err := tx.Exec(ctx, `
			UPDATE organization_send_daily_usage
			SET recipient_count=GREATEST(0, recipient_count-$1), updated_at=NOW()
			WHERE organization_id=$2 AND usage_day=$3::date
		`, failed, organizationID, usageDay); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `
		UPDATE organization_send_quota_reservations
		SET delivered_recipients=$1, status='finalized', finalized_at=NOW()
		WHERE id=$2
	`, delivered, reservationID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// EffectiveSendPerDay resolves a user's current daily send quota (recipients
// per day): the admin default, overridden by the user's level template, raised
// (never lowered) by an active personal plan, and finally overridden by a
// per-user admin override. A result <= 0 means unlimited.
func EffectiveSendPerDay(ctx context.Context, db *pgxpool.Pool, userID string) int {
	return userquota.Resolve(ctx, db, userID).SendPerDay
}

// SentToday counts finalized and in-flight recipient reservations since UTC
// midnight. In-flight reservations remain conservative because a remote SMTP
// server may already have accepted them.
func SentToday(ctx context.Context, db *pgxpool.Pool, userID string) int {
	var n int64
	_ = db.QueryRow(ctx, `
		SELECT COALESCE(recipient_count, 0)
		FROM user_send_daily_usage
		WHERE user_id=$1 AND usage_day=(CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date
	`, userID).Scan(&n)
	if n > int64(^uint(0)>>1) {
		return int(^uint(0) >> 1)
	}
	return int(n)
}

// OrganizationSentToday returns the organization-wide recipient usage for the
// current UTC day, including conservative in-flight reservations.
func OrganizationSentToday(ctx context.Context, db *pgxpool.Pool, organizationID string) int {
	var n int64
	_ = db.QueryRow(ctx, `
		SELECT COALESCE(recipient_count, 0)
		FROM organization_send_daily_usage
		WHERE organization_id=$1 AND usage_day=(CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date
	`, organizationID).Scan(&n)
	if n > int64(^uint(0)>>1) {
		return int(^uint(0) >> 1)
	}
	return int(n)
}

// domainExemptFromEnergy reports whether a send from the given domain skips
// energy charging: org-owned (enterprise) domains, or domains an admin marked
// energy_free.
func domainExemptFromEnergy(orgID *string, energyFree bool) bool {
	return orgID != nil || energyFree
}

func EnsureCanSend(ctx context.Context, db *pgxpool.Pool, userID, mailboxID string) (string, string, error) {
	return ensureCanSend(ctx, db, userID, mailboxID, true)
}

func EnsureMailboxCanSend(ctx context.Context, db *pgxpool.Pool, mailboxID string) (string, string, error) {
	return ensureCanSend(ctx, db, "", mailboxID, false)
}

func ensureCanSend(ctx context.Context, db *pgxpool.Pool, userID, mailboxID string, checkUser bool) (string, string, error) {
	var fromAddr string
	var sendDisabled bool
	var allowedUntil *time.Time
	userClause := ""
	args := []any{mailboxID}
	if checkUser {
		userClause = "AND m.user_id::text=$2"
		args = append(args, userID)
	}
	if err := db.QueryRow(ctx, `
		SELECT m.address, COALESCE(d.send_disabled, false),
		       (SELECT MAX(spr.approved_until)
		        FROM send_permission_requests spr
		        WHERE spr.mailbox_id=m.id AND spr.status='approved' AND spr.approved_until > NOW())
		FROM mailboxes m
		LEFT JOIN domains d ON d.id=m.domain_id
		WHERE m.id::text=$1 `+userClause, args...).Scan(&fromAddr, &sendDisabled, &allowedUntil); err != nil {
		return "", "", ErrUnauthorized
	}
	if !CanSendWithDomainPolicy(sendDisabled, allowedUntil, ApprovalRequired(ctx, db), time.Now()) {
		return "", "", ErrSendDisabled
	}
	return mailboxID, fromAddr, nil
}

// ApprovalRequired reports whether sending from a disabled domain still requires
// an approved temporary send permission. Controlled by the admin setting
// send_requires_approval; defaults to true so behaviour is unchanged unless an
// admin explicitly turns it off (letting users send directly by spending energy).
func ApprovalRequired(ctx context.Context, db *pgxpool.Pool) bool {
	var raw string
	if err := db.QueryRow(ctx, `SELECT value::text FROM settings WHERE key='send_requires_approval'`).Scan(&raw); err != nil {
		return true
	}
	return raw != "false" && raw != `"false"`
}

// CanSendWithDomainPolicy applies the same domain approval rule used by every
// send path. Callers that present mailbox capabilities should use this helper
// so the UI does not disagree with server-side enforcement.
func CanSendWithDomainPolicy(sendDisabled bool, allowedUntil *time.Time, requiresApproval bool, now time.Time) bool {
	if !requiresApproval {
		return true
	}
	return !sendDisabled || (allowedUntil != nil && allowedUntil.After(now))
}
