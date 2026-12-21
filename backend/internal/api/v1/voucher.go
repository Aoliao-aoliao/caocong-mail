package v1

import (
	"context"
	"crypto/rand"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/orgbilling"
	"github.com/rs/zerolog/log"
)

type VoucherHandler struct {
	db *pgxpool.Pool
}

func NewVoucherHandler(db *pgxpool.Pool) *VoucherHandler {
	return &VoucherHandler{db: db}
}

// voucherAlphabet excludes visually ambiguous characters (0/O, 1/I/L).
const voucherAlphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"

// generateVoucherCode returns a code like "AB12-CD34-EF56".
func generateVoucherCode() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return strings.ToUpper(uuid.NewString()[:14])
	}
	var sb strings.Builder
	for i, c := range b {
		if i > 0 && i%4 == 0 {
			sb.WriteByte('-')
		}
		sb.WriteByte(voucherAlphabet[int(c)%len(voucherAlphabet)])
	}
	return sb.String()
}

func normalizeVoucherCode(raw string) string {
	return strings.ToUpper(strings.TrimSpace(raw))
}

// AdminList returns vouchers newest-first, optionally filtered by code/note (q).
func (h *VoucherHandler) AdminList(c *fiber.Ctx) error {
	q := strings.TrimSpace(c.Query("q"))
	if len([]rune(q)) > 200 {
		return fiber.NewError(400, "搜索条件过长")
	}
	rows, err := h.db.Query(context.Background(), `
		SELECT v.id::text, v.code, v.plan_id::text, COALESCE(p.name,''), v.period_days, v.max_uses, v.used_count,
		       v.expires_at, v.is_active, v.note, v.created_at
		FROM vouchers v
		LEFT JOIN plans p ON p.id = v.plan_id
		WHERE ($1='' OR v.code ILIKE '%'||$1||'%' OR v.note ILIKE '%'||$1||'%')
		ORDER BY v.created_at DESC LIMIT 200
	`, q)
	if err != nil {
		return fiber.NewError(500, "加载兑换码失败")
	}
	defer rows.Close()
	out := []fiber.Map{}
	for rows.Next() {
		var id, code, planID, planName, note string
		var periodDays, maxUses, usedCount int
		var expiresAt *time.Time
		var isActive bool
		var createdAt time.Time
		if err := rows.Scan(&id, &code, &planID, &planName, &periodDays, &maxUses, &usedCount,
			&expiresAt, &isActive, &note, &createdAt); err != nil {
			return fiber.NewError(500, "读取兑换码失败")
		}
		out = append(out, fiber.Map{
			"id": id, "code": code, "plan_id": planID, "plan_name": planName,
			"period_days": periodDays, "max_uses": maxUses, "used_count": usedCount,
			"expires_at": expiresAt, "is_active": isActive, "note": note, "created_at": createdAt,
		})
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "加载兑换码失败")
	}
	return c.JSON(out)
}

type voucherCreateRequest struct {
	PlanID     string  `json:"plan_id"`
	PeriodDays int     `json:"period_days"`
	MaxUses    int     `json:"max_uses"`
	ExpiresAt  *string `json:"expires_at"` // RFC3339, empty/omitted = never
	Quantity   int     `json:"quantity"`
	Note       string  `json:"note"`
}

