// Package userquota resolves and enforces the effective per-user quotas shared
// by the HTTP, SMTP, IMAP and POP3 surfaces.
package userquota

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/userplan"
)

var (
	ErrStorageQuotaExceeded             = errors.New("storage quota exceeded")
	ErrMailboxOwnershipChanged          = errors.New("mailbox ownership changed")
	ErrMailboxQuotaExceeded             = errors.New("mailbox quota exceeded")
	ErrMailboxCooldown                  = errors.New("mailbox creation cooldown threshold reached")
	ErrOrganizationMailboxQuotaExceeded = errors.New("organization mailbox quota exceeded")
	// Keep this wrapped by ErrStorageQuotaExceeded so existing HTTP, SMTP and
	// IMAP callers return their normal quota response while logs can still tell
	// an expired organization apart from a full one.
	ErrOrganizationPlanInactive = fmt.Errorf("%w: organization has no active or grace subscription", ErrStorageQuotaExceeded)
)

type Limits struct {
	StorageMB     int
	Mailboxes     int
	SendPerDay    int
	HasActivePlan bool
}

type MailboxCreateCheck struct {
	Count             int
	Limit             int
	CooldownThreshold int
	HasActivePlan     bool
}

type OrganizationLimits struct {
	MaxMailboxes int
	StorageMB    int
	SendPerDay   int
	Active       bool
}

// StorageScope identifies the independently metered owner of a mailbox.
// Personal mailboxes charge their user; enterprise mailboxes charge only the
// organization even though a user is assigned to read them.
type StorageScope struct {
	UserID         string
	OrganizationID string
}

// StorageReservation holds quota capacity across an external side effect such
// as SMTP delivery. It lets the caller release its database transaction before
// network I/O without allowing another writer to consume the same capacity.
type StorageReservation struct {
	ID        string
	MailboxID string
	Scope     StorageScope
	Bytes     int64
}

type OrganizationMailboxCreateCheck struct {
	Count     int
	Limit     int
	StorageMB int
}

type levelTemplate struct {
	StorageMB  int `json:"storage_mb"`
	Mailboxes  int `json:"mailboxes"`
	SendPerDay int `json:"send_per_day"`
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...interface{}) pgx.Row
}

// Resolve applies the documented precedence: global fallback, system level,
// active paid plan (which may only raise a quota), then an explicit user
// override.
func Resolve(ctx context.Context, db querier, userID string) Limits {
	limits := Limits{
		StorageMB:  intSetting(ctx, db, "default_quota_storage_mb", 60),
		Mailboxes:  intSetting(ctx, db, "default_quota_mailboxes", 25),
		SendPerDay: intSetting(ctx, db, "default_quota_send_per_day", 50),
	}

	level := 0
	var storageOverride, mailboxOverride, sendOverride *int
	_ = db.QueryRow(ctx, `
		SELECT COALESCE(level, 0), quota_storage_mb_override, quota_mailboxes_override, quota_send_per_day_override
		FROM users WHERE id=$1
	`, userID).Scan(&level, &storageOverride, &mailboxOverride, &sendOverride)

	if template := quotaLevelTemplate(ctx, db, level); template != (levelTemplate{}) {
		if template.StorageMB > 0 {
			limits.StorageMB = template.StorageMB
		}
		if template.Mailboxes > 0 {
			limits.Mailboxes = template.Mailboxes
		}
		// A zero send limit is intentionally inherited from the global
		// fallback. The admin validator/UI uses the same meaning.
		if template.SendPerDay > 0 {
			limits.SendPerDay = template.SendPerDay
		}
	}

	if plan := userplan.Current(ctx, db, userID); plan.Active {
		limits.HasActivePlan = true
		limits.StorageMB = userplan.Max(limits.StorageMB, plan.StorageMB)
		limits.Mailboxes = userplan.Max(limits.Mailboxes, plan.Mailboxes)
		limits.SendPerDay = userplan.Max(limits.SendPerDay, plan.SendPerDay)
	}
	if storageOverride != nil {
		limits.StorageMB = *storageOverride
	}
	if mailboxOverride != nil {
		limits.Mailboxes = *mailboxOverride
	}
	if sendOverride != nil {
		limits.SendPerDay = *sendOverride
	}
	return limits
}

