// CNY (fiat) gateways. Two providers are supported, both configured in the
// admin console:
//
//   - epay    彩虹易支付协议：页面跳转 submit.php + GET 异步通知，
//     签名 = md5(按 key 升序拼接的非空参数(排除 sign/sign_type) + 商户密钥)
//   - bepusdt BEpusdt 加密货币网关：JSON 下单（固定 usdt.trc20）+ JSON 回调，
//     签名 = md5(按 key 升序拼接的非空参数(排除 signature) + 对接令牌)
//
// Both signatures are lowercase MD5 over "k=v&k=v" with the secret appended
// (no separator) — the same canonical form, different excluded fields.
package payment

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Fiat provider identifiers, also stored in orders.provider.
const (
	ProviderNodeLoc = "nodeloc"
	ProviderEpay    = "epay"
	ProviderBepusdt = "bepusdt"
)

// FiatConfig holds the CNY gateway credentials.
type FiatConfig struct {
	EpayEnabled  bool
	EpayAPIURL   string
	EpayPID      string
	EpayKey      string
	EpayPayTypes []string

	BepusdtEnabled bool
	BepusdtAPIURL  string
	BepusdtToken   string
}

// FiatProvider describes an enabled CNY channel for the frontend.
type FiatProvider struct {
	Name     string   `json:"name"`
	Label    string   `json:"label"`
	PayTypes []string `json:"pay_types,omitempty"`
}

// FiatCharge is a request to start a CNY payment.
type FiatCharge struct {
	Provider    string
	PayType     string // epay only: alipay|wxpay|qqpay|...; empty = cashier
	OrderID     string
	AmountCents int
	Subject     string
	NotifyURL   string
	ReturnURL   string
	ClientIP    string
}

// FiatResult is what the caller redirects the buyer to.
type FiatResult struct {
	PaymentURL    string
	TransactionID string
}

// LoadFiatConfig reads the CNY gateway settings.
func LoadFiatConfig(ctx context.Context, db *pgxpool.Pool) FiatConfig {
	cfg := FiatConfig{
		EpayEnabled:    getBoolSetting(ctx, db, "epay_enabled"),
		EpayAPIURL:     strings.TrimRight(getSetting(ctx, db, "epay_api_url"), "/"),
		EpayPID:        getSetting(ctx, db, "epay_pid"),
		EpayKey:        getSetting(ctx, db, "epay_key"),
		BepusdtEnabled: getBoolSetting(ctx, db, "bepusdt_enabled"),
		BepusdtAPIURL:  strings.TrimRight(getSetting(ctx, db, "bepusdt_api_url"), "/"),
		BepusdtToken:   getSetting(ctx, db, "bepusdt_token"),
	}
	for _, t := range strings.Split(getSetting(ctx, db, "epay_pay_types"), ",") {
		if t = strings.ToLower(strings.TrimSpace(t)); t != "" {
			cfg.EpayPayTypes = append(cfg.EpayPayTypes, t)
		}
	}
	return cfg
}

func getBoolSetting(ctx context.Context, db *pgxpool.Pool, key string) bool {
	raw := getSetting(ctx, db, key)
	return raw == "true" || raw == "1"
}

// EpayConfigured reports whether 易支付 can be used.
func (c FiatConfig) EpayConfigured() bool {
	return c.EpayEnabled && c.EpayAPIURL != "" && c.EpayPID != "" && c.EpayKey != ""
}

// BepusdtConfigured reports whether BEpusdt can be used.
func (c FiatConfig) BepusdtConfigured() bool {
	return c.BepusdtEnabled && c.BepusdtAPIURL != "" && c.BepusdtToken != ""
}

// AnyConfigured reports whether at least one CNY channel is usable.
func (c FiatConfig) AnyConfigured() bool {
	return c.EpayConfigured() || c.BepusdtConfigured()
}

// Providers lists the enabled CNY channels for display.
func (c FiatConfig) Providers() []FiatProvider {
	out := []FiatProvider{}
	if c.EpayConfigured() {
		types := c.EpayPayTypes
		if len(types) == 0 {
			types = []string{"alipay", "wxpay"}
		}
		out = append(out, FiatProvider{Name: ProviderEpay, Label: "易支付", PayTypes: types})
	}
	if c.BepusdtConfigured() {
		out = append(out, FiatProvider{Name: ProviderBepusdt, Label: "USDT(TRC20)"})
	}
	return out
}

