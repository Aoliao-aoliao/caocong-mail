ALTER TABLE users
    ADD COLUMN IF NOT EXISTS is_active BOOLEAN DEFAULT true;

UPDATE users SET is_active = true WHERE is_active IS NULL;
