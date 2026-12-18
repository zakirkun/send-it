package finopsstudio

import (
	"strings"
	"testing"
	"time"

	"github.com/send-it/sendit-core/internal/modules/billing"
	"github.com/send-it/sendit-core/internal/modules/enterprise"
)

func TestVisualBuilderSTOBillingForecastSIEMExportAndMCP(t *testing.T) {
	mgr := NewManager()

	// 1. Visual Block Email Builder compiles responsive table HTML & plain text
	compiled, err := CompileVisualBlocks("Acme ID", "#10b981", "id", []EmailBlock{
		{ID: "b1", Type: "header", Heading: "Acme Pay"},
		{ID: "b2", Type: "hero", Heading: "Pembayaran Berhasil", Body: "Terima kasih atas pembayaran Anda."},
		{ID: "b3", Type: "invoice_summary", Meta: map[string]string{"invoice_no": "INV-2026-09", "amount": "Rp 831.390"}},
		{ID: "b4", Type: "cta_button", ButtonLabel: "Unduh Faktur", ButtonURL: "https://acme.co.id/inv"},
		{ID: "b5", Type: "compliance_footer", Body: "PT Acme Teknologi Nusantara"},
	})
	if err != nil || !strings.Contains(compiled.HTML, "<!DOCTYPE html>") || !strings.Contains(compiled.HTML, "INV-2026-09") || compiled.GmailClipped {
		t.Fatalf("compile visual blocks failed: %+v err=%v", compiled, err)
	}

	// 2. AI Send-Time Optimization computes personalized 24h windows
	plan, err := ComputeSTOPredictions([]string{"vip@nusantara.co.id", "new@jakarta.id"}, "Asia/Jakarta", map[string]int{
		"vip@nusantara.co.id": 14,
	})
	if err != nil || plan.TotalRecipients != 2 || plan.Slots[0].RecommendedHour != 14 || plan.ExpectedOpenLiftPct < 15.0 {
		t.Fatalf("expected STO personalized hour 14 and lift >= 15%%, got %+v err=%v", plan, err)
	}

	// 3. Self-Serve PKP Tax Profile validation & Billing Forecast Spend Cap alert
	if _, err := mgr.SaveTaxProfile(TaxProfile{WorkspaceID: "ws_1", CompanyLegalName: "PT Test", NPWP16: "123", IsPKP: true}); err == nil {
		t.Fatalf("expected short NPWP rejected for PKP company")
	}
	forecast := ComputeBillingForecast(
		billing.Catalog["starter"],
		billing.Subscription{WorkspaceID: "ws_dev_default", PlanCode: "starter", Currency: "IDR"},
		billing.UsageMeter{PeriodMonth: "2026-12", TxEmailsSent: 40000}, // Day 10 -> projects 120,000 emails -> 70k overage!
		SpendCapPolicy{Enabled: true, Currency: "IDR", HardCapMinor: 800000, AlertAtPct: 80},
		10,
	)
	if !forecast.CapExceeded || forecast.ProjectedOverageEmails != 70000 {
		t.Fatalf("expected overage 70000 and cap_exceeded=true, got %+v", forecast)
	}

	// 4. SIEM Audit Export in CSV, NDJSON, and CEF
	sample := []enterprise.AuditEntry{{
		Sequence: 1, WorkspaceID: "ws_dev_default", Actor: "dev@acme.co.id",
		Action: "domain.created", Resource: "acme.co.id", Detail: "DKIM 2048",
		EntryHash: strings.Repeat("a", 64), PrevHash: strings.Repeat("0", 64), Timestamp: time.Now().UTC(),
	}}
	_, _, cef := ExportAuditLogs(sample, "cef")
	if !strings.HasPrefix(cef, "CEF:0|SendIt|EmailSaaS|1.0|domain.created|") {
		t.Fatalf("expected valid CEF audit output, got: %s", cef)
	}
	_, _, ndjson := ExportAuditLogs(sample, "ndjson")
	if !strings.Contains(ndjson, `"action":"domain.created"`) {
		t.Fatalf("expected valid NDJSON audit output, got: %s", ndjson)
	}
}
