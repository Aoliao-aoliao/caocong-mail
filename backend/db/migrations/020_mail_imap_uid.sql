-- 给 mails 表加上 imap_uid 列,用 per-mailbox 单调递增方式分配
ALTER TABLE mails ADD COLUMN IF NOT EXISTS imap_uid BIGINT;

-- Backfill 已有邮件:每个邮箱内按 received_at 排序赋 1,2,3...
WITH numbered AS (
    SELECT id, ROW_NUMBER() OVER (PARTITION BY mailbox_id ORDER BY received_at, id) AS rn
    FROM mails
    WHERE imap_uid IS NULL
)
UPDATE mails m
SET imap_uid = numbered.rn
FROM numbered
WHERE m.id = numbered.id;

CREATE INDEX IF NOT EXISTS idx_mails_mailbox_imap_uid ON mails(mailbox_id, imap_uid);
