-- Normalize the identity key used by the application-wide OAuth advisory lock.
-- Stop rather than guessing if historical rows conflict across case/whitespace
-- variants or point the same provider identity at two different users.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM users
        WHERE external_id IS NOT NULL
          AND btrim(external_id) <> ''
          AND (provider IS NULL OR btrim(provider) = '')
    ) THEN
        RAISE EXCEPTION 'OAuth user has external_id but no provider; resolve before migration 062';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM users
        WHERE external_id IS NOT NULL AND btrim(external_id) <> ''
        GROUP BY lower(btrim(provider)), btrim(external_id)
        HAVING COUNT(*) > 1
    ) THEN
        RAISE EXCEPTION 'duplicate normalized OAuth identities in users; resolve before migration 062';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM oauth_account_bindings
        WHERE btrim(provider) = '' OR btrim(external_id) = ''
    ) THEN
        RAISE EXCEPTION 'OAuth binding has a blank provider or external_id; resolve before migration 062';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM oauth_account_bindings
        GROUP BY lower(btrim(provider)), btrim(external_id)
        HAVING COUNT(*) > 1
    ) THEN
        RAISE EXCEPTION 'duplicate normalized OAuth account bindings; resolve before migration 062';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM oauth_account_bindings
        GROUP BY user_id, lower(btrim(provider))
        HAVING COUNT(*) > 1
    ) THEN
        RAISE EXCEPTION 'one user has duplicate normalized provider bindings; resolve before migration 062';
    END IF;
END
$$;

-- Historical local rows can have a NULL/blank or mixed-case provider even
-- though new rows default to "local". Normalize every unambiguous account so
-- login, recovery-email and identity-label checks all use the same value.
UPDATE users
SET provider = 'local'
WHERE (external_id IS NULL OR btrim(external_id) = '')
  AND (provider IS NULL OR btrim(provider) = '');

UPDATE users
SET provider = lower(btrim(provider)),
    external_id = CASE
        WHEN external_id IS NULL OR btrim(external_id) = '' THEN NULL
        ELSE btrim(external_id)
    END
WHERE provider IS NOT NULL
  AND btrim(provider) <> '';

UPDATE oauth_account_bindings
SET provider = lower(btrim(provider)),
    external_id = btrim(external_id)
WHERE provider <> lower(btrim(provider))
   OR external_id <> btrim(external_id);

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM users u
        JOIN oauth_account_bindings b
          ON lower(btrim(u.provider)) = lower(btrim(b.provider))
         AND btrim(u.external_id) = btrim(b.external_id)
        WHERE u.external_id IS NOT NULL
          AND btrim(u.external_id) <> ''
          AND u.id <> b.user_id
    ) THEN
        RAISE EXCEPTION 'OAuth identity belongs to different users across users and bindings; resolve before migration 062';
    END IF;
END
$$;

CREATE UNIQUE INDEX IF NOT EXISTS idx_users_provider_external_normalized
    ON users (lower(btrim(provider)), btrim(external_id))
    WHERE external_id IS NOT NULL AND btrim(external_id) <> '';

CREATE UNIQUE INDEX IF NOT EXISTS idx_oauth_bindings_provider_external_normalized
    ON oauth_account_bindings (lower(btrim(provider)), btrim(external_id));

ALTER TABLE oauth_account_bindings
    DROP CONSTRAINT IF EXISTS oauth_account_bindings_nonblank_identity;

ALTER TABLE oauth_account_bindings
    ADD CONSTRAINT oauth_account_bindings_nonblank_identity
    CHECK (btrim(provider) <> '' AND btrim(external_id) <> '');
