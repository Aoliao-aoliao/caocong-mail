package smtp

// These tests require an isolated PostgreSQL database with all migrations,
// including 059_inbound_delivery_dedup.sql, applied.

import (
	"bytes"
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type inboundDedupFixture struct {
	userID, secondUserID, domainID, mailbox1, mailbox2, address1, address2 string
}

func newInboundDedupDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	db, err := pgxpool.New(t.Context(), dsn)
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

func createInboundDedupFixture(t *testing.T, db *pgxpool.Pool) inboundDedupFixture {
	t.Helper()
	suffix := uuid.NewString()
	domainName := suffix + ".example.test"
	f := inboundDedupFixture{
		address1: "first@" + domainName,
		address2: "second@" + domainName,
	}
	if err := db.QueryRow(t.Context(), `
		INSERT INTO users (username, provider, is_active, quota_storage_mb_override)
		VALUES ($1, 'local', true, 100)
		RETURNING id::text
	`, "dedup-"+suffix).Scan(&f.userID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(t.Context(), `
		INSERT INTO users (username, provider, is_active, quota_storage_mb_override)
		VALUES ($1, 'local', true, 1)
		RETURNING id::text
	`, "dedup-second-"+suffix).Scan(&f.secondUserID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(t.Context(), `
		INSERT INTO domains (domain, is_active, allow_registration)
		VALUES ($1, true, false)
		RETURNING id::text
	`, domainName).Scan(&f.domainID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(t.Context(), `
		INSERT INTO mailboxes (user_id, domain_id, local_part, address)
		VALUES ($1, $2, 'first', $3)
		RETURNING id::text
	`, f.userID, f.domainID, f.address1).Scan(&f.mailbox1); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(t.Context(), `
		INSERT INTO mailboxes (user_id, domain_id, local_part, address)
		VALUES ($1, $2, 'second', $3)
		RETURNING id::text
	`, f.secondUserID, f.domainID, f.address2).Scan(&f.mailbox2); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, f.userID)
		_, _ = db.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, f.secondUserID)
		_, _ = db.Exec(context.Background(), `DELETE FROM domains WHERE id=$1`, f.domainID)
	})
	return f
}

func parseDedupTestMessage(t *testing.T, raw []byte) *ParsedMessage {
	t.Helper()
	msg, err := ParseMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	// Avoid asynchronous auto-reply/Telegram work; it is irrelevant to the
	// persistence invariant being tested.
	msg.IsJunkOverride = true
	return msg
}

