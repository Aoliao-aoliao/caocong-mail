package v1

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gofiber/fiber/v2"
	"github.com/nodemail/backend/internal/auth"
	"github.com/pquerna/otp/totp"
	"github.com/redis/go-redis/v9"
)

func TestOAuthRequiresLocalSecondFactor(t *testing.T) {
	for _, scenario := range []string{"success and replay", "wrong code", "missing cookie", "tampered cookie", "expired", "revoked", "disabled", "2fa disabled", "redis unavailable", "concurrent consumption", "attempt budget", "without 2fa"} {
		t.Run(scenario, func(t *testing.T) {
			db := newMailboxCreateTestDB(t)
			userID := createMailboxTestUser(t, db, 1)
			const secret = "JBSWY3DPEHPK3PXP"
			if _, err := db.Exec(t.Context(), `UPDATE users SET totp_enabled=true, totp_secret=$2 WHERE id=$1`, userID, secret); err != nil {
				t.Fatal(err)
			}
			server := miniredis.RunT(t)
			rdb := redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1})
			t.Cleanup(func() { rdb.Close() })
			svc := auth.NewService(db, rdb)
			h := NewAuthHandler(svc, db, rdb)
			user, err := svc.GetUserByID(t.Context(), userID)
			if err != nil {
				t.Fatal(err)
			}
			if scenario == "without 2fa" {
				user.TOTPEnabled = false
			}
			app := fiber.New()
			app.Post("/test-oauth-result", func(c *fiber.Ctx) error {
				return h.finishOAuthLogin(c, &auth.OAuthLoginResult{User: user}, "nodeloc")
			})
			app.Post(oauthTOTPPath, h.VerifyOAuthTOTP)
			response, err := app.Test(httptest.NewRequest("POST", "/test-oauth-result", nil), -1)
			if err != nil {
				t.Fatal(err)
			}
			var result map[string]any
			if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
				t.Fatal(err)
			}
			response.Body.Close()
			if scenario == "without 2fa" {
				if result["user"] == nil || result["requires_totp"] != nil {
					t.Fatalf("unexpected response %v", result)
				}
				return
			}
			if result["requires_totp"] != true || result["user"] != nil {
				t.Fatalf("first factor exposed session: %v", result)
			}
			var cookie *http.Cookie
			for _, c := range response.Cookies() {
				if c.Name == "access_token" || c.Name == "refresh_token" {
					t.Fatal("session issued before TOTP")
				}
				if c.Name == oauthTOTPCookie {
					cookie = c
				}
			}
			if cookie == nil || !cookie.HttpOnly || cookie.Path != oauthTOTPPath {
				t.Fatal("missing protected challenge cookie")
			}
			code, err := totp.GenerateCode(secret, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			verify := func(value string) (int, bool) {
				body, _ := json.Marshal(map[string]string{"code": value})
				req := httptest.NewRequest("POST", oauthTOTPPath, bytes.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				req.AddCookie(cookie)
				res, err := app.Test(req, -1)
				if err != nil {
					t.Error(err)
					return 0, false
				}
				defer res.Body.Close()
				session := false
				for _, c := range res.Cookies() {
					if c.Name == "access_token" && c.Value != "" {
						session = true
					}
				}
				return res.StatusCode, session
			}
			rejected := false
			switch scenario {
			case "wrong code", "attempt budget":
				wrong := "000000"
				if code == wrong {
					wrong = "999999"
				}
				// Ensure the chosen invalid code does not match an adjacent accepted step.
				for n := 0; auth.ValidateTOTP(wrong, secret); n++ {
					wrong = fmt.Sprintf("%06d", n+1)
				}
				tries := 1
				if scenario == "attempt budget" {
					tries = 20
				}
				for i := 0; i < tries; i++ {
					status, session := verify(wrong)
					if status == 200 || session {
						t.Fatal("wrong code issued session")
					}
				}
				if scenario == "attempt budget" {
					rejected = true
				}
			case "missing cookie":
				cookie.Value = ""
				rejected = true
			case "tampered cookie":
				cookie.Value = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
				rejected = true
			case "expired":
				server.FastForward(oauthTOTPTTL + time.Second)
				rejected = true
			case "revoked":
				if err := svc.RevokeUserTokens(t.Context(), userID); err != nil {
					t.Fatal(err)
				}
				rejected = true
			case "disabled":
				if _, err := db.Exec(t.Context(), `UPDATE users SET is_active=false WHERE id=$1`, userID); err != nil {
					t.Fatal(err)
				}
				rejected = true
			case "2fa disabled":
				if _, err := db.Exec(t.Context(), `UPDATE users SET totp_enabled=false WHERE id=$1`, userID); err != nil {
					t.Fatal(err)
				}
				rejected = true
			case "redis unavailable":
				server.Close()
				rejected = true
			case "concurrent consumption":
				var wg sync.WaitGroup
				statuses := make(chan int, 2)
				for i := 0; i < 2; i++ {
					wg.Add(1)
					go func() { defer wg.Done(); status, _ := verify(code); statuses <- status }()
				}
				wg.Wait()
				close(statuses)
				successes := 0
				for status := range statuses {
					if status == 200 {
						successes++
					}
				}
				if successes != 1 {
					t.Fatalf("%d concurrent successes, want 1", successes)
				}
				return
			}
			status, session := verify(code)
			if rejected {
				if status == 200 || session {
					t.Fatalf("invalid challenge issued session: %d", status)
				}
				return
			}
			if status != 200 || !session {
				t.Fatalf("valid second factor rejected: %d", status)
			}
			status, session = verify(code)
			if status == 200 || session {
				t.Fatal("challenge replay issued session")
			}
		})
	}
}
