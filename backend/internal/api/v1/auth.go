package v1

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog/log"

	"github.com/nodemail/backend/internal/auth"
	"github.com/nodemail/backend/internal/cryptu"
	"github.com/nodemail/backend/internal/mailer"
	"github.com/nodemail/backend/internal/models"
	"github.com/nodemail/backend/internal/turnstile"
	"github.com/nodemail/backend/internal/weburl"
)

type AuthHandler struct {
	svc *auth.Service
	db  *pgxpool.Pool
	rdb *redis.Client
}

type oauthProviderUpsertRequest struct {
	Name         string `json:"name"`
	DisplayName  string `json:"display_name"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	AuthURL      string `json:"auth_url"`
	TokenURL     string `json:"token_url"`
	UserinfoURL  string `json:"userinfo_url"`
	Scopes       string `json:"scopes"`
	IsEnabled    bool   `json:"is_enabled"`
}

func NewAuthHandler(svc *auth.Service, db *pgxpool.Pool, rdb *redis.Client) *AuthHandler {
	return &AuthHandler{svc: svc, db: db, rdb: rdb}
}

// guardTurnstile enforces the bot challenge on the endpoints that create
// accounts or accept credentials. It is a no-op until an administrator has
// both enabled the feature and supplied a key pair.
func (h *AuthHandler) guardTurnstile(c *fiber.Ctx, token string) error {
	cfg := turnstile.Load(c.Context(), h.db)
	if cfg.Misconfigured() {
		log.Error().Msg("turnstile is enabled but its key pair is incomplete")
		return fiber.NewError(503, "人机验证配置不完整，请联系管理员")
	}
	if !cfg.Active() {
		return nil
	}
	if strings.TrimSpace(token) == "" {
		return fiber.NewError(400, "请先完成人机验证")
	}
	if err := turnstile.Verify(c.Context(), cfg.SecretKey, token, c.IP()); err != nil {
		if errors.Is(err, turnstile.ErrUnavailable) {
			log.Error().Err(err).Msg("turnstile: could not reach siteverify")
			return fiber.NewError(503, "人机验证服务暂时不可用，请稍后重试")
		}
		log.Warn().Err(err).Str("ip", c.IP()).Msg("turnstile: challenge rejected")
		return fiber.NewError(400, "人机验证未通过，请重新验证")
	}
	return nil
}

type oauthChallengeRequest struct {
	State          string `json:"state"`
	TurnstileToken string `json:"turnstile_token"`
}

// OAuthChallenge turns Cloudflare's single-use browser token into an opaque,
// server-side launch proof. The proof is bound to this browser, IP, provider,
// state and flow purpose and is consumed by OAuthURL.
func (h *AuthHandler) OAuthChallenge(c *fiber.Ctx) error {
	return h.issueOAuthChallenge(c, "login", "")
}

func (h *AuthHandler) OAuthBindChallenge(c *fiber.Ctx) error {
	if impersonator, _ := c.Locals("impersonated_by").(string); impersonator != "" {
		return fiber.NewError(403, "代入登录期间不能绑定第三方账号")
	}
	userID, ok := c.Locals("user_id").(string)
	if !ok {
		return fiber.NewError(401, "missing user context")
	}
	if _, err := uuid.Parse(userID); err != nil {
		return fiber.NewError(401, "invalid user context")
	}
	return h.issueOAuthChallenge(c, "bind", userID)
}

func (h *AuthHandler) issueOAuthChallenge(c *fiber.Ctx, purpose, userID string) error {
	provider, err := normalizeOAuthProvider(c.Params("provider"))
	if err != nil {
		return err
	}
	if purpose == "bind" && provider != "nodeloc" {
		return fiber.NewError(400, "当前只支持绑定 NodeLoc")
	}
	var req oauthChallengeRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	req.State = strings.TrimSpace(req.State)
	if req.State == "" || len(req.State) > 256 {
		return fiber.NewError(400, "state is required")
	}
	if err := h.guardTurnstile(c, req.TurnstileToken); err != nil {
		return err
	}
	cfg := turnstile.Load(c.Context(), h.db)
	if !cfg.Active() {
		return c.JSON(fiber.Map{"proof": ""})
	}
	client, err := ensureOAuthClientBinding(c)
	if err != nil {
		return fiber.NewError(503, "人机验证服务暂时不可用，请稍后重试")
	}
	proof, err := turnstile.IssueOAuthProof(c.Context(), h.rdb, turnstile.OAuthProof{
		Stage: "launch", Purpose: purpose, Provider: provider, State: req.State,
		Client: client, IP: c.IP(), UserID: userID,
	}, turnstile.OAuthLaunchProofTTL)
	if err != nil {
		log.Error().Err(err).Msg("turnstile: could not issue oauth launch proof")
		return fiber.NewError(503, "人机验证服务暂时不可用，请稍后重试")
	}
	return c.JSON(fiber.Map{"proof": proof, "expires_in": int(turnstile.OAuthLaunchProofTTL.Seconds())})
}

func (h *AuthHandler) Register(c *fiber.Ctx) error {
	var req struct {
		Username       string `json:"username"`
		Password       string `json:"password"`
		Email          string `json:"email"`
		TurnstileToken string `json:"turnstile_token"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if err := registrationPolicyError(h.svc.RequireRegistrationEnabled(c.Context())); err != nil {
		return err
	}
	if err := h.guardTurnstile(c, req.TurnstileToken); err != nil {
		return err
	}
	if req.Username == "" || req.Password == "" {
		return fiber.NewError(400, "username and password required")
	}
	if len(req.Password) < 8 {
		return fiber.NewError(400, "password must be at least 8 characters")
	}
	if len([]byte(req.Password)) > 72 {
		return fiber.NewError(400, "password must not exceed 72 bytes")
	}

	trimmedEmail := strings.TrimSpace(req.Email)
	if err := h.svc.CheckRegistrationRate(c.Context(), c.IP()); err != nil {
		return emailCodeError(err)
	}
	verificationRequired := h.svc.EmailVerificationEnabled(c.Context())
	if verificationRequired && trimmedEmail == "" {
		return fiber.NewError(400, "开启邮箱验证后必须填写找回邮箱")
	}
	if !verificationRequired {
		user, err := h.svc.RegisterLocal(c.Context(), req.Username, req.Password, trimmedEmail)
		if err != nil {
			return fiber.NewError(400, err.Error())
		}
		h.writeLoginAudit(c, user.ID, "register")
		return h.respondWithTokens(c, user)
	}

	email, err := auth.NormalizeEmail(trimmedEmail)
	if err != nil {
		return fiber.NewError(400, err.Error())
	}
	code, ttl, err := h.svc.StartRegistration(c.Context(), req.Username, email, req.Password, c.IP())
	if err != nil {
		return emailCodeError(err)
	}
	if err := mailer.SendCode(c.Context(), h.db, email, code, mailer.PurposeRegister, ttl); err != nil {
		log.Error().Err(err).Str("email", email).Msg("failed to send registration code")
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if cleanupErr := h.svc.CancelIssuedEmailCode(cleanupCtx, auth.PurposeRegister, email, uuid.Nil, code); cleanupErr != nil {
			log.Warn().Err(cleanupErr).Msg("failed to release undelivered registration code")
		}
		return fiber.NewError(502, "验证邮件发送失败，请稍后重试或更换邮箱")
	}
	return c.JSON(fiber.Map{
		"verification_required": true,
		"email":                 email,
		"expires_in":            int(ttl.Seconds()),
		"message":               "验证码已发送到你的邮箱",
	})
}

