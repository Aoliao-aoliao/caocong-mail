// Package energy holds the wallet primitives shared by every feature that
// spends user energy (sending mail, mailbox transfers, ...): reading the price
// from admin settings, debiting a balance and refunding it, always with a
// matching points_ledger entry.
package energy

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrInsufficient is returned by Charge when the balance cannot cover the debit.
var ErrInsufficient = errors.New("insufficient energy")

// DB is satisfied by both *pgxpool.Pool and pgx.Tx, so callers can charge or
// refund inside a wider transaction.
type DB interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// IntSetting reads a non-negative integer admin setting. Values are stored as
// jsonb, so they may arrive as a bare number or a quoted string; anything
// unparsable or negative yields 0.
func IntSetting(ctx context.Context, db DB, key string) int {
	n, _ := IntSettingChecked(ctx, db, key)
	return n
}

// IntSettingChecked is the fail-closed variant for billing paths. A missing
// setting means zero, while a database failure or corrupt value is returned so
// callers cannot accidentally turn a paid operation into a free one.
func IntSettingChecked(ctx context.Context, db DB, key string) (int, error) {
	var raw string
	if err := db.QueryRow(ctx, `SELECT value::text FROM settings WHERE key=$1`, key).Scan(&raw); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, nil
		}
		return 0, fmt.Errorf("read energy setting: %w", err)
	}
	n, err := strconv.Atoi(strings.Trim(strings.TrimSpace(raw), `"`))
	if err != nil || n < 0 {
		return 0, fmt.Errorf("invalid non-negative energy setting %q", key)
	}
	return n, nil
}

// Charge debits `amount` energy from the user's wallet and records a ledger
// entry of the given type. It is a no-op for amount <= 0. When the balance is
// too low nothing is charged and ErrInsufficient is returned.
func Charge(ctx context.Context, db DB, userID string, amount int, ledgerType, note string) error {
	if amount <= 0 || userID == "" {
		return nil
	}
	var remaining int
	if err := db.QueryRow(ctx,
		`UPDATE users SET points_balance = COALESCE(points_balance,0) - $1 WHERE id=$2 AND COALESCE(points_balance,0) >= $1 RETURNING points_balance`,
		amount, userID).Scan(&remaining); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInsufficient
		}
		return fmt.Errorf("debit energy: %w", err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO points_ledger (user_id, delta, balance_after, type, note) VALUES ($1,$2,$3,$4,$5)`,
		userID, -amount, remaining, ledgerType, note); err != nil {
		return fmt.Errorf("record energy debit: %w", err)
	}
	return nil
}

// Refund credits `amount` energy back to the user's wallet and records a
// 'refund' ledger entry. No-op when amount <= 0.
func Refund(ctx context.Context, db DB, userID string, amount int, note string) {
	_ = RefundChecked(ctx, db, userID, amount, note)
}

// RefundChecked credits points and records the matching ledger entry. Callers
// that are already inside a transaction can use the error to avoid committing
// a partial business operation.
func RefundChecked(ctx context.Context, db DB, userID string, amount int, note string) error {
	if amount <= 0 || userID == "" {
		return nil
	}
	var balance int
	if err := db.QueryRow(ctx,
		`UPDATE users SET points_balance = COALESCE(points_balance,0) + $1 WHERE id=$2 RETURNING points_balance`,
		amount, userID).Scan(&balance); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `INSERT INTO points_ledger (user_id, delta, balance_after, type, note) VALUES ($1,$2,$3,'refund',$4)`,
		userID, amount, balance, note)
	return err
}
