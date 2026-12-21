package v1

import (
	"context"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/orgbilling"
	"github.com/nodemail/backend/internal/payment"
	"github.com/nodemail/backend/internal/weburl"
	"github.com/rs/zerolog/log"
)

type OrderHandler struct {
	db *pgxpool.Pool
}

func NewOrderHandler(db *pgxpool.Pool) *OrderHandler {
	return &OrderHandler{db: db}
}

// orderRequest is the shared purchase body for both personal and business plans.
type orderRequest struct {
	PlanID   string `json:"plan_id"`
	Currency string `json:"currency"` // points|cny (default points)
	Provider string `json:"provider"` // cny only: epay|bepusdt
	PayType  string `json:"pay_type"` // epay only: alipay|wxpay|...
}

// planPurchase is a plan row as needed to price an order.
type planPurchase struct {
	Name          string
	Scope         string
	PricePoints   int
	PriceCNYCents int
	IsActive      bool
}

// CreateOrder creates a pending order for a business plan and starts the
// payment, returning the URL to redirect the buyer to. Org managers only.
func (h *OrderHandler) CreateOrder(c *fiber.Ctx) error {
	orgID := c.Params("id")
	if _, err := uuid.Parse(orgID); err != nil {
		return fiber.NewError(400, "组织 ID 无效")
	}
	if err := requireOrgManager(h.db, c, orgID); err != nil {
		return err
	}
	var req orderRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	return h.startOrder(c, orgbilling.Subscriber{OrgID: orgID}, req, "business")
}

// CreatePersonalOrder creates a pending order for a personal (Pro) plan for the
// signed-in user.
func (h *OrderHandler) CreatePersonalOrder(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var req orderRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	return h.startOrder(c, orgbilling.Subscriber{UserID: userID}, req, "personal")
}

