package smtp

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	netsmtp "net/smtp"
	"net/textproto"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/cryptu"
	"github.com/nodemail/backend/internal/dkim"
	"github.com/nodemail/backend/internal/mailhost"
	"github.com/rs/zerolog/log"
)

type sendChannel struct {
	ID       string
	Host     string
	Port     int
	Username string
	Password string
}

type sendChannelScope struct {
	OrganizationID string
	FromDomain     string
}

type sendChannelCandidate struct {
	ID         string
	FromDomain string
	Priority   int
	CreatedAt  time.Time
}

type sendChannelReservation struct {
	ID      uuid.UUID
	Channel sendChannel
}

var errSendChannelUnavailable = errors.New("send channel is disabled, does not match the sender domain, or has insufficient quota")

// RelayConfig describes one dedicated authenticated SMTP relay. It is used by
// platform mail such as verification codes and deliberately has no direct-MX
// fallback: a relay failure must be visible to the caller.
type RelayConfig struct {
	Host     string
	Port     int
	Username string
	Password string
	Security string
}

// DeliverRelay sends raw mail through exactly the configured relay.
func DeliverRelay(cfg RelayConfig, from string, recipients []string, raw []byte) error {
	for _, recipient := range recipients {
		if err := CheckRecipientDeliverable(recipient); err != nil {
			return &recipientError{err}
		}
	}
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	auth := netsmtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host)
	heloName, _ := outboundHelloName()
	switch strings.ToLower(strings.TrimSpace(cfg.Security)) {
	case "ssl":
		return sendSMTP(addr, cfg.Host, heloName, true, auth, from, recipients, raw, true)
	case "starttls":
		return sendSMTP(addr, cfg.Host, heloName, false, auth, from, recipients, raw, true)
	default:
		return fmt.Errorf("unsupported SMTP security mode")
	}
}