// LockAndCheckMailboxCreation serializes every personal-mailbox creation for a
// user inside the caller's transaction. The effective quota is resolved while
// the lock is held. The administrator's cooldown threshold is an additional
// literal cap for free accounts only; 0 disables it and an active paid plan is
// exempt from it while remaining subject to its resolved mailbox quota.
func LockAndCheckMailboxCreation(ctx context.Context, tx pgx.Tx, userID string) (MailboxCreateCheck, error) {
	check := MailboxCreateCheck{}
	if err := LockUser(ctx, tx, userID); err != nil {
		return check, err
	}

	limits := Resolve(ctx, tx, userID)
	check.Limit = limits.Mailboxes
	check.HasActivePlan = limits.HasActivePlan
	// Enterprise mailboxes are governed by the organization's plan and must not
	// consume a member's personal mailbox allowance.
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM mailboxes WHERE user_id=$1 AND organization_id IS NULL`, userID).Scan(&check.Count); err != nil {
		return check, err
	}
	if check.Limit <= 0 || check.Count >= check.Limit {
		return check, ErrMailboxQuotaExceeded
	}

	if !check.HasActivePlan {
		check.CooldownThreshold = intSetting(ctx, tx, "mailbox_cooldown_threshold", 25)
		if check.CooldownThreshold > 0 && check.Count >= check.CooldownThreshold {
			return check, ErrMailboxCooldown
		}
	}
	return check, nil
}

// ResolveOrganization follows the lifecycle daemon's entitlement contract:
// an unexpired active subscription or a subscription already marked grace is
// usable. The daemon owns transitions out of grace, so a grace row remains
// entitled even though its paid-through timestamp is in the past.
func ResolveOrganization(ctx context.Context, db querier, organizationID string) (OrganizationLimits, error) {
	var limits OrganizationLimits
	err := db.QueryRow(ctx, `
		SELECT p.max_mailboxes, p.storage_mb, p.send_per_day
		FROM subscriptions s
		JOIN plans p ON p.id=s.plan_id
		JOIN organizations o ON o.id=s.org_id
		WHERE s.org_id=$1
		  AND ((s.status='active' AND s.expires_at > NOW()) OR s.status='grace')
		  AND o.status IN ('active', 'grace')
		  AND COALESCE(p.scope, 'business')='business'
		ORDER BY s.expires_at DESC
		LIMIT 1
	`, organizationID).Scan(&limits.MaxMailboxes, &limits.StorageMB, &limits.SendPerDay)
	if errors.Is(err, pgx.ErrNoRows) {
		return limits, nil
	}
	if err != nil {
		return limits, err
	}
	limits.Active = true
	return limits, nil
}

// LockAndCheckOrganizationMailboxCreation serializes organization mailbox
// creation and enforces the business plan's literal max_mailboxes value. Zero
// grants no mailboxes. Personal mailbox quotas are deliberately not involved.
func LockAndCheckOrganizationMailboxCreation(ctx context.Context, tx pgx.Tx, organizationID string) (OrganizationMailboxCreateCheck, error) {
	check := OrganizationMailboxCreateCheck{}
	if err := LockOrganization(ctx, tx, organizationID); err != nil {
		return check, err
	}
	limits, err := ResolveOrganization(ctx, tx, organizationID)
	if err != nil {
		return check, err
	}
	if !limits.Active {
		return check, ErrOrganizationPlanInactive
	}
	check.Limit = limits.MaxMailboxes
	check.StorageMB = limits.StorageMB
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM mailboxes WHERE organization_id=$1`, organizationID).Scan(&check.Count); err != nil {
		return check, err
	}
	if check.Limit <= 0 || check.Count >= check.Limit {
		return check, ErrOrganizationMailboxQuotaExceeded
	}
	return check, nil
}

func quotaLevelTemplate(ctx context.Context, db querier, level int) levelTemplate {
	var raw []byte
	if err := db.QueryRow(ctx, `SELECT value FROM settings WHERE key='quota_level_templates'`).Scan(&raw); err != nil || len(raw) == 0 {
		return levelTemplate{}
	}
	all := map[string]levelTemplate{}
	if err := json.Unmarshal(raw, &all); err != nil {
		return levelTemplate{}
	}
	return all[strconv.Itoa(level)]
}

func intSetting(ctx context.Context, db querier, key string, fallback int) int {
	var raw string
	if err := db.QueryRow(ctx, `SELECT value FROM settings WHERE key=$1`, key).Scan(&raw); err != nil {
		return fallback
	}
	raw = strings.TrimSpace(strings.Trim(raw, `"`))
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return fallback
	}
	return value
}

