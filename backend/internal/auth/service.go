package auth

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog/log"
	"golang.org/x/crypto/bcrypt"

	"github.com/nodemail/backend/internal/cryptu"
	"github.com/nodemail/backend/internal/mailboxpolicy"
	"github.com/nodemail/backend/internal/models"
)

const (
	AccessTokenDuration     = 15 * time.Minute
	RefreshTokenDuration    = 7 * 24 * time.Hour
	OAuthBindIntentDuration = 10 * time.Minute

	// ImpersonationTokenDuration bounds an admin "log in as" session. Both the
	// access and refresh token get this same short lifetime and the refresh
	// token cannot be renewed (see ValidateRefreshToken callers), so the whole
	// session — not just the access token — dies on a fixed clock instead of
	// silently living as long as a normal 7-day login.
	ImpersonationTokenDuration = 20 * time.Minute
)

var reservedUsernames = map[string]struct{}{
	"admin": {},
}

var (
	ErrRegistrationDisabled    = errors.New("用户注册已被管理员关闭")
	ErrRegistrationUnavailable = errors.New("注册服务暂时不可用")
)

type authDB interface {
	Begin(context.Context) (pgx.Tx, error)
	Exec(context.Context, string, ...interface{}) (pgconn.CommandTag, error)
	Query(context.Context, string, ...interface{}) (pgx.Rows, error)
	QueryRow(context.Context, string, ...interface{}) pgx.Row
}

type oauthBindingDB interface {
	Exec(context.Context, string, ...interface{}) (pgconn.CommandTag, error)
	QueryRow(context.Context, string, ...interface{}) pgx.Row
}

type Service struct {
	db     authDB
	redis  *redis.Client
	secret []byte
}

// OAuth endpoints are outside our trust boundary. Bound every request even
// when a provider ignores cancellation or stops responding after accepting a
// connection, so public login callbacks cannot pin server resources forever.
var oauthHTTPClient = &http.Client{Timeout: 20 * time.Second}

// RequireRegistrationEnabled is the server-side authority for every path
// that can create an account. Existing-account login paths intentionally do
// not call it.
func (s *Service) RequireRegistrationEnabled(ctx context.Context) error {
	var raw string
	if err := s.db.QueryRow(ctx, `SELECT value FROM settings WHERE key='registration_enabled'`).Scan(&raw); err != nil {
		return fmt.Errorf("%w: %v", ErrRegistrationUnavailable, err)
	}
	switch strings.ToLower(strings.TrimSpace(strings.Trim(strings.TrimSpace(raw), `"`))) {
	case "true", "1":
		return nil
	case "false", "0":
		return ErrRegistrationDisabled
	default:
		return fmt.Errorf("%w: invalid registration_enabled value", ErrRegistrationUnavailable)
	}
}

type oauthIdentity struct {
	ExternalID    string
	AccountName   string
	DisplayName   string
	ProfileName   string
	ExternalLevel string
	Email         string
	EmailVerified bool
	AvatarURL     string
}

type oauthTokenData struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int
}

type OAuthLoginResult struct {
	User      *models.User
	IsNewUser bool
}

func NewService(db *pgxpool.Pool, rdb *redis.Client) *Service {
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		if strings.EqualFold(os.Getenv("ENV"), "production") {
			panic("JWT_SECRET is required in production")
		}
		buf := make([]byte, 32)
		if _, err := rand.Read(buf); err != nil {
			panic("JWT_SECRET is not set and a secure fallback secret could not be generated")
		}
		secret = hex.EncodeToString(buf)
		log.Warn().Msg("JWT_SECRET is not set; using an ephemeral secret for this process")
	}
	svc := &Service{db: db, redis: rdb, secret: []byte(secret)}
	svc.encryptLegacyOAuthProviderSecrets()
	return svc
}

func (s *Service) encryptLegacyOAuthProviderSecrets() {
	if s.db == nil {
		return
	}
	rows, err := s.db.Query(context.Background(), `SELECT id::text, client_secret FROM oauth_providers WHERE COALESCE(client_secret, '') <> '' AND client_secret NOT LIKE 'enc:v1:%'`)
	if err != nil {
		return
	}
	type legacySecret struct{ id, value string }
	legacy := []legacySecret{}
	for rows.Next() {
		var item legacySecret
		if err := rows.Scan(&item.id, &item.value); err == nil {
			legacy = append(legacy, item)
		}
	}
	rows.Close()
	for _, item := range legacy {
		encrypted, err := cryptu.EncryptString(item.value)
		if err != nil {
			log.Warn().Err(err).Str("provider_id", item.id).Msg("oauth provider secret migration failed")
			continue
		}
		if encrypted == item.value {
			continue
		}
		if _, err := s.db.Exec(context.Background(), `UPDATE oauth_providers SET client_secret=$1 WHERE id=$2 AND client_secret=$3`, encrypted, item.id, item.value); err != nil {
			log.Warn().Err(err).Str("provider_id", item.id).Msg("oauth provider secret migration failed")
		}
	}
}

func (s *Service) encryptOAuthToken(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	key := sha256.Sum256(s.secret)
	block, err := aes.NewCipher(key[:])
	if err != nil {
		log.Warn().Err(err).Msg("oauth token cipher init failed")
		return value
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		log.Warn().Err(err).Msg("oauth token gcm init failed")
		return value
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		log.Warn().Err(err).Msg("oauth token nonce generation failed")
		return value
	}
	ciphertext := gcm.Seal(nil, nonce, []byte(value), nil)
	combined := append(nonce, ciphertext...)
	return "enc:" + base64.StdEncoding.EncodeToString(combined)
}

func (s *Service) decryptOAuthToken(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || !strings.HasPrefix(value, "enc:") {
		return value
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, "enc:"))
	if err != nil {
		log.Warn().Err(err).Msg("oauth token base64 decode failed")
		return ""
	}
	key := sha256.Sum256(s.secret)
	block, err := aes.NewCipher(key[:])
	if err != nil {
		log.Warn().Err(err).Msg("oauth token cipher init failed")
		return ""
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		log.Warn().Err(err).Msg("oauth token gcm init failed")
		return ""
	}
	if len(raw) < gcm.NonceSize() {
		return ""
	}
	nonce, ciphertext := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		log.Warn().Err(err).Msg("oauth token decrypt failed")
		return ""
	}
	return string(plaintext)
}

// Claims represents JWT payload
type Claims struct {
	UserID        string `json:"sub"`
	Username      string `json:"username"`
	IsAdmin       bool   `json:"is_admin"`
	TokenType     string `json:"token_type,omitempty"`
	OAuthProvider string `json:"oauth_provider,omitempty"`
	OAuthState    string `json:"oauth_state,omitempty"`
	// IssuedAtNanos distinguishes a freshly authenticated token from tokens
	// revoked earlier in the same second. JWT's standard iat only stores seconds.
	IssuedAtNanos int64 `json:"iat_ns,omitempty"`
	// ImpersonatedBy is the admin user ID that minted this token via
	// AdminImpersonate. Non-empty on every token issued for an "log in as"
	// session, never on a normal login/OAuth/refresh token.
	ImpersonatedBy string `json:"impersonated_by,omitempty"`
	jwt.RegisteredClaims
}

var ErrTokenRevoked = errors.New("token is revoked")

// GenerateAccessToken creates a short-lived JWT
func (s *Service) GenerateAccessToken(user *models.User) (string, error) {
	return s.generateToken(user, "access", AccessTokenDuration, "")
}

// GenerateRefreshToken creates a longer-lived JWT used only to mint new access tokens.
func (s *Service) GenerateRefreshToken(user *models.User) (string, error) {
	return s.generateToken(user, "refresh", RefreshTokenDuration, "")
}

// GenerateImpersonationAccessToken creates the access token for an admin
// "log in as" session. adminID is stamped into the claims so the session is
// traceable even though every subsequent request is authenticated as the
// target user.
func (s *Service) GenerateImpersonationAccessToken(user *models.User, adminID string) (string, error) {
	return s.generateToken(user, "access", ImpersonationTokenDuration, adminID)
}

// GenerateImpersonationRefreshToken mints the matching refresh token. It is
// deliberately given the same short lifetime as the access token — see
// ValidateRefreshToken's caller in the /auth/refresh handler, which refuses
// to renew an impersonation session at all — so impersonation cannot be
// silently extended into a long-lived session.
func (s *Service) GenerateImpersonationRefreshToken(user *models.User, adminID string) (string, error) {
	return s.generateToken(user, "refresh", ImpersonationTokenDuration, adminID)
}

// GenerateOAuthBindIntent signs the reauthenticated account, provider and
// browser state into a short-lived HttpOnly cookie. The callback can then
// prove it is completing the same user's binding flow without storing a
// password or TOTP code across the third-party redirect.
func (s *Service) GenerateOAuthBindIntent(userID, provider, state string) (string, error) {
	now := time.Now()
	claims := &Claims{
		UserID:        userID,
		TokenType:     "oauth_bind",
		OAuthProvider: strings.ToLower(strings.TrimSpace(provider)),
		OAuthState:    state,
		IssuedAtNanos: now.UnixNano(),
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(OAuthBindIntentDuration)),
			IssuedAt:  jwt.NewNumericDate(now),
			Issuer:    "nodemail",
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(s.secret)
}

func (s *Service) ValidateOAuthBindIntent(tokenStr, userID, provider, state string) error {
	claims, err := s.validateToken(tokenStr)
	if err != nil {
		return err
	}
	if claims.TokenType != "oauth_bind" || claims.UserID != userID ||
		claims.OAuthProvider != strings.ToLower(strings.TrimSpace(provider)) ||
		claims.OAuthState == "" || claims.OAuthState != state {
		return errors.New("invalid oauth bind intent")
	}
	return nil
}

func (s *Service) generateToken(user *models.User, tokenType string, duration time.Duration, impersonatedBy string) (string, error) {
	now := time.Now()
	claims := &Claims{
		UserID:         user.ID.String(),
		Username:       user.Username,
		IsAdmin:        user.IsAdmin,
		TokenType:      tokenType,
		IssuedAtNanos:  now.UnixNano(),
		ImpersonatedBy: impersonatedBy,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(duration)),
			IssuedAt:  jwt.NewNumericDate(now),
			Issuer:    "nodemail",
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(s.secret)
}

// ValidateAccessToken parses and validates a JWT
func (s *Service) ValidateAccessToken(tokenStr string) (*Claims, error) {
	claims, err := s.validateToken(tokenStr)
	if err != nil {
		return nil, err
	}
	if claims.TokenType != "" && claims.TokenType != "access" {
		return nil, errors.New("invalid token type")
	}
	return claims, nil
}

// ValidateRefreshToken parses and validates a refresh JWT.
func (s *Service) ValidateRefreshToken(tokenStr string) (*Claims, error) {
	claims, err := s.validateToken(tokenStr)
	if err != nil {
		return nil, err
	}
	if claims.TokenType != "refresh" {
		return nil, errors.New("invalid token type")
	}
	return claims, nil
}

