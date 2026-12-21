-- Keep virtual folders mutually exclusive for existing data.
-- Deleted mail must not continue appearing in Sent/Starred/Archive/Junk/Snoozed.
UPDATE mails
SET
    is_sent = false,
    is_starred = false,
    is_archived = false,
    is_junk = false,
    snoozed_until = NULL
WHERE COALESCE(is_deleted, false) = true
  AND COALESCE(is_draft, false) = false;

-- Drafts are permanently deleted from Drafts, not moved to Trash.
-- If an old draft was marked deleted, restore it to Drafts visibility.
UPDATE mails
SET
    is_deleted = false,
    deleted_from = NULL
WHERE COALESCE(is_draft, false) = true
  AND COALESCE(is_deleted, false) = true;

-- Archived/Junk mail should not also be Sent/Starred.
UPDATE mails
SET
    is_sent = false,
    is_starred = false
WHERE (COALESCE(is_archived, false) = true OR COALESCE(is_junk, false) = true)
  AND COALESCE(is_draft, false) = false
  AND COALESCE(is_deleted, false) = false;
