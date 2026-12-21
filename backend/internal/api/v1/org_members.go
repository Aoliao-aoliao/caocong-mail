package v1

import (
	"context"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/models"
)

type OrgMemberHandler struct {
	db *pgxpool.Pool
}

func NewOrgMemberHandler(db *pgxpool.Pool) *OrgMemberHandler {
	return &OrgMemberHandler{db: db}
}

// List returns the organization roster. Org managers only.
func (h *OrgMemberHandler) List(c *fiber.Ctx) error {
	orgID := c.Params("id")
	if _, err := uuid.Parse(orgID); err != nil {
		return fiber.NewError(400, "组织 ID 无效")
	}
	if err := requireOrgManager(h.db, c, orgID); err != nil {
		return err
	}
	rows, err := h.db.Query(context.Background(), `
		SELECT id, org_id, user_id, nodeloc_username, role, status, invited_at, activated_at
		FROM org_members WHERE org_id=$1 ORDER BY invited_at ASC
	`, orgID)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []models.OrgMember{}
	for rows.Next() {
		var m models.OrgMember
		if err := rows.Scan(&m.ID, &m.OrgID, &m.UserID, &m.NodelocUsername, &m.Role, &m.Status, &m.InvitedAt, &m.ActivatedAt); err != nil {
			continue
		}
		out = append(out, m)
	}
	return c.JSON(out)
}

// Invite adds a member by NodeLoc username. If that user already exists in the
// system the membership is activated immediately; otherwise it stays "invited"
// and activates on their first login (see activateOrgMemberships).
func (h *OrgMemberHandler) Invite(c *fiber.Ctx) error {
	orgID := c.Params("id")
	if _, err := uuid.Parse(orgID); err != nil {
		return fiber.NewError(400, "组织 ID 无效")
	}
	if err := requireOrgManager(h.db, c, orgID); err != nil {
		return err
	}
	var req struct {
		NodelocUsername string `json:"nodeloc_username"`
		Role            string `json:"role"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	username := strings.ToLower(strings.TrimSpace(req.NodelocUsername))
	if username == "" {
		return fiber.NewError(400, "NodeLoc 用户名必填")
	}
	if len([]rune(username)) > 255 {
		return fiber.NewError(400, "NodeLoc 用户名过长")
	}
	role := strings.TrimSpace(strings.ToLower(req.Role))
	if role == "" {
		role = "member"
	} else if role != "admin" && role != "member" {
		return fiber.NewError(400, "无效角色")
	}

	// Resolve only through a verified NodeLoc OAuth binding. Matching users.username
	// would let a local account register an invited name and steal membership.
	var existingUserID *string
	var uid string
	if err := h.db.QueryRow(context.Background(),
		`SELECT user_id::text FROM oauth_account_bindings
		 WHERE provider='nodeloc' AND lower(external_account_name)=lower($1)
		 LIMIT 1`, username).Scan(&uid); err == nil {
		existingUserID = &uid
	}

	status := "invited"
	var activatedAt *time.Time
	if existingUserID != nil {
		status = "active"
		now := time.Now()
		activatedAt = &now
	}

	ctx := c.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// Serialize case-insensitive invites for this organization. The historical
	// unique constraint is case-sensitive, so it cannot prevent Alice/alice races.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1 || ':' || lower($2)))`, orgID, username); err != nil {
		return err
	}
	var existingMemberID, existingRole string
	lookupErr := tx.QueryRow(ctx, `
		SELECT id::text, role FROM org_members
		WHERE org_id=$1 AND (
			lower(nodeloc_username)=lower($2)
			OR ($3::text IS NOT NULL AND user_id=$3::uuid)
		)
		ORDER BY CASE WHEN role='owner' THEN 0 ELSE 1 END
		LIMIT 1 FOR UPDATE
	`, orgID, username, existingUserID).Scan(&existingMemberID, &existingRole)
	if lookupErr != nil && lookupErr != pgx.ErrNoRows {
		return lookupErr
	}
	if lookupErr == nil && existingRole == "owner" {
		return fiber.NewError(409, "组织所有者已经是成员")
	}

	var m models.OrgMember
	if lookupErr == nil {
		err = tx.QueryRow(ctx, `
			UPDATE org_members SET user_id=$1, nodeloc_username=$2, role=$3, status=$4, activated_at=$5
			WHERE id=$6
			RETURNING id, org_id, user_id, nodeloc_username, role, status, invited_at, activated_at
		`, existingUserID, username, role, status, activatedAt, existingMemberID).Scan(
			&m.ID, &m.OrgID, &m.UserID, &m.NodelocUsername, &m.Role, &m.Status, &m.InvitedAt, &m.ActivatedAt)
	} else {
		err = tx.QueryRow(ctx, `
			INSERT INTO org_members (org_id, user_id, nodeloc_username, role, status, activated_at)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id, org_id, user_id, nodeloc_username, role, status, invited_at, activated_at
		`, orgID, existingUserID, username, role, status, activatedAt).Scan(
			&m.ID, &m.OrgID, &m.UserID, &m.NodelocUsername, &m.Role, &m.Status, &m.InvitedAt, &m.ActivatedAt)
	}
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	writeAdminAudit(c, h.db, "invite_org_member", "org_member", m.ID.String(), fiber.Map{
		"organization_id": orgID, "role": role, "nodeloc_username": username,
	})
	return c.Status(201).JSON(m)
}

