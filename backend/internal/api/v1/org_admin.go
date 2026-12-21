package v1

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/models"
	"github.com/nodemail/backend/internal/orgbilling"
	"github.com/nodemail/backend/internal/payment"
	"github.com/nodemail/backend/internal/sendpolicy"
	"github.com/nodemail/backend/internal/userquota"
	"github.com/nodemail/backend/internal/weburl"
	"github.com/rs/zerolog/log"
)

type PlanHandler struct {
	db *pgxpool.Pool
}

func NewPlanHandler(db *pgxpool.Pool) *PlanHandler {
	return &PlanHandler{db: db}
}

func scanPlansChecked(rows interface {
	Next() bool
	Scan(...interface{}) error
	Err() error
}) ([]models.Plan, error) {
	out := []models.Plan{}
	for rows.Next() {
		var p models.Plan
		if err := rows.Scan(&p.ID, &p.Name, &p.Scope, &p.Description, &p.PricePoints, &p.PriceCNYCents,
			&p.PeriodDays, &p.MaxDomains, &p.MaxMailboxes, &p.StorageMB, &p.SendPerDay,
			&p.IsActive, &p.SortOrder, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func scanPlans(rows interface {
	Next() bool
	Scan(...interface{}) error
	Err() error
}) []models.Plan {
	plans, _ := scanPlansChecked(rows)
	return plans
}

const planCols = `id, name, scope, description, price_points, price_cny_cents, period_days, max_domains, max_mailboxes, storage_mb, send_per_day, is_active, sort_order, created_at`

// planScope normalizes the ?scope= filter; empty means "no filter".
func planScope(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "personal":
		return "personal"
	case "business":
		return "business"
	default:
		return ""
	}
}

// ListActive returns active plans for purchase (any authenticated user).
// ?scope=personal|business narrows the list.
func (h *PlanHandler) ListActive(c *fiber.Ctx) error {
	scope := planScope(c.Query("scope"))
	rows, err := h.db.Query(context.Background(),
		`SELECT `+planCols+` FROM plans WHERE is_active=true AND ($1='' OR scope=$1) ORDER BY sort_order, price_points`, scope)
	if err != nil {
		return fiber.NewError(500, "加载套餐失败")
	}
	defer rows.Close()
	plans, err := scanPlansChecked(rows)
	if err != nil {
		return fiber.NewError(500, "读取套餐失败")
	}
	return c.JSON(plans)
}

// AdminList returns all plans, optionally filtered by scope.
func (h *PlanHandler) AdminList(c *fiber.Ctx) error {
	scope := planScope(c.Query("scope"))
	rows, err := h.db.Query(context.Background(),
		`SELECT `+planCols+` FROM plans WHERE ($1='' OR scope=$1) ORDER BY scope, sort_order, price_points`, scope)
	if err != nil {
		return fiber.NewError(500, "加载套餐失败")
	}
	defer rows.Close()
	plans, err := scanPlansChecked(rows)
	if err != nil {
		return fiber.NewError(500, "读取套餐失败")
	}
	return c.JSON(plans)
}

type planInput struct {
	Name          string `json:"name"`
	Scope         string `json:"scope"`
	Description   string `json:"description"`
	PricePoints   int    `json:"price_points"`
	PriceCNYCents int    `json:"price_cny_cents"`
	PeriodDays    int    `json:"period_days"`
	MaxDomains    int    `json:"max_domains"`
	MaxMailboxes  int    `json:"max_mailboxes"`
	StorageMB     int    `json:"storage_mb"`
	SendPerDay    int    `json:"send_per_day"`
	IsActive      bool   `json:"is_active"`
	SortOrder     int    `json:"sort_order"`
}

// normalize clamps a plan payload: business is the default scope, the period
// falls back to 30 days, and negative prices/limits are rejected as zero.
func (in *planInput) normalize() {
	in.Name = strings.TrimSpace(in.Name)
	if in.Scope = planScope(in.Scope); in.Scope == "" {
		in.Scope = "business"
	}
	if in.PeriodDays <= 0 {
		in.PeriodDays = 30
	}
	for _, v := range []*int{&in.PricePoints, &in.PriceCNYCents, &in.MaxDomains, &in.MaxMailboxes, &in.StorageMB, &in.SendPerDay, &in.SortOrder} {
		if *v < 0 {
			*v = 0
		}
	}
	// Personal plans have no domains of their own.
	if in.Scope == "personal" {
		in.MaxDomains = 0
	}
}

func (in *planInput) validateRaw() error {
	rawScope := strings.ToLower(strings.TrimSpace(in.Scope))
	if rawScope != "" && planScope(rawScope) == "" {
		return fiber.NewError(400, "套餐类型必须是 personal 或 business")
	}
	if in.PeriodDays < 0 || in.PricePoints < 0 || in.PriceCNYCents < 0 || in.MaxDomains < 0 ||
		in.MaxMailboxes < 0 || in.StorageMB < 0 || in.SendPerDay < 0 || in.SortOrder < 0 {
		return fiber.NewError(400, "套餐数值不能为负数")
	}
	return nil
}

func (in *planInput) validate() error {
	if in.Name == "" {
		return fiber.NewError(400, "套餐名称不能为空")
	}
	if len([]rune(in.Name)) > 100 || len([]rune(in.Description)) > 2000 || in.PeriodDays > 3650 || in.PricePoints > 100000000 || in.PriceCNYCents > 100000000 || in.MaxDomains > 100000 || in.MaxMailboxes > 1000000 || in.StorageMB > 100000000 || in.SendPerDay > 10000000 || in.SortOrder > 1000000 {
		return fiber.NewError(400, "套餐参数超出允许范围")
	}
	return nil
}

func (h *PlanHandler) AdminCreate(c *fiber.Ctx) error {
	var req planInput
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if err := req.validateRaw(); err != nil {
		return err
	}
	req.normalize()
	if err := req.validate(); err != nil {
		return err
	}
	var p models.Plan
	err := h.db.QueryRow(context.Background(), `
		INSERT INTO plans (name, scope, description, price_points, price_cny_cents, period_days,
		                   max_domains, max_mailboxes, storage_mb, send_per_day, is_active, sort_order)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		RETURNING `+planCols,
		req.Name, req.Scope, req.Description, req.PricePoints, req.PriceCNYCents, req.PeriodDays,
		req.MaxDomains, req.MaxMailboxes, req.StorageMB, req.SendPerDay, req.IsActive, req.SortOrder).Scan(
		&p.ID, &p.Name, &p.Scope, &p.Description, &p.PricePoints, &p.PriceCNYCents, &p.PeriodDays,
		&p.MaxDomains, &p.MaxMailboxes, &p.StorageMB, &p.SendPerDay, &p.IsActive, &p.SortOrder, &p.CreatedAt)
	if err != nil {
		return fiber.NewError(500, "创建套餐失败")
	}
	writeAdminAudit(c, h.db, "admin_create_plan", "plan", p.ID.String(), fiber.Map{"name": p.Name, "scope": p.Scope})
	return c.Status(201).JSON(p)
}

func (h *PlanHandler) AdminUpdate(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "套餐 ID 无效")
	}
	var req planInput
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if err := req.validateRaw(); err != nil {
		return err
	}
	req.normalize()
	if err := req.validate(); err != nil {
		return err
	}
	ctx := c.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "更新套餐失败")
	}
	defer tx.Rollback(ctx)
	var currentScope string
	if err := tx.QueryRow(ctx, `SELECT scope FROM plans WHERE id=$1 FOR UPDATE`, id).Scan(&currentScope); err != nil {
		if err == pgx.ErrNoRows {
			return fiber.NewError(404, "套餐不存在")
		}
		return fiber.NewError(500, "更新套餐失败")
	}
	if req.Scope != currentScope {
		var refs int
		if err := tx.QueryRow(ctx, `
			SELECT (SELECT COUNT(*) FROM subscriptions WHERE plan_id=$1)
			     + (SELECT COUNT(*) FROM orders WHERE plan_id=$1)
			     + (SELECT COUNT(*) FROM vouchers WHERE plan_id=$1)
		`, id).Scan(&refs); err != nil {
			return fiber.NewError(500, "更新套餐失败")
		}
		if refs > 0 {
			return fiber.NewError(409, "已被订单、订阅或兑换码引用的套餐不能修改类型")
		}
	}
	result, err := tx.Exec(ctx, `
		UPDATE plans SET name=$1, scope=$2, description=$3, price_points=$4, price_cny_cents=$5,
			period_days=$6, max_domains=$7, max_mailboxes=$8, storage_mb=$9, send_per_day=$10,
			is_active=$11, sort_order=$12 WHERE id=$13
	`, req.Name, req.Scope, req.Description, req.PricePoints, req.PriceCNYCents, req.PeriodDays,
		req.MaxDomains, req.MaxMailboxes, req.StorageMB, req.SendPerDay, req.IsActive, req.SortOrder, id)
	if err != nil {
		return fiber.NewError(500, "更新套餐失败")
	}
	if result.RowsAffected() == 0 {
		return fiber.NewError(404, "套餐不存在")
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "更新套餐失败")
	}
	writeAdminAudit(c, h.db, "admin_update_plan", "plan", id, fiber.Map{"name": req.Name, "is_active": req.IsActive})
	return c.JSON(fiber.Map{"ok": true})
}

