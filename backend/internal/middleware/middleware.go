package middleware

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"
	"golang.org/x/crypto/bcrypt"

	"github.com/nodemail/backend/internal/auth"
)

// RequestLogger logs HTTP requests using zerolog
func RequestLogger() fiber.Handler {
	return func(c *fiber.Ctx) error {
		start := time.Now()
		err := c.Next()
		path := c.Path()
		if strings.HasPrefix(path, "/api/v1/telegram/webhook/") {
			path = "/api/v1/telegram/webhook/:secret"
		}
		status := c.Response().StatusCode()
		event := log.Info()
		if err != nil {
			status = fiber.StatusInternalServerError
			if e, ok := err.(*fiber.Error); ok {
				status = e.Code
			}
			event = log.Error().Err(err)
		}
		event = event.
			Str("method", c.Method()).
			Str("path", path).
			Int("status", status).
			Str("ip", c.IP()).
			Dur("latency", time.Since(start))
		// Every request made during an admin "log in as" session is traceable
		// back to the admin here, even though the JWT otherwise authenticates
		// purely as the target user and audit_logs rows get written under the
		// target's user_id.
		if impersonator, _ := c.Locals("impersonated_by").(string); impersonator != "" {
			event = event.Str("impersonated_by", impersonator)
		}
		event.Msg("request")
		return err
	}
}

// Auth accepts either a browser JWT cookie/header or a developer API key.
func Auth(authSvc *auth.Service, db *pgxpool.Pool) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if apiKey := apiKeyFromRequest(c); apiKey != "" {
			return authenticateAPIKey(c, db, apiKey)
		}

		// Try Authorization header first
		header := c.Get("Authorization")
		var tokenStr string
		if strings.HasPrefix(header, "Bearer ") {
			tokenStr = strings.TrimPrefix(header, "Bearer ")
		} else {
			// Try cookie
			tokenStr = c.Cookies("access_token")
		}

		if tokenStr == "" {
			return fiber.NewError(fiber.StatusUnauthorized, "missing token")
		}

		claims, err := authSvc.ValidateAccessToken(tokenStr)
		if err != nil {
			return fiber.NewError(fiber.StatusUnauthorized, "invalid token")
		}
		user, err := authSvc.GetUserByID(c.Context(), claims.UserID)
		if err != nil {
			return fiber.NewError(fiber.StatusUnauthorized, "user not found")
		}
		if err := authSvc.ValidateTokenForUser(claims, user); err != nil {
			return fiber.NewError(fiber.StatusUnauthorized, "invalid token")
		}
		if !user.IsActive {
			return fiber.NewError(fiber.StatusForbidden, "account disabled")
		}

		c.Locals("user_id", claims.UserID)
		c.Locals("username", user.Username)
		c.Locals("is_admin", user.IsAdmin)
		c.Locals("impersonated_by", claims.ImpersonatedBy)
		return c.Next()
	}
}

// RejectImpersonation prevents an administrator's short-lived support session
// from creating or changing credentials that would outlive that session.
func RejectImpersonation() fiber.Handler {
	return func(c *fiber.Ctx) error {
		if impersonator, _ := c.Locals("impersonated_by").(string); impersonator != "" {
			return fiber.NewError(fiber.StatusForbidden, "代入登录期间不能修改账号安全凭据")
		}
		return c.Next()
	}
}

func apiKeyFromRequest(c *fiber.Ctx) string {
	if key := strings.TrimSpace(c.Get("X-API-Key")); key != "" {
		return key
	}
	header := strings.TrimSpace(c.Get("Authorization"))
	if strings.HasPrefix(header, "Bearer nm_") {
		return strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	}
	return ""
}

