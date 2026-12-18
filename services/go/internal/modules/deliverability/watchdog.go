package deliverability

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strings"
	"sync"
	"time"
)

var rfcEnhancedCodeRe = regexp.MustCompile(`\b([45]\.\d+\.\d+)\b`)

// Major global IPv4 DNSBL/RBL providers monitored by Send-It RBL Watchdog.
var IPv4RBLProviders = []string{
	"zen.spamhaus.org",
	"b.barracudacentral.org",
	"bl.spamcop.net",
	"dnsbl.sorbs.net",
	"cbl.abuseat.org",
	"psbl.surriel.com",
	"bl.mailspike.net",
	"ix.dnsbl.manitu.net",
}

type RBLHit struct {
	Provider   string `json:"provider"`
	Listed     bool   `json:"listed"`
	ReturnCode string `json:"return_code,omitempty"`
}

type RBLCheckReport struct {
	Target      string    `json:"target"`
	TargetType  string    `json:"target_type"` // ipv4 | domain
	Checked     int       `json:"checked_lists"`
	ListedCount int       `json:"listed_count"`
	Status      string    `json:"status"` // clean | listed
	Hits        []RBLHit  `json:"hits"`
	CheckedAt   time.Time `json:"checked_at"`
}

// RFC 7489 DMARC Aggregate Report XML structures
type dmarcFeedbackXML struct {
	XMLName        xml.Name `xml:"feedback"`
	ReportMetadata struct {
		OrgName  string `xml:"org_name"`
		ReportID string `xml:"report_id"`
	} `xml:"report_metadata"`
	PolicyPublished struct {
		Domain string `xml:"domain"`
		P      string `xml:"p"`
		ADKIM  string `xml:"adkim"`
		ASPF   string `xml:"aspf"`
	} `xml:"policy_published"`
	Records []struct {
		Row struct {
			SourceIP        string `xml:"source_ip"`
			Count           int    `xml:"count"`
			PolicyEvaluated struct {
				Disposition string `xml:"disposition"`
				DKIM        string `xml:"dkim"`
				SPF         string `xml:"spf"`
			} `xml:"policy_evaluated"`
		} `xml:"row"`
	} `xml:"record"`
}

type DMARCSourceStat struct {
	SourceIP    string `json:"source_ip"`
	Count       int    `json:"count"`
	Disposition string `json:"disposition"`
	DKIM        string `json:"dkim"`
	SPF         string `json:"spf"`
}

type DMARCReportSummary struct {
	WorkspaceID      string            `json:"workspace_id"`
	ReporterOrg      string            `json:"reporter_org"`
	ReportID         string            `json:"report_id"`
	Domain           string            `json:"domain"`
	Policy           string            `json:"policy"`
	TotalMessages    int               `json:"total_messages"`
	DKIMPassCount    int               `json:"dkim_pass_count"`
	SPFPassCount     int               `json:"spf_pass_count"`
	AlignedPassRate  float64           `json:"aligned_pass_rate_pct"`
	Sources          []DMARCSourceStat `json:"sources"`
	IngestedAt       time.Time         `json:"ingested_at"`
}

type FeedbackEvent struct {
	WorkspaceID string    `json:"workspace_id"`
	EventType   string    `json:"event_type"` // hard_bounce | soft_bounce | policy_bounce | spam_complaint
	Recipient   string    `json:"recipient"`
	RFCStatus   string    `json:"rfc_status"`
	ISP         string    `json:"isp"`
	ActionTaken string    `json:"action_taken"`
	RecordedAt  time.Time `json:"recorded_at"`
}

type ReputationSnapshot struct {
	WorkspaceID        string  `json:"workspace_id"`
	TotalDelivered     int     `json:"total_delivered"`
	HardBounces        int     `json:"hard_bounces"`
	SpamComplaints     int     `json:"spam_complaints"`
	BounceRatePct      float64 `json:"bounce_rate_pct"`
	ComplaintRatePct   float64 `json:"complaint_rate_pct"`
	GoogleCompliant    bool    `json:"google_yahoo_compliant"` // < 0.3% complaint rate
	CircuitBreakerTrip bool    `json:"circuit_breaker_tripped"`
}

