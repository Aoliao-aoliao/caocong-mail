package settingsecret

import (
	"regexp"
	"strings"
	"testing"

	"github.com/pashagolub/pgxmock/v4"
)

const testKEK = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

func TestSensitiveSettingRoundTrip(t *testing.T) {
	t.Setenv("SENDCHANNEL_KEK_HEX", testKEK)
	stored, err := Encrypt("tls_cert_key", "private-key-material")
	if err != nil {
		t.Fatal(err)
	}
	if stored == "private-key-material" || !strings.HasPrefix(stored, "enc:v1:") {
		t.Fatalf("Encrypt() returned an unencrypted value: %q", stored)
	}
	plain, err := Decrypt("tls_cert_key", stored)
	if err != nil {
		t.Fatal(err)
	}
	if plain != "private-key-material" {
		t.Fatalf("Decrypt() = %q", plain)
	}
}

func TestMigrateLegacyEncryptsPlaintextWithCompareAndSwap(t *testing.T) {
	t.Setenv("SENDCHANNEL_KEK_HEX", testKEK)
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()
	mock.ExpectQuery(`SELECT key, COALESCE\(value #>> '\{\}', ''\)[\s\S]*FROM settings`).
		WithArgs(pgxmock.AnyArg()).
		WillReturnRows(pgxmock.NewRows([]string{"key", "value"}).AddRow("epay_key", "legacy-secret"))
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE settings
			SET value=$1::jsonb, updated_at=NOW()
			WHERE key=$2 AND value #>> '{}'=$3`)).
		WithArgs(pgxmock.AnyArg(), "epay_key", "legacy-secret").
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))

	MigrateLegacy(t.Context(), mock)
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
