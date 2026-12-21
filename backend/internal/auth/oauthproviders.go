package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog/log"

	"github.com/nodemail/backend/internal/models"
)

// githubEmailsURL is derived from the configured userinfo endpoint in
// fetchGitHubEmail; this is the public default.
const githubEmailsURL = "https://api.github.com/user/emails"

// providerHasExternalLevels reports whether a provider publishes the community
// trust/membership level understood by externalLevelPolicy. That policy is a
// NodeLoc-specific TL0-TL4 mapping, so an administrator-defined OAuth provider
// must not be opted in merely because it is absent from a denylist.
func providerHasExternalLevels(providerName string) bool {
	return strings.EqualFold(strings.TrimSpace(providerName), "nodeloc")
}

// fetchGitHubEmail returns the account's primary confirmed address. GitHub's
// /user endpoint only carries the optional public email and never reports
// whether it was confirmed, so ownership can only be established here.
func (s *Service) fetchGitHubEmail(ctx context.Context, accessToken string) (string, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, githubEmailsURL, nil)
	if err != nil {
		return "", false
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := oauthHTTPClient.Do(req)
	if err != nil {
		log.Warn().Err(err).Msg("github: failed to fetch account emails")
		return "", false
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Most often the user:email scope was not granted.
		log.Warn().Int("status", resp.StatusCode).Msg("github: account emails unavailable")
		return "", false
	}

	var entries []struct {
		Email    string `json:"email"`
		Primary  bool   `json:"primary"`
		Verified bool   `json:"verified"`
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err := json.Unmarshal(body, &entries); err != nil {
		return "", false
	}

	var fallback string
	for _, entry := range entries {
		email := strings.ToLower(strings.TrimSpace(entry.Email))
		if email == "" || !entry.Verified {
			continue
		}
		if entry.Primary {
			return email, true
		}
		if fallback == "" {
			fallback = email
		}
	}
	return fallback, fallback != ""
}

// linkOAuthByVerifiedEmail attaches the provider account to the existing user
// that owns the same confirmed address and returns it. A nil user means there
// was no such account and the caller should create one.
func (s *Service) linkOAuthByVerifiedEmail(ctx context.Context, providerName string, identity oauthIdentity, tokenData oauthTokenData, policy externalLevelPolicy) (*models.User, error) {
	// NodeLoc identities must never take ownership of a local account merely
	// because the provider reports the same email address. Local users link
	// NodeLoc only through the explicit password/TOTP step-up flow.
	if strings.EqualFold(strings.TrimSpace(providerName), "nodeloc") {
		return nil, nil
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to start verified-email oauth link: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var userID uuid.UUID
	err = tx.QueryRow(ctx, `
		SELECT id FROM users
		WHERE lower(btrim(email)) = $1 AND email_verified AND is_active
		ORDER BY created_at ASC
		LIMIT 1
		FOR UPDATE
	`, identity.Email).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) || userID == uuid.Nil {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to find verified-email oauth account: %w", err)
	}

	// Never hijack an account that already linked a *different* identity from
	// this same provider.
	var boundElsewhere bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM oauth_account_bindings
			WHERE user_id = $1 AND provider = $2 AND external_id <> $3
		)
	`, userID, providerName, identity.ExternalID).Scan(&boundElsewhere); err == nil && boundElsewhere {
		return nil, nil
	} else if err != nil {
		return nil, fmt.Errorf("failed to check verified-email oauth binding: %w", err)
	}

	if err := s.upsertOAuthBindingWithDB(ctx, tx, userID, providerName, identity, tokenData); err != nil {
		return nil, err
	}
	// Reaching this path means there was no binding for this external identity:
	// this is its first verified-email link. Apply the NodeLoc mapping once even
	// when later login synchronization is disabled, matching the explicit bind
	// flow and preventing the displayed TL from disagreeing with the quota tier.
	if providerHasExternalLevels(providerName) {
		targetLevel := policy.localLevelForExternal(identity.ExternalLevel)
		if _, err := tx.Exec(ctx, `UPDATE users SET level = $1, updated_at = NOW() WHERE id = $2`, targetLevel, userID); err != nil {
			return nil, fmt.Errorf("failed to apply verified-email oauth level: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit verified-email oauth link: %w", err)
	}
	if identity.AvatarURL != "" {
		s.syncOAuthAvatar(ctx, userID, identity.AvatarURL)
	}
	user, err := s.GetUserByID(ctx, userID.String())
	if err != nil {
		return nil, fmt.Errorf("failed to load linked user: %w", err)
	}
	log.Info().Str("provider", providerName).Str("user_id", userID.String()).
		Msg("linked oauth identity to existing account by verified email")
	return user, nil
}

// uniqueUsername turns a provider display name into a username nobody else
// holds. Provider handles collide far more often than community UIDs did, and a
// collision must not turn into a failed login.
func (s *Service) uniqueUsername(ctx context.Context, base string) (string, error) {
	base = strings.TrimSpace(base)
	if base == "" {
		base = "user"
	}
	if isReservedUsername(base) {
		base = base + "1"
	}
	candidate := base
	for i := 1; i <= 50; i++ {
		var exists bool
		if err := s.db.QueryRow(ctx,
			`SELECT EXISTS(SELECT 1 FROM users WHERE lower(username) = lower($1))`, candidate).Scan(&exists); err != nil {
			return "", err
		}
		if !exists {
			return candidate, nil
		}
		candidate = fmt.Sprintf("%s%d", base, i)
	}
	suffix, err := generateNumericCode(6)
	if err != nil {
		return "", err
	}
	return base + suffix, nil
}

// availableUsername returns desired when it is free (or already owned by
// keepUserID), otherwise the user's current name, so a rename on login can
// never fail.
func (s *Service) availableUsername(ctx context.Context, desired string, keepUserID uuid.UUID) string {
	desired = strings.TrimSpace(desired)
	current := ""
	_ = s.db.QueryRow(ctx, `SELECT username FROM users WHERE id = $1`, keepUserID).Scan(&current)
	if desired == "" {
		return current
	}
	var takenByOther bool
	if err := s.db.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM users WHERE lower(username) = lower($1) AND id <> $2)
	`, desired, keepUserID).Scan(&takenByOther); err != nil || takenByOther {
		if current != "" {
			return current
		}
		return desired
	}
	return desired
}

