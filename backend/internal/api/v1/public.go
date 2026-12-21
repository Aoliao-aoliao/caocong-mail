package v1

import (
	"context"
	"io"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/models"
	"github.com/nodemail/backend/internal/payment"
	"github.com/nodemail/backend/internal/storage"
	"github.com/nodemail/backend/internal/turnstile"
)

// PublicHandler serves the unauthenticated endpoints the marketing site and the
// login screen need: published pricing and per-host branding.
type PublicHandler struct {
	db *pgxpool.Pool
}

type orgHostQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func NewPublicHandler(db *pgxpool.Pool) *PublicHandler {
	return &PublicHandler{db: db}
}

const defaultBrandName = "草丛 Mail"

// Pricing publishes the live Free / Pro / Business pricing so the marketing
// site never hardcodes a price. Served with a permissive CORS header because
// the marketing site may live on a different origin.
func (h *PublicHandler) Pricing(c *fiber.Ctx) error {
	ctx := context.Background()
	c.Set("Access-Control-Allow-Origin", "*")
	c.Set("Cache-Control", "public, max-age=60")

	// Free tier = the level-0 quota template, falling back to global defaults.
	freeStorage := getAdminIntSetting(h.db, "default_quota_storage_mb", 60)
	freeMailboxes := getAdminIntSetting(h.db, "default_quota_mailboxes", 25)
	freeSend := getAdminIntSetting(h.db, "default_quota_send_per_day", 50)
	tpl := getQuotaLevelTemplate(h.db, 0)
	if tpl.StorageMB > 0 {
		freeStorage = tpl.StorageMB
	}
	if tpl.Mailboxes > 0 {
		freeMailboxes = tpl.Mailboxes
	}
	if tpl.SendPerDay > 0 {
		freeSend = tpl.SendPerDay
	}

	personal := h.activePlans(ctx, "personal")
	business := h.activePlans(ctx, "business")

	pointsEnabled := payment.LoadConfig(ctx, h.db).Configured()
	fiat := payment.LoadFiatConfig(ctx, h.db)

	return c.JSON(fiber.Map{
		"brand": fiber.Map{
			"name":     getAdminStringSetting(h.db, "brand_name", defaultBrandName),
			"site_url": getAdminStringSetting(h.db, "brand_site_url", ""),
			"logo_url": getAdminStringSetting(h.db, "brand_logo_url", ""),
		},
		"free": fiber.Map{
			"name":         "个人免费",
			"storage_mb":   freeStorage,
			"mailboxes":    freeMailboxes,
			"send_per_day": freeSend,
		},
		"personal": personal,
		"business": business,
		"payment": fiber.Map{
			"points_enabled": pointsEnabled,
			"cny_enabled":    fiat.AnyConfigured(),
			"providers":      fiat.Providers(),
		},
	})
}

func (h *PublicHandler) activePlans(ctx context.Context, scope string) []models.Plan {
	rows, err := h.db.Query(ctx,
		`SELECT `+planCols+` FROM plans WHERE is_active=true AND scope=$1 ORDER BY sort_order, price_points`, scope)
	if err != nil {
		return []models.Plan{}
	}
	defer rows.Close()
	return scanPlans(rows)
}

// Branding resolves the branding for the requesting host. When the host belongs
// to an organization's verified domain, that organization's logo and name are
// returned instead of the platform's, so an enterprise reaching the webmail
// through its own domain sees its own brand.
func (h *PublicHandler) Branding(c *fiber.Ctx) error {
	// This payload contains live registration and Turnstile policy. Serving a
	// cached copy after an admin toggle can leave the browser without the
	// challenge that the backend already requires.
	c.Set("Cache-Control", "no-store")
	host := normalizeHost(c.Query("host", c.Hostname()))

	// The Turnstile site key is public by design; the secret half is never
	// served here. Both auth forms read it from this response, which they
	// already fetch, so enabling the challenge costs no extra round trip.
	tsCfg := turnstile.Load(c.Context(), h.db)
	turnstileSiteKey := ""
	if tsCfg.Active() {
		turnstileSiteKey = tsCfg.SiteKey
	}

	out := fiber.Map{
		"brand_name":                 getAdminStringSetting(h.db, "brand_name", defaultBrandName),
		"logo_url":                   getAdminStringSetting(h.db, "brand_logo_url", ""),
		"primary_color":              "",
		"site_url":                   getAdminStringSetting(h.db, "brand_site_url", ""),
		"is_org":                     false,
		"turnstile_enabled":          tsCfg.Active(),
		"turnstile_site_key":         turnstileSiteKey,
		"registration_enabled":       getAdminBoolSetting(h.db, "registration_enabled", true),
		"email_verification_enabled": getAdminBoolSetting(h.db, "email_verification_enabled", true),
	}

	if host == "" || !getAdminBoolSetting(h.db, "org_branding_enabled", true) {
		return c.JSON(out)
	}

	org, ok := h.orgForHost(host)
	if !ok {
		return c.JSON(out)
	}
	out["is_org"] = true
	out["org_id"] = org.id
	out["org_name"] = org.name
	if org.brandName != "" {
		out["brand_name"] = org.brandName
	} else {
		out["brand_name"] = org.name
	}
	if org.color != "" {
		out["primary_color"] = org.color
	}
	if org.logoKey != "" {
		out["logo_url"] = "/api/v1/public/org-logo/" + org.id + "?v=" + org.logoVersion
	}
	return c.JSON(out)
}

