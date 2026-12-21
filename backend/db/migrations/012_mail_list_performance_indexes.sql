ALTER TABLE mails
    ADD COLUMN IF NOT EXISTS snoozed_until TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_mails_inbox_fast
    ON mails(mailbox_id, received_at DESC)
    WHERE is_deleted=false AND is_sent=false AND is_draft=false AND is_junk=false AND is_archived=false AND snoozed_until IS NULL;

CREATE INDEX IF NOT EXISTS idx_mails_sent_fast
    ON mails(mailbox_id, received_at DESC)
    WHERE is_deleted=false AND is_sent=true;

CREATE INDEX IF NOT EXISTS idx_mails_drafts_fast
    ON mails(mailbox_id, received_at DESC)
    WHERE is_deleted=false AND is_draft=true;

CREATE INDEX IF NOT EXISTS idx_mails_trash_fast
    ON mails(mailbox_id, received_at DESC)
    WHERE is_deleted=true;

CREATE INDEX IF NOT EXISTS idx_mails_junk_fast
    ON mails(mailbox_id, received_at DESC)
    WHERE is_deleted=false AND is_junk=true;

CREATE INDEX IF NOT EXISTS idx_mails_archived_fast
    ON mails(mailbox_id, received_at DESC)
    WHERE is_deleted=false AND is_archived=true;

CREATE INDEX IF NOT EXISTS idx_mails_snoozed_fast
    ON mails(mailbox_id, received_at DESC)
    WHERE is_deleted=false AND snoozed_until IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_attachments_mail_fast
    ON attachments(mail_id);
