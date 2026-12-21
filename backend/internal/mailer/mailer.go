// Package mailer sends the platform's transactional mail through its dedicated
// authenticated SMTP relay. It never falls back to direct-MX delivery.
package mailer

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"html"
	"math/big"
	"mime"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nodemail/backend/internal/cryptu"
	"github.com/nodemail/backend/internal/smtp"
)

const (
	// PurposeRegister activates a freshly registered account.
	PurposeRegister = "register"
	// PurposeReset authorises a password change.
	PurposeReset = "reset"
	// PurposeBindEmail attaches a recovery email to an existing account.
	PurposeBindEmail = "bind_email"
)

// Brand describes the sender identity used in system mail.
type Brand struct {
	Name    string
	From    string
	SiteURL string
}

// SMTPConfig is the dedicated delivery configuration for platform mail.
type SMTPConfig struct {
	Enabled  bool
	Host     string
	Port     int
	Security string
	Username string
	Password string
}

// LoadSMTPConfig reads and decrypts the system SMTP configuration.
func LoadSMTPConfig(ctx context.Context, db *pgxpool.Pool) (SMTPConfig, error) {
	cfg := SMTPConfig{
		Enabled:  boolSetting(ctx, db, "system_smtp_enabled", false),
		Host:     stringSetting(ctx, db, "system_smtp_host", ""),
		Port:     intSetting(ctx, db, "system_smtp_port", 465),
		Security: strings.ToLower(stringSetting(ctx, db, "system_smtp_security", "ssl")),
		Username: stringSetting(ctx, db, "system_smtp_username", ""),
	}
	stored := stringSetting(ctx, db, "system_smtp_password", "")
	if stored != "" {
		password, err := cryptu.DecryptString(stored)
		if err != nil {
			return cfg, fmt.Errorf("system SMTP password cannot be decrypted: %w", err)
		}
		cfg.Password = password
	}
	return cfg, nil
}

// ValidateSMTPConfig checks all values needed for authenticated, encrypted SMTP.
func ValidateSMTPConfig(cfg SMTPConfig) error {
	if !cfg.Enabled {
		return fmt.Errorf("system SMTP is disabled")
	}
	if strings.TrimSpace(cfg.Host) == "" || strings.ContainsAny(cfg.Host, "\r\n\t /@") {
		return fmt.Errorf("system SMTP host is invalid")
	}
	if cfg.Port < 1 || cfg.Port > 65535 {
		return fmt.Errorf("system SMTP port is invalid")
	}
	if cfg.Security != "ssl" && cfg.Security != "starttls" {
		return fmt.Errorf("system SMTP security must be SSL/TLS or STARTTLS")
	}
	if strings.TrimSpace(cfg.Username) == "" || cfg.Password == "" {
		return fmt.Errorf("system SMTP username or password is missing")
	}
	return nil
}

// LoadBrand resolves the sender identity from admin settings, falling back to
// the SMTP environment so a fresh install can still send mail.
func LoadBrand(ctx context.Context, db *pgxpool.Pool) (Brand, error) {
	brand := Brand{
		Name:    stringSetting(ctx, db, "system_mail_from_name", stringSetting(ctx, db, "brand_name", "草丛 Mail")),
		From:    stringSetting(ctx, db, "system_mail_from", ""),
		SiteURL: stringSetting(ctx, db, "brand_site_url", ""),
	}
	if brand.From == "" {
		brand.From = strings.TrimSpace(os.Getenv("SYSTEM_MAIL_FROM"))
	}
	if brand.From == "" {
		if domain := senderDomain(); domain != "" {
			brand.From = "no-reply@" + domain
		}
	}
	if !strings.Contains(brand.From, "@") {
		return brand, fmt.Errorf("system mail sender is not configured (set the system_mail_from setting)")
	}
	return brand, nil
}

