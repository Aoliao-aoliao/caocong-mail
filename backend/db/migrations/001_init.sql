-- CaoCong Mail Database Schema
-- Migration 001: Initial Schema

CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS "pg_trgm"; -- For full-text search

-- ============================================================
-- USERS
-- ============================================================
CREATE TABLE users (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    username    VARCHAR(64) NOT NULL UNIQUE,
    email       VARCHAR(255),
    -- Pluggable OAuth: store external provider user ID
    external_id VARCHAR(255),        -- e.g. NodeSeek UID, GitHub ID, etc.
    provider    VARCHAR(64) DEFAULT 'local', -- 'local', 'nodeseek', 'github', etc.
    -- Local auth
    password_hash TEXT,
    -- TOTP 2FA
    totp_secret TEXT,
    totp_enabled BOOLEAN DEFAULT false,
    -- Profile
    timezone    VARCHAR(64) DEFAULT 'Asia/Shanghai',
    level       INTEGER DEFAULT 0,   -- 0=free, 1=pro, etc.
    is_admin    BOOLEAN DEFAULT false,
    -- Quota overrides (null = use level defaults)
    quota_mailboxes_override   INTEGER,
    quota_send_per_day_override INTEGER,
    quota_storage_mb_override  INTEGER,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_users_external ON users(provider, external_id);
CREATE INDEX idx_users_username ON users(username);

-- ============================================================
-- OAUTH PROVIDERS config (pluggable)
-- ============================================================
CREATE TABLE oauth_providers (
    id            UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    name          VARCHAR(64) NOT NULL UNIQUE, -- 'nodeseek', 'github', 'google'
    display_name  VARCHAR(128),
    client_id     TEXT,
    client_secret TEXT,
    auth_url      TEXT,
    token_url     TEXT,
    userinfo_url  TEXT,
    scopes        TEXT,
    is_enabled    BOOLEAN DEFAULT true,
    created_at    TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- SESSIONS / REFRESH TOKENS
-- ============================================================
CREATE TABLE sessions (
    id           UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    refresh_token_hash TEXT NOT NULL,
    user_agent   TEXT,
    ip_addr      INET,
    last_used_at TIMESTAMPTZ DEFAULT NOW(),
    expires_at   TIMESTAMPTZ NOT NULL,
    created_at   TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_sessions_user ON sessions(user_id);

-- ============================================================
-- DOMAINS
-- ============================================================
CREATE TABLE domains (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    domain      VARCHAR(255) NOT NULL UNIQUE,
    mx_host     VARCHAR(255),
    is_active   BOOLEAN DEFAULT true,
    is_catchall BOOLEAN DEFAULT false,
    created_at  TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- MAILBOXES
-- ============================================================
CREATE TABLE mailboxes (
    id           UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    domain_id    UUID REFERENCES domains(id),
    local_part   VARCHAR(255) NOT NULL,  -- part before @
    address      VARCHAR(512) NOT NULL UNIQUE,
    display_name VARCHAR(255),
    is_catchall  BOOLEAN DEFAULT false,
    is_archived  BOOLEAN DEFAULT false,
    quota_mb     INTEGER DEFAULT 60,
    password_hash TEXT,  -- mailbox-level password (for IMAP/SMTP)
    forward_to   VARCHAR(512),
    forward_keep_copy BOOLEAN DEFAULT true,
    created_at   TIMESTAMPTZ DEFAULT NOW(),
    updated_at   TIMESTAMPTZ DEFAULT NOW()
);



CREATE UNIQUE INDEX idx_mailboxes_address ON mailboxes(address);
CREATE INDEX idx_mailboxes_user ON mailboxes(user_id);

-- ============================================================
-- APP PASSWORDS (for IMAP/SMTP third-party clients)
-- ============================================================
CREATE TABLE app_passwords (
    id           UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    mailbox_id   UUID NOT NULL REFERENCES mailboxes(id) ON DELETE CASCADE,
    name         VARCHAR(128) NOT NULL,
    password_hash TEXT NOT NULL,
    last_used_at TIMESTAMPTZ,
    created_at   TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- FOLDERS (IMAP-compatible)
-- ============================================================
CREATE TABLE folders (
    id         UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    mailbox_id UUID NOT NULL REFERENCES mailboxes(id) ON DELETE CASCADE,
    name       VARCHAR(255) NOT NULL,
    parent_id  UUID REFERENCES folders(id),
    uid_validity BIGINT DEFAULT 1,
    uid_next   BIGINT DEFAULT 1,
    UNIQUE(mailbox_id, name)
);

-- Default IMAP folders
-- INBOX, Sent, Drafts, Junk, Trash, Archive

-- ============================================================
-- LABELS / TAGS
-- ============================================================
CREATE TABLE labels (
    id         UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name       VARCHAR(128) NOT NULL,
    color      VARCHAR(16) DEFAULT '#3b82f6',
    created_at TIMESTAMPTZ DEFAULT NOW(),
    UNIQUE(user_id, name)
);

-- ============================================================
-- MAILS
-- ============================================================
CREATE TABLE mails (
    id           UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    mailbox_id   UUID NOT NULL REFERENCES mailboxes(id) ON DELETE CASCADE,
    folder_id    UUID REFERENCES folders(id),
    uid          BIGINT,
    message_id   TEXT,
    -- Addresses
    from_addr    TEXT NOT NULL,
    from_name    TEXT,
    to_addrs     TEXT[] NOT NULL DEFAULT '{}',
    cc_addrs     TEXT[] DEFAULT '{}',
    bcc_addrs    TEXT[] DEFAULT '{}',
    reply_to     TEXT,
    -- Content
    subject      TEXT DEFAULT '',
    body_text    TEXT,
    body_html    TEXT,
    -- Metadata
    size_bytes   BIGINT DEFAULT 0,
    has_attachment BOOLEAN DEFAULT false,
    -- Flags
    is_read      BOOLEAN DEFAULT false,
    is_starred   BOOLEAN DEFAULT false,
    is_deleted   BOOLEAN DEFAULT false,
    is_draft     BOOLEAN DEFAULT false,
    is_sent      BOOLEAN DEFAULT false,
    is_junk      BOOLEAN DEFAULT false,
    is_archived  BOOLEAN DEFAULT false,
    -- Pending cleanup
    cleanup_at   TIMESTAMPTZ,   -- scheduled for cleanup
    keep_forever BOOLEAN DEFAULT false,
    snoozed_until TIMESTAMPTZ,
    -- Threading
    thread_id    UUID,
    in_reply_to  TEXT,
    "references" TEXT[],
    -- Timestamps
    received_at  TIMESTAMPTZ DEFAULT NOW(),
    sent_at      TIMESTAMPTZ,
    created_at   TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_mails_mailbox ON mails(mailbox_id);
CREATE INDEX idx_mails_folder ON mails(folder_id);
CREATE INDEX idx_mails_received ON mails(mailbox_id, received_at DESC);
CREATE INDEX idx_mails_thread ON mails(thread_id);
CREATE INDEX idx_mails_search ON mails USING GIN(to_tsvector('simple', coalesce(subject,'') || ' ' || coalesce(from_addr,'') || ' ' || coalesce(body_text,'')));

-- ============================================================
-- MAIL LABELS (many-to-many)
-- ============================================================
CREATE TABLE mail_labels (
    mail_id  UUID REFERENCES mails(id) ON DELETE CASCADE,
    label_id UUID REFERENCES labels(id) ON DELETE CASCADE,
    PRIMARY KEY (mail_id, label_id)
);

-- ============================================================
-- ATTACHMENTS
-- ============================================================
CREATE TABLE attachments (
    id           UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    mail_id      UUID REFERENCES mails(id) ON DELETE CASCADE,
    filename     TEXT NOT NULL,
    content_type TEXT,
    size_bytes   BIGINT DEFAULT 0,
    storage_path TEXT,  -- file path or object storage key
    is_inline    BOOLEAN DEFAULT false,
    content_id   TEXT,
    created_at   TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- CONTACTS
-- ============================================================
CREATE TABLE contacts (
    id         UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name       VARCHAR(255),
    email      VARCHAR(512) NOT NULL,
    type       VARCHAR(32) DEFAULT 'manual', -- 'manual', 'auto', 'linked'
    is_blocked BOOLEAN DEFAULT false,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    UNIQUE(user_id, email)
);

CREATE INDEX idx_contacts_user ON contacts(user_id);

-- ============================================================
-- RULES ENGINE
-- ============================================================
CREATE TABLE rules (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    mailbox_id  UUID REFERENCES mailboxes(id) ON DELETE CASCADE, -- null = all mailboxes
    name        VARCHAR(255) NOT NULL,
    description TEXT,
    priority    INTEGER DEFAULT 0,
    conditions  JSONB NOT NULL DEFAULT '{"logic":"AND","conditions":[]}',
    actions     JSONB NOT NULL DEFAULT '{"actions":[]}',
    is_enabled  BOOLEAN DEFAULT true,
    run_count   BIGINT DEFAULT 0,
    last_run_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_rules_user ON rules(user_id);

-- ============================================================
-- SEND CHANNELS (pluggable outbound SMTP)
-- ============================================================
CREATE TABLE send_channels (
    id           UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    name         VARCHAR(128) NOT NULL,
    host         VARCHAR(255) NOT NULL,
    port         INTEGER DEFAULT 587,
    username     VARCHAR(255),
    password     TEXT,
    from_domain  VARCHAR(255),
    priority     INTEGER DEFAULT 0,
    hourly_limit INTEGER DEFAULT 100,
    hourly_sent  INTEGER DEFAULT 0,
    hour_reset_at TIMESTAMPTZ DEFAULT NOW(),
    is_enabled   BOOLEAN DEFAULT true,
    failure_count INTEGER DEFAULT 0,
    disabled_at  TIMESTAMPTZ,
    created_at   TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- SEND LOG
-- ============================================================
CREATE TABLE send_logs (
    id           UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    mail_id      UUID REFERENCES mails(id),
    channel_id   UUID REFERENCES send_channels(id),
    from_addr    TEXT,
    to_addr      TEXT,
    status       VARCHAR(32),  -- 'sent', 'failed', 'retrying'
    message      TEXT,
    attempt      INTEGER DEFAULT 1,
    created_at   TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- MAILBOX SHARING
-- ============================================================
CREATE TABLE mailbox_shares (
    id                  UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    mailbox_id          UUID NOT NULL REFERENCES mailboxes(id) ON DELETE CASCADE,
    shared_with_user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    permission          VARCHAR(32) DEFAULT 'read', -- 'read', 'write', 'admin'
    label_filter        VARCHAR(128),  -- null = all labels
    created_at          TIMESTAMPTZ DEFAULT NOW(),
    UNIQUE(mailbox_id, shared_with_user_id)
);

-- ============================================================
-- MAILBOX TRANSFERS
-- ============================================================
CREATE TABLE mailbox_transfers (
    id           UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    mailbox_id   UUID NOT NULL REFERENCES mailboxes(id),
    from_user_id UUID NOT NULL REFERENCES users(id),
    to_user_id   UUID NOT NULL REFERENCES users(id),
    status       VARCHAR(32) DEFAULT 'pending', -- 'pending', 'accepted', 'cancelled'
    note         TEXT,
    keep_mails   BOOLEAN DEFAULT true,
    created_at   TIMESTAMPTZ DEFAULT NOW(),
    completed_at TIMESTAMPTZ
);

-- ============================================================
-- NOTIFICATION SETTINGS
-- ============================================================
CREATE TABLE notification_settings (
    id                  UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id             UUID NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    telegram_chat_id    TEXT,
    telegram_enabled    BOOLEAN DEFAULT false,
    telegram_bot_token  TEXT,
    webpush_enabled     BOOLEAN DEFAULT false,
    webpush_subscription JSONB,
    aggregation_enabled BOOLEAN DEFAULT false,
    aggregation_minutes INTEGER DEFAULT 5,
    ai_analysis_enabled BOOLEAN DEFAULT false,
    dnd_enabled         BOOLEAN DEFAULT false,
    dnd_start           TIME,
    dnd_end             TIME,
    updated_at          TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- SIGNATURES
-- ============================================================
CREATE TABLE signatures (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name        VARCHAR(128) NOT NULL,
    content     TEXT,
    is_html     BOOLEAN DEFAULT false,
    is_default  BOOLEAN DEFAULT false,
    created_at  TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- AUTO REPLY
-- ============================================================
CREATE TABLE auto_replies (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    mailbox_id  UUID NOT NULL UNIQUE REFERENCES mailboxes(id) ON DELETE CASCADE,
    is_enabled  BOOLEAN DEFAULT false,
    reply_scope VARCHAR(32) DEFAULT 'all',
    subject     VARCHAR(255),
    content     TEXT,
    start_at    TIMESTAMPTZ,
    end_at      TIMESTAMPTZ,
    reply_once  BOOLEAN DEFAULT true,
    updated_at  TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- BLOCKED MAILS (intercepted)
-- ============================================================
CREATE TABLE blocked_mails (
    id           UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    mailbox_id   UUID NOT NULL REFERENCES mailboxes(id) ON DELETE CASCADE,
    from_addr    TEXT,
    subject      TEXT,
    reason       VARCHAR(64),  -- 'spam', 'phishing', 'rule', 'blacklist'
    risk_level   VARCHAR(32) DEFAULT 'medium',
    raw_headers  TEXT,
    received_at  TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- BLOCKLIST / ALLOWLIST
-- ============================================================
CREATE TABLE mail_acl (
    id         UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    mailbox_id UUID REFERENCES mailboxes(id) ON DELETE CASCADE,
    type       VARCHAR(16) NOT NULL, -- 'block', 'allow'
    pattern    TEXT NOT NULL,        -- email or domain
    created_at TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- API KEYS
-- ============================================================
CREATE TABLE api_keys (
    id           UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name         VARCHAR(128),
    key_hash     TEXT NOT NULL,
    key_prefix   VARCHAR(16),
    last_used_at TIMESTAMPTZ,
    expires_at   TIMESTAMPTZ,
    created_at   TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_api_keys_prefix ON api_keys(key_prefix);

-- ============================================================
-- IMAGE BEDS (图床)
-- ============================================================
CREATE TABLE image_beds (
    id         UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id    UUID NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    provider   VARCHAR(64) DEFAULT 'nodeimage', -- 'nodeimage', 's3', 'cloudflare_r2'
    api_key    TEXT,
    api_url    TEXT,
    is_enabled BOOLEAN DEFAULT false,
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- TICKETS (feedback)
-- ============================================================
CREATE TABLE tickets (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id     UUID NOT NULL REFERENCES users(id),
    type        VARCHAR(64) DEFAULT 'bug', -- 'bug', 'feature', 'account', 'other'
    title       VARCHAR(255) NOT NULL,
    content     TEXT,
    status      VARCHAR(32) DEFAULT 'open', -- 'open', 'processing', 'pending', 'resolved', 'closed'
    admin_reply TEXT,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- AUDIT LOG
-- ============================================================
CREATE TABLE audit_logs (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id     UUID REFERENCES users(id),
    action      VARCHAR(128) NOT NULL,
    target_type VARCHAR(64),
    target_id   UUID,
    metadata    JSONB,
    ip_addr     INET,
    user_agent  TEXT,
    created_at  TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_audit_user ON audit_logs(user_id, created_at DESC);

-- ============================================================
-- SYSTEM SETTINGS
-- ============================================================
CREATE TABLE settings (
    key   VARCHAR(255) PRIMARY KEY,
    value JSONB,
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

-- Default settings
INSERT INTO settings (key, value) VALUES
    ('registration_enabled', 'true'),
    ('default_quota_storage_mb', '60'),
    ('default_quota_mailboxes', '25'),
    ('default_quota_send_per_day', '50'),
    ('imap_rate_limit_per_minute', '200'),
    ('pop3_rate_limit_per_minute', '150'),
    ('mailbox_cooldown_threshold', '25'),
    ('cleanup_days', '180'),
    ('mail_server_hostname', '"mail.example.com"');
