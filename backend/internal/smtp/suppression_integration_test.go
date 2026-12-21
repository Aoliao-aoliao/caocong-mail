package smtp

// Integration test for network-failure suppression. Skipped unless
// TEST_DATABASE_URL points at a database with the migrations applied.

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func newSuppressionTestDB(t *testing.T) *pgxpool.Pool {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	db, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(db.Close)
	return db
}

func TestRecordNetworkFailureSuppressesOnlyAfterThresholdAndSpan(t *testing.T) {
	db := newSuppressionTestDB(t)
	ctx := context.Background()
	const addr = "droid-netfail-test@example.invalid"

	if _, err := db.Exec(ctx, `DELETE FROM send_suppressions WHERE address = $1`, addr); err != nil {
		t.Fatalf("cleanup before: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `DELETE FROM send_suppressions WHERE address = $1`, addr)
	})

	// Below the attempt threshold nothing is suppressed, however long it took.
	for i := 0; i < networkFailureThreshold-1; i++ {
		if RecordNetworkFailure(ctx, db, addr, "dial tcp 192.0.2.1:25: i/o timeout") {
			t.Fatalf("suppressed at attempt %d, below threshold", i+1)
		}
	}

	// Reaching the attempt threshold is not enough while the failures are
	// fresh — a brief outage must never condemn the address.
	if RecordNetworkFailure(ctx, db, addr, "dial tcp 192.0.2.1:25: i/o timeout") {
		t.Fatalf("suppressed at threshold without the minimum span")
	}

	// Same count, but the first failure is now a day old: the MX is dead.
	if _, err := db.Exec(ctx,
		`UPDATE send_suppressions SET first_network_failure_at = now() - $1::interval WHERE address = $2`,
		(networkFailureMinSpan + time.Hour).String(), addr); err != nil {
		t.Fatalf("backdate first failure: %v", err)
	}
	if !RecordNetworkFailure(ctx, db, addr, "dial tcp 192.0.2.1:25: i/o timeout") {
		t.Fatalf("not suppressed despite threshold + span")
	}
	if !IsAddressSuppressed(ctx, db, addr) {
		t.Fatalf("address not suppressed after persistent network failures")
	}

	// A successful delivery wipes the slate, network counters included.
	ClearDeliveryFailure(ctx, db, addr)
	var count int
	if err := db.QueryRow(ctx,
		`SELECT count(*) FROM send_suppressions WHERE address = $1`, addr).Scan(&count); err != nil {
		t.Fatalf("count after clear: %v", err)
	}
	if count != 0 {
		t.Fatalf("suppression row survived ClearDeliveryFailure")
	}
}

func TestRecordNetworkFailureKeepsRecipientVerdictCountUntouched(t *testing.T) {
	db := newSuppressionTestDB(t)
	ctx := context.Background()
	const addr = "droid-netfail-mixed@example.invalid"

	if _, err := db.Exec(ctx, `DELETE FROM send_suppressions WHERE address = $1`, addr); err != nil {
		t.Fatalf("cleanup before: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `DELETE FROM send_suppressions WHERE address = $1`, addr)
	})

	// Network failures must not move the recipient-rejection counter towards
	// its deliberately low threshold.
	for i := 0; i < networkFailureThreshold; i++ {
		RecordNetworkFailure(ctx, db, addr, "dial tcp 192.0.2.1:25: i/o timeout")
	}
	var failureCount int
	if err := db.QueryRow(ctx,
		`SELECT failure_count FROM send_suppressions WHERE address = $1`, addr).Scan(&failureCount); err != nil {
		t.Fatalf("read failure_count: %v", err)
	}
	if failureCount != 0 {
		t.Fatalf("network failures leaked into recipient verdict counter: %d", failureCount)
	}
}