// ResendRegisterCode re-sends the activation code for a signup that is already
// pending, so a page reload does not force the user to fill the form again.
func (h *AuthHandler) ResendRegisterCode(c *fiber.Ctx) error {
	var req struct {
		Email          string `json:"email"`
		TurnstileToken string `json:"turnstile_token"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if err := registrationPolicyError(h.svc.RequireRegistrationEnabled(c.Context())); err != nil {
		return err
	}
	if err := h.guardTurnstile(c, req.TurnstileToken); err != nil {
		return err
	}
	code, ttl, err := h.svc.ResendRegistrationCode(c.Context(), req.Email, c.IP())
	if err != nil {
		return emailCodeError(err)
	}
	email, _ := auth.NormalizeEmail(req.Email)
	if err := mailer.SendCode(c.Context(), h.db, email, code, mailer.PurposeRegister, ttl); err != nil {
		log.Error().Err(err).Str("email", email).Msg("failed to resend registration code")
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if cleanupErr := h.svc.CancelIssuedEmailCode(cleanupCtx, auth.PurposeRegister, email, uuid.Nil, code); cleanupErr != nil {
			log.Warn().Err(cleanupErr).Msg("failed to release undelivered registration code")
		}
		return fiber.NewError(502, "验证邮件发送失败，请稍后重试")
	}
	return c.JSON(fiber.Map{"expires_in": int(ttl.Seconds()), "message": "验证码已重新发送"})
}

// VerifyRegistration confirms the emailed code and creates the account.
func (h *AuthHandler) VerifyRegistration(c *fiber.Ctx) error {
	var req struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if err := registrationPolicyError(h.svc.RequireRegistrationEnabled(c.Context())); err != nil {
		return err
	}
	user, err := h.svc.CompleteRegistration(c.Context(), req.Email, req.Code)
	if err != nil {
		return emailCodeError(err)
	}
	h.writeLoginAudit(c, user.ID, "register")
	return h.respondWithTokens(c, user)
}

// ForgotPassword mails a reset code once the username and recovery email
// match the same local account. The response never reveals which part (if
// either) was wrong.
func (h *AuthHandler) ForgotPassword(c *fiber.Ctx) error {
	startedAt := time.Now()
	defer func() {
		// Equalize the cheap "no such account" path with code creation. Sending
		// happens asynchronously below, so SMTP latency cannot reveal whether a
		// username/address pair exists.
		if remaining := 300*time.Millisecond - time.Since(startedAt); remaining > 0 {
			time.Sleep(remaining)
		}
	}()
	var req struct {
		Username       string `json:"username"`
		Email          string `json:"email"`
		TurnstileToken string `json:"turnstile_token"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if err := h.guardTurnstile(c, req.TurnstileToken); err != nil {
		return err
	}
	ok := fiber.Map{"message": "如果用户名与找回邮箱匹配的账号存在，我们已经发送了重置验证码"}
	code, ttl, exists, err := h.svc.StartPasswordReset(c.Context(), req.Username, req.Email, c.IP())
	if err != nil {
		// A valid account hitting its code limit must look exactly like an
		// unknown username/address pair; otherwise the status code becomes an
		// account-enumeration oracle. Malformed addresses are still rejected.
		if _, normalizeErr := auth.NormalizeEmail(req.Email); normalizeErr != nil {
			return fiber.NewError(400, normalizeErr.Error())
		}
		log.Warn().Err(err).Msg("password reset code was not issued")
		return c.JSON(ok)
	}
	if !exists {
		return c.JSON(ok)
	}
	email, _ := auth.NormalizeEmail(req.Email)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := mailer.SendCode(ctx, h.db, email, code, mailer.PurposeReset, ttl); err != nil {
			log.Error().Err(err).Str("email", email).Msg("failed to send password reset code")
			cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cleanupCancel()
			if cleanupErr := h.svc.CancelIssuedEmailCode(cleanupCtx, auth.PurposeReset, email, uuid.Nil, code); cleanupErr != nil {
				log.Warn().Err(cleanupErr).Msg("failed to release undelivered password reset code")
			}
		}
	}()
	return c.JSON(ok)
}

