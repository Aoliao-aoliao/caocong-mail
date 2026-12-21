-- Migration 015: OAuth account bindings for linking third-party providers to existing local accounts

CREATE TABLE IF NOT EXISTS oauth_account_bindings (
    id                    UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id               UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider              VARCHAR(64) NOT NULL,
    external_id           VARCHAR(255) NOT NULL,
    external_account_name VARCHAR(255),
    external_display_name VARCHAR(255),
    external_level_code   VARCHAR(32),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (provider, external_id),
    UNIQUE (user_id, provider)
);

CREATE INDEX IF NOT EXISTS idx_oauth_bindings_user ON oauth_account_bindings(user_id);
