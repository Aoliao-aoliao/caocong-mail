INSERT INTO settings (key, value) VALUES
    ('attachment_storage_driver', '"local"'),
    ('attachment_s3_endpoint', '""'),
    ('attachment_s3_region', '""'),
    ('attachment_s3_bucket', '""'),
    ('attachment_s3_prefix', '"attachments"'),
    ('attachment_retention_days', '0')
ON CONFLICT (key) DO NOTHING;
