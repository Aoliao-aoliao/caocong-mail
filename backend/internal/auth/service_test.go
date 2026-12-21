package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"
	"github.com/redis/go-redis/v9"

	"github.com/nodemail/backend/internal/models"
)

type encryptedOAuthTokenArg struct {
	service *Service
	want    string
}

func (arg encryptedOAuthTokenArg) Match(value interface{}) bool {
	encrypted, ok := value.(string)
	return ok && strings.HasPrefix(encrypted, "enc:") && encrypted != arg.want && arg.service.decryptOAuthToken(encrypted) == arg.want
}

func TestRequireRegistrationEnabled(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		dbErr   error
		wantErr error
	}{
		{name: "enabled boolean", value: "true"},
		{name: "enabled json string", value: `"true"`},
		{name: "disabled", value: "false", wantErr: ErrRegistrationDisabled},
		{name: "invalid value fails closed", value: "maybe", wantErr: ErrRegistrationUnavailable},
		{name: "database failure fails closed", dbErr: errors.New("database unavailable"), wantErr: ErrRegistrationUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock, err := pgxmock.NewPool()
			if err != nil {
				t.Fatalf("pgxmock.NewPool() error = %v", err)
			}
			defer mock.Close()
			expect := mock.ExpectQuery(regexp.QuoteMeta(`SELECT value FROM settings WHERE key='registration_enabled'`))
			if tt.dbErr != nil {
				expect.WillReturnError(tt.dbErr)
			} else {
				expect.WillReturnRows(pgxmock.NewRows([]string{"value"}).AddRow(tt.value))
			}
			svc := &Service{db: mock}
			gotErr := svc.RequireRegistrationEnabled(t.Context())
			if !errors.Is(gotErr, tt.wantErr) {
				t.Fatalf("RequireRegistrationEnabled() error = %v, want %v", gotErr, tt.wantErr)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("database expectations were not met: %v", err)
			}
		})
	}
}

func TestNewNodeLocAccountHonorsAdmissionAndRegistrationPolicies(t *testing.T) {
	tests := []struct {
		name             string
		minimum          string
		registrationOpen bool
		userinfo         string
		wantErr          error
		wantText         string
	}{
		{name: "below minimum", minimum: "tl3", registrationOpen: true, userinfo: `{"id":"new-node-user","username":"newbie","trust_level":2}`, wantText: "minimum access requirement"},
		{name: "missing level", minimum: "", registrationOpen: true, userinfo: `{"id":"new-node-user","username":"newbie"}`, wantText: "recognized trust level"},
		{name: "registration closed", minimum: "tl0", registrationOpen: false, userinfo: `{"id":"new-node-user","username":"newbie","trust_level":2}`, wantErr: ErrRegistrationDisabled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock, err := pgxmock.NewPool()
			if err != nil {
				t.Fatalf("pgxmock.NewPool() error = %v", err)
			}
			defer mock.Close()

			userinfo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tt.userinfo))
			}))
			defer userinfo.Close()
			svc := &Service{db: mock, secret: []byte("test-secret")}
			mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, userinfo_url, is_enabled FROM oauth_providers WHERE name = $1`)).
				WithArgs("nodeloc").
				WillReturnRows(pgxmock.NewRows([]string{"id", "name", "userinfo_url", "is_enabled"}).AddRow(uuid.New(), "nodeloc", userinfo.URL, true))
			mock.ExpectBegin()
			mock.ExpectExec(`SELECT pg_advisory_xact_lock`).WithArgs("nodeloc:new-node-user").WillReturnResult(pgxmock.NewResult("SELECT", 1))
			policy := fmt.Sprintf(`{"default_local_level":0,"min_external_level":%q,"sync_on_login":true,"mappings":{"tl0":0,"tl1":1,"tl2":2,"tl3":3,"tl4":4}}`, tt.minimum)
			mock.ExpectQuery(regexp.QuoteMeta(`SELECT value FROM settings WHERE key='external_level_policy'`)).
				WillReturnRows(pgxmock.NewRows([]string{"value"}).AddRow(policy))
			mock.ExpectQuery(`FROM oauth_account_bindings b JOIN users u ON u.id = b.user_id`).
				WithArgs("nodeloc", "new-node-user").WillReturnError(pgx.ErrNoRows)
			mock.ExpectQuery(`SELECT id, is_active FROM users WHERE external_id = \$1 AND provider = \$2`).
				WithArgs("new-node-user", "nodeloc").WillReturnError(pgx.ErrNoRows)
			if tt.wantErr != nil {
				mock.ExpectQuery(regexp.QuoteMeta(`SELECT value FROM settings WHERE key='registration_enabled'`)).
					WillReturnRows(pgxmock.NewRows([]string{"value"}).AddRow(strconv.FormatBool(tt.registrationOpen)))
			}
			mock.ExpectRollback()

			_, gotErr := svc.oauthCallbackWithTokenData(t.Context(), "nodeloc", oauthTokenData{AccessToken: "token"})
			if tt.wantErr != nil && !errors.Is(gotErr, tt.wantErr) {
				t.Fatalf("oauthCallbackWithTokenData() error = %v, want %v", gotErr, tt.wantErr)
			}
			if tt.wantText != "" && !strings.Contains(fmt.Sprint(gotErr), tt.wantText) {
				t.Fatalf("oauthCallbackWithTokenData() error = %v, want text %q", gotErr, tt.wantText)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("database expectations were not met: %v", err)
			}
		})
	}
}

func TestDisabledDatabaseNodeLocProviderCannotFallBackToEnvironment(t *testing.T) {
	t.Setenv("NODELOC_CLIENT_ID", "environment-client")
	t.Setenv("NODELOC_CLIENT_SECRET", "environment-secret")
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()
	svc := &Service{db: mock}

	mock.ExpectQuery(`SELECT client_id, auth_url, scopes, is_enabled FROM oauth_providers`).
		WithArgs("nodeloc").
		WillReturnRows(pgxmock.NewRows([]string{"client_id", "auth_url", "scopes", "is_enabled"}).
			AddRow("database-client", "https://example.com/authorize", "openid", false))
	if _, err := svc.loadOAuthProviderForCodeFlow(t.Context(), "nodeloc", false); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("loadOAuthProviderForCodeFlow() error = %v, want provider disabled", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, userinfo_url, is_enabled FROM oauth_providers WHERE name = $1`)).
		WithArgs("nodeloc").
		WillReturnRows(pgxmock.NewRows([]string{"id", "name", "userinfo_url", "is_enabled"}).
			AddRow(uuid.New(), "nodeloc", "https://example.com/userinfo", false))
	if _, err := svc.oauthCallbackWithTokenData(t.Context(), "nodeloc", oauthTokenData{AccessToken: "unused"}); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("oauthCallbackWithTokenData() error = %v, want provider disabled", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}