func senderDomain() string {
	for _, key := range []string{"SMTP_DOMAIN", "MAIL_SERVER_HOSTNAME"} {
		value := strings.TrimSpace(os.Getenv(key))
		if value != "" && value != "localhost" {
			return value
		}
	}
	return ""
}

func stringSetting(ctx context.Context, db *pgxpool.Pool, key, def string) string {
	var value string
	// value is jsonb; #>> '{}' yields the text of a scalar without JSON quoting.
	if err := db.QueryRow(ctx, `SELECT value #>> '{}' FROM settings WHERE key=$1`, key).Scan(&value); err != nil {
		return def
	}
	if strings.TrimSpace(value) == "" {
		return def
	}
	return strings.TrimSpace(value)
}

func boolSetting(ctx context.Context, db *pgxpool.Pool, key string, def bool) bool {
	value := stringSetting(ctx, db, key, "")
	if value == "" {
		return def
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return def
	}
	return parsed
}

func intSetting(ctx context.Context, db *pgxpool.Pool, key string, def int) int {
	value := stringSetting(ctx, db, key, "")
	if value == "" {
		return def
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return def
	}
	return parsed
}

// SendCode mails a one-time code for the given purpose.
func SendCode(ctx context.Context, db *pgxpool.Pool, to, code, purpose string, ttl time.Duration) error {
	brand, err := LoadBrand(ctx, db)
	if err != nil {
		return err
	}
	minutes := int(ttl.Minutes())
	if minutes < 1 {
		minutes = 1
	}

	var subject, heading, intro, kind string
	switch purpose {
	case PurposeReset:
		kind = PurposeReset
		subject = fmt.Sprintf("%s 密码重置验证码：%s", brand.Name, code)
		heading = "重置密码"
		intro = "我们收到了重置该邮箱账号密码的请求，请输入下面的验证码继续。"
	case PurposeBindEmail:
		kind = PurposeBindEmail
		subject = fmt.Sprintf("%s 找回邮箱验证码：%s", brand.Name, code)
		heading = "绑定找回邮箱"
		intro = "请输入下面的验证码，将该邮箱设置为你账号的找回邮箱，用于以后忘记密码时找回。"
	default:
		kind = PurposeRegister
		subject = fmt.Sprintf("%s 注册验证码：%s", brand.Name, code)
		heading = "激活你的账号"
		intro = "感谢注册，请输入下面的验证码完成邮箱验证。"
	}

	text := fmt.Sprintf(`%s

%s

验证码：%s

验证码 %d 分钟内有效，请勿转发给他人。
如果这不是你本人的操作，忽略这封邮件即可。

-- %s
`, heading, intro, code, minutes, brand.Name)

	body := fmt.Sprintf(`<!doctype html>
<html><body style="margin:0;padding:24px;background:#f5f6fa;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,'Helvetica Neue',Arial,'PingFang SC','Microsoft YaHei',sans-serif;color:#1f2233">
  <table role="presentation" width="100%%" cellpadding="0" cellspacing="0"><tr><td align="center">
    <table role="presentation" width="480" cellpadding="0" cellspacing="0" style="max-width:480px;background:#ffffff;border-radius:16px;padding:32px">
      <tr><td style="font-size:18px;font-weight:600;padding-bottom:8px">%s</td></tr>
      <tr><td style="font-size:14px;line-height:22px;color:#4a4f63;padding-bottom:24px">%s</td></tr>
      <tr><td align="center" style="padding:16px 0;background:#f2f1ff;border-radius:12px;font-size:32px;font-weight:700;letter-spacing:8px;color:#4f46e5">%s</td></tr>
      <tr><td style="font-size:13px;line-height:20px;color:#6b7080;padding-top:24px">验证码 %d 分钟内有效，请勿转发给他人。<br>如果这不是你本人的操作，忽略这封邮件即可。</td></tr>
      <tr><td style="font-size:12px;color:#9aa0b0;padding-top:24px;border-top:1px solid #eceef4">%s</td></tr>
    </table>
  </td></tr></table>
</body></html>`,
		html.EscapeString(heading), html.EscapeString(intro), html.EscapeString(code), minutes, html.EscapeString(brand.Name))

	raw := buildMessage(brand, to, subject, text, body)
	err = deliver(ctx, db, brand, to, raw)
	// Logged on a background context: a cancelled request context is precisely
	// when a failure here would otherwise leave no trace anywhere, since this
	// path has no mail row and no SMTP session behind it.
	if err != nil {
		_ = smtp.InsertSendLogs(context.Background(), db, "", "", brand.From, []string{to}, "failed", err.Error())
		return err
	}
	_ = smtp.InsertSendLogs(context.Background(), db, "", "", brand.From, []string{to}, "sent", "system SMTP mail: "+kind)
	return nil
}

