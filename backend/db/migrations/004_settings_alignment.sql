ALTER TABLE notification_settings
    ADD COLUMN IF NOT EXISTS remote_content_policy INTEGER DEFAULT 0,
    ADD COLUMN IF NOT EXISTS send_preview BOOLEAN DEFAULT false,
    ADD COLUMN IF NOT EXISTS digest_mode VARCHAR(32) DEFAULT 'instant';

ALTER TABLE mailboxes
    ADD COLUMN IF NOT EXISTS protocol_enabled BOOLEAN DEFAULT true;

ALTER TABLE signatures
    ADD COLUMN IF NOT EXISTS mailbox_id UUID REFERENCES mailboxes(id) ON DELETE SET NULL;