func TestListOAuthBindingsReturnsSafeSynchronizationStatus(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()
	userID, bindingID := uuid.New(), uuid.New()
	now := time.Now().UTC().Truncate(time.Microsecond)
	mock.ExpectQuery(`SELECT id, user_id, provider, external_id`).WithArgs(userID).
		WillReturnRows(pgxmock.NewRows([]string{
			"id", "user_id", "provider", "external_id", "external_account_name", "external_display_name", "external_level_code", "previous_level", "last_synced_at", "sync_error", "sync_disabled_reason", "created_at", "updated_at",
		}).AddRow(bindingID, userID, "nodeloc", "42", "alice", "Alice", "tl2", nil, now, "authorization expired: secret detail", "reauthorize", now, now))

	bindings, err := (&Service{db: mock}).ListOAuthBindings(t.Context(), userID)
	if err != nil || len(bindings) != 1 {
		t.Fatalf("ListOAuthBindings() = %#v, %v", bindings, err)
	}
	if !bindings[0].NeedsReauth || bindings[0].Status != "reauthorization_required" || bindings[0].LastSyncedAt == nil {
		t.Fatalf("binding status = %#v", bindings[0])
	}
	encoded, err := json.Marshal(bindings[0])
	if err != nil {
		t.Fatal(err)
	}
	publicJSON := string(encoded)
	for _, secretField := range []string{"access_token", "refresh_token", "sync_error", "sync_disabled_reason", "secret detail"} {
		if strings.Contains(publicJSON, secretField) {
			t.Fatalf("public binding JSON leaked %q: %s", secretField, publicJSON)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}

func TestAccessAndRefreshTokensAreSeparated(t *testing.T) {
	svc := &Service{secret: []byte("test-secret-for-token-type-separation")}
	user := &models.User{
		ID:       uuid.New(),
		Username: "alice",
		IsAdmin:  false,
	}

	accessToken, err := svc.GenerateAccessToken(user)
	if err != nil {
		t.Fatalf("GenerateAccessToken() error = %v", err)
	}
	refreshToken, err := svc.GenerateRefreshToken(user)
	if err != nil {
		t.Fatalf("GenerateRefreshToken() error = %v", err)
	}

	if _, err := svc.ValidateAccessToken(accessToken); err != nil {
		t.Fatalf("ValidateAccessToken(accessToken) error = %v", err)
	}
	if _, err := svc.ValidateRefreshToken(refreshToken); err != nil {
		t.Fatalf("ValidateRefreshToken(refreshToken) error = %v", err)
	}
	if _, err := svc.ValidateAccessToken(refreshToken); err == nil {
		t.Fatal("ValidateAccessToken(refreshToken) error = nil, want invalid token type")
	}
	if _, err := svc.ValidateRefreshToken(accessToken); err == nil {
		t.Fatal("ValidateRefreshToken(accessToken) error = nil, want invalid token type")
	}
}

func TestValidateTokenForUserHonorsDurableRevocationBoundary(t *testing.T) {
	svc := &Service{secret: []byte("test-secret-for-durable-revocation")}
	user := &models.User{ID: uuid.New(), Username: "alice"}
	token, err := svc.GenerateAccessToken(user)
	if err != nil {
		t.Fatalf("GenerateAccessToken() error = %v", err)
	}
	claims, err := svc.ValidateAccessToken(token)
	if err != nil {
		t.Fatalf("ValidateAccessToken() error = %v", err)
	}
	issuedAt := time.Unix(0, claims.IssuedAtNanos)

	user.TokenValidAfter = issuedAt.Add(-time.Nanosecond)
	if err := svc.ValidateTokenForUser(claims, user); err != nil {
		t.Fatalf("token issued after boundary rejected: %v", err)
	}
	user.TokenValidAfter = issuedAt
	if err := svc.ValidateTokenForUser(claims, user); !errors.Is(err, ErrTokenRevoked) {
		t.Fatalf("token at revocation boundary error = %v, want ErrTokenRevoked", err)
	}
	user.TokenValidAfter = issuedAt.Add(time.Nanosecond)
	if err := svc.ValidateTokenForUser(claims, user); !errors.Is(err, ErrTokenRevoked) {
		t.Fatalf("token before revocation boundary error = %v, want ErrTokenRevoked", err)
	}
}

func TestRevokeUserTokensPersistsBeforeUpdatingCache(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()
	userID := uuid.New().String()
	marker := time.Now().UTC().Truncate(time.Microsecond)
	svc := &Service{db: mock}

	mock.ExpectBegin()
	mock.ExpectQuery(`UPDATE users[\s\S]*SET token_valid_after`).
		WithArgs(userID).
		WillReturnRows(pgxmock.NewRows([]string{"token_valid_after"}).AddRow(marker))
	mock.ExpectExec(`DELETE FROM sessions WHERE user_id=\$1`).
		WithArgs(userID).
		WillReturnResult(pgxmock.NewResult("DELETE", 2))
	mock.ExpectCommit()

	if err := svc.RevokeUserTokens(t.Context(), userID); err != nil {
		t.Fatalf("RevokeUserTokens() error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}

func TestReserveStepUpAttemptIsAtomicAcrossAccountAndIP(t *testing.T) {
	server := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: server.Addr()})
	defer rdb.Close()
	svc := &Service{redis: rdb}
	const userID = "user-atomic-step-up"
	const ip = "203.0.113.42"

	start := make(chan struct{})
	var allowed atomic.Int32
	var locked atomic.Int32
	var unexpected atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			err := svc.ReserveStepUpAttempt(context.Background(), userID, ip)
			switch {
			case err == nil:
				allowed.Add(1)
			case errors.Is(err, ErrStepUpLocked):
				locked.Add(1)
			default:
				unexpected.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()
	if got := allowed.Load(); got != stepUpFailLimit {
		t.Fatalf("allowed attempts = %d, want exactly %d", got, stepUpFailLimit)
	}
	if got := locked.Load(); got != 32-stepUpFailLimit {
		t.Fatalf("locked attempts = %d, want %d", got, 32-stepUpFailLimit)
	}
	if got := unexpected.Load(); got != 0 {
		t.Fatalf("unexpected errors = %d", got)
	}

	keys := stepUpThrottleKeys(userID, ip)
	for _, key := range keys {
		if got, err := rdb.Get(t.Context(), key).Int(); err != nil || got != stepUpFailLimit {
			t.Fatalf("counter %q = %d, %v; want %d", key, got, err, stepUpFailLimit)
		}
	}
	if err := svc.ClearStepUpAttempts(t.Context(), userID, ip); err != nil {
		t.Fatalf("ClearStepUpAttempts() error = %v", err)
	}
	if err := svc.ReserveStepUpAttempt(t.Context(), userID, ip); err != nil {
		t.Fatalf("attempt after successful clear rejected: %v", err)
	}
}

func TestReserveStepUpAttemptFailsClosedWhenConfiguredRedisIsDown(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{
		Addr:         "127.0.0.1:1",
		MaxRetries:   0,
		DialTimeout:  50 * time.Millisecond,
		ReadTimeout:  50 * time.Millisecond,
		WriteTimeout: 50 * time.Millisecond,
	})
	defer rdb.Close()
	svc := &Service{redis: rdb}
	if err := svc.ReserveStepUpAttempt(t.Context(), "user", "203.0.113.9"); !errors.Is(err, ErrStepUpUnavailable) {
		t.Fatalf("ReserveStepUpAttempt() error = %v, want ErrStepUpUnavailable", err)
	}

	// A nil client is the explicit development/test compatibility mode.
	if err := (&Service{}).ReserveStepUpAttempt(t.Context(), "user", "203.0.113.9"); err != nil {
		t.Fatalf("nil Redis compatibility mode error = %v", err)
	}
}

func TestOAuthBindIntentIsBoundToUserProviderAndState(t *testing.T) {
	svc := &Service{secret: []byte("test-secret-for-oauth-bind-intent")}
	userID := uuid.New().String()
	token, err := svc.GenerateOAuthBindIntent(userID, "NodeLoc", "state-123")
	if err != nil {
		t.Fatalf("GenerateOAuthBindIntent() error = %v", err)
	}
	if err := svc.ValidateOAuthBindIntent(token, userID, "nodeloc", "state-123"); err != nil {
		t.Fatalf("ValidateOAuthBindIntent(valid) error = %v", err)
	}
	for name, args := range map[string][]string{
		"different user":     {uuid.New().String(), "nodeloc", "state-123"},
		"different provider": {userID, "github", "state-123"},
		"different state":    {userID, "nodeloc", "state-456"},
	} {
		t.Run(name, func(t *testing.T) {
			if err := svc.ValidateOAuthBindIntent(token, args[0], args[1], args[2]); err == nil {
				t.Fatal("ValidateOAuthBindIntent() error = nil, want rejection")
			}
		})
	}
	if _, err := svc.ValidateAccessToken(token); err == nil {
		t.Fatal("ValidateAccessToken(oauth bind intent) error = nil, want token type rejection")
	}
}

// Regression test for the impersonation session that used to be indistinguishable
// from — and as long-lived as — a normal login: AdminImpersonate must mint tokens
// carrying ImpersonatedBy and bounded to ImpersonationTokenDuration, not the
// 15-minute/7-day normal login durations.
func TestImpersonationTokensAreMarkedAndShortLived(t *testing.T) {
	svc := &Service{secret: []byte("test-secret-for-impersonation")}
	target := &models.User{ID: uuid.New(), Username: "target", IsAdmin: false}
	adminID := uuid.New().String()

	access, err := svc.GenerateImpersonationAccessToken(target, adminID)
	if err != nil {
		t.Fatalf("GenerateImpersonationAccessToken() error = %v", err)
	}
	refresh, err := svc.GenerateImpersonationRefreshToken(target, adminID)
	if err != nil {
		t.Fatalf("GenerateImpersonationRefreshToken() error = %v", err)
	}

	accessClaims, err := svc.ValidateAccessToken(access)
	if err != nil {
		t.Fatalf("ValidateAccessToken(impersonation access) error = %v", err)
	}
	if accessClaims.ImpersonatedBy != adminID {
		t.Fatalf("access ImpersonatedBy = %q, want %q", accessClaims.ImpersonatedBy, adminID)
	}
	if accessClaims.UserID != target.ID.String() {
		t.Fatalf("access UserID = %q, want target id %q (session must authenticate as the target)", accessClaims.UserID, target.ID.String())
	}

	refreshClaims, err := svc.ValidateRefreshToken(refresh)
	if err != nil {
		t.Fatalf("ValidateRefreshToken(impersonation refresh) error = %v", err)
	}
	if refreshClaims.ImpersonatedBy != adminID {
		t.Fatalf("refresh ImpersonatedBy = %q, want %q", refreshClaims.ImpersonatedBy, adminID)
	}

	for name, claims := range map[string]*Claims{"access": accessClaims, "refresh": refreshClaims} {
		if claims.ExpiresAt == nil {
			t.Fatalf("%s token has no expiry", name)
		}
		lifetime := claims.ExpiresAt.Sub(claims.IssuedAt.Time)
		if lifetime != ImpersonationTokenDuration {
			t.Fatalf("%s token lifetime = %v, want %v (must not match RefreshTokenDuration=%v)", name, lifetime, ImpersonationTokenDuration, RefreshTokenDuration)
		}
	}

	// A normal (non-impersonation) login must never carry the marker.
	normalAccess, err := svc.GenerateAccessToken(target)
	if err != nil {
		t.Fatalf("GenerateAccessToken() error = %v", err)
	}
	normalClaims, err := svc.ValidateAccessToken(normalAccess)
	if err != nil {
		t.Fatalf("ValidateAccessToken(normal) error = %v", err)
	}
	if normalClaims.ImpersonatedBy != "" {
		t.Fatalf("normal login ImpersonatedBy = %q, want empty", normalClaims.ImpersonatedBy)
	}
}

// Regression test for the check-then-increment gap: concurrent requests for a
// known username must atomically reserve the account budget before bcrypt.
func TestLoginLockoutIsPerUsernameNotPerIP(t *testing.T) {
	server := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: server.Addr()})
	defer rdb.Close()

	svc := &Service{redis: rdb}
	const username = "login-lockout-test-bob"
	start := make(chan struct{})
	var allowed atomic.Int32
	var locked atomic.Int32
	var unexpected atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			err := svc.ReserveLoginAttempt(context.Background(), username)
			switch {
			case err == nil:
				allowed.Add(1)
			case errors.Is(err, ErrLoginLocked):
				locked.Add(1)
			default:
				unexpected.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()
	if got := allowed.Load(); got != loginFailLimit {
		t.Fatalf("allowed attempts = %d, want exactly %d", got, loginFailLimit)
	}
	if got := locked.Load(); got != 40-loginFailLimit {
		t.Fatalf("locked attempts = %d, want %d", got, 40-loginFailLimit)
	}
	if got := unexpected.Load(); got != 0 {
		t.Fatalf("unexpected errors = %d", got)
	}
	if err := svc.ClearLoginAttempts(t.Context(), username); err != nil {
		t.Fatalf("ClearLoginAttempts() error = %v", err)
	}
	if err := svc.ReserveLoginAttempt(t.Context(), username); err != nil {
		t.Fatalf("attempt after successful clear rejected: %v", err)
	}
}

func TestLoginThrottleFailsClosedButUnknownUsernameStaysIndistinguishable(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{
		Addr:         "127.0.0.1:1",
		MaxRetries:   0,
		DialTimeout:  50 * time.Millisecond,
		ReadTimeout:  50 * time.Millisecond,
		WriteTimeout: 50 * time.Millisecond,
	})
	defer rdb.Close()
	if err := (&Service{redis: rdb}).ReserveLoginAttempt(t.Context(), "known-user"); !errors.Is(err, ErrLoginUnavailable) {
		t.Fatalf("ReserveLoginAttempt() error = %v, want ErrLoginUnavailable", err)
	}

	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()
	svc := &Service{db: mock, redis: rdb}
	mock.ExpectQuery(`SELECT id, username[\s\S]*FROM users WHERE username = \$1`).
		WithArgs("missing-user").
		WillReturnError(pgx.ErrNoRows)
	_, err = svc.LoginLocal(t.Context(), "missing-user", "wrong-password", "")
	if err == nil || errors.Is(err, ErrLoginUnavailable) || err.Error() != "invalid credentials" {
		t.Fatalf("LoginLocal(unknown) error = %v, want indistinguishable invalid credentials", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}

func TestFetchOAuthIdentityReadsNestedUserinfoResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			http.Error(w, "missing bearer token", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"ok": true,
			"data": {
				"user": {
					"id": 13199,
					"username": "alice",
					"name": "Alice Chen",
					"trustLevelName": "王者会员 (TL4)"
				}
			}
		}`))
	}))
	defer server.Close()

	identity, err := (&Service{}).fetchOAuthIdentity(t.Context(), "nodeloc", server.URL, "test-token")
	if err != nil {
		t.Fatalf("fetchOAuthIdentity() error = %v", err)
	}
	if identity.ExternalID != "13199" {
		t.Fatalf("ExternalID = %q, want 13199", identity.ExternalID)
	}
	if identity.AccountName != "alice" {
		t.Fatalf("AccountName = %q, want alice", identity.AccountName)
	}
	if identity.DisplayName != "Alice Chen" {
		t.Fatalf("DisplayName = %q, want Alice Chen", identity.DisplayName)
	}
	if identity.ProfileName != "alice - Alice Chen" {
		t.Fatalf("ProfileName = %q, want combined profile", identity.ProfileName)
	}
	if identity.ExternalLevel != "tl4" {
		t.Fatalf("ExternalLevel = %q, want tl4", identity.ExternalLevel)
	}
}

func TestFetchOAuthIdentityMarksUnauthorizedAsAuthorizationError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "expired token", http.StatusUnauthorized)
	}))
	defer server.Close()

	_, err := (&Service{}).fetchOAuthIdentity(t.Context(), "nodeloc", server.URL, "expired-token")
	if err == nil {
		t.Fatal("fetchOAuthIdentity() error = nil, want authorization error")
	}
	var authErr oauthAuthorizationError
	if !errors.As(err, &authErr) {
		t.Fatalf("error type = %T, want oauthAuthorizationError", err)
	}
	if authErr.StatusCode != http.StatusUnauthorized {
		t.Fatalf("StatusCode = %d, want %d", authErr.StatusCode, http.StatusUnauthorized)
	}
}

func TestFirstNonEmptyOAuthValueReadsNestedUserinfo(t *testing.T) {
	info := map[string]interface{}{
		"ok": true,
		"data": map[string]interface{}{
			"user": map[string]interface{}{
				"user_id":     "13199",
				"user_name":   "alice",
				"displayName": "草丛",
			},
		},
	}

	if got := firstNonEmptyOAuthValue(info, "id", "sub", "user_id", "uid"); got != "13199" {
		t.Fatalf("external id = %q, want 13199", got)
	}
	if got := firstNonEmptyOAuthValue(info, "username", "user_name", "login"); got != "alice" {
		t.Fatalf("account name = %q, want alice", got)
	}
	if got := firstNonEmptyOAuthValue(info, "name", "displayName"); got != "草丛" {
		t.Fatalf("display name = %q, want 草丛", got)
	}
}

func TestFirstNonEmptyOAuthValueKeepsLargeJSONNumber(t *testing.T) {
	info := map[string]interface{}{
		"data": map[string]interface{}{
			"id": json.Number("9223372036854775807"),
		},
	}

	if got := firstNonEmptyOAuthValue(info, "id"); got != "9223372036854775807" {
		t.Fatalf("external id = %q, want exact json number", got)
	}
}

func TestDetectExternalLevelReadsNestedNodeLocLevel(t *testing.T) {
	info := map[string]interface{}{
		"data": map[string]interface{}{
			"profile": map[string]interface{}{
				"trustLevelName": "王者会员 (TL4)",
			},
		},
	}

	if got := detectExternalLevel(info); got != "tl4" {
		t.Fatalf("level = %q, want tl4", got)
	}
}

func TestDetectExternalLevelObjectUsesStableFieldPrecedence(t *testing.T) {
	info := map[string]interface{}{
		"trust_level": map[string]interface{}{
			"id":   json.Number("1"),
			"name": "黄金会员 (TL2)",
			"code": "tl4",
		},
	}
	for i := 0; i < 100; i++ {
		if got := detectExternalLevel(info); got != "tl4" {
			t.Fatalf("level = %q, want code field tl4 to win deterministically", got)
		}
	}
}

// Google and GitHub publish no trust level, so nothing in their userinfo may be
// read as one. Both payloads below are shaped like the real thing and both
// contain values the whole-map fallback scan used to match: an opaque avatar URL
// that happens to hold "tl3", and small repository/follower counts.
func TestFetchOAuthIdentityIgnoresLevelsFromIdentityProviders(t *testing.T) {
	cases := []struct {
		provider string
		userinfo string
	}{
		{
			provider: "google",
			userinfo: `{
				"sub": "104958712345678901234",
				"name": "Vinh Tien",
				"given_name": "Vinh",
				"picture": "https://lh3.googleusercontent.com/a/ACg8ocKtl3Qz9rWk=s96-c",
				"email": "vinh@example.com",
				"email_verified": true,
				"locale": "vi"
			}`,
		},
		{
			provider: "github",
			userinfo: `{
				"login": "octocat",
				"id": 1,
				"name": "The Octocat",
				"email": "octocat@example.com",
				"public_repos": 2,
				"public_gists": 1,
				"followers": 4,
				"following": 0,
				"plan": {"name": "free", "collaborators": 0, "private_repos": 10000}
			}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.provider, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tc.userinfo))
			}))
			defer server.Close()

			// GitHub's verified address comes from a second endpoint that is not
			// reachable here; the identity itself still has to be usable.
			identity, err := (&Service{}).fetchOAuthIdentity(t.Context(), tc.provider, server.URL, "test-token")
			if err != nil {
				t.Fatalf("fetchOAuthIdentity() error = %v", err)
			}
			if identity.ExternalLevel != "" {
				t.Fatalf("ExternalLevel = %q, want empty for %s", identity.ExternalLevel, tc.provider)
			}

			policy := externalLevelPolicy{
				DefaultLocalLevel: 0,
				Mappings:          map[string]int{"tl0": 0, "tl1": 1, "tl2": 2, "tl3": 3, "tl4": 4},
			}
			if got := policy.localLevelForExternal(identity.ExternalLevel); got != 0 {
				t.Fatalf("local level = %d, want 0 (TL0) for %s", got, tc.provider)
			}
		})
	}
}

