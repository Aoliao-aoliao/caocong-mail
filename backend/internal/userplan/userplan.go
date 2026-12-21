// Package userplan resolves a user's personal (Pro) subscription and the quota
// it grants. Personal plan quotas never lower what the user already has: the
// effective quota is max(system-level template / global default, plan), so a
// level sync can't take away something the user paid for and vice versa.
package userplan

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// Querier is the subset of pgxpool.Pool / pgx.Tx used here.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...interface{}) pgx.Row
}

// Limits is the resolved personal subscription.
type Limits struct {
	Active     bool      `json:"active"`
	PlanID     string    `json:"plan_id,omitempty"`
	PlanName   string    `json:"plan_name,omitempty"`
	Status     string    `json:"status,omitempty"`
	ExpiresAt  time.Time `json:"expires_at,omitempty"`
	StorageMB  int       `json:"storage_mb,omitempty"`
	Mailboxes  int       `json:"mailboxes,omitempty"`
	SendPerDay int       `json:"send_per_day,omitempty"`
}

// Current returns the user's active (or in-grace) personal subscription.
// A user without one gets a zero value, which every caller treats as "free".
func Current(ctx context.Context, db Querier, userID string) Limits {
	var l Limits
	err := db.QueryRow(ctx, `
		SELECT p.id::text, p.name, p.storage_mb, p.max_mailboxes, p.send_per_day, s.status, s.expires_at
		FROM subscriptions s
		JOIN plans p ON p.id = s.plan_id
		-- 'grace' is only set by the billing daemon inside the grace window, so
		-- a lapsed subscription keeps its quota until the grace period ends.
		WHERE s.user_id = $1 AND s.status IN ('active','grace')
		  AND (s.expires_at > NOW() OR s.status = 'grace')
		  AND COALESCE(p.scope, 'business') = 'personal'
		ORDER BY s.expires_at DESC
		LIMIT 1
	`, userID).Scan(&l.PlanID, &l.PlanName, &l.StorageMB, &l.Mailboxes, &l.SendPerDay, &l.Status, &l.ExpiresAt)
	if err != nil {
		return Limits{}
	}
	l.Active = true
	return l
}

// Max returns the larger of two quota values, treating non-positive as unset.
func Max(base, plan int) int {
	if plan > base {
		return plan
	}
	return base
}
