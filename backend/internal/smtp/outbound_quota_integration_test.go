package smtp

// PostgreSQL integration tests for send-channel quota reservation. They are
// skipped unless TEST_DATABASE_URL points at a database with all migrations,
// including 052_send_channel_quota_reservations.sql, applied.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func newOutboundQuotaTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	db, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if err := db.Ping(context.Background()); err != nil {
		db.Close()
		t.Fatalf("ping: %v", err)
	}
	t.Cleanup(db.Close)
	return db
}

func insertQuotaTestChannel(t *testing.T, db *pgxpool.Pool, domain string, hourlyLimit, dailyLimit, hourlySent, dailySent int, hourResetAt, dayResetAt time.Time) string {
	t.Helper()
	var id string
	err := db.QueryRow(context.Background(), `
		INSERT INTO send_channels
		    (name, host, port, from_domain, priority, hourly_limit, daily_limit,
		     hourly_sent, daily_sent, hour_reset_at, day_reset_at, is_enabled)
		VALUES ($1, '127.0.0.1', 2525, $2, 0, $3, $4, $5, $6, $7, $8, true)
		RETURNING id::text
	`, "quota-test-"+uuid.NewString(), domain, hourlyLimit, dailyLimit, hourlySent, dailySent, hourResetAt, dayResetAt).Scan(&id)
	if err != nil {
		t.Fatalf("insert send channel: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `DELETE FROM send_channels WHERE id=$1`, id)
	})
	return id
}

func TestSendChannelQuotaRejectsWholeBatchAtBoundary(t *testing.T) {
	db := newOutboundQuotaTestDB(t)
	ctx := context.Background()
	domain := "quota-" + uuid.NewString() + ".example"
	now := time.Now()
	channelID := insertQuotaTestChannel(t, db, domain, 5, 100, 4, 4, now, now)
	scope := &sendChannelScope{FromDomain: domain}

	if _, err := reserveSendChannelQuota(ctx, db, channelID, 2, scope); !errors.Is(err, errSendChannelUnavailable) {
		t.Fatalf("two-recipient overflow error = %v, want unavailable", err)
	}
	var hourlySent, dailySent int
	if err := db.QueryRow(ctx, `SELECT hourly_sent, daily_sent FROM send_channels WHERE id=$1`, channelID).Scan(&hourlySent, &dailySent); err != nil {
		t.Fatalf("read counters: %v", err)
	}
	if hourlySent != 4 || dailySent != 4 {
		t.Fatalf("rejected batch changed counters to hourly=%d daily=%d", hourlySent, dailySent)
	}

	reservation, err := reserveSendChannelQuota(ctx, db, channelID, 1, scope)
	if err != nil {
		t.Fatalf("reserve final slot: %v", err)
	}
	if _, err := reserveSendChannelQuota(ctx, db, channelID, 1, scope); !errors.Is(err, errSendChannelUnavailable) {
		t.Fatalf("reserve beyond hard hourly cap error = %v, want unavailable", err)
	}
	if err := finalizeSendChannelReservation(ctx, db, reservation.ID, true); err != nil {
		t.Fatalf("finalize success: %v", err)
	}
}