func TestDetectExternalLevelIgnoresUnrelatedNodeLocFields(t *testing.T) {
	info := map[string]interface{}{
		"id":       json.Number("2"),
		"title":    "Gold enthusiast",
		"picture":  "https://example.com/avatar-tl3.png",
		"badges":   []interface{}{map[string]interface{}{"id": json.Number("4")}},
		"metadata": map[string]interface{}{"count": json.Number("1")},
	}
	if got := detectExternalLevel(info); got != "" {
		t.Fatalf("level = %q, want empty for unrelated fields", got)
	}
	if got := externalLevelFromUserinfo("nodeloc", info); got != "" {
		t.Fatalf("externalLevelFromUserinfo(nodeloc) = %q, want empty", got)
	}
	if got := externalLevelFromUserinfo("custom-community", map[string]interface{}{"level": json.Number("2")}); got != "" {
		t.Fatalf("externalLevelFromUserinfo(custom-community) = %q, want empty for an unrecognized provider", got)
	}
}

func TestSyncsLevelOnlyForProvidersThatPublishLevels(t *testing.T) {
	policy := externalLevelPolicy{SyncOnLogin: true}
	if policy.syncsLevel("nodeloc") != true {
		t.Fatal("syncsLevel(nodeloc) = false, want true")
	}
	for _, provider := range []string{"google", "github", "gitlab", "microsoft", "custom-community", "nodeseek"} {
		if policy.syncsLevel(provider) {
			t.Fatalf("syncsLevel(%s) = true, want false", provider)
		}
	}
	disabled := externalLevelPolicy{SyncOnLogin: false}
	if disabled.syncsLevel("nodeloc") {
		t.Fatal("syncsLevel(nodeloc) with sync disabled = true, want false")
	}
}

