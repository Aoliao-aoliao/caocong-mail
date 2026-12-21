-- Migration 031: per-email energy charging + user energy wallet.

-- User energy wallet balance.
ALTER TABLE users ADD COLUMN IF NOT EXISTS points_balance INTEGER NOT NULL DEFAULT 0;

-- Wallet top-up orders (paid via NodeLoc energy, same gateway as plans).
CREATE TABLE IF NOT EXISTS wallet_topups (
    id             UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id        UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    order_id       VARCHAR(64) NOT NULL UNIQUE,
    amount_points  INTEGER NOT NULL,
    transaction_id VARCHAR(64),
    status         VARCHAR(16) NOT NULL DEFAULT 'pending', -- pending|completed|failed|expired
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    paid_at        TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_wallet_topups_user ON wallet_topups(user_id);
CREATE INDEX IF NOT EXISTS idx_wallet_topups_status ON wallet_topups(status);

-- Energy charged per recipient when sending from a platform shared domain.
-- 0 = disabled (free).
INSERT INTO settings (key, value) VALUES ('email_cost_points', '0')
ON CONFLICT (key) DO NOTHING;
