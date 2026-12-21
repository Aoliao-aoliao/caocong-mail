-- Migration 030: fix IMAP UID integrity.
-- Duplicate/missing imap_uid values broke IMAP incremental sync (clients such as
-- iPhone Mail re-downloaded deleted messages). Reassign duplicate & missing UIDs
-- to unique values, add a per-mailbox UID counter for race-free allocation, and
-- enforce uniqueness going forward.

-- 1) Per-mailbox UID counter for atomic allocation by the app.
ALTER TABLE mailboxes ADD COLUMN IF NOT EXISTS uid_next BIGINT;

-- 2) Reassign UIDs that are missing or duplicated to fresh values above each
--    mailbox's current max. Existing unique UIDs are left untouched (so clients
--    only resync the previously-broken messages).
WITH ranked AS (
    SELECT id, mailbox_id,
           ROW_NUMBER() OVER (PARTITION BY mailbox_id, imap_uid ORDER BY received_at, created_at, id) AS dup_rank
    FROM mails
    WHERE imap_uid IS NOT NULL AND imap_uid > 0
),
need_new AS (
    SELECT id, mailbox_id FROM ranked WHERE dup_rank > 1
    UNION ALL
    SELECT id, mailbox_id FROM mails WHERE imap_uid IS NULL OR imap_uid = 0
),
maxuid AS (
    SELECT mailbox_id, COALESCE(MAX(imap_uid), 0) AS mx FROM mails GROUP BY mailbox_id
),
assign AS (
    SELECT nn.id,
           mu.mx + ROW_NUMBER() OVER (PARTITION BY nn.mailbox_id ORDER BY nn.id) AS new_uid
    FROM need_new nn
    JOIN maxuid mu ON mu.mailbox_id = nn.mailbox_id
)
UPDATE mails m SET imap_uid = a.new_uid FROM assign a WHERE m.id = a.id;

-- 3) Enforce uniqueness of (mailbox_id, imap_uid).
CREATE UNIQUE INDEX IF NOT EXISTS uniq_mails_mailbox_uid
    ON mails (mailbox_id, imap_uid)
    WHERE imap_uid IS NOT NULL AND imap_uid > 0;

-- 4) Initialise the counter just past each mailbox's current max UID.
UPDATE mailboxes mb
SET uid_next = COALESCE((SELECT MAX(imap_uid) + 1 FROM mails WHERE mailbox_id = mb.id), 1)
WHERE uid_next IS NULL;
ALTER TABLE mailboxes ALTER COLUMN uid_next SET DEFAULT 1;

-- 5) Always assign imap_uid atomically from the mailbox counter on insert,
--    overriding whatever the application passes. This makes every mail get a
--    unique, monotonic per-mailbox UID regardless of the insert path, with no
--    races (the UPDATE row-locks the mailbox).
CREATE OR REPLACE FUNCTION assign_imap_uid() RETURNS trigger AS $$
DECLARE v BIGINT;
BEGIN
    UPDATE mailboxes SET uid_next = COALESCE(uid_next, 1) + 1
    WHERE id = NEW.mailbox_id
    RETURNING uid_next - 1 INTO v;
    IF v IS NULL THEN
        v := COALESCE((SELECT MAX(imap_uid) FROM mails WHERE mailbox_id = NEW.mailbox_id), 0) + 1;
    END IF;
    NEW.imap_uid := v;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_assign_imap_uid ON mails;
CREATE TRIGGER trg_assign_imap_uid BEFORE INSERT ON mails
    FOR EACH ROW EXECUTE FUNCTION assign_imap_uid();