func TestVerifiedEmailNodeLocAutomaticLinkIsDisabled(t *testing.T) {
	svc := &Service{}
	identity := oauthIdentity{
		ExternalID:    "node-verified-email",
		AccountName:   "node-alice",
		DisplayName:   "Alice",
		ExternalLevel: "tl2",
		Email:         "alice@example.com",
		EmailVerified: true,
	}
	linked, err := svc.linkOAuthByVerifiedEmail(t.Context(), "nodeloc", identity, oauthTokenData{}, externalLevelPolicy{})
	if err != nil {
		t.Fatalf("linkOAuthByVerifiedEmail() error = %v", err)
	}
	if linked != nil {
		t.Fatalf("linked user = %#v, want nil because NodeLoc requires explicit step-up binding", linked)
	}
}

func TestStandaloneNodeLocSignupPersistsOAuthBindingAndTokens(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()

	userinfo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer signup-access-token" {
			http.Error(w, "unexpected token", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id": "13199",
			"username": "nodeuser",
			"name": "Node User",
			"trustLevelName": "黄金会员 (TL2)",
			"email": "alice@example.com",
			"email_verified": true
		}`))
	}))
	defer userinfo.Close()

	providerID := uuid.New()
	userID := uuid.New()
	now := time.Now().UTC().Truncate(time.Microsecond)
	svc := &Service{db: mock, secret: []byte("test-secret-for-oauth-binding")}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, userinfo_url, is_enabled FROM oauth_providers WHERE name = $1`)).
		WithArgs("nodeloc").
		WillReturnRows(pgxmock.NewRows([]string{"id", "name", "userinfo_url", "is_enabled"}).
			AddRow(providerID, "nodeloc", userinfo.URL, true))
	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).
		WithArgs("nodeloc:13199").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT value FROM settings WHERE key='external_level_policy'`)).
		WillReturnError(pgx.ErrNoRows)
	mock.ExpectQuery(`FROM oauth_account_bindings b JOIN users u ON u.id = b.user_id WHERE b.provider = \$1 AND b.external_id = \$2`).
		WithArgs("nodeloc", "13199").
		WillReturnError(pgx.ErrNoRows)
	mock.ExpectQuery(`SELECT id, is_active FROM users WHERE external_id = \$1 AND provider = \$2`).
		WithArgs("13199", "nodeloc").
		WillReturnError(pgx.ErrNoRows)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT value FROM settings WHERE key='registration_enabled'`)).
		WillReturnRows(pgxmock.NewRows([]string{"value"}).AddRow("true"))
	mock.ExpectQuery(`SELECT EXISTS\(SELECT 1 FROM users WHERE lower\(username\) = lower\(\$1\)\)`).
		WithArgs("nodeuser - Node User").
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectQuery(`INSERT INTO users .* RETURNING id, username`).
		WithArgs("nodeuser - Node User", "alice@example.com", "13199", "nodeloc", 2, true, nil).
		WillReturnError(errors.New("duplicate key violates unique constraint idx_users_verified_email"))
	mock.ExpectQuery(`INSERT INTO users \(username, external_id, provider, level, avatar_url\)`).
		WithArgs("nodeuser - Node User", "13199", "nodeloc", 2, nil).
		WillReturnRows(pgxmock.NewRows([]string{
			"id", "username", "email", "external_id", "provider", "timezone", "level", "is_admin", "is_active", "totp_enabled", "created_at", "updated_at", "avatar_url", "email_verified",
		}).AddRow(userID, "nodeuser - Node User", "", "13199", "nodeloc", "Asia/Shanghai", 2, false, true, false, now, now, "", false))
	mock.ExpectQuery(`SELECT COALESCE\(level, 0\) FROM users WHERE id = \$1`).
		WithArgs(userID).
		WillReturnRows(pgxmock.NewRows([]string{"level"}).AddRow(2))
	mock.ExpectExec(`INSERT INTO oauth_account_bindings`).
		WithArgs(
			userID, "nodeloc", "13199", "nodeuser", "Node User", "tl2", 2,
			encryptedOAuthTokenArg{service: svc, want: "signup-access-token"},
			encryptedOAuthTokenArg{service: svc, want: "signup-refresh-token"},
			pgxmock.AnyArg(), "",
		).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	for _, label := range []struct {
		name  string
		color string
	}{
		{"个人", "#10b981"},
		{"垃圾邮件", "#ef4444"},
		{"工作", "#3b82f6"},
		{"已归档", "#8b5cf6"},
		{"重要", "#f59e0b"},
	} {
		mock.ExpectExec(`INSERT INTO labels`).
			WithArgs(userID, label.name, label.color).
			WillReturnResult(pgxmock.NewResult("INSERT", 1))
	}
	mock.ExpectCommit()

	result, err := svc.oauthCallbackWithTokenData(t.Context(), "nodeloc", oauthTokenData{
		AccessToken:  "signup-access-token",
		RefreshToken: "signup-refresh-token",
		ExpiresIn:    3600,
	})
	if err != nil {
		t.Fatalf("oauthCallbackWithTokenData() error = %v", err)
	}
	if !result.IsNewUser || result.User == nil || result.User.ID != userID || !result.User.IsActive {
		t.Fatalf("result = %#v, want newly-created user %s", result, userID)
	}
	if result.User.Email != "" {
		t.Fatalf("NodeLoc email collision attached %q; local verified email must remain owned by the local account", result.User.Email)
	}
	if result.User.EmailVerified || result.User.CanUsePasswordRecovery {
		t.Fatalf("new standalone NodeLoc user exposed local recovery capabilities: %#v", result.User)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}

