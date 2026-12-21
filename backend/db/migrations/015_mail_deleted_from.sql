ALTER TABLE mails
    ADD COLUMN IF NOT EXISTS deleted_from TEXT;

UPDATE mails
SET deleted_from = CASE
    WHEN is_draft THEN 'drafts'
    WHEN is_sent THEN 'sent'
    WHEN is_junk THEN 'junk'
    WHEN is_archived THEN 'archived'
    WHEN snoozed_until IS NOT NULL THEN 'snoozed'
    ELSE 'inbox'
END
WHERE is_deleted = true
  AND (deleted_from IS NULL OR deleted_from = '');

CREATE INDEX IF NOT EXISTS idx_mails_deleted_from
    ON mails(mailbox_id, deleted_from)
    WHERE is_deleted = true;