func (s *Service) validateToken(tokenStr string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return s.secret, nil
	})
	if err != nil {
		return nil, err
	}
	if claims, ok := token.Claims.(*Claims); ok && token.Valid {
		// Redis check
		if s.redis != nil {
			if res, _ := s.redis.Get(context.Background(), "jwt_blacklist:"+tokenStr).Result(); res != "" {
				return nil, errors.New("token is revoked")
			}

			// Check user level revocation
			if revTs, err := s.redis.Get(context.Background(), "jwt_revoke_user:"+claims.UserID).Int64(); err == nil {
				// New revocation markers use nanoseconds. Continue honoring legacy
				// second-resolution markers until their seven-day TTL expires.
				if revTs > 1_000_000_000_000 {
					issued := claims.IssuedAtNanos
					if issued == 0 && claims.IssuedAt != nil {
						issued = claims.IssuedAt.Unix() * int64(time.Second)
					}
					if issued > 0 && issued <= revTs {
						return nil, errors.New("user sessions revoked")
					}
				} else if claims.IssuedAt != nil && claims.IssuedAt.Unix() <= revTs {
					return nil, errors.New("user sessions revoked")
				}
			}
		}
		return claims, nil
	}
	return nil, errors.New("invalid token")
}

// ValidateTokenForUser applies the durable, database-backed revocation
// boundary after the caller has loaded the user. Redis checks in validateToken
// are only a fast-path cache; this check is authoritative.
func (s *Service) ValidateTokenForUser(claims *Claims, user *models.User) error {
	if claims == nil || user == nil || claims.UserID == "" || claims.UserID != user.ID.String() {
		return errors.New("token user mismatch")
	}
	if user.TokenValidAfter.IsZero() || user.TokenValidAfter.Unix() <= 0 {
		return nil
	}
	issuedAt := claims.IssuedAtNanos
	if issuedAt == 0 && claims.IssuedAt != nil {
		issuedAt = claims.IssuedAt.Time.UnixNano()
	}
	if issuedAt == 0 || issuedAt <= user.TokenValidAfter.UnixNano() {
		return ErrTokenRevoked
	}
	return nil
}

// RevokeAccessToken puts a token in Redis blacklist
func (s *Service) RevokeAccessToken(ctx context.Context, tokenStr string, exp time.Duration) error {
	if s.redis != nil {
		return s.redis.Set(ctx, "jwt_blacklist:"+tokenStr, "1", exp).Err()
	}
	return nil
}

