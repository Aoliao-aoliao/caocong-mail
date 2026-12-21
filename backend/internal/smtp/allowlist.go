package smtp

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// senderAllowedForMailbox reports whether the mailbox's owning user has
// allow-listed the sender via the per-user allow list (mail_acl type='allow',
// surfaced in the UI as "白名单管理"). Both the envelope sender and the
// From-header address are matched, so a user can whitelist whichever they see.
//
// This is what makes the per-user whitelist actually bypass the junk classifier:
// the inbound path calls it per recipient and clears the junk flag on a match.
func senderAllowedForMailbox(ctx context.Context, db *pgxpool.Pool, mailboxID, envelopeFrom, headerFrom string) bool {
	if strings.TrimSpace(mailboxID) == "" {
		return false
	}
	rows, err := db.Query(ctx, `
		SELECT pattern FROM mail_acl
		WHERE type = 'allow'
		  AND user_id = (SELECT user_id FROM mailboxes WHERE id = $1)
		  AND (mailbox_id IS NULL OR mailbox_id = $1)
	`, mailboxID)
	if err != nil {
		return false
	}
	defer rows.Close()

	var patterns []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err == nil {
			patterns = append(patterns, p)
		}
	}
	if len(patterns) == 0 {
		return false
	}
	return matchAllowPattern(patterns, envelopeFrom) || matchAllowPattern(patterns, headerFrom)
}

// matchAllowPattern matches a sender address against per-user allow patterns:
//
//	user@domain.com  exact address
//	@domain.com      any address at that domain
//	domain.com       (bare) any address at that domain
//	*.domain.com     any subdomain of domain.com
func matchAllowPattern(patterns []string, sender string) bool {
	sender = strings.ToLower(strings.TrimSpace(sender))
	if sender == "" {
		return false
	}
	domain := sender
	if at := strings.LastIndex(sender, "@"); at >= 0 {
		domain = sender[at+1:]
	}
	for _, p := range patterns {
		p = strings.ToLower(strings.TrimSpace(p))
		switch {
		case p == "":
			continue
		case strings.HasPrefix(p, "*."):
			suffix := strings.TrimPrefix(p, "*.")
			if domain == suffix || strings.HasSuffix(domain, "."+suffix) {
				return true
			}
		case strings.HasPrefix(p, "@"):
			if domain == strings.TrimPrefix(p, "@") {
				return true
			}
		case strings.Contains(p, "@"):
			if p == sender {
				return true
			}
		default: // bare domain
			if domain == p {
				return true
			}
		}
	}
	return false
}
