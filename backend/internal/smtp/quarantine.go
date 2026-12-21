package smtp

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nodemail/backend/internal/userquota"
)

// StoreBlockedMail persists the complete original message in a mailbox-owned
// quarantine. It shares the mailbox storage lock and quota calculation with
// normal delivery, and a stable fingerprint absorbs SMTP retries while the
// quarantine item exists.
func StoreBlockedMail(
	ctx context.Context,
	db *pgxpool.Pool,
	mailboxID, toAddr string,
	msg *ParsedMessage,
	raw []byte,
	reason, riskLevel string,
) error {
	if db == nil || msg == nil || strings.TrimSpace(mailboxID) == "" || len(raw) == 0 {
		return errors.New("invalid quarantined message")
	}
	fingerprint := sha256.Sum256(raw)
	symbols := "{}"
	if len(msg.SpamSymbols) > 0 {
		encoded, err := json.Marshal(msg.SpamSymbols)
		if err != nil {
			return fmt.Errorf("encode quarantine spam symbols: %w", err)
		}
		symbols = string(encoded)
	}

	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// Use the same mailbox-specific serialization point as normal delivery.
	// This makes a retry race safely with quarantine release and lets a retry
	// recognize the Inbox copy after the quarantine row has been removed.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('smtp-inbound:' || $1, 0))`, mailboxID); err != nil {
		return fmt.Errorf("lock quarantine fingerprint: %w", err)
	}
	scope, err := userquota.LockMailboxStorage(ctx, tx, mailboxID)
	if err != nil {
		return err
	}
	var exists bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM blocked_mails
			WHERE mailbox_id=$1 AND raw_sha256=$2
			UNION ALL
			SELECT 1 FROM mails
			WHERE mailbox_id=$1 AND inbound_raw_sha256=$2
			  AND created_at > NOW() - make_interval(secs => $3)
		)
	`, mailboxID, fingerprint[:], int(inboundDeliveryDedupWindow/time.Second)).Scan(&exists); err != nil {
		return fmt.Errorf("check quarantine fingerprint: %w", err)
	}
	if exists {
		return nil
	}
	if err := userquota.CheckAdditionalForScopeLocked(ctx, tx, scope, int64(len(raw))); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO blocked_mails (
			mailbox_id, from_addr, to_addr, subject, reason, risk_level,
			raw_headers, raw_message, raw_size, raw_sha256, status,
			spam_score, spam_action, spam_symbols, spam_report,
			spf_pass, dkim_pass, dmarc_pass, auth_results,
			received_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5, $6,
			$7, $8, $9, $10, 'pending',
			$11, $12, $13::jsonb, $14,
			$15, $16, $17, $18,
			$19, NOW()
		)
	`, mailboxID, msg.From, strings.ToLower(strings.TrimSpace(toAddr)), msg.Subject,
		normalizeQuarantineReason(reason), normalizeQuarantineRisk(riskLevel),
		nullStr(msg.AuthResults), raw, int64(len(raw)), fingerprint[:],
		msg.SpamScore, nullStr(msg.SpamAction), symbols, nullStr(msg.SpamReport),
		msg.SPFPass, msg.DKIMPass, msg.DMARCPass, nullStr(msg.AuthResults), time.Now(),
	); err != nil {
		return fmt.Errorf("insert quarantined message: %w", err)
	}
	return tx.Commit(ctx)
}

func normalizeQuarantineReason(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "blacklist", "phishing", "malware", "fraud", "adult", "suspicious":
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return "spam"
	}
}

func normalizeQuarantineRisk(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "low", "medium", "high", "critical":
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return "high"
	}
}
