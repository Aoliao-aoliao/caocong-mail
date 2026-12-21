package v1

// Integration test for the mail list search filters (q + advanced fields).
// Skipped unless TEST_DATABASE_URL points at an isolated PostgreSQL database
// with every migration applied. Each test creates and removes its own fixture.

import (
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type mailSearchFixture struct {
	userID, domainID, mailboxID, folderID, labelID string
}

func createMailSearchFixture(t *testing.T, db *pgxpool.Pool) mailSearchFixture {
	t.Helper()
	ctx := t.Context()
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatalf("begin fixture transaction: %v", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(context.Background())
		}
	}()

	suffix := uuid.NewString()
	domainName := "search-" + suffix + ".example.test"
	address := "search@" + domainName
	f := mailSearchFixture{}

	if err := tx.QueryRow(ctx, `
		INSERT INTO users (username, provider, is_active)
		VALUES ($1, 'local', true)
		RETURNING id::text
	`, "search-fixture-"+suffix).Scan(&f.userID); err != nil {
		t.Fatalf("insert search fixture user: %v", err)
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO domains (domain, is_active)
		VALUES ($1, true)
		RETURNING id::text
	`, domainName).Scan(&f.domainID); err != nil {
		t.Fatalf("insert search fixture domain: %v", err)
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO mailboxes (user_id, domain_id, local_part, address)
		VALUES ($1, $2, 'search', $3)
		RETURNING id::text
	`, f.userID, f.domainID, address).Scan(&f.mailboxID); err != nil {
		t.Fatalf("insert search fixture mailbox: %v", err)
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO folders (mailbox_id, name)
		VALUES ($1, 'Custom')
		RETURNING id::text
	`, f.mailboxID).Scan(&f.folderID); err != nil {
		t.Fatalf("insert search fixture folder: %v", err)
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO labels (user_id, name, color)
		VALUES ($1, 'Invoices', '#3b82f6')
		RETURNING id::text
	`, f.userID).Scan(&f.labelID); err != nil {
		t.Fatalf("insert search fixture label: %v", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO mails (
			mailbox_id, from_addr, to_addrs, subject, body_text,
			size_bytes, is_read, received_at
		) VALUES
			($1, 'boss@example.test', ARRAY[$2], '会议通知', '项目会议安排', 100, true, '2026-06-15T12:00:00Z'),
			($1, 'news@example.test', ARRAY[$2], 'Newsletter', 'weekly digest', 500, true, '2026-02-15T12:00:00Z')
	`, f.mailboxID, address); err != nil {
		t.Fatalf("insert search fixture inbox mails: %v", err)
	}

	var invoiceID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO mails (
			mailbox_id, from_addr, to_addrs, subject, body_text,
			size_bytes, has_attachment, is_read, received_at
		) VALUES ($1, 'billing@acme.example', ARRAY[$2], 'Invoice March',
			'March invoice details', 2000, true, false, '2026-03-15T12:00:00Z')
		RETURNING id::text
	`, f.mailboxID, address).Scan(&invoiceID); err != nil {
		t.Fatalf("insert search fixture invoice: %v", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE mails SET is_starred=true
		WHERE mailbox_id=$1 AND subject='Newsletter'
	`, f.mailboxID); err != nil {
		t.Fatalf("flag search fixture newsletter: %v", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO mails (
			mailbox_id, from_addr, to_addrs, subject, body_text,
			size_bytes, is_deleted, received_at
		) VALUES ($1, 'archive@acme.example', ARRAY[$2], 'Old Invoice',
			'old invoice', 900, true, '2026-01-15T12:00:00Z')
	`, f.mailboxID, address); err != nil {
		t.Fatalf("insert search fixture trash mail: %v", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO mails (
			mailbox_id, folder_id, from_addr, to_addrs, subject, body_text,
			size_bytes, received_at
		) VALUES ($1, $2, 'folder@acme.example', ARRAY[$3], 'Folder mail invoice',
			'folder invoice', 800, '2026-04-15T12:00:00Z')
	`, f.mailboxID, f.folderID, address); err != nil {
		t.Fatalf("insert search fixture custom-folder mail: %v", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO mail_labels (mail_id, label_id) VALUES ($1, $2)
	`, invoiceID, f.labelID); err != nil {
		t.Fatalf("label search fixture invoice: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit search fixture: %v", err)
	}
	committed = true

	t.Cleanup(func() {
		cleanupCtx := context.Background()
		cleanupTx, err := db.Begin(cleanupCtx)
		if err != nil {
			t.Errorf("begin search fixture cleanup: %v", err)
			return
		}
		defer cleanupTx.Rollback(cleanupCtx)
		if _, err := cleanupTx.Exec(cleanupCtx, `DELETE FROM users WHERE id=$1`, f.userID); err != nil {
			t.Errorf("delete search fixture user: %v", err)
			return
		}
		if _, err := cleanupTx.Exec(cleanupCtx, `DELETE FROM domains WHERE id=$1`, f.domainID); err != nil {
			t.Errorf("delete search fixture domain: %v", err)
			return
		}
		if err := cleanupTx.Commit(cleanupCtx); err != nil {
			t.Errorf("commit search fixture cleanup: %v", err)
		}
	})
	return f
}

func newSearchTestApp(t *testing.T) (*fiber.App, mailSearchFixture) {
	db := newMailboxCreateTestDB(t)
	f := createMailSearchFixture(t, db)
	h := NewMailHandler(db)
	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("user_id", f.userID)
		c.Locals("is_admin", false)
		return c.Next()
	})
	app.Get("/mailboxes/:mbId/mails", h.List)
	app.Get("/mails", h.ListAll)
	return app, f
}

func listSubjects(t *testing.T, app *fiber.App, url string) ([]string, float64) {
	t.Helper()
	resp, err := app.Test(httptest.NewRequest("GET", url, nil), -1)
	if err != nil {
		t.Fatalf("%s: %v", url, err)
	}
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		t.Fatalf("%s: status %d body %s", url, resp.StatusCode, body)
	}
	var out struct {
		Mails []struct {
			Subject string `json:"subject"`
		} `json:"mails"`
		Total float64 `json:"total"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("%s: bad json %s", url, body)
	}
	subjects := make([]string, 0, len(out.Mails))
	for _, m := range out.Mails {
		subjects = append(subjects, m.Subject)
	}
	return subjects, out.Total
}

func expectSubjects(t *testing.T, app *fiber.App, url string, want ...string) {
	t.Helper()
	got, total := listSubjects(t, app, url)
	if len(got) != len(want) {
		t.Fatalf("%s: got %v want %v", url, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%s: got %v want %v", url, got, want)
		}
	}
	if int(total) != len(want) {
		t.Fatalf("%s: total=%v want %d", url, total, len(want))
	}
}

func TestMailListSearchFilters(t *testing.T) {
	app, fixture := newSearchTestApp(t)
	base := "/mailboxes/" + fixture.mailboxID + "/mails"

	// Baseline: no filters — all inbox mail, newest first.
	expectSubjects(t, app, base+"?folder=INBOX", "会议通知", "Invoice March", "Newsletter")

	// Keyword search: subject, body, sender; excludes trash + custom-folder mail.
	expectSubjects(t, app, base+"?folder=INBOX&q=invoice", "Invoice March")
	// CJK keyword.
	expectSubjects(t, app, base+"?folder=INBOX&q=%E4%BC%9A%E8%AE%AE", "会议通知")
	// Body-only match.
	expectSubjects(t, app, base+"?folder=INBOX&q=digest", "Newsletter")
	// No match.
	expectSubjects(t, app, base+"?folder=INBOX&q=zzznope")

	// Advanced filters.
	expectSubjects(t, app, base+"?folder=INBOX&from=acme", "Invoice March")
	expectSubjects(t, app, base+"?folder=INBOX&subject=news", "Newsletter")
	expectSubjects(t, app, base+"?folder=INBOX&isRead=false", "Invoice March")
	expectSubjects(t, app, base+"?folder=INBOX&isFlagged=true", "Newsletter")
	expectSubjects(t, app, base+"?folder=INBOX&hasAttachment=true", "Invoice March")
	expectSubjects(t, app, base+"?folder=INBOX&minSize=1000", "Invoice March")
	expectSubjects(t, app, base+"?folder=INBOX&maxSize=150", "会议通知")
	expectSubjects(t, app, base+"?folder=INBOX&startDate=2026-06-10&endDate=2026-06-20", "会议通知")
	// Combined.
	expectSubjects(t, app, base+"?folder=INBOX&q=invoice&isRead=false&hasAttachment=true", "Invoice March")

	// Trash search.
	expectSubjects(t, app, base+"?folder=TRASH&q=invoice", "Old Invoice")
	expectSubjects(t, app, base+"?folder=TRASH&q=zzznope")

	// Custom folder search.
	expectSubjects(t, app, base+"?folder_id="+fixture.folderID+"&q=invoice", "Folder mail invoice")
	expectSubjects(t, app, base+"?folder_id="+fixture.folderID+"&q=zzznope")

	// Tag view + search (exercises tag/filter placeholder numbering).
	expectSubjects(t, app, base+"?tag="+fixture.labelID+"&q=invoice", "Invoice March")
	expectSubjects(t, app, base+"?tag="+fixture.labelID+"&q=zzznope")

	// All-mailboxes endpoint.
	expectSubjects(t, app, "/mails?folder=INBOX&q=invoice", "Invoice March")
	expectSubjects(t, app, "/mails?folder=INBOX&q=%E4%BC%9A%E8%AE%AE", "会议通知")
	expectSubjects(t, app, "/mails?tag="+fixture.labelID+"&q=invoice", "Invoice March")
	expectSubjects(t, app, "/mails?folder=INBOX", "会议通知", "Invoice March", "Newsletter")
}
