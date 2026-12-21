-- Migration 027: Domain registration control and minimum user level
-- allow_registration: whether users can create mailboxes under this domain
-- min_level: minimum user level required to use this domain (0 = all users)

ALTER TABLE domains
    ADD COLUMN IF NOT EXISTS allow_registration BOOLEAN NOT NULL DEFAULT true,
    ADD COLUMN IF NOT EXISTS min_level          INTEGER NOT NULL DEFAULT 0;
