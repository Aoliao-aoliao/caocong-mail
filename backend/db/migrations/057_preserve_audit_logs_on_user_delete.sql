-- Keep security/audit history when an administrator deletes an account.
-- The actor may disappear, but target_id and metadata still identify the
-- audited operation.  SET NULL also lets the user deletion remain atomic.
ALTER TABLE audit_logs
    DROP CONSTRAINT IF EXISTS audit_logs_user_id_fkey;

ALTER TABLE audit_logs
    ADD CONSTRAINT audit_logs_user_id_fkey
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE SET NULL;
