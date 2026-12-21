package v1

import (
	"encoding/json"
	"fmt"
	"net/mail"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nodemail/backend/internal/mailrule"
	"github.com/nodemail/backend/internal/models"
)

// ─── Rules ───────────────────────────────────────────────────────────────────

type RuleHandler struct{ db *pgxpool.Pool }

func NewRuleHandler(db *pgxpool.Pool) *RuleHandler { return &RuleHandler{db: db} }

func (h *RuleHandler) List(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	rows, err := h.db.Query(c.Context(), `
		SELECT id, user_id, mailbox_id, name, COALESCE(description, ''), priority,
		       conditions, actions, is_enabled, run_count, last_run_at, created_at
		FROM rules WHERE user_id=$1 ORDER BY priority ASC, created_at ASC
	`, userID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var rules []models.Rule
	for rows.Next() {
		var r models.Rule
		var condJSON, actJSON []byte
		if err := rows.Scan(&r.ID, &r.UserID, &r.MailboxID, &r.Name, &r.Description, &r.Priority,
			&condJSON, &actJSON, &r.IsEnabled, &r.RunCount, &r.LastRunAt, &r.CreatedAt); err != nil {
			return fiber.NewError(500, "failed to read rules")
		}
		if err := json.Unmarshal(condJSON, &r.Conditions); err != nil {
			return fiber.NewError(500, "stored rule conditions are invalid")
		}
		if err := json.Unmarshal(actJSON, &r.Actions); err != nil {
			return fiber.NewError(500, "stored rule actions are invalid")
		}
		rules = append(rules, r)
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to load rules")
	}
	if rules == nil {
		rules = []models.Rule{}
	}
	return c.JSON(rules)
}

func (h *RuleHandler) Create(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var r models.Rule
	if err := c.BodyParser(&r); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if err := mailrule.NormalizeAndValidate(&r); err != nil {
		return fiber.NewError(400, err.Error())
	}
	if r.MailboxID != nil {
		var count int
		if err := h.db.QueryRow(c.Context(), `
			SELECT COUNT(*) FROM mailboxes WHERE id=$1 AND user_id=$2
		`, r.MailboxID, userID).Scan(&count); err != nil || count == 0 {
			return fiber.NewError(403, "forbidden")
		}
	}
	if err := h.validateRuleReferences(c, userID, &r); err != nil {
		return err
	}
	condJSON, err := json.Marshal(r.Conditions)
	if err != nil {
		return fiber.NewError(400, "invalid rule conditions")
	}
	actJSON, err := json.Marshal(r.Actions)
	if err != nil {
		return fiber.NewError(400, "invalid rule actions")
	}
	err = h.db.QueryRow(c.Context(), `
		INSERT INTO rules (user_id, mailbox_id, name, description, priority, conditions, actions, is_enabled)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		RETURNING id, created_at
	`, userID, r.MailboxID, r.Name, r.Description, r.Priority, condJSON, actJSON, r.IsEnabled).
		Scan(&r.ID, &r.CreatedAt)
	if err != nil {
		return err
	}
	return c.Status(201).JSON(r)
}

func (h *RuleHandler) Update(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id := c.Params("id")
	var r models.Rule
	if err := c.BodyParser(&r); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid rule id")
	}
	if err := mailrule.NormalizeAndValidate(&r); err != nil {
		return fiber.NewError(400, err.Error())
	}
	if err := h.validateRuleReferences(c, userID, &r); err != nil {
		return err
	}
	condJSON, err := json.Marshal(r.Conditions)
	if err != nil {
		return fiber.NewError(400, "invalid rule conditions")
	}
	actJSON, err := json.Marshal(r.Actions)
	if err != nil {
		return fiber.NewError(400, "invalid rule actions")
	}
	tag, err := h.db.Exec(c.Context(), `
		UPDATE rules SET name=$1, description=$2, priority=$3, conditions=$4, actions=$5, is_enabled=$6, updated_at=NOW()
		WHERE id=$7 AND user_id=$8
	`, r.Name, r.Description, r.Priority, condJSON, actJSON, r.IsEnabled, id, userID)
	if err != nil {
		return fiber.NewError(500, "failed to update rule")
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(404, "rule not found")
	}
	return c.JSON(fiber.Map{"message": "updated"})
}

func (h *RuleHandler) Delete(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid rule id")
	}
	tag, err := h.db.Exec(c.Context(), `DELETE FROM rules WHERE id=$1 AND user_id=$2`, id, userID)
	if err != nil {
		return fiber.NewError(500, "failed to delete rule")
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(404, "rule not found")
	}
	return c.JSON(fiber.Map{"message": "deleted"})
}

