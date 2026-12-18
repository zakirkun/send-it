package dns

import (
	"context"
	"net"
	"net/mail"
	"strings"
	"time"
)

type AuditResult struct {
	Domain       string `json:"domain"`
	SPF          string `json:"spf"`
	DMARC        string `json:"dmarc"`
	DMARCPolicy  string `json:"dmarc_policy"`
	MXValid      bool   `json:"mx_valid"`
	DKIMHint     string `json:"dkim_hint"`
	LookupStatus string `json:"lookup_status"`
}

// InspectDomain performs a real bounded DNS audit (SPF, DMARC, MX) for a sender domain.
func InspectDomain(ctx context.Context, fromHeader string) AuditResult {
	domain := extractDomain(fromHeader)
	res := AuditResult{
		Domain:       domain,
		SPF:          "missing",
		DMARC:        "missing",
		DMARCPolicy:  "none",
		DKIMHint:     "Verify s1._domainkey." + domain + " TXT record in DNS",
		LookupStatus: "ok",
	}
	if domain == "" {
		res.LookupStatus = "invalid_domain"
		return res
	}

	lookupCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()

	resolver := &net.Resolver{}

	if txts, err := resolver.LookupTXT(lookupCtx, domain); err == nil {
		for _, txt := range txts {
			cleanSPF := strings.ToLower(strings.TrimSpace(txt))
			if strings.HasPrefix(cleanSPF, "v=spf1") {
				// A pure "v=spf1 -all" record explicitly forbids all senders (S2-14).
				if cleanSPF == "v=spf1 -all" {
					res.SPF = "fail"
				} else {
					res.SPF = "pass"
				}
				break
			}
		}
	} else {
		res.LookupStatus = "partial_or_offline"
	}

	if dmarcTxts, err := resolver.LookupTXT(lookupCtx, "_dmarc."+domain); err == nil {
		for _, txt := range dmarcTxts {
			if ok, policy := ParseDMARCRecord(txt); ok {
				res.DMARC = "pass"
				res.DMARCPolicy = policy
				break
			}
		}
	}

	if mxs, err := resolver.LookupMX(lookupCtx, domain); err == nil && len(mxs) > 0 {
		// Reject RFC 7505 Null MX (single "." host).
		for _, mx := range mxs {
			host := strings.TrimSuffix(strings.TrimSpace(mx.Host), ".")
			if host != "" {
				res.MXValid = true
				break
			}
		}
	}

	return res
}

// ParseDMARCRecord parses RFC 7489 DMARC semicolon-delimited tag pairs cleanly so `sp=reject`
// is never confused with the apex `p=` policy (S2-14).
func ParseDMARCRecord(txt string) (valid bool, policy string) {
	trimmed := strings.TrimSpace(txt)
	if !strings.HasPrefix(strings.ToLower(trimmed), "v=dmarc1") {
		return false, "none"
	}
	policy = "none"
	for _, part := range strings.Split(trimmed, ";") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		tag := strings.ToLower(strings.TrimSpace(kv[0]))
		val := strings.ToLower(strings.TrimSpace(kv[1]))
		if tag == "p" {
			switch val {
			case "reject", "quarantine", "none":
				policy = val
			}
		}
	}
	return true, policy
}

func extractDomain(fromHeader string) string {
	trimmed := strings.TrimSpace(fromHeader)
	if addr, err := mail.ParseAddress(trimmed); err == nil {
		trimmed = addr.Address
	}
	parts := strings.Split(trimmed, "@")
	if len(parts) != 2 {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(parts[1]))
}