func TestStandaloneNodeLocLoginBackfillsBindingBeforeLevelSync(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()

	userinfo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id": "24680",
			"username": "returning-user",
			"name": "Returning User",
			"trust_level": 2
		}`))
	}))
	defer userinfo.Close()

	providerID := uuid.New()
	userID := uuid.New()
	now := time.Now().UTC().Truncate(time.Microsecond)
	svc := &Service{db: mock, secret: []byte("test-secret-for-oauth-binding")}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, userinfo_url, is_enabled FROM oauth_providers WHERE name = $1`)).
		WithArgs("nodeloc").
		WillReturnRows(pgxmock.NewRows([]string{"id", "name", "userinfo_url", "is_enabled"}).
			AddRow(providerID, "nodeloc", userinfo.URL, true))
	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).
		WithArgs("nodeloc:24680").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT value FROM settings WHERE key='external_level_policy'`)).
		WillReturnRows(pgxmock.NewRows([]string{"value"}).AddRow(`{
			"default_local_level": 0,
			"min_external_level": "tl4",
			"sync_on_login": true,
			"mappings": {"tl0": 0, "tl1": 1, "tl2": 2, "tl3": 3, "tl4": 4}
		}`))
	mock.ExpectQuery(`FROM oauth_account_bindings b JOIN users u ON u.id = b.user_id WHERE b.provider = \$1 AND b.external_id = \$2`).
		WithArgs("nodeloc", "24680").
		WillReturnError(pgx.ErrNoRows)
	mock.ExpectQuery(`SELECT id, is_active FROM users WHERE external_id = \$1 AND provider = \$2`).
		WithArgs("24680", "nodeloc").
		WillReturnRows(pgxmock.NewRows([]string{"id", "is_active"}).AddRow(userID, true))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT username FROM users WHERE id = $1`)).
		WithArgs(userID).
		WillReturnRows(pgxmock.NewRows([]string{"username"}).AddRow("old-name"))
	mock.ExpectQuery(`SELECT EXISTS\(SELECT 1 FROM users WHERE lower\(username\) = lower\(\$1\) AND id <> \$2\)`).
		WithArgs("returning-user - Returning User", userID).
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(false))
	// The binding is deliberately expected before UPDATE users. Its
	// previous_level must preserve the pre-sync local quota level (7).
	mock.ExpectQuery(`SELECT COALESCE\(level, 0\) FROM users WHERE id = \$1`).
		WithArgs(userID).
		WillReturnRows(pgxmock.NewRows([]string{"level"}).AddRow(7))
	mock.ExpectExec(`INSERT INTO oauth_account_bindings`).
		WithArgs(
			userID, "nodeloc", "24680", "returning-user", "Returning User", "tl2", 7,
			encryptedOAuthTokenArg{service: svc, want: "returning-access-token"},
			encryptedOAuthTokenArg{service: svc, want: "returning-refresh-token"},
			pgxmock.AnyArg(), "",
		).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectExec(`UPDATE users SET username = \$1, level = \$2, updated_at = NOW\(\) WHERE id = \$3`).
		WithArgs("returning-user - Returning User", 2, userID).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectQuery(`SELECT id, username, COALESCE\(email, ''\).*FROM users WHERE external_id = \$1 AND provider = \$2`).
		WithArgs("24680", "nodeloc").
		WillReturnRows(pgxmock.NewRows([]string{
			"id", "username", "email", "external_id", "timezone", "level", "is_admin", "is_active", "totp_enabled", "provider", "created_at", "updated_at", "avatar_url", "email_verified", "can_use_password_recovery",
		}).AddRow(userID, "returning-user - Returning User", "", "24680", "Asia/Shanghai", 2, false, true, false, "nodeloc", now, now, "", false, false))
	mock.ExpectCommit()

	result, err := svc.oauthCallbackWithTokenData(t.Context(), "nodeloc", oauthTokenData{
		AccessToken:  "returning-access-token",
		RefreshToken: "returning-refresh-token",
		ExpiresIn:    7200,
	})
	if err != nil {
		t.Fatalf("oauthCallbackWithTokenData() error = %v", err)
	}
	if result.IsNewUser || result.User == nil || result.User.ID != userID || result.User.Level != 2 {
		t.Fatalf("result = %#v, want existing user %s synchronized to level 2", result, userID)
	}
	if result.User.EmailVerified || result.User.CanUsePasswordRecovery {
		t.Fatalf("standalone NodeLoc login exposed local recovery capabilities: %#v", result.User)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}

