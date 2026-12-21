-- Turn the historical blocked_mails metadata table into a durable quarantine.
-- The raw RFC 5322 message is kept until the mailbox owner releases or deletes
-- it, so a release can perform the same parsed/attachment-aware delivery as a
-- normal inbound message.

ALTER TABLE blocked_mails
    ADD COLUMN IF NOT EXISTS to_addr TEXT,
    ADD COLUMN IF NOT EXISTS raw_message BYTEA,
    ADD COLUMN IF NOT EXISTS raw_size BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS raw_sha256 BYTEA,
    ADD COLUMN IF NOT EXISTS status VARCHAR(32) NOT NULL DEFAULT 'unavailable',
    ADD COLUMN IF NOT EXISTS spam_score DOUBLE PRECISION NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS spam_action TEXT,
    ADD COLUMN IF NOT EXISTS spam_symbols JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS spam_report TEXT,
    ADD COLUMN IF NOT EXISTS spf_pass BOOLEAN,
    ADD COLUMN IF NOT EXISTS dkim_pass BOOLEAN,
    ADD COLUMN IF NOT EXISTS dmarc_pass BOOLEAN,
    ADD COLUMN IF NOT EXISTS auth_results TEXT,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

ALTER TABLE blocked_mails
    DROP CONSTRAINT IF EXISTS blocked_mails_raw_size_nonnegative,
    ADD CONSTRAINT blocked_mails_raw_size_nonnegative CHECK (raw_size >= 0),
    DROP CONSTRAINT IF EXISTS blocked_mails_status_valid,
    ADD CONSTRAINT blocked_mails_status_valid
        CHECK (status IN ('pending', 'releasing', 'unavailable'));

CREATE UNIQUE INDEX IF NOT EXISTS uq_blocked_mails_mailbox_fingerprint
    ON blocked_mails(mailbox_id, raw_sha256)
    WHERE raw_sha256 IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_blocked_mails_owner_status_received
    ON blocked_mails(mailbox_id, status, received_at DESC);

