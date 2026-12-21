package v1

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"net"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/dkim"
	"github.com/nodemail/backend/internal/mailhost"
	"github.com/nodemail/backend/internal/storage"
	"github.com/nodemail/backend/internal/userquota"
	"github.com/rs/zerolog/log"
)

type OrgDomainHandler struct {
	db *pgxpool.Pool
}

func NewOrgDomainHandler(db *pgxpool.Pool) *OrgDomainHandler {
	return &OrgDomainHandler{db: db}
}

const domainVerifyPrefix = "_nodemail-verify"

// dnsInstructions builds the DNS records the customer must configure.
func dnsInstructions(mailHost, domainName, token, dkimSelector, dkimValue string) []fiber.Map {
	recs := []fiber.Map{
		{"purpose": "所有权验证", "type": "TXT", "host": domainVerifyPrefix + "." + domainName, "value": token},
		{"purpose": "收信 (MX)", "type": "MX", "host": domainName, "value": mailHost, "priority": 10},
		{"purpose": "SPF", "type": "TXT", "host": domainName, "value": "v=spf1 mx ~all"},
		{"purpose": "DMARC", "type": "TXT", "host": "_dmarc." + domainName, "value": "v=DMARC1; p=none; rua=mailto:dmarc@" + domainName},
	}
	if dkimValue != "" {
		recs = append(recs, fiber.Map{
			"purpose": "DKIM", "type": "TXT",
			"host": dkimSelector + "._domainkey." + domainName, "value": dkimValue,
		})
	}
	return recs
}

// List returns the organization's domains with verification status.
func (h *OrgDomainHandler) List(c *fiber.Ctx) error {
	orgID := c.Params("id")
	if _, err := uuid.Parse(orgID); err != nil {
		return fiber.NewError(400, "组织 ID 无效")
	}
	if err := requireOrgManager(h.db, c, orgID); err != nil {
		return err
	}
	ctx := context.Background()
	mailHost, err := mailhost.Resolve(ctx, h.db)
	if err != nil {
		log.Error().Err(err).Msg("mail server hostname is not configured")
		return fiber.NewError(500, "邮件服务器主机名未正确配置")
	}
	rows, err := h.db.Query(ctx, `
		SELECT id, domain, COALESCE(verification_status,'pending'), COALESCE(verification_token,''),
		       COALESCE(dkim_selector,'default'), COALESCE(dkim_public_key,''), verified_at IS NOT NULL
		FROM domains WHERE organization_id=$1 ORDER BY domain
	`, orgID)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []fiber.Map{}
	for rows.Next() {
		var id, domain, status, token, dkimSelector, dkimPub string
		var verified bool
		if err := rows.Scan(&id, &domain, &status, &token, &dkimSelector, &dkimPub, &verified); err != nil {
			return fiber.NewError(500, "读取组织域名失败")
		}
		dkimValue := ""
		if strings.TrimSpace(dkimPub) != "" {
			dkimValue, _ = dkim.DNSValue(dkimPub)
		}
		out = append(out, fiber.Map{
			"id":                  id,
			"domain":              domain,
			"verification_status": status,
			"verified":            verified,
			"dns":                 dnsInstructions(mailHost, domain, token, dkimSelector, dkimValue),
		})
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "读取组织域名失败")
	}
	return c.JSON(out)
}

