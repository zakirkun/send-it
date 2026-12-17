package dnsaudit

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
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(txt)), "v=spf1") {
				res.SPF = "pass"
				break
			}
		}
	} else {
		res.LookupStatus = "partial_or_offline"
	}

	if dmarcTxts, err := resolver.LookupTXT(lookupCtx, "_dmarc."+domain); err == nil {
		for _, txt := range dmarcTxts {
			lower := strings.ToLower(txt)
			if strings.HasPrefix(strings.TrimSpace(lower), "v=dmarc1") {
				res.DMARC = "pass"
				switch {
				case strings.Contains(lower, "p=reject"):
					res.DMARCPolicy = "reject"
				case strings.Contains(lower, "p=quarantine"):
					res.DMARCPolicy = "quarantine"
				default:
					res.DMARCPolicy = "none"
				}
				break
			}
		}
	}

	if mxs, err := resolver.LookupMX(lookupCtx, domain); err == nil && len(mxs) > 0 {
		res.MXValid = true
	}

	return res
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
