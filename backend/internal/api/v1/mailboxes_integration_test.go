package v1

// Integration coverage for mailbox creation is skipped unless TEST_DATABASE_URL
// points to an isolated PostgreSQL database with all migrations applied.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func newMailboxCreateTestDB(t *testing.T) *pgxpool.Pool {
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

func createMailboxTestUser(t *testing.T, db *pgxpool.Pool, mailboxLimit int) string {
	t.Helper()
	var id string
	err := db.QueryRow(context.Background(), `
		INSERT INTO users (username, provider, is_active, quota_mailboxes_override)
		VALUES ($1, 'local', true, $2)
		RETURNING id::text
	`, "mailbox-test-"+uuid.NewString(), mailboxLimit).Scan(&id)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, id) })
	return id
}

func createMailboxTestDomain(t *testing.T, db *pgxpool.Pool) (string, string) {
	t.Helper()
	domain := "mailbox-" + uuid.NewString() + ".example"
	var id string
	err := db.QueryRow(context.Background(), `
		INSERT INTO domains (domain, is_active, allow_registration, min_level, organization_id)
		VALUES ($1, true, true, 0, NULL)
		RETURNING id::text
	`, domain).Scan(&id)
	if err != nil {
		t.Fatalf("insert domain: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `DELETE FROM mailboxes WHERE domain_id=$1`, id)
		_, _ = db.Exec(context.Background(), `DELETE FROM domains WHERE id=$1`, id)
	})
	return id, domain
}

func newMailboxCreateTestApp(db *pgxpool.Pool, userID string) *fiber.App {
	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("user_id", userID)
		c.Locals("is_admin", false)
		return c.Next()
	})
	app.Post("/mailboxes", NewMailboxHandler(db).Create)
	return app
}

func postCreateMailbox(app *fiber.App, localPart, domainID string) (*http.Response, error) {
	body, _ := json.Marshal(map[string]string{"local_part": localPart, "domain_id": domainID})
	req := httptest.NewRequest(http.MethodPost, "/mailboxes", bytes.NewReader(body))
	req.Header.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
	return app.Test(req, -1)
}

func TestMailboxCreateWithoutDomainUsesActiveAdminDefault(t *testing.T) {
	db := newMailboxCreateTestDB(t)
	ctx := context.Background()
	userID := createMailboxTestUser(t, db, 5)
	_, _ = createMailboxTestDomain(t, db) // another active candidate
	defaultDomainID, defaultDomain := createMailboxTestDomain(t, db)

	var oldSetting []byte
	oldSettingErr := db.QueryRow(ctx, `SELECT value FROM settings WHERE key='default_domain'`).Scan(&oldSetting)
	if oldSettingErr != nil && !errors.Is(oldSettingErr, pgx.ErrNoRows) {
		t.Fatalf("read old default domain: %v", oldSettingErr)
	}
	t.Cleanup(func() {
		if errors.Is(oldSettingErr, pgx.ErrNoRows) {
			_, _ = db.Exec(context.Background(), `DELETE FROM settings WHERE key='default_domain'`)
		} else if oldSettingErr == nil {
			_, _ = db.Exec(context.Background(), `
				INSERT INTO settings (key, value, updated_at) VALUES ('default_domain', $1::jsonb, NOW())
				ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=NOW()
			`, string(oldSetting))
		}
	})
	if _, err := db.Exec(ctx, `
		INSERT INTO settings (key, value, updated_at) VALUES ('default_domain', to_jsonb($1::text), NOW())
		ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=NOW()
	`, defaultDomain); err != nil {
		t.Fatalf("set default domain: %v", err)
	}

	resp, err := postCreateMailbox(newMailboxCreateTestApp(db, userID), "uses-default", "")
	if err != nil {
		t.Fatalf("create mailbox: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want 201", resp.StatusCode)
	}
	var created struct {
		Address string `json:"address"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if created.Address != "uses-default@"+defaultDomain {
		t.Fatalf("created mailbox = %+v, want address on %s", created, defaultDomain)
	}
	var storedDomainID string
	if err := db.QueryRow(ctx, `SELECT domain_id::text FROM mailboxes WHERE user_id=$1 AND local_part='uses-default'`, userID).Scan(&storedDomainID); err != nil {
		t.Fatalf("read created mailbox domain: %v", err)
	}
	if storedDomainID != defaultDomainID {
		t.Fatalf("stored domain_id = %s, want %s", storedDomainID, defaultDomainID)
	}
}

func TestConcurrentMailboxCreatesCannotCrossFinalQuotaSlot(t *testing.T) {
	db := newMailboxCreateTestDB(t)
	ctx := context.Background()
	userID := createMailboxTestUser(t, db, 1)
	domainID, _ := createMailboxTestDomain(t, db)
	app := newMailboxCreateTestApp(db, userID)

	start := make(chan struct{})
	statuses := make(chan int, 2)
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			<-start
			resp, err := postCreateMailbox(app, fmt.Sprintf("parallel-%d", index), domainID)
			if err != nil {
				errs <- err
				return
			}
			defer resp.Body.Close()
			statuses <- resp.StatusCode
		}(i)
	}
	close(start)
	wg.Wait()
	close(statuses)
	close(errs)
	for err := range errs {
		t.Errorf("request error: %v", err)
	}

	counts := map[int]int{}
	for status := range statuses {
		counts[status]++
	}
	if counts[http.StatusCreated] != 1 || counts[http.StatusForbidden] != 1 {
		t.Fatalf("statuses = %v, want one 201 and one 403", counts)
	}
	var count int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM mailboxes WHERE user_id=$1 AND organization_id IS NULL`, userID).Scan(&count); err != nil {
		t.Fatalf("count mailboxes: %v", err)
	}
	if count != 1 {
		t.Fatalf("mailbox count = %d, want hard limit 1", count)
	}
}

