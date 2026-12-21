package v1

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/base32"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	netmail "net/mail"
	neturl "net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/antispam"
	"github.com/nodemail/backend/internal/auth"
	"github.com/nodemail/backend/internal/cryptu"
	"github.com/nodemail/backend/internal/dkim"
	"github.com/nodemail/backend/internal/energy"
	"github.com/nodemail/backend/internal/mailboxpolicy"
	"github.com/nodemail/backend/internal/mailer"
	"github.com/nodemail/backend/internal/models"
	"github.com/nodemail/backend/internal/notify"
	"github.com/nodemail/backend/internal/sendpolicy"
	"github.com/nodemail/backend/internal/settingsecret"
	"github.com/nodemail/backend/internal/storage"
	"github.com/nodemail/backend/internal/tlsconfig"
	"github.com/nodemail/backend/internal/turnstile"
	"github.com/nodemail/backend/internal/userquota"
	"github.com/nodemail/backend/internal/usersecret"
	"github.com/nodemail/backend/internal/weburl"
	"github.com/rs/zerolog/log"
	"golang.org/x/crypto/bcrypt"
	"runtime"
)

// ─── User/Settings ───────────────────────────────────────────────────────────

type UserHandler struct {
	db  *pgxpool.Pool
	svc *auth.Service
}

func NewUserHandler(db *pgxpool.Pool, svc *auth.Service) *UserHandler {
	return &UserHandler{db: db, svc: svc}
}

func (h *UserHandler) GetSettings(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var user models.User
	mailServerHostname := ""
	if err := h.db.QueryRow(c.Context(), `
		SELECT id, username, COALESCE(email, ''), COALESCE(external_id, ''), timezone, level, is_admin, totp_enabled, provider, created_at,
		       NULLIF(BTRIM(image_host_api_key), '') IS NOT NULL,
		       email_verified, (provider = 'local' AND password_hash IS NOT NULL)
		FROM users WHERE id=$1
	`, userID).Scan(&user.ID, &user.Username, &user.Email, &user.ExternalID, &user.Timezone,
		&user.Level, &user.IsAdmin, &user.TOTPEnabled, &user.Provider, &user.CreatedAt, &user.ImageHostAPIKeyConfigured,
		&user.EmailVerified, &user.CanUsePasswordRecovery); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(404, "user not found")
		}
		return fiber.NewError(500, "failed to load user settings")
	}
	user.TOTPEnabledAlias = user.TOTPEnabled
	user.IsAdminAlias = user.IsAdmin
	bindings, err := h.svc.ListOAuthBindings(c.Context(), user.ID)
	if err != nil {
		return fiber.NewError(500, "failed to load OAuth bindings")
	}
	if err := h.db.QueryRow(c.Context(), `
		SELECT trim(both '"' from value::text)
		FROM settings
		WHERE key='mail_server_hostname'
	`).Scan(&mailServerHostname); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(500, "failed to load mail server settings")
	}

	autoReply, err := loadUserAutoReply(c.Context(), h.db, userID)
	if err != nil {
		return fiber.NewError(500, "failed to load automatic reply settings")
	}
	return c.JSON(fiber.Map{
		"id":                        user.ID,
		"username":                  user.Username,
		"email":                     user.Email,
		"email_verified":            user.EmailVerified,
		"can_use_password_recovery": user.CanUsePasswordRecovery,
		"external_id":               user.ExternalID,
		"provider":                  user.Provider,
		"timezone":                  user.Timezone,
		"level":                     user.Level,
		"is_admin":                  user.IsAdmin,
		"isAdmin":                   user.IsAdmin,
		"totp_enabled":              user.TOTPEnabled,
		"totpEnabled":               user.TOTPEnabled,
		"imageHostApiKeyConfigured": user.ImageHostAPIKeyConfigured,
		"mailServerHostname":        strings.TrimSpace(mailServerHostname),
		"created_at":                user.CreatedAt,
		"autoReply":                 autoReply,
		"oauth_bindings":            bindings,
	})
}

func (h *UserHandler) UpdateSettings(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var payload map[string]interface{}
	if err := c.BodyParser(&payload); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	candidate, err := validateUserSettingsPayload(payload)
	if err != nil {
		return err
	}

	var encryptedImageHostKey string
	if candidate.imageHostAPIKey != nil {
		encryptedImageHostKey, err = usersecret.EncryptImageHostAPIKey(*candidate.imageHostAPIKey)
		if err != nil {
			return fiber.NewError(500, "图床密钥加密失败")
		}
	}

	ctx := c.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "failed to start settings update")
	}
	defer tx.Rollback(ctx)
	if candidate.timezone != nil {
		if _, err := tx.Exec(ctx, `UPDATE users SET timezone=$1, updated_at=NOW() WHERE id=$2`, *candidate.timezone, userID); err != nil {
			return fiber.NewError(500, "failed to update timezone")
		}
	}
	if candidate.clearImageHostAPIKey {
		if _, err := tx.Exec(ctx, `UPDATE users SET image_host_api_key=NULL, updated_at=NOW() WHERE id=$1`, userID); err != nil {
			return fiber.NewError(500, "failed to clear image host settings")
		}
	} else if candidate.imageHostAPIKey != nil {
		if _, err := tx.Exec(ctx, `UPDATE users SET image_host_api_key=$1, updated_at=NOW() WHERE id=$2`, encryptedImageHostKey, userID); err != nil {
			return fiber.NewError(500, "failed to update image host settings")
		}
	}
	if candidate.hasAutoReply {
		if _, err := tx.Exec(ctx, `
			INSERT INTO settings (key, value, updated_at) VALUES ($1, $2::jsonb, NOW())
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = NOW()
		`, fmt.Sprintf("user_auto_reply:%s", userID), marshalJSON(candidate.autoReply)); err != nil {
			return fiber.NewError(500, "save auto reply settings failed")
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "failed to commit settings update")
	}
	return c.JSON(fiber.Map{"message": "updated"})
}

type userSettingsCandidate struct {
	timezone             *string
	imageHostAPIKey      *string
	clearImageHostAPIKey bool
	autoReply            map[string]interface{}
	hasAutoReply         bool
}

func validateUserSettingsPayload(payload map[string]interface{}) (userSettingsCandidate, error) {
	var candidate userSettingsCandidate
	if len(payload) == 0 {
		return candidate, fiber.NewError(400, "没有可保存的设置")
	}
	for key := range payload {
		switch key {
		case "timezone", "imageHostApiKey", "imageHostApiKeyClear", "autoReply":
		case "email":
			return candidate, fiber.NewError(400, "请通过邮箱验证码修改找回邮箱")
		default:
			return candidate, fiber.NewError(400, "不支持的用户设置项: "+key)
		}
	}
	if raw, ok := payload["timezone"]; ok {
		value, ok := raw.(string)
		if !ok {
			return candidate, fiber.NewError(400, "timezone 必须是字符串")
		}
		value, err := normalizeUserTimezone(value)
		if err != nil {
			return candidate, err
		}
		candidate.timezone = &value
	}
	if raw, ok := payload["imageHostApiKey"]; ok {
		value, ok := raw.(string)
		if !ok {
			return candidate, fiber.NewError(400, "imageHostApiKey 必须是字符串")
		}
		value = strings.TrimSpace(value)
		if len(value) > 4096 {
			return candidate, fiber.NewError(400, "图床密钥过长")
		}
		// The API never returns an existing key, so an empty password-style input
		// means preserve the current encrypted value.
		if value != "" {
			candidate.imageHostAPIKey = &value
		}
	}
	if raw, ok := payload["imageHostApiKeyClear"]; ok {
		value, ok := raw.(bool)
		if !ok {
			return candidate, fiber.NewError(400, "imageHostApiKeyClear 必须是布尔值")
		}
		candidate.clearImageHostAPIKey = value
	}
	if candidate.clearImageHostAPIKey && candidate.imageHostAPIKey != nil {
		return candidate, fiber.NewError(400, "不能同时设置并清除图床密钥")
	}
	if raw, ok := payload["autoReply"]; ok {
		normalized, err := normalizeAutoReplyPayload(raw)
		if err != nil {
			return candidate, err
		}
		candidate.autoReply = normalized
		candidate.hasAutoReply = true
	}
	return candidate, nil
}

func normalizeUserTimezone(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > 100 || strings.EqualFold(value, "local") {
		return "", fiber.NewError(400, "请输入有效的 IANA 时区")
	}
	if _, err := time.LoadLocation(value); err != nil {
		return "", fiber.NewError(400, "请输入有效的 IANA 时区")
	}
	return value, nil
}

func (h *UserHandler) UpdateTimezone(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var req struct {
		Timezone string `json:"timezone"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "timezone required")
	}
	timezone, err := normalizeUserTimezone(req.Timezone)
	if err != nil {
		return err
	}
	if _, err := h.db.Exec(c.Context(), `UPDATE users SET timezone=$1 WHERE id=$2`, timezone, userID); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"message": "updated"})
}

func (h *UserHandler) GetNotifications(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	ns := models.NotificationSettings{
		AggregationMinutes: 5,
		DigestMode:         "instant",
	}
	var telegramBotToken string
	err := h.db.QueryRow(c.Context(), `
		SELECT COALESCE(telegram_chat_id, ''), COALESCE(telegram_enabled, false), COALESCE(webpush_enabled, false),
		       COALESCE(aggregation_enabled, false), COALESCE(aggregation_minutes, 5), COALESCE(ai_analysis_enabled, false), COALESCE(dnd_enabled, false),
		       COALESCE(remote_content_policy, 0), COALESCE(send_preview, false), COALESCE(digest_mode, 'instant'), COALESCE(telegram_bot_token, '')
		FROM notification_settings WHERE user_id=$1
	`, userID).Scan(&ns.TelegramChatID, &ns.TelegramEnabled, &ns.WebpushEnabled,
		&ns.AggregationEnabled, &ns.AggregationMinutes, &ns.AIAnalysisEnabled, &ns.DNDEnabled,
		&ns.RemoteContentPolicy, &ns.SendPreview, &ns.DigestMode, &telegramBotToken)
	if err != nil && err != pgx.ErrNoRows {
		return fiber.NewError(500, "failed to load notification settings")
	}
	ns.AISecurityEnabled = ns.AIAnalysisEnabled
	ns.DndEnabledAlias = ns.DNDEnabled
	telegramConfigured := strings.TrimSpace(telegramBotToken) != "" ||
		strings.TrimSpace(getAdminStringSetting(h.db, "telegram_bot_token", "")) != "" ||
		strings.TrimSpace(os.Getenv("TELEGRAM_BOT_TOKEN")) != ""
	return c.JSON(fiber.Map{
		"telegram_chat_id":    ns.TelegramChatID,
		"telegramEnabled":     ns.TelegramEnabled,
		"webpushEnabled":      ns.WebpushEnabled,
		"aggregationEnabled":  ns.AggregationEnabled,
		"aggregationMinutes":  ns.AggregationMinutes,
		"aiSecurityEnabled":   ns.AISecurityEnabled,
		"dndEnabled":          ns.DNDEnabled,
		"remoteContentPolicy": ns.RemoteContentPolicy,
		"sendPreview":         ns.SendPreview,
		"digestMode":          ns.DigestMode,
		"telegramConfigured":  telegramConfigured,
		"telegramAccount":     strings.TrimSpace(ns.TelegramChatID),
	})
}

func (h *UserHandler) UpdateNotifications(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var req struct {
		RemoteContentPolicy int    `json:"remoteContentPolicy"`
		SendPreview         bool   `json:"sendPreview"`
		DndEnabled          bool   `json:"dndEnabled"`
		DigestMode          string `json:"digestMode"`
		AISecurityEnabled   bool   `json:"aiSecurityEnabled"`
		WebpushEnabled      bool   `json:"webpushEnabled"`
		AggregationEnabled  bool   `json:"aggregationEnabled"`
		AggregationMinutes  int    `json:"aggregationMinutes"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if req.RemoteContentPolicy < 0 || req.RemoteContentPolicy > 2 {
		return fiber.NewError(400, "invalid remote content policy")
	}
	req.DigestMode = strings.TrimSpace(strings.ToLower(req.DigestMode))
	if req.DigestMode != "instant" && req.DigestMode != "digest" {
		return fiber.NewError(400, "invalid digest mode")
	}
	if req.AggregationMinutes < 1 || req.AggregationMinutes > 1440 {
		return fiber.NewError(400, "aggregation interval must be between 1 and 1440 minutes")
	}
	req.AggregationEnabled = req.DigestMode == "digest"

	if _, err := h.db.Exec(c.Context(), `
		INSERT INTO notification_settings (user_id, telegram_enabled, webpush_enabled,
		    aggregation_enabled, aggregation_minutes, ai_analysis_enabled, dnd_enabled, remote_content_policy, send_preview, digest_mode)
		VALUES ($1,false,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (user_id) DO UPDATE SET
		    webpush_enabled=$2, aggregation_enabled=$3, aggregation_minutes=$4,
		    ai_analysis_enabled=$5, dnd_enabled=$6, remote_content_policy=$7, send_preview=$8, digest_mode=$9, updated_at=NOW()
	`, userID, req.WebpushEnabled, req.AggregationEnabled, req.AggregationMinutes, req.AISecurityEnabled, req.DndEnabled, req.RemoteContentPolicy, req.SendPreview, req.DigestMode); err != nil {
		return fiber.NewError(500, "failed to update notification settings")
	}
	_, _ = h.db.Exec(c.Context(), `
		INSERT INTO audit_logs (user_id, action, target_type, metadata, ip_addr, user_agent)
		VALUES ($1, 'update_notifications', 'notification_settings', $2, $3, $4)
	`, userID, marshalJSON(fiber.Map{
		"remote_content_policy": req.RemoteContentPolicy,
		"send_preview":          req.SendPreview,
		"dnd_enabled":           req.DndEnabled,
		"digest_mode":           req.DigestMode,
		"ai_security_enabled":   req.AISecurityEnabled,
		"webpush_enabled":       req.WebpushEnabled,
		"aggregation_enabled":   req.AggregationEnabled,
		"aggregation_minutes":   req.AggregationMinutes,
	}), c.IP(), c.Get("User-Agent"))
	return c.JSON(fiber.Map{"message": "updated"})
}

func (h *UserHandler) getTelegramBotToken(ctx context.Context, userID string) string {
	var token string
	_ = h.db.QueryRow(ctx, `SELECT COALESCE(telegram_bot_token, '') FROM notification_settings WHERE user_id=$1`, userID).Scan(&token)
	token = strings.TrimSpace(token)
	if token != "" {
		return token
	}
	token = strings.TrimSpace(getAdminStringSetting(h.db, "telegram_bot_token", ""))
	if token != "" {
		return token
	}
	return strings.TrimSpace(os.Getenv("TELEGRAM_BOT_TOKEN"))
}

func telegramWebhookSecret() string {
	if secret := strings.TrimSpace(os.Getenv("TELEGRAM_WEBHOOK_SECRET")); secret != "" {
		return secret
	}
	sum := sha256.Sum256([]byte(strings.TrimSpace(os.Getenv("JWT_SECRET"))))
	encoded := base64.RawURLEncoding.EncodeToString(sum[:])
	if len(encoded) > 48 {
		return encoded[:48]
	}
	return encoded
}

// secureCompare is a constant-time equality check for webhook/callback
// secrets. subtle.ConstantTimeCompare requires equal-length inputs, so unequal
// lengths are rejected up front — that leaks only a length, not timing on the
// content, which is the same trade-off net/http's own helpers make.
func secureCompare(got, want string) bool {
	if len(got) != len(want) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func (h *UserHandler) getTelegramBotUsername(botToken string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("https://api.telegram.org/bot%s/getMe", botToken), nil)
	if err != nil {
		return "", errors.New("failed to prepare Telegram request")
	}
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		// net/http errors may include the request URL. The bot token is part of
		// Telegram's URL, so never return or log the underlying error.
		return "", errors.New("Telegram API is unavailable")
	}
	defer resp.Body.Close()

	var body struct {
		OK     bool `json:"ok"`
		Result struct {
			Username string `json:"username"`
		} `json:"result"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", errors.New("invalid response from Telegram API")
	}
	if !body.OK || strings.TrimSpace(body.Result.Username) == "" {
		return "", errors.New("Telegram rejected the bot credentials")
	}
	return strings.TrimSpace(body.Result.Username), nil
}

func telegramBotID(botToken string) string {
	parts := strings.SplitN(strings.TrimSpace(botToken), ":", 2)
	if len(parts) == 0 {
		return ""
	}
	return strings.TrimSpace(parts[0])
}

func verifyTelegramLoginPayload(payload map[string]string, botToken string) error {
	hashValue := strings.TrimSpace(payload["hash"])
	if hashValue == "" {
		return fmt.Errorf("missing hash")
	}
	authDateRaw := strings.TrimSpace(payload["auth_date"])
	if authDateRaw == "" {
		return fmt.Errorf("missing auth_date")
	}
	authUnix, err := strconv.ParseInt(authDateRaw, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid auth_date")
	}
	authTime := time.Unix(authUnix, 0)
	now := time.Now()
	if authTime.After(now.Add(5 * time.Minute)) {
		return fmt.Errorf("invalid auth_date")
	}
	if now.Sub(authTime) > 24*time.Hour {
		return fmt.Errorf("telegram auth data expired")
	}

	keys := make([]string, 0, len(payload))
	for key := range payload {
		if key != "hash" {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+payload[key])
	}
	dataCheckString := strings.Join(parts, "\n")
	secretKey := sha256.Sum256([]byte(botToken))
	mac := hmac.New(sha256.New, secretKey[:])
	_, _ = mac.Write([]byte(dataCheckString))
	expected := fmt.Sprintf("%x", mac.Sum(nil))
	if !hmac.Equal([]byte(expected), []byte(strings.ToLower(hashValue))) {
		return fmt.Errorf("invalid telegram signature")
	}
	return nil
}

func (h *UserHandler) ensureTelegramWebhook(botToken string) error {
	origin := weburl.Origin()
	if origin == "" || !strings.HasPrefix(origin, "https://") {
		return fmt.Errorf("FRONTEND_URL must be a public https URL")
	}
	payload := fiber.Map{
		"url":                  weburl.API("/api/v1/telegram/webhook"),
		"secret_token":         telegramWebhookSecret(),
		"drop_pending_updates": false,
		"allowed_updates":      []string{"message"},
	}
	raw, _ := json.Marshal(payload)
	req, err := http.NewRequest(http.MethodPost, fmt.Sprintf("https://api.telegram.org/bot%s/setWebhook", botToken), bytes.NewReader(raw))
	if err != nil {
		return errors.New("failed to prepare Telegram webhook request")
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("Telegram API is unavailable")
	}
	defer resp.Body.Close()

	var body struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return errors.New("invalid response from Telegram API")
	}
	if !body.OK {
		return errors.New("Telegram rejected the webhook configuration")
	}
	return nil
}

func (h *UserHandler) sendTelegramMessage(botToken string, chatID string, text string) error {
	payload := fiber.Map{
		"chat_id":                  chatID,
		"text":                     text,
		"disable_web_page_preview": true,
	}
	raw, _ := json.Marshal(payload)
	req, err := http.NewRequest(http.MethodPost, fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", botToken), bytes.NewReader(raw))
	if err != nil {
		return errors.New("failed to prepare Telegram message request")
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("Telegram API is unavailable")
	}
	defer resp.Body.Close()

	var body struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return errors.New("invalid response from Telegram API")
	}
	if !body.OK {
		return errors.New("Telegram rejected the message")
	}
	return nil
}

func (h *UserHandler) StartTelegramBind(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	botToken := h.getTelegramBotToken(c.Context(), userID)
	if botToken == "" {
		return fiber.NewError(503, "telegram bot is not configured")
	}
	if err := h.ensureTelegramWebhook(botToken); err != nil {
		log.Warn().Err(err).Str("user_id", userID).Msg("telegram webhook is not ready")
		return fiber.NewError(503, "telegram webhook is not ready")
	}
	botUsername, err := h.getTelegramBotUsername(botToken)
	if err != nil {
		log.Warn().Err(err).Str("user_id", userID).Msg("telegram bot is not ready")
		return fiber.NewError(503, "telegram bot is not ready")
	}
	_, _ = h.db.Exec(c.Context(), `
		INSERT INTO audit_logs (user_id, action, target_type, metadata, ip_addr, user_agent)
		VALUES ($1, 'start_telegram_bind', 'notification_settings', $2, $3, $4)
	`, userID, marshalJSON(fiber.Map{
		"bot_username": botUsername,
	}), c.IP(), c.Get("User-Agent"))
	return c.JSON(fiber.Map{
		"botId":       telegramBotID(botToken),
		"botUsername": botUsername,
	})
}

func (h *UserHandler) CompleteTelegramLoginBind(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	botToken := h.getTelegramBotToken(c.Context(), userID)
	if botToken == "" {
		return fiber.NewError(503, "telegram bot is not configured")
	}
	if err := h.ensureTelegramWebhook(botToken); err != nil {
		log.Warn().Err(err).Str("user_id", userID).Msg("telegram webhook is not ready")
		return fiber.NewError(503, "telegram webhook is not ready")
	}

	decoder := json.NewDecoder(bytes.NewReader(c.Body()))
	decoder.UseNumber()
	var rawPayload map[string]interface{}
	if err := decoder.Decode(&rawPayload); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	payload := make(map[string]string, len(rawPayload))
	for key, value := range rawPayload {
		switch typed := value.(type) {
		case json.Number:
			payload[key] = typed.String()
		case string:
			payload[key] = strings.TrimSpace(typed)
		default:
			payload[key] = strings.TrimSpace(fmt.Sprint(typed))
		}
	}
	if err := verifyTelegramLoginPayload(payload, botToken); err != nil {
		return fiber.NewError(400, "invalid Telegram authorization: "+err.Error())
	}
	telegramID := strings.TrimSpace(payload["id"])
	if telegramID == "" {
		return fiber.NewError(400, "missing telegram user id")
	}
	displayName := strings.TrimSpace(payload["username"])
	if displayName == "" {
		displayName = strings.TrimSpace(strings.TrimSpace(payload["first_name"] + " " + payload["last_name"]))
	}

	if _, err := h.db.Exec(c.Context(), `
		INSERT INTO notification_settings (user_id, telegram_chat_id, telegram_enabled)
		VALUES ($1, $2, true)
		ON CONFLICT (user_id) DO UPDATE SET telegram_chat_id=$2, telegram_enabled=true, updated_at=NOW()
	`, userID, telegramID); err != nil {
		log.Error().Err(err).Str("user_id", userID).Str("telegram_id", telegramID).Msg("failed to persist telegram login binding")
		return fiber.NewError(500, "failed to bind telegram")
	}
	if _, err := h.db.Exec(c.Context(), `
		INSERT INTO audit_logs (user_id, action, target_type, metadata, ip_addr, user_agent)
		VALUES ($1, 'bind_telegram', 'notification_settings', $2, $3, $4)
	`, userID, marshalJSON(fiber.Map{
		"chat_id":  telegramID,
		"username": displayName,
		"method":   "login_widget",
	}), c.IP(), c.Get("User-Agent")); err != nil {
		log.Warn().Err(err).Str("user_id", userID).Msg("failed to write telegram bind audit log")
	}

	if err := h.sendTelegramMessage(botToken, telegramID, "CaoCong Mail Telegram binding complete. You can now receive test notifications and system alerts."); err != nil {
		log.Warn().Err(err).Str("user_id", userID).Str("telegram_id", telegramID).Msg("failed to send telegram bind confirmation")
	}
	return c.JSON(fiber.Map{
		"message":          "telegram bound",
		"telegram_chat_id": telegramID,
		"telegramAccount":  displayName,
	})
}

func (h *UserHandler) UnbindTelegram(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	if _, err := h.db.Exec(c.Context(), `
		INSERT INTO notification_settings (user_id, telegram_chat_id, telegram_enabled)
		VALUES ($1, '', false)
		ON CONFLICT (user_id) DO UPDATE SET telegram_chat_id='', telegram_enabled=false, updated_at=NOW()
	`, userID); err != nil {
		return fiber.NewError(500, "failed to unbind Telegram")
	}
	_, _ = h.db.Exec(c.Context(), `
		INSERT INTO audit_logs (user_id, action, target_type, metadata, ip_addr, user_agent)
		VALUES ($1, 'unbind_telegram', 'notification_settings', $2, $3, $4)
	`, userID, marshalJSON(fiber.Map{
		"telegram_enabled": false,
	}), c.IP(), c.Get("User-Agent"))
	return c.JSON(fiber.Map{"message": "telegram unbound"})
}

func (h *UserHandler) TestTelegramNotification(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	botToken := h.getTelegramBotToken(c.Context(), userID)
	if botToken == "" {
		return fiber.NewError(503, "telegram bot is not configured")
	}
	var chatID string
	if err := h.db.QueryRow(c.Context(), `SELECT COALESCE(telegram_chat_id, '') FROM notification_settings WHERE user_id=$1`, userID).Scan(&chatID); err != nil || strings.TrimSpace(chatID) == "" {
		return fiber.NewError(400, "telegram is not bound")
	}
	if err := h.sendTelegramMessage(botToken, strings.TrimSpace(chatID), "CaoCong Mail Telegram test notification: notifications are working correctly."); err != nil {
		log.Warn().Err(err).Str("user_id", userID).Msg("failed to send Telegram test message")
		return fiber.NewError(502, "failed to send Telegram test message")
	}
	_, _ = h.db.Exec(c.Context(), `
		INSERT INTO audit_logs (user_id, action, target_type, metadata, ip_addr, user_agent)
		VALUES ($1, 'test_telegram_notification', 'notification_settings', $2, $3, $4)
	`, userID, marshalJSON(fiber.Map{
		"chat_id": strings.TrimSpace(chatID),
	}), c.IP(), c.Get("User-Agent"))
	return c.JSON(fiber.Map{"message": "sent"})
}

func (h *UserHandler) TelegramWebhook(c *fiber.Ctx) error {
	secret := telegramWebhookSecret()
	if !secureCompare(c.Get("X-Telegram-Bot-Api-Secret-Token"), secret) {
		return fiber.NewError(403, "forbidden")
	}
	var update struct {
		Message struct {
			Text string `json:"text"`
			Chat struct {
				ID int64 `json:"id"`
			} `json:"chat"`
		} `json:"message"`
	}
	if err := c.BodyParser(&update); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	text := strings.TrimSpace(update.Message.Text)
	chatID := strconv.FormatInt(update.Message.Chat.ID, 10)
	if text == "/start" && update.Message.Chat.ID != 0 {
		botToken := h.getTelegramBotToken(c.Context(), "")
		if botToken != "" {
			_ = h.sendTelegramMessage(botToken, chatID, "请回到 CaoCong Mail 网页，在「通知设置」里点击「绑定 Telegram」。系统会打开授权窗口或生成专用绑定链接，普通 /start 无法直接绑定账号。")
		}
		return c.JSON(fiber.Map{"ok": true})
	}
	if strings.HasPrefix(text, "/setdomain") && update.Message.Chat.ID != 0 {
		botToken := h.getTelegramBotToken(c.Context(), "")
		if botToken != "" {
			_ = h.sendTelegramMessage(botToken, chatID, "这个命令需要发送给 @BotFather，不是发送给当前机器人。请打开 @BotFather，执行 /setdomain，选择你的机器人，然后填写你的站点域名。")
		}
		return c.JSON(fiber.Map{"ok": true})
	}
	if strings.HasPrefix(text, "/start ") && update.Message.Chat.ID != 0 {
		botToken := h.getTelegramBotToken(c.Context(), "")
		if botToken != "" {
			_ = h.sendTelegramMessage(botToken, chatID, "当前系统已改用 Telegram 官方网页登录授权。请回到 CaoCong Mail 网页，在「通知设置」里点击「绑定 Telegram」。")
		}
	}
	return c.JSON(fiber.Map{"ok": true})
}

func (h *UserHandler) GetSignatures(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	rows, err := h.db.Query(c.Context(),
		`SELECT id, mailbox_id, name, content, is_html, is_default, created_at FROM signatures WHERE user_id=$1 ORDER BY created_at`, userID)
	if err != nil {
		return fiber.NewError(500, "failed to load signatures")
	}
	defer rows.Close()
	var sigs []models.Signature
	for rows.Next() {
		var s models.Signature
		if err := rows.Scan(&s.ID, &s.MailboxID, &s.Name, &s.Content, &s.IsHTML, &s.IsDefault, &s.CreatedAt); err != nil {
			return fiber.NewError(500, "failed to read signatures")
		}
		sigs = append(sigs, s)
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to load signatures")
	}
	if sigs == nil {
		sigs = []models.Signature{}
	}
	return c.JSON(sigs)
}

func validateSignature(s *models.Signature) error {
	s.Name = strings.TrimSpace(s.Name)
	s.Content = strings.TrimSpace(s.Content)
	if s.Name == "" || len([]rune(s.Name)) > 128 {
		return fiber.NewError(400, "signature name must be between 1 and 128 characters")
	}
	if s.Content == "" || len([]byte(s.Content)) > 100*1024 {
		return fiber.NewError(400, "signature content must be between 1 byte and 100 KiB")
	}
	return nil
}

func (h *UserHandler) validateSignatureMailbox(c *fiber.Ctx, mailboxID *uuid.UUID, userID string) error {
	if mailboxID == nil {
		return nil
	}
	var exists bool
	if err := h.db.QueryRow(c.Context(), `
		SELECT EXISTS(SELECT 1 FROM mailboxes WHERE id=$1 AND user_id=$2)
	`, *mailboxID, userID).Scan(&exists); err != nil {
		return fiber.NewError(500, "failed to verify signature mailbox")
	}
	if !exists {
		return fiber.NewError(403, "forbidden")
	}
	return nil
}

func (h *UserHandler) CreateSignature(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var s models.Signature
	if err := c.BodyParser(&s); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if err := validateSignature(&s); err != nil {
		return err
	}
	if err := h.validateSignatureMailbox(c, s.MailboxID, userID); err != nil {
		return err
	}
	ctx := c.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "failed to create signature")
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('signature-default:' || $1, 0))`, userID); err != nil {
		return fiber.NewError(500, "failed to create signature")
	}
	if s.IsDefault {
		if _, err := tx.Exec(ctx, `UPDATE signatures SET is_default=false WHERE user_id=$1 AND mailbox_id IS NOT DISTINCT FROM $2::uuid`, userID, s.MailboxID); err != nil {
			return fiber.NewError(500, "failed to update default signature")
		}
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO signatures (user_id, mailbox_id, name, content, is_html, is_default) VALUES ($1,$2,$3,$4,$5,$6)
		RETURNING id, created_at
	`, userID, s.MailboxID, s.Name, s.Content, s.IsHTML, s.IsDefault).Scan(&s.ID, &s.CreatedAt); err != nil {
		return fiber.NewError(500, "failed to create signature")
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "failed to create signature")
	}
	return c.Status(201).JSON(s)
}

func (h *UserHandler) UpdateSignature(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid signature id")
	}
	var s models.Signature
	if err := c.BodyParser(&s); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if err := validateSignature(&s); err != nil {
		return err
	}
	if err := h.validateSignatureMailbox(c, s.MailboxID, userID); err != nil {
		return err
	}
	ctx := c.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "failed to update signature")
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('signature-default:' || $1, 0))`, userID); err != nil {
		return fiber.NewError(500, "failed to update signature")
	}
	if s.IsDefault {
		if _, err := tx.Exec(ctx, `UPDATE signatures SET is_default=false WHERE user_id=$1 AND id<>$2 AND mailbox_id IS NOT DISTINCT FROM $3::uuid`, userID, id, s.MailboxID); err != nil {
			return fiber.NewError(500, "failed to update default signature")
		}
	}
	tag, err := tx.Exec(ctx, `UPDATE signatures SET mailbox_id=$1, name=$2, content=$3, is_html=$4, is_default=$5 WHERE id=$6 AND user_id=$7`,
		s.MailboxID, s.Name, s.Content, s.IsHTML, s.IsDefault, id, userID)
	if err != nil {
		return fiber.NewError(500, "failed to update signature")
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(404, "signature not found")
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "failed to update signature")
	}
	return c.JSON(fiber.Map{"message": "updated"})
}

func (h *UserHandler) DeleteSignature(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid signature id")
	}
	tag, err := h.db.Exec(c.Context(), `DELETE FROM signatures WHERE id=$1 AND user_id=$2`, id, userID)
	if err != nil {
		return fiber.NewError(500, "failed to delete signature")
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(404, "signature not found")
	}
	return c.JSON(fiber.Map{"message": "deleted"})
}

