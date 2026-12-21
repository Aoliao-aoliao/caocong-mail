package v1

import "testing"

func TestNormalizeContact(t *testing.T) {
	name, address, err := normalizeContact("  Example User  ", "User@Example.COM")
	if err != nil {
		t.Fatal(err)
	}
	if name != "Example User" || address != "user@example.com" {
		t.Fatalf("normalizeContact() = %q, %q", name, address)
	}
	for _, invalid := range []string{"", "Name <user@example.com>", "missing-at.example.com", "a@example.com\r\nBcc:x@y.test"} {
		if _, _, err := normalizeContact("name", invalid); err == nil {
			t.Errorf("normalizeContact(%q) unexpectedly succeeded", invalid)
		}
	}
}

func TestNormalizeMailACLPattern(t *testing.T) {
	tests := map[string]string{
		" USER@Example.COM ": "user@example.com",
		"@Example.COM":       "@example.com",
		"*.Example.COM":      "*.example.com",
		"Example.COM":        "example.com",
	}
	for input, want := range tests {
		got, err := normalizeMailACLPattern(input)
		if err != nil {
			t.Errorf("normalizeMailACLPattern(%q): %v", input, err)
			continue
		}
		if got != want {
			t.Errorf("normalizeMailACLPattern(%q) = %q, want %q", input, got, want)
		}
	}
	for _, invalid := range []string{"", "bad domain", "@", "*."} {
		if _, err := normalizeMailACLPattern(invalid); err == nil {
			t.Errorf("normalizeMailACLPattern(%q) unexpectedly succeeded", invalid)
		}
	}
}