type hostOrg struct {
	id          string
	name        string
	brandName   string
	color       string
	logoKey     string
	logoVersion string
}

// orgForHost finds the organization owning the host's domain. An exact domain
// match wins; otherwise the longest parent domain matches (mail.acme.com →
// acme.com).
func (h *PublicHandler) orgForHost(host string) (hostOrg, bool) {
	return queryOrgForHost(context.Background(), h.db, host)
}

func queryOrgForHost(ctx context.Context, db orgHostQuerier, host string) (hostOrg, bool) {
	var o hostOrg
	err := db.QueryRow(ctx, `
		SELECT o.id::text, o.name, o.brand_name, o.brand_primary_color, o.logo_key,
		       COALESCE(EXTRACT(EPOCH FROM o.logo_updated_at)::bigint, 0)::text
		FROM domains d
		JOIN organizations o ON o.id = d.organization_id
		WHERE d.is_active = true
		  AND d.verification_status = 'verified'
		  AND d.verified_at IS NOT NULL
		  AND o.status IN ('active', 'grace')
		  AND EXISTS (
		      SELECT 1
		      FROM subscriptions s
		      JOIN plans p ON p.id=s.plan_id
		      WHERE s.org_id=o.id
		        AND ((s.status='active' AND s.expires_at > NOW()) OR s.status='grace')
		        AND COALESCE(p.scope, 'business')='business'
		  )
		  AND (d.domain = $1 OR $1 LIKE '%.' || d.domain)
		ORDER BY length(d.domain) DESC
		LIMIT 1
	`, host).Scan(&o.id, &o.name, &o.brandName, &o.color, &o.logoKey, &o.logoVersion)
	if err != nil {
		return hostOrg{}, false
	}
	return o, true
}

// OrgLogo streams an organization's logo. Public on purpose: it is rendered on
// the login screen, before any session exists.
func (h *PublicHandler) OrgLogo(c *fiber.Ctx) error {
	orgID := c.Params("id")
	key, contentType, ok := queryEntitledOrgLogo(context.Background(), h.db, orgID)
	if !ok {
		return fiber.NewError(404, "not found")
	}
	if strings.TrimSpace(key) == "" {
		return fiber.NewError(404, "not found")
	}
	object, err := storage.GetAttachment(c.Context(), h.db, key)
	if err != nil {
		return fiber.NewError(404, "not found")
	}
	defer object.Body.Close()
	if contentType == "" {
		contentType = object.ContentType
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	c.Set("Content-Type", contentType)
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("Cache-Control", "public, max-age=300")
	body, err := io.ReadAll(io.LimitReader(object.Body, maxLogoBytes+1))
	if err != nil {
		return fiber.NewError(500, "read logo failed")
	}
	return c.Send(body)
}

// queryEntitledOrgLogo applies the same entitlement boundary as host branding.
// Keeping it on the object route prevents a previously issued logo URL from
// bypassing a later global disable, plan expiry, or organization suspension.
func queryEntitledOrgLogo(ctx context.Context, db orgHostQuerier, orgID string) (string, string, bool) {
	var key, contentType string
	err := db.QueryRow(ctx, `
		SELECT o.logo_key, o.logo_content_type
		FROM organizations o
		WHERE o.id=$1
		  AND o.status IN ('active', 'grace')
		  AND COALESCE((
		      SELECT CASE lower(trim(both '"' from s.value::text))
		          WHEN 'true' THEN true WHEN '1' THEN true
		          WHEN 'false' THEN false WHEN '0' THEN false
		          ELSE true
		      END
		      FROM settings s WHERE s.key='org_branding_enabled'
		  ), true)
		  AND EXISTS (
		      SELECT 1
		      FROM subscriptions sub
		      JOIN plans p ON p.id=sub.plan_id
		      WHERE sub.org_id=o.id
		        AND ((sub.status='active' AND sub.expires_at > NOW()) OR sub.status='grace')
		        AND COALESCE(p.scope, 'business')='business'
		  )
	`, orgID).Scan(&key, &contentType)
	if err != nil || strings.TrimSpace(key) == "" {
		return "", "", false
	}
	return key, contentType, true
}

// normalizeHost lowercases a Host header and strips the port and trailing dot.
func normalizeHost(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	if i := strings.LastIndex(host, ":"); i > -1 && !strings.Contains(host[i:], "]") {
		host = host[:i]
	}
	return strings.Trim(host, ".")
}
