package v1

import (
	"context"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type NotificationHandler struct{ db *pgxpool.Pool }

func NewNotificationHandler(db *pgxpool.Pool) *NotificationHandler {
	return &NotificationHandler{db: db}
}

// visibleAnnouncements is the shared predicate for "published announcements this
// user may see". Membership is evaluated live rather than snapshotted at publish
// time, so a user who joins or leaves an organization gains or loses the matching
// announcements immediately.
const visibleAnnouncements = `
	a.is_published
	AND (
		a.audience = 'all'
		OR (
			a.audience = 'personal'
			AND NOT EXISTS (
				SELECT 1 FROM org_members m
				WHERE m.user_id = $1 AND m.status = 'active'
			)
		)
		OR (
			a.audience = 'orgs'
			AND EXISTS (
				SELECT 1 FROM announcement_orgs ao
				JOIN org_members m ON m.org_id = ao.org_id
				WHERE ao.announcement_id = a.id
				  AND m.user_id = $1 AND m.status = 'active'
			)
		)
	)
`

// List returns one merged, newest-first feed of personal notifications and
// visible announcements. The two sources stay separate tables, so each item
// carries the "kind" the client needs to send back when marking it read.
func (h *NotificationHandler) List(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	page := c.QueryInt("page", 1)
	pageSize := c.QueryInt("pageSize", 20)
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	offset := (page - 1) * pageSize

	ctx := c.Context()

	var total int
	h.db.QueryRow(ctx, `
		SELECT (SELECT COUNT(*) FROM notifications WHERE user_id = $1)
		     + (SELECT COUNT(*) FROM announcements a WHERE `+visibleAnnouncements+`)
	`, userID).Scan(&total)

	rows, err := h.db.Query(ctx, `
		SELECT kind, id, type, title, body, link, created_at, is_read FROM (
			SELECT 'notification' AS kind, n.id::text AS id, n.type, n.title, n.body, n.link,
			       n.created_at, (n.read_at IS NOT NULL) AS is_read
			FROM notifications n
			WHERE n.user_id = $1
			UNION ALL
			SELECT 'announcement', a.id::text, 'announcement', a.title, a.body, '',
			       COALESCE(a.published_at, a.created_at), (r.user_id IS NOT NULL)
			FROM announcements a
			LEFT JOIN announcement_reads r ON r.announcement_id = a.id AND r.user_id = $1
			WHERE `+visibleAnnouncements+`
		) feed
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`, userID, pageSize, offset)
	if err != nil {
		return c.JSON(fiber.Map{"items": []fiber.Map{}, "total": 0})
	}
	defer rows.Close()

	items := []fiber.Map{}
	for rows.Next() {
		var kind, id, typ, title, body, link string
		var createdAt time.Time
		var isRead bool
		if err := rows.Scan(&kind, &id, &typ, &title, &body, &link, &createdAt, &isRead); err != nil {
			continue
		}
		items = append(items, fiber.Map{
			"kind":      kind,
			"id":        id,
			"type":      typ,
			"title":     title,
			"body":      body,
			"link":      link,
			"createdAt": createdAt,
			"read":      isRead,
		})
	}
	return c.JSON(fiber.Map{"items": items, "total": total})
}

// UnreadCount powers the badge on the bell.
func (h *NotificationHandler) UnreadCount(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var count int
	h.db.QueryRow(c.Context(), `
		SELECT (SELECT COUNT(*) FROM notifications WHERE user_id = $1 AND read_at IS NULL)
		     + (SELECT COUNT(*) FROM announcements a
		        LEFT JOIN announcement_reads r ON r.announcement_id = a.id AND r.user_id = $1
		        WHERE `+visibleAnnouncements+` AND r.user_id IS NULL)
	`, userID).Scan(&count)
	return c.JSON(fiber.Map{"count": count})
}

// MarkRead marks a single feed item read. Announcements get a read receipt;
// personal notifications get a timestamp.
func (h *NotificationHandler) MarkRead(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id := c.Params("id")
	kind := c.Query("kind", "notification")

	ctx := c.Context()
	if kind == "announcement" {
		// Only accept a receipt for an announcement this user can actually see,
		// so ids cannot be probed for existence.
		res, err := h.db.Exec(ctx, `
			INSERT INTO announcement_reads (announcement_id, user_id)
			SELECT a.id, $1 FROM announcements a
			WHERE a.id = $2 AND `+visibleAnnouncements+`
			ON CONFLICT DO NOTHING
		`, userID, id)
		if err != nil {
			return fiber.NewError(400, "invalid announcement")
		}
		if res.RowsAffected() == 0 {
			// Already read, or not visible: both are a no-op for the client.
			return c.JSON(fiber.Map{"ok": true})
		}
		return c.JSON(fiber.Map{"ok": true})
	}

	res, err := h.db.Exec(ctx, `
		UPDATE notifications SET read_at = NOW()
		WHERE id = $1 AND user_id = $2 AND read_at IS NULL
	`, id, userID)
	if err != nil {
		return fiber.NewError(400, "invalid notification")
	}
	_ = res
	return c.JSON(fiber.Map{"ok": true})
}

// MarkAllRead clears the badge in one call, across both sources.
func (h *NotificationHandler) MarkAllRead(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	ctx := c.Context()

	h.db.Exec(ctx, `UPDATE notifications SET read_at = NOW() WHERE user_id = $1 AND read_at IS NULL`, userID)
	h.db.Exec(ctx, `
		INSERT INTO announcement_reads (announcement_id, user_id)
		SELECT a.id, $1 FROM announcements a
		WHERE `+visibleAnnouncements+`
		ON CONFLICT DO NOTHING
	`, userID)
	return c.JSON(fiber.Map{"ok": true})
}

// ─── Admin: announcements ────────────────────────────────────────────────────

// AdminList returns every announcement including drafts.
func (h *NotificationHandler) AdminList(c *fiber.Ctx) error {
	rows, err := h.db.Query(c.Context(), `
		SELECT a.id::text, a.title, a.body, a.audience,
		       a.is_published, a.published_at, a.created_at, COALESCE(u.username, ''),
		       (SELECT COUNT(*) FROM announcement_reads r WHERE r.announcement_id = a.id),
		       COALESCE((SELECT array_agg(o.id::text ORDER BY o.name)
		                 FROM announcement_orgs ao JOIN organizations o ON o.id = ao.org_id
		                 WHERE ao.announcement_id = a.id), '{}') AS org_ids,
		       COALESCE((SELECT array_agg(o.name ORDER BY o.name)
		                 FROM announcement_orgs ao JOIN organizations o ON o.id = ao.org_id
		                 WHERE ao.announcement_id = a.id), '{}') AS org_names
		FROM announcements a
		LEFT JOIN users u ON u.id = a.created_by
		ORDER BY a.created_at DESC
	`)
	if err != nil {
		return fiber.NewError(500, "加载公告失败")
	}
	defer rows.Close()

	list := []fiber.Map{}
	for rows.Next() {
		var id, title, body, audience, createdBy string
		var isPublished bool
		var publishedAt *time.Time
		var createdAt time.Time
		var readCount int
		orgIDs, orgNames := []string{}, []string{}
		if err := rows.Scan(&id, &title, &body, &audience, &isPublished, &publishedAt,
			&createdAt, &createdBy, &readCount, &orgIDs, &orgNames); err != nil {
			return fiber.NewError(500, "读取公告失败")
		}
		list = append(list, fiber.Map{
			"id":          id,
			"title":       title,
			"body":        body,
			"audience":    audience,
			"orgIds":      orgIDs,
			"orgNames":    orgNames,
			"isPublished": isPublished,
			"publishedAt": publishedAt,
			"createdAt":   createdAt,
			"createdBy":   createdBy,
			"readCount":   readCount,
		})
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "读取公告失败")
	}
	return c.JSON(fiber.Map{"announcements": list})
}

