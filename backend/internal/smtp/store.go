package smtp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"mime"
	"mime/multipart"
	"net/http"
	netmail "net/mail"
	"net/textproto"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"

	"github.com/nodemail/backend/internal/contactsync"
	mailpkg "github.com/nodemail/backend/internal/mail"
	"github.com/nodemail/backend/internal/mailrule"
	"github.com/nodemail/backend/internal/models"
	"github.com/nodemail/backend/internal/notify"
	"github.com/nodemail/backend/internal/sendpolicy"
	"github.com/nodemail/backend/internal/settingsecret"
	"github.com/nodemail/backend/internal/storage"
	"github.com/nodemail/backend/internal/userquota"
	"github.com/nodemail/backend/internal/weburl"
)

// Most same-transaction SMTP retries arrive within seconds or a few minutes.
// Keep this deliberately short: SMTP exposes no durable delivery-attempt ID,
// so an intentional byte-identical EML is indistinguishable from a retry while
// the guard is active. Fifteen minutes covers ordinary automatic retries while
// sharply limiting that unavoidable false-positive window.
const inboundDeliveryDedupWindow = 15 * time.Minute

// ResolveLocalMailbox returns the mailbox ID for addr when it belongs to a
// locally hosted mailbox that is currently accepting mail (exists, not archived,
// receive enabled). ok is false when the address is not local or not accepting
// mail, in which case the caller must deliver it externally. This lets the
// submission path deliver same-server mail directly instead of routing it out
// through our own MX — which would loop back into the inbound listener from an
// internal source IP and be rejected by the domain's DMARC policy.
func ResolveLocalMailbox(ctx context.Context, db *pgxpool.Pool, addr string) (string, bool) {
	var mailboxID string
	var receiveEnabled, isArchived bool
	err := db.QueryRow(ctx,
		`SELECT id::text, COALESCE(receive_enabled, true), is_archived FROM mailboxes WHERE lower(address) = $1 LIMIT 1`,
		strings.ToLower(strings.TrimSpace(addr)),
	).Scan(&mailboxID, &receiveEnabled, &isArchived)
	if err != nil || isArchived || !receiveEnabled {
		return "", false
	}
	return mailboxID, true
}

// StoreMail persists a parsed email and its attachments to PostgreSQL.
func StoreMail(
	ctx context.Context,
	db *pgxpool.Pool,
	mailboxID, toAddr string,
	msg *ParsedMessage,
	receivedAt time.Time,
	raw []byte,
) error {
	return storeMail(ctx, db, mailboxID, toAddr, msg, receivedAt, raw, inboundStoreOptions{})
}

// StoreMailWithQuotaCredit is used when a raw message already consumes quota
// in the durable quarantine. The credit prevents the release operation from
// charging the same raw bytes twice while the quarantine row still exists.
// Parsed attachment objects remain additional storage and are still checked.
// A released message is placed directly in Inbox without executing rules or
// any automatic email side effects (auto-reply and forwarding).
func StoreMailWithQuotaCredit(
	ctx context.Context,
	db *pgxpool.Pool,
	mailboxID, toAddr string,
	msg *ParsedMessage,
	receivedAt time.Time,
	raw []byte,
	quotaCredit int64,
) error {
	if quotaCredit < 0 {
		return fmt.Errorf("invalid storage quota credit")
	}
	return storeMail(ctx, db, mailboxID, toAddr, msg, receivedAt, raw, inboundStoreOptions{
		quotaCredit:       quotaCredit,
		quarantineRelease: true,
	})
}

type inboundStoreOptions struct {
	quotaCredit       int64
	quarantineRelease bool
}