func TestBoundNodeLocLoginWithoutRecognizedLevelPreservesQuota(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()
	userinfo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"bound-no-level","username":"bound-user","email":"same@example.com","email_verified":true}`))
	}))
	defer userinfo.Close()

	providerID := uuid.New()
	userID := uuid.New()
	now := time.Now().UTC().Truncate(time.Microsecond)
	svc := &Service{db: mock, secret: []byte("test-secret")}
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, userinfo_url, is_enabled FROM oauth_providers WHERE name = $1`)).
		WithArgs("nodeloc").WillReturnRows(pgxmock.NewRows([]string{"id", "name", "userinfo_url", "is_enabled"}).
		AddRow(providerID, "nodeloc", userinfo.URL, true))
	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).WithArgs("nodeloc:bound-no-level").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT value FROM settings WHERE key='external_level_policy'`)).
		WillReturnRows(pgxmock.NewRows([]string{"value"}).AddRow(`{"default_local_level":0,"min_external_level":"tl4","sync_on_login":true}`))
	mock.ExpectQuery(`FROM oauth_account_bindings b JOIN users u ON u.id = b.user_id`).
		WithArgs("nodeloc", "bound-no-level").
		WillReturnRows(pgxmock.NewRows([]string{
			"id", "username", "email", "external_id", "timezone", "level", "is_admin", "is_active", "totp_enabled", "provider", "created_at", "updated_at", "avatar_url", "email_verified", "can_use_password_recovery",
		}).AddRow(userID, "local-user", "same@example.com", "", "Asia/Shanghai", 3, false, true, false, "local", now, now, "", true, true))
	mock.ExpectQuery(`SELECT COALESCE\(level, 0\) FROM users WHERE id = \$1`).
		WithArgs(userID).WillReturnRows(pgxmock.NewRows([]string{"level"}).AddRow(3))
	mock.ExpectExec(`external_level_code = COALESCE\(NULLIF\(EXCLUDED.external_level_code, ''\), oauth_account_bindings.external_level_code\)`).
		WithArgs(userID, "nodeloc", "bound-no-level", "bound-user", "", "", 3,
			encryptedOAuthTokenArg{service: svc, want: "access"}, "", pgxmock.AnyArg(), "external trust level unavailable").
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectCommit()

	result, err := svc.oauthCallbackWithTokenData(t.Context(), "nodeloc", oauthTokenData{AccessToken: "access"})
	if err != nil {
		t.Fatalf("oauthCallbackWithTokenData() error = %v", err)
	}
	if result.User == nil || result.User.ID != userID || result.User.Level != 3 {
		t.Fatalf("result = %#v, want existing bound user with level 3 preserved", result)
	}
	if !result.User.EmailVerified || !result.User.CanUsePasswordRecovery {
		t.Fatalf("bound local account lost its verified recovery state in OAuth login response: %#v", result.User)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}

func TestManualNodeLocBindIsAtomicAndMapsLevelEvenWhenLoginSyncIsDisabled(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()

	userID := uuid.New()
	bindingID := uuid.New()
	previousLevel := 7
	now := time.Now().UTC().Truncate(time.Microsecond)
	svc := &Service{db: mock, secret: []byte("test-secret")}
	identity := oauthIdentity{ExternalID: "node-42", AccountName: "alice", DisplayName: "Alice", ExternalLevel: "tl2"}
	policy := externalLevelPolicy{
		DefaultLocalLevel: 0,
		SyncOnLogin:       false,
		Mappings:          map[string]int{"tl0": 0, "tl1": 1, "tl2": 2, "tl3": 3, "tl4": 4},
	}

	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).
		WithArgs("nodeloc:node-42").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(`SELECT user_id FROM oauth_account_bindings`).
		WithArgs("nodeloc", "node-42").WillReturnError(pgx.ErrNoRows)
	mock.ExpectQuery(`SELECT id\s+FROM users`).
		WithArgs("node-42", "nodeloc").WillReturnError(pgx.ErrNoRows)
	mock.ExpectQuery(`SELECT COALESCE\(level, 0\) FROM users WHERE id = \$1 FOR UPDATE`).
		WithArgs(userID).WillReturnRows(pgxmock.NewRows([]string{"level"}).AddRow(7))
	mock.ExpectQuery(`SELECT external_id FROM oauth_account_bindings`).
		WithArgs(userID, "nodeloc").WillReturnError(pgx.ErrNoRows)
	mock.ExpectQuery(`INSERT INTO oauth_account_bindings`).
		WithArgs(userID, "nodeloc", "node-42", "alice", "Alice", "tl2", 7, "", "", pgxmock.AnyArg(), "").
		WillReturnRows(pgxmock.NewRows([]string{
			"id", "user_id", "provider", "external_id", "external_account_name", "external_display_name", "external_level_code", "previous_level", "last_synced_at", "sync_error", "sync_disabled_reason", "created_at", "updated_at",
		}).AddRow(bindingID, userID, "nodeloc", "node-42", "alice", "Alice", "tl2", &previousLevel, now, "", "", now, now))
	mock.ExpectExec(`UPDATE users SET level = \$1`).
		WithArgs(2, userID).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectCommit()

	binding, err := svc.bindOAuthAccount(t.Context(), userID, "nodeloc", identity, oauthTokenData{}, policy)
	if err != nil {
		t.Fatalf("bindOAuthAccount() error = %v", err)
	}
	if binding.ExternalLevelCode != "tl2" || binding.PreviousLevel == nil || *binding.PreviousLevel != 7 {
		t.Fatalf("binding = %#v, want tl2 with previous level 7", binding)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}

func TestExistingNodeLocBindingCanReauthorizeWithoutReportedLevel(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()
	userID, bindingID := uuid.New(), uuid.New()
	previousLevel := 1
	now := time.Now().UTC().Truncate(time.Microsecond)
	svc := &Service{db: mock, secret: []byte("test-secret")}
	identity := oauthIdentity{ExternalID: "node-42", AccountName: "alice", DisplayName: "Alice"}
	policy := externalLevelPolicy{MinExternalLevel: "tl4", SyncOnLogin: true, Mappings: map[string]int{"tl0": 0, "tl1": 1, "tl2": 2, "tl3": 3, "tl4": 4}}

	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).WithArgs("nodeloc:node-42").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(`SELECT user_id FROM oauth_account_bindings`).WithArgs("nodeloc", "node-42").
		WillReturnRows(pgxmock.NewRows([]string{"user_id"}).AddRow(userID))
	mock.ExpectQuery(`SELECT id\s+FROM users`).WithArgs("node-42", "nodeloc").WillReturnError(pgx.ErrNoRows)
	mock.ExpectQuery(`SELECT COALESCE\(level, 0\) FROM users WHERE id = \$1 FOR UPDATE`).WithArgs(userID).
		WillReturnRows(pgxmock.NewRows([]string{"level"}).AddRow(2))
	mock.ExpectQuery(`SELECT external_id FROM oauth_account_bindings`).WithArgs(userID, "nodeloc").
		WillReturnRows(pgxmock.NewRows([]string{"external_id"}).AddRow("node-42"))
	mock.ExpectQuery(`INSERT INTO oauth_account_bindings`).
		WithArgs(userID, "nodeloc", "node-42", "alice", "Alice", "", 2,
			encryptedOAuthTokenArg{service: svc, want: "fresh-access"}, "", pgxmock.AnyArg(), "external trust level unavailable").
		WillReturnRows(pgxmock.NewRows([]string{
			"id", "user_id", "provider", "external_id", "external_account_name", "external_display_name", "external_level_code", "previous_level", "last_synced_at", "sync_error", "sync_disabled_reason", "created_at", "updated_at",
		}).AddRow(bindingID, userID, "nodeloc", "node-42", "alice", "Alice", "tl2", &previousLevel, now, "external trust level unavailable", "", now, now))
	mock.ExpectCommit()

	binding, err := svc.bindOAuthAccount(t.Context(), userID, "nodeloc", identity, oauthTokenData{AccessToken: "fresh-access"}, policy)
	if err != nil {
		t.Fatalf("bindOAuthAccount() error = %v", err)
	}
	if binding.ExternalLevelCode != "tl2" || binding.Status != "sync_error" {
		t.Fatalf("binding = %#v, want retained tl2 with safe sync_error status", binding)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}

func TestManualNodeLocBindCannotReplaceConcurrentBinding(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()

	userID := uuid.New()
	svc := &Service{db: mock, secret: []byte("test-secret")}
	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).
		WithArgs("nodeloc:second-account").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(`SELECT user_id FROM oauth_account_bindings`).
		WithArgs("nodeloc", "second-account").WillReturnError(pgx.ErrNoRows)
	mock.ExpectQuery(`SELECT id\s+FROM users`).
		WithArgs("second-account", "nodeloc").WillReturnError(pgx.ErrNoRows)
	mock.ExpectQuery(`SELECT COALESCE\(level, 0\) FROM users WHERE id = \$1 FOR UPDATE`).
		WithArgs(userID).WillReturnRows(pgxmock.NewRows([]string{"level"}).AddRow(2))
	mock.ExpectQuery(`SELECT external_id FROM oauth_account_bindings`).
		WithArgs(userID, "nodeloc").
		WillReturnRows(pgxmock.NewRows([]string{"external_id"}).AddRow("first-account"))
	mock.ExpectRollback()

	_, err = svc.bindOAuthAccount(t.Context(), userID, "nodeloc", oauthIdentity{
		ExternalID: "second-account", ExternalLevel: "tl2",
	}, oauthTokenData{}, externalLevelPolicy{Mappings: map[string]int{"tl2": 2}})
	if !errors.Is(err, ErrOAuthBindingConflict) {
		t.Fatalf("bindOAuthAccount() error = %v, want ErrOAuthBindingConflict", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}

func TestBoundNodeLocReloginRefreshesActualTierAndMappedQuota(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()

	userinfo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"node-refresh","username":"alice","trust_level_name":"钻石会员 (TL3)"}`))
	}))
	defer userinfo.Close()

	providerID := uuid.New()
	userID := uuid.New()
	now := time.Now().UTC().Truncate(time.Microsecond)
	svc := &Service{db: mock, secret: []byte("test-secret")}
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, userinfo_url, is_enabled FROM oauth_providers WHERE name = $1`)).
		WithArgs("nodeloc").
		WillReturnRows(pgxmock.NewRows([]string{"id", "name", "userinfo_url", "is_enabled"}).
			AddRow(providerID, "nodeloc", userinfo.URL, true))
	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).WithArgs("nodeloc:node-refresh").
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT value FROM settings WHERE key='external_level_policy'`)).
		WillReturnRows(pgxmock.NewRows([]string{"value"}).AddRow(`{
			"default_local_level": 0,
			"sync_on_login": true,
			"mappings": {"tl0": 0, "tl1": 1, "tl2": 2, "tl3": 1, "tl4": 4}
		}`))
	mock.ExpectQuery(`FROM oauth_account_bindings b JOIN users u ON u.id = b.user_id`).
		WithArgs("nodeloc", "node-refresh").
		WillReturnRows(pgxmock.NewRows([]string{
			"id", "username", "email", "external_id", "timezone", "level", "is_admin", "is_active", "totp_enabled", "provider", "created_at", "updated_at", "avatar_url", "email_verified", "can_use_password_recovery",
		}).AddRow(userID, "local-alice", "alice@example.com", "", "Asia/Shanghai", 4, false, true, false, "local", now, now, "", true, true))
	mock.ExpectQuery(`SELECT COALESCE\(level, 0\) FROM users WHERE id = \$1`).WithArgs(userID).
		WillReturnRows(pgxmock.NewRows([]string{"level"}).AddRow(4))
	mock.ExpectExec(`INSERT INTO oauth_account_bindings`).
		WithArgs(userID, "nodeloc", "node-refresh", "alice", "", "tl3", 4,
			encryptedOAuthTokenArg{service: svc, want: "fresh-access"}, "", pgxmock.AnyArg(), "").
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectExec(`UPDATE users SET level = \$1, updated_at = NOW\(\) WHERE id = \$2`).
		WithArgs(1, userID).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectCommit()

	result, err := svc.oauthCallbackWithTokenData(t.Context(), "nodeloc", oauthTokenData{AccessToken: "fresh-access"})
	if err != nil {
		t.Fatalf("oauthCallbackWithTokenData() error = %v", err)
	}
	if result.User == nil || result.User.Provider != "local" || result.User.Level != 1 ||
		!result.User.EmailVerified || !result.User.CanUsePasswordRecovery {
		t.Fatalf("result = %#v, want the same local account mapped from its actual TL3 to L1", result)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}