// AdminCreate generates one or more voucher codes for the given plan.
func (h *VoucherHandler) AdminCreate(c *fiber.Ctx) error {
	var req voucherCreateRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if _, err := uuid.Parse(req.PlanID); err != nil {
		return fiber.NewError(400, "套餐不存在")
	}
	var scope string
	if err := h.db.QueryRow(c.Context(), `SELECT scope FROM plans WHERE id=$1 AND is_active=true`, req.PlanID).Scan(&scope); err != nil {
		return fiber.NewError(400, "套餐不存在")
	}
	if scope != "personal" {
		return fiber.NewError(400, "兑换码仅支持个人 Pro 套餐")
	}
	if req.PeriodDays <= 0 {
		req.PeriodDays = 365
	}
	if req.MaxUses <= 0 {
		req.MaxUses = 1
	}
	if req.Quantity <= 0 {
		req.Quantity = 1
	}
	if req.Quantity > 200 {
		return fiber.NewError(400, "单次最多生成 200 个兑换码")
	}
	if req.PeriodDays > 3650 || req.MaxUses > 100000 || len([]rune(strings.TrimSpace(req.Note))) > 255 {
		return fiber.NewError(400, "兑换码参数超出允许范围")
	}
	req.Note = strings.TrimSpace(req.Note)
	var expiresAt *time.Time
	if req.ExpiresAt != nil && strings.TrimSpace(*req.ExpiresAt) != "" {
		t, err := time.Parse(time.RFC3339, *req.ExpiresAt)
		if err != nil {
			return fiber.NewError(400, "过期时间格式错误")
		}
		if !t.After(time.Now()) {
			return fiber.NewError(400, "过期时间必须晚于当前时间")
		}
		expiresAt = &t
	}
	var createdBy *string
	if uid, ok := c.Locals("user_id").(string); ok && uid != "" {
		createdBy = &uid
	}

	ctx := c.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "生成兑换码失败")
	}
	defer tx.Rollback(ctx)
	out := []fiber.Map{}
	for i := 0; i < req.Quantity; i++ {
		var id, code string
		var createdAt time.Time
		created := false
		// Retry on the rare collision.
		for attempt := 0; attempt < 5; attempt++ {
			code = generateVoucherCode()
			err := tx.QueryRow(ctx, `
				INSERT INTO vouchers (code, plan_id, period_days, max_uses, expires_at, note, created_by)
				VALUES ($1,$2,$3,$4,$5,$6,$7)
				ON CONFLICT (code) DO NOTHING
				RETURNING id::text, created_at
			`, code, req.PlanID, req.PeriodDays, req.MaxUses, expiresAt, req.Note, createdBy).Scan(&id, &createdAt)
			if err == nil {
				created = true
				break
			}
			if err != pgx.ErrNoRows {
				return fiber.NewError(500, "生成兑换码失败")
			}
		}
		if !created {
			return fiber.NewError(500, "生成兑换码失败，请重试")
		}
		out = append(out, fiber.Map{
			"id": id, "code": code, "plan_id": req.PlanID, "period_days": req.PeriodDays,
			"max_uses": req.MaxUses, "used_count": 0, "expires_at": expiresAt,
			"is_active": true, "note": req.Note, "created_at": createdAt,
		})
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "生成兑换码失败")
	}
	// One summary entry rather than one per code — a batch can be up to 200.
	writeAdminAudit(c, h.db, "admin_create_voucher", "voucher", "", fiber.Map{
		"plan_id": req.PlanID, "quantity": req.Quantity, "period_days": req.PeriodDays, "max_uses": req.MaxUses,
	})
	return c.Status(201).JSON(out)
}

type voucherUpdateRequest struct {
	IsActive  *bool   `json:"is_active"`
	MaxUses   *int    `json:"max_uses"`
	ExpiresAt *string `json:"expires_at"`
	Note      *string `json:"note"`
}

