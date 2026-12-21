package v1

import (
	"testing"
	"time"
)

func TestMailboxSendAvailability(t *testing.T) {
	now := time.Date(2026, 9, 6, 12, 0, 0, 0, time.UTC)
	activeApproval := now.Add(time.Hour)
	expiredApproval := now.Add(-time.Minute)

	tests := []struct {
		name               string
		sendDisabled       bool
		sendAllowedUntil   *time.Time
		requiresApproval   bool
		sharedReadOnly     bool
		wantAllowed        bool
		wantDisabledReason string
	}{
		{name: "enabled domain", requiresApproval: true, wantAllowed: true},
		{name: "disabled domain requires approval", sendDisabled: true, requiresApproval: true, wantDisabledReason: "当前发件邮箱所在域名已禁止发信"},
		{name: "active approval", sendDisabled: true, sendAllowedUntil: &activeApproval, requiresApproval: true, wantAllowed: true},
		{name: "expired approval", sendDisabled: true, sendAllowedUntil: &expiredApproval, requiresApproval: true, wantDisabledReason: "当前发件邮箱所在域名已禁止发信"},
		{name: "approval globally disabled", sendDisabled: true, requiresApproval: false, wantAllowed: true},
		{name: "read only share takes precedence", sendDisabled: true, requiresApproval: false, sharedReadOnly: true, wantDisabledReason: "共享邮箱为只读权限"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			allowed, reason := mailboxSendAvailability(tt.sendDisabled, tt.sendAllowedUntil, tt.requiresApproval, tt.sharedReadOnly, now)
			if allowed != tt.wantAllowed || reason != tt.wantDisabledReason {
				t.Fatalf("mailboxSendAvailability()=(%v, %q), want (%v, %q)", allowed, reason, tt.wantAllowed, tt.wantDisabledReason)
			}
		})
	}
}
