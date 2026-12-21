// Package orgbilling holds enterprise billing logic shared between the HTTP
// handlers and the background reconciliation/lifecycle daemons.
package orgbilling

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Subscriber identifies who a subscription belongs to: an organization
// (business plans) or a user (personal Pro plans). Exactly one is set.
type Subscriber struct {
	OrgID  string
	UserID string
}

// EnergyPerCNY is the fixed cash top-up exchange rate for buying wallet energy
// directly with money: 100 energy costs ¥1.
const EnergyPerCNY = 100

// EnergyPointsToCents converts a requested energy top-up amount to the CNY
// price (in cents) to charge, at the fixed EnergyPerCNY rate.
func EnergyPointsToCents(points int) int {
	return points * 100 / EnergyPerCNY
}

// CentsToEnergyPoints converts a paid CNY amount (in cents) to the energy
// points to credit, the inverse of EnergyPointsToCents.
func CentsToEnergyPoints(cents int) int {
	return cents * EnergyPerCNY / 100
}

// FulfillPaidOrder marks an order paid and, depending on its kind, either
// credits the buyer's energy wallet (a cash-funded top-up) or creates/extends
// their subscription (a plan purchase — the organization's for a business
// plan, the user's for a personal one). It is idempotent: a second call for an
// already-completed order is a no-op. Safe to call from both the payment
// callback and the reconciliation daemon.
func FulfillPaidOrder(ctx context.Context, db *pgxpool.Pool, orderID, transactionID string) error {
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var status, kind, currency string
	var orgID, userID, planID *string
	var amountPoints, amountCents int
	err = tx.QueryRow(ctx, `
		SELECT status, kind, currency, org_id::text, user_id::text, plan_id::text, amount_points, amount_cents
		FROM orders WHERE order_id=$1 FOR UPDATE
	`, orderID).Scan(&status, &kind, &currency, &orgID, &userID, &planID, &amountPoints, &amountCents)
	if err == pgx.ErrNoRows {
		return fmt.Errorf("order not found: %s", orderID)
	}
	if err != nil {
		return err
	}
	if status == "completed" {
		return nil // already fulfilled
	}

	if _, err := tx.Exec(ctx, `
		UPDATE orders SET status='completed', transaction_id=COALESCE(NULLIF($2,''), transaction_id), paid_at=NOW()
		WHERE order_id=$1
	`, orderID, transactionID); err != nil {
		return err
	}

	if kind == "wallet_topup" {
		if userID == nil || *userID == "" {
			return fmt.Errorf("order %s has no owner", orderID)
		}
		points := amountPoints
		if currency == "cny" {
			points = CentsToEnergyPoints(amountCents)
		}
		var bal int
		if err := tx.QueryRow(ctx,
			`UPDATE users SET points_balance = COALESCE(points_balance,0) + $1 WHERE id=$2 RETURNING points_balance`,
			points, *userID).Scan(&bal); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO points_ledger (user_id, delta, balance_after, type, note) VALUES ($1,$2,$3,'topup','能量充值')`,
			*userID, points, bal); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}

	if planID == nil || *planID == "" {
		return fmt.Errorf("order %s has no plan", orderID)
	}
	var period int
	if err := tx.QueryRow(ctx, `SELECT period_days FROM plans WHERE id=$1`, *planID).Scan(&period); err != nil {
		return err
	}

	var owner Subscriber
	switch {
	case orgID != nil && *orgID != "":
		owner.OrgID = *orgID
	case userID != nil && *userID != "":
		owner.UserID = *userID
	default:
		return fmt.Errorf("order %s has no owner", orderID)
	}

	if err := grantSubscription(ctx, tx, owner, *planID, period); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// GrantSubscription creates or extends a subscription without payment (admin
// override / manual activation). Requiring a transaction is deliberate: the
// subscriber advisory lock below is transaction-scoped.
func GrantSubscription(ctx context.Context, tx pgx.Tx, owner Subscriber, planID string, periodDays int) error {
	return grantSubscription(ctx, tx, owner, planID, periodDays)
}

// grantSubscription extends the latest active/grace subscription of the owner,
// or creates one, and keeps the organization's status in sync.
func grantSubscription(ctx context.Context, db pgx.Tx, owner Subscriber, planID string, periodDays int) error {
	if periodDays <= 0 {
		return fmt.Errorf("subscription period must be positive")
	}
	if (owner.OrgID == "") == (owner.UserID == "") {
		return fmt.Errorf("subscription must have exactly one owner")
	}
	ownerCol, ownerID := "org_id", owner.OrgID
	lockKey := "subscription:org:" + owner.OrgID
	if owner.UserID != "" {
		ownerCol, ownerID = "user_id", owner.UserID
		lockKey = "subscription:user:" + owner.UserID
	}
	period := fmt.Sprintf("%d", periodDays)

	// Every caller invokes this inside a transaction. Serialize grants for the
	// same subscriber so two concurrent payments cannot both observe "no active
	// subscription" and create duplicate active rows.
	if _, err := db.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, lockKey); err != nil {
		return err
	}

	var subID string
	err := db.QueryRow(ctx, `
		SELECT id::text FROM subscriptions
		WHERE `+ownerCol+`=$1 AND status IN ('active','grace')
		ORDER BY expires_at DESC LIMIT 1
		FOR UPDATE
	`, ownerID).Scan(&subID)
	switch {
	case err == nil:
		if _, err := db.Exec(ctx, `
			UPDATE subscriptions
			SET plan_id=$1, status='active',
			    expires_at = GREATEST(expires_at, NOW()) + ($2 || ' days')::interval
			WHERE id=$3
		`, planID, period, subID); err != nil {
			return err
		}
	case err == pgx.ErrNoRows:
		if _, err := db.Exec(ctx, `
			INSERT INTO subscriptions (`+ownerCol+`, plan_id, status, expires_at)
			VALUES ($1, $2, 'active', NOW() + ($3 || ' days')::interval)
		`, ownerID, planID, period); err != nil {
			return err
		}
	default:
		return err
	}

	if owner.OrgID != "" {
		if _, err := db.Exec(ctx, `UPDATE organizations SET status='active', updated_at=NOW() WHERE id=$1`, owner.OrgID); err != nil {
			return err
		}
	}
	return nil
}

// FulfillWalletTopup marks a wallet top-up paid and credits the user's energy
// balance. Idempotent. Returns handled=false when orderID is not a wallet
// top-up (so the caller can try other order types).
func FulfillWalletTopup(ctx context.Context, db *pgxpool.Pool, orderID, transactionID string) (bool, error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	var status, userID string
	var amount int
	err = tx.QueryRow(ctx,
		`SELECT status, user_id::text, amount_points FROM wallet_topups WHERE order_id=$1 FOR UPDATE`,
		orderID).Scan(&status, &userID, &amount)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if status == "completed" {
		return true, nil
	}
	if _, err := tx.Exec(ctx,
		`UPDATE wallet_topups SET status='completed', transaction_id=COALESCE(NULLIF($2,''), transaction_id), paid_at=NOW() WHERE order_id=$1`,
		orderID, transactionID); err != nil {
		return true, err
	}
	var bal int
	if err := tx.QueryRow(ctx,
		`UPDATE users SET points_balance = COALESCE(points_balance,0) + $1 WHERE id=$2 RETURNING points_balance`, amount, userID).Scan(&bal); err != nil {
		return true, err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO points_ledger (user_id, delta, balance_after, type, note) VALUES ($1,$2,$3,'topup','能量充值')`,
		userID, amount, bal); err != nil {
		return true, err
	}
	return true, tx.Commit(ctx)
}
