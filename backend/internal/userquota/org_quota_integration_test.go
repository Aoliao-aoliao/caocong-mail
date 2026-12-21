package userquota

// These concurrency checks require an isolated migrated PostgreSQL database.
// The normal unit suite skips them unless TEST_DATABASE_URL is explicitly set.

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type organizationQuotaFixture struct {
	userID, organizationID, planID, domainID, mailboxID string
}

func newOrganizationQuotaTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	db, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if err := db.Ping(t.Context()); err != nil {
		db.Close()
		t.Fatalf("ping: %v", err)
	}
	t.Cleanup(db.Close)
	return db
}

func createOrganizationQuotaFixture(t *testing.T, db *pgxpool.Pool, storageMB, maxMailboxes int) organizationQuotaFixture {
	t.Helper()
	ctx := t.Context()
	var f organizationQuotaFixture
	if err := db.QueryRow(ctx, `
		INSERT INTO users (username, provider, is_active)
		VALUES ($1, 'local', true)
		RETURNING id::text
	`, "org-quota-user-"+uuid.NewString()).Scan(&f.userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if err := db.QueryRow(ctx, `
		INSERT INTO organizations (name, owner_user_id, status)
		VALUES ($1, $2, 'active')
		RETURNING id::text
	`, "quota-org-"+uuid.NewString(), f.userID).Scan(&f.organizationID); err != nil {
		t.Fatalf("insert organization: %v", err)
	}
	if _, err := db.Exec(ctx, `
		INSERT INTO org_members (org_id, user_id, nodeloc_username, role, status, activated_at)
		VALUES ($1, $2, $3, 'owner', 'active', NOW())
	`, f.organizationID, f.userID, "quota-member-"+uuid.NewString()); err != nil {
		t.Fatalf("insert organization member: %v", err)
	}
	if err := db.QueryRow(ctx, `
		INSERT INTO plans (name, scope, period_days, max_domains, max_mailboxes, storage_mb, send_per_day, is_active)
		VALUES ($1, 'business', 30, 1, $2, $3, 100, true)
		RETURNING id::text
	`, "quota-plan-"+uuid.NewString(), maxMailboxes, storageMB).Scan(&f.planID); err != nil {
		t.Fatalf("insert plan: %v", err)
	}
	if _, err := db.Exec(ctx, `
		INSERT INTO subscriptions (org_id, plan_id, status, expires_at)
		VALUES ($1, $2, 'active', NOW() + INTERVAL '1 day')
	`, f.organizationID, f.planID); err != nil {
		t.Fatalf("insert subscription: %v", err)
	}
	if err := db.QueryRow(ctx, `
		INSERT INTO domains (domain, is_active, organization_id, verification_status, verified_at)
		VALUES ($1, true, $2, 'verified', NOW())
		RETURNING id::text
	`, "org-quota-"+uuid.NewString()+".example", f.organizationID).Scan(&f.domainID); err != nil {
		t.Fatalf("insert domain: %v", err)
	}
	if err := db.QueryRow(ctx, `
		INSERT INTO mailboxes (user_id, domain_id, organization_id, local_part, address)
		VALUES ($1, $2, $3, 'quota', $4)
		RETURNING id::text
	`, f.userID, f.domainID, f.organizationID, "quota-"+uuid.NewString()+"@example.test").Scan(&f.mailboxID); err != nil {
		t.Fatalf("insert mailbox: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `DELETE FROM organizations WHERE id=$1`, f.organizationID)
		_, _ = db.Exec(context.Background(), `DELETE FROM plans WHERE id=$1`, f.planID)
		_, _ = db.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, f.userID)
	})
	return f
}