// UpdateRole changes a member's role. Owner role cannot be set here (use
// transfer-owner). Org managers only.
func (h *OrgMemberHandler) UpdateRole(c *fiber.Ctx) error {
	orgID := c.Params("id")
	if _, err := uuid.Parse(orgID); err != nil {
		return fiber.NewError(400, "组织 ID 无效")
	}
	if err := requireOrgManager(h.db, c, orgID); err != nil {
		return err
	}
	memberID := c.Params("memberId")
	if _, err := uuid.Parse(memberID); err != nil {
		return fiber.NewError(400, "成员 ID 无效")
	}
	var req struct {
		Role   string `json:"role"`
		Status string `json:"status"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	req.Role = strings.TrimSpace(strings.ToLower(req.Role))
	req.Status = strings.TrimSpace(strings.ToLower(req.Status))
	if req.Role == "" && req.Status == "" {
		return fiber.NewError(400, "没有需要更新的字段")
	}
	if req.Role != "" && req.Role != "admin" && req.Role != "member" {
		return fiber.NewError(400, "无效角色")
	}
	if req.Status != "" && req.Status != "invited" && req.Status != "active" && req.Status != "disabled" {
		return fiber.NewError(400, "无效成员状态")
	}
	// Never modify the owner row through this endpoint.
	cmd, err := h.db.Exec(context.Background(), `
		UPDATE org_members SET
			role = COALESCE(NULLIF($1,''), role),
			status = COALESCE(NULLIF($2,''), status)
		WHERE id=$3 AND org_id=$4 AND role <> 'owner'
	`, req.Role, req.Status, memberID, orgID)
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return fiber.NewError(404, "成员不存在或不能修改所有者")
	}
	writeAdminAudit(c, h.db, "update_org_member", "org_member", memberID, fiber.Map{
		"organization_id": orgID, "role": req.Role, "status": req.Status,
	})
	return c.JSON(fiber.Map{"ok": true})
}

// Remove deletes a member from the organization. Their org-owned mailboxes stay
// with the organization for reassignment. Owner cannot be removed.
func (h *OrgMemberHandler) Remove(c *fiber.Ctx) error {
	orgID := c.Params("id")
	if _, err := uuid.Parse(orgID); err != nil {
		return fiber.NewError(400, "组织 ID 无效")
	}
	if err := requireOrgManager(h.db, c, orgID); err != nil {
		return err
	}
	memberID := c.Params("memberId")
	if _, err := uuid.Parse(memberID); err != nil {
		return fiber.NewError(400, "成员 ID 无效")
	}
	cmd, err := h.db.Exec(context.Background(),
		`DELETE FROM org_members WHERE id=$1 AND org_id=$2 AND role <> 'owner'`, memberID, orgID)
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return fiber.NewError(404, "成员不存在或不能删除所有者")
	}
	writeAdminAudit(c, h.db, "remove_org_member", "org_member", memberID, fiber.Map{"organization_id": orgID})
	return c.JSON(fiber.Map{"ok": true})
}
