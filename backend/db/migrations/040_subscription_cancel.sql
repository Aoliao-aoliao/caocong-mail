-- Self-service subscription control: the buyer can turn off renewal without
-- losing the time they already paid for, so the flag is separate from status.
ALTER TABLE subscriptions ADD COLUMN IF NOT EXISTS cancelled_at TIMESTAMPTZ;
