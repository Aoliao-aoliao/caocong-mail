package antispam

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Config struct {
	Enabled         bool
	RspamdURL       string
	JunkScore       float64
	RejectScore     float64
	RejectEnabled   bool
	SenderWhitelist string
	SenderBlacklist string
}

type Result struct {
	Checked bool
	Score   float64
	Action  string
	Symbols map[string]any
	Report  string
	Error   string

	Junk   bool
	Reject bool
}

func CheckInbound(ctx context.Context, db *pgxpool.Pool, remoteIP, heloName, mailFrom string, recipients []string, raw []byte) Result {
	cfg := LoadConfig(ctx, db)
	if !cfg.Enabled {
		return Result{Action: "disabled", Symbols: map[string]any{}}
	}

	if matchesList(cfg.SenderWhitelist, mailFrom, remoteIP) {
		return Result{Checked: true, Action: "whitelisted", Symbols: map[string]any{}, Report: "sender matched antispam whitelist"}
	}
	if matchesList(cfg.SenderBlacklist, mailFrom, remoteIP) {
		return Result{
			Checked: true,
			Score:   100,
			Action:  "blacklisted",
			Symbols: map[string]any{"LOCAL_BLACKLIST": map[string]any{"score": 100}},
			Report:  "sender matched antispam blacklist",
			Junk:    true,
			Reject:  cfg.RejectEnabled,
		}
	}

	result := checkRspamd(ctx, cfg, remoteIP, heloName, mailFrom, recipients, raw)
	if result.Error != "" {
		return result
	}

	action := strings.ToLower(strings.TrimSpace(result.Action))
	result.Reject = cfg.RejectEnabled && (result.Score >= cfg.RejectScore || action == "reject")
	result.Junk = result.Score >= cfg.JunkScore || action == "reject" || action == "add header" || action == "rewrite subject"
	if result.Reject {
		result.Junk = true
	}
	return result
}

func LoadConfig(ctx context.Context, db *pgxpool.Pool) Config {
	cfg := Config{
		Enabled:       true,
		RspamdURL:     "http://rspamd:11333",
		JunkScore:     6,
		RejectScore:   15,
		RejectEnabled: false,
	}
	if db == nil {
		return cfg
	}
	rows, err := db.Query(ctx, `
		SELECT key, value::text
		FROM settings
		WHERE key = ANY($1)
	`, []string{
		"antispam_enabled",
		"antispam_rspamd_url",
		"antispam_junk_score",
		"antispam_reject_score",
		"antispam_reject_enabled",
		"antispam_sender_whitelist",
		"antispam_sender_blacklist",
	})
	if err != nil || rows == nil {
		return cfg
	}
	defer rows.Close()

	for rows.Next() {
		var key, raw string
		if err := rows.Scan(&key, &raw); err != nil {
			continue
		}
		switch key {
		case "antispam_enabled":
			cfg.Enabled = parseBool(raw, cfg.Enabled)
		case "antispam_rspamd_url":
			cfg.RspamdURL = parseString(raw, cfg.RspamdURL)
		case "antispam_junk_score":
			cfg.JunkScore = parseFloat(raw, cfg.JunkScore)
		case "antispam_reject_score":
			cfg.RejectScore = parseFloat(raw, cfg.RejectScore)
		case "antispam_reject_enabled":
			cfg.RejectEnabled = parseBool(raw, cfg.RejectEnabled)
		case "antispam_sender_whitelist":
			cfg.SenderWhitelist = parseString(raw, cfg.SenderWhitelist)
		case "antispam_sender_blacklist":
			cfg.SenderBlacklist = parseString(raw, cfg.SenderBlacklist)
		}
	}
	if cfg.JunkScore < 0 {
		cfg.JunkScore = 0
	}
	if cfg.RejectScore < cfg.JunkScore {
		cfg.RejectScore = cfg.JunkScore
	}
	if strings.TrimSpace(cfg.RspamdURL) == "" {
		cfg.Enabled = false
	}
	return cfg
}

func checkRspamd(ctx context.Context, cfg Config, remoteIP, heloName, mailFrom string, recipients []string, raw []byte) Result {
	endpoint, err := rspamdEndpoint(cfg.RspamdURL)
	if err != nil {
		return Result{Action: "error", Symbols: map[string]any{}, Error: err.Error(), Report: err.Error()}
	}

	reqCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return Result{Action: "error", Symbols: map[string]any{}, Error: err.Error(), Report: err.Error()}
	}
	req.Header.Set("Content-Type", "message/rfc822")
	setSafeHeader(req.Header, "IP", remoteIP)
	setSafeHeader(req.Header, "Helo", heloName)
	setSafeHeader(req.Header, "From", mailFrom)
	for _, rcpt := range recipients {
		if clean := cleanHeaderValue(rcpt); clean != "" {
			req.Header.Add("Rcpt", clean)
		}
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		msg := "rspamd unavailable: " + err.Error()
		return Result{Action: "error", Symbols: map[string]any{}, Error: msg, Report: msg}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := fmt.Sprintf("rspamd returned HTTP %d", resp.StatusCode)
		return Result{Action: "error", Symbols: map[string]any{}, Error: msg, Report: truncate(string(body), 2000)}
	}

	var parsed map[string]any
	if err := json.Unmarshal(body, &parsed); err != nil {
		msg := "rspamd response parse failed: " + err.Error()
		return Result{Action: "error", Symbols: map[string]any{}, Error: msg, Report: truncate(string(body), 2000)}
	}

	symbols := map[string]any{}
	if rawSymbols, ok := parsed["symbols"].(map[string]any); ok {
		symbols = rawSymbols
	}
	score := numberFrom(parsed["score"])
	action := stringFrom(parsed["action"])
	if action == "" {
		action = stringFrom(parsed["required_action"])
	}
	return Result{
		Checked: true,
		Score:   score,
		Action:  action,
		Symbols: symbols,
		Report:  buildReport(score, action, symbols),
	}
}

