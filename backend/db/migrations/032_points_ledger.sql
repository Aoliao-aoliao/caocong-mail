-- Migration 032: unified energy ledger (top-ups, send charges, refunds).
CREATE TABLE IF NOT EXISTS points_ledger (
    id            UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id       UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    delta         INTEGER NOT NULL,        -- positive = credit, negative = debit
    balance_after INTEGER,                 -- balance snapshot after this entry
    type          VARCHAR(24) NOT NULL,    -- topup | send_charge | refund | admin_adjust
    note          TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_points_ledger_user ON points_ledger(user_id, created_at DESC);