// nullableEmail keeps the column NULL instead of storing an empty string, so
// the partial unique index on verified addresses stays meaningful.
func nullableEmail(email string) interface{} {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return nil
	}
	return email
}

// nullableString stores NULL instead of an empty string for optional text columns.
func nullableString(value string) interface{} {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return value
}

// syncOAuthAvatar refreshes a user's avatar from their provider on every
// login, since accounts change their picture more often than their name.
func (s *Service) syncOAuthAvatar(ctx context.Context, userID uuid.UUID, avatarURL string) {
	s.syncOAuthAvatarWithDB(ctx, s.db, userID, avatarURL)
}

func (s *Service) syncOAuthAvatarWithDB(ctx context.Context, db oauthBindingDB, userID uuid.UUID, avatarURL string) {
	if _, err := db.Exec(ctx, `UPDATE users SET avatar_url = $1, updated_at = NOW() WHERE id = $2`, avatarURL, userID); err != nil {
		log.Warn().Err(err).Str("user_id", userID.String()).Msg("failed to sync oauth avatar")
	}
}

// boolFromOAuthValue reads the loosely-typed booleans providers return
// (`true`, `"true"`, `1`).
func boolFromOAuthValue(value interface{}) bool {
	switch v := value.(type) {
	case bool:
		return v
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "true", "1", "yes":
			return true
		}
	case json.Number:
		if n, err := v.Int64(); err == nil {
			return n != 0
		}
	case float64:
		return v != 0
	}
	return false
}
