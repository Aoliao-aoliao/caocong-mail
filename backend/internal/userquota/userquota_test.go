package userquota

import (
	"errors"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"
)

func expectSetting(mock pgxmock.PgxPoolIface, key, value string) {
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT value FROM settings WHERE key=$1`)).
		WithArgs(key).
		WillReturnRows(pgxmock.NewRows([]string{"value"}).AddRow(value))
}

func TestResolveAppliesLevelAndPlanPrecedence(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()

	expectSetting(mock, "default_quota_storage_mb", "60")
	expectSetting(mock, "default_quota_mailboxes", "25")
	expectSetting(mock, "default_quota_send_per_day", "50")
	mock.ExpectQuery(`SELECT COALESCE\(level, 0\), quota_storage_mb_override`).
		WithArgs("user-1").
		WillReturnRows(pgxmock.NewRows([]string{"level", "storage_override", "mailboxes_override", "send_override"}).
			AddRow(2, nil, nil, nil))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT value FROM settings WHERE key='quota_level_templates'`)).
		WillReturnRows(pgxmock.NewRows([]string{"value"}).AddRow([]byte(`{"2":{"storage_mb":500,"mailboxes":30,"send_per_day":400}}`)))
	mock.ExpectQuery(`FROM subscriptions s`).WithArgs("user-1").
		WillReturnRows(pgxmock.NewRows([]string{"id", "name", "storage_mb", "max_mailboxes", "send_per_day", "status", "expires_at"}).
			AddRow("plan-1", "Pro", 800, 50, 600, "active", time.Now().Add(time.Hour)))

	got := Resolve(t.Context(), mock, "user-1")
	if got.StorageMB != 800 || got.Mailboxes != 50 || got.SendPerDay != 600 || !got.HasActivePlan {
		t.Fatalf("Resolve() = %+v, want storage=800 mailboxes=50 send=600", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestLockAndCheckAdditionalRejectsQuotaOverflow(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()
	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).WithArgs("user-1").
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	expectSetting(mock, "default_quota_storage_mb", "1")
	expectSetting(mock, "default_quota_mailboxes", "25")
	expectSetting(mock, "default_quota_send_per_day", "50")
	mock.ExpectQuery(`SELECT COALESCE\(level, 0\), quota_storage_mb_override`).WithArgs("user-1").WillReturnError(pgx.ErrNoRows)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT value FROM settings WHERE key='quota_level_templates'`)).WillReturnError(pgx.ErrNoRows)
	mock.ExpectQuery(`FROM subscriptions s`).WithArgs("user-1").WillReturnError(pgx.ErrNoRows)
	mock.ExpectQuery(`SELECT[\s\S]*SUM\(m.size_bytes\)[\s\S]*SUM\(a.size_bytes\)`).WithArgs("user-1").
		WillReturnRows(pgxmock.NewRows([]string{"used"}).AddRow(int64(900 * 1024)))
	mock.ExpectRollback()

	tx, err := mock.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	err = LockAndCheckAdditional(t.Context(), tx, "user-1", int64(200*1024))
	if !errors.Is(err, ErrStorageQuotaExceeded) {
		t.Fatalf("LockAndCheckAdditional() error = %v, want ErrStorageQuotaExceeded", err)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func expectBaseMailboxResolve(mock pgxmock.PgxPoolIface, userID string, mailboxLimit int, planRows *pgxmock.Rows) {
	expectSetting(mock, "default_quota_storage_mb", "60")
	expectSetting(mock, "default_quota_mailboxes", strconv.Itoa(mailboxLimit))
	expectSetting(mock, "default_quota_send_per_day", "50")
	mock.ExpectQuery(`SELECT COALESCE\(level, 0\), quota_storage_mb_override`).WithArgs(userID).
		WillReturnRows(pgxmock.NewRows([]string{"level", "storage_override", "mailboxes_override", "send_override"}).
			AddRow(0, nil, nil, nil))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT value FROM settings WHERE key='quota_level_templates'`)).
		WillReturnError(pgx.ErrNoRows)
	planQuery := mock.ExpectQuery(`FROM subscriptions s`).WithArgs(userID)
	if planRows == nil {
		planQuery.WillReturnError(pgx.ErrNoRows)
	} else {
		planQuery.WillReturnRows(planRows)
	}
}