// AdminUpdate edits a voucher's active flag / limits (code and plan are fixed).
func (h *VoucherHandler) AdminUpdate(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid voucher id")
	}
	var req voucherUpdateRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if req.IsActive == nil && req.MaxUses == nil && req.ExpiresAt == nil && req.Note == nil {
		return fiber.NewError(400, "没有需要更新的字段")
	}
	if req.MaxUses != nil && (*req.MaxUses <= 0 || *req.MaxUses > 100000) {
		return fiber.NewError(400, "使用次数必须在 1 到 100000 之间")
	}
	if req.Note != nil {
		trimmed := strings.TrimSpace(*req.Note)
		if len([]rune(trimmed)) > 255 {
			return fiber.NewError(400, "备注过长")
		}
		req.Note = &trimmed
	}
	ctx := c.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "更新兑换码失败")
	}
	defer tx.Rollback(ctx)
	var usedCount int
	if err := tx.QueryRow(ctx, `SELECT used_count FROM vouchers WHERE id=$1 FOR UPDATE`, id).Scan(&usedCount); err != nil {
		if err == pgx.ErrNoRows {
			return fiber.NewError(404, "兑换码不存在")
		}
		return fiber.NewError(500, "更新兑换码失败")
	}
	if req.MaxUses != nil && *req.MaxUses < usedCount {
		return fiber.NewError(409, "最大使用次数不能小于已使用次数")
	}
	if req.IsActive != nil {
		if _, err := tx.Exec(ctx, `UPDATE vouchers SET is_active=$1 WHERE id=$2`, *req.IsActive, id); err != nil {
			return fiber.NewError(500, "更新兑换码失败")
		}
	}
	if req.MaxUses != nil {
		if _, err := tx.Exec(ctx, `UPDATE vouchers SET max_uses=$1 WHERE id=$2`, *req.MaxUses, id); err != nil {
			return fiber.NewError(500, "更新兑换码失败")
		}
	}
	if req.ExpiresAt != nil {
		if strings.TrimSpace(*req.ExpiresAt) == "" {
			if _, err := tx.Exec(ctx, `UPDATE vouchers SET expires_at=NULL WHERE id=$1`, id); err != nil {
				return fiber.NewError(500, "更新兑换码失败")
			}
		} else {
			t, err := time.Parse(time.RFC3339, *req.ExpiresAt)
			if err != nil {
				return fiber.NewError(400, "过期时间格式错误")
			}
			if _, err := tx.Exec(ctx, `UPDATE vouchers SET expires_at=$1 WHERE id=$2`, t, id); err != nil {
				return fiber.NewError(500, "更新兑换码失败")
			}
		}
	}
	if req.Note != nil {
		if _, err := tx.Exec(ctx, `UPDATE vouchers SET note=$1 WHERE id=$2`, *req.Note, id); err != nil {
			return fiber.NewError(500, "更新兑换码失败")
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "更新兑换码失败")
	}
	writeAdminAudit(c, h.db, "admin_update_voucher", "voucher", id, nil)
	return c.JSON(fiber.Map{"ok": true})
}

// AdminDelete removes an unused voucher, or deactivates it once it has been
// redeemed (so existing redemption records keep their reference).
func (h *VoucherHandler) AdminDelete(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid voucher id")
	}
	ctx := c.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "删除兑换码失败")
	}
	defer tx.Rollback(ctx)
	var usedCount int
	if err := tx.QueryRow(ctx, `SELECT used_count FROM vouchers WHERE id=$1 FOR UPDATE`, id).Scan(&usedCount); err != nil {
		if err == pgx.ErrNoRows {
			return fiber.NewError(404, "兑换码不存在")
		}
		return fiber.NewError(500, "删除兑换码失败")
	}
	deactivated := usedCount > 0
	if usedCount > 0 {
		if _, err := tx.Exec(ctx, `UPDATE vouchers SET is_active=false WHERE id=$1`, id); err != nil {
			return fiber.NewError(500, "停用兑换码失败")
		}
	} else {
		if _, err := tx.Exec(ctx, `DELETE FROM vouchers WHERE id=$1`, id); err != nil {
			return fiber.NewError(500, "删除兑换码失败")
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "删除兑换码失败")
	}
	writeAdminAudit(c, h.db, "admin_delete_voucher", "voucher", id, fiber.Map{"deactivated": deactivated})
	return c.JSON(fiber.Map{"ok": true, "deactivated": deactivated})
}