func (h *UserHandler) GetQuota(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	ctx := c.Context()
	limits := userquota.Resolve(ctx, h.db, userID)

	var mailboxCount int64
	if err := h.db.QueryRow(ctx, `SELECT COUNT(*) FROM mailboxes WHERE user_id=$1 AND organization_id IS NULL`, userID).Scan(&mailboxCount); err != nil {
		return fiber.NewError(500, "failed to load mailbox quota usage")
	}

	usedBytes, err := userquota.UsedBytes(ctx, h.db, userID)
	if err != nil {
		return fiber.NewError(500, "failed to load storage quota usage")
	}

	weekStart := time.Now().AddDate(0, 0, -7)
	var weekCreated int64
	if err := h.db.QueryRow(ctx, `SELECT COUNT(*) FROM mailboxes WHERE user_id=$1 AND organization_id IS NULL AND created_at > $2`, userID, weekStart).Scan(&weekCreated); err != nil {
		return fiber.NewError(500, "failed to load mailbox creation usage")
	}

	var appPasswords int64
	if err := h.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM app_passwords ap JOIN mailboxes mb ON mb.id=ap.mailbox_id WHERE mb.user_id=$1
	`, userID).Scan(&appPasswords); err != nil {
		return fiber.NewError(500, "failed to load app password usage")
	}

	imapRateLimit := getAdminIntSetting(h.db, "imap_rate_limit_per_minute", 200)
	pop3RateLimit := getAdminIntSetting(h.db, "pop3_rate_limit_per_minute", 150)
	cooldownThreshold := getAdminIntSetting(h.db, "mailbox_cooldown_threshold", 25)
	if limits.HasActivePlan {
		cooldownThreshold = 0
	}

	quota := models.Quota{
		StorageMB:                limits.StorageMB,
		UsedBytes:                usedBytes,
		MailboxLimit:             limits.Mailboxes,
		MailboxCount:             int(mailboxCount),
		MailboxWeekCreated:       int(weekCreated),
		MailboxWeekLimit:         limits.Mailboxes,
		SendPerDay:               limits.SendPerDay,
		SentToday:                sendpolicy.SentToday(ctx, h.db, userID),
		AppPasswords:             int(appPasswords),
		ImapRateLimit:            imapRateLimit,
		Pop3RateLimit:            pop3RateLimit,
		MailboxCooldownThreshold: cooldownThreshold,
	}
	return c.JSON(quota)
}

func (h *UserHandler) EnableTOTP(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)

	// Generate a cryptographically random 20-byte secret
	secretBytes := make([]byte, 20)
	if _, err := rand.Read(secretBytes); err != nil {
		return fiber.NewError(500, "failed to generate secret")
	}
	secret := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secretBytes)

	// Get username and current TOTP state for the QR label
	var username string
	var totpEnabled bool
	if err := h.db.QueryRow(c.Context(), `SELECT username, totp_enabled FROM users WHERE id=$1`, userID).Scan(&username, &totpEnabled); err != nil {
		return fiber.NewError(404, "user not found")
	}

	// Refuse to regenerate while TOTP is already active: overwriting the secret
	// here would strand the user's existing authenticator and lock them out
	// (totp_enabled stays true while the stored secret no longer matches).
	if totpEnabled {
		return fiber.NewError(409, "TOTP already enabled; disable it before re-enrolling")
	}

	// Store secret temporarily (unconfirmed until VerifyTOTP confirms it)
	if _, err := h.db.Exec(c.Context(), `UPDATE users SET totp_secret=$1 WHERE id=$2`, secret, userID); err != nil {
		return err
	}

	qrURL := fmt.Sprintf("otpauth://totp/CaoCong%%20Mail:%s?secret=%s&issuer=CaoCong%%20Mail", username, secret)
	return c.JSON(fiber.Map{
		"secret": secret,
		"qr_url": qrURL,
	})
}

func (h *UserHandler) VerifyTOTP(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var req struct {
		Code string `json:"code"`
	}
	if err := c.BodyParser(&req); err != nil || req.Code == "" {
		return fiber.NewError(400, "code required")
	}

	var secret string
	if err := h.db.QueryRow(c.Context(), `SELECT totp_secret FROM users WHERE id=$1`, userID).Scan(&secret); err != nil {
		return fiber.NewError(400, "TOTP not initialized, call /auth/totp/enable first")
	}
	if secret == "" {
		return fiber.NewError(400, "TOTP not initialized, call /auth/totp/enable first")
	}

	if !auth.ValidateTOTP(req.Code, secret) {
		return fiber.NewError(400, "invalid TOTP code")
	}

	if _, err := h.db.Exec(c.Context(), `UPDATE users SET totp_enabled=true WHERE id=$1`, userID); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"message": "TOTP enabled"})
}

func (h *UserHandler) DisableTOTP(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var req struct {
		Code string `json:"code"`
	}
	if err := c.BodyParser(&req); err != nil || req.Code == "" {
		return fiber.NewError(400, "code required")
	}
	var secret string
	if err := h.db.QueryRow(c.Context(), `SELECT totp_secret FROM users WHERE id=$1`, userID).Scan(&secret); err != nil {
		return fiber.NewError(400, "TOTP not enabled")
	}
	if secret == "" {
		return fiber.NewError(400, "TOTP not enabled")
	}
	if !auth.ValidateTOTP(req.Code, secret) {
		return fiber.NewError(400, "invalid TOTP code")
	}
	if _, err := h.db.Exec(c.Context(), `UPDATE users SET totp_enabled=false, totp_secret='' WHERE id=$1`, userID); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"message": "TOTP disabled"})
}

func (h *UserHandler) RefreshPassword(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var req struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if strings.TrimSpace(req.OldPassword) == "" {
		return fiber.NewError(400, "old_password required")
	}
	if strings.TrimSpace(req.NewPassword) == "" {
		return fiber.NewError(400, "new_password required")
	}
	if len(req.NewPassword) < 8 {
		return fiber.NewError(400, "new password must be at least 8 characters")
	}
	if len([]byte(req.NewPassword)) > 72 {
		return fiber.NewError(400, "new password must not exceed 72 bytes")
	}

	// Fetch the current hash for the inexpensive rejection path. The same hash
	// is checked again while holding a row lock below so two concurrent password
	// changes cannot both win with the same old password.
	var currentHash string
	err := h.db.QueryRow(c.Context(), `SELECT password_hash FROM users WHERE id=$1 AND provider='local'`, userID).Scan(&currentHash)
	if err != nil || currentHash == "" {
		return fiber.NewError(403, "password change not available for OAuth accounts")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(currentHash), []byte(req.OldPassword)); err != nil {
		return fiber.NewError(403, "old password is incorrect")
	}

	// Hash and save new password
	newHash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		return fiber.NewError(500, "failed to hash password")
	}
	tx, err := h.db.Begin(c.Context())
	if err != nil {
		return fiber.NewError(500, "failed to change password")
	}
	defer tx.Rollback(c.Context())

	var lockedHash string
	if err := tx.QueryRow(c.Context(), `
		SELECT password_hash FROM users
		WHERE id=$1 AND provider='local' AND is_active
		FOR UPDATE
	`, userID).Scan(&lockedHash); err != nil {
		return fiber.NewError(403, "password change not available for this account")
	}
	if bcrypt.CompareHashAndPassword([]byte(lockedHash), []byte(req.OldPassword)) != nil {
		return fiber.NewError(409, "password was changed by another request")
	}
	if h.svc == nil {
		return fiber.NewError(500, "session revocation service unavailable")
	}
	if _, err := tx.Exec(c.Context(), `UPDATE users SET password_hash=$1, updated_at=NOW() WHERE id=$2`, string(newHash), userID); err != nil {
		return err
	}
	revokedAt, err := h.svc.InvalidateUserTokensTx(c.Context(), tx, userID)
	if err != nil {
		return fiber.NewError(500, "failed to revoke sessions")
	}
	// Any reset code issued before this authenticated password change must not
	// be able to overwrite the new password afterwards.
	if _, err := tx.Exec(c.Context(), `
		UPDATE auth_email_codes SET consumed_at=NOW()
		WHERE purpose='reset' AND user_id=$1 AND consumed_at IS NULL
	`, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(c.Context(), `DELETE FROM sessions WHERE user_id=$1`, userID); err != nil {
		return err
	}
	if err := tx.Commit(c.Context()); err != nil {
		return err
	}
	h.svc.CacheUserTokenRevocation(c.Context(), userID, revokedAt)
	return c.JSON(fiber.Map{"message": "password updated", "force_relogin": true})
}

// BindEmail sends a verification code to attach or replace the recovery email
// on a local-password account. Issuing the code requires the current password
// or a valid TOTP code so a stolen session cannot create a password-reset
// channel. The stored code row is the short-lived proof of that step-up check.
func (h *UserHandler) BindEmail(c *fiber.Ctx) error {
	if impersonator, _ := c.Locals("impersonated_by").(string); impersonator != "" {
		return fiber.NewError(403, "代入登录期间不能修改找回邮箱")
	}
	userID := c.Locals("user_id").(string)
	uid, err := uuid.Parse(userID)
	if err != nil {
		return fiber.NewError(400, "invalid user")
	}
	var req struct {
		Email           string `json:"email"`
		CurrentPassword string `json:"current_password"`
		TOTPCode        string `json:"totp_code"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	targetEmail, err := auth.NormalizeEmail(req.Email)
	if err != nil {
		return fiber.NewError(400, err.Error())
	}

	var currentEmail, provider, passwordHash, totpSecret string
	var emailVerified, totpEnabled bool
	if err := h.db.QueryRow(c.Context(), `
		SELECT COALESCE(email, ''), email_verified, provider,
		       COALESCE(password_hash, ''), totp_enabled, COALESCE(totp_secret, '')
		FROM users WHERE id = $1 AND is_active
	`, userID).Scan(&currentEmail, &emailVerified, &provider, &passwordHash, &totpEnabled, &totpSecret); err != nil {
		return fiber.NewError(404, "user not found")
	}
	if provider != "local" || passwordHash == "" {
		return fiber.NewError(403, "第三方登录账号请通过原登录平台恢复账号")
	}
	if emailVerified && strings.EqualFold(strings.TrimSpace(currentEmail), targetEmail) {
		return fiber.NewError(400, "该邮箱已经是当前找回邮箱")
	}
	if err := requireStepUpAuthentication(c, h.svc, userID, passwordHash, totpEnabled, totpSecret, req.CurrentPassword, req.TOTPCode); err != nil {
		return err
	}

	code, ttl, err := h.svc.StartEmailBind(c.Context(), uid, targetEmail, c.IP())
	if err != nil {
		return emailCodeError(err)
	}
	if err := mailer.SendCode(c.Context(), h.db, targetEmail, code, mailer.PurposeBindEmail, ttl); err != nil {
		log.Error().Err(err).Str("email", targetEmail).Msg("failed to send email bind code")
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if cleanupErr := h.svc.CancelIssuedEmailCode(cleanupCtx, auth.PurposeBindEmail, targetEmail, uid, code); cleanupErr != nil {
			log.Warn().Err(cleanupErr).Str("user_id", userID).Msg("failed to release undelivered email bind code")
		}
		return fiber.NewError(502, "验证邮件发送失败，请稍后重试")
	}
	return c.JSON(fiber.Map{"expires_in": int(ttl.Seconds()), "message": "验证码已发送"})
}

// VerifyEmailBind confirms the code and attaches the address as the account's
// recovery email.
func (h *UserHandler) VerifyEmailBind(c *fiber.Ctx) error {
	if impersonator, _ := c.Locals("impersonated_by").(string); impersonator != "" {
		return fiber.NewError(403, "代入登录期间不能修改找回邮箱")
	}
	userID := c.Locals("user_id").(string)
	uid, err := uuid.Parse(userID)
	if err != nil {
		return fiber.NewError(400, "invalid user")
	}
	var req struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	targetEmail, err := auth.NormalizeEmail(req.Email)
	if err != nil {
		return fiber.NewError(400, err.Error())
	}
	var oldEmail, provider string
	var oldVerified bool
	if err := h.db.QueryRow(c.Context(), `
		SELECT COALESCE(email, ''), email_verified, provider
		FROM users WHERE id = $1 AND is_active
	`, userID).Scan(&oldEmail, &oldVerified, &provider); err != nil {
		return fiber.NewError(404, "user not found")
	}
	if provider != "local" {
		return fiber.NewError(403, "第三方登录账号请通过原登录平台恢复账号")
	}
	changed := oldVerified && !strings.EqualFold(strings.TrimSpace(oldEmail), targetEmail)
	if err := h.svc.CompleteEmailBind(c.Context(), uid, targetEmail, req.Code); err != nil {
		return emailCodeError(err)
	}

	oldNoticeQueued := false
	if changed && strings.TrimSpace(oldEmail) != "" {
		oldNoticeQueued = true
		go func(previousEmail, replacementEmail, changedUserID string) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if err := mailer.SendRecoveryEmailChanged(ctx, h.db, previousEmail, replacementEmail); err != nil {
				log.Warn().Err(err).Str("user_id", changedUserID).Msg("failed to notify previous recovery email")
			}
		}(oldEmail, targetEmail, userID)
	}
	action := "bind_recovery_email"
	if changed {
		action = "change_recovery_email"
	}
	_, _ = h.db.Exec(c.Context(), `
		INSERT INTO audit_logs (user_id, action, target_type, metadata, ip_addr, user_agent)
		VALUES ($1, $2, 'account_security', $3, $4, $5)
	`, userID, action, marshalJSON(fiber.Map{
		"previous_email":          maskRecoveryEmail(oldEmail),
		"new_email":               maskRecoveryEmail(targetEmail),
		"old_email_notice_queued": oldNoticeQueued,
	}), c.IP(), c.Get("User-Agent"))
	return c.JSON(fiber.Map{"message": "找回邮箱已验证", "email": targetEmail, "email_verified": true})
}

func recoveryEmailReauthenticated(passwordHash string, totpEnabled bool, totpSecret, currentPassword, totpCode string) bool {
	if currentPassword != "" && bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(currentPassword)) == nil {
		return true
	}
	return totpEnabled && strings.TrimSpace(totpCode) != "" && auth.ValidateTOTP(totpCode, totpSecret)
}

func requireStepUpAuthentication(c *fiber.Ctx, svc *auth.Service, userID, passwordHash string, totpEnabled bool, totpSecret, currentPassword, totpCode string) error {
	if svc != nil {
		if err := svc.ReserveStepUpAttempt(c.Context(), userID, c.IP()); err != nil {
			if errors.Is(err, auth.ErrStepUpLocked) {
				return fiber.NewError(fiber.StatusTooManyRequests, err.Error())
			}
			return fiber.NewError(fiber.StatusServiceUnavailable, auth.ErrStepUpUnavailable.Error())
		}
	}
	if !recoveryEmailReauthenticated(passwordHash, totpEnabled, totpSecret, currentPassword, totpCode) {
		return fiber.NewError(fiber.StatusForbidden, "当前密码或两步验证码错误")
	}
	if svc != nil {
		if err := svc.ClearStepUpAttempts(c.Context(), userID, c.IP()); err != nil {
			return fiber.NewError(fiber.StatusServiceUnavailable, auth.ErrStepUpUnavailable.Error())
		}
	}
	return nil
}

func maskRecoveryEmail(value string) string {
	value = strings.TrimSpace(value)
	parts := strings.SplitN(value, "@", 2)
	if len(parts) != 2 || parts[0] == "" {
		return ""
	}
	local := []rune(parts[0])
	if len(local) == 1 {
		return "*@" + parts[1]
	}
	if len(local) == 2 {
		return string(local[0]) + "*@" + parts[1]
	}
	return string(local[0]) + "***" + string(local[len(local)-1]) + "@" + parts[1]
}

func (h *UserHandler) SearchUsers(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	q := c.Query("q")
	if len(q) < 2 {
		return c.JSON([]fiber.Map{})
	}
	rows, err := h.db.Query(context.Background(),
		`SELECT id, username
		FROM users
		WHERE username ILIKE $1
		  AND is_active = true
		  AND id <> $2
		LIMIT 10`,
		"%"+q+"%", userID)
	if err != nil || rows == nil {
		return c.JSON([]fiber.Map{})
	}
	defer rows.Close()
	var users []fiber.Map
	for rows.Next() {
		var id, username string
		rows.Scan(&id, &username)
		users = append(users, fiber.Map{"id": id, "username": username})
	}
	if users == nil {
		users = []fiber.Map{}
	}
	return c.JSON(users)
}

// ListVerifiedEmails exposes the account's confirmed recovery address for
// rule conditions. The current data model intentionally allows one confirmed
// recovery address per account.
func (h *UserHandler) ListVerifiedEmails(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var email string
	var verified bool
	if err := h.db.QueryRow(c.Context(), `SELECT COALESCE(email,''), email_verified FROM users WHERE id=$1`, userID).Scan(&email, &verified); err != nil {
		return err
	}
	if !verified || strings.TrimSpace(email) == "" {
		return c.JSON([]fiber.Map{})
	}
	return c.JSON([]fiber.Map{{"id": userID, "email": email, "status": "verified"}})
}

// writeAdminAudit records an admin-console mutation. The actor is always the
// signed-in operator (c.Locals("user_id")), never the target — that keeps the
// row attributable even for actions performed on/against the target's own
// data. Deleted actors are detached by the audit_logs foreign key while the
// history itself is retained. targetID may be "" when the action has no
// single row it applies to (e.g. AdminUpdateSettings).
func writeAdminAudit(c *fiber.Ctx, db *pgxpool.Pool, action, targetType, targetID string, metadata fiber.Map) {
	operatorID, _ := c.Locals("user_id").(string)
	if db == nil || operatorID == "" {
		return
	}
	var metaJSON []byte
	if metadata != nil {
		metaJSON, _ = json.Marshal(metadata)
	}
	var targetArg interface{}
	if targetID != "" {
		targetArg = targetID
	}
	_, _ = db.Exec(context.Background(), `
		INSERT INTO audit_logs (user_id, action, target_type, target_id, metadata, ip_addr, user_agent)
		VALUES ($1, $2, $3, $4, NULLIF($5, '')::jsonb, $6, $7)
	`, operatorID, action, targetType, targetArg, string(metaJSON), c.IP(), c.Get("User-Agent"))
}

type adminUserListItem struct {
	models.User
	OAuthBindings []models.OAuthAccountBinding `json:"oauth_bindings"`
}

type adminUserBindingQuerier interface {
	Query(context.Context, string, ...interface{}) (pgx.Rows, error)
}

// loadAdminOAuthBindings loads every binding for the current page in one
// query. Keeping this separate from the user query avoids both an N+1 query per
// row and JSON aggregation that would duplicate the public binding schema.
func loadAdminOAuthBindings(ctx context.Context, db adminUserBindingQuerier, userIDs []uuid.UUID) (map[uuid.UUID][]models.OAuthAccountBinding, error) {
	bindingsByUser := make(map[uuid.UUID][]models.OAuthAccountBinding, len(userIDs))
	for _, userID := range userIDs {
		bindingsByUser[userID] = []models.OAuthAccountBinding{}
	}
	if len(userIDs) == 0 {
		return bindingsByUser, nil
	}

	rows, err := db.Query(ctx, `
		SELECT id, user_id, provider, external_id,
			COALESCE(external_account_name, ''),
			COALESCE(external_display_name, ''),
			COALESCE(external_level_code, ''),
			previous_level,
			created_at, updated_at
		FROM oauth_account_bindings
		WHERE user_id = ANY($1::uuid[])
		ORDER BY user_id, provider
	`, userIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var binding models.OAuthAccountBinding
		if err := rows.Scan(
			&binding.ID, &binding.UserID, &binding.Provider, &binding.ExternalID,
			&binding.ExternalAccountName, &binding.ExternalDisplayName, &binding.ExternalLevelCode, &binding.PreviousLevel,
			&binding.CreatedAt, &binding.UpdatedAt,
		); err != nil {
			return nil, err
		}
		bindingsByUser[binding.UserID] = append(bindingsByUser[binding.UserID], binding)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return bindingsByUser, nil
}

func (h *UserHandler) AdminListUsers(c *fiber.Ctx) error {
	q := c.Query("q", "")
	if len([]rune(q)) > 200 {
		return fiber.NewError(400, "search query is too long")
	}
	limit := c.QueryInt("limit", 50)
	offset := c.QueryInt("offset", 0)
	status := strings.TrimSpace(strings.ToLower(c.Query("status", "")))
	adminOnly := strings.TrimSpace(strings.ToLower(c.Query("admin", "")))
	sortBy := strings.TrimSpace(strings.ToLower(c.Query("sort", "created_at")))
	sortOrder := strings.TrimSpace(strings.ToLower(c.Query("order", "desc")))
	// Bug 9: 防止 limit 过大打爆内存
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	baseQuery := "FROM users u"
	var args []interface{}
	conditions := []string{}
	if q != "" {
		conditions = append(conditions, fmt.Sprintf("(u.username ILIKE $%d OR u.email ILIKE $%d)", len(args)+1, len(args)+1))
		args = append(args, "%"+q+"%")
	}
	if status == "active" {
		conditions = append(conditions, fmt.Sprintf("u.is_active = $%d", len(args)+1))
		args = append(args, true)
	} else if status == "disabled" {
		conditions = append(conditions, fmt.Sprintf("u.is_active = $%d", len(args)+1))
		args = append(args, false)
	}
	if adminOnly == "true" {
		conditions = append(conditions, fmt.Sprintf("u.is_admin = $%d", len(args)+1))
		args = append(args, true)
	} else if adminOnly == "false" {
		conditions = append(conditions, fmt.Sprintf("u.is_admin = $%d", len(args)+1))
		args = append(args, false)
	}

	whereClause := ""
	if len(conditions) > 0 {
		whereClause = " WHERE " + strings.Join(conditions, " AND ")
	}

	var total int
	if err := h.db.QueryRow(c.Context(), "SELECT count(*) "+baseQuery+whereClause, args...).Scan(&total); err != nil {
		return fiber.NewError(500, "failed to count users")
	}

	orderColumn := "u.created_at"
	switch sortBy {
	case "username":
		orderColumn = "u.username"
	case "email":
		orderColumn = "u.email"
	case "level":
		orderColumn = "u.level"
	case "created_at":
		orderColumn = "u.created_at"
	}
	if sortOrder != "asc" {
		sortOrder = "desc"
	}

	query := "SELECT u.id, u.username, COALESCE(u.email, ''), u.email_verified, COALESCE(u.external_id, ''), COALESCE(u.provider, 'local'), COALESCE(u.timezone, ''), u.level, u.is_admin, u.is_active, u.quota_storage_mb_override, u.quota_mailboxes_override, u.quota_send_per_day_override, COALESCE(u.points_balance, 0), u.created_at " + baseQuery + whereClause + " ORDER BY " + orderColumn + " " + strings.ToUpper(sortOrder)

	args = append(args, limit, offset)
	query += fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(args)-1, len(args))

	rows, err := h.db.Query(c.Context(), query, args...)
	if err != nil {
		return fiber.NewError(500, "failed to load users")
	}
	defer rows.Close()

	var users []adminUserListItem
	var userIDs []uuid.UUID
	for rows.Next() {
		var u adminUserListItem
		if err := rows.Scan(&u.ID, &u.Username, &u.Email, &u.EmailVerified, &u.ExternalID, &u.Provider, &u.Timezone, &u.Level, &u.IsAdmin, &u.IsActive, &u.QuotaStorageMBOverride, &u.QuotaMailboxesOverride, &u.QuotaSendPerDayOverride, &u.PointsBalance, &u.CreatedAt); err != nil {
			return fiber.NewError(500, "failed to read user")
		}
		u.OAuthBindings = []models.OAuthAccountBinding{}
		users = append(users, u)
		userIDs = append(userIDs, u.ID)
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to load users")
	}
	if users == nil {
		users = []adminUserListItem{}
	}
	bindingsByUser, err := loadAdminOAuthBindings(c.Context(), h.db, userIDs)
	if err != nil {
		return fiber.NewError(500, "failed to load oauth bindings")
	}
	for i := range users {
		users[i].OAuthBindings = bindingsByUser[users[i].ID]
	}
	return c.JSON(fiber.Map{
		"total": total,
		"users": users,
	})
}

func (h *UserHandler) AdminUpdateUser(c *fiber.Ctx) error {
	id := c.Params("id")
	parsedID, err := uuid.Parse(id)
	if err != nil {
		return fiber.NewError(400, "invalid user id")
	}
	id = parsedID.String()
	var req struct {
		Level                   int  `json:"level"`
		IsAdmin                 bool `json:"is_admin"`
		IsActive                bool `json:"is_active"`
		QuotaStorageMBOverride  *int `json:"quota_storage_mb_override"`
		QuotaMailboxesOverride  *int `json:"quota_mailboxes_override"`
		QuotaSendPerDayOverride *int `json:"quota_send_per_day_override"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "invalid payload"})
	}
	if req.Level < 0 || req.Level > 4 {
		return fiber.NewError(400, "系统配额等级必须在 L0 到 L4 之间")
	}
	for _, quota := range []*int{req.QuotaStorageMBOverride, req.QuotaMailboxesOverride, req.QuotaSendPerDayOverride} {
		if quota != nil && (*quota < 0 || *quota > 10000000) {
			return fiber.NewError(400, "用户覆盖配额必须在 0 到 10000000 之间")
		}
	}
	operatorID, _ := c.Locals("user_id").(string)
	if id == operatorID && !req.IsAdmin {
		return c.Status(400).JSON(fiber.Map{"error": "cannot remove your own admin role"})
	}
	if id == operatorID && !req.IsActive {
		return c.Status(400).JSON(fiber.Map{"error": "cannot disable your own account"})
	}
	ctx := c.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "failed to update user")
	}
	defer tx.Rollback(ctx)
	if err := userquota.LockUser(ctx, tx, id); err != nil {
		return fiber.NewError(500, "failed to lock user quota")
	}
	if _, err := tx.Exec(ctx, `LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE`); err != nil {
		return fiber.NewError(500, "failed to verify administrators")
	}
	var wasAdmin, wasActive bool
	if err := tx.QueryRow(ctx, `SELECT is_admin, is_active FROM users WHERE id=$1 FOR UPDATE`, id).Scan(&wasAdmin, &wasActive); err != nil {
		if err == pgx.ErrNoRows {
			return fiber.NewError(404, "user not found")
		}
		return fiber.NewError(500, "failed to update user")
	}
	if wasAdmin && wasActive && (!req.IsAdmin || !req.IsActive) {
		var otherActiveAdmins int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE is_admin=true AND is_active=true AND id<>$1`, id).Scan(&otherActiveAdmins); err != nil {
			return fiber.NewError(500, "failed to verify administrators")
		}
		if otherActiveAdmins == 0 {
			return fiber.NewError(409, "不能移除或停用最后一个有效管理员")
		}
	}
	_, err = tx.Exec(ctx, `UPDATE users SET level=$1, is_admin=$2, is_active=$3, quota_storage_mb_override=$4, quota_mailboxes_override=$5, quota_send_per_day_override=$6 WHERE id=$7`,
		req.Level, req.IsAdmin, req.IsActive, req.QuotaStorageMBOverride, req.QuotaMailboxesOverride, req.QuotaSendPerDayOverride, id)
	if err != nil {
		return fiber.NewError(500, "failed to update user")
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "failed to update user")
	}
	writeAdminAudit(c, h.db, "admin_update_user", "user", id, fiber.Map{
		"level": req.Level, "is_admin": req.IsAdmin, "is_active": req.IsActive,
	})
	return c.JSON(fiber.Map{"message": "updated"})
}

func (h *UserHandler) AdminResetPassword(c *fiber.Ctx) error {
	id := c.Params("id")
	parsedID, err := uuid.Parse(id)
	if err != nil {
		return fiber.NewError(400, "invalid user id")
	}
	id = parsedID.String()
	var req struct {
		Password string `json:"password"`
	}
	if err := c.BodyParser(&req); err != nil || req.Password == "" {
		return fiber.NewError(400, "password required")
	}
	if len(req.Password) < 8 {
		return fiber.NewError(400, "password must be at least 8 characters")
	}
	if len([]byte(req.Password)) > 72 {
		return fiber.NewError(400, "password must not exceed 72 bytes")
	}
	var provider string
	if err := h.db.QueryRow(c.Context(), `SELECT COALESCE(provider, 'local') FROM users WHERE id=$1`, id).Scan(&provider); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(404, "user not found")
		}
		return fiber.NewError(500, "failed to load user")
	}
	if !strings.EqualFold(provider, "local") {
		return fiber.NewError(409, "第三方登录账号的密码由原登录平台管理")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "hash error"})
	}
	tx, err := h.db.Begin(c.Context())
	if err != nil {
		return fiber.NewError(500, "failed to update password")
	}
	defer tx.Rollback(c.Context())
	if h.svc == nil {
		return fiber.NewError(500, "session revocation service unavailable")
	}
	cmd, execErr := tx.Exec(c.Context(), `UPDATE users SET password_hash=$1, updated_at=NOW() WHERE id=$2 AND provider='local'`, hash, id)
	if execErr != nil {
		return c.Status(500).JSON(fiber.Map{"error": "failed to update password"})
	}
	if cmd.RowsAffected() == 0 {
		return c.Status(404).JSON(fiber.Map{"error": "user not found"})
	}
	revokedAt, err := h.svc.InvalidateUserTokensTx(c.Context(), tx, id)
	if err != nil {
		return fiber.NewError(500, "failed to revoke sessions")
	}
	if _, err := tx.Exec(c.Context(), `
		UPDATE auth_email_codes SET consumed_at=NOW()
		WHERE purpose='reset' AND user_id=$1 AND consumed_at IS NULL
	`, id); err != nil {
		return fiber.NewError(500, "failed to invalidate password reset codes")
	}
	if _, err := tx.Exec(c.Context(), `DELETE FROM sessions WHERE user_id=$1`, id); err != nil {
		return fiber.NewError(500, "failed to revoke sessions")
	}
	if err := tx.Commit(c.Context()); err != nil {
		return fiber.NewError(500, "failed to update password")
	}
	h.svc.CacheUserTokenRevocation(c.Context(), id, revokedAt)
	writeAdminAudit(c, h.db, "admin_reset_password", "user", id, nil)
	return c.JSON(fiber.Map{"message": "password reset"})
}

