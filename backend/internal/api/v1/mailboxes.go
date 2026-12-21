package v1

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/energy"
	"github.com/nodemail/backend/internal/mailboxpolicy"
	"github.com/nodemail/backend/internal/sendpolicy"
	"github.com/nodemail/backend/internal/storage"
	"github.com/nodemail/backend/internal/userquota"
	"github.com/rs/zerolog/log"
	"golang.org/x/crypto/bcrypt"

	"github.com/nodemail/backend/internal/models"
)

type MailboxHandler struct{ db *pgxpool.Pool }

func NewMailboxHandler(db *pgxpool.Pool) *MailboxHandler { return &MailboxHandler{db: db} }

func (h *MailboxHandler) ensureOwnership(mailboxID string, userID string) error {
	var ownerID string
	if err := h.db.QueryRow(context.Background(), `SELECT user_id FROM mailboxes WHERE id=$1`, mailboxID).Scan(&ownerID); err != nil {
		return fiber.NewError(404, "mailbox not found")
	}
	if ownerID != userID {
		return fiber.NewError(403, "forbidden")
	}
	return nil
}

func (h *MailboxHandler) List(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	requiresSendApproval := sendpolicy.ApprovalRequired(c.Context(), h.db)
	rows, err := h.db.Query(context.Background(), `
		SELECT m.id, m.user_id, m.local_part, m.address, COALESCE(m.display_name, ''),
		       m.is_catchall, m.is_archived, COALESCE(m.quota_mb, 0), COALESCE(m.forward_to,''), COALESCE(m.protocol_enabled, true), COALESCE(m.receive_enabled, true), COALESCE(m.sort_order, 0), m.created_at, COALESCE(m.updated_at, m.created_at),
		       COALESCE(d.send_disabled, false),
		       COALESCE((SELECT MAX(spr.approved_until) FROM send_permission_requests spr WHERE spr.mailbox_id=m.id AND spr.status='approved' AND spr.approved_until > NOW()), NULL),
		       COUNT(ml.id) as mail_count, COALESCE(SUM(ml.size_bytes),0) as used_bytes,
		       COUNT(ml.id) FILTER (
		         WHERE COALESCE(ml.is_deleted, false) = false
		           AND COALESCE(ml.is_read, false) = false
		           AND COALESCE(ml.is_sent, false) = false
		           AND COALESCE(ml.is_draft, false) = false
		           AND COALESCE(ml.is_archived, false) = false
		           AND COALESCE(ml.is_junk, false) = false
		       ) as unread_count,
		       COALESCE(m.organization_id::text, ''), COALESCE(o.name, ''),
		       (m.user_id <> $1::uuid AND EXISTS(SELECT 1 FROM mailbox_shares ms WHERE ms.mailbox_id=m.id AND ms.shared_with_user_id=$1::uuid AND ms.permission='read'))
		FROM mailboxes m
		LEFT JOIN domains d ON d.id = m.domain_id
		LEFT JOIN organizations o ON o.id = m.organization_id
		LEFT JOIN mails ml ON ml.mailbox_id = m.id AND ml.is_deleted = false
		WHERE m.user_id = $1::uuid
		   OR m.id IN (SELECT mailbox_id FROM mailbox_shares WHERE shared_with_user_id=$1::uuid AND permission='read')
		   OR m.organization_id IN (
		        SELECT org_id FROM org_members
		        WHERE user_id = $1::uuid AND status = 'active' AND role IN ('owner','admin')
		   )
		GROUP BY m.id, d.send_disabled, m.organization_id, o.name
		ORDER BY COALESCE(m.sort_order, 0) ASC, m.created_at ASC
	`, userID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var mailboxes []fiber.Map
	for rows.Next() {
		var mb models.Mailbox
		var sendDisabled bool
		var sendAllowedUntil *time.Time
		var orgID, orgName string
		var sharedReadOnly bool
		if err := rows.Scan(&mb.ID, &mb.UserID, &mb.LocalPart, &mb.Address, &mb.DisplayName,
			&mb.IsCatchall, &mb.IsArchived, &mb.QuotaMB, &mb.ForwardTo, &mb.ProtocolEnabled, &mb.ReceiveEnabled, &mb.SortOrder,
			&mb.CreatedAt, &mb.UpdatedAt, &sendDisabled, &sendAllowedUntil, &mb.MailCount, &mb.UsedBytes, &mb.UnreadCount,
			&orgID, &orgName, &sharedReadOnly); err != nil {
			return fiber.NewError(500, "failed to scan mailbox")
		}
		if sharedReadOnly {
			// A read-only share grants access to mail content, not to the owner's
			// forwarding destination. Do not expose that private configuration in
			// mailbox list responses.
			mb.ForwardTo = ""
			if scope, ok := loadSharedMailboxScope(h.db, mb.ID.String(), userID); ok && (len(scope.AllowedFolders.System) > 0 || len(scope.AllowedFolders.Custom) > 0 || len(scope.AllowedTags) > 0) {
				// Do not leak aggregate counts for messages outside a selective share.
				mb.MailCount, mb.UsedBytes, mb.UnreadCount = 0, 0, 0
			}
		}
		sendAllowed, sendDisabledReason := mailboxSendAvailability(sendDisabled, sendAllowedUntil, requiresSendApproval, sharedReadOnly, time.Now())
		item := fiber.Map{
			"id":                   mb.ID,
			"user_id":              mb.UserID,
			"local_part":           mb.LocalPart,
			"address":              mb.Address,
			"display_name":         mb.DisplayName,
			"is_catchall":          mb.IsCatchall,
			"is_archived":          mb.IsArchived,
			"quota_mb":             mb.QuotaMB,
			"forward_to":           mb.ForwardTo,
			"protocolEnabled":      mb.ProtocolEnabled,
			"receiveEnabled":       mb.ReceiveEnabled,
			"sort_order":           mb.SortOrder,
			"created_at":           mb.CreatedAt,
			"updated_at":           mb.UpdatedAt,
			"mail_count":           mb.MailCount,
			"used_bytes":           mb.UsedBytes,
			"unread_count":         mb.UnreadCount,
			"organization_id":      orgID,
			"organization_name":    orgName,
			"shared_read_only":     sharedReadOnly,
			"send_disabled":        sendDisabled,
			"send_allowed_until":   sendAllowedUntil,
			"send_allowed":         sendAllowed,
			"send_disabled_reason": sendDisabledReason,
		}
		mailboxes = append(mailboxes, item)
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to read mailboxes")
	}
	if mailboxes == nil {
		mailboxes = []fiber.Map{}
	}
	return c.JSON(mailboxes)
}

func mailboxSendAvailability(sendDisabled bool, sendAllowedUntil *time.Time, requiresApproval, sharedReadOnly bool, now time.Time) (bool, string) {
	if sharedReadOnly {
		return false, "共享邮箱为只读权限"
	}
	if sendpolicy.CanSendWithDomainPolicy(sendDisabled, sendAllowedUntil, requiresApproval, now) {
		return true, ""
	}
	return false, sendpolicy.DisabledMessage
}

func (h *MailboxHandler) Check(c *fiber.Ctx) error {
	isAdmin, _ := c.Locals("is_admin").(bool)
	address := strings.ToLower(strings.TrimSpace(c.Query("address")))
	if address == "" {
		return fiber.NewError(400, "address required")
	}
	parts := strings.Split(address, "@")
	if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
		return fiber.NewError(400, "invalid address")
	}
	if !isAdmin && mailboxpolicy.IsReservedLocalPart(parts[0]) {
		return c.JSON(fiber.Map{
			"available": false,
			"reserved":  true,
			"reason":    "reserved local part",
		})
	}

	var exists bool
	if err := h.db.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM mailboxes WHERE lower(address) = $1)`, address).Scan(&exists); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"available": !exists})
}

func (h *MailboxHandler) Create(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	isAdmin, _ := c.Locals("is_admin").(bool)
	var req struct {
		LocalPart   string `json:"local_part"`
		DomainID    string `json:"domain_id"`
		DisplayName string `json:"display_name"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}

	req.LocalPart = strings.ToLower(strings.TrimSpace(req.LocalPart))
	if req.LocalPart == "" {
		return fiber.NewError(400, "local_part required")
	}
	if !isAdmin && mailboxpolicy.IsReservedLocalPart(req.LocalPart) {
		return fiber.NewError(403, "mailbox local part is reserved")
	}

	ctx := context.Background()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// The advisory lock, effective quota resolution, count and INSERT all live
	// in this transaction. Concurrent requests for one user therefore observe
	// each other's committed mailbox before they can pass the same final slot.
	check, err := userquota.LockAndCheckMailboxCreation(ctx, tx, userID)
	switch {
	case errors.Is(err, userquota.ErrMailboxQuotaExceeded):
		return fiber.NewError(403, "到达系统允许的最大邮箱别名数量上限")
	case errors.Is(err, userquota.ErrMailboxCooldown):
		return fiber.NewError(403, fmt.Sprintf("已触发邮箱冷却规则:当前持有 %d 个邮箱,达到阈值 %d", check.Count, check.CooldownThreshold))
	case err != nil:
		return err
	}

	var domainName string
	var domainUUID uuid.UUID
	var allowRegistration bool
	var minLevel int
	if req.DomainID == "" {
		err = tx.QueryRow(ctx, `
			SELECT id, domain, COALESCE(allow_registration, true), COALESCE(min_level, 0)
			FROM domains
			WHERE is_active = true AND organization_id IS NULL
			ORDER BY CASE WHEN lower(trim(trailing '.' FROM btrim(domain))) = lower(trim(trailing '.' FROM btrim(COALESCE((
			             SELECT value #>> '{}' FROM settings WHERE key='default_domain'
			         ), '')))) THEN 0 ELSE 1 END,
			         created_at ASC, id ASC
			LIMIT 1
		`).Scan(&domainUUID, &domainName, &allowRegistration, &minLevel)
	} else {
		domainUUID, err = uuid.Parse(req.DomainID)
		if err != nil {
			return fiber.NewError(400, "domain_id 格式无效")
		}
		err = tx.QueryRow(ctx, `
			SELECT domain, COALESCE(allow_registration, true), COALESCE(min_level, 0)
			FROM domains
			WHERE id = $1 AND is_active=true AND organization_id IS NULL
		`, domainUUID).Scan(&domainName, &allowRegistration, &minLevel)
	}
	if errors.Is(err, pgx.ErrNoRows) || domainName == "" {
		return fiber.NewError(400, "no active domain configured")
	}
	if err != nil {
		return err
	}

	if !isAdmin {
		if !allowRegistration {
			return fiber.NewError(403, "该域名当前不开放注册")
		}
		// Fetch user level for min_level check
		var userLevel int
		if err := tx.QueryRow(ctx, `SELECT COALESCE(level, 0) FROM users WHERE id=$1`, userID).Scan(&userLevel); err != nil {
			return err
		}
		if userLevel < minLevel {
			return fiber.NewError(403, fmt.Sprintf("该域名要求用户等级 %d 及以上，您当前等级为 %d", minLevel, userLevel))
		}
	}

	address := fmt.Sprintf("%s@%s", req.LocalPart, domainName)

	var mb models.Mailbox
	err = tx.QueryRow(ctx, `
		INSERT INTO mailboxes (user_id, domain_id, local_part, address, display_name, sort_order)
		VALUES ($1, $2, $3, $4, $5, (SELECT COALESCE(MAX(sort_order), -1) + 1 FROM mailboxes WHERE user_id = $1))
		RETURNING id, user_id, local_part, address, display_name, is_catchall, is_archived, quota_mb, COALESCE(protocol_enabled, true), COALESCE(receive_enabled, true), COALESCE(sort_order, 0), created_at, updated_at
	`, userID, domainUUID, req.LocalPart, address, req.DisplayName).Scan(
		&mb.ID, &mb.UserID, &mb.LocalPart, &mb.Address, &mb.DisplayName,
		&mb.IsCatchall, &mb.IsArchived, &mb.QuotaMB, &mb.ProtocolEnabled, &mb.ReceiveEnabled, &mb.SortOrder, &mb.CreatedAt, &mb.UpdatedAt,
	)
	if err != nil {
		if strings.Contains(err.Error(), "unique") {
			return fiber.NewError(409, "address already taken")
		}
		return err
	}

	for _, folder := range []string{"INBOX", "Sent", "Drafts", "Junk", "Trash", "Archive"} {
		if _, err := tx.Exec(ctx,
			`INSERT INTO folders (mailbox_id, name) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
			mb.ID, folder); err != nil {
			return err
		}
	}

	auditMetadata, _ := json.Marshal(map[string]string{"address": address})
	if _, err := tx.Exec(ctx,
		`INSERT INTO audit_logs (user_id, action, target_type, target_id, metadata)
		 VALUES ($1, 'create_mailbox', 'mailbox', $2, $3)`,
		userID, mb.ID, string(auditMetadata)); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	return c.Status(201).JSON(mb)
}

func (h *MailboxHandler) Get(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	isAdmin, _ := c.Locals("is_admin").(bool)
	id := c.Params("id")
	if !canReadMailbox(h.db, id, userID, isAdmin) {
		return fiber.NewError(404, "mailbox not found")
	}
	var mb models.Mailbox
	err := h.db.QueryRow(context.Background(), `
		SELECT id, user_id, local_part, address, display_name, is_catchall, is_archived,
		       quota_mb, COALESCE(forward_to,''), COALESCE(protocol_enabled, true), COALESCE(receive_enabled, true), COALESCE(sort_order, 0), created_at, updated_at
		FROM mailboxes WHERE id = $1
	`, id).Scan(
		&mb.ID, &mb.UserID, &mb.LocalPart, &mb.Address, &mb.DisplayName,
		&mb.IsCatchall, &mb.IsArchived, &mb.QuotaMB, &mb.ForwardTo, &mb.ProtocolEnabled, &mb.ReceiveEnabled, &mb.SortOrder,
		&mb.CreatedAt, &mb.UpdatedAt,
	)
	if err != nil {
		return fiber.NewError(404, "mailbox not found")
	}
	if !unrestrictedMailboxAccess(h.db, id, userID, isAdmin) {
		// Shared readers may inspect messages but must not learn the mailbox
		// owner's forwarding destination.
		mb.ForwardTo = ""
	}
	return c.JSON(mb)
}

func (h *MailboxHandler) Update(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id := c.Params("id")
	var req struct {
		DisplayName     string `json:"display_name"`
		ForwardTo       string `json:"forward_to"`
		ProtocolEnabled *bool  `json:"protocolEnabled"`
		ReceiveEnabled  *bool  `json:"receiveEnabled"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	req.DisplayName = strings.TrimSpace(req.DisplayName)
	if len([]rune(req.DisplayName)) > 255 {
		return fiber.NewError(400, "display name too long")
	}
	req.ForwardTo = strings.TrimSpace(req.ForwardTo)
	if len(req.ForwardTo) > 320 {
		return fiber.NewError(400, "forwarding address too long")
	}
	if req.ForwardTo != "" {
		parsed, err := mail.ParseAddress(req.ForwardTo)
		if err != nil || !strings.EqualFold(parsed.Address, req.ForwardTo) {
			return fiber.NewError(400, "invalid forwarding address")
		}
		req.ForwardTo = strings.ToLower(parsed.Address)
	}
	protocolEnabled := true
	receiveEnabled := true
	var mailboxAddress string
	if err := h.db.QueryRow(c.Context(), `SELECT address, COALESCE(protocol_enabled, true), COALESCE(receive_enabled, true) FROM mailboxes WHERE id=$1 AND user_id=$2`, id, userID).Scan(&mailboxAddress, &protocolEnabled, &receiveEnabled); err != nil {
		if err == pgx.ErrNoRows {
			return fiber.NewError(404, "mailbox not found")
		}
		return fiber.NewError(500, "failed to load mailbox")
	}
	if req.ForwardTo != "" && strings.EqualFold(req.ForwardTo, mailboxAddress) {
		return fiber.NewError(400, "mailbox cannot forward to itself")
	}
	if req.ProtocolEnabled != nil {
		protocolEnabled = *req.ProtocolEnabled
	}
	if req.ReceiveEnabled != nil {
		receiveEnabled = *req.ReceiveEnabled
	}
	_, err := h.db.Exec(context.Background(), `
		UPDATE mailboxes SET display_name=$1, forward_to=$2, protocol_enabled=$3, receive_enabled=$4, updated_at=NOW()
		WHERE id=$5 AND user_id=$6
	`, req.DisplayName, req.ForwardTo, protocolEnabled, receiveEnabled, id, userID)
	if err != nil {
		return err
	}
	_, _ = h.db.Exec(context.Background(), `
		INSERT INTO audit_logs (user_id, action, target_type, target_id, metadata)
		VALUES ($1, 'update_mailbox_protocol', 'mailbox', $2, $3)
	`, userID, id, fmt.Sprintf(`{"protocol_enabled":%t,"receive_enabled":%t}`, protocolEnabled, receiveEnabled))
	return c.JSON(fiber.Map{"message": "updated"})
}

// Reorder persists the mailbox order chosen by the owner. Only mailboxes the
// caller owns are touched, so ids of shared/org mailboxes in the payload are
// silently ignored.
func (h *MailboxHandler) Reorder(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if len(req.IDs) == 0 {
		return fiber.NewError(400, "ids required")
	}
	if len(req.IDs) > 1000 {
		return fiber.NewError(400, "too many mailboxes")
	}

	ordered := make([]string, 0, len(req.IDs))
	seen := make(map[string]struct{}, len(req.IDs))
	for _, raw := range req.IDs {
		id, err := uuid.Parse(strings.TrimSpace(raw))
		if err != nil {
			return fiber.NewError(400, "invalid mailbox id")
		}
		key := id.String()
		if _, dup := seen[key]; dup {
			return fiber.NewError(400, "duplicate mailbox id")
		}
		seen[key] = struct{}{}
		ordered = append(ordered, key)
	}

	tag, err := h.db.Exec(context.Background(), `
		UPDATE mailboxes m
		SET sort_order = v.ord
		FROM unnest($1::text[]) WITH ORDINALITY AS v(id, ord)
		WHERE m.id = v.id::uuid AND m.user_id = $2
	`, ordered, userID)
	if err != nil {
		return fiber.NewError(500, "failed to save mailbox order")
	}
	return c.JSON(fiber.Map{"message": "reordered", "updated": tag.RowsAffected()})
}

func (h *MailboxHandler) Delete(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	parsedID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(400, "invalid mailbox id")
	}
	id := parsedID.String()

	ctx := c.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "failed to start mailbox release")
	}
	defer tx.Rollback(ctx)

	if err := userquota.LockUser(ctx, tx, userID); err != nil {
		return fiber.NewError(500, "failed to lock mailbox owner")
	}
	var address string
	if err := tx.QueryRow(ctx, `SELECT address FROM mailboxes WHERE id=$1 AND user_id=$2 AND organization_id IS NULL FOR UPDATE`, id, userID).Scan(&address); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(404, "mailbox not found")
		}
		return fiber.NewError(500, "failed to load mailbox")
	}
	if err := ensureMailboxReadyForOwnershipChange(ctx, tx, id); err != nil {
		return err
	}

	var attachmentPaths []string
	rows, err := tx.Query(ctx, `SELECT COALESCE(storage_path, '') FROM attachments WHERE mail_id IN (SELECT id FROM mails WHERE mailbox_id=$1)`, id)
	if err != nil {
		return fiber.NewError(500, "failed to load mailbox attachments")
	}
	for rows.Next() {
		var storagePath string
		if scanErr := rows.Scan(&storagePath); scanErr != nil {
			rows.Close()
			return fiber.NewError(500, "failed to read mailbox attachments")
		}
		if storagePath != "" {
			attachmentPaths = append(attachmentPaths, storagePath)
		}
	}
	rows.Close()
	if rows.Err() != nil {
		return fiber.NewError(500, "failed to read mailbox attachments")
	}

	// Unfinished transfers are deleted below, so give back the energy their
	// senders paid upfront before the rows disappear.
	refundRows, err := tx.Query(ctx, `
		SELECT from_user_id::text, COALESCE(charged_points, 0)
		FROM mailbox_transfers
		WHERE mailbox_id=$1 AND status IN ('pending', 'accepted') AND COALESCE(charged_points, 0) > 0
	`, id)
	if err != nil {
		return fiber.NewError(500, "failed to load mailbox transfers")
	}
	type transferRefund struct {
		userID string
		amount int
	}
	var refunds []transferRefund
	for refundRows.Next() {
		var r transferRefund
		if scanErr := refundRows.Scan(&r.userID, &r.amount); scanErr != nil {
			refundRows.Close()
			return fiber.NewError(500, "failed to read mailbox transfers")
		}
		refunds = append(refunds, r)
	}
	refundRows.Close()
	if refundRows.Err() != nil {
		return fiber.NewError(500, "failed to read mailbox transfers")
	}
	for _, r := range refunds {
		if err := energy.RefundChecked(ctx, tx, r.userID, r.amount, "邮箱已删除，转让退费"); err != nil {
			return fiber.NewError(500, "failed to refund mailbox transfers")
		}
	}

	cleanupSteps := []struct {
		name  string
		query string
	}{
		{"send logs", `DELETE FROM send_logs WHERE mail_id IN (SELECT id FROM mails WHERE mailbox_id=$1)`},
		{"mail labels", `DELETE FROM mail_labels WHERE mail_id IN (SELECT id FROM mails WHERE mailbox_id=$1)`},
		{"attachments", `DELETE FROM attachments WHERE mail_id IN (SELECT id FROM mails WHERE mailbox_id=$1)`},
		{"blocked mails", `DELETE FROM blocked_mails WHERE mailbox_id=$1`},
		{"auto replies", `DELETE FROM auto_replies WHERE mailbox_id=$1`},
		{"app passwords", `DELETE FROM app_passwords WHERE mailbox_id=$1`},
		{"mailbox shares", `DELETE FROM mailbox_shares WHERE mailbox_id=$1`},
		{"mailbox transfers", `DELETE FROM mailbox_transfers WHERE mailbox_id=$1`},
		{"mail ACL", `DELETE FROM mail_acl WHERE mailbox_id=$1`},
		{"rules", `DELETE FROM rules WHERE mailbox_id=$1`},
		{"signatures", `DELETE FROM signatures WHERE mailbox_id=$1`},
		{"mails", `DELETE FROM mails WHERE mailbox_id=$1`},
		{"folders", `DELETE FROM folders WHERE mailbox_id=$1`},
	}
	for _, step := range cleanupSteps {
		if _, err := tx.Exec(ctx, step.query, id); err != nil {
			log.Error().Err(err).Str("mailbox_id", id).Str("cleanup_step", step.name).Msg("failed to clear mailbox data")
			return fiber.NewError(500, "failed to clear mailbox data")
		}
	}
	tag, err := tx.Exec(ctx, `DELETE FROM mailboxes WHERE id=$1 AND user_id=$2 AND organization_id IS NULL`, id, userID)
	if err != nil {
		return fiber.NewError(500, "failed to release mailbox")
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(404, "mailbox not found")
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_logs (user_id, action, target_type, target_id, metadata)
		VALUES ($1, 'release_mailbox', 'mailbox', $2, $3)
	`, userID, id, marshalJSON(fiber.Map{"address": address, "cleared_data": true})); err != nil {
		return fiber.NewError(500, "failed to record mailbox release")
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "failed to finish mailbox release")
	}
	for _, storagePath := range attachmentPaths {
		_ = storage.DeleteAttachment(context.Background(), h.db, storagePath)
	}
	return c.JSON(fiber.Map{"message": "deleted", "cleared_data": true})
}

func (h *MailboxHandler) Archive(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id := c.Params("id")
	var isArchived bool
	if err := h.db.QueryRow(c.Context(), `SELECT is_archived FROM mailboxes WHERE id=$1 AND user_id=$2`, id, userID).Scan(&isArchived); err != nil {
		if err == pgx.ErrNoRows {
			return fiber.NewError(404, "mailbox not found")
		}
		return fiber.NewError(500, "failed to load mailbox")
	}
	if _, err := h.db.Exec(c.Context(), `UPDATE mailboxes SET is_archived=$1, updated_at=NOW() WHERE id=$2 AND user_id=$3`, !isArchived, id, userID); err != nil {
		return fiber.NewError(500, "failed to update mailbox")
	}
	return c.JSON(fiber.Map{"is_archived": !isArchived})
}

func (h *MailboxHandler) GetStorage(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id := c.Params("id")
	var mbUserID string
	if err := h.db.QueryRow(c.Context(), `SELECT user_id FROM mailboxes WHERE id=$1 AND organization_id IS NULL`, id).Scan(&mbUserID); err != nil {
		if err == pgx.ErrNoRows {
			return fiber.NewError(404, "mailbox not found")
		}
		return fiber.NewError(500, "failed to load mailbox")
	}
	if mbUserID != userID {
		return fiber.NewError(403, "forbidden")
	}
	var usedBytes int64
	var mailCount int64
	var blockedCount int64
	var blockedBytes int64
	if err := h.db.QueryRow(c.Context(), `
		SELECT
			(SELECT COUNT(*) FROM mails WHERE mailbox_id=$1),
			COALESCE((SELECT SUM(size_bytes) FROM mails WHERE mailbox_id=$1),0)
			  + COALESCE((SELECT SUM(a.size_bytes) FROM attachments a JOIN mails m ON m.id=a.mail_id WHERE m.mailbox_id=$1),0)
			  + COALESCE((SELECT SUM(raw_size) FROM blocked_mails WHERE mailbox_id=$1),0)
			  + COALESCE((SELECT SUM(amount_bytes) FROM storage_quota_reservations WHERE mailbox_id=$1 AND expires_at>NOW()),0),
			(SELECT COUNT(*) FROM blocked_mails WHERE mailbox_id=$1),
			COALESCE((SELECT SUM(raw_size) FROM blocked_mails WHERE mailbox_id=$1),0)
	`, id).Scan(&mailCount, &usedBytes, &blockedCount, &blockedBytes); err != nil {
		return fiber.NewError(500, "failed to load mailbox storage")
	}
	return c.JSON(fiber.Map{
		"used_bytes":    usedBytes,
		"mail_count":    mailCount,
		"blocked_count": blockedCount,
		"blocked_bytes": blockedBytes,
	})
}

func (h *MailboxHandler) ListAppPasswords(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	mbID := c.Params("id")
	if err := h.ensureOwnership(mbID, userID); err != nil {
		return err
	}
	rows, err := h.db.Query(context.Background(),
		`SELECT id, mailbox_id, name, last_used_at, created_at FROM app_passwords WHERE mailbox_id=$1 ORDER BY created_at DESC`, mbID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var passwords []models.AppPassword
	for rows.Next() {
		var p models.AppPassword
		rows.Scan(&p.ID, &p.MailboxID, &p.Name, &p.LastUsedAt, &p.CreatedAt)
		passwords = append(passwords, p)
	}
	if passwords == nil {
		passwords = []models.AppPassword{}
	}
	return c.JSON(passwords)
}

func (h *MailboxHandler) CreateAppPassword(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	mbID := c.Params("id")
	if err := h.ensureOwnership(mbID, userID); err != nil {
		return err
	}
	var existingCount int
	if err := h.db.QueryRow(context.Background(), `SELECT COUNT(*) FROM app_passwords WHERE mailbox_id=$1`, mbID).Scan(&existingCount); err != nil {
		return err
	}
	if existingCount >= 10 {
		return fiber.NewError(400, "each mailbox can have at most 10 app passwords")
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	rawPassword := generateAppPassword()
	hash, err := bcrypt.GenerateFromPassword([]byte(rawPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	var p models.AppPassword
	h.db.QueryRow(context.Background(),
		`INSERT INTO app_passwords (mailbox_id, name, password_hash) VALUES ($1,$2,$3) RETURNING id, name, created_at`,
		mbID, req.Name, string(hash)).Scan(&p.ID, &p.Name, &p.CreatedAt)
	metaBytes, _ := json.Marshal(map[string]string{"name": req.Name})
	_, _ = h.db.Exec(context.Background(), `
		INSERT INTO audit_logs (user_id, action, target_type, target_id, metadata)
		VALUES ($1, 'create_app_password', 'mailbox', $2, $3)
	`, userID, mbID, string(metaBytes))
	return c.Status(201).JSON(fiber.Map{"password": rawPassword, "id": p.ID, "name": p.Name})
}

func (h *MailboxHandler) DeleteAppPassword(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	mbID := c.Params("id")
	pwID := c.Params("pwid")
	if err := h.ensureOwnership(mbID, userID); err != nil {
		return err
	}
	h.db.Exec(context.Background(), `DELETE FROM app_passwords WHERE id=$1 AND mailbox_id=$2`, pwID, mbID)
	deleteMetaBytes, _ := json.Marshal(map[string]string{"password_id": pwID})
	_, _ = h.db.Exec(context.Background(), `
		INSERT INTO audit_logs (user_id, action, target_type, target_id, metadata)
		VALUES ($1, 'delete_app_password', 'mailbox', $2, $3)
	`, userID, mbID, string(deleteMetaBytes))
	return c.JSON(fiber.Map{"message": "deleted"})
}

func generateAppPassword() string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789!@#$%"
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return uuid.New().String()
	}
	for i := range buf {
		buf[i] = alphabet[int(buf[i])%len(alphabet)]
	}
	return string(buf)
}

func (h *MailboxHandler) GetAutoReply(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	mbID := c.Params("id")
	if err := h.ensureOwnership(mbID, userID); err != nil {
		return err
	}
	var ar struct {
		IsEnabled  bool       `json:"is_enabled"`
		ReplyScope string     `json:"reply_scope"`
		Subject    string     `json:"subject"`
		Content    string     `json:"content"`
		StartAt    *time.Time `json:"start_at"`
		EndAt      *time.Time `json:"end_at"`
		ReplyOnce  bool       `json:"reply_once"`
	}
	ar.ReplyScope = "all"
	ar.ReplyOnce = true
	h.db.QueryRow(context.Background(),
		`SELECT is_enabled, COALESCE(reply_scope, 'all'), COALESCE(subject, ''), COALESCE(content, ''), start_at, end_at, reply_once FROM auto_replies WHERE mailbox_id=$1`, mbID).
		Scan(&ar.IsEnabled, &ar.ReplyScope, &ar.Subject, &ar.Content, &ar.StartAt, &ar.EndAt, &ar.ReplyOnce)
	if ar.ReplyScope == "" {
		ar.ReplyScope = "all"
	}
	return c.JSON(ar)
}

func (h *MailboxHandler) UpdateAutoReply(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	mbID := c.Params("id")
	if err := h.ensureOwnership(mbID, userID); err != nil {
		return err
	}
	var req struct {
		IsEnabled  bool       `json:"is_enabled"`
		ReplyScope string     `json:"reply_scope"`
		Subject    string     `json:"subject"`
		Content    string     `json:"content"`
		StartAt    *time.Time `json:"start_at"`
		EndAt      *time.Time `json:"end_at"`
		ReplyOnce  bool       `json:"reply_once"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	req.Subject = strings.TrimSpace(req.Subject)
	if req.ReplyScope != "external_only" {
		req.ReplyScope = "all"
	}
	if req.StartAt != nil && req.EndAt != nil && req.EndAt.Before(*req.StartAt) {
		return fiber.NewError(400, "auto reply end time must be after start time")
	}
	if _, err := h.db.Exec(context.Background(), `
		INSERT INTO auto_replies (mailbox_id, is_enabled, reply_scope, subject, content, start_at, end_at, reply_once)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (mailbox_id) DO UPDATE SET
			is_enabled=$2, reply_scope=$3, subject=$4, content=$5, start_at=$6, end_at=$7, reply_once=$8, updated_at=NOW()
	`, mbID, req.IsEnabled, req.ReplyScope, req.Subject, req.Content, req.StartAt, req.EndAt, req.ReplyOnce); err != nil {
		return fiber.NewError(500, "save auto reply failed")
	}
	return c.JSON(fiber.Map{"message": "updated"})
}