// RevokeUserTokens advances the durable database boundary and deletes legacy
// session rows in one transaction. Redis is updated only as a best-effort
// cache after commit; losing Redis cannot make an old JWT valid again.
func (s *Service) RevokeUserTokens(ctx context.Context, userID string) error {
	if s == nil || s.db == nil {
		return errors.New("token revocation database unavailable")
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	marker, err := s.InvalidateUserTokensTx(ctx, tx, userID)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id=$1`, userID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.cacheUserTokenRevocation(ctx, userID, marker)
	return nil
}

// InvalidateUserTokensTx advances a user's revocation boundary using the
// caller's transaction. Credential-changing code must use this method instead
// of opening a second connection while it already holds the users row lock.
func (s *Service) InvalidateUserTokensTx(ctx context.Context, tx pgx.Tx, userID string) (time.Time, error) {
	if tx == nil {
		return time.Time{}, errors.New("token revocation transaction unavailable")
	}
	var marker time.Time
	err := tx.QueryRow(ctx, `
		UPDATE users
		SET token_valid_after = GREATEST(clock_timestamp(), token_valid_after + INTERVAL '1 microsecond')
		WHERE id=$1
		RETURNING token_valid_after
	`, userID).Scan(&marker)
	return marker, err
}

// CacheUserTokenRevocation mirrors a committed database marker into Redis.
// Callers intentionally ignore cache failures because PostgreSQL is the
// authority checked on every browser JWT request.
func (s *Service) CacheUserTokenRevocation(ctx context.Context, userID string, marker time.Time) {
	s.cacheUserTokenRevocation(ctx, userID, marker)
}

func (s *Service) cacheUserTokenRevocation(ctx context.Context, userID string, marker time.Time) {
	if s == nil || s.redis == nil || marker.IsZero() {
		return
	}
	if err := s.redis.Set(ctx, "jwt_revoke_user:"+userID, marker.UnixNano(), RefreshTokenDuration).Err(); err != nil {
		log.Warn().Err(err).Str("user_id", userID).Msg("failed to update token revocation cache")
	}
}

// ValidateTOTP verifies a TOTP code against a base32 secret, allowing ±1 time
// step (±30s) of skew between the server clock and the authenticator app. The
// default totp.Validate uses Skew=0, so even minor server clock drift rejects
// otherwise-correct codes with "invalid totp"; tolerating one step avoids that.
func ValidateTOTP(code, secret string) bool {
	ok, _ := totp.ValidateCustom(strings.TrimSpace(code), secret, time.Now(), totp.ValidateOpts{
		Period:    30,
		Skew:      1,
		Digits:    otp.DigitsSix,
		Algorithm: otp.AlgorithmSHA1,
	})
	return ok
}

// Login and step-up throttles pre-reserve attempt budgets with one Lua command,
// so concurrent guesses cannot all slip through a separate check/increment.
const (
	loginFailWindow  = 15 * time.Minute
	loginFailLimit   = 8
	stepUpFailWindow = 15 * time.Minute
	stepUpFailLimit  = 5
)

// ErrLoginLocked is returned when a username has failed too many recent
// attempts, regardless of which IP they came from.
var ErrLoginLocked = errors.New("登录失败次数过多，请 15 分钟后再试")
var ErrLoginUnavailable = errors.New("登录安全验证服务暂时不可用，请稍后重试")
var ErrStepUpLocked = errors.New("安全验证失败次数过多，请 15 分钟后再试")
var ErrStepUpUnavailable = errors.New("安全验证服务暂时不可用，请稍后重试")
var ErrOAuthBindingConflict = errors.New("第三方账号绑定冲突")

func loginThrottleKey(username string) string {
	return "login_throttle:" + strings.ToLower(strings.TrimSpace(username))
}

var reserveThrottleAttemptScript = redis.NewScript(`
local limit = tonumber(ARGV[1])
local ttl = tonumber(ARGV[2])
for _, key in ipairs(KEYS) do
  local current = tonumber(redis.call('GET', key) or '0')
  if current >= limit then
    return 0
  end
end
for _, key in ipairs(KEYS) do
  redis.call('INCR', key)
  if redis.call('PTTL', key) < 0 then
    redis.call('PEXPIRE', key, ttl)
  end
end
return 1
`)

func (s *Service) reserveThrottleAttempt(ctx context.Context, keys []string, limit int, window time.Duration, unavailable error) (bool, error) {
	if s == nil || s.redis == nil {
		return true, nil
	}
	allowed, err := reserveThrottleAttemptScript.Run(ctx, s.redis, keys, limit, window.Milliseconds()).Int64()
	if err != nil {
		return false, fmt.Errorf("%w: %v", unavailable, err)
	}
	return allowed == 1, nil
}

func (s *Service) ReserveLoginAttempt(ctx context.Context, username string) error {
	if s.redis == nil {
		return nil
	}
	allowed, err := s.reserveThrottleAttempt(ctx, []string{loginThrottleKey(username)}, loginFailLimit, loginFailWindow, ErrLoginUnavailable)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrLoginLocked
	}
	return nil
}

func stepUpThrottleKeys(userID, ip string) []string {
	ipDigest := sha256.Sum256([]byte(strings.TrimSpace(ip)))
	return []string{
		"stepup_throttle:user:" + strings.TrimSpace(userID),
		fmt.Sprintf("stepup_throttle:ip:%x", ipDigest[:12]),
	}
}

// ReserveStepUpAttempt atomically claims one attempt from both the account and
// IP budgets before bcrypt/TOTP work starts. This closes the check-then-incr
// race that otherwise lets concurrent guesses all pass the limit.
func (s *Service) ReserveStepUpAttempt(ctx context.Context, userID, ip string) error {
	if s == nil || s.redis == nil {
		return nil
	}
	allowed, err := s.reserveThrottleAttempt(ctx, stepUpThrottleKeys(userID, ip), stepUpFailLimit, stepUpFailWindow, ErrStepUpUnavailable)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrStepUpLocked
	}
	return nil
}

// ClearStepUpAttempts clears the reserved/failure counters after successful
// reauthentication. A failed check keeps its one pre-reserved attempt and must
// never increment a second time.
func (s *Service) ClearStepUpAttempts(ctx context.Context, userID, ip string) error {
	if s == nil || s.redis == nil {
		return nil
	}
	if err := s.redis.Del(ctx, stepUpThrottleKeys(userID, ip)...).Err(); err != nil {
		return fmt.Errorf("%w: %v", ErrStepUpUnavailable, err)
	}
	return nil
}

func (s *Service) ClearLoginAttempts(ctx context.Context, username string) error {
	if s == nil || s.redis == nil {
		return nil
	}
	if err := s.redis.Del(ctx, loginThrottleKey(username)).Err(); err != nil {
		return fmt.Errorf("%w: %v", ErrLoginUnavailable, err)
	}
	return nil
}

var releaseLoginAttemptScript = redis.NewScript(`
local current = tonumber(redis.call('GET', KEYS[1]) or '0')
if current <= 1 then
  redis.call('DEL', KEYS[1])
  return 0
end
return redis.call('DECR', KEYS[1])
`)

func (s *Service) releaseLoginAttempt(ctx context.Context, username string) error {
	if s == nil || s.redis == nil {
		return nil
	}
	if _, err := releaseLoginAttemptScript.Run(ctx, s.redis, []string{loginThrottleKey(username)}).Result(); err != nil {
		return fmt.Errorf("%w: %v", ErrLoginUnavailable, err)
	}
	return nil
}

// LoginLocal authenticates with username + password (+ TOTP when enabled).
func (s *Service) LoginLocal(ctx context.Context, username, password, totpCode string) (*models.User, error) {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return nil, errors.New("invalid credentials")
	}
	var user models.User
	var totpSecret string
	err := s.db.QueryRow(ctx, `
		SELECT id, username, COALESCE(email, ''), COALESCE(external_id, ''), password_hash, timezone, level, is_admin, is_active, totp_enabled, COALESCE(totp_secret, ''), created_at, updated_at, COALESCE(avatar_url, ''), email_verified
		FROM users WHERE username = $1 AND provider = 'local'
	`, username).Scan(
		&user.ID, &user.Username, &user.Email, &user.ExternalID, &user.PasswordHash,
		&user.Timezone, &user.Level, &user.IsAdmin, &user.IsActive, &user.TOTPEnabled, &totpSecret,
		&user.CreatedAt, &user.UpdatedAt, &user.AvatarURL, &user.EmailVerified,
	)
	if err != nil {
		// Unknown username: nothing to throttle by account, the per-IP limiter
		// on the route already covers username-guessing traffic.
		return nil, errors.New("invalid credentials")
	}
	if !user.IsActive {
		return nil, errors.New("account disabled")
	}
	// Reserve before either expensive verifier runs. Unknown usernames return
	// above and remain covered by the route's IP limiter without creating an
	// attacker-controlled Redis key per guessed name.
	if err := s.ReserveLoginAttempt(ctx, username); err != nil {
		return nil, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, errors.New("invalid credentials")
	}
	if user.TOTPEnabled {
		if strings.TrimSpace(totpCode) == "" {
			// The client just hasn't supplied a code yet, so release only this
			// reservation without erasing earlier failed TOTP attempts.
			if err := s.releaseLoginAttempt(ctx, username); err != nil {
				return nil, err
			}
			return nil, errors.New("totp required")
		}
		if totpSecret == "" || !ValidateTOTP(totpCode, totpSecret) {
			return nil, errors.New("invalid totp")
		}
	}

	if err := s.ClearLoginAttempts(ctx, username); err != nil {
		return nil, err
	}
	user.CanUsePasswordRecovery = user.PasswordHash != ""
	return &user, nil
}

// RegisterLocal creates a new local user. Email is optional: an account can
// be created from just a username and password, since this product issues
// mailboxes itself and does not need an external address to prove signup.
func (s *Service) RegisterLocal(ctx context.Context, username, password, email string) (*models.User, error) {
	username = strings.TrimSpace(username)
	if len(password) < 8 {
		return nil, errors.New("password must be at least 8 characters")
	}
	if len([]byte(password)) > 72 {
		return nil, errors.New("password must not exceed 72 bytes")
	}
	if err := s.checkUsernameAvailable(ctx, username); err != nil {
		return nil, err
	}
	email = strings.TrimSpace(email)
	if email != "" {
		if err := s.checkEmailAvailable(ctx, email); err != nil {
			return nil, err
		}
		normalized, err := NormalizeEmail(email)
		if err != nil {
			return nil, err
		}
		email = normalized
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	// This path never proves ownership of the address (that's what the
	// verify-code flow is for), so the email is stored but left unverified
	// even if one was supplied. It can still be confirmed later through the
	// account-settings bind-email flow.
	return s.createLocalUser(ctx, username, email, string(hash), false)
}

func (s *Service) seedDefaultLabels(ctx context.Context, userID uuid.UUID) error {
	if userID == uuid.Nil {
		return nil
	}

	defaultLabels := []struct {
		Name  string
		Color string
	}{
		{"个人", "#10b981"},
		{"垃圾邮件", "#ef4444"},
		{"工作", "#3b82f6"},
		{"已归档", "#8b5cf6"},
		{"重要", "#f59e0b"},
	}

	for _, label := range defaultLabels {
		if _, err := s.db.Exec(ctx, `
			INSERT INTO labels (user_id, name, color)
			VALUES ($1, $2, $3)
			ON CONFLICT (user_id, name) DO NOTHING
		`, userID, label.Name, label.Color); err != nil {
			return err
		}
	}
	return nil
}

func isReservedUsername(username string) bool {
	_, ok := reservedUsernames[strings.ToLower(strings.TrimSpace(username))]
	return ok
}

// OAuthCallback processes an OAuth provider callback
// The frontend sends: provider name + access_token (from provider)
// We call the provider's userinfo endpoint to get user info
func (s *Service) OAuthCallback(ctx context.Context, providerName, accessToken string) (*models.User, error) {
	result, err := s.oauthCallbackWithTokenData(ctx, providerName, oauthTokenData{AccessToken: accessToken})
	if err != nil {
		return nil, err
	}
	return result.User, nil
}

func (s *Service) oauthCallbackWithTokenData(ctx context.Context, providerName string, tokenData oauthTokenData) (*OAuthLoginResult, error) {
	// Load provider config from DB
	var provider models.OAuthProvider
	err := s.db.QueryRow(ctx, `
		SELECT id, name, userinfo_url, is_enabled
		FROM oauth_providers WHERE name = $1
	`, providerName).Scan(&provider.ID, &provider.Name, &provider.UserinfoURL, &provider.IsEnabled)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("failed to load oauth provider: %w", err)
		}
		if !strings.EqualFold(providerName, "nodeloc") {
			return nil, fmt.Errorf("unknown provider: %s", providerName)
		}
		clientID := firstEnv("NODELOC_CLIENT_ID", "NodeLoc_CLIENT_ID")
		if clientID == "" {
			return nil, fmt.Errorf("unknown provider: %s", providerName)
		}
		provider = models.OAuthProvider{
			Name:        "nodeloc",
			ClientID:    clientID,
			UserinfoURL: getEnv("NODELOC_USERINFO_URL", "https://www.nodeloc.com/oauth-provider/userinfo"),
			IsEnabled:   true,
		}
	}
	providerName = provider.Name
	if !provider.IsEnabled {
		return nil, fmt.Errorf("provider %s is disabled", providerName)
	}

	identity, err := s.fetchOAuthIdentity(ctx, provider.Name, provider.UserinfoURL, tokenData.AccessToken)
	if err != nil {
		return nil, err
	}

	// Serialize every operation for one external identity across direct login
	// and manual linking. All competing paths acquire the same PostgreSQL
	// advisory lock before changing users or bindings.
	var identityLock pgx.Tx
	if strings.TrimSpace(providerName) != "" && strings.TrimSpace(identity.ExternalID) != "" {
		identityLock, err = s.db.Begin(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to start oauth identity lock: %w", err)
		}
		if _, err := identityLock.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, oauthIdentityLockKey(providerName, identity.ExternalID)); err != nil {
			_ = identityLock.Rollback(ctx)
			return nil, fmt.Errorf("failed to lock oauth identity: %w", err)
		}
		defer func() {
			if identityLock != nil {
				_ = identityLock.Rollback(ctx)
			}
		}()
	}
	finishLogin := func(result *OAuthLoginResult) (*OAuthLoginResult, error) {
		if identityLock != nil {
			if err := identityLock.Commit(ctx); err != nil {
				return nil, fmt.Errorf("failed to release oauth identity lock: %w", err)
			}
			identityLock = nil
		}
		return result, nil
	}
	// The advisory-lock transaction also carries binding and account changes.
	// For NodeLoc this keeps the displayed external tier and mapped local quota
	// on a single commit boundary.
	var identityDB oauthBindingDB = s.db
	if identityLock != nil {
		identityDB = identityLock
	}

	policy := s.loadExternalLevelPolicy(ctx)
	externalLevel := identity.ExternalLevel
	targetLevel := policy.localLevelForExternal(externalLevel)

	boundUser, err := s.loadBoundOAuthUser(ctx, providerName, identity.ExternalID)
	if err == nil && boundUser != nil {
		if !boundUser.IsActive {
			return nil, errors.New("account disabled")
		}
		if err := s.upsertOAuthBindingWithDB(ctx, identityDB, boundUser.ID, providerName, identity, tokenData); err != nil {
			return nil, err
		}
		if policy.syncsLevel(providerName) && normalizeExternalLevelCode(externalLevel) != "" {
			if _, err := identityDB.Exec(ctx, `
				UPDATE users SET level = $1, updated_at = NOW() WHERE id = $2
			`, targetLevel, boundUser.ID); err != nil {
				return nil, fmt.Errorf("failed to sync bound oauth user level: %w", err)
			}
			boundUser.Level = targetLevel
		}
		if identity.AvatarURL != "" {
			s.syncOAuthAvatarWithDB(ctx, identityDB, boundUser.ID, identity.AvatarURL)
			boundUser.AvatarURL = identity.AvatarURL
		}
		return finishLogin(&OAuthLoginResult{User: boundUser})
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("failed to load oauth binding owner: %w", err)
	}

	// Legacy standalone OAuth users may predate oauth_account_bindings. Resolve
	// them before applying admission policy: minimum trust level is a rule for
	// first registration/binding, not a way to lock an existing user out.
	var existingID uuid.UUID
	var existingActive bool
	existingErr := s.db.QueryRow(ctx, `
		SELECT id, is_active FROM users WHERE external_id = $1 AND provider = $2
	`, identity.ExternalID, providerName).Scan(&existingID, &existingActive)
	if existingErr != nil && !errors.Is(existingErr, pgx.ErrNoRows) {
		return nil, fmt.Errorf("failed to look up oauth user: %w", existingErr)
	}
	hasStandaloneAccount := existingErr == nil && existingID != uuid.Nil

	// Community trust-level admission applies only when this callback would
	// establish a new account or a first binding. Providers without levels are
	// unaffected.
	if !hasStandaloneAccount && providerHasExternalLevels(providerName) {
		if normalizeExternalLevelCode(externalLevel) == "" {
			return nil, fmt.Errorf("external account did not provide a recognized trust level")
		}
		if !policy.allowExternalLevel(externalLevel) {
			return nil, fmt.Errorf("external account level does not meet the minimum access requirement")
		}
	}

	// A confirmed address is proof of ownership: signing in with Google or
	// GitHub on an address that already belongs to a verified account joins
	// that account instead of creating a second one.
	if !hasStandaloneAccount && !strings.EqualFold(providerName, "nodeloc") && identity.EmailVerified && identity.Email != "" {
		if linked, err := s.linkOAuthByVerifiedEmail(ctx, providerName, identity, tokenData, policy); err != nil {
			return nil, err
		} else if linked != nil {
			return finishLogin(&OAuthLoginResult{User: linked})
		}
	}

	// Upsert user
	var user models.User
	if hasStandaloneAccount {
		if !existingActive {
			return nil, errors.New("account disabled")
		}
		// Another account may already hold the provider's current display name,
		// so a rename must never be able to fail the whole login.
		renameTo := s.availableUsername(ctx, identity.ProfileName, existingID)
		// Standalone NodeLoc accounts predate oauth_account_bindings. Persist the
		// provider identity on login as well, so the admin UI can show the real
		// NodeLoc level instead of inferring it from the local quota level. Keep
		// this before the local-level update so previous_level records the value
		// that was in effect before NodeLoc synchronization.
		if strings.EqualFold(providerName, "nodeloc") {
			if err := s.upsertOAuthBindingWithDB(ctx, identityDB, existingID, providerName, identity, tokenData); err != nil {
				return nil, err
			}
		}
		if policy.syncsLevel(providerName) && normalizeExternalLevelCode(externalLevel) != "" {
			_, err = identityDB.Exec(ctx, `
				UPDATE users
				SET username = $1, level = $2, updated_at = NOW()
				WHERE id = $3
			`, renameTo, targetLevel, existingID)
		} else {
			_, err = identityDB.Exec(ctx, `
				UPDATE users
				SET username = $1, updated_at = NOW()
				WHERE id = $2
			`, renameTo, existingID)
		}
		if err != nil {
			return nil, fmt.Errorf("failed to update oauth user: %w", err)
		}
		if identity.AvatarURL != "" {
			s.syncOAuthAvatarWithDB(ctx, identityDB, existingID, identity.AvatarURL)
		}
	} else {
		if err := s.RequireRegistrationEnabled(ctx); err != nil {
			return nil, err
		}
		username, err := s.uniqueUsername(ctx, identity.ProfileName)
		if err != nil {
			return nil, err
		}
		err = s.db.QueryRow(ctx, `
			INSERT INTO users (username, email, external_id, provider, level, email_verified, avatar_url)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			RETURNING id, username, COALESCE(email, ''), COALESCE(external_id, ''), provider, timezone, level, is_admin, is_active, totp_enabled, created_at, updated_at, COALESCE(avatar_url, ''), email_verified
		`, username, nullableEmail(identity.Email), identity.ExternalID, providerName, targetLevel, identity.EmailVerified, nullableString(identity.AvatarURL)).Scan(
			&user.ID, &user.Username, &user.Email, &user.ExternalID, &user.Provider,
			&user.Timezone, &user.Level, &user.IsAdmin, &user.IsActive, &user.TOTPEnabled,
			&user.CreatedAt, &user.UpdatedAt, &user.AvatarURL, &user.EmailVerified,
		)
		if err != nil && strings.Contains(err.Error(), "idx_users_verified_email") {
			// Lost the race against another signup for the same address; keep
			// the account, just without the address attached.
			err = s.db.QueryRow(ctx, `
				INSERT INTO users (username, external_id, provider, level, avatar_url)
				VALUES ($1, $2, $3, $4, $5)
				RETURNING id, username, COALESCE(email, ''), COALESCE(external_id, ''), provider, timezone, level, is_admin, is_active, totp_enabled, created_at, updated_at, COALESCE(avatar_url, ''), email_verified
			`, username, identity.ExternalID, providerName, targetLevel, nullableString(identity.AvatarURL)).Scan(
				&user.ID, &user.Username, &user.Email, &user.ExternalID, &user.Provider,
				&user.Timezone, &user.Level, &user.IsAdmin, &user.IsActive, &user.TOTPEnabled,
				&user.CreatedAt, &user.UpdatedAt, &user.AvatarURL, &user.EmailVerified,
			)
		}
		if err != nil {
			return nil, fmt.Errorf("failed to create oauth user: %w", err)
		}
		if strings.EqualFold(providerName, "nodeloc") {
			if err := s.upsertOAuthBindingWithDB(ctx, identityDB, user.ID, providerName, identity, tokenData); err != nil {
				// This account was created in the current callback and has not yet
				// received labels or mailboxes. Remove it if the corresponding
				// identity row cannot be saved, so a retry does not inherit an
				// unusable standalone account.
				if _, cleanupErr := s.db.Exec(ctx, `
					DELETE FROM users
					WHERE id = $1 AND provider = $2 AND external_id = $3
					  AND NOT EXISTS (SELECT 1 FROM mailboxes WHERE user_id = $1)
				`, user.ID, providerName, identity.ExternalID); cleanupErr != nil {
					log.Error().Err(cleanupErr).Str("user_id", user.ID.String()).Msg("failed to clean up incomplete oauth user")
				}
				return nil, err
			}
		}
		if err := s.seedDefaultLabels(ctx, user.ID); err != nil {
			log.Warn().Err(err).Str("user_id", user.ID.String()).Msg("failed to seed default labels for oauth user")
		}
		return finishLogin(&OAuthLoginResult{User: &user, IsNewUser: true})
	}

	err = identityDB.QueryRow(ctx, `
		SELECT id, username, COALESCE(email, ''), COALESCE(external_id, ''), timezone, level, is_admin, is_active, totp_enabled, provider, created_at, updated_at, COALESCE(avatar_url, ''),
		       email_verified, (provider = 'local' AND password_hash IS NOT NULL)
		FROM users WHERE external_id = $1 AND provider = $2
	`, identity.ExternalID, providerName).Scan(
		&user.ID, &user.Username, &user.Email, &user.ExternalID, &user.Timezone,
		&user.Level, &user.IsAdmin, &user.IsActive, &user.TOTPEnabled, &user.Provider,
		&user.CreatedAt, &user.UpdatedAt, &user.AvatarURL, &user.EmailVerified, &user.CanUsePasswordRecovery,
	)
	if err != nil || user.ID == uuid.Nil {
		return nil, fmt.Errorf("failed to load oauth user")
	}
	if !user.IsActive {
		return nil, errors.New("account disabled")
	}

	return finishLogin(&OAuthLoginResult{User: &user})
}

func (s *Service) BeginOAuthBind(ctx context.Context, providerName, redirectURI, state string) (string, error) {
	return s.GetOAuthURL(ctx, providerName, redirectURI, state)
}

func (s *Service) ExchangeCodeForBind(ctx context.Context, userID uuid.UUID, providerName, code, redirectURI string) (*models.OAuthAccountBinding, error) {
	provider, err := s.loadOAuthProviderForCodeFlow(ctx, providerName, true)
	if err != nil {
		return nil, fmt.Errorf("provider not found")
	}

	form := url.Values{
		"grant_type":   {"authorization_code"},
		"code":         {code},
		"redirect_uri": {redirectURI},
	}
	body, err := s.exchangeOAuthToken(ctx, provider.TokenURL, provider.ClientID, provider.ClientSecret, form)
	if err != nil {
		return nil, err
	}
	tokenData := parseOAuthTokenData(body)
	if tokenData.AccessToken == "" {
		msg := strings.TrimSpace(string(body))
		if msg == "" {
			msg = "empty token response"
		}
		return nil, fmt.Errorf("no access token in response: %s", msg)
	}

	// loadOAuthProviderForCodeFlow does not select the name column, so the
	// requested provider name is the only reliable one here.
	identity, err := s.fetchOAuthIdentity(ctx, providerName, provider.UserinfoURL, tokenData.AccessToken)
	if err != nil {
		return nil, err
	}
	policy := s.loadExternalLevelPolicy(ctx)
	return s.bindOAuthAccount(ctx, userID, providerName, identity, tokenData, policy)
}

func (s *Service) bindOAuthAccount(ctx context.Context, userID uuid.UUID, providerName string, identity oauthIdentity, tokenData oauthTokenData, policy externalLevelPolicy) (*models.OAuthAccountBinding, error) {
	providerName = strings.ToLower(strings.TrimSpace(providerName))
	identity.ExternalID = strings.TrimSpace(identity.ExternalID)
	identity.ExternalLevel = normalizeExternalLevelCode(identity.ExternalLevel)
	if providerName == "" || identity.ExternalID == "" {
		return nil, errors.New("incomplete oauth identity")
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to start oauth binding transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, oauthIdentityLockKey(providerName, identity.ExternalID)); err != nil {
		return nil, fmt.Errorf("failed to lock oauth identity: %w", err)
	}

	var existingUserID uuid.UUID
	err = tx.QueryRow(ctx, `
		SELECT user_id FROM oauth_account_bindings WHERE provider = $1 AND external_id = $2
	`, providerName, identity.ExternalID).Scan(&existingUserID)
	if err == nil && existingUserID != uuid.Nil && existingUserID != userID {
		return nil, fmt.Errorf("%w: this %s account is already linked to another user", ErrOAuthBindingConflict, providerName)
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("failed to check oauth identity owner: %w", err)
	}

	var legacyOAuthUserID uuid.UUID
	err = tx.QueryRow(ctx, `
		SELECT id
		FROM users
		WHERE external_id = $1 AND provider = $2
	`, identity.ExternalID, providerName).Scan(&legacyOAuthUserID)
	if err == nil && legacyOAuthUserID != uuid.Nil && legacyOAuthUserID != userID {
		return nil, fmt.Errorf("%w: this %s account already exists as a standalone login account", ErrOAuthBindingConflict, providerName)
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("failed to check standalone oauth account: %w", err)
	}

	targetLevel := policy.localLevelForExternal(identity.ExternalLevel)
	var currentLevel int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(level, 0) FROM users WHERE id = $1 FOR UPDATE`, userID).Scan(&currentLevel); err != nil {
		return nil, fmt.Errorf("failed to load current user level: %w", err)
	}
	var currentlyBoundExternalID string
	err = tx.QueryRow(ctx, `
		SELECT external_id FROM oauth_account_bindings
		WHERE user_id = $1 AND provider = $2
	`, userID, providerName).Scan(&currentlyBoundExternalID)
	if err == nil && currentlyBoundExternalID != identity.ExternalID {
		return nil, fmt.Errorf("%w: this user is already linked to another %s account", ErrOAuthBindingConflict, providerName)
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("failed to recheck oauth binding: %w", err)
	}
	isFirstBinding := errors.Is(err, pgx.ErrNoRows)
	if isFirstBinding && providerHasExternalLevels(providerName) {
		if normalizeExternalLevelCode(identity.ExternalLevel) == "" {
			return nil, fmt.Errorf("external account did not provide a recognized trust level")
		}
		if !policy.allowExternalLevel(identity.ExternalLevel) {
			return nil, fmt.Errorf("external account level does not meet the minimum access requirement")
		}
	}
	var tokenExpiresAt *time.Time
	if tokenData.ExpiresIn > 0 {
		expiresAt := time.Now().Add(time.Duration(tokenData.ExpiresIn) * time.Second)
		tokenExpiresAt = &expiresAt
	}

	var binding models.OAuthAccountBinding
	var lastSyncedAt pgtype.Timestamptz
	encryptedAccessToken := s.encryptOAuthToken(tokenData.AccessToken)
	encryptedRefreshToken := s.encryptOAuthToken(tokenData.RefreshToken)
	syncError := ""
	if providerHasExternalLevels(providerName) && normalizeExternalLevelCode(identity.ExternalLevel) == "" {
		syncError = "external trust level unavailable"
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO oauth_account_bindings (
			user_id, provider, external_id, external_account_name, external_display_name, external_level_code,
			previous_level, access_token, refresh_token, token_expires_at, last_synced_at, sync_error,
			sync_disabled_until, sync_disabled_reason, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NOW(), $11, NULL, '', NOW())
		ON CONFLICT (user_id, provider) DO UPDATE SET
			external_id = EXCLUDED.external_id,
			external_account_name = EXCLUDED.external_account_name,
			external_display_name = EXCLUDED.external_display_name,
			external_level_code = COALESCE(NULLIF(EXCLUDED.external_level_code, ''), oauth_account_bindings.external_level_code),
			previous_level = COALESCE(oauth_account_bindings.previous_level, EXCLUDED.previous_level),
			access_token = COALESCE(NULLIF(EXCLUDED.access_token, ''), oauth_account_bindings.access_token),
			refresh_token = COALESCE(NULLIF(EXCLUDED.refresh_token, ''), oauth_account_bindings.refresh_token),
			token_expires_at = COALESCE(EXCLUDED.token_expires_at, oauth_account_bindings.token_expires_at),
			last_synced_at = NOW(),
			sync_error = EXCLUDED.sync_error,
			sync_disabled_until = NULL,
			sync_disabled_reason = '',
			updated_at = NOW()
		RETURNING id, user_id, provider, external_id,
			COALESCE(external_account_name, ''),
			COALESCE(external_display_name, ''),
			COALESCE(external_level_code, ''),
			previous_level,
			last_synced_at,
			COALESCE(sync_error, ''),
			COALESCE(sync_disabled_reason, ''),
			created_at, updated_at
	`, userID, providerName, identity.ExternalID, identity.AccountName, identity.DisplayName, identity.ExternalLevel, currentLevel, encryptedAccessToken, encryptedRefreshToken, tokenExpiresAt, syncError).Scan(
		&binding.ID, &binding.UserID, &binding.Provider, &binding.ExternalID,
		&binding.ExternalAccountName, &binding.ExternalDisplayName, &binding.ExternalLevelCode, &binding.PreviousLevel,
		&lastSyncedAt, &binding.SyncError, &binding.SyncDisabledReason,
		&binding.CreatedAt, &binding.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to save oauth binding: %w", err)
	}
	if lastSyncedAt.Valid {
		binding.LastSyncedAt = &lastSyncedAt.Time
	}

	// The first explicit link always applies the external-level mapping. The
	// sync_on_login setting only controls later refreshes during sign-in or the
	// background synchronizer; it must not leave a newly linked account on a
	// stale local quota.
	if providerHasExternalLevels(providerName) && normalizeExternalLevelCode(identity.ExternalLevel) != "" {
		if _, err := tx.Exec(ctx, `
			UPDATE users SET level = $1, updated_at = NOW() WHERE id = $2
		`, targetLevel, userID); err != nil {
			return nil, fmt.Errorf("failed to update linked user level: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit oauth binding: %w", err)
	}
	if strings.TrimSpace(binding.SyncError) != "" {
		binding.Status = "sync_error"
	} else {
		binding.Status = "synchronized"
	}

	return &binding, nil
}

func oauthIdentityLockKey(providerName, externalID string) string {
	return strings.ToLower(strings.TrimSpace(providerName)) + ":" + strings.TrimSpace(externalID)
}

func (s *Service) UnbindOAuthAccount(ctx context.Context, userID uuid.UUID, providerName string) error {
	providerName = strings.ToLower(strings.TrimSpace(providerName))
	if userID == uuid.Nil || providerName == "" {
		return errors.New("invalid oauth binding owner")
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to start oauth unbind transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var userExists bool
	if err := tx.QueryRow(ctx, `SELECT true FROM users WHERE id = $1 FOR UPDATE`, userID).Scan(&userExists); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return errors.New("oauth binding owner not found")
		}
		return fmt.Errorf("failed to lock oauth binding owner: %w", err)
	}

	var previousLevel *int
	err = tx.QueryRow(ctx, `
		SELECT b.previous_level
		FROM oauth_account_bindings b
		WHERE b.user_id = $1 AND b.provider = $2
	`, userID, providerName).Scan(&previousLevel)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to load oauth binding: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		DELETE FROM oauth_account_bindings WHERE user_id = $1 AND provider = $2
	`, userID, providerName); err != nil {
		return fmt.Errorf("failed to remove oauth binding: %w", err)
	}

	if previousLevel != nil {
		if _, err := tx.Exec(ctx, `
			UPDATE users SET level = $1, updated_at = NOW() WHERE id = $2
		`, *previousLevel, userID); err != nil {
			return fmt.Errorf("failed to restore user level: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit oauth unbind: %w", err)
	}
	return nil
}

func (s *Service) ListOAuthBindings(ctx context.Context, userID uuid.UUID) ([]models.OAuthAccountBinding, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, user_id, provider, external_id,
			COALESCE(external_account_name, ''),
			COALESCE(external_display_name, ''),
			COALESCE(external_level_code, ''),
			previous_level,
			last_synced_at,
			COALESCE(sync_error, ''),
			COALESCE(sync_disabled_reason, ''),
			created_at, updated_at
		FROM oauth_account_bindings
		WHERE user_id = $1
		ORDER BY provider
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var bindings []models.OAuthAccountBinding
	for rows.Next() {
		var binding models.OAuthAccountBinding
		var lastSyncedAt pgtype.Timestamptz
		if err := rows.Scan(
			&binding.ID, &binding.UserID, &binding.Provider, &binding.ExternalID,
			&binding.ExternalAccountName, &binding.ExternalDisplayName, &binding.ExternalLevelCode, &binding.PreviousLevel,
			&lastSyncedAt, &binding.SyncError, &binding.SyncDisabledReason,
			&binding.CreatedAt, &binding.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if lastSyncedAt.Valid {
			binding.LastSyncedAt = &lastSyncedAt.Time
		}
		binding.NeedsReauth = strings.TrimSpace(binding.SyncDisabledReason) != "" ||
			strings.Contains(strings.ToLower(binding.SyncError), "authorization")
		switch {
		case binding.NeedsReauth:
			binding.Status = "reauthorization_required"
		case strings.TrimSpace(binding.SyncError) != "":
			binding.Status = "sync_error"
		case binding.LastSyncedAt == nil:
			binding.Status = "pending"
		default:
			binding.Status = "synchronized"
		}
		bindings = append(bindings, binding)
	}
	return bindings, nil
}

func (s *Service) loadBoundOAuthUser(ctx context.Context, providerName, externalID string) (*models.User, error) {
	var user models.User
	err := s.db.QueryRow(ctx, `
		SELECT u.id, u.username, COALESCE(u.email, ''), COALESCE(u.external_id, ''), u.timezone, u.level, u.is_admin, u.is_active, u.totp_enabled, u.provider, u.created_at, u.updated_at, COALESCE(u.avatar_url, ''),
		       u.email_verified, (u.provider = 'local' AND u.password_hash IS NOT NULL)
		FROM oauth_account_bindings b
		JOIN users u ON u.id = b.user_id
		WHERE b.provider = $1 AND b.external_id = $2
	`, providerName, externalID).Scan(
		&user.ID, &user.Username, &user.Email, &user.ExternalID, &user.Timezone,
		&user.Level, &user.IsAdmin, &user.IsActive, &user.TOTPEnabled, &user.Provider,
		&user.CreatedAt, &user.UpdatedAt, &user.AvatarURL, &user.EmailVerified, &user.CanUsePasswordRecovery,
	)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (s *Service) upsertOAuthBindingWithDB(ctx context.Context, db oauthBindingDB, userID uuid.UUID, providerName string, identity oauthIdentity, tokenData oauthTokenData) error {
	providerName = strings.ToLower(strings.TrimSpace(providerName))
	identity.ExternalID = strings.TrimSpace(identity.ExternalID)
	identity.ExternalLevel = normalizeExternalLevelCode(identity.ExternalLevel)
	if userID == uuid.Nil || providerName == "" || identity.ExternalID == "" {
		return errors.New("incomplete oauth identity")
	}
	var currentLevel int
	if err := db.QueryRow(ctx, `SELECT COALESCE(level, 0) FROM users WHERE id = $1`, userID).Scan(&currentLevel); err != nil {
		return fmt.Errorf("failed to load bound user level: %w", err)
	}
	var tokenExpiresAt *time.Time
	if tokenData.ExpiresIn > 0 {
		expiresAt := time.Now().Add(time.Duration(tokenData.ExpiresIn) * time.Second)
		tokenExpiresAt = &expiresAt
	}
	encryptedAccessToken := s.encryptOAuthToken(tokenData.AccessToken)
	encryptedRefreshToken := s.encryptOAuthToken(tokenData.RefreshToken)
	syncError := ""
	if providerHasExternalLevels(providerName) && normalizeExternalLevelCode(identity.ExternalLevel) == "" {
		syncError = "external trust level unavailable"
	}
	_, err := db.Exec(ctx, `
		INSERT INTO oauth_account_bindings (
			user_id, provider, external_id, external_account_name, external_display_name, external_level_code,
			previous_level, access_token, refresh_token, token_expires_at, last_synced_at, sync_error,
			sync_disabled_until, sync_disabled_reason, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NOW(), $11, NULL, '', NOW())
		ON CONFLICT (user_id, provider) DO UPDATE SET
			external_id = EXCLUDED.external_id,
			external_account_name = EXCLUDED.external_account_name,
			external_display_name = EXCLUDED.external_display_name,
			external_level_code = COALESCE(NULLIF(EXCLUDED.external_level_code, ''), oauth_account_bindings.external_level_code),
			previous_level = COALESCE(oauth_account_bindings.previous_level, EXCLUDED.previous_level),
			access_token = COALESCE(NULLIF(EXCLUDED.access_token, ''), oauth_account_bindings.access_token),
			refresh_token = COALESCE(NULLIF(EXCLUDED.refresh_token, ''), oauth_account_bindings.refresh_token),
			token_expires_at = COALESCE(EXCLUDED.token_expires_at, oauth_account_bindings.token_expires_at),
			last_synced_at = NOW(),
			sync_error = EXCLUDED.sync_error,
			sync_disabled_until = NULL,
			sync_disabled_reason = '',
			updated_at = NOW()
	`, userID, providerName, identity.ExternalID, identity.AccountName, identity.DisplayName, identity.ExternalLevel, currentLevel, encryptedAccessToken, encryptedRefreshToken, tokenExpiresAt, syncError)
	if err != nil {
		return fmt.Errorf("failed to sync oauth binding: %w", err)
	}
	return nil
}

func (s *Service) fetchOAuthIdentity(ctx context.Context, providerName, userinfoURL, accessToken string) (oauthIdentity, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, userinfoURL, nil)
	if err != nil {
		return oauthIdentity{}, fmt.Errorf("failed to create userinfo request")
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")
	resp, err := oauthHTTPClient.Do(req)
	if err != nil {
		return oauthIdentity{}, fmt.Errorf("failed to fetch userinfo: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		err := fmt.Errorf("userinfo request failed: %s", resp.Status)
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			err = oauthAuthorizationError{StatusCode: resp.StatusCode, Message: err.Error()}
		}
		return oauthIdentity{}, err
	}

	var info map[string]interface{}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if err := decoder.Decode(&info); err != nil {
		return oauthIdentity{}, fmt.Errorf("invalid userinfo response")
	}

	externalID := firstNonEmptyOAuthValue(info, "id", "sub", "user_id", "userId", "userID", "uid", "member_id", "memberId", "account_id", "accountId")
	accountName := firstNonEmptyOAuthValue(info, "username", "user_name", "userName", "login", "preferred_username", "preferredUsername", "screen_name", "screenName", "account")
	displayName := firstNonEmptyOAuthValue(info, "name", "nickname", "display_name", "displayName", "full_name", "fullName")
	profileName := buildOAuthProfileName(accountName, displayName)
	if externalID == "" || profileName == "" {
		return oauthIdentity{}, fmt.Errorf("incomplete userinfo from provider")
	}
	identity := oauthIdentity{
		ExternalID:    externalID,
		AccountName:   accountName,
		DisplayName:   displayName,
		ProfileName:   profileName,
		ExternalLevel: externalLevelFromUserinfo(providerName, info),
		Email:         strings.ToLower(strings.TrimSpace(firstNonEmptyOAuthValue(info, "email", "primary_email", "primaryEmail", "mail"))),
		EmailVerified: boolFromOAuthValue(info["email_verified"]) || boolFromOAuthValue(info["verified_email"]),
		AvatarURL:     extractOAuthAvatarURL(userinfoURL, info),
	}
	// GitHub's /user only exposes the *public* profile email and never says
	// whether it is confirmed, so the verified address has to be read from the
	// dedicated endpoint.
	if strings.EqualFold(providerName, "github") {
		if email, verified := s.fetchGitHubEmail(ctx, accessToken); email != "" {
			identity.Email = email
			identity.EmailVerified = verified
		}
	}
	return identity, nil
}

type oauthAuthorizationError struct {
	StatusCode int
	Message    string
}

func (e oauthAuthorizationError) Error() string {
	return e.Message
}

func isOAuthAuthorizationError(err error) bool {
	var authErr oauthAuthorizationError
	return errors.As(err, &authErr)
}

// NodeSeekOAuth is a helper for NodeSeek CAuth (pluggable)
// NodeSeek uses a custom OAuth flow: redirect -> callback with code -> exchange for token
func (s *Service) GetOAuthURL(ctx context.Context, providerName, redirectURI, state string) (string, error) {
	provider, err := s.loadOAuthProviderForCodeFlow(ctx, providerName, false)
	if err != nil {
		return "", fmt.Errorf("provider not found: %s", providerName)
	}

	params := url.Values{
		"client_id":     {provider.ClientID},
		"redirect_uri":  {redirectURI},
		"response_type": {"code"},
		"scope":         {provider.Scopes},
		"state":         {state},
	}
	return provider.AuthURL + "?" + params.Encode(), nil
}

// ExchangeCode exchanges an OAuth code for a user (full OAuth flow)
func (s *Service) ExchangeCode(ctx context.Context, providerName, code, redirectURI string) (*models.User, error) {
	result, err := s.ExchangeCodeWithLoginResult(ctx, providerName, code, redirectURI)
	if err != nil {
		return nil, err
	}
	return result.User, nil
}

func (s *Service) ExchangeCodeWithLoginResult(ctx context.Context, providerName, code, redirectURI string) (*OAuthLoginResult, error) {
	provider, err := s.loadOAuthProviderForCodeFlow(ctx, providerName, true)
	if err != nil {
		return nil, fmt.Errorf("provider not found")
	}

	form := url.Values{
		"grant_type":   {"authorization_code"},
		"code":         {code},
		"redirect_uri": {redirectURI},
	}

	body, err := s.exchangeOAuthToken(ctx, provider.TokenURL, provider.ClientID, provider.ClientSecret, form)
	if err != nil {
		return nil, err
	}

	tokenData := parseOAuthTokenData(body)
	if tokenData.AccessToken == "" {
		msg := strings.TrimSpace(string(body))
		if msg == "" {
			msg = "empty token response"
		}
		return nil, fmt.Errorf("no access token in response: %s", msg)
	}

	return s.oauthCallbackWithTokenData(ctx, providerName, tokenData)
}

func (s *Service) exchangeOAuthToken(ctx context.Context, tokenURL, clientID, clientSecret string, form url.Values) ([]byte, error) {
	formWithCreds := url.Values{}
	for k, v := range form {
		formWithCreds[k] = append([]string(nil), v...)
	}
	formWithCreds.Set("client_id", clientID)
	formWithCreds.Set("client_secret", clientSecret)

	body, status, err := doOAuthTokenRequest(ctx, tokenURL, formWithCreds, "", "")
	if err == nil {
		return body, nil
	}
	firstErr := err
	firstStatus := status
	firstBody := body

	body, status, err = doOAuthTokenRequest(ctx, tokenURL, form, clientID, clientSecret)
	if err == nil {
		return body, nil
	}

	if firstStatus == http.StatusUnauthorized || strings.Contains(strings.ToLower(string(firstBody)), "invalid_client") {
		return nil, firstErr
	}
	return nil, err
}

func doOAuthTokenRequest(ctx context.Context, tokenURL string, form url.Values, basicID, basicSecret string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, 0, fmt.Errorf("token exchange failed: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if basicID != "" || basicSecret != "" {
		req.SetBasicAuth(basicID, basicSecret)
	}

	resp, err := oauthHTTPClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("token exchange failed: %w", err)
	}
	defer resp.Body.Close()

	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if readErr != nil {
		return nil, resp.StatusCode, fmt.Errorf("token exchange failed: could not read response")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(body))
		if msg == "" {
			msg = resp.Status
		}
		return body, resp.StatusCode, fmt.Errorf("token exchange failed: %s", msg)
	}
	return body, resp.StatusCode, nil
}

func parseOAuthTokenData(body []byte) oauthTokenData {
	var tokenData oauthTokenData
	var tokenResp map[string]interface{}
	if err := json.Unmarshal(body, &tokenResp); err == nil {
		if accessToken, _ := tokenResp["access_token"].(string); accessToken != "" {
			tokenData.AccessToken = accessToken
			tokenData.RefreshToken, _ = tokenResp["refresh_token"].(string)
			tokenData.ExpiresIn = intFromOAuthValue(tokenResp["expires_in"])
			return tokenData
		}
		if data, ok := tokenResp["data"].(map[string]interface{}); ok {
			if accessToken, _ := data["access_token"].(string); accessToken != "" {
				tokenData.AccessToken = accessToken
				tokenData.RefreshToken, _ = data["refresh_token"].(string)
				tokenData.ExpiresIn = intFromOAuthValue(data["expires_in"])
				return tokenData
			}
		}
	}

	values, err := url.ParseQuery(string(body))
	if err == nil {
		tokenData.AccessToken = strings.TrimSpace(values.Get("access_token"))
		tokenData.RefreshToken = strings.TrimSpace(values.Get("refresh_token"))
		if expiresIn, convErr := strconv.Atoi(strings.TrimSpace(values.Get("expires_in"))); convErr == nil {
			tokenData.ExpiresIn = expiresIn
		}
	}
	return tokenData
}

func extractOAuthAccessToken(body []byte) string {
	return parseOAuthTokenData(body).AccessToken
}

func intFromOAuthValue(value interface{}) int {
	switch v := value.(type) {
	case float64:
		return int(v)
	case int:
		return v
	case int64:
		return int(v)
	case json.Number:
		if i, err := v.Int64(); err == nil {
			return int(i)
		}
	case string:
		if i, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return i
		}
	}
	return 0
}