func (h *PlanHandler) AdminDelete(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "套餐 ID 无效")
	}
	// Soft-deactivate when referenced by subscriptions/orders, else hard delete.
	var refs int
	if err := h.db.QueryRow(c.Context(),
		`SELECT (SELECT COUNT(*) FROM subscriptions WHERE plan_id=$1)
		      + (SELECT COUNT(*) FROM orders WHERE plan_id=$1)
		      + (SELECT COUNT(*) FROM vouchers WHERE plan_id=$1)`, id).Scan(&refs); err != nil {
		return fiber.NewError(400, "套餐 ID 无效")
	}
	if refs > 0 {
		result, err := h.db.Exec(c.Context(), `UPDATE plans SET is_active=false WHERE id=$1`, id)
		if err != nil {
			return fiber.NewError(500, "停用套餐失败")
		}
		if result.RowsAffected() == 0 {
			return fiber.NewError(404, "套餐不存在")
		}
		writeAdminAudit(c, h.db, "admin_delete_plan", "plan", id, fiber.Map{"soft_deleted": true})
		return c.JSON(fiber.Map{"ok": true, "soft_deleted": true})
	}
	result, err := h.db.Exec(c.Context(), `DELETE FROM plans WHERE id=$1`, id)
	if err != nil {
		return fiber.NewError(500, "删除套餐失败")
	}
	if result.RowsAffected() == 0 {
		return fiber.NewError(404, "套餐不存在")
	}
	writeAdminAudit(c, h.db, "admin_delete_plan", "plan", id, fiber.Map{"soft_deleted": false})
	return c.JSON(fiber.Map{"ok": true})
}

