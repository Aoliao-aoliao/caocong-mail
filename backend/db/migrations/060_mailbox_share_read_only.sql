-- Mailbox sharing is intentionally read-only. Older endpoints once accepted
-- arbitrary permission strings, while authorization only recognizes 'read'.
-- Invalid rows never granted access under the current authorization rules, so
-- remove them instead of converting them into newly effective read grants.
DELETE FROM mailbox_shares
WHERE permission IS DISTINCT FROM 'read';

ALTER TABLE mailbox_shares
    ALTER COLUMN permission SET DEFAULT 'read',
    ALTER COLUMN permission SET NOT NULL;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'mailbox_shares_read_only_check'
          AND conrelid = 'mailbox_shares'::regclass
    ) THEN
        ALTER TABLE mailbox_shares
            ADD CONSTRAINT mailbox_shares_read_only_check
            CHECK (permission = 'read');
    END IF;
END $$;
