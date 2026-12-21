// Package usersecret owns encryption for credentials stored on user rows.
package usersecret

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/nodemail/backend/internal/cryptu"
	"github.com/rs/zerolog/log"
)

const encryptedPrefix = "enc:v1:"

type imageHostKeyDB interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// EncryptImageHostAPIKey encrypts a personal image-host credential using the
// same KEK as the rest of the application's stored credentials.
func EncryptImageHostAPIKey(value string) (string, error) {
	return cryptu.EncryptString(strings.TrimSpace(value))
}

// DecryptImageHostAPIKey accepts both encrypted values and legacy plaintext so
// rolling upgrades can continue serving users while startup migration runs.
func DecryptImageHostAPIKey(value string) (string, error) {
	plain, err := cryptu.DecryptString(strings.TrimSpace(value))
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(plain), nil
}

// MigrateLegacyImageHostAPIKeys encrypts plaintext personal credentials at
// startup. The compare-and-swap update cannot overwrite a key changed by the
// user while the migration is running. Without a configured KEK, cryptu keeps
// the legacy value and this routine safely becomes a no-op.
func MigrateLegacyImageHostAPIKeys(ctx context.Context, db imageHostKeyDB) {
	if db == nil {
		return
	}
	rows, err := db.Query(ctx, `
		SELECT id::text, COALESCE(image_host_api_key, '')
		FROM users
		WHERE NULLIF(BTRIM(image_host_api_key), '') IS NOT NULL
	`)
	if err != nil {
		log.Warn().Err(err).Msg("personal image-host key migration query failed")
		return
	}
	type legacyKey struct {
		userID string
		value  string
	}
	legacy := make([]legacyKey, 0)
	for rows.Next() {
		var item legacyKey
		if scanErr := rows.Scan(&item.userID, &item.value); scanErr != nil {
			continue
		}
		item.value = strings.TrimSpace(item.value)
		if item.value == "" || strings.HasPrefix(item.value, encryptedPrefix) {
			continue
		}
		legacy = append(legacy, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		log.Warn().Err(err).Msg("personal image-host key migration scan failed")
		return
	}
	for _, item := range legacy {
		encrypted, encryptErr := EncryptImageHostAPIKey(item.value)
		if encryptErr != nil {
			log.Warn().Err(encryptErr).Str("user_id", item.userID).Msg("personal image-host key migration failed")
			continue
		}
		if encrypted == item.value {
			continue
		}
		if _, updateErr := db.Exec(ctx, `
			UPDATE users
			SET image_host_api_key=$1, updated_at=NOW()
			WHERE id=$2 AND image_host_api_key=$3
		`, encrypted, item.userID, item.value); updateErr != nil {
			log.Warn().Err(updateErr).Str("user_id", item.userID).Msg("personal image-host key migration failed")
		}
	}
}
