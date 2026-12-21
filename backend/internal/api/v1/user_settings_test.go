package v1

import "testing"

func TestValidateUserSettingsPayload(t *testing.T) {
	t.Run("valid timezone", func(t *testing.T) {
		candidate, err := validateUserSettingsPayload(map[string]interface{}{"timezone": "Asia/Shanghai"})
		if err != nil {
			t.Fatal(err)
		}
		if candidate.timezone == nil || *candidate.timezone != "Asia/Shanghai" {
			t.Fatalf("timezone = %#v", candidate.timezone)
		}
	})

	t.Run("unknown field", func(t *testing.T) {
		if _, err := validateUserSettingsPayload(map[string]interface{}{"is_admin": true}); err == nil {
			t.Fatal("unknown field was accepted")
		}
	})

	t.Run("strict types", func(t *testing.T) {
		if _, err := validateUserSettingsPayload(map[string]interface{}{"timezone": 8}); err == nil {
			t.Fatal("numeric timezone was accepted")
		}
		if _, err := validateUserSettingsPayload(map[string]interface{}{"imageHostApiKey": true}); err == nil {
			t.Fatal("boolean API key was accepted")
		}
		if _, err := validateUserSettingsPayload(map[string]interface{}{"imageHostApiKeyClear": "true"}); err == nil {
			t.Fatal("string clear flag was accepted")
		}
	})

	t.Run("invalid timezone", func(t *testing.T) {
		if _, err := validateUserSettingsPayload(map[string]interface{}{"timezone": "Mars/Olympus"}); err == nil {
			t.Fatal("invalid timezone was accepted")
		}
	})

	t.Run("blank key preserves stored value", func(t *testing.T) {
		candidate, err := validateUserSettingsPayload(map[string]interface{}{"imageHostApiKey": "  "})
		if err != nil {
			t.Fatal(err)
		}
		if candidate.imageHostAPIKey != nil || candidate.clearImageHostAPIKey {
			t.Fatal("blank key did not preserve the stored value")
		}
	})

	t.Run("set and clear conflict", func(t *testing.T) {
		if _, err := validateUserSettingsPayload(map[string]interface{}{
			"imageHostApiKey": "new-key", "imageHostApiKeyClear": true,
		}); err == nil {
			t.Fatal("setting and clearing the key was accepted")
		}
	})

	t.Run("auto reply rejects unknown and mistyped fields", func(t *testing.T) {
		if _, err := validateUserSettingsPayload(map[string]interface{}{
			"autoReply": map[string]interface{}{"is_enabled": "true"},
		}); err == nil {
			t.Fatal("string auto-reply boolean was accepted")
		}
		if _, err := validateUserSettingsPayload(map[string]interface{}{
			"autoReply": map[string]interface{}{"is_enabled": true, "admin": true},
		}); err == nil {
			t.Fatal("unknown auto-reply field was accepted")
		}
	})
}
