package auth

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"
	"golang.org/x/crypto/bcrypt"
)

func TestConsumeEmailCodeAtomicallyMarksCodeUsed(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()

	code := "123456"
	hash, err := bcrypt.GenerateFromPassword([]byte(code), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("GenerateFromPassword() error = %v", err)
	}
	codeID := uuid.New()
	userID := uuid.New()
	payload := []byte(`{"username":"alice"}`)
	svc := &Service{db: mock}

	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).
		WithArgs(PurposeReset + ":alice@example.com").
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(`FROM auth_email_codes[\s\S]*FOR UPDATE`).
		WithArgs(PurposeReset, "alice@example.com").
		WillReturnRows(pgxmock.NewRows([]string{"id", "code_hash", "payload", "attempts", "expires_at", "user_id"}).
			AddRow(codeID, string(hash), payload, 0, time.Now().Add(time.Minute), userID))
	mock.ExpectExec(`UPDATE auth_email_codes SET consumed_at = NOW\(\) WHERE id = \$1 AND consumed_at IS NULL`).
		WithArgs(codeID).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectCommit()

	gotPayload, gotUserID, err := svc.consumeEmailCode(t.Context(), PurposeReset, "Alice@Example.com", code)
	if err != nil {
		t.Fatalf("consumeEmailCode() error = %v", err)
	}
	if string(gotPayload) != string(payload) || gotUserID != userID {
		t.Fatalf("result = (%s, %s), want (%s, %s)", gotPayload, gotUserID, payload, userID)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}

