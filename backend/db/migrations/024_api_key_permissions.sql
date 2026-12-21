ALTER TABLE api_keys
    ADD COLUMN IF NOT EXISTS scopes TEXT DEFAULT '[]',
    ADD COLUMN IF NOT EXISTS is_active BOOLEAN DEFAULT true,
    ADD COLUMN IF NOT EXISTS total_requests BIGINT DEFAULT 0,
    ADD COLUMN IF NOT EXISTS last_used_ip TEXT;

UPDATE api_keys
SET
    scopes = COALESCE(NULLIF(scopes, ''), '[]'),
    is_active = COALESCE(is_active, true),
    total_requests = COALESCE(total_requests, 0)
WHERE scopes IS NULL
   OR scopes = ''
   OR is_active IS NULL
   OR total_requests IS NULL;
