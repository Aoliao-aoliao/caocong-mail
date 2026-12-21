package v1

import (
	"context"
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/storage"
	"github.com/rs/zerolog/log"
)

// maxLogoBytes caps an uploaded logo. Logos are inlined on the login screen, so
// they must stay small.
const maxLogoBytes = 512 * 1024

// allowedLogoTypes are the image formats a browser can render inline.
var allowedLogoTypes = map[string]bool{
	"image/png":  true,
	"image/jpeg": true,
	"image/webp": true,
	"image/gif":  true,
}

// OrgBrandingHandler manages an organization's own logo and brand name, shown
// when its members reach the webmail through one of the org's domains.
type OrgBrandingHandler struct {
	db *pgxpool.Pool
}

type orgBrandingDomainQuerier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func NewOrgBrandingHandler(db *pgxpool.Pool) *OrgBrandingHandler {
	return &OrgBrandingHandler{db: db}
}

// Get returns the org's branding plus the domains it applies to.
func (h *OrgBrandingHandler) Get(c *fiber.Ctx) error {
	orgID := c.Params("id")
	if err := requireOrgManager(h.db, c, orgID); err != nil {
		return err
	}
	var name, brandName, color, logoKey, version string
	if err := h.db.QueryRow(context.Background(), `
		SELECT name, brand_name, brand_primary_color, logo_key,
		       COALESCE(EXTRACT(EPOCH FROM logo_updated_at)::bigint, 0)::text
		FROM organizations WHERE id=$1
	`, orgID).Scan(&name, &brandName, &color, &logoKey, &version); err != nil {
		return fiber.NewError(404, "组织不存在")
	}

	domains, err := listVerifiedOrgBrandingDomains(context.Background(), h.db, orgID)
	if err != nil {
		domains = []string{}
	}

	logoURL := ""
	if logoKey != "" {
		logoURL = "/api/v1/public/org-logo/" + orgID + "?v=" + version
	}
	hasEntitlement := getOrgPlanLimits(h.db, orgID).HasActive
	return c.JSON(fiber.Map{
		"org_name":            name,
		"brand_name":          brandName,
		"brand_primary_color": color,
		"logo_url":            logoURL,
		"domains":             domains,
		"enabled":             getAdminBoolSetting(h.db, "org_branding_enabled", true) && hasEntitlement,
	})
}

func listVerifiedOrgBrandingDomains(ctx context.Context, db orgBrandingDomainQuerier, orgID string) ([]string, error) {
	rows, err := db.Query(ctx, `
		SELECT domain
		FROM domains
		WHERE organization_id=$1
		  AND is_active=true
		  AND verification_status='verified'
		  AND verified_at IS NOT NULL
		ORDER BY domain
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	domains := []string{}
	for rows.Next() {
		var domain string
		if err := rows.Scan(&domain); err != nil {
			return nil, err
		}
		domains = append(domains, domain)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return domains, nil
}

// Update sets the brand name and primary colour.
func (h *OrgBrandingHandler) Update(c *fiber.Ctx) error {
	orgID := c.Params("id")
	if err := requireOrgManager(h.db, c, orgID); err != nil {
		return err
	}
	if !getOrgPlanLimits(h.db, orgID).HasActive {
		return fiber.NewError(403, "该组织没有生效套餐，无法自定义品牌")
	}
	var req struct {
		BrandName         string `json:"brand_name"`
		BrandPrimaryColor string `json:"brand_primary_color"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	name := strings.TrimSpace(req.BrandName)
	if len([]rune(name)) > 64 {
		return fiber.NewError(400, "品牌名称过长")
	}
	color := strings.TrimSpace(req.BrandPrimaryColor)
	if color != "" && !isHexColor(color) {
		return fiber.NewError(400, "主色需要是 #RRGGBB 格式")
	}
	if _, err := h.db.Exec(context.Background(),
		`UPDATE organizations SET brand_name=$1, brand_primary_color=$2, updated_at=NOW() WHERE id=$3`,
		name, color, orgID); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"ok": true})
}