// UsedBytes accounts only for a user's personal mailboxes, their durable
// quarantine, and pending attachment uploads. Trash and quarantined messages
// still consume quota until they are permanently deleted or released because
// their content remains stored. Organization mail is metered separately even
// when this user is the assigned mailbox member.
func UsedBytes(ctx context.Context, db querier, userID string) (int64, error) {
	var used int64
	err := db.QueryRow(ctx, `
		SELECT
			COALESCE((
				SELECT SUM(m.size_bytes)
				FROM mails m
				JOIN mailboxes mb ON mb.id=m.mailbox_id
				WHERE mb.user_id=$1
				  AND mb.organization_id IS NULL
			), 0)
			+
			COALESCE((
				SELECT SUM(bm.raw_size)
				FROM blocked_mails bm
				JOIN mailboxes bmb ON bmb.id=bm.mailbox_id
				WHERE bmb.user_id=$1
				  AND bmb.organization_id IS NULL
			), 0)
			+
			COALESCE((
				SELECT SUM(a.size_bytes)
				FROM attachments a
				LEFT JOIN mails am ON am.id=a.mail_id
				LEFT JOIN mailboxes amb ON amb.id=am.mailbox_id
				WHERE
					(a.mail_id IS NULL AND a.uploaded_by_user_id=$1)
					OR
					(a.mail_id IS NOT NULL AND amb.user_id=$1 AND amb.organization_id IS NULL)
			), 0)
			+
			COALESCE((
				SELECT SUM(r.amount_bytes)
				FROM storage_quota_reservations r
				WHERE r.user_id=$1 AND r.organization_id IS NULL AND r.expires_at > NOW()
			), 0)
	`, userID).Scan(&used)
	return used, err
}

// OrganizationUsedBytes accounts for every stored message, durable quarantine
// item and attachment object in an organization's mailboxes, including Trash
// until permanent deletion. Pending uploads stay charged to the uploader until
// they are actually attached to an organization message.
func OrganizationUsedBytes(ctx context.Context, db querier, organizationID string) (int64, error) {
	var used int64
	err := db.QueryRow(ctx, `
		SELECT
			COALESCE((
				SELECT SUM(m.size_bytes)
				FROM mails m
				JOIN mailboxes mb ON mb.id=m.mailbox_id
				WHERE mb.organization_id=$1
			), 0)
			+
			COALESCE((
				SELECT SUM(bm.raw_size)
				FROM blocked_mails bm
				JOIN mailboxes bmb ON bmb.id=bm.mailbox_id
				WHERE bmb.organization_id=$1
			), 0)
			+
			COALESCE((
				SELECT SUM(a.size_bytes)
				FROM attachments a
				JOIN mails am ON am.id=a.mail_id
				JOIN mailboxes amb ON amb.id=am.mailbox_id
				WHERE amb.organization_id=$1
			), 0)
			+
			COALESCE((
				SELECT SUM(r.amount_bytes)
				FROM storage_quota_reservations r
				WHERE r.organization_id=$1 AND r.expires_at > NOW()
			), 0)
	`, organizationID).Scan(&used)
	return used, err
}

// ResolveMailboxStorageScope loads the metered owner of a mailbox.
func ResolveMailboxStorageScope(ctx context.Context, db querier, mailboxID string) (StorageScope, error) {
	var scope StorageScope
	err := db.QueryRow(ctx, `
		SELECT user_id::text, COALESCE(organization_id::text, '')
		FROM mailboxes
		WHERE id=$1
	`, mailboxID).Scan(&scope.UserID, &scope.OrganizationID)
	return scope, err
}

func lockMailboxStorageScope(ctx context.Context, tx pgx.Tx, mailboxID string) (StorageScope, error) {
	var scope StorageScope
	err := tx.QueryRow(ctx, `
		SELECT user_id::text, COALESCE(organization_id::text, '')
		FROM mailboxes
		WHERE id=$1
		FOR KEY SHARE
	`, mailboxID).Scan(&scope.UserID, &scope.OrganizationID)
	return scope, err
}

func limitBytes(storageMB int) int64 {
	if storageMB <= 0 {
		return 0
	}
	return int64(storageMB) * 1024 * 1024
}

