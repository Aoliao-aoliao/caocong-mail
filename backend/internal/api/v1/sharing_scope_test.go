package v1

import "testing"

func TestScopeContainsNormalizesSystemFolderAliases(t *testing.T) {
	tests := []struct{ allowed, requested string }{
		{"archived", "ARCHIVE"},
		{"spam", "JUNK"},
		{"flagged", "STARRED"},
		{"inbox", "INBOX"},
	}
	for _, tc := range tests {
		if !scopeContains([]string{tc.allowed}, tc.requested) {
			t.Errorf("expected %q to allow %q", tc.allowed, tc.requested)
		}
	}
}