// Start begins a CNY payment on the requested provider.
func (c FiatConfig) Start(ctx context.Context, req FiatCharge) (*FiatResult, error) {
	if req.AmountCents <= 0 {
		return nil, fmt.Errorf("invalid amount")
	}
	switch req.Provider {
	case ProviderEpay:
		return c.startEpay(req)
	case ProviderBepusdt:
		return c.startBepusdt(ctx, req)
	default:
		return nil, fmt.Errorf("unknown payment provider: %s", req.Provider)
	}
}

// ── 彩虹易支付 ───────────────────────────────────────────

// startEpay builds a submit.php redirect URL. type is always set (defaulting
// to the first configured pay type) so the buyer lands directly on that
// channel's own payment page instead of the gateway's cashier/selection page.
func (c FiatConfig) startEpay(req FiatCharge) (*FiatResult, error) {
	if !c.EpayConfigured() {
		return nil, fmt.Errorf("易支付未配置")
	}
	payType := strings.ToLower(strings.TrimSpace(req.PayType))
	if payType == "" {
		if len(c.EpayPayTypes) > 0 {
			payType = c.EpayPayTypes[0]
		} else {
			payType = "alipay"
		}
	}
	params := map[string]string{
		"pid":          c.EpayPID,
		"out_trade_no": req.OrderID,
		"notify_url":   req.NotifyURL,
		"return_url":   req.ReturnURL,
		"name":         req.Subject,
		"money":        FormatCents(req.AmountCents),
		"type":         payType,
	}
	params["sign"] = md5Sign(params, c.EpayKey, "sign", "sign_type")
	params["sign_type"] = "MD5"

	query := url.Values{}
	for k, v := range params {
		query.Set(k, v)
	}
	return &FiatResult{PaymentURL: c.EpayAPIURL + "/submit.php?" + query.Encode()}, nil
}

// VerifyEpayNotify checks the MD5 signature of an 易支付 notify/return request.
func (c FiatConfig) VerifyEpayNotify(params map[string]string) bool {
	if !c.EpayConfigured() {
		return false
	}
	got := params["sign"]
	if got == "" {
		return false
	}
	want := md5Sign(params, c.EpayKey, "sign", "sign_type")
	return subtle.ConstantTimeCompare([]byte(strings.ToLower(got)), []byte(want)) == 1
}

// EpayOrderPaid queries 易支付 for an order's status, used by the
// reconciliation daemon when the async notify never arrived.
func (c FiatConfig) EpayOrderPaid(ctx context.Context, outTradeNo string) (paid bool, tradeNo string, err error) {
	if !c.EpayConfigured() {
		return false, "", fmt.Errorf("易支付未配置")
	}
	endpoint := fmt.Sprintf("%s/api.php?act=order&pid=%s&key=%s&out_trade_no=%s",
		c.EpayAPIURL, url.QueryEscape(c.EpayPID), url.QueryEscape(c.EpayKey), url.QueryEscape(outTradeNo))
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return false, "", err
	}
	resp, err := httpClient.Do(httpReq)
	if err != nil {
		return false, "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var out struct {
		Code    json.Number `json:"code"`
		Status  json.Number `json:"status"`
		TradeNo string      `json:"trade_no"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return false, "", fmt.Errorf("decode epay order: %w", err)
	}
	if out.Code.String() != "1" {
		return false, "", fmt.Errorf("epay order query failed: %s", truncate(body))
	}
	return out.Status.String() == "1", out.TradeNo, nil
}

// ── BEpusdt ──────────────────────────────────────────────

// startBepusdt creates a fixed TRC20 transaction (create-transaction, not
// create-order) so the buyer lands directly on that chain's payment page
// instead of a cashier where they'd pick the coin/network themselves.
func (c FiatConfig) startBepusdt(ctx context.Context, req FiatCharge) (*FiatResult, error) {
	if !c.BepusdtConfigured() {
		return nil, fmt.Errorf("BEpusdt 未配置")
	}
	amount := FormatCentsCompact(req.AmountCents)
	signed := map[string]string{
		"order_id":     req.OrderID,
		"amount":       amount,
		"fiat":         "CNY",
		"trade_type":   "usdt.trc20",
		"name":         req.Subject,
		"notify_url":   req.NotifyURL,
		"redirect_url": req.ReturnURL,
	}
	signature := md5Sign(signed, c.BepusdtToken, "signature")

	// amount must stay a JSON number, and the bytes must match what we signed.
	payload := map[string]interface{}{
		"order_id":     req.OrderID,
		"amount":       json.RawMessage(amount),
		"fiat":         "CNY",
		"trade_type":   "usdt.trc20",
		"name":         req.Subject,
		"notify_url":   req.NotifyURL,
		"redirect_url": req.ReturnURL,
		"signature":    signature,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.BepusdtAPIURL+"/api/v1/order/create-transaction", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	resp, err := httpClient.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var out struct {
		StatusCode int    `json:"status_code"`
		Message    string `json:"message"`
		Data       struct {
			TradeID    string `json:"trade_id"`
			PaymentURL string `json:"payment_url"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("decode bepusdt response: %w", err)
	}
	if out.StatusCode != 200 || out.Data.PaymentURL == "" {
		return nil, fmt.Errorf("bepusdt 下单失败: %s", strings.TrimSpace(out.Message+" "+truncate(raw)))
	}
	return &FiatResult{PaymentURL: out.Data.PaymentURL, TransactionID: out.Data.TradeID}, nil
}