// LockAndCheckAdditional serializes storage mutations for one user inside an
// existing transaction and rejects a write that would cross the effective
// quota. A non-positive storage limit is treated as unlimited for compatibility
// with explicit historical overrides.
func LockAndCheckAdditional(ctx context.Context, tx pgx.Tx, userID string, additionalBytes int64) error {
	if additionalBytes < 0 {
		return fmt.Errorf("invalid additional storage size")
	}
	if err := LockUser(ctx, tx, userID); err != nil {
		return err
	}
	return CheckAdditionalLocked(ctx, tx, userID, additionalBytes)
}

// LockUser obtains the transaction-scoped lock used by every storage mutation
// for one user.
func LockUser(ctx context.Context, tx pgx.Tx, userID string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, userID)
	return err
}

// LockOrganization obtains the transaction-scoped lock used by both mailbox
// creation and every storage mutation for an organization. Prefixing the key
// keeps its lock namespace distinct from personal user UUIDs.
func LockOrganization(ctx context.Context, tx pgx.Tx, organizationID string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('org:' || $1, 0))`, organizationID)
	return err
}

// LockStorageScope locks the single quota owner represented by scope.
func LockStorageScope(ctx context.Context, tx pgx.Tx, scope StorageScope) error {
	if scope.OrganizationID != "" {
		return LockOrganization(ctx, tx, scope.OrganizationID)
	}
	if scope.UserID == "" {
		return fmt.Errorf("storage scope has no owner")
	}
	return LockUser(ctx, tx, scope.UserID)
}

// LockMailboxStorage resolves and locks a mailbox's independent quota owner.
func LockMailboxStorage(ctx context.Context, tx pgx.Tx, mailboxID string) (StorageScope, error) {
	scope, err := ResolveMailboxStorageScope(ctx, tx, mailboxID)
	if err != nil {
		return scope, err
	}
	if err := LockStorageScope(ctx, tx, scope); err != nil {
		return scope, err
	}
	lockedScope, err := lockMailboxStorageScope(ctx, tx, mailboxID)
	if err != nil {
		return scope, err
	}
	if lockedScope != scope {
		return scope, ErrMailboxOwnershipChanged
	}
	return lockedScope, nil
}

// LockMailboxStorageForUserTransfer locks both sides of a pending-attachment
// transfer into a mailbox. Pending uploads consume the uploader's personal
// quota; an organization message consumes the organization's quota. Taking the
// user lock first everywhere keeps the transfer atomic with concurrent uploads
// and avoids lock-order cycles between two organization mailboxes.
func LockMailboxStorageForUserTransfer(ctx context.Context, tx pgx.Tx, mailboxID, userID string) (StorageScope, error) {
	scope, err := ResolveMailboxStorageScope(ctx, tx, mailboxID)
	if err != nil {
		return scope, err
	}
	if scope.UserID != userID {
		return scope, fmt.Errorf("mailbox storage owner mismatch")
	}
	if err := LockUser(ctx, tx, userID); err != nil {
		return scope, err
	}
	if scope.OrganizationID != "" {
		if err := LockOrganization(ctx, tx, scope.OrganizationID); err != nil {
			return scope, err
		}
	}
	lockedScope, err := lockMailboxStorageScope(ctx, tx, mailboxID)
	if err != nil {
		return scope, err
	}
	if lockedScope != scope || lockedScope.UserID != userID {
		return scope, ErrMailboxOwnershipChanged
	}
	return lockedScope, nil
}

// LockMailboxAndCheckAdditional is the common gate for every write tied to a
// mailbox (SMTP receive/store, HTTP import/drafts, IMAP APPEND/COPY and sent
// copies). The caller must insert/update in the same transaction.
func LockMailboxAndCheckAdditional(ctx context.Context, tx pgx.Tx, mailboxID string, additionalBytes int64) (StorageScope, error) {
	scope, err := LockMailboxStorage(ctx, tx, mailboxID)
	if err != nil {
		return scope, err
	}
	if err := CheckAdditionalForScopeLocked(ctx, tx, scope, additionalBytes); err != nil {
		return scope, err
	}
	return scope, nil
}

// CheckAdditionalForScopeLocked checks capacity after LockStorageScope.
func CheckAdditionalForScopeLocked(ctx context.Context, tx pgx.Tx, scope StorageScope, additionalBytes int64) error {
	if additionalBytes < 0 {
		return fmt.Errorf("invalid additional storage size")
	}
	if scope.OrganizationID == "" {
		if additionalBytes == 0 {
			return nil
		}
		return CheckAdditionalLocked(ctx, tx, scope.UserID, additionalBytes)
	}

	limits, err := ResolveOrganization(ctx, tx, scope.OrganizationID)
	if err != nil {
		return err
	}
	if !limits.Active {
		return ErrOrganizationPlanInactive
	}
	if additionalBytes == 0 {
		return nil
	}
	limit := limitBytes(limits.StorageMB)
	// Business-plan storage is literal: 0 MB grants no additional storage.
	if limit == 0 {
		return ErrStorageQuotaExceeded
	}
	used, err := OrganizationUsedBytes(ctx, tx, scope.OrganizationID)
	if err != nil {
		return err
	}
	if additionalBytes > limit || used > limit-additionalBytes {
		return ErrStorageQuotaExceeded
	}
	return nil
}

// CheckAdditionalLocked checks capacity after LockUser has been acquired.
func CheckAdditionalLocked(ctx context.Context, tx pgx.Tx, userID string, additionalBytes int64) error {
	if additionalBytes < 0 {
		return fmt.Errorf("invalid additional storage size")
	}
	limits := Resolve(ctx, tx, userID)
	limit := limitBytes(limits.StorageMB)
	if limit == 0 {
		return nil
	}
	used, err := UsedBytes(ctx, tx, userID)
	if err != nil {
		return err
	}
	if additionalBytes > limit || used > limit-additionalBytes {
		return ErrStorageQuotaExceeded
	}
	return nil
}

// ReserveMailboxStorage atomically claims capacity before a caller performs an
// irreversible external action. Reservations expire after 24 hours so a
// crashed process cannot block quota forever; normal callers consume or release
// them immediately.
func ReserveMailboxStorage(ctx context.Context, db *pgxpool.Pool, mailboxID string, amountBytes int64) (*StorageReservation, error) {
	return reserveMailboxStorage(ctx, db, mailboxID, "", amountBytes)
}

// ReserveMailboxStorageForUser also revalidates the authenticated mailbox
// owner while holding the mailbox row lock. Long-lived SMTP sessions can span
// a mailbox transfer, so trusting only the identity established at AUTH time
// would let the previous owner reserve and write a sent copy afterwards.
func ReserveMailboxStorageForUser(ctx context.Context, db *pgxpool.Pool, mailboxID, expectedUserID string, amountBytes int64) (*StorageReservation, error) {
	if strings.TrimSpace(expectedUserID) == "" {
		return nil, ErrMailboxOwnershipChanged
	}
	return reserveMailboxStorage(ctx, db, mailboxID, expectedUserID, amountBytes)
}

func reserveMailboxStorage(ctx context.Context, db *pgxpool.Pool, mailboxID, expectedUserID string, amountBytes int64) (*StorageReservation, error) {
	if amountBytes < 0 {
		return nil, fmt.Errorf("invalid storage reservation size")
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	scope, err := LockMailboxStorage(ctx, tx, mailboxID)
	if err != nil {
		return nil, err
	}
	if expectedUserID != "" && scope.UserID != expectedUserID {
		return nil, ErrMailboxOwnershipChanged
	}
	if scope.OrganizationID != "" {
		_, err = tx.Exec(ctx, `DELETE FROM storage_quota_reservations WHERE organization_id=$1 AND expires_at <= NOW()`, scope.OrganizationID)
	} else {
		_, err = tx.Exec(ctx, `DELETE FROM storage_quota_reservations WHERE user_id=$1 AND organization_id IS NULL AND expires_at <= NOW()`, scope.UserID)
	}
	if err != nil {
		return nil, err
	}
	if err := CheckAdditionalForScopeLocked(ctx, tx, scope, amountBytes); err != nil {
		return nil, err
	}

	reservation := &StorageReservation{
		ID:        newReservationID(),
		MailboxID: mailboxID,
		Scope:     scope,
		Bytes:     amountBytes,
	}
	var userID, organizationID any
	if scope.OrganizationID != "" {
		organizationID = scope.OrganizationID
	} else {
		userID = scope.UserID
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO storage_quota_reservations
		    (id, mailbox_id, user_id, organization_id, amount_bytes, expires_at)
		VALUES ($1, $2, $3, $4, $5, NOW() + INTERVAL '24 hours')
	`, reservation.ID, mailboxID, userID, organizationID, amountBytes); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return reservation, nil
}

