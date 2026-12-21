// Package contactsync keeps the address book in step with successful inbound
// and outbound delivery. Manual contacts always retain their manual source.
package contactsync

import (
	"context"
	"net/mail"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

func RecordForMailbox(ctx context.Context, db *pgxpool.Pool, mailboxID, name, rawAddress, source string) error {
	var userID string
	if err := db.QueryRow(ctx, `SELECT user_id::text FROM mailboxes WHERE id=$1`, mailboxID).Scan(&userID); err != nil {
		return err
	}
	return Record(ctx, db, userID, name, rawAddress, source)
}

func Record(ctx context.Context, db *pgxpool.Pool, userID, name, rawAddress, source string) error {
	userID = strings.TrimSpace(userID)
	name = strings.TrimSpace(name)
	source = strings.ToLower(strings.TrimSpace(source))
	if userID == "" || (source != "sent" && source != "received") {
		return nil
	}
	parsed, err := mail.ParseAddress(strings.TrimSpace(rawAddress))
	if err != nil || strings.TrimSpace(parsed.Address) == "" {
		return nil
	}
	address := strings.ToLower(strings.TrimSpace(parsed.Address))
	if len(address) > 320 {
		return nil
	}
	_, err = db.Exec(ctx, `
		INSERT INTO contacts (user_id, name, email, type, created_at)
		VALUES ($1,$2,$3,$4,NOW())
		ON CONFLICT (user_id, email) DO UPDATE SET
			name = CASE
				WHEN COALESCE(contacts.name, '') = '' THEN EXCLUDED.name
				ELSE contacts.name
			END,
			type = CASE WHEN contacts.type='manual' THEN 'manual' ELSE EXCLUDED.type END,
			created_at = NOW()
	`, userID, name, address, source)
	return err
}

func RecordMany(ctx context.Context, db *pgxpool.Pool, userID string, addresses []string, source string) {
	seen := make(map[string]struct{}, len(addresses))
	for _, raw := range addresses {
		key := strings.ToLower(strings.TrimSpace(raw))
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		_ = Record(ctx, db, userID, "", raw, source)
	}
}