func (h *OrderHandler) startOrder(c *fiber.Ctx, owner orgbilling.Subscriber, req orderRequest, wantScope string) error {
	req.PlanID = strings.TrimSpace(req.PlanID)
	if _, err := uuid.Parse(req.PlanID); err != nil {
		return fiber.NewError(400, "套餐 ID 无效")
	}
	var plan planPurchase
	if err := h.db.QueryRow(context.Background(),
		`SELECT name, scope, price_points, price_cny_cents, is_active FROM plans WHERE id=$1`, req.PlanID).
		Scan(&plan.Name, &plan.Scope, &plan.PricePoints, &plan.PriceCNYCents, &plan.IsActive); err != nil {
		return fiber.NewError(400, "套餐不存在")
	}
	if !plan.IsActive {
		return fiber.NewError(400, "该套餐已下架")
	}
	if plan.Scope != wantScope {
		return fiber.NewError(400, "套餐类型不匹配")
	}

	currency := strings.ToLower(strings.TrimSpace(req.Currency))
	if currency == "" {
		currency = "points"
	}

	orderID := "ord_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	subject := "企业邮局套餐: " + plan.Name
	dest := "/manage/organizations"
	if owner.UserID != "" {
		subject = "个人套餐: " + plan.Name
		dest = "/manage/plan"
	}

	var orgArg, userArg interface{}
	if owner.OrgID != "" {
		orgArg = owner.OrgID
	}
	if owner.UserID != "" {
		userArg = owner.UserID
	}

	switch currency {
	case "points":
		cfg := payment.LoadConfig(c.Context(), h.db)
		if !cfg.Configured() {
			return fiber.NewError(503, "能量支付尚未配置，请联系管理员")
		}
		if plan.PricePoints <= 0 {
			return fiber.NewError(400, "该套餐未开放能量支付")
		}
		if _, err := h.db.Exec(context.Background(), `
			INSERT INTO orders (org_id, user_id, plan_id, order_id, currency, provider, amount_points, status)
			VALUES ($1,$2,$3,$4,'points','nodeloc',$5,'pending')
		`, orgArg, userArg, req.PlanID, orderID, plan.PricePoints); err != nil {
			return err
		}
		res, err := cfg.Initiate(c.Context(), orderID, plan.PricePoints, subject)
		if err != nil {
			h.db.Exec(context.Background(), `UPDATE orders SET status='failed' WHERE order_id=$1`, orderID)
			log.Error().Err(err).Str("order_id", orderID).Msg("failed to initiate points payment")
			return fiber.NewError(502, "发起支付失败")
		}
		h.db.Exec(context.Background(), `UPDATE orders SET transaction_id=$1 WHERE order_id=$2`, res.TransactionID, orderID)
		return c.JSON(fiber.Map{
			"order_id":       orderID,
			"transaction_id": res.TransactionID,
			"payment_url":    res.PaymentURL,
			"currency":       "points",
		})

	case "cny":
		fiat := payment.LoadFiatConfig(c.Context(), h.db)
		provider := strings.ToLower(strings.TrimSpace(req.Provider))
		if provider == "" {
			if list := fiat.Providers(); len(list) > 0 {
				provider = list[0].Name
			}
		}
		switch provider {
		case payment.ProviderEpay:
			if !fiat.EpayConfigured() {
				return fiber.NewError(503, "易支付尚未配置，请联系管理员")
			}
		case payment.ProviderBepusdt:
			if !fiat.BepusdtConfigured() {
				return fiber.NewError(503, "USDT 支付尚未配置，请联系管理员")
			}
		default:
			return fiber.NewError(503, "人民币支付尚未配置，请联系管理员")
		}
		if plan.PriceCNYCents <= 0 {
			return fiber.NewError(400, "该套餐未开放人民币支付")
		}
		if weburl.Origin() == "" {
			return fiber.NewError(503, "未配置 FRONTEND_URL，无法接收支付回调")
		}
		// BEpusdt does not echo the order back on the browser redirect, so the
		// order id has to ride along in the return URL.
		returnURL := weburl.API("/api/v1/payment/" + provider + "/return")
		if provider == payment.ProviderBepusdt {
			returnURL += "?order_id=" + orderID
		}
		if _, err := h.db.Exec(context.Background(), `
			INSERT INTO orders (org_id, user_id, plan_id, order_id, currency, provider, amount_cents, status)
			VALUES ($1,$2,$3,$4,'cny',$5,$6,'pending')
		`, orgArg, userArg, req.PlanID, orderID, provider, plan.PriceCNYCents); err != nil {
			return err
		}
		res, err := fiat.Start(c.Context(), payment.FiatCharge{
			Provider:    provider,
			PayType:     req.PayType,
			OrderID:     orderID,
			AmountCents: plan.PriceCNYCents,
			Subject:     subject,
			NotifyURL:   weburl.API("/api/v1/payment/" + provider + "/notify"),
			ReturnURL:   returnURL,
			ClientIP:    c.IP(),
		})
		if err != nil {
			h.db.Exec(context.Background(), `UPDATE orders SET status='failed' WHERE order_id=$1`, orderID)
			log.Error().Err(err).Str("order_id", orderID).Str("provider", provider).Msg("failed to initiate fiat payment")
			return fiber.NewError(502, "发起支付失败")
		}
		if res.TransactionID != "" {
			h.db.Exec(context.Background(), `UPDATE orders SET transaction_id=$1 WHERE order_id=$2`, res.TransactionID, orderID)
		}
		return c.JSON(fiber.Map{
			"order_id":       orderID,
			"transaction_id": res.TransactionID,
			"payment_url":    res.PaymentURL,
			"currency":       "cny",
			"amount_cny":     payment.FormatCents(plan.PriceCNYCents),
			"redirect_after": dest,
		})

	default:
		return fiber.NewError(400, "不支持的支付币种")
	}
}

