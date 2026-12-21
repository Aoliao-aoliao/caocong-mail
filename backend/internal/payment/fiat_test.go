package payment

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"testing"
)

func TestMd5SignCanonicalForm(t *testing.T) {
	params := map[string]string{
		"pid":          "1001",
		"out_trade_no": "ord_1",
		"money":        "99.00",
		"empty":        "",
		"sign":         "stale",
		"sign_type":    "MD5",
	}
	want := md5.Sum([]byte("money=99.00&out_trade_no=ord_1&pid=1001" + "secret"))
	if got := md5Sign(params, "secret", "sign", "sign_type"); got != hex.EncodeToString(want[:]) {
		t.Fatalf("md5Sign = %s, want %s", got, hex.EncodeToString(want[:]))
	}
}

func TestFormatAndParseAmounts(t *testing.T) {
	cases := []struct {
		cents   int
		full    string
		compact string
	}{
		{9900, "99.00", "99"},
		{9950, "99.50", "99.5"},
		{1, "0.01", "0.01"},
	}
	for _, c := range cases {
		if got := FormatCents(c.cents); got != c.full {
			t.Errorf("FormatCents(%d) = %s, want %s", c.cents, got, c.full)
		}
		if got := FormatCentsCompact(c.cents); got != c.compact {
			t.Errorf("FormatCentsCompact(%d) = %s, want %s", c.cents, got, c.compact)
		}
		if got, ok := ParseYuanToCents(c.full); !ok || got != c.cents {
			t.Errorf("ParseYuanToCents(%s) = %d,%v, want %d,true", c.full, got, ok, c.cents)
		}
	}
	for _, bad := range []string{"", "abc", "-1.00"} {
		if _, ok := ParseYuanToCents(bad); ok {
			t.Errorf("ParseYuanToCents(%q) accepted an invalid amount", bad)
		}
	}
}

func epayTestConfig() FiatConfig {
	return FiatConfig{
		EpayEnabled: true,
		EpayAPIURL:  "https://pay.example.com",
		EpayPID:     "1001",
		EpayKey:     "secret",
	}
}

func TestVerifyEpayNotify(t *testing.T) {
	cfg := epayTestConfig()
	params := map[string]string{
		"pid":          cfg.EpayPID,
		"out_trade_no": "ord_1",
		"trade_no":     "2024010100001",
		"trade_status": "TRADE_SUCCESS",
		"money":        "99.00",
		"name":         "Pro",
	}
	params["sign"] = md5Sign(params, cfg.EpayKey, "sign", "sign_type")
	params["sign_type"] = "MD5"
	if !cfg.VerifyEpayNotify(params) {
		t.Fatal("a correctly signed notify was rejected")
	}

	tampered := map[string]string{}
	for k, v := range params {
		tampered[k] = v
	}
	tampered["money"] = "0.01"
	if cfg.VerifyEpayNotify(tampered) {
		t.Fatal("a tampered amount was accepted")
	}

	delete(params, "sign")
	if cfg.VerifyEpayNotify(params) {
		t.Fatal("an unsigned notify was accepted")
	}

	if (FiatConfig{}).VerifyEpayNotify(params) {
		t.Fatal("an unconfigured gateway verified a notify")
	}
}

func TestParseBepusdtNotify(t *testing.T) {
	cfg := FiatConfig{BepusdtEnabled: true, BepusdtAPIURL: "https://u.example.com", BepusdtToken: "token"}
	fields := map[string]string{
		"trade_id":      "T1",
		"order_id":      "ord_2",
		"amount":        "99",
		"actual_amount": "13.7",
		"status":        "2",
	}
	body := map[string]interface{}{
		"trade_id":      "T1",
		"order_id":      "ord_2",
		"amount":        json.RawMessage("99"),
		"actual_amount": json.RawMessage("13.7"),
		"status":        json.RawMessage("2"),
		"signature":     md5Sign(fields, cfg.BepusdtToken, "signature"),
	}
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	notify := cfg.ParseBepusdtNotify(raw)
	if !notify.Valid || notify.Status != 2 || notify.OrderID != "ord_2" || notify.Amount != "99" || notify.TradeID != "T1" {
		t.Fatalf("unexpected notify: %+v", notify)
	}

	body["amount"] = json.RawMessage("1")
	raw, _ = json.Marshal(body)
	if cfg.ParseBepusdtNotify(raw).Valid {
		t.Fatal("a tampered amount was accepted")
	}

	if cfg.ParseBepusdtNotify([]byte("not json")).Valid {
		t.Fatal("malformed JSON was accepted")
	}
}

func TestProvidersOnlyListsConfigured(t *testing.T) {
	if got := (FiatConfig{}).Providers(); len(got) != 0 {
		t.Fatalf("expected no providers, got %+v", got)
	}
	cfg := epayTestConfig()
	cfg.EpayPayTypes = []string{"alipay"}
	got := cfg.Providers()
	if len(got) != 1 || got[0].Name != ProviderEpay || len(got[0].PayTypes) != 1 {
		t.Fatalf("unexpected providers: %+v", got)
	}
	if !cfg.AnyConfigured() {
		t.Fatal("AnyConfigured should be true when epay is configured")
	}
}
