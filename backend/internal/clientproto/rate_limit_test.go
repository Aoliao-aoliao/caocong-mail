package clientproto

import (
	"testing"
	"time"
)

func TestAllowProtocolCommandEnforcesAndResetsPerUserWindow(t *testing.T) {
	originalNow := protocolRateNow
	defer func() { protocolRateNow = originalNow }()
	protocolRateState.Lock()
	protocolRateState.entries = map[string]protocolRateEntry{}
	protocolRateState.Unlock()

	now := time.Unix(1_700_000_000, 0)
	protocolRateNow = func() time.Time { return now }
	if !AllowProtocolCommand("imap", "user-a", 2) || !AllowProtocolCommand("imap", "user-a", 2) {
		t.Fatal("first two commands should be allowed")
	}
	if AllowProtocolCommand("imap", "user-a", 2) {
		t.Fatal("third command in the same window should be rejected")
	}
	if !AllowProtocolCommand("pop3", "user-a", 2) || !AllowProtocolCommand("imap", "user-b", 2) {
		t.Fatal("protocol and user keys should be isolated")
	}
	now = now.Add(time.Minute)
	if !AllowProtocolCommand("imap", "user-a", 2) {
		t.Fatal("a new minute should reset the window")
	}
}
