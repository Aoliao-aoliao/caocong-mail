package v1

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestTelegramWebhookSecretIsHeaderOnly(t *testing.T) {
	t.Setenv("TELEGRAM_WEBHOOK_SECRET", "test-webhook-secret")
	app := fiber.New()
	h := &UserHandler{}
	app.Post("/api/v1/telegram/webhook", h.TelegramWebhook)

	oldPath := httptest.NewRequest(http.MethodPost, "/api/v1/telegram/webhook/test-webhook-secret", strings.NewReader(`{}`))
	oldPath.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(oldPath)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("secret-bearing legacy route must not exist, got %d", resp.StatusCode)
	}

	withoutHeader := httptest.NewRequest(http.MethodPost, "/api/v1/telegram/webhook", strings.NewReader(`{}`))
	withoutHeader.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(withoutHeader)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("missing secret header: got %d, want 403", resp.StatusCode)
	}

	withHeader := httptest.NewRequest(http.MethodPost, "/api/v1/telegram/webhook", strings.NewReader(`{}`))
	withHeader.Header.Set("Content-Type", "application/json")
	withHeader.Header.Set("X-Telegram-Bot-Api-Secret-Token", os.Getenv("TELEGRAM_WEBHOOK_SECRET"))
	resp, err = app.Test(withHeader)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("valid header secret: got %d, want 200", resp.StatusCode)
	}
}

func TestTelegramRequestConstructionDoesNotLeakToken(t *testing.T) {
	token := "12345:secret-token\ninvalid"
	h := &UserHandler{}
	_, err := h.getTelegramBotUsername(token)
	if err == nil {
		t.Fatal("expected malformed token to fail request construction")
	}
	if strings.Contains(err.Error(), token) || strings.Contains(err.Error(), "secret-token") {
		t.Fatalf("Telegram token leaked in error: %q", err)
	}
}
