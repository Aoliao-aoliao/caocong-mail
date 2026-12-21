package imap

import (
	"bufio"
	"bytes"
	"io"
	"mime"
	"strings"
	"time"

	"github.com/emersion/go-imap"
	"github.com/emersion/go-imap/backend/backendutil"
	"github.com/emersion/go-message"
	"github.com/emersion/go-message/textproto"
	"github.com/nodemail/backend/internal/clientproto"
)

type memoryMessage struct {
	uid     uint32
	date    time.Time
	size    uint32
	flags   []string
	body    []byte
	mailMsg *clientproto.MailMessage
}

func (m *memoryMessage) entity() (*message.Entity, error) {
	return message.Read(bytes.NewReader(m.body))
}

func (m *memoryMessage) headerAndBody() (textproto.Header, io.Reader, error) {
	body := bufio.NewReader(bytes.NewReader(m.body))
	hdr, err := textproto.ReadHeader(body)
	return hdr, body, err
}

// buildBodyStructureFromMsg constructs an IMAP BodyStructure directly from
// database fields, avoiding a MIME roundtrip that fails for certain messages
// (e.g. those with message/rfc822 attachments encoded as base64).
func buildBodyStructureFromMsg(msg *clientproto.MailMessage, extended bool) *imap.BodyStructure {
	params := map[string]string{"charset": "utf-8"}

	// BodyTextLen/BodyHTMLLen carry the OCTET length (bytes) of the stored
	// bodies, populated even in header-only mode. Fall back to len() of the
	// loaded strings (also bytes) when the lengths weren't selected.
	textLen := msg.BodyTextLen
	if textLen == 0 && len(msg.BodyText) > 0 {
		textLen = len(msg.BodyText)
	}
	htmlLen := msg.BodyHTMLLen
	if htmlLen == 0 && len(msg.BodyHTML) > 0 {
		htmlLen = len(msg.BodyHTML)
	}

	// Determine content-type of each attachment for the structure
	attParts := make([]*imap.BodyStructure, 0, len(msg.Attachments))
	for _, att := range msg.Attachments {
		ct := att.ContentType
		if ct == "" {
			ct = mime.TypeByExtension(strings.ToLower("." + strings.TrimPrefix(strings.ToLower(att.Filename), ".")))
		}
		if ct == "" {
			ct = "application/octet-stream"
		}
		parts := strings.SplitN(ct, "/", 2)
		mimeType, mimeSubType := "application", "octet-stream"
		if len(parts) == 2 {
			mimeType = strings.ToLower(parts[0])
			mimeSubType = strings.ToLower(strings.SplitN(parts[1], ";", 2)[0])
		}
		attParts = append(attParts, &imap.BodyStructure{
			MIMEType:    mimeType,
			MIMESubType: mimeSubType,
			Encoding:    "base64",
			Size:        uint32(att.SizeBytes),
		})
	}

	// Build the text/HTML alternative part.
	// Must mirror buildRawMessageWithStore exactly. Branch on the body LENGTHS
	// (htmlLen/textLen), NOT on the BodyHTML/BodyText strings: when a client
	// fetches BODYSTRUCTURE on its own (no body section), the message is loaded
	// header-only and the body strings are empty while the lengths are still
	// populated. Using the strings here produced a structure that omitted the
	// HTML part, so the advertised tree disagreed with the bytes actually
	// served for BODY[...] — leaving iPhone Mail stuck "loading" the body.
	var textBody *imap.BodyStructure
	if htmlLen > 0 {
		htmlPart := &imap.BodyStructure{
			MIMEType: "text", MIMESubType: "html",
			Params: params, Encoding: "8bit",
			Size: uint32(htmlLen),
		}
		altParts := []*imap.BodyStructure{}
		if textLen > 0 {
			textPart := &imap.BodyStructure{
				MIMEType: "text", MIMESubType: "plain",
				Params: params, Encoding: "8bit",
				Size: uint32(textLen),
			}
			altParts = append(altParts, textPart)
		}
		altParts = append(altParts, htmlPart)
		textBody = &imap.BodyStructure{
			MIMEType: "multipart", MIMESubType: "alternative",
			Parts: altParts,
		}
	} else {
		textBody = &imap.BodyStructure{
			MIMEType: "text", MIMESubType: "plain",
			Params: params, Encoding: "8bit",
			Size: uint32(textLen),
		}
	}

	if len(attParts) == 0 && htmlLen == 0 {
		return textBody
	}

	allParts := append([]*imap.BodyStructure{textBody}, attParts...)
	return &imap.BodyStructure{
		MIMEType:    "multipart",
		MIMESubType: "mixed",
		Parts:       allParts,
	}
}

