-- Migration 037: energy charging for mailbox transfers.

-- Energy charged to the sender when a mailbox transfer request is created.
-- 0 = disabled (free). Admins are always exempt.
INSERT INTO settings (key, value) VALUES ('transfer_cost_points', '0')
ON CONFLICT (key) DO NOTHING;

-- Energy actually charged for this transfer, so a reject/cancel refunds exactly
-- what was paid even if an admin changed the price in between.
ALTER TABLE mailbox_transfers
    ADD COLUMN IF NOT EXISTS charged_points INTEGER NOT NULL DEFAULT 0;
