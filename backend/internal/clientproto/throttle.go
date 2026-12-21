package clientproto

import (
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

const (
	authFailWindow = 15 * time.Minute
	authBlockTime  = 15 * time.Minute
	authFailLimit  = 8

	// globalFailWindow/globalFailLimit guard a single mailbox against a
	// distributed attacker who spreads guesses across many source IPs to stay
	// under the per-IP limit above — that key alone never trips in that case.
	// The threshold is higher than the per-IP one since legitimate multi-device
	// (phone + desktop + laptop, all misconfigured at once) traffic can
	// otherwise false-positive on it.
	globalFailWindow = 15 * time.Minute
	globalBlockTime  = 15 * time.Minute
	globalFailLimit  = 20
)

type authThrottleEntry struct {
	failures     int
	firstFailure time.Time
	blockedUntil time.Time
}

var authThrottle = struct {
	sync.Mutex
	items map[string]authThrottleEntry
}{items: map[string]authThrottleEntry{}}

func throttleKey(protocol, remoteAddr, username string) string {
	remoteAddr = normalizeRemoteAddr(remoteAddr)
	username = strings.ToLower(strings.TrimSpace(username))
	return fmt.Sprintf("%s:%s:%s", protocol, remoteAddr, username)
}

// globalThrottleKey is IP-independent: same account, any source.
func globalThrottleKey(protocol, username string) string {
	username = strings.ToLower(strings.TrimSpace(username))
	return fmt.Sprintf("%s:*:%s", protocol, username)
}

func normalizeRemoteAddr(remoteAddr string) string {
	remoteAddr = strings.TrimSpace(remoteAddr)
	if remoteAddr == "" {
		return "unknown"
	}
	if host, _, err := net.SplitHostPort(remoteAddr); err == nil && host != "" {
		return host
	}
	return strings.Trim(remoteAddr, "[]")
}

// isBlocked reports (without locking) whether key has an active block, and
// opportunistically evicts it once its failure window has lapsed.
func isBlocked(key string, window time.Duration, now time.Time) bool {
	entry, ok := authThrottle.items[key]
	if !ok {
		return false
	}
	if !entry.blockedUntil.IsZero() && now.Before(entry.blockedUntil) {
		return true
	}
	if now.Sub(entry.firstFailure) > window {
		delete(authThrottle.items, key)
	}
	return false
}

func IsAuthBlocked(protocol, remoteAddr, username string) bool {
	now := time.Now()

	authThrottle.Lock()
	defer authThrottle.Unlock()

	if isBlocked(throttleKey(protocol, remoteAddr, username), authFailWindow, now) {
		return true
	}
	return isBlocked(globalThrottleKey(protocol, username), globalFailWindow, now)
}

func recordFailure(key string, window, blockTime time.Duration, limit int, now time.Time) {
	entry := authThrottle.items[key]
	if entry.firstFailure.IsZero() || now.Sub(entry.firstFailure) > window {
		entry = authThrottleEntry{firstFailure: now}
	}
	entry.failures++
	if entry.failures >= limit {
		entry.blockedUntil = now.Add(blockTime)
	}
	authThrottle.items[key] = entry
}

func RecordAuthFailure(protocol, remoteAddr, username string) {
	now := time.Now()

	authThrottle.Lock()
	defer authThrottle.Unlock()

	recordFailure(throttleKey(protocol, remoteAddr, username), authFailWindow, authBlockTime, authFailLimit, now)
	recordFailure(globalThrottleKey(protocol, username), globalFailWindow, globalBlockTime, globalFailLimit, now)
}

func RecordAuthSuccess(protocol, remoteAddr, username string) {
	authThrottle.Lock()
	defer authThrottle.Unlock()

	delete(authThrottle.items, throttleKey(protocol, remoteAddr, username))
	delete(authThrottle.items, globalThrottleKey(protocol, username))
}
