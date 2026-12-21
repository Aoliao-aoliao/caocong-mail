-- Migration 002: Add email authentication fields (SPF/DKIM/DMARC)
-- These are parsed from incoming mail headers (Authentication-Results)
-- and stored along with each received message.

ALTER TABLE mails
    ADD COLUMN IF NOT EXISTS spf_pass   BOOLEAN,      -- NULL = not checked / header missing
    ADD COLUMN IF NOT EXISTS dkim_pass  BOOLEAN,
    ADD COLUMN IF NOT EXISTS dmarc_pass BOOLEAN,
    ADD COLUMN IF NOT EXISTS auth_results TEXT;        -- raw Authentication-Results header for debugging
