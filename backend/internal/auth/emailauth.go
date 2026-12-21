package auth

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog/log"
	"golang.org/x/crypto/bcrypt"

	"github.com/nodemail/backend/internal/models"
)

// Purposes of a one-time email code.
const (
	PurposeRegister  = "register"
	PurposeReset     = "reset"
	PurposeBindEmail = "bind_email"
)

// maxCodeAttempts guesses allowed per issued code before it is burned.
const maxCodeAttempts = 5

var (
	// ErrInvalidCode covers both a wrong and an already-burned code: the caller
	// must not be able to tell the difference.
	ErrInvalidCode = errors.New("验证码不正确或已失效")
	// ErrCodeExpired is returned when the newest code is past its TTL.
	ErrCodeExpired = errors.New("验证码已过期，请重新获取")
	// ErrTooManyCodes is returned once the daily issuing cap is hit.
	ErrTooManyCodes = errors.New("今日验证码发送次数已达上限，请明天再试")
	// ErrEmailTaken is returned when a verified account already owns the address.
	ErrEmailTaken = errors.New("该邮箱已被注册")
	// ErrUsernameTaken is returned when the username is no longer available.
	ErrUsernameTaken = errors.New("用户名已被占用")
	// ErrRegistrationRate prevents sustained account creation from one address.
	ErrRegistrationRate = errors.New("注册请求过于频繁，请稍后再试")
	// ErrNoPendingRegistration is returned when a resend finds nothing to resend.
	ErrNoPendingRegistration = errors.New("没有待验证的注册申请，请重新注册")
)

// CodeCooldownError asks the caller to wait before requesting another code.
type CodeCooldownError struct{ Seconds int }

func (e CodeCooldownError) Error() string {
	return fmt.Sprintf("请等待 %d 秒后再获取验证码", e.Seconds)
}

// IsCodeCooldown reports whether err is a cooldown rejection.
func IsCodeCooldown(err error) bool {
	var cooldown CodeCooldownError
	return errors.As(err, &cooldown)
}

// EmailCodeSettings holds the admin-tunable limits of the code flow.
type EmailCodeSettings struct {
	TTL        time.Duration
	Resend     time.Duration
	DailyLimit int
}

type pendingRegistration struct {
	Username     string `json:"username"`
	PasswordHash string `json:"password_hash"`
}

// EmailVerificationEnabled reports whether new local accounts must confirm
// their address. Administrators can turn this off for private deployments.
func (s *Service) EmailVerificationEnabled(ctx context.Context) bool {
	var raw string
	if err := s.db.QueryRow(ctx, `SELECT value::text FROM settings WHERE key='email_verification_enabled'`).Scan(&raw); err != nil {
		return true
	}
	switch strings.Trim(strings.TrimSpace(raw), `"`) {
	case "false", "0", "off":
		return false
	}
	return true
}

// CheckRegistrationRate applies longer Redis-backed limits in addition to the
// short per-route limiter. It fails closed when Redis is unavailable because
// public account creation must not silently lose its abuse protection.
func (s *Service) CheckRegistrationRate(ctx context.Context, ip string) error {
	if s.redis == nil {
		return errors.New("注册保护服务暂时不可用")
	}
	ip = strings.TrimSpace(ip)
	if ip == "" {
		ip = "unknown"
	}
	limits := []struct {
		key   string
		limit int
		ttl   time.Duration
	}{
		{"register:ip:hour:" + ip, s.intSetting(ctx, "registration_ip_hourly_limit", 5), time.Hour},
		{"register:ip:day:" + ip, s.intSetting(ctx, "registration_ip_daily_limit", 20), 24 * time.Hour},
	}
	for _, item := range limits {
		count, err := s.redis.Incr(ctx, item.key).Result()
		if err != nil {
			return errors.New("注册保护服务暂时不可用")
		}
		if count == 1 {
			_ = s.redis.Expire(ctx, item.key, item.ttl).Err()
		}
		if count > int64(item.limit) {
			return ErrRegistrationRate
		}
	}
	return nil
}