// Callback handles the NodeLoc browser GET redirect after payment. It verifies
// the signature, fulfills the order, then redirects the browser to the console
// with a result flag. Public (no auth) — trust comes from the signature.
func (h *OrderHandler) Callback(c *fiber.Ctx) error {
	params := map[string]string{}
	for _, k := range []string{"transaction_id", "external_reference", "amount", "platform_fee", "merchant_points", "status", "paid_at", "signature"} {
		if v := c.Query(k); v != "" {
			params[k] = v
		}
	}

	result := "failed"
	dest := "/manage/organizations"
	cfg := payment.LoadConfig(c.Context(), h.db)
	if cfg.Configured() && cfg.VerifyCallback(params) && params["status"] == "completed" {
		orderID := params["external_reference"]
		txn := params["transaction_id"]
		// Wallet top-up?
		var isWallet bool
		h.db.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM wallet_topups WHERE order_id=$1)`, orderID).Scan(&isWallet)
		if isWallet {
			dest = "/manage/account"
			if h.walletAmountMatches(orderID, params["amount"]) {
				if _, err := orgbilling.FulfillWalletTopup(c.Context(), h.db, orderID, txn); err == nil {
					result = "success"
				}
			}
		} else if h.amountMatches(orderID, params["amount"]) {
			dest = h.orderDest(orderID)
			if err := orgbilling.FulfillPaidOrder(c.Context(), h.db, orderID, txn); err == nil {
				result = "success"
			}
		}
	}

	return c.Redirect(weburl.App(dest)+"?payment="+result, fiber.StatusFound)
}

// EpayNotify is the 易支付 server-to-server notification (GET). It must answer
// with the literal "success" so the gateway stops retrying.
func (h *OrderHandler) EpayNotify(c *fiber.Ctx) error {
	params := queryOrFormParams(c)
	fiat := payment.LoadFiatConfig(c.Context(), h.db)
	if !fiat.VerifyEpayNotify(params) {
		return c.SendString("fail")
	}
	if params["trade_status"] != "TRADE_SUCCESS" {
		return c.SendString("success") // nothing to do, but stop retrying
	}
	orderID := params["out_trade_no"]
	cents, ok := payment.ParseYuanToCents(params["money"])
	if !ok || !h.centsMatch(orderID, payment.ProviderEpay, cents) {
		return c.SendString("fail")
	}
	if err := orgbilling.FulfillPaidOrder(c.Context(), h.db, orderID, params["trade_no"]); err != nil {
		return c.SendString("fail")
	}
	return c.SendString("success")
}

// EpayReturn is the browser redirect back from 易支付. The notify above is the
// source of truth; here we only fulfill opportunistically (idempotent) so the
// user sees the result immediately.
func (h *OrderHandler) EpayReturn(c *fiber.Ctx) error {
	params := queryOrFormParams(c)
	orderID := params["out_trade_no"]
	dest := h.orderDest(orderID)
	result := "pending"
	fiat := payment.LoadFiatConfig(c.Context(), h.db)
	if fiat.VerifyEpayNotify(params) && params["trade_status"] == "TRADE_SUCCESS" {
		if cents, ok := payment.ParseYuanToCents(params["money"]); ok && h.centsMatch(orderID, payment.ProviderEpay, cents) {
			if err := orgbilling.FulfillPaidOrder(c.Context(), h.db, orderID, params["trade_no"]); err == nil {
				result = "success"
			}
		}
	}
	if result != "success" && h.orderCompleted(orderID) {
		result = "success"
	}
	return c.Redirect(weburl.App(dest)+"?payment="+result, fiber.StatusFound)
}

// BepusdtNotify is the BEpusdt JSON callback. Paid callbacks require the body
// "ok" to be acknowledged.
func (h *OrderHandler) BepusdtNotify(c *fiber.Ctx) error {
	fiat := payment.LoadFiatConfig(c.Context(), h.db)
	notify := fiat.ParseBepusdtNotify(c.Body())
	if !notify.Valid {
		return c.Status(400).SendString("fail")
	}
	if notify.Status != 2 {
		// 1 = still waiting (pushed every minute), 3 = expired.
		if notify.Status == 3 {
			h.db.Exec(context.Background(),
				`UPDATE orders SET status='expired' WHERE order_id=$1 AND status='pending'`, notify.OrderID)
		}
		return c.SendString("ok")
	}
	cents, ok := payment.ParseYuanToCents(notify.Amount)
	if !ok || !h.centsMatch(notify.OrderID, payment.ProviderBepusdt, cents) {
		return c.Status(400).SendString("fail")
	}
	if err := orgbilling.FulfillPaidOrder(c.Context(), h.db, notify.OrderID, notify.TradeID); err != nil {
		return c.Status(500).SendString("fail")
	}
	return c.SendString("ok")
}

// BepusdtReturn is the browser redirect back from the BEpusdt cashier.
func (h *OrderHandler) BepusdtReturn(c *fiber.Ctx) error {
	orderID := strings.TrimSpace(c.Query("order_id"))
	dest := h.orderDest(orderID)
	result := "pending"
	if h.orderCompleted(orderID) {
		result = "success"
	}
	return c.Redirect(weburl.App(dest)+"?payment="+result, fiber.StatusFound)
}

// queryOrFormParams collects gateway parameters from either the query string or
// a form body (易支付 notifies with GET, but some deployments POST).
func queryOrFormParams(c *fiber.Ctx) map[string]string {
	params := map[string]string{}
	c.Context().QueryArgs().VisitAll(func(k, v []byte) {
		if len(v) > 0 {
			params[string(k)] = string(v)
		}
	})
	c.Context().PostArgs().VisitAll(func(k, v []byte) {
		if len(v) > 0 {
			params[string(k)] = string(v)
		}
	})
	return params
}

// orderDest picks the console page to return the buyer to.
func (h *OrderHandler) orderDest(orderID string) string {
	if orderID == "" {
		return "/manage/plan"
	}
	var userID *string
	var kind string
	if err := h.db.QueryRow(context.Background(),
		`SELECT user_id::text, kind FROM orders WHERE order_id=$1`, orderID).Scan(&userID, &kind); err != nil {
		return "/manage/plan"
	}
	if kind == "wallet_topup" {
		return "/manage/account"
	}
	if userID != nil && *userID != "" {
		return "/manage/plan"
	}
	return "/manage/organizations"
}

func (h *OrderHandler) orderCompleted(orderID string) bool {
	if orderID == "" {
		return false
	}
	var status string
	if err := h.db.QueryRow(context.Background(),
		`SELECT status FROM orders WHERE order_id=$1`, orderID).Scan(&status); err != nil {
		return false
	}
	return status == "completed"
}

// centsMatch guards against tampered CNY callback amounts and cross-provider
// replays.
func (h *OrderHandler) centsMatch(orderID, provider string, cents int) bool {
	if orderID == "" {
		return false
	}
	var want int
	var gotProvider, currency string
	if err := h.db.QueryRow(context.Background(),
		`SELECT amount_cents, provider, currency FROM orders WHERE order_id=$1`, orderID).
		Scan(&want, &gotProvider, &currency); err != nil {
		return false
	}
	return currency == "cny" && gotProvider == provider && want > 0 && cents == want
}

// walletAmountMatches guards against tampered callback amounts for top-ups.
func (h *OrderHandler) walletAmountMatches(orderID, amountStr string) bool {
	if orderID == "" {
		return false
	}
	amount, err := strconv.Atoi(amountStr)
	if err != nil {
		return false
	}
	var want int
	if err := h.db.QueryRow(context.Background(),
		`SELECT amount_points FROM wallet_topups WHERE order_id=$1`, orderID).Scan(&want); err != nil {
		return false
	}
	return amount == want
}

// amountMatches guards against tampered callback amounts.
func (h *OrderHandler) amountMatches(orderID, amountStr string) bool {
	if orderID == "" {
		return false
	}
	amount, err := strconv.Atoi(amountStr)
	if err != nil {
		return false
	}
	var want int
	if err := h.db.QueryRow(context.Background(),
		`SELECT amount_points FROM orders WHERE order_id=$1 AND currency='points'`, orderID).Scan(&want); err != nil {
		return false
	}
	return amount == want
}
