package mail

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"strings"
	"time"

	"github.com/emersion/go-msgauth/dkim"
)

// VerifyResult 是入站邮件主动校验的综合结果
type VerifyResult struct {
	SPFPass     bool
	DKIMPass    bool
	DMARCPass   bool
	DMARCPolicy string // none / quarantine / reject
	AuthHeader  string // 生成的 Authentication-Results 头
}

// VerifyInbound 主动校验入站邮件
//
//	remoteIP   — 投递方 IP(SMTP session.RemoteAddr)
//	mailFrom   — RCPT 阶段的 MAIL FROM 地址(envelope sender)
//	raw        — 完整邮件 raw 字节(从 DATA 阶段读到的)
//	helloName  — EHLO 时客户端宣告的名字(可空)
func VerifyInbound(remoteIP, mailFrom string, raw []byte, helloName string) VerifyResult {
	result := VerifyResult{DMARCPolicy: "none"}

	domain := domainOfAddr(mailFrom)
	if domain == "" {
		return result
	}

	// SPF: 5 秒查询超时
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result.SPFPass = checkSPF(ctx, remoteIP, domain)

	// DKIM: 用 go-msgauth/dkim
	verifications, err := dkim.VerifyWithOptions(bytes.NewReader(raw), &dkim.VerifyOptions{
		LookupTXT:        func(name string) ([]string, error) { return net.DefaultResolver.LookupTXT(ctx, name) },
		MaxVerifications: 5,
	})
	if err == nil {
		for _, v := range verifications {
			if v.Err == nil {
				result.DKIMPass = true
				break
			}
		}
	}

	// DMARC: 查 _dmarc.<domain> 拿 p=
	result.DMARCPolicy = lookupDMARCPolicy(ctx, domain)
	// DMARC 通过条件:SPF 或 DKIM 至少一个通过(简化版,不做严格 alignment)
	result.DMARCPass = result.SPFPass || result.DKIMPass

	// 生成 Authentication-Results 头
	result.AuthHeader = formatAuthResults(domain, result)
	return result
}

func domainOfAddr(addr string) string {
	idx := strings.LastIndex(addr, "@")
	if idx < 0 {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(addr[idx+1:]))
}

// checkSPF 简化版:只支持 ip4 / ip6 / include / -all / ~all / +all
func checkSPF(ctx context.Context, remoteIP, domain string) bool {
	ip := net.ParseIP(strings.Split(remoteIP, ":")[0])
	if ip == nil {
		// 可能形如 1.2.3.4:25,再尝试整体
		ip = net.ParseIP(remoteIP)
		if ip == nil {
			return false
		}
	}
	return spfDomainAllows(ctx, domain, ip, 5)
}

func spfDomainAllows(ctx context.Context, domain string, ip net.IP, hopLimit int) bool {
	if hopLimit <= 0 {
		return false
	}
	records, err := net.DefaultResolver.LookupTXT(ctx, domain)
	if err != nil {
		return false
	}
	for _, txt := range records {
		txt = strings.TrimSpace(txt)
		if !strings.HasPrefix(strings.ToLower(txt), "v=spf1") {
			continue
		}
		tokens := strings.Fields(txt)[1:]
		for _, tok := range tokens {
			tok = strings.TrimPrefix(tok, "+")
			lower := strings.ToLower(tok)
			switch {
			case lower == "all":
				return true // +all
			case lower == "-all" || lower == "~all" || lower == "?all":
				return false
			case strings.HasPrefix(lower, "ip4:"):
				if matchCIDR(ip, tok[4:]) {
					return true
				}
			case strings.HasPrefix(lower, "ip6:"):
				if matchCIDR(ip, tok[4:]) {
					return true
				}
			case strings.HasPrefix(lower, "include:"):
				if spfDomainAllows(ctx, tok[8:], ip, hopLimit-1) {
					return true
				}
			case strings.HasPrefix(lower, "redirect="):
				return spfDomainAllows(ctx, tok[9:], ip, hopLimit-1)
			}
		}
	}
	return false
}

func matchCIDR(ip net.IP, cidr string) bool {
	if !strings.Contains(cidr, "/") {
		target := net.ParseIP(cidr)
		return target != nil && target.Equal(ip)
	}
	_, network, err := net.ParseCIDR(cidr)
	if err != nil {
		return false
	}
	return network.Contains(ip)
}

func lookupDMARCPolicy(ctx context.Context, domain string) string {
	records, err := net.DefaultResolver.LookupTXT(ctx, "_dmarc."+domain)
	if err != nil {
		return "none"
	}
	for _, txt := range records {
		if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(txt)), "v=dmarc1") {
			continue
		}
		for _, part := range strings.Split(txt, ";") {
			kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
			if len(kv) != 2 {
				continue
			}
			if strings.EqualFold(kv[0], "p") {
				p := strings.ToLower(strings.TrimSpace(kv[1]))
				if p == "reject" || p == "quarantine" || p == "none" {
					return p
				}
			}
		}
	}
	return "none"
}

func formatAuthResults(domain string, r VerifyResult) string {
	spf := "fail"
	if r.SPFPass {
		spf = "pass"
	}
	dkim := "fail"
	if r.DKIMPass {
		dkim = "pass"
	}
	dmarc := "fail"
	if r.DMARCPass {
		dmarc = "pass"
	}
	return fmt.Sprintf("nodemail; spf=%s smtp.mailfrom=%s; dkim=%s; dmarc=%s policy=%s",
		spf, domain, dkim, dmarc, r.DMARCPolicy)
}

var _ = io.EOF // keep io import if dkim version drops it
