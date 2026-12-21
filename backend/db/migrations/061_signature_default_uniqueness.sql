-- Keep one default global signature and one default signature per mailbox.
-- Retain the newest default when legacy data contains duplicates.
-- A mailbox-scoped signature belongs to that mailbox. Deleting a mailbox must
-- not turn its signature into a global signature, which could collide with an
-- existing global default and preserve obsolete content unexpectedly.
ALTER TABLE signatures
    DROP CONSTRAINT IF EXISTS signatures_mailbox_id_fkey;

ALTER TABLE signatures
    ADD CONSTRAINT signatures_mailbox_id_fkey
    FOREIGN KEY (mailbox_id) REFERENCES mailboxes(id) ON DELETE CASCADE;

WITH ranked AS (
    SELECT id,
           ROW_NUMBER() OVER (
               PARTITION BY user_id, mailbox_id
               ORDER BY created_at DESC NULLS LAST, id DESC
           ) AS position
    FROM signatures
    WHERE is_default = true
)
UPDATE signatures
SET is_default = false
WHERE id IN (SELECT id FROM ranked WHERE position > 1);

CREATE UNIQUE INDEX IF NOT EXISTS ux_signatures_one_global_default
    ON signatures(user_id)
    WHERE is_default = true AND mailbox_id IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS ux_signatures_one_mailbox_default
    ON signatures(user_id, mailbox_id)
    WHERE is_default = true AND mailbox_id IS NOT NULL;
