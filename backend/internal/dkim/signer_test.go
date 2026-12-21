package dkim

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"strings"
	"testing"

	msgauth "github.com/emersion/go-msgauth/dkim"
)

// TestIndependentVerify checks our signer against a third-party DKIM verifier
// so the test cannot pass by sharing a misreading of RFC 6376 with the signer.
func TestIndependentVerify(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	privPEM := string(pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(key),
	}))
	pubDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	txt := "v=DKIM1; k=rsa; p=" + base64.StdEncoding.EncodeToString(pubDER)

	cases := map[string][]string{
		"plain": {
			"From: Alice <alice@example.com>",
			"To: bob@test.org",
			"Subject: Hello world",
			"Date: Mon, 04 Aug 2025 12:00:00 +0000",
			"Message-ID: <a@example.com>",
			"MIME-Version: 1.0",
			"Content-Type: text/plain; charset=utf-8",
			"",
			"body line one",
			"body line two",
			"",
			"",
		},
		// A Q-encoded non-ASCII subject, as the mail builder now emits.
		"encoded-subject": {
			"From: Alice <alice@example.com>",
			"To: bob@test.org",
			"Subject: =?utf-8?q?=E6=88=91=E6=98=8E=E5=A4=A9=E6=9C=89=E4=BA=8B?=",
			"Date: Mon, 04 Aug 2025 12:00:00 +0000",
			"Message-ID: <b@example.com>",
			"MIME-Version: 1.0",
			"Content-Type: text/plain; charset=utf-8",
			"",
			"body",
		},
		// Folded headers and trailing whitespace: exactly what relaxed
		// canonicalization is supposed to absorb.
		"folded-and-trailing-wsp": {
			"From: Alice <alice@example.com>",
			"To: bob@test.org,",
			"\tcarol@test.org",
			"Subject: a subject that is folded",
			"\tacross two lines",
			"Date: Mon, 04 Aug 2025 12:00:00 +0000",
			"Message-ID: <c@example.com>",
			"MIME-Version: 1.0",
			"Content-Type: text/plain; charset=utf-8",
			"",
			"body with trailing spaces   ",
			"and  collapsed   runs",
			"",
		},
		"multipart": {
			"From: Alice <alice@example.com>",
			"To: bob@test.org",
			"Subject: multipart",
			"Date: Mon, 04 Aug 2025 12:00:00 +0000",
			"Message-ID: <d@example.com>",
			"MIME-Version: 1.0",
			"Content-Type: multipart/alternative; boundary=\"bnd1\"",
			"",
			"--bnd1",
			"Content-Type: text/plain; charset=utf-8",
			"Content-Transfer-Encoding: 8bit",
			"",
			"plain part",
			"--bnd1",
			"Content-Type: text/html; charset=utf-8",
			"Content-Transfer-Encoding: 8bit",
			"",
			"<p>html part</p>",
			"--bnd1--",
			"",
		},
	}

	for name, lines := range cases {
		t.Run(name, func(t *testing.T) {
			raw := strings.Join(lines, "\r\n")
			signed, err := Sign([]byte(raw), "example.com", "default", privPEM)
			if err != nil {
				t.Fatalf("Sign: %v", err)
			}
			vs, err := msgauth.VerifyWithOptions(bytes.NewReader(signed), &msgauth.VerifyOptions{
				LookupTXT: func(string) ([]string, error) { return []string{txt}, nil },
			})
			if err != nil {
				t.Fatalf("VerifyWithOptions: %v", err)
			}
			if len(vs) != 1 {
				t.Fatalf("expected 1 verification, got %d", len(vs))
			}
			if vs[0].Err != nil {
				t.Fatalf("third-party verifier rejected the signature: %v", vs[0].Err)
			}
			t.Logf("verified domain=%s headers=%v", vs[0].Domain, vs[0].HeaderKeys)
		})
	}
}
