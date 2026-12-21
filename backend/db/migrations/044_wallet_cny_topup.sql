-- Migration 044: cash-funded energy top-ups (易支付/BEpusdt) reuse the orders
-- table and payment pipeline already used for plan purchases, so they show up
-- in the user's order history for free. kind distinguishes a plan purchase
-- from a wallet top-up; plan_id is null for the latter.
ALTER TABLE orders ALTER COLUMN plan_id DROP NOT NULL;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS kind VARCHAR(16) NOT NULL DEFAULT 'plan'; -- plan|wallet_topup
