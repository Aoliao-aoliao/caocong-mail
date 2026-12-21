-- Migration 046: user-defined mailbox ordering.
-- sort_order: position chosen by the mailbox owner; existing rows keep their
-- previous ordering because every row starts at 0 and created_at stays the
-- tie-breaker in the list query.

ALTER TABLE mailboxes
    ADD COLUMN IF NOT EXISTS sort_order INTEGER NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS idx_mailboxes_user_sort ON mailboxes (user_id, sort_order, created_at);