func TestSendChannelQuotaConcurrentReservationsAndFailureRefunds(t *testing.T) {
	db := newOutboundQuotaTestDB(t)
	ctx := context.Background()
	domain := "quota-" + uuid.NewString() + ".example"
	now := time.Now()
	channelID := insertQuotaTestChannel(t, db, domain, 10, 7, 0, 0, now, now)
	scope := &sendChannelScope{FromDomain: domain}

	const workers = 32
	start := make(chan struct{})
	reservations := make(chan *sendChannelReservation, workers)
	errorsSeen := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			reservation, err := reserveSendChannelQuota(ctx, db, channelID, 1, scope)
			switch {
			case err == nil:
				reservations <- reservation
			case errors.Is(err, errSendChannelUnavailable):
				// Expected once the daily cap is atomically full.
			default:
				errorsSeen <- err
			}
		}()
	}
	close(start)
	wg.Wait()
	close(reservations)
	close(errorsSeen)
	for err := range errorsSeen {
		t.Errorf("unexpected reservation error: %v", err)
	}

	var claimed []*sendChannelReservation
	for reservation := range reservations {
		claimed = append(claimed, reservation)
	}
	if len(claimed) != 7 {
		t.Fatalf("concurrent reservations = %d, want daily hard cap 7", len(claimed))
	}

	var hourlySent, dailySent, ledgerRows int
	if err := db.QueryRow(ctx, `
		SELECT hourly_sent, daily_sent,
		       (SELECT count(*) FROM send_channel_quota_reservations WHERE channel_id=$1)
		FROM send_channels WHERE id=$1
	`, channelID).Scan(&hourlySent, &dailySent, &ledgerRows); err != nil {
		t.Fatalf("read reserved counters: %v", err)
	}
	if hourlySent != 7 || dailySent != 7 || ledgerRows != 7 {
		t.Fatalf("reserved state hourly=%d daily=%d ledger=%d, want 7/7/7", hourlySent, dailySent, ledgerRows)
	}

	for _, reservation := range claimed {
		if err := finalizeSendChannelReservation(ctx, db, reservation.ID, false); err != nil {
			t.Fatalf("refund reservation %s: %v", reservation.ID, err)
		}
		// Repeating finalization must not refund the same claim twice.
		if err := finalizeSendChannelReservation(ctx, db, reservation.ID, false); err != nil {
			t.Fatalf("repeat refund reservation %s: %v", reservation.ID, err)
		}
	}
	var failureCount int
	if err := db.QueryRow(ctx, `
		SELECT hourly_sent, daily_sent, failure_count,
		       (SELECT count(*) FROM send_channel_quota_reservations WHERE channel_id=$1)
		FROM send_channels WHERE id=$1
	`, channelID).Scan(&hourlySent, &dailySent, &failureCount, &ledgerRows); err != nil {
		t.Fatalf("read refunded counters: %v", err)
	}
	if hourlySent != 0 || dailySent != 0 || failureCount != 7 || ledgerRows != 0 {
		t.Fatalf("refunded state hourly=%d daily=%d failures=%d ledger=%d, want 0/0/7/0", hourlySent, dailySent, failureCount, ledgerRows)
	}
}

func TestSendChannelQuotaExpiredWindowsResetAsOneAtomicReservation(t *testing.T) {
	db := newOutboundQuotaTestDB(t)
	ctx := context.Background()
	domain := "quota-" + uuid.NewString() + ".example"
	channelID := insertQuotaTestChannel(t, db, domain, 5, 6, 5, 6, time.Now().Add(-2*time.Hour), time.Now().Add(-25*time.Hour))
	reservation, err := reserveSendChannelQuota(ctx, db, channelID, 3, &sendChannelScope{FromDomain: domain})
	if err != nil {
		t.Fatalf("reserve after expired windows: %v", err)
	}
	if err := finalizeSendChannelReservation(ctx, db, reservation.ID, true); err != nil {
		t.Fatalf("finalize success: %v", err)
	}
	var hourlySent, dailySent int
	if err := db.QueryRow(ctx, `SELECT hourly_sent, daily_sent FROM send_channels WHERE id=$1`, channelID).Scan(&hourlySent, &dailySent); err != nil {
		t.Fatalf("read reset counters: %v", err)
	}
	if hourlySent != 3 || dailySent != 3 {
		t.Fatalf("reset counters hourly=%d daily=%d, want 3/3", hourlySent, dailySent)
	}
}

func TestSendChannelQuotaRejectsWrongSenderDomain(t *testing.T) {
	db := newOutboundQuotaTestDB(t)
	ctx := context.Background()
	domain := "quota-" + uuid.NewString() + ".example"
	channelID := insertQuotaTestChannel(t, db, domain, 10, 10, 0, 0, time.Now(), time.Now())
	_, err := reserveSendChannelQuota(ctx, db, channelID, 1, &sendChannelScope{FromDomain: "other.example"})
	if !errors.Is(err, errSendChannelUnavailable) {
		t.Fatalf("wrong-domain reservation error = %v, want unavailable", err)
	}

	var hourlySent int
	if err := db.QueryRow(ctx, `SELECT hourly_sent FROM send_channels WHERE id=$1`, channelID).Scan(&hourlySent); err != nil {
		t.Fatalf("read counter: %v", err)
	}
	if hourlySent != 0 {
		t.Fatalf("wrong-domain reservation changed hourly counter to %d", hourlySent)
	}
}

func Example_errSendChannelUnavailable() {
	fmt.Println(errSendChannelUnavailable)
	// Output: send channel is disabled, does not match the sender domain, or has insufficient quota
}
