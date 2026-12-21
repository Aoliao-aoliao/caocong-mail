package middleware

import (
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestRejectImpersonation(t *testing.T) {
	for _, tc := range []struct {
		name         string
		impersonator string
		wantStatus   int
	}{
		{name: "normal session passes", wantStatus: fiber.StatusNoContent},
		{name: "impersonated session is rejected", impersonator: "admin-id", wantStatus: fiber.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := fiber.New()
			app.Post("/credential", func(c *fiber.Ctx) error {
				c.Locals("impersonated_by", tc.impersonator)
				return c.Next()
			}, RejectImpersonation(), func(c *fiber.Ctx) error {
				return c.SendStatus(fiber.StatusNoContent)
			})

			resp, err := app.Test(httptest.NewRequest(fiber.MethodPost, "/credential", nil))
			if err != nil {
				t.Fatalf("app.Test() error = %v", err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tc.wantStatus)
			}
		})
	}
}
