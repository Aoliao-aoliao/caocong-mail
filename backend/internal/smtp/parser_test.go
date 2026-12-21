package smtp

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestParseMessageNestedRelatedWithInlineImage(t *testing.T) {
	raw := strings.Join([]string{
		"From: Sender <sender@example.net>",
		"To: admin@example.com",
		"Subject: admin@example.com",
		"Content-Type: multipart/related; boundary=\"rel\"",
		"MIME-Version: 1.0",
		"",
		"--rel",
		"Content-Type: multipart/alternative; boundary=\"alt\"",
		"",
		"--alt",
		"Content-Type: text/plain; charset=utf-8",
		"Content-Transfer-Encoding: quoted-printable",
		"",
		"admin@example.com",
		"",
		"=E6=B5=8B=E8=AF=95=E5=93=88=E5=93=88=E5=93=88=E5=93=88",
		"--alt",
		"Content-Type: text/html; charset=utf-8",
		"Content-Transfer-Encoding: quoted-printable",
		"",
		"<html><body><p>admin@example.com</p><img src=3D\"cid:image001.png\"><p>=E6=B5=8B=E8=AF=95=E5=93=88=E5=93=88=E5=93=88=E5=93=88</p></body></html>",
		"--alt--",
		"--rel",
		"Content-Type: image/png; name=\"nav.png\"",
		"Content-Disposition: inline; filename=\"nav.png\"",
		"Content-Transfer-Encoding: base64",
		"Content-ID: <image001.png>",
		"",
		"aGVsbG8=",
		"--rel--",
		"",
	}, "\r\n")

	msg, err := ParseMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseMessage returned error: %v", err)
	}
	if msg.Subject != "admin@example.com" {
		t.Fatalf("subject = %q", msg.Subject)
	}
	if !strings.Contains(msg.BodyText, "测试哈哈哈哈") {
		t.Fatalf("body text not decoded: %q", msg.BodyText)
	}
	if !strings.Contains(msg.BodyHTML, "测试哈哈哈哈") {
		t.Fatalf("body html not decoded: %q", msg.BodyHTML)
	}
	if len(msg.Attachments) != 1 {
		t.Fatalf("attachments = %d", len(msg.Attachments))
	}
	if msg.Attachments[0].Filename != "nav.png" {
		t.Fatalf("attachment filename = %q", msg.Attachments[0].Filename)
	}
	if !msg.Attachments[0].Inline {
		t.Fatalf("expected inline attachment")
	}
	if string(msg.Attachments[0].Data) != "hello" {
		t.Fatalf("attachment data = %q", string(msg.Attachments[0].Data))
	}
	// Without this the <img src="cid:image001.png"> above has nothing to
	// resolve against and the image cannot be shown in the body.
	if msg.Attachments[0].ContentID != "image001.png" {
		t.Fatalf("attachment content id = %q, want %q", msg.Attachments[0].ContentID, "image001.png")
	}
}

// Gmail sends embedded images as disposition=attachment parts that still carry
// a Content-ID, so that branch of the parser has to keep the ID too.
func TestParseMessageAttachmentDispositionKeepsContentID(t *testing.T) {
	raw := strings.Join([]string{
		"From: someone <someone@example.com>",
		"To: admin@example.com",
		"Subject: embedded screenshot",
		"Content-Type: multipart/related; boundary=\"rel\"",
		"MIME-Version: 1.0",
		"",
		"--rel",
		"Content-Type: text/html; charset=utf-8",
		"",
		"<div><img src=\"cid:ii_msip0tet0\" alt=\"image.png\"></div>",
		"--rel",
		"Content-Type: image/png; name=\"image.png\"",
		"Content-Disposition: attachment; filename=\"image.png\"",
		"Content-Transfer-Encoding: base64",
		"Content-ID: <ii_msip0tet0>",
		"",
		"aGVsbG8=",
		"--rel--",
		"",
	}, "\r\n")

	msg, err := ParseMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseMessage returned error: %v", err)
	}
	if len(msg.Attachments) != 1 {
		t.Fatalf("attachments = %d, want 1", len(msg.Attachments))
	}
	if got := msg.Attachments[0].ContentID; got != "ii_msip0tet0" {
		t.Fatalf("attachment content id = %q, want %q", got, "ii_msip0tet0")
	}
}

func TestParseMessageTextAttachmentWithFilename(t *testing.T) {
	raw := strings.Join([]string{
		"From: Sender <sender@example.net>",
		"To: admin@example.com",
		"Subject: text attachment",
		"Content-Type: multipart/mixed; boundary=\"mix\"",
		"MIME-Version: 1.0",
		"",
		"--mix",
		"Content-Type: text/plain; charset=utf-8",
		"",
		"message body",
		"--mix",
		"Content-Type: text/plain; name=\"note.txt\"",
		"Content-Disposition: attachment; filename=\"note.txt\"",
		"Content-Transfer-Encoding: base64",
		"",
		"YXR0YWNobWVudCBib2R5",
		"--mix--",
		"",
	}, "\r\n")

	msg, err := ParseMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseMessage returned error: %v", err)
	}
	if msg.BodyText != "message body" {
		t.Fatalf("body text = %q", msg.BodyText)
	}
	if len(msg.Attachments) != 1 {
		t.Fatalf("attachments = %d", len(msg.Attachments))
	}
	if msg.Attachments[0].Filename != "note.txt" {
		t.Fatalf("attachment filename = %q", msg.Attachments[0].Filename)
	}
	if msg.Attachments[0].Inline {
		t.Fatalf("expected regular attachment")
	}
	if string(msg.Attachments[0].Data) != "attachment body" {
		t.Fatalf("attachment data = %q", string(msg.Attachments[0].Data))
	}
}

