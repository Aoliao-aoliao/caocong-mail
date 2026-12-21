-- Redis is only an acceleration layer for session revocation. Keep the
-- authoritative boundary on the user row so password changes and forced
-- logout remain effective across Redis loss, restarts and failover.
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS token_valid_after TIMESTAMPTZ NOT NULL DEFAULT to_timestamp(0);