func (s *Service) loadOAuthProviderForCodeFlow(ctx context.Context, providerName string, includeSecret bool) (models.OAuthProvider, error) {
	var provider models.OAuthProvider
	var err error
	if includeSecret {
		err = s.db.QueryRow(ctx, `
			SELECT client_id, client_secret, token_url, userinfo_url, scopes, is_enabled FROM oauth_providers
			WHERE name = $1
		`, providerName).Scan(&provider.ClientID, &provider.ClientSecret, &provider.TokenURL, &provider.UserinfoURL, &provider.Scopes, &provider.IsEnabled)
		if err == nil {
			if !provider.IsEnabled {
				return provider, fmt.Errorf("provider disabled")
			}
			provider.ClientSecret, err = cryptu.DecryptString(provider.ClientSecret)
			if err != nil {
				return provider, fmt.Errorf("provider secret decrypt failed")
			}
			return provider, nil
		}
	} else {
		err = s.db.QueryRow(ctx, `
			SELECT client_id, auth_url, scopes, is_enabled FROM oauth_providers WHERE name = $1
	`, providerName).Scan(&provider.ClientID, &provider.AuthURL, &provider.Scopes, &provider.IsEnabled)
		if err == nil {
			if !provider.IsEnabled {
				return provider, fmt.Errorf("provider disabled")
			}
			return provider, nil
		}
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return provider, fmt.Errorf("failed to load oauth provider: %w", err)
	}

	if !strings.EqualFold(providerName, "nodeloc") {
		return provider, fmt.Errorf("provider not found")
	}

	provider = models.OAuthProvider{
		Name:        "nodeloc",
		DisplayName: "NodeLoc",
		ClientID:    firstEnv("NODELOC_CLIENT_ID", "NodeLoc_CLIENT_ID"),
		ClientSecret: firstEnv(
			"NODELOC_CLIENT_SECRET",
			"NodeLoc_CLIENT_SECRET",
		),
		AuthURL:     getEnv("NODELOC_AUTH_URL", "https://www.nodeloc.com/oauth-provider/authorize"),
		TokenURL:    getEnv("NODELOC_TOKEN_URL", "https://www.nodeloc.com/oauth-provider/token"),
		UserinfoURL: getEnv("NODELOC_USERINFO_URL", "https://www.nodeloc.com/oauth-provider/userinfo"),
		Scopes:      getEnv("NODELOC_SCOPES", "openid profile email"),
		IsEnabled:   true,
	}
	if provider.ClientID == "" || (includeSecret && provider.ClientSecret == "") {
		return provider, fmt.Errorf("provider not found")
	}
	return provider, nil
}