func authenticateAPIKey(c *fiber.Ctx, db *pgxpool.Pool, apiKey string) error {
	if db == nil || apiKey == "" {
		return fiber.NewError(fiber.StatusUnauthorized, "invalid api key")
	}
	prefix := apiKey
	if len(prefix) > 8 {
		prefix = prefix[:8]
	}

	rows, err := db.Query(c.Context(), `
		SELECT ak.id::text, ak.key_hash, COALESCE(ak.scopes, '[]'), COALESCE(ak.is_active, true), u.id::text, u.username, u.is_active
		FROM api_keys ak
		JOIN users u ON u.id = ak.user_id
		WHERE ak.key_prefix=$1 AND (ak.expires_at IS NULL OR ak.expires_at > NOW())
	`, prefix)
	if err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, "invalid api key")
	}
	defer rows.Close()

	for rows.Next() {
		var keyID, keyHash, scopesRaw, userID, username string
		var keyActive, userActive bool
		if err := rows.Scan(&keyID, &keyHash, &scopesRaw, &keyActive, &userID, &username, &userActive); err != nil {
			continue
		}
		if bcrypt.CompareHashAndPassword([]byte(keyHash), []byte(apiKey)) != nil {
			continue
		}
		if !keyActive {
			return fiber.NewError(fiber.StatusForbidden, "api key disabled")
		}
		if !userActive {
			return fiber.NewError(fiber.StatusForbidden, "account disabled")
		}
		var scopes []string
		_ = json.Unmarshal([]byte(scopesRaw), &scopes)
		_, _ = db.Exec(c.Context(), `UPDATE api_keys SET last_used_at=NOW(), last_used_ip=$2, total_requests=COALESCE(total_requests, 0)+1 WHERE id=$1`, keyID, c.IP())
		c.Locals("user_id", userID)
		c.Locals("username", username)
		c.Locals("is_admin", false)
		c.Locals("auth_type", "api_key")
		c.Locals("api_key_scopes", scopes)
		return c.Next()
	}

	return fiber.NewError(fiber.StatusUnauthorized, "invalid api key")
}

func RequireScope(scope string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if c.Locals("auth_type") != "api_key" {
			return c.Next()
		}
		scopes, _ := c.Locals("api_key_scopes").([]string)
		for _, s := range scopes {
			if s == scope {
				return c.Next()
			}
		}
		return fiber.NewError(fiber.StatusForbidden, "missing scope: "+scope)
	}
}

func BrowserOnly() fiber.Handler {
	return func(c *fiber.Ctx) error {
		if c.Locals("auth_type") == "api_key" {
			return fiber.NewError(fiber.StatusForbidden, "browser session required")
		}
		return c.Next()
	}
}

func APIKeyScopeGuard() fiber.Handler {
	return func(c *fiber.Ctx) error {
		if c.Locals("auth_type") != "api_key" {
			return c.Next()
		}
		scope := requiredAPIScope(c.Method(), strings.TrimSuffix(c.Path(), "/"))
		if scope == "" {
			return fiber.NewError(fiber.StatusForbidden, "api key access not allowed for this endpoint")
		}
		scopes, _ := c.Locals("api_key_scopes").([]string)
		for _, s := range scopes {
			if s == scope {
				return c.Next()
			}
		}
		return fiber.NewError(fiber.StatusForbidden, "missing scope: "+scope)
	}
}

