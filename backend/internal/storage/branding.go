package storage

import (
	"context"
	"io"

	"github.com/jackc/pgx/v5/pgxpool"
)

// brandingPrefix keeps tenant logos outside the attachment prefix so the
// attachment retention lifecycle rule can never expire them.
const brandingPrefix = "branding"

func isRemoteDriver(driver string) bool {
	return driver == "s3" || driver == "b2" || driver == "backblaze"
}

// PutBrandingAsset stores a tenant branding asset (e.g. an org logo) and
// returns its storage key. Reads and deletes go through GetAttachment /
// DeleteAttachment, which are key-based.
func PutBrandingAsset(ctx context.Context, db *pgxpool.Pool, filename string, body io.Reader, size int64, contentType string) (string, error) {
	store, cfg, err := NewAttachmentStore(ctx, db)
	if err != nil {
		return "", err
	}
	key := ObjectName(filename)
	if isRemoteDriver(cfg.Driver) {
		key = JoinObjectKey(brandingPrefix, key)
	}
	if err := store.Put(ctx, key, body, size, contentType); err != nil {
		return "", err
	}
	return key, nil
}