func (h *RuleHandler) Toggle(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid rule id")
	}
	var enabled bool
	if err := h.db.QueryRow(c.Context(), `
		UPDATE rules SET is_enabled=NOT is_enabled, updated_at=NOW()
		WHERE id=$1 AND user_id=$2 RETURNING is_enabled
	`, id, userID).Scan(&enabled); err != nil {
		if err == pgx.ErrNoRows {
			return fiber.NewError(404, "rule not found")
		}
		return fiber.NewError(500, "failed to update rule")
	}
	return c.JSON(fiber.Map{"is_enabled": enabled})
}

func (h *RuleHandler) validateRuleReferences(c *fiber.Ctx, userID string, rule *models.Rule) error {
	for _, action := range rule.Actions.Actions {
		switch action.Type {
		case "add_tag":
			var exists bool
			if err := h.db.QueryRow(c.Context(), `SELECT EXISTS(SELECT 1 FROM labels WHERE id=$1 AND user_id=$2)`, action.Value, userID).Scan(&exists); err != nil {
				return fiber.NewError(500, "failed to validate rule label")
			}
			if !exists {
				return fiber.NewError(400, "rule label does not belong to this user")
			}
		case "forward":
			var verified bool
			if err := h.db.QueryRow(c.Context(), `
				SELECT EXISTS(SELECT 1 FROM users WHERE id=$1 AND email_verified AND lower(btrim(email))=lower(btrim($2)))
			`, userID, action.Value).Scan(&verified); err != nil {
				return fiber.NewError(500, "failed to validate forwarding address")
			}
			if !verified {
				return fiber.NewError(400, "forwarding is limited to your verified recovery email")
			}
		}
	}
	return nil
}

// ─── Contacts ────────────────────────────────────────────────────────────────

type ContactHandler struct{ db *pgxpool.Pool }

func NewContactHandler(db *pgxpool.Pool) *ContactHandler { return &ContactHandler{db: db} }

func (h *ContactHandler) List(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	q := strings.TrimSpace(c.Query("q"))
	if len([]rune(q)) > 200 {
		return fiber.NewError(400, "search query is too long")
	}
	sortBy := strings.ToLower(strings.TrimSpace(c.Query("sort", "name")))
	cType := strings.ToLower(strings.TrimSpace(c.Query("type")))
	if cType != "" && cType != "manual" && cType != "sent" && cType != "received" && cType != "auto" && cType != "linked" {
		return fiber.NewError(400, "invalid contact type")
	}
	limit := c.QueryInt("limit", 200)
	if limit < 1 || limit > 200 {
		limit = 200
	}

	query := `SELECT id, user_id, name, email, type, is_blocked, created_at FROM contacts WHERE user_id=$1`
	args := []interface{}{userID}
	argN := 2

	if q != "" {
		query += fmt.Sprintf(` AND (name ILIKE $%d OR email ILIKE $%d)`, argN, argN)
		args = append(args, "%"+q+"%")
		argN++
	}
	if cType != "" {
		query += fmt.Sprintf(` AND type = $%d`, argN)
		args = append(args, cType)
	}
	if sortBy == "email" {
		query += " ORDER BY email ASC"
	} else {
		query += " ORDER BY name ASC"
	}

	query += fmt.Sprintf(" LIMIT $%d", argN)
	args = append(args, limit)
	rows, err := h.db.Query(c.Context(), query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	var contacts []models.Contact
	for rows.Next() {
		var ct models.Contact
		if err := rows.Scan(&ct.ID, &ct.UserID, &ct.Name, &ct.Email, &ct.Type, &ct.IsBlocked, &ct.CreatedAt); err != nil {
			return fiber.NewError(500, "failed to read contacts")
		}
		contacts = append(contacts, ct)
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to load contacts")
	}
	if contacts == nil {
		contacts = []models.Contact{}
	}
	return c.JSON(contacts)
}

func (h *ContactHandler) Create(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var ct models.Contact
	if err := c.BodyParser(&ct); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	name, address, err := normalizeContact(ct.Name, ct.Email)
	if err != nil {
		return fiber.NewError(400, err.Error())
	}
	ct.Name, ct.Email = name, address
	ct.Type = "manual"
	err = h.db.QueryRow(c.Context(), `
		INSERT INTO contacts (user_id, name, email, type) VALUES ($1,$2,$3,$4)
		ON CONFLICT (user_id, email) DO UPDATE SET name=EXCLUDED.name, type='manual'
		RETURNING id, created_at
	`, userID, ct.Name, ct.Email, ct.Type).Scan(&ct.ID, &ct.CreatedAt)
	if err != nil {
		return err
	}
	return c.Status(201).JSON(ct)
}

func (h *ContactHandler) Update(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id := c.Params("id")
	var ct models.Contact
	if err := c.BodyParser(&ct); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid contact id")
	}
	name, address, err := normalizeContact(ct.Name, ct.Email)
	if err != nil {
		return fiber.NewError(400, err.Error())
	}
	tag, err := h.db.Exec(c.Context(), `
		UPDATE contacts SET name=$1, email=$2, type='manual' WHERE id=$3 AND user_id=$4
	`, name, address, id, userID)
	if err != nil {
		return fiber.NewError(409, "a contact with this email already exists")
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(404, "contact not found")
	}
	return c.JSON(fiber.Map{"message": "updated"})
}

