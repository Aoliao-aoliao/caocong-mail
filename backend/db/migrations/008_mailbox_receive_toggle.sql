ALTER TABLE mailboxes
    ADD COLUMN IF NOT EXISTS receive_enabled BOOLEAN DEFAULT true;
