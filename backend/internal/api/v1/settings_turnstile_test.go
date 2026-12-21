package v1

import (
	"testing"

	"github.com/nodemail/backend/internal/mailer"
	"github.com/nodemail/backend/internal/turnstile"
)

func TestApplyTurnstileAdminSettings(t *testing.T) {
	stored := turnstile.Config{Enabled: true, SiteKey: "stored-site", SecretKey: "stored-secret"}
	tests := []struct {
		name     string
		settings map[string]interface{}
		want     turnstile.Config
	}{
		{
			name:     "omitted values preserve stored configuration",
			settings: map[string]interface{}{},
			want:     stored,
		},
		{
			name: "blank secret preserves stored secret",
			settings: map[string]interface{}{
				"turnstile_enabled":    true,
				"turnstile_site_key":   "new-site",
				"turnstile_secret_key": "",
			},
			want: turnstile.Config{Enabled: true, SiteKey: "new-site", SecretKey: "stored-secret"},
		},
		{
			name: "explicit blank site key is validated as blank",
			settings: map[string]interface{}{
				"turnstile_enabled":  true,
				"turnstile_site_key": "  ",
			},
			want: turnstile.Config{Enabled: true, SiteKey: "", SecretKey: "stored-secret"},
		},
		{
			name: "both keys can be rotated",
			settings: map[string]interface{}{
				"turnstile_site_key":   " new-site ",
				"turnstile_secret_key": " new-secret ",
			},
			want: turnstile.Config{Enabled: true, SiteKey: "new-site", SecretKey: "new-secret"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := applyTurnstileAdminSettings(stored, tc.settings)
			if got != tc.want {
				t.Fatalf("applyTurnstileAdminSettings() = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestValidateAdminSettingsPayload(t *testing.T) {
	validTemplates := map[string]interface{}{}
	validMappings := map[string]interface{}{}
	for level := 0; level <= 4; level++ {
		validTemplates[string(rune('0'+level))] = map[string]interface{}{
			"storage_mb": 100, "mailboxes": 10, "send_per_day": 20,
		}
		validMappings["tl"+string(rune('0'+level))] = level
	}
	validExternalPolicy := map[string]interface{}{
		"default_local_level": 0,
		"min_external_level":  "tl2",
		"sync_on_login":       true,
		"mappings":            validMappings,
	}
	tests := []struct {
		name    string
		payload map[string]interface{}
		wantErr bool
	}{
		{"valid section", map[string]interface{}{"default_quota_mailboxes": float64(25)}, false},
		{"unknown setting", map[string]interface{}{"default_quota_mailboxes": 25, "typo_setting": true}, true},
		{"removed verified email quota", map[string]interface{}{"default_quota_verified_emails": 10}, true},
		{"fractional integer", map[string]interface{}{"default_quota_mailboxes": 2.5}, true},
		{"out of range", map[string]interface{}{"org_create_min_level": 5}, true},
		{"cleanup minimum", map[string]interface{}{"cleanup_days": 1}, false},
		{"cleanup zero rejected", map[string]interface{}{"cleanup_days": 0}, true},
		{"complete templates", map[string]interface{}{"quota_level_templates": validTemplates}, false},
		{"incomplete templates", map[string]interface{}{"quota_level_templates": map[string]interface{}{"0": validTemplates["0"]}}, true},
		{"valid external level policy", map[string]interface{}{"external_level_policy": validExternalPolicy}, false},
		{"invalid minimum external level", map[string]interface{}{"external_level_policy": map[string]interface{}{
			"default_local_level": 0, "min_external_level": "gold", "sync_on_login": true, "mappings": validMappings,
		}}, true},
		{"non boolean external sync", map[string]interface{}{"external_level_policy": map[string]interface{}{
			"default_local_level": 0, "min_external_level": "tl2", "sync_on_login": "true", "mappings": validMappings,
		}}, true},
		{"unknown attachment driver", map[string]interface{}{"attachment_storage_driver": "ftp"}, true},
		{"valid image host endpoint", map[string]interface{}{"default_image_host_api_url": "https://image.example/upload"}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validateAdminSettingsPayload(tc.payload)
			if (err != nil) != tc.wantErr {
				t.Fatalf("validateAdminSettingsPayload() error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestApplySystemSMTPAdminSettingsPreservesStoredPassword(t *testing.T) {
	stored := mailer.SMTPConfig{
		Enabled:  true,
		Host:     "smtp.old.example",
		Port:     465,
		Security: "ssl",
		Username: "old-user",
		Password: "stored-secret",
	}
	got, from := applySystemSMTPAdminSettings(stored, "old@example.com", map[string]interface{}{
		"system_smtp_host":     " smtp.new.example ",
		"system_smtp_password": "   ",
		"system_mail_from":     " sender@example.com ",
	})
	if got.Host != "smtp.new.example" {
		t.Fatalf("host = %q, want smtp.new.example", got.Host)
	}
	if got.Password != "stored-secret" {
		t.Fatalf("blank password replaced stored password: %q", got.Password)
	}
	if stored.Password != "stored-secret" || stored.Host != "smtp.old.example" {
		t.Fatalf("candidate construction mutated persisted config: %+v", stored)
	}
	if from != "sender@example.com" {
		t.Fatalf("from = %q, want sender@example.com", from)
	}
}

func TestValidateSystemSMTPTestSettings(t *testing.T) {
	valid := map[string]interface{}{
		"system_smtp_enabled":  true,
		"system_smtp_host":     "smtp.example.com",
		"system_smtp_port":     465,
		"system_smtp_security": "ssl",
		"system_smtp_username": "user",
		"system_smtp_password": "secret",
		"system_mail_from":     "sender@example.com",
	}
	if err := validateSystemSMTPTestSettings(valid); err != nil {
		t.Fatalf("valid SMTP test settings rejected: %v", err)
	}
	if err := validateSystemSMTPTestSettings(map[string]interface{}{"email_verification_enabled": true}); err == nil {
		t.Fatal("SMTP test accepted an unrelated setting")
	}
}

func TestApplySystemMailBrandAdminSettings(t *testing.T) {
	stored := mailer.Brand{Name: "Old Name", From: "old@example.com", SiteURL: "https://old.example.com"}
	got := applySystemMailBrandAdminSettings(stored, map[string]interface{}{
		"system_mail_from_name": " New Name ",
		"system_mail_from":      " sender@example.com ",
		"brand_site_url":        " https://new.example.com ",
	})
	if got.Name != "New Name" || got.From != "sender@example.com" || got.SiteURL != "https://new.example.com" {
		t.Fatalf("candidate brand = %+v", got)
	}
	if stored.Name != "Old Name" || stored.From != "old@example.com" {
		t.Fatalf("candidate construction mutated persisted brand: %+v", stored)
	}
}

func TestValidateSystemMailCandidate(t *testing.T) {
	valid := mailer.SMTPConfig{
		Enabled:  true,
		Host:     "smtp.example.com",
		Port:     465,
		Security: "ssl",
		Username: "smtp-user",
		Password: "smtp-password",
	}
	tests := []struct {
		name                string
		verificationEnabled bool
		cfg                 mailer.SMTPConfig
		from                string
		wantErr             bool
	}{
		{name: "verification disabled and smtp disabled", cfg: mailer.SMTPConfig{}, from: "", wantErr: false},
		{name: "verification requires enabled smtp", verificationEnabled: true, cfg: mailer.SMTPConfig{}, from: "sender@example.com", wantErr: true},
		{name: "complete candidate", verificationEnabled: true, cfg: valid, from: "sender@example.com", wantErr: false},
		{name: "missing stored or new password", verificationEnabled: true, cfg: func() mailer.SMTPConfig { c := valid; c.Password = ""; return c }(), from: "sender@example.com", wantErr: true},
		{name: "invalid sender address", verificationEnabled: true, cfg: valid, from: "Sender <sender@example.com>", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validateSystemMailCandidate(tc.verificationEnabled, tc.cfg, tc.from)
			if (err != nil) != tc.wantErr {
				t.Fatalf("validateSystemMailCandidate() error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestValidateAntispamCandidate(t *testing.T) {
	tests := []struct {
		name    string
		enabled bool
		url     string
		wantErr bool
	}{
		{name: "disabled permits an empty endpoint", enabled: false, url: "", wantErr: false},
		{name: "enabled accepts http", enabled: true, url: "http://rspamd:11333", wantErr: false},
		{name: "enabled rejects an empty endpoint", enabled: true, url: "", wantErr: true},
		{name: "enabled rejects a non-http endpoint", enabled: true, url: "file:///etc/passwd", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateAntispamCandidate(tc.enabled, tc.url); (err != nil) != tc.wantErr {
				t.Fatalf("validateAntispamCandidate() error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestValidBlacklistPattern(t *testing.T) {
	tests := []struct {
		kind, pattern string
		want          bool
	}{
		{"ip", "192.0.2.1", true},
		{"ip", "192.0.2.0/24", true},
		{"ip", "999.1.1.1", false},
		{"domain", "*.example.com", true},
		{"domain", "bad domain", false},
		{"email", "*@example.com", true},
		{"email", "sender@example.com", true},
		{"email", "broken", false},
	}
	for _, tc := range tests {
		if got := validBlacklistPattern(tc.kind, tc.pattern); got != tc.want {
			t.Errorf("validBlacklistPattern(%q, %q) = %v, want %v", tc.kind, tc.pattern, got, tc.want)
		}
	}
}