func (h *UserHandler) AdminReset2FA(c *fiber.Ctx) error {
	id := c.Params("id")
	parsedID, parseErr := uuid.Parse(id)
	if parseErr != nil {
		return fiber.NewError(400, "invalid user id")
	}
	id = parsedID.String()
	if h.svc == nil {
		return fiber.NewError(500, "session revocation service unavailable")
	}
	ctx := c.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "failed to reset 2fa")
	}
	defer tx.Rollback(ctx)
	cmd, err := tx.Exec(ctx, `UPDATE users SET totp_enabled=false, totp_secret='', updated_at=NOW() WHERE id=$1`, id)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "failed to reset 2fa"})
	}
	if cmd.RowsAffected() == 0 {
		return c.Status(404).JSON(fiber.Map{"error": "user not found"})
	}
	revokedAt, err := h.svc.InvalidateUserTokensTx(ctx, tx, id)
	if err != nil {
		return fiber.NewError(500, "failed to revoke sessions")
	}
	if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id=$1`, id); err != nil {
		return fiber.NewError(500, "failed to revoke sessions")
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "failed to reset 2fa")
	}
	h.svc.CacheUserTokenRevocation(ctx, id, revokedAt)
	writeAdminAudit(c, h.db, "admin_reset_2fa", "user", id, nil)
	return c.JSON(fiber.Map{"message": "2fa reset"})
}

func (h *UserHandler) AdminForceLogout(c *fiber.Ctx) error {
	id := c.Params("id")
	parsedID, err := uuid.Parse(id)
	if err != nil {
		return fiber.NewError(400, "invalid user id")
	}
	id = parsedID.String()
	var exists bool
	if err := h.db.QueryRow(c.Context(), `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1)`, id).Scan(&exists); err != nil {
		return fiber.NewError(500, "failed to verify user")
	}
	if !exists {
		return fiber.NewError(404, "user not found")
	}
	if h.svc == nil {
		return fiber.NewError(500, "会话撤销服务不可用")
	}
	if err := h.svc.RevokeUserTokens(c.Context(), id); err != nil {
		return fiber.NewError(500, "会话撤销失败")
	}
	writeAdminAudit(c, h.db, "admin_force_logout", "user", id, nil)
	return c.JSON(fiber.Map{"message": "user sessions revoked"})
}

func (h *UserHandler) AdminDeleteUser(c *fiber.Ctx) error {
	id := c.Params("id")
	parsedID, err := uuid.Parse(id)
	if err != nil {
		return fiber.NewError(400, "invalid user id")
	}
	id = parsedID.String()
	// Bug 8: 防止管理员删除自己
	operatorID, _ := c.Locals("user_id").(string)
	if id == operatorID {
		return c.Status(400).JSON(fiber.Map{"error": "cannot delete your own account"})
	}
	ctx := c.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "failed to delete user")
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE`); err != nil {
		return fiber.NewError(500, "failed to verify administrators")
	}
	var deletedUsername string
	var targetIsAdmin, targetIsActive bool
	if err := tx.QueryRow(ctx, `SELECT username, is_admin, is_active FROM users WHERE id=$1 FOR UPDATE`, id).Scan(&deletedUsername, &targetIsAdmin, &targetIsActive); err != nil {
		if err == pgx.ErrNoRows {
			return fiber.NewError(404, "user not found")
		}
		return fiber.NewError(500, "failed to delete user")
	}
	if targetIsAdmin && targetIsActive {
		var otherActiveAdmins int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE is_admin=true AND is_active=true AND id<>$1`, id).Scan(&otherActiveAdmins); err != nil {
			return fiber.NewError(500, "failed to verify administrators")
		}
		if otherActiveAdmins == 0 {
			return fiber.NewError(409, "不能删除最后一个有效管理员")
		}
	}
	var ownedOrganizations int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM organizations WHERE owner_user_id=$1`, id).Scan(&ownedOrganizations); err != nil {
		return fiber.NewError(500, "failed to verify organization ownership")
	}
	if ownedOrganizations > 0 {
		return fiber.NewError(409, "该用户仍是企业组织所有者，请先转移或删除其组织")
	}
	var assignedEnterpriseMailboxes int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*) FROM mailboxes
		WHERE user_id=$1 AND organization_id IS NOT NULL
	`, id).Scan(&assignedEnterpriseMailboxes); err != nil {
		return fiber.NewError(500, "failed to verify enterprise mailbox assignments")
	}
	if assignedEnterpriseMailboxes > 0 {
		return fiber.NewError(409, "该用户仍负责企业邮箱，请先转交或删除这些企业邮箱")
	}
	mailboxRows, err := tx.Query(ctx, `
		SELECT id::text FROM mailboxes
		WHERE user_id=$1 AND organization_id IS NULL
		ORDER BY id
		FOR UPDATE
	`, id)
	if err != nil {
		return fiber.NewError(500, "failed to lock user mailboxes")
	}
	mailboxIDs := []string{}
	for mailboxRows.Next() {
		var mailboxID string
		if err := mailboxRows.Scan(&mailboxID); err != nil {
			mailboxRows.Close()
			return fiber.NewError(500, "failed to read user mailboxes")
		}
		mailboxIDs = append(mailboxIDs, mailboxID)
	}
	mailboxRows.Close()
	if err := mailboxRows.Err(); err != nil {
		return fiber.NewError(500, "failed to lock user mailboxes")
	}
	for _, mailboxID := range mailboxIDs {
		if err := ensureMailboxReadyForOwnershipChange(ctx, tx, mailboxID); err != nil {
			return err
		}
	}

	attachmentPaths := []string{}
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT COALESCE(a.storage_path, '') FROM attachments a
		LEFT JOIN mails m ON m.id=a.mail_id
		LEFT JOIN mailboxes mb ON mb.id=m.mailbox_id
		WHERE a.uploaded_by_user_id=$1 OR mb.user_id=$1
	`, id)
	if err != nil {
		return fiber.NewError(500, "failed to load user attachments")
	}
	for rows.Next() {
		var storagePath string
		if err := rows.Scan(&storagePath); err != nil {
			rows.Close()
			return fiber.NewError(500, "failed to read user attachments")
		}
		if storagePath != "" {
			attachmentPaths = append(attachmentPaths, storagePath)
		}
	}
	rows.Close()
	if rows.Err() != nil {
		return fiber.NewError(500, "failed to read user attachments")
	}

	refundRows, err := tx.Query(ctx, `SELECT from_user_id::text, COALESCE(charged_points, 0) FROM mailbox_transfers WHERE to_user_id=$1 AND from_user_id<>$1 AND status IN ('pending','accepted') AND COALESCE(charged_points, 0)>0`, id)
	if err != nil {
		return fiber.NewError(500, "failed to load transfer refunds")
	}
	type pendingRefund struct {
		userID string
		amount int
	}
	refunds := []pendingRefund{}
	for refundRows.Next() {
		var refund pendingRefund
		if err := refundRows.Scan(&refund.userID, &refund.amount); err != nil {
			refundRows.Close()
			return fiber.NewError(500, "failed to read transfer refunds")
		}
		refunds = append(refunds, refund)
	}
	refundRows.Close()
	if refundRows.Err() != nil {
		return fiber.NewError(500, "failed to read transfer refunds")
	}
	for _, refund := range refunds {
		if err := energy.RefundChecked(ctx, tx, refund.userID, refund.amount, "收件用户被删除，邮箱转让退费"); err != nil {
			return fiber.NewError(500, "failed to refund pending transfers")
		}
	}

	for _, query := range []string{
		`UPDATE send_permission_requests SET decided_by=NULL WHERE decided_by=$1`,
		`DELETE FROM tickets WHERE user_id=$1`,
		`DELETE FROM mailbox_transfers WHERE from_user_id=$1 OR to_user_id=$1`,
	} {
		if _, err := tx.Exec(ctx, query, id); err != nil {
			return fiber.NewError(500, "failed to delete related user data")
		}
	}
	result, err := tx.Exec(ctx, `DELETE FROM users WHERE id=$1`, id)
	if err != nil {
		return fiber.NewError(500, "database cascade error")
	}
	if result.RowsAffected() == 0 {
		return fiber.NewError(404, "user not found")
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "failed to delete user")
	}
	// Audit history is intentionally retained. Migration 057 changes the
	// deleted actor reference to NULL while preserving action and target data.
	writeAdminAudit(c, h.db, "admin_delete_user", "user", id, fiber.Map{"username": deletedUsername})
	for _, storagePath := range attachmentPaths {
		_ = storage.DeleteAttachment(context.Background(), h.db, storagePath)
	}
	return c.JSON(fiber.Map{"message": "deleted"})
}

func (h *UserHandler) AdminGetUserStats(c *fiber.Ctx) error {
	id := c.Params("id")
	parsedID, err := uuid.Parse(id)
	if err != nil {
		return fiber.NewError(400, "invalid user id")
	}
	id = parsedID.String()
	ctx := c.Context()
	var exists bool
	if err := h.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1)`, id).Scan(&exists); err != nil {
		return fiber.NewError(500, "failed to verify user")
	}
	if !exists {
		return fiber.NewError(404, "user not found")
	}
	type ledgerEntry struct {
		Delta        int       `json:"delta"`
		BalanceAfter *int      `json:"balance_after"`
		Type         string    `json:"type"`
		Note         string    `json:"note"`
		CreatedAt    time.Time `json:"created_at"`
	}
	type topupEntry struct {
		AmountPoints int        `json:"amount_points"`
		Status       string     `json:"status"`
		CreatedAt    time.Time  `json:"created_at"`
		PaidAt       *time.Time `json:"paid_at"`
	}
	var stats struct {
		MailboxCount        int           `json:"mailbox_count"`
		MailsTotal          int           `json:"mails_total"`
		RecipientsSentToday int           `json:"recipients_sent_today"`
		StorageBytes        int64         `json:"storage_bytes"`
		EnergyBalance       int           `json:"energy_balance"`
		EnergyCharged       int           `json:"energy_charged_total"`
		EnergyToppedUp      int           `json:"energy_topup_total"`
		EnergyRefunded      int           `json:"energy_refund_total"`
		EnergyLedger        []ledgerEntry `json:"energy_ledger"`
		EnergyTopups        []topupEntry  `json:"energy_topups"`
	}
	stats.EnergyLedger = []ledgerEntry{}
	stats.EnergyTopups = []topupEntry{}
	limits := userquota.Resolve(ctx, h.db, id)

	if err := h.db.QueryRow(ctx, `SELECT count(*) FROM mailboxes WHERE user_id=$1 AND organization_id IS NULL`, id).Scan(&stats.MailboxCount); err != nil {
		return fiber.NewError(500, "failed to load mailbox usage")
	}
	if err := h.db.QueryRow(ctx, `
		SELECT count(*)
		FROM mails m JOIN mailboxes mb ON mb.id=m.mailbox_id
		WHERE mb.user_id=$1
	`, id).Scan(&stats.MailsTotal); err != nil {
		return fiber.NewError(500, "failed to load mail usage")
	}
	stats.StorageBytes, err = userquota.UsedBytes(ctx, h.db, id)
	if err != nil {
		return fiber.NewError(500, "failed to load storage usage")
	}

	stats.RecipientsSentToday = sendpolicy.SentToday(ctx, h.db, id)

	// Energy wallet: current balance and lifetime totals.
	if err := h.db.QueryRow(ctx, `SELECT COALESCE(points_balance, 0) FROM users WHERE id=$1`, id).Scan(&stats.EnergyBalance); err != nil {
		return fiber.NewError(500, "failed to load energy balance")
	}
	if err := h.db.QueryRow(ctx, `SELECT COALESCE(SUM(-delta), 0) FROM points_ledger WHERE user_id=$1 AND type IN ('send_charge', 'transfer_charge')`, id).Scan(&stats.EnergyCharged); err != nil {
		return fiber.NewError(500, "failed to load energy charges")
	}
	if err := h.db.QueryRow(ctx, `SELECT COALESCE(SUM(delta), 0) FROM points_ledger WHERE user_id=$1 AND type='refund'`, id).Scan(&stats.EnergyRefunded); err != nil {
		return fiber.NewError(500, "failed to load energy refunds")
	}
	if err := h.db.QueryRow(ctx, `SELECT COALESCE(SUM(amount_points), 0) FROM wallet_topups WHERE user_id=$1 AND status='completed'`, id).Scan(&stats.EnergyToppedUp); err != nil {
		return fiber.NewError(500, "failed to load energy topups")
	}

	// Recent ledger entries (charges, refunds, top-ups, adjustments).
	rows, err := h.db.Query(ctx, `
		SELECT delta, balance_after, type, COALESCE(note, ''), created_at
		FROM points_ledger WHERE user_id=$1 ORDER BY created_at DESC LIMIT 20
	`, id)
	if err != nil {
		return fiber.NewError(500, "failed to load energy ledger")
	}
	for rows.Next() {
		var e ledgerEntry
		if err := rows.Scan(&e.Delta, &e.BalanceAfter, &e.Type, &e.Note, &e.CreatedAt); err != nil {
			rows.Close()
			return fiber.NewError(500, "failed to read energy ledger")
		}
		stats.EnergyLedger = append(stats.EnergyLedger, e)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fiber.NewError(500, "failed to load energy ledger")
	}
	rows.Close()

	// Recent top-up orders (recharge history).
	rows, err = h.db.Query(ctx, `
		SELECT amount_points, status, created_at, paid_at
		FROM wallet_topups WHERE user_id=$1 ORDER BY created_at DESC LIMIT 20
	`, id)
	if err != nil {
		return fiber.NewError(500, "failed to load energy topups")
	}
	for rows.Next() {
		var e topupEntry
		if err := rows.Scan(&e.AmountPoints, &e.Status, &e.CreatedAt, &e.PaidAt); err != nil {
			rows.Close()
			return fiber.NewError(500, "failed to read energy topups")
		}
		stats.EnergyTopups = append(stats.EnergyTopups, e)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fiber.NewError(500, "failed to load energy topups")
	}
	rows.Close()

	return c.JSON(fiber.Map{
		"mailbox_count": stats.MailboxCount, "mails_total": stats.MailsTotal,
		"recipients_sent_today": stats.RecipientsSentToday,
		// Kept as a compatibility alias for older admin frontends. The value is
		// recipient-based, matching effective_send_per_day.
		"mails_sent_today": stats.RecipientsSentToday, "storage_bytes": stats.StorageBytes,
		"energy_balance": stats.EnergyBalance, "energy_charged_total": stats.EnergyCharged,
		"energy_topup_total": stats.EnergyToppedUp, "energy_refund_total": stats.EnergyRefunded,
		"energy_ledger": stats.EnergyLedger, "energy_topups": stats.EnergyTopups,
		"effective_storage_mb": limits.StorageMB, "effective_mailbox_limit": limits.Mailboxes,
		"effective_send_per_day": limits.SendPerDay,
	})
}

func (h *UserHandler) AdminImpersonate(c *fiber.Ctx) error {
	operatorID, _ := c.Locals("user_id").(string)
	id := c.Params("id")
	parsedID, parseErr := uuid.Parse(id)
	if parseErr != nil {
		return fiber.NewError(400, "invalid user id")
	}
	id = parsedID.String()
	if id == operatorID {
		return c.Status(400).JSON(fiber.Map{"error": "cannot impersonate your own account"})
	}
	var u models.User
	var isActive bool
	err := h.db.QueryRow(context.Background(), `SELECT id, username, is_admin, is_active FROM users WHERE id=$1`, id).
		Scan(&u.ID, &u.Username, &u.IsAdmin, &isActive)
	if err != nil {
		return c.Status(404).JSON(fiber.Map{"error": "user not found"})
	}
	if u.IsAdmin {
		return c.Status(403).JSON(fiber.Map{"error": "cannot impersonate another admin"})
	}
	if !isActive {
		return c.Status(403).JSON(fiber.Map{"error": "target account is disabled"})
	}

	// Short-lived and explicitly marked as an impersonation session (see the
	// ImpersonatedBy claim): the admin's browser is about to hold a token that
	// authenticates as this user, so it must not live anywhere near as long as
	// a normal login, and /auth/refresh refuses to renew it.
	token, err := h.svc.GenerateImpersonationAccessToken(&u, operatorID)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "failed to create session"})
	}
	refreshToken, err := h.svc.GenerateImpersonationRefreshToken(&u, operatorID)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "failed to create session"})
	}
	c.Cookie(&fiber.Cookie{
		Name:     "access_token",
		Value:    token,
		HTTPOnly: true,
		SameSite: "Lax",
		Secure:   isCookieSecure(c),
		Expires:  time.Now().Add(auth.ImpersonationTokenDuration),
	})
	c.Cookie(&fiber.Cookie{
		Name:     "refresh_token",
		Value:    refreshToken,
		HTTPOnly: true,
		SameSite: "Lax",
		Secure:   isCookieSecure(c),
		Expires:  time.Now().Add(auth.ImpersonationTokenDuration),
	})
	metadata, _ := json.Marshal(fiber.Map{
		"impersonated_username": u.Username,
		"duration_minutes":      int(auth.ImpersonationTokenDuration.Minutes()),
	})
	_, _ = h.db.Exec(context.Background(), `
		INSERT INTO audit_logs (user_id, action, target_type, target_id, metadata, ip_addr, user_agent)
		VALUES ($1, 'admin_impersonate', 'user', $2, $3::jsonb, $4, $5)
	`, operatorID, id, string(metadata), c.IP(), c.Get("User-Agent"))
	return c.JSON(fiber.Map{
		"message": "impersonation session created",
		"user": fiber.Map{
			"id":       u.ID,
			"username": u.Username,
			"is_admin": u.IsAdmin,
			"isAdmin":  u.IsAdmin,
		},
	})
}

func (h *UserHandler) AdminGetSettings(c *fiber.Ctx) error {
	rows, err := h.db.Query(context.Background(), `SELECT key, value FROM settings ORDER BY key`)
	if err != nil {
		return fiber.NewError(500, "failed to load settings")
	}
	defer rows.Close()
	settings := map[string]interface{}{}
	for rows.Next() {
		var k string
		var v []byte
		if err := rows.Scan(&k, &v); err != nil {
			return fiber.NewError(500, "failed to read settings")
		}
		if isSensitiveAdminSetting(k) {
			decoded := strings.TrimSpace(fmt.Sprint(normalizeAdminSettingValue(k, decodeSettingValue(v))))
			settings[k] = ""
			settings[k+"_configured"] = decoded != ""
			continue
		}
		settings[k] = normalizeAdminSettingValue(k, decodeSettingValue(v))
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to read settings")
	}
	rows.Close()
	// Report the same effective source used by every auth endpoint. This is
	// especially relevant before the first admin save, when environment values
	// are the fallback and there may be no database rows to display.
	tsCfg := turnstile.Load(c.Context(), h.db)
	settings["turnstile_enabled"] = tsCfg.Enabled
	settings["turnstile_site_key"] = tsCfg.SiteKey
	settings["turnstile_secret_key"] = ""
	settings["turnstile_secret_key_configured"] = strings.TrimSpace(tsCfg.SecretKey) != ""
	return c.JSON(settings)
}

func (h *UserHandler) AdminGetReservedMailboxPrefixes(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{
		"prefixes": mailboxpolicy.ReservedLocalParts(),
	})
}

func (h *UserHandler) AdminUpdateSettings(c *fiber.Ctx) error {
	var settings map[string]interface{}
	if err := c.BodyParser(&settings); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if len(settings) == 0 {
		return fiber.NewError(400, "没有可保存的设置")
	}
	if err := validateAdminSettingsPayload(settings); err != nil {
		return err
	}
	tsCfg := turnstile.Load(c.Context(), h.db)
	// The first admin save takes ownership from the environment fallback. Copy
	// omitted effective values into the transaction so the database becomes a
	// complete source instead of accidentally mixing a DB toggle/site key with
	// an environment-only secret.
	if touchesTurnstileSettings(settings) && !tsCfg.FromDatabase {
		if _, ok := settings["turnstile_enabled"]; !ok {
			settings["turnstile_enabled"] = tsCfg.Enabled
		}
		if _, ok := settings["turnstile_site_key"]; !ok {
			settings["turnstile_site_key"] = tsCfg.SiteKey
		}
		if raw, ok := settings["turnstile_secret_key"]; !ok || strings.TrimSpace(fmt.Sprint(raw)) == "" {
			settings["turnstile_secret_key"] = tsCfg.SecretKey
		}
	}
	tsCfg = applyTurnstileAdminSettings(tsCfg, settings)
	if tsCfg.Misconfigured() {
		return fiber.NewError(400, "启用 Turnstile 前必须同时配置 Site Key 和 Secret Key")
	}
	if err := h.validateAdminSettingsConfiguration(c.Context(), settings); err != nil {
		return err
	}

	ctx := c.Context()
	tlsEnabledChanged := false
	if raw, ok := settings["tls_enabled"]; ok {
		tlsEnabledChanged = getAdminBoolSetting(h.db, "tls_enabled", false) != normalizeBoolLike(raw)
	}
	requestedAttachmentDriver := ""
	currentAttachmentDriver := ""
	if raw, ok := settings["attachment_storage_driver"]; ok {
		requestedAttachmentDriver = strings.ToLower(strings.TrimSpace(normalizeStringLike(raw)))
		currentAttachmentDriver = storage.LoadAttachmentConfig(ctx, h.db).Driver
	}
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "failed to start settings update")
	}
	defer tx.Rollback(ctx)
	if requestedAttachmentDriver != "" {
		if err := guardAttachmentDriverSwitch(ctx, tx, currentAttachmentDriver, requestedAttachmentDriver); err != nil {
			return err
		}
	}

	tlsChanged := false
	attachmentChanged := false
	changedKeys := []string{}
	for k, v := range settings {
		if !isAllowedAdminSetting(k) {
			continue
		}
		if isSensitiveAdminSetting(k) && (v == nil || strings.TrimSpace(fmt.Sprint(v)) == "") {
			continue
		}
		if isSensitiveAdminSetting(k) {
			encrypted, encryptErr := settingsecret.Encrypt(k, strings.TrimSpace(normalizeStringLike(v)))
			if encryptErr != nil {
				return fiber.NewError(500, "敏感设置加密失败")
			}
			v = encrypted
		}
		vJSON := marshalJSON(normalizeAdminSettingValue(k, v))
		if k == "tls_cert_pem" || k == "tls_cert_key" || k == "tls_enabled" {
			tlsChanged = true
		}
		if strings.HasPrefix(k, "attachment_") {
			attachmentChanged = true
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO settings (key, value, updated_at) VALUES ($1,$2::jsonb,NOW()) ON CONFLICT (key) DO UPDATE SET value=$2::jsonb, updated_at=NOW()`, k, vJSON); err != nil {
			return fiber.NewError(500, "failed to update setting: "+k)
		}
		changedKeys = append(changedKeys, k)
	}
	if len(changedKeys) == 0 {
		return fiber.NewError(400, "没有可保存的设置")
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "failed to commit settings update")
	}

	if tlsChanged && tlsconfig.GlobalManager != nil {
		tlsconfig.GlobalManager.Reload()
	}
	warnings := []string{}
	if attachmentChanged {
		attachmentCfg := storage.LoadAttachmentConfig(ctx, h.db)
		if isObjectAttachmentDriver(attachmentCfg.Driver) {
			if err := storage.ConfigureAttachmentLifecycle(ctx, h.db); err != nil {
				warnings = append(warnings, "设置已保存，但对象存储生命周期规则配置失败；请检查存储权限并手动确认生命周期规则")
				log.Warn().Err(err).Str("driver", attachmentCfg.Driver).Msg("attachment settings saved but lifecycle configuration failed")
			}
		}
	}
	if tlsEnabledChanged {
		warnings = append(warnings, "TLS 开关已保存；请重启后端服务，使 IMAP、POP3 和 SMTP 监听器应用新状态")
	}

	// Keys only, never values: several of them are secrets (API keys, TLS
	// private key, payment tokens) that must not end up sitting in audit_logs.
	if len(changedKeys) > 0 {
		writeAdminAudit(c, h.db, "admin_update_settings", "settings", "", fiber.Map{"keys": changedKeys})
	}
	response := fiber.Map{"message": "updated"}
	if len(warnings) > 0 {
		response["warning"] = strings.Join(warnings, "；")
	}
	if tlsEnabledChanged {
		response["restart_required"] = true
	}
	return c.JSON(response)
}

func (h *UserHandler) AdminTestSystemSMTP(c *fiber.Ctx) error {
	var req struct {
		To       string                 `json:"to"`
		Settings map[string]interface{} `json:"settings"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "请求格式无效")
	}
	address, err := netmail.ParseAddress(strings.TrimSpace(req.To))
	if err != nil || address.Address != strings.TrimSpace(req.To) || len(address.Address) > 254 {
		return fiber.NewError(400, "请输入有效的测试收件邮箱")
	}
	if err := validateSystemSMTPTestSettings(req.Settings); err != nil {
		return err
	}
	ctx := c.Context()
	cfg, err := mailer.LoadSMTPConfig(ctx, h.db)
	if err != nil {
		return fiber.NewError(500, "无法读取已保存的系统 SMTP 配置")
	}
	from := getAdminStringSetting(h.db, "system_mail_from", "")
	cfg, from = applySystemSMTPAdminSettings(cfg, from, req.Settings)
	if err := validateSystemMailCandidate(true, cfg, from); err != nil {
		return err
	}
	brandName := getAdminStringSetting(h.db, "brand_name", "草丛 Mail")
	brand := mailer.Brand{
		Name:    getAdminStringSetting(h.db, "system_mail_from_name", brandName),
		From:    from,
		SiteURL: getAdminStringSetting(h.db, "brand_site_url", ""),
	}
	brand = applySystemMailBrandAdminSettings(brand, req.Settings)
	if err := mailer.SendTestWithConfig(ctx, cfg, brand, address.Address); err != nil {
		log.Warn().Err(err).Msg("system SMTP test failed")
		return fiber.NewError(502, "SMTP 测试发送失败，请检查主机、端口、加密方式、账号密码和发件地址")
	}
	writeAdminAudit(c, h.db, "admin_test_system_smtp", "settings", "", fiber.Map{"recipient": address.Address})
	return c.JSON(fiber.Map{"message": "测试邮件已发送"})
}

func validateSystemSMTPTestSettings(settings map[string]interface{}) error {
	allowed := map[string]struct{}{
		"system_smtp_enabled": {}, "system_smtp_host": {}, "system_smtp_port": {},
		"system_smtp_security": {}, "system_smtp_username": {}, "system_smtp_password": {},
		"system_mail_from": {}, "system_mail_from_name": {}, "brand_name": {}, "brand_site_url": {},
	}
	for key := range settings {
		if _, ok := allowed[key]; !ok {
			return fiber.NewError(400, "SMTP 测试请求包含不支持的设置项: "+key)
		}
	}
	return validateAdminSettingsPayload(settings)
}

func validateAdminSettingsPayload(settings map[string]interface{}) error {
	unknownKeys := make([]string, 0)
	for key := range settings {
		if !isAllowedAdminSetting(key) {
			unknownKeys = append(unknownKeys, key)
		}
	}
	if len(unknownKeys) > 0 {
		sort.Strings(unknownKeys)
		return fiber.NewError(400, "不支持的设置项: "+strings.Join(unknownKeys, ", "))
	}

	for _, key := range []string{
		"registration_enabled", "tls_enabled", "antispam_enabled", "antispam_reject_enabled",
		"send_requires_approval", "email_verification_enabled", "epay_enabled", "bepusdt_enabled",
		"org_branding_enabled", "turnstile_enabled", "system_smtp_enabled",
	} {
		if raw, ok := settings[key]; ok {
			if _, valid := strictAdminBool(raw); !valid {
				return fiber.NewError(400, key+" 必须是布尔值")
			}
		}
	}

	positive := map[string][2]int{
		"system_smtp_port":             {1, 65535},
		"email_code_ttl_minutes":       {1, 1440},
		"email_code_resend_seconds":    {1, 3600},
		"email_code_daily_limit":       {1, 1000},
		"registration_ip_hourly_limit": {1, 10000},
		"registration_ip_daily_limit":  {1, 100000},
		"default_quota_storage_mb":     {1, 1048576},
		"default_quota_mailboxes":      {1, 100000},
		"default_quota_send_per_day":   {0, 10000000},
		"imap_rate_limit_per_minute":   {1, 1000000},
		"pop3_rate_limit_per_minute":   {1, 1000000},
		"mailbox_cooldown_threshold":   {0, 100000},
		"cleanup_days":                 {1, 36500},
		"attachment_retention_days":    {0, 36500},
		"org_create_min_level":         {0, 4},
		"org_max_per_user":             {0, 100000},
		"org_grace_days":               {0, 3650},
		"org_retention_days":           {0, 36500},
		"email_cost_points":            {0, 100000000},
		"transfer_cost_points":         {0, 100000000},
	}
	for key, bounds := range positive {
		raw, ok := settings[key]
		if !ok {
			continue
		}
		value, ok := strictAdminInt(raw)
		if !ok || value < bounds[0] || value > bounds[1] {
			return fiber.NewError(400, fmt.Sprintf("%s 必须是 %d 到 %d 之间的整数", key, bounds[0], bounds[1]))
		}
	}

	for _, key := range []string{"antispam_junk_score", "antispam_reject_score"} {
		if raw, ok := settings[key]; ok {
			value, valid := strictAdminFloat(raw)
			if !valid || value < 0 || value > 1000 {
				return fiber.NewError(400, key+" 必须是 0 到 1000 之间的数字")
			}
		}
	}
	if raw, ok := settings["quota_level_templates"]; ok {
		templates, ok := raw.(map[string]interface{})
		if !ok {
			return fiber.NewError(400, "quota_level_templates 格式无效")
		}
		for level := 0; level <= 4; level++ {
			entry, ok := templates[strconv.Itoa(level)].(map[string]interface{})
			if !ok {
				return fiber.NewError(400, "系统配额模板必须完整包含 L0 到 L4")
			}
			for _, key := range []string{"storage_mb", "mailboxes", "send_per_day"} {
				value, valid := strictAdminInt(entry[key])
				if !valid || value < 0 || value > 10000000 || (key != "send_per_day" && value == 0) {
					return fiber.NewError(400, "等级配额模板包含无效数值")
				}
			}
		}
	}
	if raw, ok := settings["external_level_policy"]; ok {
		policy, ok := raw.(map[string]interface{})
		if !ok {
			return fiber.NewError(400, "external_level_policy 格式无效")
		}
		if level, valid := strictAdminInt(policy["default_local_level"]); !valid || level < 0 || level > 4 {
			return fiber.NewError(400, "默认系统配额等级必须在 0 到 4 之间")
		}
		minRaw, minExists := policy["min_external_level"]
		minLevel, minIsString := minRaw.(string)
		if !minExists || !minIsString {
			return fiber.NewError(400, "NodeLoc 最低等级格式无效")
		}
		minLevel = strings.ToLower(strings.TrimSpace(minLevel))
		// NodeLoc has nine tiers (TL0 青铜 ... TL8 传奇) since 2026-12-01.
		validMin := minLevel == ""
		for level := 0; level <= 8 && !validMin; level++ {
			validMin = minLevel == fmt.Sprintf("tl%d", level)
		}
		if !validMin {
			return fiber.NewError(400, "NodeLoc 最低等级必须为空或 TL0 到 TL8")
		}
		if _, valid := policy["sync_on_login"].(bool); !valid {
			return fiber.NewError(400, "NodeLoc 登录同步开关必须是布尔值")
		}
		mappings, ok := policy["mappings"].(map[string]interface{})
		if !ok {
			return fiber.NewError(400, "第三方等级映射格式无效")
		}
		for level := 0; level <= 8; level++ {
			raw, present := mappings[fmt.Sprintf("tl%d", level)]
			if !present && level > 4 {
				// TL5-TL8 are optional so older clients keep working; the
				// service falls back to the built-in defaults for them.
				continue
			}
			mapped, valid := strictAdminInt(raw)
			if !valid || mapped < 0 || mapped > 4 {
				return fiber.NewError(400, "第三方等级映射必须在 0 到 4 之间")
			}
		}
	}
	if raw, ok := settings["attachment_storage_driver"]; ok {
		switch strings.ToLower(strings.TrimSpace(normalizeStringLike(raw))) {
		case "local", "s3", "b2", "backblaze":
		default:
			return fiber.NewError(400, "attachment_storage_driver 不受支持")
		}
	}
	for key, raw := range settings {
		if _, ok := raw.(string); ok && len(normalizeStringLike(raw)) > 20000 {
			return fiber.NewError(400, key+" 内容过长")
		}
	}
	return nil
}

func (h *UserHandler) validateAdminSettingsConfiguration(ctx context.Context, settings map[string]interface{}) error {
	if raw, ok := settings["default_image_host_api_url"]; ok {
		endpoint := strings.TrimSpace(normalizeStringLike(raw))
		if endpoint != "" {
			if _, err := validateHTTPURL(endpoint); err != nil {
				return fiber.NewError(400, "图床接口地址必须是有效的 HTTP/HTTPS URL")
			}
		}
	}
	if raw, ok := settings["default_domain"]; ok {
		domain := strings.ToLower(strings.TrimSpace(normalizeStringLike(raw)))
		if domain != "" {
			var exists bool
			if err := h.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM domains WHERE lower(domain)=$1 AND is_active=true AND organization_id IS NULL)`, domain).Scan(&exists); err != nil {
				return fiber.NewError(500, "无法验证默认域名")
			}
			if !exists {
				return fiber.NewError(400, "默认域名必须是已启用的平台域名")
			}
		}
	}

	_, tlsEnabledSet := settings["tls_enabled"]
	_, tlsCertSet := settings["tls_cert_pem"]
	_, tlsKeySet := settings["tls_cert_key"]
	if tlsEnabledSet || tlsCertSet || tlsKeySet {
		enabled := getAdminBoolSetting(h.db, "tls_enabled", false)
		certPEM := getAdminStringSetting(h.db, "tls_cert_pem", "")
		keyPEM := getAdminStringSetting(h.db, "tls_cert_key", "")
		if raw, ok := settings["tls_enabled"]; ok {
			enabled = normalizeBoolLike(raw)
		}
		if raw, ok := settings["tls_cert_pem"]; ok {
			certPEM = strings.TrimSpace(normalizeStringLike(raw))
		}
		if raw, ok := settings["tls_cert_key"]; ok && strings.TrimSpace(normalizeStringLike(raw)) != "" {
			keyPEM = strings.TrimSpace(normalizeStringLike(raw))
		}
		if enabled {
			if certPEM == "" || keyPEM == "" {
				return fiber.NewError(400, "启用 TLS 前必须同时配置证书和私钥")
			}
			if _, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM)); err != nil {
				return fiber.NewError(400, "TLS 证书或私钥无效、不匹配")
			}
		}
	}

	systemSMTPTouched := false
	for key := range settings {
		if strings.HasPrefix(key, "system_smtp_") || key == "system_mail_from" {
			systemSMTPTouched = true
			break
		}
	}
	_, emailVerificationTouched := settings["email_verification_enabled"]
	if systemSMTPTouched || emailVerificationTouched {
		verificationEnabled := getAdminBoolSetting(h.db, "email_verification_enabled", true)
		if raw, ok := settings["email_verification_enabled"]; ok {
			verificationEnabled = normalizeBoolLike(raw)
		}
		cfg, err := mailer.LoadSMTPConfig(ctx, h.db)
		if err != nil {
			return fiber.NewError(500, "无法读取系统 SMTP 配置")
		}
		from := getAdminStringSetting(h.db, "system_mail_from", "")
		cfg, from = applySystemSMTPAdminSettings(cfg, from, settings)
		if err := validateSystemMailCandidate(verificationEnabled, cfg, from); err != nil {
			return err
		}
	}

	antispamTouched := false
	for key := range settings {
		if strings.HasPrefix(key, "antispam_") {
			antispamTouched = true
			break
		}
	}
	if antispamTouched {
		enabled := getAdminBoolSetting(h.db, "antispam_enabled", true)
		rspamdURL := getAdminStringSetting(h.db, "antispam_rspamd_url", "http://rspamd:11333")
		if raw, ok := settings["antispam_enabled"]; ok {
			enabled = normalizeBoolLike(raw)
		}
		if raw, ok := settings["antispam_rspamd_url"]; ok {
			rspamdURL = strings.TrimSpace(normalizeStringLike(raw))
		}
		if err := validateAntispamCandidate(enabled, rspamdURL); err != nil {
			return err
		}
		junkScore := normalizeFloatLike(getAdminStringSetting(h.db, "antispam_junk_score", "6"))
		rejectScore := normalizeFloatLike(getAdminStringSetting(h.db, "antispam_reject_score", "15"))
		if raw, ok := settings["antispam_junk_score"]; ok {
			junkScore = normalizeFloatLike(raw)
		}
		if raw, ok := settings["antispam_reject_score"]; ok {
			rejectScore = normalizeFloatLike(raw)
		}
		if rejectScore < junkScore {
			return fiber.NewError(400, "反垃圾隔离分数不能低于垃圾箱分数")
		}
	}

	attachmentTouched := false
	for key := range settings {
		if strings.HasPrefix(key, "attachment_") {
			attachmentTouched = true
			break
		}
	}
	if attachmentTouched {
		cfg := storage.LoadAttachmentConfig(ctx, h.db)
		if raw, ok := settings["attachment_storage_driver"]; ok {
			cfg.Driver = strings.ToLower(strings.TrimSpace(normalizeStringLike(raw)))
		}
		if raw, ok := settings["attachment_s3_endpoint"]; ok {
			cfg.Endpoint = strings.TrimSpace(normalizeStringLike(raw))
		}
		if raw, ok := settings["attachment_s3_region"]; ok {
			cfg.Region = strings.TrimSpace(normalizeStringLike(raw))
		}
		if raw, ok := settings["attachment_s3_bucket"]; ok {
			cfg.Bucket = strings.TrimSpace(normalizeStringLike(raw))
		}
		if raw, ok := settings["attachment_s3_access_key_id"]; ok && strings.TrimSpace(normalizeStringLike(raw)) != "" {
			cfg.AccessKeyID = strings.TrimSpace(normalizeStringLike(raw))
		}
		if raw, ok := settings["attachment_s3_secret_access_key"]; ok && strings.TrimSpace(normalizeStringLike(raw)) != "" {
			cfg.SecretKey = strings.TrimSpace(normalizeStringLike(raw))
		}
		if raw, ok := settings["attachment_s3_prefix"]; ok {
			cfg.Prefix = strings.TrimSpace(normalizeStringLike(raw))
		}
		if cfg.Driver != "local" {
			if _, err := storage.NewS3Store(cfg); err != nil {
				return fiber.NewError(400, "对象存储配置不完整或地址无效")
			}
		}
	}
	return nil
}

