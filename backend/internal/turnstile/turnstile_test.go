package turnstile

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/pashagolub/pgxmock/v4"
)

func stubEndpoint(t *testing.T, status int, body string, capture func(*http.Request)) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if capture != nil {
			capture(r)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	original := verifyEndpoint
	verifyEndpoint = srv.URL
	t.Cleanup(func() { verifyEndpoint = original })
}

func TestLoadUsesEnvironmentOnlyWhenDatabaseHasNoTurnstileRows(t *testing.T) {
	t.Setenv("TURNSTILE_ENABLED", "true")
	t.Setenv("TURNSTILE_SITE_KEY", "env-site")
	t.Setenv("TURNSTILE_SECRET_KEY", "env-secret")
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()
	mock.ExpectQuery(`SELECT key, value`).WillReturnRows(pgxmock.NewRows([]string{"key", "value"}))

	got := loadWithQuerier(context.Background(), mock)
	if got != (Config{Enabled: true, SiteKey: "env-site", SecretKey: "env-secret"}) {
		t.Fatalf("Load() = %#v, want environment fallback", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestLoadDatabaseSourceDoesNotMixEnvironmentValues(t *testing.T) {
	t.Setenv("TURNSTILE_ENABLED", "true")
	t.Setenv("TURNSTILE_SITE_KEY", "env-site")
	t.Setenv("TURNSTILE_SECRET_KEY", "env-secret")
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()
	mock.ExpectQuery(`SELECT key, value`).WillReturnRows(pgxmock.NewRows([]string{"key", "value"}).
		AddRow("turnstile_enabled", "false").
		AddRow("turnstile_site_key", "").
		AddRow("turnstile_secret_key", ""))

	got := loadWithQuerier(context.Background(), mock)
	want := Config{FromDatabase: true}
	if got != want {
		t.Fatalf("Load() = %#v, want %#v", got, want)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestLoadExplicitEnvironmentFalseOverridesDatabaseEnabledState(t *testing.T) {
	t.Setenv("TURNSTILE_ENABLED", "false")
	t.Setenv("TURNSTILE_SITE_KEY", "env-site")
	t.Setenv("TURNSTILE_SECRET_KEY", "env-secret")
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()
	mock.ExpectQuery(`SELECT key, value`).WillReturnRows(pgxmock.NewRows([]string{"key", "value"}).
		AddRow("turnstile_enabled", "true").
		AddRow("turnstile_site_key", "db-site").
		AddRow("turnstile_secret_key", "db-secret"))

	got := loadWithQuerier(context.Background(), mock)
	want := Config{Enabled: false, SiteKey: "db-site", SecretKey: "db-secret", FromDatabase: true}
	if got != want || got.Active() {
		t.Fatalf("Load() = %#v, want %#v", got, want)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestLoadDatabaseFailureDoesNotSilentlySwitchToEnvironment(t *testing.T) {
	t.Setenv("TURNSTILE_ENABLED", "true")
	t.Setenv("TURNSTILE_SITE_KEY", "env-site")
	t.Setenv("TURNSTILE_SECRET_KEY", "env-secret")
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()
	mock.ExpectQuery(`SELECT key, value`).WillReturnError(errors.New("database unavailable"))

	got := loadWithQuerier(context.Background(), mock)
	if !got.FromDatabase || !got.Misconfigured() {
		t.Fatalf("Load() = %#v, want fail-closed misconfiguration", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestLoadExplicitEnvironmentFalseDisablesWhenDatabaseIsUnavailable(t *testing.T) {
	t.Setenv("TURNSTILE_ENABLED", "false")
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()
	mock.ExpectQuery(`SELECT key, value`).WillReturnError(errors.New("database unavailable"))

	got := loadWithQuerier(context.Background(), mock)
	want := Config{Enabled: false, FromDatabase: true}
	if got != want || got.Active() || got.Misconfigured() {
		t.Fatalf("Load() = %#v, want recovery switch to disable challenge", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestLoadEmptyEnvironmentDoesNotOverrideDatabase(t *testing.T) {
	t.Setenv("TURNSTILE_ENABLED", "")
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()
	mock.ExpectQuery(`SELECT key, value`).WillReturnRows(pgxmock.NewRows([]string{"key", "value"}).
		AddRow("turnstile_enabled", "true").
		AddRow("turnstile_site_key", "db-site").
		AddRow("turnstile_secret_key", "db-secret"))

	got := loadWithQuerier(context.Background(), mock)
	want := Config{Enabled: true, SiteKey: "db-site", SecretKey: "db-secret", FromDatabase: true}
	if got != want || !got.Active() {
		t.Fatalf("Load() = %#v, want %#v", got, want)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyAcceptsSuccessfulVerdict(t *testing.T) {
	stubEndpoint(t, http.StatusOK, `{"success":true}`, nil)
	if err := Verify(context.Background(), "secret", "token", "203.0.113.7"); err != nil {
		t.Fatalf("expected success, got %v", err)
	}
}

func TestVerifyRejectsNegativeVerdict(t *testing.T) {
	stubEndpoint(t, http.StatusOK, `{"success":false,"error-codes":["invalid-input-response"]}`, nil)
	err := Verify(context.Background(), "secret", "token", "")
	if !errors.Is(err, ErrRejected) {
		t.Fatalf("expected ErrRejected, got %v", err)
	}
}

// Cloudflare's own internal-error must surface as unavailable, not as a failed
// challenge, so the caller can tell an outage apart from a bot.
func TestVerifyTreatsInternalErrorAsUnavailable(t *testing.T) {
	stubEndpoint(t, http.StatusOK, `{"success":false,"error-codes":["internal-error"]}`, nil)
	err := Verify(context.Background(), "secret", "token", "")
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}

func TestVerifyTreatsNon200AsUnavailable(t *testing.T) {
	stubEndpoint(t, http.StatusBadGateway, "", nil)
	err := Verify(context.Background(), "secret", "token", "")
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}

func TestVerifyRejectsEmptyToken(t *testing.T) {
	stubEndpoint(t, http.StatusOK, `{"success":true}`, nil)
	if err := Verify(context.Background(), "secret", "  ", ""); !errors.Is(err, ErrRejected) {
		t.Fatalf("expected ErrRejected for empty token, got %v", err)
	}
}

// An unparseable remoteip would make Cloudflare reject a legitimate token, so
// it must be dropped rather than forwarded.
func TestVerifyOmitsInvalidRemoteIP(t *testing.T) {
	var sent url.Values
	stubEndpoint(t, http.StatusOK, `{"success":true}`, func(r *http.Request) {
		sent = r.PostForm
	})
	if err := Verify(context.Background(), "secret", "token", "not-an-ip"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := sent["remoteip"]; ok {
		t.Fatalf("invalid remoteip should not be forwarded, got %v", sent["remoteip"])
	}
}

func TestVerifyForwardsValidRemoteIP(t *testing.T) {
	var sent url.Values
	stubEndpoint(t, http.StatusOK, `{"success":true}`, func(r *http.Request) {
		sent = r.PostForm
	})
	if err := Verify(context.Background(), "secret", "token", "198.51.100.24"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := sent.Get("remoteip"); got != "198.51.100.24" {
		t.Fatalf("remoteip not forwarded, got %q", got)
	}
}

func TestActiveRequiresBothKeys(t *testing.T) {
	cases := []struct {
		name string
		cfg  Config
		want bool
	}{
		{"fully configured", Config{Enabled: true, SiteKey: "s", SecretKey: "k"}, true},
		{"disabled", Config{Enabled: false, SiteKey: "s", SecretKey: "k"}, false},
		{"missing secret", Config{Enabled: true, SiteKey: "s"}, false},
		{"missing site key", Config{Enabled: true, SecretKey: "k"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.cfg.Active(); got != tc.want {
				t.Fatalf("Active() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestMisconfiguredFailsOnlyWhenEnabledWithIncompleteKeys(t *testing.T) {
	cases := []struct {
		cfg  Config
		want bool
	}{
		{Config{Enabled: true, SiteKey: "site"}, true},
		{Config{Enabled: true, SecretKey: "secret"}, true},
		{Config{Enabled: true, SiteKey: "site", SecretKey: "secret"}, false},
		{Config{}, false},
	}
	for _, tc := range cases {
		if got := tc.cfg.Misconfigured(); got != tc.want {
			t.Fatalf("Misconfigured() = %v, want %v for %#v", got, tc.want, tc.cfg)
		}
	}
}
