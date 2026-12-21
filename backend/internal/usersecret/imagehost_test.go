package usersecret

import (
	"regexp"
	"strings"
	"testing"

	"github.com/pashagolub/pgxmock/v4"
)

const testKEK = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

func TestImageHostAPIKeyRoundTrip(t *testing.T) {
	t.Setenv("SENDCHANNEL_KEK_HEX", testKEK)
	stored, err := EncryptImageHostAPIKey("  personal-secret  ")
	if err != nil {
		t.Fatal(err)
	}
	if stored == "personal-secret" || !strings.HasPrefix(stored, encryptedPrefix) {
		t.Fatalf("EncryptImageHostAPIKey() returned an unencrypted value: %q", stored)
	}
	plain, err := DecryptImageHostAPIKey(stored)
	if err != nil {
		t.Fatal(err)
	}
	if plain != "personal-secret" {
		t.Fatalf("DecryptImageHostAPIKey() = %q", plain)
	}
}

func TestMigrateLegacyImageHostAPIKeysUsesCompareAndSwap(t *testing.T) {
	t.Setenv("SENDCHANNEL_KEK_HEX", testKEK)
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()
	mock.ExpectQuery(`SELECT id::text, COALESCE\(image_host_api_key, ''\)[\s\S]*FROM users`).
		WillReturnRows(pgxmock.NewRows([]string{"id", "image_host_api_key"}).
			AddRow("00000000-0000-0000-0000-000000000001", "legacy-secret").
			AddRow("00000000-0000-0000-0000-000000000002", encryptedPrefix+"already-encrypted"))
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE users
			SET image_host_api_key=$1, updated_at=NOW()
			WHERE id=$2 AND image_host_api_key=$3`)).
		WithArgs(pgxmock.AnyArg(), "00000000-0000-0000-0000-000000000001", "legacy-secret").
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))

	MigrateLegacyImageHostAPIKeys(t.Context(), mock)
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
