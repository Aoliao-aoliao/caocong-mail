-- Migration 054: count daily user send quota by recipients and reserve it
-- atomically before delivery. A reservation that survives a process crash stays
-- counted until the UTC day changes because the remote server may already have
-- accepted the message.

CREATE TABLE IF NOT EXISTS user_send_daily_usage (
    user_id          UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    usage_day        DATE NOT NULL,
    recipient_count  BIGINT NOT NULL DEFAULT 0 CHECK (recipient_count >= 0),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, usage_day)
);

CREATE TABLE IF NOT EXISTS user_send_quota_reservations (
    id                 UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id            UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    mailbox_id         UUID NOT NULL REFERENCES mailboxes(id) ON DELETE CASCADE,
    usage_day          DATE NOT NULL,
    reserved_recipients INTEGER NOT NULL CHECK (reserved_recipients > 0),
    free_recipients     INTEGER NOT NULL CHECK (free_recipients >= 0),
    cost_per_recipient  INTEGER NOT NULL DEFAULT 0 CHECK (cost_per_recipient >= 0),
    charged_points      BIGINT NOT NULL DEFAULT 0 CHECK (charged_points >= 0),
    delivered_recipients INTEGER CHECK (
        delivered_recipients IS NULL OR
        (delivered_recipients >= 0 AND delivered_recipients <= reserved_recipients)
    ),
    refunded_points     BIGINT NOT NULL DEFAULT 0 CHECK (refunded_points >= 0),
    status              VARCHAR(16) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'finalized')),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finalized_at        TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_user_send_reservations_user_day
    ON user_send_quota_reservations(user_id, usage_day, created_at DESC);

-- Preserve today's already-sent usage when this migration is first applied.
-- Older rows did not record a recipient ledger, so derive the best available
-- count from the three envelope arrays and count at least one recipient.
INSERT INTO user_send_daily_usage (user_id, usage_day, recipient_count)
SELECT
    mb.user_id,
    (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date,
    SUM(GREATEST(
        COALESCE(cardinality(m.to_addrs), 0)
        + COALESCE(cardinality(m.cc_addrs), 0)
        + COALESCE(cardinality(m.bcc_addrs), 0),
        1
    ))::bigint
FROM mails m
JOIN mailboxes mb ON mb.id=m.mailbox_id
WHERE m.is_sent=true
  AND COALESCE(m.sent_at, m.received_at) >=
      (((CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date)::timestamp AT TIME ZONE 'UTC')
GROUP BY mb.user_id
ON CONFLICT (user_id, usage_day) DO NOTHING;