// Add registers a new custom domain for the organization, generates its DKIM
// key and an ownership token, and returns the DNS records to configure.
func (h *OrgDomainHandler) Add(c *fiber.Ctx) error {
	orgID := c.Params("id")
	if _, err := uuid.Parse(orgID); err != nil {
		return fiber.NewError(400, "组织 ID 无效")
	}
	if err := requireOrgManager(h.db, c, orgID); err != nil {
		return err
	}

	var req struct {
		Domain string `json:"domain"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	domainName := strings.ToLower(strings.TrimSpace(req.Domain))
	domainName = strings.TrimSuffix(domainName, ".")
	if !mailhost.IsFQDN(domainName) {
		return fiber.NewError(400, "域名格式不正确")
	}
	ctx := c.Context()
	mailHost, err := mailhost.Resolve(ctx, h.db)
	if err != nil {
		log.Error().Err(err).Msg("mail server hostname is not configured")
		return fiber.NewError(500, "邮件服务器主机名未正确配置")
	}

	// Ownership token + DKIM keypair.
	tokenBytes := make([]byte, 16)
	if _, err := rand.Read(tokenBytes); err != nil {
		return fiber.NewError(500, "生成域名验证令牌失败")
	}
	token := "nodemail-verify=" + hex.EncodeToString(tokenBytes)

	privatePEM, publicPEM, dnsValue, err := generateDKIMKey()
	if err != nil {
		return fiber.NewError(500, "生成 DKIM 密钥失败")
	}

	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "添加域名失败")
	}
	defer tx.Rollback(ctx)
	if err := userquota.LockOrganization(ctx, tx, orgID); err != nil {
		return fiber.NewError(500, "检查域名配额失败")
	}
	var maxDomains int
	if err := tx.QueryRow(ctx, `
		SELECT p.max_domains
		FROM subscriptions s
		JOIN plans p ON p.id=s.plan_id
		JOIN organizations o ON o.id=s.org_id
		WHERE s.org_id=$1
		  AND ((s.status='active' AND s.expires_at > NOW()) OR s.status='grace')
		  AND o.status IN ('active','grace')
		  AND COALESCE(p.scope,'business')='business'
		ORDER BY s.expires_at DESC LIMIT 1
	`, orgID).Scan(&maxDomains); err != nil {
		if err == pgx.ErrNoRows {
			return fiber.NewError(403, "该组织没有生效或宽限期内的套餐，无法添加域名")
		}
		return fiber.NewError(500, "检查域名配额失败")
	}
	var domainCount int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM domains WHERE organization_id=$1`, orgID).Scan(&domainCount); err != nil {
		return fiber.NewError(500, "检查域名配额失败")
	}
	if maxDomains <= 0 || domainCount >= maxDomains {
		return fiber.NewError(403, fmt.Sprintf("已达套餐域名数量上限 (%d)", maxDomains))
	}

	var id string
	err = tx.QueryRow(ctx, `
		INSERT INTO domains (domain, mx_host, is_active, organization_id, verification_token, verification_status,
		                     dkim_selector, dkim_private_key, dkim_public_key, dkim_updated_at, allow_registration, min_level)
		VALUES ($1, $2, true, $3, $4, 'pending', 'default', $5, $6, NOW(), false, 0)
		RETURNING id::text
	`, domainName, mailHost, orgID, token, privatePEM, publicPEM).Scan(&id)
	if err != nil {
		if strings.Contains(err.Error(), "unique") {
			return fiber.NewError(409, "该域名已被占用")
		}
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "添加域名失败")
	}
	writeAdminAudit(c, h.db, "add_org_domain", "domain", id, fiber.Map{"organization_id": orgID, "domain": domainName})

	return c.Status(201).JSON(fiber.Map{
		"id":                  id,
		"domain":              domainName,
		"verification_status": "pending",
		"dns":                 dnsInstructions(mailHost, domainName, token, "default", dnsValue),
	})
}

// Verify checks the ownership TXT record and MX record, then marks the domain
// verified. Org managers only.
func (h *OrgDomainHandler) Verify(c *fiber.Ctx) error {
	orgID := c.Params("id")
	if _, err := uuid.Parse(orgID); err != nil {
		return fiber.NewError(400, "组织 ID 无效")
	}
	if err := requireOrgManager(h.db, c, orgID); err != nil {
		return err
	}
	domainID := c.Params("domainId")
	if _, err := uuid.Parse(domainID); err != nil {
		return fiber.NewError(400, "域名 ID 无效")
	}
	ctx := context.Background()
	mailHost, err := mailhost.Resolve(ctx, h.db)
	if err != nil {
		log.Error().Err(err).Msg("mail server hostname is not configured")
		return fiber.NewError(500, "邮件服务器主机名未正确配置")
	}

	var domainName, token string
	if err := h.db.QueryRow(ctx,
		`SELECT domain, COALESCE(verification_token,'') FROM domains WHERE id=$1 AND organization_id=$2`,
		domainID, orgID).Scan(&domainName, &token); err != nil {
		return fiber.NewError(404, "域名不存在")
	}

	txtOK, mxOK := verifyOrgDomainDNS(domainName, token, mailHost, net.LookupTXT, net.LookupMX)

	if !txtOK {
		return c.Status(400).JSON(fiber.Map{"verified": false, "txt_ok": txtOK, "mx_ok": mxOK, "error": "所有权 TXT 记录未生效或不匹配"})
	}
	if !mxOK {
		return c.Status(400).JSON(fiber.Map{"verified": false, "txt_ok": txtOK, "mx_ok": mxOK, "error": "MX 记录未指向当前邮件服务器 " + mailHost})
	}

	status := "verified"
	if _, err := h.db.Exec(ctx,
		`UPDATE domains SET verification_status=$1, verified_at=NOW(), mx_host=$2 WHERE id=$3 AND organization_id=$4`,
		status, mailHost, domainID, orgID); err != nil {
		return err
	}
	writeAdminAudit(c, h.db, "verify_org_domain", "domain", domainID, fiber.Map{"organization_id": orgID, "domain": domainName})
	return c.JSON(fiber.Map{"verified": true, "txt_ok": txtOK, "mx_ok": mxOK})
}

