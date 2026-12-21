package clientproto

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type protocolRateEntry struct {
	window int64
	count  int
}

var protocolRateState = struct {
	sync.Mutex
	entries map[string]protocolRateEntry
}{entries: map[string]protocolRateEntry{}}

var protocolRateNow = time.Now

// LoadProtocolRateLimit resolves an administrator-controlled per-minute
// command limit. It is loaded at authentication time, so a settings change is
// applied to new protocol sessions without restarting the service.
func LoadProtocolRateLimit(ctx context.Context, db *pgxpool.Pool, key string, fallback int) int {
	var raw string
	if err := db.QueryRow(ctx, `SELECT value::text FROM settings WHERE key=$1`, key).Scan(&raw); err != nil {
		return fallback
	}
	raw = strings.TrimSpace(strings.Trim(raw, `"`))
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

// AllowProtocolCommand applies a fixed one-minute window per protocol and
// authenticated user. The backend is a single service instance in the
// supported deployment, so an in-process limiter covers IMAP/POP3 sessions
// while avoiding a Redis dependency in the protocol listeners.
func AllowProtocolCommand(protocol, userID string, limit int) bool {
	if limit <= 0 {
		return true
	}
	window := protocolRateNow().Unix() / 60
	key := strings.ToLower(strings.TrimSpace(protocol)) + ":" + strings.TrimSpace(userID)
	protocolRateState.Lock()
	defer protocolRateState.Unlock()
	entry := protocolRateState.entries[key]
	if entry.window != window {
		entry = protocolRateEntry{window: window}
	}
	if entry.count >= limit {
		protocolRateState.entries[key] = entry
		return false
	}
	entry.count++
	protocolRateState.entries[key] = entry
	// Bound stale state for installations with many one-off clients.
	if len(protocolRateState.entries) > 10000 {
		for itemKey, item := range protocolRateState.entries {
			if item.window < window-1 {
				delete(protocolRateState.entries, itemKey)
			}
		}
	}
	return true
}
