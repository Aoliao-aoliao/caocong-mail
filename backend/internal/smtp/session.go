package smtp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/emersion/go-sasl"
	gosmtp "github.com/emersion/go-smtp"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/antispam"
	"github.com/nodemail/backend/internal/clientproto"
	"github.com/nodemail/backend/internal/contactsync"
	mailpkg "github.com/nodemail/backend/internal/mail"
	"github.com/nodemail/backend/internal/mailpolicy"
	"github.com/nodemail/backend/internal/sendpolicy"
	"github.com/nodemail/backend/internal/userquota"
	"github.com/rs/zerolog/log"
	"golang.org/x/crypto/bcrypt"
)

type smtpBackend struct {
	db         *pgxpool.Pool
	submission bool
}

func (b *smtpBackend) NewSession(c *gosmtp.Conn) (gosmtp.Session, error) {
	ipStr := "unknown"
	if c.Conn() != nil && c.Conn().RemoteAddr() != nil {
		ipStr = strings.Split(c.Conn().RemoteAddr().String(), ":")[0]
	}

	var blData string
	b.db.QueryRow(context.Background(), "SELECT value FROM settings WHERE key='sys_blacklists'").Scan(&blData)
	if blData != "" {
		now := time.Now()
		for _, rule := range mailpolicy.ParseBlacklist(blData) {
			if mailpolicy.MatchesIP(rule, ipStr, now) {
				log.Warn().Str("ip", ipStr).Msg("SMTP: connection dropped by global IP firewall")
				return nil, &gosmtp.SMTPError{Code: 554, Message: "Connection rejected by policy"}
			}
		}
	}

	return &session{
		db:         b.db,
		remoteAddr: ipStr,
		submission: b.submission,
	}, nil
}

type session struct {
	db         *pgxpool.Pool
	remoteAddr string
	submission bool

	from      string
	rcpt      []string
	helloName string

	authenticated      bool
	authUserID         string
	authMailboxID      string
	authMailboxAddress string
	authDisplayName    string
}

func (s *session) Mail(from string, opts *gosmtp.MailOptions) error {
	addr := strings.ToLower(strings.TrimSpace(from))
	if s.submission {
		if !s.authenticated {
			return &gosmtp.SMTPError{Code: 530, Message: "Authentication required"}
		}
		// The envelope-from must belong to the authenticated user. Two cases:
		//   1. the authenticated mailbox itself, with optional "+tag" (VERP), or
		//   2. a DIFFERENT mailbox owned by the same user — the standard VERP
		//      split where mail is sent/authenticated as noreply@ but uses a
		//      replies+verp-KEY@ return path so bounces route to replies@.
		// The From-header check (below) still pins the visible sender, so this
		// only affects the bounce return path.
		if addr == "" {
			return &gosmtp.SMTPError{Code: 553, Message: "MAIL FROM must match the authenticated mailbox"}
		}
		if base := baseAddress(addr); base != s.authMailboxAddress {
			var owned bool
			_ = s.db.QueryRow(context.Background(),
				`SELECT EXISTS(SELECT 1 FROM mailboxes WHERE lower(address)=$1 AND user_id=$2)`,
				base, s.authUserID).Scan(&owned)
			if !owned {
				return &gosmtp.SMTPError{Code: 553, Message: "MAIL FROM must match the authenticated mailbox"}
			}
		}
		s.from = addr
		return nil
	}

	var blData string
	s.db.QueryRow(context.Background(), "SELECT value FROM settings WHERE key='sys_blacklists'").Scan(&blData)
	if blData != "" {
		now := time.Now()
		for _, rule := range mailpolicy.ParseBlacklist(blData) {
			if mailpolicy.MatchesSender(rule, addr, now) {
				log.Warn().Str("from", addr).Str("rule_type", rule.Type).Msg("SMTP: sender blocked by global firewall")
				return &gosmtp.SMTPError{Code: 554, Message: "Sender address rejected by policy"}
			}
		}
	}

	s.from = addr
	return nil
}