type Watchdog struct {
	mu           sync.RWMutex
	lookupIPFn   func(ctx context.Context, host string) ([]net.IP, error)
	dmarcReports map[string][]DMARCReportSummary
	feedbackLog  map[string][]FeedbackEvent
	reputation   map[string]*ReputationSnapshot
}

func NewWatchdog() *Watchdog {
	resolver := &net.Resolver{}
	return &Watchdog{
		lookupIPFn: func(ctx context.Context, host string) ([]net.IP, error) {
			return resolver.LookupIP(ctx, "ip4", host)
		},
		dmarcReports: make(map[string][]DMARCReportSummary),
		feedbackLog:  make(map[string][]FeedbackEvent),
		reputation:   make(map[string]*ReputationSnapshot),
	}
}

// CheckRBL queries major DNSBLs concurrently for an IPv4 address (reverse-octet) or sending domain (DBL).
func (w *Watchdog) CheckRBL(ctx context.Context, target string) (RBLCheckReport, error) {
	trimmed := strings.ToLower(strings.TrimSpace(target))
	if trimmed == "" {
		return RBLCheckReport{}, errors.New("target IPv4 or domain is required")
	}

	var providers []string
	var queryPrefix string
	targetType := "domain"

	if parsed := net.ParseIP(trimmed); parsed != nil && parsed.To4() != nil {
		v4 := parsed.To4()
		queryPrefix = fmt.Sprintf("%d.%d.%d.%d", v4[3], v4[2], v4[1], v4[0])
		providers = IPv4RBLProviders
		targetType = "ipv4"
	} else {
		queryPrefix = trimmed
		providers = []string{"dbl.spamhaus.org", "multi.surbl.org", "multi.uribl.com"}
	}

	hits := make([]RBLHit, len(providers))
	var wg sync.WaitGroup
	for i, prov := range providers {
		wg.Add(1)
		go func(idx int, provider string) {
			defer wg.Done()
			qCtx, cancel := context.WithTimeout(ctx, 1200*time.Millisecond)
			defer cancel()
			ips, err := w.lookupIPFn(qCtx, queryPrefix+"."+provider)
			if err == nil && len(ips) > 0 {
				// RFC 5782: valid DNSBL listings return 127.0.0.0/8 (excluding 127.255.* error codes).
				v4 := ips[0].To4()
				if v4 == nil || v4[0] != 127 || v4[1] == 255 {
					hits[idx] = RBLHit{Provider: provider, Listed: false}
					return
				}
				hits[idx] = RBLHit{Provider: provider, Listed: true, ReturnCode: v4.String()}
				return
			}
			hits[idx] = RBLHit{Provider: provider, Listed: false}
		}(i, prov)
	}
	wg.Wait()

	listed := 0
	for _, h := range hits {
		if h.Listed {
			listed++
		}
	}
	status := "clean"
	if listed > 0 {
		status = "listed"
	}
	return RBLCheckReport{
		Target:      trimmed,
		TargetType:  targetType,
		Checked:     len(providers),
		ListedCount: listed,
		Status:      status,
		Hits:        hits,
		CheckedAt:   time.Now().UTC(),
	}, nil
}