// SendRecoveryEmailChanged warns the previous verified address after a
// recovery address is replaced. Delivery failure must not undo a completed
// change, so callers should log the error and continue.
func SendRecoveryEmailChanged(ctx context.Context, db *pgxpool.Pool, to, newEmail string) error {
	brand, err := LoadBrand(ctx, db)
	if err != nil {
		return err
	}
	subject := brand.Name + " 找回邮箱已更换"
	text := fmt.Sprintf(`找回邮箱已更换

你账号的找回邮箱刚刚更换为：%s

如果这是你本人的操作，无需处理。如果不是，请立即联系管理员并检查账号安全设置。

-- %s
`, newEmail, brand.Name)
	body := fmt.Sprintf(`<!doctype html>
<html><body style="margin:0;padding:24px;background:#f5f6fa;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,'Helvetica Neue',Arial,'PingFang SC','Microsoft YaHei',sans-serif;color:#1f2233">
  <table role="presentation" width="100%%" cellpadding="0" cellspacing="0"><tr><td align="center">
    <table role="presentation" width="480" cellpadding="0" cellspacing="0" style="max-width:480px;background:#ffffff;border-radius:16px;padding:32px">
      <tr><td style="font-size:18px;font-weight:600;padding-bottom:12px">找回邮箱已更换</td></tr>
      <tr><td style="font-size:14px;line-height:22px;color:#4a4f63">你账号的找回邮箱刚刚更换为：<strong>%s</strong></td></tr>
      <tr><td style="font-size:13px;line-height:20px;color:#b42318;padding-top:20px">如果这不是你本人的操作，请立即联系管理员并检查账号安全设置。</td></tr>
      <tr><td style="font-size:12px;color:#9aa0b0;padding-top:24px;border-top:1px solid #eceef4">%s</td></tr>
    </table>
  </td></tr></table>
</body></html>`, html.EscapeString(newEmail), html.EscapeString(brand.Name))

	err = deliver(ctx, db, brand, to, buildMessage(brand, to, subject, text, body))
	if err != nil {
		_ = smtp.InsertSendLogs(context.Background(), db, "", "", brand.From, []string{to}, "failed", err.Error())
		return err
	}
	_ = smtp.InsertSendLogs(context.Background(), db, "", "", brand.From, []string{to}, "sent", "system SMTP mail: recovery_email_changed")
	return nil
}

// SendTest sends a harmless message through the same path used by all codes.
func SendTest(ctx context.Context, db *pgxpool.Pool, to string) error {
	brand, err := LoadBrand(ctx, db)
	if err != nil {
		return err
	}
	cfg, err := LoadSMTPConfig(ctx, db)
	if err != nil {
		return err
	}
	return SendTestWithConfig(ctx, cfg, brand, to)
}