func (h *MailboxHandler) DeleteAutoReply(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	mbID := c.Params("id")
	if err := h.ensureOwnership(mbID, userID); err != nil {
		return err
	}
	if _, err := h.db.Exec(context.Background(), `DELETE FROM auto_replies WHERE mailbox_id=$1`, mbID); err != nil {
		return fiber.NewError(500, "delete auto reply failed")
	}
	return c.JSON(fiber.Map{"message": "deleted"})
}

func (h *MailboxHandler) AdminList(c *fiber.Ctx) error {
	q := strings.TrimSpace(c.Query("q", ""))
	if len([]rune(q)) > 200 {
		return fiber.NewError(400, "search query is too long")
	}
	limit := c.QueryInt("limit", 50)
	offset := c.QueryInt("offset", 0)
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	baseWhere := ""
	args := []interface{}{}
	if q != "" {
		baseWhere = " WHERE m.address ILIKE $1 OR u.username ILIKE $1"
		args = append(args, "%"+q+"%")
	}

	countQuery := "SELECT COUNT(*) FROM mailboxes m JOIN users u ON u.id = m.user_id" + baseWhere
	var total int
	if err := h.db.QueryRow(c.Context(), countQuery, args...).Scan(&total); err != nil {
		return fiber.NewError(500, "failed to count mailboxes")
	}

	args = append(args, limit, offset)
	query := `
		SELECT m.id, m.user_id, u.username, m.address, COALESCE(m.display_name, ''), m.local_part,
		       COALESCE(d.domain, split_part(m.address, '@', 2)), m.is_archived, COALESCE(m.forward_to, ''),
		       COALESCE(m.protocol_enabled, true), COALESCE(m.receive_enabled, true), m.created_at,
		       COUNT(ml.id) AS mail_count, COALESCE(SUM(ml.size_bytes), 0) AS used_bytes
		FROM mailboxes m
		JOIN users u ON u.id = m.user_id
		LEFT JOIN domains d ON d.id = m.domain_id
		LEFT JOIN mails ml ON ml.mailbox_id = m.id AND ml.is_deleted = false
	` + baseWhere + `
		GROUP BY m.id, u.username, d.domain
		ORDER BY m.created_at DESC
		LIMIT $` + fmt.Sprint(len(args)-1) + ` OFFSET $` + fmt.Sprint(len(args))

	rows, err := h.db.Query(c.Context(), query, args...)
	if err != nil {
		return fiber.NewError(500, "failed to load mailboxes")
	}
	defer rows.Close()

	result := []fiber.Map{}
	for rows.Next() {
		var id, userID, username, address, displayName, localPart, domain, forwardTo string
		var isArchived, protocolEnabled, receiveEnabled bool
		var createdAt time.Time
		var mailCount, usedBytes int64
		if err := rows.Scan(&id, &userID, &username, &address, &displayName, &localPart, &domain, &isArchived, &forwardTo, &protocolEnabled, &receiveEnabled, &createdAt, &mailCount, &usedBytes); err != nil {
			return fiber.NewError(500, "failed to read mailbox")
		}
		result = append(result, fiber.Map{
			"id":              id,
			"user_id":         userID,
			"username":        username,
			"address":         address,
			"display_name":    displayName,
			"local_part":      localPart,
			"domain":          domain,
			"is_archived":     isArchived,
			"forward_to":      forwardTo,
			"protocolEnabled": protocolEnabled,
			"receiveEnabled":  receiveEnabled,
			"created_at":      createdAt,
			"mail_count":      mailCount,
			"used_bytes":      usedBytes,
		})
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to load mailboxes")
	}

	return c.JSON(fiber.Map{"total": total, "mailboxes": result})
}