func (s *session) Rcpt(to string, opts *gosmtp.RcptOptions) error {
	addr := strings.ToLower(strings.TrimSpace(to))
	if s.submission {
		if !s.authenticated {
			return &gosmtp.SMTPError{Code: 530, Message: "Authentication required"}
		}
		if addr == "" || !strings.Contains(addr, "@") {
			return &gosmtp.SMTPError{Code: 550, Message: "Invalid recipient"}
		}
		s.rcpt = append(s.rcpt, addr)
		return nil
	}

	var mailboxID string
	var receiveEnabled bool
	var isArchived bool
	const rcptLookup = `SELECT id::text, COALESCE(receive_enabled, true), is_archived FROM mailboxes WHERE lower(address) = $1 LIMIT 1`
	err := s.db.QueryRow(context.Background(), rcptLookup, addr).Scan(&mailboxID, &receiveEnabled, &isArchived)
	if err != nil {
		// Plus-addressing: an address like replies+verp-KEY@domain has no mailbox
		// of its own, so deliver it to the base mailbox (replies@domain). This is
		// what lets VERP bounce return-paths (e.g. Discourse's) be received.
		if base := baseAddress(addr); base != addr {
			err = s.db.QueryRow(context.Background(), rcptLookup, base).Scan(&mailboxID, &receiveEnabled, &isArchived)
		}
	}
	if err != nil {
		log.Warn().Str("to", to).Msg("SMTP: rejected unknown recipient")
		return &gosmtp.SMTPError{
			Code:         550,
			EnhancedCode: gosmtp.EnhancedCode{5, 1, 1},
			Message:      fmt.Sprintf("User %s not found", to),
		}
	}
	if isArchived {
		log.Warn().Str("to", to).Msg("SMTP: rejected archived recipient")
		return &gosmtp.SMTPError{
			Code:         550,
			EnhancedCode: gosmtp.EnhancedCode{5, 1, 1},
			Message:      fmt.Sprintf("User %s not available", to),
		}
	}
	if !receiveEnabled {
		log.Warn().Str("to", to).Msg("SMTP: rejected paused recipient")
		return &gosmtp.SMTPError{
			Code:         550,
			EnhancedCode: gosmtp.EnhancedCode{5, 2, 1},
			Message:      fmt.Sprintf("User %s is not accepting mail", to),
		}
	}
	s.rcpt = append(s.rcpt, addr+"|"+mailboxID)
	return nil
}

func (s *session) Data(r io.Reader) error {
	if len(s.rcpt) == 0 {
		return &gosmtp.SMTPError{Code: 503, Message: "No valid recipients"}
	}

	raw, err := io.ReadAll(io.LimitReader(r, 25*1024*1024))
	if err != nil {
		return fmt.Errorf("reading message: %w", err)
	}

	msg, err := ParseMessage(bytes.NewReader(raw))
	if err != nil {
		log.Error().Err(err).Msg("SMTP: failed to parse message")
		msg = &ParsedMessage{
			From:     s.from,
			Subject:  "(parse error)",
			BodyText: sanitizeText(raw),
		}
	}
	if msg.From == "" {
		msg.From = s.from
	}

	if s.submission {
		return s.handleSubmission(raw, msg)
	}
	return s.handleInbound(raw, msg)
}

