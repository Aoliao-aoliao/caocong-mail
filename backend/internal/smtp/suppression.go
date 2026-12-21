package smtp

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// suppressionThreshold is how many delivery failures to a single recipient are
	// tolerated before the address is suppressed. Up to this many attempts the
	// submitting client is asked to retry (transient handling); once reached, the
	// message is bounced and future messages are bounced immediately.
	suppressionThreshold = 5
	// suppressionCooldown is how long an address stays suppressed before nodemail
	// probes it again, in case the remote side recovers.
	suppressionCooldown = 7 * 24 * time.Hour
	// networkFailureThreshold and networkFailureMinSpan gate suppression for
	// network-level failures (dial timeout, MX blackholed, ...), where the peer
	// never gave a verdict about the address. Both must be met: many attempts
	// spread over at least a day. The span requirement is what prevents a
	// short-lived outage — or a too-short dial timeout, which is what
	// historically suppressed perfectly valid mailboxes — from condemning an
	// address whose MX is only briefly unreachable.
	networkFailureThreshold = 20
	networkFailureMinSpan   = 24 * time.Hour
)

// baseAddress lowercases an address and strips any "+tag" subaddress from the
// local part (e.g. noreply+verp-abc@host -> noreply@host).
func baseAddress(addr string) string {
	addr = strings.ToLower(strings.TrimSpace(addr))
	at := strings.LastIndex(addr, "@")
	if at < 0 {
		return addr
	}
	local, domain := addr[:at], addr[at+1:]
	if plus := strings.IndexByte(local, '+'); plus >= 0 {
		local = local[:plus]
	}
	return local + "@" + domain
}

// IsAddressSuppressed reports whether outbound delivery to addr is currently
// suppressed because of repeated past failures.
func IsAddressSuppressed(ctx context.Context, db *pgxpool.Pool, addr string) bool {
	addr = strings.ToLower(strings.TrimSpace(addr))
	if addr == "" {
		return false
	}
	var until *time.Time
	if err := db.QueryRow(ctx,
		`SELECT suppressed_until FROM send_suppressions WHERE address = $1`, addr,
	).Scan(&until); err != nil {
		return false
	}
	return until != nil && until.After(time.Now())
}

// RecordDeliveryFailure increments the failure counter for addr and returns true
// once the address has reached the suppression threshold (meaning the caller
// should bounce the message instead of asking the client to retry).
func RecordDeliveryFailure(ctx context.Context, db *pgxpool.Pool, addr, reason string) bool {
	addr = strings.ToLower(strings.TrimSpace(addr))
	if addr == "" {
		return false
	}
	if len(reason) > 500 {
		reason = reason[:500]
	}
	var count int
	if err := db.QueryRow(ctx, `
		INSERT INTO send_suppressions (address, failure_count, last_error, first_failed_at, last_failed_at)
		VALUES ($1, 1, $2, now(), now())
		ON CONFLICT (address) DO UPDATE
		   SET failure_count  = send_suppressions.failure_count + 1,
		       last_error     = $2,
		       last_failed_at = now()
		RETURNING failure_count
	`, addr, reason).Scan(&count); err != nil {
		return false
	}
	if count >= suppressionThreshold {
		_, _ = db.Exec(ctx,
			`UPDATE send_suppressions SET suppressed_until = $2 WHERE address = $1`,
			addr, time.Now().Add(suppressionCooldown))
		return true
	}
	return false
}

// RecordNetworkFailure counts a network-level delivery failure for addr and
// returns true once the address has been failing persistently — at least
// networkFailureThreshold attempts spanning networkFailureMinSpan — meaning
// its MX is almost certainly dead (e.g. expired mail hosting that blackholes
// port 25) and the message should be bounced and the address suppressed
// instead of letting the submitting client retry forever. The counter lives
// apart from failure_count so the deliberately low recipient-rejection
// threshold is unaffected, and ClearDeliveryFailure still wipes everything
// the moment a delivery succeeds.
func RecordNetworkFailure(ctx context.Context, db *pgxpool.Pool, addr, reason string) bool {
	addr = strings.ToLower(strings.TrimSpace(addr))
	if addr == "" {
		return false
	}
	if len(reason) > 500 {
		reason = reason[:500]
	}
	var count int
	var firstAt time.Time
	if err := db.QueryRow(ctx, `
		INSERT INTO send_suppressions (address, network_failures, first_network_failure_at, last_error, first_failed_at, last_failed_at)
		VALUES ($1, 1, now(), $2, now(), now())
		ON CONFLICT (address) DO UPDATE
		   SET network_failures         = send_suppressions.network_failures + 1,
		       first_network_failure_at = COALESCE(send_suppressions.first_network_failure_at, now()),
		       last_error               = $2,
		       last_failed_at           = now()
		RETURNING network_failures, first_network_failure_at
	`, addr, reason).Scan(&count, &firstAt); err != nil {
		return false
	}
	if count >= networkFailureThreshold && time.Since(firstAt) >= networkFailureMinSpan {
		_, _ = db.Exec(ctx,
			`UPDATE send_suppressions SET suppressed_until = $2 WHERE address = $1`,
			addr, time.Now().Add(suppressionCooldown))
		return true
	}
	return false
}

// MarkBounceNotified records that a bounce DSN has been emitted for addr and
// returns true only the first time. This makes a dead address bounce exactly
// once instead of on every subsequent retry (avoiding a flood of DSNs).
func MarkBounceNotified(ctx context.Context, db *pgxpool.Pool, addr string) bool {
	addr = strings.ToLower(strings.TrimSpace(addr))
	if addr == "" {
		return false
	}
	var first bool
	err := db.QueryRow(ctx, `
		UPDATE send_suppressions
		   SET bounce_notified_at = now()
		 WHERE address = $1 AND bounce_notified_at IS NULL
		RETURNING true
	`, addr).Scan(&first)
	return err == nil && first
}

// ClearDeliveryFailure removes any failure record for addr after a successful
// delivery, so a previously struggling address is no longer suppressed.
func ClearDeliveryFailure(ctx context.Context, db *pgxpool.Pool, addr string) {
	addr = strings.ToLower(strings.TrimSpace(addr))
	if addr == "" {
		return
	}
	_, _ = db.Exec(ctx, `DELETE FROM send_suppressions WHERE address = $1`, addr)
}
