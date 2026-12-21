ALTER TABLE domains
    ADD COLUMN IF NOT EXISTS dkim_selector TEXT NOT NULL DEFAULT 'default',
    ADD COLUMN IF NOT EXISTS dkim_private_key TEXT,
    ADD COLUMN IF NOT EXISTS dkim_public_key TEXT,
    ADD COLUMN IF NOT EXISTS dkim_updated_at TIMESTAMPTZ;