func TestLockAndCheckMailboxCreationUsesLiteralFreeThreshold(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()
	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).WithArgs("free-user").
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	expectBaseMailboxResolve(mock, "free-user", 100, nil)
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM mailboxes`).WithArgs("free-user").
		WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(3))
	expectSetting(mock, "mailbox_cooldown_threshold", "3")
	mock.ExpectRollback()

	tx, err := mock.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	check, err := LockAndCheckMailboxCreation(t.Context(), tx, "free-user")
	if !errors.Is(err, ErrMailboxCooldown) {
		t.Fatalf("error = %v, want ErrMailboxCooldown", err)
	}
	if check.Count != 3 || check.Limit != 100 || check.CooldownThreshold != 3 || check.HasActivePlan {
		t.Fatalf("check = %+v", check)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestLockAndCheckMailboxCreationPaidPlanBypassesCooldown(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()
	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).WithArgs("paid-user").
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	planRows := pgxmock.NewRows([]string{"id", "name", "storage_mb", "max_mailboxes", "send_per_day", "status", "expires_at"}).
		AddRow("plan-1", "Pro", 100, 100, 100, "active", time.Now().Add(time.Hour))
	expectBaseMailboxResolve(mock, "paid-user", 100, planRows)
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM mailboxes`).WithArgs("paid-user").
		WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(99))
	mock.ExpectRollback()

	tx, err := mock.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	check, err := LockAndCheckMailboxCreation(t.Context(), tx, "paid-user")
	if err != nil {
		t.Fatalf("LockAndCheckMailboxCreation() error = %v", err)
	}
	if !check.HasActivePlan || check.CooldownThreshold != 0 {
		t.Fatalf("paid check = %+v", check)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestLockAndCheckMailboxCreationQuotaBoundaryWins(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()
	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).WithArgs("free-user").
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	expectBaseMailboxResolve(mock, "free-user", 5, nil)
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM mailboxes`).WithArgs("free-user").
		WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(5))
	mock.ExpectRollback()

	tx, err := mock.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	check, err := LockAndCheckMailboxCreation(t.Context(), tx, "free-user")
	if !errors.Is(err, ErrMailboxQuotaExceeded) {
		t.Fatalf("error = %v, want ErrMailboxQuotaExceeded", err)
	}
	if check.Count != 5 || check.Limit != 5 {
		t.Fatalf("check = %+v", check)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestLockAndCheckMailboxCreationZeroCooldownDisablesIt(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()
	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).WithArgs("free-user").
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	expectBaseMailboxResolve(mock, "free-user", 100, nil)
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM mailboxes`).WithArgs("free-user").
		WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(99))
	expectSetting(mock, "mailbox_cooldown_threshold", "0")
	mock.ExpectRollback()

	tx, err := mock.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	check, err := LockAndCheckMailboxCreation(t.Context(), tx, "free-user")
	if err != nil {
		t.Fatalf("LockAndCheckMailboxCreation() error = %v", err)
	}
	if check.CooldownThreshold != 0 {
		t.Fatalf("check = %+v", check)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestResolveOrganizationAcceptsLifecycleGrace(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()
	mock.ExpectQuery(`s\.status='active'[\s\S]*s\.status='grace'`).WithArgs("org-1").
		WillReturnRows(pgxmock.NewRows([]string{"max_mailboxes", "storage_mb", "send_per_day"}).AddRow(12, 2048, 500))

	got, err := ResolveOrganization(t.Context(), mock, "org-1")
	if err != nil {
		t.Fatalf("ResolveOrganization() error = %v", err)
	}
	if !got.Active || got.MaxMailboxes != 12 || got.StorageMB != 2048 || got.SendPerDay != 500 {
		t.Fatalf("ResolveOrganization() = %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestLockMailboxAndCheckAdditionalUsesOrganizationScope(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT user_id::text, COALESCE\(organization_id::text`).WithArgs("mailbox-1").
		WillReturnRows(pgxmock.NewRows([]string{"user_id", "organization_id"}).AddRow("member-1", "org-1"))
	mock.ExpectExec(`pg_advisory_xact_lock\(hashtextextended\('org:' \|\| \$1`).WithArgs("org-1").
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(`SELECT user_id::text, COALESCE\(organization_id::text[\s\S]*FOR KEY SHARE`).WithArgs("mailbox-1").
		WillReturnRows(pgxmock.NewRows([]string{"user_id", "organization_id"}).AddRow("member-1", "org-1"))
	mock.ExpectQuery(`FROM subscriptions s`).WithArgs("org-1").
		WillReturnRows(pgxmock.NewRows([]string{"max_mailboxes", "storage_mb", "send_per_day"}).AddRow(5, 1, 100))
	mock.ExpectQuery(`WHERE mb\.organization_id=\$1`).WithArgs("org-1").
		WillReturnRows(pgxmock.NewRows([]string{"used"}).AddRow(int64(900 * 1024)))
	mock.ExpectRollback()

	tx, err := mock.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	scope, err := LockMailboxAndCheckAdditional(t.Context(), tx, "mailbox-1", int64(200*1024))
	if !errors.Is(err, ErrStorageQuotaExceeded) {
		t.Fatalf("error = %v, want ErrStorageQuotaExceeded", err)
	}
	if scope.OrganizationID != "org-1" || scope.UserID != "member-1" {
		t.Fatalf("scope = %+v", scope)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestLockMailboxStorageForUserTransferLocksPersonalThenOrganization(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT user_id::text, COALESCE\(organization_id::text`).WithArgs("mailbox-1").
		WillReturnRows(pgxmock.NewRows([]string{"user_id", "organization_id"}).AddRow("member-1", "org-1"))
	mock.ExpectExec(`pg_advisory_xact_lock`).WithArgs("member-1").
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectExec(`pg_advisory_xact_lock\(hashtextextended\('org:' \|\| \$1`).WithArgs("org-1").
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(`SELECT user_id::text, COALESCE\(organization_id::text[\s\S]*FOR KEY SHARE`).WithArgs("mailbox-1").
		WillReturnRows(pgxmock.NewRows([]string{"user_id", "organization_id"}).AddRow("member-1", "org-1"))
	mock.ExpectRollback()

	tx, err := mock.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	scope, err := LockMailboxStorageForUserTransfer(t.Context(), tx, "mailbox-1", "member-1")
	if err != nil {
		t.Fatalf("LockMailboxStorageForUserTransfer() error = %v", err)
	}
	if scope.UserID != "member-1" || scope.OrganizationID != "org-1" {
		t.Fatalf("scope = %+v", scope)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestOrganizationStorageRequiresSubscription(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()
	mock.ExpectBegin()
	mock.ExpectQuery(`FROM subscriptions s`).WithArgs("org-1").WillReturnError(pgx.ErrNoRows)
	mock.ExpectRollback()

	tx, err := mock.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	err = CheckAdditionalForScopeLocked(t.Context(), tx, StorageScope{OrganizationID: "org-1"}, 0)
	if !errors.Is(err, ErrOrganizationPlanInactive) || !errors.Is(err, ErrStorageQuotaExceeded) {
		t.Fatalf("error = %v, want inactive plan and storage quota sentinels", err)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestLockAndCheckOrganizationMailboxCreationHardBoundary(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()
	mock.ExpectBegin()
	mock.ExpectExec(`pg_advisory_xact_lock\(hashtextextended\('org:' \|\| \$1`).WithArgs("org-1").
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(`FROM subscriptions s`).WithArgs("org-1").
		WillReturnRows(pgxmock.NewRows([]string{"max_mailboxes", "storage_mb", "send_per_day"}).AddRow(2, 1024, 100))
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM mailboxes WHERE organization_id=\$1`).WithArgs("org-1").
		WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(2))
	mock.ExpectRollback()

	tx, err := mock.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	check, err := LockAndCheckOrganizationMailboxCreation(t.Context(), tx, "org-1")
	if !errors.Is(err, ErrOrganizationMailboxQuotaExceeded) {
		t.Fatalf("error = %v, want ErrOrganizationMailboxQuotaExceeded", err)
	}
	if check.Count != 2 || check.Limit != 2 || check.StorageMB != 1024 {
		t.Fatalf("check = %+v", check)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
