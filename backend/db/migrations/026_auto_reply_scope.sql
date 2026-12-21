ALTER TABLE auto_replies
    ADD COLUMN IF NOT EXISTS reply_scope VARCHAR(32) DEFAULT 'all';

UPDATE auto_replies
SET reply_scope = 'all'
WHERE reply_scope IS NULL OR reply_scope = '';
