package smtp

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"
)

// headerBlock returns the header portion of a raw RFC822 message (everything up
// to the first blank line), used to quote the original headers in a bounce.
func headerBlock(raw []byte) string {
	if i := bytes.Index(raw, []byte("\r\n\r\n")); i >= 0 {
		return string(raw[:i])
	}
	if i := bytes.Index(raw, []byte("\n\n")); i >= 0 {
		return string(raw[:i])
	}
	if len(raw) > 4096 {
		return string(raw[:4096])
	}
	return string(raw)
}

// buildBounceDSN constructs a delivery-status bounce reporting that recipient was
// permanently undeliverable. It is addressed to envelopeFrom (the original
// Return-Path / MAIL FROM) so the originating system can correlate it (via the
// quoted original Message-ID) and stop emailing the address.
//
// The bounce is a single text/plain part: this mail system reconstructs stored
// messages from their parsed body rather than preserving raw MIME, so a
// multipart/report structure would not survive storage. All RFC 3464 status
// fields are therefore inlined into the body, keeping the report both
// human-readable and machine-greppable.
func buildBounceDSN(envelopeFrom, recipient, diagnostic string, original []byte) []byte {
	// A bounce is stored locally rather than relayed, so an unusable EHLO name is
	// only cosmetic here and the best available value is used as-is.
	host, _ := outboundHelloName()
	if host == "" {
		host = "localhost"
	}
	now := time.Now()
	msgID := fmt.Sprintf("<dsn-%d@%s>", now.UnixNano(), host)
	if strings.TrimSpace(diagnostic) == "" {
		diagnostic = "delivery failed after repeated attempts"
	}
	diag := strings.ReplaceAll(strings.ReplaceAll(diagnostic, "\r", " "), "\n", " ")
	date := now.Format(time.RFC1123Z)

	var b bytes.Buffer
	fmt.Fprintf(&b, "From: Mail Delivery Subsystem <mailer-daemon@%s>\r\n", host)
	fmt.Fprintf(&b, "To: <%s>\r\n", envelopeFrom)
	fmt.Fprintf(&b, "Subject: Undelivered Mail Returned to Sender\r\n")
	fmt.Fprintf(&b, "Date: %s\r\n", date)
	fmt.Fprintf(&b, "Message-ID: %s\r\n", msgID)
	fmt.Fprintf(&b, "Auto-Submitted: auto-replied\r\n")
	fmt.Fprintf(&b, "X-Failed-Recipients: %s\r\n", recipient)
	fmt.Fprintf(&b, "MIME-Version: 1.0\r\n")
	fmt.Fprintf(&b, "Content-Type: text/plain; charset=utf-8\r\n")
	fmt.Fprintf(&b, "\r\n")

	fmt.Fprintf(&b, "This is the mail system at host %s.\r\n\r\n", host)
	fmt.Fprintf(&b, "I'm sorry to have to inform you that your message could not be delivered\r\n")
	fmt.Fprintf(&b, "to one or more recipients. It has permanently failed for the reason\r\n")
	fmt.Fprintf(&b, "quoted below.\r\n\r\n")
	fmt.Fprintf(&b, "<%s>: %s\r\n\r\n", recipient, diag)

	fmt.Fprintf(&b, "----- Delivery status -----\r\n")
	fmt.Fprintf(&b, "Reporting-MTA: dns; %s\r\n", host)
	fmt.Fprintf(&b, "Final-Recipient: rfc822; %s\r\n", recipient)
	fmt.Fprintf(&b, "Action: failed\r\n")
	fmt.Fprintf(&b, "Status: 5.1.1\r\n")
	fmt.Fprintf(&b, "Diagnostic-Code: smtp; %s\r\n\r\n", diag)

	fmt.Fprintf(&b, "----- Original message headers -----\r\n")
	fmt.Fprintf(&b, "%s\r\n", headerBlock(original))
	return b.Bytes()
}

// deliverBounce generates a bounce for a failed recipient and stores it into the
// local mailbox of envelopeFrom, so the originating system (which polls that
// mailbox) can process the bounce. Best-effort: failures are logged, not fatal.
func deliverBounce(ctx context.Context, db *pgxpool.Pool, envelopeFrom, recipient, diagnostic string, original []byte) {
	base := baseAddress(envelopeFrom)
	var mailboxID string
	if err := db.QueryRow(ctx,
		`SELECT id::text FROM mailboxes WHERE lower(address) = $1 LIMIT 1`, base,
	).Scan(&mailboxID); err != nil {
		log.Warn().Str("to", base).Str("bounced_recipient", recipient).
			Msg("DSN: no local mailbox for bounce sender, dropping bounce")
		return
	}

	raw := buildBounceDSN(envelopeFrom, recipient, diagnostic, original)
	msg, err := ParseMessage(bytes.NewReader(raw))
	if err != nil {
		log.Error().Err(err).Msg("DSN: failed to parse generated bounce")
		return
	}
	// The bounce is single-part text; ensure no parts are treated as attachments
	// (attachment storage may be unconfigured and is unnecessary here).
	msg.Attachments = nil
	if err := StoreMail(ctx, db, mailboxID, base, msg, time.Now(), raw); err != nil {
		log.Error().Err(err).Str("to", base).Msg("DSN: failed to store bounce")
		return
	}
	log.Info().Str("bounced_recipient", recipient).Str("to", base).
		Msg("DSN: bounce delivered to local mailbox")
}
