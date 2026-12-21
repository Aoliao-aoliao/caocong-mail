-- Registration abuse controls and mailbox-share read activity.
INSERT INTO settings (key, value) VALUES
    ('registration_ip_hourly_limit', '5'::jsonb),
    ('registration_ip_daily_limit', '20'::jsonb),
    ('org_max_per_user', '3'::jsonb)
ON CONFLICT (key) DO NOTHING;

CREATE TABLE IF NOT EXISTS mailbox_share_reads (
    id BIGSERIAL PRIMARY KEY,
    share_id UUID NOT NULL REFERENCES mailbox_shares(id) ON DELETE CASCADE,
    mail_id UUID NOT NULL REFERENCES mails(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_mailbox_share_reads_share_created
    ON mailbox_share_reads(share_id, created_at DESC);

DO $$ BEGIN
    ALTER TABLE org_members ADD CONSTRAINT org_members_role_check
        CHECK (role IN ('owner', 'admin', 'member'));
EXCEPTION WHEN duplicate_object THEN NULL; END $$;
DO $$ BEGIN
    ALTER TABLE org_members ADD CONSTRAINT org_members_status_check
        CHECK (status IN ('invited', 'active', 'disabled'));
EXCEPTION WHEN duplicate_object THEN NULL; END $$;
