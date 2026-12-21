-- Keep a stable fingerprint on locally received mail so an upstream SMTP retry
-- after a partial multi-recipient commit does not create another copy in the
-- same mailbox. The index supports the short, bounded retry lookup; it is
-- deliberately non-unique so an intentional byte-identical delivery becomes
-- valid again after the application retry window.
ALTER TABLE mails
    ADD COLUMN IF NOT EXISTS inbound_raw_sha256 BYTEA;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'mails_inbound_raw_sha256_length'
          AND conrelid = 'mails'::regclass
    ) THEN
        ALTER TABLE mails
            ADD CONSTRAINT mails_inbound_raw_sha256_length
            CHECK (inbound_raw_sha256 IS NULL OR octet_length(inbound_raw_sha256) = 32);
    END IF;
END
$$;

CREATE INDEX IF NOT EXISTS idx_mails_inbound_raw_fingerprint
    ON mails (mailbox_id, inbound_raw_sha256, created_at DESC)
    WHERE inbound_raw_sha256 IS NOT NULL;
