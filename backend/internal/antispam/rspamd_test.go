package antispam

import "testing"

func TestMatchesList(t *testing.T) {
	tests := []struct {
		name     string
		list     string
		from     string
		ip       string
		expected bool
	}{
		{name: "exact email", list: "admin@example.com", from: "admin@example.com", ip: "203.0.113.1", expected: true},
		{name: "domain", list: "example.com", from: "user@example.com", ip: "203.0.113.1", expected: true},
		{name: "at domain", list: "@example.com", from: "user@example.com", ip: "203.0.113.1", expected: true},
		{name: "wildcard subdomain", list: "*.example.com", from: "user@mail.example.com", ip: "203.0.113.1", expected: true},
		{name: "wildcard deep subdomain", list: "*.example.com", from: "user@mx.mail.example.com", ip: "203.0.113.1", expected: true},
		{name: "wildcard does not match apex", list: "*.example.com", from: "user@example.com", ip: "203.0.113.1", expected: false},
		{name: "wildcard requires label boundary", list: "*.example.com", from: "user@evil-example.com", ip: "203.0.113.1", expected: false},
		{name: "cidr", list: "203.0.113.0/24", from: "user@test.invalid", ip: "203.0.113.9", expected: true},
		{name: "ip", list: "203.0.113.9", from: "user@test.invalid", ip: "203.0.113.9", expected: true},
		{name: "miss", list: "example.com", from: "user@test.invalid", ip: "203.0.113.9", expected: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := matchesList(tt.list, tt.from, tt.ip); got != tt.expected {
				t.Fatalf("matchesList() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestRspamdEndpoint(t *testing.T) {
	got, err := rspamdEndpoint("http://rspamd:11333")
	if err != nil {
		t.Fatalf("rspamdEndpoint returned error: %v", err)
	}
	if got != "http://rspamd:11333/checkv2" {
		t.Fatalf("rspamdEndpoint = %q", got)
	}

	if _, err := rspamdEndpoint("file:///etc/passwd"); err == nil {
		t.Fatal("rspamdEndpoint accepted non-http URL")
	}
}

func TestValidateRspamdURL(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		wantErr bool
	}{
		{name: "http host", value: "http://rspamd:11333", wantErr: false},
		{name: "https custom path", value: "https://spam.example.test/v2/check", wantErr: false},
		{name: "empty", value: "", wantErr: true},
		{name: "missing scheme", value: "rspamd:11333", wantErr: true},
		{name: "unsupported scheme", value: "file:///etc/passwd", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateRspamdURL(tc.value); (err != nil) != tc.wantErr {
				t.Fatalf("ValidateRspamdURL(%q) error = %v, wantErr %v", tc.value, err, tc.wantErr)
			}
		})
	}
}
