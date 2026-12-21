package v1

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	netmail "net/mail"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"

	"github.com/nodemail/backend/internal/clientproto"
	"github.com/nodemail/backend/internal/contactsync"
	mailpkg "github.com/nodemail/backend/internal/mail"
	"github.com/nodemail/backend/internal/models"
	"github.com/nodemail/backend/internal/sendpolicy"
	nmsmtp "github.com/nodemail/backend/internal/smtp"
	"github.com/nodemail/backend/internal/storage"
	"github.com/nodemail/backend/internal/userquota"
)

type MailHandler struct{ db *pgxpool.Pool }

type draftSendSnapshot struct {
	toAddrs, ccAddrs, bccAddrs     []string
	subject, bodyText, bodyHTML    string
	receivedAt                     time.Time
	hasAttachment                  bool
	messageID, threadID, inReplyTo string
	references                     []string
}

func NewMailHandler(db *pgxpool.Pool) *MailHandler { return &MailHandler{db: db} }

const deletedFromExpr = `
CASE
	WHEN is_draft THEN 'drafts'
	WHEN is_sent THEN 'sent'
	WHEN is_junk THEN 'junk'
	WHEN is_archived THEN 'archived'
	WHEN snoozed_until IS NOT NULL THEN 'snoozed'
	ELSE 'inbox'
END
`

const moveToInboxExpr = `
UPDATE mails
SET
	is_archived = false,
	is_deleted = false,
	is_draft = false,
	is_junk = false,
	is_sent = false,
	is_starred = false,
	snoozed_until = NULL,
	deleted_from = NULL,
	folder_id = NULL
WHERE id::text = $1
`

// flatMailListTemplate selects mails one row each (no conversation grouping).
// A constant thread_count of 1 keeps the scan signature identical to the
// grouped query so both share a single Scan call.
const flatMailListTemplate = `
	SELECT id, mailbox_id, from_addr, COALESCE(from_name, ''), to_addrs, COALESCE(subject, ''),
	       size_bytes, has_attachment, is_read, is_starred, is_deleted, is_draft, is_sent, is_junk, is_archived,
	       received_at, cleanup_at, keep_forever, snoozed_until,
	       spf_pass, dkim_pass, dmarc_pass, COALESCE(auth_results, ''),
	       COALESCE(spam_score, 0), COALESCE(spam_action, ''), COALESCE(spam_report, ''),
	       LEFT(COALESCE(NULLIF(TRIM(body_text), ''), regexp_replace(COALESCE(body_html, ''), '<[^>]+>', '', 'g')), 200) as body_text,
	       1 AS thread_count
	FROM mails %s ORDER BY received_at DESC LIMIT $2 OFFSET $3
`

// groupedMailListTemplate collapses each conversation (COALESCE(thread_id, id))
// into a single representative row — the most recent message in scope — and
// exposes thread_count plus aggregated unread/starred/attachment flags so the
// list reflects the whole conversation.
const groupedMailListTemplate = `
	WITH scoped AS (
		SELECT id, mailbox_id, from_addr, COALESCE(from_name, '') AS from_name, to_addrs, COALESCE(subject, '') AS subject,
		       size_bytes, has_attachment, is_read, is_starred, is_deleted, is_draft, is_sent, is_junk, is_archived,
		       received_at, cleanup_at, keep_forever, snoozed_until,
		       spf_pass, dkim_pass, dmarc_pass, COALESCE(auth_results, '') AS auth_results,
		       COALESCE(spam_score, 0) AS spam_score, COALESCE(spam_action, '') AS spam_action, COALESCE(spam_report, '') AS spam_report,
		       LEFT(COALESCE(NULLIF(TRIM(body_text), ''), regexp_replace(COALESCE(body_html, ''), '<[^>]+>', '', 'g')), 200) AS body_text,
		       COALESCE(thread_id, id) AS _tkey
		FROM mails %s
	),
	agg AS (
		SELECT _tkey, COUNT(*) AS _cnt, MAX(received_at) AS _last,
		       bool_or(NOT COALESCE(is_read, false)) AS _unread,
		       bool_or(COALESCE(is_starred, false)) AS _starred,
		       bool_or(COALESCE(has_attachment, false)) AS _att
		FROM scoped GROUP BY _tkey
	),
	ranked AS (
		SELECT s.*, ROW_NUMBER() OVER (PARTITION BY s._tkey ORDER BY s.received_at DESC, s.id DESC) AS _rn
		FROM scoped s
	)
	SELECT r.id, r.mailbox_id, r.from_addr, r.from_name, r.to_addrs, r.subject,
	       r.size_bytes, a._att, (NOT a._unread), a._starred,
	       r.is_deleted, r.is_draft, r.is_sent, r.is_junk, r.is_archived,
	       r.received_at, r.cleanup_at, r.keep_forever, r.snoozed_until,
	       r.spf_pass, r.dkim_pass, r.dmarc_pass, r.auth_results,
	       r.spam_score, r.spam_action, r.spam_report, r.body_text,
	       a._cnt
	FROM ranked r JOIN agg a ON a._tkey = r._tkey
	WHERE r._rn = 1
	ORDER BY a._last DESC
	LIMIT $2 OFFSET $3
`

// mailListDataQuery returns the list SQL, grouped by conversation or flat.
func mailListDataQuery(baseWhere string, grouped bool) string {
	if grouped {
		return fmt.Sprintf(groupedMailListTemplate, baseWhere)
	}
	return fmt.Sprintf(flatMailListTemplate, baseWhere)
}

// conversationGrouping decides whether a folder view collapses by conversation.
// Drafts and tag-filtered views stay flat; everything else groups.
func conversationGrouping(folder, tagID string) bool {
	if strings.TrimSpace(tagID) != "" {
		return false
	}
	return strings.ToUpper(strings.TrimSpace(folder)) != "DRAFTS"
}

// mailListCountExpr is the COUNT expression matching the list mode — distinct
// conversations when grouped, raw rows otherwise.
func mailListCountExpr(grouped bool) string {
	if grouped {
		return "COUNT(DISTINCT COALESCE(thread_id, id))"
	}
	return "COUNT(*)"
}

// scanMailListRow scans one row from flatMailListTemplate / groupedMailListTemplate.
func scanMailListRow(rows interface {
	Scan(dest ...any) error
}, m *models.Mail) error {
	return rows.Scan(&m.ID, &m.MailboxID, &m.FromAddr, &m.FromName, &m.ToAddrs,
		&m.Subject, &m.SizeBytes, &m.HasAttachment,
		&m.IsRead, &m.IsStarred, &m.IsDeleted, &m.IsDraft, &m.IsSent, &m.IsJunk, &m.IsArchived,
		&m.ReceivedAt, &m.CleanupAt, &m.KeepForever, &m.SnoozedUntil,
		&m.SPFPass, &m.DKIMPass, &m.DMARCPass, &m.AuthResults,
		&m.SpamScore, &m.SpamAction, &m.SpamReport, &m.BodyText, &m.ThreadCount)
}

// mailFilterConds turns the search/filter query params (q plus the advanced
// search fields) into SQL conditions. It returns a string of " AND ..."
// clauses (empty when no filters are set) and their bind values. Placeholders
// are numbered from startIdx so the same filters can be rendered for both the
// data query and the count query, whose leading args differ.
func mailFilterConds(c *fiber.Ctx, startIdx int) (string, []any) {
	var conds strings.Builder
	var args []any
	add := func(cond string, val any) {
		conds.WriteString(" AND ")
		conds.WriteString(fmt.Sprintf(cond, startIdx+len(args)))
		args = append(args, val)
	}
	if q := strings.TrimSpace(c.Query("q")); q != "" {
		add(`(COALESCE(subject,'') ILIKE $%[1]d OR from_addr ILIKE $%[1]d OR COALESCE(from_name,'') ILIKE $%[1]d
		      OR array_to_string(to_addrs, ' ') ILIKE $%[1]d OR COALESCE(body_text,'') ILIKE $%[1]d)`, "%"+q+"%")
	}
	if v := strings.TrimSpace(c.Query("from")); v != "" {
		add(`(from_addr ILIKE $%[1]d OR COALESCE(from_name,'') ILIKE $%[1]d)`, "%"+v+"%")
	}
	if v := strings.TrimSpace(c.Query("to")); v != "" {
		add(`array_to_string(to_addrs, ' ') ILIKE $%d`, "%"+v+"%")
	}
	if v := strings.TrimSpace(c.Query("subject")); v != "" {
		add(`COALESCE(subject,'') ILIKE $%d`, "%"+v+"%")
	}
	if v := c.Query("hasAttachment"); v == "true" || v == "false" {
		add(`COALESCE(has_attachment,false) = $%d`, v == "true")
	}
	if v := c.QueryInt("minSize", 0); v > 0 {
		add(`size_bytes >= $%d`, v)
	}
	if v := c.QueryInt("maxSize", 0); v > 0 {
		add(`size_bytes <= $%d`, v)
	}
	if v := c.Query("isRead"); v == "true" || v == "false" {
		add(`COALESCE(is_read,false) = $%d`, v == "true")
	}
	if v := c.Query("isFlagged"); v == "true" || v == "false" {
		add(`COALESCE(is_starred,false) = $%d`, v == "true")
	}
	if v := strings.TrimSpace(c.Query("startDate")); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			add(`received_at >= $%d`, t)
		}
	}
	if v := strings.TrimSpace(c.Query("endDate")); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			add(`received_at < $%d`, t.AddDate(0, 0, 1))
		}
	}
	return conds.String(), args
}

func (h *MailHandler) List(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	isAdmin, _ := c.Locals("is_admin").(bool)
	mbID := c.Params("mbId")

	// Verify access: owner, org manager (sees member mail), or platform admin.
	if !canReadMailbox(h.db, mbID, userID, isAdmin) {
		return fiber.NewError(403, "forbidden")
	}

	folder := c.Query("folder", "INBOX")
	page := c.QueryInt("page", 1)
	perPage := c.QueryInt("per_page", 25)
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 25
	}
	offset := (page - 1) * perPage

	if folderIDParam := c.Query("folder_id", ""); folderIDParam != "" {
		if !canListMailboxScope(h.db, mbID, userID, isAdmin, "", folderIDParam, "") {
			return fiber.NewError(403, "该共享范围不包含此文件夹")
		}
		// 校验该 folder 属于当前 mailbox
		var folderMailbox string
		if err := h.db.QueryRow(context.Background(),
			`SELECT mailbox_id::text FROM folders WHERE id::text=$1`, folderIDParam,
		).Scan(&folderMailbox); err != nil || folderMailbox != mbID {
			return fiber.NewError(403, "forbidden")
		}

		filterConds, filterArgs := mailFilterConds(c, 5)
		query := `
			SELECT id, mailbox_id, from_addr, COALESCE(from_name, ''), to_addrs, COALESCE(subject, ''),
			       size_bytes, has_attachment, is_read, is_starred, is_deleted, is_draft, is_sent, is_junk, is_archived,
			       received_at, cleanup_at, keep_forever, snoozed_until,
			       spf_pass, dkim_pass, dmarc_pass, COALESCE(auth_results, ''),
			       COALESCE(spam_score, 0), COALESCE(spam_action, ''), COALESCE(spam_report, ''),
			       LEFT(COALESCE(NULLIF(TRIM(body_text), ''), regexp_replace(COALESCE(body_html, ''), '<[^>]+>', '', 'g')), 200) as body_text
			FROM mails
			WHERE mailbox_id = $1
			  AND folder_id::text = $4
			  AND COALESCE(is_deleted, false)=false
			  AND COALESCE(is_draft, false)=false
			  AND COALESCE(is_junk, false)=false
			  AND COALESCE(is_archived, false)=false` + filterConds + `
			ORDER BY received_at DESC LIMIT $2 OFFSET $3
		`
		rows, err := h.db.Query(context.Background(), query,
			append([]any{mbID, perPage, offset, folderIDParam}, filterArgs...)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		var mails []models.Mail
		for rows.Next() {
			var m models.Mail
			err := rows.Scan(&m.ID, &m.MailboxID, &m.FromAddr, &m.FromName, &m.ToAddrs,
				&m.Subject, &m.SizeBytes, &m.HasAttachment,
				&m.IsRead, &m.IsStarred, &m.IsDeleted, &m.IsDraft, &m.IsSent, &m.IsJunk, &m.IsArchived,
				&m.ReceivedAt, &m.CleanupAt, &m.KeepForever, &m.SnoozedUntil,
				&m.SPFPass, &m.DKIMPass, &m.DMARCPass, &m.AuthResults,
				&m.SpamScore, &m.SpamAction, &m.SpamReport, &m.BodyText)
			if err != nil {
				fmt.Println("Error scanning custom folder mail row:", err)
			}
			mails = append(mails, m)
		}
		if mails == nil {
			mails = []models.Mail{}
		}
		h.attachLabels(context.Background(), mails)

		var total int64
		countConds, countArgs := mailFilterConds(c, 3)
		h.db.QueryRow(context.Background(),
			`SELECT COUNT(*) FROM mails WHERE mailbox_id=$1 AND folder_id::text=$2 AND COALESCE(is_deleted, false)=false AND COALESCE(is_draft, false)=false AND COALESCE(is_junk, false)=false AND COALESCE(is_archived, false)=false`+countConds,
			append([]any{mbID, folderIDParam}, countArgs...)...,
		).Scan(&total)

		return c.JSON(fiber.Map{
			"mails":    mails,
			"total":    total,
			"page":     page,
			"per_page": perPage,
		})
	}

	if strings.ToUpper(folder) == "TRASH" {
		if !canListMailboxScope(h.db, mbID, userID, isAdmin, "TRASH", "", "") {
			return fiber.NewError(403, "该共享范围不包含回收站")
		}
		filterConds, filterArgs := mailFilterConds(c, 4)
		query := `
			SELECT
				id, mailbox_id, from_addr, COALESCE(from_name, ''), to_addrs, COALESCE(subject, ''),
				size_bytes, has_attachment, is_read, is_starred, is_deleted, is_draft, is_sent, is_junk, is_archived,
				received_at, cleanup_at, keep_forever, snoozed_until,
				spf_pass, dkim_pass, dmarc_pass, COALESCE(auth_results, ''),
				COALESCE(spam_score, 0), COALESCE(spam_action, ''), COALESCE(spam_report, ''),
				LEFT(COALESCE(NULLIF(TRIM(body_text), ''), regexp_replace(COALESCE(body_html, ''), '<[^>]+>', '', 'g')), 200) as body_text
			FROM mails
			WHERE mailbox_id = $1
			  AND COALESCE(is_deleted, false) = true
			  AND COALESCE(is_draft, false) = false` + filterConds + `
			ORDER BY received_at DESC
			LIMIT $2 OFFSET $3
		`

		rows, err := h.db.Query(context.Background(), query,
			append([]any{mbID, perPage, offset}, filterArgs...)...)
		if err != nil {
			return err
		}
		defer rows.Close()

		var mails []models.Mail
		for rows.Next() {
			var m models.Mail
			err := rows.Scan(&m.ID, &m.MailboxID, &m.FromAddr, &m.FromName, &m.ToAddrs,
				&m.Subject, &m.SizeBytes, &m.HasAttachment,
				&m.IsRead, &m.IsStarred, &m.IsDeleted, &m.IsDraft, &m.IsSent, &m.IsJunk, &m.IsArchived,
				&m.ReceivedAt, &m.CleanupAt, &m.KeepForever, &m.SnoozedUntil,
				&m.SPFPass, &m.DKIMPass, &m.DMARCPass, &m.AuthResults,
				&m.SpamScore, &m.SpamAction, &m.SpamReport, &m.BodyText)
			if err != nil {
				fmt.Println("Error scanning trash mail row:", err)
			}
			mails = append(mails, m)
		}
		if mails == nil {
			mails = []models.Mail{}
		}
		h.attachLabels(context.Background(), mails)

		var total int64
		countConds, countArgs := mailFilterConds(c, 2)
		h.db.QueryRow(context.Background(),
			`SELECT COUNT(*) FROM mails WHERE mailbox_id = $1 AND COALESCE(is_deleted, false) = true AND COALESCE(is_draft, false) = false`+countConds,
			append([]any{mbID}, countArgs...)...,
		).Scan(&total)

		return c.JSON(fiber.Map{
			"mails":    mails,
			"total":    total,
			"page":     page,
			"per_page": perPage,
		})
	}

	baseWhere := "WHERE mailbox_id = $1 AND COALESCE(is_deleted, false) = false"
	tagID := strings.TrimSpace(c.Query("tag", ""))
	if !canListMailboxScope(h.db, mbID, userID, isAdmin, strings.ToUpper(folder), "", tagID) {
		return fiber.NewError(403, "该共享范围不包含此分类")
	}
	extraArgs := []any{}
	dataWhere, countWhere := baseWhere, baseWhere

	if tagID != "" {
		tagCond := " AND COALESCE(is_draft, false) = false AND id IN (SELECT mail_id FROM mail_labels WHERE label_id::text = $%d)"
		dataWhere += fmt.Sprintf(tagCond, 4+len(extraArgs))
		countWhere += fmt.Sprintf(tagCond, 2+len(extraArgs))
		extraArgs = append(extraArgs, tagID)
	} else {
		folderCond := ""
		switch strings.ToUpper(folder) {
		case "INBOX":
			folderCond = " AND COALESCE(is_sent, false)=false AND COALESCE(is_draft, false)=false AND COALESCE(is_junk, false)=false AND COALESCE(is_archived, false)=false AND snoozed_until IS NULL AND folder_id IS NULL"
		case "SENT":
			folderCond = " AND COALESCE(is_sent, false)=true AND COALESCE(is_draft, false)=false"
		case "DRAFTS":
			folderCond = " AND COALESCE(is_draft, false)=true"
		case "JUNK", "SPAM":
			folderCond = " AND COALESCE(is_junk, false)=true AND COALESCE(is_draft, false)=false"
		case "ARCHIVED", "ARCHIVE":
			folderCond = " AND COALESCE(is_archived, false)=true AND COALESCE(is_draft, false)=false"
		case "SNOOZED":
			folderCond = " AND snoozed_until IS NOT NULL AND COALESCE(is_draft, false)=false"
		case "FLAGGED", "STARRED":
			folderCond = " AND COALESCE(is_starred, false)=true AND COALESCE(is_draft, false)=false"
		}
		dataWhere += folderCond
		countWhere += folderCond
	}
	dataConds, filterArgs := mailFilterConds(c, 4+len(extraArgs))
	countConds, _ := mailFilterConds(c, 2+len(extraArgs))
	dataWhere += dataConds
	countWhere += countConds
	extraArgs = append(extraArgs, filterArgs...)

	grouped := conversationGrouping(folder, tagID) && !strings.EqualFold(c.Query("grouped", "true"), "false")
	query := mailListDataQuery(dataWhere, grouped)

	queryArgs := append([]any{mbID, perPage, offset}, extraArgs...)
	rows, err := h.db.Query(context.Background(), query, queryArgs...)
	if err != nil {
		return err
	}
	defer rows.Close()

	var mails []models.Mail
	for rows.Next() {
		var m models.Mail
		if err := scanMailListRow(rows, &m); err != nil {
			fmt.Println("Error scanning mail row:", err)
		}
		mails = append(mails, m)
	}
	if mails == nil {
		mails = []models.Mail{}
	}
	h.attachLabels(context.Background(), mails)

	var total int64
	countArgs := append([]any{mbID}, extraArgs...)
	h.db.QueryRow(context.Background(), fmt.Sprintf(`SELECT %s FROM mails %s`, mailListCountExpr(grouped), countWhere), countArgs...).Scan(&total)

	return c.JSON(fiber.Map{
		"mails":    mails,
		"total":    total,
		"page":     page,
		"per_page": perPage,
	})
}