type orgMailboxQuotaFixture struct {
	userID, organizationID, planID, domainID string
}

func createOrgMailboxQuotaFixture(t *testing.T, db *pgxpool.Pool, maxMailboxes int) orgMailboxQuotaFixture {
	t.Helper()
	ctx := t.Context()
	var f orgMailboxQuotaFixture
	if err := db.QueryRow(ctx, `
		INSERT INTO users (username, provider, is_active)
		VALUES ($1, 'local', true)
		RETURNING id::text
	`, "org-mailbox-owner-"+uuid.NewString()).Scan(&f.userID); err != nil {
		t.Fatalf("insert org owner: %v", err)
	}
	if err := db.QueryRow(ctx, `
		INSERT INTO organizations (name, owner_user_id, status)
		VALUES ($1, $2, 'active')
		RETURNING id::text
	`, "mailbox-org-"+uuid.NewString(), f.userID).Scan(&f.organizationID); err != nil {
		t.Fatalf("insert org: %v", err)
	}
	if _, err := db.Exec(ctx, `
		INSERT INTO org_members (org_id, user_id, nodeloc_username, role, status, activated_at)
		VALUES ($1, $2, $3, 'owner', 'active', NOW())
	`, f.organizationID, f.userID, "mailbox-owner-"+uuid.NewString()); err != nil {
		t.Fatalf("insert org member: %v", err)
	}
	if err := db.QueryRow(ctx, `
		INSERT INTO plans (name, scope, period_days, max_domains, max_mailboxes, storage_mb, send_per_day, is_active)
		VALUES ($1, 'business', 30, 1, $2, 1024, 100, true)
		RETURNING id::text
	`, "mailbox-plan-"+uuid.NewString(), maxMailboxes).Scan(&f.planID); err != nil {
		t.Fatalf("insert org plan: %v", err)
	}
	if _, err := db.Exec(ctx, `
		INSERT INTO subscriptions (org_id, plan_id, status, expires_at)
		VALUES ($1, $2, 'active', NOW() + INTERVAL '1 day')
	`, f.organizationID, f.planID); err != nil {
		t.Fatalf("insert org subscription: %v", err)
	}
	if err := db.QueryRow(ctx, `
		INSERT INTO domains (domain, is_active, organization_id, verification_status, verified_at)
		VALUES ($1, true, $2, 'verified', NOW())
		RETURNING id::text
	`, "org-mailbox-"+uuid.NewString()+".example", f.organizationID).Scan(&f.domainID); err != nil {
		t.Fatalf("insert org domain: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `DELETE FROM organizations WHERE id=$1`, f.organizationID)
		_, _ = db.Exec(context.Background(), `DELETE FROM plans WHERE id=$1`, f.planID)
		_, _ = db.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, f.userID)
	})
	return f
}

func newOrgMailboxCreateTestApp(db *pgxpool.Pool, userID string) *fiber.App {
	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("user_id", userID)
		c.Locals("is_admin", false)
		return c.Next()
	})
	app.Post("/orgs/:id/mailboxes", NewOrgMailboxHandler(db).Create)
	return app
}

func postCreateOrgMailbox(app *fiber.App, organizationID, localPart, domainID string) (*http.Response, error) {
	body, _ := json.Marshal(map[string]string{"local_part": localPart, "domain_id": domainID})
	req := httptest.NewRequest(http.MethodPost, "/orgs/"+organizationID+"/mailboxes", bytes.NewReader(body))
	req.Header.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
	return app.Test(req, -1)
}

func TestConcurrentOrganizationMailboxCreatesCannotCrossPlanLimit(t *testing.T) {
	db := newMailboxCreateTestDB(t)
	f := createOrgMailboxQuotaFixture(t, db, 1)
	app := newOrgMailboxCreateTestApp(db, f.userID)

	start := make(chan struct{})
	statuses := make(chan int, 2)
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			<-start
			resp, err := postCreateOrgMailbox(app, f.organizationID, fmt.Sprintf("org-parallel-%d", index), f.domainID)
			if err != nil {
				errs <- err
				return
			}
			defer resp.Body.Close()
			statuses <- resp.StatusCode
		}(i)
	}
	close(start)
	wg.Wait()
	close(statuses)
	close(errs)
	for err := range errs {
		t.Errorf("request error: %v", err)
	}

	counts := map[int]int{}
	for status := range statuses {
		counts[status]++
	}
	if counts[http.StatusCreated] != 1 || counts[http.StatusForbidden] != 1 {
		t.Fatalf("statuses = %v, want one 201 and one 403", counts)
	}
	var count int
	if err := db.QueryRow(t.Context(), `SELECT count(*) FROM mailboxes WHERE organization_id=$1`, f.organizationID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("organization mailbox count = %d, want 1", count)
	}
}
