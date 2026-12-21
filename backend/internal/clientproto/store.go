package clientproto

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"net/textproto"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/storage"
	"github.com/nodemail/backend/internal/userquota"
	"golang.org/x/crypto/bcrypt"
)

type MailboxAuth struct {
	UserID          string
	MailboxID       string
	Address         string
	DisplayName     string
	ProtocolEnabled bool
	IsArchived      bool
	IsActive        bool
}

type Attachment struct {
	ID          string
	Filename    string
	ContentType string
	SizeBytes   int64
	StoragePath string
	IsInline    bool
	ContentID   string
}

type MailMessage struct {
	ID         string
	MailboxID  string
	MessageID  string
	FromAddr   string
	FromName   string
	ToAddrs    []string
	CcAddrs    []string
	BccAddrs   []string
	ReplyTo    string
	Subject    string
	InReplyTo  string   // In-Reply-To header (parent Message-ID) for replies
	References []string // References chain for replies
	BodyText   string
	BodyHTML   string
	IsRead     bool
	IsStarred  bool
	IsDeleted  bool
	IsDraft    bool
	IsSent     bool
	IsJunk     bool
	IsArchived bool
	ReceivedAt time.Time
	IMAPUID    int64
	SizeBytes  int64
	// BodyTextLen/BodyHTMLLen hold the OCTET length of body_text/body_html
	// (octet_length, i.e. bytes — not characters) so IMAP BODYSTRUCTURE sizes
	// match the bytes actually transmitted. Populated even in header-only mode
	// where BodyText/BodyHTML are empty. Used by buildBodyStructureFromMsg.
	BodyTextLen int
	BodyHTMLLen int
	Attachments []Attachment
}

func AuthenticateMailbox(ctx context.Context, db *pgxpool.Pool, username, password string) (*MailboxAuth, error) {
	username = strings.ToLower(strings.TrimSpace(username))
	password = strings.TrimSpace(password)
	if username == "" || password == "" {
		return nil, fmt.Errorf("invalid credentials")
	}

	rows, err := db.Query(ctx, `
		SELECT
			u.id::text,
			mb.id::text,
			lower(mb.address),
			COALESCE(mb.display_name, ''),
			ap.password_hash,
			COALESCE(mb.protocol_enabled, true),
			mb.is_archived,
			COALESCE(u.is_active, true)
		FROM app_passwords ap
		JOIN mailboxes mb ON mb.id = ap.mailbox_id
		JOIN users u ON u.id = mb.user_id
		WHERE lower(mb.address) = $1
	`, username)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			auth         MailboxAuth
			passwordHash string
		)
		if err := rows.Scan(
			&auth.UserID, &auth.MailboxID, &auth.Address, &auth.DisplayName,
			&passwordHash, &auth.ProtocolEnabled, &auth.IsArchived, &auth.IsActive,
		); err != nil {
			continue
		}
		if !auth.ProtocolEnabled || auth.IsArchived || !auth.IsActive {
			return nil, fmt.Errorf("mailbox not available")
		}
		if bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(password)) == nil {
			_, _ = db.Exec(ctx, `UPDATE app_passwords SET last_used_at=NOW() WHERE mailbox_id=$1 AND password_hash=$2`, auth.MailboxID, passwordHash)
			return &auth, nil
		}
	}

	return nil, fmt.Errorf("invalid credentials")
}

