package smtp

import (
	"io"
	"mime"
	"strings"
	"time"
	"unicode/utf8"

	gmcharset "github.com/emersion/go-message/charset"
	"github.com/emersion/go-message/mail"
)

// ParsedMessage holds the result of parsing a raw email.
type ParsedMessage struct {
	MessageID       string
	From            string
	FromName        string
	To              []string
	Cc              []string
	Bcc             []string
	ReplyTo         string
	Subject         string
	InReplyTo       string   // In-Reply-To header (single message-id)
	References      []string // References header (chain of message-ids)
	Date            time.Time
	BodyText        string
	BodyHTML        string
	AuthResults     string // raw Authentication-Results header
	AutoSubmitted   string
	Precedence      string
	ListID          string
	ListUnsubscribe string
	RuleForwarded   bool

	Attachments    []ParsedAttachment
	SPFPass        *bool
	DKIMPass       *bool
	DMARCPass      *bool
	IsJunkOverride bool
	SpamScore      float64
	SpamAction     string
	SpamSymbols    map[string]any
	SpamReport     string
}

// ParsedAttachment holds a single attachment from the email.
type ParsedAttachment struct {
	Filename    string
	ContentType string
	// ContentID is the part's Content-ID with the angle brackets stripped.
	// Without it an <img src="cid:..."> in the HTML body has nothing to
	// resolve against and the image cannot be displayed inline.
	ContentID string
	Data      []byte
	Inline    bool
}

// ParseMessage parses a raw RFC 5322 / MIME message.
func ParseMessage(r io.Reader) (*ParsedMessage, error) {
	mr, err := mail.CreateReader(r)
	if err != nil {
		// Try plain message parsing as fallback.
		return parsePlain(r)
	}

	msg := &ParsedMessage{}

	// ── Headers ──────────────────────────────────────────────────────────
	h := mr.Header

	if msgID, err := h.MessageID(); err == nil {
		msg.MessageID = sanitizeString(msgID)
	}

	if addrs, err := h.AddressList("From"); err == nil && len(addrs) > 0 {
		msg.From = sanitizeString(addrs[0].Address)
		msg.FromName = sanitizeString(decodeRFC2047(addrs[0].Name))
	}

	if addrs, err := h.AddressList("To"); err == nil {
		for _, a := range addrs {
			msg.To = append(msg.To, sanitizeString(a.Address))
		}
	}

	if addrs, err := h.AddressList("Cc"); err == nil {
		for _, a := range addrs {
			msg.Cc = append(msg.Cc, sanitizeString(a.Address))
		}
	}

	if addrs, err := h.AddressList("Bcc"); err == nil {
		for _, a := range addrs {
			msg.Bcc = append(msg.Bcc, sanitizeString(a.Address))
		}
	}

	if addrs, err := h.AddressList("Reply-To"); err == nil && len(addrs) > 0 {
		msg.ReplyTo = sanitizeString(addrs[0].Address)
	}

	if subj, err := h.Subject(); err == nil {
		msg.Subject = sanitizeString(subj)
	}

	// Threading headers: In-Reply-To is normally a single message-id, References
	// is the full chain. Both are extracted as bare <id> tokens.
	if ids := extractMessageIDs(h.Get("In-Reply-To")); len(ids) > 0 {
		msg.InReplyTo = ids[len(ids)-1]
	}
	msg.References = extractMessageIDs(h.Get("References"))

	if d, err := h.Date(); err == nil {
		msg.Date = d
	}

	// Authentication-Results (raw — parsed separately for SPF/DKIM/DMARC).
	msg.AuthResults = sanitizeString(h.Get("Authentication-Results"))
	msg.AutoSubmitted = sanitizeString(h.Get("Auto-Submitted"))
	msg.Precedence = sanitizeString(h.Get("Precedence"))
	msg.ListID = sanitizeString(h.Get("List-ID"))
	msg.ListUnsubscribe = sanitizeString(h.Get("List-Unsubscribe"))
	msg.RuleForwarded = strings.TrimSpace(h.Get("X-CaoCong-Rule-Forwarded")) != ""

	// ── Body parts ───────────────────────────────────────────────────────
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil && part == nil {
			break
		}

		switch h := part.Header.(type) {
		case *mail.InlineHeader:
			ct, _, _ := h.ContentType()
			disposition, _, _ := h.ContentDisposition()
			filename := filenameFromPartHeader(h)
			if filename != "" {
				data, readErr := io.ReadAll(part.Body)
				if readErr != nil {
					continue
				}
				msg.Attachments = append(msg.Attachments, ParsedAttachment{
					Filename:    sanitizeString(decodeRFC2047(filename)),
					ContentType: ct,
					ContentID:   contentIDFromPartHeader(h),
					Data:        data,
					Inline:      strings.EqualFold(disposition, "inline"),
				})
				continue
			}
			data, readErr := io.ReadAll(part.Body)
			if readErr != nil {
				continue
			}
			switch {
			case strings.HasPrefix(ct, "text/plain"):
				if msg.BodyText == "" {
					msg.BodyText = sanitizeText(data)
				}
			case strings.HasPrefix(ct, "text/html"):
				if msg.BodyHTML == "" {
					msg.BodyHTML = sanitizeText(data)
				}
			}

		case *mail.AttachmentHeader:
			ct, _, _ := h.ContentType()
			filename, _ := h.Filename()
			if filename == "" {
				filename = "attachment"
			}
			data, readErr := io.ReadAll(part.Body)
			if readErr != nil {
				continue
			}
			msg.Attachments = append(msg.Attachments, ParsedAttachment{
				Filename:    sanitizeString(decodeRFC2047(filename)),
				ContentType: ct,
				ContentID:   contentIDFromPartHeader(h),
				Data:        data,
				Inline:      false,
			})
		}
	}

	return msg, nil
}