func storeMail(
	ctx context.Context,
	db *pgxpool.Pool,
	mailboxID, toAddr string,
	msg *ParsedMessage,
	receivedAt time.Time,
	raw []byte,
	options inboundStoreOptions,
) error {
	fingerprint := sha256.Sum256(raw)
	var existingMailID string
	err := db.QueryRow(ctx, `
		SELECT id::text
		FROM mails
		WHERE mailbox_id=$1 AND inbound_raw_sha256=$2
		  AND created_at > NOW() - make_interval(secs => $3)
		ORDER BY created_at DESC
		LIMIT 1
	`, mailboxID, fingerprint[:], int(inboundDeliveryDedupWindow/time.Second)).Scan(&existingMailID)
	if err == nil {
		log.Debug().Str("mailbox_id", mailboxID).Str("mail_id", existingMailID).
			Msg("SMTP: accepted duplicate retry without storing a second mail")
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("check inbound delivery fingerprint: %w", err)
	}

	var auth mailpkg.AuthResults
	if msg.SPFPass != nil || msg.DKIMPass != nil || msg.DMARCPass != nil {
		auth = mailpkg.AuthResults{
			SPFPass:   msg.SPFPass,
			DKIMPass:  msg.DKIMPass,
			DMARCPass: msg.DMARCPass,
			Raw:       msg.AuthResults,
		}
	} else {
		auth = mailpkg.ParseAuthResults(msg.AuthResults)
	}

	sizeBytes := int64(len(raw))
	storageIncrease := sizeBytes
	for _, att := range msg.Attachments {
		storageIncrease += int64(len(att.Data))
	}
	hasAttachment := len(msg.Attachments) > 0
	spamSymbols := "{}"
	if len(msg.SpamSymbols) > 0 {
		if data, err := json.Marshal(msg.SpamSymbols); err == nil {
			spamSymbols = string(data)
		}
	}

	// Resolve To addresses (prefer parsed header, fallback to RCPT TO).
	toAddrs := msg.To
	if len(toAddrs) == 0 {
		toAddrs = []string{toAddr}
	}
	ccAddrs := msg.Cc
	if ccAddrs == nil {
		ccAddrs = []string{}
	}
	bccAddrs := msg.Bcc
	if bccAddrs == nil {
		bccAddrs = []string{}
	}

	// Persist attachment blobs to the storage backend BEFORE opening the DB
	// transaction. Storage writes hit a remote backend (S3/CDN) that can stall;
	// doing them while a transaction is open would hold a pooled DB connection
	// and row locks for the whole stall, letting slow writes pile up and exhaust
	// the connection pool — which takes down unrelated endpoints (e.g. the login
	// page's oauth-providers lookup). Each write also gets its own timeout so a
	// hung backend can never block the delivery goroutine indefinitely.
	type storedAttachment struct {
		filename    string
		contentType string
		contentID   string
		objectName  string
		size        int64
		inline      bool
	}
	var stored []storedAttachment
	cleanupStored := func() {
		for _, sa := range stored {
			deleteCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			_ = storage.DeleteAttachment(deleteCtx, db, sa.objectName)
			cancel()
		}
	}
	for _, att := range msg.Attachments {
		putCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
		objectName, _, writeErr := storage.PutAttachment(putCtx, db, att.Filename, bytes.NewReader(att.Data), int64(len(att.Data)), att.ContentType)
		cancel()
		if writeErr != nil {
			cleanupStored()
			return fmt.Errorf("write attachment %q: %w", att.Filename, writeErr)
		}
		stored = append(stored, storedAttachment{
			filename: att.Filename, contentType: att.ContentType, contentID: att.ContentID,
			objectName: objectName, size: int64(len(att.Data)), inline: att.Inline,
		})
	}

	tx, err := db.Begin(ctx)
	if err != nil {
		cleanupStored()
		return err
	}
	defer tx.Rollback(ctx)
	// The storage quota lock normally serializes writes for this mailbox's
	// owner. Keep a mailbox-specific lock as the actual deduplication invariant
	// so a concurrent ownership/scope change cannot let two identical retries
	// pass the second fingerprint check under different quota locks.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('smtp-inbound:' || $1, 0))`, mailboxID); err != nil {
		cleanupStored()
		return fmt.Errorf("lock inbound delivery fingerprint: %w", err)
	}
	storageScope, err := userquota.LockMailboxStorage(ctx, tx, mailboxID)
	if err != nil {
		cleanupStored()
		return err
	}
	existingMailID = ""
	err = tx.QueryRow(ctx, `
		SELECT id::text
		FROM mails
		WHERE mailbox_id=$1 AND inbound_raw_sha256=$2
		  AND created_at > NOW() - make_interval(secs => $3)
		ORDER BY created_at DESC
		LIMIT 1
	`, mailboxID, fingerprint[:], int(inboundDeliveryDedupWindow/time.Second)).Scan(&existingMailID)
	if err == nil {
		cleanupStored()
		log.Debug().Str("mailbox_id", mailboxID).Str("mail_id", existingMailID).
			Msg("SMTP: concurrent duplicate retry accepted after quota lock")
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		cleanupStored()
		return fmt.Errorf("recheck inbound delivery fingerprint: %w", err)
	}
	additionalStorage := storageIncrease - options.quotaCredit
	if additionalStorage < 0 {
		additionalStorage = 0
	}
	if err := userquota.CheckAdditionalForScopeLocked(ctx, tx, storageScope, additionalStorage); err != nil {
		cleanupStored()
		return err
	}
	var ruleDecision inboundRuleDecision
	if options.quarantineRelease {
		// A quarantine release is an explicit decision to put this exact message
		// in Inbox. Re-running user rules here could immediately hide/delete it
		// again, and auto-forward/reply actions would turn a released malicious
		// message into an outbound delivery vector.
		ruleDecision, err = loadInboundMailboxDecision(ctx, tx, mailboxID)
	} else {
		ruleDecision, err = evaluateInboundRules(ctx, tx, mailboxID, msg, sizeBytes)
	}
	if err != nil {
		cleanupStored()
		return fmt.Errorf("prepare inbound delivery: %w", err)
	}

	var nextUID int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(imap_uid),0)+1 FROM mails WHERE mailbox_id=$1`, mailboxID).Scan(&nextUID); err != nil {
		nextUID = 1
	}

	threadID, references := resolveThreadID(ctx, tx, mailboxID, msg)

	var mailID string
	err = tx.QueryRow(ctx, `
		INSERT INTO mails (
			mailbox_id, message_id,
			from_addr, from_name,
			to_addrs, cc_addrs, bcc_addrs, reply_to,
			subject, body_text, body_html,
			size_bytes, has_attachment,
			is_read, is_draft, is_sent, is_starred, is_deleted, is_junk, is_archived, folder_id,
			spf_pass, dkim_pass, dmarc_pass, auth_results,
			spam_score, spam_action, spam_symbols, spam_report,
			imap_uid,
			thread_id, in_reply_to, "references",
			received_at, inbound_raw_sha256
		) VALUES (
			$1, $2,
			$3, $4,
			$5, $6, $7, $8,
			$9, $10, $11,
			$12, $13,
			$14, false, false, $15, $16, $17, $18, $19::uuid,
			$20, $21, $22, $23,
			$24, $25, $26::jsonb, $27,
			$28,
			COALESCE($30::uuid, gen_random_uuid()), $31, $32,
			$29, $33
		) RETURNING id::text`,
		mailboxID, nullStr(msg.MessageID),
		msg.From, nullStr(msg.FromName),
		toAddrs, ccAddrs, bccAddrs, nullStr(msg.ReplyTo),
		msg.Subject, nullStr(msg.BodyText), nullStr(msg.BodyHTML),
		sizeBytes, hasAttachment,
		ruleDecision.IsRead, ruleDecision.IsStarred, ruleDecision.IsDeleted, ruleDecision.IsJunk, ruleDecision.IsArchived, ruleDecision.FolderID,
		auth.SPFPass, auth.DKIMPass, auth.DMARCPass, nullStr(msg.AuthResults),
		msg.SpamScore, nullStr(msg.SpamAction), spamSymbols, nullStr(msg.SpamReport),
		nextUID,
		receivedAt,
		threadIDArg(threadID), nullStr(msg.InReplyTo), references,
		fingerprint[:],
	).Scan(&mailID)
	if err != nil {
		cleanupStored()
		return fmt.Errorf("insert mail: %w", err)
	}

	// Record the attachment rows. The blobs were already written to storage
	// above (outside the transaction), so this loop only does fast DB inserts.
	for _, sa := range stored {
		if _, dbErr := tx.Exec(ctx, `
			INSERT INTO attachments (mail_id, filename, content_type, size_bytes, storage_path, is_inline, content_id)
			VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''))`,
			mailID, sa.filename, sa.contentType, sa.size, sa.objectName, sa.inline, sa.contentID,
		); dbErr != nil {
			cleanupStored()
			return fmt.Errorf("insert attachment record %q: %w", sa.filename, dbErr)
		}
	}
	for _, labelID := range ruleDecision.LabelIDs {
		if _, dbErr := tx.Exec(ctx, `
			INSERT INTO mail_labels (mail_id, label_id)
			SELECT $1, l.id FROM labels l
			WHERE l.id=$2 AND l.user_id=$3
			ON CONFLICT DO NOTHING
		`, mailID, labelID, ruleDecision.UserID); dbErr != nil {
			cleanupStored()
			return fmt.Errorf("apply inbound rule label: %w", dbErr)
		}
	}
	if len(ruleDecision.MatchedRuleIDs) > 0 {
		if _, dbErr := tx.Exec(ctx, `
			UPDATE rules SET run_count=run_count+1, last_run_at=NOW(), updated_at=NOW()
			WHERE id::text=ANY($1)
		`, ruleDecision.MatchedRuleIDs); dbErr != nil {
			cleanupStored()
			return fmt.Errorf("record inbound rule execution: %w", dbErr)
		}
	}
	commitErr := tx.Commit(ctx)
	if commitErr != nil {
		if errors.Is(commitErr, pgx.ErrTxCommitRollback) {
			cleanupStored()
		}
		// For a connection-level commit error PostgreSQL may already have
		// committed the mail, attachment rows and fingerprint. Deleting those
		// objects here could corrupt that committed mail; leave them for the
		// storage reconciler if the commit actually failed.
		return commitErr
	}
	contactCtx, contactCancel := context.WithTimeout(context.Background(), 5*time.Second)
	if err := contactsync.RecordForMailbox(contactCtx, db, mailboxID, msg.FromName, msg.From, "received"); err != nil {
		log.Debug().Err(err).Str("mailbox_id", mailboxID).Msg("SMTP: failed to update received contact")
	}
	contactCancel()
	if !options.quarantineRelease && !ruleDecision.IsJunk && !ruleDecision.IsDeleted {
		go processAutoReply(db, mailboxID, toAddr, ruleDecision.MailboxAddress, ruleDecision.UserID, ruleDecision.IsAdmin, msg)
	}
	if !options.quarantineRelease && ruleDecision.Notify {
		notify.Push(context.Background(), db, ruleDecision.UserID, notify.TypeMailRule,
			"收信规则已匹配", strings.TrimSpace(msg.Subject), frontendMailURL(mailboxID, mailID), "")
	}
	if !options.quarantineRelease && (ruleDecision.MailboxForwardTo != "" || len(ruleDecision.ForwardTo) > 0) && !shouldSkipRuleForward(msg) {
		go processRuleForwards(db, mailboxID, mailID, ruleDecision, msg, raw)
	}
	if ruleDecision.IsJunk || ruleDecision.IsDeleted {
		log.Debug().Str("mailbox_id", mailboxID).Str("mail_id", mailID).Msg("SMTP: skipping telegram notification for junk mail")
	} else {
		go sendInboundTelegramNotification(db, mailboxID, mailID, toAddr, msg)
	}
	return nil
}

type inboundRuleDecision struct {
	UserID           string
	MailboxAddress   string
	MailboxForwardTo string
	IsAdmin          bool
	IsRead           bool
	IsStarred        bool
	IsDeleted        bool
	IsJunk           bool
	IsArchived       bool
	FolderID         interface{}
	Notify           bool
	LabelIDs         []string
	ForwardTo        []string
	MatchedRuleIDs   []string
}

type inboundForwardSource uint8

const (
	inboundForwardMailbox inboundForwardSource = 1 << iota
	inboundForwardRule
)

func evaluateInboundRules(ctx context.Context, tx pgx.Tx, mailboxID string, msg *ParsedMessage, sizeBytes int64) (inboundRuleDecision, error) {
	decision, err := loadInboundMailboxDecision(ctx, tx, mailboxID)
	if err != nil {
		return decision, err
	}
	decision.IsJunk = msg.IsJunkOverride
	rows, err := tx.Query(ctx, `
		SELECT r.id::text, r.name, COALESCE(r.description, ''), r.priority, r.conditions, r.actions
		FROM rules r
		WHERE r.user_id=$1 AND r.is_enabled
		  AND (r.mailbox_id IS NULL OR r.mailbox_id=$2)
		ORDER BY r.priority ASC, r.created_at ASC
	`, decision.UserID, mailboxID)
	if err != nil {
		return decision, err
	}
	defer rows.Close()
	message := mailrule.Message{
		From: msg.From, To: msg.To, Cc: msg.Cc, ReplyTo: msg.ReplyTo,
		Subject: msg.Subject, BodyText: msg.BodyText, BodyHTML: msg.BodyHTML,
		HasAttachment: len(msg.Attachments) > 0, SizeBytes: sizeBytes,
	}
	seenLabels := map[string]struct{}{}
	seenForwards := map[string]struct{}{}
	for rows.Next() {
		var rule models.Rule
		var conditionsJSON, actionsJSON []byte
		if err := rows.Scan(&rule.ID, &rule.Name, &rule.Description, &rule.Priority, &conditionsJSON, &actionsJSON); err != nil {
			return decision, err
		}
		if err := json.Unmarshal(conditionsJSON, &rule.Conditions); err != nil {
			log.Warn().Str("rule_id", rule.ID.String()).Msg("SMTP: ignoring malformed rule conditions")
			continue
		}
		if err := json.Unmarshal(actionsJSON, &rule.Actions); err != nil {
			log.Warn().Str("rule_id", rule.ID.String()).Msg("SMTP: ignoring malformed rule actions")
			continue
		}
		if err := mailrule.NormalizeAndValidate(&rule); err != nil {
			log.Warn().Err(err).Str("rule_id", rule.ID.String()).Msg("SMTP: ignoring invalid stored rule")
			continue
		}
		if !mailrule.Matches(rule.Conditions, message) {
			continue
		}
		decision.MatchedRuleIDs = append(decision.MatchedRuleIDs, rule.ID.String())
		for _, action := range rule.Actions.Actions {
			switch action.Type {
			case "mark_read":
				decision.IsRead = true
			case "mark_flagged":
				decision.IsStarred = true
			case "delete":
				setRuleSystemFolder(&decision, "system:trash")
			case "mark_spam":
				setRuleSystemFolder(&decision, "system:spam")
			case "move_to_folder":
				setRuleSystemFolder(&decision, action.Value)
			case "add_tag":
				if _, seen := seenLabels[action.Value]; !seen {
					seenLabels[action.Value] = struct{}{}
					decision.LabelIDs = append(decision.LabelIDs, action.Value)
				}
			case "forward":
				address := strings.ToLower(strings.TrimSpace(action.Value))
				if _, seen := seenForwards[address]; !seen {
					seenForwards[address] = struct{}{}
					decision.ForwardTo = append(decision.ForwardTo, address)
				}
			case "notify":
				decision.Notify = true
			}
		}
	}
	if err := rows.Err(); err != nil {
		return decision, err
	}
	return decision, nil
}

func loadInboundMailboxDecision(ctx context.Context, tx pgx.Tx, mailboxID string) (inboundRuleDecision, error) {
	var decision inboundRuleDecision
	if err := tx.QueryRow(ctx, `
		SELECT mb.user_id::text, mb.address, COALESCE(mb.forward_to, ''), COALESCE(u.is_admin, false)
		FROM mailboxes mb JOIN users u ON u.id=mb.user_id WHERE mb.id=$1
	`, mailboxID).Scan(&decision.UserID, &decision.MailboxAddress, &decision.MailboxForwardTo, &decision.IsAdmin); err != nil {
		return decision, err
	}
	return decision, nil
}

func setRuleSystemFolder(decision *inboundRuleDecision, folder string) {
	decision.FolderID = nil
	decision.IsDeleted = false
	decision.IsJunk = false
	decision.IsArchived = false
	switch folder {
	case "system:archived":
		decision.IsArchived = true
	case "system:spam":
		decision.IsJunk = true
	case "system:trash":
		decision.IsDeleted = true
	}
}

func processRuleForwards(db *pgxpool.Pool, mailboxID, mailID string, decision inboundRuleDecision, msg *ParsedMessage, original []byte) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if shouldSkipRuleForward(msg) || (decision.MailboxForwardTo == "" && len(decision.ForwardTo) == 0) {
		return
	}

	targetSources := make(map[string]inboundForwardSource, len(decision.ForwardTo)+1)
	targets := make([]string, 0, len(decision.ForwardTo)+1)
	addTarget := func(address string, source inboundForwardSource) {
		if current, exists := targetSources[address]; exists {
			targetSources[address] = current | source
			return
		}
		targetSources[address] = source
		targets = append(targets, address)
	}

	// A forwarding destination is validated again at delivery time. The API
	// rejects malformed values on write, but this guard also covers historical
	// rows and manual database edits without letting them break local delivery.
	if rawTarget := strings.TrimSpace(decision.MailboxForwardTo); rawTarget != "" {
		target, err := normalizeInboundForwardAddress(rawTarget)
		switch {
		case err != nil:
			_ = InsertSendLogs(ctx, db, mailID, "", decision.MailboxAddress, []string{boundedForwardLogAddress(rawTarget)}, "failed", "mailbox forward blocked: invalid forwarding address")
			log.Warn().Str("mailbox_id", mailboxID).Msg("SMTP: mailbox forward skipped because its destination is invalid")
		case strings.EqualFold(target, decision.MailboxAddress):
			_ = InsertSendLogs(ctx, db, mailID, "", decision.MailboxAddress, []string{target}, "failed", "mailbox forward blocked: destination equals source mailbox")
			log.Warn().Str("mailbox_id", mailboxID).Msg("SMTP: mailbox forward loop blocked")
		default:
			addTarget(target, inboundForwardMailbox)
		}
	}

	// Rule forwarding remains restricted to the user's currently verified
	// recovery address. Failure to load that address must not suppress an
	// independent mailbox-level forward_to destination.
	if len(decision.ForwardTo) > 0 {
		var verifiedEmail string
		if err := db.QueryRow(ctx, `
			SELECT lower(email) FROM users
			WHERE id=$1 AND is_active AND email_verified AND COALESCE(email, '')<>''
		`, decision.UserID).Scan(&verifiedEmail); err != nil {
			log.Warn().Err(err).Str("mailbox_id", mailboxID).Msg("SMTP: rule forward skipped because recovery email is no longer verified")
		} else if verifiedEmail, err = normalizeInboundForwardAddress(verifiedEmail); err == nil {
			for _, rawTarget := range decision.ForwardTo {
				target, parseErr := normalizeInboundForwardAddress(rawTarget)
				if parseErr != nil || !strings.EqualFold(target, verifiedEmail) {
					continue
				}
				if strings.EqualFold(target, decision.MailboxAddress) {
					_ = InsertSendLogs(ctx, db, mailID, "", decision.MailboxAddress, []string{target}, "failed", "rule forward blocked: destination equals source mailbox")
					continue
				}
				addTarget(target, inboundForwardRule)
			}
		}
	}
	if len(targets) == 0 {
		return
	}
	if _, _, err := sendpolicy.EnsureMailboxCanSend(ctx, db, mailboxID); err != nil {
		recordInboundForwardFailures(ctx, db, mailID, decision.MailboxAddress, targets, targetSources, "blocked by send policy")
		log.Warn().Err(err).Str("mailbox_id", mailboxID).Msg("SMTP: inbound forward blocked by send policy")
		return
	}
	reservation, needed, err := sendpolicy.ReserveSendEnergy(ctx, db, decision.UserID, mailboxID, len(targets), decision.IsAdmin)
	if err != nil {
		recordInboundForwardFailures(ctx, db, mailID, decision.MailboxAddress, targets, targetSources, "blocked by quota or energy policy")
		log.Warn().Err(err).Int("needed", needed).Str("mailbox_id", mailboxID).Msg("SMTP: inbound forward blocked by quota or energy policy")
		return
	}
	raw, err := buildRuleForwardMessage(decision.MailboxAddress, targets, msg.Subject, original)
	if err != nil {
		_ = sendpolicy.FinalizeSendReservation(ctx, db, reservation, 0)
		recordInboundForwardFailures(ctx, db, mailID, decision.MailboxAddress, targets, targetSources, "message construction failed")
		log.Warn().Err(err).Str("mailbox_id", mailboxID).Msg("SMTP: failed to build inbound forward")
		return
	}
	channelID, delivered, deliveryErr := DeliverOutbound(ctx, db, decision.MailboxAddress, targets, raw)
	if err := sendpolicy.FinalizeSendReservation(ctx, db, reservation, len(delivered)); err != nil {
		log.Error().Err(err).Str("mailbox_id", mailboxID).Msg("SMTP: failed to finalize inbound forward quota")
	}
	if len(delivered) > 0 {
		for _, target := range delivered {
			_ = InsertSendLogs(ctx, db, mailID, channelID, decision.MailboxAddress, []string{target}, "sent", inboundForwardLogMessage(targetSources[target], "sent"))
		}
		contactsync.RecordMany(ctx, db, decision.UserID, delivered, "sent")
	}
	if deliveryErr != nil {
		failed := subtractDeliveredRecipients(targets, delivered)
		recordInboundForwardFailures(ctx, db, mailID, decision.MailboxAddress, failed, targetSources, deliveryErr.Error())
		log.Warn().Err(deliveryErr).Str("mailbox_id", mailboxID).Msg("SMTP: inbound forward failed")
	}
}

func normalizeInboundForwardAddress(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" || len(value) > 320 {
		return "", fmt.Errorf("invalid forwarding address")
	}
	parsed, err := netmail.ParseAddress(value)
	if err != nil || !strings.EqualFold(strings.TrimSpace(parsed.Address), value) {
		return "", fmt.Errorf("invalid forwarding address")
	}
	return strings.ToLower(strings.TrimSpace(parsed.Address)), nil
}

func boundedForwardLogAddress(raw string) string {
	value := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(raw, "\r", ""), "\n", ""))
	runes := []rune(value)
	if len(runes) > 320 {
		value = string(runes[:320])
	}
	return value
}

func inboundForwardLogMessage(source inboundForwardSource, result string) string {
	label := "inbound rule"
	switch source {
	case inboundForwardMailbox:
		label = "mailbox setting"
	case inboundForwardMailbox | inboundForwardRule:
		label = "mailbox setting and inbound rule"
	}
	if result == "sent" {
		return "forwarded by " + label
	}
	return label + " forward failed: " + result
}

func recordInboundForwardFailures(ctx context.Context, db *pgxpool.Pool, mailID, from string, targets []string, sources map[string]inboundForwardSource, reason string) {
	for _, target := range targets {
		_ = InsertSendLogs(ctx, db, mailID, "", from, []string{target}, "failed", inboundForwardLogMessage(sources[target], reason))
	}
}

func buildRuleForwardMessage(from string, recipients []string, subject string, original []byte) ([]byte, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	textHeader := textproto.MIMEHeader{}
	textHeader.Set("Content-Type", "text/plain; charset=utf-8")
	textHeader.Set("Content-Transfer-Encoding", "8bit")
	textPart, err := writer.CreatePart(textHeader)
	if err != nil {
		return nil, err
	}
	if _, err := textPart.Write([]byte("This message was forwarded automatically by CaoCong Mail.\r\n")); err != nil {
		return nil, err
	}
	mailHeader := textproto.MIMEHeader{}
	mailHeader.Set("Content-Type", "message/rfc822; name=forwarded.eml")
	mailHeader.Set("Content-Disposition", "attachment; filename=forwarded.eml")
	mailPart, err := writer.CreatePart(mailHeader)
	if err != nil {
		return nil, err
	}
	if _, err := mailPart.Write(original); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	forwardSubject := strings.TrimSpace(subject)
	if forwardSubject == "" {
		forwardSubject = "(no subject)"
	}
	var message bytes.Buffer
	fmt.Fprintf(&message, "From: %s\r\n", sanitizeHeaderValue(from))
	fmt.Fprintf(&message, "To: %s\r\n", sanitizeHeaderValue(strings.Join(recipients, ", ")))
	fmt.Fprintf(&message, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", sanitizeHeaderValue("Fwd: "+forwardSubject)))
	fmt.Fprintf(&message, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	fmt.Fprintf(&message, "Message-ID: <%s@caocong-rule-forward>\r\n", uuid.NewString())
	message.WriteString("Auto-Submitted: auto-forwarded\r\n")
	message.WriteString("X-CaoCong-Rule-Forwarded: 1\r\n")
	message.WriteString("MIME-Version: 1.0\r\n")
	fmt.Fprintf(&message, "Content-Type: multipart/mixed; boundary=%q\r\n\r\n", writer.Boundary())
	message.Write(body.Bytes())
	return message.Bytes(), nil
}

func subtractDeliveredRecipients(all, delivered []string) []string {
	seen := make(map[string]struct{}, len(delivered))
	for _, address := range delivered {
		seen[strings.ToLower(strings.TrimSpace(address))] = struct{}{}
	}
	failed := make([]string, 0, len(all))
	for _, address := range all {
		if _, ok := seen[strings.ToLower(strings.TrimSpace(address))]; !ok {
			failed = append(failed, address)
		}
	}
	return failed
}

func sendInboundTelegramNotification(db *pgxpool.Pool, mailboxID string, mailID string, toAddr string, msg *ParsedMessage) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	var chatID, userToken, adminToken string
	var telegramEnabled bool
	if err := db.QueryRow(ctx, `
		SELECT COALESCE(ns.telegram_chat_id, ''), COALESCE(ns.telegram_enabled, false), COALESCE(ns.telegram_bot_token, ''),
		       COALESCE((SELECT trim(both '"' from value::text) FROM settings WHERE key='telegram_bot_token'), '')
		FROM mailboxes mb
		JOIN users u ON u.id = mb.user_id
		LEFT JOIN notification_settings ns ON ns.user_id = u.id
		WHERE mb.id=$1
	`, mailboxID).Scan(&chatID, &telegramEnabled, &userToken, &adminToken); err != nil {
		log.Debug().Err(err).Str("mailbox_id", mailboxID).Msg("SMTP: telegram notification settings not found")
		return
	}
	chatID = strings.TrimSpace(chatID)
	if !telegramEnabled || chatID == "" {
		return
	}
	botToken := strings.TrimSpace(userToken)
	if botToken == "" {
		decrypted, decryptErr := settingsecret.Decrypt("telegram_bot_token", strings.TrimSpace(adminToken))
		if decryptErr != nil {
			log.Warn().Err(decryptErr).Msg("SMTP: global Telegram token cannot be decrypted")
			return
		}
		botToken = strings.TrimSpace(decrypted)
	}
	if botToken == "" {
		return
	}

	subject := strings.TrimSpace(msg.Subject)
	if subject == "" {
		subject = "(no subject)"
	}
	from := strings.TrimSpace(msg.From)
	if strings.TrimSpace(msg.FromName) != "" {
		from = strings.TrimSpace(msg.FromName) + " <" + from + ">"
	}
	if from == "" {
		from = "unknown sender"
	}
	preview := telegramMailPreview(msg)
	lines := []string{
		"New inbound mail",
		"Mailbox: " + toAddr,
		"From: " + from,
		"Subject: " + subject,
	}
	if preview != "" {
		lines = append(lines, "Preview: "+preview)
	}
	if count := len(msg.Attachments); count > 0 {
		lines = append(lines, fmt.Sprintf("Attachments: %d", count))
	}
	text := strings.Join(lines, "\n")
	viewURL := frontendMailURL(mailboxID, mailID)
	if err := sendTelegramNotification(ctx, botToken, chatID, text, viewURL); err != nil {
		if viewURL != "" {
			if retryErr := sendTelegramNotification(ctx, botToken, chatID, text, ""); retryErr == nil {
				log.Warn().Str("error", sanitizeTelegramError(err, botToken)).Str("mailbox_id", mailboxID).Str("chat_id", chatID).Msg("SMTP: failed to send telegram action button; sent notification without button")
				return
			}
		}
		log.Warn().Str("error", sanitizeTelegramError(err, botToken)).Str("mailbox_id", mailboxID).Str("chat_id", chatID).Msg("SMTP: failed to send telegram new mail notification")
	}
}

var htmlTagRegexp = regexp.MustCompile(`(?s)<[^>]+>`)

func telegramMailPreview(msg *ParsedMessage) string {
	body := strings.TrimSpace(msg.BodyText)
	if body == "" && strings.TrimSpace(msg.BodyHTML) != "" {
		body = htmlTagRegexp.ReplaceAllString(msg.BodyHTML, " ")
		body = html.UnescapeString(body)
	}
	body = strings.Join(strings.Fields(body), " ")
	const maxRunes = 180
	runes := []rune(body)
	if len(runes) > maxRunes {
		return string(runes[:maxRunes]) + "..."
	}
	return body
}

func frontendMailURL(mailboxID string, mailID string) string {
	origin := weburl.Origin()
	if origin == "" || strings.TrimSpace(mailboxID) == "" || strings.TrimSpace(mailID) == "" {
		return ""
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return ""
	}
	values := url.Values{}
	values.Set("mailbox", mailboxID)
	values.Set("mail", mailID)
	return weburl.App("/?" + values.Encode())
}

func sendTelegramNotification(ctx context.Context, botToken string, chatID string, text string, viewURL string) error {
	payload := map[string]interface{}{
		"chat_id":                  chatID,
		"text":                     text,
		"disable_web_page_preview": true,
	}
	if strings.TrimSpace(viewURL) != "" {
		payload["reply_markup"] = map[string]interface{}{
			"inline_keyboard": [][]map[string]string{
				{
					{
						"text": "View mail",
						"url":  viewURL,
					},
				},
			},
		}
	}
	raw, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", botToken), bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("telegram sendMessage returned %s", resp.Status)
	}
	var body struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return err
	}
	if !body.OK {
		if strings.TrimSpace(body.Description) == "" {
			body.Description = "failed to send Telegram message"
		}
		return fmt.Errorf("%s", body.Description)
	}
	return nil
}

func sanitizeTelegramError(err error, botToken string) string {
	if err == nil {
		return ""
	}
	message := err.Error()
	if strings.TrimSpace(botToken) != "" {
		message = strings.ReplaceAll(message, botToken, "[redacted]")
	}
	return message
}

type autoReplySetting struct {
	Enabled    bool
	ReplyScope string
	Subject    string
	Content    string
	ReplyOnce  bool
	StartAt    *time.Time
	EndAt      *time.Time
}

// processAutoReply handles out-of-office style auto responders.
const autoReplySendLogMessage = "automatic reply"

func processAutoReply(db *pgxpool.Pool, mailboxID, toAddr, mailboxAddress, userID string, isAdmin bool, msg *ParsedMessage) {
	if msg == nil || strings.TrimSpace(msg.From) == "" || shouldSkipAutoReply(msg) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	target := strings.ToLower(strings.TrimSpace(msg.From))

	setting, ok := loadEffectiveAutoReply(db, mailboxID)
	if !ok || !setting.Enabled || strings.TrimSpace(setting.Content) == "" {
		return
	}

	now := time.Now()
	if setting.StartAt != nil && now.Before(*setting.StartAt) {
		return
	}
	if setting.EndAt != nil && now.After(*setting.EndAt) {
		return
	}
	if setting.ReplyScope == "external_only" && sameAddressDomain(toAddr, target) {
		return
	}
	if _, _, err := sendpolicy.EnsureMailboxCanSend(ctx, db, mailboxID); err != nil {
		log.Warn().Err(err).Str("mailbox_id", mailboxID).Msg("Auto-Reply blocked by send policy")
		return
	}

	logID, claimed, err := claimAutoReply(ctx, db, mailboxID, mailboxAddress, target, setting.ReplyOnce)
	if err != nil {
		log.Warn().Err(err).Str("mailbox_id", mailboxID).Msg("Auto-Reply claim failed")
		return
	}
	if !claimed {
		return
	}
	reservation, needed, err := sendpolicy.ReserveSendEnergy(ctx, db, userID, mailboxID, 1, isAdmin)
	if err != nil {
		_ = finishAutoReplyLog(ctx, db, logID, "", "failed", "automatic reply blocked by quota or energy policy")
		log.Warn().Err(err).Int("needed", needed).Str("mailbox_id", mailboxID).Msg("Auto-Reply blocked by quota or energy policy")
		return
	}

	subject := strings.TrimSpace(setting.Subject)
	if subject == "" {
		subject = "Message received"
	}
	replySubject := "Auto-Reply: " + subject
	bodyHtml := "<p>" + strings.ReplaceAll(html.EscapeString(setting.Content), "\n", "<br>") + "</p>"

	raw := fmt.Sprintf(
		"From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nAuto-Submitted: auto-replied\r\nMIME-Version: 1.0\r\nContent-Type: text/html; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n%s",
		sanitizeHeaderValue(toAddr),
		sanitizeHeaderValue(target),
		mime.QEncoding.Encode("utf-8", sanitizeHeaderValue(replySubject)),
		now.Format(time.RFC1123Z),
		bodyHtml,
	)
	channelID, delivered, deliveryErr := DeliverOutbound(ctx, db, toAddr, []string{target}, []byte(raw))
	if err := sendpolicy.FinalizeSendReservation(ctx, db, reservation, len(delivered)); err != nil {
		log.Error().Err(err).Str("mailbox_id", mailboxID).Msg("SMTP: failed to finalize Auto-Reply quota")
	}
	if len(delivered) == 0 {
		_ = finishAutoReplyLog(ctx, db, logID, channelID, "failed", "automatic reply delivery failed")
		if deliveryErr != nil {
			log.Warn().Err(deliveryErr).Str("mailbox_id", mailboxID).Str("to", target).Msg("Auto-Reply SMTP delivery failed")
		}
		return
	}
	if err := finishAutoReplyLog(ctx, db, logID, channelID, "sent", autoReplySendLogMessage); err != nil {
		// A pending durable claim deliberately continues to suppress another
		// reply when SMTP succeeded but recording the final state failed.
		log.Error().Err(err).Str("mailbox_id", mailboxID).Msg("Auto-Reply sent but log finalization failed")
	}

	log.Info().Str("mailbox_id", mailboxID).Str("to", target).Msg("Auto-Reply generated successfully")
}

// claimAutoReply serializes reply-once decisions across application processes.
// The pending row is committed before SMTP I/O, so a crash after the remote
// server accepts the message cannot cause a duplicate reply on the next inbound
// message. Failed attempts are marked failed and therefore remain retryable.
func claimAutoReply(ctx context.Context, db *pgxpool.Pool, mailboxID, from, target string, replyOnce bool) (string, bool, error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return "", false, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('auto-reply:' || $1 || ':' || lower($2), 0))`, mailboxID, target); err != nil {
		return "", false, err
	}
	if replyOnce {
		var exists bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM send_logs
				WHERE lower(from_addr)=lower($1)
				  AND lower(to_addr)=lower($2)
				  AND message=$3
				  AND status IN ('pending', 'sent')
				  AND created_at >= NOW() - INTERVAL '24 hours'
			)
		`, from, target, autoReplySendLogMessage).Scan(&exists); err != nil {
			return "", false, err
		}
		if exists {
			return "", false, tx.Commit(ctx)
		}
	}
	var logID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO send_logs (from_addr, to_addr, status, message)
		VALUES ($1, $2, 'pending', $3)
		RETURNING id::text
	`, from, target, autoReplySendLogMessage).Scan(&logID); err != nil {
		return "", false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", false, err
	}
	return logID, true, nil
}