// DeliverOutbound sends a message and returns both the relay channel (when one
// was used) and the recipients accepted by a remote server. A batch can
// partially succeed when it spans multiple destination domains, so callers
// must use deliveredRecipients when finalizing quota and reporting failures.
func DeliverOutbound(ctx context.Context, db *pgxpool.Pool, from string, recipients []string, raw []byte) (channelID string, deliveredRecipients []string, err error) {
	var firstErr error
	var localRecipients []struct {
		address   string
		mailboxID string
	}
	var externalRecipients []string
	for _, recipient := range recipients {
		address := strings.ToLower(strings.TrimSpace(recipient))
		if mailboxID, ok := ResolveLocalMailbox(ctx, db, address); ok {
			localRecipients = append(localRecipients, struct {
				address   string
				mailboxID string
			}{address: address, mailboxID: mailboxID})
			continue
		}
		externalRecipients = append(externalRecipients, address)
	}

	// Reject undeliverable or disposable recipient domains before any delivery
	// attempt. Bouncing off junk/bot-signup domains (no MX) and throwaway
	// providers is what tanks the sending IP's reputation and gets it
	// blocklisted (Spamhaus CSS), so we never open a connection for them. Other
	// valid recipients can still be delivered and are returned to the caller.
	validExternal := make([]string, 0, len(externalRecipients))
	for _, r := range externalRecipients {
		if err := CheckRecipientDeliverable(r); err != nil {
			if firstErr == nil {
				// A policy verdict on the address itself, unchanged by retrying.
				firstErr = &recipientError{err}
			}
			continue
		}
		validExternal = append(validExternal, r)
	}
	externalRecipients = validExternal

	// Local recipients never leave the server. Delivering them through the
	// public MX can loop back from an internal address and fail SPF/DMARC.
	if len(localRecipients) > 0 {
		parsed, parseErr := ParseMessage(bytes.NewReader(raw))
		if parseErr != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("parse local delivery message: %w", parseErr)
			}
		} else {
			receivedAt := time.Now()
			if !parsed.Date.IsZero() {
				receivedAt = parsed.Date
			}
			for _, local := range localRecipients {
				if storeErr := StoreMail(ctx, db, local.mailboxID, local.address, parsed, receivedAt, raw); storeErr != nil {
					if firstErr == nil {
						firstErr = fmt.Errorf("local delivery to %s: %w", local.address, storeErr)
					}
					continue
				}
				deliveredRecipients = append(deliveredRecipients, local.address)
			}
		}
	}

	signedRaw, err := signOutbound(ctx, db, from, raw)
	if err == nil {
		raw = signedRaw
	}

	// Only Microsoft-hosted destinations are relayed through a send channel
	// (their IPs trust the relay's reputation); everything else goes direct.
	//
	// RELAY_ALL_OUTBOUND=true temporarily forces EVERY recipient through the
	// relay — used while the direct-MX IP is blocklisted (e.g. Spamhaus). The
	// per-recipient direct-MX fallback below still applies if no channel
	// accepts the mail, so this only ever adds a relay attempt, never removes
	// the direct path. Set back to false once the IP is delisted.
	relayAll := strings.EqualFold(strings.TrimSpace(os.Getenv("RELAY_ALL_OUTBOUND")), "true")
	var msRecipients, directRecipients []string
	for _, r := range externalRecipients {
		if relayAll || isMicrosoftRecipient(recipientDomain(r)) {
			msRecipients = append(msRecipients, r)
		} else {
			directRecipients = append(directRecipients, r)
		}
	}

	var usedChannelID string
	if len(msRecipients) > 0 {
		// Try each matching channel in priority order. Quota is reserved before
		// opening the SMTP connection, so concurrent batches cannot collectively
		// exceed a channel's cap. A failed SMTP attempt releases its reservation.
		scope, channels, loadErr := loadSendChannelsForSender(ctx, db, dkim.DomainFromAddress(from))
		if loadErr != nil {
			log.Warn().Err(loadErr).Str("from", from).Msg("SMTP: failed to load outbound send channels")
		}
		relayed := false
		for _, candidate := range channels {
			reservation, reserveErr := reserveSendChannelQuota(ctx, db, candidate.ID, len(msRecipients), &scope)
			if errors.Is(reserveErr, errSendChannelUnavailable) {
				continue
			}
			if reserveErr != nil {
				log.Warn().Err(reserveErr).Str("channel_id", candidate.ID).Msg("SMTP: failed to reserve send-channel quota")
				continue
			}

			channel := reservation.Channel
			if decrypted, decryptErr := cryptu.DecryptString(channel.Password); decryptErr == nil {
				channel.Password = decrypted
			} else {
				finishSendChannelReservation(db, reservation.ID, false)
				log.Warn().Err(decryptErr).Str("channel_id", channel.ID).Msg("SMTP: failed to decrypt send-channel credential")
				continue
			}

			if sendErr := deliverViaChannel(channel, from, msRecipients, raw); sendErr == nil {
				finishSendChannelReservation(db, reservation.ID, true)
				usedChannelID = channel.ID
				deliveredRecipients = append(deliveredRecipients, msRecipients...)
				relayed = true
				break
			} else {
				finishSendChannelReservation(db, reservation.ID, false)
				log.Warn().Err(sendErr).Str("channel_id", channel.ID).Msg("SMTP: outbound relay attempt failed")
			}
		}
		// No channel, or every relay failed → best-effort direct (likely 550 for MS).
		if !relayed {
			delivered, e := deliverDirectMX(ctx, db, from, msRecipients, raw)
			deliveredRecipients = append(deliveredRecipients, delivered...)
			if e != nil && firstErr == nil {
				firstErr = e
			}
		}
	}
	if len(directRecipients) > 0 {
		delivered, e := deliverDirectMX(ctx, db, from, directRecipients, raw)
		deliveredRecipients = append(deliveredRecipients, delivered...)
		if e != nil && firstErr == nil {
			firstErr = e
		}
	}
	return usedChannelID, deliveredRecipients, firstErr
}

func recipientDomain(addr string) string {
	at := strings.LastIndex(addr, "@")
	if at < 0 {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(addr[at+1:]))
}

// isMicrosoftRecipient reports whether a recipient domain is hosted by Microsoft
// (consumer Outlook/Hotmail/Live or a Microsoft 365 domain), detected by MX.
func isMicrosoftRecipient(domain string) bool {
	if domain == "" {
		return false
	}
	switch domain {
	case "outlook.com", "hotmail.com", "live.com", "msn.com", "hotmail.co.uk", "live.co.uk", "outlook.com.au":
		return true
	}
	mxs, err := net.LookupMX(domain)
	if err != nil {
		return false
	}
	for _, mx := range mxs {
		h := strings.ToLower(strings.TrimSuffix(mx.Host, "."))
		if strings.HasSuffix(h, ".protection.outlook.com") || strings.HasSuffix(h, ".outlook.com") {
			return true
		}
	}
	return false
}