// LockAndConsumeStorageReservation validates and removes a reservation inside
// the transaction that inserts the corresponding data. If the final byte count
// grew, only the difference needs another quota check because the reservation
// is already included in UsedBytes/OrganizationUsedBytes.
func LockAndConsumeStorageReservation(ctx context.Context, tx pgx.Tx, reservation *StorageReservation, actualBytes int64) error {
	if reservation == nil || strings.TrimSpace(reservation.ID) == "" || actualBytes < 0 {
		return fmt.Errorf("invalid storage reservation")
	}
	if err := LockStorageScope(ctx, tx, reservation.Scope); err != nil {
		return err
	}

	var mailboxID, userID, organizationID string
	var reservedBytes int64
	if err := tx.QueryRow(ctx, `
		SELECT mailbox_id::text, COALESCE(user_id::text, ''),
		       COALESCE(organization_id::text, ''), amount_bytes
		FROM storage_quota_reservations
		WHERE id=$1 AND expires_at > NOW()
		FOR UPDATE
	`, reservation.ID).Scan(&mailboxID, &userID, &organizationID, &reservedBytes); err != nil {
		return err
	}
	scopeMatches := mailboxID == reservation.MailboxID && organizationID == reservation.Scope.OrganizationID
	if reservation.Scope.OrganizationID == "" {
		scopeMatches = scopeMatches && userID == reservation.Scope.UserID
	} else {
		scopeMatches = scopeMatches && userID == ""
	}
	if !scopeMatches {
		return fmt.Errorf("storage reservation scope mismatch")
	}

	additionalBytes := actualBytes - reservedBytes
	if additionalBytes < 0 {
		additionalBytes = 0
	}
	if additionalBytes > 0 {
		if err := CheckAdditionalForScopeLocked(ctx, tx, reservation.Scope, additionalBytes); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM storage_quota_reservations WHERE id=$1`, reservation.ID); err != nil {
		return err
	}
	return nil
}

// ReleaseStorageReservation returns unused capacity. Deleting a reservation is
// idempotent, so callers can safely invoke this on every no-delivery path.
func ReleaseStorageReservation(ctx context.Context, db *pgxpool.Pool, reservation *StorageReservation) error {
	if reservation == nil || strings.TrimSpace(reservation.ID) == "" {
		return nil
	}
	_, err := db.Exec(ctx, `DELETE FROM storage_quota_reservations WHERE id=$1`, reservation.ID)
	return err
}

func newReservationID() string {
	// Generate the identifier before the insert so the reservation can be
	// correlated without another database round-trip.
	return uuid.NewString()
}

// SetMailSize atomically updates an owned mail's size while enforcing the
// effective quota. This is used after constructing a draft/sent RFC822 message,
// when its true byte size is known.
func SetMailSize(ctx context.Context, db *pgxpool.Pool, userID, mailID string, sizeBytes int64) error {
	if sizeBytes < 0 {
		return fmt.Errorf("invalid mail size")
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var mailboxID, ownerID, organizationID string
	if err := tx.QueryRow(ctx, `
		SELECT mb.id::text, mb.user_id::text, COALESCE(mb.organization_id::text, '')
		FROM mails m
		JOIN mailboxes mb ON mb.id=m.mailbox_id
		WHERE m.id::text=$1 AND mb.user_id::text=$2
	`, mailID, userID).Scan(&mailboxID, &ownerID, &organizationID); err != nil {
		return err
	}
	scope := StorageScope{UserID: ownerID, OrganizationID: organizationID}
	if err := LockStorageScope(ctx, tx, scope); err != nil {
		return err
	}
	var oldSize int64
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(m.size_bytes, 0)
		FROM mails m
		WHERE m.id::text=$1 AND m.mailbox_id::text=$2
		FOR UPDATE
	`, mailID, mailboxID).Scan(&oldSize); err != nil {
		return err
	}
	additionalBytes := sizeBytes - oldSize
	if additionalBytes < 0 {
		additionalBytes = 0
	}
	if err := CheckAdditionalForScopeLocked(ctx, tx, scope, additionalBytes); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE mails SET size_bytes=$1 WHERE id::text=$2 AND mailbox_id::text=$3`, sizeBytes, mailID, mailboxID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
