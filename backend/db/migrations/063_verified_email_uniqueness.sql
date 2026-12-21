-- Migration 063: make verified recovery-email ownership a database invariant.
-- Migration 038 deliberately skipped its index when legacy duplicates existed.
-- The current registration, recovery-email binding and OAuth linking flows rely
-- on the unique index to close their check-then-insert race, so fail the
-- deployment rather than silently running without that protection.

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM users
        WHERE email_verified
          AND email IS NOT NULL
          AND btrim(email) <> ''
        GROUP BY lower(btrim(email))
        HAVING COUNT(*) > 1
    ) THEN
        RAISE EXCEPTION 'duplicate normalized verified recovery emails exist; resolve before migration 063';
    END IF;
END
$$;

-- Normalize legacy values so equality checks, password recovery and the index
-- all use the same canonical representation as new writes.
UPDATE users
SET email = lower(btrim(email)),
    updated_at = NOW()
WHERE email IS NOT NULL
  AND email <> lower(btrim(email));

-- Recreate the legacy index name so existing unique-violation handling keeps
-- working while strengthening the indexed expression against whitespace.
DROP INDEX IF EXISTS idx_users_verified_email;

CREATE UNIQUE INDEX idx_users_verified_email
    ON users (lower(btrim(email)))
    WHERE email_verified
      AND email IS NOT NULL
      AND btrim(email) <> '';
