package v1

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/orgbilling"
	"github.com/nodemail/backend/internal/payment"
	"github.com/nodemail/backend/internal/weburl"
	"github.com/rs/zerolog/log"
)

type WalletHandler struct {
	db *pgxpool.Pool
}

const maxWalletTopupPoints = 100000000

func NewWalletHandler(db *pgxpool.Pool) *WalletHandler {
	return &WalletHandler{db: db}
}

// GetBalance returns the user's energy balance, the per-recipient send cost and
// the per-request mailbox transfer cost.
func (h *WalletHandler) GetBalance(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var balance int
	if err := h.db.QueryRow(c.Context(), `SELECT COALESCE(points_balance,0) FROM users WHERE id=$1`, userID).Scan(&balance); err != nil {
		return fiber.NewError(500, "加载余额失败")
	}
	return c.JSON(fiber.Map{
		"balance":           balance,
		"cost_per_email":    getAdminIntSetting(h.db, "email_cost_points", 0),
		"cost_per_transfer": getAdminIntSetting(h.db, "transfer_cost_points", 0),
		"payment_enabled":   payment.LoadConfig(c.Context(), h.db).Configured(),
	})
}

// PaymentMethods lists the payment options available for buying a plan: the
// NodeLoc energy wallet plus any configured CNY channel.
func (h *WalletHandler) PaymentMethods(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var balance int
	if err := h.db.QueryRow(c.Context(), `SELECT COALESCE(points_balance,0) FROM users WHERE id=$1`, userID).Scan(&balance); err != nil {
		return fiber.NewError(500, "加载余额失败")
	}
	fiat := payment.LoadFiatConfig(c.Context(), h.db)
	return c.JSON(fiber.Map{
		"points_enabled": payment.LoadConfig(c.Context(), h.db).Configured(),
		"points_balance": balance,
		"cny_enabled":    fiat.AnyConfigured(),
		"providers":      fiat.Providers(),
	})
}

// Topup creates a pending wallet top-up and initiates a NodeLoc energy payment,
// returning the URL to redirect the buyer to.
func (h *WalletHandler) Topup(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	cfg := payment.LoadConfig(c.Context(), h.db)
	if !cfg.Configured() {
		return fiber.NewError(503, "支付功能尚未配置，请联系管理员")
	}
	var req struct {
		Amount int `json:"amount"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if req.Amount <= 0 || req.Amount > maxWalletTopupPoints {
		return fiber.NewError(400, "充值数量必须在 1 到 100000000 之间")
	}

	orderID := "wtop_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := h.db.Exec(context.Background(),
		`INSERT INTO wallet_topups (user_id, order_id, amount_points, status) VALUES ($1,$2,$3,'pending')`,
		userID, orderID, req.Amount); err != nil {
		return err
	}

	res, err := cfg.Initiate(c.Context(), orderID, req.Amount, fmt.Sprintf("邮箱能量充值 %d", req.Amount))
	if err != nil {
		h.db.Exec(context.Background(), `UPDATE wallet_topups SET status='failed' WHERE order_id=$1`, orderID)
		log.Error().Err(err).Str("order_id", orderID).Msg("failed to initiate wallet points payment")
		return fiber.NewError(502, "发起支付失败")
	}
	h.db.Exec(context.Background(), `UPDATE wallet_topups SET transaction_id=$1 WHERE order_id=$2`, res.TransactionID, orderID)

	return c.JSON(fiber.Map{"order_id": orderID, "payment_url": res.PaymentURL})
}

// TopupCNY creates a pending cash-funded energy top-up order and starts a CNY
// payment (易支付/BEpusdt) at the fixed 100 energy = ¥1 rate. It rides the same
// orders table and payment pipeline as plan purchases, so it shows up in the
// user's order history and gets reconciled/expired by the same daemon.
func (h *WalletHandler) TopupCNY(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var req struct {
		Amount   int    `json:"amount"`
		Provider string `json:"provider"`
		PayType  string `json:"pay_type"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if req.Amount <= 0 || req.Amount > maxWalletTopupPoints {
		return fiber.NewError(400, "充值数量必须在 1 到 100000000 之间")
	}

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
	if weburl.Origin() == "" {
		return fiber.NewError(503, "未配置 FRONTEND_URL，无法接收支付回调")
	}

	cents := orgbilling.EnergyPointsToCents(req.Amount)
	if cents <= 0 {
		return fiber.NewError(400, "充值数量必须大于 0")
	}

	orderID := "wtop_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	returnURL := weburl.API("/api/v1/payment/" + provider + "/return")
	if provider == payment.ProviderBepusdt {
		returnURL += "?order_id=" + orderID
	}
	if _, err := h.db.Exec(context.Background(), `
		INSERT INTO orders (user_id, order_id, currency, provider, amount_cents, kind, status)
		VALUES ($1,$2,'cny',$3,$4,'wallet_topup','pending')
	`, userID, orderID, provider, cents); err != nil {
		return err
	}
	res, err := fiat.Start(c.Context(), payment.FiatCharge{
		Provider:    provider,
		PayType:     req.PayType,
		OrderID:     orderID,
		AmountCents: cents,
		Subject:     fmt.Sprintf("邮箱能量充值 %d", req.Amount),
		NotifyURL:   weburl.API("/api/v1/payment/" + provider + "/notify"),
		ReturnURL:   returnURL,
		ClientIP:    c.IP(),
	})
	if err != nil {
		h.db.Exec(context.Background(), `UPDATE orders SET status='failed' WHERE order_id=$1`, orderID)
		log.Error().Err(err).Str("order_id", orderID).Str("provider", provider).Msg("failed to initiate wallet fiat payment")
		return fiber.NewError(502, "发起支付失败")
	}
	if res.TransactionID != "" {
		h.db.Exec(context.Background(), `UPDATE orders SET transaction_id=$1 WHERE order_id=$2`, res.TransactionID, orderID)
	}
	return c.JSON(fiber.Map{
		"order_id":    orderID,
		"payment_url": res.PaymentURL,
		"currency":    "cny",
		"amount_cny":  payment.FormatCents(cents),
	})
}

// Ledger returns the user's energy transaction history (paginated).
func (h *WalletHandler) Ledger(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	page := c.QueryInt("page", 1)
	if page < 1 {
		page = 1
	}
	perPage := c.QueryInt("per_page", 20)
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}
	var total int
	if err := h.db.QueryRow(c.Context(), `SELECT COUNT(*) FROM points_ledger WHERE user_id=$1`, userID).Scan(&total); err != nil {
		return fiber.NewError(500, "加载能量记录失败")
	}

	rows, err := h.db.Query(context.Background(), `
		SELECT delta, COALESCE(balance_after,0), type, COALESCE(note,''), created_at
		FROM points_ledger WHERE user_id=$1
		ORDER BY created_at DESC LIMIT $2 OFFSET $3
	`, userID, perPage, (page-1)*perPage)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []fiber.Map{}
	for rows.Next() {
		var delta, balanceAfter int
		var typ, note string
		var createdAt time.Time
		if err := rows.Scan(&delta, &balanceAfter, &typ, &note, &createdAt); err != nil {
			return fiber.NewError(500, "读取能量记录失败")
		}
		items = append(items, fiber.Map{
			"delta": delta, "balance_after": balanceAfter, "type": typ, "note": note, "created_at": createdAt,
		})
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "读取能量记录失败")
	}
	return c.JSON(fiber.Map{"items": items, "total": total, "page": page, "per_page": perPage})
}