func (s *Service) emailCodeSettings(ctx context.Context) EmailCodeSettings {
	return EmailCodeSettings{
		TTL:        time.Duration(s.intSetting(ctx, "email_code_ttl_minutes", 15)) * time.Minute,
		Resend:     time.Duration(s.intSetting(ctx, "email_code_resend_seconds", 60)) * time.Second,
		DailyLimit: s.intSetting(ctx, "email_code_daily_limit", 10),
	}
}

func (s *Service) intSetting(ctx context.Context, key string, def int) int {
	var raw string
	if err := s.db.QueryRow(ctx, `SELECT value::text FROM settings WHERE key=$1`, key).Scan(&raw); err != nil {
		return def
	}
	n, err := strconv.Atoi(strings.Trim(strings.TrimSpace(raw), `"`))
	if err != nil || n <= 0 {
		return def
	}
	return n
}

// NormalizeEmail lowercases and validates an address.
func NormalizeEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return "", errors.New("请输入邮箱地址")
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || !strings.Contains(email, ".") {
		return "", errors.New("邮箱地址格式不正确")
	}
	return email, nil
}

// StartRegistration validates a signup and issues an activation code. The user
// row is deliberately not created yet; CompleteRegistration creates it once the
// address is proven.
func (s *Service) StartRegistration(ctx context.Context, username, email, password, ip string) (string, time.Duration, error) {
	username = strings.TrimSpace(username)
	if len(password) < 8 {
		return "", 0, errors.New("密码至少需要 8 位")
	}
	if len([]byte(password)) > 72 {
		return "", 0, errors.New("密码不能超过 72 字节")
	}
	if err := s.checkUsernameAvailable(ctx, username); err != nil {
		return "", 0, err
	}
	if err := s.checkEmailAvailable(ctx, email); err != nil {
		return "", 0, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", 0, err
	}
	payload, err := json.Marshal(pendingRegistration{Username: username, PasswordHash: string(hash)})
	if err != nil {
		return "", 0, err
	}
	return s.issueEmailCode(ctx, PurposeRegister, email, uuid.Nil, payload, ip)
}

// ResendRegistrationCode issues a fresh code for a signup that is already
// pending, so the user does not have to retype the form after a reload.
func (s *Service) ResendRegistrationCode(ctx context.Context, email, ip string) (string, time.Duration, error) {
	email, err := NormalizeEmail(email)
	if err != nil {
		return "", 0, err
	}
	var payload []byte
	err = s.db.QueryRow(ctx, `
		SELECT payload FROM auth_email_codes
		WHERE purpose = $1 AND email = $2 AND payload IS NOT NULL
		ORDER BY created_at DESC LIMIT 1
	`, PurposeRegister, email).Scan(&payload)
	if err != nil || len(payload) == 0 {
		return "", 0, ErrNoPendingRegistration
	}
	var pending pendingRegistration
	if err := json.Unmarshal(payload, &pending); err != nil {
		return "", 0, ErrNoPendingRegistration
	}
	if err := s.checkUsernameAvailable(ctx, pending.Username); err != nil {
		return "", 0, err
	}
	if err := s.checkEmailAvailable(ctx, email); err != nil {
		return "", 0, err
	}
	return s.issueEmailCode(ctx, PurposeRegister, email, uuid.Nil, payload, ip)
}

// CompleteRegistration confirms the code and creates the account.
func (s *Service) CompleteRegistration(ctx context.Context, email, code string) (*models.User, error) {
	email, err := NormalizeEmail(email)
	if err != nil {
		return nil, err
	}
	payload, _, err := s.consumeEmailCode(ctx, PurposeRegister, email, code)
	if err != nil {
		return nil, err
	}
	var pending pendingRegistration
	if err := json.Unmarshal(payload, &pending); err != nil || pending.Username == "" || pending.PasswordHash == "" {
		return nil, ErrNoPendingRegistration
	}
	if err := s.checkUsernameAvailable(ctx, pending.Username); err != nil {
		return nil, err
	}
	if err := s.checkEmailAvailable(ctx, email); err != nil {
		return nil, err
	}
	return s.createLocalUser(ctx, pending.Username, email, pending.PasswordHash, true)
}