func (m *memoryMessage) Fetch(seqNum uint32, items []imap.FetchItem) *imap.Message {
	fetched := imap.NewMessage(seqNum, items)
	for _, item := range items {
		switch item {
		case imap.FetchEnvelope:
			if m.mailMsg != nil {
				fetched.Envelope = buildEnvelopeFromMsg(m.mailMsg)
			} else {
				hdr, _, _ := m.headerAndBody()
				env, _ := backendutil.FetchEnvelope(hdr)
				if env == nil {
					env = &imap.Envelope{}
				}
				fetched.Envelope = env
			}
		case imap.FetchBody, imap.FetchBodyStructure:
			if m.mailMsg != nil {
				// Build BodyStructure directly from DB fields — avoids go-message
				// failing to parse messages with base64-encoded rfc822 sub-messages.
				fetched.BodyStructure = buildBodyStructureFromMsg(m.mailMsg, item == imap.FetchBodyStructure)
			} else {
				hdr, body, _ := m.headerAndBody()
				bs, _ := backendutil.FetchBodyStructure(hdr, body, item == imap.FetchBodyStructure)
				if bs == nil {
					bs = &imap.BodyStructure{MIMEType: "text", MIMESubType: "plain"}
				}
				fetched.BodyStructure = bs
			}
		case imap.FetchFlags:
			fetched.Flags = m.flags
		case imap.FetchInternalDate:
			fetched.InternalDate = m.date
		case imap.FetchRFC822Size:
			// Use len(body) if raw was built (accurate), otherwise fall back to DB size.
			if len(m.body) > 0 {
				fetched.Size = uint32(len(m.body))
			} else {
				fetched.Size = m.size
			}
		case imap.FetchUid:
			fetched.Uid = m.uid
		default:
			section, err := imap.ParseBodySectionName(item)
			if err != nil {
				break
			}
			var l imap.Literal
			// Serve text/plain and text/html leaf parts straight from the stored
			// bytes. The transmitted octet count then equals the size advertised
			// in BODYSTRUCTURE (both derived from the same stored value). Routing
			// these through go-message instead rewrites lone \n as \r\n, inflating
			// the byte count so it disagreed with BODYSTRUCTURE — which made iPhone
			// Mail re-fetch the body repeatedly (~a minute) before rendering.
			if direct, ok := m.directBodySection(section); ok {
				l = bytes.NewReader(direct)
			} else {
				body := bufio.NewReader(bytes.NewReader(m.body))
				hdr, herr := textproto.ReadHeader(body)
				if herr == nil {
					l, _ = backendutil.FetchBodySection(hdr, body, section)
				}
				// If backendutil returns nil (e.g. parse error), fall back to raw
				// body for whole-message requests (BODY[], RFC822, RFC822.TEXT).
				if l == nil && len(section.Path) == 0 && section.Specifier == imap.EntireSpecifier {
					l = bytes.NewReader(m.body)
				}
			}
			if l != nil {
				if fetched.Body == nil {
					fetched.Body = map[*imap.BodySectionName]imap.Literal{}
				}
				fetched.Body[section] = l
			}
		}
	}
	return fetched
}