func signOutbound(ctx context.Context, db *pgxpool.Pool, from string, raw []byte) ([]byte, error) {
	domain := dkim.DomainFromAddress(from)
	if domain == "" {
		return raw, nil
	}
	var selector, privateKey string
	err := db.QueryRow(ctx, `
		SELECT COALESCE(dkim_selector, 'default'), COALESCE(dkim_private_key, '')
		FROM domains
		WHERE lower(domain)=lower($1) AND COALESCE(dkim_private_key, '') <> ''
		LIMIT 1
	`, domain).Scan(&selector, &privateKey)
	if err != nil || strings.TrimSpace(privateKey) == "" {
		return raw, nil
	}
	return dkim.Sign(raw, domain, selector, privateKey)
}

// loadSendChannelsForSender returns the applicable relay scope and every active
// candidate for a sending domain, in failover order:
//   - if the domain belongs to an organization, only that organization's own
//     channels are used (empty if it hasn't configured one — caller goes direct);
//   - otherwise (platform / shared domain) the global channels (organization_id
//     IS NULL) are used.
//
// Within that ownership scope, a channel whose from_domain exactly matches the
// envelope sender is tried before an empty-domain channel, regardless of its
// numeric priority. Channels for any other domain are never considered.
func loadSendChannelsForSender(ctx context.Context, db *pgxpool.Pool, fromDomain string) (sendChannelScope, []sendChannelCandidate, error) {
	scope := sendChannelScope{FromDomain: normalizeSendChannelDomain(fromDomain)}
	if scope.FromDomain != "" {
		var organizationID string
		err := db.QueryRow(ctx, `
			SELECT COALESCE(organization_id::text, '')
			FROM domains
			WHERE lower(trim(trailing '.' FROM btrim(domain)))=$1
			LIMIT 1
		`, scope.FromDomain).Scan(&organizationID)
		switch {
		case err == nil:
			scope.OrganizationID = organizationID
		case errors.Is(err, pgx.ErrNoRows):
			// A sender domain that is not in domains uses platform channels.
		default:
			return scope, nil, fmt.Errorf("resolve send-channel owner: %w", err)
		}
	}

	rows, err := db.Query(ctx, `
		SELECT id::text, COALESCE(from_domain, ''), COALESCE(priority, 0), COALESCE(created_at, to_timestamp(0))
		FROM send_channels
		WHERE is_enabled = true
		  AND disabled_at IS NULL
		  AND (($1 = '' AND organization_id IS NULL) OR organization_id::text = $1)
	`, scope.OrganizationID)
	if err != nil {
		return scope, nil, err
	}
	defer rows.Close()

	var channels []sendChannelCandidate
	for rows.Next() {
		var candidate sendChannelCandidate
		if err := rows.Scan(&candidate.ID, &candidate.FromDomain, &candidate.Priority, &candidate.CreatedAt); err != nil {
			return scope, nil, err
		}
		candidate.FromDomain = normalizeSendChannelDomain(candidate.FromDomain)
		if sendChannelDomainMatches(candidate.FromDomain, scope.FromDomain) {
			channels = append(channels, candidate)
		}
	}
	if err := rows.Err(); err != nil {
		return scope, nil, err
	}
	sortSendChannelCandidates(channels, scope.FromDomain)
	return scope, channels, nil
}

func normalizeSendChannelDomain(domain string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(domain), "."))
}

func sendChannelDomainMatches(channelDomain, fromDomain string) bool {
	channelDomain = normalizeSendChannelDomain(channelDomain)
	return channelDomain == "" || channelDomain == normalizeSendChannelDomain(fromDomain)
}

func sortSendChannelCandidates(channels []sendChannelCandidate, fromDomain string) {
	fromDomain = normalizeSendChannelDomain(fromDomain)
	sort.SliceStable(channels, func(i, j int) bool {
		iSpecific := channels[i].FromDomain != "" && channels[i].FromDomain == fromDomain
		jSpecific := channels[j].FromDomain != "" && channels[j].FromDomain == fromDomain
		if iSpecific != jSpecific {
			return iSpecific
		}
		if channels[i].Priority != channels[j].Priority {
			return channels[i].Priority > channels[j].Priority
		}
		if !channels[i].CreatedAt.Equal(channels[j].CreatedAt) {
			return channels[i].CreatedAt.Before(channels[j].CreatedAt)
		}
		return channels[i].ID < channels[j].ID
	})
}