// StartPasswordReset issues a reset code when the username and recovery email
// both belong to the same local account. Requiring the pair (rather than the
// email alone) matters now that a mailbox address is never the recovery
// channel: it keeps a stray guess at someone else's recovery email from being
// enough on its own. The boolean tells the caller whether a mail should
// actually be sent; callers must return the same response either way so the
// endpoint cannot be used to enumerate accounts.
func (s *Service) StartPasswordReset(ctx context.Context, username, email, ip string) (string, time.Duration, bool, error) {
	email, err := NormalizeEmail(email)
	if err != nil {
		return "", 0, false, err
	}
	username = strings.TrimSpace(username)
	if username == "" {
		return "", 0, false, nil
	}
	var userID uuid.UUID
	err = s.db.QueryRow(ctx, `
		SELECT id FROM users
		WHERE username = $1 AND lower(btrim(email)) = $2 AND email_verified
		  AND provider = 'local' AND password_hash IS NOT NULL AND is_active
		LIMIT 1
	`, username, email).Scan(&userID)
	if err != nil || userID == uuid.Nil {
		return "", 0, false, nil
	}
	code, ttl, err := s.issueEmailCode(ctx, PurposeReset, email, userID, nil, ip)
	if err != nil {
		return "", 0, false, err
	}
	return code, ttl, true, nil
}

// StartEmailBind issues a code to attach a recovery email to an
// already-authenticated account, for accounts that registered without one.
func (s *Service) StartEmailBind(ctx context.Context, userID uuid.UUID, email, ip string) (string, time.Duration, error) {
	if err := s.checkEmailAvailable(ctx, email); err != nil {
		return "", 0, err
	}
	return s.issueEmailCode(ctx, PurposeBindEmail, email, userID, nil, ip)
}

// CompleteEmailBind verifies the code and sets the address as the account's
// verified recovery email.
func (s *Service) CompleteEmailBind(ctx context.Context, userID uuid.UUID, email, code string) error {
	email, err := NormalizeEmail(email)
	if err != nil {
		return err
	}
	if userID == uuid.Nil {
		return ErrInvalidCode
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := lockEmailCodeScope(ctx, tx, PurposeBindEmail, email, userID); err != nil {
		return err
	}
	var provider string
	var active bool
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(provider, 'local'), is_active
		FROM users WHERE id = $1 FOR UPDATE
	`, userID).Scan(&provider, &active); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidCode
		}
		return err
	}
	if !active || !strings.EqualFold(provider, "local") {
		return ErrInvalidCode
	}

	var taken bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM users
			WHERE lower(btrim(email)) = $1 AND email_verified AND id <> $2
		)
	`, email, userID).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return ErrEmailTaken
	}

	_, _, persistFailure, err := consumeEmailCodeTx(ctx, tx, PurposeBindEmail, email, code, &userID)
	if err != nil {
		return finishEmailCodeFailure(ctx, tx, persistFailure, err)
	}
	result, err := tx.Exec(ctx, `
		UPDATE users
		SET email = $1, email_verified = true, updated_at = NOW()
		WHERE id = $2 AND provider = 'local' AND is_active
	`, email, userID)
	if err != nil {
		if strings.Contains(err.Error(), "idx_users_verified_email") {
			return ErrEmailTaken
		}
		return err
	}
	if result.RowsAffected() != 1 {
		return ErrInvalidCode
	}
	// A reset code proves control of the address that was current when it was
	// issued. Once that address changes, every outstanding reset code for the
	// account must be burned in the same transaction as the change.
	if _, err := tx.Exec(ctx, `
		UPDATE auth_email_codes SET consumed_at = NOW()
		WHERE purpose = $1 AND user_id = $2 AND consumed_at IS NULL
	`, PurposeReset, userID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return nil
}