func (h *MailboxHandler) AdminUpdate(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid mailbox id")
	}
	var req struct {
		DisplayName     string `json:"display_name"`
		ForwardTo       string `json:"forward_to"`
		ProtocolEnabled *bool  `json:"protocolEnabled"`
		ReceiveEnabled  *bool  `json:"receiveEnabled"`
		IsArchived      *bool  `json:"is_archived"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	req.DisplayName = strings.TrimSpace(req.DisplayName)
	req.ForwardTo = strings.TrimSpace(req.ForwardTo)
	if len([]rune(req.DisplayName)) > 200 || len(req.ForwardTo) > 320 {
		return fiber.NewError(400, "mailbox field is too long")
	}
	if req.ForwardTo != "" {
		parsed, err := mail.ParseAddress(req.ForwardTo)
		if err != nil || !strings.EqualFold(parsed.Address, req.ForwardTo) {
			return fiber.NewError(400, "转发地址格式无效")
		}
		req.ForwardTo = strings.ToLower(parsed.Address)
	}

	var protocolEnabled bool
	var receiveEnabled bool
	var isArchived bool
	var mailboxAddress string
	ctx := c.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "failed to update mailbox")
	}
	defer tx.Rollback(ctx)
	if err := tx.QueryRow(ctx, `SELECT address, COALESCE(protocol_enabled, true), COALESCE(receive_enabled, true), is_archived FROM mailboxes WHERE id=$1 FOR UPDATE`, id).Scan(&mailboxAddress, &protocolEnabled, &receiveEnabled, &isArchived); err != nil {
		if err == pgx.ErrNoRows {
			return fiber.NewError(404, "mailbox not found")
		}
		return fiber.NewError(500, "failed to load mailbox")
	}
	if req.ForwardTo != "" && strings.EqualFold(req.ForwardTo, mailboxAddress) {
		return fiber.NewError(400, "邮箱不能转发给自身")
	}
	if req.ProtocolEnabled != nil {
		protocolEnabled = *req.ProtocolEnabled
	}
	if req.ReceiveEnabled != nil {
		receiveEnabled = *req.ReceiveEnabled
	}
	if req.IsArchived != nil {
		isArchived = *req.IsArchived
	}

	result, err := tx.Exec(ctx, `
		UPDATE mailboxes
		SET display_name=$1, forward_to=$2, protocol_enabled=$3, receive_enabled=$4, is_archived=$5, updated_at=NOW()
		WHERE id=$6
	`, req.DisplayName, req.ForwardTo, protocolEnabled, receiveEnabled, isArchived, id)
	if err != nil {
		return fiber.NewError(500, "failed to update mailbox")
	}
	if result.RowsAffected() == 0 {
		return fiber.NewError(404, "mailbox not found")
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "failed to update mailbox")
	}
	writeAdminAudit(c, h.db, "admin_update_mailbox", "mailbox", id, fiber.Map{
		"protocol_enabled": protocolEnabled, "receive_enabled": receiveEnabled, "is_archived": isArchived,
	})
	return c.JSON(fiber.Map{"message": "updated"})
}
