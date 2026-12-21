package v1

// Integration coverage for the public authentication policy. It is skipped
// unless TEST_DATABASE_URL points to an isolated PostgreSQL database with all
// migrations applied.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func replacePublicPolicyBooleanSetting(t *testing.T, db *pgxpool.Pool, key string, value bool) {
	t.Helper()
	if _, err := db.Exec(t.Context(), `
		INSERT INTO settings (key, value, updated_at)
		VALUES ($1, to_jsonb($2::boolean), NOW())
		ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=NOW()
	`, key, value); err != nil {
		t.Fatalf("set %s: %v", key, err)
	}
}

func preservePublicPolicySetting(t *testing.T, db *pgxpool.Pool, key string) {
	t.Helper()
	var oldValue []byte
	err := db.QueryRow(t.Context(), `SELECT value FROM settings WHERE key=$1`, key).Scan(&oldValue)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("read %s: %v", key, err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		if errors.Is(err, pgx.ErrNoRows) {
			_, _ = db.Exec(ctx, `DELETE FROM settings WHERE key=$1`, key)
			return
		}
		_, _ = db.Exec(ctx, `
			INSERT INTO settings (key, value, updated_at)
			VALUES ($1, $2::jsonb, NOW())
			ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=NOW()
		`, key, string(oldValue))
	})
}

func readPublicEmailVerificationPolicy(t *testing.T, app *fiber.App) bool {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/branding?host=.", nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("request public branding: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("public branding status=%d body=%s", resp.StatusCode, body)
	}
	if got := resp.Header.Get("Cache-Control"); got != "no-store" {
		t.Fatalf("public branding Cache-Control=%q, want no-store", got)
	}
	var payload struct {
		EmailVerificationEnabled *bool `json:"email_verification_enabled"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode public branding: %v", err)
	}
	if payload.EmailVerificationEnabled == nil {
		t.Fatalf("public branding omitted email_verification_enabled: %s", body)
	}
	return *payload.EmailVerificationEnabled
}

func TestPublicBrandingReflectsLiveEmailVerificationPolicy(t *testing.T) {
	db := newMailboxCreateTestDB(t)
	preservePublicPolicySetting(t, db, "email_verification_enabled")

	app := fiber.New()
	app.Get("/branding", NewPublicHandler(db).Branding)

	replacePublicPolicyBooleanSetting(t, db, "email_verification_enabled", false)
	if got := readPublicEmailVerificationPolicy(t, app); got {
		t.Fatal("public branding reported email verification enabled after disabling it")
	}

	// Reuse the same application instance to prove the endpoint reads the live
	// setting rather than retaining a stale policy response in process memory.
	replacePublicPolicyBooleanSetting(t, db, "email_verification_enabled", true)
	if got := readPublicEmailVerificationPolicy(t, app); !got {
		t.Fatal("public branding reported email verification disabled after enabling it")
	}
}