// CompletePasswordReset verifies the code and sets a new password.
func (s *Service) CompletePasswordReset(ctx context.Context, email, code, newPassword string) error {
	email, err := NormalizeEmail(email)
	if err != nil {
		return err
	}
	if len(newPassword) < 8 {
		return errors.New("密码至少需要 8 位")
	}
	if len([]byte(newPassword)) > 72 {
		return errors.New("密码不能超过 72 字节")
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockEmailCodeScope(ctx, tx, PurposeReset, email, uuid.Nil); err != nil {
		return err
	}

	// Read the code owner while holding the same advisory lock used by issuing.
	// The account row is then locked before the code row, matching the lock order
	// used by recovery-email changes and avoiding a reset/change deadlock.
	var userID uuid.UUID
	if err := tx.QueryRow(ctx, `
		SELECT user_id FROM auth_email_codes
		WHERE purpose = $1 AND email = $2 AND consumed_at IS NULL
		ORDER BY created_at DESC LIMIT 1
	`, PurposeReset, email).Scan(&userID); err != nil || userID == uuid.Nil {
		dummyCompareEmailCode(code)
		return ErrInvalidCode
	}
	var currentEmail, provider string
	var emailVerified, active bool
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(email, ''), email_verified, COALESCE(provider, 'local'), is_active
		FROM users WHERE id = $1 FOR UPDATE
	`, userID).Scan(&currentEmail, &emailVerified, &provider, &active); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			dummyCompareEmailCode(code)
			return ErrInvalidCode
		}
		return err
	}
	if !active || !emailVerified || !strings.EqualFold(provider, "local") || !strings.EqualFold(strings.TrimSpace(currentEmail), email) {
		dummyCompareEmailCode(code)
		return ErrInvalidCode
	}

	_, _, persistFailure, err := consumeEmailCodeTx(ctx, tx, PurposeReset, email, code, &userID)
	if err != nil {
		// Reset responses intentionally collapse expired, consumed and incorrect
		// codes so the endpoint cannot reveal whether an address has a pending row.
		if errors.Is(err, ErrCodeExpired) {
			err = ErrInvalidCode
		}
		return finishEmailCodeFailure(ctx, tx, persistFailure, err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	result, err := tx.Exec(ctx, `
		UPDATE users SET password_hash = $1, email_verified = true, updated_at = NOW()
		WHERE id = $2 AND lower(btrim(email)) = $3 AND email_verified
		  AND provider = 'local' AND is_active
	`, string(hash), userID, email)
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return ErrInvalidCode
	}
	revokedAt, err := s.InvalidateUserTokensTx(ctx, tx, userID.String())
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, userID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.CacheUserTokenRevocation(ctx, userID.String(), revokedAt)
	return nil
}

func (s *Service) checkUsernameAvailable(ctx context.Context, username string) error {
	username = strings.TrimSpace(username)
	if len(username) < 3 || len(username) > 32 {
		return errors.New("用户名长度需要在 3-32 个字符之间")
	}
	if isReservedUsername(username) {
		return errors.New("该用户名为系统保留，请更换")
	}
	var exists bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE lower(username) = lower($1))`, username).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return ErrUsernameTaken
	}
	return nil
}