// SendTestWithConfig tests an in-memory candidate without reading or changing
// persisted settings. This lets the admin UI verify credentials before it
// commits them, so a failed test cannot replace a working production relay.
func SendTestWithConfig(ctx context.Context, cfg SMTPConfig, brand Brand, to string) error {
	if err := ValidateSMTPConfig(cfg); err != nil {
		return err
	}
	subject := brand.Name + " 系统 SMTP 测试"
	text := "这是一封系统 SMTP 测试邮件。收到此邮件表示注册、密码重置和找回邮箱验证码的发信通道配置正常。"
	body := `<div style="font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Arial,sans-serif;padding:24px"><h2>系统 SMTP 测试成功</h2><p>注册、密码重置和找回邮箱验证码将通过此 SMTP 通道发送。</p></div>`
	return smtp.DeliverRelay(smtp.RelayConfig{
		Host: cfg.Host, Port: cfg.Port, Username: cfg.Username,
		Password: cfg.Password, Security: cfg.Security,
	}, brand.From, []string{to}, buildMessage(brand, to, subject, text, body))
}

func deliver(ctx context.Context, db *pgxpool.Pool, brand Brand, to string, raw []byte) error {
	cfg, err := LoadSMTPConfig(ctx, db)
	if err != nil {
		return err
	}
	if err := ValidateSMTPConfig(cfg); err != nil {
		return err
	}
	return smtp.DeliverRelay(smtp.RelayConfig{
		Host: cfg.Host, Port: cfg.Port, Username: cfg.Username,
		Password: cfg.Password, Security: cfg.Security,
	}, brand.From, []string{to}, raw)
}

// buildMessage renders a multipart/alternative message. Both parts are
// base64-encoded so UTF-8 content survives every hop unchanged.
func buildMessage(brand Brand, to, subject, text, htmlBody string) []byte {
	now := time.Now()
	domain := brand.From
	if at := strings.LastIndex(domain, "@"); at >= 0 {
		domain = domain[at+1:]
	}
	boundary := fmt.Sprintf("=_caocong_mail_%d", now.UnixNano())

	var b strings.Builder
	fmt.Fprintf(&b, "From: %s <%s>\r\n", mime.QEncoding.Encode("utf-8", brand.Name), brand.From)
	fmt.Fprintf(&b, "To: <%s>\r\n", to)
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", subject))
	fmt.Fprintf(&b, "Date: %s\r\n", now.Format(time.RFC1123Z))
	fmt.Fprintf(&b, "Message-ID: <%d.%s@%s>\r\n", now.UnixNano(), randomToken(8), domain)
	fmt.Fprintf(&b, "Auto-Submitted: auto-generated\r\n")
	fmt.Fprintf(&b, "MIME-Version: 1.0\r\n")
	fmt.Fprintf(&b, "Content-Type: multipart/alternative; boundary=\"%s\"\r\n\r\n", boundary)

	fmt.Fprintf(&b, "--%s\r\n", boundary)
	fmt.Fprintf(&b, "Content-Type: text/plain; charset=utf-8\r\n")
	fmt.Fprintf(&b, "Content-Transfer-Encoding: base64\r\n\r\n")
	b.WriteString(wrapBase64(text))

	fmt.Fprintf(&b, "--%s\r\n", boundary)
	fmt.Fprintf(&b, "Content-Type: text/html; charset=utf-8\r\n")
	fmt.Fprintf(&b, "Content-Transfer-Encoding: base64\r\n\r\n")
	b.WriteString(wrapBase64(htmlBody))

	fmt.Fprintf(&b, "--%s--\r\n", boundary)
	return []byte(b.String())
}

func wrapBase64(s string) string {
	encoded := base64.StdEncoding.EncodeToString([]byte(s))
	var b strings.Builder
	for len(encoded) > 76 {
		b.WriteString(encoded[:76])
		b.WriteString("\r\n")
		encoded = encoded[76:]
	}
	b.WriteString(encoded)
	b.WriteString("\r\n")
	return b.String()
}

func randomToken(n int) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	out := make([]byte, n)
	for i := range out {
		v, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			return fmt.Sprintf("%d", time.Now().UnixNano())
		}
		out[i] = alphabet[v.Int64()]
	}
	return string(out)
}
