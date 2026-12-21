package clientproto

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCopyMessagesAppliesDestinationFolderState(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	suffix := uuid.NewString()
	var userID, domainID, mailboxID, sourceID string
	if err := db.QueryRow(ctx, `
		INSERT INTO users (username, provider, quota_storage_mb_override)
		VALUES ($1, 'local', 100) RETURNING id::text
	`, "imap-copy-"+suffix[:12]).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, userID)
		_, _ = db.Exec(context.Background(), `DELETE FROM domains WHERE id=$1`, domainID)
	})
	if err := db.QueryRow(ctx, `
		INSERT INTO domains (domain, is_active)
		VALUES ($1, true) RETURNING id::text
	`, suffix+".example.test").Scan(&domainID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `
		INSERT INTO mailboxes (user_id, domain_id, local_part, address)
		VALUES ($1,$2,'copy',$3) RETURNING id::text
	`, userID, domainID, "copy@"+suffix+".example.test").Scan(&mailboxID); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"INBOX", "Sent", "Drafts", "Junk", "Trash", "Archive", "Custom"} {
		if _, err := db.Exec(ctx, `INSERT INTO folders (mailbox_id, name) VALUES ($1,$2)`, mailboxID, name); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.QueryRow(ctx, `
		INSERT INTO mails
			(mailbox_id, from_addr, subject, size_bytes, is_read, is_starred, is_sent)
		VALUES ($1,'sender@example.test','copy-state',128,true,true,true)
		RETURNING id::text
	`, mailboxID).Scan(&sourceID); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		folder                               string
		draft, sent, junk, archived, deleted bool
	}{
		{folder: "INBOX"},
		{folder: "Sent", sent: true},
		{folder: "Drafts", draft: true},
		{folder: "Junk", junk: true},
		{folder: "Archive", archived: true},
		{folder: "Trash", deleted: true},
		{folder: "Custom"},
	}
	for _, test := range tests {
		t.Run(test.folder, func(t *testing.T) {
			if err := CopyMessages(ctx, db, mailboxID, []string{sourceID}, test.folder); err != nil {
				t.Fatal(err)
			}
			var read, starred, draft, sent, junk, archived, deleted bool
			if err := db.QueryRow(ctx, `
				SELECT is_read, is_starred, is_draft, is_sent, is_junk, is_archived, is_deleted
				FROM mails WHERE mailbox_id=$1 AND subject='copy-state'
				ORDER BY created_at DESC, id DESC LIMIT 1
			`, mailboxID).Scan(&read, &starred, &draft, &sent, &junk, &archived, &deleted); err != nil {
				t.Fatal(err)
			}
			if !read || !starred {
				t.Fatalf("IMAP flags were not preserved: read=%v starred=%v", read, starred)
			}
			if draft != test.draft || sent != test.sent || junk != test.junk || archived != test.archived || deleted != test.deleted {
				t.Fatalf("folder flags draft=%v sent=%v junk=%v archived=%v deleted=%v", draft, sent, junk, archived, deleted)
			}
		})
	}

	var duplicateSourceID string
	if err := db.QueryRow(ctx, `
		INSERT INTO mails (mailbox_id, from_addr, subject, size_bytes)
		VALUES ($1, 'sender@example.test', 'copy-duplicate', 128)
		RETURNING id::text
	`, mailboxID).Scan(&duplicateSourceID); err != nil {
		t.Fatal(err)
	}
	if err := CopyMessages(ctx, db, mailboxID, []string{duplicateSourceID, duplicateSourceID}, "INBOX"); err != nil {
		t.Fatal(err)
	}
	var duplicateCount int
	if err := db.QueryRow(ctx, `SELECT COUNT(*) FROM mails WHERE mailbox_id=$1 AND subject='copy-duplicate'`, mailboxID).Scan(&duplicateCount); err != nil {
		t.Fatal(err)
	}
	if duplicateCount != 2 {
		t.Fatalf("duplicate source IDs created %d total rows, want source plus one copy", duplicateCount)
	}
}