func (h *MailHandler) ListAll(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	folder := c.Query("folder", "INBOX")
	page := c.QueryInt("page", 1)
	perPage := c.QueryInt("per_page", 25)
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 25
	}
	offset := (page - 1) * perPage

	if strings.TrimSpace(c.Query("folder_id", "")) != "" {
		return fiber.NewError(400, "folder_id requires a mailbox")
	}

	baseWhere := "WHERE mailbox_id IN (SELECT id FROM mailboxes WHERE user_id=$1) AND COALESCE(is_deleted, false) = false"
	tagID := strings.TrimSpace(c.Query("tag", ""))
	extraArgs := []any{}
	dataWhere, countWhere := baseWhere, baseWhere

	if tagID != "" {
		tagCond := " AND COALESCE(is_draft, false) = false AND id IN (SELECT mail_id FROM mail_labels WHERE label_id::text = $%d AND label_id IN (SELECT id FROM labels WHERE user_id=$1 OR user_id IS NULL))"
		dataWhere += fmt.Sprintf(tagCond, 4+len(extraArgs))
		countWhere += fmt.Sprintf(tagCond, 2+len(extraArgs))
		extraArgs = append(extraArgs, tagID)
	} else {
		folderCond := ""
		switch strings.ToUpper(folder) {
		case "INBOX":
			folderCond = " AND COALESCE(is_sent, false)=false AND COALESCE(is_draft, false)=false AND COALESCE(is_junk, false)=false AND COALESCE(is_archived, false)=false AND snoozed_until IS NULL AND folder_id IS NULL"
		case "SENT":
			folderCond = " AND COALESCE(is_sent, false)=true AND COALESCE(is_draft, false)=false"
		case "DRAFTS":
			folderCond = " AND COALESCE(is_draft, false)=true"
		case "JUNK", "SPAM":
			folderCond = " AND COALESCE(is_junk, false)=true AND COALESCE(is_draft, false)=false"
		case "ARCHIVED", "ARCHIVE":
			folderCond = " AND COALESCE(is_archived, false)=true AND COALESCE(is_draft, false)=false"
		case "SNOOZED":
			folderCond = " AND snoozed_until IS NOT NULL AND COALESCE(is_draft, false)=false"
		case "FLAGGED", "STARRED":
			folderCond = " AND COALESCE(is_starred, false)=true AND COALESCE(is_draft, false)=false"
		}
		dataWhere += folderCond
		countWhere += folderCond
	}
	dataConds, filterArgs := mailFilterConds(c, 4+len(extraArgs))
	countConds, _ := mailFilterConds(c, 2+len(extraArgs))
	dataWhere += dataConds
	countWhere += countConds
	extraArgs = append(extraArgs, filterArgs...)

	grouped := conversationGrouping(folder, tagID) && !strings.EqualFold(c.Query("grouped", "true"), "false")
	query := mailListDataQuery(dataWhere, grouped)

	queryArgs := append([]any{userID, perPage, offset}, extraArgs...)
	rows, err := h.db.Query(context.Background(), query, queryArgs...)
	if err != nil {
		return err
	}
	defer rows.Close()

	var mails []models.Mail
	for rows.Next() {
		var m models.Mail
		if err := scanMailListRow(rows, &m); err != nil {
			fmt.Println("Error scanning all-mailboxes mail row:", err)
		}
		mails = append(mails, m)
	}
	if mails == nil {
		mails = []models.Mail{}
	}
	h.attachLabels(context.Background(), mails)

	var total int64
	countArgs := append([]any{userID}, extraArgs...)
	h.db.QueryRow(context.Background(), fmt.Sprintf(`SELECT %s FROM mails %s`, mailListCountExpr(grouped), countWhere), countArgs...).Scan(&total)

	return c.JSON(fiber.Map{
		"mails":    mails,
		"total":    total,
		"page":     page,
		"per_page": perPage,
	})
}

func (h *MailHandler) attachLabels(ctx context.Context, mails []models.Mail) {
	if len(mails) == 0 {
		return
	}
	ids := make([]string, len(mails))
	for i := range mails {
		ids[i] = mails[i].ID.String()
	}
	rows, err := h.db.Query(ctx, `
		SELECT ml.mail_id::text, l.id, COALESCE(l.user_id, '00000000-0000-0000-0000-000000000000'::uuid), COALESCE(l.name, ''), COALESCE(l.color, ''), l.created_at
		FROM mail_labels ml
		JOIN labels l ON l.id = ml.label_id
		WHERE ml.mail_id::text = ANY($1)
	`, ids)
	if err != nil || rows == nil {
		return
	}
	defer rows.Close()
	labelMap := make(map[string][]models.Label)
	for rows.Next() {
		var mailID string
		var l models.Label
		if err := rows.Scan(&mailID, &l.ID, &l.UserID, &l.Name, &l.Color, &l.CreatedAt); err == nil {
			labelMap[mailID] = append(labelMap[mailID], l)
		}
	}
	for i := range mails {
		mails[i].Labels = labelMap[mails[i].ID.String()]
	}
}

func (h *MailHandler) Get(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	isAdmin, _ := c.Locals("is_admin").(bool)
	id := c.Params("id")
	if !canReadMail(h.db, id, userID, isAdmin) {
		return fiber.NewError(404, "mail not found")
	}
	recordSharedMailRead(h.db, id, userID, isAdmin)
	var m models.Mail
	err := h.db.QueryRow(context.Background(), `
		SELECT m.id, m.mailbox_id, m.from_addr, COALESCE(m.from_name, ''), m.to_addrs, COALESCE(m.cc_addrs, '{}'::text[]), COALESCE(m.bcc_addrs, '{}'::text[]),
		       COALESCE(m.subject, ''), COALESCE(m.body_text, ''), COALESCE(m.body_html, ''), m.size_bytes, m.has_attachment,
		       m.is_read, m.is_starred, m.is_deleted, m.is_draft, m.is_sent, m.is_junk, m.is_archived,
		       m.received_at, m.cleanup_at, m.keep_forever, m.thread_id,
		       m.spf_pass, m.dkim_pass, m.dmarc_pass, COALESCE(m.auth_results, ''),
		       COALESCE(m.spam_score, 0), COALESCE(m.spam_action, ''), COALESCE(m.spam_symbols::text, '{}'), COALESCE(m.spam_report, '')
		FROM mails m
		WHERE m.id = $1
	`, id).Scan(
		&m.ID, &m.MailboxID, &m.FromAddr, &m.FromName, &m.ToAddrs, &m.CcAddrs, &m.BccAddrs,
		&m.Subject, &m.BodyText, &m.BodyHTML, &m.SizeBytes, &m.HasAttachment,
		&m.IsRead, &m.IsStarred, &m.IsDeleted, &m.IsDraft, &m.IsSent, &m.IsJunk, &m.IsArchived,
		&m.ReceivedAt, &m.CleanupAt, &m.KeepForever, &m.ThreadID,
		&m.SPFPass, &m.DKIMPass, &m.DMARCPass, &m.AuthResults,
		&m.SpamScore, &m.SpamAction, &m.SpamSymbols, &m.SpamReport,
	)
	if err != nil {
		return fiber.NewError(404, "mail not found")
	}

	rows, _ := h.db.Query(context.Background(),
		`SELECT id, filename, content_type, size_bytes, is_inline, COALESCE(content_id, '') FROM attachments WHERE mail_id=$1`, id)
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var a models.Attachment
			rows.Scan(&a.ID, &a.Filename, &a.ContentType, &a.SizeBytes, &a.IsInline, &a.ContentID)
			m.Attachments = append(m.Attachments, a)
		}
	}

	{
		wrapped := []models.Mail{m}
		h.attachLabels(context.Background(), wrapped)
		m.Labels = wrapped[0].Labels
	}

	return c.JSON(m)
}

// GetThread returns every message in the same conversation as the given mail,
// scoped to that mail's mailbox, ordered oldest→newest. Used to expand a
// collapsed conversation in the reading pane (includes sent replies).
func (h *MailHandler) GetThread(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	isAdmin, _ := c.Locals("is_admin").(bool)
	id := c.Params("id")
	if !canReadMail(h.db, id, userID, isAdmin) {
		return fiber.NewError(404, "mail not found")
	}

	var mailboxID, tkey string
	err := h.db.QueryRow(context.Background(), `
		SELECT m.mailbox_id::text, COALESCE(m.thread_id, m.id)::text
		FROM mails m
		WHERE m.id = $1
	`, id).Scan(&mailboxID, &tkey)
	if err != nil {
		return fiber.NewError(404, "mail not found")
	}

	rows, err := h.db.Query(context.Background(), `
		SELECT id, mailbox_id, from_addr, COALESCE(from_name, ''), to_addrs, COALESCE(subject, ''),
		       has_attachment, is_read, is_starred, is_sent, is_junk, is_archived,
		       received_at,
		       LEFT(COALESCE(NULLIF(TRIM(body_text), ''), regexp_replace(COALESCE(body_html, ''), '<[^>]+>', '', 'g')), 200) AS snippet
		FROM mails
		WHERE mailbox_id = $1 AND COALESCE(thread_id, id)::text = $2
		  AND COALESCE(is_deleted, false) = false
		  AND COALESCE(is_draft, false) = false
		ORDER BY received_at ASC
	`, mailboxID, tkey)
	if err != nil {
		return err
	}
	defer rows.Close()

	type threadMail struct {
		ID            string    `json:"id"`
		MailboxID     string    `json:"mailbox_id"`
		FromAddr      string    `json:"from_addr"`
		FromName      string    `json:"from_name"`
		ToAddrs       []string  `json:"to_addrs"`
		Subject       string    `json:"subject"`
		HasAttachment bool      `json:"has_attachment"`
		IsRead        bool      `json:"is_read"`
		IsStarred     bool      `json:"is_starred"`
		IsSent        bool      `json:"is_sent"`
		IsJunk        bool      `json:"is_junk"`
		IsArchived    bool      `json:"is_archived"`
		ReceivedAt    time.Time `json:"received_at"`
		Snippet       string    `json:"snippet"`
	}

	items := []threadMail{}
	for rows.Next() {
		var t threadMail
		if err := rows.Scan(&t.ID, &t.MailboxID, &t.FromAddr, &t.FromName, &t.ToAddrs, &t.Subject,
			&t.HasAttachment, &t.IsRead, &t.IsStarred, &t.IsSent, &t.IsJunk, &t.IsArchived,
			&t.ReceivedAt, &t.Snippet); err == nil && canReadMail(h.db, t.ID, userID, isAdmin) {
			items = append(items, t)
		}
	}

	return c.JSON(fiber.Map{"thread_id": tkey, "mails": items})
}