func rspamdEndpoint(base string) (string, error) {
	base = strings.TrimSpace(base)
	if base == "" {
		return "", errors.New("rspamd URL is empty")
	}
	u, err := url.Parse(base)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", errors.New("invalid rspamd URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", errors.New("rspamd URL must use http or https")
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = "/checkv2"
	}
	return u.String(), nil
}

// ValidateRspamdURL validates the administrator-supplied service URL using the
// same rules as the runtime request path.
func ValidateRspamdURL(base string) error {
	_, err := rspamdEndpoint(base)
	return err
}

func buildReport(score float64, action string, symbols map[string]any) string {
	top := make([]string, 0, 8)
	for name, raw := range symbols {
		scorePart := ""
		if item, ok := raw.(map[string]any); ok {
			if val, exists := item["score"]; exists {
				scorePart = fmt.Sprintf(" %.2f", numberFrom(val))
			}
		}
		top = append(top, name+scorePart)
		if len(top) >= 8 {
			break
		}
	}
	report := fmt.Sprintf("score %.2f action %s", score, action)
	if len(top) > 0 {
		report += "; symbols: " + strings.Join(top, ", ")
	}
	return truncate(report, 4000)
}

func matchesList(list, mailFrom, remoteIP string) bool {
	mailFrom = strings.ToLower(strings.TrimSpace(mailFrom))
	domain := ""
	if at := strings.LastIndex(mailFrom, "@"); at >= 0 {
		domain = mailFrom[at+1:]
	}
	ip := net.ParseIP(strings.TrimSpace(remoteIP))
	for _, entry := range splitList(list) {
		entry = strings.ToLower(strings.TrimSpace(entry))
		if entry == "" {
			continue
		}
		if _, cidr, err := net.ParseCIDR(entry); err == nil && ip != nil && cidr.Contains(ip) {
			return true
		}
		if parsed := net.ParseIP(entry); parsed != nil && ip != nil && parsed.Equal(ip) {
			return true
		}
		if strings.HasPrefix(entry, "@") && domain == strings.TrimPrefix(entry, "@") {
			return true
		}
		if strings.Contains(entry, "@") && entry == mailFrom {
			return true
		}
		if strings.HasPrefix(entry, "*.") && domain != "" {
			root := strings.TrimPrefix(entry, "*.")
			// A wildcard matches subdomains on a DNS-label boundary. A raw suffix
			// check would also match unrelated domains such as evil-example.com.
			if root != "" && strings.HasSuffix(domain, "."+root) {
				return true
			}
		}
		if !strings.Contains(entry, "@") && domain == entry {
			return true
		}
	}
	return false
}

func splitList(value string) []string {
	return strings.FieldsFunc(value, func(r rune) bool {
		return r == '\n' || r == '\r' || r == ',' || r == ';' || r == ' '
	})
}

func parseString(raw, def string) string {
	var s string
	if err := json.Unmarshal([]byte(raw), &s); err == nil {
		return s
	}
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return def
	}
	return strings.Trim(raw, `"`)
}

func parseBool(raw string, def bool) bool {
	var b bool
	if err := json.Unmarshal([]byte(raw), &b); err == nil {
		return b
	}
	if parsed, err := strconv.ParseBool(strings.Trim(raw, `"`)); err == nil {
		return parsed
	}
	return def
}

func parseFloat(raw string, def float64) float64 {
	var f float64
	if err := json.Unmarshal([]byte(raw), &f); err == nil {
		return f
	}
	if parsed, err := strconv.ParseFloat(strings.Trim(raw, `"`), 64); err == nil {
		return parsed
	}
	return def
}

func numberFrom(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case float32:
		return float64(n)
	case int:
		return float64(n)
	case int64:
		return float64(n)
	case json.Number:
		f, _ := n.Float64()
		return f
	case string:
		f, _ := strconv.ParseFloat(n, 64)
		return f
	default:
		return 0
	}
}

func stringFrom(v any) string {
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func setSafeHeader(h http.Header, key, value string) {
	if clean := cleanHeaderValue(value); clean != "" {
		h.Set(key, clean)
	}
}

func cleanHeaderValue(value string) string {
	return strings.TrimSpace(strings.NewReplacer("\r", "", "\n", "").Replace(value))
}

func truncate(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return value[:max]
}
