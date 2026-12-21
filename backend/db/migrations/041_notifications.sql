-- 通知中心：把原来「settings 里的单条站点公告 + 右下角悬浮卡片」换成
--   * announcements —— 可增删的多条公告，草稿/发布两态，可按组织投放
--   * notifications —— 每用户的个人通知（邮箱转让、套餐到期）
--
-- 公告刻意不给每个用户复制一行，而是「一条全局记录 + 每用户已读回执」：
-- 公告行数与用户规模无关，且新注册用户也能看到历史公告。

CREATE TABLE IF NOT EXISTS announcements (
    id           UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    title        VARCHAR(200) NOT NULL,
    body         TEXT NOT NULL DEFAULT '',
    -- NULL = 全站可见；指定组织时只有该组织的在职成员可见
    org_id       UUID REFERENCES organizations(id) ON DELETE CASCADE,
    is_published BOOLEAN NOT NULL DEFAULT false,
    published_at TIMESTAMPTZ,
    created_by   UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_announcements_feed ON announcements(is_published, published_at DESC);
CREATE INDEX IF NOT EXISTS idx_announcements_org ON announcements(org_id);

CREATE TABLE IF NOT EXISTS announcement_reads (
    announcement_id UUID NOT NULL REFERENCES announcements(id) ON DELETE CASCADE,
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    read_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (announcement_id, user_id)
);

CREATE TABLE IF NOT EXISTS notifications (
    id         UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    type       VARCHAR(32) NOT NULL,                 -- mailbox_transfer | subscription
    title      VARCHAR(200) NOT NULL,
    body       TEXT NOT NULL DEFAULT '',
    link       VARCHAR(200) NOT NULL DEFAULT '',     -- 应用内跳转路由
    -- 幂等键：每小时的生命周期任务重复执行时不会重复推送同一条提醒
    dedupe_key VARCHAR(200),
    read_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_notifications_user ON notifications(user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_notifications_unread ON notifications(user_id) WHERE read_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_notifications_dedupe
    ON notifications(user_id, dedupe_key) WHERE dedupe_key IS NOT NULL;

-- 把原有的单条站点公告迁成第一条公告。仅在公告表还是空的时候执行，
-- 迁移重复运行不会产生重复公告。
INSERT INTO announcements (title, body, is_published, published_at)
SELECT '系统公告', value #>> '{}', true, NOW()
FROM settings
WHERE key = 'site_announcement'
  AND COALESCE(value #>> '{}', '') <> ''
  AND NOT EXISTS (SELECT 1 FROM announcements);

DELETE FROM settings WHERE key = 'site_announcement';