// UploadLogo stores a new logo for the organization, replacing any previous one.
func (h *OrgBrandingHandler) UploadLogo(c *fiber.Ctx) error {
	orgID := c.Params("id")
	if err := requireOrgManager(h.db, c, orgID); err != nil {
		return err
	}
	limits := getOrgPlanLimits(h.db, orgID)
	if !limits.HasActive {
		return fiber.NewError(403, "该组织没有生效套餐，无法自定义品牌")
	}

	header, err := c.FormFile("file")
	if err != nil {
		return fiber.NewError(400, "请选择要上传的图片")
	}
	if header.Size > maxLogoBytes {
		return fiber.NewError(413, "图片不能超过 512KB")
	}
	file, err := header.Open()
	if err != nil {
		return fiber.NewError(400, "读取上传文件失败")
	}
	defer file.Close()
	probe := make([]byte, 512)
	n, err := file.Read(probe)
	if err != nil && n == 0 {
		return fiber.NewError(400, "读取上传文件失败")
	}
	contentType := strings.ToLower(strings.TrimSpace(strings.Split(http.DetectContentType(probe[:n]), ";")[0]))
	if !allowedLogoTypes[contentType] {
		return fiber.NewError(415, "仅支持 PNG / JPEG / WebP / GIF")
	}
	if _, err := file.Seek(0, 0); err != nil {
		return fiber.NewError(400, "读取上传文件失败")
	}

	key, err := storage.PutBrandingAsset(c.Context(), h.db, header.Filename, file, header.Size, contentType)
	if err != nil {
		log.Error().Err(err).Str("organization_id", orgID).Msg("failed to save organization logo")
		return fiber.NewError(500, "保存图片失败")
	}

	var oldKey string
	h.db.QueryRow(context.Background(), `SELECT logo_key FROM organizations WHERE id=$1`, orgID).Scan(&oldKey)
	if _, err := h.db.Exec(context.Background(), `
		UPDATE organizations SET logo_key=$1, logo_content_type=$2, logo_updated_at=NOW(), updated_at=NOW()
		WHERE id=$3
	`, key, contentType, orgID); err != nil {
		_ = storage.DeleteAttachment(c.Context(), h.db, key)
		return err
	}
	if oldKey != "" && oldKey != key {
		_ = storage.DeleteAttachment(c.Context(), h.db, oldKey)
	}

	var version string
	h.db.QueryRow(context.Background(),
		`SELECT COALESCE(EXTRACT(EPOCH FROM logo_updated_at)::bigint, 0)::text FROM organizations WHERE id=$1`, orgID).Scan(&version)
	return c.JSON(fiber.Map{"ok": true, "logo_url": "/api/v1/public/org-logo/" + orgID + "?v=" + version})
}

// DeleteLogo removes the organization's logo.
func (h *OrgBrandingHandler) DeleteLogo(c *fiber.Ctx) error {
	orgID := c.Params("id")
	if err := requireOrgManager(h.db, c, orgID); err != nil {
		return err
	}
	var oldKey string
	h.db.QueryRow(context.Background(), `SELECT logo_key FROM organizations WHERE id=$1`, orgID).Scan(&oldKey)
	if _, err := h.db.Exec(context.Background(), `
		UPDATE organizations SET logo_key='', logo_content_type='', logo_updated_at=NULL, updated_at=NOW()
		WHERE id=$1
	`, orgID); err != nil {
		return err
	}
	if oldKey != "" {
		_ = storage.DeleteAttachment(c.Context(), h.db, oldKey)
	}
	return c.JSON(fiber.Map{"ok": true})
}

func isHexColor(value string) bool {
	if len(value) != 7 || value[0] != '#' {
		return false
	}
	for _, ch := range value[1:] {
		isDigit := ch >= '0' && ch <= '9'
		isHex := (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')
		if !isDigit && !isHex {
			return false
		}
	}
	return true
}
