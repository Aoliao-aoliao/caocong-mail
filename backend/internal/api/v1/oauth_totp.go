package v1

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/nodemail/backend/internal/auth"
	"github.com/redis/go-redis/v9"
)

const oauthTOTPCookie = "oauth_totp_challenge"
const oauthTOTPPath = "/api/v1/auth/oauth/totp/verify"
const oauthTOTPTTL = 5 * time.Minute

type oauthTOTPChallenge struct {
	UserID   string `json:"user_id"`
	Provider string `json:"provider"`
	IssuedAt int64  `json:"issued_at"`
}

func oauthTOTPKey(token string) string {
	digest := sha256.Sum256([]byte(token))
	return "oauth_totp:" + hex.EncodeToString(digest[:])
}

func (h *AuthHandler) finishOAuthLogin(c *fiber.Ctx, result *auth.OAuthLoginResult, provider string) error {
	if !result.User.TOTPEnabled {
		h.writeLoginAudit(c, result.User.ID, "oauth:"+provider)
		return h.respondWithTokens(c, result.User, fiber.Map{"is_new_user": result.IsNewUser})
	}
	// OAuth proves the first factor only. Keep the pending identity server-side
	// and issue no access/refresh credential until the local factor is verified.
	if h.rdb == nil {
		return fiber.NewError(503, "两步验证服务暂时不可用")
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return fiber.NewError(503, "两步验证服务暂时不可用")
	}
	token := base64.RawURLEncoding.EncodeToString(secret)
	payload, err := json.Marshal(oauthTOTPChallenge{UserID: result.User.ID.String(), Provider: provider, IssuedAt: time.Now().UnixNano()})
	if err != nil {
		return err
	}
	if err := h.rdb.Set(c.Context(), oauthTOTPKey(token), payload, oauthTOTPTTL).Err(); err != nil {
		return fiber.NewError(503, "两步验证服务暂时不可用")
	}
	c.Cookie(&fiber.Cookie{Name: oauthTOTPCookie, Value: token, Path: oauthTOTPPath,
		HTTPOnly: true, Secure: isCookieSecure(c), SameSite: "Strict", Expires: time.Now().Add(oauthTOTPTTL)})
	return c.JSON(fiber.Map{"requires_totp": true})
}

func (h *AuthHandler) VerifyOAuthTOTP(c *fiber.Ctx) error {
	var req struct {
		Code string `json:"code"`
	}
	if err := c.BodyParser(&req); err != nil || len(strings.TrimSpace(req.Code)) != 6 {
		return fiber.NewError(400, "请输入六位两步验证码")
	}
	token := c.Cookies(oauthTOTPCookie)
	if len(token) != 43 {
		return fiber.NewError(401, "请重新进行第三方登录")
	}
	if h.rdb == nil {
		return fiber.NewError(503, "两步验证服务暂时不可用")
	}
	payload, err := h.rdb.Get(c.Context(), oauthTOTPKey(token)).Result()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			return fiber.NewError(503, "两步验证服务暂时不可用")
		}
		return fiber.NewError(401, "第三方登录验证已失效，请重新登录")
	}
	var challenge oauthTOTPChallenge
	if json.Unmarshal([]byte(payload), &challenge) != nil || challenge.UserID == "" || challenge.IssuedAt <= 0 {
		return fiber.NewError(401, "第三方登录验证已失效，请重新登录")
	}
	if err := h.svc.ReserveStepUpAttempt(c.Context(), challenge.UserID, c.IP()); err != nil {
		if errors.Is(err, auth.ErrStepUpLocked) {
			return fiber.NewError(429, "尝试次数过多，请稍后重试")
		}
		return fiber.NewError(503, "两步验证服务暂时不可用")
	}
	user, err := h.svc.GetUserByID(c.Context(), challenge.UserID)
	if err != nil || !user.IsActive || !user.TOTPEnabled {
		return fiber.NewError(401, "账号验证状态已变化，请重新登录")
	}
	if h.svc.ValidateTokenForUser(&auth.Claims{UserID: challenge.UserID, IssuedAtNanos: challenge.IssuedAt}, user) != nil {
		return fiber.NewError(401, "登录已失效，请重新登录")
	}
	var secret string
	if err := h.db.QueryRow(c.Context(), `SELECT COALESCE(totp_secret, '') FROM users WHERE id=$1 AND totp_enabled AND is_active`, challenge.UserID).Scan(&secret); err != nil {
		return fiber.NewError(401, "账号验证状态已变化，请重新登录")
	}
	if !auth.ValidateTOTP(req.Code, secret) {
		return fiber.NewError(401, "两步验证码错误，请重试")
	}
	// Exactly one concurrent request may consume the challenge. Errors fail
	// closed, and expired/replayed challenges can never mint another session.
	consumed, err := h.rdb.GetDel(c.Context(), oauthTOTPKey(token)).Result()
	if err != nil || consumed != payload {
		return fiber.NewError(401, "第三方登录验证已失效，请重新登录")
	}
	c.Cookie(&fiber.Cookie{Name: oauthTOTPCookie, Value: "", Path: oauthTOTPPath,
		HTTPOnly: true, Secure: isCookieSecure(c), SameSite: "Strict", Expires: time.Now().Add(-time.Hour)})
	h.writeLoginAudit(c, user.ID, "oauth:"+challenge.Provider+":totp")
	return h.respondWithTokens(c, user, fiber.Map{"is_new_user": false})
}
