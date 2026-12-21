package v1

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/storage"
	"github.com/nodemail/backend/internal/userquota"
)

type OrgMailboxHandler struct {
	db *pgxpool.Pool
}

func NewOrgMailboxHandler(db *pgxpool.Pool) *OrgMailboxHandler {
	return &OrgMailboxHandler{db: db}
}

func validMailboxLocalPart(value string) bool {
	if len(value) == 0 || len(value) > 64 || value[0] == '.' || value[len(value)-1] == '.' || strings.Contains(value, "..") {
		return false
	}
	const specials = "!#$%&'*+-/=?^_`{|}~."
	for _, ch := range value {
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || strings.ContainsRune(specials, ch) {
			continue
		}
		return false
	}
	return true
}

// List returns the organization's mailboxes with their assignee.
func (h *OrgMailboxHandler) List(c *fiber.Ctx) error {
	orgID := c.Params("id")
	if _, err := uuid.Parse(orgID); err != nil {
		return fiber.NewError(400, "组织 ID 无效")
	}
	if err := requireOrgManager(h.db, c, orgID); err != nil {
		return err
	}
	rows, err := h.db.Query(context.Background(), `
		SELECT mb.id, mb.address, mb.local_part, COALESCE(mb.display_name,''), mb.user_id,
		       COALESCE(u.username,''), mb.quota_mb, d.domain, COALESCE(d.verification_status,'verified')
		FROM mailboxes mb
		JOIN domains d ON d.id = mb.domain_id
		LEFT JOIN users u ON u.id = mb.user_id
		WHERE mb.organization_id=$1
		ORDER BY mb.address
	`, orgID)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []fiber.Map{}
	for rows.Next() {
		var id, address, localPart, displayName, userID, assignee, domain, domStatus string
		var quota int
		if err := rows.Scan(&id, &address, &localPart, &displayName, &userID, &assignee, &quota, &domain, &domStatus); err != nil {
			continue
		}
		out = append(out, fiber.Map{
			"id": id, "address": address, "local_part": localPart, "display_name": displayName,
			"assignee_user_id": userID, "assignee_username": assignee, "quota_mb": quota, "domain": domain,
		})
	}
	return c.JSON(out)
}

