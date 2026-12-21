ALTER TABLE attachments
ADD COLUMN IF NOT EXISTS uploaded_by_user_id UUID REFERENCES users(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_attachments_uploaded_by_user
ON attachments(uploaded_by_user_id);
