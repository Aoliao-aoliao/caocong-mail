-- Widen label_filter to TEXT so it can store JSON scope (allowedFolders + allowedTags)
ALTER TABLE mailbox_shares ALTER COLUMN label_filter TYPE TEXT;