func TestParseMessageNestedAlternativeThenTextAttachment(t *testing.T) {
	raw := strings.Join([]string{
		"From: Sender <sender@example.net>",
		"To: admin@example.com",
		"Subject: nested attachment",
		"MIME-Version: 1.0",
		"Content-Type: multipart/mixed; boundary=\"mix\"",
		"",
		"--mix",
		"Content-Type: multipart/alternative; boundary=\"alt\"",
		"",
		"--alt",
		"Content-Type: text/plain; charset=gb18030",
		"Content-Transfer-Encoding: base64",
		"",
		"suLK1MrH1eLKx9bQ",
		"--alt",
		"Content-Type: text/html; charset=utf-8",
		"Content-Transfer-Encoding: quoted-printable",
		"",
		"<p>html body</p>",
		"--alt--",
		"--mix",
		"Content-Type: text/plain; name=\"note.txt\"",
		"Content-Disposition: attachment; filename=\"note.txt\"",
		"Content-Transfer-Encoding: base64",
		"",
		"YXR0YWNobWVudCBib2R5",
		"--mix--",
		"",
	}, "\r\n")

	msg, err := ParseMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseMessage returned error: %v", err)
	}
	if msg.BodyText == "" {
		t.Fatalf("body text is empty")
	}
	if msg.BodyHTML == "" {
		t.Fatalf("body html is empty")
	}
	if len(msg.Attachments) != 1 {
		t.Fatalf("attachments = %d", len(msg.Attachments))
	}
	if msg.Attachments[0].Filename != "note.txt" {
		t.Fatalf("attachment filename = %q", msg.Attachments[0].Filename)
	}
}

func TestParseMessageMalformedQuotedPrintableDoesNotHideLaterAttachment(t *testing.T) {
	raw := strings.Join([]string{
		"From: Sender <sender@example.net>",
		"To: admin@example.com",
		"Subject: malformed qp",
		"MIME-Version: 1.0",
		"Content-Type: multipart/mixed; boundary=\"mix\"",
		"",
		"--mix",
		"Content-Type: multipart/alternative; boundary=\"alt\"",
		"",
		"--alt",
		"Content-Type: text/plain; charset=utf-8",
		"",
		"message body",
		"--alt",
		"Content-Type: text/html; charset=utf-8",
		"Content-Transfer-Encoding: quoted-printable",
		"",
		"<p>测试HTML正文</p>",
		"--alt--",
		"--mix",
		"Content-Type: text/plain; name=\"note.txt\"",
		"Content-Disposition: attachment; filename=\"note.txt\"",
		"Content-Transfer-Encoding: base64",
		"",
		"YXR0YWNobWVudCBib2R5",
		"--mix--",
		"",
	}, "\r\n")

	msg, err := ParseMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseMessage returned error: %v", err)
	}
	if len(msg.Attachments) != 1 {
		t.Fatalf("attachments = %d", len(msg.Attachments))
	}
}

func TestParseMessageUnquotedTextAttachmentFilename(t *testing.T) {
	raw := strings.Join([]string{
		"From: Sender <sender@example.net>",
		"To: admin@example.com",
		"Subject: unquoted filename",
		"MIME-Version: 1.0",
		"Content-Type: multipart/mixed; boundary=\"mix\"",
		"",
		"--mix",
		"Content-Type: text/plain; charset=utf-8",
		"",
		"message body",
		"--mix",
		"Content-Type: text/plain; name=note.txt",
		"Content-Disposition: attachment; filename=note.txt",
		"Content-Transfer-Encoding: base64",
		"",
		"YXR0YWNobWVudCBib2R5",
		"--mix--",
		"",
	}, "\r\n")

	msg, err := ParseMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseMessage returned error: %v", err)
	}
	if len(msg.Attachments) != 1 {
		t.Fatalf("attachments = %d", len(msg.Attachments))
	}
}

func TestParseMessageSanitizesInvalidUTF8Text(t *testing.T) {
	raw := "From: sender@example.com\r\n" +
		"To: admin@example.com\r\n" +
		"Subject: invalid utf8\r\n" +
		"Content-Type: text/plain\r\n" +
		"\r\n" +
		string([]byte{'h', 'i', ' ', 0xb2})

	msg, err := ParseMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseMessage returned error: %v", err)
	}
	if strings.ContainsRune(msg.BodyText, rune(0xb2)) {
		t.Fatalf("body contains raw invalid byte: %q", msg.BodyText)
	}
	if !strings.Contains(msg.BodyText, "\uFFFD") {
		t.Fatalf("body was not sanitized: %q", msg.BodyText)
	}
}

func TestParseMessageBase64UTF8Text(t *testing.T) {
	body := "这是一封用于测试 Telegram 正文摘要的邮件，里面有中文内容和一个附件。"
	raw := strings.Join([]string{
		"From: sender@example.com",
		"To: admin@example.com",
		"Subject: base64 utf8",
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=utf-8",
		"Content-Transfer-Encoding: base64",
		"",
		base64.StdEncoding.EncodeToString([]byte(body)),
		"",
	}, "\r\n")

	msg, err := ParseMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseMessage returned error: %v", err)
	}
	if msg.BodyText != body {
		t.Fatalf("body text = %q", msg.BodyText)
	}
}

func TestSanitizeStringReplacesInvalidUTF8(t *testing.T) {
	got := sanitizeString(string([]byte{'s', 'u', 'b', ' ', 0xb2}))
	if strings.ContainsRune(got, rune(0xb2)) {
		t.Fatalf("string contains raw invalid byte: %q", got)
	}
	if !strings.Contains(got, "\uFFFD") {
		t.Fatalf("string was not sanitized: %q", got)
	}
}