type announcementRequest struct {
	Title       string   `json:"title"`
	Body        string   `json:"body"`
	Audience    string   `json:"audience"` // all | personal | orgs
	OrgIDs      []string `json:"orgIds"`
	IsPublished bool     `json:"isPublished"`
}

type announcementInput struct {
	title    string
	body     string
	audience string
	orgIDs   []string
}

func (r announcementRequest) normalize() (announcementInput, error) {
	var out announcementInput
	out.title = strings.TrimSpace(r.Title)
	if out.title == "" {
		return out, fiber.NewError(400, "标题不能为空")
	}
	if len([]rune(out.title)) > 200 {
		return out, fiber.NewError(400, "标题过长")
	}
	out.body = r.Body
	if len([]rune(out.body)) > 100000 {
		return out, fiber.NewError(400, "公告正文过长")
	}

	out.audience = strings.TrimSpace(r.Audience)
	if out.audience == "" {
		out.audience = "all"
	}
	switch out.audience {
	case "all", "personal":
	case "orgs":
		seen := map[string]bool{}
		for _, id := range r.OrgIDs {
			id = strings.TrimSpace(id)
			if id == "" || seen[id] {
				continue
			}
			parsed, err := uuid.Parse(id)
			if err != nil {
				return out, fiber.NewError(400, "企业 ID 无效")
			}
			id = parsed.String()
			seen[id] = true
			out.orgIDs = append(out.orgIDs, id)
		}
		if len(out.orgIDs) == 0 {
			return out, fiber.NewError(400, "请至少选择一个企业")
		}
	default:
		return out, fiber.NewError(400, "投放范围无效")
	}
	return out, nil
}

