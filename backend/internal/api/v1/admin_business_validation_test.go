package v1

import (
	"strings"
	"testing"
)

func TestPlanInputRejectsInvalidAdminValues(t *testing.T) {
	tests := []planInput{
		{Name: "bad scope", Scope: "enterprise"},
		{Name: "negative price", Scope: "personal", PricePoints: -1},
		{Name: "negative quota", Scope: "business", MaxMailboxes: -1},
	}
	for _, input := range tests {
		input := input
		if err := input.validateRaw(); err == nil {
			t.Fatalf("validateRaw(%+v) unexpectedly succeeded", input)
		}
	}
}

func TestMailboxLocalPartValidation(t *testing.T) {
	for _, value := range []string{"user", "first.last", "notify+orders"} {
		if !validMailboxLocalPart(value) {
			t.Fatalf("%q should be valid", value)
		}
	}
	for _, value := range []string{"", ".user", "user.", "two..dots", "has space", "用户", strings.Repeat("a", 65)} {
		if validMailboxLocalPart(value) {
			t.Fatalf("%q should be invalid", value)
		}
	}
}

func TestAnnouncementInputRejectsInvalidOrganizationID(t *testing.T) {
	_, err := (announcementRequest{Title: "notice", Audience: "orgs", OrgIDs: []string{"not-a-uuid"}}).normalize()
	if err == nil {
		t.Fatal("invalid organization id unexpectedly accepted")
	}
}
