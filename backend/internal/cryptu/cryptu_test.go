package cryptu

import (
	"errors"
	"testing"
)

func TestValidateKey(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		wantErr bool
		noKey   bool
	}{
		{name: "missing", wantErr: true, noKey: true},
		{name: "not hex", value: "zzzz", wantErr: true},
		{name: "too short", value: "001122", wantErr: true},
		{name: "valid lowercase", value: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"},
		{name: "valid uppercase", value: "ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("SENDCHANNEL_KEK_HEX", tt.value)
			err := ValidateKey()
			if (err != nil) != tt.wantErr {
				t.Fatalf("ValidateKey() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.noKey && !errors.Is(err, ErrNoKey) {
				t.Fatalf("ValidateKey() error = %v, want ErrNoKey", err)
			}
		})
	}
}