func (s *Service) checkEmailAvailable(ctx context.Context, email string) error {
	email, err := NormalizeEmail(email)
	if err != nil {
		return err
	}
	var exists bool
	if err := s.db.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM users WHERE lower(btrim(email)) = $1 AND email_verified)
	`, email).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return ErrEmailTaken
	}
	return nil
}

// createLocalUser inserts the account row shared by the verified and the
// verification-disabled signup paths. An empty email is stored as NULL so the
// partial unique index on verified addresses stays meaningful.
func (s *Service) createLocalUser(ctx context.Context, username, email, passwordHash string, emailVerified bool) (*models.User, error) {
	policy := s.loadExternalLevelPolicy(ctx)

	var user models.User
	err := s.db.QueryRow(ctx, `
		INSERT INTO users (username, email, password_hash, provider, level, email_verified)
		VALUES ($1, $2, $3, 'local', $4, $5)
		RETURNING id, username, COALESCE(email, ''), COALESCE(external_id, ''), provider, timezone, level, is_admin, created_at, updated_at
	`, username, nullableEmail(email), passwordHash, policy.DefaultLocalLevel, emailVerified).Scan(
		&user.ID, &user.Username, &user.Email, &user.ExternalID, &user.Provider,
		&user.Timezone, &user.Level, &user.IsAdmin,
		&user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		if strings.Contains(err.Error(), "idx_users_verified_email") {
			return nil, ErrEmailTaken
		}
		if strings.Contains(err.Error(), "unique") {
			return nil, ErrUsernameTaken
		}
		return nil, err
	}
	user.EmailVerified = emailVerified
	user.CanUsePasswordRecovery = true

	if err := s.seedDefaultLabels(ctx, user.ID); err != nil {
		log.Warn().Err(err).Str("user_id", user.ID.String()).Msg("failed to seed default labels for local user")
	}
	log.Info().Str("user", username).Bool("email_verified", emailVerified).Msg("User registered")
	return &user, nil
}

// issueEmailCode enforces the cooldown and daily cap, invalidates any older
// code in the same security scope, and stores the new one hashed. Registration
// and reset codes are scoped by purpose+address. Recovery-email binding is
// scoped by purpose+user so two accounts considering the same unused address
// cannot invalidate or consume one another's codes.
func (s *Service) issueEmailCode(ctx context.Context, purpose, email string, userID uuid.UUID, payload []byte, ip string) (string, time.Duration, error) {
	email, err := NormalizeEmail(email)
	if err != nil {
		return "", 0, err
	}
	if purpose == PurposeBindEmail && userID == uuid.Nil {
		return "", 0, errors.New("绑定验证码缺少用户")
	}
	cfg := s.emailCodeSettings(ctx)
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockEmailCodeScope(ctx, tx, purpose, email, userID); err != nil {
		return "", 0, err
	}

	var lastCreated time.Time
	if purpose == PurposeBindEmail {
		err = tx.QueryRow(ctx, `
			SELECT created_at FROM auth_email_codes
			WHERE purpose = $1 AND user_id = $2
			ORDER BY created_at DESC LIMIT 1
		`, purpose, userID).Scan(&lastCreated)
	} else {
		err = tx.QueryRow(ctx, `
			SELECT created_at FROM auth_email_codes
			WHERE purpose = $1 AND email = $2
			ORDER BY created_at DESC LIMIT 1
		`, purpose, email).Scan(&lastCreated)
	}
	if err == nil {
		if wait := cfg.Resend - time.Since(lastCreated); wait > 0 {
			return "", 0, CodeCooldownError{Seconds: int(wait.Seconds()) + 1}
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return "", 0, err
	}

	var issuedToday int
	if purpose == PurposeBindEmail {
		err = tx.QueryRow(ctx, `
			SELECT COUNT(*) FROM auth_email_codes
			WHERE purpose = $1 AND user_id = $2 AND created_at > NOW() - INTERVAL '1 day'
		`, purpose, userID).Scan(&issuedToday)
	} else {
		err = tx.QueryRow(ctx, `
			SELECT COUNT(*) FROM auth_email_codes
			WHERE purpose = $1 AND email = $2 AND created_at > NOW() - INTERVAL '1 day'
		`, purpose, email).Scan(&issuedToday)
	}
	if err != nil {
		return "", 0, err
	}
	if issuedToday >= cfg.DailyLimit {
		return "", 0, ErrTooManyCodes
	}

	code, err := generateNumericCode(6)
	if err != nil {
		return "", 0, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(code), bcrypt.DefaultCost)
	if err != nil {
		return "", 0, err
	}

	// Only the newest code in this account/security scope may be used.
	if purpose == PurposeBindEmail {
		_, err = tx.Exec(ctx, `
			UPDATE auth_email_codes SET consumed_at = NOW()
			WHERE purpose = $1 AND user_id = $2 AND consumed_at IS NULL
		`, purpose, userID)
	} else {
		_, err = tx.Exec(ctx, `
			UPDATE auth_email_codes SET consumed_at = NOW()
			WHERE purpose = $1 AND email = $2 AND consumed_at IS NULL
		`, purpose, email)
	}
	if err != nil {
		return "", 0, err
	}

	var ownerID *uuid.UUID
	if userID != uuid.Nil {
		ownerID = &userID
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO auth_email_codes (purpose, email, user_id, code_hash, payload, expires_at, request_ip)
		VALUES ($1, $2, $3, $4, $5, NOW() + $6::interval, $7)
	`, purpose, email, ownerID, string(hash), payload, fmt.Sprintf("%d seconds", int(cfg.TTL.Seconds())), truncate(ip, 64)); err != nil {
		return "", 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", 0, err
	}

	// Opportunistic cleanup so the table cannot grow without bound.
	if _, err := s.db.Exec(ctx, `DELETE FROM auth_email_codes WHERE expires_at < NOW() - INTERVAL '7 days'`); err != nil {
		log.Debug().Err(err).Msg("failed to prune expired email codes")
	}
	return code, cfg.TTL, nil
}