func normalizeAttachmentDriverName(value string) string {
	driver := strings.ToLower(strings.TrimSpace(value))
	if driver == "" {
		return "local"
	}
	return driver
}

func isObjectAttachmentDriver(driver string) bool {
	switch normalizeAttachmentDriverName(driver) {
	case "s3", "b2", "backblaze":
		return true
	default:
		return false
	}
}

// guardAttachmentDriverSwitch serializes a storage-driver change with
// attachment inserts. Existing object keys are meaningful only to the driver
// under which they were written, so the administrator must migrate them before
// changing drivers.
func guardAttachmentDriverSwitch(ctx context.Context, tx pgx.Tx, fallbackCurrent, requested string) error {
	current := normalizeAttachmentDriverName(fallbackCurrent)
	var stored string
	err := tx.QueryRow(ctx, `
		SELECT COALESCE(value #>> '{}', '')
		FROM settings
		WHERE key='attachment_storage_driver'
		FOR UPDATE
	`).Scan(&stored)
	if err == nil {
		current = normalizeAttachmentDriverName(stored)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(500, "无法检查当前附件存储驱动")
	}
	next := normalizeAttachmentDriverName(requested)
	if current == next {
		return nil
	}

	// SHARE conflicts with the ROW EXCLUSIVE lock taken by INSERT/UPDATE/DELETE,
	// closing the gap between this existence check and the settings commit.
	if _, err := tx.Exec(ctx, `LOCK TABLE attachments IN SHARE MODE`); err != nil {
		return fiber.NewError(500, "无法锁定附件数据进行存储驱动检查")
	}
	var hasStoredAttachments bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM attachments
			WHERE COALESCE(BTRIM(storage_path), '') <> ''
		)
	`).Scan(&hasStoredAttachments); err != nil {
		return fiber.NewError(500, "无法检查现有附件")
	}
	if hasStoredAttachments {
		return fiber.NewError(409, "检测到已有附件；请先完成附件迁移并清理旧存储记录，再切换存储驱动")
	}
	return nil
}

func applySystemSMTPAdminSettings(cfg mailer.SMTPConfig, from string, settings map[string]interface{}) (mailer.SMTPConfig, string) {
	if raw, ok := settings["system_smtp_enabled"]; ok {
		cfg.Enabled = normalizeBoolLike(raw)
	}
	if raw, ok := settings["system_smtp_host"]; ok {
		cfg.Host = strings.TrimSpace(normalizeStringLike(raw))
	}
	if raw, ok := settings["system_smtp_port"]; ok {
		cfg.Port = normalizeIntLike(raw)
	}
	if raw, ok := settings["system_smtp_security"]; ok {
		cfg.Security = strings.ToLower(strings.TrimSpace(normalizeStringLike(raw)))
	}
	if raw, ok := settings["system_smtp_username"]; ok {
		cfg.Username = strings.TrimSpace(normalizeStringLike(raw))
	}
	// The admin API never returns a secret. An empty password in an update
	// therefore means "keep the stored password", matching the persistence
	// logic in AdminUpdateSettings.
	if raw, ok := settings["system_smtp_password"]; ok {
		if password := strings.TrimSpace(normalizeStringLike(raw)); password != "" {
			cfg.Password = password
		}
	}
	if raw, ok := settings["system_mail_from"]; ok {
		from = strings.TrimSpace(normalizeStringLike(raw))
	}
	return cfg, from
}

func applySystemMailBrandAdminSettings(brand mailer.Brand, settings map[string]interface{}) mailer.Brand {
	brandFallback := brand.Name
	if raw, ok := settings["brand_name"]; ok {
		brandFallback = strings.TrimSpace(normalizeStringLike(raw))
		if brandFallback == "" {
			brandFallback = "草丛 Mail"
		}
	}
	if raw, ok := settings["system_mail_from_name"]; ok {
		brand.Name = strings.TrimSpace(normalizeStringLike(raw))
		if brand.Name == "" {
			brand.Name = brandFallback
		}
	}
	if raw, ok := settings["system_mail_from"]; ok {
		brand.From = strings.TrimSpace(normalizeStringLike(raw))
	}
	if raw, ok := settings["brand_site_url"]; ok {
		brand.SiteURL = strings.TrimSpace(normalizeStringLike(raw))
	}
	return brand
}

func validateSystemMailCandidate(verificationEnabled bool, cfg mailer.SMTPConfig, from string) error {
	if !cfg.Enabled {
		if verificationEnabled {
			return fiber.NewError(400, "启用邮箱验证前必须先启用并完整配置系统 SMTP")
		}
		return nil
	}
	if err := mailer.ValidateSMTPConfig(cfg); err != nil {
		return fiber.NewError(400, "启用系统 SMTP 前必须完整填写有效的主机、端口、加密方式、用户名和密码")
	}
	from = strings.TrimSpace(from)
	parsed, err := netmail.ParseAddress(from)
	if err != nil || parsed.Address != from || len(from) > 254 {
		return fiber.NewError(400, "启用系统 SMTP 前必须填写有效的系统发件人地址")
	}
	return nil
}

func validateAntispamCandidate(enabled bool, rspamdURL string) error {
	if !enabled {
		return nil
	}
	if err := antispam.ValidateRspamdURL(rspamdURL); err != nil {
		return fiber.NewError(400, "启用反垃圾前必须填写有效的 HTTP/HTTPS Rspamd 地址")
	}
	return nil
}

func strictAdminInt(raw interface{}) (int, bool) {
	switch value := raw.(type) {
	case int:
		return value, true
	case int32:
		return int(value), true
	case int64:
		return int(value), true
	case float64:
		if value != float64(int(value)) {
			return 0, false
		}
		return int(value), true
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(unwrapJSONString(value)))
		return parsed, err == nil
	default:
		return 0, false
	}
}

func strictAdminBool(raw interface{}) (bool, bool) {
	switch value := raw.(type) {
	case bool:
		return value, true
	case string:
		parsed, err := strconv.ParseBool(strings.TrimSpace(unwrapJSONString(value)))
		return parsed, err == nil
	default:
		return false, false
	}
}

func strictAdminFloat(raw interface{}) (float64, bool) {
	var value float64
	switch typed := raw.(type) {
	case int:
		value = float64(typed)
	case int32:
		value = float64(typed)
	case int64:
		value = float64(typed)
	case float32:
		value = float64(typed)
	case float64:
		value = typed
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(unwrapJSONString(typed)), 64)
		if err != nil {
			return 0, false
		}
		value = parsed
	default:
		return 0, false
	}
	return value, !math.IsNaN(value) && !math.IsInf(value, 0)
}

func applyTurnstileAdminSettings(cfg turnstile.Config, settings map[string]interface{}) turnstile.Config {
	if raw, ok := settings["turnstile_enabled"]; ok {
		value := strings.TrimSpace(fmt.Sprint(raw))
		cfg.Enabled = strings.EqualFold(value, "true") || value == "1"
	}
	if raw, ok := settings["turnstile_site_key"]; ok {
		if raw == nil {
			cfg.SiteKey = ""
		} else {
			cfg.SiteKey = strings.TrimSpace(fmt.Sprint(raw))
		}
	}
	// A blank secret means “keep the stored secret”. The admin endpoint never
	// returns the secret itself, so this lets an admin edit other settings
	// without having to paste the secret again.
	if raw, ok := settings["turnstile_secret_key"]; ok && raw != nil {
		if value := strings.TrimSpace(fmt.Sprint(raw)); value != "" {
			cfg.SecretKey = value
		}
	}
	return cfg
}

func touchesTurnstileSettings(settings map[string]interface{}) bool {
	for _, key := range []string{"turnstile_enabled", "turnstile_site_key", "turnstile_secret_key"} {
		if _, ok := settings[key]; ok {
			return true
		}
	}
	return false
}

func adminSettingJSONChanged(ctx context.Context, db *pgxpool.Pool, key string, next string) bool {
	var current string
	if err := db.QueryRow(ctx, `SELECT value::text FROM settings WHERE key=$1`, key).Scan(&current); err != nil {
		return true
	}
	return strings.TrimSpace(current) != strings.TrimSpace(next)
}

func isSensitiveAdminSetting(key string) bool {
	return settingsecret.IsSensitive(key)
}

func isAllowedAdminSetting(key string) bool {
	if strings.HasPrefix(key, "user_auto_reply:") {
		return true
	}
	switch key {
	case "registration_enabled", "tls_enabled", "send_requires_approval",
		"cleanup_days", "default_quota_storage_mb", "default_quota_mailboxes", "default_quota_send_per_day",
		"imap_rate_limit_per_minute", "pop3_rate_limit_per_minute", "mailbox_cooldown_threshold",
		"default_domain", "mail_server_hostname", "tls_cert_pem", "tls_cert_key",
		"default_image_host_api_url", "default_image_host_api_key", "default_image_host_strategy_id",
		"attachment_storage_driver", "attachment_s3_endpoint", "attachment_s3_region", "attachment_s3_bucket",
		"attachment_s3_access_key_id", "attachment_s3_secret_access_key", "attachment_s3_prefix", "attachment_retention_days",
		"antispam_enabled", "antispam_rspamd_url", "antispam_junk_score", "antispam_reject_score", "antispam_reject_enabled",
		"antispam_sender_whitelist", "antispam_sender_blacklist",
		"telegram_bot_token", "sys_blacklists", "quota_level_templates", "external_level_policy",
		"org_create_min_level", "org_max_per_user", "org_grace_days", "org_retention_days", "email_cost_points", "transfer_cost_points",
		"email_verification_enabled", "email_code_ttl_minutes", "email_code_resend_seconds", "email_code_daily_limit",
		"registration_ip_hourly_limit", "registration_ip_daily_limit",
		"system_smtp_enabled", "system_smtp_host", "system_smtp_port", "system_smtp_security", "system_smtp_username", "system_smtp_password",
		"system_mail_from", "system_mail_from_name", "brand_name", "brand_site_url", "brand_logo_url", "org_branding_enabled",
		"nodeloc_payment_id", "nodeloc_payment_token", "nodeloc_payment_secret", "nodeloc_payment_base",
		"epay_enabled", "epay_api_url", "epay_pid", "epay_key", "epay_pay_types",
		"bepusdt_enabled", "bepusdt_api_url", "bepusdt_token",
		"turnstile_enabled", "turnstile_site_key", "turnstile_secret_key":
		return true
	default:
		return false
	}
}

// normalizeSendProvider accepts only values implemented by the outbound
// sender. An empty value remains compatible with older SMTP clients, while a
// misspelling is rejected instead of silently changing the delivery method.
func normalizeSendProvider(p string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "", "smtp":
		return "smtp", true
	case "sendflare":
		return "sendflare", true
	default:
		return "", false
	}
}

func (h *UserHandler) AdminListSendChannels(c *fiber.Ctx) error {
	rows, err := h.db.Query(context.Background(), `
		SELECT id, name, COALESCE(provider, 'smtp'), host, port, COALESCE(username, ''), COALESCE(password, '') <> '', COALESCE(from_domain, ''),
		       COALESCE(priority, 0), COALESCE(hourly_limit, 100), COALESCE(hourly_sent, 0), hour_reset_at,
		       COALESCE(daily_limit, 0), COALESCE(daily_sent, 0),
		       COALESCE(is_enabled, true), COALESCE(failure_count, 0), disabled_at, created_at
		FROM send_channels
		WHERE organization_id IS NULL
		ORDER BY priority DESC, created_at ASC
	`)
	if err != nil {
		return fiber.NewError(500, "failed to load send channels")
	}
	defer rows.Close()

	channels := []fiber.Map{}
	for rows.Next() {
		var (
			id, name, provider, host, username, fromDomain string
			port, priority, hourlyLimit, hourlySent        int
			dailyLimit, dailySent                          int
			isEnabled, hasPassword                         bool
			failureCount                                   int
			hourResetAt, createdAt                         time.Time
			disabledAt                                     *time.Time
		)
		if err := rows.Scan(
			&id, &name, &provider, &host, &port, &username, &hasPassword, &fromDomain,
			&priority, &hourlyLimit, &hourlySent, &hourResetAt,
			&dailyLimit, &dailySent, &isEnabled,
			&failureCount, &disabledAt, &createdAt,
		); err != nil {
			return fiber.NewError(500, "failed to read send channel")
		}
		channels = append(channels, fiber.Map{
			"id":            id,
			"name":          name,
			"provider":      provider,
			"host":          host,
			"port":          port,
			"username":      username,
			"has_password":  hasPassword,
			"from_domain":   fromDomain,
			"priority":      priority,
			"hourly_limit":  hourlyLimit,
			"hourly_sent":   hourlySent,
			"hour_reset_at": hourResetAt,
			"daily_limit":   dailyLimit,
			"daily_sent":    dailySent,
			"is_enabled":    isEnabled,
			"failure_count": failureCount,
			"disabled_at":   disabledAt,
			"created_at":    createdAt,
		})
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to load send channels")
	}
	return c.JSON(channels)
}

func (h *UserHandler) AdminCreateSendChannel(c *fiber.Ctx) error {
	var req struct {
		Name        string `json:"name"`
		Provider    string `json:"provider"`
		Host        string `json:"host"`
		Port        int    `json:"port"`
		Username    string `json:"username"`
		Password    string `json:"password"`
		FromDomain  string `json:"from_domain"`
		Priority    int    `json:"priority"`
		HourlyLimit int    `json:"hourly_limit"`
		DailyLimit  int    `json:"daily_limit"`
		IsEnabled   bool   `json:"is_enabled"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	req.Name = strings.TrimSpace(req.Name)
	provider, validProvider := normalizeSendProvider(req.Provider)
	if !validProvider {
		return fiber.NewError(400, "unsupported send channel provider")
	}
	req.Provider = provider
	req.Host = strings.TrimSpace(req.Host)
	req.Username = strings.TrimSpace(req.Username)
	req.Password = strings.TrimSpace(req.Password)
	req.FromDomain = strings.TrimSpace(strings.ToLower(req.FromDomain))
	if req.Name == "" || req.Host == "" {
		return fiber.NewError(400, "name and host are required")
	}
	if len(req.Name) > 100 || len(req.Host) > 253 || len(req.Username) > 320 || len(req.Password) > 4000 || len(req.FromDomain) > 253 {
		return fiber.NewError(400, "send channel field is too long")
	}
	if net.ParseIP(req.Host) == nil && !validDNSHostname(strings.TrimSuffix(strings.ToLower(req.Host), ".")) {
		return fiber.NewError(400, "send channel host is invalid")
	}
	if req.FromDomain != "" && !validDNSHostname(req.FromDomain) {
		return fiber.NewError(400, "send channel domain is invalid")
	}
	if req.Port <= 0 || req.Port > 65535 {
		return fiber.NewError(400, "send channel port must be between 1 and 65535")
	}
	// Exactly zero means unlimited. Negative values are rejected so a typo
	// cannot accidentally remove a provider quota.
	if req.HourlyLimit < 0 || req.DailyLimit < 0 || req.HourlyLimit > 10000000 || req.DailyLimit > 100000000 || req.Priority < -1000000 || req.Priority > 1000000 {
		return fiber.NewError(400, "send channel limit is out of range")
	}

	var id string
	encPwd, encErr := cryptu.EncryptString(req.Password)
	if encErr != nil {
		return fiber.NewError(500, "failed to encrypt password")
	}
	err := h.db.QueryRow(c.Context(), `
		INSERT INTO send_channels (name, provider, host, port, username, password, from_domain, priority, hourly_limit, daily_limit, is_enabled)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		RETURNING id::text
	`, req.Name, req.Provider, req.Host, req.Port, req.Username, encPwd, req.FromDomain, req.Priority, req.HourlyLimit, req.DailyLimit, req.IsEnabled).Scan(&id)
	if err != nil {
		return fiber.NewError(500, "failed to create send channel")
	}
	writeAdminAudit(c, h.db, "admin_create_send_channel", "send_channel", id, fiber.Map{
		"name": req.Name, "provider": req.Provider, "host": req.Host, "is_enabled": req.IsEnabled,
	})
	return c.Status(201).JSON(fiber.Map{"id": id})
}

func (h *UserHandler) AdminUpdateSendChannel(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid send channel id")
	}
	var req struct {
		Name        string `json:"name"`
		Provider    string `json:"provider"`
		Host        string `json:"host"`
		Port        int    `json:"port"`
		Username    string `json:"username"`
		Password    string `json:"password"`
		FromDomain  string `json:"from_domain"`
		Priority    int    `json:"priority"`
		HourlyLimit int    `json:"hourly_limit"`
		DailyLimit  int    `json:"daily_limit"`
		IsEnabled   bool   `json:"is_enabled"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	req.Name = strings.TrimSpace(req.Name)
	provider, validProvider := normalizeSendProvider(req.Provider)
	if !validProvider {
		return fiber.NewError(400, "unsupported send channel provider")
	}
	req.Provider = provider
	req.Host = strings.TrimSpace(req.Host)
	req.Username = strings.TrimSpace(req.Username)
	req.Password = strings.TrimSpace(req.Password)
	req.FromDomain = strings.TrimSpace(strings.ToLower(req.FromDomain))
	if req.Name == "" || req.Host == "" {
		return fiber.NewError(400, "name and host are required")
	}
	if len(req.Name) > 100 || len(req.Host) > 253 || len(req.Username) > 320 || len(req.Password) > 4000 || len(req.FromDomain) > 253 {
		return fiber.NewError(400, "send channel field is too long")
	}
	if net.ParseIP(req.Host) == nil && !validDNSHostname(strings.TrimSuffix(strings.ToLower(req.Host), ".")) {
		return fiber.NewError(400, "send channel host is invalid")
	}
	if req.FromDomain != "" && !validDNSHostname(req.FromDomain) {
		return fiber.NewError(400, "send channel domain is invalid")
	}
	if req.Port <= 0 || req.Port > 65535 {
		return fiber.NewError(400, "send channel port must be between 1 and 65535")
	}
	if req.HourlyLimit < 0 || req.DailyLimit < 0 || req.HourlyLimit > 10000000 || req.DailyLimit > 100000000 || req.Priority < -1000000 || req.Priority > 1000000 {
		return fiber.NewError(400, "send channel limit is out of range")
	}

	encPwd := req.Password
	if encPwd != "" {
		if v, err := cryptu.EncryptString(encPwd); err != nil {
			return fiber.NewError(500, "failed to encrypt password")
		} else {
			encPwd = v
		}
	}
	result, err := h.db.Exec(c.Context(), `
		UPDATE send_channels
		SET name=$1, provider=$11, host=$2, port=$3, username=$4,
		    password=CASE WHEN $5 = '' THEN password ELSE $5 END,
		    from_domain=$6,
		    priority=$7, hourly_limit=$8, daily_limit=$12, is_enabled=$9,
		    disabled_at=CASE WHEN $9 THEN NULL ELSE COALESCE(disabled_at, NOW()) END
		WHERE id=$10
	`, req.Name, req.Host, req.Port, req.Username, encPwd, req.FromDomain, req.Priority, req.HourlyLimit, req.IsEnabled, id, req.Provider, req.DailyLimit)
	if err != nil {
		return fiber.NewError(500, "failed to update send channel")
	}
	if result.RowsAffected() == 0 {
		return fiber.NewError(404, "send channel not found")
	}
	writeAdminAudit(c, h.db, "admin_update_send_channel", "send_channel", id, fiber.Map{
		"name": req.Name, "provider": req.Provider, "host": req.Host, "is_enabled": req.IsEnabled,
		"password_changed": req.Password != "",
	})
	return c.JSON(fiber.Map{"message": "updated"})
}

func (h *UserHandler) AdminDeleteSendChannel(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid send channel id")
	}
	result, err := h.db.Exec(c.Context(), `DELETE FROM send_channels WHERE id=$1`, id)
	if err != nil {
		return fiber.NewError(500, "failed to delete send channel")
	}
	if result.RowsAffected() == 0 {
		return fiber.NewError(404, "send channel not found")
	}
	writeAdminAudit(c, h.db, "admin_delete_send_channel", "send_channel", id, nil)
	return c.JSON(fiber.Map{"message": "deleted"})
}

// --- Global Dashboard API ---
func (h *UserHandler) AdminGetDashboard(c *fiber.Ctx) error {
	ctx := c.Context()
	loadInt := func(destination *int, query string) error {
		return h.db.QueryRow(ctx, query).Scan(destination)
	}

	var totalUsers, totalMailboxes, totalDomains int
	for _, item := range []struct {
		destination *int
		query       string
	}{
		{&totalUsers, "SELECT count(*) FROM users"},
		{&totalMailboxes, "SELECT count(*) FROM mailboxes"},
		{&totalDomains, "SELECT count(*) FROM domains"},
	} {
		if err := loadInt(item.destination, item.query); err != nil {
			return fiber.NewError(500, "failed to load dashboard totals")
		}
	}

	var mailsToday, mailsSpam, mailsFailed, mailsDeleted int
	var mailsSentToday int
	for _, item := range []struct {
		destination *int
		query       string
	}{
		{&mailsToday, "SELECT count(*) FROM mails WHERE received_at >= CURRENT_DATE"},
		{&mailsSpam, "SELECT count(*) FROM mails WHERE received_at >= CURRENT_DATE AND is_junk=true"},
		{&mailsDeleted, "SELECT count(*) FROM mails WHERE received_at >= CURRENT_DATE AND is_deleted=true"},
		{&mailsFailed, "SELECT count(*) FROM send_logs WHERE created_at >= CURRENT_DATE AND status='failed'"},
		{&mailsSentToday, "SELECT count(*) FROM mails WHERE is_sent=true AND COALESCE(sent_at, received_at) >= CURRENT_DATE"},
	} {
		if err := loadInt(item.destination, item.query); err != nil {
			return fiber.NewError(500, "failed to load dashboard mail statistics")
		}
	}

	var totalStorageBytes int64
	if err := h.db.QueryRow(ctx, `
		SELECT COALESCE((SELECT SUM(size_bytes) FROM mails), 0)
		     + COALESCE((SELECT SUM(size_bytes) FROM attachments), 0)
		     + COALESCE((SELECT SUM(raw_size) FROM blocked_mails), 0)
		     + COALESCE((SELECT SUM(amount_bytes) FROM storage_quota_reservations WHERE expires_at > NOW()), 0)
	`).Scan(&totalStorageBytes); err != nil {
		return fiber.NewError(500, "failed to load dashboard storage usage")
	}

	// Send channels.
	var chTotal, chEnabled, chFailing, chHourlySent, chOrg int
	for _, item := range []struct {
		destination *int
		query       string
	}{
		{&chTotal, "SELECT count(*) FROM send_channels"},
		{&chEnabled, "SELECT count(*) FROM send_channels WHERE COALESCE(is_enabled,true)=true AND disabled_at IS NULL"},
		{&chFailing, "SELECT count(*) FROM send_channels WHERE COALESCE(failure_count,0)>0"},
		{&chHourlySent, "SELECT COALESCE(SUM(hourly_sent),0) FROM send_channels"},
		{&chOrg, "SELECT count(*) FROM send_channels WHERE organization_id IS NOT NULL"},
	} {
		if err := loadInt(item.destination, item.query); err != nil {
			return fiber.NewError(500, "failed to load dashboard send-channel statistics")
		}
	}

	// Energy (points) wallet.
	var energyBalance, energyPointsSold, energyTopups, energyChargedToday int
	for _, item := range []struct {
		destination *int
		query       string
	}{
		{&energyBalance, "SELECT COALESCE(SUM(points_balance),0) FROM users"},
		{&energyPointsSold, "SELECT COALESCE(SUM(amount_points),0) FROM wallet_topups WHERE status='completed'"},
		{&energyTopups, "SELECT count(*) FROM wallet_topups WHERE status='completed'"},
		{&energyChargedToday, "SELECT COALESCE(SUM(-delta),0) FROM points_ledger WHERE type IN ('send_charge', 'transfer_charge') AND created_at >= CURRENT_DATE"},
	} {
		if err := loadInt(item.destination, item.query); err != nil {
			return fiber.NewError(500, "failed to load dashboard energy statistics")
		}
	}
	energyCost := getAdminIntSetting(h.db, "email_cost_points", 0)

	// Enterprise organizations.
	var orgsTotal, orgsActive, orgMailboxes, orgSubsActive, orgMembersActive, plansActive int
	for _, item := range []struct {
		destination *int
		query       string
	}{
		{&orgsTotal, "SELECT count(*) FROM organizations"},
		{&orgsActive, "SELECT count(*) FROM organizations WHERE status='active'"},
		{&orgMailboxes, "SELECT count(*) FROM mailboxes WHERE organization_id IS NOT NULL"},
		{&orgSubsActive, "SELECT count(*) FROM subscriptions WHERE org_id IS NOT NULL AND status IN ('active','grace')"},
		{&orgMembersActive, "SELECT count(*) FROM org_members WHERE status='active'"},
		{&plansActive, "SELECT count(*) FROM plans WHERE COALESCE(is_active,true)=true"},
	} {
		if err := loadInt(item.destination, item.query); err != nil {
			return fiber.NewError(500, "failed to load dashboard organization statistics")
		}
	}

	// Today's top 10 senders (by successful sends, with failures for context).
	type senderStat struct {
		Address string `json:"address"`
		Sent    int    `json:"sent"`
		Failed  int    `json:"failed"`
	}
	topSenders := []senderStat{}
	rows, err := h.db.Query(ctx, `
		SELECT COALESCE(from_addr, '') AS addr,
		       count(*) FILTER (WHERE status = 'sent')   AS sent,
		       count(*) FILTER (WHERE status = 'failed') AS failed
		FROM send_logs
		WHERE created_at >= CURRENT_DATE AND COALESCE(from_addr, '') <> ''
		GROUP BY from_addr
		ORDER BY count(*) FILTER (WHERE status = 'sent') DESC, count(*) DESC
		LIMIT 10
	`)
	if err != nil {
		return fiber.NewError(500, "failed to load dashboard sender statistics")
	}
	for rows.Next() {
		var s senderStat
		if err := rows.Scan(&s.Address, &s.Sent, &s.Failed); err != nil {
			rows.Close()
			return fiber.NewError(500, "failed to read dashboard sender statistics")
		}
		topSenders = append(topSenders, s)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fiber.NewError(500, "failed to load dashboard sender statistics")
	}
	rows.Close()

	// Memory & Routine Runtime stats
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	return c.JSON(fiber.Map{
		"top_senders_today": topSenders,
		"users_count":       totalUsers,
		"mailboxes_count":   totalMailboxes,
		"domains_count":     totalDomains,
		"mails_today":       mailsToday,
		"mails_sent_today":  mailsSentToday,
		"mails_failed":      mailsFailed,
		"mails_spam":        mailsSpam,
		"mails_deleted":     mailsDeleted,
		"storage_used":      totalStorageBytes,
		"sys_goroutines":    runtime.NumGoroutine(),
		"sys_mem_alloc_mb":  m.Alloc / 1024 / 1024,
		"sys_mem_sys_mb":    m.Sys / 1024 / 1024,

		// Send channels
		"channels_total":       chTotal,
		"channels_enabled":     chEnabled,
		"channels_failing":     chFailing,
		"channels_hourly_sent": chHourlySent,
		"channels_org":         chOrg,

		// Energy (points) wallet
		"energy_cost_per_email": energyCost,
		"energy_total_balance":  energyBalance,
		"energy_points_sold":    energyPointsSold,
		"energy_topups":         energyTopups,
		"energy_charged_today":  energyChargedToday,

		// Enterprise organizations
		"orgs_total":         orgsTotal,
		"orgs_active":        orgsActive,
		"org_mailboxes":      orgMailboxes,
		"org_subs_active":    orgSubsActive,
		"org_members_active": orgMembersActive,
		"plans_active":       plansActive,
	})
}

// --- Mail Flow Center API ---
// mailFlowRecord is one row in the admin "邮件流转" view. For normal records it
// describes a mail; for failed outbound sends (status == "failed") the mail no
// longer exists, so the row is reconstructed from send_logs and Message/Attempt
// carry the failure reason and retry count.
type mailFlowRecord struct {
	ID           string    `json:"id"`
	OwnerAddress string    `json:"owner_address"`
	FromAddr     string    `json:"from_addr"`
	FromName     string    `json:"from_name"`
	ToAddrs      []string  `json:"to_addrs"`
	Subject      string    `json:"subject"`
	SizeBytes    int64     `json:"size_bytes"`
	IsSent       bool      `json:"is_sent"`
	IsDeleted    bool      `json:"is_deleted"`
	IsJunk       bool      `json:"is_junk"`
	ReceivedAt   time.Time `json:"received_at"`
	Channel      string    `json:"channel"`
	Status       string    `json:"status"`
	Message      string    `json:"message"`
	Attempt      int       `json:"attempt"`
}

// adminGetFailedSends lists failed outbound deliveries from send_logs. Failed
// sends are discarded from the mails table (mail_id is null), so they are not
// reachable through the normal mails-based flow query.
func (h *UserHandler) adminGetFailedSends(c *fiber.Ctx, limit int) error {
	args := []interface{}{}
	conditions := []string{"sl.status = 'failed'"}

	if q := strings.TrimSpace(queryValue(c, "q")); q != "" {
		if len([]rune(q)) > 256 {
			return fiber.NewError(400, "search query is too long")
		}
		args = append(args, "%"+strings.ToLower(q)+"%")
		conditions = append(conditions, fmt.Sprintf(`(
			LOWER(COALESCE(sl.from_addr, '')) LIKE $%d OR
			LOWER(COALESCE(sl.to_addr, '')) LIKE $%d OR
			LOWER(COALESCE(sl.message, '')) LIKE $%d
		)`, len(args), len(args), len(args)))
	}

	dateFromRaw := queryValue(c, "date_from")
	if dateFrom, ok := parseQueryDateStart(dateFromRaw); ok {
		args = append(args, dateFrom)
		conditions = append(conditions, fmt.Sprintf("sl.created_at >= $%d", len(args)))
	} else if strings.TrimSpace(dateFromRaw) != "" {
		return fiber.NewError(400, "invalid date_from")
	}

	dateToRaw := queryValue(c, "date_to")
	if dateTo, ok := parseQueryDateEnd(dateToRaw); ok {
		args = append(args, dateTo)
		conditions = append(conditions, fmt.Sprintf("sl.created_at < $%d", len(args)))
	} else if strings.TrimSpace(dateToRaw) != "" {
		return fiber.NewError(400, "invalid date_to")
	}

	args = append(args, limit)
	rows, err := h.db.Query(c.Context(), fmt.Sprintf(`
		SELECT
			sl.id::text,
			COALESCE(sl.from_addr, ''),
			COALESCE(sl.to_addr, ''),
			COALESCE(sl.message, ''),
			COALESCE(sl.attempt, 1),
			COALESCE(sl.created_at, NOW()),
			(SELECT sc.name FROM send_channels sc WHERE sc.id = sl.channel_id) AS channel_name
		FROM send_logs sl
		WHERE %s
		ORDER BY sl.created_at DESC LIMIT $%d
	`, strings.Join(conditions, " AND "), len(args)), args...)
	if err != nil {
		return fiber.NewError(500, "failed to load failed sends")
	}
	defer rows.Close()

	flows := []mailFlowRecord{}
	for rows.Next() {
		var (
			id, from, to, message string
			attempt               int
			createdAt             time.Time
			channelName           *string
		)
		if err := rows.Scan(&id, &from, &to, &message, &attempt, &createdAt, &channelName); err != nil {
			return fiber.NewError(500, "failed to read failed sends")
		}
		f := mailFlowRecord{
			ID:           id,
			OwnerAddress: from,
			FromAddr:     from,
			ToAddrs:      []string{to},
			IsSent:       true,
			ReceivedAt:   createdAt,
			Status:       "failed",
			Message:      message,
			Attempt:      attempt,
		}
		if channelName != nil && strings.TrimSpace(*channelName) != "" {
			f.Channel = *channelName
		}
		flows = append(flows, f)
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to load failed sends")
	}
	return c.JSON(flows)
}

func (h *UserHandler) AdminGetMailFlows(c *fiber.Ctx) error {
	limit := parseQueryLimit(c.Query("limit"), 150, 300)

	// Failed sends live only in send_logs (the mail row is discarded), so they
	// need a dedicated query rather than the mails-based one below.
	if strings.TrimSpace(strings.ToLower(queryValue(c, "status"))) == "failed" {
		return h.adminGetFailedSends(c, limit)
	}

	args := []interface{}{}
	conditions := []string{"1=1"}

	if direction := strings.TrimSpace(strings.ToLower(queryValue(c, "direction"))); direction != "" {
		switch direction {
		case "inbound":
			conditions = append(conditions, "m.is_sent = false")
		case "outbound":
			conditions = append(conditions, "m.is_sent = true")
		default:
			return fiber.NewError(400, "invalid mail direction")
		}
	}

	if status := strings.TrimSpace(strings.ToLower(queryValue(c, "status"))); status != "" {
		switch status {
		case "clean":
			conditions = append(conditions, "m.is_deleted = false AND m.is_junk = false")
		case "junk":
			conditions = append(conditions, "m.is_junk = true")
		case "deleted":
			conditions = append(conditions, "m.is_deleted = true")
		default:
			return fiber.NewError(400, "invalid mail status")
		}
	}

	if q := strings.TrimSpace(queryValue(c, "q")); q != "" {
		if len([]rune(q)) > 256 {
			return fiber.NewError(400, "search query is too long")
		}
		args = append(args, "%"+strings.ToLower(q)+"%")
		conditions = append(conditions, fmt.Sprintf(`(
			LOWER(COALESCE(mb.address, '')) LIKE $%d OR
			LOWER(COALESCE(m.from_addr, '')) LIKE $%d OR
			LOWER(COALESCE(m.from_name, '')) LIKE $%d OR
			LOWER(COALESCE(m.subject, '')) LIKE $%d OR
			LOWER(COALESCE(array_to_string(m.to_addrs, ','), '')) LIKE $%d
		)`, len(args), len(args), len(args), len(args), len(args)))
	}

	dateFromRaw := queryValue(c, "date_from")
	if dateFrom, ok := parseQueryDateStart(dateFromRaw); ok {
		args = append(args, dateFrom)
		conditions = append(conditions, fmt.Sprintf("m.received_at >= $%d", len(args)))
	} else if strings.TrimSpace(dateFromRaw) != "" {
		return fiber.NewError(400, "invalid date_from")
	}

	dateToRaw := queryValue(c, "date_to")
	if dateTo, ok := parseQueryDateEnd(dateToRaw); ok {
		args = append(args, dateTo)
		conditions = append(conditions, fmt.Sprintf("m.received_at < $%d", len(args)))
	} else if strings.TrimSpace(dateToRaw) != "" {
		return fiber.NewError(400, "invalid date_to")
	}

	args = append(args, limit)
	rows, err := h.db.Query(c.Context(), fmt.Sprintf(`
		SELECT 
			m.id,
			COALESCE(mb.address, '') as owner_address,
			COALESCE(m.from_addr, ''),
			COALESCE(m.from_name, ''),
			COALESCE(m.to_addrs, ARRAY[]::text[]),
			COALESCE(m.subject, ''),
			COALESCE(m.size_bytes, 0),
			COALESCE(m.is_sent, false),
			COALESCE(m.is_deleted, false),
			COALESCE(m.is_junk, false),
			COALESCE(m.received_at, NOW()),
			(SELECT sc.name FROM send_logs sl JOIN send_channels sc ON sc.id = sl.channel_id
			   WHERE sl.mail_id = m.id AND sl.channel_id IS NOT NULL
			   ORDER BY sl.created_at DESC LIMIT 1) AS channel_name,
			EXISTS(SELECT 1 FROM send_logs sl2 WHERE sl2.mail_id = m.id AND sl2.status = 'sent') AS has_sent_log
		FROM mails m
		JOIN mailboxes mb ON m.mailbox_id = mb.id
		WHERE %s
		ORDER BY m.received_at DESC LIMIT $%d
	`, strings.Join(conditions, " AND "), len(args)), args...)
	if err != nil {
		return fiber.NewError(500, "failed to load mail flows")
	}
	defer rows.Close()

	flows := []mailFlowRecord{}
	for rows.Next() {
		var f mailFlowRecord
		var channelName *string
		var hasSentLog bool
		if err := rows.Scan(&f.ID, &f.OwnerAddress, &f.FromAddr, &f.FromName, &f.ToAddrs, &f.Subject, &f.SizeBytes, &f.IsSent, &f.IsDeleted, &f.IsJunk, &f.ReceivedAt, &channelName, &hasSentLog); err != nil {
			return fiber.NewError(500, "failed to read mail flows")
		}
		// Channel only applies to sent mail: the relay name if recorded, else
		// "直连" (delivered direct-MX), else unknown (left blank).
		if f.IsSent {
			if channelName != nil && strings.TrimSpace(*channelName) != "" {
				f.Channel = *channelName
			} else if hasSentLog {
				f.Channel = "直连"
			}
		}
		flows = append(flows, f)
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to load mail flows")
	}
	return c.JSON(flows)
}

// --- Global Blacklist API ---
func (h *UserHandler) AdminGetBlacklist(c *fiber.Ctx) error {
	var blData string
	err := h.db.QueryRow(c.Context(), "SELECT value FROM settings WHERE key='sys_blacklists'").Scan(&blData)
	if err == pgx.ErrNoRows || strings.TrimSpace(blData) == "" {
		return c.JSON([]interface{}{})
	}
	if err != nil {
		return fiber.NewError(500, "failed to load blacklist")
	}

	var list []map[string]interface{}
	if err := json.Unmarshal([]byte(blData), &list); err != nil {
		return fiber.NewError(500, "stored blacklist is invalid")
	}

	typeFilter := strings.TrimSpace(strings.ToLower(queryValue(c, "type")))
	statusFilter := strings.TrimSpace(strings.ToLower(queryValue(c, "status")))
	q := strings.TrimSpace(strings.ToLower(queryValue(c, "q")))

	filtered := make([]map[string]interface{}, 0, len(list))
	for _, item := range list {
		itemType := strings.ToLower(fmt.Sprintf("%v", item["type"]))
		pattern := strings.ToLower(fmt.Sprintf("%v", item["pattern"]))
		note := strings.ToLower(fmt.Sprintf("%v", item["note"]))
		source := strings.ToLower(fmt.Sprintf("%v", item["source"]))
		expiresAtRaw := strings.TrimSpace(fmt.Sprintf("%v", item["expires_at"]))

		expired := false
		if expiresAtRaw != "" && expiresAtRaw != "<nil>" {
			if expiresAt, err := time.Parse(time.RFC3339, expiresAtRaw); err == nil && time.Now().After(expiresAt) {
				expired = true
			}
		}
		item["expired"] = expired
		if _, ok := item["source"]; !ok {
			item["source"] = ""
		}
		if _, ok := item["expires_at"]; !ok {
			item["expires_at"] = nil
		}

		if typeFilter != "" && itemType != typeFilter {
			continue
		}
		if statusFilter == "active" && expired {
			continue
		}
		if statusFilter == "expired" && !expired {
			continue
		}
		if q != "" && !strings.Contains(pattern, q) && !strings.Contains(note, q) && !strings.Contains(source, q) {
			continue
		}

		filtered = append(filtered, item)
	}

	return c.JSON(filtered)
}

func (h *UserHandler) AdminAddBlacklist(c *fiber.Ctx) error {
	var payload map[string]interface{}
	if err := c.BodyParser(&payload); err != nil {
		return fiber.NewError(400, "invalid body")
	}
	typeValue := strings.TrimSpace(strings.ToLower(fmt.Sprintf("%v", payload["type"])))
	pattern := strings.TrimSpace(fmt.Sprintf("%v", payload["pattern"]))
	note := strings.TrimSpace(fmt.Sprintf("%v", payload["note"]))
	source := strings.TrimSpace(fmt.Sprintf("%v", payload["source"]))
	if source == "<nil>" {
		source = ""
	}
	if typeValue == "" || pattern == "" {
		return fiber.NewError(400, "type and pattern are required")
	}
	if typeValue != "ip" && typeValue != "email" && typeValue != "domain" {
		return fiber.NewError(400, "unsupported blacklist type")
	}
	if len(pattern) > 320 || len(note) > 1000 || len(source) > 200 {
		return fiber.NewError(400, "blacklist field is too long")
	}
	if !validBlacklistPattern(typeValue, pattern) {
		return fiber.NewError(400, "blacklist pattern is invalid")
	}

	var expiresAt interface{}
	expiresAtRaw := strings.TrimSpace(fmt.Sprintf("%v", payload["expires_at"]))
	if expiresAtRaw == "" || expiresAtRaw == "<nil>" {
		expiresAtRaw = strings.TrimSpace(fmt.Sprintf("%v", payload["expiresAt"]))
	}
	if expiresAtRaw != "" && expiresAtRaw != "<nil>" {
		parsed, err := time.Parse(time.RFC3339, expiresAtRaw)
		if err != nil {
			return fiber.NewError(400, "invalid expires_at")
		}
		expiresAt = parsed.UTC().Format(time.RFC3339)
	}

	ctx := c.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "failed to add blacklist")
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('sys_blacklists'))`); err != nil {
		return fiber.NewError(500, "failed to lock blacklist")
	}
	var blData string
	if err := tx.QueryRow(ctx, "SELECT value FROM settings WHERE key='sys_blacklists'").Scan(&blData); err != nil && err != pgx.ErrNoRows {
		return fiber.NewError(500, "failed to load blacklist")
	}
	if strings.TrimSpace(blData) == "" {
		blData = "[]"
	}

	var list []map[string]interface{}
	if err := json.Unmarshal([]byte(blData), &list); err != nil {
		return fiber.NewError(500, "stored blacklist is invalid")
	}
	for _, item := range list {
		if strings.EqualFold(fmt.Sprint(item["type"]), typeValue) && strings.EqualFold(strings.TrimSpace(fmt.Sprint(item["pattern"])), pattern) {
			return fiber.NewError(409, "blacklist rule already exists")
		}
	}

	newID := uuid.New().String()
	list = append(list, map[string]interface{}{
		"id":         newID,
		"type":       typeValue,
		"pattern":    pattern,
		"note":       note,
		"source":     source,
		"expires_at": expiresAt,
		"created_at": time.Now().UTC().Format(time.RFC3339),
	})

	newBlData, err := json.Marshal(list)
	if err != nil {
		return fiber.NewError(500, "failed to encode blacklist")
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO settings (key, value, updated_at) VALUES ('sys_blacklists', $1::jsonb, NOW()) ON CONFLICT (key) DO UPDATE SET value=$1::jsonb, updated_at=NOW()`, string(newBlData)); err != nil {
		return fiber.NewError(500, "failed to save blacklist")
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "failed to save blacklist")
	}

	writeAdminAudit(c, h.db, "admin_add_blacklist", "blacklist", newID, fiber.Map{"type": typeValue, "pattern": pattern})
	return c.JSON(fiber.Map{"message": "blocked added"})
}

func (h *UserHandler) AdminDeleteBlacklist(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid blacklist id")
	}
	ctx := c.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "failed to delete blacklist")
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('sys_blacklists'))`); err != nil {
		return fiber.NewError(500, "failed to lock blacklist")
	}
	var blData string
	if err := tx.QueryRow(ctx, "SELECT value FROM settings WHERE key='sys_blacklists'").Scan(&blData); err != nil {
		if err == pgx.ErrNoRows {
			return fiber.NewError(404, "blacklist rule not found")
		}
		return fiber.NewError(500, "failed to load blacklist")
	}

	var list []map[string]interface{}
	if err := json.Unmarshal([]byte(blData), &list); err != nil {
		return fiber.NewError(500, "stored blacklist is invalid")
	}

	var newList []map[string]interface{}
	found := false
	for _, v := range list {
		if fmt.Sprint(v["id"]) == id {
			found = true
		} else {
			newList = append(newList, v)
		}
	}
	if !found {
		return fiber.NewError(404, "blacklist rule not found")
	}

	if newList == nil {
		newList = []map[string]interface{}{}
	}

	newBlData, err := json.Marshal(newList)
	if err != nil {
		return fiber.NewError(500, "failed to encode blacklist")
	}
	if _, err := tx.Exec(ctx, `UPDATE settings SET value=$1::jsonb, updated_at=NOW() WHERE key='sys_blacklists'`, string(newBlData)); err != nil {
		return fiber.NewError(500, "failed to save blacklist")
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "failed to save blacklist")
	}

	writeAdminAudit(c, h.db, "admin_delete_blacklist", "blacklist", id, nil)
	return c.JSON(fiber.Map{"message": "deleted"})
}

