package smtp

import (
	"bytes"
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type forwardingFixture struct {
	userID, domainID, sourceID, targetID, sourceAddress, targetAddress string
}

func newForwardingFixture(t *testing.T, db *pgxpool.Pool) forwardingFixture {
	t.Helper()
	suffix := uuid.NewString()
	fixture := forwardingFixture{
		sourceAddress: "source@" + suffix + ".example.test",
		targetAddress: "target@" + suffix + ".example.test",
	}
	if err := db.QueryRow(t.Context(), `
		INSERT INTO users (username, provider, is_active, quota_storage_mb_override, quota_send_per_day_override)
		VALUES ($1, 'local', true, 100, 100)
		RETURNING id::text
	`, "forward-"+suffix).Scan(&fixture.userID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `DELETE FROM send_logs WHERE from_addr=$1 OR to_addr IN ($1,$2)`, fixture.sourceAddress, fixture.targetAddress)
		_, _ = db.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, fixture.userID)
		if fixture.domainID != "" {
			_, _ = db.Exec(context.Background(), `DELETE FROM domains WHERE id=$1`, fixture.domainID)
		}
	})
	if err := db.QueryRow(t.Context(), `
		INSERT INTO domains (domain, is_active, allow_registration, send_disabled)
		VALUES ($1, true, false, false)
		RETURNING id::text
	`, suffix+".example.test").Scan(&fixture.domainID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(t.Context(), `
		INSERT INTO mailboxes (user_id, domain_id, local_part, address, forward_to)
		VALUES ($1, $2, 'source', $3, $4)
		RETURNING id::text
	`, fixture.userID, fixture.domainID, fixture.sourceAddress, fixture.targetAddress).Scan(&fixture.sourceID); err != nil {
		t.Fatal(err)
	}
	// Point the destination back to the source. The generated loop headers must
	// stop this two-mailbox cycle after one forwarded copy.
	if err := db.QueryRow(t.Context(), `
		INSERT INTO mailboxes (user_id, domain_id, local_part, address, forward_to)
		VALUES ($1, $2, 'target', $3, $4)
		RETURNING id::text
	`, fixture.userID, fixture.domainID, fixture.targetAddress, fixture.sourceAddress).Scan(&fixture.targetID); err != nil {
		t.Fatal(err)
	}
	return fixture
}

