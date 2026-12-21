package v1

import (
	"errors"
	"testing"

	"github.com/nodemail/backend/internal/userquota"
)

func TestFinalizePreparedOrganizationMailStorageIsAtomic(t *testing.T) {
	db := newMailboxCreateTestDB(t)

	t.Run("removed draft attachments are credited before the limit check", func(t *testing.T) {
		f := createOrgMailboxQuotaFixture(t, db, 10)
		if _, err := db.Exec(t.Context(), `UPDATE plans SET storage_mb=1 WHERE id=$1`, f.planID); err != nil {
			t.Fatal(err)
		}
		var mailboxID, mailID string
		if err := db.QueryRow(t.Context(), `
			INSERT INTO mailboxes (user_id, domain_id, organization_id, local_part, address)
			VALUES ($1, $2, $3, 'quota', $4)
			RETURNING id::text
		`, f.userID, f.domainID, f.organizationID, "quota-"+f.organizationID+"@example.test").Scan(&mailboxID); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(t.Context(), `
			INSERT INTO mails (mailbox_id, from_addr, subject, size_bytes, is_draft)
			VALUES ($1, 'draft@example.test', 'replace attachment', $2, true)
			RETURNING id::text
		`, mailboxID, 500*1024).Scan(&mailID); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(t.Context(), `
			INSERT INTO attachments (mail_id, filename, size_bytes, storage_path)
			VALUES ($1, 'old.bin', $2, '')
		`, mailID, 400*1024); err != nil {
			t.Fatal(err)
		}

		h := NewMailHandler(db)
		if err := h.finalizePreparedMailStorage(t.Context(), f.userID, mailID, 700*1024, []string{}); err != nil {
			t.Fatalf("finalizePreparedMailStorage() error = %v", err)
		}
		var size int64
		var attachmentCount int
		if err := db.QueryRow(t.Context(), `SELECT size_bytes FROM mails WHERE id=$1`, mailID).Scan(&size); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(t.Context(), `SELECT COUNT(*) FROM attachments WHERE mail_id=$1`, mailID).Scan(&attachmentCount); err != nil {
			t.Fatal(err)
		}
		if size != 700*1024 || attachmentCount != 0 {
			t.Fatalf("stored size=%d attachments=%d, want %d/0", size, attachmentCount, 700*1024)
		}
	})

	t.Run("quota rejection leaves the draft and attachments unchanged", func(t *testing.T) {
		f := createOrgMailboxQuotaFixture(t, db, 10)
		if _, err := db.Exec(t.Context(), `UPDATE plans SET storage_mb=1 WHERE id=$1`, f.planID); err != nil {
			t.Fatal(err)
		}
		var mailboxID, mailID, attachmentID string
		if err := db.QueryRow(t.Context(), `
			INSERT INTO mailboxes (user_id, domain_id, organization_id, local_part, address)
			VALUES ($1, $2, $3, 'quota', $4)
			RETURNING id::text
		`, f.userID, f.domainID, f.organizationID, "quota-"+f.organizationID+"@example.test").Scan(&mailboxID); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(t.Context(), `
			INSERT INTO mails (mailbox_id, from_addr, subject, size_bytes, is_draft)
			VALUES ($1, 'draft@example.test', 'quota rejection', $2, true)
			RETURNING id::text
		`, mailboxID, 800*1024).Scan(&mailID); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(t.Context(), `
			INSERT INTO attachments (mail_id, filename, size_bytes, storage_path)
			VALUES ($1, 'keep.bin', $2, '')
			RETURNING id::text
		`, mailID, 200*1024).Scan(&attachmentID); err != nil {
			t.Fatal(err)
		}

		h := NewMailHandler(db)
		err := h.finalizePreparedMailStorage(t.Context(), f.userID, mailID, 900*1024, []string{attachmentID})
		if !errors.Is(err, userquota.ErrStorageQuotaExceeded) {
			t.Fatalf("error = %v, want ErrStorageQuotaExceeded", err)
		}
		var size int64
		var attachmentCount int
		if err := db.QueryRow(t.Context(), `SELECT size_bytes FROM mails WHERE id=$1`, mailID).Scan(&size); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(t.Context(), `SELECT COUNT(*) FROM attachments WHERE mail_id=$1`, mailID).Scan(&attachmentCount); err != nil {
			t.Fatal(err)
		}
		if size != 800*1024 || attachmentCount != 1 {
			t.Fatalf("stored size=%d attachments=%d, want %d/1", size, attachmentCount, 800*1024)
		}
	})

	t.Run("pending organization attachment is linked and charged atomically", func(t *testing.T) {
		f := createOrgMailboxQuotaFixture(t, db, 10)
		if _, err := db.Exec(t.Context(), `UPDATE plans SET storage_mb=1 WHERE id=$1`, f.planID); err != nil {
			t.Fatal(err)
		}
		var mailboxID, mailID, attachmentID string
		if err := db.QueryRow(t.Context(), `
			INSERT INTO mailboxes (user_id, domain_id, organization_id, local_part, address)
			VALUES ($1, $2, $3, 'quota', $4)
			RETURNING id::text
		`, f.userID, f.domainID, f.organizationID, "quota-"+f.organizationID+"@example.test").Scan(&mailboxID); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(t.Context(), `
			INSERT INTO mails (mailbox_id, from_addr, subject, size_bytes, is_draft)
			VALUES ($1, 'draft@example.test', 'pending attachment', $2, true)
			RETURNING id::text
		`, mailboxID, 100*1024).Scan(&mailID); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(t.Context(), `
			INSERT INTO attachments (mail_id, uploaded_by_user_id, filename, size_bytes, storage_path)
			VALUES (NULL, $1, 'pending.bin', $2, '')
			RETURNING id::text
		`, f.userID, 700*1024).Scan(&attachmentID); err != nil {
			t.Fatal(err)
		}

		h := NewMailHandler(db)
		if err := h.finalizePreparedMailStorage(t.Context(), f.userID, mailID, 300*1024, []string{attachmentID}); err != nil {
			t.Fatalf("finalizePreparedMailStorage() error = %v", err)
		}
		var linkedMailID string
		if err := db.QueryRow(t.Context(), `SELECT mail_id::text FROM attachments WHERE id=$1`, attachmentID).Scan(&linkedMailID); err != nil {
			t.Fatal(err)
		}
		if linkedMailID != mailID {
			t.Fatalf("attachment linked mail = %s, want %s", linkedMailID, mailID)
		}
	})

	t.Run("pending organization attachment stays pending when combined write exceeds quota", func(t *testing.T) {
		f := createOrgMailboxQuotaFixture(t, db, 10)
		if _, err := db.Exec(t.Context(), `UPDATE plans SET storage_mb=1 WHERE id=$1`, f.planID); err != nil {
			t.Fatal(err)
		}
		var mailboxID, mailID, attachmentID string
		if err := db.QueryRow(t.Context(), `
			INSERT INTO mailboxes (user_id, domain_id, organization_id, local_part, address)
			VALUES ($1, $2, $3, 'quota', $4)
			RETURNING id::text
		`, f.userID, f.domainID, f.organizationID, "quota-"+f.organizationID+"@example.test").Scan(&mailboxID); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(t.Context(), `
			INSERT INTO mails (mailbox_id, from_addr, subject, size_bytes, is_draft)
			VALUES ($1, 'draft@example.test', 'pending quota rejection', $2, true)
			RETURNING id::text
		`, mailboxID, 100*1024).Scan(&mailID); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(t.Context(), `
			INSERT INTO attachments (mail_id, uploaded_by_user_id, filename, size_bytes, storage_path)
			VALUES (NULL, $1, 'too-large.bin', $2, '')
			RETURNING id::text
		`, f.userID, 800*1024).Scan(&attachmentID); err != nil {
			t.Fatal(err)
		}

		h := NewMailHandler(db)
		err := h.finalizePreparedMailStorage(t.Context(), f.userID, mailID, 300*1024, []string{attachmentID})
		if !errors.Is(err, userquota.ErrStorageQuotaExceeded) {
			t.Fatalf("error = %v, want ErrStorageQuotaExceeded", err)
		}
		var size int64
		var linkedMailID *string
		if err := db.QueryRow(t.Context(), `SELECT size_bytes FROM mails WHERE id=$1`, mailID).Scan(&size); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(t.Context(), `SELECT mail_id::text FROM attachments WHERE id=$1`, attachmentID).Scan(&linkedMailID); err != nil {
			t.Fatal(err)
		}
		if size != 100*1024 || linkedMailID != nil {
			t.Fatalf("stored size=%d linked_mail=%v, want %d/<nil>", size, linkedMailID, 100*1024)
		}
	})
}
