package mailpolicy

import (
	"testing"
	"time"
)

func TestMatchesSenderDomain(t *testing.T) {
	now := time.Now()
	if !MatchesSender(BlacklistRule{Type: "domain", Pattern: "spam.test"}, "bad@spam.test", now) {
		t.Fatal("expected exact sender domain match")
	}
	if !MatchesSender(BlacklistRule{Type: "domain", Pattern: "spam.test"}, "bad@mail.spam.test", now) {
		t.Fatal("expected subdomain sender domain match")
	}
	if MatchesSender(BlacklistRule{Type: "domain", Pattern: "spam.test"}, "bad@good.test", now) {
		t.Fatal("did not expect unrelated domain match")
	}
}

func TestMatchesSenderEmailWildcard(t *testing.T) {
	now := time.Now()
	if !MatchesSender(BlacklistRule{Type: "email", Pattern: "*@spam.test"}, "bad@spam.test", now) {
		t.Fatal("expected wildcard email match")
	}
}

func TestExpiredRuleDoesNotMatch(t *testing.T) {
	expired := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	if MatchesSender(BlacklistRule{Type: "domain", Pattern: "spam.test", ExpiresAt: &expired}, "bad@spam.test", time.Now()) {
		t.Fatal("expired domain rule should not match")
	}
}

func TestMatchesIPCIDR(t *testing.T) {
	if !MatchesIP(BlacklistRule{Type: "ip", Pattern: "192.0.2.0/24"}, "192.0.2.55", time.Now()) {
		t.Fatal("expected CIDR IP match")
	}
}