// ResetPassword sets a new password once the emailed code checks out.
func (h *AuthHandler) ResetPassword(c *fiber.Ctx) error {
	var req struct {
		Email    string `json:"email"`
		Code     string `json:"code"`
		Password string `json:"password"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if err := h.svc.CompletePasswordReset(c.Context(), req.Email, req.Code, req.Password); err != nil {
		return emailCodeError(err)
	}
	return c.JSON(fiber.Map{"message": "密码已重置，请使用新密码登录"})
}

// emailCodeError maps the code-flow failures onto HTTP statuses; rate limits
// must be 429 so the frontend can show a countdown instead of a form error.
func emailCodeError(err error) error {
	if auth.IsCodeCooldown(err) || errors.Is(err, auth.ErrTooManyCodes) || errors.Is(err, auth.ErrRegistrationRate) {
		return fiber.NewError(429, err.Error())
	}
	return fiber.NewError(400, err.Error())
}

func registrationPolicyError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, auth.ErrRegistrationDisabled) {
		return fiber.NewError(403, auth.ErrRegistrationDisabled.Error())
	}
	log.Error().Err(err).Msg("registration setting unavailable")
	return fiber.NewError(503, auth.ErrRegistrationUnavailable.Error())
}

func (h *AuthHandler) Login(c *fiber.Ctx) error {
	var req struct {
		Username       string `json:"username"`
		Password       string `json:"password"`
		TOTPCode       string `json:"totp_code"`
		TurnstileToken string `json:"turnstile_token"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if err := h.guardTurnstile(c, req.TurnstileToken); err != nil {
		return err
	}
	user, err := h.svc.LoginLocal(c.Context(), req.Username, req.Password, req.TOTPCode)
	if err != nil {
		if errors.Is(err, auth.ErrLoginUnavailable) {
			return fiber.NewError(503, auth.ErrLoginUnavailable.Error())
		}
		if errors.Is(err, auth.ErrLoginLocked) {
			return fiber.NewError(429, err.Error())
		}
		if err.Error() == "account disabled" {
			return fiber.NewError(403, "account disabled")
		}
		if err.Error() == "totp required" || err.Error() == "invalid totp" {
			return fiber.NewError(401, err.Error())
		}
		return fiber.NewError(401, "invalid credentials")
	}
	h.writeLoginAudit(c, user.ID, "password")
	return h.respondWithTokens(c, user)
}

func (h *AuthHandler) Logout(c *fiber.Ctx) error {
	secure := isCookieSecure(c)
	tokenStr := extractAccessToken(c)
	if tokenStr != "" {
		if claims, err := h.svc.ValidateAccessToken(tokenStr); err == nil && claims.ExpiresAt != nil {
			if ttl := time.Until(claims.ExpiresAt.Time); ttl > 0 {
				_ = h.svc.RevokeAccessToken(c.Context(), tokenStr, ttl)
			}
		}
	}
	if refreshToken := c.Cookies("refresh_token"); refreshToken != "" {
		if claims, err := h.svc.ValidateRefreshToken(refreshToken); err == nil && claims.ExpiresAt != nil {
			if ttl := time.Until(claims.ExpiresAt.Time); ttl > 0 {
				_ = h.svc.RevokeAccessToken(c.Context(), refreshToken, ttl)
			}
		}
	}
	c.Cookie(&fiber.Cookie{Name: "access_token", Value: "", Expires: time.Now().Add(-time.Hour), HTTPOnly: true, SameSite: "Lax", Secure: secure})
	c.Cookie(&fiber.Cookie{Name: "refresh_token", Value: "", Expires: time.Now().Add(-time.Hour), HTTPOnly: true, SameSite: "Lax", Secure: secure})
	return c.JSON(fiber.Map{"message": "logged out"})
}

func (h *AuthHandler) OAuthURL(c *fiber.Ctx) error {
	provider, err := normalizeOAuthProvider(c.Params("provider"))
	if err != nil {
		return err
	}
	var req struct {
		RedirectURI    string `json:"redirect_uri"`
		State          string `json:"state"`
		TurnstileProof string `json:"turnstile_proof"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if req.RedirectURI == "" || req.State == "" || len(req.State) > 256 {
		return fiber.NewError(400, "redirect_uri and state are required")
	}
	if !isAllowedOAuthRedirect(req.RedirectURI) {
		return fiber.NewError(400, "redirect_uri is not allowed")
	}
	if err := h.consumeOAuthProof(c, req.TurnstileProof, turnstile.OAuthProof{
		Stage: "launch", Purpose: "login", Provider: provider, State: req.State,
	}); err != nil {
		return err
	}
	oauthURL, err := h.svc.GetOAuthURL(c.Context(), provider, req.RedirectURI, req.State)
	if err != nil {
		return fiber.NewError(400, err.Error())
	}
	callbackProof, err := h.issueOAuthCallbackProof(c, turnstile.OAuthProof{
		Stage: "callback", Purpose: "login", Provider: provider, State: req.State,
	})
	if err != nil {
		return err
	}
	c.Cookie(&fiber.Cookie{
		Name:     oauthStateCookieName(provider),
		Value:    req.State,
		HTTPOnly: true,
		SameSite: "Lax",
		Secure:   isCookieSecure(c),
		Expires:  time.Now().Add(10 * time.Minute),
	})
	setOAuthProofCookie(c, "login", provider, callbackProof, time.Now().Add(turnstile.OAuthCallbackProofTTL))
	return c.JSON(fiber.Map{"url": oauthURL})
}

func (h *AuthHandler) OAuthExchange(c *fiber.Ctx) error {
	provider, err := normalizeOAuthProvider(c.Params("provider"))
	if err != nil {
		return err
	}
	var req struct {
		Code        string `json:"code"`
		RedirectURI string `json:"redirect_uri"`
		State       string `json:"state"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if !isAllowedOAuthRedirect(req.RedirectURI) {
		return fiber.NewError(400, "redirect_uri is not allowed")
	}
	expectedState := c.Cookies(oauthStateCookieName(provider))
	if req.State == "" || expectedState == "" || req.State != expectedState {
		clearOAuthLoginCookies(c, provider)
		return fiber.NewError(401, "invalid oauth state")
	}
	proof := c.Cookies(oauthProofCookieName("login", provider))
	if err := h.consumeOAuthProof(c, proof, turnstile.OAuthProof{
		Stage: "callback", Purpose: "login", Provider: provider, State: req.State,
	}); err != nil {
		clearOAuthLoginCookies(c, provider)
		return err
	}
	clearOAuthLoginCookies(c, provider)
	result, err := h.svc.ExchangeCodeWithLoginResult(c.Context(), provider, req.Code, req.RedirectURI)
	if err != nil {
		if errors.Is(err, auth.ErrRegistrationDisabled) || errors.Is(err, auth.ErrRegistrationUnavailable) {
			return registrationPolicyError(err)
		}
		if err.Error() == "account disabled" {
			return fiber.NewError(403, "account disabled")
		}
		log.Warn().Err(err).Str("provider", provider).Msg("oauth login exchange failed")
		return fiber.NewError(401, "第三方登录失败，请重新尝试")
	}
	return h.finishOAuthLogin(c, result, provider)
}

func (h *AuthHandler) writeLoginAudit(c *fiber.Ctx, userID uuid.UUID, method string) {
	if h == nil || h.db == nil {
		return
	}
	metadata, _ := json.Marshal(fiber.Map{"method": method})
	_, _ = h.db.Exec(c.Context(), `
		INSERT INTO audit_logs (user_id, action, target_type, metadata, ip_addr, user_agent)
		VALUES ($1, 'login', 'auth', $2::jsonb, $3, $4)
	`, userID, string(metadata), c.IP(), c.Get("User-Agent"))
}

func (h *AuthHandler) OAuthBindURL(c *fiber.Ctx) error {
	if impersonator, _ := c.Locals("impersonated_by").(string); impersonator != "" {
		return fiber.NewError(403, "代入登录期间不能绑定第三方账号")
	}
	provider := strings.ToLower(strings.TrimSpace(c.Params("provider")))
	if provider != "nodeloc" {
		return fiber.NewError(400, "当前只支持绑定 NodeLoc")
	}
	var req struct {
		RedirectURI     string `json:"redirect_uri"`
		State           string `json:"state"`
		CurrentPassword string `json:"current_password"`
		TOTPCode        string `json:"totp_code"`
		TurnstileProof  string `json:"turnstile_proof"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if req.RedirectURI == "" || req.State == "" || len(req.State) > 256 {
		return fiber.NewError(400, "redirect_uri and state are required")
	}
	if !isAllowedOAuthRedirect(req.RedirectURI) {
		return fiber.NewError(400, "redirect_uri is not allowed")
	}
	userID, ok := c.Locals("user_id").(string)
	if !ok || strings.TrimSpace(userID) == "" {
		return fiber.NewError(401, "missing user context")
	}
	if _, err := uuid.Parse(userID); err != nil {
		return fiber.NewError(401, "invalid user context")
	}
	if err := h.consumeOAuthProof(c, req.TurnstileProof, turnstile.OAuthProof{
		Stage: "launch", Purpose: "bind", Provider: provider, State: req.State, UserID: userID,
	}); err != nil {
		return err
	}

	var accountProvider, passwordHash, totpSecret string
	var totpEnabled bool
	if err := h.db.QueryRow(c.Context(), `
		SELECT COALESCE(provider, 'local'), COALESCE(password_hash, ''),
		       totp_enabled, COALESCE(totp_secret, '')
		FROM users WHERE id = $1 AND is_active
	`, userID).Scan(&accountProvider, &passwordHash, &totpEnabled, &totpSecret); err != nil {
		return fiber.NewError(404, "user not found")
	}
	if accountProvider != "local" || passwordHash == "" {
		return fiber.NewError(403, "仅普通密码账号可以绑定 NodeLoc")
	}
	if err := requireStepUpAuthentication(c, h.svc, userID, passwordHash, totpEnabled, totpSecret, req.CurrentPassword, req.TOTPCode); err != nil {
		return err
	}

	oauthURL, err := h.svc.BeginOAuthBind(c.Context(), provider, req.RedirectURI, req.State)
	if err != nil {
		return fiber.NewError(400, err.Error())
	}
	intent, err := h.svc.GenerateOAuthBindIntent(userID, provider, req.State)
	if err != nil {
		return fiber.NewError(500, "failed to create oauth bind intent")
	}
	callbackProof, err := h.issueOAuthCallbackProof(c, turnstile.OAuthProof{
		Stage: "callback", Purpose: "bind", Provider: provider, State: req.State,
		UserID: userID, IntentHash: turnstile.HashOAuthIntent(intent),
	})
	if err != nil {
		return err
	}
	expires := time.Now().Add(auth.OAuthBindIntentDuration)
	c.Cookie(&fiber.Cookie{
		Name:     oauthBindStateCookieName(provider),
		Value:    req.State,
		HTTPOnly: true,
		SameSite: "Lax",
		Secure:   isCookieSecure(c),
		Expires:  expires,
	})
	c.Cookie(&fiber.Cookie{
		Name:     oauthBindIntentCookieName(provider),
		Value:    intent,
		HTTPOnly: true,
		SameSite: "Lax",
		Secure:   isCookieSecure(c),
		Expires:  expires,
	})
	setOAuthProofCookie(c, "bind", provider, callbackProof, time.Now().Add(turnstile.OAuthCallbackProofTTL))
	return c.JSON(fiber.Map{"url": oauthURL})
}

func (h *AuthHandler) OAuthBindExchange(c *fiber.Ctx) error {
	if impersonator, _ := c.Locals("impersonated_by").(string); impersonator != "" {
		return fiber.NewError(403, "代入登录期间不能绑定第三方账号")
	}
	provider := strings.ToLower(strings.TrimSpace(c.Params("provider")))
	if provider != "nodeloc" {
		return fiber.NewError(400, "当前只支持绑定 NodeLoc")
	}
	var req struct {
		Code        string `json:"code"`
		RedirectURI string `json:"redirect_uri"`
		State       string `json:"state"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if !isAllowedOAuthRedirect(req.RedirectURI) {
		return fiber.NewError(400, "redirect_uri is not allowed")
	}
	userID, ok := c.Locals("user_id").(string)
	if !ok || strings.TrimSpace(userID) == "" {
		return fiber.NewError(401, "missing user context")
	}
	expectedState := c.Cookies(oauthBindStateCookieName(provider))
	intent := c.Cookies(oauthBindIntentCookieName(provider))
	if req.State == "" || expectedState == "" || req.State != expectedState ||
		intent == "" || h.svc.ValidateOAuthBindIntent(intent, userID, provider, req.State) != nil {
		clearOAuthBindCookies(c, provider)
		return fiber.NewError(401, "invalid oauth bind state")
	}
	proof := c.Cookies(oauthProofCookieName("bind", provider))
	if err := h.consumeOAuthProof(c, proof, turnstile.OAuthProof{
		Stage: "callback", Purpose: "bind", Provider: provider, State: req.State,
		UserID: userID, IntentHash: turnstile.HashOAuthIntent(intent),
	}); err != nil {
		clearOAuthBindCookies(c, provider)
		return err
	}
	clearOAuthBindCookies(c, provider)

	uid, err := uuid.Parse(userID)
	if err != nil {
		return fiber.NewError(401, "invalid user context")
	}
	binding, err := h.svc.ExchangeCodeForBind(c.Context(), uid, provider, req.Code, req.RedirectURI)
	if err != nil {
		if errors.Is(err, auth.ErrOAuthBindingConflict) {
			return fiber.NewError(fiber.StatusConflict, err.Error())
		}
		log.Warn().Err(err).Str("provider", provider).Str("user_id", userID).Msg("oauth account binding failed")
		return fiber.NewError(400, "第三方账号绑定失败，请重新尝试")
	}
	metadata, _ := json.Marshal(fiber.Map{
		"provider":       provider,
		"external_id":    binding.ExternalID,
		"external_level": binding.ExternalLevelCode,
	})
	_, _ = h.db.Exec(c.Context(), `
		INSERT INTO audit_logs (user_id, action, target_type, target_id, metadata, ip_addr, user_agent)
		VALUES ($1, 'bind_oauth_account', 'account_security', $2, $3::jsonb, $4, $5)
	`, userID, binding.ID, string(metadata), c.IP(), c.Get("User-Agent"))
	return c.JSON(fiber.Map{"binding": binding})
}

func (h *AuthHandler) OAuthBindings(c *fiber.Ctx) error {
	userID, ok := c.Locals("user_id").(string)
	if !ok || strings.TrimSpace(userID) == "" {
		return fiber.NewError(401, "missing user context")
	}
	bindings, err := h.svc.ListOAuthBindings(c.Context(), uuid.MustParse(userID))
	if err != nil {
		return fiber.NewError(500, "failed to load oauth bindings")
	}
	return c.JSON(bindings)
}

func (h *AuthHandler) OAuthUnbind(c *fiber.Ctx) error {
	return fiber.NewError(403, "third-party account unbinding is disabled")
}

func (h *AuthHandler) Refresh(c *fiber.Ctx) error {
	tokenStr := c.Cookies("refresh_token")
	if tokenStr == "" {
		return fiber.NewError(401, "missing token")
	}
	claims, err := h.svc.ValidateRefreshToken(tokenStr)
	if err != nil {
		return fiber.NewError(401, "invalid token")
	}
	// An impersonation session is deliberately not renewable: it must die on
	// its fixed clock, not be silently upgraded into a normal 7-day session by
	// whatever refreshes the frontend already does in the background. The
	// admin has to hit "impersonate" again to keep going.
	if claims.ImpersonatedBy != "" {
		return fiber.NewError(401, "impersonation session expired, please start a new one")
	}
	user, err := h.svc.GetUserByID(c.Context(), claims.UserID)
	if err != nil {
		return fiber.NewError(401, "user not found")
	}
	if err := h.svc.ValidateTokenForUser(claims, user); err != nil {
		return fiber.NewError(401, "invalid token")
	}
	if !user.IsActive {
		return fiber.NewError(403, "account disabled")
	}
	return h.respondWithTokens(c, user)
}

func (h *AuthHandler) Me(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	user, err := h.svc.GetUserByID(c.Context(), userID)
	if err != nil {
		return fiber.NewError(401, "user not found")
	}
	if !user.IsActive {
		return fiber.NewError(403, "账号已被全站封禁")
	}
	// Activate any organization invitations addressed to this NodeLoc username.
	activateOrgMemberships(c.Context(), h.db, userID, user.Username)
	return c.JSON(user)
}

// Session is the unauthenticated counterpart to /auth/me. The marketing site
// calls it on load to greet a signed-in visitor; it always returns 200 so an
// anonymous visitor never sees a 401 in the browser console.
func (h *AuthHandler) Session(c *fiber.Ctx) error {
	tokenStr := c.Cookies("access_token")
	if tokenStr == "" {
		return c.JSON(fiber.Map{"user": nil})
	}
	claims, err := h.svc.ValidateAccessToken(tokenStr)
	if err != nil {
		return c.JSON(fiber.Map{"user": nil})
	}
	user, err := h.svc.GetUserByID(c.Context(), claims.UserID)
	if err != nil || !user.IsActive || h.svc.ValidateTokenForUser(claims, user) != nil {
		return c.JSON(fiber.Map{"user": nil})
	}
	activateOrgMemberships(c.Context(), h.db, claims.UserID, user.Username)
	return c.JSON(fiber.Map{"user": user})
}

func (h *AuthHandler) ListProviders(c *fiber.Ctx) error {
	rows, err := h.db.Query(context.Background(), `
		SELECT id, name, display_name, is_enabled FROM oauth_providers ORDER BY name
	`)
	if err != nil {
		return fiber.NewError(500, "failed to load oauth providers")
	}
	defer rows.Close()
	var providers []models.OAuthProvider
	nodeLocConfigured := false
	for rows.Next() {
		var p models.OAuthProvider
		if err := rows.Scan(&p.ID, &p.Name, &p.DisplayName, &p.IsEnabled); err != nil {
			return fiber.NewError(500, "failed to read oauth providers")
		}
		if strings.EqualFold(p.Name, "nodeloc") {
			nodeLocConfigured = true
		}
		if p.IsEnabled {
			providers = append(providers, p)
		}
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to load oauth providers")
	}
	if !nodeLocConfigured && (strings.TrimSpace(os.Getenv("NODELOC_CLIENT_ID")) != "" || strings.TrimSpace(os.Getenv("NodeLoc_CLIENT_ID")) != "") {
		providers = append(providers, models.OAuthProvider{
			Name:        "nodeloc",
			DisplayName: "NodeLoc",
			IsEnabled:   true,
		})
	}
	return c.JSON(providers)
}

func (h *AuthHandler) AdminListProviders(c *fiber.Ctx) error {
	rows, err := h.db.Query(context.Background(), `
		SELECT id, name, display_name, client_id, auth_url, token_url, userinfo_url, scopes, is_enabled, COALESCE(client_secret, '') <> ''
		FROM oauth_providers ORDER BY name
	`)
	if err != nil {
		return fiber.NewError(500, "failed to load oauth providers")
	}
	defer rows.Close()
	items := []fiber.Map{}
	for rows.Next() {
		var p models.OAuthProvider
		var hasSecret bool
		if err := rows.Scan(&p.ID, &p.Name, &p.DisplayName, &p.ClientID, &p.AuthURL, &p.TokenURL, &p.UserinfoURL, &p.Scopes, &p.IsEnabled, &hasSecret); err != nil {
			return fiber.NewError(500, "failed to read oauth providers")
		}
		items = append(items, fiber.Map{
			"id": p.ID, "name": p.Name, "display_name": p.DisplayName, "client_id": p.ClientID,
			"auth_url": p.AuthURL, "token_url": p.TokenURL, "userinfo_url": p.UserinfoURL,
			"scopes": p.Scopes, "is_enabled": p.IsEnabled, "client_secret_configured": hasSecret,
		})
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to load oauth providers")
	}
	return c.JSON(items)
}

func (h *AuthHandler) AdminCreateProvider(c *fiber.Ctx) error {
	var p oauthProviderUpsertRequest
	if err := c.BodyParser(&p); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if err := normalizeOAuthProviderInput(&p, true); err != nil {
		return err
	}
	encSecret, err := cryptu.EncryptString(p.ClientSecret)
	if err != nil {
		return fiber.NewError(500, "failed to encrypt oauth secret")
	}
	var out models.OAuthProvider
	err = h.db.QueryRow(context.Background(), `
		INSERT INTO oauth_providers (
			name, display_name, client_id, client_secret, auth_url, token_url, userinfo_url, scopes, is_enabled
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, name, display_name, client_id, auth_url, token_url, userinfo_url, scopes, is_enabled
	`, p.Name, p.DisplayName, p.ClientID, encSecret, p.AuthURL, p.TokenURL, p.UserinfoURL, p.Scopes, p.IsEnabled).
		Scan(&out.ID, &out.Name, &out.DisplayName, &out.ClientID, &out.AuthURL, &out.TokenURL, &out.UserinfoURL, &out.Scopes, &out.IsEnabled)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return fiber.NewError(409, "oauth provider already exists")
		}
		return fiber.NewError(500, "failed to create oauth provider")
	}
	writeAdminAudit(c, h.db, "admin_create_oauth_provider", "oauth_provider", out.ID.String(), fiber.Map{"name": p.Name, "is_enabled": p.IsEnabled})
	return c.Status(201).JSON(out)
}

func (h *AuthHandler) AdminUpdateProvider(c *fiber.Ctx) error {
	id := c.Params("id")
	parsedID, err := uuid.Parse(id)
	if err != nil {
		return fiber.NewError(400, "invalid oauth provider id")
	}
	id = parsedID.String()
	var p oauthProviderUpsertRequest
	if err := c.BodyParser(&p); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	var storedName string
	var hasStoredSecret bool
	if err := h.db.QueryRow(c.Context(), `SELECT name, COALESCE(client_secret, '') <> '' FROM oauth_providers WHERE id=$1`, id).Scan(&storedName, &hasStoredSecret); err != nil {
		if err == pgx.ErrNoRows {
			return fiber.NewError(404, "oauth provider not found")
		}
		return fiber.NewError(500, "failed to load oauth provider")
	}
	p.Name = storedName
	if err := normalizeOAuthProviderInput(&p, false); err != nil {
		return err
	}
	if p.IsEnabled && p.ClientSecret == "" && !hasStoredSecret {
		return fiber.NewError(400, "enabled provider requires client_secret")
	}
	encSecret := ""
	if p.ClientSecret != "" {
		var err error
		encSecret, err = cryptu.EncryptString(p.ClientSecret)
		if err != nil {
			return fiber.NewError(500, "failed to encrypt oauth secret")
		}
	}
	result, err := h.db.Exec(c.Context(), `
		UPDATE oauth_providers SET
			display_name=$1, client_id=$2, auth_url=$3, token_url=$4,
			userinfo_url=$5, scopes=$6, is_enabled=$7,
			client_secret=CASE WHEN $8 = '' THEN client_secret ELSE $8 END
		WHERE id=$9
	`, p.DisplayName, p.ClientID, p.AuthURL, p.TokenURL, p.UserinfoURL, p.Scopes, p.IsEnabled, encSecret, id)
	if err != nil {
		return fiber.NewError(500, "failed to update oauth provider")
	}
	if result.RowsAffected() == 0 {
		return fiber.NewError(404, "oauth provider not found")
	}
	writeAdminAudit(c, h.db, "admin_update_oauth_provider", "oauth_provider", id, fiber.Map{
		"is_enabled": p.IsEnabled, "client_secret_changed": p.ClientSecret != "",
	})
	return c.JSON(fiber.Map{"message": "updated"})
}

func normalizeOAuthProviderInput(p *oauthProviderUpsertRequest, creating bool) error {
	p.Name = strings.ToLower(strings.TrimSpace(p.Name))
	p.DisplayName = strings.TrimSpace(p.DisplayName)
	p.ClientID = strings.TrimSpace(p.ClientID)
	p.ClientSecret = strings.TrimSpace(p.ClientSecret)
	p.AuthURL = strings.TrimSpace(p.AuthURL)
	p.TokenURL = strings.TrimSpace(p.TokenURL)
	p.UserinfoURL = strings.TrimSpace(p.UserinfoURL)
	p.Scopes = strings.TrimSpace(p.Scopes)
	if p.Name == "" || p.ClientID == "" {
		return fiber.NewError(400, "name and client_id required")
	}
	if len(p.Name) > 50 {
		return fiber.NewError(400, "provider name is too long")
	}
	for _, ch := range p.Name {
		if (ch < 'a' || ch > 'z') && (ch < '0' || ch > '9') && ch != '-' && ch != '_' {
			return fiber.NewError(400, "provider name may only contain letters, numbers, hyphen and underscore")
		}
	}
	if len(p.DisplayName) > 100 || len(p.ClientID) > 500 || len(p.ClientSecret) > 4000 || len(p.Scopes) > 1000 {
		return fiber.NewError(400, "oauth provider field is too long")
	}
	if creating && p.ClientSecret == "" && p.IsEnabled {
		return fiber.NewError(400, "enabled provider requires client_secret")
	}
	for label, raw := range map[string]string{"auth_url": p.AuthURL, "token_url": p.TokenURL, "userinfo_url": p.UserinfoURL} {
		parsed, err := url.Parse(raw)
		if err != nil || !parsed.IsAbs() || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
			return fiber.NewError(400, label+" must be an absolute HTTP(S) URL")
		}
	}
	return nil
}

