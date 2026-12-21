// Package turnstile verifies Cloudflare Turnstile tokens presented by the
// login and signup forms. Configuration lives in the settings table so an
// administrator can rotate keys without a redeploy, with environment variables
// as the fallback for a fresh install that has no settings rows yet.
package turnstile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/cryptu"
	"github.com/rs/zerolog/log"
)

// verifyEndpoint is a variable rather than a constant so tests can point it at
// a local stub instead of reaching Cloudflare.
var verifyEndpoint = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

var httpClient = &http.Client{Timeout: 10 * time.Second}

var (
	// ErrUnavailable means the verdict could not be obtained (network failure,
	// non-200 response, or Cloudflare reporting its own internal error). The
	// caller cannot conclude anything about the visitor from this.
	ErrUnavailable = errors.New("turnstile verification unavailable")
	// ErrRejected means Cloudflare returned a definitive negative verdict.
	ErrRejected = errors.New("turnstile challenge rejected")
)

type Config struct {
	Enabled      bool
	SiteKey      string
	SecretKey    string
	FromDatabase bool
}

// Active reports whether the complete configured challenge can be enforced.
// Callers must check Misconfigured first and fail closed when it is true.
func (c Config) Active() bool {
	return c.Enabled && c.SiteKey != "" && c.SecretKey != ""
}

// Misconfigured reports an enabled challenge whose key pair is incomplete.
func (c Config) Misconfigured() bool {
	return c.Enabled && (c.SiteKey == "" || c.SecretKey == "")
}

// Load resolves the configuration, letting a settings row override the
// environment so the admin UI stays authoritative once it has been used. An
// explicitly false TURNSTILE_ENABLED value is the sole exception: it is an
// operator recovery switch that can disable the challenge even when the
// database configuration is enabled.
type settingsQuerier interface {
	Query(context.Context, string, ...interface{}) (pgx.Rows, error)
}

func environmentConfig() Config {
	return Config{
		Enabled:   envTruthy(os.Getenv("TURNSTILE_ENABLED")),
		SiteKey:   strings.TrimSpace(os.Getenv("TURNSTILE_SITE_KEY")),
		SecretKey: strings.TrimSpace(os.Getenv("TURNSTILE_SECRET_KEY")),
	}
}

func Load(ctx context.Context, db *pgxpool.Pool) Config {
	if db == nil {
		return environmentConfig()
	}
	return loadWithQuerier(ctx, db)
}

func loadWithQuerier(ctx context.Context, db settingsQuerier) Config {
	envCfg := environmentConfig()
	forceDisabled := environmentForcesDisabled()
	rows, err := db.Query(ctx, `
		SELECT key, value #>> '{}' FROM settings
		WHERE key IN ('turnstile_enabled', 'turnstile_site_key', 'turnstile_secret_key')
	`)
	if err != nil {
		log.Error().Err(err).Msg("turnstile settings cannot be loaded")
		if forceDisabled {
			return Config{Enabled: false, FromDatabase: true}
		}
		return Config{Enabled: true, FromDatabase: true}
	}
	defer rows.Close()
	dbCfg := Config{FromDatabase: true}
	found := false
	for rows.Next() {
		var key string
		var value pgtype.Text
		if err := rows.Scan(&key, &value); err != nil {
			log.Error().Err(err).Msg("turnstile settings cannot be read")
			if forceDisabled {
				return Config{Enabled: false, FromDatabase: true}
			}
			return Config{Enabled: true, FromDatabase: true}
		}
		found = true
		if !value.Valid {
			continue
		}
		trimmed := strings.TrimSpace(value.String)
		switch key {
		case "turnstile_enabled":
			dbCfg.Enabled = envTruthy(trimmed)
		case "turnstile_site_key":
			dbCfg.SiteKey = trimmed
		case "turnstile_secret_key":
			if trimmed != "" {
				decrypted, decryptErr := cryptu.DecryptString(trimmed)
				if decryptErr != nil {
					log.Error().Err(decryptErr).Msg("turnstile secret cannot be decrypted")
					dbCfg.SecretKey = ""
				} else {
					dbCfg.SecretKey = decrypted
				}
			}
		}
	}
	if rows.Err() != nil {
		log.Error().Err(rows.Err()).Msg("turnstile settings query failed")
		if forceDisabled {
			return Config{Enabled: false, FromDatabase: true}
		}
		return Config{Enabled: true, FromDatabase: true}
	}
	// Never mix the two sources. Once any administrator setting exists, its
	// complete key pair and enabled state are authoritative, including blanks
	// and false. Environment values are only a fresh-install fallback.
	if found {
		if forceDisabled {
			dbCfg.Enabled = false
		}
		return dbCfg
	}
	return envCfg
}

// MigrateLegacySecret encrypts a plaintext database secret in place. The
// compare in the UPDATE keeps concurrent admin changes from being overwritten.
func MigrateLegacySecret(ctx context.Context, db *pgxpool.Pool) {
	if db == nil {
		return
	}
	var stored string
	if err := db.QueryRow(ctx, `SELECT value #>> '{}' FROM settings WHERE key='turnstile_secret_key'`).Scan(&stored); err != nil {
		return
	}
	stored = strings.TrimSpace(stored)
	if stored == "" || strings.HasPrefix(stored, "enc:v1:") {
		return
	}
	encrypted, err := cryptu.EncryptString(stored)
	if err != nil || encrypted == stored {
		if err != nil {
			log.Warn().Err(err).Msg("turnstile secret migration failed")
		}
		return
	}
	payload, err := json.Marshal(encrypted)
	if err != nil {
		return
	}
	if _, err := db.Exec(ctx, `UPDATE settings SET value=$1::jsonb, updated_at=NOW() WHERE key='turnstile_secret_key' AND value #>> '{}'=$2`, string(payload), stored); err != nil {
		log.Warn().Err(err).Msg("turnstile secret migration failed")
	}
}

func envTruthy(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true", "1", "yes", "on":
		return true
	default:
		return false
	}
}

// environmentForcesDisabled deliberately accepts only explicit false values.
// An empty value (the compose default) or a typo must not silently bypass a
// database-enabled challenge.
func environmentForcesDisabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("TURNSTILE_ENABLED"))) {
	case "false", "0", "no", "off":
		return true
	default:
		return false
	}
}

// Verify exchanges a client token for Cloudflare's verdict. remoteIP is
// optional and is only forwarded when it parses, because a bogus value makes
// Cloudflare reject an otherwise legitimate token.
func Verify(ctx context.Context, secret, token, remoteIP string) error {
	secret = strings.TrimSpace(secret)
	token = strings.TrimSpace(token)
	if secret == "" || token == "" {
		return fmt.Errorf("%w: missing secret or token", ErrRejected)
	}

	form := url.Values{}
	form.Set("secret", secret)
	form.Set("response", token)
	if ip := strings.TrimSpace(remoteIP); ip != "" && net.ParseIP(ip) != nil {
		form.Set("remoteip", ip)
	}

	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, verifyEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: siteverify returned %d", ErrUnavailable, resp.StatusCode)
	}

	var out struct {
		Success    bool     `json:"success"`
		ErrorCodes []string `json:"error-codes"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&out); err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if out.Success {
		return nil
	}
	for _, code := range out.ErrorCodes {
		// Cloudflare failing on its own side must not be reported to the user
		// as a failed challenge, otherwise retrying looks pointless to them.
		if code == "internal-error" {
			return fmt.Errorf("%w: %s", ErrUnavailable, code)
		}
	}
	return fmt.Errorf("%w: %s", ErrRejected, strings.Join(out.ErrorCodes, ","))
}