// reserveSendChannelQuota atomically claims capacity for the complete SMTP
// recipient batch and records an idempotent reservation. The UPDATE's quota
// predicates and increments run while PostgreSQL holds the channel row lock,
// so two workers cannot both observe the same remaining capacity.
//
// A non-nil scope is used by normal routing and rechecks ownership plus
// from_domain inside the atomic UPDATE. A nil scope is reserved for the
// administrator's explicit test-send endpoint, which selects a channel by ID.
func reserveSendChannelQuota(ctx context.Context, db *pgxpool.Pool, channelID string, recipientCount int, scope *sendChannelScope) (*sendChannelReservation, error) {
	if recipientCount <= 0 {
		return nil, fmt.Errorf("recipient count must be positive")
	}

	tx, err := db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	query := `
		UPDATE send_channels
		SET hourly_sent = CASE
		        WHEN hour_reset_at IS NULL OR hour_reset_at <= statement_timestamp() - INTERVAL '1 hour' THEN $2
		        ELSE COALESCE(hourly_sent, 0) + $2
		    END,
		    hour_reset_at = CASE
		        WHEN hour_reset_at IS NULL OR hour_reset_at <= statement_timestamp() - INTERVAL '1 hour' THEN statement_timestamp()
		        ELSE hour_reset_at
		    END,
		    daily_sent = CASE
		        WHEN day_reset_at IS NULL OR day_reset_at <= statement_timestamp() - INTERVAL '1 day' THEN $2
		        ELSE COALESCE(daily_sent, 0) + $2
		    END,
		    day_reset_at = CASE
		        WHEN day_reset_at IS NULL OR day_reset_at <= statement_timestamp() - INTERVAL '1 day' THEN statement_timestamp()
		        ELSE day_reset_at
		    END
		WHERE id=$1
		  AND is_enabled = true
		  AND disabled_at IS NULL
		  AND (
		        COALESCE(hourly_limit, 0) <= 0
		        OR (CASE
		              WHEN hour_reset_at IS NULL OR hour_reset_at <= statement_timestamp() - INTERVAL '1 hour' THEN 0
		              ELSE COALESCE(hourly_sent, 0)
		            END)::bigint + $2::bigint <= COALESCE(hourly_limit, 0)::bigint
		      )
		  AND (
		        COALESCE(daily_limit, 0) <= 0
		        OR (CASE
		              WHEN day_reset_at IS NULL OR day_reset_at <= statement_timestamp() - INTERVAL '1 day' THEN 0
		              ELSE COALESCE(daily_sent, 0)
		            END)::bigint + $2::bigint <= COALESCE(daily_limit, 0)::bigint
		      )`
	args := []any{channelID, recipientCount}
	if scope != nil {
		query += `
		  AND (($3 = '' AND organization_id IS NULL) OR organization_id::text = $3)
		  AND (
		        btrim(COALESCE(from_domain, '')) = ''
		        OR lower(trim(trailing '.' FROM btrim(from_domain))) = $4
		      )`
		args = append(args, scope.OrganizationID, normalizeSendChannelDomain(scope.FromDomain))
	}
	query += `
		RETURNING id::text, host, COALESCE(port, 587), COALESCE(username, ''), COALESCE(password, ''),
		          hour_reset_at, day_reset_at`

	reservation := &sendChannelReservation{ID: uuid.New()}
	var hourWindowStartedAt, dayWindowStartedAt time.Time
	err = tx.QueryRow(ctx, query, args...).Scan(
		&reservation.Channel.ID,
		&reservation.Channel.Host,
		&reservation.Channel.Port,
		&reservation.Channel.Username,
		&reservation.Channel.Password,
		&hourWindowStartedAt,
		&dayWindowStartedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errSendChannelUnavailable
	}
	if err != nil {
		return nil, err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO send_channel_quota_reservations
		    (id, channel_id, amount, hour_window_started_at, day_window_started_at)
		VALUES ($1, $2, $3, $4, $5)
	`, reservation.ID, reservation.Channel.ID, recipientCount, hourWindowStartedAt, dayWindowStartedAt); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		// Commit errors can be ambiguous: PostgreSQL may have committed even when
		// the acknowledgement was lost. Releasing by the pre-generated ID is safe
		// in both cases because finalization is idempotent.
		finishSendChannelReservation(db, reservation.ID, false)
		return nil, err
	}
	return reservation, nil
}

// finishSendChannelReservation uses a detached, bounded context because the
// caller's request may be cancelled while the non-context-aware SMTP exchange
// is in flight. A success keeps the pre-reserved counters. A failure deletes
// the reservation and returns its amount only to the windows it belonged to.
// Deleting first makes retrying after an ambiguous database error idempotent.
func finishSendChannelReservation(db *pgxpool.Pool, reservationID uuid.UUID, delivered bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := finalizeSendChannelReservation(ctx, db, reservationID, delivered); err != nil {
		log.Error().Err(err).Str("reservation_id", reservationID.String()).Bool("delivered", delivered).
			Msg("SMTP: failed to finalize send-channel quota reservation")
	}
}

func finalizeSendChannelReservation(ctx context.Context, db *pgxpool.Pool, reservationID uuid.UUID, delivered bool) error {
	if delivered {
		_, err := db.Exec(ctx, `
			WITH completed AS (
				DELETE FROM send_channel_quota_reservations
				WHERE id=$1
				RETURNING channel_id
			)
			UPDATE send_channels AS channel
			SET failure_count=0
			FROM completed
			WHERE channel.id=completed.channel_id
		`, reservationID)
		return err
	}

	_, err := db.Exec(ctx, `
		WITH failed AS (
			DELETE FROM send_channel_quota_reservations
			WHERE id=$1
			RETURNING channel_id, amount, hour_window_started_at, day_window_started_at
		)
		UPDATE send_channels AS channel
		SET hourly_sent = CASE
		        WHEN channel.hour_reset_at IS NOT DISTINCT FROM failed.hour_window_started_at
		        THEN GREATEST(COALESCE(channel.hourly_sent, 0) - failed.amount, 0)
		        ELSE channel.hourly_sent
		    END,
		    daily_sent = CASE
		        WHEN channel.day_reset_at IS NOT DISTINCT FROM failed.day_window_started_at
		        THEN GREATEST(COALESCE(channel.daily_sent, 0) - failed.amount, 0)
		        ELSE channel.daily_sent
		    END,
		    failure_count = COALESCE(channel.failure_count, 0) + 1
		FROM failed
		WHERE channel.id=failed.channel_id
	`, reservationID)
	return err
}

// TestSendChannel sends a minimal test message through a specific channel
// (by ID). Every configured provider is an authenticated SMTP relay; provider
// only identifies the UI preset. The test bypasses Microsoft-only routing but
// still reserves real provider quota because the relay bills the message.
func TestSendChannel(ctx context.Context, db *pgxpool.Pool, channelID, from, to string) error {
	reservation, err := reserveSendChannelQuota(ctx, db, channelID, 1, nil)
	if err != nil {
		return fmt.Errorf("channel unavailable: %w", err)
	}
	ch := reservation.Channel
	if decrypted, decryptErr := cryptu.DecryptString(ch.Password); decryptErr == nil {
		ch.Password = decrypted
	} else {
		finishSendChannelReservation(db, reservation.ID, false)
		return fmt.Errorf("decrypt channel credential: %w", decryptErr)
	}

	now := time.Now()
	raw := []byte(fmt.Sprintf(
		"From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/html; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n%s",
		sanitizeHeaderValue(from), sanitizeHeaderValue(to),
		"CaoCong Mail send channel test",
		now.Format(time.RFC1123Z),
		"<p>This is a test email from your CaoCong Mail outbound send channel. If you received it, the channel works.</p>",
	))
	if err := deliverViaChannel(ch, from, []string{to}, raw); err != nil {
		finishSendChannelReservation(db, reservation.ID, false)
		return err
	}
	finishSendChannelReservation(db, reservation.ID, true)
	return nil
}

func deliverViaChannel(ch sendChannel, from string, recipients []string, raw []byte) error {
	addr := fmt.Sprintf("%s:%d", ch.Host, ch.Port)
	var auth netsmtp.Auth
	requireTLS := ch.Port == 465
	if ch.Username != "" {
		auth = netsmtp.PlainAuth("", ch.Username, ch.Password, ch.Host)
		requireTLS = true
	}
	// A relay accepts us on our credentials, not on our EHLO name, so a name
	// that is not a usable FQDN is announced anyway rather than blocking the
	// send. Only direct-MX delivery treats it as fatal.
	heloName, _ := outboundHelloName()
	return sendSMTP(addr, ch.Host, heloName, ch.Port == 465, auth, from, recipients, raw, requireTLS)
}

func deliverDirectMX(ctx context.Context, db *pgxpool.Pool, from string, recipients []string, raw []byte) ([]string, error) {
	// Public MX hosts routinely verify the EHLO name and answer a bogus one with
	// a permanent 5xx at MAIL FROM time, which then reads as the recipient
	// rejecting the mail. Refusing to open the connection reports the real cause.
	heloName, heloErr := mailhost.Resolve(ctx, db)
	if heloErr != nil {
		return nil, fmt.Errorf("resolve direct-MX EHLO hostname: %w", heloErr)
	}

	grouped := map[string][]string{}
	for _, rcpt := range recipients {
		parts := strings.SplitN(strings.ToLower(strings.TrimSpace(rcpt)), "@", 2)
		if len(parts) != 2 || parts[1] == "" {
			return nil, fmt.Errorf("invalid recipient: %s", rcpt)
		}
		grouped[parts[1]] = append(grouped[parts[1]], rcpt)
	}

	deliveredRecipients := make([]string, 0, len(recipients))
	for domain, domainRecipients := range grouped {
		hosts, err := mxHosts(domain)
		if err != nil {
			return deliveredRecipients, fmt.Errorf("deliver to %s: %w", domain, err)
		}
		var attempts []string
		delivered := false
		permanent := false
		for _, host := range hosts {
			sendErr := sendSMTP(net.JoinHostPort(host, "25"), host, heloName, false, nil, from, domainRecipients, raw, false)
			if sendErr == nil {
				delivered = true
				break
			}
			attempts = append(attempts, host+": "+sendErr.Error())
			// A permanent SMTP rejection is the recipient's answer, not a broken
			// host: every backup MX would say the same thing.
			if isPermanentSMTPError(sendErr) {
				permanent = true
				break
			}
		}
		if !delivered {
			err := fmt.Errorf("deliver to %s: %s", domain, strings.Join(attempts, "; "))
			switch {
			case permanent && looksLikeBadMailbox(err.Error()):
				return deliveredRecipients, &recipientError{err}
			case permanent:
				return deliveredRecipients, &permanentError{err}
			}
			return deliveredRecipients, err
		}
		deliveredRecipients = append(deliveredRecipients, domainRecipients...)
	}
	return deliveredRecipients, nil
}

// mxHosts lists the mail hosts to try for a domain, best preference first.
// Backups matter: plenty of domains publish a primary MX that no longer
// resolves and rely on the secondary, so stopping at the first record loses
// mail that is perfectly deliverable.
func mxHosts(domain string) ([]string, error) {
	records, err := net.LookupMX(domain)
	if err != nil || len(records) == 0 {
		// No MX at all: RFC 5321 says fall back to the domain's own address.
		return []string{domain}, nil
	}
	sort.SliceStable(records, func(i, j int) bool { return records[i].Pref < records[j].Pref })
	hosts := mxHostList(records)
	if len(hosts) == 0 {
		return nil, fmt.Errorf("%s does not accept mail (null MX)", domain)
	}
	return hosts, nil
}

// mxHostList strips the trailing dot and drops the RFC 7505 null MX ("."),
// which advertises that a domain receives no mail at all.
func mxHostList(records []*net.MX) []string {
	hosts := make([]string, 0, len(records))
	for _, mx := range records {
		host := strings.TrimSuffix(strings.TrimSpace(mx.Host), ".")
		if host == "" {
			continue
		}
		hosts = append(hosts, host)
	}
	return hosts
}

// isPermanentSMTPError reports whether the peer answered with a 5xx code.
func isPermanentSMTPError(err error) bool {
	var protoErr *textproto.Error
	if errors.As(err, &protoErr) {
		return protoErr.Code >= 500
	}
	return false
}

// permanentError marks a delivery failure the peer answered with a 5xx.
// deliverDirectMX flattens every MX host's error into a single message, which
// drops the *textproto.Error that isPermanentSMTPError looks for, so the verdict
// is carried by the type instead.
type permanentError struct{ err error }

func (e *permanentError) Error() string { return e.err.Error() }
func (e *permanentError) Unwrap() error { return e.err }

// recipientError marks a permanent failure that is specifically about the
// recipient address — it does not exist, or local policy refuses it — as opposed
// to one about this message, this sender or this server. Only this class says
// anything about whether the address is worth delivering to again.
type recipientError struct{ err error }

func (e *recipientError) Error() string { return e.err.Error() }
func (e *recipientError) Unwrap() error { return e.err }

// isPermanentRejection reports whether err is a final verdict, so the caller
// should give up on this message rather than schedule another attempt.
func isPermanentRejection(err error) bool {
	var rcptErr *recipientError
	if errors.As(err, &rcptErr) {
		return true
	}
	var perm *permanentError
	if errors.As(err, &perm) {
		return true
	}
	return isPermanentSMTPError(err)
}

// isRecipientRejection reports whether the failure condemns the address itself,
// which is the only case where remembering it is justified. A rejection aimed at
// our EHLO name, our envelope sender, our IP or the message content must not be
// held against the recipient: the address is fine and mail to it has to flow
// again as soon as the real cause is fixed.
func isRecipientRejection(err error) bool {
	var rcptErr *recipientError
	if errors.As(err, &rcptErr) {
		return true
	}
	return isPermanentRejection(err) && looksLikeBadMailbox(err.Error())
}

// badMailboxSignals are the enhanced status codes and stock phrasings MTAs use
// to say the mailbox does not exist. RFC 3463 reserves 5.1.x for addressing
// problems; the phrases cover servers that omit the enhanced code.
var badMailboxSignals = []string{
	"5.1.1", "5.1.2", "5.1.3", "5.1.6", "5.2.1",
	"user unknown", "unknown user", "no such user", "no such recipient",
	"recipient not found", "recipient rejected", "invalid recipient",
	"mailbox not found", "mailbox unavailable", "does not exist",
	"unrouteable address", "address rejected",
}

func looksLikeBadMailbox(message string) bool {
	message = strings.ToLower(message)
	for _, signal := range badMailboxSignals {
		if strings.Contains(message, signal) {
			return true
		}
	}
	return false
}

// errStartTLSFailed marks a failure during the STARTTLS upgrade (as opposed to
// a later SMTP-command rejection), so opportunistic delivery can safely retry
// the whole transaction over a fresh plaintext connection.
var errStartTLSFailed = errors.New("starttls failed")

const (
	// smtpIdleTimeout bounds a single read or write rather than the whole
	// session. Receiving MTAs routinely insert deliberate pauses as an anti-spam
	// measure — a greet-pause before the banner and a second pause before
	// answering RCPT, 20 seconds each on some Exim hosts — so a session that is
	// progressing normally can still take well over a minute. RFC 5321 §4.5.3.2
	// puts the per-command minimum at 5 minutes; this is tighter than that
	// because delivery runs inline with the caller's request, but generous
	// enough to clear the pauses seen in practice.
	smtpIdleTimeout = 2 * time.Minute
	// smtpSessionTimeout caps one delivery attempt end to end.
	smtpSessionTimeout = 5 * time.Minute
)

// idleTimeoutConn refreshes the I/O deadline before every read and write, so the
// peer is measured by how long it stalls at one step instead of by how long the
// exchange takes overall. One absolute SetDeadline for the whole session turns
// any server that pauses deliberately into an i/o timeout once its pauses add
// up, even though nothing is actually wrong.
type idleTimeoutConn struct {
	net.Conn
	idle time.Duration
}

func (c *idleTimeoutConn) Read(b []byte) (int, error) {
	if err := c.Conn.SetReadDeadline(time.Now().Add(c.idle)); err != nil {
		return 0, err
	}
	return c.Conn.Read(b)
}

func (c *idleTimeoutConn) Write(b []byte) (int, error) {
	if err := c.Conn.SetWriteDeadline(time.Now().Add(c.idle)); err != nil {
		return 0, err
	}
	return c.Conn.Write(b)
}

func sendSMTP(addr, host, heloName string, implicitTLS bool, auth netsmtp.Auth, from string, recipients []string, raw []byte, requireTLS bool) error {
	// deliverOnce runs one full SMTP transaction on a fresh connection. When
	// useStartTLS is true and the peer advertises STARTTLS the session is
	// upgraded; verifyCert controls whether the server certificate is validated.
	deliverOnce := func(useStartTLS, verifyCert bool) error {
		dialer := net.Dialer{Timeout: 15 * time.Second}
		var (
			conn net.Conn
			err  error
		)

		if implicitTLS {
			conn, err = tls.DialWithDialer(&dialer, "tcp", addr, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
		} else {
			conn, err = dialer.Dial("tcp", addr)
		}
		if err != nil {
			return err
		}
		defer conn.Close()

		// Bound how long the peer may stall on any single read or write, not how
		// long the session takes in total, and cap the session separately so a
		// peer that trickles bytes cannot pin the connection open forever.
		stopSessionCap := time.AfterFunc(smtpSessionTimeout, func() { _ = conn.Close() })
		defer stopSessionCap.Stop()
		// net/smtp detects an already encrypted connection with a concrete
		// *tls.Conn type assertion. Wrapping implicit TLS in idleTimeoutConn
		// hides that type and makes PlainAuth reject the connection as
		// "unencrypted connection". Keep the TLS connection concrete; relay
		// sessions are still bounded by this deadline and the session cap.
		var smtpConn net.Conn = &idleTimeoutConn{Conn: conn, idle: smtpIdleTimeout}
		if implicitTLS {
			smtpConn = conn
			if err := conn.SetDeadline(time.Now().Add(smtpIdleTimeout)); err != nil {
				return err
			}
		}

		client, err := netsmtp.NewClient(smtpConn, host)
		if err != nil {
			return err
		}
		defer client.Close()
		if heloName != "" {
			if err := client.Hello(heloName); err != nil {
				return err
			}
		}

		if !implicitTLS && useStartTLS {
			if ok, _ := client.Extension("STARTTLS"); ok {
				tlsCfg := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12, InsecureSkipVerify: !verifyCert}
				if err := client.StartTLS(tlsCfg); err != nil {
					if requireTLS {
						return err
					}
					// Handshake failed and the connection is now unusable;
					// signal the caller to retry in plaintext.
					return fmt.Errorf("%w: %v", errStartTLSFailed, err)
				}
			} else if requireTLS {
				return fmt.Errorf("upstream server does not support STARTTLS")
			}
		}

		if auth != nil {
			if err := client.Auth(auth); err != nil {
				return err
			}
		}
		if err := client.Mail(from); err != nil {
			return err
		}
		for _, rcpt := range recipients {
			if err := client.Rcpt(rcpt); err != nil {
				return err
			}
		}
		wc, err := client.Data()
		if err != nil {
			return err
		}
		if _, err := wc.Write(raw); err != nil {
			_ = wc.Close()
			return err
		}
		if err := wc.Close(); err != nil {
			return err
		}
		// DATA's final 250 response is the relay's acceptance boundary. A broken
		// connection while sending QUIT must not turn an accepted message into a
		// failure: doing so would refund quota and retry through another channel,
		// potentially delivering a duplicate.
		_ = client.Quit()
		return nil
	}

	if requireTLS {
		// Mandatory TLS with full certificate verification (configured relays).
		return deliverOnce(true, true)
	}

	// Opportunistic TLS for direct MTA-to-MTA delivery (RFC 7435): encrypt when
	// the peer offers STARTTLS but do NOT verify the certificate — most public
	// MX hosts present certs that don't match their hostname, and verifying
	// would needlessly fail otherwise-deliverable mail. If the TLS handshake
	// itself fails, retry once over a fresh plaintext connection.
	err := deliverOnce(true, false)
	if errors.Is(err, errStartTLSFailed) {
		return deliverOnce(false, false)
	}
	return err
}

// outboundHelloName returns the name to announce in EHLO. RFC 5321 §4.1.1.1
// requires a fully-qualified domain name, and servers that enforce it answer
// anything else ("localhost", a bare hostname, a container ID) with a permanent
// 550 — Exim, for one, defers that rejection to MAIL FROM, so it arrives looking
// like the recipient refused the mail. The returned error describes why the best
// available name is unusable; the name itself is still returned so callers that
// talk to an authenticated relay can announce it regardless.
func outboundHelloName() (string, error) {
	if resolved, err := mailhost.Resolve(context.Background(), nil); err == nil {
		return resolved, nil
	}

	best := ""
	var rejected []string
	for _, key := range []string{"MAIL_SERVER_HOSTNAME", "SMTP_DOMAIN"} {
		value := strings.TrimSuffix(strings.TrimSpace(os.Getenv(key)), ".")
		if value == "" {
			continue
		}
		if isEHLOName(value) {
			return value, nil
		}
		if best == "" {
			best = value
		}
		rejected = append(rejected, key+"="+value)
	}
	if hostname, err := os.Hostname(); err == nil {
		hostname = strings.TrimSuffix(strings.TrimSpace(hostname), ".")
		if isEHLOName(hostname) {
			return hostname, nil
		}
		if best == "" {
			best = hostname
		}
	}

	reason := "MAIL_SERVER_HOSTNAME is not set"
	if len(rejected) > 0 {
		reason = strings.Join(rejected, ", ") + " is not a fully-qualified domain name"
	}
	return best, fmt.Errorf("refusing to announce EHLO %q: %s; set MAIL_SERVER_HOSTNAME to this mail host's FQDN (e.g. mail.example.com), matching its MX and PTR records", best, reason)
}

// isEHLOName reports whether name may be announced in EHLO: a multi-label domain
// name that is neither a loopback name nor a bare IP address. An IP is only legal
// there as a bracketed address literal and HELO-verifying peers reject it anyway,
// so one is never derived.
func isEHLOName(name string) bool {
	return mailhost.IsFQDN(name)
}

func InsertSendLogs(ctx context.Context, db *pgxpool.Pool, mailID, channelID, from string, recipients []string, status, message string) error {
	for _, rcpt := range recipients {
		var mailRef interface{}
		if strings.TrimSpace(mailID) != "" {
			mailRef = mailID
		}
		var channelRef interface{}
		if strings.TrimSpace(channelID) != "" {
			channelRef = channelID
		}
		if _, err := db.Exec(ctx, `
			INSERT INTO send_logs (mail_id, channel_id, from_addr, to_addr, status, message)
			VALUES ($1, $2, $3, $4, $5, $6)
		`, mailRef, channelRef, from, rcpt, status, message); err != nil {
			return err
		}
	}
	return nil
}
