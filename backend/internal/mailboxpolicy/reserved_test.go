package mailboxpolicy

import "testing"

func TestIsReservedLocalPart(t *testing.T) {
	cases := []string{
		"admin",
		"Admin",
		" postmaster ",
		".security.",
		"_dmarc-reports_",
		"no-reply",
	}
	for _, value := range cases {
		if !IsReservedLocalPart(value) {
			t.Fatalf("expected %q to be reserved", value)
		}
	}
}

func TestIsReservedLocalPartAllowsNormalNames(t *testing.T) {
	cases := []string{"alice", "caocong", "student01", "admin-user"}
	for _, value := range cases {
		if IsReservedLocalPart(value) {
			t.Fatalf("expected %q to be allowed", value)
		}
	}
}