func (h *MailHandler) GetRaw(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	isAdmin, _ := c.Locals("is_admin").(bool)
	id := c.Params("id")
	if !canReadMail(h.db, id, userID, isAdmin) {
		return fiber.NewError(404, "mail not found")
	}

	var msg clientproto.MailMessage
	err := h.db.QueryRow(context.Background(), `
		SELECT
			m.id::text,
			m.mailbox_id::text,
			COALESCE(m.message_id, ''),
			COALESCE(m.from_addr, ''),
			COALESCE(m.from_name, ''),
			COALESCE(m.to_addrs, ARRAY[]::text[]),
			COALESCE(m.cc_addrs, ARRAY[]::text[]),
			COALESCE(m.bcc_addrs, ARRAY[]::text[]),
			COALESCE(m.reply_to, ''),
			COALESCE(m.subject, ''),
			COALESCE(m.body_text, ''),
			COALESCE(m.body_html, ''),
			COALESCE(m.received_at, m.created_at, NOW())
		FROM mails m
		WHERE m.id::text = $1
	`, id).Scan(
		&msg.ID,
		&msg.MailboxID,
		&msg.MessageID,
		&msg.FromAddr,
		&msg.FromName,
		&msg.ToAddrs,
		&msg.CcAddrs,
		&msg.BccAddrs,
		&msg.ReplyTo,
		&msg.Subject,
		&msg.BodyText,
		&msg.BodyHTML,
		&msg.ReceivedAt,
	)
	if err != nil {
		return fiber.NewError(404, "mail not found")
	}

	rows, err := h.db.Query(context.Background(), `
		SELECT id::text, filename, content_type, size_bytes, storage_path, is_inline, COALESCE(content_id, '')
		FROM attachments
		WHERE mail_id::text = $1
		ORDER BY created_at ASC, filename ASC
	`, msg.ID)
	if err != nil {
		return fiber.NewError(500, "failed to load attachments")
	}
	defer rows.Close()

	for rows.Next() {
		var att clientproto.Attachment
		if err := rows.Scan(&att.ID, &att.Filename, &att.ContentType, &att.SizeBytes, &att.StoragePath, &att.IsInline, &att.ContentID); err != nil {
			return fiber.NewError(500, "failed to scan attachments")
		}
		msg.Attachments = append(msg.Attachments, att)
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to read attachments")
	}

	raw, err := clientproto.BuildRawMessageWithStore(c.Context(), h.db, &msg, "./uploads")
	if err != nil {
		return fiber.NewError(500, "failed to build raw mail")
	}

	c.Set("Content-Type", "message/rfc822; charset=utf-8")
	c.Set("Content-Disposition", fmt.Sprintf("inline; filename=\"%s.eml\"", sanitizeExportName(msg.Subject)))
	return c.Send(raw)
}

func (h *MailHandler) Send(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var req struct {
		DraftID     string   `json:"draft_id"`
		MailboxID   string   `json:"mailbox_id"`
		To          string   `json:"to"`
		Cc          string   `json:"cc"`
		Bcc         string   `json:"bcc"`
		Subject     string   `json:"subject"`
		BodyText    string   `json:"body_text"`
		BodyHTML    string   `json:"body_html"`
		Attachments []string `json:"attachments"`
		InReplyTo   string   `json:"in_reply_to"` // id of the mail being replied to (for threading)
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	toRecipients := splitRecipients(req.To)
	if len(toRecipients) == 0 {
		return fiber.NewError(400, "recipient required")
	}
	recipients := compactStrings(append(append(toRecipients, splitRecipients(req.Cc)...), splitRecipients(req.Bcc)...))
	attachmentIDs := compactStrings(req.Attachments)
	if err := h.validateAttachmentOwnership(context.Background(), userID, req.DraftID, attachmentIDs); err != nil {
		return err
	}

	now := time.Now()
	var mailID, mailboxID, fromAddr string
	var previousDraft *draftSendSnapshot
	isDraftSend := strings.TrimSpace(req.DraftID) != ""
	if isDraftSend {
		snapshot := &draftSendSnapshot{}
		if err := h.db.QueryRow(context.Background(), `
			SELECT m.mailbox_id::text, COALESCE(m.from_addr, ''),
			       COALESCE(m.to_addrs, ARRAY[]::text[]), COALESCE(m.cc_addrs, ARRAY[]::text[]), COALESCE(m.bcc_addrs, ARRAY[]::text[]),
			       COALESCE(m.subject, ''), COALESCE(m.body_text, ''), COALESCE(m.body_html, ''),
			       COALESCE(m.received_at, m.created_at, NOW()), COALESCE(m.has_attachment, false),
			       COALESCE(m.message_id, ''), COALESCE(m.thread_id::text, ''), COALESCE(m.in_reply_to, ''),
			       COALESCE(m."references", ARRAY[]::text[])
			FROM mails m
			JOIN mailboxes mb ON mb.id=m.mailbox_id
			WHERE m.id::text=$1 AND mb.user_id::text=$2 AND m.is_draft=true
		`, req.DraftID, userID).Scan(
			&mailboxID, &fromAddr,
			&snapshot.toAddrs, &snapshot.ccAddrs, &snapshot.bccAddrs,
			&snapshot.subject, &snapshot.bodyText, &snapshot.bodyHTML,
			&snapshot.receivedAt, &snapshot.hasAttachment,
			&snapshot.messageID, &snapshot.threadID, &snapshot.inReplyTo, &snapshot.references,
		); errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(404, "draft not found")
		} else if err != nil {
			return fiber.NewError(500, "failed to load draft")
		} else if _, checkedFrom, err := NewSendPermissionHandler(h.db).ensureCanSend(context.Background(), userID, mailboxID); err != nil {
			return err
		} else {
			fromAddr = checkedFrom
			previousDraft = snapshot
		}
	}
	if isDraftSend {
		err := h.db.QueryRow(context.Background(), `
			UPDATE mails AS m
			SET to_addrs=string_to_array($2, ','), cc_addrs=string_to_array($3, ','), bcc_addrs=string_to_array($4, ','),
			    subject=$5, body_text=$6, body_html=$7, received_at=$8, has_attachment=$9
			FROM mailboxes mb
			WHERE m.id::text=$1 AND m.mailbox_id=mb.id AND mb.user_id::text=$10 AND m.is_draft=true
			RETURNING m.id::text, m.mailbox_id::text, m.from_addr
		`, req.DraftID, req.To, req.Cc, req.Bcc, req.Subject, req.BodyText, req.BodyHTML, now, len(attachmentIDs) > 0, userID).Scan(&mailID, &mailboxID, &fromAddr)
		if err != nil || mailID == "" {
			return fiber.NewError(409, "draft changed while preparing send; please retry")
		}
	}
	if !isDraftSend {
		if _, _, err := NewSendPermissionHandler(h.db).ensureCanSend(context.Background(), userID, req.MailboxID); err != nil {
			return err
		}
		err := h.db.QueryRow(context.Background(), `
			INSERT INTO mails (mailbox_id, from_addr, to_addrs, cc_addrs, bcc_addrs, subject, body_text, body_html, is_sent, sent_at, received_at, has_attachment)
			SELECT $1, address, string_to_array($2, ','), string_to_array($3, ','), string_to_array($4, ','), $5, $6, $7, true, $8, $8, $10
			FROM mailboxes WHERE id=$1 AND user_id=$9
			RETURNING id::text, mailbox_id::text, from_addr
		`, req.MailboxID, req.To, req.Cc, req.Bcc, req.Subject, req.BodyText, req.BodyHTML, now, userID, len(attachmentIDs) > 0).Scan(&mailID, &mailboxID, &fromAddr)
		if err != nil || mailID == "" {
			return fiber.NewError(403, "mailbox not found or unauthorized")
		}
	}
	rollbackPreparedMail := func(reason string) {
		if isDraftSend {
			if restoreErr := h.restoreDraftAfterFailedSend(context.Background(), mailID, previousDraft); restoreErr != nil {
				log.Error().Err(restoreErr).Str("mail_id", mailID).Msg("failed to restore draft after " + reason)
			}
			return
		}
		if discardErr := h.discardFailedSend(context.Background(), mailID); discardErr != nil {
			log.Error().Err(discardErr).Str("mail_id", mailID).Msg("failed to discard prepared message after " + reason)
		}
	}
	// Threading: assign this message a Message-ID, and when it is a reply, link it
	// into the parent's conversation (thread_id + In-Reply-To + References) so the
	// sent copy and any future replies collapse together.
	var parentMsgID, parentThread string
	var parentRefs []string
	if pid := strings.TrimSpace(req.InReplyTo); pid != "" {
		_ = h.db.QueryRow(context.Background(), `
			SELECT COALESCE(message_id, ''), COALESCE(thread_id, id)::text, COALESCE("references", '{}')
			FROM mails WHERE id::text=$1 AND mailbox_id::text=$2
		`, pid, mailboxID).Scan(&parentMsgID, &parentThread, &parentRefs)
	}
	references := parentRefs
	if parentMsgID != "" {
		references = compactStrings(append(append([]string{}, parentRefs...), parentMsgID))
	}
	var threadArg interface{}
	if strings.TrimSpace(parentThread) != "" {
		threadArg = parentThread
	}
	fromDomain := "localhost"
	if at := strings.LastIndex(fromAddr, "@"); at >= 0 && at+1 < len(fromAddr) {
		fromDomain = fromAddr[at+1:]
	}
	var assignedMsgID string
	if err := h.db.QueryRow(context.Background(), `
		UPDATE mails SET
			message_id = COALESCE(NULLIF(message_id, ''), gen_random_uuid()::text || '@' || $2),
			thread_id  = CASE WHEN $3::uuid IS NOT NULL THEN $3::uuid ELSE thread_id END,
			in_reply_to = NULLIF($4, ''),
			"references" = $5
		WHERE id::text=$1
		RETURNING COALESCE(message_id, '')
	`, mailID, fromDomain, threadArg, parentMsgID, references).Scan(&assignedMsgID); err != nil {
		assignedMsgID = ""
	}

	msg := &clientproto.MailMessage{
		ID:         mailID,
		MailboxID:  mailboxID,
		MessageID:  assignedMsgID,
		FromAddr:   fromAddr,
		ToAddrs:    splitRecipients(req.To),
		CcAddrs:    splitRecipients(req.Cc),
		BccAddrs:   splitRecipients(req.Bcc),
		Subject:    req.Subject,
		InReplyTo:  parentMsgID,
		References: references,
		BodyText:   req.BodyText,
		BodyHTML:   req.BodyHTML,
		IsSent:     true,
		ReceivedAt: now,
	}
	if len(attachmentIDs) > 0 {
		rows, err := h.db.Query(context.Background(), `
			SELECT id::text, filename, content_type, size_bytes, storage_path, is_inline, COALESCE(content_id, '')
			FROM attachments
			WHERE id::text = ANY($2)
			  AND (
				(mail_id IS NULL AND uploaded_by_user_id::text=$3)
				OR mail_id::text=$1
			  )
		`, mailID, attachmentIDs, userID)
		if err != nil {
			rollbackPreparedMail("attachment metadata query failure")
			return fiber.NewError(500, "failed to load message attachments")
		}
		found := make(map[string]struct{}, len(attachmentIDs))
		for rows.Next() {
			var att clientproto.Attachment
			if err := rows.Scan(&att.ID, &att.Filename, &att.ContentType, &att.SizeBytes, &att.StoragePath, &att.IsInline, &att.ContentID); err != nil {
				rows.Close()
				rollbackPreparedMail("attachment metadata scan failure")
				return fiber.NewError(500, "failed to load message attachments")
			}
			found[att.ID] = struct{}{}
			msg.Attachments = append(msg.Attachments, att)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			rollbackPreparedMail("attachment metadata read failure")
			return fiber.NewError(500, "failed to load message attachments")
		}
		rows.Close()
		if len(found) != len(attachmentIDs) {
			rollbackPreparedMail("attachment ownership change")
			return fiber.NewError(409, "attachment changed while preparing send; please retry")
		}
	}
	raw, err := clientproto.BuildRawMessageWithStoreStrict(c.Context(), h.db, msg, "./uploads")
	if err != nil {
		rollbackPreparedMail("MIME build failure")
		return fiber.NewError(500, "failed to build message")
	}
	if err := h.finalizePreparedMailStorage(c.Context(), userID, mailID, int64(len(raw)), attachmentIDs); err != nil {
		rollbackPreparedMail("storage quota rejection")
		if errors.Is(err, userquota.ErrStorageQuotaExceeded) {
			return fiber.NewError(413, "存储空间不足，请删除邮件或附件后重试")
		}
		return fiber.NewError(500, "failed to account for message storage")
	}

	// Charge only after the message has been built and accepted by the storage
	// quota gate. This prevents a failed local persistence check from consuming
	// the user's energy balance.
	isAdmin, _ := c.Locals("is_admin").(bool)
	reservation, chargeErr := h.reserveEmailSend(context.Background(), userID, mailboxID, len(recipients), isAdmin)
	if chargeErr != nil {
		if !isDraftSend {
			if preserveErr := h.preservePreparedMailAsDraft(context.Background(), mailID); preserveErr != nil {
				log.Error().Err(preserveErr).Str("mail_id", mailID).Msg("failed to preserve quota-rejected send as draft")
			}
		}
		return chargeErr
	}
	channelID, deliveredRecipients, err := nmsmtp.DeliverOutbound(context.Background(), h.db, fromAddr, recipients, raw)
	deliveredCount := len(deliveredRecipients)
	if err != nil {
		if finalizeErr := sendpolicy.FinalizeSendReservation(context.Background(), h.db, reservation, deliveredCount); finalizeErr != nil {
			log.Error().Err(finalizeErr).Str("user_id", userID).Msg("failed to finalize web send quota reservation after delivery failure")
		}
		failedRecipients := subtractRecipients(recipients, deliveredRecipients)
		if deliveredCount > 0 {
			contactsync.RecordMany(c.Context(), h.db, userID, deliveredRecipients, "sent")
			if isDraftSend {
				_, _ = h.db.Exec(context.Background(), `UPDATE mails SET is_draft=false, is_sent=true, sent_at=$2, received_at=$2 WHERE id=$1`, mailID, now)
			}
			_ = nmsmtp.InsertSendLogs(context.Background(), h.db, mailID, channelID, fromAddr, deliveredRecipients, "sent", "partially submitted via web")
			_ = nmsmtp.InsertSendLogs(context.Background(), h.db, mailID, "", fromAddr, failedRecipients, "failed", err.Error())
			metaBytes, _ := json.Marshal(fiber.Map{
				"to": req.To, "subject": req.Subject,
				"delivered_count": deliveredCount, "failed_count": len(failedRecipients),
			})
			_, _ = h.db.Exec(context.Background(), `
				INSERT INTO audit_logs (user_id, action, target_type, target_id, metadata, ip_addr)
				VALUES ($1, 'send_mail_partial', 'mail', $2, $3, $4)
			`, userID, mailID, string(metaBytes), c.IP())
			return c.Status(fiber.StatusMultiStatus).JSON(fiber.Map{
				"id": mailID, "status": "partially_sent",
				"delivered_count": deliveredCount, "failed_count": len(failedRecipients),
			})
		}
		_ = nmsmtp.InsertSendLogs(context.Background(), h.db, "", "", fromAddr, failedRecipients, "failed", err.Error())
		if !isDraftSend {
			if preserveErr := h.preservePreparedMailAsDraft(context.Background(), mailID); preserveErr != nil {
				log.Error().Err(preserveErr).Str("mail_id", mailID).Msg("failed to preserve delivery-failed send as draft")
			}
		}
		return fiber.NewError(502, "outbound delivery failed")
	}
	if finalizeErr := sendpolicy.FinalizeSendReservation(context.Background(), h.db, reservation, deliveredCount); finalizeErr != nil {
		// Delivery has already succeeded. Returning an error would invite the user
		// to resend a duplicate; the durable reservation remains conservatively
		// counted and can be reconciled from the send log.
		log.Error().Err(finalizeErr).Str("user_id", userID).Msg("failed to finalize successful web send quota reservation")
	}
	if isDraftSend {
		_, _ = h.db.Exec(context.Background(), `UPDATE mails SET is_draft=false, is_sent=true, sent_at=$2, received_at=$2 WHERE id=$1`, mailID, now)
	}
	contactsync.RecordMany(c.Context(), h.db, userID, deliveredRecipients, "sent")
	_ = nmsmtp.InsertSendLogs(context.Background(), h.db, mailID, channelID, fromAddr, deliveredRecipients, "sent", "submitted via web")
	metaBytes, _ := json.Marshal(map[string]string{"to": req.To, "subject": req.Subject})
	h.db.Exec(context.Background(),
		`INSERT INTO audit_logs (user_id, action, target_type, target_id, metadata, ip_addr)
		 VALUES ($1, 'send_mail', 'mail', $2, $3, $4)`,
		userID, mailID, string(metaBytes), c.IP())

	return c.Status(201).JSON(fiber.Map{"id": mailID, "status": "sent"})
}

