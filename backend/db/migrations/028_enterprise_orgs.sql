-- Migration 028: Enterprise mail — organizations, members, plans, subscriptions, orders.
-- Adds organization ownership + DNS verification to domains, and organization
-- ownership to mailboxes. All statements are idempotent (the runner retries on
-- failure), so guard with IF NOT EXISTS / ON CONFLICT.

-- ── Organizations ────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS organizations (
    id            UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    name          VARCHAR(255) NOT NULL,
    owner_user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    status        VARCHAR(32) NOT NULL DEFAULT 'active', -- active|grace|suspended|expired
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_organizations_owner ON organizations(owner_user_id);

-- ── Organization members ─────────────────────────────────────────
CREATE TABLE IF NOT EXISTS org_members (
    id               UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    org_id           UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id          UUID REFERENCES users(id) ON DELETE SET NULL, -- NULL until invitee first logs in
    nodeloc_username VARCHAR(255) NOT NULL,
    role             VARCHAR(16) NOT NULL DEFAULT 'member', -- owner|admin|member
    status           VARCHAR(16) NOT NULL DEFAULT 'invited', -- invited|active|disabled
    invited_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    activated_at     TIMESTAMPTZ,
    UNIQUE (org_id, nodeloc_username)
);
CREATE INDEX IF NOT EXISTS idx_org_members_user ON org_members(user_id);
CREATE INDEX IF NOT EXISTS idx_org_members_org ON org_members(org_id);

-- ── Plans (admin-managed in backend) ─────────────────────────────
CREATE TABLE IF NOT EXISTS plans (
    id            UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    name          VARCHAR(128) NOT NULL,
    price_points  INTEGER NOT NULL DEFAULT 0,   -- NodeLoc energy (points)
    period_days   INTEGER NOT NULL DEFAULT 30,  -- subscription period length
    max_domains   INTEGER NOT NULL DEFAULT 1,
    max_mailboxes INTEGER NOT NULL DEFAULT 1,
    storage_mb    INTEGER NOT NULL DEFAULT 1024, -- total org storage
    send_per_day  INTEGER NOT NULL DEFAULT 0,
    is_active     BOOLEAN NOT NULL DEFAULT true,
    sort_order    INTEGER NOT NULL DEFAULT 0,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ── Subscriptions ────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS subscriptions (
    id         UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    org_id     UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    plan_id    UUID NOT NULL REFERENCES plans(id),
    status     VARCHAR(16) NOT NULL DEFAULT 'active', -- active|grace|expired|cancelled
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL,
    auto_renew BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_subscriptions_org ON subscriptions(org_id);

-- ── Orders (NodeLoc energy payment) ──────────────────────────────
CREATE TABLE IF NOT EXISTS orders (
    id             UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    org_id         UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    plan_id        UUID NOT NULL REFERENCES plans(id),
    order_id       VARCHAR(64) NOT NULL UNIQUE, -- idempotency key sent to NodeLoc
    amount_points  INTEGER NOT NULL,
    transaction_id VARCHAR(64),                 -- NodeLoc txn_xxx
    status         VARCHAR(16) NOT NULL DEFAULT 'pending', -- pending|completed|failed|expired
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    paid_at        TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_orders_org ON orders(org_id);
CREATE INDEX IF NOT EXISTS idx_orders_status ON orders(status);

-- ── Domain ownership + verification ──────────────────────────────
-- organization_id NULL = platform-shared domain. Existing rows default to
-- verified so current shared domains keep working.
ALTER TABLE domains
    ADD COLUMN IF NOT EXISTS organization_id     UUID REFERENCES organizations(id) ON DELETE CASCADE,
    ADD COLUMN IF NOT EXISTS verification_token  VARCHAR(128),
    ADD COLUMN IF NOT EXISTS verification_status VARCHAR(16) NOT NULL DEFAULT 'verified',
    ADD COLUMN IF NOT EXISTS verified_at         TIMESTAMPTZ;
CREATE INDEX IF NOT EXISTS idx_domains_org ON domains(organization_id);

-- ── Mailbox ownership ────────────────────────────────────────────
-- organization_id NULL = personal mailbox.
ALTER TABLE mailboxes
    ADD COLUMN IF NOT EXISTS organization_id UUID REFERENCES organizations(id) ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS idx_mailboxes_org ON mailboxes(organization_id);

-- ── Settings defaults ────────────────────────────────────────────
INSERT INTO settings (key, value) VALUES
    ('org_create_min_level', '0'),
    ('org_grace_days', '7'),
    ('org_retention_days', '30'),
    ('nodeloc_payment_id', '""'),
    ('nodeloc_payment_token', '""'),
    ('nodeloc_payment_secret', '""'),
    ('nodeloc_payment_base', '""')
ON CONFLICT (key) DO NOTHING;
