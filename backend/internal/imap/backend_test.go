package imap

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/nodemail/backend/internal/clientproto"
)

type reportedSizeLiteral struct{ size int }

func (l reportedSizeLiteral) Read([]byte) (int, error) { return 0, io.EOF }
func (l reportedSizeLiteral) Len() int                 { return l.size }

func TestCreateMessageRejectsOversizedLiteralBeforeReading(t *testing.T) {
	mailbox := &Mailbox{auth: &clientproto.MailboxAuth{UserID: "quota-boundary"}}
	err := mailbox.CreateMessage(nil, time.Time{}, reportedSizeLiteral{size: maxIMAPAppendSize + 1})
	if err == nil || !strings.Contains(err.Error(), "50 MB") {
		t.Fatalf("CreateMessage() error = %v, want 50 MB limit error", err)
	}
}
