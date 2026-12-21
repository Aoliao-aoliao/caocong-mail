package smtp

import (
	"bytes"
	"strings"
	"testing"
)

func TestNormalizeInboundForwardAddress(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{name: "canonicalizes case", raw: " Forward.To@Example.COM ", want: "forward.to@example.com"},
		{name: "rejects display name", raw: "Forward <forward.to@example.com>", wantErr: true},
		{name: "rejects header injection", raw: "forward.to@example.com\r\nBcc: victim@example.net", wantErr: true},
		{name: "rejects missing domain", raw: "forward-to", wantErr: true},
		{name: "rejects empty", raw: "  ", wantErr: true},
		{name: "rejects oversized", raw: strings.Repeat("a", 310) + "@example.com", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := normalizeInboundForwardAddress(test.raw)
			if (err != nil) != test.wantErr {
				t.Fatalf("normalizeInboundForwardAddress(%q) error = %v, wantErr %v", test.raw, err, test.wantErr)
			}
			if got != test.want {
				t.Fatalf("normalizeInboundForwardAddress(%q) = %q, want %q", test.raw, got, test.want)
			}
		})
	}
}

func TestBuildRuleForwardMessageCarriesLoopGuardsAndOriginal(t *testing.T) {
	original := []byte("From: sender@example.net\r\nTo: inbox@example.com\r\nSubject: original\r\n\r\noriginal body\r\n")
	raw, err := buildRuleForwardMessage(
		"inbox@example.com",
		[]string{"destination@example.net"},
		"original",
		original,
	)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte("Auto-Submitted: auto-forwarded\r\n")) {
		t.Fatal("forward is missing Auto-Submitted loop guard")
	}
	if !bytes.Contains(raw, []byte("X-CaoCong-Rule-Forwarded: 1\r\n")) {
		t.Fatal("forward is missing CaoCong loop guard")
	}
	if !bytes.Contains(raw, original) {
		t.Fatal("forward does not contain the original RFC 5322 message")
	}
	parsed, err := ParseMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if !shouldSkipRuleForward(parsed) {
		t.Fatal("a generated forward would be forwarded again")
	}
}

func TestInboundForwardLogMessagePreservesSource(t *testing.T) {
	tests := []struct {
		source inboundForwardSource
		want   string
	}{
		{source: inboundForwardMailbox, want: "forwarded by mailbox setting"},
		{source: inboundForwardRule, want: "forwarded by inbound rule"},
		{source: inboundForwardMailbox | inboundForwardRule, want: "forwarded by mailbox setting and inbound rule"},
	}
	for _, test := range tests {
		if got := inboundForwardLogMessage(test.source, "sent"); got != test.want {
			t.Fatalf("inboundForwardLogMessage(%d) = %q, want %q", test.source, got, test.want)
		}
	}
}