func finishAutoReplyLog(ctx context.Context, db *pgxpool.Pool, logID, channelID, status, message string) error {
	var channelRef any
	if strings.TrimSpace(channelID) != "" {
		channelRef = channelID
	}
	_, err := db.Exec(ctx, `
		UPDATE send_logs SET channel_id=$1, status=$2, message=$3 WHERE id=$4
	`, channelRef, status, message, logID)
	return err
}

func loadEffectiveAutoReply(db *pgxpool.Pool, mailboxID string) (autoReplySetting, bool) {
	var setting autoReplySetting
	err := db.QueryRow(context.Background(), `
		SELECT is_enabled, COALESCE(reply_scope, 'all'), COALESCE(subject, ''), COALESCE(content, ''), reply_once, start_at, end_at
		FROM auto_replies
		WHERE mailbox_id=$1
	`, mailboxID).Scan(
		&setting.Enabled,
		&setting.ReplyScope,
		&setting.Subject,
		&setting.Content,
		&setting.ReplyOnce,
		&setting.StartAt,
		&setting.EndAt,
	)
	if err == nil {
		if setting.ReplyScope != "external_only" {
			setting.ReplyScope = "all"
		}
		return setting, true
	}

	var raw []byte
	err = db.QueryRow(context.Background(), `
		SELECT s.value
		FROM mailboxes mb
		JOIN settings s ON s.key = 'user_auto_reply:' || mb.user_id::text
		WHERE mb.id=$1
	`, mailboxID).Scan(&raw)
	if err != nil {
		return autoReplySetting{}, false
	}
	return decodeAutoReplySetting(raw)
}