func (s *session) handleInbound(raw []byte, msg *ParsedMessage) error {
	receivedAt := time.Now()
	if !msg.Date.IsZero() {
		receivedAt = msg.Date
	}

	verify := mailpkg.VerifyInbound(s.remoteAddr, s.from, raw, s.helloName)
	if verify.DMARCPolicy == "reject" && !verify.DMARCPass {
		log.Warn().Str("from", s.from).Str("ip", s.remoteAddr).Msg("SMTP: rejected by DMARC reject policy")
		return &gosmtp.SMTPError{Code: 550, Message: "Rejected by DMARC policy of sender domain"}
	}

	markAsJunk := verify.DMARCPolicy == "quarantine" && !verify.DMARCPass
	recipients := make([]string, 0, len(s.rcpt))
	for _, entry := range s.rcpt {
		parts := strings.SplitN(entry, "|", 2)
		recipients = append(recipients, parts[0])
	}
	spamResult := antispam.CheckInbound(context.Background(), s.db, s.remoteAddr, s.helloName, s.from, recipients, raw)
	if spamResult.Error != "" {
		log.Warn().Str("from", s.from).Str("ip", s.remoteAddr).Str("error", spamResult.Error).Msg("SMTP: antispam check failed open")
	}
	if spamResult.Junk {
		markAsJunk = true
	}
	// Bounces/DSNs use a null return-path (MAIL FROM:<>). Never file them as junk:
	// they are delivery feedback, and junking them would hide them from POP3
	// bounce-polling (e.g. Discourse reading its VERP bounces from replies@).
	if strings.TrimSpace(s.from) == "" {
		markAsJunk = false
		spamResult.Reject = false
	}
	msg.AuthResults = verify.AuthHeader
	if verify.SPFPass {
		t := true
		msg.SPFPass = &t
	} else {
		f := false
		msg.SPFPass = &f
	}
	if verify.DKIMPass {
		t := true
		msg.DKIMPass = &t
	} else {
		f := false
		msg.DKIMPass = &f
	}
	if verify.DMARCPass {
		t := true
		msg.DMARCPass = &t
	} else {
		f := false
		msg.DMARCPass = &f
	}
	msg.IsJunkOverride = markAsJunk
	msg.SpamScore = spamResult.Score
	msg.SpamAction = spamResult.Action
	msg.SpamSymbols = spamResult.Symbols
	msg.SpamReport = spamResult.Report

	var firstStoreErr error
	for _, entry := range s.rcpt {
		parts := strings.SplitN(entry, "|", 2)
		addr, mailboxID := parts[0], parts[1]

		// Per-recipient allow list: if this mailbox's owner has whitelisted the
		// sender (白名单管理 / mail_acl type='allow'), deliver to the inbox even
		// when the message was flagged as junk. Reset per iteration since msg is
		// shared across recipients.
		msg.IsJunkOverride = markAsJunk
		senderAllowed := senderAllowedForMailbox(context.Background(), s.db, mailboxID, s.from, msg.From)
		if markAsJunk && senderAllowed {
			msg.IsJunkOverride = false
		}

		var storeErr error
		quarantined := spamResult.Reject && !senderAllowed
		if quarantined {
			reason := "spam"
			if strings.EqualFold(strings.TrimSpace(spamResult.Action), "blacklisted") {
				reason = "blacklist"
			}
			storeErr = StoreBlockedMail(context.Background(), s.db, mailboxID, addr, msg, raw, reason, "high")
		} else {
			storeErr = StoreMail(context.Background(), s.db, mailboxID, addr, msg, receivedAt, raw)
		}
		if storeErr != nil {
			if firstStoreErr == nil {
				firstStoreErr = storeErr
			}
			log.Error().Err(storeErr).Str("mailbox", addr).Bool("quarantined", quarantined).Msg("SMTP: failed to store message")
		} else if quarantined {
			log.Warn().
				Str("from", msg.From).
				Str("to", addr).
				Float64("spam_score", spamResult.Score).
				Str("spam_action", spamResult.Action).
				Msg("SMTP: message stored in quarantine")
		} else {
			log.Info().
				Str("from", msg.From).
				Str("to", addr).
				Str("subject", msg.Subject).
				Bool("spf", verify.SPFPass).
				Bool("dkim", verify.DKIMPass).
				Bool("dmarc", verify.DMARCPass).
				Str("dmarc_policy", verify.DMARCPolicy).
				Float64("spam_score", spamResult.Score).
				Str("spam_action", spamResult.Action).
				Msg("SMTP: message delivered")
		}
	}
	if firstStoreErr != nil {
		if errors.Is(firstStoreErr, userquota.ErrStorageQuotaExceeded) {
			return &gosmtp.SMTPError{
				Code:         552,
				EnhancedCode: gosmtp.EnhancedCode{5, 2, 2},
				Message:      "Mailbox storage quota exceeded",
			}
		}
		return &gosmtp.SMTPError{
			Code:         451,
			EnhancedCode: gosmtp.EnhancedCode{4, 3, 0},
			Message:      "Temporary local delivery failure",
		}
	}

	return nil
}

