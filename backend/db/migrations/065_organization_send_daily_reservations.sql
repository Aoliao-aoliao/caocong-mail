-- Migration 065: meter enterprise outbound recipients against the owning
-- organization's business plan. Organization traffic has its own daily ledger
-- and never consumes (or refunds) an assigned member's personal allowance.

CREATE TABLE IF NOT EXISTS organization_send_daily_usage (
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    usage_day       DATE NOT NULL,
    recipient_count BIGINT NOT NULL DEFAULT 0 CHECK (recipient_count >= 0),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (organization_id, usage_day)
);

CREATE TABLE IF NOT EXISTS organization_send_quota_reservations (
    id                   UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    organization_id      UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    actor_user_id        UUID REFERENCES users(id) ON DELETE SET NULL,
    mailbox_id           UUID NOT NULL REFERENCES mailboxes(id) ON DELETE CASCADE,
    usage_day            DATE NOT NULL,
    reserved_recipients  INTEGER NOT NULL CHECK (reserved_recipients > 0),
    delivered_recipients INTEGER CHECK (
        delivered_recipients IS NULL OR
        (delivered_recipients >= 0 AND delivered_recipients <= reserved_recipients)
    ),
    status               VARCHAR(16) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'finalized')),
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finalized_at         TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_org_send_reservations_org_day
    ON organization_send_quota_reservations(organization_id, usage_day, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_org_send_reservations_pending_mailbox
    ON organization_send_quota_reservations(mailbox_id)
    WHERE status='pending';

-- Preserve reservations made before this deployment. Existing organization
-- sends were energy-free, so only recipient usage and finalization state move.
INSERT INTO organization_send_quota_reservations (
    id, organization_id, actor_user_id, mailbox_id, usage_day,
    reserved_recipients, delivered_recipients, status, created_at, finalized_at
)
SELECT
    r.id, mb.organization_id, r.user_id, r.mailbox_id, r.usage_day,
    r.reserved_recipients, r.delivered_recipients, r.status, r.created_at, r.finalized_at
FROM user_send_quota_reservations r
JOIN mailboxes mb ON mb.id=r.mailbox_id
WHERE mb.organization_id IS NOT NULL
ON CONFLICT (id) DO NOTHING;

-- Migration 054 backfilled sends made earlier on its installation day before
-- reservations existed. Add that legacy slice, then add every migrated
-- reservation using its conservative pending/finalized recipient count.
WITH migration_054 AS (
    SELECT applied_at
    FROM schema_migrations
    WHERE version='054_user_send_daily_reservations.sql'
), legacy_by_org AS (
    SELECT
        mb.organization_id,
        (m54.applied_at AT TIME ZONE 'UTC')::date AS usage_day,
        SUM(GREATEST(
            COALESCE(cardinality(m.to_addrs), 0)
            + COALESCE(cardinality(m.cc_addrs), 0)
            + COALESCE(cardinality(m.bcc_addrs), 0),
            1
        ))::bigint AS recipient_count
    FROM migration_054 m54
    JOIN mails m ON m.is_sent=true
      AND COALESCE(m.sent_at, m.received_at) >=
          (((m54.applied_at AT TIME ZONE 'UTC')::date)::timestamp AT TIME ZONE 'UTC')
      AND COALESCE(m.sent_at, m.received_at) < m54.applied_at
    JOIN mailboxes mb ON mb.id=m.mailbox_id AND mb.organization_id IS NOT NULL
    GROUP BY mb.organization_id, (m54.applied_at AT TIME ZONE 'UTC')::date
), reservations_by_org AS (
    SELECT
        organization_id,
        usage_day,
        SUM(CASE
            WHEN status='pending' THEN reserved_recipients
            ELSE COALESCE(delivered_recipients, reserved_recipients)
        END)::bigint AS recipient_count
    FROM organization_send_quota_reservations
    GROUP BY organization_id, usage_day
), combined AS (
    SELECT organization_id, usage_day, SUM(recipient_count)::bigint AS recipient_count
    FROM (
        SELECT * FROM legacy_by_org
        UNION ALL
        SELECT * FROM reservations_by_org
    ) usage_parts
    GROUP BY organization_id, usage_day
)
INSERT INTO organization_send_daily_usage (organization_id, usage_day, recipient_count)
SELECT organization_id, usage_day, recipient_count
FROM combined
ON CONFLICT (organization_id, usage_day) DO UPDATE
SET recipient_count=EXCLUDED.recipient_count, updated_at=NOW();

-- Remove organization traffic from member ledgers. This keeps personal quota
-- independent immediately after upgrade, including the legacy 054 backfill.
WITH migration_054 AS (
    SELECT applied_at
    FROM schema_migrations
    WHERE version='054_user_send_daily_reservations.sql'
), legacy_by_user AS (
    SELECT
        mb.user_id,
        (m54.applied_at AT TIME ZONE 'UTC')::date AS usage_day,
        SUM(GREATEST(
            COALESCE(cardinality(m.to_addrs), 0)
            + COALESCE(cardinality(m.cc_addrs), 0)
            + COALESCE(cardinality(m.bcc_addrs), 0),
            1
        ))::bigint AS recipient_count
    FROM migration_054 m54
    JOIN mails m ON m.is_sent=true
      AND COALESCE(m.sent_at, m.received_at) >=
          (((m54.applied_at AT TIME ZONE 'UTC')::date)::timestamp AT TIME ZONE 'UTC')
      AND COALESCE(m.sent_at, m.received_at) < m54.applied_at
    JOIN mailboxes mb ON mb.id=m.mailbox_id AND mb.organization_id IS NOT NULL
    GROUP BY mb.user_id, (m54.applied_at AT TIME ZONE 'UTC')::date
), reservations_by_user AS (
    SELECT
        actor_user_id AS user_id,
        usage_day,
        SUM(CASE
            WHEN status='pending' THEN reserved_recipients
            ELSE COALESCE(delivered_recipients, reserved_recipients)
        END)::bigint AS recipient_count
    FROM organization_send_quota_reservations
    WHERE actor_user_id IS NOT NULL
    GROUP BY actor_user_id, usage_day
), combined AS (
    SELECT user_id, usage_day, SUM(recipient_count)::bigint AS recipient_count
    FROM (
        SELECT * FROM legacy_by_user
        UNION ALL
        SELECT * FROM reservations_by_user
    ) usage_parts
    GROUP BY user_id, usage_day
)
UPDATE user_send_daily_usage u
SET recipient_count=GREATEST(0, u.recipient_count-c.recipient_count), updated_at=NOW()
FROM combined c
WHERE u.user_id=c.user_id AND u.usage_day=c.usage_day;

DELETE FROM user_send_quota_reservations r
USING mailboxes mb
WHERE r.mailbox_id=mb.id AND mb.organization_id IS NOT NULL;