func TestConcurrentOrganizationStorageWritesCannotCrossLimit(t *testing.T) {
	db := newOrganizationQuotaTestDB(t)
	f := createOrganizationQuotaFixture(t, db, 1, 10)

	start := make(chan struct{})
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			tx, err := db.Begin(ctx)
			if err == nil {
				_, err = LockMailboxAndCheckAdditional(ctx, tx, f.mailboxID, 700*1024)
			}
			if err == nil {
				_, err = tx.Exec(ctx, `
					INSERT INTO mails (mailbox_id, from_addr, to_addrs, subject, size_bytes)
					VALUES ($1, 'sender@example.test', ARRAY['recipient@example.test'], 'quota race', $2)
				`, f.mailboxID, 700*1024)
			}
			if err == nil {
				err = tx.Commit(ctx)
			} else if tx != nil {
				_ = tx.Rollback(ctx)
			}
			errs <- err
		}()
	}
	close(start)
	wg.Wait()
	close(errs)

	succeeded, rejected := 0, 0
	for err := range errs {
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, ErrStorageQuotaExceeded):
			rejected++
		default:
			t.Fatalf("unexpected writer error: %v", err)
		}
	}
	if succeeded != 1 || rejected != 1 {
		t.Fatalf("writes: succeeded=%d rejected=%d, want 1/1", succeeded, rejected)
	}
	used, err := OrganizationUsedBytes(t.Context(), db, f.organizationID)
	if err != nil {
		t.Fatal(err)
	}
	if used != 700*1024 {
		t.Fatalf("organization used bytes = %d, want %d", used, 700*1024)
	}
}

func TestConcurrentOrganizationStorageReservationsCannotCrossLimit(t *testing.T) {
	db := newOrganizationQuotaTestDB(t)
	f := createOrganizationQuotaFixture(t, db, 1, 10)

	start := make(chan struct{})
	reservations := make(chan *StorageReservation, 2)
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			reservation, err := ReserveMailboxStorage(ctx, db, f.mailboxID, 700*1024)
			reservations <- reservation
			errs <- err
		}()
	}
	close(start)
	wg.Wait()
	close(reservations)
	close(errs)

	succeeded, rejected := 0, 0
	for err := range errs {
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, ErrStorageQuotaExceeded):
			rejected++
		default:
			t.Fatalf("unexpected reservation error: %v", err)
		}
	}
	if succeeded != 1 || rejected != 1 {
		t.Fatalf("reservations: succeeded=%d rejected=%d, want 1/1", succeeded, rejected)
	}
	for reservation := range reservations {
		if reservation != nil {
			if err := ReleaseStorageReservation(t.Context(), db, reservation); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestOrganizationStorageReservationConsumedWithStoredBytes(t *testing.T) {
	db := newOrganizationQuotaTestDB(t)
	f := createOrganizationQuotaFixture(t, db, 1, 10)
	reservation, err := ReserveMailboxStorage(t.Context(), db, f.mailboxID, 700*1024)
	if err != nil {
		t.Fatal(err)
	}
	used, err := OrganizationUsedBytes(t.Context(), db, f.organizationID)
	if err != nil {
		t.Fatal(err)
	}
	if used != 700*1024 {
		t.Fatalf("reserved organization bytes = %d, want %d", used, 700*1024)
	}

	tx, err := db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(t.Context())
	if err := LockAndConsumeStorageReservation(t.Context(), tx, reservation, 700*1024); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(t.Context(), `
		INSERT INTO mails (mailbox_id, from_addr, subject, size_bytes)
		VALUES ($1, 'sender@example.test', 'reserved sent copy', $2)
	`, f.mailboxID, 700*1024); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}

	used, err = OrganizationUsedBytes(t.Context(), db, f.organizationID)
	if err != nil {
		t.Fatal(err)
	}
	if used != 700*1024 {
		t.Fatalf("stored organization bytes = %d, want %d", used, 700*1024)
	}
	var reservationCount int
	if err := db.QueryRow(t.Context(), `SELECT COUNT(*) FROM storage_quota_reservations WHERE id=$1`, reservation.ID).Scan(&reservationCount); err != nil {
		t.Fatal(err)
	}
	if reservationCount != 0 {
		t.Fatalf("reservation count = %d, want 0", reservationCount)
	}
}

func TestOrganizationTrashStillConsumesPhysicalStorageQuota(t *testing.T) {
	db := newOrganizationQuotaTestDB(t)
	f := createOrganizationQuotaFixture(t, db, 1, 10)
	if _, err := db.Exec(t.Context(), `
		INSERT INTO mails (mailbox_id, from_addr, subject, size_bytes, is_deleted)
		VALUES ($1, 'sender@example.test', 'stored in trash', $2, true)
	`, f.mailboxID, 900*1024); err != nil {
		t.Fatal(err)
	}

	tx, err := db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(t.Context())
	_, err = LockMailboxAndCheckAdditional(t.Context(), tx, f.mailboxID, 200*1024)
	if !errors.Is(err, ErrStorageQuotaExceeded) {
		t.Fatalf("error = %v, want ErrStorageQuotaExceeded", err)
	}
}