// reserveEmailSend claims the recipient-based daily quota before delivery and
// pre-charges only the paid portion. The returned reservation must be finalized
// with the number of recipients actually delivered.
func (h *MailHandler) reserveEmailSend(ctx context.Context, userID, mailboxID string, recipientCount int, isAdmin bool) (*sendpolicy.SendReservation, error) {
	reservation, needed, err := sendpolicy.ReserveSendEnergy(ctx, h.db, userID, mailboxID, recipientCount, isAdmin)
	if errors.Is(err, sendpolicy.ErrQuotaExceeded) {
		return nil, fiber.NewError(429, "已超过每日发信配额")
	}
	if err != nil {
		if errors.Is(err, sendpolicy.ErrInsufficientEnergy) {
			return nil, fiber.NewError(402, fmt.Sprintf("能量不足：本次发送给 %d 个收件人需 %d 能量，请先充值。", recipientCount, needed))
		}
		if errors.Is(err, sendpolicy.ErrUnauthorized) {
			return nil, fiber.NewError(403, "mailbox not found or unauthorized")
		}
		return nil, fiber.NewError(500, "failed to reserve daily send quota")
	}
	return reservation, nil
}

// AdminTestSendChannel sends a test email through a specific send channel so an
// admin can verify it works. Body: {to, from}. If from is omitted, it is
// derived from the channel's from_domain (test@<domain>).
func (h *MailHandler) AdminTestSendChannel(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid send channel id")
	}
	var req struct {
		To   string `json:"to"`
		From string `json:"from"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	to := strings.TrimSpace(req.To)
	from := strings.TrimSpace(req.From)
	parsedTo, err := netmail.ParseAddress(to)
	if err != nil || parsedTo.Address != to || len(to) > 254 {
		return fiber.NewError(400, "请输入有效的收件人邮箱")
	}
	if from == "" {
		var fromDomain string
		if err := h.db.QueryRow(c.Context(), `SELECT COALESCE(from_domain, '') FROM send_channels WHERE id=$1`, id).Scan(&fromDomain); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fiber.NewError(404, "发信通道不存在")
			}
			return fiber.NewError(500, "无法读取发信通道")
		}
		if strings.TrimSpace(fromDomain) != "" {
			from = "test@" + strings.TrimSpace(fromDomain)
		} else {
			return fiber.NewError(400, "请填写发件人地址（该通道未设置发信域名）")
		}
	}
	parsedFrom, err := netmail.ParseAddress(from)
	if err != nil || parsedFrom.Address != from || len(from) > 254 {
		return fiber.NewError(400, "请输入有效的发件人邮箱")
	}
	if err := nmsmtp.TestSendChannel(c.Context(), h.db, id, from, to); err != nil {
		log.Warn().Err(err).Str("channel_id", id).Msg("send channel test failed")
		return fiber.NewError(502, "测试发送失败，请检查通道地址、端口、账号、密码、发件域名和额度")
	}
	writeAdminAudit(c, h.db, "admin_test_send_channel", "send_channel", id, fiber.Map{"recipient": to})
	return c.JSON(fiber.Map{"ok": true})
}

func compactStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}

func subtractRecipients(all, delivered []string) []string {
	accepted := make(map[string]int, len(delivered))
	for _, value := range delivered {
		accepted[strings.ToLower(strings.TrimSpace(value))]++
	}
	failed := make([]string, 0, len(all))
	for _, value := range all {
		key := strings.ToLower(strings.TrimSpace(value))
		if accepted[key] > 0 {
			accepted[key]--
			continue
		}
		failed = append(failed, value)
	}
	return failed
}

func (h *MailHandler) validateAttachmentOwnership(ctx context.Context, userID, allowedDraftID string, attachmentIDs []string) error {
	if len(attachmentIDs) == 0 {
		return nil
	}
	rows, err := h.db.Query(ctx, `
		SELECT a.id::text
		FROM attachments a
		LEFT JOIN mails m ON m.id = a.mail_id
		LEFT JOIN mailboxes mb ON mb.id = m.mailbox_id
		WHERE a.id::text = ANY($1)
		  AND (
		    (a.mail_id IS NULL AND a.uploaded_by_user_id::text=$2)
		    OR
		    ($3 <> '' AND a.mail_id::text=$3 AND mb.user_id::text=$2 AND m.is_draft=true)
		  )
	`, attachmentIDs, userID, strings.TrimSpace(allowedDraftID))
	if err != nil {
		return fiber.NewError(500, "failed to validate attachments")
	}
	defer rows.Close()
	found := make(map[string]struct{}, len(attachmentIDs))
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return fiber.NewError(500, "failed to validate attachments")
		}
		found[id] = struct{}{}
	}
	if rows.Err() != nil {
		return fiber.NewError(500, "failed to validate attachments")
	}
	for _, id := range attachmentIDs {
		if _, ok := found[id]; !ok {
			return fiber.NewError(403, "invalid attachment: please re-upload the attachment")
		}
	}
	return nil
}

// finalizePreparedMailStorage performs the final storage-accounting mutation in
// one quota-owner transaction. Removing deselected draft attachments is part of
// the same calculation, so a draft that fits after removal is not rejected just
// because the old attachment rows still existed when the MIME was rendered.
func (h *MailHandler) finalizePreparedMailStorage(ctx context.Context, userID, mailID string, sizeBytes int64, keepIDs []string) error {
	if sizeBytes < 0 {
		return fmt.Errorf("invalid mail size")
	}
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var mailboxID, ownerID, organizationID string
	if err := tx.QueryRow(ctx, `
		SELECT mb.id::text, mb.user_id::text, COALESCE(mb.organization_id::text, '')
		FROM mails m
		JOIN mailboxes mb ON mb.id=m.mailbox_id
		WHERE m.id::text=$1 AND mb.user_id::text=$2
	`, mailID, userID).Scan(&mailboxID, &ownerID, &organizationID); err != nil {
		return err
	}
	scope, err := userquota.LockMailboxStorageForUserTransfer(ctx, tx, mailboxID, userID)
	if err != nil {
		return err
	}
	if scope.UserID != ownerID || scope.OrganizationID != organizationID {
		return fmt.Errorf("mailbox storage owner changed while preparing send")
	}

	var oldSize int64
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(size_bytes, 0)
		FROM mails
		WHERE id::text=$1 AND mailbox_id::text=$2
		FOR UPDATE
	`, mailID, mailboxID).Scan(&oldSize); err != nil {
		return err
	}

	type removedAttachment struct {
		id, storagePath string
		sizeBytes       int64
	}
	removed := make([]removedAttachment, 0)
	var removedBytes int64
	var pendingOrganizationBytes int64
	selected := make(map[string]struct{}, len(keepIDs))
	for _, id := range keepIDs {
		selected[id] = struct{}{}
	}
	validSelected := make(map[string]struct{}, len(keepIDs))
	rows, err := tx.Query(ctx, `
		SELECT id::text, COALESCE(storage_path, ''), COALESCE(size_bytes, 0),
		       COALESCE(mail_id::text, ''), COALESCE(uploaded_by_user_id::text, '')
		FROM attachments
		WHERE mail_id::text=$1 OR id::text = ANY($2)
		FOR UPDATE
	`, mailID, keepIDs)
	if err != nil {
		return err
	}
	for rows.Next() {
		var item removedAttachment
		var linkedMailID, uploadedByUserID string
		if err := rows.Scan(&item.id, &item.storagePath, &item.sizeBytes, &linkedMailID, &uploadedByUserID); err != nil {
			rows.Close()
			return err
		}
		_, keep := selected[item.id]
		switch {
		case linkedMailID == mailID && keep:
			validSelected[item.id] = struct{}{}
		case linkedMailID == mailID:
			removedBytes += item.sizeBytes
			removed = append(removed, item)
		case keep && linkedMailID == "" && uploadedByUserID == userID:
			validSelected[item.id] = struct{}{}
			if scope.OrganizationID != "" {
				pendingOrganizationBytes += item.sizeBytes
			}
		case keep:
			rows.Close()
			return fmt.Errorf("attachment changed while preparing send")
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if len(validSelected) != len(selected) {
		return fmt.Errorf("attachment changed while preparing send")
	}

	// Pending uploads already consume personal quota, but start consuming the
	// organization quota only when this transaction links them to its message.
	netIncrease := sizeBytes - oldSize - removedBytes + pendingOrganizationBytes
	if netIncrease < 0 {
		netIncrease = 0
	}
	if err := userquota.CheckAdditionalForScopeLocked(ctx, tx, scope, netIncrease); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE mails SET size_bytes=$1 WHERE id::text=$2 AND mailbox_id::text=$3`, sizeBytes, mailID, mailboxID); err != nil {
		return err
	}
	if len(removed) > 0 {
		removedIDs := make([]string, 0, len(removed))
		for _, item := range removed {
			removedIDs = append(removedIDs, item.id)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM attachments WHERE mail_id::text=$1 AND id::text=ANY($2)`, mailID, removedIDs); err != nil {
			return err
		}
	}
	if len(keepIDs) > 0 {
		tag, err := tx.Exec(ctx, `
			UPDATE attachments
			SET mail_id=$1::uuid
			WHERE id::text = ANY($2)
			  AND (
				mail_id=$1::uuid
				OR (mail_id IS NULL AND uploaded_by_user_id::text=$3)
			  )
		`, mailID, keepIDs, userID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != int64(len(selected)) {
			return fmt.Errorf("attachment changed while preparing send")
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	for _, item := range removed {
		if item.storagePath == "" {
			continue
		}
		if err := storage.DeleteAttachment(context.Background(), h.db, item.storagePath); err != nil {
			// The database no longer references the object. A later storage cleanup
			// can reclaim it; failing the send here would risk duplicate delivery.
			log.Warn().Err(err).Str("storage_path", item.storagePath).Msg("failed to delete deselected draft attachment object")
		}
	}
	return nil
}

func (h *MailHandler) discardFailedSend(ctx context.Context, mailID string) error {
	if _, err := h.db.Exec(ctx, `UPDATE attachments SET mail_id=NULL WHERE mail_id::text=$1`, mailID); err != nil {
		return err
	}
	_, err := h.db.Exec(ctx, `DELETE FROM mails WHERE id::text=$1`, mailID)
	return err
}

// preservePreparedMailAsDraft keeps the quota-accounted message and its
// attachments together after a pre-delivery quota failure or a delivery that
// reached no recipient. Besides making retry possible, this avoids moving an
// organization attachment back into the uploader's personal quota outside the
// atomic transfer transaction.
func (h *MailHandler) preservePreparedMailAsDraft(ctx context.Context, mailID string) error {
	_, err := h.db.Exec(ctx, `
		UPDATE mails
		SET is_draft=true, is_sent=false, sent_at=NULL
		WHERE id::text=$1
	`, mailID)
	return err
}

// restoreDraftAfterFailedSend rolls back the pre-delivery message-field
// mutations made while rendering a draft. Attachment linking and size changes
// are applied later by finalizePreparedMailStorage in one transaction.
func (h *MailHandler) restoreDraftAfterFailedSend(ctx context.Context, mailID string, snapshot *draftSendSnapshot) error {
	if snapshot == nil {
		return nil
	}
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `
		UPDATE mails
		SET to_addrs=$1, cc_addrs=$2, bcc_addrs=$3,
		    subject=$4, body_text=$5, body_html=$6,
		    received_at=$7, has_attachment=$8,
		    message_id=NULLIF($9, ''), thread_id=NULLIF($10, '')::uuid,
		    in_reply_to=NULLIF($11, ''), "references"=$12
		WHERE id::text=$13 AND is_draft=true
	`, snapshot.toAddrs, snapshot.ccAddrs, snapshot.bccAddrs,
		snapshot.subject, snapshot.bodyText, snapshot.bodyHTML,
		snapshot.receivedAt, snapshot.hasAttachment,
		snapshot.messageID, snapshot.threadID, snapshot.inReplyTo, snapshot.references,
		mailID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func splitRecipients(values ...string) []string {
	var recipients []string
	for _, value := range values {
		for _, item := range strings.Split(value, ",") {
			item = strings.ToLower(strings.TrimSpace(item))
			if item != "" {
				recipients = append(recipients, item)
			}
		}
	}
	return recipients
}

func (h *MailHandler) SaveDraft(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var req struct {
		DraftID     string   `json:"draft_id"`
		MailboxID   string   `json:"mailbox_id"`
		To          string   `json:"to"`
		Cc          string   `json:"cc"`
		Bcc         string   `json:"bcc"`
		Subject     string   `json:"subject"`
		BodyText    string   `json:"body_text"`
		BodyHTML    string   `json:"body_html"`
		Attachments []string `json:"attachments"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	req.Attachments = compactStrings(req.Attachments)
	if err := h.validateAttachmentOwnership(c.Context(), userID, req.DraftID, req.Attachments); err != nil {
		return err
	}

	tx, err := h.db.Begin(c.Context())
	if err != nil {
		return fiber.NewError(500, "failed to save draft")
	}
	defer tx.Rollback(c.Context())

	shouldInsert := strings.TrimSpace(req.DraftID) == ""
	mailID := strings.TrimSpace(req.DraftID)
	targetMailboxID := strings.TrimSpace(req.MailboxID)
	oldDraftSize := int64(0)
	keepAttachments := make(map[string]struct{}, len(req.Attachments))
	for _, attID := range req.Attachments {
		keepAttachments[attID] = struct{}{}
	}
	type removedAttachment struct {
		id          string
		storagePath string
		size        int64
	}
	removed := []removedAttachment{}
	if !shouldInsert {
		if err := tx.QueryRow(c.Context(), `
			SELECT m.mailbox_id::text
			FROM mails m
			JOIN mailboxes mb ON mb.id=m.mailbox_id
			WHERE m.id::text=$1 AND mb.user_id::text=$2 AND m.is_draft=true
		`, mailID, userID).Scan(&targetMailboxID); err != nil {
			if !errors.Is(err, pgx.ErrNoRows) {
				return fiber.NewError(500, "failed to load draft")
			}
			shouldInsert = true
			mailID = ""
		}
	}
	if targetMailboxID == "" {
		return fiber.NewError(400, "mailbox_id required")
	}
	quotaScope, err := userquota.LockMailboxStorageForUserTransfer(c.Context(), tx, targetMailboxID, userID)
	if err != nil {
		return fiber.NewError(403, "mailbox not found or unauthorized")
	}
	if !shouldInsert {
		if err := tx.QueryRow(c.Context(), `
			SELECT COALESCE(m.size_bytes, 0)
			FROM mails m
			WHERE m.id::text=$1 AND m.mailbox_id::text=$2 AND m.is_draft=true
			FOR UPDATE
		`, mailID, targetMailboxID).Scan(&oldDraftSize); err != nil {
			return fiber.NewError(409, "draft changed while saving; please retry")
		}
	}
	if !shouldInsert {
		rows, err := tx.Query(c.Context(), `
			SELECT id::text, COALESCE(storage_path, ''), COALESCE(size_bytes, 0)
			FROM attachments WHERE mail_id::text=$1
			FOR UPDATE
		`, mailID)
		if err != nil {
			return fiber.NewError(500, "failed to load draft attachments")
		}
		for rows.Next() {
			var item removedAttachment
			if err := rows.Scan(&item.id, &item.storagePath, &item.size); err != nil {
				rows.Close()
				return fiber.NewError(500, "failed to load draft attachments")
			}
			if _, keep := keepAttachments[item.id]; !keep {
				removed = append(removed, item)
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return fiber.NewError(500, "failed to load draft attachments")
		}
		rows.Close()
	}

	draftSize := int64(4096 + len(req.To) + len(req.Cc) + len(req.Bcc) + len(req.Subject) + len(req.BodyText) + len(req.BodyHTML))
	netIncrease := draftSize - oldDraftSize
	for _, item := range removed {
		netIncrease -= item.size
	}
	// A pending upload is charged to the user's personal quota. Linking it to
	// an enterprise draft transfers those bytes into the organization's quota,
	// so include that transfer in the destination check. Personal drafts need
	// no adjustment because the pending bytes are already in UsedBytes.
	if quotaScope.OrganizationID != "" && len(req.Attachments) > 0 {
		var pendingAttachmentBytes int64
		if err := tx.QueryRow(c.Context(), `
			SELECT COALESCE(SUM(size_bytes), 0)
			FROM attachments
			WHERE id::text = ANY($1)
			  AND mail_id IS NULL
			  AND uploaded_by_user_id::text=$2
		`, req.Attachments, userID).Scan(&pendingAttachmentBytes); err != nil {
			return fiber.NewError(500, "failed to account for draft attachments")
		}
		netIncrease += pendingAttachmentBytes
	}
	if netIncrease < 0 {
		netIncrease = 0
	}
	if err := userquota.CheckAdditionalForScopeLocked(c.Context(), tx, quotaScope, netIncrease); err != nil {
		if errors.Is(err, userquota.ErrStorageQuotaExceeded) {
			return fiber.NewError(413, "存储空间不足，请删除邮件或附件后重试")
		}
		return fiber.NewError(500, "failed to check storage quota")
	}

	toAddrs := splitRecipients(req.To)
	ccAddrs := splitRecipients(req.Cc)
	bccAddrs := splitRecipients(req.Bcc)
	now := time.Now()
	if shouldInsert {
		var fromAddr string
		if err := tx.QueryRow(c.Context(), `SELECT address FROM mailboxes WHERE id=$1 AND user_id=$2`, targetMailboxID, userID).Scan(&fromAddr); err != nil || fromAddr == "" {
			return fiber.NewError(403, "mailbox not found or unauthorized")
		}
		if err := tx.QueryRow(c.Context(), `
			INSERT INTO mails (mailbox_id, from_addr, to_addrs, cc_addrs, bcc_addrs, subject, body_text, body_html, is_draft, is_sent, received_at, has_attachment, size_bytes)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,true,false,$9,$10,$11)
			RETURNING id::text
		`, targetMailboxID, fromAddr, toAddrs, ccAddrs, bccAddrs, req.Subject, req.BodyText, req.BodyHTML, now, len(req.Attachments) > 0, draftSize).Scan(&mailID); err != nil {
			return fiber.NewError(500, "failed to save draft")
		}
	} else {
		tag, err := tx.Exec(c.Context(), `
			UPDATE mails
			SET to_addrs=$1, cc_addrs=$2, bcc_addrs=$3, subject=$4, body_text=$5, body_html=$6,
			    received_at=$7, has_attachment=$8, size_bytes=$9
			WHERE id::text=$10 AND mailbox_id=$11 AND is_draft=true
		`, toAddrs, ccAddrs, bccAddrs, req.Subject, req.BodyText, req.BodyHTML, now, len(req.Attachments) > 0, draftSize, mailID, targetMailboxID)
		if err != nil || tag.RowsAffected() != 1 {
			return fiber.NewError(409, "draft changed while saving; please retry")
		}
		for _, item := range removed {
			if _, err := tx.Exec(c.Context(), `DELETE FROM attachments WHERE id::text=$1 AND mail_id::text=$2`, item.id, mailID); err != nil {
				return fiber.NewError(500, "failed to remove draft attachment")
			}
		}
	}

	for _, attID := range req.Attachments {
		tag, err := tx.Exec(c.Context(), `
			UPDATE attachments
			SET mail_id=$1::uuid
			WHERE id::text=$2
			  AND ((mail_id IS NULL AND uploaded_by_user_id::text=$3) OR mail_id=$1::uuid)
		`, mailID, attID, userID)
		if err != nil || tag.RowsAffected() != 1 {
			return fiber.NewError(409, "attachment changed while saving draft; please retry")
		}
	}
	if err := tx.Commit(c.Context()); err != nil {
		return fiber.NewError(500, "failed to save draft")
	}
	for _, item := range removed {
		if item.storagePath != "" {
			_ = storage.DeleteAttachment(context.Background(), h.db, item.storagePath)
		}
	}
	return c.Status(201).JSON(fiber.Map{"id": mailID, "status": "draft_saved"})
}

func (h *MailHandler) Update(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id := c.Params("id")

	// Verify ownership once before any updates, also fetch mailboxID for dedupe ops
	var mailboxID string
	if err := h.db.QueryRow(context.Background(), `
		SELECT m.mailbox_id::text FROM mails m JOIN mailboxes mb ON mb.id=m.mailbox_id WHERE m.id::text=$1 AND mb.user_id::text=$2
	`, id, userID).Scan(&mailboxID); err != nil || mailboxID == "" {
		return fiber.NewError(403, "forbidden")
	}

	var req struct {
		IsRead       *bool   `json:"is_read"`
		IsReadCamel  *bool   `json:"isRead"`
		IsStarred    *bool   `json:"is_starred"`
		IsFlagged    *bool   `json:"isFlagged"`
		IsDeleted    *bool   `json:"is_deleted"`
		IsJunk       *bool   `json:"is_junk"`
		KeepForever  *bool   `json:"keep_forever"`
		Folder       *string `json:"folder"`
		Status       *string `json:"status"`
		SnoozedUntil *string `json:"snoozedUntil"` // ISO string or null
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}

	isRead := req.IsRead
	if req.IsReadCamel != nil {
		isRead = req.IsReadCamel
	}
	isStarred := req.IsStarred
	if req.IsFlagged != nil {
		isStarred = req.IsFlagged
	}

	if isRead != nil {
		if _, err := h.db.Exec(context.Background(), `UPDATE mails SET is_read=$1 WHERE id=$2`, *isRead, id); err != nil {
			return fiber.NewError(500, "failed to update read state")
		}
	}
	if isStarred != nil {
		if _, err := h.db.Exec(context.Background(), `UPDATE mails SET is_starred=$1 WHERE id=$2 AND COALESCE(is_deleted, false)=false AND COALESCE(is_draft, false)=false`, *isStarred, id); err != nil {
			return fiber.NewError(500, "failed to update starred state")
		}
	}
	if req.KeepForever != nil {
		if _, err := h.db.Exec(context.Background(), `UPDATE mails SET keep_forever=$1 WHERE id=$2`, *req.KeepForever, id); err != nil {
			return fiber.NewError(500, "failed to update keep-forever state")
		}
	}

	folder := ""
	if req.Folder != nil {
		folder = strings.ToLower(strings.TrimSpace(*req.Folder))
	}
	status := ""
	if req.Status != nil {
		status = strings.ToLower(strings.TrimSpace(*req.Status))
	}

	transitionHandled := false
	switch {
	case folder == "archived":
		if _, err := h.db.Exec(context.Background(), `UPDATE mails SET is_archived=true, is_deleted=false, is_draft=false, is_sent=false, is_junk=false, is_starred=false, snoozed_until=NULL, deleted_from=NULL, folder_id=NULL WHERE id=$1 AND is_deleted=false AND is_draft=false`, id); err != nil {
			return fiber.NewError(500, "failed to archive mail")
		}
		transitionHandled = true
	case folder == "trash" || folder == "deleted":
		if _, err := h.db.Exec(context.Background(), `UPDATE mails SET deleted_from=`+deletedFromExpr+`, is_deleted=true, is_sent=false, is_starred=false, is_archived=false, is_junk=false, snoozed_until=NULL WHERE id=$1 AND is_draft=false`, id); err != nil {
			return fiber.NewError(500, "failed to move mail to trash")
		}
		transitionHandled = true
	case folder == "restore":
		if _, err := h.db.Exec(context.Background(), moveToInboxExpr, id); err != nil {
			return fiber.NewError(500, "failed to restore mail")
		}
		transitionHandled = true
	case folder == "inbox" || folder == "active" || status == "active" || status == "inbox":
		if _, err := h.db.Exec(context.Background(), moveToInboxExpr, id); err != nil {
			return fiber.NewError(500, "failed to move mail to inbox")
		}
		transitionHandled = true
	case folder == "spam" || folder == "junk":
		if _, err := h.db.Exec(context.Background(), `UPDATE mails SET is_junk=true, is_archived=false, is_deleted=false, is_draft=false, is_sent=false, is_starred=false, snoozed_until=NULL, deleted_from=NULL WHERE id=$1 AND is_deleted=false AND is_draft=false`, id); err != nil {
			return fiber.NewError(500, "failed to move mail to junk")
		}
		transitionHandled = true
	case folder == "snoozed":
		if _, err := h.db.Exec(context.Background(), `UPDATE mails SET is_junk=false, deleted_from=NULL WHERE id=$1 AND is_deleted=false`, id); err != nil {
			return fiber.NewError(500, "failed to move mail to snoozed")
		}
		transitionHandled = true
	case folder != "":
		var folderID string
		err := h.db.QueryRow(context.Background(),
			`SELECT id::text FROM folders WHERE mailbox_id=$1 AND lower(name)=$2 LIMIT 1`,
			mailboxID, folder).Scan(&folderID)
		if err != nil || folderID == "" {
			return fiber.NewError(404, "folder not found")
		}
		if _, err := h.db.Exec(context.Background(),
			`UPDATE mails SET folder_id=$1, is_archived=false, is_deleted=false, is_junk=false, snoozed_until=NULL, deleted_from=NULL WHERE id=$2 AND is_draft=false`,
			folderID, id); err != nil {
			return fiber.NewError(500, "failed to move mail to folder")
		}
		transitionHandled = true
	case req.IsDeleted != nil:
		if *req.IsDeleted {
			if _, err := h.db.Exec(context.Background(), `UPDATE mails SET deleted_from=`+deletedFromExpr+`, is_deleted=true, is_sent=false, is_starred=false, is_archived=false, is_junk=false, snoozed_until=NULL WHERE id=$1 AND is_draft=false`, id); err != nil {
				return fiber.NewError(500, "failed to move mail to trash")
			}
		} else {
			if _, err := h.db.Exec(context.Background(), moveToInboxExpr, id); err != nil {
				return fiber.NewError(500, "failed to restore mail")
			}
		}
		transitionHandled = true
	}

	if req.IsJunk != nil && !transitionHandled {
		if *req.IsJunk {
			if _, err := h.db.Exec(context.Background(), `UPDATE mails SET is_junk=true, is_archived=false, is_sent=false, is_starred=false, snoozed_until=NULL, deleted_from=NULL WHERE id=$1 AND is_deleted=false AND is_draft=false`, id); err != nil {
				return fiber.NewError(500, "failed to update junk state")
			}
		} else {
			if _, err := h.db.Exec(context.Background(), moveToInboxExpr, id); err != nil {
				return fiber.NewError(500, "failed to clear junk state")
			}
		}
	}

	// Handle snoozedUntil after folder transitions so a deliberate folder move wins.
	if req.SnoozedUntil != nil {
		if *req.SnoozedUntil == "" {
			if folder == "" && status == "" && req.IsDeleted == nil && req.IsJunk == nil {
				if _, err := h.db.Exec(context.Background(), moveToInboxExpr, id); err != nil {
					return fiber.NewError(500, "failed to clear snooze")
				}
			}
		} else {
			if _, err := h.db.Exec(context.Background(), `UPDATE mails SET is_junk=false, deleted_from=NULL, snoozed_until=$1 WHERE id=$2 AND is_deleted=false`, *req.SnoozedUntil, id); err != nil {
				return fiber.NewError(500, "failed to set snooze time")
			}
		}
	}
	return c.JSON(fiber.Map{"message": "updated"})
}

func (h *MailHandler) Delete(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id := c.Params("id")

	var isDraft bool
	if err := h.db.QueryRow(context.Background(), `
		SELECT is_draft
		FROM mails
		WHERE id=$1
		  AND mailbox_id IN (SELECT id FROM mailboxes WHERE user_id=$2)
	`, id, userID).Scan(&isDraft); err != nil {
		return fiber.NewError(404, "mail not found")
	}

	if isDraft {
		deletedIDs, err := h.hardDeleteDraftMailIDs(context.Background(), userID, []string{id})
		if err != nil {
			return fiber.NewError(500, "failed to permanently delete draft")
		}
		if len(deletedIDs) == 0 {
			return fiber.NewError(404, "mail not found")
		}
		return c.JSON(fiber.Map{"message": "hard_deleted"})
	}

	mailTag, err := h.db.Exec(context.Background(),
		`UPDATE mails
		 SET deleted_from=`+deletedFromExpr+`, is_deleted=true, is_sent=false, is_starred=false, is_archived=false, is_junk=false, snoozed_until=NULL
		 WHERE id=$1 AND is_draft=false
		   AND mailbox_id IN (SELECT id FROM mailboxes WHERE user_id=$2)`,
		id, userID)
	if err != nil {
		return fiber.NewError(500, "failed to move mail to trash")
	}
	if mailTag.RowsAffected() == 0 {
		return fiber.NewError(404, "mail not found")
	}
	return c.JSON(fiber.Map{"message": "deleted"})
}

func (h *MailHandler) hardDeleteDraftMailIDs(ctx context.Context, userID string, ids []string) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	rows, err := h.db.Query(ctx, `
		SELECT id::text
		FROM mails
		WHERE id::text = ANY($1)
		  AND is_draft = true
		  AND mailbox_id IN (SELECT id FROM mailboxes WHERE user_id=$2)
	`, ids, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var draftIDs []string
	for rows.Next() {
		var draftID string
		if err := rows.Scan(&draftID); err != nil {
			return nil, err
		}
		if draftID != "" {
			draftIDs = append(draftIDs, draftID)
		}
	}
	if len(draftIDs) == 0 {
		return nil, nil
	}

	tx, err := h.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	attRows, err := tx.Query(ctx, `SELECT storage_path FROM attachments WHERE mail_id::text = ANY($1)`, draftIDs)
	if err == nil {
		defer attRows.Close()
		for attRows.Next() {
			var storagePath string
			if scanErr := attRows.Scan(&storagePath); scanErr == nil && storagePath != "" {
				_ = storage.DeleteAttachment(ctx, h.db, storagePath)
			}
		}
	}

	if _, err := tx.Exec(ctx, `DELETE FROM send_logs WHERE mail_id::text = ANY($1)`, draftIDs); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM mail_labels WHERE mail_id::text = ANY($1)`, draftIDs); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM attachments WHERE mail_id::text = ANY($1)`, draftIDs); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM mails WHERE id::text = ANY($1)`, draftIDs); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return draftIDs, nil
}

func (h *MailHandler) HardDelete(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id := c.Params("id")

	tx, err := h.db.Begin(context.Background())
	if err != nil {
		return fiber.NewError(500, "failed to start transaction")
	}
	defer tx.Rollback(context.Background())

	var owner string
	if err := tx.QueryRow(context.Background(), `
		SELECT mb.user_id
		FROM mails m
		JOIN mailboxes mb ON mb.id = m.mailbox_id
		WHERE m.id = $1
	`, id).Scan(&owner); err != nil {
		return fiber.NewError(404, "mail not found")
	}
	if owner != userID {
		return fiber.NewError(403, "forbidden")
	}

	targetIDs := []string{id}
	rows, err := tx.Query(context.Background(), `SELECT storage_path FROM attachments WHERE mail_id::text = ANY($1)`, targetIDs)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var storagePath string
			if err := rows.Scan(&storagePath); err == nil && storagePath != "" {
				_ = storage.DeleteAttachment(context.Background(), h.db, storagePath)
			}
		}
	}

	if _, err := tx.Exec(context.Background(), `DELETE FROM send_logs WHERE mail_id::text = ANY($1)`, targetIDs); err != nil {
		return fiber.NewError(500, "failed to remove send logs")
	}
	if _, err := tx.Exec(context.Background(), `DELETE FROM mail_labels WHERE mail_id::text = ANY($1)`, targetIDs); err != nil {
		return fiber.NewError(500, "failed to remove mail labels")
	}
	if _, err := tx.Exec(context.Background(), `DELETE FROM attachments WHERE mail_id::text = ANY($1)`, targetIDs); err != nil {
		return fiber.NewError(500, "failed to remove attachments")
	}
	tag, err := tx.Exec(context.Background(), `DELETE FROM mails WHERE id::text = ANY($1)`, targetIDs)
	if err != nil {
		return fiber.NewError(500, "failed to permanently delete mail")
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(404, "mail not found")
	}
	if err := tx.Commit(context.Background()); err != nil {
		return fiber.NewError(500, "failed to commit mail deletion")
	}
	return c.JSON(fiber.Map{"message": "hard_deleted"})
}