func ListFolderNames(ctx context.Context, db *pgxpool.Pool, mailboxID string) ([]string, error) {
	rows, err := db.Query(ctx, `SELECT name FROM folders WHERE mailbox_id=$1 ORDER BY name`, mailboxID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	names := []string{}
	for rows.Next() {
		var name string
		if rows.Scan(&name) == nil {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		names = []string{"INBOX", "Sent", "Drafts", "Junk", "Trash", "Archive"}
	}
	return names, nil
}

func ListMessages(ctx context.Context, db *pgxpool.Pool, mailboxID, folderName string) ([]MailMessage, error) {
	return listMessagesInternal(ctx, db, mailboxID, folderName, true)
}

// ListMessageHeaders loads only per-message metadata (no body_text/body_html, no
// attachment bytes). Use this for IMAP requests that only need FLAGS/UID/ENVELOPE.
func ListMessageHeaders(ctx context.Context, db *pgxpool.Pool, mailboxID, folderName string) ([]MailMessage, error) {
	return listMessagesInternal(ctx, db, mailboxID, folderName, false)
}

func listMessagesInternal(ctx context.Context, db *pgxpool.Pool, mailboxID, folderName string, withBody bool) ([]MailMessage, error) {
	folderName = strings.TrimSpace(folderName)

	bodyTextCol := `COALESCE(m.body_text, '')`
	bodyHTMLCol := `COALESCE(m.body_html, '')`
	if !withBody {
		bodyTextCol = `''`
		bodyHTMLCol = `''`
	}

	query := `
		SELECT
			m.id::text, mb.id::text, COALESCE(m.message_id, ''),
			COALESCE(m.from_addr, ''), COALESCE(m.from_name, ''),
			COALESCE(m.to_addrs, '{}'::text[]), COALESCE(m.cc_addrs, '{}'::text[]), COALESCE(m.bcc_addrs, '{}'::text[]),
			COALESCE(m.reply_to, ''), COALESCE(m.subject, ''), ` + bodyTextCol + `, ` + bodyHTMLCol + `,
			COALESCE(m.is_read, false), COALESCE(m.is_starred, false), COALESCE(m.is_deleted, false),
			COALESCE(m.is_draft, false), COALESCE(m.is_sent, false), COALESCE(m.is_junk, false), COALESCE(m.is_archived, false),
			COALESCE(m.received_at, NOW()),
			COALESCE(m.imap_uid, 0),
			COALESCE(m.size_bytes, 0),
			COALESCE(octet_length(m.body_text), 0),
			COALESCE(octet_length(m.body_html), 0)
		FROM mails m
		JOIN mailboxes mb ON mb.id = m.mailbox_id
		WHERE mb.id = $1
	`
	args := []interface{}{mailboxID}
	switch strings.ToUpper(folderName) {
	case "INBOX":
		query += ` AND COALESCE(m.is_deleted, false)=false AND COALESCE(m.is_sent, false)=false AND COALESCE(m.is_draft, false)=false AND COALESCE(m.is_junk, false)=false AND COALESCE(m.is_archived, false)=false AND m.snoozed_until IS NULL`
	case "SENT":
		query += ` AND COALESCE(m.is_sent, false)=true AND COALESCE(m.is_deleted, false)=false AND COALESCE(m.is_draft, false)=false`
	case "DRAFTS":
		query += ` AND COALESCE(m.is_draft, false)=true AND COALESCE(m.is_deleted, false)=false`
	case "JUNK":
		query += ` AND COALESCE(m.is_junk, false)=true AND COALESCE(m.is_deleted, false)=false AND COALESCE(m.is_draft, false)=false`
	case "TRASH":
		query += ` AND COALESCE(m.is_deleted, false)=true AND COALESCE(m.is_draft, false)=false`
	case "ARCHIVE":
		query += ` AND COALESCE(m.is_archived, false)=true AND COALESCE(m.is_deleted, false)=false AND COALESCE(m.is_draft, false)=false`
	default:
		query += ` AND COALESCE(m.is_deleted, false)=false AND COALESCE(m.is_draft, false)=false AND m.folder_id = (SELECT id FROM folders WHERE mailbox_id=$1 AND name=$2 LIMIT 1)`
		args = append(args, folderName)
	}
	query += ` ORDER BY m.received_at ASC, m.created_at ASC`

	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var messages []MailMessage
	var mailIDs []string
	for rows.Next() {
		var msg MailMessage
		if err := rows.Scan(
			&msg.ID, &msg.MailboxID, &msg.MessageID,
			&msg.FromAddr, &msg.FromName,
			&msg.ToAddrs, &msg.CcAddrs, &msg.BccAddrs,
			&msg.ReplyTo, &msg.Subject, &msg.BodyText, &msg.BodyHTML,
			&msg.IsRead, &msg.IsStarred, &msg.IsDeleted,
			&msg.IsDraft, &msg.IsSent, &msg.IsJunk, &msg.IsArchived,
			&msg.ReceivedAt,
			&msg.IMAPUID,
			&msg.SizeBytes,
			&msg.BodyTextLen,
			&msg.BodyHTMLLen,
		); err != nil {
			continue
		}
		messages = append(messages, msg)
		mailIDs = append(mailIDs, msg.ID)
	}
	rows.Close()

	// Batch load all attachments in a single query instead of N+1 queries.
	attMap, _ := batchLoadAttachments(ctx, db, mailIDs, withBody)
	for i := range messages {
		messages[i].Attachments = attMap[messages[i].ID]
	}

	return messages, nil
}

func GetMessageByID(ctx context.Context, db *pgxpool.Pool, mailID string) (*MailMessage, error) {
	var msg MailMessage
	err := db.QueryRow(ctx, `
		SELECT
			m.id::text, mb.id::text, COALESCE(m.message_id, ''),
			COALESCE(m.from_addr, ''), COALESCE(m.from_name, ''),
			COALESCE(m.to_addrs, '{}'::text[]), COALESCE(m.cc_addrs, '{}'::text[]), COALESCE(m.bcc_addrs, '{}'::text[]),
			COALESCE(m.reply_to, ''), COALESCE(m.subject, ''), COALESCE(m.body_text, ''), COALESCE(m.body_html, ''),
			COALESCE(m.is_read, false), COALESCE(m.is_starred, false), COALESCE(m.is_deleted, false),
			COALESCE(m.is_draft, false), COALESCE(m.is_sent, false), COALESCE(m.is_junk, false), COALESCE(m.is_archived, false),
			COALESCE(m.received_at, NOW()),
			COALESCE(m.imap_uid, 0)
		FROM mails m
		JOIN mailboxes mb ON mb.id = m.mailbox_id
		WHERE m.id = $1
	`, mailID).Scan(
		&msg.ID, &msg.MailboxID, &msg.MessageID,
		&msg.FromAddr, &msg.FromName,
		&msg.ToAddrs, &msg.CcAddrs, &msg.BccAddrs,
		&msg.ReplyTo, &msg.Subject, &msg.BodyText, &msg.BodyHTML,
		&msg.IsRead, &msg.IsStarred, &msg.IsDeleted,
		&msg.IsDraft, &msg.IsSent, &msg.IsJunk, &msg.IsArchived,
		&msg.ReceivedAt,
		&msg.IMAPUID,
	)
	if err != nil {
		return nil, err
	}
	msg.Attachments, _ = listAttachments(ctx, db, msg.ID)
	return &msg, nil
}

// GetFullMessagesByIDs returns complete messages (with body_text/body_html and attachments)
// for a specific set of mail IDs. Used for targeted body fetch without loading the whole mailbox.
func GetFullMessagesByIDs(ctx context.Context, db *pgxpool.Pool, mailIDs []string) ([]MailMessage, error) {
	if len(mailIDs) == 0 {
		return nil, nil
	}
	rows, err := db.Query(ctx, `
		SELECT
			m.id::text, mb.id::text, COALESCE(m.message_id, ''),
			COALESCE(m.from_addr, ''), COALESCE(m.from_name, ''),
			COALESCE(m.to_addrs, '{}'::text[]), COALESCE(m.cc_addrs, '{}'::text[]), COALESCE(m.bcc_addrs, '{}'::text[]),
			COALESCE(m.reply_to, ''), COALESCE(m.subject, ''),
			COALESCE(m.body_text, ''), COALESCE(m.body_html, ''),
			COALESCE(m.is_read, false), COALESCE(m.is_starred, false), COALESCE(m.is_deleted, false),
			COALESCE(m.is_draft, false), COALESCE(m.is_sent, false), COALESCE(m.is_junk, false), COALESCE(m.is_archived, false),
			COALESCE(m.received_at, NOW()),
			COALESCE(m.imap_uid, 0),
			COALESCE(m.size_bytes, 0),
			COALESCE(octet_length(m.body_text), 0),
			COALESCE(octet_length(m.body_html), 0)
		FROM mails m
		JOIN mailboxes mb ON mb.id = m.mailbox_id
		WHERE m.id = ANY($1)
		ORDER BY m.received_at ASC, m.created_at ASC
	`, mailIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var messages []MailMessage
	var ids []string
	for rows.Next() {
		var msg MailMessage
		if err := rows.Scan(
			&msg.ID, &msg.MailboxID, &msg.MessageID,
			&msg.FromAddr, &msg.FromName,
			&msg.ToAddrs, &msg.CcAddrs, &msg.BccAddrs,
			&msg.ReplyTo, &msg.Subject, &msg.BodyText, &msg.BodyHTML,
			&msg.IsRead, &msg.IsStarred, &msg.IsDeleted,
			&msg.IsDraft, &msg.IsSent, &msg.IsJunk, &msg.IsArchived,
			&msg.ReceivedAt, &msg.IMAPUID, &msg.SizeBytes, &msg.BodyTextLen, &msg.BodyHTMLLen,
		); err != nil {
			continue
		}
		messages = append(messages, msg)
		ids = append(ids, msg.ID)
	}
	rows.Close()
	attMap, _ := batchLoadAttachments(ctx, db, ids, true)
	for i := range messages {
		messages[i].Attachments = attMap[messages[i].ID]
	}
	return messages, nil
}

func SyntheticUID(mailID string) uint32 {
	parsed, err := uuid.Parse(mailID)
	if err != nil {
		var sum uint32
		for _, ch := range []byte(mailID) {
			sum = (sum * 33) + uint32(ch)
		}
		if sum == 0 {
			sum = 1
		}
		return sum
	}
	var uid uint32
	for i := 0; i < 4; i++ {
		uid = (uid << 8) | uint32(parsed[i])
	}
	if uid == 0 {
		uid = 1
	}
	return uid
}

// SyntheticUIDFromItem 优先用稳定的 imap_uid,没有时退回旧哈希
func SyntheticUIDFromItem(item *MailMessage) uint32 {
	if item != nil && item.IMAPUID > 0 {
		return uint32(item.IMAPUID)
	}
	if item == nil {
		return 1
	}
	return SyntheticUID(item.ID)
}

func BuildRawMessage(msg *MailMessage, uploadsDir string) ([]byte, error) {
	return BuildRawMessageWithStore(context.Background(), nil, msg, uploadsDir)
}

func BuildRawMessageWithStore(ctx context.Context, db *pgxpool.Pool, msg *MailMessage, uploadsDir string) ([]byte, error) {
	return buildRawMessageWithStore(ctx, db, msg, uploadsDir, false, nil)
}

func BuildRawMessageWithStoreStrict(ctx context.Context, db *pgxpool.Pool, msg *MailMessage, uploadsDir string) ([]byte, error) {
	return buildRawMessageWithStore(ctx, db, msg, uploadsDir, true, nil)
}

// BuildRawMessagePartial builds the raw MIME message but only reads and
// base64-encodes the attachment bytes for which includeAttachment(index)
// returns true. Skipped attachments keep their MIME part header (so the part
// tree and section paths stay identical) but carry an empty body. This avoids
// loading large attachments from storage when a client (e.g. iPhone Mail) only
// fetches the text/html body sections. Passing a nil predicate includes all.
func BuildRawMessagePartial(ctx context.Context, db *pgxpool.Pool, msg *MailMessage, uploadsDir string, includeAttachment func(index int) bool) ([]byte, error) {
	return buildRawMessageWithStore(ctx, db, msg, uploadsDir, false, includeAttachment)
}

func buildRawMessageWithStore(ctx context.Context, db *pgxpool.Pool, msg *MailMessage, uploadsDir string, strictAttachments bool, includeAttachment func(index int) bool) ([]byte, error) {
	headers := textproto.MIMEHeader{}
	headers.Set("From", formatAddress(msg.FromName, msg.FromAddr))
	headers.Set("To", strings.Join(msg.ToAddrs, ", "))
	if len(msg.CcAddrs) > 0 {
		headers.Set("Cc", strings.Join(msg.CcAddrs, ", "))
	}
	if msg.ReplyTo != "" {
		headers.Set("Reply-To", msg.ReplyTo)
	}
	// RFC 5322 header values must be US-ASCII. A raw UTF-8 subject is not only
	// illegal, it invites gateways to re-encode the header in transit, which
	// invalidates the DKIM signature covering it. QEncoding leaves pure-ASCII
	// subjects untouched.
	headers.Set("Subject", mime.QEncoding.Encode("utf-8", msg.Subject))
	headers.Set("Date", msg.ReceivedAt.Format(time.RFC1123Z))
	if msg.MessageID != "" {
		headers.Set("Message-ID", ensureAngle(msg.MessageID))
	}
	if msg.InReplyTo != "" {
		headers.Set("In-Reply-To", ensureAngle(msg.InReplyTo))
	}
	if len(msg.References) > 0 {
		refs := make([]string, 0, len(msg.References))
		for _, r := range msg.References {
			if r = strings.TrimSpace(r); r != "" {
				refs = append(refs, ensureAngle(r))
			}
		}
		if len(refs) > 0 {
			headers.Set("References", strings.Join(refs, " "))
		}
	}
	headers.Set("MIME-Version", "1.0")

	var out bytes.Buffer
	writeHeaders(&out, headers)

	if len(msg.Attachments) == 0 && msg.BodyHTML == "" {
		out.WriteString("Content-Type: text/plain; charset=utf-8\r\n")
		out.WriteString("Content-Transfer-Encoding: 8bit\r\n\r\n")
		out.WriteString(msg.BodyText)
		return out.Bytes(), nil
	}

	mixed := multipart.NewWriter(&out)
	out.WriteString("Content-Type: multipart/mixed; boundary=" + strconv.Quote(mixed.Boundary()) + "\r\n\r\n")

	if msg.BodyHTML != "" {
		var alt bytes.Buffer
		altWriter := multipart.NewWriter(&alt)
		partHeader := textproto.MIMEHeader{}
		partHeader.Set("Content-Type", "multipart/alternative; boundary="+strconv.Quote(altWriter.Boundary()))
		part, _ := mixed.CreatePart(partHeader)

		if msg.BodyText != "" {
			textHeader := textproto.MIMEHeader{}
			textHeader.Set("Content-Type", "text/plain; charset=utf-8")
			textHeader.Set("Content-Transfer-Encoding", "8bit")
			textPart, _ := altWriter.CreatePart(textHeader)
			_, _ = textPart.Write([]byte(msg.BodyText))
		}
		htmlHeader := textproto.MIMEHeader{}
		htmlHeader.Set("Content-Type", "text/html; charset=utf-8")
		htmlHeader.Set("Content-Transfer-Encoding", "8bit")
		htmlPart, _ := altWriter.CreatePart(htmlHeader)
		_, _ = htmlPart.Write([]byte(msg.BodyHTML))
		_ = altWriter.Close()
		_, _ = part.Write(alt.Bytes())
	} else {
		textHeader := textproto.MIMEHeader{}
		textHeader.Set("Content-Type", "text/plain; charset=utf-8")
		textHeader.Set("Content-Transfer-Encoding", "8bit")
		textPart, _ := mixed.CreatePart(textHeader)
		_, _ = textPart.Write([]byte(msg.BodyText))
	}

	for i, att := range msg.Attachments {
		partHeader := textproto.MIMEHeader{}
		contentType := att.ContentType
		if contentType == "" {
			contentType = mime.TypeByExtension(strings.ToLower(filepathExt(att.Filename)))
		}
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		partHeader.Set("Content-Type", contentType+`; name=`+strconv.Quote(att.Filename))
		partHeader.Set("Content-Disposition", `attachment; filename=`+strconv.Quote(att.Filename))
		partHeader.Set("Content-Transfer-Encoding", "base64")
		if att.ContentID != "" {
			partHeader.Set("Content-ID", att.ContentID)
		}
		part, _ := mixed.CreatePart(partHeader)
		// Skip reading/encoding attachment bytes the caller did not request.
		// The empty part body keeps the MIME tree shape so other section
		// paths (text/html body) resolve correctly.
		if includeAttachment != nil && !includeAttachment(i) {
			continue
		}
		raw, err := readAttachmentBytes(ctx, db, uploadsDir, att.StoragePath)
		if err != nil {
			if strictAttachments {
				return nil, fmt.Errorf("read attachment %s: %w", att.ID, err)
			}
			continue
		}
		encoder := base64.NewEncoder(base64.StdEncoding, newBase64LineWriter(part))
		_, _ = encoder.Write(raw)
		_ = encoder.Close()
	}
	_ = mixed.Close()
	return out.Bytes(), nil
}

func readAttachmentBytes(ctx context.Context, db *pgxpool.Pool, uploadsDir string, storagePath string) ([]byte, error) {
	if db != nil {
		object, err := storage.GetAttachment(ctx, db, storagePath)
		if err == nil {
			defer object.Body.Close()
			return io.ReadAll(object.Body)
		}
	}
	return os.ReadFile(filepathJoin(uploadsDir, filepath.Base(storagePath)))
}

func DeleteMessages(ctx context.Context, db *pgxpool.Pool, mailIDs []string) error {
	if len(mailIDs) == 0 {
		return nil
	}
	_, err := db.Exec(ctx, `
		UPDATE mails
		SET
			deleted_from = CASE
				WHEN COALESCE(is_sent, false) THEN 'sent'
				WHEN COALESCE(is_junk, false) THEN 'junk'
				WHEN COALESCE(is_archived, false) THEN 'archived'
				WHEN snoozed_until IS NOT NULL THEN 'snoozed'
				ELSE 'inbox'
			END,
			is_deleted = true,
			is_sent = false,
			is_starred = false,
			is_archived = false,
			is_junk = false,
			snoozed_until = NULL
		WHERE id::text = ANY($1) AND COALESCE(is_draft, false) = false
	`, mailIDs)
	return err
}

func UpdateFlags(ctx context.Context, db *pgxpool.Pool, mailIDs []string, isRead, isStarred, isDeleted *bool) error {
	if len(mailIDs) == 0 {
		return nil
	}
	if isRead != nil {
		if _, err := db.Exec(ctx, `UPDATE mails SET is_read=$1 WHERE id::text = ANY($2)`, *isRead, mailIDs); err != nil {
			return err
		}
	}
	if isStarred != nil {
		if _, err := db.Exec(ctx, `UPDATE mails SET is_starred=$1 WHERE id::text = ANY($2) AND COALESCE(is_deleted, false)=false AND COALESCE(is_draft, false)=false`, *isStarred, mailIDs); err != nil {
			return err
		}
	}
	if isDeleted != nil {
		if *isDeleted {
			if _, err := db.Exec(ctx, `
				UPDATE mails
				SET
					deleted_from = CASE
						WHEN COALESCE(is_sent, false) THEN 'sent'
						WHEN COALESCE(is_junk, false) THEN 'junk'
						WHEN COALESCE(is_archived, false) THEN 'archived'
						WHEN snoozed_until IS NOT NULL THEN 'snoozed'
						ELSE 'inbox'
					END,
					is_deleted = true,
					is_sent = false,
					is_starred = false,
					is_archived = false,
					is_junk = false,
					snoozed_until = NULL
				WHERE id::text = ANY($1) AND COALESCE(is_draft, false) = false
			`, mailIDs); err != nil {
				return err
			}
		} else {
			if _, err := db.Exec(ctx, `
				UPDATE mails
				SET
					is_deleted = false,
					is_draft = false,
					is_sent = false,
					is_starred = false,
					is_archived = false,
					is_junk = false,
					snoozed_until = NULL,
					deleted_from = NULL
				WHERE id::text = ANY($1)
			`, mailIDs); err != nil {
				return err
			}
		}
	}
	return nil
}

func CreateFolder(ctx context.Context, db *pgxpool.Pool, mailboxID, name string) error {
	_, err := db.Exec(ctx, `INSERT INTO folders (mailbox_id, name) VALUES ($1,$2)`, mailboxID, name)
	return err
}

func DeleteFolder(ctx context.Context, db *pgxpool.Pool, mailboxID, name string) error {
	_, err := db.Exec(ctx, `DELETE FROM folders WHERE mailbox_id=$1 AND name=$2 AND name NOT IN ('INBOX','Sent','Drafts','Junk','Trash','Archive')`, mailboxID, name)
	return err
}

func RenameFolder(ctx context.Context, db *pgxpool.Pool, mailboxID, oldName, newName string) error {
	_, err := db.Exec(ctx, `UPDATE folders SET name=$1 WHERE mailbox_id=$2 AND name=$3 AND name NOT IN ('INBOX','Sent','Drafts','Junk','Trash','Archive')`, newName, mailboxID, oldName)
	return err
}

// batchLoadAttachments loads attachments for multiple messages in a single query.
// withStoragePath=true includes storage_path (needed when building raw message bytes).
// Returns a map from mail_id to its attachments.
func batchLoadAttachments(ctx context.Context, db *pgxpool.Pool, mailIDs []string, withStoragePath bool) (map[string][]Attachment, error) {
	result := make(map[string][]Attachment, len(mailIDs))
	if len(mailIDs) == 0 {
		return result, nil
	}
	var rows pgx.Rows
	var err error
	if withStoragePath {
		rows, err = db.Query(ctx, `
			SELECT mail_id::text, id::text, filename, COALESCE(content_type, ''), COALESCE(size_bytes, 0), COALESCE(storage_path, ''), COALESCE(is_inline, false), COALESCE(content_id, '')
			FROM attachments
			WHERE mail_id = ANY($1)
			ORDER BY mail_id, created_at ASC
		`, mailIDs)
	} else {
		rows, err = db.Query(ctx, `
			SELECT mail_id::text, id::text, filename, COALESCE(content_type, ''), COALESCE(size_bytes, 0), COALESCE(is_inline, false), COALESCE(content_id, '')
			FROM attachments
			WHERE mail_id = ANY($1)
			ORDER BY mail_id, created_at ASC
		`, mailIDs)
	}
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var mailID string
		var att Attachment
		var scanErr error
		if withStoragePath {
			scanErr = rows.Scan(&mailID, &att.ID, &att.Filename, &att.ContentType, &att.SizeBytes, &att.StoragePath, &att.IsInline, &att.ContentID)
		} else {
			scanErr = rows.Scan(&mailID, &att.ID, &att.Filename, &att.ContentType, &att.SizeBytes, &att.IsInline, &att.ContentID)
		}
		if scanErr == nil {
			result[mailID] = append(result[mailID], att)
		}
	}
	return result, nil
}

func listAttachments(ctx context.Context, db *pgxpool.Pool, mailID string) ([]Attachment, error) {
	rows, err := db.Query(ctx, `
		SELECT id::text, filename, COALESCE(content_type, ''), COALESCE(size_bytes, 0), COALESCE(storage_path, ''), COALESCE(is_inline, false), COALESCE(content_id, '')
		FROM attachments
		WHERE mail_id = $1
		ORDER BY created_at ASC
	`, mailID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Attachment
	for rows.Next() {
		var item Attachment
		if err := rows.Scan(&item.ID, &item.Filename, &item.ContentType, &item.SizeBytes, &item.StoragePath, &item.IsInline, &item.ContentID); err == nil {
			items = append(items, item)
		}
	}
	return items, nil
}

// listAttachmentHeaders loads attachment metadata without storage_path.
// Used in header-only mode to avoid reading attachment bytes from storage.
func listAttachmentHeaders(ctx context.Context, db *pgxpool.Pool, mailID string) ([]Attachment, error) {
	rows, err := db.Query(ctx, `
		SELECT id::text, filename, COALESCE(content_type, ''), COALESCE(size_bytes, 0), COALESCE(is_inline, false), COALESCE(content_id, '')
		FROM attachments
		WHERE mail_id = $1
		ORDER BY created_at ASC
	`, mailID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Attachment
	for rows.Next() {
		var item Attachment
		if err := rows.Scan(&item.ID, &item.Filename, &item.ContentType, &item.SizeBytes, &item.IsInline, &item.ContentID); err == nil {
			items = append(items, item)
		}
	}
	return items, nil
}

func formatAddress(name, addr string) string {
	addr = strings.TrimSpace(addr)
	name = strings.TrimSpace(name)
	if name == "" {
		return addr
	}
	return mime.QEncoding.Encode("utf-8", name) + " <" + addr + ">"
}

// ensureAngle wraps a bare message-id in <...> for use in headers. Our DB stores
// message-ids without angle brackets; RFC 5322 headers require them.
func ensureAngle(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return id
	}
	if !strings.HasPrefix(id, "<") {
		id = "<" + id
	}
	if !strings.HasSuffix(id, ">") {
		id = id + ">"
	}
	return id
}

func writeHeaders(buf *bytes.Buffer, headers textproto.MIMEHeader) {
	keys := make([]string, 0, len(headers))
	for k := range headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		for _, v := range headers[k] {
			buf.WriteString(k)
			buf.WriteString(": ")
			buf.WriteString(v)
			buf.WriteString("\r\n")
		}
	}
}

type base64LineWriter struct {
	w      *bytes.Buffer
	col    int
	plainW interface{ Write([]byte) (int, error) }
}

func newBase64LineWriter(w interface{ Write([]byte) (int, error) }) *base64LineWriter {
	return &base64LineWriter{plainW: w}
}

func (w *base64LineWriter) Write(p []byte) (int, error) {
	total := 0
	for _, b := range p {
		if _, err := w.plainW.Write([]byte{b}); err != nil {
			return total, err
		}
		total++
		w.col++
		if w.col >= 76 {
			if _, err := w.plainW.Write([]byte("\r\n")); err != nil {
				return total, err
			}
			w.col = 0
		}
	}
	return total, nil
}

func filepathExt(name string) string {
	idx := strings.LastIndex(name, ".")
	if idx == -1 {
		return ""
	}
	return name[idx:]
}

func filepathJoin(base, name string) string {
	name = filepath.Base(strings.TrimSpace(name))
	if name == "." || name == string(filepath.Separator) || name == "" {
		return filepath.Clean(base)
	}
	return filepath.Join(base, name)
}

// AppendMessage 实现 IMAP APPEND:把客户端推上来的 raw 邮件落库
func AppendMessage(ctx context.Context, db *pgxpool.Pool, mailboxID, folderName string, raw []byte, isDraft bool) error {
	// 解析最少需要的 header
	msg, _ := parseRawForAppend(raw)
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := userquota.LockMailboxAndCheckAdditional(ctx, tx, mailboxID, int64(len(raw))); err != nil {
		return err
	}

	var folderID *string
	if !strings.EqualFold(folderName, "INBOX") {
		var fid string
		if err := tx.QueryRow(ctx,
			`SELECT id::text FROM folders WHERE mailbox_id=$1 AND lower(name)=lower($2)`,
			mailboxID, folderName,
		).Scan(&fid); err == nil {
			folderID = &fid
		}
	}

	isSent := strings.EqualFold(folderName, "Sent")
	isJunk := strings.EqualFold(folderName, "Junk") || strings.EqualFold(folderName, "Spam")
	isArchived := strings.EqualFold(folderName, "Archive")
	isDeleted := strings.EqualFold(folderName, "Trash")

	toAddrs := msg.toAddrs
	if toAddrs == nil {
		toAddrs = []string{}
	}
	ccAddrs := msg.ccAddrs
	if ccAddrs == nil {
		ccAddrs = []string{}
	}

	var nextUID int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(imap_uid),0)+1 FROM mails WHERE mailbox_id=$1`, mailboxID).Scan(&nextUID); err != nil {
		nextUID = 1
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO mails (
			mailbox_id, folder_id, message_id,
			from_addr, from_name,
			to_addrs, cc_addrs, bcc_addrs,
			subject, body_text, body_html,
			size_bytes, has_attachment,
			is_read, is_draft, is_sent, is_junk, is_archived, is_deleted,
			imap_uid,
			received_at
		) VALUES (
			$1, $2, $3,
			$4, $5,
			$6, $7, ARRAY[]::text[],
			$8, $9, $10,
			$11, false,
			true, $12, $13, $14, $15, $16,
			$17,
			$18
		)
	`, mailboxID, folderID, msg.messageID,
		msg.fromAddr, msg.fromName,
		toAddrs, ccAddrs,
		msg.subject, msg.bodyText, msg.bodyHTML,
		int64(len(raw)),
		isDraft, isSent, isJunk, isArchived, isDeleted,
		nextUID,
		msg.date)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// CopyMessages 实现 IMAP COPY:把已有邮件复制到目标文件夹
func CopyMessages(ctx context.Context, db *pgxpool.Pool, mailboxID string, srcIDs []string, destFolder string) error {
	// IMAP sequence expansion can contain duplicates. Count and copy each source
	// exactly once so repeated IDs cannot create more data than was reserved.
	uniqueSourceIDs := make([]string, 0, len(srcIDs))
	seenSourceIDs := make(map[string]struct{}, len(srcIDs))
	for _, sourceID := range srcIDs {
		sourceID = strings.TrimSpace(sourceID)
		if sourceID == "" {
			continue
		}
		if _, seen := seenSourceIDs[sourceID]; seen {
			continue
		}
		seenSourceIDs[sourceID] = struct{}{}
		uniqueSourceIDs = append(uniqueSourceIDs, sourceID)
	}
	if len(uniqueSourceIDs) == 0 {
		return nil
	}
	srcIDs = uniqueSourceIDs
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	storageScope, err := userquota.LockMailboxStorage(ctx, tx, mailboxID)
	if err != nil {
		return err
	}
	var copyBytes int64
	if err := tx.QueryRow(ctx, `
		SELECT
			COALESCE((
				SELECT SUM(m.size_bytes)
				FROM mails m
				WHERE m.id::text = ANY($1) AND m.mailbox_id::text=$2
			), 0)
			+
			COALESCE((
				SELECT SUM(a.size_bytes)
				FROM attachments a
				JOIN mails m ON m.id=a.mail_id
				WHERE m.id::text = ANY($1) AND m.mailbox_id::text=$2
			), 0)
	`, srcIDs, mailboxID).Scan(&copyBytes); err != nil {
		return err
	}
	if err := userquota.CheckAdditionalForScopeLocked(ctx, tx, storageScope, copyBytes); err != nil {
		return err
	}

	var destFolderID *string
	if !strings.EqualFold(destFolder, "INBOX") {
		var fid string
		if err := tx.QueryRow(ctx,
			`SELECT id::text FROM folders WHERE mailbox_id=$1 AND lower(name)=lower($2)`,
			mailboxID, destFolder,
		).Scan(&fid); err == nil {
			destFolderID = &fid
		}
	}
	// Each attachment object must be copied as well as its database row. Sharing
	// one storage key between two mail rows is unsafe because deleting either
	// mail would remove the object that the other copy still needs.
	type sourceAttachment struct {
		filename, contentType, storagePath, contentID string
		sizeBytes                                     int64
		isInline                                      bool
	}
	createdObjects := make([]string, 0)
	committed := false
	defer func() {
		if committed {
			return
		}
		for _, key := range createdObjects {
			_ = storage.DeleteAttachment(context.Background(), db, key)
		}
	}()

	isDraft := strings.EqualFold(destFolder, "Drafts")
	isSent := strings.EqualFold(destFolder, "Sent")
	isJunk := strings.EqualFold(destFolder, "Junk") || strings.EqualFold(destFolder, "Spam")
	isArchived := strings.EqualFold(destFolder, "Archive")
	isDeleted := strings.EqualFold(destFolder, "Trash")
	for _, sourceID := range srcIDs {
		var copiedMailID string
		err := tx.QueryRow(ctx, `
			INSERT INTO mails (
				mailbox_id, folder_id, message_id,
				from_addr, from_name,
				to_addrs, cc_addrs, bcc_addrs, reply_to,
				subject, body_text, body_html,
				size_bytes, has_attachment,
				is_read, is_starred, is_draft, is_sent, is_junk, is_archived, is_deleted,
				received_at
			)
			SELECT
				mailbox_id, $2, message_id,
				from_addr, from_name,
				to_addrs, cc_addrs, bcc_addrs, reply_to,
				subject, body_text, body_html,
				size_bytes, has_attachment,
				is_read, is_starred, $3, $4, $5, $6, $7,
				received_at
			FROM mails
			WHERE id::text=$1 AND mailbox_id::text=$8
			RETURNING id::text
		`, sourceID, destFolderID, isDraft, isSent, isJunk, isArchived, isDeleted, mailboxID).Scan(&copiedMailID)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}

		rows, err := tx.Query(ctx, `
			SELECT filename, COALESCE(content_type, ''), COALESCE(size_bytes, 0),
			       COALESCE(storage_path, ''), COALESCE(is_inline, false), COALESCE(content_id, '')
			FROM attachments WHERE mail_id::text=$1 ORDER BY created_at, id
		`, sourceID)
		if err != nil {
			return err
		}
		attachments := make([]sourceAttachment, 0)
		for rows.Next() {
			var attachment sourceAttachment
			if err := rows.Scan(&attachment.filename, &attachment.contentType, &attachment.sizeBytes,
				&attachment.storagePath, &attachment.isInline, &attachment.contentID); err != nil {
				rows.Close()
				return err
			}
			attachments = append(attachments, attachment)
		}
		rowsErr := rows.Err()
		rows.Close()
		if rowsErr != nil {
			return rowsErr
		}

		for _, attachment := range attachments {
			newStoragePath := ""
			if attachment.storagePath != "" {
				object, err := storage.GetAttachment(ctx, db, attachment.storagePath)
				if err != nil {
					return fmt.Errorf("copy attachment %q: %w", attachment.filename, err)
				}
				contentType := attachment.contentType
				if contentType == "" {
					contentType = object.ContentType
				}
				size := object.Size
				if size <= 0 {
					size = attachment.sizeBytes
				}
				newStoragePath, _, err = storage.PutAttachment(ctx, db, attachment.filename, object.Body, size, contentType)
				closeErr := object.Body.Close()
				if err != nil {
					return fmt.Errorf("copy attachment %q: %w", attachment.filename, err)
				}
				if closeErr != nil {
					_ = storage.DeleteAttachment(context.Background(), db, newStoragePath)
					return fmt.Errorf("close copied attachment %q: %w", attachment.filename, closeErr)
				}
				createdObjects = append(createdObjects, newStoragePath)
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO attachments
					(mail_id, filename, content_type, size_bytes, storage_path, is_inline, content_id, uploaded_by_user_id)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
			`, copiedMailID, attachment.filename, attachment.contentType, attachment.sizeBytes,
				newStoragePath, attachment.isInline, attachment.contentID, storageScope.UserID); err != nil {
				return err
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	committed = true
	return nil
}

// parseRawForAppend 是个最小邮件解析器,只为 APPEND 抽取必要 header
type appendParsed struct {
	messageID string
	fromAddr  string
	fromName  string
	toAddrs   []string
	ccAddrs   []string
	subject   string
	bodyText  string
	bodyHTML  string
	date      time.Time
}

func parseRawForAppend(raw []byte) (*appendParsed, error) {
	msg, err := mail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		return &appendParsed{date: time.Now()}, err
	}
	body, _ := io.ReadAll(msg.Body)
	result := &appendParsed{
		messageID: msg.Header.Get("Message-ID"),
		subject:   msg.Header.Get("Subject"),
		bodyText:  string(body),
		date:      time.Now(),
	}
	if d := msg.Header.Get("Date"); d != "" {
		if t, err := time.Parse(time.RFC1123Z, d); err == nil {
			result.date = t
		}
	}
	if from := msg.Header.Get("From"); from != "" {
		if addr, err := mail.ParseAddress(from); err == nil {
			result.fromAddr = addr.Address
			result.fromName = addr.Name
		} else {
			result.fromAddr = from
		}
	}
	if to := msg.Header.Get("To"); to != "" {
		if addrs, err := mail.ParseAddressList(to); err == nil {
			for _, a := range addrs {
				result.toAddrs = append(result.toAddrs, a.Address)
			}
		}
	}
	if cc := msg.Header.Get("Cc"); cc != "" {
		if addrs, err := mail.ParseAddressList(cc); err == nil {
			for _, a := range addrs {
				result.ccAddrs = append(result.ccAddrs, a.Address)
			}
		}
	}
	return result, nil
}