func validBlacklistPattern(kind, pattern string) bool {
	switch kind {
	case "ip":
		if net.ParseIP(pattern) != nil {
			return true
		}
		_, _, err := net.ParseCIDR(pattern)
		return err == nil
	case "domain":
		return validDNSHostname(strings.ToLower(strings.TrimPrefix(pattern, "*.")))
	case "email":
		parts := strings.Split(pattern, "@")
		if len(parts) != 2 || parts[0] == "" {
			return false
		}
		return (parts[0] == "*" || !strings.ContainsAny(parts[0], " <>\t\r\n")) && validDNSHostname(strings.ToLower(parts[1]))
	default:
		return false
	}
}

// ─── Stats ───────────────────────────────────────────────────────────────────

type StatsHandler struct{ db *pgxpool.Pool }

func NewStatsHandler(db *pgxpool.Pool) *StatsHandler { return &StatsHandler{db: db} }

func (h *StatsHandler) Get(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	ctx := c.Context()
	var stats models.Stats

	if err := h.db.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE NOT is_sent AND NOT is_draft) as received,
			COUNT(*) FILTER (WHERE is_sent) as sent,
			COUNT(*) FILTER (WHERE NOT is_read AND NOT is_sent) as unread
		FROM mails m
		JOIN mailboxes mb ON mb.id = m.mailbox_id
		WHERE mb.user_id=$1 AND m.is_deleted=false
	`, userID).Scan(&stats.TotalReceived, &stats.TotalSent, &stats.TotalUnread); err != nil {
		return fiber.NewError(500, "failed to load mail statistics")
	}

	usedBytes, err := userquota.UsedBytes(ctx, h.db, userID)
	if err != nil {
		return fiber.NewError(500, "failed to load storage quota usage")
	}
	stats.UsedBytes = usedBytes
	limits := userquota.Resolve(ctx, h.db, userID)
	if limits.StorageMB > 0 {
		stats.QuotaBytes = int64(limits.StorageMB) * 1024 * 1024
	}

	today := time.Now().Truncate(24 * time.Hour)
	if err := h.db.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE NOT is_sent),
			COUNT(*) FILTER (WHERE is_sent)
		FROM mails m JOIN mailboxes mb ON mb.id=m.mailbox_id
		WHERE mb.user_id=$1 AND m.received_at >= $2
	`, userID, today).Scan(&stats.TodayReceived, &stats.TodaySent); err != nil {
		return fiber.NewError(500, "failed to load today's mail statistics")
	}

	rows, err := h.db.Query(ctx, `
		SELECT
			CASE WHEN is_sent THEN 'Sent' WHEN is_draft THEN 'Drafts' WHEN is_junk THEN 'Junk'
			     WHEN is_deleted THEN 'Trash' ELSE 'Inbox' END as folder,
			COUNT(*) as cnt
		FROM mails m JOIN mailboxes mb ON mb.id=m.mailbox_id
		WHERE mb.user_id=$1 GROUP BY folder
	`, userID)
	if err != nil {
		return fiber.NewError(500, "failed to load folder statistics")
	}
	defer rows.Close()
	for rows.Next() {
		var fs models.FolderStat
		if err := rows.Scan(&fs.Name, &fs.Count); err != nil {
			return fiber.NewError(500, "failed to read folder statistics")
		}
		stats.FolderStats = append(stats.FolderStats, fs)
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to load folder statistics")
	}

	return c.JSON(stats)
}

func (h *StatsHandler) GetTrend(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	days := c.QueryInt("days", 7)
	if days < 1 || days > 365 {
		days = 7
	}

	rows, err := h.db.Query(c.Context(), fmt.Sprintf(`
		SELECT
			DATE(m.received_at) as date,
			COUNT(*) FILTER (WHERE NOT m.is_sent) as received,
			COUNT(*) FILTER (WHERE m.is_sent) as sent
		FROM mails m JOIN mailboxes mb ON mb.id=m.mailbox_id
		WHERE mb.user_id=$1 AND m.received_at >= NOW() - INTERVAL '%d days'
		GROUP BY date ORDER BY date ASC
	`, days), userID)
	if err != nil {
		return fiber.NewError(500, "failed to load trend")
	}
	defer rows.Close()
	var trend []models.DailyStat
	for rows.Next() {
		var ds models.DailyStat
		if err := rows.Scan(&ds.Date, &ds.Received, &ds.Sent); err != nil {
			return fiber.NewError(500, "failed to read trend")
		}
		trend = append(trend, ds)
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to load trend")
	}
	if trend == nil {
		trend = []models.DailyStat{}
	}
	return c.JSON(trend)
}

// ─── API Keys ────────────────────────────────────────────────────────────────

// GetOverview 返回前端 StatsView 期望的嵌套结构
func (h *StatsHandler) GetOverview(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	ctx := c.Context()

	var (
		totalReceived, totalSent, totalUnread  int64
		totalSpam, totalArchived, totalDeleted int64
		totalWithAttachments, totalFlagged     int64
		totalDrafts                            int64
		usedBytes                              int64
		avgSize                                int64
		todaySent                              int64
	)

	if err := h.db.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE NOT m.is_sent AND NOT m.is_draft AND NOT m.is_deleted) as received,
			COUNT(*) FILTER (WHERE m.is_sent AND NOT m.is_deleted) as sent,
			COUNT(*) FILTER (WHERE NOT m.is_read AND NOT m.is_sent AND NOT m.is_deleted) as unread,
			COUNT(*) FILTER (WHERE m.is_junk AND NOT m.is_deleted) as spam,
			COUNT(*) FILTER (WHERE m.is_archived AND NOT m.is_deleted) as archived,
			COUNT(*) FILTER (WHERE m.is_deleted) as deleted_cnt,
			COUNT(*) FILTER (WHERE m.has_attachment AND NOT m.is_deleted) as with_att,
			COUNT(*) FILTER (WHERE m.is_starred AND NOT m.is_deleted) as flagged,
			COUNT(*) FILTER (WHERE m.is_draft AND NOT m.is_deleted) as drafts,
			COALESCE(AVG(m.size_bytes) FILTER (WHERE NOT m.is_deleted), 0)::bigint as avg_size
		FROM mails m
		JOIN mailboxes mb ON mb.id = m.mailbox_id
		WHERE mb.user_id = $1
	`, userID).Scan(&totalReceived, &totalSent, &totalUnread, &totalSpam, &totalArchived,
		&totalDeleted, &totalWithAttachments, &totalFlagged, &totalDrafts, &avgSize); err != nil {
		return fiber.NewError(500, "failed to load overview statistics")
	}
	var err error
	usedBytes, err = userquota.UsedBytes(ctx, h.db, userID)
	if err != nil {
		return fiber.NewError(500, "failed to load storage quota usage")
	}

	today := time.Now().Truncate(24 * time.Hour)
	if err := h.db.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM mails m JOIN mailboxes mb ON mb.id = m.mailbox_id
		WHERE mb.user_id = $1 AND m.is_sent = true AND m.received_at >= $2
	`, userID, today).Scan(&todaySent); err != nil {
		return fiber.NewError(500, "failed to load today's send statistics")
	}

	limits := userquota.Resolve(ctx, h.db, userID)
	quotaBytes := int64(0)
	if limits.StorageMB > 0 {
		quotaBytes = int64(limits.StorageMB) * 1024 * 1024
	}

	var percent int
	if quotaBytes > 0 {
		percent = int(usedBytes * 100 / quotaBytes)
		if percent > 100 {
			percent = 100
		}
	}

	return c.JSON(fiber.Map{
		"mail": fiber.Map{
			"totalReceived":        totalReceived,
			"totalUnread":          totalUnread,
			"totalSpam":            totalSpam,
			"totalArchived":        totalArchived,
			"totalDeleted":         totalDeleted,
			"totalWithAttachments": totalWithAttachments,
			"totalFlagged":         totalFlagged,
			"avgMailSizeBytes":     avgSize,
		},
		"sent": fiber.Map{
			"totalSent":   totalSent,
			"todaySent":   todaySent,
			"totalDrafts": totalDrafts,
			"totalFailed": 0,
		},
		"storage": fiber.Map{
			"used":    usedBytes,
			"quota":   quotaBytes,
			"percent": percent,
		},
	})
}

// GetTrends 返回 {received: [{date, count}], sent: [{date, count}]}
func (h *StatsHandler) GetTrends(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	days := c.QueryInt("days", 30)
	if days < 1 || days > 365 {
		days = 30
	}

	rows, err := h.db.Query(c.Context(), fmt.Sprintf(`
		SELECT
			TO_CHAR(DATE(m.received_at), 'YYYY-MM-DD') as date,
			COUNT(*) FILTER (WHERE NOT m.is_sent) as received,
			COUNT(*) FILTER (WHERE m.is_sent) as sent
		FROM mails m JOIN mailboxes mb ON mb.id = m.mailbox_id
		WHERE mb.user_id = $1
		  AND m.received_at >= NOW() - INTERVAL '%d days'
		  AND NOT m.is_deleted
		GROUP BY date
		ORDER BY date ASC
	`, days), userID)
	if err != nil {
		return fiber.NewError(500, "failed to load trends")
	}

	defer rows.Close()
	received := []fiber.Map{}
	sent := []fiber.Map{}
	for rows.Next() {
		var date string
		var rcv, snt int64
		if err := rows.Scan(&date, &rcv, &snt); err != nil {
			return fiber.NewError(500, "failed to read trends")
		}
		received = append(received, fiber.Map{"date": date, "count": rcv})
		sent = append(sent, fiber.Map{"date": date, "count": snt})
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to load trends")
	}
	return c.JSON(fiber.Map{"received": received, "sent": sent})
}

// GetTopContacts 返回 {recipients: [{address, count}]}
func (h *StatsHandler) GetTopContacts(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	limit := c.QueryInt("limit", 10)
	if limit < 1 || limit > 100 {
		limit = 10
	}

	rows, err := h.db.Query(c.Context(), `
		SELECT m.from_addr as address, COUNT(*) as cnt
		FROM mails m JOIN mailboxes mb ON mb.id = m.mailbox_id
		WHERE mb.user_id = $1
		  AND NOT m.is_deleted
		  AND NOT m.is_sent
		  AND m.from_addr <> ''
		GROUP BY m.from_addr
		ORDER BY cnt DESC
		LIMIT $2
	`, userID, limit)
	if err != nil {
		return fiber.NewError(500, "failed to load top contacts")
	}
	defer rows.Close()

	recipients := []fiber.Map{}
	for rows.Next() {
		var address string
		var count int64
		if err := rows.Scan(&address, &count); err != nil {
			return fiber.NewError(500, "failed to read top contacts")
		}
		recipients = append(recipients, fiber.Map{"address": address, "count": count})
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to load top contacts")
	}
	return c.JSON(fiber.Map{"recipients": recipients})
}

type APIKeyHandler struct{ db *pgxpool.Pool }

func NewAPIKeyHandler(db *pgxpool.Pool) *APIKeyHandler { return &APIKeyHandler{db: db} }

func (h *APIKeyHandler) List(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	rows, err := h.db.Query(context.Background(), `
		SELECT id, name, key_prefix, COALESCE(scopes, '[]'), COALESCE(is_active, true),
		       COALESCE(total_requests, 0), COALESCE(last_used_ip, ''), last_used_at, expires_at, created_at
		FROM api_keys
		WHERE user_id=$1
		ORDER BY created_at DESC
	`, userID)
	if err != nil {
		return fiber.NewError(500, "failed to list api keys")
	}
	if rows == nil {
		return c.JSON([]models.APIKey{})
	}
	defer rows.Close()
	var keys []models.APIKey
	for rows.Next() {
		var k models.APIKey
		var scopesRaw string
		if err := rows.Scan(&k.ID, &k.Name, &k.KeyPrefix, &scopesRaw, &k.IsActive, &k.Requests, &k.LastUsedIP, &k.LastUsedAt, &k.ExpiresAt, &k.CreatedAt); err != nil {
			return fiber.NewError(500, "failed to scan api key")
		}
		if err := json.Unmarshal([]byte(scopesRaw), &k.Scopes); err != nil {
			return fiber.NewError(500, "stored API key scopes are invalid")
		}
		if k.Scopes == nil {
			k.Scopes = []string{}
		}
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to list api keys")
	}
	if keys == nil {
		keys = []models.APIKey{}
	}
	return c.JSON(keys)
}

func (h *APIKeyHandler) Create(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var req struct {
		Name      string    `json:"name"`
		Scopes    []string  `json:"scopes"`
		ExpiresAt time.Time `json:"expiresAt"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len([]rune(req.Name)) > 128 {
		return fiber.NewError(400, "API key name must be between 1 and 128 characters")
	}
	if len(req.Scopes) == 0 {
		return fiber.NewError(400, "scopes required")
	}
	allowed := map[string]bool{
		"mail:read": true, "mail:send": true, "mail:manage": true,
		"mailbox:read": true, "mailbox:write": true,
		"contact:read": true, "contact:write": true,
		"folder:read": true, "folder:write": true,
		"tag:read": true, "tag:write": true,
		"filter:read": true, "filter:write": true,
		"signature:read": true, "signature:write": true,
		"storage:read":    true,
		"attachment:read": true, "attachment:write": true,
	}
	seen := map[string]bool{}
	scopes := make([]string, 0, len(req.Scopes))
	for _, scope := range req.Scopes {
		scope = strings.TrimSpace(scope)
		if !allowed[scope] {
			return fiber.NewError(400, "invalid scope: "+scope)
		}
		if !seen[scope] {
			seen[scope] = true
			scopes = append(scopes, scope)
		}
	}
	scopesJSON, err := json.Marshal(scopes)
	if err != nil {
		return fiber.NewError(500, "failed to encode scopes")
	}

	rawKey := fmt.Sprintf("nm_%s", strings.ReplaceAll(uuid.New().String(), "-", ""))
	prefix := rawKey
	if len(prefix) > 8 {
		prefix = prefix[:8]
	}
	keyHash, err := bcrypt.GenerateFromPassword([]byte(rawKey), bcrypt.DefaultCost)
	if err != nil {
		return fiber.NewError(500, "failed to generate key")
	}
	var k models.APIKey
	var expiresAt any
	if !req.ExpiresAt.IsZero() {
		if !req.ExpiresAt.After(time.Now()) || req.ExpiresAt.After(time.Now().AddDate(10, 0, 0)) {
			return fiber.NewError(400, "API key expiry must be in the future and within 10 years")
		}
		expiresAt = req.ExpiresAt
	}
	if err := h.db.QueryRow(c.Context(), `
		INSERT INTO api_keys (user_id, name, key_hash, key_prefix, scopes, expires_at, is_active, total_requests)
		VALUES ($1,$2,$3,$4,$5,$6,true,0)
		RETURNING id, name, key_prefix, created_at
	`, userID, req.Name, string(keyHash), prefix, string(scopesJSON), expiresAt).Scan(&k.ID, &k.Name, &k.KeyPrefix, &k.CreatedAt); err != nil {
		return fiber.NewError(500, "failed to create API key")
	}
	return c.Status(201).JSON(fiber.Map{"key": rawKey, "id": k.ID, "name": k.Name, "prefix": prefix})
}

func (h *APIKeyHandler) Delete(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid API key id")
	}
	tag, err := h.db.Exec(c.Context(), `DELETE FROM api_keys WHERE id=$1 AND user_id=$2`, id, userID)
	if err != nil {
		return fiber.NewError(500, "failed to delete API key")
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(404, "API key not found")
	}
	return c.JSON(fiber.Map{"message": "deleted"})
}

// ─── Tickets ─────────────────────────────────────────────────────────────────

type TicketHandler struct{ db *pgxpool.Pool }

func NewTicketHandler(db *pgxpool.Pool) *TicketHandler { return &TicketHandler{db: db} }

func (h *TicketHandler) List(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	status := normalizeTicketStatus(c.Query("status"))
	limit := c.QueryInt("limit", 20)
	offset := c.QueryInt("offset", 0)
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}

	query := `SELECT id, type, title, status, created_at, updated_at FROM tickets WHERE user_id=$1`
	countQuery := `SELECT COUNT(*) FROM tickets WHERE user_id=$1`
	args := []interface{}{userID}
	if status != "" {
		query += " AND status=$2"
		countQuery += " AND status=$2"
		args = append(args, status)
	}
	var total int
	if err := h.db.QueryRow(context.Background(), countQuery, args...).Scan(&total); err != nil {
		return err
	}

	query += fmt.Sprintf(" ORDER BY created_at DESC LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2)
	rows, err := h.db.Query(context.Background(), query, append(args, limit, offset)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	var tickets []models.Ticket
	for rows.Next() {
		var t models.Ticket
		if err := rows.Scan(&t.ID, &t.Type, &t.Title, &t.Status, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return err
		}
		tickets = append(tickets, t)
	}
	if tickets == nil {
		tickets = []models.Ticket{}
	}
	return c.JSON(fiber.Map{"tickets": tickets, "total": total})
}

func (h *TicketHandler) Create(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var t models.Ticket
	if err := c.BodyParser(&t); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	t.Type = strings.TrimSpace(t.Type)
	t.Title = strings.TrimSpace(t.Title)
	t.Content = strings.TrimSpace(t.Content)
	if t.Type == "" {
		t.Type = "other"
	}
	if t.Title == "" || t.Content == "" {
		return fiber.NewError(400, "title and content required")
	}
	if err := h.db.QueryRow(context.Background(), `
		INSERT INTO tickets (user_id, type, title, content) VALUES ($1,$2,$3,$4) RETURNING id, created_at
	`, userID, t.Type, t.Title, t.Content).Scan(&t.ID, &t.CreatedAt); err != nil {
		return err
	}
	return c.Status(201).JSON(t)
}

func (h *TicketHandler) Get(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id := c.Params("id")
	var t models.Ticket
	if err := h.db.QueryRow(context.Background(),
		`SELECT id, type, title, content, status, COALESCE(admin_reply,''), created_at, updated_at FROM tickets WHERE id=$1 AND user_id=$2`,
		id, userID).Scan(&t.ID, &t.Type, &t.Title, &t.Content, &t.Status, &t.AdminReply, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return fiber.NewError(404, "ticket not found")
	}
	return c.JSON(t)
}

func (h *TicketHandler) AdminList(c *fiber.Ctx) error {
	args := []interface{}{}
	conditions := []string{"1=1"}

	if status := normalizeTicketStatus(queryValue(c, "status")); status != "" {
		args = append(args, status)
		conditions = append(conditions, fmt.Sprintf("LOWER(COALESCE(t.status, '')) = $%d", len(args)))
	}

	if priority := strings.TrimSpace(strings.ToLower(queryValue(c, "priority"))); priority != "" {
		args = append(args, priority)
		conditions = append(conditions, fmt.Sprintf("LOWER(COALESCE(t.priority, 'normal')) = $%d", len(args)))
	}

	if q := strings.TrimSpace(strings.ToLower(queryValue(c, "q"))); q != "" {
		args = append(args, "%"+q+"%")
		conditions = append(conditions, fmt.Sprintf(`(
			LOWER(COALESCE(t.title, '')) LIKE $%d OR
			LOWER(COALESCE(t.content, '')) LIKE $%d OR
			LOWER(COALESCE(t.admin_reply, '')) LIKE $%d OR
			LOWER(COALESCE(t.internal_note, '')) LIKE $%d OR
			LOWER(COALESCE(u.username, '')) LIKE $%d OR
			LOWER(COALESCE(t.type, '')) LIKE $%d
		)`, len(args), len(args), len(args), len(args), len(args), len(args)))
	}

	rows, err := h.db.Query(c.Context(), fmt.Sprintf(`
		SELECT t.id, t.type, t.title, t.content, t.admin_reply, t.status, u.username, t.created_at, t.updated_at, COALESCE(t.priority, 'normal'), COALESCE(t.internal_note, '')
		FROM tickets t
		LEFT JOIN users u ON t.user_id = u.id
		WHERE %s
		ORDER BY t.created_at DESC
	`, strings.Join(conditions, " AND ")), args...)
	if err != nil {
		return fiber.NewError(500, "failed to load tickets")
	}
	defer rows.Close()

	var tickets []map[string]interface{}
	for rows.Next() {
		var id, typ, title, content, status, username, priority, internalNote string
		var adminReply *string
		var created, updated time.Time
		if err := rows.Scan(&id, &typ, &title, &content, &adminReply, &status, &username, &created, &updated, &priority, &internalNote); err != nil {
			return fiber.NewError(500, "failed to read ticket")
		}

		replyStr := ""
		if adminReply != nil {
			replyStr = *adminReply
		}

		tickets = append(tickets, map[string]interface{}{
			"id":            id,
			"type":          typ,
			"subject":       title,
			"content":       content,
			"reply":         replyStr,
			"status":        status,
			"priority":      priority,
			"internal_note": internalNote,
			"username":      username,
			"created_at":    created,
			"updated_at":    updated,
		})
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to load tickets")
	}
	return c.JSON(tickets)
}

func (h *TicketHandler) AdminUpdate(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid ticket id")
	}
	var req struct {
		Status       string `json:"status"`
		Reply        string `json:"reply"`
		Priority     string `json:"priority"`
		InternalNote string `json:"internal_note"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	req.Status = normalizeTicketStatus(req.Status)
	req.Priority = strings.TrimSpace(strings.ToLower(req.Priority))
	if req.Status == "" {
		req.Status = "open"
	}
	if req.Priority == "" {
		req.Priority = "normal"
	}
	if !validTicketStatus(req.Status) || !validTicketPriority(req.Priority) {
		return fiber.NewError(400, "工单状态或优先级无效")
	}
	req.Reply = strings.TrimSpace(req.Reply)
	req.InternalNote = strings.TrimSpace(req.InternalNote)
	if len(req.Reply) > 20000 || len(req.InternalNote) > 20000 {
		return fiber.NewError(400, "工单内容过长")
	}
	tag, err := h.db.Exec(context.Background(), `UPDATE tickets SET status=$1, admin_reply=$2, priority=$3, internal_note=$4, updated_at=NOW() WHERE id=$5`, req.Status, req.Reply, req.Priority, req.InternalNote, id)
	if err != nil {
		return fiber.NewError(500, "failed to update ticket")
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(404, "ticket not found")
	}
	return c.JSON(fiber.Map{"message": "updated"})
}

func (h *TicketHandler) AdminDelete(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid ticket id")
	}
	tag, err := h.db.Exec(context.Background(), `DELETE FROM tickets WHERE id=$1`, id)
	if err != nil {
		return fiber.NewError(500, "failed to delete ticket")
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(404, "ticket not found")
	}
	return c.JSON(fiber.Map{"message": "deleted"})
}

