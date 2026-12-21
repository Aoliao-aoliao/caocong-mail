-- Redemption codes: admin-generated codes that grant a Pro subscription
-- period without payment. Each code can be capped by use count and/or an
-- expiry date; redemptions are recorded per user for the billing history.
CREATE TABLE IF NOT EXISTS vouchers (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    code        VARCHAR(32) NOT NULL UNIQUE,
    plan_id     UUID NOT NULL REFERENCES plans(id) ON DELETE CASCADE,
    period_days INTEGER NOT NULL DEFAULT 365,
    max_uses    INTEGER NOT NULL DEFAULT 1,
    used_count  INTEGER NOT NULL DEFAULT 0,
    expires_at  TIMESTAMPTZ,
    is_active   BOOLEAN NOT NULL DEFAULT true,
    note        VARCHAR(255) NOT NULL DEFAULT '',
    created_by  UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_vouchers_code ON vouchers(code);

CREATE TABLE IF NOT EXISTS voucher_redemptions (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    voucher_id  UUID NOT NULL REFERENCES vouchers(id) ON DELETE CASCADE,
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    code        VARCHAR(32) NOT NULL,
    plan_id     UUID NOT NULL REFERENCES plans(id),
    period_days INTEGER NOT NULL,
    redeemed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (voucher_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_voucher_redemptions_user ON voucher_redemptions(user_id);
