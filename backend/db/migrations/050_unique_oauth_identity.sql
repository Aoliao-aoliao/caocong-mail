-- A provider identity may own only one standalone user account. OAuth binding
-- rows already enforce this invariant; the users table needs the same guard so
-- concurrent first-login callbacks cannot create duplicate accounts.
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_provider_external_unique
    ON users (lower(provider), external_id)
    WHERE external_id IS NOT NULL AND btrim(external_id) <> '';
