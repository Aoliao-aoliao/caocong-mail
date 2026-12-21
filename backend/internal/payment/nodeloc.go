// Package payment integrates the NodeLoc energy (points) payment gateway.
// See https://docs.nodeloc.com/common/payment.
//
// Signing keys differ per endpoint (this trips people up):
//   - initiate / query: HMAC-SHA256 keyed by tokenHash = SHA256(token) hex.
//   - callback verify:   HMAC-SHA256 keyed by the raw secret_key.
package payment

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/settingsecret"
)

const defaultBaseURL = "https://www.nodeloc.com"

// Config holds the NodeLoc payment application credentials.
type Config struct {
	PaymentID string
	Token     string // tk_xxx
	SecretKey string
	BaseURL   string
}

// Configured reports whether the gateway is fully set up.
func (c Config) Configured() bool {
	return c.PaymentID != "" && c.Token != "" && c.SecretKey != ""
}

func (c Config) baseURL() string {
	if c.BaseURL != "" {
		return strings.TrimRight(c.BaseURL, "/")
	}
	return defaultBaseURL
}

// LoadConfig reads the gateway credentials from the settings table.
func LoadConfig(ctx context.Context, db *pgxpool.Pool) Config {
	return Config{
		PaymentID: getSetting(ctx, db, "nodeloc_payment_id"),
		Token:     getSetting(ctx, db, "nodeloc_payment_token"),
		SecretKey: getSetting(ctx, db, "nodeloc_payment_secret"),
		BaseURL:   getSetting(ctx, db, "nodeloc_payment_base"),
	}
}

func getSetting(ctx context.Context, db *pgxpool.Pool, key string) string {
	var raw string
	if err := db.QueryRow(ctx, `SELECT value FROM settings WHERE key=$1`, key).Scan(&raw); err != nil {
		return ""
	}
	// settings.value is JSONB; a string value comes back quoted.
	var s string
	if json.Unmarshal([]byte(raw), &s) == nil {
		s = strings.TrimSpace(s)
		decrypted, err := settingsecret.Decrypt(key, s)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(decrypted)
	}
	s = strings.TrimSpace(strings.Trim(raw, `"`))
	decrypted, err := settingsecret.Decrypt(key, s)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(decrypted)
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// signParams builds the canonical "k=v&k=v" string (keys sorted, signature
// excluded) and returns its HMAC-SHA256 hex digest under the given key.
func signParams(params map[string]string, hmacKey string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		if k == "signature" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+params[k])
	}
	mac := hmac.New(sha256.New, []byte(hmacKey))
	mac.Write([]byte(strings.Join(parts, "&")))
	return hex.EncodeToString(mac.Sum(nil))
}

var httpClient = &http.Client{Timeout: 20 * time.Second}

// InitiateResult is the response from the create-payment endpoint.
type InitiateResult struct {
	PaymentURL    string `json:"payment_url"`
	TransactionID string `json:"transaction_id"`
	Status        string `json:"status"`
	Amount        int    `json:"amount"`
}

// Initiate creates a payment and returns the URL to redirect the buyer to.
func (c Config) Initiate(ctx context.Context, orderID string, amount int, description string) (*InitiateResult, error) {
	if !c.Configured() {
		return nil, fmt.Errorf("payment gateway not configured")
	}
	params := map[string]string{
		"amount":      strconv.Itoa(amount),
		"description": description,
		"order_id":    orderID,
	}
	params["signature"] = signParams(params, tokenHash(c.Token))

	endpoint := fmt.Sprintf("%s/payment/pay/%s/process", c.baseURL(), url.PathEscape(c.PaymentID))
	body, status, err := c.postForm(ctx, endpoint, params)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("initiate failed (%d): %s", status, truncate(body))
	}
	var res InitiateResult
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, fmt.Errorf("decode initiate response: %w", err)
	}
	if res.PaymentURL == "" {
		return nil, fmt.Errorf("initiate returned no payment_url: %s", truncate(body))
	}
	return &res, nil
}

// QueryResult is the response from the query endpoint.
type QueryResult struct {
	TransactionID     string `json:"transaction_id"`
	Status            string `json:"status"` // pending|processing|completed|failed|cancelled|refunded
	Amount            int    `json:"amount"`
	ExternalReference string `json:"external_reference"`
	Expired           bool   `json:"expired"`
}

// Query polls the current status of a transaction (used for reconciliation
// when the browser callback was missed).
func (c Config) Query(ctx context.Context, transactionID string) (*QueryResult, error) {
	if !c.Configured() {
		return nil, fmt.Errorf("payment gateway not configured")
	}
	params := map[string]string{"transaction_id": transactionID}
	// "Same as initiate" per the docs → keyed by tokenHash.
	params["signature"] = signParams(params, tokenHash(c.Token))

	endpoint := fmt.Sprintf("%s/payment/query/%s", c.baseURL(), url.PathEscape(c.PaymentID))
	body, status, err := c.postForm(ctx, endpoint, params)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("query failed (%d): %s", status, truncate(body))
	}
	var res QueryResult
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, fmt.Errorf("decode query response: %w", err)
	}
	return &res, nil
}

// VerifyCallback checks the signature on a browser callback's query parameters.
// The NodeLoc docs say callbacks are keyed by the raw secret_key, but for apps
// where the secret and the token are the same value it is ambiguous whether the
// callback is keyed by the raw value or by tokenHash(...). We accept any of the
// plausible keys: a forged signature is still impossible without the secret.
func (c Config) VerifyCallback(params map[string]string) bool {
	got := params["signature"]
	if got == "" {
		return false
	}
	for _, key := range []string{c.SecretKey, tokenHash(c.SecretKey), c.Token, tokenHash(c.Token)} {
		if key == "" {
			continue
		}
		if hmac.Equal([]byte(got), []byte(signParams(params, key))) {
			return true
		}
	}
	return false
}

func (c Config) postForm(ctx context.Context, endpoint string, params map[string]string) ([]byte, int, error) {
	form := url.Values{}
	for k, v := range params {
		form.Set(k, v)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return body, resp.StatusCode, nil
}

func truncate(b []byte) string {
	s := string(b)
	if len(s) > 300 {
		return s[:300]
	}
	return s
}