// ParseDMARCRUA parses an RFC 7489 DMARC aggregate XML report and stores the structured summary.
func (w *Watchdog) ParseDMARCRUA(workspaceID string, rawXML []byte) (DMARCReportSummary, error) {
	var parsed dmarcFeedbackXML
	if err := xml.Unmarshal(rawXML, &parsed); err != nil {
		return DMARCReportSummary{}, fmt.Errorf("invalid DMARC RUA XML: %w", err)
	}
	if parsed.PolicyPublished.Domain == "" {
		return DMARCReportSummary{}, errors.New("DMARC RUA XML missing policy_published.domain")
	}

	summary := DMARCReportSummary{
		WorkspaceID: workspaceID,
		ReporterOrg: parsed.ReportMetadata.OrgName,
		ReportID:    parsed.ReportMetadata.ReportID,
		Domain:      parsed.PolicyPublished.Domain,
		Policy:      parsed.PolicyPublished.P,
		Sources:     make([]DMARCSourceStat, 0, len(parsed.Records)),
		IngestedAt:  time.Now().UTC(),
	}

	alignedPass := 0
	for _, rec := range parsed.Records {
		cnt := rec.Row.Count
		summary.TotalMessages += cnt
		dkimOK := strings.EqualFold(rec.Row.PolicyEvaluated.DKIM, "pass")
		spfOK := strings.EqualFold(rec.Row.PolicyEvaluated.SPF, "pass")
		if dkimOK {
			summary.DKIMPassCount += cnt
		}
		if spfOK {
			summary.SPFPassCount += cnt
		}
		if dkimOK || spfOK {
			alignedPass += cnt
		}
		summary.Sources = append(summary.Sources, DMARCSourceStat{
			SourceIP:    rec.Row.SourceIP,
			Count:       cnt,
			Disposition: rec.Row.PolicyEvaluated.Disposition,
			DKIM:        rec.Row.PolicyEvaluated.DKIM,
			SPF:         rec.Row.PolicyEvaluated.SPF,
		})
	}
	if summary.TotalMessages > 0 {
		summary.AlignedPassRate = float64(alignedPass) * 100.0 / float64(summary.TotalMessages)
	}

	w.mu.Lock()
	// Deduplicate by ReportID per workspace (S4-20).
	if summary.ReportID != "" {
		for _, existing := range w.dmarcReports[workspaceID] {
			if existing.ReportID == summary.ReportID {
				w.mu.Unlock()
				return existing, nil
			}
		}
	}
	w.dmarcReports[workspaceID] = append([]DMARCReportSummary{summary}, w.dmarcReports[workspaceID]...)
	w.mu.Unlock()
	return summary, nil
}

