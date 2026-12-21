package v1

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	pgxmock "github.com/pashagolub/pgxmock/v4"
)

func TestListVerifiedOrgBrandingDomainsOnlyReturnsVerifiedDomains(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()

	mock.ExpectQuery(`(?s)FROM domains.*verification_status='verified'.*verified_at IS NOT NULL`).
		WithArgs("org-1").
		WillReturnRows(pgxmock.NewRows([]string{"domain"}).AddRow("mail.example.com"))

	domains, err := listVerifiedOrgBrandingDomains(t.Context(), mock, "org-1")
	if err != nil {
		t.Fatalf("listVerifiedOrgBrandingDomains() error = %v", err)
	}
	if len(domains) != 1 || domains[0] != "mail.example.com" {
		t.Fatalf("domains = %#v, want [mail.example.com]", domains)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}

func TestQueryOrgForHostRequiresVerifiedDomain(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()

	mock.ExpectQuery(`(?s)FROM domains d.*d\.verification_status = 'verified'.*d\.verified_at IS NOT NULL.*o\.status IN.*EXISTS.*FROM subscriptions s.*s\.status='active'.*s\.status='grace'.*p\.scope`).
		WithArgs("mail.example.com").
		WillReturnRows(pgxmock.NewRows([]string{
			"id", "name", "brand_name", "brand_primary_color", "logo_key", "logo_version",
		}).AddRow("org-1", "Example Org", "Example Mail", "#6633ff", "logos/org-1.png", "42"))

	org, ok := queryOrgForHost(t.Context(), mock, "mail.example.com")
	if !ok {
		t.Fatal("queryOrgForHost() did not resolve a verified domain")
	}
	if org.id != "org-1" || org.brandName != "Example Mail" {
		t.Fatalf("org = %#v, want org-1 / Example Mail", org)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}

func TestQueryEntitledOrgLogoRequiresCurrentEntitlementAndGlobalSetting(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()

	mock.ExpectQuery(`(?s)FROM organizations o.*o\.status IN.*org_branding_enabled.*EXISTS.*FROM subscriptions sub.*sub\.status='active'.*sub\.status='grace'.*p\.scope`).
		WithArgs("org-1").
		WillReturnRows(pgxmock.NewRows([]string{"logo_key", "logo_content_type"}).
			AddRow("logos/org-1.png", "image/png"))

	key, contentType, ok := queryEntitledOrgLogo(t.Context(), mock, "org-1")
	if !ok || key != "logos/org-1.png" || contentType != "image/png" {
		t.Fatalf("queryEntitledOrgLogo() = %q, %q, %v", key, contentType, ok)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}

func TestQueryOrgForHostRequiresCurrentBrandingEntitlement(t *testing.T) {
	db := newMailboxCreateTestDB(t)
	var oldBrandingSetting []byte
	oldBrandingSettingErr := db.QueryRow(t.Context(), `SELECT value FROM settings WHERE key='org_branding_enabled'`).Scan(&oldBrandingSetting)
	t.Cleanup(func() {
		if oldBrandingSettingErr == nil {
			_, _ = db.Exec(context.Background(), `
				INSERT INTO settings (key, value, updated_at) VALUES ('org_branding_enabled', $1::jsonb, NOW())
				ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=NOW()
			`, string(oldBrandingSetting))
		} else {
			_, _ = db.Exec(context.Background(), `DELETE FROM settings WHERE key='org_branding_enabled'`)
		}
	})
	var planID string
	if err := db.QueryRow(t.Context(), `
		INSERT INTO plans (name, scope, period_days, max_domains, max_mailboxes, storage_mb, send_per_day, is_active)
		VALUES ($1, 'business', 30, 1, 1, 100, 100, true)
		RETURNING id::text
	`, "branding-entitlement-"+uuid.NewString()).Scan(&planID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec(context.Background(), `DELETE FROM plans WHERE id=$1`, planID) })

	tests := []struct {
		name               string
		organizationStatus string
		subscriptionStatus string
		expiresIn          time.Duration
		brandingEnabled    bool
		wantHost           bool
		wantLogo           bool
	}{
		{name: "active", organizationStatus: "active", subscriptionStatus: "active", expiresIn: time.Hour, brandingEnabled: true, wantHost: true, wantLogo: true},
		{name: "grace", organizationStatus: "grace", subscriptionStatus: "grace", expiresIn: -time.Hour, brandingEnabled: true, wantHost: true, wantLogo: true},
		{name: "expired subscription", organizationStatus: "active", subscriptionStatus: "expired", expiresIn: -time.Hour, brandingEnabled: true},
		{name: "expired organization", organizationStatus: "expired", subscriptionStatus: "active", expiresIn: time.Hour, brandingEnabled: true},
		{name: "suspended organization", organizationStatus: "suspended", subscriptionStatus: "active", expiresIn: time.Hour, brandingEnabled: true},
		{name: "globally disabled", organizationStatus: "active", subscriptionStatus: "active", expiresIn: time.Hour, wantHost: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := db.Exec(t.Context(), `
				INSERT INTO settings (key, value, updated_at) VALUES ('org_branding_enabled', to_jsonb($1::boolean), NOW())
				ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=NOW()
			`, test.brandingEnabled); err != nil {
				t.Fatal(err)
			}
			suffix := uuid.NewString()
			var userID, orgID string
			if err := db.QueryRow(t.Context(), `
				INSERT INTO users (username, provider, is_active)
				VALUES ($1, 'local', true) RETURNING id::text
			`, "branding-user-"+suffix).Scan(&userID); err != nil {
				t.Fatal(err)
			}
			if err := db.QueryRow(t.Context(), `
				INSERT INTO organizations (name, owner_user_id, status)
				VALUES ($1, $2, $3) RETURNING id::text
			`, "branding-org-"+suffix, userID, test.organizationStatus).Scan(&orgID); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				_, _ = db.Exec(context.Background(), `DELETE FROM organizations WHERE id=$1`, orgID)
				_, _ = db.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, userID)
			})
			host := "branding-" + suffix + ".example.test"
			if _, err := db.Exec(t.Context(), `
				INSERT INTO domains (domain, is_active, organization_id, verification_status, verified_at)
				VALUES ($1, true, $2, 'verified', NOW())
			`, host, orgID); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(t.Context(), `
				INSERT INTO subscriptions (org_id, plan_id, status, expires_at)
				VALUES ($1, $2, $3, $4)
			`, orgID, planID, test.subscriptionStatus, time.Now().Add(test.expiresIn)); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(t.Context(), `
				UPDATE organizations
				SET logo_key='logos/test.png', logo_content_type='image/png'
				WHERE id=$1
			`, orgID); err != nil {
				t.Fatal(err)
			}

			org, ok := queryOrgForHost(t.Context(), db, host)
			if ok != test.wantHost {
				t.Fatalf("queryOrgForHost() ok=%v, want %v (org=%+v)", ok, test.wantHost, org)
			}
			if test.wantHost && org.id != orgID {
				t.Fatalf("queryOrgForHost() org=%+v, want id %s", org, orgID)
			}
			logoKey, contentType, logoOK := queryEntitledOrgLogo(t.Context(), db, orgID)
			if logoOK != test.wantLogo {
				t.Fatalf("queryEntitledOrgLogo() ok=%v, want %v", logoOK, test.wantLogo)
			}
			if test.wantLogo && (logoKey != "logos/test.png" || contentType != "image/png") {
				t.Fatalf("queryEntitledOrgLogo() = %q, %q", logoKey, contentType)
			}
		})
	}
}

func TestQueryOrgForHostDoesNotResolveWithoutVerifiedMatch(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()

	mock.ExpectQuery(`(?s)FROM domains d.*d\.verification_status = 'verified'.*d\.verified_at IS NOT NULL`).
		WithArgs("pending.example.com").
		WillReturnRows(pgxmock.NewRows([]string{
			"id", "name", "brand_name", "brand_primary_color", "logo_key", "logo_version",
		}))

	if org, ok := queryOrgForHost(t.Context(), mock, "pending.example.com"); ok {
		t.Fatalf("queryOrgForHost() resolved unverified host as %#v", org)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}
