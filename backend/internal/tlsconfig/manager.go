package tlsconfig

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"sync/atomic"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/settingsecret"
	"github.com/rs/zerolog/log"
)

// Manager handles dynamic TLS Certificate hot-reloading from PostgreSQL.
type Manager struct {
	db      *pgxpool.Pool
	certRef atomic.Pointer[tls.Certificate]
}

var GlobalManager *Manager

// InitManager sets up the global singleton for TLS.
func InitManager(db *pgxpool.Pool) {
	GlobalManager = &Manager{
		db: db,
	}
	GlobalManager.Reload()
}

// Reload queries settings and caches the X509 keypair atomically.
func (m *Manager) Reload() {
	var pemData, keyData string
	var enabledStr string

	// Query the 3 related keys
	rows, err := m.db.Query(context.Background(), "SELECT key, value FROM settings WHERE key IN ('tls_cert_pem', 'tls_cert_key', 'tls_enabled')")
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var k, v string
			if err := rows.Scan(&k, &v); err == nil {
				var finalStr string
				if err := json.Unmarshal([]byte(v), &finalStr); err != nil {
					finalStr = v // fallback
				}
				if k == "tls_cert_pem" {
					pemData = finalStr
				} else if k == "tls_cert_key" {
					decrypted, decryptErr := settingsecret.Decrypt(k, finalStr)
					if decryptErr != nil {
						log.Error().Err(decryptErr).Msg("TLS Manager: private key cannot be decrypted")
						keyData = ""
					} else {
						keyData = decrypted
					}
				} else if k == "tls_enabled" {
					enabledStr = finalStr
				}
			}
		}
	}

	if enabledStr != "true" || pemData == "" || keyData == "" {
		m.certRef.Store(nil) // clear pointer, indicating no TLS
		log.Info().Msg("TLS Manager: TLS is disabled or certificate missing")
		return
	}

	// Try to parse X509 keypair
	cert, err := tls.X509KeyPair([]byte(pemData), []byte(keyData))
	if err != nil {
		log.Error().Err(err).Msg("TLS Manager: Failed to parse X509 KeyPair")
		m.certRef.Store(nil)
		return
	}

	// Update memory successfully
	m.certRef.Store(&cert)
	log.Info().Msg("TLS Manager: Successfully hot-reloaded certificates")
}

// GetCertificate is invoked by net/http or go-smtp handles for each ClientHello.
// It returns the currently active certificate pointer in O(1).
func (m *Manager) GetCertificate(clientHello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	cert := m.certRef.Load()
	if cert == nil {
		return nil, nil // No certificate to provide
	}
	return cert, nil
}

// GetTLSConfig returns a tls.Config object natively bound to this manager.
// Will return nil if TLS is globally disabled/missing (or you can return an empty one).
// For go-smtp STARTTLS, if it's nil, STARTTLS is not offered.
func (m *Manager) GetTLSConfig() *tls.Config {
	if m.certRef.Load() == nil {
		return nil
	}
	return &tls.Config{
		GetCertificate: m.GetCertificate,
		MinVersion:     tls.VersionTLS12,
	}
}