func waitForForward(t *testing.T, db *pgxpool.Pool, fixture forwardingFixture, wantStatus string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var targetMails, logs, contacts int
		_ = db.QueryRow(t.Context(), `SELECT COUNT(*) FROM mails WHERE mailbox_id=$1`, fixture.targetID).Scan(&targetMails)
		_ = db.QueryRow(t.Context(), `
			SELECT COUNT(*) FROM send_logs
			WHERE from_addr=$1 AND to_addr=$2 AND status=$3
		`, fixture.sourceAddress, fixture.targetAddress, wantStatus).Scan(&logs)
		_ = db.QueryRow(t.Context(), `
			SELECT COUNT(*) FROM contacts WHERE user_id=$1 AND email=$2 AND type='sent'
		`, fixture.userID, fixture.targetAddress).Scan(&contacts)
		if targetMails == 1 && logs == 1 && contacts == 1 {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("mailbox forward did not finish within 5 seconds")
}

func TestAutoReplyReplyOnceUsesDurableClaimAndSendQuota(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	fixture := newForwardingFixture(t, db)
	if _, err := db.Exec(t.Context(), `UPDATE mailboxes SET forward_to='' WHERE id IN ($1,$2)`, fixture.sourceID, fixture.targetID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(t.Context(), `
		INSERT INTO auto_replies (mailbox_id, is_enabled, subject, content, reply_once)
		VALUES ($1, true, 'out of office', 'automatic reply body', true)
	`, fixture.sourceID); err != nil {
		t.Fatal(err)
	}

	for _, suffix := range []string{"one", "two"} {
		raw := []byte("From: " + fixture.targetAddress + "\r\nTo: " + fixture.sourceAddress +
			"\r\nMessage-ID: <" + suffix + "@example.test>\r\nSubject: question " + suffix + "\r\n\r\nbody\r\n")
		msg, err := ParseMessage(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		if err := StoreMail(t.Context(), db, fixture.sourceID, fixture.sourceAddress, msg, time.Now(), raw); err != nil {
			t.Fatal(err)
		}
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var sentLogs int
		_ = db.QueryRow(t.Context(), `
			SELECT COUNT(*) FROM send_logs
			WHERE from_addr=$1 AND to_addr=$2
			  AND status='sent' AND message=$3
		`, fixture.sourceAddress, fixture.targetAddress, autoReplySendLogMessage).Scan(&sentLogs)
		if sentLogs == 1 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	var sentLogs, pendingLogs, targetMails int
	if err := db.QueryRow(t.Context(), `
		SELECT
			COUNT(*) FILTER (WHERE status='sent'),
			COUNT(*) FILTER (WHERE status='pending')
		FROM send_logs
		WHERE from_addr=$1 AND to_addr=$2 AND message=$3
	`, fixture.sourceAddress, fixture.targetAddress, autoReplySendLogMessage).Scan(&sentLogs, &pendingLogs); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(t.Context(), `
		SELECT COUNT(*) FROM mails WHERE mailbox_id=$1 AND subject='Auto-Reply: out of office'
	`, fixture.targetID).Scan(&targetMails); err != nil {
		t.Fatal(err)
	}
	var used int
	if err := db.QueryRow(t.Context(), `
		SELECT COALESCE(recipient_count, 0) FROM user_send_daily_usage
		WHERE user_id=$1 AND usage_day=(CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date
	`, fixture.userID).Scan(&used); err != nil {
		t.Fatal(err)
	}
	if sentLogs != 1 || pendingLogs != 0 || targetMails != 1 || used != 1 {
		t.Fatalf("auto reply effects sent=%d pending=%d target_mails=%d usage=%d, want 1/0/1/1", sentLogs, pendingLogs, targetMails, used)
	}
}

func TestMailboxForwardToDeliversLocallyOnceAndKeepsOriginal(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	fixture := newForwardingFixture(t, db)

	raw := []byte("From: sender@example.net\r\nTo: " + fixture.sourceAddress + "\r\nSubject: mailbox forward\r\n\r\nbody\r\n")
	msg, err := ParseMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	msg.IsJunkOverride = true // avoid unrelated notification work
	if err := StoreMail(t.Context(), db, fixture.sourceID, fixture.sourceAddress, msg, time.Now(), raw); err != nil {
		t.Fatal(err)
	}
	waitForForward(t, db, fixture, "sent")

	var sourceMails, targetMails int
	if err := db.QueryRow(t.Context(), `SELECT COUNT(*) FROM mails WHERE mailbox_id=$1`, fixture.sourceID).Scan(&sourceMails); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(t.Context(), `SELECT COUNT(*) FROM mails WHERE mailbox_id=$1`, fixture.targetID).Scan(&targetMails); err != nil {
		t.Fatal(err)
	}
	if sourceMails != 1 || targetMails != 1 {
		t.Fatalf("mail counts source=%d target=%d, want one retained original and one forwarded copy", sourceMails, targetMails)
	}

	var message string
	if err := db.QueryRow(t.Context(), `
		SELECT message FROM send_logs
		WHERE from_addr=$1 AND to_addr=$2 AND status='sent'
		ORDER BY created_at DESC LIMIT 1
	`, fixture.sourceAddress, fixture.targetAddress).Scan(&message); err != nil {
		t.Fatal(err)
	}
	if message != "forwarded by mailbox setting" {
		t.Fatalf("send log message = %q", message)
	}
}

func TestInvalidStoredMailboxForwardKeepsOriginalAndLogsFailure(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	fixture := newForwardingFixture(t, db)
	invalidTarget := "Target <" + fixture.targetAddress + ">"
	if _, err := db.Exec(t.Context(), `UPDATE mailboxes SET forward_to=$1 WHERE id=$2`, invalidTarget, fixture.sourceID); err != nil {
		t.Fatal(err)
	}

	raw := []byte("From: sender@example.net\r\nTo: " + fixture.sourceAddress + "\r\nSubject: invalid mailbox forward\r\n\r\nbody\r\n")
	msg, err := ParseMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	msg.IsJunkOverride = true
	if err := StoreMail(t.Context(), db, fixture.sourceID, fixture.sourceAddress, msg, time.Now(), raw); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var failedLogs int
		_ = db.QueryRow(t.Context(), `
			SELECT COUNT(*) FROM send_logs
			WHERE from_addr=$1 AND to_addr=$2 AND status='failed'
			  AND message='mailbox forward blocked: invalid forwarding address'
		`, fixture.sourceAddress, invalidTarget).Scan(&failedLogs)
		if failedLogs == 1 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}

	var sourceMails, targetMails, failedLogs int
	if err := db.QueryRow(t.Context(), `SELECT COUNT(*) FROM mails WHERE mailbox_id=$1`, fixture.sourceID).Scan(&sourceMails); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(t.Context(), `SELECT COUNT(*) FROM mails WHERE mailbox_id=$1`, fixture.targetID).Scan(&targetMails); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(t.Context(), `
		SELECT COUNT(*) FROM send_logs
		WHERE from_addr=$1 AND to_addr=$2 AND status='failed'
		  AND message='mailbox forward blocked: invalid forwarding address'
	`, fixture.sourceAddress, invalidTarget).Scan(&failedLogs); err != nil {
		t.Fatal(err)
	}
	if sourceMails != 1 || targetMails != 0 || failedLogs != 1 {
		t.Fatalf("source=%d target=%d failed_logs=%d, want 1/0/1", sourceMails, targetMails, failedLogs)
	}
}

func TestStoredSelfForwardKeepsOriginalAndLogsFailure(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	fixture := newForwardingFixture(t, db)
	if _, err := db.Exec(t.Context(), `UPDATE mailboxes SET forward_to=address WHERE id=$1`, fixture.sourceID); err != nil {
		t.Fatal(err)
	}

	raw := []byte("From: sender@example.net\r\nTo: " + fixture.sourceAddress + "\r\nSubject: self forward\r\n\r\nbody\r\n")
	msg, err := ParseMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	msg.IsJunkOverride = true
	if err := StoreMail(t.Context(), db, fixture.sourceID, fixture.sourceAddress, msg, time.Now(), raw); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var failedLogs int
		_ = db.QueryRow(t.Context(), `
			SELECT COUNT(*) FROM send_logs
			WHERE from_addr=$1 AND to_addr=$1 AND status='failed'
			  AND message='mailbox forward blocked: destination equals source mailbox'
		`, fixture.sourceAddress).Scan(&failedLogs)
		if failedLogs == 1 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}

	var sourceMails, targetMails, failedLogs int
	if err := db.QueryRow(t.Context(), `SELECT COUNT(*) FROM mails WHERE mailbox_id=$1`, fixture.sourceID).Scan(&sourceMails); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(t.Context(), `SELECT COUNT(*) FROM mails WHERE mailbox_id=$1`, fixture.targetID).Scan(&targetMails); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(t.Context(), `
		SELECT COUNT(*) FROM send_logs
		WHERE from_addr=$1 AND to_addr=$1 AND status='failed'
		  AND message='mailbox forward blocked: destination equals source mailbox'
	`, fixture.sourceAddress).Scan(&failedLogs); err != nil {
		t.Fatal(err)
	}
	if sourceMails != 1 || targetMails != 0 || failedLogs != 1 {
		t.Fatalf("source=%d target=%d failed_logs=%d, want 1/0/1", sourceMails, targetMails, failedLogs)
	}
}

func TestMailboxAndRuleForwardToSameTargetAreDeduplicated(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	fixture := newForwardingFixture(t, db)
	if _, err := db.Exec(t.Context(), `UPDATE users SET email=$1, email_verified=true WHERE id=$2`, fixture.targetAddress, fixture.userID); err != nil {
		t.Fatal(err)
	}
	conditions := `{"matchType":"all","rules":[{"field":"subject","operator":"contains","value":"deduplicate"}]}`
	actions := `{"actions":[{"type":"forward","value":"` + fixture.targetAddress + `"}]}`
	if _, err := db.Exec(t.Context(), `
		INSERT INTO rules (user_id, mailbox_id, name, conditions, actions, is_enabled)
		VALUES ($1, $2, 'duplicate target', $3::jsonb, $4::jsonb, true)
	`, fixture.userID, fixture.sourceID, conditions, actions); err != nil {
		t.Fatal(err)
	}

	raw := []byte("From: sender@example.net\r\nTo: " + fixture.sourceAddress + "\r\nSubject: deduplicate target\r\n\r\nbody\r\n")
	msg, err := ParseMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	msg.IsJunkOverride = true
	if err := StoreMail(t.Context(), db, fixture.sourceID, fixture.sourceAddress, msg, time.Now(), raw); err != nil {
		t.Fatal(err)
	}
	waitForForward(t, db, fixture, "sent")

	var targetMails, sentLogs int
	var logMessage string
	if err := db.QueryRow(t.Context(), `SELECT COUNT(*) FROM mails WHERE mailbox_id=$1`, fixture.targetID).Scan(&targetMails); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(t.Context(), `
		SELECT COUNT(*), COALESCE(MAX(message), '') FROM send_logs
		WHERE from_addr=$1 AND to_addr=$2 AND status='sent'
	`, fixture.sourceAddress, fixture.targetAddress).Scan(&sentLogs, &logMessage); err != nil {
		t.Fatal(err)
	}
	if targetMails != 1 || sentLogs != 1 || logMessage != "forwarded by mailbox setting and inbound rule" {
		t.Fatalf("target_mails=%d sent_logs=%d message=%q", targetMails, sentLogs, logMessage)
	}
}

func TestQuarantineReleaseForcesInboxAndSkipsOutboundSideEffects(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	fixture := newForwardingFixture(t, db)

	conditions := `{"matchType":"all","rules":[{"field":"subject","operator":"contains","value":"released threat"}]}`
	actions := `{"actions":[{"type":"mark_read"},{"type":"mark_flagged"},{"type":"move_to_folder","value":"system:archived"},{"type":"notify"}]}`
	var ruleID string
	if err := db.QueryRow(t.Context(), `
		INSERT INTO rules (user_id, mailbox_id, name, conditions, actions, is_enabled)
		VALUES ($1, $2, 'must not run on release', $3::jsonb, $4::jsonb, true)
		RETURNING id::text
	`, fixture.userID, fixture.sourceID, conditions, actions).Scan(&ruleID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(t.Context(), `
		INSERT INTO auto_replies (mailbox_id, is_enabled, subject, content, reply_once)
		VALUES ($1, true, 'automatic reply', 'automatic reply body', false)
	`, fixture.sourceID); err != nil {
		t.Fatal(err)
	}

	raw := []byte("From: " + fixture.targetAddress + "\r\nTo: " + fixture.sourceAddress + "\r\nSubject: released threat\r\n\r\nbody\r\n")
	msg, err := ParseMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if err := StoreMailWithQuotaCredit(t.Context(), db, fixture.sourceID, fixture.sourceAddress, msg, time.Now(), raw, int64(len(raw))); err != nil {
		t.Fatal(err)
	}

	// Both mailbox forwarding and auto-reply use the local destination in this
	// fixture, so either forbidden side effect would create a target message.
	time.Sleep(500 * time.Millisecond)
	var sourceMails, targetMails, sendLogs, runCount, ruleNotifications, receivedContact int
	var isRead, isStarred, isDeleted, isJunk, isArchived, folderIsNull bool
	if err := db.QueryRow(t.Context(), `
		SELECT is_read, is_starred, is_deleted, is_junk, is_archived, folder_id IS NULL
		FROM mails WHERE mailbox_id=$1 AND subject='released threat'
	`, fixture.sourceID).Scan(&isRead, &isStarred, &isDeleted, &isJunk, &isArchived, &folderIsNull); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(t.Context(), `SELECT COUNT(*) FROM mails WHERE mailbox_id=$1`, fixture.sourceID).Scan(&sourceMails); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(t.Context(), `SELECT COUNT(*) FROM mails WHERE mailbox_id=$1`, fixture.targetID).Scan(&targetMails); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(t.Context(), `SELECT COUNT(*) FROM send_logs WHERE mail_id IN (SELECT id FROM mails WHERE mailbox_id=$1)`, fixture.sourceID).Scan(&sendLogs); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(t.Context(), `SELECT run_count FROM rules WHERE id=$1`, ruleID).Scan(&runCount); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(t.Context(), `SELECT COUNT(*) FROM notifications WHERE user_id=$1 AND type='mail_rule'`, fixture.userID).Scan(&ruleNotifications); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(t.Context(), `SELECT COUNT(*) FROM contacts WHERE user_id=$1 AND email=$2 AND type='received'`, fixture.userID, fixture.targetAddress).Scan(&receivedContact); err != nil {
		t.Fatal(err)
	}

	if sourceMails != 1 || targetMails != 0 || sendLogs != 0 {
		t.Fatalf("mail effects source=%d target=%d send_logs=%d, want 1/0/0", sourceMails, targetMails, sendLogs)
	}
	if isRead || isStarred || isDeleted || isJunk || isArchived || !folderIsNull {
		t.Fatalf("released message was not forced to Inbox: read=%v starred=%v deleted=%v junk=%v archived=%v folder_null=%v", isRead, isStarred, isDeleted, isJunk, isArchived, folderIsNull)
	}
	if runCount != 0 || ruleNotifications != 0 {
		t.Fatalf("release executed rule side effects: runs=%d notifications=%d", runCount, ruleNotifications)
	}
	if receivedContact != 1 {
		t.Fatalf("received contact count=%d, want 1", receivedContact)
	}
}