func normalizeTicketStatus(status string) string {
	switch strings.TrimSpace(strings.ToLower(status)) {
	case "", "all":
		return ""
	case "in_progress":
		return "processing"
	case "replied":
		return "resolved"
	default:
		return strings.TrimSpace(strings.ToLower(status))
	}
}

func validTicketStatus(status string) bool {
	switch status {
	case "open", "processing", "pending", "resolved", "closed":
		return true
	default:
		return false
	}
}

func validTicketPriority(priority string) bool {
	switch priority {
	case "low", "normal", "high", "urgent":
		return true
	default:
		return false
	}
}

func (h *TicketHandler) Reply(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id := c.Params("id")
	var req struct {
		Content string `json:"content"`
	}
	if err := c.BodyParser(&req); err != nil || req.Content == "" {
		return fiber.NewError(400, "content required")
	}
	// Store as user reply in content field (append), update status to open
	var existing string
	if err := h.db.QueryRow(context.Background(),
		`SELECT COALESCE(content,'') FROM tickets WHERE id=$1 AND user_id=$2`, id, userID).Scan(&existing); err != nil {
		return fiber.NewError(404, "ticket not found")
	}
	newContent := existing + "\n\n--- 用户追加 ---\n" + req.Content
	tag, err := h.db.Exec(context.Background(),
		`UPDATE tickets SET content=$1, status='open', updated_at=NOW() WHERE id=$2 AND user_id=$3`,
		newContent, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(404, "ticket not found")
	}
	return c.JSON(fiber.Map{"message": "replied"})
}

func (h *TicketHandler) Close(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id := c.Params("id")
	tag, err := h.db.Exec(context.Background(),
		`UPDATE tickets SET status='closed', updated_at=NOW() WHERE id=$1 AND user_id=$2`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(404, "ticket not found")
	}
	return c.JSON(fiber.Map{"message": "closed"})
}

func (h *TicketHandler) Reopen(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id := c.Params("id")
	tag, err := h.db.Exec(context.Background(),
		`UPDATE tickets SET status='open', updated_at=NOW() WHERE id=$1 AND user_id=$2`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(404, "ticket not found")
	}
	return c.JSON(fiber.Map{"message": "reopened"})
}

// ─── Domains ─────────────────────────────────────────────────────────────────

type DomainHandler struct{ db *pgxpool.Pool }

func NewDomainHandler(db *pgxpool.Pool) *DomainHandler { return &DomainHandler{db: db} }

func (h *DomainHandler) List(c *fiber.Ctx) error {
	var defaultDomain string
	if err := h.db.QueryRow(c.Context(), `SELECT trim(both '"' from value::text) FROM settings WHERE key='default_domain'`).Scan(&defaultDomain); err != nil && err != pgx.ErrNoRows {
		return fiber.NewError(500, "failed to load default domain")
	}

	// Sort the configured default domain first so callers that blindly pick
	// the first entry (e.g. onboarding/mailbox creation dropdowns) get it.
	rows, err := h.db.Query(c.Context(), `
		SELECT id, domain, COALESCE(allow_registration, true), COALESCE(min_level, 0)
		FROM domains WHERE is_active=true AND organization_id IS NULL
		ORDER BY (domain = $1) DESC, domain`, defaultDomain)
	if err != nil {
		return fiber.NewError(500, "failed to load domains")
	}
	defer rows.Close()
	var domains []models.Domain
	for rows.Next() {
		var d models.Domain
		if err := rows.Scan(&d.ID, &d.Domain, &d.AllowRegistration, &d.MinLevel); err != nil {
			return fiber.NewError(500, "failed to read domains")
		}
		d.IsDefault = defaultDomain != "" && d.Domain == defaultDomain
		domains = append(domains, d)
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to load domains")
	}
	if domains == nil {
		domains = []models.Domain{}
	}
	return c.JSON(domains)
}

func (h *DomainHandler) AdminList(c *fiber.Ctx) error {
	var defaultDomain string
	if err := h.db.QueryRow(c.Context(), `SELECT trim(both '"' from value::text) FROM settings WHERE key='default_domain'`).Scan(&defaultDomain); err != nil && err != pgx.ErrNoRows {
		return fiber.NewError(500, "failed to load default domain")
	}

	rows, err := h.db.Query(c.Context(), `
		SELECT d.id, d.domain, d.mx_host, d.is_active, d.is_catchall, COALESCE(d.send_disabled, false), d.created_at,
		       COALESCE(d.dkim_selector, 'default'), COALESCE(d.dkim_public_key, ''),
		       COUNT(m.id) AS mailbox_count,
		       COALESCE(d.allow_registration, true), COALESCE(d.min_level, 0), COALESCE(d.energy_free, false)
		FROM domains d
		LEFT JOIN mailboxes m ON m.domain_id = d.id
		WHERE d.organization_id IS NULL
		GROUP BY d.id, d.domain, d.mx_host, d.is_active, d.is_catchall, d.send_disabled, d.created_at, d.dkim_selector, d.dkim_public_key, d.allow_registration, d.min_level, d.energy_free
		ORDER BY d.domain
	`)
	if err != nil {
		return fiber.NewError(500, "failed to load domains")
	}
	defer rows.Close()

	var domains []fiber.Map
	for rows.Next() {
		var d models.Domain
		var dkimSelector, dkimPublicKey string
		var mailboxCount int64
		if err := rows.Scan(&d.ID, &d.Domain, &d.MXHost, &d.IsActive, &d.IsCatchall, &d.SendDisabled, &d.CreatedAt, &dkimSelector, &dkimPublicKey, &mailboxCount, &d.AllowRegistration, &d.MinLevel, &d.EnergyFree); err != nil {
			return fiber.NewError(500, "failed to read domain")
		}
		dkimValue := ""
		if strings.TrimSpace(dkimPublicKey) != "" {
			dkimValue, _ = dkim.DNSValue(dkimPublicKey)
		}
		domains = append(domains, fiber.Map{
			"id":                 d.ID,
			"domain":             d.Domain,
			"mx_host":            d.MXHost,
			"is_active":          d.IsActive,
			"is_catchall":        d.IsCatchall,
			"send_disabled":      d.SendDisabled,
			"created_at":         d.CreatedAt,
			"mailbox_count":      mailboxCount,
			"is_default":         d.Domain == defaultDomain,
			"dkim_selector":      dkimSelector,
			"dkim_host":          dkimSelector + "._domainkey",
			"dkim_value":         dkimValue,
			"has_dkim":           dkimValue != "",
			"allow_registration": d.AllowRegistration,
			"min_level":          d.MinLevel,
			"energy_free":        d.EnergyFree,
		})
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to load domains")
	}
	return c.JSON(domains)
}

func (h *DomainHandler) AdminCreate(c *fiber.Ctx) error {
	var d models.Domain
	d.AllowRegistration = true // default
	if err := c.BodyParser(&d); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	d.Domain = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(d.Domain), "."))
	d.MXHost = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(d.MXHost), "."))
	if !validDNSHostname(d.Domain) {
		return fiber.NewError(400, "域名格式无效")
	}
	if d.MXHost != "" && !validDNSHostname(d.MXHost) {
		return fiber.NewError(400, "MX 主机名格式无效")
	}
	if d.MinLevel < 0 || d.MinLevel > 4 {
		return fiber.NewError(400, "最低系统配额等级必须在 L0 到 L4 之间")
	}
	err := h.db.QueryRow(c.Context(), `
		INSERT INTO domains (domain, mx_host, is_active, is_catchall, send_disabled, allow_registration, min_level, energy_free)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, created_at
	`, d.Domain, d.MXHost, d.IsActive, d.IsCatchall, d.SendDisabled, d.AllowRegistration, d.MinLevel, d.EnergyFree).Scan(&d.ID, &d.CreatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return fiber.NewError(409, "域名已存在")
		}
		return fiber.NewError(500, "创建域名失败")
	}
	writeAdminAudit(c, h.db, "admin_create_domain", "domain", d.ID.String(), fiber.Map{"domain": d.Domain})
	return c.Status(201).JSON(d)
}

func (h *DomainHandler) AdminUpdate(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid domain id")
	}
	var d models.Domain
	d.AllowRegistration = true
	var currentDomain string
	if err := h.db.QueryRow(c.Context(), `SELECT domain FROM domains WHERE id=$1 AND organization_id IS NULL`, id).Scan(&currentDomain); err != nil {
		if err == pgx.ErrNoRows {
			return fiber.NewError(404, "domain not found")
		}
		return fiber.NewError(500, "failed to load domain")
	}
	if err := c.BodyParser(&d); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	d.Domain = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(d.Domain), "."))
	d.MXHost = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(d.MXHost), "."))
	if d.Domain != currentDomain {
		return fiber.NewError(409, "已有域名名称不能直接修改")
	}
	if d.MXHost != "" && !validDNSHostname(d.MXHost) {
		return fiber.NewError(400, "MX 主机名格式无效")
	}
	if d.MinLevel < 0 || d.MinLevel > 4 {
		return fiber.NewError(400, "最低系统配额等级必须在 L0 到 L4 之间")
	}
	if !d.IsActive && strings.EqualFold(getAdminStringSetting(h.db, "default_domain", ""), currentDomain) {
		return fiber.NewError(409, "默认域名不能停用，请先设置其他默认域名")
	}
	result, err := h.db.Exec(c.Context(), `UPDATE domains SET domain=$1, mx_host=$2, is_active=$3, is_catchall=$4, send_disabled=$5, allow_registration=$6, min_level=$7, energy_free=$8 WHERE id=$9 AND organization_id IS NULL`,
		d.Domain, d.MXHost, d.IsActive, d.IsCatchall, d.SendDisabled, d.AllowRegistration, d.MinLevel, d.EnergyFree, id)
	if err != nil {
		return fiber.NewError(500, "更新域名失败")
	}
	if result.RowsAffected() == 0 {
		return fiber.NewError(404, "domain not found")
	}
	writeAdminAudit(c, h.db, "admin_update_domain", "domain", id, fiber.Map{
		"domain": d.Domain, "is_active": d.IsActive, "send_disabled": d.SendDisabled,
	})
	return c.JSON(fiber.Map{"message": "updated"})
}

func (h *DomainHandler) AdminDelete(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid domain id")
	}
	ctx := c.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "删除域名失败")
	}
	defer tx.Rollback(ctx)
	var domainName string
	if err := tx.QueryRow(ctx, `SELECT domain FROM domains WHERE id=$1 AND organization_id IS NULL FOR UPDATE`, id).Scan(&domainName); err != nil {
		if err == pgx.ErrNoRows {
			return fiber.NewError(404, "domain not found")
		}
		return fiber.NewError(500, "failed to load domain")
	}
	var mailboxCount int64
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM mailboxes WHERE domain_id=$1`, id).Scan(&mailboxCount); err != nil {
		return fiber.NewError(500, "删除域名失败")
	}
	if mailboxCount > 0 {
		return c.Status(400).JSON(fiber.Map{"error": "cannot delete a domain that still has mailboxes"})
	}

	if result, err := tx.Exec(ctx, `DELETE FROM domains WHERE id=$1 AND organization_id IS NULL`, id); err != nil {
		return fiber.NewError(500, "删除域名失败")
	} else if result.RowsAffected() == 0 {
		return fiber.NewError(409, "domain changed while deleting")
	}

	var defaultDomain string
	_ = tx.QueryRow(ctx, `SELECT trim(both '"' from value::text) FROM settings WHERE key='default_domain'`).Scan(&defaultDomain)
	if defaultDomain == domainName {
		if _, err := tx.Exec(ctx, `DELETE FROM settings WHERE key='default_domain'`); err != nil {
			return fiber.NewError(500, "删除默认域名设置失败")
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "删除域名失败")
	}

	writeAdminAudit(c, h.db, "admin_delete_domain", "domain", id, fiber.Map{"domain": domainName})
	return c.JSON(fiber.Map{"message": "deleted"})
}

func (h *DomainHandler) AdminSetDefault(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid domain id")
	}
	var domainName string
	if err := h.db.QueryRow(c.Context(), `SELECT domain FROM domains WHERE id=$1 AND organization_id IS NULL AND is_active=true`, id).Scan(&domainName); err != nil {
		if err == pgx.ErrNoRows {
			return fiber.NewError(404, "domain not found")
		}
		return fiber.NewError(500, "failed to load domain")
	}

	if _, err := h.db.Exec(c.Context(), `
		INSERT INTO settings (key, value, updated_at) VALUES ('default_domain', to_jsonb($1::text), NOW())
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = NOW()
	`, domainName); err != nil {
		return fiber.NewError(500, "failed to update default domain")
	}

	writeAdminAudit(c, h.db, "admin_set_default_domain", "domain", id, fiber.Map{"domain": domainName})
	return c.JSON(fiber.Map{"message": "default domain updated"})
}

func (h *DomainHandler) AdminGenerateDKIM(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid domain id")
	}
	ctx := c.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "failed to generate dkim key")
	}
	defer tx.Rollback(ctx)
	var domainName string
	if err := tx.QueryRow(ctx, `SELECT domain FROM domains WHERE id=$1 AND organization_id IS NULL FOR UPDATE`, id).Scan(&domainName); err != nil {
		if err == pgx.ErrNoRows {
			return fiber.NewError(404, "domain not found")
		}
		return fiber.NewError(500, "failed to load domain")
	}

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return fiber.NewError(500, "failed to generate dkim key")
	}
	privatePEM := string(pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(key),
	}))
	publicDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return fiber.NewError(500, "failed to encode dkim public key")
	}
	publicPEM := string(pem.EncodeToMemory(&pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: publicDER,
	}))
	dnsValue, err := dkim.DNSValue(publicPEM)
	if err != nil {
		return fiber.NewError(500, "failed to encode dkim dns value")
	}

	result, err := tx.Exec(ctx, `
		UPDATE domains
		SET dkim_selector='default', dkim_private_key=$1, dkim_public_key=$2, dkim_updated_at=NOW()
		WHERE id=$3 AND organization_id IS NULL
	`, privatePEM, publicPEM, id)
	if err != nil {
		return fiber.NewError(500, "failed to save dkim key")
	}
	if result.RowsAffected() == 0 {
		return fiber.NewError(409, "domain changed while generating dkim key")
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "failed to save dkim key")
	}

	writeAdminAudit(c, h.db, "admin_generate_dkim", "domain", id, fiber.Map{"domain": domainName})
	return c.JSON(fiber.Map{
		"domain":   domainName,
		"selector": "default",
		"host":     "default._domainkey",
		"value":    dnsValue,
	})
}

// ─── Folders ─────────────────────────────────────────────────────────────────

func (h *DomainHandler) AdminDomainHealth(c *fiber.Ctx) error {
	parsedID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(400, "invalid domain id")
	}
	id := parsedID.String()
	var domainName, customMXHost, dkimSelector, dkimPublicKey string
	var sendDisabled bool
	err = h.db.QueryRow(c.Context(), `
		SELECT domain, COALESCE(mx_host, ''), COALESCE(dkim_selector, 'default'),
		       COALESCE(dkim_public_key, ''), COALESCE(send_disabled, false)
		FROM domains
		WHERE id=$1 AND organization_id IS NULL
	`, id).Scan(&domainName, &customMXHost, &dkimSelector, &dkimPublicKey, &sendDisabled)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(404, "domain not found")
		}
		return fiber.NewError(500, "failed to load domain health")
	}

	dkimHost := dkimSelector + "._domainkey"
	dkimValue := "请先在域名列表点击“生成 DKIM”"
	if strings.TrimSpace(dkimPublicKey) != "" {
		if value, err := dkim.DNSValue(dkimPublicKey); err == nil {
			dkimValue = value
		}
	}

	globalMailServerHostname := "mail." + domainName
	if err := h.db.QueryRow(c.Context(), `SELECT trim(both '"' from value::text) FROM settings WHERE key='mail_server_hostname'`).Scan(&globalMailServerHostname); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(500, "failed to load mail server hostname")
	}
	mailServerHostname := strings.TrimSpace(customMXHost)
	if mailServerHostname == "" {
		mailServerHostname = globalMailServerHostname
	}
	mailServerHostname = strings.TrimSuffix(mailServerHostname, ".")

	var mailServerIP string
	if ips, err := lookupDNSIPs(mailServerHostname); err == nil {
		for _, ip := range ips {
			if v4 := ip.To4(); v4 != nil {
				mailServerIP = v4.String()
				break
			}
		}
	}
	recommendedSPF := "v=spf1 mx ~all"
	if mailServerIP != "" {
		recommendedSPF = "v=spf1 mx ip4:" + mailServerIP + " ~all"
	}
	recommendedDMARC := "v=DMARC1; p=none"
	if sendDisabled {
		recommendedDMARC = "v=DMARC1; p=quarantine"
	}

	result := fiber.Map{
		"domain": domainName,
		"mx":     healthItem(false, "error", "", "MX 决定别人给这个域名发邮件时投递到哪里。请添加 MX 记录：@ -> "+mailServerHostname),
		"spf":    healthItem(false, "error", "", "SPF 决定哪些服务器可以代表此域名发信。请添加一条 TXT：@ -> "+recommendedSPF),
		"dmarc":  healthItem(false, "error", "", "DMARC 建议新域名先用观察模式：_dmarc -> "+recommendedDMARC),
		"dkim":   healthItem(false, "error", "", "DKIM 用来给邮件签名。请先生成 DKIM，然后添加 TXT："+dkimHost+" -> "+dkimValue),
		"ptr":    healthItem(false, "warning", "", "PTR/rDNS 需要在服务器商面板设置，不在 Cloudflare 设置。建议："+mailServerIP+" -> "+mailServerHostname),
		"recommended": fiber.Map{
			"mx_host": mailServerHostname,
			"spf":     recommendedSPF,
			"dmarc": fiber.Map{
				"host":  "_dmarc",
				"value": recommendedDMARC,
			},
			"dkim": fiber.Map{
				"host":  dkimHost,
				"value": dkimValue,
			},
			"ptr": fiber.Map{
				"ip":    mailServerIP,
				"value": mailServerHostname,
			},
		},
	}

	mxs, _ := lookupDNSMX(domainName)
	if len(mxs) > 0 {
		var mxArr []string
		mxMatches := false
		for _, m := range mxs {
			host := strings.TrimSuffix(m.Host, ".")
			mxArr = append(mxArr, host)
			if strings.EqualFold(host, mailServerHostname) {
				mxMatches = true
			}
		}
		found := strings.Join(mxArr, " | ")
		if mxMatches {
			result["mx"] = healthItem(true, "healthy", found, "MX 已指向当前邮件主机。")
		} else {
			result["mx"] = healthItem(false, "warning", found, "检测到 MX，但不是推荐主机。建议改为：@ -> "+mailServerHostname)
		}
	}

	txts, _ := lookupDNSTXT(domainName)
	var spfRecords []string
	for _, txt := range txts {
		if strings.Contains(strings.ToLower(txt), "v=spf1") {
			spfRecords = append(spfRecords, txt)
		}
	}
	if len(spfRecords) > 0 {
		found := strings.Join(spfRecords, " | ")
		if len(spfRecords) > 1 {
			result["spf"] = healthItem(false, "error", found, "发现多条 SPF。SPF 只能保留一条，请合并成："+recommendedSPF)
		} else {
			spfLower := strings.ToLower(spfRecords[0])
			hasMX := strings.Contains(spfLower, " mx") || strings.Contains(spfLower, "v=spf1 mx")
			hasIP := mailServerIP != "" && strings.Contains(spfLower, "ip4:"+mailServerIP)
			switch {
			case hasMX && hasIP:
				result["spf"] = healthItem(true, "healthy", found, "SPF 已授权 MX 和当前发信 IP。")
			case hasMX || hasIP:
				result["spf"] = healthItem(true, "warning", found, "SPF 可用，但建议更明确："+recommendedSPF)
			default:
				result["spf"] = healthItem(false, "error", found, "SPF 存在，但没有授权当前邮件主机。建议改为："+recommendedSPF)
			}
		}
	}

	dmarcTxts, _ := lookupDNSTXT("_dmarc." + domainName)
	for _, txt := range dmarcTxts {
		if strings.Contains(strings.ToLower(txt), "v=dmarc1") {
			txtLower := strings.ToLower(txt)
			switch {
			case strings.Contains(txtLower, "p=none"):
				result["dmarc"] = healthItem(true, "healthy", txt, "DMARC 已是观察模式，适合新域名/新 IP 预热。")
			case strings.Contains(txtLower, "p=quarantine") || strings.Contains(txtLower, "p=reject"):
				result["dmarc"] = healthItem(true, "warning", txt, "DMARC 已生效，但新域名建议先用 p=none，稳定后再调严。")
			default:
				result["dmarc"] = healthItem(true, "warning", txt, "DMARC 已生效，请确认策略适合当前阶段。")
			}
			break
		}
	}

	dkimTxts, _ := lookupDNSTXT(dkimHost + "." + domainName)
	for _, txt := range dkimTxts {
		if strings.Contains(strings.ToLower(txt), "v=dkim1") || strings.Contains(strings.ToLower(txt), "p=") {
			result["dkim"] = healthItem(true, "healthy", txt, "DKIM 公钥已发布。重新生成 DKIM 会让旧记录失效，除非密钥泄露或要轮换密钥，否则不要频繁重生。")
			break
		}
	}

	if mailServerIP != "" {
		ptrs, _ := lookupDNSAddr(mailServerIP)
		var ptrArr []string
		ptrMatches := false
		for _, ptr := range ptrs {
			ptr = strings.TrimSuffix(ptr, ".")
			ptrArr = append(ptrArr, ptr)
			if strings.EqualFold(ptr, mailServerHostname) {
				ptrMatches = true
			}
		}
		found := strings.Join(ptrArr, " | ")
		if ptrMatches {
			result["ptr"] = healthItem(true, "healthy", found, "PTR/rDNS 已匹配邮件主机。")
		} else if len(ptrArr) > 0 {
			result["ptr"] = healthItem(false, "warning", found, "PTR/rDNS 还没有指向 "+mailServerHostname+"。请在服务器商设置："+mailServerIP+" -> "+mailServerHostname)
		}
	} else {
		result["ptr"] = healthItem(false, "error", "", "无法解析邮件主机 A 记录，请先确认 "+mailServerHostname+" 指向服务器 IPv4。")
	}

	return c.JSON(result)
}

func validDNSHostname(host string) bool {
	if host == "" || len(host) > 253 || strings.Contains(host, "..") {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, ch := range label {
			if (ch < 'a' || ch > 'z') && (ch < '0' || ch > '9') && ch != '-' {
				return false
			}
		}
	}
	return true
}

func publicDNSResolvers() []*net.Resolver {
	return []*net.Resolver{
		net.DefaultResolver,
		publicDNSResolver("1.1.1.1:53"),
		publicDNSResolver("8.8.8.8:53"),
	}
}

func publicDNSResolver(addr string) *net.Resolver {
	return &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			dialer := net.Dialer{Timeout: 3 * time.Second}
			return dialer.DialContext(ctx, network, addr)
		},
	}
}

func lookupDNSMX(name string) ([]*net.MX, error) {
	var lastErr error
	for _, resolver := range publicDNSResolvers() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		records, err := resolver.LookupMX(ctx, name)
		cancel()
		if err == nil && len(records) > 0 {
			return records, nil
		}
		if err != nil {
			lastErr = err
		}
	}
	return nil, lastErr
}

func lookupDNSTXT(name string) ([]string, error) {
	var lastErr error
	for _, resolver := range publicDNSResolvers() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		records, err := resolver.LookupTXT(ctx, name)
		cancel()
		if err == nil && len(records) > 0 {
			return records, nil
		}
		if err != nil {
			lastErr = err
		}
	}
	return nil, lastErr
}

func lookupDNSIPs(name string) ([]net.IP, error) {
	var lastErr error
	for _, resolver := range publicDNSResolvers() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		records, err := resolver.LookupIP(ctx, "ip", name)
		cancel()
		if err == nil && len(records) > 0 {
			return records, nil
		}
		if err != nil {
			lastErr = err
		}
	}
	return nil, lastErr
}

func lookupDNSAddr(addr string) ([]string, error) {
	var lastErr error
	for _, resolver := range publicDNSResolvers() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		records, err := resolver.LookupAddr(ctx, addr)
		cancel()
		if err == nil && len(records) > 0 {
			return records, nil
		}
		if err != nil {
			lastErr = err
		}
	}
	return nil, lastErr
}

func healthItem(valid bool, level, foundValue, advice string) fiber.Map {
	return fiber.Map{
		"is_valid":    valid,
		"level":       level,
		"found_value": foundValue,
		"advice":      advice,
	}
}

type FolderHandler struct{ db *pgxpool.Pool }

func NewFolderHandler(db *pgxpool.Pool) *FolderHandler { return &FolderHandler{db: db} }

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func normalizeFolderName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 255 {
		return "", fiber.NewError(400, "folder name must be between 1 and 255 characters")
	}
	switch strings.ToLower(name) {
	case "inbox", "sent", "drafts", "junk", "spam", "trash", "archive", "archived", "starred", "flagged", "snoozed":
		return "", fiber.NewError(400, "system folder names are reserved")
	}
	return name, nil
}

func (h *FolderHandler) ensureMailboxOwnership(mailboxID, userID string) bool {
	var count int
	if err := h.db.QueryRow(context.Background(), `SELECT COUNT(*) FROM mailboxes WHERE id=$1 AND user_id=$2`, mailboxID, userID).Scan(&count); err != nil {
		return false
	}
	return count > 0
}

func (h *FolderHandler) ensureFolderOwnership(folderID, userID string) bool {
	var count int
	if err := h.db.QueryRow(context.Background(), `
		SELECT COUNT(*)
		FROM folders f
		JOIN mailboxes mb ON mb.id = f.mailbox_id
		WHERE f.id=$1 AND mb.user_id=$2
	`, folderID, userID).Scan(&count); err != nil {
		return false
	}
	return count > 0
}

func (h *FolderHandler) List(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	isAdmin, _ := c.Locals("is_admin").(bool)
	mbID := c.Params("mbId")
	if _, err := uuid.Parse(mbID); err != nil {
		return fiber.NewError(400, "invalid mailbox id")
	}
	if !canReadMailbox(h.db, mbID, userID, isAdmin) {
		return fiber.NewError(403, "forbidden")
	}
	scope, scopedShare := loadSharedMailboxScope(h.db, mbID, userID)
	if unrestrictedMailboxAccess(h.db, mbID, userID, isAdmin) {
		scopedShare = false
	}
	rows, err := h.db.Query(c.Context(),
		`SELECT id, name FROM folders WHERE mailbox_id=$1 AND name NOT IN ('INBOX','Sent','Drafts','Junk','Trash','Archive') ORDER BY name`,
		mbID)
	if err != nil {
		return fiber.NewError(500, "failed to load folders")
	}
	defer rows.Close()
	var folders []fiber.Map
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return fiber.NewError(500, "failed to read folders")
		}
		if scopedShare && (len(scope.AllowedFolders.System) > 0 || len(scope.AllowedFolders.Custom) > 0 || len(scope.AllowedTags) > 0) && !scopeContains(scope.AllowedFolders.Custom, id) {
			continue
		}
		folders = append(folders, fiber.Map{"id": id, "name": name})
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to load folders")
	}
	if folders == nil {
		folders = []fiber.Map{}
	}
	return c.JSON(folders)
}

func (h *FolderHandler) Create(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	mbID := c.Params("mbId")
	if _, err := uuid.Parse(mbID); err != nil {
		return fiber.NewError(400, "invalid mailbox id")
	}
	var owned bool
	if err := h.db.QueryRow(c.Context(), `SELECT EXISTS(SELECT 1 FROM mailboxes WHERE id=$1 AND user_id=$2)`, mbID, userID).Scan(&owned); err != nil {
		return fiber.NewError(500, "failed to verify mailbox")
	}
	if !owned {
		return fiber.NewError(403, "forbidden")
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	name, err := normalizeFolderName(req.Name)
	if err != nil {
		return err
	}
	var id string
	if err := h.db.QueryRow(c.Context(), `INSERT INTO folders (mailbox_id, name) VALUES ($1,$2) RETURNING id`, mbID, name).Scan(&id); err != nil {
		if isUniqueViolation(err) {
			return fiber.NewError(409, "folder already exists")
		}
		return fiber.NewError(500, "failed to create folder")
	}
	return c.Status(201).JSON(fiber.Map{"id": id, "name": name})
}

func (h *FolderHandler) Update(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid folder id")
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	name, err := normalizeFolderName(req.Name)
	if err != nil {
		return err
	}
	var currentName string
	if err := h.db.QueryRow(c.Context(), `
		SELECT f.name FROM folders f JOIN mailboxes mb ON mb.id=f.mailbox_id
		WHERE f.id=$1 AND mb.user_id=$2
	`, id, userID).Scan(&currentName); err != nil {
		if err == pgx.ErrNoRows {
			return fiber.NewError(404, "folder not found")
		}
		return fiber.NewError(500, "failed to load folder")
	}
	if _, err := normalizeFolderName(currentName); err != nil {
		return fiber.NewError(400, "system folders cannot be renamed")
	}
	if _, err := h.db.Exec(c.Context(), `UPDATE folders SET name=$1 WHERE id=$2`, name, id); err != nil {
		if isUniqueViolation(err) {
			return fiber.NewError(409, "folder already exists")
		}
		return fiber.NewError(500, "failed to update folder")
	}
	return c.JSON(fiber.Map{"message": "updated"})
}

func (h *FolderHandler) Delete(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid folder id")
	}
	var currentName string
	if err := h.db.QueryRow(c.Context(), `
		SELECT f.name FROM folders f JOIN mailboxes mb ON mb.id=f.mailbox_id
		WHERE f.id=$1 AND mb.user_id=$2
	`, id, userID).Scan(&currentName); err != nil {
		if err == pgx.ErrNoRows {
			return fiber.NewError(404, "folder not found")
		}
		return fiber.NewError(500, "failed to load folder")
	}
	if _, err := normalizeFolderName(currentName); err != nil {
		return fiber.NewError(400, "system folders cannot be deleted")
	}
	if _, err := h.db.Exec(c.Context(), `DELETE FROM folders WHERE id=$1`, id); err != nil {
		return fiber.NewError(500, "failed to delete folder")
	}
	return c.JSON(fiber.Map{"message": "deleted"})
}

// ─── Labels ──────────────────────────────────────────────────────────────────

type LabelHandler struct{ db *pgxpool.Pool }

func NewLabelHandler(db *pgxpool.Pool) *LabelHandler { return &LabelHandler{db: db} }

func normalizeLabel(label *models.Label) error {
	label.Name = strings.TrimSpace(label.Name)
	label.Color = strings.TrimSpace(label.Color)
	if label.Name == "" || len([]rune(label.Name)) > 128 {
		return fiber.NewError(400, "label name must be between 1 and 128 characters")
	}
	if label.Color == "" {
		label.Color = "#3b82f6"
	}
	if len(label.Color) != 7 || label.Color[0] != '#' {
		return fiber.NewError(400, "label color must use #RRGGBB format")
	}
	for _, r := range label.Color[1:] {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return fiber.NewError(400, "label color must use #RRGGBB format")
		}
	}
	return nil
}

func (h *LabelHandler) List(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	rows, err := h.db.Query(c.Context(), `SELECT id, name, color, created_at FROM labels WHERE user_id=$1 ORDER BY name`, userID)
	if err != nil {
		return fiber.NewError(500, "failed to load labels")
	}
	defer rows.Close()
	var labels []models.Label
	for rows.Next() {
		var l models.Label
		if err := rows.Scan(&l.ID, &l.Name, &l.Color, &l.CreatedAt); err != nil {
			return fiber.NewError(500, "failed to read labels")
		}
		labels = append(labels, l)
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to load labels")
	}
	if labels == nil {
		labels = []models.Label{}
	}
	return c.JSON(labels)
}

func (h *LabelHandler) Create(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var l models.Label
	if err := c.BodyParser(&l); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if err := normalizeLabel(&l); err != nil {
		return err
	}
	if err := h.db.QueryRow(c.Context(), `INSERT INTO labels (user_id, name, color) VALUES ($1,$2,$3) RETURNING id, created_at`, userID, l.Name, l.Color).Scan(&l.ID, &l.CreatedAt); err != nil {
		if isUniqueViolation(err) {
			return fiber.NewError(409, "label already exists")
		}
		return fiber.NewError(500, "failed to create label")
	}
	return c.Status(201).JSON(l)
}

func (h *LabelHandler) Update(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid label id")
	}
	var l models.Label
	if err := c.BodyParser(&l); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if err := normalizeLabel(&l); err != nil {
		return err
	}
	tag, err := h.db.Exec(c.Context(), `UPDATE labels SET name=$1, color=$2 WHERE id=$3 AND user_id=$4`, l.Name, l.Color, id, userID)
	if err != nil {
		if isUniqueViolation(err) {
			return fiber.NewError(409, "label already exists")
		}
		return fiber.NewError(500, "failed to update label")
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(404, "label not found")
	}
	return c.JSON(fiber.Map{"message": "updated"})
}

func (h *LabelHandler) Delete(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid label id")
	}
	tag, err := h.db.Exec(c.Context(), `DELETE FROM labels WHERE id=$1 AND user_id=$2`, id, userID)
	if err != nil {
		return fiber.NewError(500, "failed to delete label")
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(404, "label not found")
	}
	return c.JSON(fiber.Map{"message": "deleted"})
}

func (h *LabelHandler) AddToMail(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	mailID := c.Params("id")
	labelID := c.Params("labelId")
	if _, err := uuid.Parse(mailID); err != nil {
		return fiber.NewError(400, "invalid mail id")
	}
	if _, err := uuid.Parse(labelID); err != nil {
		return fiber.NewError(400, "invalid label id")
	}
	var allowed int
	if err := h.db.QueryRow(c.Context(), `
		SELECT COUNT(*)
		FROM mails m
		JOIN mailboxes mb ON mb.id = m.mailbox_id
		JOIN labels l ON l.id = $2
		WHERE m.id = $1 AND mb.user_id = $3 AND l.user_id = $3
	`, mailID, labelID, userID).Scan(&allowed); err != nil {
		return fiber.NewError(500, "failed to verify mail label access")
	} else if allowed == 0 {
		return fiber.NewError(403, "forbidden")
	}
	if _, err := h.db.Exec(c.Context(), `INSERT INTO mail_labels (mail_id, label_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`, mailID, labelID); err != nil {
		return fiber.NewError(500, "failed to add label")
	}
	return c.JSON(fiber.Map{"message": "added"})
}

func (h *LabelHandler) RemoveFromMail(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	mailID := c.Params("id")
	labelID := c.Params("labelId")
	if _, err := uuid.Parse(mailID); err != nil {
		return fiber.NewError(400, "invalid mail id")
	}
	if _, err := uuid.Parse(labelID); err != nil {
		return fiber.NewError(400, "invalid label id")
	}
	var allowed int
	if err := h.db.QueryRow(c.Context(), `
		SELECT COUNT(*)
		FROM mails m
		JOIN mailboxes mb ON mb.id = m.mailbox_id
		JOIN labels l ON l.id = $2
		WHERE m.id = $1 AND mb.user_id = $3 AND l.user_id = $3
	`, mailID, labelID, userID).Scan(&allowed); err != nil {
		return fiber.NewError(500, "failed to verify mail label access")
	} else if allowed == 0 {
		return fiber.NewError(403, "forbidden")
	}
	if _, err := h.db.Exec(c.Context(), `DELETE FROM mail_labels WHERE mail_id=$1 AND label_id=$2`, mailID, labelID); err != nil {
		return fiber.NewError(500, "failed to remove label")
	}
	return c.JSON(fiber.Map{"message": "removed"})
}

// ─── Shares ───────────────────────────────────────────────────────────────────

type ShareHandler struct{ db *pgxpool.Pool }

func NewShareHandler(db *pgxpool.Pool) *ShareHandler { return &ShareHandler{db: db} }

func (h *ShareHandler) ensureMailboxOwnership(mailboxID, userID string) bool {
	var count int
	if err := h.db.QueryRow(context.Background(), `SELECT COUNT(*) FROM mailboxes WHERE id=$1 AND user_id=$2`, mailboxID, userID).Scan(&count); err != nil {
		return false
	}
	return count > 0
}

func (h *ShareHandler) ensureShareOwnership(shareID, userID string) bool {
	var count int
	if err := h.db.QueryRow(context.Background(), `
		SELECT COUNT(*)
		FROM mailbox_shares ms
		JOIN mailboxes mb ON mb.id = ms.mailbox_id
		WHERE ms.id=$1 AND mb.user_id=$2
	`, shareID, userID).Scan(&count); err != nil {
		return false
	}
	return count > 0
}

func (h *ShareHandler) List(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	mbID := c.Params("id")
	if _, err := uuid.Parse(mbID); err != nil {
		return fiber.NewError(400, "invalid mailbox id")
	}
	if !h.ensureMailboxOwnership(mbID, userID) {
		return fiber.NewError(403, "forbidden")
	}
	rows, err := h.db.Query(c.Context(), `
		SELECT ms.id, ms.shared_with_user_id, ms.permission, COALESCE(ms.label_filter,''), ms.created_at, u.username
		FROM mailbox_shares ms JOIN users u ON u.id=ms.shared_with_user_id WHERE ms.mailbox_id=$1
	`, mbID)
	if err != nil {
		return fiber.NewError(500, "failed to load mailbox shares")
	}
	defer rows.Close()
	var shares []models.MailboxShare
	for rows.Next() {
		var s models.MailboxShare
		if err := rows.Scan(&s.ID, &s.SharedWithUserID, &s.Permission, &s.LabelFilter, &s.CreatedAt, &s.SharedWithUsername); err != nil {
			return fiber.NewError(500, "failed to read mailbox shares")
		}
		shares = append(shares, s)
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to load mailbox shares")
	}
	if shares == nil {
		shares = []models.MailboxShare{}
	}
	return c.JSON(shares)
}

func (h *ShareHandler) Create(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	mbID := c.Params("id")
	if _, err := uuid.Parse(mbID); err != nil {
		return fiber.NewError(400, "invalid mailbox id")
	}
	if !h.ensureMailboxOwnership(mbID, userID) {
		return fiber.NewError(403, "forbidden")
	}
	var req struct {
		Username    string `json:"username"`
		Permission  string `json:"permission"`
		LabelFilter string `json:"label_filter"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	req.Username = strings.TrimSpace(req.Username)
	req.Permission = strings.TrimSpace(strings.ToLower(req.Permission))
	req.LabelFilter = strings.TrimSpace(req.LabelFilter)
	if req.Username == "" || len([]rune(req.Username)) > 64 {
		return fiber.NewError(400, "invalid username")
	}
	if req.Permission == "" {
		req.Permission = "read"
	}
	if req.Permission != "read" {
		return fiber.NewError(400, "only read-only mailbox sharing is supported")
	}
	if len([]byte(req.LabelFilter)) > 16*1024 {
		return fiber.NewError(400, "share scope is too large")
	}
	var targetUserID string
	if err := h.db.QueryRow(c.Context(), `SELECT id FROM users WHERE username=$1 AND is_active`, req.Username).Scan(&targetUserID); err != nil {
		if err != pgx.ErrNoRows {
			return fiber.NewError(500, "failed to find user")
		}
		return fiber.NewError(404, "user not found")
	}
	if targetUserID == userID {
		return fiber.NewError(400, "cannot share a mailbox with yourself")
	}
	var shareID string
	if err := h.db.QueryRow(c.Context(), `
		INSERT INTO mailbox_shares (mailbox_id, shared_with_user_id, permission, label_filter) VALUES ($1,$2,$3,$4)
		ON CONFLICT (mailbox_id, shared_with_user_id) DO UPDATE SET permission=$3, label_filter=$4 RETURNING id
	`, mbID, targetUserID, req.Permission, req.LabelFilter).Scan(&shareID); err != nil {
		return fiber.NewError(500, "failed to share mailbox")
	}
	return c.Status(201).JSON(fiber.Map{"id": shareID})
}

