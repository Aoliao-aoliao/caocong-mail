-- Migration 029: per-organization send channels (relays).
-- organization_id NULL = platform/global channel (used for system & shared-domain
-- mailboxes). A non-NULL value scopes the channel to one organization.
ALTER TABLE send_channels
    ADD COLUMN IF NOT EXISTS organization_id UUID REFERENCES organizations(id) ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS idx_send_channels_org ON send_channels(organization_id);