func (s *session) handleSubmission(raw []byte, msg *ParsedMessage) error {
	if !s.authenticated {
		return &gosmtp.SMTPError{Code: 530, Message: "Authentication required"}
	}
	if msg.From != "" && baseAddress(msg.From) != s.authMailboxAddress {
		return &gosmtp.SMTPError{Code: 553, Message: "From header must match the authenticated mailbox"}
	}

	if _, _, err := sendpolicy.EnsureCanSend(context.Background(), s.db, s.authUserID, s.authMailboxID); err != nil {
		log.Warn().Err(err).Str("mailbox", s.authMailboxAddress).Msg("SMTP submission blocked by send policy")
		return &gosmtp.SMTPError{Code: 550, Message: sendpolicy.DisabledMessage}
	}

	recipients := make([]string, 0, len(s.rcpt))
	for _, rcpt := range s.rcpt {
		recipients = append(recipients, strings.ToLower(strings.TrimSpace(rcpt)))
	}

	ctx := context.Background()

	// Sending within the daily quota is free; only recipients beyond it are
	// charged energy (same policy as web compose). Non-delivered recipients
	// are refunded after the delivery loop.
	var isAdmin bool
	_ = s.db.QueryRow(ctx, `SELECT COALESCE(is_admin, false) FROM users WHERE id=$1`, s.authUserID).Scan(&isAdmin)
	reservation, needed, chargeErr := sendpolicy.ReserveSendEnergy(ctx, s.db, s.authUserID, s.authMailboxID, len(recipients), isAdmin)
	if errors.Is(chargeErr, sendpolicy.ErrQuotaExceeded) {
		return &gosmtp.SMTPError{Code: 452, Message: "Daily send quota exceeded"}
	}
	if errors.Is(chargeErr, sendpolicy.ErrInsufficientEnergy) {
		log.Warn().Str("mailbox", s.authMailboxAddress).Int("needed", needed).Msg("SMTP submission rejected: insufficient sending energy")
		return &gosmtp.SMTPError{
			Code:         450,
			EnhancedCode: gosmtp.EnhancedCode{4, 7, 0},
			Message:      fmt.Sprintf("Insufficient sending energy: %d points required", needed),
		}
	}
	if chargeErr != nil {
		log.Error().Err(chargeErr).Str("mailbox", s.authMailboxAddress).Msg("SMTP submission could not reserve daily quota")
		return &gosmtp.SMTPError{Code: 451, Message: "Temporary quota service failure"}
	}
	storageReservation, storageErr := userquota.ReserveMailboxStorageForUser(ctx, s.db, s.authMailboxID, s.authUserID, outboundStorageBytes(msg, raw))
	if storageErr != nil {
		if finalizeErr := sendpolicy.FinalizeSendReservation(ctx, s.db, reservation, 0); finalizeErr != nil {
			log.Error().Err(finalizeErr).Str("mailbox", s.authMailboxAddress).Msg("SMTP submission failed to release send quota after storage rejection")
		}
		if errors.Is(storageErr, userquota.ErrStorageQuotaExceeded) {
			return &gosmtp.SMTPError{
				Code:         452,
				EnhancedCode: gosmtp.EnhancedCode{4, 2, 2},
				Message:      "Mailbox storage quota exceeded",
			}
		}
		if errors.Is(storageErr, userquota.ErrMailboxOwnershipChanged) || errors.Is(storageErr, pgx.ErrNoRows) {
			return &gosmtp.SMTPError{Code: 550, Message: "Authenticated mailbox is no longer available"}
		}
		log.Error().Err(storageErr).Str("mailbox", s.authMailboxAddress).Msg("SMTP submission could not reserve sent-copy storage")
		return &gosmtp.SMTPError{Code: 451, Message: "Temporary storage quota service failure"}
	}

	var delivered []string
	var lastChannelID string
	var transient int
	var lastErr error

	// Deliver per recipient so each address can be tracked, suppressed, and
	// bounced independently.
	for _, rcpt := range recipients {
		// Same-server recipient: deliver straight into the local mailbox. Routing
		// it out through our own MX would loop back into the inbound listener from
		// an internal source IP that the domain's SPF doesn't authorize, so a
		// p=reject DMARC policy would bounce our own authenticated mail. Checked
		// before the suppression list because local addresses never go through
		// the MX and must never be treated as dead-on-the-internet; a previous
		// successful local delivery also clears any stale suppression entry.
		if mailboxID, ok := ResolveLocalMailbox(ctx, s.db, rcpt); ok {
			receivedAt := time.Now()
			if !msg.Date.IsZero() {
				receivedAt = msg.Date
			}
			if err := StoreMail(ctx, s.db, mailboxID, rcpt, msg, receivedAt, raw); err != nil {
				lastErr = err
				_ = InsertSendLogs(ctx, s.db, "", "", s.authMailboxAddress, []string{rcpt}, "failed", "local delivery: "+err.Error())
				transient++
				log.Error().Err(err).Str("to", rcpt).Msg("SMTP submission: local delivery failed")
				continue
			}
			ClearDeliveryFailure(ctx, s.db, rcpt)
			delivered = append(delivered, rcpt)
			continue
		}

		// Known-dead address: bounce immediately without re-dialing the MX. The
		// DSN is only emitted on the first hit (MarkBounceNotified) to avoid
		// flooding the sender with a bounce on every retry.
		if IsAddressSuppressed(ctx, s.db, rcpt) {
			if MarkBounceNotified(ctx, s.db, rcpt) {
				deliverBounce(ctx, s.db, s.from, rcpt, "recipient address suppressed after repeated delivery failures", raw)
			}
			_ = InsertSendLogs(ctx, s.db, "", "", s.authMailboxAddress, []string{rcpt}, "failed", "suppressed: repeated delivery failures")
			log.Warn().Str("to", rcpt).Msg("SMTP submission: recipient suppressed, bounced without delivery")
			continue
		}

		// Relay with the full envelope-from (s.from), which preserves any VERP
		// return path (e.g. noreply+verp-abc@host) the submitting system set.
		// Using the bare mailbox address here would strip the VERP token, so
		// bounces would come back without it and the originating system (e.g.
		// Discourse) could not attribute them to a specific message/recipient.
		channelID, _, err := DeliverOutbound(ctx, s.db, s.from, []string{rcpt}, raw)
		if err != nil {
			lastErr = err
			_ = InsertSendLogs(ctx, s.db, "", "", s.authMailboxAddress, []string{rcpt}, "failed", err.Error())

			switch {
			case isRecipientRejection(err):
				// The verdict is about this address, so it counts toward
				// suppression: once it has proven dead, stop dialling out for it
				// at all, which is what keeps the sending IP's reputation intact.
				if RecordDeliveryFailure(ctx, s.db, rcpt, err.Error()) {
					if MarkBounceNotified(ctx, s.db, rcpt) {
						deliverBounce(ctx, s.db, s.from, rcpt, err.Error(), raw)
					}
					log.Warn().Err(err).Str("to", rcpt).Msg("SMTP submission: recipient reached failure threshold, bounced")
				} else {
					transient++
					log.Error().Err(err).Str("to", rcpt).Msg("SMTP submission: recipient rejected, awaiting retry")
				}

			case isPermanentRejection(err):
				// Final for this message but not a judgement on the address: the
				// cause is our EHLO name, envelope sender, IP or content. Bounce
				// it and leave the address alone, so mail resumes the moment the
				// real cause is fixed.
				deliverBounce(ctx, s.db, s.from, rcpt, err.Error(), raw)
				log.Warn().Err(err).Str("to", rcpt).Msg("SMTP submission: rejected for a reason unrelated to the recipient, bounced without suppressing")

			default:
				// Network-level failure: the peer never gave a verdict, so a
				// single attempt says nothing about the address. Only a
				// persistent pattern — many attempts spanning at least a day —
				// means the MX is dead (e.g. expired mail hosting blackholing
				// port 25); then bounce once and suppress, instead of letting
				// the submitting client retry a dead address forever.
				if RecordNetworkFailure(ctx, s.db, rcpt, err.Error()) {
					if MarkBounceNotified(ctx, s.db, rcpt) {
						deliverBounce(ctx, s.db, s.from, rcpt, err.Error(), raw)
					}
					log.Warn().Err(err).Str("to", rcpt).Msg("SMTP submission: persistent network failure, recipient suppressed, bounced")
				} else {
					transient++
					log.Error().Err(err).Str("to", rcpt).Msg("SMTP submission: delivery failed (transient)")
				}
			}
			continue
		}

		ClearDeliveryFailure(ctx, s.db, rcpt)
		delivered = append(delivered, rcpt)
		lastChannelID = channelID
	}

	// Save one copy in the sender's Sent folder for the recipients we delivered.
	if len(delivered) > 0 {
		mailID, err := StoreOutboundMail(ctx, s.db, s.authMailboxID, s.authMailboxAddress, delivered, msg, raw, storageReservation)
		if err != nil {
			if !errors.Is(err, errSentCopyCommitUncertain) {
				if releaseErr := userquota.ReleaseStorageReservation(ctx, s.db, storageReservation); releaseErr != nil {
					log.Error().Err(releaseErr).Str("mailbox", s.authMailboxAddress).Msg("SMTP submission failed to release unused sent-copy storage")
				}
			}
			log.Error().Err(err).Str("mailbox", s.authMailboxAddress).Msg("SMTP submission stored delivery but failed to save sent mail")
			mailID = ""
		}
		_ = InsertSendLogs(ctx, s.db, mailID, lastChannelID, s.authMailboxAddress, delivered, "sent", "submitted via SMTP")
		contactsync.RecordMany(ctx, s.db, s.authUserID, delivered, "sent")
	} else if err := userquota.ReleaseStorageReservation(ctx, s.db, storageReservation); err != nil {
		log.Error().Err(err).Str("mailbox", s.authMailboxAddress).Msg("SMTP submission failed to release unused sent-copy storage")
	}

	if err := sendpolicy.FinalizeSendReservation(ctx, s.db, reservation, len(delivered)); err != nil {
		// Delivery decisions are already final. Keep accepting the message rather
		// than inviting a duplicate retry; the durable reservation remains counted.
		log.Error().Err(err).Str("mailbox", s.authMailboxAddress).Msg("SMTP submission failed to finalize daily quota reservation")
	}

	// Only ask the client to retry when there was a genuinely transient failure
	// and nothing else was handled; suppressed/bounced and delivered recipients
	// are accepted (250) so the client stops retrying dead addresses.
	if len(delivered) == 0 && transient > 0 && lastErr != nil {
		return &gosmtp.SMTPError{Code: 451, Message: "Temporary delivery failure, will retry"}
	}

	log.Info().
		Str("from", s.authMailboxAddress).
		Int("delivered", len(delivered)).
		Int("transient", transient).
		Str("subject", msg.Subject).
		Msg("SMTP submission processed")

	return nil
}

