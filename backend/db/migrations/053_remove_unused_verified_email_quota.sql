-- Recovery email binding has no configurable count limit. Remove the legacy
-- display-only setting so the admin settings API no longer exposes a control
-- that has no corresponding runtime enforcement.
DELETE FROM settings WHERE key = 'default_quota_verified_emails';