// CancelIssuedEmailCode removes the still-live code that this process just
// issued when delivery fails. The plaintext must match the newest row, and the
// lookup uses exactly the same advisory-lock scope as issuance, so a delayed
// SMTP failure can never delete a replacement code. Deleting instead of merely
// consuming releases both the resend cooldown and the daily issuing quota.
func (s *Service) CancelIssuedEmailCode(ctx context.Context, purpose, email string, userID uuid.UUID, code string) error {
	email, err := NormalizeEmail(email)
	if err != nil {
		return err
	}
	code = strings.TrimSpace(code)
	if code == "" {
		return ErrInvalidCode
	}
	if purpose == PurposeBindEmail && userID == uuid.Nil {
		return errors.New("绑定验证码缺少用户")
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockEmailCodeScope(ctx, tx, purpose, email, userID); err != nil {
		return err
	}

	var id uuid.UUID
	var codeHash string
	if userID != uuid.Nil {
		err = tx.QueryRow(ctx, `
			SELECT id, code_hash FROM auth_email_codes
			WHERE purpose = $1 AND email = $2 AND user_id = $3 AND consumed_at IS NULL
			ORDER BY created_at DESC LIMIT 1
			FOR UPDATE
		`, purpose, email, userID).Scan(&id, &codeHash)
	} else {
		err = tx.QueryRow(ctx, `
			SELECT id, code_hash FROM auth_email_codes
			WHERE purpose = $1 AND email = $2 AND consumed_at IS NULL
			ORDER BY created_at DESC LIMIT 1
			FOR UPDATE
		`, purpose, email).Scan(&id, &codeHash)
	}
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(codeHash), []byte(code)) != nil {
		return ErrInvalidCode
	}
	result, err := tx.Exec(ctx, `
		DELETE FROM auth_email_codes WHERE id = $1 AND consumed_at IS NULL
	`, id)
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return ErrInvalidCode
	}
	return tx.Commit(ctx)
}

// consumeEmailCode validates a submitted code and marks it used. It returns the
// stored payload and the account the code belongs to.
func (s *Service) consumeEmailCode(ctx context.Context, purpose, email, code string) ([]byte, uuid.UUID, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, uuid.Nil, ErrInvalidCode
	}
	email, err := NormalizeEmail(email)
	if err != nil {
		return nil, uuid.Nil, err
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, uuid.Nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockEmailCodeScope(ctx, tx, purpose, email, uuid.Nil); err != nil {
		return nil, uuid.Nil, err
	}

	payload, owner, persistFailure, err := consumeEmailCodeTx(ctx, tx, purpose, email, code, nil)
	if err != nil {
		return nil, uuid.Nil, finishEmailCodeFailure(ctx, tx, persistFailure, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, uuid.Nil, err
	}
	return payload, owner, nil
}

// lockEmailCodeScope serializes every read/check/write sequence used to issue
// or consume a code. A transaction-level advisory lock avoids the classic
// count-then-insert race without requiring a permanent lock table.
func lockEmailCodeScope(ctx context.Context, tx pgx.Tx, purpose, email string, userID uuid.UUID) error {
	scope := purpose + ":" + email
	if purpose == PurposeBindEmail {
		if userID == uuid.Nil {
			return errors.New("绑定验证码缺少用户")
		}
		scope = purpose + ":user:" + userID.String()
	}
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, scope)
	return err
}