// AdminGrantSubscription manually activates/extends an organization's
// subscription without payment (admin override). Period defaults to the plan's
// period_days.
func (h *PlanHandler) AdminGrantSubscription(c *fiber.Ctx) error {
	return h.grant(c, orgbilling.Subscriber{OrgID: c.Params("id")}, "business")
}

// AdminGrantUserSubscription manually activates/extends a user's personal (Pro)
// subscription without payment.
func (h *PlanHandler) AdminGrantUserSubscription(c *fiber.Ctx) error {
	return h.grant(c, orgbilling.Subscriber{UserID: c.Params("id")}, "personal")
}

func (h *PlanHandler) grant(c *fiber.Ctx, owner orgbilling.Subscriber, wantScope string) error {
	var req struct {
		PlanID     string `json:"plan_id"`
		PeriodDays int    `json:"period_days"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if _, err := uuid.Parse(req.PlanID); err != nil {
		return fiber.NewError(400, "套餐 ID 无效")
	}
	targetID := owner.OrgID
	targetTable := "organizations"
	if owner.UserID != "" {
		targetID = owner.UserID
		targetTable = "users"
	}
	if _, err := uuid.Parse(targetID); err != nil {
		return fiber.NewError(400, "目标 ID 无效")
	}
	var targetExists bool
	if err := h.db.QueryRow(c.Context(), `SELECT EXISTS(SELECT 1 FROM `+targetTable+` WHERE id=$1)`, targetID).Scan(&targetExists); err != nil {
		return fiber.NewError(500, "检查订阅目标失败")
	}
	if !targetExists {
		return fiber.NewError(404, "订阅目标不存在")
	}
	var period int
	var scope string
	if err := h.db.QueryRow(c.Context(),
		`SELECT period_days, scope FROM plans WHERE id=$1 AND is_active=true`, req.PlanID).Scan(&period, &scope); err != nil {
		return fiber.NewError(400, "套餐不存在")
	}
	if scope != wantScope {
		return fiber.NewError(400, "套餐类型不匹配")
	}
	if req.PeriodDays > 0 {
		period = req.PeriodDays
	}
	if period <= 0 || period > 3650 {
		return fiber.NewError(400, "订阅天数必须在 1 到 3650 之间")
	}

	tx, err := h.db.Begin(c.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(c.Context())
	if err := orgbilling.GrantSubscription(c.Context(), tx, owner, req.PlanID, period); err != nil {
		return fiber.NewError(500, "开通订阅失败")
	}
	if err := tx.Commit(c.Context()); err != nil {
		return fiber.NewError(500, "开通订阅失败")
	}
	targetType, targetID := "organization", owner.OrgID
	if owner.UserID != "" {
		targetType, targetID = "user", owner.UserID
	}
	writeAdminAudit(c, h.db, "admin_grant_subscription", targetType, targetID, fiber.Map{"plan_id": req.PlanID, "period_days": period})
	return c.JSON(fiber.Map{"ok": true})
}

// AdminRevokeUserSubscription cancels a user's personal subscription.
func (h *PlanHandler) AdminRevokeUserSubscription(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "用户 ID 无效")
	}
	result, err := h.db.Exec(c.Context(),
		`UPDATE subscriptions SET status='cancelled' WHERE user_id=$1 AND status IN ('active','grace')`, id)
	if err != nil {
		return fiber.NewError(500, "取消订阅失败")
	}
	if result.RowsAffected() == 0 {
		return fiber.NewError(404, "未找到有效订阅")
	}
	writeAdminAudit(c, h.db, "admin_revoke_subscription", "user", id, nil)
	return c.JSON(fiber.Map{"ok": true})
}

// AdminListOrgs lists organizations with owner, counts and current
// subscription — the platform admin's record/overview view. Supports
// q (name/owner/org-id search), status (subscription status or "none"),
// and page/per_page pagination.
func (h *PlanHandler) AdminListOrgs(c *fiber.Ctx) error {
	q := strings.TrimSpace(c.Query("q"))
	statusFilter := strings.TrimSpace(c.Query("status"))
	if len([]rune(q)) > 200 {
		return fiber.NewError(400, "搜索条件过长")
	}
	page := c.QueryInt("page", 1)
	if page < 1 {
		page = 1
	}
	perPage := c.QueryInt("per_page", 20)
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}

	where := []string{"1=1"}
	args := []interface{}{}
	if q != "" {
		args = append(args, "%"+q+"%")
		n := len(args)
		where = append(where, fmt.Sprintf("(o.name ILIKE $%d OR ou.username ILIKE $%d OR o.id::text ILIKE $%d)", n, n, n))
	}
	switch statusFilter {
	case "":
	case "active", "grace", "expired", "cancelled":
		args = append(args, statusFilter)
		where = append(where, fmt.Sprintf("COALESCE(s.status,'') = $%d", len(args)))
	case "none":
		where = append(where, "s.status IS NULL")
	default:
		return fiber.NewError(400, "订阅状态筛选无效")
	}

	fromClause := `
		FROM organizations o
		LEFT JOIN users ou ON ou.id = o.owner_user_id
		LEFT JOIN LATERAL (
			SELECT * FROM subscriptions ss WHERE ss.org_id=o.id ORDER BY ss.expires_at DESC LIMIT 1
		) s ON true
		LEFT JOIN plans p ON p.id = s.plan_id
		WHERE ` + strings.Join(where, " AND ")

	var total int
	if err := h.db.QueryRow(context.Background(), `SELECT COUNT(*) `+fromClause, args...).Scan(&total); err != nil {
		return err
	}

	args = append(args, perPage, (page-1)*perPage)
	rows, err := h.db.Query(context.Background(), `
		SELECT o.id::text, o.name, o.status, o.created_at,
		       COALESCE(ou.username, ''),
		       (SELECT COUNT(*) FROM org_members m WHERE m.org_id=o.id),
		       (SELECT COUNT(*) FROM mailboxes mb WHERE mb.organization_id=o.id),
		       (SELECT COUNT(*) FROM domains d WHERE d.organization_id=o.id),
		       COALESCE(s.status, ''), s.expires_at, COALESCE(p.name, '')
		`+fromClause+`
		ORDER BY o.created_at DESC
		LIMIT $`+fmt.Sprint(len(args)-1)+` OFFSET $`+fmt.Sprint(len(args)), args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []fiber.Map{}
	for rows.Next() {
		var id, name, status, owner, subStatus, planName string
		var createdAt time.Time
		var members, mailboxes, domains int
		var expiresAt *time.Time
		if err := rows.Scan(&id, &name, &status, &createdAt, &owner, &members, &mailboxes, &domains, &subStatus, &expiresAt, &planName); err != nil {
			return fiber.NewError(500, "读取组织失败")
		}
		out = append(out, fiber.Map{
			"id": id, "name": name, "status": status, "created_at": createdAt, "owner": owner,
			"members": members, "mailboxes": mailboxes, "domains": domains,
			"subscription_status": subStatus, "subscription_expires_at": expiresAt, "plan_name": planName,
		})
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "读取组织失败")
	}
	return c.JSON(fiber.Map{"items": out, "total": total, "page": page, "per_page": perPage})
}

const subscriptionSelect = `
	SELECT s.id, s.org_id, s.user_id, s.plan_id, s.status, s.started_at, s.expires_at, s.auto_renew, s.cancelled_at, s.created_at,
	       p.id, p.name, p.scope, p.description, p.price_points, p.price_cny_cents, p.period_days,
	       p.max_domains, p.max_mailboxes, p.storage_mb, p.send_per_day, p.is_active, p.sort_order, p.created_at
	FROM subscriptions s JOIN plans p ON p.id=s.plan_id
`

func (h *PlanHandler) scanSubscription(row interface{ Scan(...interface{}) error }) (*models.Subscription, error) {
	var s models.Subscription
	var p models.Plan
	if err := row.Scan(
		&s.ID, &s.OrgID, &s.UserID, &s.PlanID, &s.Status, &s.StartedAt, &s.ExpiresAt, &s.AutoRenew, &s.CancelledAt, &s.CreatedAt,
		&p.ID, &p.Name, &p.Scope, &p.Description, &p.PricePoints, &p.PriceCNYCents, &p.PeriodDays,
		&p.MaxDomains, &p.MaxMailboxes, &p.StorageMB, &p.SendPerDay, &p.IsActive, &p.SortOrder, &p.CreatedAt); err != nil {
		return nil, err
	}
	s.Plan = &p
	return &s, nil
}

type organizationSendUsage struct {
	SentToday int  `json:"sent_today"`
	Limit     int  `json:"limit"`
	Unlimited bool `json:"unlimited"`
	Active    bool `json:"active"`
}

type organizationSubscriptionResponse struct {
	*models.Subscription
	SendUsage organizationSendUsage `json:"send_usage"`
}

// GetSubscription returns the org's current subscription (org managers).
func (h *PlanHandler) GetSubscription(c *fiber.Ctx) error {
	orgID := c.Params("id")
	if err := requireOrgManager(h.db, c, orgID); err != nil {
		return err
	}
	sub, err := h.scanSubscription(h.db.QueryRow(context.Background(),
		subscriptionSelect+` WHERE s.org_id=$1 ORDER BY s.expires_at DESC LIMIT 1`, orgID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return c.JSON(nil)
		}
		return fiber.NewError(500, "读取企业订阅失败")
	}
	limits, err := userquota.ResolveOrganization(context.Background(), h.db, orgID)
	if err != nil {
		return fiber.NewError(500, "读取企业发信配额失败")
	}
	return c.JSON(organizationSubscriptionResponse{
		Subscription: sub,
		SendUsage: organizationSendUsage{
			SentToday: sendpolicy.OrganizationSentToday(context.Background(), h.db, orgID),
			Limit:     limits.SendPerDay, Unlimited: limits.Active && limits.SendPerDay <= 0, Active: limits.Active,
		},
	})
}

// GetMySubscription returns the signed-in user's personal (Pro) subscription,
// or null when they are on the free tier.
func (h *PlanHandler) GetMySubscription(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	sub, err := h.scanSubscription(h.db.QueryRow(context.Background(),
		subscriptionSelect+` WHERE s.user_id=$1 ORDER BY s.expires_at DESC LIMIT 1`, userID))
	if err != nil {
		return c.JSON(nil)
	}
	return c.JSON(sub)
}

// ListMyOrders returns the signed-in user's own plan orders (newest first).
func (h *PlanHandler) ListMyOrders(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	rows, err := h.db.Query(context.Background(), `
		SELECT o.order_id, COALESCE(p.name,''), COALESCE(p.scope,''), COALESCE(p.period_days,0),
		       o.currency, o.provider, o.amount_points, o.amount_cents,
		       o.status, o.created_at, o.paid_at, COALESCE(o.transaction_id,''), COALESCE(g.name,''), o.kind
		FROM orders o
		LEFT JOIN plans p ON p.id=o.plan_id
		LEFT JOIN organizations g ON g.id=o.org_id
		WHERE o.user_id=$1 ORDER BY o.created_at DESC LIMIT 50
	`, userID)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []fiber.Map{}
	for rows.Next() {
		var orderID, planName, scope, currency, provider, status, txID, orgName, kind string
		var points, cents, periodDays int
		var createdAt time.Time
		var paidAt *time.Time
		if err := rows.Scan(&orderID, &planName, &scope, &periodDays, &currency, &provider, &points, &cents,
			&status, &createdAt, &paidAt, &txID, &orgName, &kind); err != nil {
			continue
		}
		out = append(out, fiber.Map{
			"order_id": orderID, "plan_name": planName, "plan_scope": scope, "period_days": periodDays,
			"currency": currency, "provider": provider,
			"amount_points": points, "amount_cents": cents, "status": status,
			"created_at": createdAt, "paid_at": paidAt,
			"transaction_id": txID, "org_name": orgName, "kind": kind,
		})
	}
	return c.JSON(out)
}

// CancelMySubscription turns renewal off. The plan keeps running until it
// expires: the buyer already paid for that time, so nothing is revoked here.
func (h *PlanHandler) CancelMySubscription(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	tag, err := h.db.Exec(context.Background(), `
		UPDATE subscriptions SET auto_renew=false, cancelled_at=COALESCE(cancelled_at, NOW())
		WHERE user_id=$1 AND status IN ('active','grace')`, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(404, "没有可取消的订阅")
	}
	return c.JSON(fiber.Map{"message": "已取消续订，套餐权益保留到期为止"})
}

// ResumeMySubscription undoes CancelMySubscription.
func (h *PlanHandler) ResumeMySubscription(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	tag, err := h.db.Exec(context.Background(), `
		UPDATE subscriptions SET cancelled_at=NULL
		WHERE user_id=$1 AND status IN ('active','grace')`, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(404, "没有可恢复的订阅")
	}
	return c.JSON(fiber.Map{"message": "已恢复续订"})
}

// CancelMyOrder closes an unpaid order the buyer no longer wants, so it stops
// showing up as "waiting for payment" instead of lingering until the reconciler
// times it out.
func (h *PlanHandler) CancelMyOrder(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	orderID := strings.TrimSpace(c.Params("orderId"))
	if orderID == "" {
		return fiber.NewError(400, "缺少订单号")
	}
	tag, err := h.db.Exec(context.Background(),
		`UPDATE orders SET status='cancelled' WHERE order_id=$1 AND user_id=$2 AND status='pending'`,
		orderID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(409, "订单不存在或已无法取消")
	}
	return c.JSON(fiber.Map{"message": "订单已取消"})
}

// PayMyOrder re-initiates payment for one of the signed-in user's own pending
// orders (e.g. they closed the gateway tab without paying), reusing the same
// order_id so the gateways rebuild/redirect rather than double-charging.
func (h *PlanHandler) PayMyOrder(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	orderID := strings.TrimSpace(c.Params("orderId"))
	if orderID == "" {
		return fiber.NewError(400, "缺少订单号")
	}
	var kind, currency, provider string
	var planID *string
	var amountPoints, amountCents int
	err := h.db.QueryRow(context.Background(), `
		SELECT kind, currency, provider, plan_id::text, amount_points, amount_cents
		FROM orders WHERE order_id=$1 AND user_id=$2 AND status='pending'
	`, orderID, userID).Scan(&kind, &currency, &provider, &planID, &amountPoints, &amountCents)
	if err != nil {
		return fiber.NewError(409, "订单不存在或已无法支付")
	}

	subject := "能量充值"
	if kind != "wallet_topup" {
		var planName string
		if planID != nil {
			h.db.QueryRow(context.Background(), `SELECT name FROM plans WHERE id=$1`, *planID).Scan(&planName)
		}
		subject = "个人套餐: " + planName
	}

	switch currency {
	case "points":
		cfg := payment.LoadConfig(c.Context(), h.db)
		if !cfg.Configured() {
			return fiber.NewError(503, "能量支付尚未配置，请联系管理员")
		}
		res, err := cfg.Initiate(c.Context(), orderID, amountPoints, subject)
		if err != nil {
			log.Error().Err(err).Str("order_id", orderID).Msg("failed to retry points payment")
			return fiber.NewError(502, "发起支付失败")
		}
		if res.TransactionID != "" {
			h.db.Exec(context.Background(), `UPDATE orders SET transaction_id=$1 WHERE order_id=$2`, res.TransactionID, orderID)
		}
		return c.JSON(fiber.Map{"payment_url": res.PaymentURL, "currency": "points"})

	case "cny":
		fiat := payment.LoadFiatConfig(c.Context(), h.db)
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
		returnURL := weburl.API("/api/v1/payment/" + provider + "/return")
		if provider == payment.ProviderBepusdt {
			returnURL += "?order_id=" + orderID
		}
		res, err := fiat.Start(c.Context(), payment.FiatCharge{
			Provider:    provider,
			OrderID:     orderID,
			AmountCents: amountCents,
			Subject:     subject,
			NotifyURL:   weburl.API("/api/v1/payment/" + provider + "/notify"),
			ReturnURL:   returnURL,
			ClientIP:    c.IP(),
		})
		if err != nil {
			log.Error().Err(err).Str("order_id", orderID).Str("provider", provider).Msg("failed to retry fiat payment")
			return fiber.NewError(502, "发起支付失败")
		}
		if res.TransactionID != "" {
			h.db.Exec(context.Background(), `UPDATE orders SET transaction_id=$1 WHERE order_id=$2`, res.TransactionID, orderID)
		}
		return c.JSON(fiber.Map{"payment_url": res.PaymentURL, "currency": "cny"})

	default:
		return fiber.NewError(400, "不支持的支付币种")
	}
}

// AdminListOrders lists all orders across all users/orgs for platform admins,
// with optional search/status/kind filters and pagination.
func (h *PlanHandler) AdminListOrders(c *fiber.Ctx) error {
	q := strings.TrimSpace(c.Query("q"))
	statusFilter := strings.TrimSpace(c.Query("status"))
	kindFilter := strings.TrimSpace(c.Query("kind"))
	if len([]rune(q)) > 200 {
		return fiber.NewError(400, "搜索条件过长")
	}
	page := c.QueryInt("page", 1)
	if page < 1 {
		page = 1
	}
	perPage := c.QueryInt("per_page", 20)
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}

	where := []string{"1=1"}
	args := []interface{}{}
	if q != "" {
		args = append(args, "%"+q+"%")
		n := len(args)
		where = append(where, fmt.Sprintf("(o.order_id ILIKE $%d OR u.username ILIKE $%d OR g.name ILIKE $%d OR COALESCE(o.transaction_id,'') ILIKE $%d)", n, n, n, n))
	}
	switch statusFilter {
	case "":
	case "pending", "completed", "cancelled", "failed", "expired":
		args = append(args, statusFilter)
		where = append(where, fmt.Sprintf("o.status = $%d", len(args)))
	default:
		return fiber.NewError(400, "订单状态筛选无效")
	}
	switch kindFilter {
	case "":
	case "plan", "wallet_topup":
		args = append(args, kindFilter)
		where = append(where, fmt.Sprintf("o.kind = $%d", len(args)))
	default:
		return fiber.NewError(400, "订单类型筛选无效")
	}

	fromClause := `
		FROM orders o
		LEFT JOIN plans p ON p.id = o.plan_id
		LEFT JOIN organizations g ON g.id = o.org_id
		LEFT JOIN users u ON u.id = o.user_id
		WHERE ` + strings.Join(where, " AND ")

	var total int
	if err := h.db.QueryRow(context.Background(), `SELECT COUNT(*) `+fromClause, args...).Scan(&total); err != nil {
		return err
	}

	args = append(args, perPage, (page-1)*perPage)
	rows, err := h.db.Query(context.Background(), `
		SELECT o.order_id, o.kind, o.currency, o.provider, o.amount_points, o.amount_cents,
		       o.status, o.created_at, o.paid_at, COALESCE(o.transaction_id,''),
		       COALESCE(p.name,''), COALESCE(g.name,''), COALESCE(u.username,'')
		`+fromClause+`
		ORDER BY o.created_at DESC
		LIMIT $`+fmt.Sprint(len(args)-1)+` OFFSET $`+fmt.Sprint(len(args)), args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []fiber.Map{}
	for rows.Next() {
		var orderID, kind, currency, provider, status, txID, planName, orgName, username string
		var points, cents int
		var createdAt time.Time
		var paidAt *time.Time
		if err := rows.Scan(&orderID, &kind, &currency, &provider, &points, &cents,
			&status, &createdAt, &paidAt, &txID, &planName, &orgName, &username); err != nil {
			return fiber.NewError(500, "读取订单失败")
		}
		out = append(out, fiber.Map{
			"order_id": orderID, "kind": kind, "currency": currency, "provider": provider,
			"amount_points": points, "amount_cents": cents, "status": status,
			"created_at": createdAt, "paid_at": paidAt, "transaction_id": txID,
			"plan_name": planName, "org_name": orgName, "username": username,
		})
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "读取订单失败")
	}
	return c.JSON(fiber.Map{"items": out, "total": total, "page": page, "per_page": perPage})
}

// AdminMarkOrderPaid manually completes an order (常说的"补单") when a buyer
// paid out-of-band and the gateway webhook never arrived. Reuses
// FulfillPaidOrder so it grants the same subscription/wallet credit as a real
// payment would, and is idempotent against already-completed orders.
func (h *PlanHandler) AdminMarkOrderPaid(c *fiber.Ctx) error {
	orderID := strings.TrimSpace(c.Params("orderId"))
	if orderID == "" {
		return fiber.NewError(400, "缺少订单号")
	}
	if len(orderID) > 64 {
		return fiber.NewError(400, "订单号无效")
	}
	var status, txID string
	if err := h.db.QueryRow(context.Background(),
		`SELECT status, COALESCE(transaction_id,'') FROM orders WHERE order_id=$1`, orderID,
	).Scan(&status, &txID); err != nil {
		return fiber.NewError(404, "订单不存在")
	}
	if status == "completed" {
		return fiber.NewError(409, "订单已是已支付状态")
	}
	if status == "cancelled" {
		return fiber.NewError(409, "订单已取消，无法补单")
	}
	if txID == "" {
		txID = "manual-admin"
	}
	if err := orgbilling.FulfillPaidOrder(context.Background(), h.db, orderID, txID); err != nil {
		log.Error().Err(err).Str("order_id", orderID).Msg("failed to fulfill order manually")
		return fiber.NewError(500, "补单失败")
	}
	// order_id ("ord_...") is the human/idempotency key, not the orders.id UUID
	// primary key, so it goes in metadata rather than target_id.
	writeAdminAudit(c, h.db, "admin_mark_order_paid", "order", "", fiber.Map{"order_id": orderID, "transaction_id": txID})
	return c.JSON(fiber.Map{"message": "已手动标记为已支付"})
}