func verifyOrgDomainDNS(
	domainName, token, mailHost string,
	lookupTXT func(string) ([]string, error),
	lookupMX func(string) ([]*net.MX, error),
) (bool, bool) {
	txtOK := false
	if txts, err := lookupTXT(domainVerifyPrefix + "." + domainName); err == nil {
		for _, value := range txts {
			if strings.TrimSpace(value) == token {
				txtOK = true
				break
			}
		}
	}

	wantMX := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(mailHost), "."))
	mxOK := false
	if mxs, err := lookupMX(domainName); err == nil {
		for _, mx := range mxs {
			if strings.ToLower(strings.TrimSuffix(strings.TrimSpace(mx.Host), ".")) == wantMX {
				mxOK = true
				break
			}
		}
	}
	return txtOK, mxOK
}

// Delete removes an org domain (and cascades its mailboxes).
func (h *OrgDomainHandler) Delete(c *fiber.Ctx) error {
	orgID := c.Params("id")
	if _, err := uuid.Parse(orgID); err != nil {
		return fiber.NewError(400, "组织 ID 无效")
	}
	if err := requireOrgManager(h.db, c, orgID); err != nil {
		return err
	}
	domainID := c.Params("domainId")
	if _, err := uuid.Parse(domainID); err != nil {
		return fiber.NewError(400, "域名 ID 无效")
	}
	ctx := c.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "删除域名失败")
	}
	defer tx.Rollback(ctx)
	if err := userquota.LockOrganization(ctx, tx, orgID); err != nil {
		return fiber.NewError(500, "删除域名失败")
	}
	paths := []string{}
	rows, err := tx.Query(ctx, `
		SELECT COALESCE(a.storage_path,'') FROM attachments a
		JOIN mails m ON m.id=a.mail_id
		JOIN mailboxes mb ON mb.id=m.mailbox_id
		WHERE mb.domain_id=$1 AND mb.organization_id=$2
	`, domainID, orgID)
	if err != nil {
		return fiber.NewError(500, "删除域名失败")
	}
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			rows.Close()
			return fiber.NewError(500, "删除域名失败")
		}
		if path != "" {
			paths = append(paths, path)
		}
	}
	rows.Close()
	if rows.Err() != nil {
		return fiber.NewError(500, "删除域名失败")
	}
	tag, err := tx.Exec(ctx, `DELETE FROM domains WHERE id=$1 AND organization_id=$2`, domainID, orgID)
	if err != nil {
		return fiber.NewError(500, "删除域名失败")
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(404, "域名不存在")
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "删除域名失败")
	}
	writeAdminAudit(c, h.db, "delete_org_domain", "domain", domainID, fiber.Map{"organization_id": orgID})
	for _, path := range paths {
		_ = storage.DeleteAttachment(context.Background(), h.db, path)
	}
	return c.JSON(fiber.Map{"ok": true})
}

// generateDKIMKey returns (privatePEM, publicPEM, dnsValue).
func generateDKIMKey() (string, string, string, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return "", "", "", err
	}
	privatePEM := string(pem.EncodeToMemory(&pem.Block{
		Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key),
	}))
	publicDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return "", "", "", err
	}
	publicPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicDER}))
	dnsValue, err := dkim.DNSValue(publicPEM)
	if err != nil {
		return "", "", "", err
	}
	return privatePEM, publicPEM, dnsValue, nil
}
