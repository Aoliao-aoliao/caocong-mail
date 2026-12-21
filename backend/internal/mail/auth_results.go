package mail

import (
	"strings"
)

// AuthResults holds the parsed email authentication check results.
// seek.li reads these from the "Authentication-Results" header on inbound mail.
type AuthResults struct {
	SPFPass   *bool
	DKIMPass  *bool
	DMARCPass *bool
	Raw       string
}

// ParseAuthResults parses a raw "Authentication-Results" header value.
//
// Example header value:
//
//	mx.example.com; spf=pass smtp.mailfrom=sender.com;
//	  dkim=pass header.i=@sender.com;
//	  dmarc=pass policy=none
func ParseAuthResults(header string) AuthResults {
	result := AuthResults{Raw: header}
	lower := strings.ToLower(header)

	// Parse SPF
	if strings.Contains(lower, "spf=pass") {
		t := true
		result.SPFPass = &t
	} else if strings.Contains(lower, "spf=fail") || strings.Contains(lower, "spf=softfail") || strings.Contains(lower, "spf=none") {
		f := false
		result.SPFPass = &f
	}

	// Parse DKIM
	if strings.Contains(lower, "dkim=pass") {
		t := true
		result.DKIMPass = &t
	} else if strings.Contains(lower, "dkim=fail") || strings.Contains(lower, "dkim=none") {
		f := false
		result.DKIMPass = &f
	}

	// Parse DMARC
	if strings.Contains(lower, "dmarc=pass") {
		t := true
		result.DMARCPass = &t
	} else if strings.Contains(lower, "dmarc=fail") || strings.Contains(lower, "dmarc=none") {
		f := false
		result.DMARCPass = &f
	}

	return result
}

// boolPtr is a helper to get a pointer to a bool value.
func boolPtr(b bool) *bool { return &b }