func TestBackgroundNodeLocSyncCommitsActualTierAndMappedQuotaTogether(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()

	userinfo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer background-access" {
			http.Error(w, "unexpected token", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"node-background","username":"alice","trust_level":"TL3"}`))
	}))
	defer userinfo.Close()

	bindingID, userID := uuid.New(), uuid.New()
	now := time.Now().UTC().Truncate(time.Microsecond)
	svc := &Service{db: mock, secret: []byte("test-secret")}
	binding := &models.OAuthAccountBinding{
		ID: bindingID, UserID: userID, Provider: "nodeloc", ExternalID: "node-background", AccessToken: "background-access", UpdatedAt: now,
	}
	provider := models.OAuthProvider{Name: "nodeloc", UserinfoURL: userinfo.URL}
	policy := externalLevelPolicy{SyncOnLogin: true, Mappings: map[string]int{"tl3": 1}}

	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).
		WithArgs("nodeloc:node-background").
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectExec(`UPDATE oauth_account_bindings`).
		WithArgs("node-background", "alice", "", "tl3",
			encryptedOAuthTokenArg{service: svc, want: "background-access"}, "", pgxmock.AnyArg(), bindingID, now).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectExec(`UPDATE users SET level = \$1`).
		WithArgs(1, userID).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectCommit()

	if err := svc.syncOAuthBinding(t.Context(), provider, policy, binding); err != nil {
		t.Fatalf("syncOAuthBinding() error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}

func TestBackgroundNodeLocSyncRollsBackTierWhenMappedQuotaUpdateFails(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()

	userinfo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"node-background","username":"alice","trust_level":"TL4"}`))
	}))
	defer userinfo.Close()

	bindingID, userID := uuid.New(), uuid.New()
	now := time.Now().UTC().Truncate(time.Microsecond)
	svc := &Service{db: mock, secret: []byte("test-secret")}
	binding := &models.OAuthAccountBinding{
		ID: bindingID, UserID: userID, Provider: "nodeloc", ExternalID: "node-background", AccessToken: "background-access", UpdatedAt: now,
	}
	provider := models.OAuthProvider{Name: "nodeloc", UserinfoURL: userinfo.URL}
	policy := externalLevelPolicy{SyncOnLogin: true, Mappings: map[string]int{"tl4": 4}}

	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).
		WithArgs("nodeloc:node-background").
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectExec(`UPDATE oauth_account_bindings`).
		WithArgs("node-background", "alice", "", "tl4",
			encryptedOAuthTokenArg{service: svc, want: "background-access"}, "", pgxmock.AnyArg(), bindingID, now).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectExec(`UPDATE users SET level = \$1`).
		WithArgs(4, userID).
		WillReturnError(errors.New("quota update failed"))
	mock.ExpectRollback()

	err = svc.syncOAuthBinding(t.Context(), provider, policy, binding)
	if err == nil || !strings.Contains(err.Error(), "failed to sync user level") {
		t.Fatalf("syncOAuthBinding() error = %v, want atomic mapped-quota failure", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}

func TestOAuthLoginDoesNotTreatBindingLookupFailureAsNoBinding(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()
	userinfo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"node-db-failure","username":"alice","trust_level":2}`))
	}))
	defer userinfo.Close()

	svc := &Service{db: mock, secret: []byte("test-secret")}
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, userinfo_url, is_enabled FROM oauth_providers WHERE name = $1`)).
		WithArgs("nodeloc").
		WillReturnRows(pgxmock.NewRows([]string{"id", "name", "userinfo_url", "is_enabled"}).
			AddRow(uuid.New(), "nodeloc", userinfo.URL, true))
	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).WithArgs("nodeloc:node-db-failure").
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT value FROM settings WHERE key='external_level_policy'`)).
		WillReturnError(pgx.ErrNoRows)
	mock.ExpectQuery(`FROM oauth_account_bindings b JOIN users u ON u.id = b.user_id`).
		WithArgs("nodeloc", "node-db-failure").WillReturnError(errors.New("database unavailable"))
	mock.ExpectRollback()

	_, err = svc.oauthCallbackWithTokenData(t.Context(), "nodeloc", oauthTokenData{AccessToken: "fresh-access"})
	if err == nil || !strings.Contains(err.Error(), "failed to load oauth binding owner") {
		t.Fatalf("oauthCallbackWithTokenData() error = %v, want binding lookup failure", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}

func TestIdentityLockAlsoSerializesProvidersWithoutTrustLevels(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()
	userinfo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"sub":"google-user-1","name":"Alice"}`))
	}))
	defer userinfo.Close()

	svc := &Service{db: mock, secret: []byte("test-secret")}
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, userinfo_url, is_enabled FROM oauth_providers WHERE name = $1`)).
		WithArgs("google").
		WillReturnRows(pgxmock.NewRows([]string{"id", "name", "userinfo_url", "is_enabled"}).
			AddRow(uuid.New(), "google", userinfo.URL, true))
	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).WithArgs("google:google-user-1").
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT value FROM settings WHERE key='external_level_policy'`)).
		WillReturnError(pgx.ErrNoRows)
	mock.ExpectQuery(`FROM oauth_account_bindings b JOIN users u ON u.id = b.user_id`).
		WithArgs("google", "google-user-1").WillReturnError(errors.New("stop after identity lock"))
	mock.ExpectRollback()

	_, err = svc.oauthCallbackWithTokenData(t.Context(), "google", oauthTokenData{AccessToken: "fresh-access"})
	if err == nil || !strings.Contains(err.Error(), "failed to load oauth binding owner") {
		t.Fatalf("oauthCallbackWithTokenData() error = %v, want lookup failure after identity lock", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}

func TestNodeLocLevelMappingUsesCanonicalExternalCode(t *testing.T) {
	policy := externalLevelPolicy{
		DefaultLocalLevel: 0,
		Mappings: map[string]int{
			"tl0": 4,
			"tl1": 3,
			"tl2": 2,
			"tl3": 1,
			"tl4": 0,
		},
	}
	for level := 0; level <= 4; level++ {
		code := fmt.Sprintf("TL%d", level)
		if got, want := policy.localLevelForExternal(code), 4-level; got != want {
			t.Fatalf("localLevelForExternal(%q) = %d, want %d", code, got, want)
		}
	}
	if got := policy.localLevelForExternal("unknown"); got != 0 {
		t.Fatalf("unknown external level mapped to %d, want default L0", got)
	}
}

// NodeLoc moved to nine tiers on 2026-12-01 (TL0 青铜 ... TL8 传奇).
func TestNodeLocNineTierLevels(t *testing.T) {
	cases := map[string]string{
		"0": "tl0", "3": "tl3", "5": "tl5", "8": "tl8", "9": "", "-1": "",
		"TL8": "tl8", "tl 6": "tl6", "TL9": "",
		"青铜": "tl0", "白银": "tl1", "黄金": "tl2", "铂金": "tl3", "钻石": "tl4",
		"王者": "tl5", "无双": "tl6", "荣耀": "tl7", "传奇": "tl8",
		"钻石会员 (TL3)": "tl3",
	}
	for in, want := range cases {
		if got := normalizeExternalLevelCode(in); got != want {
			t.Fatalf("normalizeExternalLevelCode(%q) = %q, want %q", in, got, want)
		}
	}
	for _, n := range []string{"5", "6", "7", "8"} {
		info := map[string]interface{}{"trust_level": json.Number(n), "tier_name": "ignored"}
		if got := detectExternalLevel(info); got != "tl"+n {
			t.Fatalf("detectExternalLevel(trust_level=%s) = %q", n, got)
		}
	}
	if got := detectExternalLevel(map[string]interface{}{"tier_name": "传奇"}); got != "tl8" {
		t.Fatalf("tier_name fallback = %q, want tl8", got)
	}
	if externalLevelWeight("tl8") <= externalLevelWeight("tl4") || externalLevelWeight("tl0") != 1 || externalLevelWeight("") != 0 {
		t.Fatal("external level weights are not ordered TL0..TL8")
	}
	policy := externalLevelPolicy{MinExternalLevel: "tl2", Mappings: defaultExternalLevelMappings()}
	if !policy.allowExternalLevel("tl8") || policy.allowExternalLevel("tl1") {
		t.Fatal("minimum TL2 must admit TL8 and reject TL1")
	}
	for code, want := range map[string]int{"tl2": 2, "tl3": 2, "tl4": 3, "tl5": 4, "tl8": 4} {
		if got := policy.localLevelForExternal(code); got != want {
			t.Fatalf("default mapping %s = %d, want %d", code, got, want)
		}
	}
}

func TestUnbindOAuthAccountRollsBackWhenLevelRestoreFails(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()
	userID := uuid.New()
	previousLevel := 2
	svc := &Service{db: mock}

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT true FROM users WHERE id = \$1 FOR UPDATE`).WithArgs(userID).
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery(`SELECT b.previous_level`).WithArgs(userID, "nodeloc").
		WillReturnRows(pgxmock.NewRows([]string{"previous_level"}).AddRow(&previousLevel))
	mock.ExpectExec(`DELETE FROM oauth_account_bindings`).WithArgs(userID, "nodeloc").
		WillReturnResult(pgxmock.NewResult("DELETE", 1))
	mock.ExpectExec(`UPDATE users SET level = \$1`).WithArgs(previousLevel, userID).
		WillReturnError(errors.New("write failed"))
	mock.ExpectRollback()

	if err := svc.UnbindOAuthAccount(t.Context(), userID, " NodeLoc "); err == nil || !strings.Contains(err.Error(), "restore user level") {
		t.Fatalf("UnbindOAuthAccount() error = %v, want atomic restore failure", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}

func TestManualNodeLocBindRejectsIdentityOwnedByAnotherUser(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()
	userID := uuid.New()
	svc := &Service{db: mock}

	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).WithArgs("nodeloc:already-owned").
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(`SELECT user_id FROM oauth_account_bindings`).WithArgs("nodeloc", "already-owned").
		WillReturnRows(pgxmock.NewRows([]string{"user_id"}).AddRow(uuid.New()))
	mock.ExpectRollback()

	_, err = svc.bindOAuthAccount(t.Context(), userID, "NodeLoc", oauthIdentity{
		ExternalID: " already-owned ", ExternalLevel: "TL2",
	}, oauthTokenData{}, externalLevelPolicy{Mappings: map[string]int{"tl2": 2}})
	if !errors.Is(err, ErrOAuthBindingConflict) {
		t.Fatalf("bindOAuthAccount() error = %v, want ErrOAuthBindingConflict", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}