// Redeem exchanges a voucher code for the signed-in user's Pro subscription.
func (h *VoucherHandler) Redeem(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var req struct {
		Code string `json:"code"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	code := normalizeVoucherCode(req.Code)
	if code == "" {
		return fiber.NewError(400, "请输入兑换码")
	}

	tx, err := h.db.Begin(context.Background())
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())

	var voucherID, planID string
	var periodDays, maxUses, usedCount int
	var expiresAt *time.Time
	var isActive bool
	err = tx.QueryRow(context.Background(), `
		SELECT id::text, plan_id::text, period_days, max_uses, used_count, expires_at, is_active
		FROM vouchers WHERE code=$1 FOR UPDATE
	`, code).Scan(&voucherID, &planID, &periodDays, &maxUses, &usedCount, &expiresAt, &isActive)
	if err == pgx.ErrNoRows {
		return fiber.NewError(400, "兑换码无效")
	}
	if err != nil {
		return err
	}
	var planName, planScope string
	if err := tx.QueryRow(context.Background(), `SELECT COALESCE(name,''), COALESCE(scope,'business') FROM plans WHERE id=$1`, planID).Scan(&planName, &planScope); err != nil {
		return fiber.NewError(400, "兑换码套餐不存在")
	}
	if planScope != "personal" {
		return fiber.NewError(400, "兑换码套餐类型无效")
	}
	if !isActive {
		return fiber.NewError(400, "该兑换码已失效")
	}
	if expiresAt != nil && !expiresAt.After(time.Now()) {
		return fiber.NewError(400, "该兑换码已过期")
	}
	if usedCount >= maxUses {
		return fiber.NewError(400, "该兑换码使用次数已达上限")
	}

	var already int
	if err := tx.QueryRow(context.Background(), `SELECT COUNT(*) FROM voucher_redemptions WHERE voucher_id=$1 AND user_id=$2`, voucherID, userID).Scan(&already); err != nil {
		return fiber.NewError(500, "检查兑换记录失败")
	}
	if already > 0 {
		return fiber.NewError(400, "你已使用过该兑换码")
	}

	if _, err := tx.Exec(context.Background(), `UPDATE vouchers SET used_count = used_count + 1 WHERE id=$1`, voucherID); err != nil {
		return err
	}
	if _, err := tx.Exec(context.Background(), `
		INSERT INTO voucher_redemptions (voucher_id, user_id, code, plan_id, period_days)
		VALUES ($1,$2,$3,$4,$5)
	`, voucherID, userID, code, planID, periodDays); err != nil {
		return err
	}
	if err := orgbilling.GrantSubscription(context.Background(), tx, orgbilling.Subscriber{UserID: userID}, planID, periodDays); err != nil {
		log.Error().Err(err).Str("user_id", userID).Str("plan_id", planID).Msg("failed to grant voucher subscription")
		return fiber.NewError(500, "开通订阅失败")
	}
	if err := tx.Commit(context.Background()); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"ok": true, "plan_name": planName, "period_days": periodDays})
}

// ListMyRedemptions returns the signed-in user's voucher redemption history.
func (h *VoucherHandler) ListMyRedemptions(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	rows, err := h.db.Query(context.Background(), `
		SELECT r.code, COALESCE(p.name,''), r.period_days, r.redeemed_at
		FROM voucher_redemptions r
		LEFT JOIN plans p ON p.id = r.plan_id
		WHERE r.user_id=$1 ORDER BY r.redeemed_at DESC LIMIT 50
	`, userID)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []fiber.Map{}
	for rows.Next() {
		var code, planName string
		var periodDays int
		var redeemedAt time.Time
		if err := rows.Scan(&code, &planName, &periodDays, &redeemedAt); err != nil {
			continue
		}
		out = append(out, fiber.Map{"code": code, "plan_name": planName, "period_days": periodDays, "redeemed_at": redeemedAt})
	}
	return c.JSON(out)
}