func decodeAutoReplySetting(raw []byte) (autoReplySetting, bool) {
	var data map[string]interface{}
	if err := json.Unmarshal(raw, &data); err != nil {
		return autoReplySetting{}, false
	}
	setting := autoReplySetting{
		Enabled:    truthySetting(data["is_enabled"]) || truthySetting(data["enabled"]),
		ReplyScope: stringSetting(data["reply_scope"]),
		Subject:    stringSetting(data["subject"]),
		Content:    stringSetting(data["content"]),
		ReplyOnce:  data["reply_once"] == nil || truthySetting(data["reply_once"]),
	}
	if setting.Content == "" {
		setting.Content = stringSetting(data["bodyText"])
	}
	if setting.ReplyScope == "" {
		setting.ReplyScope = stringSetting(data["replyScope"])
	}
	if setting.ReplyScope != "external_only" {
		setting.ReplyScope = "all"
	}
	setting.StartAt = parseSettingTime(data["start_at"], data["startAt"])
	setting.EndAt = parseSettingTime(data["end_at"], data["endAt"])
	return setting, true
}

func shouldSkipAutoReply(msg *ParsedMessage) bool {
	if msg == nil {
		return true
	}
	autoSubmitted := strings.ToLower(strings.TrimSpace(msg.AutoSubmitted))
	if autoSubmitted != "" && autoSubmitted != "no" {
		return true
	}
	precedence := strings.ToLower(strings.TrimSpace(msg.Precedence))
	if precedence == "bulk" || precedence == "list" || precedence == "junk" {
		return true
	}
	return strings.TrimSpace(msg.ListID) != "" || strings.TrimSpace(msg.ListUnsubscribe) != ""
}

