-- 公告投放范围从「单个组织 or 全站」扩展为三选一：
--   all      —— 所有用户
--   personal —— 仅非企业用户（不属于任何企业的用户）
--   orgs     —— 指定企业（可多选，走 announcement_orgs 关联表）
--
-- 原来的 announcements.org_id 只能存一个组织，这里改成关联表后删除该列。

ALTER TABLE announcements ADD COLUMN IF NOT EXISTS audience VARCHAR(16) NOT NULL DEFAULT 'all';

CREATE TABLE IF NOT EXISTS announcement_orgs (
    announcement_id UUID NOT NULL REFERENCES announcements(id) ON DELETE CASCADE,
    org_id          UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    PRIMARY KEY (announcement_id, org_id)
);
CREATE INDEX IF NOT EXISTS idx_announcement_orgs_org ON announcement_orgs(org_id);

-- 迁移旧的单组织投放。整块用 org_id 是否还存在来守卫，迁移可重复执行。
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_name = 'announcements' AND column_name = 'org_id'
    ) THEN
        INSERT INTO announcement_orgs (announcement_id, org_id)
        SELECT id, org_id FROM announcements WHERE org_id IS NOT NULL
        ON CONFLICT DO NOTHING;

        UPDATE announcements SET audience = 'orgs' WHERE org_id IS NOT NULL;

        DROP INDEX IF EXISTS idx_announcements_org;
        ALTER TABLE announcements DROP COLUMN org_id;
    END IF;
END $$;

ALTER TABLE announcements DROP CONSTRAINT IF EXISTS announcements_audience_check;
ALTER TABLE announcements ADD CONSTRAINT announcements_audience_check
    CHECK (audience IN ('all', 'personal', 'orgs'));
