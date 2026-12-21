package v1

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/models"
	"github.com/nodemail/backend/internal/storage"
	"github.com/nodemail/backend/internal/userquota"
)

type OrgHandler struct {
	db *pgxpool.Pool
}

func NewOrgHandler(db *pgxpool.Pool) *OrgHandler {
	return &OrgHandler{db: db}
}

// orgRoleOf returns the caller's role in an organization ("owner"|"admin"|
// "member") and whether they are an active member. Platform admins are treated
// as "owner" so they can operate any organization.
func orgRoleOf(db *pgxpool.Pool, orgID, userID string, isPlatformAdmin bool) (string, bool) {
	if isPlatformAdmin {
		return "owner", true
	}
	var role, status string
	err := db.QueryRow(context.Background(), `
		SELECT role, status FROM org_members
		WHERE org_id=$1 AND user_id=$2
	`, orgID, userID).Scan(&role, &status)
	if err != nil || status != "active" {
		return "", false
	}
	return role, true
}

// requireOrgManager checks the caller can manage the org (owner or admin).
// Returns a fiber error when not permitted.
func requireOrgManager(db *pgxpool.Pool, c *fiber.Ctx, orgID string) error {
	userID := c.Locals("user_id").(string)
	isAdmin, _ := c.Locals("is_admin").(bool)
	role, ok := orgRoleOf(db, orgID, userID, isAdmin)
	if !ok {
		return fiber.NewError(403, "无权访问该组织")
	}
	if role != "owner" && role != "admin" {
		return fiber.NewError(403, "需要组织管理员权限")
	}
	return nil
}

// canReadMailbox reports whether a user may read a mailbox's mail: they own it,
// they manage its organization (owner/admin), or they are a platform admin.
// Per the enterprise spec, org managers can view their members' mail.
func canReadMailbox(db *pgxpool.Pool, mailboxID, userID string, isPlatformAdmin bool) bool {
	var ok bool
	db.QueryRow(context.Background(), `
		SELECT EXISTS(
			SELECT 1 FROM mailboxes mb WHERE mb.id=$1 AND (
				$3
				OR mb.user_id = $2
				OR mb.organization_id IN (
					SELECT org_id FROM org_members
					WHERE user_id=$2 AND status='active' AND role IN ('owner','admin')
				)
			)
		)
	`, mailboxID, userID, isPlatformAdmin).Scan(&ok)
	if ok {
		return true
	}
	return db.QueryRow(context.Background(), `SELECT EXISTS(
		SELECT 1 FROM mailbox_shares WHERE mailbox_id=$1 AND shared_with_user_id=$2 AND permission='read'
	)`, mailboxID, userID).Scan(&ok) == nil && ok
}

type sharedMailboxScope struct {
	AllowedFolders struct {
		System []string `json:"system"`
		Custom []string `json:"custom"`
	} `json:"allowedFolders"`
	AllowedTags []string `json:"allowedTags"`
}

func unrestrictedMailboxAccess(db *pgxpool.Pool, mailboxID, userID string, isPlatformAdmin bool) bool {
	var ok bool
	_ = db.QueryRow(context.Background(), `SELECT EXISTS(
		SELECT 1 FROM mailboxes mb WHERE mb.id=$1 AND ($3 OR mb.user_id=$2 OR mb.organization_id IN (
			SELECT org_id FROM org_members WHERE user_id=$2 AND status='active' AND role IN ('owner','admin')
		))
	)`, mailboxID, userID, isPlatformAdmin).Scan(&ok)
	return ok
}

func loadSharedMailboxScope(db *pgxpool.Pool, mailboxID, userID string) (sharedMailboxScope, bool) {
	var raw *string
	if err := db.QueryRow(context.Background(), `SELECT label_filter FROM mailbox_shares
		WHERE mailbox_id=$1 AND shared_with_user_id=$2 AND permission='read'`, mailboxID, userID).Scan(&raw); err != nil {
		return sharedMailboxScope{}, false
	}
	var scope sharedMailboxScope
	if raw != nil && strings.TrimSpace(*raw) != "" {
		if err := json.Unmarshal([]byte(*raw), &scope); err != nil {
			return sharedMailboxScope{}, false
		}
	}
	return scope, true
}

func scopeContains(values []string, wanted string) bool {
	canonical := func(value string) string {
		value = strings.ToLower(strings.TrimSpace(value))
		switch value {
		case "archive":
			return "archived"
		case "junk":
			return "spam"
		case "starred":
			return "flagged"
		default:
			return value
		}
	}
	for _, value := range values {
		if canonical(value) == canonical(wanted) {
			return true
		}
	}
	return false
}