func shouldSkipRuleForward(msg *ParsedMessage) bool {
	if msg == nil || msg.RuleForwarded {
		return true
	}
	autoSubmitted := strings.ToLower(strings.TrimSpace(msg.AutoSubmitted))
	return autoSubmitted != "" && autoSubmitted != "no"
}

func sameAddressDomain(a, b string) bool {
	return addressDomain(a) != "" && strings.EqualFold(addressDomain(a), addressDomain(b))
}

func addressDomain(address string) string {
	parts := strings.Split(strings.TrimSpace(address), "@")
	if len(parts) != 2 {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(parts[1]))
}

func stringSetting(v interface{}) string {
	if value, ok := v.(string); ok {
		return strings.TrimSpace(value)
	}
	return ""
}

func sanitizeHeaderValue(value string) string {
	value = strings.ReplaceAll(value, "\r", " ")
	value = strings.ReplaceAll(value, "\n", " ")
	return strings.TrimSpace(value)
}

func truthySetting(v interface{}) bool {
	switch value := v.(type) {
	case bool:
		return value
	case string:
		return strings.EqualFold(strings.TrimSpace(value), "true") || strings.TrimSpace(value) == "1"
	case float64:
		return value != 0
	default:
		return false
	}
}

func parseSettingTime(values ...interface{}) *time.Time {
	for _, value := range values {
		text := stringSetting(value)
		if text == "" {
			continue
		}
		for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04"} {
			if parsed, err := time.Parse(layout, text); err == nil {
				return &parsed
			}
		}
	}
	return nil
}

