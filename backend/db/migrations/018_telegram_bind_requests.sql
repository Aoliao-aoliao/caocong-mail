CREATE TABLE IF NOT EXISTS telegram_bind_requests (
    token       TEXT PRIMARY KEY,
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at  TIMESTAMPTZ NOT NULL,
    used_at     TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_telegram_bind_requests_user_id
    ON telegram_bind_requests(user_id);

CREATE INDEX IF NOT EXISTS idx_telegram_bind_requests_expires_at
    ON telegram_bind_requests(expires_at);
