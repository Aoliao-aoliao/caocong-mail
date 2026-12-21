package smtp

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// This test exercises the real local-delivery path. It is skipped for normal
// unit runs and enabled against the isolated migrated PostgreSQL test database.
func TestLocalDeliveryExecutesInboundRulesAndUpdatesContacts(t *testing.T) {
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
	username := "rules-" + suffix[:12]
	domainName := suffix + ".example.test"
	address := "inbox@" + domainName
	var userID, domainID, mailboxID, labelID, ruleID string
	if err := db.QueryRow(ctx, `
		INSERT INTO users (username, email, email_verified, provider, quota_storage_mb_override, quota_send_per_day_override)
		VALUES ($1,$2,true,'local',100,100) RETURNING id::text
	`, username, username+"@recovery.example.test").Scan(&userID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, userID)
		_, _ = db.Exec(context.Background(), `DELETE FROM domains WHERE id=$1`, domainID)
	})
	if err := db.QueryRow(ctx, `
		INSERT INTO domains (domain, is_active, allow_registration)
		VALUES ($1,true,false) RETURNING id::text
	`, domainName).Scan(&domainID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `
		INSERT INTO mailboxes (user_id, domain_id, local_part, address)
		VALUES ($1,$2,'inbox',$3) RETURNING id::text
	`, userID, domainID, address).Scan(&mailboxID); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{"INBOX", "Sent", "Drafts", "Junk", "Trash", "Archive"} {
		if _, err := db.Exec(ctx, `INSERT INTO folders (mailbox_id,name) VALUES ($1,$2)`, mailboxID, folder); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.QueryRow(ctx, `
		INSERT INTO labels (user_id,name,color) VALUES ($1,'Important','#ff0000') RETURNING id::text
	`, userID).Scan(&labelID); err != nil {
		t.Fatal(err)
	}
	conditions := fmt.Sprintf(`{"matchType":"all","rules":[{"field":"subject","operator":"contains","value":"quarterly"}]}`)
	actions := fmt.Sprintf(`{"actions":[{"type":"mark_read"},{"type":"mark_flagged"},{"type":"move_to_folder","value":"system:archived"},{"type":"add_tag","value":%q},{"type":"notify"}]}`, labelID)
	if err := db.QueryRow(ctx, `
		INSERT INTO rules (user_id,name,conditions,actions,is_enabled)
		VALUES ($1,'Archive quarterly',$2::jsonb,$3::jsonb,true) RETURNING id::text
	`, userID, conditions, actions).Scan(&ruleID); err != nil {
		t.Fatal(err)
	}

	raw := []byte("From: Sender <sender@example.test>\r\nTo: " + address + "\r\nSubject: Quarterly report\r\nDate: Sat, 06 Sep 2026 08:00:00 +0000\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nReport attached in the portal.\r\n")
	_, delivered, err := DeliverOutbound(ctx, db, "sender@example.test", []string{address}, raw)
	if err != nil {
		t.Fatalf("local delivery: %v", err)
	}
	if len(delivered) != 1 || delivered[0] != address {
		t.Fatalf("delivered recipients = %#v, want %q", delivered, address)
	}
	// Simulate an upstream retry after a lost/partial SMTP result. The stored
	// mail and every rule side effect must remain exactly once.
	_, delivered, err = DeliverOutbound(ctx, db, "sender@example.test", []string{address}, raw)
	if err != nil {
		t.Fatalf("duplicate local delivery: %v", err)
	}
	if len(delivered) != 1 || delivered[0] != address {
		t.Fatalf("duplicate delivered recipients = %#v, want %q", delivered, address)
	}

	var mailID string
	var read, starred, archived, junk, deleted bool
	if err := db.QueryRow(ctx, `
		SELECT id::text,is_read,is_starred,is_archived,is_junk,is_deleted
		FROM mails WHERE mailbox_id=$1 AND subject='Quarterly report'
	`, mailboxID).Scan(&mailID, &read, &starred, &archived, &junk, &deleted); err != nil {
		t.Fatal(err)
	}
	if !read || !starred || !archived || junk || deleted {
		t.Fatalf("rule flags read=%v starred=%v archived=%v junk=%v deleted=%v", read, starred, archived, junk, deleted)
	}
	var labelCount, runCount, notificationCount, contactCount int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM mail_labels WHERE mail_id=$1 AND label_id=$2`, mailID, labelID).Scan(&labelCount); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `SELECT run_count FROM rules WHERE id=$1`, ruleID).Scan(&runCount); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE user_id=$1 AND type='mail_rule'`, userID).Scan(&notificationCount); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `SELECT count(*) FROM contacts WHERE user_id=$1 AND email='sender@example.test' AND type='received'`, userID).Scan(&contactCount); err != nil {
		t.Fatal(err)
	}
	if labelCount != 1 || runCount != 1 || notificationCount != 1 || contactCount != 1 {
		t.Fatalf("effects label=%d runs=%d notifications=%d contacts=%d, want all 1", labelCount, runCount, notificationCount, contactCount)
	}
}