// consumeEmailCodeTx validates and marks a code inside a caller-owned
// transaction. persistFailure tells the caller that an invalid attempt or an
// expired code changed the row and should be committed before returning the
// public error.
func consumeEmailCodeTx(ctx context.Context, tx pgx.Tx, purpose, email, code string, expectedUserID *uuid.UUID) ([]byte, uuid.UUID, bool, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		if purpose == PurposeReset {
			dummyCompareEmailCode(code)
		}
		return nil, uuid.Nil, false, ErrInvalidCode
	}

	var (
		id        uuid.UUID
		hash      string
		payload   []byte
		attempts  int
		expiresAt time.Time
		ownerID   uuid.UUID
	)
	var err error
	if expectedUserID != nil {
		err = tx.QueryRow(ctx, `
			SELECT id, code_hash, payload, attempts, expires_at,
			       COALESCE(user_id, '00000000-0000-0000-0000-000000000000'::uuid)
			FROM auth_email_codes
			WHERE purpose = $1 AND email = $2 AND user_id = $3 AND consumed_at IS NULL
			ORDER BY created_at DESC LIMIT 1
			FOR UPDATE
		`, purpose, email, *expectedUserID).Scan(&id, &hash, &payload, &attempts, &expiresAt, &ownerID)
	} else {
		err = tx.QueryRow(ctx, `
			SELECT id, code_hash, payload, attempts, expires_at,
			       COALESCE(user_id, '00000000-0000-0000-0000-000000000000'::uuid)
			FROM auth_email_codes
			WHERE purpose = $1 AND email = $2 AND consumed_at IS NULL
			ORDER BY created_at DESC LIMIT 1
			FOR UPDATE
		`, purpose, email).Scan(&id, &hash, &payload, &attempts, &expiresAt, &ownerID)
	}
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			if purpose == PurposeReset {
				dummyCompareEmailCode(code)
			}
			return nil, uuid.Nil, false, ErrInvalidCode
		}
		return nil, uuid.Nil, false, err
	}
	matched := bcrypt.CompareHashAndPassword([]byte(hash), []byte(code)) == nil
	if time.Now().After(expiresAt) {
		if _, err := tx.Exec(ctx, `UPDATE auth_email_codes SET consumed_at = NOW() WHERE id = $1 AND consumed_at IS NULL`, id); err != nil {
			return nil, uuid.Nil, false, err
		}
		return nil, uuid.Nil, true, ErrCodeExpired
	}
	if attempts >= maxCodeAttempts {
		if _, err := tx.Exec(ctx, `UPDATE auth_email_codes SET consumed_at = NOW() WHERE id = $1 AND consumed_at IS NULL`, id); err != nil {
			return nil, uuid.Nil, false, err
		}
		return nil, uuid.Nil, true, ErrInvalidCode
	}
	if !matched {
		if _, err := tx.Exec(ctx, `
			UPDATE auth_email_codes
			SET attempts = attempts + 1,
			    consumed_at = CASE WHEN attempts + 1 >= $2 THEN NOW() ELSE NULL END
			WHERE id = $1 AND consumed_at IS NULL
		`, id, maxCodeAttempts); err != nil {
			log.Warn().Err(err).Msg("failed to record email code attempt")
			return nil, uuid.Nil, false, err
		}
		return nil, uuid.Nil, true, ErrInvalidCode
	}
	result, err := tx.Exec(ctx, `UPDATE auth_email_codes SET consumed_at = NOW() WHERE id = $1 AND consumed_at IS NULL`, id)
	if err != nil {
		return nil, uuid.Nil, false, err
	}
	if result.RowsAffected() != 1 {
		return nil, uuid.Nil, false, ErrInvalidCode
	}

	return payload, ownerID, false, nil
}

func finishEmailCodeFailure(ctx context.Context, tx pgx.Tx, persist bool, failure error) error {
	if !persist {
		return failure
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return failure
}

var dummyEmailCodeHash = func() []byte {
	hash, err := bcrypt.GenerateFromPassword([]byte("not-a-real-email-code"), bcrypt.DefaultCost)
	if err != nil {
		panic(err)
	}
	return hash
}()

func dummyCompareEmailCode(code string) {
	_ = bcrypt.CompareHashAndPassword(dummyEmailCodeHash, []byte(strings.TrimSpace(code)))
}

func generateNumericCode(digits int) (string, error) {
	max := big.NewInt(1)
	for i := 0; i < digits; i++ {
		max.Mul(max, big.NewInt(10))
	}
	n, err := rand.Int(rand.Reader, max)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%0*d", digits, n.Int64()), nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