func (h *MailHandler) BatchHardDelete(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if len(req.IDs) == 0 {
		return c.JSON(fiber.Map{"message": "hard_deleted", "count": 0})
	}

	tx, err := h.db.Begin(context.Background())
	if err != nil {
		return fiber.NewError(500, "failed to start transaction")
	}
	defer tx.Rollback(context.Background())

	rows, err := tx.Query(context.Background(), `
		SELECT m.id::text
		FROM mails m
		JOIN mailboxes mb ON mb.id = m.mailbox_id
		WHERE m.id::text = ANY($1)
		  AND mb.user_id::text = $2
	`, req.IDs, userID)
	if err != nil {
		return fiber.NewError(500, "failed to resolve mails")
	}
	var targetIDs []string
	for rows.Next() {
		var id string
		if scanErr := rows.Scan(&id); scanErr == nil && id != "" {
			targetIDs = append(targetIDs, id)
		}
	}
	rows.Close()
	if len(targetIDs) == 0 {
		return c.JSON(fiber.Map{"message": "hard_deleted", "count": 0})
	}

	attRows, _ := tx.Query(context.Background(), `SELECT storage_path FROM attachments WHERE mail_id::text = ANY($1)`, targetIDs)
	if attRows != nil {
		for attRows.Next() {
			var sp string
			if scanErr := attRows.Scan(&sp); scanErr == nil && sp != "" {
				_ = storage.DeleteAttachment(context.Background(), h.db, sp)
			}
		}
		attRows.Close()
	}

	if _, err := tx.Exec(context.Background(), `DELETE FROM send_logs WHERE mail_id::text = ANY($1)`, targetIDs); err != nil {
		return fiber.NewError(500, "failed to remove send logs")
	}
	if _, err := tx.Exec(context.Background(), `DELETE FROM mail_labels WHERE mail_id::text = ANY($1)`, targetIDs); err != nil {
		return fiber.NewError(500, "failed to remove mail labels")
	}
	if _, err := tx.Exec(context.Background(), `DELETE FROM attachments WHERE mail_id::text = ANY($1)`, targetIDs); err != nil {
		return fiber.NewError(500, "failed to remove attachments")
	}
	tag, err := tx.Exec(context.Background(), `DELETE FROM mails WHERE id::text = ANY($1)`, targetIDs)
	if err != nil {
		return fiber.NewError(500, "failed to permanently delete mails")
	}
	if err := tx.Commit(context.Background()); err != nil {
		return fiber.NewError(500, "failed to commit")
	}
	return c.JSON(fiber.Map{"message": "hard_deleted", "count": tag.RowsAffected()})
}

