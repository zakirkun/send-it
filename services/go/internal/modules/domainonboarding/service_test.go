package domainonboarding

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestCreateDomainGenerates2048BitDKIMAndHidesPrivateKey(t *testing.T) {
	mgr := NewManager()

	// Public freemail domains must be rejected during onboarding
	if _, err := mgr.Create("ws_1", "gmail.com"); err == nil {
		t.Fatalf("expected public freemail domain gmail.com to be rejected")
	}

	dom, err := mgr.CreateOnboarding("ws_1", CreateRequest{
		DomainName:    "mail.acme.co.id",
		StreamPurpose: "transactional",
		UseCaseNotes:  "OTP and invoice receipts for Acme Indonesia",
		RequestedBy:   "founder@acme.co.id",
	})
	if err != nil {
		t.Fatalf("create domain: %v", err)
	}
	if len(dom.Records) != 6 || dom.OnboardingStatus != StatusDraftDNSPending {
		t.Fatalf("expected 6 DNS records and draft_dns_pending, got len=%d status=%s", len(dom.Records), dom.OnboardingStatus)
	}

	// Ensure private PEM is stripped from JSON serialization
	rawJSON, _ := json.Marshal(dom)
	if strings.Contains(string(rawJSON), "BEGIN RSA PRIVATE KEY") {
		t.Fatalf("private key leaked into JSON response!")
	}

	// Simulate live Ownership TXT + DKIM TXT + Return-Path CNAME DNS lookups
	mgr.txtFn = func(_ context.Context, name string) ([]string, error) {
		switch name {
		case "_sendit-verify.mail.acme.co.id":
			return []string{dom.VerificationToken}, nil
		case "s1._domainkey.mail.acme.co.id":
			return []string{dom.Records[1].Value}, nil
		default:
			return nil, nil
		}
	}
	mgr.cnameFn = func(_ context.Context, name string) (string, error) {
		if name == "bounces.mail.acme.co.id" {
			return "return.send-it.io.", nil
		}
		return "", nil
	}

	verified, err := mgr.Verify(context.Background(), "ws_1", dom.ID)
	if err != nil {
		t.Fatalf("verify domain: %v", err)
	}
	if !verified.IsVerified || verified.OnboardingStatus != StatusDNSVerifiedPendingAdmin {
		t.Fatalf("expected verified domain to transition to dns_verified_pending_admin, got %+v", verified)
	}

	// Admin Approve -> Transitions to approved_live on pool_tx_shared_warm
	approved, err := mgr.AdminApprove(dom.ID, AdminApproveRequest{
		AdminActor:   "admin@send-it.io",
		AssignedPool: "pool_tx_shared_warm",
		ReviewNotes:  "KYB verified, clean domain history",
	})
	if err != nil || approved.OnboardingStatus != StatusApprovedLive || approved.AssignedPool != "pool_tx_shared_warm" {
		t.Fatalf("expected approved_live domain, got %+v err=%v", approved, err)
	}

	// Another tenant cannot hijack an actively approved domain
	if _, err := mgr.Create("ws_other", "mail.acme.co.id"); err == nil {
		t.Fatalf("expected duplicate approved domain across workspaces to be blocked")
	}

	// Admin Suspend
	susp, err := mgr.AdminSuspend(dom.ID, "secops@send-it.io", "High bounce spike")
	if err != nil || susp.OnboardingStatus != StatusSuspended {
		t.Fatalf("expected suspended status, got %+v err=%v", susp, err)
	}
}
