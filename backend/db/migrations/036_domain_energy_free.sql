-- Migration 036: per-domain exemption from send energy charging.
-- energy_free: mailboxes on this domain send without spending wallet energy,
-- even when the admin setting email_cost_points > 0.

ALTER TABLE domains
    ADD COLUMN IF NOT EXISTS energy_free BOOLEAN NOT NULL DEFAULT false;