func (h *AuthHandler) respondWithTokens(c *fiber.Ctx, user *models.User, extras ...fiber.Map) error {
	accessToken, err := h.svc.GenerateAccessToken(user)
	if err != nil {
		return err
	}
	refreshToken, err := h.svc.GenerateRefreshToken(user)
	if err != nil {
		return err
	}
	// Set cookie for web clients
	c.Cookie(&fiber.Cookie{
		Name:     "access_token",
		Value:    accessToken,
		HTTPOnly: true,
		SameSite: "Lax",
		Secure:   isCookieSecure(c),
		Expires:  time.Now().Add(auth.AccessTokenDuration),
	})
	c.Cookie(&fiber.Cookie{
		Name:     "refresh_token",
		Value:    refreshToken,
		HTTPOnly: true,
		SameSite: "Lax",
		Secure:   isCookieSecure(c),
		Expires:  time.Now().Add(auth.RefreshTokenDuration),
	})
	payload := fiber.Map{
		"user": user,
	}
	for _, extra := range extras {
		for key, value := range extra {
			payload[key] = value
		}
	}
	return c.JSON(payload)
}

func oauthStateCookieName(provider string) string {
	return "oauth_state_" + provider
}

func oauthBindStateCookieName(provider string) string {
	return "oauth_bind_state_" + provider
}

