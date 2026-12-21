package v1

import (
	"context"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/sendpolicy"
)

const maxSendPermissionHours = 168

type SendPermissionHandler struct{ db *pgxpool.Pool }

func NewSendPermissionHandler(db *pgxpool.Pool) *SendPermissionHandler {
	return &SendPermissionHandler{db: db}
}

func (h *SendPermissionHandler) Create(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var req struct {
		MailboxID     string `json:"mailbox_id"`
		Reason        string `json:"reason"`
		DurationHours int    `json:"duration_hours"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	req.MailboxID = strings.TrimSpace(req.MailboxID)
	req.Reason = strings.TrimSpace(req.Reason)
	if req.MailboxID == "" {
		return fiber.NewError(400, "mailbox required")
	}
	if _, err := uuid.Parse(req.MailboxID); err != nil {
		return fiber.NewError(400, "invalid mailbox id")
	}
	if req.Reason == "" {
		req.Reason = "用户未填写申请原因"
	}
	if len([]rune(req.Reason)) > 500 {
		return fiber.NewError(400, "申请原因不能超过 500 个字")
	}
	if req.DurationHours <= 0 || req.DurationHours > maxSendPermissionHours {
		return fiber.NewError(400, "申请时长必须在 1 到 168 小时之间")
	}

	ctx := c.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "failed to create request")
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('send-permission:' || $1, 0))`, req.MailboxID); err != nil {
		return fiber.NewError(500, "failed to create request")
	}

	var mailboxAddress, domainID, domainName string
	var sendDisabled bool
	if err := tx.QueryRow(ctx, `
		SELECT m.address, d.id::text, d.domain, COALESCE(d.send_disabled, false)
		FROM mailboxes m
		JOIN domains d ON d.id=m.domain_id
		WHERE m.id::text=$1 AND m.user_id::text=$2
	`, req.MailboxID, userID).Scan(&mailboxAddress, &domainID, &domainName, &sendDisabled); err != nil {
		return fiber.NewError(404, "mailbox not found")
	}
	if !sendDisabled {
		return fiber.NewError(400, "domain is not disabled for sending")
	}
	var existingStatus string
	var existingUntil *time.Time
	err = tx.QueryRow(ctx, `
		SELECT status, approved_until
		FROM send_permission_requests
		WHERE mailbox_id::text=$1
		  AND (
		    status='pending'
		    OR (status='approved' AND approved_until > NOW())
		  )
		ORDER BY created_at DESC
		LIMIT 1
	`, req.MailboxID).Scan(&existingStatus, &existingUntil)
	if err != nil && err != pgx.ErrNoRows {
		return fiber.NewError(500, "failed to check existing requests")
	}
	if existingStatus == "pending" {
		return fiber.NewError(409, "pending request already exists")
	}
	if existingStatus == "approved" && existingUntil != nil && existingUntil.After(time.Now()) {
		return fiber.NewError(409, "temporary send permission is already active")
	}

	now := time.Now()
	requestedUntil := now.Add(time.Duration(req.DurationHours) * time.Hour)
	status := "pending"
	autoApproved := false
	var approvedUntil any
	var decidedAt any

	var id string
	if err := tx.QueryRow(ctx, `
		INSERT INTO send_permission_requests (
			user_id, mailbox_id, domain_id, reason, duration_hours, status,
			auto_approved, requested_until, approved_until, decided_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id::text
	`, userID, req.MailboxID, domainID, req.Reason, req.DurationHours, status, autoApproved, requestedUntil, approvedUntil, decidedAt).Scan(&id); err != nil {
		return fiber.NewError(500, "failed to create request")
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "failed to create request")
	}

	return c.Status(201).JSON(fiber.Map{
		"id":              id,
		"status":          status,
		"auto_approved":   autoApproved,
		"mailbox":         mailboxAddress,
		"domain":          domainName,
		"requested_until": requestedUntil,
		"approved_until":  approvedUntil,
	})
}

func (h *SendPermissionHandler) Mine(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	rows, err := h.db.Query(context.Background(), `
		SELECT spr.id::text, m.address, d.domain, spr.reason, spr.duration_hours,
		       CASE WHEN spr.status='approved' AND spr.approved_until <= NOW() THEN 'expired' ELSE spr.status END,
		       COALESCE(spr.auto_approved, false), spr.requested_until, spr.approved_until,
		       COALESCE(spr.decision_note, ''), spr.created_at, spr.updated_at
		FROM send_permission_requests spr
		JOIN mailboxes m ON m.id=spr.mailbox_id
		JOIN domains d ON d.id=spr.domain_id
		WHERE spr.user_id::text=$1
		ORDER BY spr.created_at DESC
		LIMIT 50
	`, userID)
	if err != nil {
		return fiber.NewError(500, "failed to list requests")
	}
	defer rows.Close()
	items := []fiber.Map{}
	for rows.Next() {
		var id, address, domain, reason, status, note string
		var duration int
		var auto bool
		var requestedUntil, createdAt, updatedAt time.Time
		var approvedUntil *time.Time
		if err := rows.Scan(&id, &address, &domain, &reason, &duration, &status, &auto, &requestedUntil, &approvedUntil, &note, &createdAt, &updatedAt); err != nil {
			return fiber.NewError(500, "failed to scan request")
		}
		items = append(items, fiber.Map{
			"id":              id,
			"mailbox":         address,
			"domain":          domain,
			"reason":          reason,
			"duration_hours":  duration,
			"status":          status,
			"auto_approved":   auto,
			"requested_until": requestedUntil,
			"approved_until":  approvedUntil,
			"decision_note":   note,
			"created_at":      createdAt,
			"updated_at":      updatedAt,
		})
	}
	return c.JSON(items)
}