// replaceOrgs rewrites the target list for an announcement. Callers run it in the
// same transaction as the announcement write so a failed org insert (e.g. a stale
// organization id) cannot leave the announcement pointing at the wrong audience.
func replaceOrgs(ctx context.Context, tx interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}, id string, orgIDs []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM announcement_orgs WHERE announcement_id = $1`, id); err != nil {
		return err
	}
	for _, orgID := range orgIDs {
		if _, err := tx.Exec(ctx,
			`INSERT INTO announcement_orgs (announcement_id, org_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
			id, orgID); err != nil {
			return err
		}
	}
	return nil
}

func (h *NotificationHandler) AdminCreate(c *fiber.Ctx) error {
	adminID := c.Locals("user_id").(string)
	var req announcementRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid body")
	}
	in, err := req.normalize()
	if err != nil {
		return err
	}

	ctx := c.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "创建公告失败")
	}
	defer tx.Rollback(ctx)

	var id string
	if err := tx.QueryRow(ctx, `
		INSERT INTO announcements (title, body, audience, is_published, published_at, created_by)
		VALUES ($1, $2, $3, $4, CASE WHEN $4 THEN NOW() END, $5)
		RETURNING id::text
	`, in.title, in.body, in.audience, req.IsPublished, adminID).Scan(&id); err != nil {
		return fiber.NewError(400, "创建公告失败")
	}
	if err := replaceOrgs(ctx, tx, id, in.orgIDs); err != nil {
		return fiber.NewError(400, "企业选择无效")
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "创建公告失败")
	}
	writeAdminAudit(c, h.db, "admin_create_announcement", "announcement", id, fiber.Map{"title": in.title, "is_published": req.IsPublished})
	return c.JSON(fiber.Map{"id": id})
}

func (h *NotificationHandler) AdminUpdate(c *fiber.Ctx) error {
	var req announcementRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid body")
	}
	in, err := req.normalize()
	if err != nil {
		return err
	}

	ctx := c.Context()
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "公告 ID 无效")
	}
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "更新公告失败")
	}
	defer tx.Rollback(ctx)

	// published_at is stamped the first time it goes live and kept thereafter, so
	// editing a live announcement does not reorder the feed.
	res, err := tx.Exec(ctx, `
		UPDATE announcements
		SET title = $1, body = $2, audience = $3, is_published = $4,
		    published_at = CASE WHEN $4 AND published_at IS NULL THEN NOW() ELSE published_at END,
		    updated_at = NOW()
		WHERE id = $5
	`, in.title, in.body, in.audience, req.IsPublished, id)
	if err != nil {
		return fiber.NewError(400, "更新公告失败")
	}
	if res.RowsAffected() == 0 {
		return fiber.NewError(404, "公告不存在")
	}
	if err := replaceOrgs(ctx, tx, id, in.orgIDs); err != nil {
		return fiber.NewError(400, "企业选择无效")
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "更新公告失败")
	}
	writeAdminAudit(c, h.db, "admin_update_announcement", "announcement", id, fiber.Map{"title": in.title, "is_published": req.IsPublished})
	return c.JSON(fiber.Map{"ok": true})
}

func (h *NotificationHandler) AdminDelete(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "公告 ID 无效")
	}
	res, err := h.db.Exec(context.Background(), `DELETE FROM announcements WHERE id = $1`, id)
	if err != nil {
		return fiber.NewError(400, "删除公告失败")
	}
	if res.RowsAffected() == 0 {
		return fiber.NewError(404, "公告不存在")
	}
	writeAdminAudit(c, h.db, "admin_delete_announcement", "announcement", id, nil)
	return c.JSON(fiber.Map{"ok": true})
}
