UPDATE settings
SET value = to_jsonb(COALESCE(NULLIF(trim(both '"' FROM value #>> '{}'), ''), '0')::int)
WHERE key IN (
  'cleanup_days',
  'default_quota_storage_mb',
  'default_quota_mailboxes',
  'default_quota_send_per_day',
  'imap_rate_limit_per_minute',
  'pop3_rate_limit_per_minute',
  'mailbox_cooldown_threshold'
);

UPDATE settings
SET value = to_jsonb(trim(both '"' FROM value #>> '{}'))
WHERE key IN (
  'default_domain',
  'mail_server_hostname',
  'site_announcement',
  'tls_cert_pem',
  'tls_cert_key'
);