func requiredAPIScope(method, path string) string {
	const prefix = "/api/v1"
	path = strings.TrimPrefix(path, prefix)
	if path == "" {
		path = "/"
	}

	if path == "/quota" || path == "/stats" || strings.HasPrefix(path, "/stats/") {
		return "storage:read"
	}

	if path == "/mailboxes/check" {
		return "mailbox:read"
	}
	if path == "/mailboxes" {
		if method == fiber.MethodGet {
			return "mailbox:read"
		}
		if method == fiber.MethodPost {
			return "mailbox:write"
		}
	}
	if strings.HasPrefix(path, "/mailboxes/") {
		if strings.Contains(path, "/mails") {
			return "mail:read"
		}
		if strings.Contains(path, "/folders") {
			if method == fiber.MethodGet {
				return "folder:read"
			}
			return "folder:write"
		}
		if strings.Contains(path, "/storage") {
			return "storage:read"
		}
		if strings.Contains(path, "/export") {
			return "mail:read"
		}
		if strings.Contains(path, "/import") {
			return "mail:manage"
		}
		if strings.Contains(path, "/app-passwords") || strings.Contains(path, "/auto-reply") || strings.Contains(path, "/shares") {
			return "mailbox:write"
		}
		if method == fiber.MethodGet {
			return "mailbox:read"
		}
		return "mailbox:write"
	}

	if strings.Contains(path, "/attachments/") && method == fiber.MethodGet {
		return "attachment:read"
	}
	if path == "/mails" || path == "/mails/search" {
		return "mail:read"
	}
	// Label changes have their own permission; check before the general
	// /mails/:id mutation rule so mail:manage cannot grant tag:write.
	if strings.HasPrefix(path, "/mails/") && strings.Contains(path, "/labels/") {
		return "tag:write"
	}
	if path == "/mails/send" {
		return "mail:send"
	}
	if path == "/mails/draft" || path == "/mails/import" || strings.HasPrefix(path, "/sent/") || strings.Contains(path, "/batch") {
		return "mail:manage"
	}
	if strings.HasPrefix(path, "/mails/") {
		if method == fiber.MethodGet {
			return "mail:read"
		}
		return "mail:manage"
	}
	if strings.HasPrefix(path, "/blocked-mails") {
		if method == fiber.MethodGet {
			return "mail:read"
		}
		return "mail:manage"
	}

	if path == "/upload/attachment" || path == "/attachments/upload-image" {
		return "attachment:write"
	}
	if strings.HasPrefix(path, "/attachments/") {
		if method == fiber.MethodGet {
			return "attachment:read"
		}
		return "attachment:write"
	}

	if path == "/folders" || strings.HasPrefix(path, "/folders/") {
		if method == fiber.MethodGet {
			return "folder:read"
		}
		return "folder:write"
	}
	if path == "/labels" || strings.HasPrefix(path, "/labels/") {
		if method == fiber.MethodGet {
			return "tag:read"
		}
		return "tag:write"
	}
	if path == "/contacts" || strings.HasPrefix(path, "/contacts/") {
		if method == fiber.MethodGet {
			return "contact:read"
		}
		return "contact:write"
	}
	if path == "/rules" || strings.HasPrefix(path, "/rules/") {
		if method == fiber.MethodGet {
			return "filter:read"
		}
		return "filter:write"
	}
	if path == "/settings/signatures" || strings.HasPrefix(path, "/settings/signatures/") {
		if method == fiber.MethodGet {
			return "signature:read"
		}
		return "signature:write"
	}

	return ""
}

// AdminOnly ensures only admins can access the route
func AdminOnly() fiber.Handler {
	return func(c *fiber.Ctx) error {
		isAdmin, _ := c.Locals("is_admin").(bool)
		if !isAdmin {
			return fiber.NewError(fiber.StatusForbidden, "admin only")
		}
		return c.Next()
	}
}

// APIKeyAuth is kept for compatibility with older route wiring.
func APIKeyAuth(db *pgxpool.Pool) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if apiKey := apiKeyFromRequest(c); apiKey != "" {
			return authenticateAPIKey(c, db, apiKey)
		}
		return c.Next()
	}
}

// RateLimit simple in-memory rate limiter (replace with Redis in production)
func RateLimit(max int, window time.Duration) fiber.Handler {
	type entry struct {
		count int
		reset time.Time
	}
	var mu sync.Mutex
	counts := map[string]*entry{}

	go func() {
		ticker := time.NewTicker(window)
		defer ticker.Stop()
		for range ticker.C {
			now := time.Now()
			mu.Lock()
			for k, e := range counts {
				if now.After(e.reset) {
					delete(counts, k)
				}
			}
			mu.Unlock()
		}
	}()

	return func(c *fiber.Ctx) error {
		key := c.IP()
		if key == "" {
			key = "unknown"
		}
		now := time.Now()

		mu.Lock()
		e, ok := counts[key]
		if !ok || now.After(e.reset) {
			counts[key] = &entry{count: 1, reset: now.Add(window)}
			mu.Unlock()
			return c.Next()
		}
		e.count++
		exceeded := e.count > max
		mu.Unlock()

		if exceeded {
			return fiber.NewError(fiber.StatusTooManyRequests, "rate limit exceeded")
		}
		return c.Next()
	}
}