func canReadMail(db *pgxpool.Pool, mailID, userID string, isPlatformAdmin bool) bool {
	var mailboxID, systemFolder string
	var folderID *string
	if err := db.QueryRow(context.Background(), `SELECT mailbox_id::text, folder_id::text,
		CASE WHEN is_deleted THEN 'TRASH' WHEN is_draft THEN 'DRAFTS' WHEN is_sent THEN 'SENT'
		WHEN is_junk THEN 'JUNK' WHEN is_archived THEN 'ARCHIVE' WHEN snoozed_until IS NOT NULL THEN 'SNOOZED'
		WHEN is_starred THEN 'STARRED' ELSE 'INBOX' END FROM mails WHERE id=$1`, mailID).Scan(&mailboxID, &folderID, &systemFolder); err != nil {
		return false
	}
	if unrestrictedMailboxAccess(db, mailboxID, userID, isPlatformAdmin) {
		return true
	}
	scope, shared := loadSharedMailboxScope(db, mailboxID, userID)
	if !shared {
		return false
	}
	if len(scope.AllowedFolders.System) == 0 && len(scope.AllowedFolders.Custom) == 0 && len(scope.AllowedTags) == 0 {
		return true
	}
	if scopeContains(scope.AllowedFolders.System, systemFolder) || (folderID != nil && scopeContains(scope.AllowedFolders.Custom, *folderID)) {
		return true
	}
	if len(scope.AllowedTags) > 0 {
		var tagged bool
		_ = db.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM mail_labels WHERE mail_id=$1 AND label_id::text=ANY($2))`, mailID, scope.AllowedTags).Scan(&tagged)
		return tagged
	}
	return false
}

func recordSharedMailRead(db *pgxpool.Pool, mailID, userID string, isPlatformAdmin bool) {
	if isPlatformAdmin {
		return
	}
	_, _ = db.Exec(context.Background(), `INSERT INTO mailbox_share_reads (share_id, mail_id)
		SELECT s.id, $1 FROM mailbox_shares s
		JOIN mails m ON m.mailbox_id=s.mailbox_id
		WHERE m.id=$1 AND s.shared_with_user_id=$2 AND s.permission='read'
		  AND NOT EXISTS(SELECT 1 FROM mailboxes mb WHERE mb.id=m.mailbox_id AND mb.user_id=$2)
		  AND NOT EXISTS(
		    SELECT 1 FROM mailbox_share_reads recent
		    WHERE recent.share_id=s.id AND recent.mail_id=$1
		      AND recent.created_at >= NOW() - INTERVAL '1 minute'
		  )
	`, mailID, userID)
}

func canListMailboxScope(db *pgxpool.Pool, mailboxID, userID string, isPlatformAdmin bool, systemFolder, customFolder, tag string) bool {
	if unrestrictedMailboxAccess(db, mailboxID, userID, isPlatformAdmin) {
		return true
	}
	scope, shared := loadSharedMailboxScope(db, mailboxID, userID)
	if !shared {
		return false
	}
	if len(scope.AllowedFolders.System) == 0 && len(scope.AllowedFolders.Custom) == 0 && len(scope.AllowedTags) == 0 {
		return true
	}
	if tag != "" {
		return scopeContains(scope.AllowedTags, tag)
	}
	if customFolder != "" {
		return scopeContains(scope.AllowedFolders.Custom, customFolder)
	}
	return scopeContains(scope.AllowedFolders.System, systemFolder)
}

// Create makes a new organization owned by the caller. Gated by the admin
// setting org_create_min_level (minimum system quota level required).
func (h *OrgHandler) Create(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	username, _ := c.Locals("username").(string)
	isAdmin, _ := c.Locals("is_admin").(bool)

	var req struct {
		Name string `json:"name"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return fiber.NewError(400, "组织名称必填")
	}
	if len([]rune(req.Name)) > 255 {
		return fiber.NewError(400, "组织名称不能超过 255 个字")
	}

	maxOrganizations := 0
	if !isAdmin {
		minLevel := getAdminIntSetting(h.db, "org_create_min_level", 0)
		var level int
		if err := h.db.QueryRow(c.Context(), `SELECT COALESCE(level,0) FROM users WHERE id=$1`, userID).Scan(&level); err != nil {
			return fiber.NewError(500, "无法检查组织创建权限")
		}
		if level < minLevel {
			return fiber.NewError(403, fmt.Sprintf("创建组织需要等级 %d 及以上，您当前等级为 %d", minLevel, level))
		}
		maxOrganizations = getAdminIntSetting(h.db, "org_max_per_user", 3)
	}

	ctx := c.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if !isAdmin && maxOrganizations > 0 {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('org-create:' || $1, 0))`, userID); err != nil {
			return fiber.NewError(500, "无法检查组织数量")
		}
		var owned int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM organizations WHERE owner_user_id=$1`, userID).Scan(&owned); err != nil {
			return fiber.NewError(500, "无法检查组织数量")
		}
		if owned >= maxOrganizations {
			return fiber.NewError(403, fmt.Sprintf("每个用户最多创建 %d 个组织", maxOrganizations))
		}
	}

	var org models.Organization
	if err := tx.QueryRow(ctx, `
		INSERT INTO organizations (name, owner_user_id) VALUES ($1, $2)
		RETURNING id, name, owner_user_id, status, created_at, updated_at
	`, req.Name, userID).Scan(
		&org.ID, &org.Name, &org.OwnerUserID, &org.Status, &org.CreatedAt, &org.UpdatedAt,
	); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO org_members (org_id, user_id, nodeloc_username, role, status, activated_at)
		VALUES ($1, $2, $3, 'owner', 'active', NOW())
	`, org.ID, userID, username); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	h.db.Exec(context.Background(),
		`INSERT INTO audit_logs (user_id, action, target_type, target_id, metadata)
		 VALUES ($1, 'create_org', 'organization', $2,
		         jsonb_build_object('name', $3::text))`,
		userID, org.ID, org.Name)

	org.Role = "owner"
	return c.Status(201).JSON(org)
}

// List returns the organizations the caller belongs to (active membership).
func (h *OrgHandler) List(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	rows, err := h.db.Query(context.Background(), `
		SELECT o.id, o.name, o.owner_user_id, o.status, o.created_at, o.updated_at, m.role,
		       (SELECT COUNT(*) FROM org_members om WHERE om.org_id=o.id) AS member_count,
		       (SELECT COUNT(*) FROM domains d WHERE d.organization_id=o.id) AS domain_count,
		       (SELECT COUNT(*) FROM mailboxes mb WHERE mb.organization_id=o.id) AS mailbox_count
		FROM organizations o
		JOIN org_members m ON m.org_id=o.id
		WHERE m.user_id=$1 AND m.status='active'
		ORDER BY o.created_at ASC
	`, userID)
	if err != nil {
		return err
	}
	defer rows.Close()

	orgs := []models.Organization{}
	for rows.Next() {
		var o models.Organization
		if err := rows.Scan(&o.ID, &o.Name, &o.OwnerUserID, &o.Status, &o.CreatedAt, &o.UpdatedAt,
			&o.Role, &o.MemberCount, &o.DomainCount, &o.MailboxCount); err != nil {
			continue
		}
		orgs = append(orgs, o)
	}
	return c.JSON(orgs)
}

// Get returns one organization the caller can access.
func (h *OrgHandler) Get(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	isAdmin, _ := c.Locals("is_admin").(bool)
	id := c.Params("id")

	role, ok := orgRoleOf(h.db, id, userID, isAdmin)
	if !ok {
		return fiber.NewError(403, "无权访问该组织")
	}
	var o models.Organization
	err := h.db.QueryRow(context.Background(), `
		SELECT id, name, owner_user_id, status, created_at, updated_at
		FROM organizations WHERE id=$1
	`, id).Scan(&o.ID, &o.Name, &o.OwnerUserID, &o.Status, &o.CreatedAt, &o.UpdatedAt)
	if err != nil {
		return fiber.NewError(404, "组织不存在")
	}
	o.Role = role
	return c.JSON(o)
}

// TransferOwner hands the organization to another active member. Owner only.
func (h *OrgHandler) TransferOwner(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	isAdmin, _ := c.Locals("is_admin").(bool)
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "组织 ID 无效")
	}

	role, ok := orgRoleOf(h.db, id, userID, isAdmin)
	if !ok || (role != "owner" && !isAdmin) {
		return fiber.NewError(403, "仅组织所有者可转移所有权")
	}
	var req struct {
		ToUserID string `json:"to_user_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if _, err := uuid.Parse(req.ToUserID); err != nil {
		return fiber.NewError(400, "目标用户 ID 无效")
	}

	ctx := c.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var currentOwnerID string
	if err := tx.QueryRow(ctx, `SELECT owner_user_id::text FROM organizations WHERE id=$1 FOR UPDATE`, id).Scan(&currentOwnerID); err != nil {
		return fiber.NewError(404, "组织不存在")
	}
	if !isAdmin && currentOwnerID != userID {
		return fiber.NewError(403, "仅组织所有者可转移所有权")
	}
	if req.ToUserID == currentOwnerID {
		return fiber.NewError(400, "目标用户已经是组织所有者")
	}
	// Target must be an active member of this org. Keep the check inside the
	// transaction so a concurrent removal cannot leave owner_user_id dangling.
	var targetMember string
	if err := tx.QueryRow(ctx,
		`SELECT id::text FROM org_members WHERE org_id=$1 AND user_id=$2 AND status='active' FOR UPDATE`,
		id, req.ToUserID).Scan(&targetMember); err != nil {
		return fiber.NewError(400, "目标用户不是该组织的活跃成员")
	}

	if _, err := tx.Exec(ctx, `UPDATE organizations SET owner_user_id=$1, updated_at=NOW() WHERE id=$2`, req.ToUserID, id); err != nil {
		return err
	}
	// The schema permits only one owner membership. Demote the old owner before
	// promoting the new one, all inside this transaction, so the unique partial
	// index is never violated.
	if _, err := tx.Exec(ctx, `UPDATE org_members SET role='admin' WHERE org_id=$1 AND user_id=$2 AND role='owner'`, id, currentOwnerID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE org_members SET role='owner' WHERE org_id=$1 AND user_id=$2`, id, req.ToUserID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	writeAdminAudit(c, h.db, "transfer_org_owner", "organization", id, fiber.Map{"from_user_id": currentOwnerID, "to_user_id": req.ToUserID})
	return c.JSON(fiber.Map{"ok": true})
}

// Delete disbands an organization. Owner (or platform admin) only.
func (h *OrgHandler) Delete(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	isAdmin, _ := c.Locals("is_admin").(bool)
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "组织 ID 无效")
	}

	role, ok := orgRoleOf(h.db, id, userID, isAdmin)
	if !ok || (role != "owner" && !isAdmin) {
		return fiber.NewError(403, "仅组织所有者可解散组织")
	}
	ctx := c.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := userquota.LockOrganization(ctx, tx, id); err != nil {
		return fiber.NewError(500, "解散组织失败")
	}
	var currentOwnerID string
	if err := tx.QueryRow(ctx, `SELECT owner_user_id::text FROM organizations WHERE id=$1 FOR UPDATE`, id).Scan(&currentOwnerID); err != nil {
		return fiber.NewError(404, "组织不存在")
	}
	if !isAdmin && currentOwnerID != userID {
		return fiber.NewError(403, "仅组织所有者可解散组织")
	}
	mailboxRows, err := tx.Query(ctx, `
		SELECT id::text FROM mailboxes
		WHERE organization_id=$1
		ORDER BY id
		FOR UPDATE
	`, id)
	if err != nil {
		return fiber.NewError(500, "解散组织失败")
	}
	mailboxIDs := []string{}
	for mailboxRows.Next() {
		var mailboxID string
		if err := mailboxRows.Scan(&mailboxID); err != nil {
			mailboxRows.Close()
			return fiber.NewError(500, "解散组织失败")
		}
		mailboxIDs = append(mailboxIDs, mailboxID)
	}
	mailboxRows.Close()
	if err := mailboxRows.Err(); err != nil {
		return fiber.NewError(500, "解散组织失败")
	}
	for _, mailboxID := range mailboxIDs {
		if err := ensureMailboxReadyForOwnershipChange(ctx, tx, mailboxID); err != nil {
			return err
		}
	}
	attachmentPaths := []string{}
	rows, err := tx.Query(ctx, `
		SELECT COALESCE(a.storage_path, '') FROM attachments a
		JOIN mails m ON m.id=a.mail_id
		JOIN mailboxes mb ON mb.id=m.mailbox_id
		WHERE mb.organization_id=$1
	`, id)
	if err != nil {
		return err
	}
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			rows.Close()
			return err
		}
		if path != "" {
			attachmentPaths = append(attachmentPaths, path)
		}
	}
	rows.Close()
	if rows.Err() != nil {
		return rows.Err()
	}
	// Cascades remove members, domains, mailboxes, subscriptions and orders.
	result, err := tx.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return fiber.NewError(404, "组织不存在")
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	h.db.Exec(context.Background(),
		`INSERT INTO audit_logs (user_id, action, target_type, target_id) VALUES ($1, 'delete_org', 'organization', $2)`,
		userID, id)
	for _, path := range attachmentPaths {
		_ = storage.DeleteAttachment(context.Background(), h.db, path)
	}
	return c.JSON(fiber.Map{"ok": true})
}

// activateOrgMemberships links any pending invitations (by NodeLoc username) to
// a user row when they log in. Safe to call on every login.
func activateOrgMemberships(ctx context.Context, db *pgxpool.Pool, userID, username string) {
	if userID == "" {
		return
	}
	// Membership activation is based on the verified provider binding, never on
	// the mutable local username.
	_, _ = db.Exec(ctx, `
		UPDATE org_members
		SET user_id=$1, status='active', activated_at=NOW()
		WHERE lower(nodeloc_username) IN (
			SELECT lower(external_account_name) FROM oauth_account_bindings
			WHERE user_id=$1 AND provider='nodeloc' AND external_account_name IS NOT NULL
		)
		  AND (user_id IS NULL OR status='invited')
	`, userID)
}