// directBodySection returns the exact stored bytes for a text/plain or
// text/html leaf body part (e.g. BODY[1.2]). Serving the stored value verbatim
// keeps the transmitted octet count equal to the size advertised in
// BODYSTRUCTURE — both come from the same stored bytes — which a go-message
// round-trip would break by normalizing line endings. The part-path layout
// here MUST mirror buildBodyStructureFromMsg.
//
// Only invoked while a body section is being served, i.e. with the full message
// loaded, so BodyText/BodyHTML are populated.
func (m *memoryMessage) directBodySection(sec *imap.BodySectionName) ([]byte, bool) {
	msg := m.mailMsg
	if msg == nil {
		return nil, false
	}
	// Handle only whole-part content requests (BODY[path]); leave HEADER, MIME,
	// TEXT specifiers and the whole-message request (empty path) to go-message.
	if sec.Specifier != imap.EntireSpecifier || len(sec.Path) == 0 {
		return nil, false
	}

	hasText := len(msg.BodyText) > 0
	hasHTML := len(msg.BodyHTML) > 0

	var textPath, htmlPath []int
	if hasHTML {
		if hasText {
			textPath, htmlPath = []int{1, 1}, []int{1, 2}
		} else {
			htmlPath = []int{1, 1}
		}
	} else {
		textPath = []int{1}
	}

	var data []byte
	switch {
	case hasText && pathsEqual(sec.Path, textPath):
		data = []byte(msg.BodyText)
	case hasHTML && pathsEqual(sec.Path, htmlPath):
		data = []byte(msg.BodyHTML)
	default:
		return nil, false
	}

	// Honour a partial range BODY[...]<offset.count>.
	if len(sec.Partial) == 2 {
		off, cnt := sec.Partial[0], sec.Partial[1]
		if off < 0 || off >= len(data) {
			return []byte{}, true
		}
		end := off + cnt
		if cnt < 0 || end > len(data) {
			end = len(data)
		}
		data = data[off:end]
	}
	return data, true
}

func pathsEqual(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (m *memoryMessage) Match(seqNum uint32, c *imap.SearchCriteria) (bool, error) {
	e, _ := m.entity()
	return backendutil.Match(e, seqNum, m.uid, m.date, m.flags, c)
}

// buildEnvelopeFromMsg constructs an IMAP Envelope directly from DB fields,
// avoiding header parsing of the raw message body.
func buildEnvelopeFromMsg(msg *clientproto.MailMessage) *imap.Envelope {
	env := &imap.Envelope{
		Date:      msg.ReceivedAt,
		Subject:   msg.Subject,
		MessageId: msg.MessageID,
	}
	if msg.FromAddr != "" {
		env.From = []*imap.Address{parseIMAPAddress(msg.FromName, msg.FromAddr)}
		env.Sender = env.From
	}
	for _, addr := range msg.ToAddrs {
		env.To = append(env.To, parseIMAPAddress("", addr))
	}
	for _, addr := range msg.CcAddrs {
		env.Cc = append(env.Cc, parseIMAPAddress("", addr))
	}
	for _, addr := range msg.BccAddrs {
		env.Bcc = append(env.Bcc, parseIMAPAddress("", addr))
	}
	if msg.ReplyTo != "" {
		env.ReplyTo = []*imap.Address{parseIMAPAddress("", msg.ReplyTo)}
	}
	return env
}

func parseIMAPAddress(name, addr string) *imap.Address {
	addr = strings.TrimSpace(addr)
	// Handle "Display Name <email@host>" format
	if i := strings.Index(addr, "<"); i >= 0 {
		if name == "" {
			name = strings.TrimSpace(addr[:i])
		}
		addr = strings.TrimSuffix(strings.TrimSpace(addr[i+1:]), ">")
	}
	// Decode RFC2047 encoded name (e.g. =?utf-8?...?=)
	if dec, err := new(mime.WordDecoder).DecodeHeader(name); err == nil {
		name = dec
	}
	parts := strings.SplitN(addr, "@", 2)
	if len(parts) == 2 {
		return &imap.Address{PersonalName: name, MailboxName: parts[0], HostName: parts[1]}
	}
	return &imap.Address{PersonalName: name, MailboxName: addr}
}
