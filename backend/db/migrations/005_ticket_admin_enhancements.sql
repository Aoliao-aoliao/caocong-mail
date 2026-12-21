ALTER TABLE tickets
  ADD COLUMN IF NOT EXISTS priority VARCHAR(16) DEFAULT 'normal';

ALTER TABLE tickets
  ADD COLUMN IF NOT EXISTS internal_note TEXT;

UPDATE tickets
SET priority = 'normal'
WHERE priority IS NULL OR priority = '';