func (h *ShareHandler) Update(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	mbID := c.Params("id")
	shareID := c.Params("shareId")
	if _, err := uuid.Parse(mbID); err != nil {
		return fiber.NewError(400, "invalid mailbox id")
	}
	if _, err := uuid.Parse(shareID); err != nil {
		return fiber.NewError(400, "invalid share id")
	}
	var req struct {
		Permission string `json:"permission"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	req.Permission = strings.TrimSpace(strings.ToLower(req.Permission))
	if req.Permission != "read" {
		return fiber.NewError(400, "only read-only mailbox sharing is supported")
	}
	tag, err := h.db.Exec(c.Context(), `
		UPDATE mailbox_shares SET permission=$1
		WHERE id=$2 AND mailbox_id=$3
		  AND mailbox_id IN (SELECT id FROM mailboxes WHERE user_id=$4)
	`, req.Permission, shareID, mbID, userID)
	if err != nil {
		return fiber.NewError(500, "failed to update mailbox share")
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(404, "mailbox share not found")
	}
	return c.JSON(fiber.Map{"message": "updated"})
}

func (h *ShareHandler) Delete(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	mbID := c.Params("id")
	shareID := c.Params("shareId")
	if _, err := uuid.Parse(mbID); err != nil {
		return fiber.NewError(400, "invalid mailbox id")
	}
	if _, err := uuid.Parse(shareID); err != nil {
		return fiber.NewError(400, "invalid share id")
	}
	tag, err := h.db.Exec(c.Context(), `
		DELETE FROM mailbox_shares
		WHERE id=$1 AND mailbox_id=$2
		  AND mailbox_id IN (SELECT id FROM mailboxes WHERE user_id=$3)
	`, shareID, mbID, userID)
	if err != nil {
		return fiber.NewError(500, "failed to delete mailbox share")
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(404, "mailbox share not found")
	}
	return c.JSON(fiber.Map{"message": "deleted"})
}

func (h *ShareHandler) SharedWithMe(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	rows, err := h.db.Query(c.Context(), `
		SELECT ms.id, ms.mailbox_id, mb.address, ms.permission, ms.created_at, u.username
		FROM mailbox_shares ms JOIN mailboxes mb ON mb.id=ms.mailbox_id JOIN users u ON u.id=mb.user_id
		WHERE ms.shared_with_user_id=$1
	`, userID)
	if err != nil {
		return fiber.NewError(500, "failed to load shared mailboxes")
	}
	defer rows.Close()
	var result []fiber.Map
	for rows.Next() {
		var id, mbID, address, perm, owner string
		var created time.Time
		if err := rows.Scan(&id, &mbID, &address, &perm, &created, &owner); err != nil {
			return fiber.NewError(500, "failed to read shared mailboxes")
		}
		result = append(result, fiber.Map{"id": id, "mailbox_id": mbID, "address": address, "permission": perm, "created_at": created, "owner": owner})
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to load shared mailboxes")
	}
	if result == nil {
		result = []fiber.Map{}
	}
	return c.JSON(result)
}

// ─── Transfers ───────────────────────────────────────────────────────────────

type TransferHandler struct{ db *pgxpool.Pool }

func NewTransferHandler(db *pgxpool.Pool) *TransferHandler { return &TransferHandler{db: db} }

func (h *TransferHandler) Pending(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	// 'accepted' rows only exist from the retired cooling-period flow, where the
	// sender still had to confirm. Listing them here lets the recipient finish
	// them with the same Accept action instead of leaving them stuck.
	rows, err := h.db.Query(c.Context(), `
		SELECT mt.id, mt.mailbox_id, mb.address, u.username, mt.note, mt.keep_mails, mt.created_at
		FROM mailbox_transfers mt
		JOIN mailboxes mb ON mb.id = mt.mailbox_id
		JOIN users u ON u.id = mt.from_user_id
		WHERE mt.to_user_id = $1 AND mt.status IN ('pending', 'accepted')
		ORDER BY mt.created_at DESC
	`, userID)
	if err != nil {
		return fiber.NewError(500, "failed to load pending transfers")
	}
	defer rows.Close()

	result := []fiber.Map{}
	for rows.Next() {
		var id, mailboxID, address, fromUsername, note string
		var keepMails bool
		var createdAt time.Time
		if err := rows.Scan(&id, &mailboxID, &address, &fromUsername, &note, &keepMails, &createdAt); err != nil {
			return fiber.NewError(500, "failed to read pending transfers")
		}
		result = append(result, fiber.Map{
			"id":             id,
			"mailboxId":      mailboxID,
			"mailboxAddress": address,
			"fromUsername":   fromUsername,
			"transferType":   map[bool]string{true: "with_mails", false: "without_mails"}[keepMails],
			"reason":         note,
			"createdAt":      createdAt,
		})
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to load pending transfers")
	}
	return c.JSON(result)
}

func (h *TransferHandler) List(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	page := c.QueryInt("page", 1)
	pageSize := c.QueryInt("pageSize", c.QueryInt("per_page", 20))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	offset := (page - 1) * pageSize

	var total int
	if err := h.db.QueryRow(c.Context(), `
		SELECT COUNT(*)
		FROM mailbox_transfers
		WHERE from_user_id=$1 OR to_user_id=$1
	`, userID).Scan(&total); err != nil {
		return fiber.NewError(500, "failed to count transfers")
	}

	rows, err := h.db.Query(c.Context(), `
		SELECT mt.id, mt.mailbox_id, mb.address, mt.status, COALESCE(mt.note,''), mt.keep_mails,
		       mt.created_at, mt.from_user_id, mt.to_user_id,
		       COALESCE(uf.username, ''), COALESCE(ut.username, ''), COALESCE(mt.charged_points, 0)
		FROM mailbox_transfers mt
		JOIN mailboxes mb ON mb.id=mt.mailbox_id
		JOIN users uf ON uf.id=mt.from_user_id
		JOIN users ut ON ut.id=mt.to_user_id
		WHERE mt.from_user_id=$1 OR mt.to_user_id=$1
		ORDER BY mt.created_at DESC
		LIMIT $2 OFFSET $3
	`, userID, pageSize, offset)
	if err != nil {
		return fiber.NewError(500, "failed to load transfers")
	}
	defer rows.Close()

	requests := []fiber.Map{}
	for rows.Next() {
		var id, mbID, address, status, note, fromUserID, toUserID, fromUsername, toUsername string
		var keepMails bool
		var createdAt time.Time
		var chargedPoints int
		if err := rows.Scan(&id, &mbID, &address, &status, &note, &keepMails, &createdAt, &fromUserID, &toUserID, &fromUsername, &toUsername, &chargedPoints); err != nil {
			return fiber.NewError(500, "failed to read transfers")
		}

		requests = append(requests, fiber.Map{
			"id":             id,
			"mailboxId":      mbID,
			"mailboxAddress": address,
			"status":         status,
			"reason":         note,
			"transferType":   map[bool]string{true: "with_mails", false: "without_mails"}[keepMails],
			"createdAt":      createdAt,
			"fromUserId":     fromUserID,
			"toUserId":       toUserID,
			"fromUsername":   fromUsername,
			"toUsername":     toUsername,
			"chargedPoints":  chargedPoints,
			"canCancel":      fromUserID == userID && (status == "pending" || status == "accepted"),
		})
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to load transfers")
	}
	return c.JSON(fiber.Map{"requests": requests, "total": total})
}

func (h *TransferHandler) Create(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var req struct {
		MailboxID       string `json:"mailbox_id"`
		MailboxIDCamel  string `json:"mailboxId"`
		ToUserID        string `json:"to_user_id"`
		ToUserIDCamel   string `json:"toUserId"`
		ToUsername      string `json:"to_username"`
		ToUsernameCamel string `json:"toUsername"`
		Note            string `json:"note"`
		Reason          string `json:"reason"`
		KeepMails       *bool  `json:"keep_mails"`
		TransferType    string `json:"transferType"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}

	mailboxID := strings.TrimSpace(req.MailboxID)
	if mailboxID == "" {
		mailboxID = strings.TrimSpace(req.MailboxIDCamel)
	}
	mailboxUUID, err := uuid.Parse(mailboxID)
	if err != nil {
		return fiber.NewError(400, "invalid mailbox id")
	}
	mailboxID = mailboxUUID.String()

	toUserID := strings.TrimSpace(req.ToUserID)
	if toUserID == "" {
		toUserID = strings.TrimSpace(req.ToUserIDCamel)
	}
	toUsername := strings.TrimSpace(req.ToUsername)
	if toUsername == "" {
		toUsername = strings.TrimSpace(req.ToUsernameCamel)
	}
	if toUserID != "" {
		parsed, err := uuid.Parse(toUserID)
		if err != nil {
			return fiber.NewError(400, "invalid target user id")
		}
		toUserID = parsed.String()
	}
	if len([]rune(toUsername)) > 128 {
		return fiber.NewError(400, "target username is too long")
	}
	note := strings.TrimSpace(req.Note)
	if note == "" {
		note = strings.TrimSpace(req.Reason)
	}
	if len([]rune(note)) > 1000 {
		return fiber.NewError(400, "transfer note is too long")
	}

	keepMails := true
	if req.KeepMails != nil {
		keepMails = *req.KeepMails
	}
	if req.TransferType != "" {
		switch req.TransferType {
		case "with_mails":
			if req.KeepMails != nil && !*req.KeepMails {
				return fiber.NewError(400, "conflicting transfer type")
			}
			keepMails = true
		case "without_mails":
			if req.KeepMails != nil && *req.KeepMails {
				return fiber.NewError(400, "conflicting transfer type")
			}
			keepMails = false
		default:
			return fiber.NewError(400, "invalid transfer type")
		}
	}

	if toUserID == "" && toUsername == "" {
		return fiber.NewError(400, "target user is required")
	}

	ctx := c.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "failed to start mailbox transfer")
	}
	defer tx.Rollback(ctx)
	if err := userquota.LockUser(ctx, tx, userID); err != nil {
		return fiber.NewError(500, "failed to lock mailbox owner")
	}

	var ownerID, organizationID string
	if err := tx.QueryRow(ctx, `
		SELECT user_id::text, COALESCE(organization_id::text, '')
		FROM mailboxes WHERE id=$1 FOR UPDATE
	`, mailboxID).Scan(&ownerID, &organizationID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(404, "mailbox not found")
		}
		return fiber.NewError(500, "failed to load mailbox")
	}
	if ownerID != userID {
		return fiber.NewError(403, "forbidden")
	}
	if organizationID != "" {
		return fiber.NewError(400, "organization mailboxes cannot be transferred")
	}

	var resolvedUsername string
	if toUserID != "" {
		err = tx.QueryRow(ctx, `SELECT id::text, username FROM users WHERE id=$1 AND is_active=true`, toUserID).Scan(&toUserID, &resolvedUsername)
	} else {
		err = tx.QueryRow(ctx, `SELECT id::text, username FROM users WHERE username=$1 AND is_active=true`, toUsername).Scan(&toUserID, &resolvedUsername)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(404, "target user not found")
	}
	if err != nil {
		return fiber.NewError(500, "failed to load target user")
	}
	if toUsername != "" && !strings.EqualFold(toUsername, resolvedUsername) {
		return fiber.NewError(400, "target user id and username do not match")
	}
	if toUserID == userID {
		return fiber.NewError(400, "cannot transfer mailbox to yourself")
	}
	var unfinished bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM mailbox_transfers
			WHERE mailbox_id=$1 AND status IN ('pending', 'accepted')
		)
	`, mailboxID).Scan(&unfinished); err != nil {
		return fiber.NewError(500, "failed to check mailbox transfers")
	}
	if unfinished {
		return fiber.NewError(409, "this mailbox already has a pending transfer")
	}

	// Charge the sender upfront; refunded by Reject/Cancel (and by mailbox
	// deletion) so an unfinished transfer never keeps the energy.
	isAdmin, _ := c.Locals("is_admin").(bool)
	charged := 0
	if !isAdmin {
		charged, err = energy.IntSettingChecked(ctx, tx, "transfer_cost_points")
		if err != nil {
			return fiber.NewError(500, "failed to load mailbox transfer price")
		}
		if err := energy.Charge(ctx, tx, userID, charged, "transfer_charge", "邮箱转让扣费"); err != nil {
			if errors.Is(err, energy.ErrInsufficient) {
				return fiber.NewError(402, fmt.Sprintf("能量不足：发起邮箱转让需 %d 能量，请先充值。", charged))
			}
			return fiber.NewError(500, "failed to charge mailbox transfer")
		}
	}

	var id string
	if err := tx.QueryRow(ctx, `
		INSERT INTO mailbox_transfers (mailbox_id, from_user_id, to_user_id, note, keep_mails, charged_points)
		VALUES ($1,$2,$3,$4,$5,$6)
		RETURNING id
	`, mailboxID, userID, toUserID, note, keepMails, charged).Scan(&id); err != nil {
		return fiber.NewError(500, "failed to create mailbox transfer")
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_logs (user_id, action, target_type, target_id, metadata)
		VALUES ($1, 'create_mailbox_transfer', 'mailbox_transfer', $2, $3::jsonb)
	`, userID, id, marshalJSON(fiber.Map{"mailbox_id": mailboxID, "to_user_id": toUserID, "keep_mails": keepMails})); err != nil {
		return fiber.NewError(500, "failed to record mailbox transfer")
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "failed to create mailbox transfer")
	}

	address, fromName := h.transferParties(ctx, mailboxID, userID)
	notify.Push(ctx, h.db, toUserID, notify.TypeMailboxTransfer,
		"收到邮箱转让请求",
		fromName+" 想把邮箱 "+address+" 转让给你，请前往邮箱转让页面处理。",
		"/manage/transfers", "")

	return c.Status(201).JSON(fiber.Map{"id": id, "chargedPoints": charged})
}

// transferParties looks up the mailbox address and a display name for the actor,
// used to write human-readable transfer notifications.
func (h *TransferHandler) transferParties(ctx context.Context, mailboxID, actorID string) (address, actorName string) {
	h.db.QueryRow(ctx, `SELECT COALESCE(address, '') FROM mailboxes WHERE id=$1`, mailboxID).Scan(&address)
	h.db.QueryRow(ctx, `SELECT COALESCE(username, '') FROM users WHERE id=$1`, actorID).Scan(&actorName)
	if actorName == "" {
		actorName = "对方"
	}
	return address, actorName
}