func oauthBindIntentCookieName(provider string) string {
	return "oauth_bind_intent_" + provider
}

func oauthProofCookieName(purpose, provider string) string {
	return "oauth_turnstile_" + purpose + "_" + provider
}

const oauthClientBindingCookieName = "oauth_client_binding"

func normalizeOAuthProvider(raw string) (string, error) {
	provider := strings.ToLower(strings.TrimSpace(raw))
	if provider == "" || len(provider) > 64 {
		return "", fiber.NewError(400, "invalid oauth provider")
	}
	for _, r := range provider {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' && r != '_' {
			return "", fiber.NewError(400, "invalid oauth provider")
		}
	}
	return provider, nil
}

func ensureOAuthClientBinding(c *fiber.Ctx) (string, error) {
	value := strings.TrimSpace(c.Cookies(oauthClientBindingCookieName))
	if decoded, err := base64.RawURLEncoding.DecodeString(value); err != nil || len(decoded) != 32 {
		random := make([]byte, 32)
		if _, err := rand.Read(random); err != nil {
			return "", err
		}
		value = base64.RawURLEncoding.EncodeToString(random)
		c.Cookie(&fiber.Cookie{
			Name: oauthClientBindingCookieName, Value: value, Path: "/api/v1/auth/oauth/",
			HTTPOnly: true, SameSite: "Lax", Secure: isCookieSecure(c),
			Expires: time.Now().Add(30 * 24 * time.Hour),
		})
	}
	return oauthClientFingerprint(value, c.Get("User-Agent")), nil
}

