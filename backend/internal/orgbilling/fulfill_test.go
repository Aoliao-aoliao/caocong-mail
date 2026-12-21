package orgbilling

import (
	"regexp"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"
)

func TestGrantSubscriptionSerializesPerSubscriber(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()

	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(`SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`)).
		WithArgs("subscription:user:user-1").
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(`SELECT id::text FROM subscriptions[\s\S]*user_id=\$1[\s\S]*FOR UPDATE`).
		WithArgs("user-1").
		WillReturnError(pgx.ErrNoRows)
	mock.ExpectExec(`INSERT INTO subscriptions \(user_id, plan_id, status, expires_at\)`).
		WithArgs("user-1", "plan-1", "30").
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectRollback()

	tx, err := mock.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := GrantSubscription(t.Context(), tx, Subscriber{UserID: "user-1"}, "plan-1", 30); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestGrantSubscriptionRejectsAmbiguousOwner(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()
	mock.ExpectBegin()
	tx, err := mock.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, owner := range []Subscriber{{}, {OrgID: "org-1", UserID: "user-1"}} {
		if err := GrantSubscription(t.Context(), tx, owner, "plan-1", 30); err == nil {
			t.Fatalf("owner %+v should be rejected", owner)
		}
	}
	mock.ExpectRollback()
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
