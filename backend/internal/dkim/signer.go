package dkim

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"time"
)

var headerNameRe = regexp.MustCompile(`(?m)^([!-9;-~]+):`)

func DNSValue(publicKeyPEM string) (string, error) {
	block, _ := pem.Decode([]byte(publicKeyPEM))
	if block == nil {
		return "", fmt.Errorf("invalid public key pem")
	}
	return "v=DKIM1; k=rsa; p=" + base64.StdEncoding.EncodeToString(block.Bytes), nil
}

func Sign(raw []byte, domain, selector, privateKeyPEM string) ([]byte, error) {
	if strings.TrimSpace(domain) == "" || strings.TrimSpace(selector) == "" || strings.TrimSpace(privateKeyPEM) == "" {
		return raw, nil
	}

	key, err := parsePrivateKey(privateKeyPEM)
	if err != nil {
		return raw, err
	}

	normalized := normalizeCRLF(string(raw))
	headerBlock, body, ok := splitMessage(normalized)
	if !ok {
		return raw, fmt.Errorf("invalid message")
	}

	bodyHash := sha256.Sum256([]byte(relaxedBody(body)))
	headers := parseHeaders(headerBlock)
	signedHeaders := signedHeaderNames(headers)
	if len(signedHeaders) == 0 {
		return raw, fmt.Errorf("no signable headers")
	}

	timestamp := time.Now().Unix()
	dkimBase := fmt.Sprintf(
		"v=1; a=rsa-sha256; c=relaxed/relaxed; d=%s; s=%s; t=%d; h=%s; bh=%s; b=",
		domain,
		selector,
		timestamp,
		strings.Join(signedHeaders, ":"),
		base64.StdEncoding.EncodeToString(bodyHash[:]),
	)

	// RFC 6376 3.7 hash step 2: the signed header fields each terminated by a
	// single CRLF, then the DKIM-Signature field itself with an empty "b="
	// value and, crucially, WITHOUT a trailing CRLF.
	var signingData strings.Builder
	for _, name := range signedHeaders {
		if entry, ok := lastHeader(headers, name); ok {
			signingData.WriteString(relaxedHeader(entry.OrigName, entry.Value))
			signingData.WriteString("\r\n")
		}
	}
	signingData.WriteString(relaxedHeader("DKIM-Signature", dkimBase))

	hash := sha256.Sum256([]byte(signingData.String()))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, hash[:])
	if err != nil {
		return raw, err
	}

	dkimHeader := "DKIM-Signature: " + dkimBase + foldBase64(base64.StdEncoding.EncodeToString(sig))
	return []byte(dkimHeader + "\r\n" + headerBlock + "\r\n\r\n" + body), nil
}

func parsePrivateKey(privateKeyPEM string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(privateKeyPEM))
	if block == nil {
		return nil, fmt.Errorf("invalid private key pem")
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("private key is not rsa")
	}
	return key, nil
}

func normalizeCRLF(input string) string {
	input = strings.ReplaceAll(input, "\r\n", "\n")
	input = strings.ReplaceAll(input, "\r", "\n")
	return strings.ReplaceAll(input, "\n", "\r\n")
}

func splitMessage(raw string) (string, string, bool) {
	parts := strings.SplitN(raw, "\r\n\r\n", 2)
	if len(parts) != 2 {
		return "", "", false
	}
	return parts[0], parts[1], true
}

// relaxedHeader canonicalizes one header field per RFC 6376 3.4.2: lowercase
// the field name, unfold continuation lines, collapse every run of WSP to a
// single SP, and drop WSP around the colon and at the end of the value.
func relaxedHeader(name, value string) string {
	value = strings.ReplaceAll(value, "\r\n", "")
	return strings.ToLower(name) + ":" + strings.Trim(collapseWSP(value), " ")
}

// collapseWSP reduces every run of spaces and tabs to a single space. Runs at
// the end of the input are dropped outright, which is what 3.4.2 and 3.4.4
// both require.
func collapseWSP(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	pendingWSP := false
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' || s[i] == '\t' {
			pendingWSP = true
			continue
		}
		if pendingWSP {
			b.WriteByte(' ')
			pendingWSP = false
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// relaxedBody canonicalizes the body per RFC 6376 3.4.4: collapse WSP runs
// within each line, drop trailing WSP per line, ignore trailing empty lines,
// and end a non-empty body with exactly one CRLF. An empty body canonicalizes
// to the empty string, not to a bare CRLF.
func relaxedBody(body string) string {
	lines := strings.Split(body, "\r\n")
	for i, line := range lines {
		lines[i] = collapseWSP(line)
	}
	out := strings.TrimRight(strings.Join(lines, "\r\n"), "\r\n")
	if out == "" {
		return ""
	}
	return out + "\r\n"
}

// foldBase64 spreads a long base64 value over continuation lines so the emitted
// header keeps to sane line lengths. Whitespace inside the "b=" value is
// excluded from the hash, so folding it can never invalidate the signature.
func foldBase64(s string) string {
	const width = 64
	var b strings.Builder
	for len(s) > 0 {
		n := width
		if len(s) < n {
			n = len(s)
		}
		b.WriteString("\r\n ")
		b.WriteString(s[:n])
		s = s[n:]
	}
	return b.String()
}

type headerEntry struct {
	Name     string // lowercased, for matching
	OrigName string // original case as it appears in the message
	Value    string
}

func parseHeaders(headerBlock string) []headerEntry {
	lines := strings.Split(headerBlock, "\r\n")
	var headers []headerEntry
	for _, line := range lines {
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			if len(headers) > 0 {
				headers[len(headers)-1].Value += "\r\n" + line
			}
			continue
		}
		idx := strings.Index(line, ":")
		if idx <= 0 {
			continue
		}
		headers = append(headers, headerEntry{
			Name:     strings.ToLower(line[:idx]),
			OrigName: line[:idx],
			Value:    line[idx+1:],
		})
	}
	return headers
}

func signedHeaderNames(headers []headerEntry) []string {
	preferred := []string{"from", "to", "cc", "subject", "date", "message-id", "mime-version", "content-type", "content-transfer-encoding"}
	seen := map[string]bool{}
	for _, h := range headers {
		seen[h.Name] = true
	}
	var selected []string
	for _, name := range preferred {
		if seen[name] {
			selected = append(selected, name)
		}
	}
	if !seen["from"] {
		return nil
	}
	return selected
}

func lastHeader(headers []headerEntry, name string) (headerEntry, bool) {
	name = strings.ToLower(name)
	for i := len(headers) - 1; i >= 0; i-- {
		if headers[i].Name == name {
			return headers[i], true
		}
	}
	return headerEntry{}, false
}

func DomainFromAddress(addr string) string {
	parsed, err := mail.ParseAddress(strings.TrimSpace(addr))
	if err != nil {
		return ""
	}
	parts := strings.Split(parsed.Address, "@")
	if len(parts) != 2 {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(parts[1]))
}

func HasDKIMSignature(raw []byte) bool {
	headerBlock, _, ok := splitMessage(normalizeCRLF(string(raw)))
	return ok && headerNameRe.MatchString(headerBlock) && strings.Contains(strings.ToLower(headerBlock), "\r\ndkim-signature:")
}