// RecordDelivery increments live TotalDelivered counts for accurate bounce/complaint rates (S4-12).
func (w *Watchdog) RecordDelivery(workspaceID string, count int) {
	if count <= 0 {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	snap, ok := w.reputation[workspaceID]
	if !ok {
		snap = &ReputationSnapshot{WorkspaceID: workspaceID, GoogleCompliant: true}
		w.reputation[workspaceID] = snap
	}
	snap.TotalDelivered += count
	denom := float64(max1(snap.TotalDelivered))
	snap.BounceRatePct = float64(snap.HardBounces) * 100.0 / denom
	snap.ComplaintRatePct = float64(snap.SpamComplaints) * 100.0 / denom
	snap.GoogleCompliant = snap.ComplaintRatePct < 0.30
}

func (w *Watchdog) ListDMARCReports(workspaceID string) []DMARCReportSummary {
	w.mu.RLock()
	defer w.mu.RUnlock()
	list := w.dmarcReports[workspaceID]
	out := make([]DMARCReportSummary, len(list))
	copy(out, list)
	return out
}

// ClassifyAndRecordFeedback normalizes RFC 3463 bounce codes & ARF spam complaints,
// evaluates the Google/Yahoo 0.3% spam complaint threshold, and returns whether suppression & circuit breaker should trigger.
func (w *Watchdog) ClassifyAndRecordFeedback(workspaceID, recipient, rfcCode, feedbackType, isp string, deliveredBaseline int) (FeedbackEvent, ReputationSnapshot, bool) {
	evType := strings.ToLower(strings.TrimSpace(feedbackType))
	shouldSuppress := false
	enhanced := rfcCode
	if m := rfcEnhancedCodeRe.FindStringSubmatch(rfcCode); len(m) >= 2 {
		enhanced = m[1]
	}

	switch {
	case evType == "spam_complaint" || evType == "fbl" || evType == "complaint":
		evType = "spam_complaint"
		shouldSuppress = true
	case strings.HasPrefix(enhanced, "5.1.") || strings.HasPrefix(enhanced, "5.2.1"):
		evType = "hard_bounce"
		shouldSuppress = true
	case strings.HasPrefix(enhanced, "5.7."):
		evType = "policy_bounce"
		shouldSuppress = false // Never suppress recipient for sender's own DMARC/policy error!
	case strings.HasPrefix(enhanced, "4.") || strings.HasPrefix(strings.TrimSpace(rfcCode), "4"):
		evType = "soft_bounce"
	default:
		if evType == "" {
			evType = "hard_bounce"
			shouldSuppress = true
		}
	}

	action := "logged"
	if shouldSuppress {
		action = "auto_suppressed"
	}

	ev := FeedbackEvent{
		WorkspaceID: workspaceID,
		EventType:   evType,
		Recipient:   strings.ToLower(strings.TrimSpace(recipient)),
		RFCStatus:   rfcCode,
		ISP:         isp,
		ActionTaken: action,
		RecordedAt:  time.Now().UTC(),
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	w.feedbackLog[workspaceID] = append([]FeedbackEvent{ev}, w.feedbackLog[workspaceID]...)
	snap, ok := w.reputation[workspaceID]
	if !ok {
		snap = &ReputationSnapshot{WorkspaceID: workspaceID, TotalDelivered: max1(deliveredBaseline), GoogleCompliant: true}
		w.reputation[workspaceID] = snap
	}
	if deliveredBaseline > snap.TotalDelivered {
		snap.TotalDelivered = deliveredBaseline
	}
	if evType == "hard_bounce" {
		snap.HardBounces++
	} else if evType == "spam_complaint" {
		snap.SpamComplaints++
	}
	denom := float64(max1(snap.TotalDelivered))
	snap.BounceRatePct = float64(snap.HardBounces) * 100.0 / denom
	snap.ComplaintRatePct = float64(snap.SpamComplaints) * 100.0 / denom
	snap.GoogleCompliant = snap.ComplaintRatePct < 0.30
	// Trip circuit breaker if complaint >= 0.30% (min 3 complaints) or hard bounce > 10% (min 10 bounces)
	snap.CircuitBreakerTrip = (snap.SpamComplaints >= 3 && snap.ComplaintRatePct >= 0.30) ||
		(snap.HardBounces >= 10 && snap.BounceRatePct >= 10.0)

	return ev, *snap, shouldSuppress
}

func (w *Watchdog) GetReputation(workspaceID string) ReputationSnapshot {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if snap, ok := w.reputation[workspaceID]; ok {
		return *snap
	}
	return ReputationSnapshot{WorkspaceID: workspaceID, GoogleCompliant: true}
}

func (w *Watchdog) ListAllReputations() []ReputationSnapshot {
	w.mu.RLock()
	defer w.mu.RUnlock()
	out := make([]ReputationSnapshot, 0, len(w.reputation))
	for _, snap := range w.reputation {
		out = append(out, *snap)
	}
	return out
}

func (w *Watchdog) ListAllDMARCReports() []DMARCReportSummary {
	w.mu.RLock()
	defer w.mu.RUnlock()
	out := make([]DMARCReportSummary, 0)
	for _, list := range w.dmarcReports {
		out = append(out, list...)
	}
	return out
}

func (w *Watchdog) ListAllFeedback(limit int) []FeedbackEvent {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	out := make([]FeedbackEvent, 0, limit)
	for _, list := range w.feedbackLog {
		for _, ev := range list {
			out = append(out, ev)
			if len(out) >= limit {
				return out
			}
		}
	}
	return out
}

func max1(n int) int {
	if n < 1 {
		return 1
	}
	return n
}