// PurgeMailbox permanently deletes every stored message in one of the caller's
// mailboxes: normal mail in every folder, its attachments, and quarantined raw
// messages. Used by the cleanup page's "全部粉碎".
func (h *MailHandler) PurgeMailbox(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	mailboxID := c.Params("mailboxId")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	var owned string
	if err := h.db.QueryRow(ctx,
		`SELECT id::text FROM mailboxes WHERE id=$1 AND user_id::text=$2 AND organization_id IS NULL`, mailboxID, userID).Scan(&owned); err != nil {
		return fiber.NewError(403, "mailbox not found or unauthorized")
	}

	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "failed to start transaction")
	}
	defer tx.Rollback(ctx)
	if _, err := userquota.LockMailboxStorage(ctx, tx, mailboxID); err != nil {
		return fiber.NewError(500, "failed to lock mailbox storage")
	}
	if err := ensureMailboxReadyForOwnershipChange(ctx, tx, mailboxID); err != nil {
		return err
	}

	// A release commits its claim before parsing and storing the message. Do not
	// race that in-flight operation, otherwise a message could be delivered just
	// after the purge commits. Locking every remaining row also makes a release
	// that starts after this point observe the deletion instead.
	var releasing bool
	blockedRows, err := tx.Query(ctx, `
		SELECT status='releasing' FROM blocked_mails
		WHERE mailbox_id=$1 FOR UPDATE
	`, mailboxID)
	if err != nil {
		return fiber.NewError(500, "failed to lock quarantined mail")
	}
	for blockedRows.Next() {
		var rowReleasing bool
		if err := blockedRows.Scan(&rowReleasing); err != nil {
			blockedRows.Close()
			return fiber.NewError(500, "failed to inspect quarantined mail")
		}
		releasing = releasing || rowReleasing
	}
	if err := blockedRows.Err(); err != nil {
		blockedRows.Close()
		return fiber.NewError(500, "failed to inspect quarantined mail")
	}
	blockedRows.Close()
	if releasing {
		return fiber.NewError(409, "a quarantined message is currently being released; retry the purge shortly")
	}

	const sub = `(SELECT id FROM mails WHERE mailbox_id=$1)`
	attRows, err := tx.Query(ctx, `SELECT storage_path FROM attachments WHERE mail_id IN `+sub, mailboxID)
	if err != nil {
		return fiber.NewError(500, "failed to load mailbox attachments")
	}
	attachmentPaths := make([]string, 0)
	for attRows.Next() {
		var storagePath string
		if err := attRows.Scan(&storagePath); err != nil {
			attRows.Close()
			return fiber.NewError(500, "failed to read mailbox attachments")
		}
		if storagePath != "" {
			attachmentPaths = append(attachmentPaths, storagePath)
		}
	}
	if err := attRows.Err(); err != nil {
		attRows.Close()
		return fiber.NewError(500, "failed to read mailbox attachments")
	}
	attRows.Close()

	if _, err := tx.Exec(ctx, `DELETE FROM send_logs WHERE mail_id IN `+sub, mailboxID); err != nil {
		return fiber.NewError(500, "failed to remove mailbox send logs")
	}
	if _, err := tx.Exec(ctx, `DELETE FROM mail_labels WHERE mail_id IN `+sub, mailboxID); err != nil {
		return fiber.NewError(500, "failed to remove mailbox labels")
	}
	if _, err := tx.Exec(ctx, `DELETE FROM attachments WHERE mail_id IN `+sub, mailboxID); err != nil {
		return fiber.NewError(500, "failed to remove mailbox attachments")
	}
	tag, err := tx.Exec(ctx, `DELETE FROM mails WHERE mailbox_id=$1`, mailboxID)
	if err != nil {
		return fiber.NewError(500, "failed to purge mailbox")
	}
	blockedTag, err := tx.Exec(ctx, `DELETE FROM blocked_mails WHERE mailbox_id=$1`, mailboxID)
	if err != nil {
		return fiber.NewError(500, "failed to purge quarantined mail")
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "failed to commit")
	}
	// Delete external objects only after the database transaction is durable.
	// If an object-store call fails, leaving an unreferenced object for the
	// reconciler is safer than deleting content whose database rows may still be
	// restored by a transaction rollback. It also avoids holding quota locks
	// across potentially slow remote I/O.
	for _, storagePath := range attachmentPaths {
		deleteCtx, deleteCancel := context.WithTimeout(context.Background(), 15*time.Second)
		deleteErr := storage.DeleteAttachment(deleteCtx, h.db, storagePath)
		deleteCancel()
		if deleteErr != nil {
			log.Warn().Err(deleteErr).Str("mailbox_id", mailboxID).Str("storage_path", storagePath).
				Msg("failed to remove purged mailbox attachment object")
		}
	}
	mailCount := tag.RowsAffected()
	blockedCount := blockedTag.RowsAffected()
	return c.JSON(fiber.Map{
		"message":       "purged",
		"count":         mailCount + blockedCount,
		"mail_count":    mailCount,
		"blocked_count": blockedCount,
	})
}

func (h *MailHandler) BatchDelete(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if len(req.IDs) > 0 {
		draftIDs, err := h.hardDeleteDraftMailIDs(context.Background(), userID, req.IDs)
		if err != nil {
			return fiber.NewError(500, "failed to delete draft mails")
		}
		if len(draftIDs) > 0 {
			deletedDraftSet := make(map[string]struct{}, len(draftIDs))
			for _, draftID := range draftIDs {
				deletedDraftSet[draftID] = struct{}{}
			}
			filteredIDs := make([]string, 0, len(req.IDs))
			for _, id := range req.IDs {
				if _, exists := deletedDraftSet[id]; !exists {
					filteredIDs = append(filteredIDs, id)
				}
			}
			req.IDs = filteredIDs
		}
		if len(req.IDs) == 0 {
			return c.JSON(fiber.Map{"message": "moved_to_deleted"})
		}
		if _, err := h.db.Exec(context.Background(), `UPDATE mails SET deleted_from=`+deletedFromExpr+`, is_deleted = true, is_sent=false, is_starred=false, is_archived=false, is_junk=false, snoozed_until=NULL WHERE id::text = ANY($1) AND is_draft = false AND mailbox_id IN (SELECT id FROM mailboxes WHERE user_id=$2)`, req.IDs, userID); err != nil {
			return fiber.NewError(500, "failed to move mails to deleted")
		}
	}
	return c.JSON(fiber.Map{"message": "moved_to_deleted"})
}

func (h *MailHandler) BatchDeleteSent(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if len(req.IDs) > 0 {
		draftIDs, err := h.hardDeleteDraftMailIDs(context.Background(), userID, req.IDs)
		if err != nil {
			return fiber.NewError(500, "failed to delete draft mails")
		}
		if len(draftIDs) > 0 {
			deletedDraftSet := make(map[string]struct{}, len(draftIDs))
			for _, draftID := range draftIDs {
				deletedDraftSet[draftID] = struct{}{}
			}
			filteredIDs := make([]string, 0, len(req.IDs))
			for _, id := range req.IDs {
				if _, exists := deletedDraftSet[id]; !exists {
					filteredIDs = append(filteredIDs, id)
				}
			}
			req.IDs = filteredIDs
		}
		if len(req.IDs) == 0 {
			return c.JSON(fiber.Map{"message": "moved_to_deleted"})
		}
		if _, err := h.db.Exec(context.Background(), `UPDATE mails SET deleted_from=`+deletedFromExpr+`, is_deleted = true, is_sent=false, is_starred=false, is_archived=false, is_junk=false, snoozed_until=NULL WHERE id::text = ANY($1) AND is_draft = false AND mailbox_id IN (SELECT id FROM mailboxes WHERE user_id=$2)`, req.IDs, userID); err != nil {
			return fiber.NewError(500, "failed to move sent mails to deleted")
		}
	}
	return c.JSON(fiber.Map{"message": "moved_to_deleted"})
}