var errSentCopyCommitUncertain = errors.New("sent-copy transaction commit outcome is uncertain")

func outboundStorageBytes(msg *ParsedMessage, raw []byte) int64 {
	total := int64(len(raw))
	if msg == nil {
		return total
	}
	for _, attachment := range msg.Attachments {
		total += int64(len(attachment.Data))
	}
	return total
}

// StoreOutboundMail persists a successfully submitted outbound message into the
// sender mailbox and consumes the capacity reserved before SMTP delivery.
func StoreOutboundMail(
	ctx context.Context,
	db *pgxpool.Pool,
	mailboxID, fromAddr string,
	recipients []string,
	msg *ParsedMessage,
	raw []byte,
	reservation *userquota.StorageReservation,
) (string, error) {
	if msg == nil {
		return "", fmt.Errorf("parsed outbound message is required")
	}
	sizeBytes := int64(len(raw))
	storageIncrease := outboundStorageBytes(msg, raw)
	if reservation == nil || reservation.MailboxID != mailboxID || reservation.Bytes != storageIncrease {
		return "", fmt.Errorf("invalid sent-copy storage reservation")
	}
	hasAttachment := len(msg.Attachments) > 0
	ccAddrs := msg.Cc
	if ccAddrs == nil {
		ccAddrs = []string{}
	}
	bccAddrs := msg.Bcc
	if bccAddrs == nil {
		bccAddrs = []string{}
	}

	// Write remote objects before opening the database transaction. Every
	// ordinary failure deletes all objects already written, rather than leaking
	// the earlier objects when a later attachment fails.
	type storedOutboundAttachment struct {
		filename, contentType, objectName, contentID string
		sizeBytes                                    int64
		inline                                       bool
	}
	storedAttachments := make([]storedOutboundAttachment, 0, len(msg.Attachments))
	cleanupStoredAttachments := true
	defer func() {
		if !cleanupStoredAttachments {
			return
		}
		for _, attachment := range storedAttachments {
			if attachment.objectName != "" {
				_ = storage.DeleteAttachment(context.Background(), db, attachment.objectName)
			}
		}
	}()
	for _, attachment := range msg.Attachments {
		objectName, _, err := storage.PutAttachment(ctx, db, attachment.Filename, bytes.NewReader(attachment.Data), int64(len(attachment.Data)), attachment.ContentType)
		if err != nil {
			return "", fmt.Errorf("write attachment %q: %w", attachment.Filename, err)
		}
		storedAttachments = append(storedAttachments, storedOutboundAttachment{
			filename: attachment.Filename, contentType: attachment.ContentType,
			objectName: objectName, contentID: attachment.ContentID,
			sizeBytes: int64(len(attachment.Data)), inline: attachment.Inline,
		})
	}

	tx, err := db.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	if err := userquota.LockAndConsumeStorageReservation(ctx, tx, reservation, storageIncrease); err != nil {
		return "", err
	}

	var nextUID int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(imap_uid),0)+1 FROM mails WHERE mailbox_id=$1`, mailboxID).Scan(&nextUID); err != nil {
		nextUID = 1
	}

	threadID, references := resolveThreadID(ctx, tx, mailboxID, msg)

	var mailID string
	err = tx.QueryRow(ctx, `
		INSERT INTO mails (
			mailbox_id, message_id,
			from_addr, from_name,
			to_addrs, cc_addrs, bcc_addrs, reply_to,
			subject, body_text, body_html,
			size_bytes, has_attachment,
			is_read, is_draft, is_sent,
			imap_uid,
			thread_id, in_reply_to, "references",
			received_at, sent_at
		) VALUES (
			$1, $2,
			$3, $4,
			$5, $6, $7, $8,
			$9, $10, $11,
			$12, $13,
			true, false, true,
			$14,
			COALESCE($16::uuid, gen_random_uuid()), $17, $18,
			$15, $15
		) RETURNING id::text`,
		mailboxID, nullStr(msg.MessageID),
		fromAddr, nullStr(msg.FromName),
		recipients, ccAddrs, bccAddrs, nullStr(msg.ReplyTo),
		msg.Subject, nullStr(msg.BodyText), nullStr(msg.BodyHTML),
		sizeBytes, hasAttachment,
		nextUID,
		time.Now(),
		threadIDArg(threadID), nullStr(msg.InReplyTo), references,
	).Scan(&mailID)
	if err != nil {
		return "", fmt.Errorf("insert outbound mail: %w", err)
	}

	if len(storedAttachments) > 0 {
		for _, attachment := range storedAttachments {
			_, dbErr := tx.Exec(ctx, `
				INSERT INTO attachments (mail_id, filename, content_type, size_bytes, storage_path, is_inline, content_id)
				VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''))`,
				mailID, attachment.filename, attachment.contentType, attachment.sizeBytes,
				attachment.objectName, attachment.inline, attachment.contentID,
			)
			if dbErr != nil {
				return "", fmt.Errorf("insert attachment record %q: %w", attachment.filename, dbErr)
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		if !errors.Is(err, pgx.ErrTxCommitRollback) {
			// The server may have committed before the connection failed. Preserve
			// the objects rather than deleting data that committed rows reference;
			// an uncommitted reservation expires automatically.
			cleanupStoredAttachments = false
			return "", fmt.Errorf("%w: %v", errSentCopyCommitUncertain, err)
		}
		return "", err
	}
	cleanupStoredAttachments = false
	return mailID, nil
}

// nullStr converts an empty string to nil (for nullable TEXT columns).
func nullStr(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}

// resolveThreadID determines which conversation a message joins within a
// mailbox. It looks up an existing thread by the message's In-Reply-To /
// References (parent already stored), and as a fallback checks whether an
// earlier message already references THIS message (reply arrived first).
// Returns the existing thread_id (empty string => start a new thread) plus the
// de-duplicated references list to persist.
func resolveThreadID(ctx context.Context, tx pgx.Tx, mailboxID string, msg *ParsedMessage) (string, []string) {
	refs := make([]string, 0, len(msg.References)+1)
	seen := map[string]struct{}{}
	addRef := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		refs = append(refs, id)
	}
	for _, r := range msg.References {
		addRef(r)
	}
	addRef(msg.InReplyTo)

	var threadID string
	if len(refs) > 0 {
		_ = tx.QueryRow(ctx, `
			SELECT thread_id::text FROM mails
			WHERE mailbox_id=$1 AND thread_id IS NOT NULL AND message_id = ANY($2)
			ORDER BY received_at ASC LIMIT 1`, mailboxID, refs).Scan(&threadID)
	}
	if threadID == "" && strings.TrimSpace(msg.MessageID) != "" {
		_ = tx.QueryRow(ctx, `
			SELECT thread_id::text FROM mails
			WHERE mailbox_id=$1 AND thread_id IS NOT NULL
			  AND (in_reply_to=$2 OR $2 = ANY("references"))
			ORDER BY received_at ASC LIMIT 1`, mailboxID, strings.TrimSpace(msg.MessageID)).Scan(&threadID)
	}
	return threadID, refs
}

// threadIDArg maps an empty thread id to nil so the INSERT's
// COALESCE($n::uuid, gen_random_uuid()) starts a fresh thread.
func threadIDArg(threadID string) interface{} {
	if strings.TrimSpace(threadID) == "" {
		return nil
	}
	return threadID
}