func (s *Service) loadConfiguredOAuthProviderForSync(ctx context.Context, providerName string) (models.OAuthProvider, error) {
	var provider models.OAuthProvider
	err := s.db.QueryRow(ctx, `
		SELECT name, client_id, client_secret, token_url, userinfo_url, scopes, is_enabled
		FROM oauth_providers
		WHERE name = $1
	`, providerName).Scan(
		&provider.Name,
		&provider.ClientID,
		&provider.ClientSecret,
		&provider.TokenURL,
		&provider.UserinfoURL,
		&provider.Scopes,
		&provider.IsEnabled,
	)
	if err != nil {
		return provider, err
	}
	if !provider.IsEnabled {
		return provider, fmt.Errorf("provider disabled")
	}
	provider.ClientSecret, err = cryptu.DecryptString(provider.ClientSecret)
	if err != nil {
		return provider, fmt.Errorf("provider secret decrypt failed")
	}
	return provider, nil
}

func getEnv(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func firstEnv(keys ...string) string {
	for _, key := range keys {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	return ""
}

func (s *Service) SyncOAuthBindings(ctx context.Context) error {
	provider, err := s.loadConfiguredOAuthProviderForSync(ctx, "nodeloc")
	if err != nil {
		return nil
	}
	policy := s.loadExternalLevelPolicy(ctx)

	rows, err := s.db.Query(ctx, `
		SELECT id, user_id, provider, external_id,
			COALESCE(external_account_name, ''),
			COALESCE(external_display_name, ''),
			COALESCE(external_level_code, ''),
			previous_level,
			COALESCE(access_token, ''),
			COALESCE(refresh_token, ''),
			token_expires_at,
			last_synced_at,
			COALESCE(sync_error, ''),
			sync_disabled_until,
			COALESCE(sync_disabled_reason, ''),
			created_at,
			updated_at
		FROM oauth_account_bindings
		WHERE provider = 'nodeloc'
			AND (sync_disabled_until IS NULL OR sync_disabled_until <= NOW())
	`)
	if err != nil {
		return fmt.Errorf("failed to load oauth bindings: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var binding models.OAuthAccountBinding
		if err := rows.Scan(
			&binding.ID, &binding.UserID, &binding.Provider, &binding.ExternalID,
			&binding.ExternalAccountName, &binding.ExternalDisplayName, &binding.ExternalLevelCode,
			&binding.PreviousLevel, &binding.AccessToken, &binding.RefreshToken,
			&binding.TokenExpiresAt, &binding.LastSyncedAt, &binding.SyncError,
			&binding.SyncDisabledUntil, &binding.SyncDisabledReason,
			&binding.CreatedAt, &binding.UpdatedAt,
		); err != nil {
			return err
		}
		binding.AccessToken = s.decryptOAuthToken(binding.AccessToken)
		binding.RefreshToken = s.decryptOAuthToken(binding.RefreshToken)
		if err := s.syncOAuthBinding(ctx, provider, policy, &binding); err != nil {
			log.Warn().Err(err).Str("provider", binding.Provider).Str("user_id", binding.UserID.String()).Msg("OAuth binding sync failed")
		}
	}
	return rows.Err()
}

func (s *Service) syncOAuthBinding(ctx context.Context, provider models.OAuthProvider, policy externalLevelPolicy, binding *models.OAuthAccountBinding) error {
	accessToken := strings.TrimSpace(binding.AccessToken)
	refreshToken := strings.TrimSpace(binding.RefreshToken)
	tokenExpiresAt := binding.TokenExpiresAt

	shouldRefresh := accessToken == "" || (tokenExpiresAt != nil && time.Until(*tokenExpiresAt) <= 5*time.Minute)
	if shouldRefresh && refreshToken != "" {
		tokenData, err := s.refreshOAuthAccessToken(ctx, provider.TokenURL, provider.ClientID, provider.ClientSecret, refreshToken)
		if err != nil {
			_, _ = s.db.Exec(ctx, `
				UPDATE oauth_account_bindings
				SET sync_error = $1, updated_at = NOW()
				WHERE id = $2 AND updated_at = $3
			`, err.Error(), binding.ID, binding.UpdatedAt)
			return err
		}
		accessToken = tokenData.AccessToken
		if strings.TrimSpace(tokenData.RefreshToken) != "" {
			refreshToken = tokenData.RefreshToken
		}
		if tokenData.ExpiresIn > 0 {
			expiresAt := time.Now().Add(time.Duration(tokenData.ExpiresIn) * time.Second)
			tokenExpiresAt = &expiresAt
		}
	}
	if accessToken == "" {
		_, _ = s.db.Exec(ctx, `
			UPDATE oauth_account_bindings
			SET sync_error = $1, updated_at = NOW()
			WHERE id = $2 AND updated_at = $3
		`, "authorization missing, please relogin or rebind", binding.ID, binding.UpdatedAt)
		return fmt.Errorf("authorization missing")
	}

	identity, err := s.fetchOAuthIdentity(ctx, provider.Name, provider.UserinfoURL, accessToken)
	if err != nil {
		if refreshToken != "" {
			tokenData, refreshErr := s.refreshOAuthAccessToken(ctx, provider.TokenURL, provider.ClientID, provider.ClientSecret, refreshToken)
			if refreshErr == nil {
				accessToken = tokenData.AccessToken
				if strings.TrimSpace(tokenData.RefreshToken) != "" {
					refreshToken = tokenData.RefreshToken
				}
				if tokenData.ExpiresIn > 0 {
					expiresAt := time.Now().Add(time.Duration(tokenData.ExpiresIn) * time.Second)
					tokenExpiresAt = &expiresAt
				}
				identity, err = s.fetchOAuthIdentity(ctx, provider.Name, provider.UserinfoURL, accessToken)
			}
		}
	}
	if err != nil {
		if isOAuthAuthorizationError(err) {
			message := "authorization expired, please relogin with NodeLoc"
			until := time.Now().Add(24 * time.Hour)
			_, _ = s.db.Exec(ctx, `
				UPDATE oauth_account_bindings
				SET sync_error = $1,
					sync_disabled_until = $2,
					sync_disabled_reason = $3,
					updated_at = NOW()
					WHERE id = $4 AND updated_at = $5
				`, message, until, message, binding.ID, binding.UpdatedAt)
			log.Info().
				Str("provider", binding.Provider).
				Str("user_id", binding.UserID.String()).
				Time("retry_after", until).
				Msg("OAuth binding sync paused until user reauthorizes")
			return nil
		}
		message := err.Error()
		if refreshToken == "" {
			message = "authorization expired, please relogin or rebind"
		}
		_, _ = s.db.Exec(ctx, `
			UPDATE oauth_account_bindings
			SET sync_error = $1, updated_at = NOW()
			WHERE id = $2 AND updated_at = $3
		`, message, binding.ID, binding.UpdatedAt)
		return err
	}
	boundExternalID := strings.TrimSpace(binding.ExternalID)
	if boundExternalID != "" && identity.ExternalID != boundExternalID {
		err := fmt.Errorf("userinfo external id mismatch")
		_, _ = s.db.Exec(ctx, `
			UPDATE oauth_account_bindings
			SET sync_error = $1, updated_at = NOW()
			WHERE id = $2 AND updated_at = $3
		`, err.Error(), binding.ID, binding.UpdatedAt)
		return err
	}
	if providerHasExternalLevels(provider.Name) && normalizeExternalLevelCode(identity.ExternalLevel) == "" {
		// The identity is still valid, but NodeLoc did not return a usable trust
		// level. Refresh authorization/profile data while retaining the last
		// known external level and the user's current quota level.
		encryptedAccessToken := s.encryptOAuthToken(accessToken)
		encryptedRefreshToken := s.encryptOAuthToken(refreshToken)
		tx, txErr := s.db.Begin(ctx)
		if txErr != nil {
			return fmt.Errorf("failed to start oauth binding sync transaction: %w", txErr)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, txErr := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, oauthIdentityLockKey(provider.Name, binding.ExternalID)); txErr != nil {
			return fmt.Errorf("failed to lock oauth identity for synchronization: %w", txErr)
		}
		result, txErr := tx.Exec(ctx, `
			UPDATE oauth_account_bindings
			SET external_id = $1,
				external_account_name = $2,
				external_display_name = $3,
				access_token = $4,
				refresh_token = $5,
				token_expires_at = $6,
				last_synced_at = NOW(),
				sync_error = 'external trust level unavailable',
				updated_at = NOW()
			WHERE id = $7 AND updated_at = $8
		`, identity.ExternalID, identity.AccountName, identity.DisplayName, encryptedAccessToken, encryptedRefreshToken, tokenExpiresAt, binding.ID, binding.UpdatedAt)
		if txErr != nil {
			return fmt.Errorf("failed to update oauth binding without trust level: %w", txErr)
		}
		if result.RowsAffected() != 1 {
			return fmt.Errorf("oauth binding changed during synchronization")
		}
		if txErr := tx.Commit(ctx); txErr != nil {
			return fmt.Errorf("failed to commit oauth binding synchronization: %w", txErr)
		}
		if identity.AvatarURL != "" {
			s.syncOAuthAvatar(ctx, binding.UserID, identity.AvatarURL)
		}
		return nil
	}

	targetLevel := policy.localLevelForExternal(identity.ExternalLevel)
	encryptedAccessToken := s.encryptOAuthToken(accessToken)
	encryptedRefreshToken := s.encryptOAuthToken(refreshToken)
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to start oauth binding sync transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, oauthIdentityLockKey(provider.Name, binding.ExternalID)); err != nil {
		return fmt.Errorf("failed to lock oauth identity for synchronization: %w", err)
	}
	result, err := tx.Exec(ctx, `
		UPDATE oauth_account_bindings
		SET external_id = $1,
			external_account_name = $2,
			external_display_name = $3,
			external_level_code = $4,
			access_token = $5,
			refresh_token = $6,
			token_expires_at = $7,
			last_synced_at = NOW(),
			sync_error = '',
			updated_at = NOW()
		WHERE id = $8 AND updated_at = $9
	`, identity.ExternalID, identity.AccountName, identity.DisplayName, identity.ExternalLevel, encryptedAccessToken, encryptedRefreshToken, tokenExpiresAt, binding.ID, binding.UpdatedAt)
	if err != nil {
		return fmt.Errorf("failed to update oauth binding sync data: %w", err)
	}
	if result.RowsAffected() != 1 {
		return fmt.Errorf("oauth binding changed during synchronization")
	}

	if policy.syncsLevel(provider.Name) {
		result, err = tx.Exec(ctx, `
			UPDATE users SET level = $1, updated_at = NOW() WHERE id = $2
		`, targetLevel, binding.UserID)
		if err != nil {
			return fmt.Errorf("failed to sync user level from oauth binding: %w", err)
		}
		if result.RowsAffected() != 1 {
			return fmt.Errorf("oauth binding owner disappeared during synchronization")
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit oauth binding synchronization: %w", err)
	}
	if identity.AvatarURL != "" {
		s.syncOAuthAvatar(ctx, binding.UserID, identity.AvatarURL)
	}
	return nil
}

func (s *Service) refreshOAuthAccessToken(ctx context.Context, tokenURL, clientID, clientSecret, refreshToken string) (oauthTokenData, error) {
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
	}
	body, err := s.exchangeOAuthToken(ctx, tokenURL, clientID, clientSecret, form)
	if err != nil {
		return oauthTokenData{}, err
	}
	tokenData := parseOAuthTokenData(body)
	if tokenData.AccessToken == "" {
		msg := strings.TrimSpace(string(body))
		if msg == "" {
			msg = "empty token response"
		}
		return oauthTokenData{}, fmt.Errorf("refresh token exchange returned no access token: %s", msg)
	}
	return tokenData, nil
}

// GetUserByID loads a user by UUID
func (s *Service) GetUserByID(ctx context.Context, id string) (*models.User, error) {
	var user models.User
	err := s.db.QueryRow(ctx, `
		SELECT id, username, COALESCE(email, ''), COALESCE(external_id, ''), timezone, level, is_admin, is_active, totp_enabled, provider, created_at, updated_at,
		       NULLIF(BTRIM(image_host_api_key), '') IS NOT NULL,
		       COALESCE(avatar_url, ''), email_verified,
		       token_valid_after,
		       (provider = 'local' AND password_hash IS NOT NULL)
		FROM users WHERE id = $1
	`, id).Scan(
		&user.ID, &user.Username, &user.Email, &user.ExternalID, &user.Timezone,
		&user.Level, &user.IsAdmin, &user.IsActive, &user.TOTPEnabled, &user.Provider,
		&user.CreatedAt, &user.UpdatedAt, &user.ImageHostAPIKeyConfigured, &user.AvatarURL,
		&user.EmailVerified, &user.TokenValidAfter, &user.CanUsePasswordRecovery,
	)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// HashPassword returns a bcrypt hash
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

type externalLevelPolicy struct {
	DefaultLocalLevel int            `json:"default_local_level"`
	MinExternalLevel  string         `json:"min_external_level"`
	SyncOnLogin       bool           `json:"sync_on_login"`
	Mappings          map[string]int `json:"mappings"`
}

func (p externalLevelPolicy) allowExternalLevel(level string) bool {
	if strings.TrimSpace(p.MinExternalLevel) == "" {
		return true
	}
	if level == "" {
		return false
	}
	return externalLevelWeight(level) >= externalLevelWeight(p.MinExternalLevel)
}

// syncsLevel reports whether a login through this provider should keep the local
// level in step with the provider. Only a provider that publishes a trust level
// can drive it; for an identity provider such as Google or GitHub the level is
// set once at signup (to DefaultLocalLevel, normally the system L0 tier) and from then on
// belongs to the admin, so re-applying the default on every login would silently
// undo any promotion.
func (p externalLevelPolicy) syncsLevel(providerName string) bool {
	return p.SyncOnLogin && providerHasExternalLevels(providerName)
}

func (p externalLevelPolicy) localLevelForExternal(level string) int {
	if normalized := normalizeExternalLevelCode(level); normalized != "" {
		if mapped, ok := p.Mappings[normalized]; ok {
			return mapped
		}
	}
	return p.DefaultLocalLevel
}

// defaultExternalLevelMappings keeps every pre-2026-12-01 member on the same
// local quota tier: old TL3 钻石 is now TL4, old TL4 王者 is now TL5, and the
// new TL3 铂金 starts at the 黄金 tier.
func defaultExternalLevelMappings() map[string]int {
	return map[string]int{
		"tl0": 0,
		"tl1": 1,
		"tl2": 2,
		"tl3": 2,
		"tl4": 3,
		"tl5": 4,
		"tl6": 4,
		"tl7": 4,
		"tl8": 4,
	}
}

func (s *Service) loadExternalLevelPolicy(ctx context.Context) externalLevelPolicy {
	policy := externalLevelPolicy{
		DefaultLocalLevel: 0,
		MinExternalLevel:  "",
		SyncOnLogin:       true,
		Mappings: defaultExternalLevelMappings(),
	}

	var raw []byte
	if err := s.db.QueryRow(ctx, `SELECT value FROM settings WHERE key='external_level_policy'`).Scan(&raw); err != nil || len(raw) == 0 {
		return policy
	}

	var parsed externalLevelPolicy
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return policy
	}
	if parsed.Mappings != nil {
		for k, v := range parsed.Mappings {
			if normalized := normalizeExternalLevelCode(k); normalized != "" && v >= 0 && v <= 4 {
				policy.Mappings[normalized] = v
			}
		}
	}
	if parsed.DefaultLocalLevel >= 0 && parsed.DefaultLocalLevel <= 4 {
		policy.DefaultLocalLevel = parsed.DefaultLocalLevel
	}
	policy.MinExternalLevel = normalizeExternalLevelCode(parsed.MinExternalLevel)
	policy.SyncOnLogin = parsed.SyncOnLogin
	return policy
}

// externalLevelFromUserinfo reads the community trust level out of a userinfo
// payload, but only for providers that actually publish one.
func externalLevelFromUserinfo(providerName string, info map[string]interface{}) string {
	if !providerHasExternalLevels(providerName) {
		return ""
	}
	return detectExternalLevel(info)
}

func detectExternalLevel(info map[string]interface{}) string {
	keyCandidates := []string{
		"trust_level", "trustLevel", "level", "level_name", "levelName",
		"member_level", "memberLevel", "membership_level", "membershipLevel",
		"trust_level_name", "trustLevelName", "user_level", "userLevel",
		"rank", "rank_name", "rankName",
		"tier_name", "tierName",
	}
	for _, key := range keyCandidates {
		value, exists := info[key]
		if !exists {
			continue
		}
		if code := detectExternalLevelInValue(value); code != "" {
			return code
		}
	}
	// NodeLoc responses have used a few wrapper shapes over time. Descend only
	// through known identity containers; scanning the whole payload can mistake
	// an unrelated numeric id, counter, avatar URL, title or badge for TL0-TL4.
	for _, key := range oauthUserinfoContainerKeys {
		switch nested := info[key].(type) {
		case map[string]interface{}:
			if code := detectExternalLevel(nested); code != "" {
				return code
			}
		case []interface{}:
			for _, item := range nested {
				if nestedMap, ok := item.(map[string]interface{}); ok {
					if code := detectExternalLevel(nestedMap); code != "" {
						return code
					}
				}
			}
		}
	}
	return ""
}

func firstNonEmptyOAuthValue(info map[string]interface{}, keys ...string) string {
	return firstNonEmptyOAuthValueInValue(info, keys...)
}

// oauthAvatarKeys covers the field names identity/community providers use for
// a profile picture. avatar_template is Discourse's format (NodeLoc runs on
// Discourse): a relative path with a "{size}" placeholder.
var oauthAvatarKeys = []string{
	"avatar_url", "avatarUrl", "avatar_template", "avatarTemplate",
	"avatar", "picture", "image_url", "imageUrl", "image", "photo_url", "photoUrl", "photo",
}

// extractOAuthAvatarURL resolves a provider's avatar field into an absolute
// URL. Discourse-style templates are relative and size-parameterized, so they
// must be resolved against the userinfo endpoint's own host.
func extractOAuthAvatarURL(userinfoURL string, info map[string]interface{}) string {
	raw := firstNonEmptyOAuthValue(info, oauthAvatarKeys...)
	if raw == "" {
		return ""
	}
	raw = strings.ReplaceAll(raw, "{size}", "120")
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return raw
	}
	base, err := url.Parse(userinfoURL)
	if err != nil || base.Host == "" {
		return ""
	}
	relative, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return base.ResolveReference(relative).String()
}

var oauthUserinfoContainerKeys = []string{
	"data", "result", "response", "payload",
	"user", "user_info", "userinfo", "profile", "account", "member",
}

func firstNonEmptyOAuthValueInValue(input interface{}, keys ...string) string {
	info, ok := input.(map[string]interface{})
	if !ok {
		if items, ok := input.([]interface{}); ok {
			for _, item := range items {
				if value := firstNonEmptyOAuthValueInValue(item, keys...); value != "" {
					return value
				}
			}
		}
		return ""
	}
	for _, key := range keys {
		if value := normalizeOAuthString(info[key]); value != "" {
			return value
		}
	}
	for _, key := range oauthUserinfoContainerKeys {
		if value := firstNonEmptyOAuthValueInValue(info[key], keys...); value != "" {
			return value
		}
	}
	return ""
}

func normalizeOAuthString(value interface{}) string {
	switch v := value.(type) {
	case string:
		return strings.TrimSpace(v)
	case fmt.Stringer:
		return strings.TrimSpace(v.String())
	case float64:
		if v == 0 {
			return ""
		}
		return strings.TrimSpace(strconv.FormatInt(int64(v), 10))
	case int:
		if v == 0 {
			return ""
		}
		return strings.TrimSpace(strconv.Itoa(v))
	case int64:
		if v == 0 {
			return ""
		}
		return strings.TrimSpace(strconv.FormatInt(v, 10))
	case json.Number:
		return strings.TrimSpace(v.String())
	default:
		return ""
	}
}

func buildOAuthProfileName(accountName, displayName string) string {
	accountName = strings.TrimSpace(accountName)
	displayName = strings.TrimSpace(displayName)
	switch {
	case accountName == "" && displayName == "":
		return ""
	case accountName == "":
		return displayName
	case displayName == "":
		return accountName
	case strings.EqualFold(accountName, displayName):
		return accountName
	default:
		return accountName + " - " + displayName
	}
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

var mailboxLocalPartSanitizer = regexp.MustCompile(`[^a-z0-9._-]+`)

func normalizeMailboxLocalPart(input string) string {
	value := strings.ToLower(strings.TrimSpace(input))
	value = mailboxLocalPartSanitizer.ReplaceAllString(value, "")
	value = strings.Trim(value, "._-")
	value = strings.ReplaceAll(value, "..", ".")
	if value == "" {
		value = "user"
	}
	if len(value) > 24 {
		value = strings.Trim(value[:24], "._-")
	}
	if value == "" {
		value = "user"
	}
	return value
}

func (s *Service) ensureDefaultMailboxForOAuthUser(ctx context.Context, user *models.User, preferredName string) error {
	if user == nil || user.ID == uuid.Nil {
		return nil
	}

	var mailboxCount int
	if err := s.db.QueryRow(ctx, `SELECT COUNT(*) FROM mailboxes WHERE user_id = $1`, user.ID).Scan(&mailboxCount); err != nil {
		return fmt.Errorf("failed to check oauth user mailboxes: %w", err)
	}
	if mailboxCount > 0 {
		return nil
	}

	var domainID uuid.UUID
	var domainName string
	var defaultDomain string
	_ = s.db.QueryRow(ctx, `SELECT trim(both '"' from value::text) FROM settings WHERE key='default_domain'`).Scan(&defaultDomain)

	if strings.TrimSpace(defaultDomain) != "" {
		_ = s.db.QueryRow(ctx, `
			SELECT id, domain
			FROM domains
			WHERE is_active = true AND domain = $1
			LIMIT 1
		`, strings.TrimSpace(defaultDomain)).Scan(&domainID, &domainName)
	}

	if domainName == "" {
		_ = s.db.QueryRow(ctx, `
			SELECT id, domain
			FROM domains
			WHERE is_active = true
			ORDER BY created_at
			LIMIT 1
		`).Scan(&domainID, &domainName)
	}

	if domainName == "" || domainID == uuid.Nil {
		return errors.New("no active domain configured for new user mailbox")
	}

	baseLocalPart := normalizeMailboxLocalPart(preferredName)
	var localPart string
	var address string
	available := false

	for i := 0; i < 20; i++ {
		if i == 0 {
			localPart = baseLocalPart
		} else {
			localPart = fmt.Sprintf("%s%d", baseLocalPart, 999+i)
		}
		if mailboxpolicy.IsReservedLocalPart(localPart) {
			continue
		}
		address = fmt.Sprintf("%s@%s", localPart, domainName)

		var exists bool
		err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM mailboxes WHERE address = $1)`, address).Scan(&exists)
		if err != nil {
			return fmt.Errorf("failed to check mailbox address availability: %w", err)
		}
		if !exists {
			available = true
			break
		}
	}
	if !available {
		return fmt.Errorf("no available mailbox address for oauth user")
	}

	var mailboxID uuid.UUID
	err := s.db.QueryRow(ctx, `
		INSERT INTO mailboxes (user_id, domain_id, local_part, address, display_name)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, user.ID, domainID, localPart, address, user.Username).Scan(&mailboxID)
	if err != nil {
		return fmt.Errorf("failed to create default mailbox: %w", err)
	}

	for _, folder := range []string{"INBOX", "Sent", "Drafts", "Junk", "Trash", "Archive"} {
		_, _ = s.db.Exec(ctx, `INSERT INTO folders (mailbox_id, name) VALUES ($1, $2) ON CONFLICT DO NOTHING`, mailboxID, folder)
	}

	_, _ = s.db.Exec(ctx, `
		INSERT INTO audit_logs (user_id, action, target_type, target_id, metadata)
		VALUES ($1, 'create_mailbox', 'mailbox', $2, $3)
	`, user.ID, mailboxID, fmt.Sprintf(`{"address":"%s","source":"oauth_first_login"}`, address))

	return nil
}

func detectExternalLevelInValue(v interface{}) string {
	switch val := v.(type) {
	case string:
		return normalizeExternalLevelCode(val)
	case fmt.Stringer:
		return normalizeExternalLevelCode(val.String())
	case []interface{}:
		for _, item := range val {
			if code := detectExternalLevelInValue(item); code != "" {
				return code
			}
		}
	case map[string]interface{}:
		// Never range over a map here: Go deliberately randomizes map order,
		// which made conflicting object-shaped provider values produce different
		// levels across requests. Provider level objects use these known fields;
		// the explicit order is also the precedence contract.
		for _, key := range []string{
			"code", "level_code", "levelCode", "slug", "name", "title",
			"level", "value", "id", "trust_level", "trustLevel",
		} {
			if code := detectExternalLevelInValue(val[key]); code != "" {
				return code
			}
		}
	case float64:
		return normalizeExternalLevelCode(strconv.Itoa(int(val)))
	case int:
		return normalizeExternalLevelCode(strconv.Itoa(val))
	}
	return ""
}

// maxExternalLevel is the highest NodeLoc trust level. Since the 2026-12-01
// NodeLoc revision there are nine tiers: TL0 青铜, TL1 白银, TL2 黄金,
// TL3 铂金 (new), TL4 钻石, TL5 王者, TL6 无双, TL7 荣耀, TL8 传奇.
const maxExternalLevel = 8

var externalLevelCodePattern = regexp.MustCompile(`tl\s*([0-9]+)`)

// externalLevelNames maps tier names (simplified/traditional Chinese and
// English) to their codes. Names are distinct substrings, so order does not
// matter; an explicit "TLn" code in the same value always wins.
var externalLevelNames = []struct {
	code  string
	names []string
}{
	{"tl8", []string{"传奇", "傳奇", "legend"}},
	{"tl7", []string{"荣耀", "榮耀", "glory"}},
	{"tl6", []string{"无双", "無雙", "peerless"}},
	{"tl5", []string{"王者", "king", "champion"}},
	{"tl4", []string{"钻石", "鑽石", "diamond"}},
	{"tl3", []string{"铂金", "鉑金", "platinum"}},
	{"tl2", []string{"黄金", "黃金", "gold"}},
	{"tl1", []string{"白银", "白銀", "silver"}},
	{"tl0", []string{"青铜", "青銅", "bronze"}},
}

func externalLevelCodeFromNumber(n int) string {
	if n < 0 || n > maxExternalLevel {
		return ""
	}
	return "tl" + strconv.Itoa(n)
}

func normalizeExternalLevelCode(raw string) string {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "" {
		return ""
	}
	if m := externalLevelCodePattern.FindStringSubmatch(value); m != nil {
		n, err := strconv.Atoi(m[1])
		if err != nil {
			return ""
		}
		return externalLevelCodeFromNumber(n)
	}
	for _, entry := range externalLevelNames {
		for _, name := range entry.names {
			if strings.Contains(value, name) {
				return entry.code
			}
		}
	}
	if n, err := strconv.Atoi(value); err == nil {
		return externalLevelCodeFromNumber(n)
	}
	return ""
}

func externalLevelWeight(level string) int {
	code := normalizeExternalLevelCode(level)
	if code == "" {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimPrefix(code, "tl"))
	return n + 1
}
