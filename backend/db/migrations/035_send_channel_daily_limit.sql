-- Per-day sending quota for send channels. Relay providers bill/limit per DAY
-- (e.g. Resend 200/day, SendFlare 100/day), so an hourly-only cap either burns
-- the whole daily quota in one peak hour or needs awkward manual division.
-- daily_limit <= 0 means "no daily cap" (hourly_limit still applies if set).
ALTER TABLE send_channels
    ADD COLUMN IF NOT EXISTS daily_limit  INTEGER DEFAULT 0,
    ADD COLUMN IF NOT EXISTS daily_sent   INTEGER DEFAULT 0,
    ADD COLUMN IF NOT EXISTS day_reset_at TIMESTAMPTZ DEFAULT NOW();