// Accept hands the mailbox over immediately: the sender's request is their
// consent, the recipient's acceptance is theirs, so there is nothing left to
// confirm afterwards.
func (h *TransferHandler) Accept(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	parsedID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(400, "invalid transfer id")
	}
	id := parsedID.String()
	ctx := c.Context()

	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "failed to start mailbox transfer")
	}
	defer tx.Rollback(ctx)

	var fromUserID string
	if err := tx.QueryRow(ctx, `
		SELECT from_user_id::text
		FROM mailbox_transfers
		WHERE id=$1 AND to_user_id=$2 AND status IN ('pending', 'accepted')
	`, id, userID).Scan(&fromUserID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(404, "transfer not found")
		}
		return fiber.NewError(500, "failed to load mailbox transfer")
	}
	lockUsers := []string{fromUserID, userID}
	sort.Strings(lockUsers)
	for _, lockUserID := range lockUsers {
		if err := userquota.LockUser(ctx, tx, lockUserID); err != nil {
			return fiber.NewError(500, "failed to lock mailbox owners")
		}
	}

	var mailboxID, lockedFromUserID string
	var keepMails bool
	if err := tx.QueryRow(ctx, `
		SELECT mailbox_id::text, from_user_id::text, keep_mails
		FROM mailbox_transfers
		WHERE id=$1 AND to_user_id=$2 AND status IN ('pending', 'accepted')
		FOR UPDATE
	`, id, userID).Scan(&mailboxID, &lockedFromUserID, &keepMails); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(404, "transfer not found")
		}
		return fiber.NewError(500, "failed to load mailbox transfer")
	}
	if lockedFromUserID != fromUserID {
		return fiber.NewError(409, "mailbox transfer changed; retry")
	}

	var currentOwner, organizationID string
	if err := tx.QueryRow(ctx, `
		SELECT user_id::text, COALESCE(organization_id::text, '')
		FROM mailboxes WHERE id=$1 FOR UPDATE
	`, mailboxID).Scan(&currentOwner, &organizationID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(409, "mailbox no longer exists")
		}
		return fiber.NewError(500, "failed to load mailbox")
	}
	if currentOwner != fromUserID || organizationID != "" {
		return fiber.NewError(409, "该邮箱已不属于转让发起方，无法接受")
	}
	if err := ensureMailboxReadyForOwnershipChange(ctx, tx, mailboxID); err != nil {
		return err
	}

	if _, err := userquota.LockAndCheckMailboxCreation(ctx, tx, userID); err != nil {
		switch {
		case errors.Is(err, userquota.ErrMailboxQuotaExceeded):
			return fiber.NewError(403, "接收邮箱会超过您的邮箱数量上限")
		case errors.Is(err, userquota.ErrMailboxCooldown):
			return fiber.NewError(403, "接收邮箱会触发您的邮箱数量限制")
		default:
			return fiber.NewError(500, "failed to check recipient mailbox quota")
		}
	}

	attachmentPaths := []string{}
	if !keepMails {
		rows, err := tx.Query(ctx, `
			SELECT COALESCE(storage_path, '')
			FROM attachments
			WHERE mail_id IN (SELECT id FROM mails WHERE mailbox_id=$1)
		`, mailboxID)
		if err != nil {
			return fiber.NewError(500, "failed to load transferred mailbox attachments")
		}
		for rows.Next() {
			var path string
			if err := rows.Scan(&path); err != nil {
				rows.Close()
				return fiber.NewError(500, "failed to read transferred mailbox attachments")
			}
			if path != "" {
				attachmentPaths = append(attachmentPaths, path)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fiber.NewError(500, "failed to read transferred mailbox attachments")
		}
		if _, err := tx.Exec(ctx, `
			DELETE FROM attachments
			WHERE mail_id IN (SELECT id FROM mails WHERE mailbox_id=$1)
		`, mailboxID); err != nil {
			return fiber.NewError(500, "failed to remove transferred mailbox attachments")
		}
		if _, err := tx.Exec(ctx, `DELETE FROM mails WHERE mailbox_id=$1`, mailboxID); err != nil {
			return fiber.NewError(500, "failed to remove transferred mailbox messages")
		}
	}

	// Credentials, automation and sharing were authorized by the previous
	// owner. They must never survive an ownership change.
	for _, query := range []string{
		`DELETE FROM app_passwords WHERE mailbox_id=$1`,
		`DELETE FROM mailbox_shares WHERE mailbox_id=$1`,
		`DELETE FROM auto_replies WHERE mailbox_id=$1`,
		`DELETE FROM send_permission_requests WHERE mailbox_id=$1`,
		`DELETE FROM rules WHERE mailbox_id=$1`,
		`DELETE FROM mail_acl WHERE mailbox_id=$1`,
		`DELETE FROM signatures WHERE mailbox_id=$1`,
		`DELETE FROM mail_labels WHERE mail_id IN (SELECT id FROM mails WHERE mailbox_id=$1)`,
	} {
		if _, err := tx.Exec(ctx, query, mailboxID); err != nil {
			return fiber.NewError(500, "failed to reset transferred mailbox access")
		}
	}

	otherRows, err := tx.Query(ctx, `
		SELECT id::text, from_user_id::text, COALESCE(charged_points, 0)
		FROM mailbox_transfers
		WHERE mailbox_id=$1 AND id<>$2 AND status IN ('pending', 'accepted')
		FOR UPDATE
	`, mailboxID, id)
	if err != nil {
		return fiber.NewError(500, "failed to load duplicate mailbox transfers")
	}
	type duplicateTransfer struct {
		id      string
		ownerID string
		charged int
	}
	duplicates := []duplicateTransfer{}
	for otherRows.Next() {
		var duplicate duplicateTransfer
		if err := otherRows.Scan(&duplicate.id, &duplicate.ownerID, &duplicate.charged); err != nil {
			otherRows.Close()
			return fiber.NewError(500, "failed to read duplicate mailbox transfers")
		}
		duplicates = append(duplicates, duplicate)
	}
	otherRows.Close()
	if err := otherRows.Err(); err != nil {
		return fiber.NewError(500, "failed to read duplicate mailbox transfers")
	}
	for _, duplicate := range duplicates {
		if err := energy.RefundChecked(ctx, tx, duplicate.ownerID, duplicate.charged, "邮箱已完成其他转让，重复请求退费"); err != nil {
			return fiber.NewError(500, "failed to refund duplicate mailbox transfer")
		}
		if _, err := tx.Exec(ctx, `
			UPDATE mailbox_transfers
			SET status='cancelled', charged_points=0,
				note=COALESCE(note, '') || ' | cancelled: mailbox transferred by another request'
			WHERE id=$1
		`, duplicate.id); err != nil {
			return fiber.NewError(500, "failed to close duplicate mailbox transfer")
		}
	}

	// The sender may have transferred or deleted the mailbox in the meantime, so
	// only move it while they still own it.
	tag, err := tx.Exec(ctx, `
		UPDATE mailboxes
		SET user_id=$1,
		    forward_to='',
		    sort_order=(SELECT COALESCE(MAX(sort_order), -1) + 1 FROM mailboxes WHERE user_id=$1 AND organization_id IS NULL),
		    updated_at=NOW()
		WHERE id=$2 AND user_id=$3 AND organization_id IS NULL
	`, userID, mailboxID, fromUserID)
	if err != nil {
		return fiber.NewError(500, "failed to transfer mailbox")
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(409, "该邮箱已不属于转让发起方，无法接受")
	}

	if _, err := tx.Exec(ctx, `
		UPDATE mailbox_transfers
		SET status='completed', accepted_at=COALESCE(accepted_at, NOW()), completed_at=NOW()
		WHERE id=$1
	`, id); err != nil {
		return fiber.NewError(500, "failed to complete mailbox transfer")
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_logs (user_id, action, target_type, target_id, metadata)
		VALUES ($1, 'accept_mailbox_transfer', 'mailbox_transfer', $2, $3::jsonb)
	`, userID, id, marshalJSON(fiber.Map{"mailbox_id": mailboxID, "from_user_id": fromUserID, "keep_mails": keepMails})); err != nil {
		return fiber.NewError(500, "failed to record mailbox transfer")
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "failed to complete mailbox transfer")
	}
	for _, path := range attachmentPaths {
		_ = storage.DeleteAttachment(context.Background(), h.db, path)
	}

	address, toName := h.transferParties(ctx, mailboxID, userID)
	notify.Push(ctx, h.db, fromUserID, notify.TypeMailboxTransfer,
		"邮箱转让已被接受",
		toName+" 已接受邮箱 "+address+" 的转让，该邮箱已归对方所有。",
		"/manage/transfers", "")

	return c.JSON(fiber.Map{"message": "completed"})
}

func (h *TransferHandler) Reject(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	parsedID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(400, "invalid transfer id")
	}
	var req struct {
		Reason string `json:"reason"`
	}
	if len(c.Body()) > 0 {
		if err := c.BodyParser(&req); err != nil {
			return fiber.NewError(400, "invalid request")
		}
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if len([]rune(req.Reason)) > 1000 {
		return fiber.NewError(400, "transfer reason is too long")
	}
	if err := h.closeTransfer(c.Context(), parsedID.String(), userID, "rejected", req.Reason); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"message": "rejected"})
}

func (h *TransferHandler) Cancel(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	parsedID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(400, "invalid transfer id")
	}
	var req struct {
		Reason string `json:"reason"`
	}
	if len(c.Body()) > 0 {
		if err := c.BodyParser(&req); err != nil {
			return fiber.NewError(400, "invalid request")
		}
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if len([]rune(req.Reason)) > 1000 {
		return fiber.NewError(400, "transfer reason is too long")
	}
	if err := h.closeTransfer(c.Context(), parsedID.String(), userID, "cancelled", req.Reason); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"message": "cancelled"})
}

// closeTransfer ends an unfinished transfer as 'rejected' (by the recipient) or
// 'cancelled' (by the sender) and refunds, in the same transaction, whatever
// energy the sender paid when creating it.
func (h *TransferHandler) closeTransfer(ctx context.Context, id, actorID, newStatus, reason string) error {
	var actorColumn, refundNote string
	var allowedStatuses []string
	switch newStatus {
	case "rejected":
		actorColumn, allowedStatuses, refundNote = "to_user_id", []string{"pending"}, "邮箱转让被拒绝退费"
	case "cancelled":
		actorColumn, allowedStatuses, refundNote = "from_user_id", []string{"pending", "accepted"}, "邮箱转让撤回退费"
	default:
		return fiber.NewError(400, "invalid transfer status")
	}
	tag := ""
	if strings.TrimSpace(reason) != "" {
		tag = " | " + newStatus + ": " + reason
	}

	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "failed to close mailbox transfer")
	}
	defer tx.Rollback(ctx)

	var fromUserID, toUserID string
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT from_user_id::text, to_user_id::text
		FROM mailbox_transfers
		WHERE id=$1 AND %s=$2 AND status = ANY($3)
	`, actorColumn), id, actorID, allowedStatuses).Scan(&fromUserID, &toUserID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(404, "transfer not found")
		}
		return fiber.NewError(500, "failed to load mailbox transfer")
	}
	lockUsers := []string{fromUserID, toUserID}
	sort.Strings(lockUsers)
	for _, lockUserID := range lockUsers {
		if err := userquota.LockUser(ctx, tx, lockUserID); err != nil {
			return fiber.NewError(500, "failed to lock mailbox owners")
		}
	}

	var lockedFromUserID, lockedToUserID, mailboxID string
	var charged int
	if err := tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT from_user_id::text, to_user_id::text, mailbox_id::text, COALESCE(charged_points, 0)
		FROM mailbox_transfers
		WHERE id=$1 AND %s=$2 AND status = ANY($3)
		FOR UPDATE
	`, actorColumn), id, actorID, allowedStatuses).Scan(&lockedFromUserID, &lockedToUserID, &mailboxID, &charged); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(404, "transfer not found")
		}
		return fiber.NewError(500, "failed to load mailbox transfer")
	}
	if lockedFromUserID != fromUserID || lockedToUserID != toUserID {
		return fiber.NewError(409, "mailbox transfer changed; retry")
	}
	if _, err := tx.Exec(ctx, `
		UPDATE mailbox_transfers
		SET status=$1, note=COALESCE(note,'') || $2, charged_points=0
		WHERE id=$3
	`, newStatus, tag, id); err != nil {
		return fiber.NewError(500, "failed to close mailbox transfer")
	}
	if err := energy.RefundChecked(ctx, tx, fromUserID, charged, refundNote); err != nil {
		return fiber.NewError(500, "failed to refund transfer")
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "failed to close mailbox transfer")
	}

	// Tell the party who did not act. Rejecting is the recipient's decision, so
	// the sender hears about it; cancelling is the sender's, so the recipient does.
	address, actorName := h.transferParties(ctx, mailboxID, actorID)
	recipient, title, body := fromUserID, "邮箱转让被拒绝", actorName+" 拒绝了邮箱 "+address+" 的转让。"
	if newStatus == "cancelled" {
		recipient = toUserID
		title = "邮箱转让已撤回"
		body = actorName + " 撤回了邮箱 " + address + " 的转让请求。"
	}
	if strings.TrimSpace(reason) != "" {
		body += "原因：" + strings.TrimSpace(reason)
	}
	notify.Push(ctx, h.db, recipient, notify.TypeMailboxTransfer, title, body, "/manage/transfers", "")

	return nil
}

// ensureMailboxReadyForOwnershipChange runs while the caller holds the mailbox
// row lock. Send/storage reservations retain a key-share lock while they are
// created, so checking after that lock is acquired closes the race with SMTP
// network work that would otherwise be orphaned by delete or transfer.
func ensureMailboxReadyForOwnershipChange(ctx context.Context, tx pgx.Tx, mailboxID string) error {
	var busy bool
	if err := tx.QueryRow(ctx, `
		SELECT
			EXISTS (
				SELECT 1 FROM user_send_quota_reservations
				WHERE mailbox_id=$1 AND status='pending'
			)
			OR EXISTS (
				SELECT 1 FROM organization_send_quota_reservations
				WHERE mailbox_id=$1 AND status='pending'
			)
			OR EXISTS (
				SELECT 1 FROM storage_quota_reservations
				WHERE mailbox_id=$1 AND expires_at > NOW()
			)
			OR EXISTS (
				SELECT 1 FROM blocked_mails
				WHERE mailbox_id=$1 AND status='releasing'
			)
	`, mailboxID).Scan(&busy); err != nil {
		return fiber.NewError(500, "failed to check mailbox activity")
	}
	if busy {
		return fiber.NewError(409, "邮箱正在处理邮件或保存附件，请稍后重试")
	}
	return nil
}

// ─── Cleanup ─────────────────────────────────────────────────────────────────

type CleanupHandler struct{ db *pgxpool.Pool }

func NewCleanupHandler(db *pgxpool.Pool) *CleanupHandler { return &CleanupHandler{db: db} }

func (h *CleanupHandler) GetStats(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var mailCount int64
	ctx := c.Context()
	if err := h.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM mails m
		JOIN mailboxes mb ON mb.id=m.mailbox_id
		WHERE mb.user_id=$1 AND mb.organization_id IS NULL AND m.is_deleted=false
	`, userID).Scan(&mailCount); err != nil {
		return fiber.NewError(500, "failed to load cleanup statistics")
	}
	usedBytes, err := userquota.UsedBytes(ctx, h.db, userID)
	if err != nil {
		return fiber.NewError(500, "failed to load storage usage")
	}
	var pendingCount int64
	if err := h.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM mails m JOIN mailboxes mb ON mb.id=m.mailbox_id
		WHERE mb.user_id=$1 AND mb.organization_id IS NULL AND m.cleanup_at IS NOT NULL AND m.keep_forever=false
	`, userID).Scan(&pendingCount); err != nil {
		return fiber.NewError(500, "failed to load pending cleanup statistics")
	}
	return c.JSON(fiber.Map{"used_bytes": usedBytes, "mail_count": mailCount, "pending_count": pendingCount})
}

func (h *CleanupHandler) GetPending(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	hardDeleteDays := getAdminIntSetting(h.db, "cleanup_days", 180)

	rows, err := h.db.Query(c.Context(), `
		SELECT
			m.id::text,
			COALESCE(m.subject, '') as subject,
			m.from_addr,
			m.size_bytes,
			m.cleanup_at,
			m.received_at,
			'time_cleanup'::text as reason,
			CASE
				WHEN m.cleanup_at <= NOW() THEN 'at_risk'
				ELSE 'pending_delete'
			END as status
		FROM mails m
		JOIN mailboxes mb ON mb.id = m.mailbox_id
		WHERE mb.user_id = $1
		  AND mb.organization_id IS NULL
		  AND m.cleanup_at IS NOT NULL
		  AND m.keep_forever = false
		ORDER BY m.cleanup_at ASC
		LIMIT 200
	`, userID)
	if err != nil {
		return fiber.NewError(500, "failed to load pending cleanup")
	}
	defer rows.Close()

	var mails []fiber.Map
	for rows.Next() {
		var (
			id, subject, fromAddr, reason, status string
			sizeBytes                             int64
			cleanupAt, receivedAt                 *time.Time
		)
		if err := rows.Scan(&id, &subject, &fromAddr, &sizeBytes, &cleanupAt, &receivedAt, &reason, &status); err != nil {
			return fiber.NewError(500, "failed to read pending cleanup")
		}
		mails = append(mails, fiber.Map{
			"id":                id,
			"subject":           subject,
			"from_addr":         fromAddr,
			"size_bytes":        sizeBytes,
			"cleanup_at":        cleanupAt,
			"estimatedDeleteAt": cleanupAt,
			"received_at":       receivedAt,
			"reason":            reason,
			"status":            status,
		})
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to load pending cleanup")
	}
	if mails == nil {
		mails = []fiber.Map{}
	}
	return c.JSON(fiber.Map{
		"mails":          mails,
		"hardDeleteDays": hardDeleteDays,
	})
}

func (h *CleanupHandler) Schedule(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var req struct {
		MailIDs []string `json:"mail_ids"`
		Days    int      `json:"days"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if len(req.MailIDs) == 0 {
		return fiber.NewError(400, "mail_ids required")
	}
	if len(req.MailIDs) > 500 {
		return fiber.NewError(400, "too many mail ids")
	}
	if req.Days < 1 || req.Days > 3650 {
		return fiber.NewError(400, "cleanup days must be between 1 and 3650")
	}
	canonicalIDs := make([]string, 0, len(req.MailIDs))
	seen := make(map[string]struct{}, len(req.MailIDs))
	for _, rawID := range req.MailIDs {
		parsed, err := uuid.Parse(strings.TrimSpace(rawID))
		if err != nil {
			return fiber.NewError(400, "invalid mail id")
		}
		id := parsed.String()
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		canonicalIDs = append(canonicalIDs, id)
	}
	cleanupAt := time.Now().AddDate(0, 0, req.Days)
	cmd, err := h.db.Exec(c.Context(), `
		UPDATE mails
		SET cleanup_at=$1
		WHERE id::text = ANY($2)
		  AND mailbox_id IN (SELECT id FROM mailboxes WHERE user_id=$3 AND organization_id IS NULL)
	`, cleanupAt, canonicalIDs, userID)
	if err != nil {
		return fiber.NewError(500, "failed to schedule cleanup")
	}
	return c.JSON(fiber.Map{"message": fmt.Sprintf("scheduled %d mails", cmd.RowsAffected())})
}

func (h *CleanupHandler) Cancel(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	parsedID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(400, "invalid mail id")
	}
	id := parsedID.String()
	cmd, err := h.db.Exec(c.Context(), `
		UPDATE mails
		SET cleanup_at=NULL
		WHERE id=$1
		  AND mailbox_id IN (SELECT id FROM mailboxes WHERE user_id=$2 AND organization_id IS NULL)
	`, id, userID)
	if err != nil {
		return fiber.NewError(500, "failed to cancel cleanup")
	}
	if cmd.RowsAffected() == 0 {
		return fiber.NewError(404, "mail not found")
	}
	return c.JSON(fiber.Map{"message": "cancelled"})
}

func (h *CleanupHandler) KeepForever(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	parsedID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(400, "invalid mail id")
	}
	id := parsedID.String()
	cmd, err := h.db.Exec(c.Context(), `
		UPDATE mails
		SET keep_forever=true, cleanup_at=NULL
		WHERE id=$1
		  AND mailbox_id IN (SELECT id FROM mailboxes WHERE user_id=$2 AND organization_id IS NULL)
	`, id, userID)
	if err != nil {
		return fiber.NewError(500, "failed to update cleanup rule")
	}
	if cmd.RowsAffected() == 0 {
		return fiber.NewError(404, "mail not found")
	}
	return c.JSON(fiber.Map{"message": "marked keep forever"})
}

// ─── Helpers ────────────────────────────────────────────────────────────────

func parseInt(s string, def int) int {
	s = strings.Trim(s, `"`)
	if v, err := strconv.Atoi(s); err == nil {
		return v
	}
	return def
}

func parseQueryLimit(raw string, def int, max int) int {
	v := parseInt(raw, def)
	if v <= 0 {
		return def
	}
	if v > max {
		return max
	}
	return v
}

func parseQueryDateStart(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, false
	}
	t, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func parseQueryDateEnd(raw string) (time.Time, bool) {
	t, ok := parseQueryDateStart(raw)
	if !ok {
		return time.Time{}, false
	}
	return t.AddDate(0, 0, 1), true
}

func queryValue(c *fiber.Ctx, key string) string {
	if value := strings.TrimSpace(c.Query(key)); value != "" {
		return value
	}
	values, err := neturl.ParseQuery(string(c.Context().URI().QueryString()))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(values.Get(key))
}

func normalizeAdminSettingValue(key string, value interface{}) interface{} {
	if strings.HasPrefix(key, "user_auto_reply:") || key == "sys_blacklists" || key == "quota_level_templates" || key == "external_level_policy" {
		return value
	}

	switch key {
	case "registration_enabled", "tls_enabled", "antispam_enabled", "antispam_reject_enabled", "send_requires_approval",
		"email_verification_enabled", "epay_enabled", "bepusdt_enabled", "org_branding_enabled", "turnstile_enabled", "system_smtp_enabled":
		return normalizeBoolLike(value)
	case "cleanup_days", "default_quota_storage_mb", "default_quota_mailboxes", "default_quota_send_per_day", "imap_rate_limit_per_minute", "pop3_rate_limit_per_minute", "mailbox_cooldown_threshold", "attachment_retention_days",
		"org_create_min_level", "org_max_per_user", "org_grace_days", "org_retention_days", "email_cost_points", "transfer_cost_points",
		"email_code_ttl_minutes", "email_code_resend_seconds", "email_code_daily_limit", "registration_ip_hourly_limit", "registration_ip_daily_limit", "system_smtp_port":
		return normalizeIntLike(value)
	case "default_domain", "mail_server_hostname", "tls_cert_pem", "tls_cert_key", "default_image_host_api_url", "default_image_host_api_key", "default_image_host_strategy_id",
		"attachment_storage_driver", "attachment_s3_endpoint", "attachment_s3_region", "attachment_s3_bucket", "attachment_s3_access_key_id", "attachment_s3_secret_access_key", "attachment_s3_prefix",
		"antispam_rspamd_url", "antispam_sender_whitelist", "antispam_sender_blacklist",
		"system_mail_from", "system_mail_from_name", "system_smtp_host", "system_smtp_security", "system_smtp_username", "system_smtp_password", "brand_name", "brand_site_url", "brand_logo_url",
		"nodeloc_payment_id", "nodeloc_payment_token", "nodeloc_payment_secret", "nodeloc_payment_base",
		"epay_api_url", "epay_pid", "epay_key", "epay_pay_types", "bepusdt_api_url", "bepusdt_token",
		"turnstile_site_key", "turnstile_secret_key":
		return normalizeStringLike(value)
	case "antispam_junk_score", "antispam_reject_score":
		return normalizeFloatLike(value)
	default:
		return value
	}
}

func normalizeStringLike(value interface{}) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return unwrapJSONString(v)
	default:
		return unwrapJSONString(fmt.Sprintf("%v", v))
	}
}

func normalizeIntLike(value interface{}) int {
	switch v := value.(type) {
	case int:
		return v
	case int32:
		return int(v)
	case int64:
		return int(v)
	case float64:
		return int(v)
	case string:
		return parseInt(unwrapJSONString(v), 0)
	default:
		return parseInt(unwrapJSONString(fmt.Sprintf("%v", v)), 0)
	}
}

func normalizeBoolLike(value interface{}) bool {
	switch v := value.(type) {
	case bool:
		return v
	case string:
		return strings.EqualFold(unwrapJSONString(v), "true")
	default:
		return strings.EqualFold(unwrapJSONString(fmt.Sprintf("%v", v)), "true")
	}
}

func normalizeFloatLike(value interface{}) float64 {
	switch v := value.(type) {
	case int:
		return float64(v)
	case int32:
		return float64(v)
	case int64:
		return float64(v)
	case float64:
		return v
	case float32:
		return float64(v)
	case string:
		if parsed, err := strconv.ParseFloat(unwrapJSONString(v), 64); err == nil {
			return parsed
		}
		return 0
	default:
		if parsed, err := strconv.ParseFloat(unwrapJSONString(fmt.Sprintf("%v", v)), 64); err == nil {
			return parsed
		}
		return 0
	}
}

func unwrapJSONString(value string) string {
	current := strings.TrimSpace(value)
	for i := 0; i < 3; i++ {
		var decoded string
		if len(current) >= 2 && current[0] == '"' && json.Unmarshal([]byte(current), &decoded) == nil {
			current = decoded
			continue
		}
		break
	}
	return current
}

func marshalJSON(v interface{}) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func normalizeAutoReplyPayload(v interface{}) (map[string]interface{}, error) {
	raw, ok := v.(map[string]interface{})
	if !ok {
		return nil, fiber.NewError(400, "invalid auto reply settings")
	}
	allowed := map[string]struct{}{
		"is_enabled": {}, "enabled": {}, "reply_scope": {}, "replyScope": {},
		"subject": {}, "content": {}, "bodyText": {}, "start_at": {},
		"startAt": {}, "end_at": {}, "endAt": {}, "reply_once": {},
	}
	for key := range raw {
		if _, ok := allowed[key]; !ok {
			return nil, fiber.NewError(400, "unsupported auto reply setting: "+key)
		}
	}
	for _, key := range []string{"subject", "content", "bodyText", "reply_scope", "replyScope"} {
		if value, exists := raw[key]; exists {
			if _, ok := value.(string); !ok {
				return nil, fiber.NewError(400, key+" must be a string")
			}
		}
	}
	for _, key := range []string{"is_enabled", "enabled", "reply_once"} {
		if value, exists := raw[key]; exists {
			if _, ok := value.(bool); !ok {
				return nil, fiber.NewError(400, key+" must be a boolean")
			}
		}
	}
	readString := func(keys ...string) (string, error) {
		for _, key := range keys {
			value, exists := raw[key]
			if !exists || value == nil {
				continue
			}
			text, ok := value.(string)
			if !ok {
				return "", fiber.NewError(400, key+" must be a string")
			}
			return text, nil
		}
		return "", nil
	}
	subject, err := readString("subject")
	if err != nil {
		return nil, err
	}
	subject = strings.TrimSpace(subject)
	if len(subject) > 998 {
		return nil, fiber.NewError(400, "auto reply subject is too long")
	}
	content, err := readString("content", "bodyText")
	if err != nil {
		return nil, err
	}
	if len(content) > 1024*1024 {
		return nil, fiber.NewError(400, "auto reply content is too long")
	}
	replyScope, err := readString("reply_scope", "replyScope")
	if err != nil {
		return nil, err
	}
	replyScope = strings.TrimSpace(replyScope)
	if replyScope == "" {
		replyScope = "all"
	}
	if replyScope != "all" && replyScope != "external_only" {
		return nil, fiber.NewError(400, "invalid auto reply scope")
	}
	readBool := func(fallback bool, keys ...string) (bool, error) {
		for _, key := range keys {
			value, exists := raw[key]
			if !exists || value == nil {
				continue
			}
			flag, ok := value.(bool)
			if !ok {
				return false, fiber.NewError(400, key+" must be a boolean")
			}
			return flag, nil
		}
		return fallback, nil
	}
	enabled, err := readBool(false, "is_enabled", "enabled")
	if err != nil {
		return nil, err
	}
	replyOnce, err := readBool(true, "reply_once")
	if err != nil {
		return nil, err
	}
	for _, key := range []string{"start_at", "startAt", "end_at", "endAt"} {
		if value, exists := raw[key]; exists && value != nil {
			if _, ok := value.(string); !ok {
				return nil, fiber.NewError(400, key+" must be an RFC3339 string or null")
			}
		}
	}

	startAt, err := normalizeOptionalTime(raw["start_at"], raw["startAt"])
	if err != nil {
		return nil, fiber.NewError(400, "invalid auto reply start time")
	}
	endAt, err := normalizeOptionalTime(raw["end_at"], raw["endAt"])
	if err != nil {
		return nil, fiber.NewError(400, "invalid auto reply end time")
	}
	if startAt != nil && endAt != nil && endAt.Before(*startAt) {
		return nil, fiber.NewError(400, "auto reply end time must be after start time")
	}

	return map[string]interface{}{
		"is_enabled":  enabled,
		"reply_scope": replyScope,
		"subject":     subject,
		"content":     content,
		"start_at":    startAt,
		"end_at":      endAt,
		"reply_once":  replyOnce,
	}, nil
}

func normalizeOptionalTime(values ...interface{}) (*time.Time, error) {
	for _, value := range values {
		if value == nil {
			continue
		}
		switch v := value.(type) {
		case time.Time:
			return &v, nil
		case string:
			text := strings.TrimSpace(v)
			if text == "" {
				continue
			}
			layouts := []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04", "2006-01-02 15:04:05"}
			for _, layout := range layouts {
				if parsed, err := time.Parse(layout, text); err == nil {
					return &parsed, nil
				}
			}
			return nil, fmt.Errorf("invalid time")
		}
	}
	return nil, nil
}

func truthy(v interface{}) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return strings.EqualFold(strings.TrimSpace(t), "true") || strings.TrimSpace(t) == "1"
	case float64:
		return t != 0
	case int:
		return t != 0
	default:
		return false
	}
}

func decodeSettingValue(v []byte) interface{} {
	var decoded interface{}
	if err := json.Unmarshal(v, &decoded); err == nil {
		return decoded
	}
	return string(v)
}

func loadUserAutoReply(ctx context.Context, db *pgxpool.Pool, userID string) (map[string]interface{}, error) {
	key := fmt.Sprintf("user_auto_reply:%s", userID)
	var raw []byte
	if err := db.QueryRow(ctx, `SELECT value FROM settings WHERE key=$1`, key).Scan(&raw); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return map[string]interface{}{}, nil
		}
		return nil, err
	}
	if decoded, ok := decodeSettingValue(raw).(map[string]interface{}); ok {
		return decoded, nil
	}
	return nil, fmt.Errorf("stored auto reply settings are invalid")
}

func generatePassword() string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789!@#$%"
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return uuid.NewString()[:16]
	}
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b)
}

type quotaLevelTemplate struct {
	StorageMB  int `json:"storage_mb"`
	Mailboxes  int `json:"mailboxes"`
	SendPerDay int `json:"send_per_day"`
}

// getQuotaLevelTemplate is retained for the unauthenticated public-config
// response, which has no user ID to pass to userquota.Resolve.
func getQuotaLevelTemplate(db *pgxpool.Pool, level int) quotaLevelTemplate {
	var raw []byte
	if err := db.QueryRow(context.Background(), `SELECT value FROM settings WHERE key='quota_level_templates'`).Scan(&raw); err != nil || len(raw) == 0 {
		return quotaLevelTemplate{}
	}
	templates := map[string]quotaLevelTemplate{}
	if err := json.Unmarshal(raw, &templates); err != nil {
		return quotaLevelTemplate{}
	}
	return templates[strconv.Itoa(level)]
}

func getAdminIntSetting(db *pgxpool.Pool, key string, def int) int {
	var raw string
	if err := db.QueryRow(context.Background(), `SELECT value FROM settings WHERE key=$1`, key).Scan(&raw); err != nil {
		return def
	}
	return parseInt(raw, def)
}

func getAdminBoolSetting(db *pgxpool.Pool, key string, def bool) bool {
	var raw string
	if err := db.QueryRow(context.Background(), `SELECT value FROM settings WHERE key=$1`, key).Scan(&raw); err != nil {
		return def
	}
	switch strings.ToLower(strings.TrimSpace(unwrapJSONString(raw))) {
	case "true", "1":
		return true
	case "false", "0":
		return false
	default:
		return def
	}
}

func getAdminStringSetting(db *pgxpool.Pool, key string, def string) string {
	var raw string
	if err := db.QueryRow(context.Background(), `SELECT value FROM settings WHERE key=$1`, key).Scan(&raw); err != nil {
		return def
	}
	value := unwrapJSONString(raw)
	if strings.TrimSpace(value) == "" {
		return def
	}
	if isSensitiveAdminSetting(key) {
		decrypted, err := settingsecret.Decrypt(key, value)
		if err != nil || strings.TrimSpace(decrypted) == "" {
			return def
		}
		return decrypted
	}
	return value
}

func (h *UserHandler) AdminGetAuditLogs(c *fiber.Ctx) error {
	limit := parseQueryLimit(c.Query("limit"), 200, 400)
	args := []interface{}{}
	conditions := []string{"1=1"}

	if action := strings.TrimSpace(queryValue(c, "action")); action != "" {
		args = append(args, action)
		conditions = append(conditions, fmt.Sprintf("a.action = $%d", len(args)))
	}

	if q := strings.TrimSpace(queryValue(c, "q")); q != "" {
		args = append(args, "%"+strings.ToLower(q)+"%")
		conditions = append(conditions, fmt.Sprintf(`(
			LOWER(COALESCE(u.username, '')) LIKE $%d OR
			LOWER(COALESCE(a.action, '')) LIKE $%d OR
			LOWER(COALESCE(a.target_type, '')) LIKE $%d OR
			LOWER(COALESCE(a.ip_addr::text, '')) LIKE $%d OR
			LOWER(COALESCE(a.user_agent, '')) LIKE $%d OR
			LOWER(COALESCE(a.metadata::text, '')) LIKE $%d
		)`, len(args), len(args), len(args), len(args), len(args), len(args)))
	}

	if dateFrom, ok := parseQueryDateStart(queryValue(c, "date_from")); ok {
		args = append(args, dateFrom)
		conditions = append(conditions, fmt.Sprintf("a.created_at >= $%d", len(args)))
	}

	if dateTo, ok := parseQueryDateEnd(queryValue(c, "date_to")); ok {
		args = append(args, dateTo)
		conditions = append(conditions, fmt.Sprintf("a.created_at < $%d", len(args)))
	}

	where := strings.Join(conditions, " AND ")

	type AuditLog struct {
		ID         string                 `json:"id"`
		UserID     string                 `json:"user_id"`
		Username   string                 `json:"username"`
		Action     string                 `json:"action"`
		TargetType string                 `json:"target_type"`
		TargetID   *string                `json:"target_id"`
		Metadata   map[string]interface{} `json:"metadata"`
		IpAddr     *string                `json:"ip_addr"`
		UserAgent  *string                `json:"user_agent"`
		CreatedAt  time.Time              `json:"created_at"`
	}

	scanLogs := func(rows pgx.Rows) ([]AuditLog, error) {
		logs := []AuditLog{}
		if rows != nil {
			defer rows.Close()
			for rows.Next() {
				var l AuditLog
				var userID, targetType *string
				var username *string
				if err := rows.Scan(&l.ID, &userID, &username, &l.Action, &targetType, &l.TargetID, &l.Metadata, &l.IpAddr, &l.UserAgent, &l.CreatedAt); err != nil {
					return nil, err
				}
				if userID != nil {
					l.UserID = *userID
				}
				if targetType != nil {
					l.TargetType = *targetType
				}
				if username != nil {
					l.Username = *username
				} else {
					l.Username = "Unknown/System"
				}
				logs = append(logs, l)
			}
			if err := rows.Err(); err != nil {
				return nil, err
			}
		}
		return logs, nil
	}

	// Paginated mode is opt-in via ?page= (keeps the legacy array shape otherwise).
	if c.Query("page") != "" {
		page, _ := strconv.Atoi(c.Query("page", "1"))
		if page < 1 {
			page = 1
		}
		perPage, _ := strconv.Atoi(c.Query("per_page", "50"))
		if perPage < 1 || perPage > 400 {
			perPage = 50
		}
		var total int
		if err := h.db.QueryRow(c.Context(),
			fmt.Sprintf(`SELECT count(*) FROM audit_logs a LEFT JOIN users u ON a.user_id = u.id WHERE %s`, where),
			args...).Scan(&total); err != nil {
			return fiber.NewError(500, "failed to count audit logs")
		}

		dataArgs := append(append([]interface{}{}, args...), perPage, (page-1)*perPage)
		rows, err := h.db.Query(c.Context(), fmt.Sprintf(`
			SELECT a.id, a.user_id, u.username, a.action, a.target_type, a.target_id, a.metadata, a.ip_addr, a.user_agent, a.created_at
			FROM audit_logs a
			LEFT JOIN users u ON a.user_id = u.id
			WHERE %s
			ORDER BY a.created_at DESC
			LIMIT $%d OFFSET $%d
		`, where, len(args)+1, len(args)+2), dataArgs...)
		if err != nil {
			return fiber.NewError(500, "failed to load audit logs")
		}
		items, err := scanLogs(rows)
		if err != nil {
			return fiber.NewError(500, "failed to read audit logs")
		}
		return c.JSON(fiber.Map{
			"items":    items,
			"total":    total,
			"page":     page,
			"per_page": perPage,
		})
	}

	args = append(args, limit)
	rows, err := h.db.Query(c.Context(), fmt.Sprintf(`
		SELECT a.id, a.user_id, u.username, a.action, a.target_type, a.target_id, a.metadata, a.ip_addr, a.user_agent, a.created_at
		FROM audit_logs a
		LEFT JOIN users u ON a.user_id = u.id
		WHERE %s
		ORDER BY a.created_at DESC
		LIMIT $%d
	`, where, len(args)), args...)
	if err != nil {
		return fiber.NewError(500, "failed to load audit logs")
	}
	items, err := scanLogs(rows)
	if err != nil {
		return fiber.NewError(500, "failed to read audit logs")
	}
	return c.JSON(items)
}

func (h *UserHandler) GetUserAuditLogs(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	action := strings.TrimSpace(c.Query("action"))

	// Paginated mode is opt-in via ?page= so the legacy array shape stays
	// backward compatible for callers that don't paginate.
	paginated := c.Query("page") != ""
	page, _ := strconv.Atoi(c.Query("page", "1"))
	if page < 1 {
		page = 1
	}
	perPage, _ := strconv.Atoi(c.Query("per_page", "10"))
	if perPage < 1 || perPage > 100 {
		perPage = 10
	}
	limit := 50
	offset := 0
	if paginated {
		limit = perPage
		offset = (page - 1) * perPage
	}

	rows, err := h.db.Query(c.Context(), `
		SELECT id, action, target_type, target_id, metadata, host(ip_addr) AS ip_addr, user_agent, created_at
		FROM audit_logs
		WHERE user_id = $1 AND ($2 = '' OR action = $2)
		ORDER BY created_at DESC
		LIMIT $3 OFFSET $4
	`, userID, action, limit, offset)
	if err != nil {
		return fiber.NewError(500, "failed to load audit logs")
	}
	defer rows.Close()

	type UserAuditLog struct {
		ID         string                 `json:"id"`
		Action     string                 `json:"action"`
		TargetType string                 `json:"target_type"`
		TargetID   *string                `json:"target_id"`
		Metadata   map[string]interface{} `json:"metadata"`
		IpAddr     *string                `json:"ip_addr"`
		UserAgent  *string                `json:"user_agent"`
		CreatedAt  time.Time              `json:"created_at"`
	}

	logs := []UserAuditLog{}
	for rows.Next() {
		var l UserAuditLog
		if err := rows.Scan(&l.ID, &l.Action, &l.TargetType, &l.TargetID, &l.Metadata, &l.IpAddr, &l.UserAgent, &l.CreatedAt); err != nil {
			return fiber.NewError(500, "failed to read audit logs")
		}
		logs = append(logs, l)
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to load audit logs")
	}

	if !paginated {
		return c.JSON(logs)
	}

	var total int
	if err := h.db.QueryRow(c.Context(), `
		SELECT count(*) FROM audit_logs
		WHERE user_id = $1 AND ($2 = '' OR action = $2)
	`, userID, action).Scan(&total); err != nil {
		return fiber.NewError(500, "failed to count audit logs")
	}

	return c.JSON(fiber.Map{
		"items":    logs,
		"total":    total,
		"page":     page,
		"per_page": perPage,
	})
}
