-- Free / Pro / Business 三档套餐：
--   * plans 增加 scope（personal|business）与人民币价格
--   * subscriptions / orders 支持个人订阅（org_id 可空、新增 user_id）
--   * orders 支持多币种（能量 / 人民币）与多支付渠道
--   * organizations 增加自定义品牌（名称、Logo、主色）
--   * 新增易支付 / BEpusdt 网关设置项

ALTER TABLE plans ADD COLUMN IF NOT EXISTS scope VARCHAR(16) NOT NULL DEFAULT 'business';
ALTER TABLE plans ADD COLUMN IF NOT EXISTS price_cny_cents INTEGER NOT NULL DEFAULT 0;
ALTER TABLE plans ADD COLUMN IF NOT EXISTS description TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_plans_scope ON plans(scope, sort_order);

ALTER TABLE subscriptions ADD COLUMN IF NOT EXISTS user_id UUID REFERENCES users(id) ON DELETE CASCADE;
ALTER TABLE subscriptions ALTER COLUMN org_id DROP NOT NULL;
CREATE INDEX IF NOT EXISTS idx_subscriptions_user ON subscriptions(user_id);
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'subscriptions_owner_check') THEN
        ALTER TABLE subscriptions
            ADD CONSTRAINT subscriptions_owner_check CHECK (org_id IS NOT NULL OR user_id IS NOT NULL);
    END IF;
END
$$;

ALTER TABLE orders ADD COLUMN IF NOT EXISTS user_id UUID REFERENCES users(id) ON DELETE CASCADE;
ALTER TABLE orders ALTER COLUMN org_id DROP NOT NULL;
ALTER TABLE orders ALTER COLUMN amount_points SET DEFAULT 0;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS currency VARCHAR(8) NOT NULL DEFAULT 'points';
ALTER TABLE orders ADD COLUMN IF NOT EXISTS amount_cents INTEGER NOT NULL DEFAULT 0;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS provider VARCHAR(24) NOT NULL DEFAULT 'nodeloc';
CREATE INDEX IF NOT EXISTS idx_orders_user ON orders(user_id);
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'orders_owner_check') THEN
        ALTER TABLE orders
            ADD CONSTRAINT orders_owner_check CHECK (org_id IS NOT NULL OR user_id IS NOT NULL);
    END IF;
END
$$;

ALTER TABLE organizations ADD COLUMN IF NOT EXISTS brand_name VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE organizations ADD COLUMN IF NOT EXISTS brand_primary_color VARCHAR(32) NOT NULL DEFAULT '';
ALTER TABLE organizations ADD COLUMN IF NOT EXISTS logo_key TEXT NOT NULL DEFAULT '';
ALTER TABLE organizations ADD COLUMN IF NOT EXISTS logo_content_type VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE organizations ADD COLUMN IF NOT EXISTS logo_updated_at TIMESTAMPTZ;

INSERT INTO settings (key, value) VALUES
    ('epay_enabled', 'false'),
    ('epay_api_url', '""'),
    ('epay_pid', '""'),
    ('epay_key', '""'),
    ('epay_pay_types', '"alipay,wxpay"'),
    ('bepusdt_enabled', 'false'),
    ('bepusdt_api_url', '""'),
    ('bepusdt_token', '""'),
    ('brand_logo_url', '""'),
    ('org_branding_enabled', 'true')
ON CONFLICT (key) DO NOTHING;

-- 默认个人专业套餐：价格与配额均可在后台「套餐管理」修改。
INSERT INTO plans (name, scope, description, price_points, price_cny_cents, period_days,
                   max_domains, max_mailboxes, storage_mb, send_per_day, is_active, sort_order)
SELECT '个人专业 Pro', 'personal', '更多邮箱地址、更大存储与更高发信配额', 9999, 9900, 365,
       0, 100, 10240, 500, true, 10
WHERE NOT EXISTS (SELECT 1 FROM plans WHERE scope = 'personal');
