-- A subscription or order belongs to exactly one billing owner. Migration 039
-- only required at least one owner. Resolve known legacy double-owner rows from
-- the plan/order semantics, and stop on anything ambiguous instead of silently
-- assigning money or entitlements to the wrong owner.
UPDATE subscriptions s
SET org_id = NULL
FROM plans p
WHERE s.plan_id = p.id
  AND s.org_id IS NOT NULL
  AND s.user_id IS NOT NULL
  AND p.scope = 'personal';

UPDATE subscriptions s
SET user_id = NULL
FROM plans p
WHERE s.plan_id = p.id
  AND s.org_id IS NOT NULL
  AND s.user_id IS NOT NULL
  AND p.scope = 'business';

UPDATE orders
SET org_id = NULL
WHERE org_id IS NOT NULL
  AND user_id IS NOT NULL
  AND kind = 'wallet_topup';

UPDATE orders o
SET org_id = NULL
FROM plans p
WHERE o.plan_id = p.id
  AND o.org_id IS NOT NULL
  AND o.user_id IS NOT NULL
  AND o.kind = 'plan'
  AND p.scope = 'personal';

UPDATE orders o
SET user_id = NULL
FROM plans p
WHERE o.plan_id = p.id
  AND o.org_id IS NOT NULL
  AND o.user_id IS NOT NULL
  AND o.kind = 'plan'
  AND p.scope = 'business';

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM subscriptions WHERE org_id IS NOT NULL AND user_id IS NOT NULL) THEN
        RAISE EXCEPTION 'ambiguous subscription owner remains; resolve before migration 058';
    END IF;
    IF EXISTS (SELECT 1 FROM orders WHERE org_id IS NOT NULL AND user_id IS NOT NULL) THEN
        RAISE EXCEPTION 'ambiguous order owner remains; resolve before migration 058';
    END IF;
END
$$;

ALTER TABLE subscriptions
    DROP CONSTRAINT IF EXISTS subscriptions_owner_check;

ALTER TABLE subscriptions
    ADD CONSTRAINT subscriptions_owner_check
    CHECK ((org_id IS NULL) <> (user_id IS NULL));

ALTER TABLE orders
    DROP CONSTRAINT IF EXISTS orders_owner_check;

ALTER TABLE orders
    ADD CONSTRAINT orders_owner_check
    CHECK ((org_id IS NULL) <> (user_id IS NULL));
