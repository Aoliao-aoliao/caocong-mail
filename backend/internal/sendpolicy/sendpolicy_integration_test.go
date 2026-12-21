package sendpolicy

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func openSendPolicyIntegrationDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := pgxpool.New(t.Context(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Ping(t.Context()); err != nil {
		db.Close()
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	return db
}

func TestDailyRecipientReservationIsAtomicAndRefundable(t *testing.T) {
	ctx := context.Background()
	db := openSendPolicyIntegrationDB(t)

	suffix := uuid.NewString()
	username := "quota_" + suffix[:12]
	domainName := suffix + ".example.test"
	var userID, domainID, mailboxID string
	if err := db.QueryRow(ctx, `
		INSERT INTO users (username, provider, quota_send_per_day_override)
		VALUES ($1,'local',2) RETURNING id::text
	`, username).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, userID)
		_, _ = db.Exec(context.Background(), `DELETE FROM domains WHERE id=$1`, domainID)
	})
	if err := db.QueryRow(ctx, `
		INSERT INTO domains (domain, is_active, energy_free)
		VALUES ($1,true,true) RETURNING id::text
	`, domainName).Scan(&domainID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `
		INSERT INTO mailboxes (user_id, domain_id, local_part, address)
		VALUES ($1,$2,'sender',$3) RETURNING id::text
	`, userID, domainID, "sender@"+domainName).Scan(&mailboxID); err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	type result struct {
		reservation *SendReservation
		err         error
	}
	results := make(chan result, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			reservation, _, err := ReserveSendEnergy(ctx, db, userID, mailboxID, 2, false)
			results <- result{reservation: reservation, err: err}
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	var winner *SendReservation
	var successes, rejected int
	for result := range results {
		switch {
		case result.err == nil:
			successes++
			winner = result.reservation
		case errors.Is(result.err, ErrQuotaExceeded):
			rejected++
		default:
			t.Fatalf("unexpected reserve error: %v", result.err)
		}
	}
	if successes != 1 || rejected != 1 {
		t.Fatalf("successes=%d rejected=%d, want 1 and 1", successes, rejected)
	}

	if err := FinalizeSendReservation(ctx, db, winner, 1); err != nil {
		t.Fatal(err)
	}
	if got := SentToday(ctx, db, userID); got != 1 {
		t.Fatalf("SentToday=%d, want 1 after one failed recipient", got)
	}
	// Finalization is idempotent: a retry with a different count cannot release
	// quota or refund a second time.
	if err := FinalizeSendReservation(ctx, db, winner, 0); err != nil {
		t.Fatal(err)
	}
	if got := SentToday(ctx, db, userID); got != 1 {
		t.Fatalf("SentToday=%d after repeated finalize, want 1", got)
	}

	last, _, err := ReserveSendEnergy(ctx, db, userID, mailboxID, 1, false)
	if err != nil {
		t.Fatalf("released quota was not reusable: %v", err)
	}
	if err := FinalizeSendReservation(ctx, db, last, 0); err != nil {
		t.Fatal(err)
	}
}

type organizationSendFixture struct {
	organizationID string
	planID         string
	domainID       string
	userIDs        [2]string
	mailboxIDs     [2]string
}

func createOrganizationSendFixture(t *testing.T, db *pgxpool.Pool, sendPerDay int) organizationSendFixture {
	t.Helper()
	ctx := t.Context()
	suffix := uuid.NewString()
	f := organizationSendFixture{}
	for i := range f.userIDs {
		if err := db.QueryRow(ctx, `
			INSERT INTO users (username, provider, is_active, quota_send_per_day_override)
			VALUES ($1, 'local', true, 1) RETURNING id::text
		`, "org-send-user-"+suffix+string(rune('a'+i))).Scan(&f.userIDs[i]); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.QueryRow(ctx, `
		INSERT INTO organizations (name, owner_user_id, status)
		VALUES ($1, $2, 'active') RETURNING id::text
	`, "org-send-"+suffix, f.userIDs[0]).Scan(&f.organizationID); err != nil {
		t.Fatal(err)
	}
	for i, userID := range f.userIDs {
		role := "member"
		if i == 0 {
			role = "owner"
		}
		if _, err := db.Exec(ctx, `
			INSERT INTO org_members (org_id, user_id, nodeloc_username, role, status, activated_at)
			VALUES ($1, $2, $3, $4, 'active', NOW())
		`, f.organizationID, userID, "org-send-member-"+suffix+string(rune('a'+i)), role); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.QueryRow(ctx, `
		INSERT INTO plans (name, scope, period_days, max_domains, max_mailboxes, storage_mb, send_per_day, is_active)
		VALUES ($1, 'business', 30, 1, 10, 1024, $2, true) RETURNING id::text
	`, "org-send-plan-"+suffix, sendPerDay).Scan(&f.planID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `
		INSERT INTO subscriptions (org_id, plan_id, status, expires_at)
		VALUES ($1, $2, 'active', NOW() + INTERVAL '1 day')
	`, f.organizationID, f.planID); err != nil {
		t.Fatal(err)
	}
	domainName := "org-send-" + suffix + ".example.test"
	if err := db.QueryRow(ctx, `
		INSERT INTO domains (domain, is_active, energy_free, organization_id, verification_status, verified_at)
		VALUES ($1, true, false, $2, 'verified', NOW()) RETURNING id::text
	`, domainName, f.organizationID).Scan(&f.domainID); err != nil {
		t.Fatal(err)
	}
	for i, userID := range f.userIDs {
		if err := db.QueryRow(ctx, `
			INSERT INTO mailboxes (user_id, domain_id, organization_id, local_part, address)
			VALUES ($1, $2, $3, $4, $5) RETURNING id::text
		`, userID, f.domainID, f.organizationID, "sender"+string(rune('a'+i)), "sender"+string(rune('a'+i))+"@"+domainName).Scan(&f.mailboxIDs[i]); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `DELETE FROM organizations WHERE id=$1`, f.organizationID)
		_, _ = db.Exec(context.Background(), `DELETE FROM plans WHERE id=$1`, f.planID)
		for _, userID := range f.userIDs {
			_, _ = db.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, userID)
		}
	})
	return f
}

