-- Migration 047: count network-level delivery failures separately.
-- A dead MX (expired mail hosting, blackholed port 25) never returns an SMTP
-- verdict, so it never incremented failure_count and was never suppressed —
-- the submitting client retried forever. Network failures now get their own
-- counter and first-seen timestamp; suppression requires both a high count
-- and a long failure span so a brief outage can never suppress a valid
-- mailbox (see RecordNetworkFailure).

ALTER TABLE send_suppressions
    ADD COLUMN IF NOT EXISTS network_failures INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS first_network_failure_at TIMESTAMPTZ;
