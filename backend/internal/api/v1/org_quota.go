package v1

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// orgPlanLimits holds the effective resource limits for an organization,
// resolved from its active (or grace) subscription's plan.
type orgPlanLimits struct {
	MaxDomains   int
	MaxMailboxes int
	StorageMB    int
	SendPerDay   int
	HasActive    bool // true when an active/grace subscription exists
}

// getOrgPlanLimits returns the organization's plan limits. With no active
// subscription, HasActive is false and all limits are zero, which callers treat
// as "cannot create domains/mailboxes until a plan is active".
func getOrgPlanLimits(db *pgxpool.Pool, orgID string) orgPlanLimits {
	var l orgPlanLimits
	err := db.QueryRow(context.Background(), `
		SELECT p.max_domains, p.max_mailboxes, p.storage_mb, p.send_per_day
		FROM subscriptions s
		JOIN plans p ON p.id = s.plan_id
		JOIN organizations o ON o.id = s.org_id
		WHERE s.org_id=$1
		  AND ((s.status='active' AND s.expires_at > NOW()) OR s.status='grace')
		  AND o.status IN ('active', 'grace')
		  AND COALESCE(p.scope, 'business')='business'
		ORDER BY s.expires_at DESC
		LIMIT 1
	`, orgID).Scan(&l.MaxDomains, &l.MaxMailboxes, &l.StorageMB, &l.SendPerDay)
	if err != nil {
		return orgPlanLimits{}
	}
	l.HasActive = true
	return l
}

func countOrgDomains(db *pgxpool.Pool, orgID string) int {
	var n int
	db.QueryRow(context.Background(), `SELECT COUNT(*) FROM domains WHERE organization_id=$1`, orgID).Scan(&n)
	return n
}

func countOrgMailboxes(db *pgxpool.Pool, orgID string) int {
	var n int
	db.QueryRow(context.Background(), `SELECT COUNT(*) FROM mailboxes WHERE organization_id=$1`, orgID).Scan(&n)
	return n
}