// BepusdtNotify is a decoded BEpusdt callback.
type BepusdtNotify struct {
	OrderID string
	TradeID string
	Amount  string // fiat amount as sent
	Status  int    // 1=pending 2=paid 3=expired
	Valid   bool
}

// ParseBepusdtNotify verifies the callback signature and extracts the fields.
// The raw body is decoded with UseNumber so numeric literals are hashed exactly
// as the gateway sent them.
func (c FiatConfig) ParseBepusdtNotify(raw []byte) BepusdtNotify {
	var out BepusdtNotify
	if !c.BepusdtConfigured() {
		return out
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	fields := map[string]interface{}{}
	if err := decoder.Decode(&fields); err != nil {
		return out
	}
	flat := map[string]string{}
	for k, v := range fields {
		if v == nil {
			continue
		}
		switch typed := v.(type) {
		case string:
			flat[k] = typed
		case json.Number:
			flat[k] = typed.String()
		case bool:
			flat[k] = strconv.FormatBool(typed)
		default:
			continue // nested values do not take part in the signature
		}
	}
	got := flat["signature"]
	if got == "" {
		return out
	}
	if subtle.ConstantTimeCompare([]byte(strings.ToLower(got)), []byte(md5Sign(flat, c.BepusdtToken, "signature"))) != 1 {
		return out
	}
	out.Valid = true
	out.OrderID = flat["order_id"]
	out.TradeID = flat["trade_id"]
	out.Amount = flat["amount"]
	out.Status, _ = strconv.Atoi(flat["status"])
	return out
}

// ── shared helpers ───────────────────────────────────────

// md5Sign builds the canonical "k=v&k=v" string (keys ASCII-sorted, empty
// values and the excluded keys dropped), appends the secret and returns the
// lowercase MD5 hex digest.
func md5Sign(params map[string]string, secret string, exclude ...string) string {
	skip := map[string]bool{}
	for _, k := range exclude {
		skip[k] = true
	}
	keys := make([]string, 0, len(params))
	for k, v := range params {
		if skip[k] || v == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+params[k])
	}
	sum := md5.Sum([]byte(strings.Join(parts, "&") + secret))
	return hex.EncodeToString(sum[:])
}

// FormatCents renders cents as yuan with two decimals ("9900" → "99.00").
func FormatCents(cents int) string {
	return strconv.FormatFloat(float64(cents)/100, 'f', 2, 64)
}

// FormatCentsCompact renders cents as yuan without trailing zeros
// ("9900" → "99", "9950" → "99.5"), matching Go's default float formatting so
// the signed string equals the JSON number literal we send.
func FormatCentsCompact(cents int) string {
	return strconv.FormatFloat(float64(cents)/100, 'f', -1, 64)
}

// ParseYuanToCents converts a gateway money string ("99.00") to cents.
func ParseYuanToCents(value string) (int, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	yuan, err := strconv.ParseFloat(value, 64)
	if err != nil || yuan < 0 {
		return 0, false
	}
	return int(yuan*100 + 0.5), true
}
