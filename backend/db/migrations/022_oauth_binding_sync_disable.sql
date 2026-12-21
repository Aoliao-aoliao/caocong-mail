ALTER TABLE oauth_account_bindings
    ADD COLUMN IF NOT EXISTS sync_disabled_until TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS sync_disabled_reason TEXT;

CREATE INDEX IF NOT EXISTS idx_oauth_bindings_sync_disabled_until
    ON oauth_account_bindings(sync_disabled_until);
