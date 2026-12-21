package v1

import (
	"errors"
	"net"
	"testing"
)

func TestDNSInstructionsUseResolvedMailHostname(t *testing.T) {
	records := dnsInstructions("mail.configured.example", "customer.example", "token", "default", "")
	var mxValue string
	for _, record := range records {
		if record["type"] == "MX" {
			mxValue, _ = record["value"].(string)
			break
		}
	}
	if mxValue != "mail.configured.example" {
		t.Fatalf("MX instruction = %q, want resolved admin hostname", mxValue)
	}
}

func TestVerifyOrgDomainDNSRequiresExactTXTAndMX(t *testing.T) {
	lookupTXT := func(string) ([]string, error) {
		return []string{"unrelated", " verify-token "}, nil
	}
	lookupMX := func(string) ([]*net.MX, error) {
		return []*net.MX{
			{Host: "backup.other.example.", Pref: 20},
			{Host: "MAIL.CONFIGURED.EXAMPLE.", Pref: 10},
		}, nil
	}
	txtOK, mxOK := verifyOrgDomainDNS("customer.example", "verify-token", "mail.configured.example", lookupTXT, lookupMX)
	if !txtOK || !mxOK {
		t.Fatalf("verifyOrgDomainDNS() = txt:%v mx:%v, want true/true", txtOK, mxOK)
	}

	wrongMX := func(string) ([]*net.MX, error) {
		return []*net.MX{{Host: "mail.someone-else.example.", Pref: 10}}, nil
	}
	txtOK, mxOK = verifyOrgDomainDNS("customer.example", "verify-token", "mail.configured.example", lookupTXT, wrongMX)
	if !txtOK || mxOK {
		t.Fatalf("wrong MX accepted: txt:%v mx:%v", txtOK, mxOK)
	}

	failedTXT := func(string) ([]string, error) { return nil, errors.New("NXDOMAIN") }
	txtOK, mxOK = verifyOrgDomainDNS("customer.example", "verify-token", "mail.configured.example", failedTXT, lookupMX)
	if txtOK || !mxOK {
		t.Fatalf("DNS failure result = txt:%v mx:%v, want false/true", txtOK, mxOK)
	}
}
