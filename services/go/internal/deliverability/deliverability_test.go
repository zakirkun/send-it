package deliverability

import (
	"context"
	"errors"
	"net"
	"testing"
)

func TestRBLWatchdogDetectsListedIPv4(t *testing.T) {
	wd := NewWatchdog()
	wd.lookupIPFn = func(_ context.Context, host string) ([]net.IP, error) {
		if host == "50.113.0.203.zen.spamhaus.org" {
			return []net.IP{net.ParseIP("127.0.0.2")}, nil
		}
		return nil, errors.New("nxdomain")
	}

	rep, err := wd.CheckRBL(context.Background(), "203.0.113.50")
	if err != nil {
		t.Fatalf("check rbl: %v", err)
	}
	if rep.Status != "listed" || rep.ListedCount != 1 {
		t.Fatalf("expected 1 listing on zen.spamhaus.org, got %+v", rep)
	}
}

func TestParseDMARCRUAXMLAndFeedbackCircuitBreaker(t *testing.T) {
	wd := NewWatchdog()
	sampleXML := `<?xml version="1.0" encoding="UTF-8"?>
<feedback>
  <report_metadata><org_name>google.com</org_name><report_id>rpt-2026-12</report_id></report_metadata>
  <policy_published><domain>acme.co.id</domain><p>quarantine</p><adkim>r</adkim><aspf>r</aspf></policy_published>
  <record>
    <row><source_ip>198.51.100.10</source_ip><count>950</count>
      <policy_evaluated><disposition>none</disposition><dkim>pass</dkim><spf>pass</spf></policy_evaluated>
    </row>
  </record>
  <record>
    <row><source_ip>203.0.113.99</source_ip><count>50</count>
      <policy_evaluated><disposition>quarantine</disposition><dkim>fail</dkim><spf>fail</spf></policy_evaluated>
    </row>
  </record>
</feedback>`

	sum, err := wd.ParseDMARCRUA("ws_1", []byte(sampleXML))
	if err != nil {
		t.Fatalf("parse dmarc xml: %v", err)
	}
	if sum.TotalMessages != 1000 || sum.AlignedPassRate != 95.0 || sum.ReporterOrg != "google.com" {
		t.Fatalf("unexpected DMARC RUA summary: %+v", sum)
	}

	// Policy bounce 5.7.26 must NOT auto-suppress recipient
	evPol, _, suppressPol := wd.ClassifyAndRecordFeedback("ws_1", "user@gmail.com", "5.7.26", "", "google", 1000)
	if evPol.EventType != "policy_bounce" || suppressPol {
		t.Fatalf("5.7.26 policy bounce must not suppress recipient: %+v", evPol)
	}

	// 3 complaints out of 500 delivered = 0.6% -> trips 0.3% Google/Yahoo Circuit Breaker
	var snap ReputationSnapshot
	for i := 0; i < 3; i++ {
		_, snap, _ = wd.ClassifyAndRecordFeedback("ws_1", "angry@gmail.com", "", "spam_complaint", "google", 500)
	}
	if snap.GoogleCompliant || !snap.CircuitBreakerTrip {
		t.Fatalf("expected 0.3%% complaint circuit breaker trip, got %+v", snap)
	}
}