func TestConsumeEmailCodeRejectsLostAtomicUpdate(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()

	code := "123456"
	hash, _ := bcrypt.GenerateFromPassword([]byte(code), bcrypt.MinCost)
	codeID := uuid.New()
	svc := &Service{db: mock}
	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).
		WithArgs(PurposeReset + ":alice@example.com").
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(`FROM auth_email_codes[\s\S]*FOR UPDATE`).
		WithArgs(PurposeReset, "alice@example.com").
		WillReturnRows(pgxmock.NewRows([]string{"id", "code_hash", "payload", "attempts", "expires_at", "user_id"}).
			AddRow(codeID, string(hash), []byte{}, 0, time.Now().Add(time.Minute), uuid.Nil))
	mock.ExpectExec(`UPDATE auth_email_codes SET consumed_at = NOW\(\) WHERE id = \$1 AND consumed_at IS NULL`).
		WithArgs(codeID).WillReturnResult(pgxmock.NewResult("UPDATE", 0))
	mock.ExpectRollback()

	_, _, err = svc.consumeEmailCode(t.Context(), PurposeReset, "alice@example.com", code)
	if err != ErrInvalidCode {
		t.Fatalf("consumeEmailCode() error = %v, want ErrInvalidCode", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}

func expectDefaultEmailCodeSettings(mock pgxmock.PgxPoolIface) {
	for _, key := range []string{"email_code_ttl_minutes", "email_code_resend_seconds", "email_code_daily_limit"} {
		mock.ExpectQuery(`SELECT value::text FROM settings WHERE key=\$1`).
			WithArgs(key).WillReturnError(errors.New("setting not configured"))
	}
}

func TestStartEmailBindSerializesAndScopesIssuingByUser(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()

	userID := uuid.New()
	svc := &Service{db: mock}
	mock.ExpectQuery(`SELECT EXISTS\(SELECT 1 FROM users`).
		WithArgs("candidate@example.com").
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(false))
	expectDefaultEmailCodeSettings(mock)
	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).
		WithArgs(PurposeBindEmail + ":user:" + userID.String()).
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(`SELECT created_at FROM auth_email_codes[\s\S]*purpose = \$1 AND user_id = \$2`).
		WithArgs(PurposeBindEmail, userID).WillReturnError(pgx.ErrNoRows)
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM auth_email_codes[\s\S]*purpose = \$1 AND user_id = \$2`).
		WithArgs(PurposeBindEmail, userID).
		WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectExec(`UPDATE auth_email_codes SET consumed_at = NOW\(\)[\s\S]*purpose = \$1 AND user_id = \$2`).
		WithArgs(PurposeBindEmail, userID).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectExec(`INSERT INTO auth_email_codes`).
		WithArgs(PurposeBindEmail, "candidate@example.com", pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), "900 seconds", "127.0.0.1").
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectCommit()
	mock.ExpectExec(`DELETE FROM auth_email_codes WHERE expires_at`).
		WillReturnResult(pgxmock.NewResult("DELETE", 0))

	code, ttl, err := svc.StartEmailBind(t.Context(), userID, "candidate@example.com", "127.0.0.1")
	if err != nil {
		t.Fatalf("StartEmailBind() error = %v", err)
	}
	if len(code) != 6 || ttl != 15*time.Minute {
		t.Fatalf("StartEmailBind() = (%q, %v), want a six-digit code with 15m TTL", code, ttl)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}

func TestCancelIssuedEmailCodeDeletesOnlyMatchingCodeInUserScope(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()

	const code = "123456"
	hash, _ := bcrypt.GenerateFromPassword([]byte(code), bcrypt.MinCost)
	codeID := uuid.New()
	userID := uuid.New()
	svc := &Service{db: mock}
	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).
		WithArgs(PurposeBindEmail + ":user:" + userID.String()).
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(`SELECT id, code_hash FROM auth_email_codes[\s\S]*purpose = \$1 AND email = \$2 AND user_id = \$3[\s\S]*FOR UPDATE`).
		WithArgs(PurposeBindEmail, "candidate@example.com", userID).
		WillReturnRows(pgxmock.NewRows([]string{"id", "code_hash"}).AddRow(codeID, string(hash)))
	mock.ExpectExec(`DELETE FROM auth_email_codes WHERE id = \$1 AND consumed_at IS NULL`).
		WithArgs(codeID).WillReturnResult(pgxmock.NewResult("DELETE", 1))
	mock.ExpectCommit()

	if err := svc.CancelIssuedEmailCode(t.Context(), PurposeBindEmail, "candidate@example.com", userID, code); err != nil {
		t.Fatalf("CancelIssuedEmailCode() error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}

func TestCancelIssuedEmailCodeKeepsNewerDifferentCode(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()

	newerHash, _ := bcrypt.GenerateFromPassword([]byte("654321"), bcrypt.MinCost)
	userID := uuid.New()
	svc := &Service{db: mock}
	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).
		WithArgs(PurposeBindEmail + ":user:" + userID.String()).
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(`SELECT id, code_hash FROM auth_email_codes[\s\S]*user_id = \$3[\s\S]*FOR UPDATE`).
		WithArgs(PurposeBindEmail, "candidate@example.com", userID).
		WillReturnRows(pgxmock.NewRows([]string{"id", "code_hash"}).AddRow(uuid.New(), string(newerHash)))
	mock.ExpectRollback()

	err = svc.CancelIssuedEmailCode(t.Context(), PurposeBindEmail, "candidate@example.com", userID, "123456")
	if !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("CancelIssuedEmailCode() error = %v, want ErrInvalidCode", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}

func TestCompleteEmailBindScopesCodeAndInvalidatesResetCodesAtomically(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()

	code := "123456"
	hash, _ := bcrypt.GenerateFromPassword([]byte(code), bcrypt.MinCost)
	codeID := uuid.New()
	userID := uuid.New()
	svc := &Service{db: mock}

	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).
		WithArgs(PurposeBindEmail + ":user:" + userID.String()).
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(`SELECT COALESCE\(provider, 'local'\), is_active[\s\S]*FOR UPDATE`).
		WithArgs(userID).WillReturnRows(pgxmock.NewRows([]string{"provider", "is_active"}).AddRow("local", true))
	mock.ExpectQuery(`SELECT EXISTS\([\s\S]*lower\(btrim\(email\)\) = \$1[\s\S]*id <> \$2`).
		WithArgs("candidate@example.com", userID).
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectQuery(`FROM auth_email_codes[\s\S]*purpose = \$1 AND email = \$2 AND user_id = \$3[\s\S]*FOR UPDATE`).
		WithArgs(PurposeBindEmail, "candidate@example.com", userID).
		WillReturnRows(pgxmock.NewRows([]string{"id", "code_hash", "payload", "attempts", "expires_at", "user_id"}).
			AddRow(codeID, string(hash), []byte{}, 0, time.Now().Add(time.Minute), userID))
	mock.ExpectExec(`UPDATE auth_email_codes SET consumed_at = NOW\(\) WHERE id = \$1`).
		WithArgs(codeID).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectExec(`UPDATE users[\s\S]*WHERE id = \$2 AND provider = 'local' AND is_active`).
		WithArgs("candidate@example.com", userID).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectExec(`UPDATE auth_email_codes SET consumed_at = NOW\(\)[\s\S]*purpose = \$1 AND user_id = \$2`).
		WithArgs(PurposeReset, userID).WillReturnResult(pgxmock.NewResult("UPDATE", 2))
	mock.ExpectCommit()

	if err := svc.CompleteEmailBind(t.Context(), userID, "candidate@example.com", code); err != nil {
		t.Fatalf("CompleteEmailBind() error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}

func TestCompleteEmailBindRollsBackConsumedCodeWhenUserUpdateFails(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()

	code := "123456"
	hash, _ := bcrypt.GenerateFromPassword([]byte(code), bcrypt.MinCost)
	codeID := uuid.New()
	userID := uuid.New()
	updateErr := errors.New("update failed")
	svc := &Service{db: mock}

	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).
		WithArgs(PurposeBindEmail + ":user:" + userID.String()).
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(`SELECT COALESCE\(provider, 'local'\), is_active[\s\S]*FOR UPDATE`).
		WithArgs(userID).WillReturnRows(pgxmock.NewRows([]string{"provider", "is_active"}).AddRow("local", true))
	mock.ExpectQuery(`SELECT EXISTS\(`).
		WithArgs("candidate@example.com", userID).
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectQuery(`FROM auth_email_codes[\s\S]*user_id = \$3[\s\S]*FOR UPDATE`).
		WithArgs(PurposeBindEmail, "candidate@example.com", userID).
		WillReturnRows(pgxmock.NewRows([]string{"id", "code_hash", "payload", "attempts", "expires_at", "user_id"}).
			AddRow(codeID, string(hash), []byte{}, 0, time.Now().Add(time.Minute), userID))
	mock.ExpectExec(`UPDATE auth_email_codes SET consumed_at = NOW\(\) WHERE id = \$1`).
		WithArgs(codeID).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectExec(`UPDATE users[\s\S]*WHERE id = \$2`).
		WithArgs("candidate@example.com", userID).WillReturnError(updateErr)
	mock.ExpectRollback()

	err = svc.CompleteEmailBind(t.Context(), userID, "candidate@example.com", code)
	if !errors.Is(err, updateErr) {
		t.Fatalf("CompleteEmailBind() error = %v, want update failure", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}

func TestCompleteEmailBindCannotConsumeAnotherUsersCode(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()

	userID := uuid.New()
	svc := &Service{db: mock}
	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).
		WithArgs(PurposeBindEmail + ":user:" + userID.String()).
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(`SELECT COALESCE\(provider, 'local'\), is_active[\s\S]*FOR UPDATE`).
		WithArgs(userID).WillReturnRows(pgxmock.NewRows([]string{"provider", "is_active"}).AddRow("local", true))
	mock.ExpectQuery(`SELECT EXISTS\(`).
		WithArgs("candidate@example.com", userID).
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectQuery(`FROM auth_email_codes[\s\S]*user_id = \$3[\s\S]*FOR UPDATE`).
		WithArgs(PurposeBindEmail, "candidate@example.com", userID).WillReturnError(pgx.ErrNoRows)
	mock.ExpectRollback()

	err = svc.CompleteEmailBind(t.Context(), userID, "candidate@example.com", "123456")
	if !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("CompleteEmailBind() error = %v, want ErrInvalidCode", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}

func TestCompletePasswordResetRejectsCodeForPreviousRecoveryEmail(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()

	userID := uuid.New()
	svc := &Service{db: mock}
	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).
		WithArgs(PurposeReset + ":old@example.com").
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(`SELECT user_id FROM auth_email_codes`).
		WithArgs(PurposeReset, "old@example.com").
		WillReturnRows(pgxmock.NewRows([]string{"user_id"}).AddRow(userID))
	mock.ExpectQuery(`SELECT COALESCE\(email, ''\), email_verified[\s\S]*FOR UPDATE`).
		WithArgs(userID).
		WillReturnRows(pgxmock.NewRows([]string{"email", "email_verified", "provider", "is_active"}).
			AddRow("new@example.com", true, "local", true))
	mock.ExpectRollback()

	err = svc.CompletePasswordReset(t.Context(), "old@example.com", "123456", "new-password")
	if !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("CompletePasswordReset() error = %v, want ErrInvalidCode", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}

func TestCompletePasswordResetDoesNotRevealExpiredVersusMissingCode(t *testing.T) {
	for _, tc := range []struct {
		name    string
		expired bool
	}{
		{name: "missing"},
		{name: "expired", expired: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock, err := pgxmock.NewPool()
			if err != nil {
				t.Fatalf("pgxmock.NewPool() error = %v", err)
			}
			defer mock.Close()

			const email = "alice@example.com"
			const code = "123456"
			svc := &Service{db: mock}
			mock.ExpectBegin()
			mock.ExpectExec(`SELECT pg_advisory_xact_lock`).
				WithArgs(PurposeReset + ":" + email).
				WillReturnResult(pgxmock.NewResult("SELECT", 1))
			if !tc.expired {
				mock.ExpectQuery(`SELECT user_id FROM auth_email_codes`).
					WithArgs(PurposeReset, email).WillReturnError(pgx.ErrNoRows)
				mock.ExpectRollback()
			} else {
				userID := uuid.New()
				codeID := uuid.New()
				codeHash, _ := bcrypt.GenerateFromPassword([]byte(code), bcrypt.MinCost)
				mock.ExpectQuery(`SELECT user_id FROM auth_email_codes`).
					WithArgs(PurposeReset, email).
					WillReturnRows(pgxmock.NewRows([]string{"user_id"}).AddRow(userID))
				mock.ExpectQuery(`SELECT COALESCE\(email, ''\), email_verified[\s\S]*FOR UPDATE`).
					WithArgs(userID).
					WillReturnRows(pgxmock.NewRows([]string{"email", "email_verified", "provider", "is_active"}).
						AddRow(email, true, "local", true))
				mock.ExpectQuery(`FROM auth_email_codes[\s\S]*user_id = \$3[\s\S]*FOR UPDATE`).
					WithArgs(PurposeReset, email, userID).
					WillReturnRows(pgxmock.NewRows([]string{"id", "code_hash", "payload", "attempts", "expires_at", "user_id"}).
						AddRow(codeID, string(codeHash), []byte{}, 0, time.Now().Add(-time.Minute), userID))
				mock.ExpectExec(`UPDATE auth_email_codes SET consumed_at = NOW\(\) WHERE id = \$1`).
					WithArgs(codeID).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
				mock.ExpectCommit()
			}

			err = svc.CompletePasswordReset(t.Context(), email, code, "new-password")
			if !errors.Is(err, ErrInvalidCode) {
				t.Fatalf("CompletePasswordReset() error = %v, want ErrInvalidCode", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("database expectations were not met: %v", err)
			}
		})
	}
}