// Create makes a mailbox under one of the organization's verified domains and
// assigns it to a member (defaults to the org owner when unassigned).
func (h *OrgMailboxHandler) Create(c *fiber.Ctx) error {
	orgID := c.Params("id")
	if _, err := uuid.Parse(orgID); err != nil {
		return fiber.NewError(400, "组织 ID 无效")
	}
	if err := requireOrgManager(h.db, c, orgID); err != nil {
		return err
	}

	var req struct {
		LocalPart      string `json:"local_part"`
		DomainID       string `json:"domain_id"`
		DisplayName    string `json:"display_name"`
		AssigneeUserID string `json:"assignee_user_id"`
		QuotaMB        int    `json:"quota_mb"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	localPart := strings.ToLower(strings.TrimSpace(req.LocalPart))
	if !validMailboxLocalPart(localPart) {
		return fiber.NewError(400, "邮箱前缀格式无效")
	}
	if _, err := uuid.Parse(req.DomainID); err != nil {
		return fiber.NewError(400, "域名 ID 无效")
	}
	req.DisplayName = strings.TrimSpace(req.DisplayName)
	if len([]rune(req.DisplayName)) > 200 {
		return fiber.NewError(400, "邮箱显示名过长")
	}
	if req.AssigneeUserID != "" {
		if _, err := uuid.Parse(req.AssigneeUserID); err != nil {
			return fiber.NewError(400, "受派用户 ID 无效")
		}
	}
	if req.QuotaMB < 0 {
		return fiber.NewError(400, "邮箱容量不能为负数")
	}
	// Enterprise mailboxes live on the organization's OWN verified domain, so
	// reserved system prefixes (admin, postmaster, abuse, ...) are not blocked —
	// the org may legitimately want those addresses on its domain.
	ctx := c.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "无法开始创建企业邮箱")
	}
	defer tx.Rollback(ctx)

	quotaCheck, err := userquota.LockAndCheckOrganizationMailboxCreation(ctx, tx, orgID)
	switch {
	case errors.Is(err, userquota.ErrOrganizationPlanInactive):
		return fiber.NewError(403, "该组织没有生效或宽限期内的套餐，无法创建邮箱")
	case errors.Is(err, userquota.ErrOrganizationMailboxQuotaExceeded):
		return fiber.NewError(403, fmt.Sprintf("已达套餐邮箱数量上限 (%d)", quotaCheck.Limit))
	case err != nil:
		return fiber.NewError(500, "无法检查企业邮箱配额")
	}

	// Domain must belong to the org and be verified.
	var domainName, domStatus string
	if err := tx.QueryRow(ctx,
		`SELECT domain, COALESCE(verification_status,'pending') FROM domains WHERE id=$1 AND organization_id=$2`,
		req.DomainID, orgID).Scan(&domainName, &domStatus); err != nil {
		return fiber.NewError(400, "域名不属于该组织")
	}
	if domStatus != "verified" {
		return fiber.NewError(403, "域名尚未验证通过，无法创建邮箱")
	}

	// Assignee defaults to the org owner; otherwise must be an active member.
	assignee := req.AssigneeUserID
	if assignee == "" {
		if err := tx.QueryRow(ctx, `SELECT owner_user_id::text FROM organizations WHERE id=$1`, orgID).Scan(&assignee); err != nil {
			return fiber.NewError(404, "组织不存在")
		}
	} else {
		var ok string
		if err := tx.QueryRow(ctx,
			`SELECT id::text FROM org_members WHERE org_id=$1 AND user_id=$2 AND status='active'`,
			orgID, assignee).Scan(&ok); err != nil {
			return fiber.NewError(400, "受派用户不是该组织的活跃成员")
		}
	}

	quota := req.QuotaMB
	if quota <= 0 {
		quota = quotaCheck.StorageMB
	}
	if quotaCheck.StorageMB >= 0 && quota > quotaCheck.StorageMB {
		return fiber.NewError(400, fmt.Sprintf("邮箱容量不能超过组织套餐容量 (%d MB)", quotaCheck.StorageMB))
	}
	address := fmt.Sprintf("%s@%s", localPart, domainName)

	var id string
	err = tx.QueryRow(ctx, `
		INSERT INTO mailboxes (user_id, domain_id, organization_id, local_part, address, display_name, quota_mb)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id::text
	`, assignee, req.DomainID, orgID, localPart, address, req.DisplayName, quota).Scan(&id)
	if err != nil {
		if strings.Contains(err.Error(), "unique") {
			return fiber.NewError(409, "该地址已被占用")
		}
		return err
	}

	for _, folder := range []string{"INBOX", "Sent", "Drafts", "Junk", "Trash", "Archive"} {
		if _, err := tx.Exec(ctx,
			`INSERT INTO folders (mailbox_id, name) VALUES ($1, $2) ON CONFLICT DO NOTHING`, id, folder); err != nil {
			return fiber.NewError(500, "创建企业邮箱文件夹失败")
		}
	}

	userID := c.Locals("user_id").(string)
	if _, err := tx.Exec(ctx,
		`INSERT INTO audit_logs (user_id, action, target_type, target_id, metadata)
		 VALUES ($1, 'create_org_mailbox', 'mailbox', $2,
		         jsonb_build_object('address', $3::text, 'org', $4::text))`,
		userID, id, address, orgID); err != nil {
		return fiber.NewError(500, "记录企业邮箱操作失败")
	}
	if err := tx.Commit(ctx); err != nil {
		if errors.Is(err, pgx.ErrTxCommitRollback) {
			return fiber.NewError(409, "企业邮箱创建冲突，请重试")
		}
		return fiber.NewError(500, "提交企业邮箱失败")
	}

	return c.Status(201).JSON(fiber.Map{"id": id, "address": address})
}

// Update changes a mailbox's assignee, display name or quota. Org managers only.
func (h *OrgMailboxHandler) Update(c *fiber.Ctx) error {
	orgID := c.Params("id")
	if _, err := uuid.Parse(orgID); err != nil {
		return fiber.NewError(400, "组织 ID 无效")
	}
	if err := requireOrgManager(h.db, c, orgID); err != nil {
		return err
	}
	mbID := c.Params("mbId")
	if _, err := uuid.Parse(mbID); err != nil {
		return fiber.NewError(400, "邮箱 ID 无效")
	}
	var req struct {
		DisplayName    *string `json:"display_name"`
		AssigneeUserID *string `json:"assignee_user_id"`
		QuotaMB        *int    `json:"quota_mb"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if req.DisplayName == nil && req.AssigneeUserID == nil && req.QuotaMB == nil {
		return fiber.NewError(400, "没有需要更新的字段")
	}
	if req.DisplayName != nil {
		trimmed := strings.TrimSpace(*req.DisplayName)
		if len([]rune(trimmed)) > 200 {
			return fiber.NewError(400, "邮箱显示名过长")
		}
		req.DisplayName = &trimmed
	}
	if req.AssigneeUserID != nil {
		*req.AssigneeUserID = strings.TrimSpace(*req.AssigneeUserID)
		if _, err := uuid.Parse(*req.AssigneeUserID); err != nil {
			return fiber.NewError(400, "受派用户 ID 无效")
		}
	}
	if req.QuotaMB != nil && *req.QuotaMB < 0 {
		return fiber.NewError(400, "邮箱容量不能为负数")
	}

	ctx := c.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "更新邮箱失败")
	}
	defer tx.Rollback(ctx)
	var displayName, assignee string
	var quota int
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(display_name,''), user_id::text, quota_mb
		FROM mailboxes WHERE id=$1 AND organization_id=$2 FOR UPDATE
	`, mbID, orgID).Scan(&displayName, &assignee, &quota); err != nil {
		if err == pgx.ErrNoRows {
			return fiber.NewError(404, "邮箱不存在")
		}
		return fiber.NewError(500, "更新邮箱失败")
	}
	if req.DisplayName != nil {
		displayName = *req.DisplayName
	}
	if req.AssigneeUserID != nil {
		var ok string
		if err := tx.QueryRow(ctx,
			`SELECT id::text FROM org_members WHERE org_id=$1 AND user_id=$2 AND status='active'`,
			orgID, *req.AssigneeUserID).Scan(&ok); err != nil {
			return fiber.NewError(400, "受派用户不是该组织的活跃成员")
		}
		assignee = *req.AssigneeUserID
	}
	if req.QuotaMB != nil {
		limits, err := userquota.ResolveOrganization(ctx, tx, orgID)
		if err != nil {
			return fiber.NewError(500, "无法检查组织套餐容量")
		}
		if !limits.Active {
			return fiber.NewError(403, "该组织没有生效或宽限期内的套餐")
		}
		if *req.QuotaMB > limits.StorageMB {
			return fiber.NewError(400, fmt.Sprintf("邮箱容量不能超过组织套餐容量 (%d MB)", limits.StorageMB))
		}
		quota = *req.QuotaMB
	}
	if _, err := tx.Exec(ctx, `
		UPDATE mailboxes SET display_name=$1, user_id=$2, quota_mb=$3, updated_at=NOW()
		WHERE id=$4 AND organization_id=$5
	`, displayName, assignee, quota, mbID, orgID); err != nil {
		return fiber.NewError(500, "更新邮箱失败")
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "更新邮箱失败")
	}
	writeAdminAudit(c, h.db, "update_org_mailbox", "mailbox", mbID, fiber.Map{"organization_id": orgID})
	return c.JSON(fiber.Map{"ok": true})
}

// Delete removes an org mailbox.
func (h *OrgMailboxHandler) Delete(c *fiber.Ctx) error {
	orgID := c.Params("id")
	if _, err := uuid.Parse(orgID); err != nil {
		return fiber.NewError(400, "组织 ID 无效")
	}
	if err := requireOrgManager(h.db, c, orgID); err != nil {
		return err
	}
	mbID := c.Params("mbId")
	if _, err := uuid.Parse(mbID); err != nil {
		return fiber.NewError(400, "邮箱 ID 无效")
	}
	ctx := c.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "删除邮箱失败")
	}
	defer tx.Rollback(ctx)
	if err := userquota.LockOrganization(ctx, tx, orgID); err != nil {
		return fiber.NewError(500, "删除邮箱失败")
	}
	var lockedMailboxID string
	if err := tx.QueryRow(ctx, `
		SELECT id::text FROM mailboxes
		WHERE id=$1 AND organization_id=$2
		FOR UPDATE
	`, mbID, orgID).Scan(&lockedMailboxID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(404, "邮箱不存在")
		}
		return fiber.NewError(500, "删除邮箱失败")
	}
	if err := ensureMailboxReadyForOwnershipChange(ctx, tx, lockedMailboxID); err != nil {
		return err
	}
	paths := []string{}
	rows, err := tx.Query(ctx, `
		SELECT COALESCE(a.storage_path,'') FROM attachments a
		JOIN mails m ON m.id=a.mail_id
		JOIN mailboxes mb ON mb.id=m.mailbox_id
		WHERE mb.id=$1 AND mb.organization_id=$2
	`, mbID, orgID)
	if err != nil {
		return fiber.NewError(500, "删除邮箱失败")
	}
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			rows.Close()
			return fiber.NewError(500, "删除邮箱失败")
		}
		if path != "" {
			paths = append(paths, path)
		}
	}
	rows.Close()
	if rows.Err() != nil {
		return fiber.NewError(500, "删除邮箱失败")
	}
	tag, err := tx.Exec(ctx, `DELETE FROM mailboxes WHERE id=$1 AND organization_id=$2`, mbID, orgID)
	if err != nil {
		return fiber.NewError(500, "删除邮箱失败")
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(404, "邮箱不存在")
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "删除邮箱失败")
	}
	writeAdminAudit(c, h.db, "delete_org_mailbox", "mailbox", mbID, fiber.Map{"organization_id": orgID})
	for _, path := range paths {
		_ = storage.DeleteAttachment(context.Background(), h.db, path)
	}
	return c.JSON(fiber.Map{"ok": true})
}