func countFixtureMails(t *testing.T, db *pgxpool.Pool, mailboxID string) int {
	t.Helper()
	var count int
	if err := db.QueryRow(t.Context(), `SELECT COUNT(*) FROM mails WHERE mailbox_id=$1`, mailboxID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestInboundRawFingerprintDeduplication(t *testing.T) {
	db := newInboundDedupDB(t)
	f := createInboundDedupFixture(t, db)
	receivedAt := time.Date(2026, 9, 6, 12, 0, 0, 0, time.UTC)
	raw := []byte("From: sender@example.test\r\nTo: " + f.address1 + "\r\nSubject: no message id\r\n\r\nretry-safe body\r\n")

	if err := StoreMail(t.Context(), db, f.mailbox1, f.address1, parseDedupTestMessage(t, raw), receivedAt, raw); err != nil {
		t.Fatal(err)
	}
	if err := StoreMail(t.Context(), db, f.mailbox1, f.address1, parseDedupTestMessage(t, raw), receivedAt, raw); err != nil {
		t.Fatal(err)
	}
	if got := countFixtureMails(t, db, f.mailbox1); got != 1 {
		t.Fatalf("same raw retry stored %d copies, want 1", got)
	}

	// The mailbox is part of the key: one BCC-style DATA payload addressed to
	// two local mailboxes must create one copy in each.
	if err := StoreMail(t.Context(), db, f.mailbox2, f.address2, parseDedupTestMessage(t, raw), receivedAt, raw); err != nil {
		t.Fatal(err)
	}
	if got := countFixtureMails(t, db, f.mailbox2); got != 1 {
		t.Fatalf("second mailbox has %d copies, want 1", got)
	}

	// A normal resend changes at least one raw byte (usually Date, Message-ID,
	// Received queue ID or MIME boundary) and must remain an independent mail.
	rawResent := append([]byte(nil), raw...)
	rawResent = append(rawResent, []byte("resent marker\r\n")...)
	if err := StoreMail(t.Context(), db, f.mailbox1, f.address1, parseDedupTestMessage(t, rawResent), receivedAt.Add(time.Minute), rawResent); err != nil {
		t.Fatal(err)
	}
	if got := countFixtureMails(t, db, f.mailbox1); got != 2 {
		t.Fatalf("different raw delivery left %d copies, want 2", got)
	}

	// Exact-byte delivery becomes eligible again after the bounded retry window.
	if _, err := db.Exec(t.Context(), `UPDATE mails SET created_at=NOW()-INTERVAL '16 minutes' WHERE mailbox_id=$1`, f.mailbox1); err != nil {
		t.Fatal(err)
	}
	if err := StoreMail(t.Context(), db, f.mailbox1, f.address1, parseDedupTestMessage(t, raw), receivedAt.Add(16*time.Minute), raw); err != nil {
		t.Fatal(err)
	}
	if got := countFixtureMails(t, db, f.mailbox1); got != 3 {
		t.Fatalf("expired exact-byte delivery left %d copies, want 3", got)
	}
}

func TestConcurrentInboundDuplicateStoresOnce(t *testing.T) {
	db := newInboundDedupDB(t)
	f := createInboundDedupFixture(t, db)
	raw := []byte("From: concurrent@example.test\r\nTo: " + f.address1 + "\r\nSubject: concurrent retry\r\n\r\nsame bytes\r\n")
	receivedAt := time.Now()

	start := make(chan struct{})
	errs := make(chan error, 2)
	messages := []*ParsedMessage{parseDedupTestMessage(t, raw), parseDedupTestMessage(t, raw)}
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(msg *ParsedMessage) {
			defer wg.Done()
			<-start
			errs <- StoreMail(context.Background(), db, f.mailbox1, f.address1, msg, receivedAt, raw)
		}(messages[i])
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent StoreMail: %v", err)
		}
	}
	if got := countFixtureMails(t, db, f.mailbox1); got != 1 {
		t.Fatalf("concurrent retry stored %d copies, want 1", got)
	}
}

func TestInboundRetryAfterPartialLocalFailureDoesNotDuplicateEarlierMailbox(t *testing.T) {
	db := newInboundDedupDB(t)
	f := createInboundDedupFixture(t, db)
	raw := []byte("From: partial@example.test\r\nTo: undisclosed-recipients:;\r\nSubject: partial local retry\r\n\r\nidentical DATA for both recipients\r\n")
	receivedAt := time.Now()

	// Hold the second recipient's storage lock until its StoreMail call times
	// out. This reproduces the transient second-recipient failure that makes an
	// SMTP server return 451 after the first local recipient already committed.
	blocker, err := db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Rollback(context.Background())
	if _, err := blocker.Exec(t.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, f.secondUserID); err != nil {
		t.Fatal(err)
	}
	if err := StoreMail(t.Context(), db, f.mailbox1, f.address1, parseDedupTestMessage(t, raw), receivedAt, raw); err != nil {
		t.Fatal(err)
	}
	timedCtx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	err = StoreMail(timedCtx, db, f.mailbox2, f.address2, parseDedupTestMessage(t, raw), receivedAt, raw)
	cancel()
	if err == nil {
		t.Fatal("second mailbox unexpectedly stored while its quota lock was blocked")
	}
	if err := blocker.Rollback(t.Context()); err != nil && err != pgx.ErrTxClosed {
		t.Fatal(err)
	}

	if err := StoreMail(t.Context(), db, f.mailbox1, f.address1, parseDedupTestMessage(t, raw), receivedAt, raw); err != nil {
		t.Fatal(err)
	}
	if err := StoreMail(t.Context(), db, f.mailbox2, f.address2, parseDedupTestMessage(t, raw), receivedAt, raw); err != nil {
		t.Fatal(err)
	}
	if got := countFixtureMails(t, db, f.mailbox1); got != 1 {
		t.Fatalf("previously committed mailbox has %d copies after retry, want 1", got)
	}
	if got := countFixtureMails(t, db, f.mailbox2); got != 1 {
		t.Fatalf("previously failed mailbox has %d copies after retry, want 1", got)
	}
}
