-- Migration 038: verified email registration, password recovery, and
-- Google/GitHub sign-in.

-- ------------------------------------------------------------------
-- Email ownership
-- ------------------------------------------------------------------
-- Local accounts created from now on must confirm their address before they
-- can log in. Every account that already exists is grandfathered in as
-- verified, otherwise this migration would lock out the whole user base.
ALTER TABLE users ADD COLUMN IF NOT EXISTS email_verified BOOLEAN NOT NULL DEFAULT false;
UPDATE users SET email_verified = true WHERE email_verified = false;

-- One account per confirmed address. Legacy rows were just marked verified, so
-- a pre-existing duplicate would abort the whole migration; skip the index in
-- that case instead and leave the application-level check as the guard.
DO $$
BEGIN
    CREATE UNIQUE INDEX idx_users_verified_email
        ON users (lower(email))
        WHERE email IS NOT NULL AND email <> '' AND email_verified;
EXCEPTION
    WHEN unique_violation THEN
        RAISE WARNING 'idx_users_verified_email not created: duplicate verified emails already exist';
    WHEN duplicate_table THEN
        NULL;
END $$;

-- ------------------------------------------------------------------
-- One-time codes for activation and password reset
-- ------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS auth_email_codes (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    purpose     VARCHAR(32) NOT NULL,             -- 'register' | 'reset'
    email       VARCHAR(255) NOT NULL,            -- always stored lowercased
    user_id     UUID REFERENCES users(id) ON DELETE CASCADE,
    code_hash   TEXT NOT NULL,                    -- never store the code itself
    -- Pending registration (username + bcrypt password hash). The account row
    -- is only created once the code is confirmed, so an unverified signup can
    -- never squat a username or leave a dead user behind.
    payload     JSONB,
    attempts    INTEGER NOT NULL DEFAULT 0,
    consumed_at TIMESTAMPTZ,
    expires_at  TIMESTAMPTZ NOT NULL,
    request_ip  VARCHAR(64),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_auth_email_codes_lookup
    ON auth_email_codes (purpose, email, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_auth_email_codes_expiry
    ON auth_email_codes (expires_at);

-- ------------------------------------------------------------------
-- Settings
-- ------------------------------------------------------------------
INSERT INTO settings (key, value) VALUES
    ('email_verification_enabled', 'true'),
    ('email_code_ttl_minutes', '15'),
    ('email_code_resend_seconds', '60'),
    ('email_code_daily_limit', '10'),
    ('system_mail_from', '""'),
    ('system_mail_from_name', '"草丛 Mail"'),
    ('brand_name', '"草丛 Mail"'),
    ('brand_site_url', '""')
ON CONFLICT (key) DO NOTHING;

-- ------------------------------------------------------------------
-- Google / GitHub providers
-- ------------------------------------------------------------------
-- Seeded disabled with empty credentials: an administrator fills in the client
-- id/secret in the admin console and flips them on.
INSERT INTO oauth_providers (name, display_name, client_id, client_secret, auth_url, token_url, userinfo_url, scopes, is_enabled)
VALUES
    ('google', 'Google', '', '',
     'https://accounts.google.com/o/oauth2/v2/auth',
     'https://oauth2.googleapis.com/token',
     'https://openidconnect.googleapis.com/v1/userinfo',
     'openid email profile', false),
    ('github', 'GitHub', '', '',
     'https://github.com/login/oauth/authorize',
     'https://github.com/login/oauth/access_token',
     'https://api.github.com/user',
     'read:user user:email', false)
ON CONFLICT (name) DO NOTHING;
