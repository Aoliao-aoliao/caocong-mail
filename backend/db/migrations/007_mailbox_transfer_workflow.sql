ALTER TABLE mailbox_transfers
    ADD COLUMN IF NOT EXISTS cooling_minutes INTEGER NOT NULL DEFAULT 60,
    ADD COLUMN IF NOT EXISTS accepted_at TIMESTAMPTZ;

UPDATE mailbox_transfers
SET accepted_at = COALESCE(accepted_at, completed_at)
WHERE status = 'accepted' AND accepted_at IS NULL;
