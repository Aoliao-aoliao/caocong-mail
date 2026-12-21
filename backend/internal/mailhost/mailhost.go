// Package mailhost resolves the public hostname of the mail server. Runtime
// admin settings are authoritative; environment variables are bootstrap
// fallbacks for installs that have not configured the setting yet.
package mailhost

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
)

type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...interface{}) pgx.Row
}

// Resolve returns a normalized, usable FQDN. A non-empty database setting is
// authoritative, including when it is invalid: silently falling back in that
// case would publish or announce a hostname different from the admin's value.
func Resolve(ctx context.Context, db Querier) (string, error) {
	if db != nil {
		var configured string
		err := db.QueryRow(ctx, `
			SELECT COALESCE(value #>> '{}', '')
			FROM settings
			WHERE key='mail_server_hostname'
		`).Scan(&configured)
		switch {
		case err == nil && strings.TrimSpace(configured) != "":
			return validate(configured, "mail_server_hostname setting")
		case err == nil, errors.Is(err, pgx.ErrNoRows):
			// Empty/missing means the installation still uses its environment.
		default:
			return "", fmt.Errorf("read mail_server_hostname setting: %w", err)
		}
	}

	var firstInvalid string
	for _, key := range []string{"MAIL_SERVER_HOSTNAME", "SMTP_DOMAIN"} {
		value := normalize(os.Getenv(key))
		if value == "" {
			continue
		}
		if IsFQDN(value) {
			return value, nil
		}
		if firstInvalid == "" {
			firstInvalid = key + "=" + value
		}
	}
	if firstInvalid != "" {
		return "", fmt.Errorf("%s is not a usable fully-qualified mail hostname", firstInvalid)
	}
	return "", fmt.Errorf("mail server hostname is not configured")
}

func validate(value, source string) (string, error) {
	host := normalize(value)
	if !IsFQDN(host) {
		return "", fmt.Errorf("%s %q is not a usable fully-qualified mail hostname", source, host)
	}
	return host, nil
}

func normalize(value string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(value), "."))
}

// IsFQDN accepts an ordinary multi-label DNS hostname suitable for MX, EHLO,
// TLS and PTR configuration. Loopback/local suffixes and bare IP addresses are
// rejected because public MTAs will not accept them as a server identity.
func IsFQDN(name string) bool {
	name = normalize(name)
	if name == "" || len(name) > 253 || net.ParseIP(name) != nil {
		return false
	}
	labels := strings.Split(name, ".")
	if len(labels) < 2 {
		return false
	}
	switch labels[len(labels)-1] {
	case "localhost", "localdomain", "local", "invalid":
		return false
	}
	for _, label := range labels {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
				return false
			}
		}
	}
	return true
}
