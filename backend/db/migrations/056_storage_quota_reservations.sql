-- Hold personal or organization storage capacity across irreversible network
-- side effects (currently authenticated SMTP submission). Active reservations
-- are included in quota usage and are consumed by the sent-copy transaction.
CREATE TABLE IF NOT EXISTS storage_quota_reservations (
    id              UUID PRIMARY KEY,
    mailbox_id      UUID NOT NULL REFERENCES mailboxes(id) ON DELETE CASCADE,
    user_id         UUID REFERENCES users(id) ON DELETE CASCADE,
    organization_id UUID REFERENCES organizations(id) ON DELETE CASCADE,
    amount_bytes    BIGINT NOT NULL CHECK (amount_bytes >= 0),
    expires_at      TIMESTAMPTZ NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT storage_quota_reservation_single_owner CHECK (
        (user_id IS NOT NULL AND organization_id IS NULL)
        OR (user_id IS NULL AND organization_id IS NOT NULL)
    )
);

CREATE INDEX IF NOT EXISTS idx_storage_quota_reservations_user_active
    ON storage_quota_reservations (user_id, expires_at)
    WHERE organization_id IS NULL;

CREATE INDEX IF NOT EXISTS idx_storage_quota_reservations_org_active
    ON storage_quota_reservations (organization_id, expires_at)
    WHERE organization_id IS NOT NULL;