// contentIDFromPartHeader returns the part's Content-ID without the angle
// brackets it is wrapped in on the wire, which is the form a "cid:" URL in the
// HTML body references (RFC 2392).
func contentIDFromPartHeader(h interface{ Get(string) string }) string {
	return strings.Trim(strings.TrimSpace(h.Get("Content-Id")), "<>")
}

func filenameFromPartHeader(h interface {
	ContentDisposition() (string, map[string]string, error)
	ContentType() (string, map[string]string, error)
}) string {
	_, params, _ := h.ContentDisposition()
	if filename := strings.TrimSpace(params["filename"]); filename != "" {
		return filename
	}
	_, params, _ = h.ContentType()
	return strings.TrimSpace(params["name"])
}

// parsePlain is a fallback for messages that fail go-message parsing.
func parsePlain(r io.Reader) (*ParsedMessage, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	return &ParsedMessage{
		BodyText: sanitizeText(data),
	}, nil
}

func sanitizeText(data []byte) string {
	return sanitizeString(string(data))
}

func sanitizeString(value string) string {
	if utf8.ValidString(value) {
		return value
	}
	return strings.ToValidUTF8(value, "\uFFFD")
}

// extractMessageIDs pulls bare message-ids out of an In-Reply-To / References
// header value. It returns the ids inside angle brackets (without the brackets),
// de-duplicated while preserving order. Falls back to the trimmed value if no
// brackets are present.
func extractMessageIDs(raw string) []string {
	raw = strings.TrimSpace(sanitizeString(raw))
	if raw == "" {
		return nil
	}
	var out []string
	seen := map[string]struct{}{}
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	if strings.Contains(raw, "<") {
		for {
			start := strings.IndexByte(raw, '<')
			if start < 0 {
				break
			}
			end := strings.IndexByte(raw[start:], '>')
			if end < 0 {
				break
			}
			add(raw[start+1 : start+end])
			raw = raw[start+end+1:]
		}
	} else {
		// No angle brackets — treat whitespace-separated tokens as ids.
		for _, tok := range strings.Fields(raw) {
			add(tok)
		}
	}
	return out
}

// decodeRFC2047 decodes encoded words in filenames (e.g. =?UTF-8?B?...?=).
func decodeRFC2047(s string) string {
	dec := &mime.WordDecoder{CharsetReader: func(charset string, input io.Reader) (io.Reader, error) {
		return gmcharset.Reader(charset, input)
	}}
	decoded, err := dec.DecodeHeader(s)
	if err != nil {
		return s
	}
	return decoded
}
