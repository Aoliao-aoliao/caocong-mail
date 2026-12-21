package v1

// These tests require TEST_DATABASE_URL to point to an isolated PostgreSQL
// database with every migration, including 064_quarantine_delivery.sql.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	nmsmtp "github.com/nodemail/backend/internal/smtp"
)

type quarantineFixture struct {
	userID, otherUserID, mailboxID, address string
}

func createQuarantineFixture(t *testing.T) (*MailHandler, quarantineFixture) {
	t.Helper()
	db := newMailboxCreateTestDB(t)
	suffix := uuid.NewString()
	domain := "quarantine-" + suffix + ".example.test"
	f := quarantineFixture{address: "inbox@" + domain}
	if err := db.QueryRow(t.Context(), `
		INSERT INTO users (username, provider, is_active, quota_storage_mb_override)
		VALUES ($1, 'local', true, 10) RETURNING id::text
	`, "quarantine-"+suffix).Scan(&f.userID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(t.Context(), `
		INSERT INTO users (username, provider, is_active)
		VALUES ($1, 'local', true) RETURNING id::text
	`, "quarantine-other-"+suffix).Scan(&f.otherUserID); err != nil {
		t.Fatal(err)
	}
	var domainID string
	if err := db.QueryRow(t.Context(), `
		INSERT INTO domains (domain, is_active, allow_registration)
		VALUES ($1, true, false) RETURNING id::text
	`, domain).Scan(&domainID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(t.Context(), `
		INSERT INTO mailboxes (user_id, domain_id, local_part, address)
		VALUES ($1, $2, 'inbox', $3) RETURNING id::text
	`, f.userID, domainID, f.address).Scan(&f.mailboxID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `DELETE FROM users WHERE id IN ($1, $2)`, f.userID, f.otherUserID)
		_, _ = db.Exec(context.Background(), `DELETE FROM domains WHERE id=$1`, domainID)
	})
	return NewMailHandler(db), f
}

func quarantineTestApp(h *MailHandler, userID string) *fiber.App {
	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("user_id", userID)
		return c.Next()
	})
	app.Get("/blocked-mails", h.ListBlocked)
	app.Get("/blocked-mails/:id", h.GetBlocked)
	app.Post("/blocked-mails/:id/release", h.ReleaseBlocked)
	app.Delete("/blocked-mails/:id", h.DeleteBlocked)
	app.Get("/mailboxes/:id/storage", NewMailboxHandler(h.db).GetStorage)
	app.Post("/cleanup/purge/:mailboxId", h.PurgeMailbox)
	return app
}

