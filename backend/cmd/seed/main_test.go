package main

import "testing"

func TestValidateAdminPassword(t *testing.T) {
	tests := []struct {
		name     string
		password string
		valid    bool
	}{
		{name: "empty", valid: false},
		{name: "too short", password: "Ab1!short", valid: false},
		{name: "only two classes", password: "lowercaseonly123", valid: false},
		{name: "contains username", password: "SafeAdminPass9!", valid: false},
		{name: "common placeholder", password: "ChangeMe-Strong73", valid: false},
		{name: "surrounding whitespace", password: " GoodPassword9! ", valid: false},
		{name: "bcrypt byte limit", password: "安全密码安全密码安全密码安全密码安全密码安全密码安全密码安全密码A1!", valid: false},
		{name: "strong", password: "Violet-River-73", valid: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateAdminPassword(tt.password)
			if (err == nil) != tt.valid {
				t.Fatalf("validateAdminPassword(%q) error = %v, valid = %v", tt.password, err, tt.valid)
			}
		})
	}
}