func TestOrganizationReservationIsAtomicRefundableAndPersonalQuotaIsolated(t *testing.T) {
	db := openSendPolicyIntegrationDB(t)
	ctx := context.Background()
	f := createOrganizationSendFixture(t, db, 3)

	start := make(chan struct{})
	type result struct {
		reservation *SendReservation
		err         error
	}
	results := make(chan result, 2)
	var wg sync.WaitGroup
	for i := range f.userIDs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			reservation, _, err := ReserveSendEnergy(ctx, db, f.userIDs[i], f.mailboxIDs[i], 2, false)
			results <- result{reservation: reservation, err: err}
		}(i)
	}
	close(start)
	wg.Wait()
	close(results)

	var winner *SendReservation
	succeeded, rejected := 0, 0
	for result := range results {
		switch {
		case result.err == nil:
			succeeded++
			winner = result.reservation
		case errors.Is(result.err, ErrQuotaExceeded):
			rejected++
		default:
			t.Fatalf("unexpected reserve error: %v", result.err)
		}
	}
	if succeeded != 1 || rejected != 1 {
		t.Fatalf("organization reservations: succeeded=%d rejected=%d, want 1/1", succeeded, rejected)
	}
	if winner == nil || winner.OrganizationID != f.organizationID {
		t.Fatalf("reservation = %+v, want organization %s", winner, f.organizationID)
	}
	if got := OrganizationSentToday(ctx, db, f.organizationID); got != 2 {
		t.Fatalf("organization usage after reserve = %d, want 2", got)
	}
	for _, userID := range f.userIDs {
		if got := SentToday(ctx, db, userID); got != 0 {
			t.Fatalf("personal usage for %s = %d, want 0", userID, got)
		}
	}

	// One failed recipient is released. A retry of finalization cannot release
	// it twice.
	if err := FinalizeSendReservation(ctx, db, winner, 1); err != nil {
		t.Fatal(err)
	}
	if err := FinalizeSendReservation(ctx, db, winner, 0); err != nil {
		t.Fatal(err)
	}
	if got := OrganizationSentToday(ctx, db, f.organizationID); got != 1 {
		t.Fatalf("organization usage after idempotent finalize = %d, want 1", got)
	}

	// Reserving exactly the remaining two slots is allowed; the next recipient
	// is rejected at the hard boundary.
	last, _, err := ReserveSendEnergy(ctx, db, f.userIDs[0], f.mailboxIDs[0], 2, false)
	if err != nil {
		t.Fatalf("exact-boundary reserve: %v", err)
	}
	if got := OrganizationSentToday(ctx, db, f.organizationID); got != 3 {
		t.Fatalf("organization usage at boundary = %d, want 3", got)
	}
	if _, _, err := ReserveSendEnergy(ctx, db, f.userIDs[1], f.mailboxIDs[1], 1, false); !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("reserve past boundary error = %v, want ErrQuotaExceeded", err)
	}
	if err := FinalizeSendReservation(ctx, db, last, 0); err != nil {
		t.Fatal(err)
	}
	if got := OrganizationSentToday(ctx, db, f.organizationID); got != 1 {
		t.Fatalf("organization usage after full rollback = %d, want 1", got)
	}
}

func TestOrganizationZeroSendLimitIsUnlimited(t *testing.T) {
	db := openSendPolicyIntegrationDB(t)
	ctx := context.Background()
	f := createOrganizationSendFixture(t, db, 0)

	reservation, _, err := ReserveSendEnergy(ctx, db, f.userIDs[0], f.mailboxIDs[0], 10001, false)
	if err != nil {
		t.Fatalf("unlimited organization reserve: %v", err)
	}
	if err := FinalizeSendReservation(ctx, db, reservation, 10001); err != nil {
		t.Fatal(err)
	}
	if got := OrganizationSentToday(ctx, db, f.organizationID); got != 10001 {
		t.Fatalf("organization usage = %d, want 10001", got)
	}
	if got := SentToday(ctx, db, f.userIDs[0]); got != 0 {
		t.Fatalf("personal usage = %d, want 0", got)
	}
}

func TestOrganizationSendRequiresCurrentBusinessPlan(t *testing.T) {
	db := openSendPolicyIntegrationDB(t)
	ctx := context.Background()
	f := createOrganizationSendFixture(t, db, 10)
	if _, err := db.Exec(ctx, `UPDATE subscriptions SET status='expired', expires_at=NOW()-INTERVAL '1 day' WHERE org_id=$1`, f.organizationID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `UPDATE organizations SET status='expired' WHERE id=$1`, f.organizationID); err != nil {
		t.Fatal(err)
	}

	if _, _, err := ReserveSendEnergy(ctx, db, f.userIDs[0], f.mailboxIDs[0], 1, true); !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("expired organization reserve error = %v, want ErrQuotaExceeded", err)
	}
	if got := OrganizationSentToday(ctx, db, f.organizationID); got != 0 {
		t.Fatalf("expired organization usage = %d, want 0", got)
	}
}
