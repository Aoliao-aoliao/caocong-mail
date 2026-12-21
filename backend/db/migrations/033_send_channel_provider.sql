-- Identify the UI/provider preset. Every provider currently delivers through
-- its authenticated SMTP relay (including Resend and SendFlare).
ALTER TABLE send_channels
    ADD COLUMN IF NOT EXISTS provider VARCHAR(32) NOT NULL DEFAULT 'smtp';