func (h *ContactHandler) Delete(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid contact id")
	}
	tag, err := h.db.Exec(c.Context(), `DELETE FROM contacts WHERE id=$1 AND user_id=$2`, id, userID)
	if err != nil {
		return fiber.NewError(500, "failed to delete contact")
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(404, "contact not found")
	}
	return c.JSON(fiber.Map{"message": "deleted"})
}

func (h *ContactHandler) GetACL(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	rows, err := h.db.Query(c.Context(),
		`SELECT id, type, pattern, created_at FROM mail_acl WHERE user_id=$1 ORDER BY created_at DESC`, userID)
	if err != nil {
		return fiber.NewError(500, "failed to load mail access list")
	}
	defer rows.Close()
	var acl []fiber.Map
	for rows.Next() {
		var id, typ, pattern, created string
		if err := rows.Scan(&id, &typ, &pattern, &created); err != nil {
			return fiber.NewError(500, "failed to read mail access list")
		}
		acl = append(acl, fiber.Map{"id": id, "type": typ, "pattern": pattern, "created_at": created})
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to load mail access list")
	}
	if acl == nil {
		acl = []fiber.Map{}
	}
	return c.JSON(acl)
}

func (h *ContactHandler) AddACL(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var req struct {
		Type    string `json:"type"`
		Pattern string `json:"pattern"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	req.Type = strings.ToLower(strings.TrimSpace(req.Type))
	if req.Type != "allow" && req.Type != "block" {
		return fiber.NewError(400, "mail access-list type must be allow or block")
	}
	pattern, err := normalizeMailACLPattern(req.Pattern)
	if err != nil {
		return fiber.NewError(400, err.Error())
	}
	req.Pattern = pattern
	var id string
	err = h.db.QueryRow(c.Context(), `
		INSERT INTO mail_acl (user_id, type, pattern)
		SELECT $1,$2,$3 WHERE NOT EXISTS (
			SELECT 1 FROM mail_acl WHERE user_id=$1 AND mailbox_id IS NULL AND type=$2 AND lower(pattern)=lower($3)
		)
		RETURNING id
	`, userID, req.Type, req.Pattern).Scan(&id)
	if err != nil {
		if err == pgx.ErrNoRows {
			return fiber.NewError(409, "this entry already exists")
		}
		return fiber.NewError(500, "failed to add mail access-list entry")
	}
	return c.Status(201).JSON(fiber.Map{"id": id})
}

func (h *ContactHandler) DeleteACL(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid access-list id")
	}
	tag, err := h.db.Exec(c.Context(), `DELETE FROM mail_acl WHERE id=$1 AND user_id=$2`, id, userID)
	if err != nil {
		return fiber.NewError(500, "failed to delete mail access-list entry")
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(404, "mail access-list entry not found")
	}
	return c.JSON(fiber.Map{"message": "deleted"})
}

func normalizeContact(name, rawAddress string) (string, string, error) {
	name = strings.TrimSpace(name)
	if len([]rune(name)) > 255 {
		return "", "", fmt.Errorf("contact name is too long")
	}
	rawAddress = strings.TrimSpace(rawAddress)
	parsed, err := mail.ParseAddress(rawAddress)
	if err != nil || !strings.EqualFold(parsed.Address, rawAddress) || len(rawAddress) > 320 {
		return "", "", fmt.Errorf("invalid contact email")
	}
	return name, strings.ToLower(parsed.Address), nil
}

func normalizeMailACLPattern(raw string) (string, error) {
	pattern := strings.ToLower(strings.TrimSpace(raw))
	if pattern == "" || len(pattern) > 320 || strings.ContainsAny(pattern, "\r\n\t ") {
		return "", fmt.Errorf("invalid email or domain pattern")
	}
	if strings.Contains(pattern, "@") && !strings.HasPrefix(pattern, "@") {
		parsed, err := mail.ParseAddress(pattern)
		if err != nil || !strings.EqualFold(parsed.Address, pattern) {
			return "", fmt.Errorf("invalid email pattern")
		}
		return strings.ToLower(parsed.Address), nil
	}
	domain := strings.TrimPrefix(strings.TrimPrefix(pattern, "*."), "@")
	if domain == "" || strings.Contains(domain, "@") || strings.HasPrefix(domain, ".") || strings.HasSuffix(domain, ".") {
		return "", fmt.Errorf("invalid domain pattern")
	}
	parsed, err := mail.ParseAddress("check@" + domain)
	if err != nil || !strings.EqualFold(parsed.Address, "check@"+domain) {
		return "", fmt.Errorf("invalid domain pattern")
	}
	return pattern, nil
}
