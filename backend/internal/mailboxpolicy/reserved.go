package mailboxpolicy

import (
	"sort"
	"strings"
)

var reservedLocalParts = map[string]struct{}{
	"abuse":         {},
	"admin":         {},
	"administrator": {},
	"billing":       {},
	"contact":       {},
	"dmarc":         {},
	"dmarc-report":  {},
	"dmarc-reports": {},
	"help":          {},
	"hostmaster":    {},
	"mail":          {},
	"mailer-daemon": {},
	"no-reply":      {},
	"noreply":       {},
	"official":      {},
	"postmaster":    {},
	"root":          {},
	"security":      {},
	"service":       {},
	"support":       {},
	"sysadmin":      {},
	"system":        {},
	"webmaster":     {},
	"www":           {},
}

func IsReservedLocalPart(localPart string) bool {
	value := strings.ToLower(strings.TrimSpace(localPart))
	value = strings.Trim(value, ".-_")
	if value == "" {
		return false
	}
	_, ok := reservedLocalParts[value]
	return ok
}

func ReservedLocalParts() []string {
	values := make([]string, 0, len(reservedLocalParts))
	for localPart := range reservedLocalParts {
		values = append(values, localPart)
	}
	sort.Strings(values)
	return values
}