func existingOAuthClientBinding(c *fiber.Ctx) (string, error) {
	value := strings.TrimSpace(c.Cookies(oauthClientBindingCookieName))
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(decoded) != 32 {
		return "", turnstile.ErrProofRejected
	}
	return oauthClientFingerprint(value, c.Get("User-Agent")), nil
}

func oauthClientFingerprint(cookieValue, userAgent string) string {
	sum := sha256.Sum256([]byte(cookieValue + "\n" + userAgent))
	return hex.EncodeToString(sum[:])
}

func (h *AuthHandler) consumeOAuthProof(c *fiber.Ctx, token string, expected turnstile.OAuthProof) error {
	cfg := turnstile.Load(c.Context(), h.db)
	if cfg.Misconfigured() {
		return fiber.NewError(503, "人机验证配置不完整，请联系管理员")
	}
	if !cfg.Active() {
		return nil
	}
	client, err := existingOAuthClientBinding(c)
	if err != nil {
		return fiber.NewError(400, "人机验证凭证无效或已过期，请重新验证")
	}
	expected.Client = client
	expected.IP = c.IP()
	if err := turnstile.ConsumeOAuthProof(c.Context(), h.rdb, token, expected); err != nil {
		if errors.Is(err, turnstile.ErrProofUnavailable) {
			log.Error().Err(err).Msg("turnstile: could not consume oauth proof")
			return fiber.NewError(503, "人机验证服务暂时不可用，请稍后重试")
		}
		return fiber.NewError(400, "人机验证凭证无效或已过期，请重新验证")
	}
	return nil
}

