-- Keep each in-flight send-channel quota claim so success/failure finalization
-- is idempotent. Counters are reserved before SMTP delivery; a failed attempt
-- deletes its claim and refunds only the hour/day windows that originally
-- received it. This table is additive and works with all existing channel rows.
CREATE TABLE IF NOT EXISTS send_channel_quota_reservations (
    id                     UUID PRIMARY KEY,
    channel_id             UUID NOT NULL REFERENCES send_channels(id) ON DELETE CASCADE,
    amount                 INTEGER NOT NULL CHECK (amount > 0),
    hour_window_started_at TIMESTAMPTZ NOT NULL,
    day_window_started_at  TIMESTAMPTZ NOT NULL,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_send_channel_quota_reservations_channel
    ON send_channel_quota_reservations(channel_id);
