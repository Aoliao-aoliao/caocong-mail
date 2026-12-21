// Package settingsecret centralises encryption for credentials stored in the
// global settings table. Readers keep accepting legacy plaintext values so an
// existing installation can be migrated without downtime.
package settingsecret

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/nodemail/backend/internal/cryptu"
	"github.com/rs/zerolog/log"
)

var sensitiveKeys = map[string]struct{}{
	"tls_cert_key":                    {},
	"default_image_host_api_key":      {},
	"telegram_bot_token":              {},
	"attachment_s3_access_key_id":     {},
	"attachment_s3_secret_access_key": {},
	"system_smtp_password":            {},
	"nodeloc_payment_token":           {},
	"nodeloc_payment_secret":          {},
	"epay_key":                        {},
	"bepusdt_token":                   {},
	"turnstile_secret_key":            {},
}

type settingsDB interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// IsSensitive reports whether a global setting must be encrypted at rest and
// redacted from API responses.
func IsSensitive(key string) bool {
	_, ok := sensitiveKeys[key]
	return ok
}

// Encrypt encrypts a sensitive setting. Non-sensitive values are returned as
// supplied, which makes this safe to use at the settings persistence boundary.
func Encrypt(key, value string) (string, error) {
	if !IsSensitive(key) {
		return value, nil
	}
	return cryptu.EncryptString(value)
}

// Decrypt decrypts a sensitive setting and accepts legacy plaintext. Values
// for non-sensitive settings pass through unchanged.
func Decrypt(key, value string) (string, error) {
	if !IsSensitive(key) {
		return value, nil
	}
	return cryptu.DecryptString(value)
}

// MigrateLegacy encrypts every legacy plaintext credential in the settings
// table. The compare-and-swap UPDATE avoids overwriting a concurrent admin
// change. When no KEK is configured EncryptString returns the original value,
// so this routine safely becomes a no-op.
func MigrateLegacy(ctx context.Context, db settingsDB) {
	if db == nil {
		return
	}
	keys := make([]string, 0, len(sensitiveKeys))
	for key := range sensitiveKeys {
		keys = append(keys, key)
	}
	rows, err := db.Query(ctx, `
		SELECT key, COALESCE(value #>> '{}', '')
		FROM settings
		WHERE key = ANY($1::text[])
	`, keys)
	if err != nil {
		log.Warn().Err(err).Msg("sensitive settings migration query failed")
		return
	}
	type legacySetting struct {
		key   string
		value string
	}
	legacy := make([]legacySetting, 0)
	for rows.Next() {
		var key string
		var value string
		if scanErr := rows.Scan(&key, &value); scanErr != nil {
			continue
		}
		trimmed := strings.TrimSpace(value)
		if trimmed == "" || strings.HasPrefix(trimmed, "enc:v1:") {
			continue
		}
		legacy = append(legacy, legacySetting{key: key, value: trimmed})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		log.Warn().Err(err).Msg("sensitive settings migration scan failed")
		return
	}
	for _, item := range legacy {
		encrypted, encryptErr := cryptu.EncryptString(item.value)
		if encryptErr != nil {
			log.Warn().Err(encryptErr).Str("key", item.key).Msg("sensitive setting migration failed")
			continue
		}
		if encrypted == item.value {
			continue
		}
		payload, marshalErr := json.Marshal(encrypted)
		if marshalErr != nil {
			continue
		}
		if _, updateErr := db.Exec(ctx, `
			UPDATE settings
			SET value=$1::jsonb, updated_at=NOW()
			WHERE key=$2 AND value #>> '{}'=$3
		`, string(payload), item.key, item.value); updateErr != nil {
			log.Warn().Err(updateErr).Str("key", item.key).Msg("sensitive setting migration failed")
		}
	}
}
