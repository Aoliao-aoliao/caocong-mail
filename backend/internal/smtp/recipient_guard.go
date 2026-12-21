package smtp

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

//go:embed disposable_domains.txt
var disposableDomainsRaw string

// disposableDomains is the embedded blocklist, parsed once at startup.
var disposableDomains = parseDisposableList(disposableDomainsRaw)

func parseDisposableList(raw string) map[string]struct{} {
	m := make(map[string]struct{})
	for _, line := range strings.Split(raw, "\n") {
		line = strings.ToLower(strings.TrimSpace(line))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		m[line] = struct{}{}
	}
	return m
}

// IsDisposableDomain reports whether domain is a known disposable/throwaway
// email provider. It matches the exact domain and any parent domain, so
// sub.mailinator.com matches mailinator.com.
func IsDisposableDomain(domain string) bool {
	domain = strings.ToLower(strings.TrimSpace(strings.TrimSuffix(domain, ".")))
	if domain == "" {
		return false
	}
	if _, ok := disposableDomains[domain]; ok {
		return true
	}
	for i := strings.IndexByte(domain, '.'); i >= 0; i = strings.IndexByte(domain, '.') {
		domain = domain[i+1:]
		if _, ok := disposableDomains[domain]; ok {
			return true
		}
	}
	return false
}

type dnsCacheEntry struct {
	deliverable bool
	expires     time.Time
}

var dnsCache sync.Map // domain(string) -> dnsCacheEntry

// domainDeliverable reports whether a recipient domain can receive mail: it must
// have an MX record, or (implicit MX, RFC 5321 §5.1) an A/AAAA record. It fails
// OPEN on transient DNS errors — only a definitive NXDOMAIN / "no such host" or
// an RFC 7505 null MX returns false — so a DNS hiccup never blocks legitimate
// mail. Results are cached to avoid a lookup on every send.
func domainDeliverable(domain string) bool {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if domain == "" {
		return false
	}
	if v, ok := dnsCache.Load(domain); ok {
		e := v.(dnsCacheEntry)
		if time.Now().Before(e.expires) {
			return e.deliverable
		}
	}
	ok := lookupDeliverable(domain)
	ttl := time.Hour
	if !ok {
		ttl = 15 * time.Minute // recheck sooner in case DNS was transiently down
	}
	dnsCache.Store(domain, dnsCacheEntry{deliverable: ok, expires: time.Now().Add(ttl)})
	return ok
}

func lookupDeliverable(domain string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	mxs, mxErr := net.DefaultResolver.LookupMX(ctx, domain)
	if mxErr == nil {
		// RFC 7505 null MX ("." ): the domain explicitly accepts no mail.
		if len(mxs) == 1 && strings.TrimSuffix(mxs[0].Host, ".") == "" {
			return false
		}
		if len(mxs) > 0 {
			return true
		}
	}
	// No usable MX — fall back to an implicit MX (A/AAAA record).
	ips, ipErr := net.DefaultResolver.LookupIPAddr(ctx, domain)
	if ipErr == nil && len(ips) > 0 {
		return true
	}
	if isNotFound(mxErr) || isNotFound(ipErr) {
		return false // domain resolves to nothing -> undeliverable
	}
	// Ambiguous / transient DNS failure -> fail open, let delivery try.
	return true
}

func isNotFound(err error) bool {
	var d *net.DNSError
	return errors.As(err, &d) && d.IsNotFound
}

// CheckRecipientDeliverable rejects a recipient whose domain is a disposable
// provider or does not accept mail (no MX/A). The returned error is safe to log
// and record in send_logs. It never blocks on transient DNS errors.
func CheckRecipientDeliverable(addr string) error {
	domain := recipientDomain(addr)
	if domain == "" {
		return fmt.Errorf("blocked: invalid recipient address %q", addr)
	}
	if IsDisposableDomain(domain) {
		return fmt.Errorf("blocked: disposable email domain %s", domain)
	}
	if !domainDeliverable(domain) {
		return fmt.Errorf("blocked: recipient domain %s has no MX/A record (undeliverable)", domain)
	}
	return nil
}
