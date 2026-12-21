package mailpolicy

import (
	"encoding/json"
	"net"
	"strings"
	"time"
)

type BlacklistRule struct {
	ID        string  `json:"id"`
	Type      string  `json:"type"`
	Pattern   string  `json:"pattern"`
	ExpiresAt *string `json:"expires_at"`
}

func ParseBlacklist(data string) []BlacklistRule {
	var rules []BlacklistRule
	_ = json.Unmarshal([]byte(data), &rules)
	return rules
}

func RuleExpired(rule BlacklistRule, now time.Time) bool {
	if rule.ExpiresAt == nil || strings.TrimSpace(*rule.ExpiresAt) == "" {
		return false
	}
	expiresAt, err := time.Parse(time.RFC3339, strings.TrimSpace(*rule.ExpiresAt))
	if err != nil {
		return false
	}
	return now.After(expiresAt)
}

func MatchesIP(rule BlacklistRule, remoteIP string, now time.Time) bool {
	if RuleExpired(rule, now) || strings.ToLower(rule.Type) != "ip" {
		return false
	}
	pattern := strings.TrimSpace(rule.Pattern)
	if pattern == "" {
		return false
	}
	if _, network, err := net.ParseCIDR(pattern); err == nil {
		return network.Contains(net.ParseIP(remoteIP))
	}
	return strings.HasPrefix(remoteIP, pattern)
}

func MatchesSender(rule BlacklistRule, sender string, now time.Time) bool {
	if RuleExpired(rule, now) {
		return false
	}
	sender = strings.ToLower(strings.TrimSpace(sender))
	pattern := strings.ToLower(strings.TrimSpace(rule.Pattern))
	if sender == "" || pattern == "" {
		return false
	}
	switch strings.ToLower(rule.Type) {
	case "email":
		return pattern == sender ||
			(strings.HasPrefix(pattern, "*@") && strings.HasSuffix(sender, pattern[1:]))
	case "domain":
		domain := senderDomain(sender)
		if domain == "" {
			return false
		}
		pattern = strings.TrimPrefix(pattern, "@")
		pattern = strings.TrimPrefix(pattern, "*.")
		return domain == pattern || strings.HasSuffix(domain, "."+pattern)
	default:
		return false
	}
}

func senderDomain(sender string) string {
	parts := strings.Split(sender, "@")
	if len(parts) != 2 {
		return ""
	}
	return strings.TrimSpace(parts[1])
}
