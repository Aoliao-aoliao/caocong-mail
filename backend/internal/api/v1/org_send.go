package v1

import (
	"context"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/cryptu"
)

type OrgSendHandler struct {
	db *pgxpool.Pool
}

func NewOrgSendHandler(db *pgxpool.Pool) *OrgSendHandler {
	return &OrgSendHandler{db: db}
}

// GetSendConfig reports whether the organization has its own Resend relay set.
// The API key itself is never returned.
func (h *OrgSendHandler) GetSendConfig(c *fiber.Ctx) error {
	orgID := c.Params("id")
	if err := requireOrgManager(h.db, c, orgID); err != nil {
		return err
	}
	var provider string
	var enabled bool
	err := h.db.QueryRow(context.Background(),
		`SELECT COALESCE(provider, 'smtp'), COALESCE(is_enabled, true) FROM send_channels WHERE organization_id=$1 ORDER BY created_at DESC LIMIT 1`,
		orgID).Scan(&provider, &enabled)
	if err != nil {
		return c.JSON(fiber.Map{"configured": false})
	}
	// Org channels are only ever Resend or SendFlare SMTP relay presets.
	uiProvider := "resend"
	if provider == "sendflare" {
		uiProvider = "sendflare"
	}
	return c.JSON(fiber.Map{"configured": true, "provider": uiProvider, "enabled": enabled})
}

// orgProviderSettings maps a UI provider choice to its authenticated SMTP
// relay settings. The provider column preserves the selected UI preset.
func orgProviderSettings(provider string) (name, channelProvider, host string, port int, username string) {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "sendflare":
		return "SendFlare", "sendflare", "smtp.sendflare.com", 465, "sendflare"
	default:
		return "Resend", "smtp", "smtp.resend.com", 587, "resend"
	}
}

// SetSendConfig stores/updates the organization's own relay (Resend or
// SendFlare) keyed by API key. Outbound mail from this org to Microsoft domains
// then relays through the org's own account.
func (h *OrgSendHandler) SetSendConfig(c *fiber.Ctx) error {
	orgID := c.Params("id")
	if err := requireOrgManager(h.db, c, orgID); err != nil {
		return err
	}
	var req struct {
		APIKey   string `json:"api_key"`
		Provider string `json:"provider"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	key := strings.TrimSpace(req.APIKey)
	if key == "" {
		return fiber.NewError(400, "API Key 必填")
	}
	enc, err := cryptu.EncryptString(key)
	if err != nil {
		return fiber.NewError(500, "加密失败")
	}
	name, chProvider, host, port, username := orgProviderSettings(req.Provider)

	var id string
	if err := h.db.QueryRow(context.Background(),
		`SELECT id::text FROM send_channels WHERE organization_id=$1 LIMIT 1`, orgID).Scan(&id); err == nil {
		if _, err := h.db.Exec(context.Background(),
			`UPDATE send_channels SET name=$3, provider=$4, host=$5, port=$6, username=$7,
			        password=$1, is_enabled=true, disabled_at=NULL, failure_count=0 WHERE id=$2`,
			enc, id, name, chProvider, host, port, username); err != nil {
			return err
		}
	} else {
		if _, err := h.db.Exec(context.Background(),
			`INSERT INTO send_channels (name, provider, host, port, username, password, organization_id, priority, hourly_limit, is_enabled)
			 VALUES ($3, $4, $5, $6, $7, $1, $2, 100, 0, true)`,
			enc, orgID, name, chProvider, host, port, username); err != nil {
			return err
		}
	}
	return c.JSON(fiber.Map{"ok": true})
}

// DeleteSendConfig removes the org's relay; its Microsoft-bound mail then goes
// direct (and will likely be rejected) until reconfigured.
func (h *OrgSendHandler) DeleteSendConfig(c *fiber.Ctx) error {
	orgID := c.Params("id")
	if err := requireOrgManager(h.db, c, orgID); err != nil {
		return err
	}
	if _, err := h.db.Exec(context.Background(), `DELETE FROM send_channels WHERE organization_id=$1`, orgID); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"ok": true})
}
