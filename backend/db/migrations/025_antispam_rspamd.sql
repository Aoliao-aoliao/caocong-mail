ALTER TABLE mails
    ADD COLUMN IF NOT EXISTS spam_score DOUBLE PRECISION DEFAULT 0,
    ADD COLUMN IF NOT EXISTS spam_action TEXT DEFAULT '',
    ADD COLUMN IF NOT EXISTS spam_symbols JSONB DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS spam_report TEXT DEFAULT '';

INSERT INTO settings (key, value) VALUES
    ('antispam_enabled', 'true'::jsonb),
    ('antispam_rspamd_url', '"http://rspamd:11333"'::jsonb),
    ('antispam_junk_score', '6'::jsonb),
    ('antispam_reject_score', '15'::jsonb),
    ('antispam_reject_enabled', 'false'::jsonb),
    ('antispam_sender_whitelist', '""'::jsonb),
    ('antispam_sender_blacklist', '""'::jsonb)
ON CONFLICT (key) DO NOTHING;
