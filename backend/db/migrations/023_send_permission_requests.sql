-- Temporary outbound send permission requests for domains that are disabled for sending.

ALTER TABLE domains
    ADD COLUMN IF NOT EXISTS send_disabled BOOLEAN DEFAULT false;

CREATE TABLE IF NOT EXISTS send_permission_requests (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    mailbox_id UUID NOT NULL REFERENCES mailboxes(id) ON DELETE CASCADE,
    domain_id UUID NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    reason TEXT NOT NULL,
    duration_hours INTEGER NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'pending',
    auto_approved BOOLEAN DEFAULT false,
    requested_until TIMESTAMPTZ NOT NULL,
    approved_until TIMESTAMPTZ,
    decided_by UUID REFERENCES users(id),
    decided_at TIMESTAMPTZ,
    decision_note TEXT,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW(),
    CONSTRAINT send_permission_status_check CHECK (status IN ('pending', 'approved', 'rejected', 'expired')),
    CONSTRAINT send_permission_duration_check CHECK (duration_hours > 0 AND duration_hours <= 168)
);

CREATE INDEX IF NOT EXISTS idx_send_permission_requests_user
    ON send_permission_requests(user_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_send_permission_requests_mailbox_active
    ON send_permission_requests(mailbox_id, status, approved_until);

CREATE INDEX IF NOT EXISTS idx_send_permission_requests_status
    ON send_permission_requests(status, created_at DESC);