func (h *MailHandler) BatchUpdate(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var req struct {
		IDs       []string `json:"ids"`
		IsRead    *bool    `json:"is_read"`
		IsReadAlt *bool    `json:"isRead"`
		Folder    *string  `json:"folder"`
		IsDeleted *bool    `json:"is_deleted"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if len(req.IDs) > 0 {
		if req.Folder != nil {
			switch *req.Folder {
			case "archived":
				if _, err := h.db.Exec(context.Background(), `UPDATE mails SET is_archived = true, is_draft=false, is_sent=false, is_starred=false, is_junk = false, snoozed_until = NULL, deleted_from=NULL WHERE id::text = ANY($1) AND is_deleted = false AND is_draft=false AND mailbox_id IN (SELECT id FROM mailboxes WHERE user_id=$2)`, req.IDs, userID); err != nil {
					return fiber.NewError(500, "failed to archive mails")
				}
			case "trash", "deleted":
				if _, err := h.db.Exec(context.Background(), `UPDATE mails SET deleted_from=`+deletedFromExpr+`, is_deleted = true, is_sent=false, is_starred=false, is_archived = false, is_junk = false, snoozed_until = NULL WHERE id::text = ANY($1) AND is_draft = false AND mailbox_id IN (SELECT id FROM mailboxes WHERE user_id=$2)`, req.IDs, userID); err != nil {
					return fiber.NewError(500, "failed to move mails to trash")
				}
			case "restore":
				if _, err := h.db.Exec(context.Background(), `UPDATE mails SET is_deleted=false, is_draft=false, is_sent=false, is_archived=false, is_junk=false, is_starred=false, snoozed_until=NULL, deleted_from=NULL WHERE id::text = ANY($1) AND mailbox_id IN (SELECT id FROM mailboxes WHERE user_id=$2)`, req.IDs, userID); err != nil {
					return fiber.NewError(500, "failed to restore mails")
				}
			case "inbox", "active":
				if _, err := h.db.Exec(context.Background(), `UPDATE mails SET is_deleted=false, is_draft=false, is_sent=false, is_archived=false, is_junk=false, is_starred=false, snoozed_until=NULL, deleted_from=NULL WHERE id::text = ANY($1) AND mailbox_id IN (SELECT id FROM mailboxes WHERE user_id=$2)`, req.IDs, userID); err != nil {
					return fiber.NewError(500, "failed to move mails to inbox")
				}
			case "spam", "junk":
				if _, err := h.db.Exec(context.Background(), `UPDATE mails SET is_junk = true, is_archived = false, is_draft=false, is_sent=false, is_starred=false, snoozed_until = NULL, deleted_from=NULL WHERE id::text = ANY($1) AND is_deleted = false AND is_draft=false AND mailbox_id IN (SELECT id FROM mailboxes WHERE user_id=$2)`, req.IDs, userID); err != nil {
					return fiber.NewError(500, "failed to move mails to junk")
				}
			}
		}

		isRead := req.IsRead
		if req.IsReadAlt != nil {
			isRead = req.IsReadAlt
		}
		if isRead != nil {
			if _, err := h.db.Exec(context.Background(), `UPDATE mails SET is_read = $1 WHERE id::text = ANY($2) AND mailbox_id IN (SELECT id FROM mailboxes WHERE user_id=$3)`, *isRead, req.IDs, userID); err != nil {
				return fiber.NewError(500, "failed to update read state")
			}
		}

		if req.IsDeleted != nil && req.Folder == nil {
			if *req.IsDeleted {
				if _, err := h.db.Exec(context.Background(), `UPDATE mails SET deleted_from=`+deletedFromExpr+`, is_deleted = true, is_sent=false, is_starred=false, is_archived=false, is_junk=false, snoozed_until=NULL WHERE id::text = ANY($1) AND is_draft = false AND mailbox_id IN (SELECT id FROM mailboxes WHERE user_id=$2)`, req.IDs, userID); err != nil {
					return fiber.NewError(500, "failed to move mails to trash")
				}
			} else {
				if _, err := h.db.Exec(context.Background(), `UPDATE mails SET is_deleted=false, is_draft=false, is_sent=false, is_archived=false, is_junk=false, is_starred=false, snoozed_until=NULL, deleted_from=NULL WHERE id::text = ANY($1) AND mailbox_id IN (SELECT id FROM mailboxes WHERE user_id=$2)`, req.IDs, userID); err != nil {
					return fiber.NewError(500, "failed to restore mails")
				}
			}
		}
	}
	return c.JSON(fiber.Map{"message": "updated"})
}
func (h *MailHandler) BatchMarkRead(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var req struct {
		IDs    []string `json:"ids"`
		IsRead bool     `json:"isRead"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if len(req.IDs) > 0 {
		h.db.Exec(context.Background(), `UPDATE mails SET is_read = $1 WHERE id::text = ANY($2) AND mailbox_id IN (SELECT id FROM mailboxes WHERE user_id=$3)`, req.IsRead, req.IDs, userID)
	}
	return c.JSON(fiber.Map{"message": "updated"})
}

func (h *MailHandler) BatchArchive(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	if len(req.IDs) > 0 {
		h.db.Exec(context.Background(), `UPDATE mails SET is_archived = true, is_draft=false, is_sent=false, is_starred=false, is_junk = false, snoozed_until = NULL, deleted_from=NULL WHERE id::text = ANY($1) AND is_deleted = false AND is_draft=false AND mailbox_id IN (SELECT id FROM mailboxes WHERE user_id=$2)`, req.IDs, userID)
	}
	return c.JSON(fiber.Map{"message": "updated"})
}

// resolveMailboxForUser 濠电偛顕慨鏉懨规搴″灊闁规鍠掗崑?ids 濠电偞鍨堕幖鈺呭储閼恒儳鐝舵慨妞诲亾鐎规洘宀稿鍓佹崉閵婏箑澧ゅ┑鐐茬摠缁苯顫濋敃鍌ゆ晪婵鍩栭崑銊╂煏婵犲繒鐣遍柣鎾存礋閺?mailbox_id闂備焦瀵х粙鎴︽偋婵犲啰鐝堕柟鐑橆殕閻撳倿鐓崶銊︹拹闁诡垱鐟ラ湁闁挎繂妫涢惌搴ｇ磼閸撲礁鏋涚€规洘绻堥崺锛勨偓锝庡墰椤?
func (h *MailHandler) resolveMailboxForUser(ctx context.Context, userID string, ids []string) (string, error) {
	var mbID string
	err := h.db.QueryRow(ctx, `
		SELECT m.mailbox_id::text
		FROM mails m
		JOIN mailboxes mb ON mb.id = m.mailbox_id
		WHERE m.id::text = ANY($1) AND mb.user_id::text = $2
		LIMIT 1
	`, ids, userID).Scan(&mbID)
	return mbID, err
}

func (h *MailHandler) Import(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	mailboxID := strings.TrimSpace(c.Params("id"))
	if mailboxID == "" {
		mailboxID = strings.TrimSpace(c.FormValue("mailbox_id"))
	}
	if mailboxID == "" {
		return fiber.NewError(400, "mailbox id required")
	}

	var mailboxAddr string
	if err := h.db.QueryRow(context.Background(), `
		SELECT lower(address)
		FROM mailboxes
		WHERE id::text = $1 AND user_id::text = $2
	`, mailboxID, userID).Scan(&mailboxAddr); err != nil {
		return fiber.NewError(404, "mailbox not found")
	}

	fileHeader, err := c.FormFile("file")
	if err != nil {
		return fiber.NewError(400, "file required")
	}
	if fileHeader.Size > 100*1024*1024 {
		return fiber.NewError(400, "file too large")
	}

	file, err := fileHeader.Open()
	if err != nil {
		return fiber.NewError(400, "failed to open file")
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		return fiber.NewError(400, "failed to read file")
	}

	imported := 0
	quotaReached := false
	lowerName := strings.ToLower(fileHeader.Filename)
	if strings.HasSuffix(lowerName, ".zip") {
		reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return fiber.NewError(400, "invalid zip file")
		}
		var totalUncompressed uint64
		processedEntries := 0
		for _, entry := range reader.File {
			if entry.FileInfo().IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name), ".eml") {
				continue
			}
			processedEntries++
			if processedEntries > 10000 {
				break
			}
			if entry.UncompressedSize64 > 25*1024*1024 {
				continue
			}
			if totalUncompressed+entry.UncompressedSize64 > 100*1024*1024 {
				break
			}
			totalUncompressed += entry.UncompressedSize64
			rc, err := entry.Open()
			if err != nil {
				continue
			}
			raw, readErr := io.ReadAll(rc)
			_ = rc.Close()
			if readErr != nil {
				continue
			}
			if err := h.importRawMail(context.Background(), mailboxID, mailboxAddr, raw); err == nil {
				imported++
			} else if errors.Is(err, userquota.ErrStorageQuotaExceeded) {
				quotaReached = true
				break
			}
		}
	} else {
		if err := h.importRawMail(context.Background(), mailboxID, mailboxAddr, data); err != nil {
			if errors.Is(err, userquota.ErrStorageQuotaExceeded) {
				return fiber.NewError(413, "存储空间不足，请删除邮件或附件后重试")
			}
			return fiber.NewError(400, "failed to import mail: "+err.Error())
		}
		imported = 1
	}

	return c.JSON(fiber.Map{"message": "imported", "count": imported, "storage_quota_reached": quotaReached})
}

