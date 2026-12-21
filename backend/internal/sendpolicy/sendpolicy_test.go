package sendpolicy

import (
	"testing"
	"time"
)

func TestCanSendWithDomainPolicy(t *testing.T) {
	now := time.Date(2026, 5, 2, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name             string
		disabled         bool
		allowedUntil     *time.Time
		requiresApproval bool
		want             bool
	}{
		{name: "domain not disabled", disabled: false, requiresApproval: true, want: true},
		{name: "disabled with no permission", disabled: true, requiresApproval: true, want: false},
		{name: "disabled with active permission", disabled: true, allowedUntil: ptrTime(now.Add(time.Hour)), requiresApproval: true, want: true},
		{name: "disabled with expired permission", disabled: true, allowedUntil: ptrTime(now.Add(-time.Minute)), requiresApproval: true, want: false},
		{name: "disabled but approval not required", disabled: true, requiresApproval: false, want: true},
		{name: "disabled, expired permission, approval not required", disabled: true, allowedUntil: ptrTime(now.Add(-time.Minute)), requiresApproval: false, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CanSendWithDomainPolicy(tt.disabled, tt.allowedUntil, tt.requiresApproval, now)
			if got != tt.want {
				t.Fatalf("canSendWithDomainPolicy()=%v, want %v", got, tt.want)
			}
		})
	}
}

func TestDomainExemptFromEnergy(t *testing.T) {
	org := "11111111-1111-1111-1111-111111111111"
	tests := []struct {
		name       string
		orgID      *string
		energyFree bool
		want       bool
	}{
		{name: "shared domain, charging on", orgID: nil, energyFree: false, want: false},
		{name: "shared domain marked energy free", orgID: nil, energyFree: true, want: true},
		{name: "org domain", orgID: &org, energyFree: false, want: true},
		{name: "org domain marked energy free", orgID: &org, energyFree: true, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := domainExemptFromEnergy(tt.orgID, tt.energyFree); got != tt.want {
				t.Fatalf("domainExemptFromEnergy()=%v, want %v", got, tt.want)
			}
		})
	}
}

func TestOrganizationQuotaBoundary(t *testing.T) {
	tests := []struct {
		name      string
		used      int64
		requested int
		limit     int
		want      bool
	}{
		{name: "exact boundary allowed", used: 3, requested: 2, limit: 5},
		{name: "one past boundary rejected", used: 3, requested: 3, limit: 5, want: true},
		{name: "already over limit rejected", used: 6, requested: 1, limit: 5, want: true},
		{name: "zero means unlimited", used: 1_000_000, requested: 1_000_000, limit: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := organizationQuotaExceeded(tt.used, tt.requested, tt.limit); got != tt.want {
				t.Fatalf("organizationQuotaExceeded(%d, %d, %d)=%v, want %v", tt.used, tt.requested, tt.limit, got, tt.want)
			}
		})
	}
}

func ptrTime(v time.Time) *time.Time {
	return &v
}