func (s *session) Reset() {
	s.from = ""
	s.rcpt = nil
}

func (s *session) Logout() error {
	return nil
}

func (s *session) AuthMechanisms() []string {
	if !s.submission {
		return nil
	}
	return []string{"PLAIN"}
}

func (s *session) Auth(mech string) (sasl.Server, error) {
	if !s.submission {
		return nil, gosmtp.ErrAuthUnsupported
	}
	if strings.ToUpper(strings.TrimSpace(mech)) != "PLAIN" {
		return nil, gosmtp.ErrAuthUnknownMechanism
	}

	return sasl.NewPlainServer(func(identity, username, password string) error {
		if identity != "" && !strings.EqualFold(identity, username) {
			return gosmtp.ErrAuthFailed
		}
		return s.AuthPlain(username, password)
	}), nil
}

func (s *session) AuthPlain(username, password string) error {
	if !s.submission {
		return gosmtp.ErrAuthUnsupported
	}

	username = strings.ToLower(strings.TrimSpace(username))
	password = strings.TrimSpace(password)
	if username == "" || password == "" {
		return gosmtp.ErrAuthRequired
	}
	if clientproto.IsAuthBlocked("smtp", s.remoteAddr, username) {
		return gosmtp.ErrAuthFailed
	}

	type appPasswordRow struct {
		UserID          string
		MailboxID       string
		Address         string
		DisplayName     string
		PasswordHash    string
		ProtocolEnabled bool
		IsArchived      bool
		IsActive        bool
	}

	rows, err := s.db.Query(context.Background(), `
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
		return gosmtp.ErrAuthFailed
	}
	defer rows.Close()

	for rows.Next() {
		var row appPasswordRow
		if err := rows.Scan(&row.UserID, &row.MailboxID, &row.Address, &row.DisplayName, &row.PasswordHash, &row.ProtocolEnabled, &row.IsArchived, &row.IsActive); err != nil {
			continue
		}
		if !row.ProtocolEnabled || row.IsArchived || !row.IsActive {
			clientproto.RecordAuthFailure("smtp", s.remoteAddr, username)
			return gosmtp.ErrAuthFailed
		}
		if bcrypt.CompareHashAndPassword([]byte(row.PasswordHash), []byte(password)) == nil {
			s.authenticated = true
			s.authUserID = row.UserID
			s.authMailboxID = row.MailboxID
			s.authMailboxAddress = row.Address
			s.authDisplayName = row.DisplayName
			s.from = row.Address
			_, _ = s.db.Exec(context.Background(), `UPDATE app_passwords SET last_used_at=NOW() WHERE mailbox_id=$1 AND password_hash=$2`, row.MailboxID, row.PasswordHash)
			clientproto.RecordAuthSuccess("smtp", s.remoteAddr, username)
			return nil
		}
	}

	clientproto.RecordAuthFailure("smtp", s.remoteAddr, username)
	return gosmtp.ErrAuthFailed
}