func (h *MailHandler) importRawMail(ctx context.Context, mailboxID, mailboxAddr string, raw []byte) error {
	msg, err := nmsmtp.ParseMessage(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	receivedAt := msg.Date
	if receivedAt.IsZero() {
		receivedAt = time.Now()
	}
	toAddrs := msg.To
	if len(toAddrs) == 0 {
		toAddrs = []string{mailboxAddr}
	}
	ccAddrs := msg.Cc
	if ccAddrs == nil {
		ccAddrs = []string{}
	}
	bccAddrs := msg.Bcc
	if bccAddrs == nil {
		bccAddrs = []string{}
	}
	auth := mailpkg.ParseAuthResults(msg.AuthResults)
	storageIncrease := int64(len(raw))
	for _, att := range msg.Attachments {
		storageIncrease += int64(len(att.Data))
	}
	type storedImportAttachment struct {
		filename, contentType, objectName, contentID string
		sizeBytes                                    int64
		inline                                       bool
	}
	storedAttachments := make([]storedImportAttachment, 0, len(msg.Attachments))
	cleanupStoredAttachments := func() {
		for _, att := range storedAttachments {
			if att.objectName != "" {
				_ = storage.DeleteAttachment(context.Background(), h.db, att.objectName)
			}
		}
	}
	for _, att := range msg.Attachments {
		objectName, _, err := storage.PutAttachment(ctx, h.db, att.Filename, bytes.NewReader(att.Data), int64(len(att.Data)), att.ContentType)
		if err != nil {
			cleanupStoredAttachments()
			return err
		}
		storedAttachments = append(storedAttachments, storedImportAttachment{
			filename: att.Filename, contentType: att.ContentType, objectName: objectName,
			contentID: att.ContentID, sizeBytes: int64(len(att.Data)), inline: att.Inline,
		})
	}

	tx, err := h.db.Begin(ctx)
	if err != nil {
		cleanupStoredAttachments()
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := userquota.LockMailboxAndCheckAdditional(ctx, tx, mailboxID, storageIncrease); err != nil {
		cleanupStoredAttachments()
		return err
	}

	var mailID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO mails (
			mailbox_id, message_id,
			from_addr, from_name,
			to_addrs, cc_addrs, bcc_addrs, reply_to,
			subject, body_text, body_html,
			size_bytes, has_attachment,
			is_read, is_draft, is_sent,
			spf_pass, dkim_pass, dmarc_pass, auth_results,
			received_at
		) VALUES (
			$1, $2,
			$3, $4,
			$5, $6, $7, $8,
			$9, $10, $11,
			$12, $13,
			true, false, false,
			$14, $15, $16, $17,
			$18
		) RETURNING id::text`,
		mailboxID, nullableString(msg.MessageID),
		msg.From, nullableString(msg.FromName),
		toAddrs, ccAddrs, bccAddrs, nullableString(msg.ReplyTo),
		msg.Subject, nullableString(msg.BodyText), nullableString(msg.BodyHTML),
		int64(len(raw)), len(msg.Attachments) > 0,
		auth.SPFPass, auth.DKIMPass, auth.DMARCPass, nullableString(msg.AuthResults),
		receivedAt,
	).Scan(&mailID); err != nil {
		cleanupStoredAttachments()
		return err
	}

	if len(storedAttachments) > 0 {
		for _, att := range storedAttachments {
			if _, err := tx.Exec(ctx, `
				INSERT INTO attachments (mail_id, filename, content_type, size_bytes, storage_path, is_inline, content_id)
				VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''))`,
				mailID, att.filename, att.contentType, att.sizeBytes, att.objectName, att.inline, att.contentID,
			); err != nil {
				cleanupStoredAttachments()
				return err
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		cleanupStoredAttachments()
		return err
	}
	return nil
}

func nullableString(value string) interface{} {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}

func (h *MailHandler) ExportMailbox(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	mailboxID := c.Params("id")
	if mailboxID == "" {
		return fiber.NewError(400, "mailbox id required")
	}

	var mailboxAddr string
	err := h.db.QueryRow(context.Background(), `
		SELECT lower(address)
		FROM mailboxes
		WHERE id::text = $1 AND user_id::text = $2
	`, mailboxID, userID).Scan(&mailboxAddr)
	if err != nil {
		return fiber.NewError(404, "mailbox not found")
	}

	rows, err := h.db.Query(context.Background(), `
		SELECT
			id::text,
			COALESCE(message_id, ''),
			COALESCE(from_addr, ''),
			COALESCE(from_name, ''),
			COALESCE(to_addrs, ARRAY[]::text[]),
			COALESCE(cc_addrs, ARRAY[]::text[]),
			COALESCE(bcc_addrs, ARRAY[]::text[]),
			COALESCE(reply_to, ''),
			COALESCE(subject, ''),
			COALESCE(body_text, ''),
			COALESCE(body_html, ''),
			COALESCE(received_at, created_at, NOW())
		FROM mails
		WHERE mailbox_id::text = $1
		  AND is_deleted = false
		ORDER BY received_at DESC, created_at DESC
	`, mailboxID)
	if err != nil {
		return fiber.NewError(500, "failed to load mails")
	}
	defer rows.Close()

	var zipBuf bytes.Buffer
	zipWriter := zip.NewWriter(&zipBuf)
	exported := 0

	for rows.Next() {
		var msg clientproto.MailMessage
		var msgID string
		if err := rows.Scan(
			&msg.ID,
			&msg.MessageID,
			&msg.FromAddr,
			&msg.FromName,
			&msg.ToAddrs,
			&msg.CcAddrs,
			&msg.BccAddrs,
			&msg.ReplyTo,
			&msg.Subject,
			&msg.BodyText,
			&msg.BodyHTML,
			&msg.ReceivedAt,
		); err != nil {
			_ = zipWriter.Close()
			return fiber.NewError(500, "failed to scan mails")
		}
		msg.MailboxID = mailboxID

		attRows, err := h.db.Query(context.Background(), `
			SELECT id::text, filename, content_type, size_bytes, storage_path, is_inline, COALESCE(content_id, '')
			FROM attachments
			WHERE mail_id::text = $1
			ORDER BY created_at ASC, filename ASC
		`, msg.ID)
		if err != nil {
			_ = zipWriter.Close()
			return fiber.NewError(500, "failed to load attachments")
		}
		for attRows.Next() {
			var att clientproto.Attachment
			if err := attRows.Scan(&att.ID, &att.Filename, &att.ContentType, &att.SizeBytes, &att.StoragePath, &att.IsInline, &att.ContentID); err == nil {
				msg.Attachments = append(msg.Attachments, att)
			}
		}
		attRows.Close()

		raw, err := clientproto.BuildRawMessageWithStore(c.Context(), h.db, &msg, "./uploads")
		if err != nil {
			continue
		}

		msgID = strings.TrimSpace(msg.MessageID)
		if msgID == "" {
			msgID = msg.ID
		}
		fileName := fmt.Sprintf("%03d_%s_%s.eml", exported+1, msg.ReceivedAt.Format("20060102_150405"), sanitizeExportName(msg.Subject))
		if strings.TrimSpace(msg.Subject) == "" {
			fileName = fmt.Sprintf("%03d_%s_%s.eml", exported+1, msg.ReceivedAt.Format("20060102_150405"), sanitizeExportName(msgID))
		}

		entry, err := zipWriter.Create(fileName)
		if err != nil {
			_ = zipWriter.Close()
			return fiber.NewError(500, "failed to create zip entry")
		}
		if _, err := entry.Write(raw); err != nil {
			_ = zipWriter.Close()
			return fiber.NewError(500, "failed to write zip entry")
		}
		exported++
	}

	if err := rows.Err(); err != nil {
		_ = zipWriter.Close()
		return fiber.NewError(500, "failed to export mails")
	}
	if err := zipWriter.Close(); err != nil {
		return fiber.NewError(500, "failed to finalize zip")
	}

	archiveName := fmt.Sprintf("%s_%s.zip", sanitizeExportName(mailboxAddr), time.Now().Format("20060102"))
	c.Set("Content-Type", "application/zip")
	c.Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", archiveName))
	return c.SendStream(bytes.NewReader(zipBuf.Bytes()))
}

func sanitizeExportName(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "mail"
	}
	raw = strings.Map(func(r rune) rune {
		switch r {
		case '\\', '/', ':', '*', '?', '"', '<', '>', '|':
			return '_'
		default:
			return r
		}
	}, raw)
	raw = strings.ReplaceAll(raw, "\r", " ")
	raw = strings.ReplaceAll(raw, "\n", " ")
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "mail"
	}
	if len(raw) > 80 {
		raw = strings.TrimSpace(raw[:80])
	}
	return raw
}

func (h *MailHandler) Search(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	q := c.Query("q")
	if q == "" {
		return fiber.NewError(400, "query required")
	}
	rows, err := h.db.Query(context.Background(), `
		SELECT m.id, m.mailbox_id, m.from_addr, m.from_name, m.subject, m.received_at, m.is_read
		FROM mails m
		JOIN mailboxes mb ON mb.id = m.mailbox_id
		WHERE mb.user_id = $1
		  AND m.is_deleted = false
		  AND to_tsvector('simple', coalesce(m.subject,'') || ' ' || coalesce(m.from_addr,'') || ' ' || coalesce(m.body_text,''))
		      @@ plainto_tsquery('simple', $2)
		ORDER BY m.received_at DESC LIMIT 50
	`, userID, q)
	if err != nil {
		return err
	}
	defer rows.Close()
	var results []models.Mail
	for rows.Next() {
		var m models.Mail
		rows.Scan(&m.ID, &m.MailboxID, &m.FromAddr, &m.FromName, &m.Subject, &m.ReceivedAt, &m.IsRead)
		results = append(results, m)
	}
	if results == nil {
		results = []models.Mail{}
	}
	return c.JSON(results)
}

func (h *MailHandler) ListBlocked(c *fiber.Ctx) error {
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
	if err := h.db.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM blocked_mails bm
		JOIN mailboxes mb ON mb.id = bm.mailbox_id
		WHERE mb.user_id::text = $1
	`, userID).Scan(&total); err != nil {
		return fiber.NewError(500, "failed to count quarantined mail")
	}

	rows, err := h.db.Query(ctx, `
		SELECT bm.id::text, bm.mailbox_id::text,
		       COALESCE(bm.from_addr, ''), COALESCE(bm.to_addr, mb.address),
		       COALESCE(bm.subject, ''), COALESCE(bm.reason, 'spam'),
		       COALESCE(bm.risk_level, 'high'), COALESCE(bm.status, 'unavailable'),
		       COALESCE(NULLIF(bm.spam_report, ''), NULLIF(bm.reason, ''), 'spam'),
		       COALESCE(bm.received_at, NOW())
		FROM blocked_mails bm
		JOIN mailboxes mb ON mb.id = bm.mailbox_id
		WHERE mb.user_id::text = $1
		ORDER BY bm.received_at DESC, bm.id DESC
		LIMIT $2 OFFSET $3
	`, userID, pageSize, offset)
	if err != nil {
		return fiber.NewError(500, "failed to load quarantined mail")
	}
	defer rows.Close()
	blocked := make([]fiber.Map, 0, pageSize)
	for rows.Next() {
		var id, mailboxID, fromAddr, toAddr, subject, reason, riskLevel, status, matchedReason string
		var receivedAt time.Time
		if err := rows.Scan(&id, &mailboxID, &fromAddr, &toAddr, &subject, &reason, &riskLevel, &status, &matchedReason, &receivedAt); err != nil {
			return fiber.NewError(500, "failed to read quarantined mail")
		}
		blocked = append(blocked, fiber.Map{
			"id":            id,
			"mailboxId":     mailboxID,
			"fromAddress":   fromAddr,
			"toAddress":     toAddr,
			"subject":       subject,
			"category":      reason,
			"riskLevel":     riskLevel,
			"status":        status,
			"matchedReason": matchedReason,
			"createdAt":     receivedAt,
			"canRelease":    status == "pending",
		})
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(500, "failed to read quarantined mail")
	}
	return c.JSON(fiber.Map{"mails": blocked, "total": total, "page": page, "pageSize": pageSize})
}

func (h *MailHandler) ReleaseBlocked(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id := c.Params("id")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(500, "failed to begin quarantine release")
	}
	defer tx.Rollback(ctx)

	var mailboxID, toAddr, status, spamAction, spamSymbolsJSON, spamReport, authResults string
	var raw, rawSHA []byte
	var rawSize int64
	var receivedAt, updatedAt time.Time
	var spamScore float64
	var spfPass, dkimPass, dmarcPass *bool
	err = tx.QueryRow(ctx, `
		SELECT bm.mailbox_id::text, COALESCE(bm.to_addr, mb.address), bm.raw_message,
		       bm.raw_size, bm.raw_sha256, COALESCE(bm.status, 'unavailable'),
		       COALESCE(bm.received_at, NOW()), COALESCE(bm.updated_at, bm.received_at, NOW()),
		       COALESCE(bm.spam_score, 0), COALESCE(bm.spam_action, ''),
		       COALESCE(bm.spam_symbols, '{}'::jsonb)::text, COALESCE(bm.spam_report, ''),
		       bm.spf_pass, bm.dkim_pass, bm.dmarc_pass, COALESCE(bm.auth_results, '')
		FROM blocked_mails bm
		JOIN mailboxes mb ON mb.id = bm.mailbox_id
		WHERE bm.id::text = $1 AND mb.user_id::text = $2
		FOR UPDATE OF bm
		FOR KEY SHARE OF mb
	`, id, userID).Scan(
		&mailboxID, &toAddr, &raw, &rawSize, &rawSHA, &status,
		&receivedAt, &updatedAt, &spamScore, &spamAction, &spamSymbolsJSON, &spamReport,
		&spfPass, &dkimPass, &dmarcPass, &authResults,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(404, "quarantined mail not found")
	}
	if err != nil {
		return fiber.NewError(500, "failed to load quarantined mail")
	}
	if status == "unavailable" || len(raw) == 0 {
		return fiber.NewError(409, "this historical quarantine item has no stored message and cannot be released")
	}
	if status == "releasing" {
		if time.Since(updatedAt) < 2*time.Minute {
			return fiber.NewError(409, "quarantined mail is already being released")
		}
		// A previous request may have delivered the message and failed only while
		// deleting the quarantine row. The permanent fingerprint check closes
		// that crash window without creating a duplicate Inbox message.
		var alreadyDelivered bool
		if len(rawSHA) > 0 {
			if err := tx.QueryRow(ctx, `
				SELECT EXISTS(
					SELECT 1 FROM mails
					WHERE mailbox_id=$1 AND inbound_raw_sha256=$2 AND created_at >= $3
				)
			`, mailboxID, rawSHA, updatedAt).Scan(&alreadyDelivered); err != nil {
				return fiber.NewError(500, "failed to verify quarantine release")
			}
		}
		if alreadyDelivered {
			if _, err := tx.Exec(ctx, `DELETE FROM blocked_mails WHERE id::text=$1`, id); err != nil {
				return fiber.NewError(500, "failed to finalize quarantine release")
			}
			if err := tx.Commit(ctx); err != nil {
				return fiber.NewError(500, "failed to finalize quarantine release")
			}
			return c.JSON(fiber.Map{"message": "released"})
		}
	}
	if _, err := tx.Exec(ctx, `
		UPDATE blocked_mails SET status='releasing', updated_at=NOW() WHERE id::text=$1
	`, id); err != nil {
		return fiber.NewError(500, "failed to claim quarantined mail")
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(500, "failed to claim quarantined mail")
	}

	msg, err := nmsmtp.ParseMessage(bytes.NewReader(raw))
	if err != nil {
		resetCtx, resetCancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, _ = h.db.Exec(resetCtx, `
			UPDATE blocked_mails SET status='unavailable', updated_at=NOW()
			WHERE id::text=$1 AND status='releasing'
		`, id)
		resetCancel()
		return fiber.NewError(422, "stored quarantined message is invalid")
	}
	msg.SpamScore = spamScore
	msg.SpamAction = spamAction
	msg.SpamReport = spamReport
	msg.SPFPass = spfPass
	msg.DKIMPass = dkimPass
	msg.DMARCPass = dmarcPass
	msg.AuthResults = authResults
	if err := json.Unmarshal([]byte(spamSymbolsJSON), &msg.SpamSymbols); err != nil {
		msg.SpamSymbols = map[string]any{}
	}
	deliveryReceivedAt := receivedAt
	if !msg.Date.IsZero() {
		deliveryReceivedAt = msg.Date
	}

	if err := nmsmtp.StoreMailWithQuotaCredit(ctx, h.db, mailboxID, toAddr, msg, deliveryReceivedAt, raw, rawSize); err != nil {
		resetCtx, resetCancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, _ = h.db.Exec(resetCtx, `
			UPDATE blocked_mails SET status='pending', updated_at=NOW()
			WHERE id::text=$1 AND status='releasing'
		`, id)
		resetCancel()
		if errors.Is(err, userquota.ErrStorageQuotaExceeded) {
			return fiber.NewError(409, "storage quota is insufficient to release this message with its attachments")
		}
		log.Error().Err(err).Str("blocked_mail_id", id).Msg("failed to release quarantined mail")
		return fiber.NewError(500, "failed to deliver quarantined mail")
	}
	if _, err := h.db.Exec(ctx, `
		DELETE FROM blocked_mails
		WHERE id::text=$1 AND mailbox_id::text=$2 AND status='releasing'
	`, id, mailboxID); err != nil {
		return fiber.NewError(500, "message was delivered but quarantine cleanup is still pending")
	}
	return c.JSON(fiber.Map{"message": "released"})
}

func (h *MailHandler) DeleteBlocked(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id := c.Params("id")
	cmd, err := h.db.Exec(c.Context(), `
		DELETE FROM blocked_mails
		WHERE id::text=$1 AND status <> 'releasing'
		  AND mailbox_id IN (SELECT id FROM mailboxes WHERE user_id::text=$2)
	`, id, userID)
	if err != nil {
		return fiber.NewError(500, "failed to delete quarantined mail")
	}
	if cmd.RowsAffected() == 0 {
		var status string
		err := h.db.QueryRow(c.Context(), `
			SELECT bm.status FROM blocked_mails bm
			JOIN mailboxes mb ON mb.id=bm.mailbox_id
			WHERE bm.id::text=$1 AND mb.user_id::text=$2
		`, id, userID).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(404, "quarantined mail not found")
		}
		if err != nil {
			return fiber.NewError(500, "failed to inspect quarantined mail")
		}
		return fiber.NewError(409, "quarantined mail is currently being released")
	}
	return c.JSON(fiber.Map{"message": "deleted"})
}

func (h *MailHandler) GetBlocked(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	id := c.Params("id")
	var item struct {
		id, mailboxID, fromAddr, toAddr, subject, reason, riskLevel, status, matchedReason string
		raw                                                                                []byte
		receivedAt                                                                         time.Time
	}
	err := h.db.QueryRow(c.Context(), `
		SELECT bm.id::text, bm.mailbox_id::text,
		       COALESCE(bm.from_addr, ''), COALESCE(bm.to_addr, mb.address),
		       COALESCE(bm.subject, ''), COALESCE(bm.reason, 'spam'),
		       COALESCE(bm.risk_level, 'high'), COALESCE(bm.status, 'unavailable'),
		       COALESCE(NULLIF(bm.spam_report, ''), NULLIF(bm.reason, ''), 'spam'),
		       bm.raw_message, COALESCE(bm.received_at, NOW())
		FROM blocked_mails bm
		JOIN mailboxes mb ON mb.id = bm.mailbox_id
		WHERE bm.id::text = $1 AND mb.user_id::text = $2
	`, id, userID).Scan(
		&item.id, &item.mailboxID, &item.fromAddr, &item.toAddr, &item.subject,
		&item.reason, &item.riskLevel, &item.status, &item.matchedReason, &item.raw, &item.receivedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(404, "quarantined mail not found")
	}
	if err != nil {
		return fiber.NewError(500, "failed to load quarantined mail")
	}
	bodyText, bodyHTML := "", ""
	if len(item.raw) > 0 {
		if msg, parseErr := nmsmtp.ParseMessage(bytes.NewReader(item.raw)); parseErr == nil {
			bodyText = msg.BodyText
			bodyHTML = msg.BodyHTML
		}
	}
	return c.JSON(fiber.Map{
		"id":            item.id,
		"mailboxId":     item.mailboxID,
		"fromAddress":   item.fromAddr,
		"toAddress":     item.toAddr,
		"subject":       item.subject,
		"category":      item.reason,
		"riskLevel":     item.riskLevel,
		"status":        item.status,
		"matchedReason": item.matchedReason,
		"createdAt":     item.receivedAt,
		"bodyText":      bodyText,
		"bodyHtml":      bodyHTML,
		"canRelease":    item.status == "pending" && len(item.raw) > 0,
	})
}
