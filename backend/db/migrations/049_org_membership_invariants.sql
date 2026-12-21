-- Keep organization membership rows aligned with the canonical owner stored
-- on organizations, and prevent duplicate members created with case variants.

INSERT INTO org_members (org_id, user_id, nodeloc_username, role, status, activated_at)
SELECT o.id, o.owner_user_id, u.username, 'owner', 'active', NOW()
FROM organizations o
JOIN users u ON u.id = o.owner_user_id
ON CONFLICT (org_id, nodeloc_username) DO UPDATE
SET user_id = EXCLUDED.user_id,
    role = 'owner',
    status = 'active',
    activated_at = COALESCE(org_members.activated_at, NOW());

UPDATE org_members m
SET role = 'admin'
FROM organizations o
WHERE m.org_id = o.id
  AND m.role = 'owner'
  AND m.user_id IS DISTINCT FROM o.owner_user_id;

UPDATE org_members m
SET role = 'owner', status = 'active', activated_at = COALESCE(m.activated_at, NOW())
FROM organizations o
WHERE m.org_id = o.id AND m.user_id = o.owner_user_id;

-- Historical data used a case-sensitive unique constraint. Keep the strongest
-- active membership and discard duplicate rows before adding canonical indexes.
WITH ranked AS (
    SELECT id,
           ROW_NUMBER() OVER (
               PARTITION BY org_id, lower(nodeloc_username)
               ORDER BY CASE role WHEN 'owner' THEN 0 WHEN 'admin' THEN 1 ELSE 2 END,
                        CASE status WHEN 'active' THEN 0 WHEN 'invited' THEN 1 ELSE 2 END,
                        invited_at, id
           ) AS rn
    FROM org_members
)
DELETE FROM org_members m USING ranked r WHERE m.id = r.id AND r.rn > 1;

WITH ranked AS (
    SELECT id,
           ROW_NUMBER() OVER (
               PARTITION BY org_id, user_id
               ORDER BY CASE role WHEN 'owner' THEN 0 WHEN 'admin' THEN 1 ELSE 2 END,
                        CASE status WHEN 'active' THEN 0 WHEN 'invited' THEN 1 ELSE 2 END,
                        invited_at, id
           ) AS rn
    FROM org_members
    WHERE user_id IS NOT NULL
)
DELETE FROM org_members m USING ranked r WHERE m.id = r.id AND r.rn > 1;

CREATE UNIQUE INDEX IF NOT EXISTS uq_org_members_username_ci
    ON org_members (org_id, lower(nodeloc_username));
CREATE UNIQUE INDEX IF NOT EXISTS uq_org_members_user
    ON org_members (org_id, user_id) WHERE user_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_org_members_single_owner
    ON org_members (org_id) WHERE role = 'owner';
