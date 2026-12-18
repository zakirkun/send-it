package verifier

import (
	"context"
	"errors"
	"net"
	"testing"
)

func TestVerifyCatchesTypoDisposableCatchAllAndDeliverable(t *testing.T) {
	eng := NewEngine("verify.send-it.io")
	eng.MXLookupFn = func(_ context.Context, domain string) ([]*net.MX, error) {
		if domain == "gmial.com" {
			return nil, errors.New("no such host")
		}
		return []*net.MX{{Host: "mx." + domain + ".", Pref: 10}}, nil
	}
	eng.SMTPProbeFn = func(_ context.Context, _, email string) (SMTPProbeResult, error) {
		switch email {
		case "budi@acme.co.id":
			return SMTPProbeResult{Deliverable: true, CatchAll: false, RFCStatus: "2.1.5"}, nil
		case "anything@catchall.id":
			return SMTPProbeResult{Deliverable: true, CatchAll: true, RFCStatus: "2.1.5"}, nil
		default:
			return SMTPProbeResult{Deliverable: false, RFCStatus: "5.1.1"}, nil
		}
	}

	typoRes := eng.Verify(context.Background(), "budi@gmial.com", true)
	if typoRes.Verdict != "undeliverable" || typoRes.DidYouMean != "budi@gmail.com" {
		t.Fatalf("expected typo suggestion budi@gmail.com, got %+v", typoRes)
	}

	deaRes := eng.Verify(context.Background(), "spam@mailinator.com", false)
	if !deaRes.Checks.IsDisposable || deaRes.Verdict != "risky" {
		t.Fatalf("expected disposable email risky, got %+v", deaRes)
	}

	caRes := eng.Verify(context.Background(), "anything@catchall.id", true)
	if !caRes.Checks.IsCatchAll || caRes.Verdict != "risky" {
		t.Fatalf("expected catch-all risky, got %+v", caRes)
	}

	okRes := eng.Verify(context.Background(), "budi@acme.co.id", true)
	if okRes.Verdict != "deliverable" || !okRes.Checks.SMTPDeliverable || okRes.RiskScore > 15 {
		t.Fatalf("expected clean deliverable result, got %+v", okRes)
	}
}