func (h *AuthHandler) issueOAuthCallbackProof(c *fiber.Ctx, proof turnstile.OAuthProof) (string, error) {
	cfg := turnstile.Load(c.Context(), h.db)
	if cfg.Misconfigured() {
		return "", fiber.NewError(503, "人机验证配置不完整，请联系管理员")
	}
	if !cfg.Active() {
		return "", nil
	}
	client, err := existingOAuthClientBinding(c)
	if err != nil {
		return "", fiber.NewError(400, "人机验证凭证无效或已过期，请重新验证")
	}
	proof.Client = client
	proof.IP = c.IP()
	token, err := turnstile.IssueOAuthProof(c.Context(), h.rdb, proof, turnstile.OAuthCallbackProofTTL)
	if err != nil {
		log.Error().Err(err).Msg("turnstile: could not issue oauth callback proof")
		return "", fiber.NewError(503, "人机验证服务暂时不可用，请稍后重试")
	}
	return token, nil
}

func setOAuthProofCookie(c *fiber.Ctx, purpose, provider, value string, expires time.Time) {
	if value == "" {
		return
	}
	c.Cookie(&fiber.Cookie{
		Name: oauthProofCookieName(purpose, provider), Value: value, Path: "/api/v1/auth/oauth/",
		HTTPOnly: true, SameSite: "Lax", Secure: isCookieSecure(c), Expires: expires,
	})
}