func quarantineRequest(t *testing.T, app *fiber.App, method, path string) *http.Response {
	t.Helper()
	resp, err := app.Test(httptest.NewRequest(method, path, nil), -1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func TestQuarantineOwnerCanPreviewReleaseAndDelete(t *testing.T) {
	h, f := createQuarantineFixture(t)
	raw := []byte("From: Sender <sender@example.test>\r\nTo: " + f.address + "\r\nSubject: quarantine integration\r\nMessage-ID: <quarantine-" + uuid.NewString() + "@example.test>\r\n\r\nsafe body\r\n")
	msg, err := nmsmtp.ParseMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	msg.SpamScore = 18.5
	msg.SpamAction = "reject"
	msg.SpamReport = "high spam score"
	msg.SpamSymbols = map[string]any{"TEST_SPAM": map[string]any{"score": 18.5}}
	if err := nmsmtp.StoreBlockedMail(t.Context(), h.db, f.mailboxID, f.address, msg, raw, "spam", "high"); err != nil {
		t.Fatal(err)
	}
	// An SMTP retry of the same DATA payload must not duplicate the item.
	if err := nmsmtp.StoreBlockedMail(t.Context(), h.db, f.mailboxID, f.address, msg, raw, "spam", "high"); err != nil {
		t.Fatal(err)
	}

	ownerApp := quarantineTestApp(h, f.userID)
	listResp := quarantineRequest(t, ownerApp, http.MethodGet, "/blocked-mails?page=1&pageSize=20")
	if listResp.StatusCode != http.StatusOK {
		t.Fatalf("list status=%d, want 200", listResp.StatusCode)
	}
	var list struct {
		Mails []struct {
			ID, MailboxID, FromAddress, ToAddress, Category, Status string
			CanRelease                                              bool `json:"canRelease"`
		} `json:"mails"`
		Total int `json:"total"`
	}
	if err := json.NewDecoder(listResp.Body).Decode(&list); err != nil {
		t.Fatal(err)
	}
	if list.Total != 1 || len(list.Mails) != 1 || list.Mails[0].MailboxID != f.mailboxID || list.Mails[0].ToAddress != f.address || list.Mails[0].Status != "pending" || !list.Mails[0].CanRelease {
		t.Fatalf("unexpected quarantine list: %+v", list)
	}
	blockedID := list.Mails[0].ID

	// Ownership failures are hidden as not found, including the message body.
	otherApp := quarantineTestApp(h, f.otherUserID)
	if got := quarantineRequest(t, otherApp, http.MethodGet, "/blocked-mails/"+blockedID).StatusCode; got != http.StatusNotFound {
		t.Fatalf("other-user detail status=%d, want 404", got)
	}
	if got := quarantineRequest(t, otherApp, http.MethodPost, "/blocked-mails/"+blockedID+"/release").StatusCode; got != http.StatusNotFound {
		t.Fatalf("other-user release status=%d, want 404", got)
	}

	detailResp := quarantineRequest(t, ownerApp, http.MethodGet, "/blocked-mails/"+blockedID)
	if detailResp.StatusCode != http.StatusOK {
		t.Fatalf("detail status=%d, want 200", detailResp.StatusCode)
	}
	var detail struct {
		BodyText, MatchedReason, Status string
		CanRelease                      bool `json:"canRelease"`
	}
	if err := json.NewDecoder(detailResp.Body).Decode(&detail); err != nil {
		t.Fatal(err)
	}
	if detail.BodyText != "safe body\r\n" || detail.MatchedReason != "high spam score" || detail.Status != "pending" || !detail.CanRelease {
		t.Fatalf("unexpected quarantine detail: %+v", detail)
	}

	releaseResp := quarantineRequest(t, ownerApp, http.MethodPost, "/blocked-mails/"+blockedID+"/release")
	if releaseResp.StatusCode != http.StatusOK {
		t.Fatalf("release status=%d, want 200", releaseResp.StatusCode)
	}
	var blockedCount, mailCount int
	var body string
	var isDeleted, isJunk, isArchived bool
	if err := h.db.QueryRow(t.Context(), `SELECT COUNT(*) FROM blocked_mails WHERE mailbox_id=$1`, f.mailboxID).Scan(&blockedCount); err != nil {
		t.Fatal(err)
	}
	if err := h.db.QueryRow(t.Context(), `
		SELECT COUNT(*), COALESCE(MAX(body_text), ''), COALESCE(bool_or(is_deleted), false),
		       COALESCE(bool_or(is_junk), false), COALESCE(bool_or(is_archived), false)
		FROM mails WHERE mailbox_id=$1
	`, f.mailboxID).Scan(&mailCount, &body, &isDeleted, &isJunk, &isArchived); err != nil {
		t.Fatal(err)
	}
	if blockedCount != 0 || mailCount != 1 || body != "safe body\r\n" || isDeleted || isJunk || isArchived {
		t.Fatalf("release result blocked=%d mail=%d body=%q deleted=%v junk=%v archived=%v", blockedCount, mailCount, body, isDeleted, isJunk, isArchived)
	}
	// A sender retry after release must recognize the delivered fingerprint and
	// must not recreate the quarantine row that the owner just released.
	if err := nmsmtp.StoreBlockedMail(t.Context(), h.db, f.mailboxID, f.address, msg, raw, "spam", "high"); err != nil {
		t.Fatal(err)
	}
	if err := h.db.QueryRow(t.Context(), `SELECT COUNT(*) FROM blocked_mails WHERE mailbox_id=$1`, f.mailboxID).Scan(&blockedCount); err != nil {
		t.Fatal(err)
	}
	if blockedCount != 0 {
		t.Fatalf("SMTP retry recreated %d quarantine rows after release", blockedCount)
	}

	// Crash recovery must only match delivery performed after this release was
	// claimed. The same raw message may legitimately arrive again after the
	// normal retry window, and an older copy must not cause the new one to vanish.
	fingerprint := sha256.Sum256(raw)
	if _, err := h.db.Exec(t.Context(), `
		UPDATE mails SET created_at=NOW() - INTERVAL '1 hour'
		WHERE mailbox_id=$1 AND inbound_raw_sha256=$2
	`, f.mailboxID, fingerprint[:]); err != nil {
		t.Fatal(err)
	}
	if err := nmsmtp.StoreBlockedMail(t.Context(), h.db, f.mailboxID, f.address, msg, raw, "spam", "high"); err != nil {
		t.Fatal(err)
	}
	var repeatedBlockedID string
	if err := h.db.QueryRow(t.Context(), `
		UPDATE blocked_mails
		SET status='releasing', updated_at=NOW() - INTERVAL '3 minutes'
		WHERE mailbox_id=$1 AND raw_sha256=$2
		RETURNING id::text
	`, f.mailboxID, fingerprint[:]).Scan(&repeatedBlockedID); err != nil {
		t.Fatal(err)
	}
	if got := quarantineRequest(t, ownerApp, http.MethodPost, "/blocked-mails/"+repeatedBlockedID+"/release").StatusCode; got != http.StatusOK {
		t.Fatalf("repeated raw release status=%d, want 200", got)
	}
	if err := h.db.QueryRow(t.Context(), `SELECT COUNT(*) FROM mails WHERE mailbox_id=$1`, f.mailboxID).Scan(&mailCount); err != nil {
		t.Fatal(err)
	}
	if mailCount != 2 {
		t.Fatalf("repeated raw release left %d delivered mails, want 2", mailCount)
	}

	var historicalID string
	if err := h.db.QueryRow(t.Context(), `
		INSERT INTO blocked_mails (mailbox_id, from_addr, subject, reason)
		VALUES ($1, 'legacy@example.test', 'legacy', 'spam') RETURNING id::text
	`, f.mailboxID).Scan(&historicalID); err != nil {
		t.Fatal(err)
	}
	if got := quarantineRequest(t, ownerApp, http.MethodPost, "/blocked-mails/"+historicalID+"/release").StatusCode; got != http.StatusConflict {
		t.Fatalf("historical release status=%d, want 409", got)
	}
	if got := quarantineRequest(t, ownerApp, http.MethodDelete, "/blocked-mails/"+historicalID).StatusCode; got != http.StatusOK {
		t.Fatalf("historical delete status=%d, want 200", got)
	}
}

func TestMailboxStorageAndPurgeIncludeQuarantine(t *testing.T) {
	h, f := createQuarantineFixture(t)
	raw := []byte("From: sender@example.test\r\nTo: " + f.address + "\r\nSubject: purge quarantine\r\n\r\nquarantined body\r\n")
	msg, err := nmsmtp.ParseMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if err := nmsmtp.StoreBlockedMail(t.Context(), h.db, f.mailboxID, f.address, msg, raw, "spam", "high"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.db.Exec(t.Context(), `
		INSERT INTO mails (mailbox_id, from_addr, to_addrs, subject, body_text, size_bytes, received_at)
		VALUES ($1, 'normal@example.test', ARRAY[$2], 'normal', 'normal body', 123, NOW())
	`, f.mailboxID, f.address); err != nil {
		t.Fatal(err)
	}

	app := quarantineTestApp(h, f.userID)
	storageResp := quarantineRequest(t, app, http.MethodGet, "/mailboxes/"+f.mailboxID+"/storage")
	if storageResp.StatusCode != http.StatusOK {
		t.Fatalf("storage status=%d, want 200", storageResp.StatusCode)
	}
	var storageResult struct {
		UsedBytes    int64 `json:"used_bytes"`
		MailCount    int64 `json:"mail_count"`
		BlockedCount int64 `json:"blocked_count"`
		BlockedBytes int64 `json:"blocked_bytes"`
	}
	if err := json.NewDecoder(storageResp.Body).Decode(&storageResult); err != nil {
		t.Fatal(err)
	}
	if storageResult.MailCount != 1 || storageResult.BlockedCount != 1 || storageResult.BlockedBytes != int64(len(raw)) || storageResult.UsedBytes != 123+int64(len(raw)) {
		t.Fatalf("unexpected storage result: %+v", storageResult)
	}

	var reservationID string
	if err := h.db.QueryRow(t.Context(), `
		INSERT INTO user_send_quota_reservations (
			user_id, mailbox_id, usage_day, reserved_recipients, free_recipients
		) VALUES ($1, $2, (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date, 1, 1)
		RETURNING id::text
	`, f.userID, f.mailboxID).Scan(&reservationID); err != nil {
		t.Fatal(err)
	}
	if got := quarantineRequest(t, app, http.MethodPost, "/cleanup/purge/"+f.mailboxID).StatusCode; got != http.StatusConflict {
		t.Fatalf("purge with pending send reservation status=%d, want 409", got)
	}
	var preservedMails, preservedBlocked int
	if err := h.db.QueryRow(t.Context(), `
		SELECT
			(SELECT COUNT(*) FROM mails WHERE mailbox_id=$1),
			(SELECT COUNT(*) FROM blocked_mails WHERE mailbox_id=$1)
	`, f.mailboxID).Scan(&preservedMails, &preservedBlocked); err != nil {
		t.Fatal(err)
	}
	if preservedMails != 1 || preservedBlocked != 1 {
		t.Fatalf("rejected purge changed mail=%d quarantined=%d", preservedMails, preservedBlocked)
	}
	if _, err := h.db.Exec(t.Context(), `DELETE FROM user_send_quota_reservations WHERE id=$1`, reservationID); err != nil {
		t.Fatal(err)
	}

	purgeResp := quarantineRequest(t, app, http.MethodPost, "/cleanup/purge/"+f.mailboxID)
	if purgeResp.StatusCode != http.StatusOK {
		t.Fatalf("purge status=%d, want 200", purgeResp.StatusCode)
	}
	var purgeResult struct {
		Count        int64 `json:"count"`
		MailCount    int64 `json:"mail_count"`
		BlockedCount int64 `json:"blocked_count"`
	}
	if err := json.NewDecoder(purgeResp.Body).Decode(&purgeResult); err != nil {
		t.Fatal(err)
	}
	if purgeResult.Count != 2 || purgeResult.MailCount != 1 || purgeResult.BlockedCount != 1 {
		t.Fatalf("unexpected purge result: %+v", purgeResult)
	}
	var mailCount, blockedCount int
	if err := h.db.QueryRow(t.Context(), `
		SELECT
			(SELECT COUNT(*) FROM mails WHERE mailbox_id=$1),
			(SELECT COUNT(*) FROM blocked_mails WHERE mailbox_id=$1)
	`, f.mailboxID).Scan(&mailCount, &blockedCount); err != nil {
		t.Fatal(err)
	}
	if mailCount != 0 || blockedCount != 0 {
		t.Fatalf("purge left mail=%d quarantined=%d", mailCount, blockedCount)
	}

	var orgID string
	if err := h.db.QueryRow(t.Context(), `
		INSERT INTO organizations (name, owner_user_id)
		VALUES ('cleanup scope test', $1)
		RETURNING id::text
	`, f.userID).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = h.db.Exec(context.Background(), `DELETE FROM organizations WHERE id=$1`, orgID) })
	if _, err := h.db.Exec(t.Context(), `UPDATE mailboxes SET organization_id=$1 WHERE id=$2`, orgID, f.mailboxID); err != nil {
		t.Fatal(err)
	}
	if got := quarantineRequest(t, app, http.MethodGet, "/mailboxes/"+f.mailboxID+"/storage").StatusCode; got != http.StatusNotFound {
		t.Fatalf("organization mailbox storage status=%d, want 404", got)
	}
	if got := quarantineRequest(t, app, http.MethodPost, "/cleanup/purge/"+f.mailboxID).StatusCode; got != http.StatusForbidden {
		t.Fatalf("organization mailbox purge status=%d, want 403", got)
	}
}