func (h *SendPermissionHandler) AdminList(c *fiber.Ctx) error {
	statusFilter := strings.TrimSpace(strings.ToLower(c.Query("status", "")))
	args := []any{}
	where := "1=1"
	if statusFilter != "" && statusFilter != "all" {
		switch statusFilter {
		case "expired":
			where += " AND spr.status='approved' AND spr.approved_until <= NOW()"
		case "approved":
			where += " AND spr.status='approved' AND (spr.approved_until IS NULL OR spr.approved_until > NOW())"
		case "pending", "rejected":
			where += " AND spr.status=$1"
			args = append(args, statusFilter)
		default:
			return fiber.NewError(400, "invalid status")
		}
	}
	rows, err := h.db.Query(context.Background(), `
		SELECT spr.id::text, u.username, m.address, d.domain, spr.reason, spr.duration_hours,
		       CASE WHEN spr.status='approved' AND spr.approved_until <= NOW() THEN 'expired' ELSE spr.status END,
		       COALESCE(spr.auto_approved, false), spr.requested_until, spr.approved_until,
		       COALESCE(admin.username, ''), COALESCE(spr.decision_note, ''), spr.created_at, spr.updated_at
		FROM send_permission_requests spr
		JOIN users u ON u.id=spr.user_id
		JOIN mailboxes m ON m.id=spr.mailbox_id
		JOIN domains d ON d.id=spr.domain_id
		LEFT JOIN users admin ON admin.id=spr.decided_by
		WHERE `+where+`
		ORDER BY spr.created_at DESC
		LIMIT 200
	`, args...)
	if err != nil {
		return fiber.NewError(500, "failed to list requests")
	}
	defer rows.Close()
	items := []fiber.Map{}
	for rows.Next() {
		var id, username, address, domain, reason, status, decidedBy, note string
		var duration int
		var auto bool
		var requestedUntil, createdAt, updatedAt time.Time
		var approvedUntil *time.Time
		if err := rows.Scan(&id, &username, &address, &domain, &reason, &duration, &status, &auto, &requestedUntil, &approvedUntil, &decidedBy, &note, &createdAt, &updatedAt); err != nil {
			return fiber.NewError(500, "failed to scan request")
		}
		items = append(items, fiber.Map{
			"id":              id,
			"username":        username,
			"mailbox":         address,
			"domain":          domain,
			"reason":          reason,
			"duration_hours":  duration,
			"status":          status,
			"auto_approved":   auto,
			"requested_until": requestedUntil,
			"approved_until":  approvedUntil,
			"decided_by":      decidedBy,
			"decision_note":   note,
			"created_at":      createdAt,
			"updated_at":      updatedAt,
		})
	}
	return c.JSON(items)
}

func (h *SendPermissionHandler) AdminDecide(c *fiber.Ctx) error {
	adminID := c.Locals("user_id").(string)
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid request id")
	}
	var req struct {
		Status        string `json:"status"`
		ApprovedHours int    `json:"approved_hours"`
		Note          string `json:"note"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	req.Status = strings.TrimSpace(strings.ToLower(req.Status))
	req.Note = strings.TrimSpace(req.Note)
	if req.Status != "approved" && req.Status != "rejected" {
		return fiber.NewError(400, "invalid status")
	}
	if len([]rune(req.Note)) > 500 {
		return fiber.NewError(400, "note is too long")
	}

	var approvedUntil any
	if req.Status == "approved" {
		if req.ApprovedHours < 0 || req.ApprovedHours > maxSendPermissionHours {
			return fiber.NewError(400, "invalid approved duration")
		}
		if req.ApprovedHours == 0 {
			var duration int
			if err := h.db.QueryRow(c.Context(), `SELECT duration_hours FROM send_permission_requests WHERE id=$1`, id).Scan(&duration); err != nil {
				if err == pgx.ErrNoRows {
					return fiber.NewError(404, "pending request not found")
				}
				return fiber.NewError(500, "failed to load request")
			}
			req.ApprovedHours = duration
		}
		if req.ApprovedHours <= 0 || req.ApprovedHours > maxSendPermissionHours {
			return fiber.NewError(400, "invalid approved duration")
		}
		approvedUntil = time.Now().Add(time.Duration(req.ApprovedHours) * time.Hour)
	}

	tag, err := h.db.Exec(context.Background(), `
		UPDATE send_permission_requests
		SET status=$1, approved_until=$2, decided_by=$3, decided_at=NOW(),
		    decision_note=$4, updated_at=NOW()
		WHERE id::text=$5 AND status='pending'
	`, req.Status, approvedUntil, adminID, req.Note, id)
	if err != nil {
		return fiber.NewError(500, "failed to update request")
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(404, "pending request not found")
	}
	writeAdminAudit(c, h.db, "admin_decide_send_permission", "send_permission_request", id, fiber.Map{
		"status": req.Status, "approved_hours": req.ApprovedHours,
	})
	return c.JSON(fiber.Map{"message": "updated"})
}

func (h *SendPermissionHandler) ensureCanSend(ctx context.Context, userID, mailboxID string) (string, string, error) {
	checkedMailboxID, fromAddr, err := sendpolicy.EnsureCanSend(ctx, h.db, userID, mailboxID)
	if err == sendpolicy.ErrUnauthorized {
		return "", "", fiber.NewError(403, "mailbox not found or unauthorized")
	}
	if err == sendpolicy.ErrSendDisabled {
		return "", "", fiber.NewError(403, sendpolicy.DisabledMessage)
	}
	return checkedMailboxID, fromAddr, err
}
