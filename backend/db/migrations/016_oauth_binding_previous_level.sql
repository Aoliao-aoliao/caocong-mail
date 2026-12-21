-- Migration 016: Preserve local level before binding third-party account

ALTER TABLE oauth_account_bindings
    ADD COLUMN IF NOT EXISTS previous_level INTEGER;