func clearOAuthProofCookie(c *fiber.Ctx, purpose, provider string) {
	c.Cookie(&fiber.Cookie{
		Name: oauthProofCookieName(purpose, provider), Value: "", Path: "/api/v1/auth/oauth/",
		HTTPOnly: true, SameSite: "Lax", Secure: isCookieSecure(c), Expires: time.Now().Add(-time.Hour),
	})
}

func isAllowedOAuthRedirect(raw string) bool {
	redirectURL, err := url.Parse(raw)
	if err != nil || !redirectURL.IsAbs() || redirectURL.Scheme == "" || redirectURL.Host == "" {
		return false
	}
	allowedRaw := weburl.Origin()
	if allowedRaw == "" {
		allowedRaw = "http://localhost:5173"
	}
	allowedURL, err := url.Parse(allowedRaw)
	if err != nil || allowedURL.Scheme == "" || allowedURL.Host == "" {
		return false
	}
	return strings.EqualFold(redirectURL.Scheme, allowedURL.Scheme) && strings.EqualFold(redirectURL.Host, allowedURL.Host)
}

func clearOAuthStateCookie(c *fiber.Ctx, provider string) {
	c.Cookie(&fiber.Cookie{
		Name:     oauthStateCookieName(provider),
		Value:    "",
		HTTPOnly: true,
		SameSite: "Lax",
		Secure:   isCookieSecure(c),
		Expires:  time.Now().Add(-time.Hour),
	})
}

func clearOAuthLoginCookies(c *fiber.Ctx, provider string) {
	clearOAuthStateCookie(c, provider)
	clearOAuthProofCookie(c, "login", provider)
}

func clearOAuthBindStateCookie(c *fiber.Ctx, provider string) {
	c.Cookie(&fiber.Cookie{
		Name:     oauthBindStateCookieName(provider),
		Value:    "",
		HTTPOnly: true,
		SameSite: "Lax",
		Secure:   isCookieSecure(c),
		Expires:  time.Now().Add(-time.Hour),
	})
}

func clearOAuthBindCookies(c *fiber.Ctx, provider string) {
	clearOAuthBindStateCookie(c, provider)
	clearOAuthProofCookie(c, "bind", provider)
	c.Cookie(&fiber.Cookie{
		Name:     oauthBindIntentCookieName(provider),
		Value:    "",
		HTTPOnly: true,
		SameSite: "Lax",
		Secure:   isCookieSecure(c),
		Expires:  time.Now().Add(-time.Hour),
	})
}

func extractAccessToken(c *fiber.Ctx) string {
	header := c.Get("Authorization")
	if strings.HasPrefix(header, "Bearer ") {
		return strings.TrimPrefix(header, "Bearer ")
	}
	return c.Cookies("access_token")
}

func isCookieSecure(c *fiber.Ctx) bool {
	if c.Protocol() == "https" {
		return true
	}
	if strings.EqualFold(c.Get("X-Forwarded-Proto"), "https") {
		return true
	}
	if os.Getenv("FORCE_SECURE_COOKIE") == "true" {
		return true
	}
	return false
}
