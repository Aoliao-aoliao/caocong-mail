package middleware

import (
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestAPIKeyEndpointPermissions(t *testing.T) {
	for _, tc := range []struct {
		method, path, scope string
		allowed             bool
	}{
		{"GET", "/api/v1/mails", "mail:read", true},
		{"GET", "/api/v1/mails/", "mail:read", true},
		{"GET", "/api/v1/mails", "mail:send", false},
		{"POST", "/api/v1/mails/mail-id/labels/label-id", "tag:write", true},
		{"DELETE", "/api/v1/mails/mail-id/labels/label-id", "tag:write", true},
		{"POST", "/api/v1/mails/mail-id/labels/label-id", "mail:manage", false},
		{"DELETE", "/api/v1/mails/mail-id/labels/label-id", "mail:manage", false},
		{"PATCH", "/api/v1/mails/mail-id", "tag:write", false},
		{"PATCH", "/api/v1/mails/mail-id", "mail:manage", true},
		{"GET", "/api/v1/mails/mail-id/attachments/att-id/download", "attachment:read", true},
		{"GET", "/api/v1/mails/mail-id/attachments/att-id/download", "mail:read", false},
		{"GET", "/api/v1/admin/users", "mail:manage", false},
		{"POST", "/api/v1/auth/password/refresh", "mailbox:write", false},
	} {
		t.Run(tc.method+tc.path+tc.scope, func(t *testing.T) {
			app := fiber.New()
			app.Use(func(c *fiber.Ctx) error {
				c.Locals("auth_type", "api_key")
				c.Locals("api_key_scopes", []string{tc.scope})
				return c.Next()
			}, APIKeyScopeGuard())
			app.Add(tc.method, tc.path, func(c *fiber.Ctx) error { return c.SendStatus(204) })
			res, err := app.Test(httptest.NewRequest(tc.method, tc.path, nil))
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			want := 403
			if tc.allowed {
				want = 204
			}
			if res.StatusCode != want {
				t.Fatalf("status %d, want %d", res.StatusCode, want)
			}
		})
	}
}
