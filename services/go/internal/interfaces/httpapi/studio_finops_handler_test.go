package httpapi

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/send-it/sendit-core/internal/infrastructure/guard"
)

func TestStudioFinOpsVisualBuilderSTOBillingSIEMAndMCP(t *testing.T) {
	srv := newTestServer(func(_ guard.EvaluateRequest) guard.GuardVerdict {
		return guard.GuardVerdict{Verdict: "pass", Grade: "A", DeliverabilityScore: 98}
	})
	h := srv.Routes()
	authKey := "Bearer sk_test_dev_sendit_001"

	// --- 1. Visual Block Email Builder: Compile & Save directly into Versioned Template Studio ---
	reqSaveTpl := httptest.NewRequest(http.MethodPost, "/v1/builder/save-template",
		bytes.NewBufferString(`{"slug":"harbolnas-promo","name":"Harbolnas 12.12","subject":"Diskon Spesial 12.12!","brand_name":"Acme ID","accent_color":"#10b981","locale":"id","publish":true,"blocks":[{"id":"1","type":"header","heading":"Acme Store"},{"id":"2","type":"hero","heading":"Flash Sale 12.12","body":"Hemat hingga 50% hari ini."},{"id":"3","type":"cta_button","button_label":"Belanja Sekarang","button_url":"https://acme.co.id/1212"},{"id":"4","type":"compliance_footer","body":"PT Acme Teknologi Nusantara"}]}`))
	reqSaveTpl.Header.Set("Authorization", authKey)
	recSaveTpl := httptest.NewRecorder()
	h.ServeHTTP(recSaveTpl, reqSaveTpl)
	if recSaveTpl.Code != http.StatusCreated || !strings.Contains(recSaveTpl.Body.String(), "harbolnas-promo") || !strings.Contains(recSaveTpl.Body.String(), "Atur Preferensi") {
		t.Fatalf("expected 201 visual builder saved template, got %d %s", recSaveTpl.Code, recSaveTpl.Body.String())
	}

	// --- 2. AI Send-Time Optimization (STO) 24-hour Planner ---
	reqSTO := httptest.NewRequest(http.MethodPost, "/v1/sto/plan",
		bytes.NewBufferString(`{"timezone":"Asia/Jakarta","recipients":["vip@nusantara.co.id","new-buyer@gmail.com"]}`))
	reqSTO.Header.Set("Authorization", authKey)
	recSTO := httptest.NewRecorder()
	h.ServeHTTP(recSTO, reqSTO)
	if recSTO.Code != http.StatusOK || !strings.Contains(recSTO.Body.String(), `"total_recipients":2`) || !strings.Contains(recSTO.Body.String(), "expected_open_lift_pct") {
		t.Fatalf("expected 200 AI STO plan, got %d %s", recSTO.Code, recSTO.Body.String())
	}

	// --- 3. Self-Service Billing Forecast, Spend Cap, PKP NPWP Tax Profile & Auto e-Faktur ---
	reqTax := httptest.NewRequest(http.MethodPut, "/v1/billing/tax-profile",
		bytes.NewBufferString(`{"company_legal_name":"PT Nusantara Karya Digital","npwp_16":"0987654321098765","tax_address":"SCBD Jakarta","is_pkp":true,"billing_email":"tax@nusantara.co.id"}`))
	reqTax.Header.Set("Authorization", authKey)
	recTax := httptest.NewRecorder()
	h.ServeHTTP(recTax, reqTax)
	if recTax.Code != http.StatusOK || !strings.Contains(recTax.Body.String(), "0987654321098765") {
		t.Fatalf("expected 200 tax profile saved, got %d %s", recTax.Code, recTax.Body.String())
	}

	reqCap := httptest.NewRequest(http.MethodPut, "/v1/billing/spend-cap",
		bytes.NewBufferString(`{"enabled":true,"currency":"IDR","hard_cap_minor":2000000,"alert_at_pct":80,"pause_broadcasts_on_cap":true}`))
	reqCap.Header.Set("Authorization", authKey)
	if recCap := httptest.NewRecorder(); func() int { h.ServeHTTP(recCap, reqCap); return recCap.Code }() != http.StatusOK {
		t.Fatalf("expected 200 spend cap saved")
	}

	reqSub := httptest.NewRequest(http.MethodPost, "/v1/billing/subscription",
		bytes.NewBufferString(`{"plan_code":"growth","currency":"IDR","gateway":"midtrans"}`))
	reqSub.Header.Set("Authorization", authKey)
	if recSub := httptest.NewRecorder(); func() int { h.ServeHTTP(recSub, reqSub); return recSub.Code }() != http.StatusOK {
		t.Fatalf("expected 200 growth IDR subscription before self-serve e-Faktur")
	}

	reqEF := httptest.NewRequest(http.MethodPost, "/v1/billing/self-serve/efaktur", nil)
	reqEF.Header.Set("Authorization", authKey)
	recEF := httptest.NewRecorder()
	h.ServeHTTP(recEF, reqEF)
	if recEF.Code != http.StatusOK || !strings.Contains(recEF.Body.String(), `"buyer_npwp_16":"0987654321098765"`) || !strings.Contains(recEF.Body.String(), `"kode_transaksi":"04"`) {
		t.Fatalf("expected 200 self-serve Coretax e-Faktur from saved NPWP, got %d %s", recEF.Code, recEF.Body.String())
	}

	// --- 4. SIEM Audit Log Export (CEF + NDJSON) & AI-Agent MCP Manifest ---
	reqSIEM := httptest.NewRequest(http.MethodGet, "/v1/enterprise/audit-logs/export?format=cef", nil)
	reqSIEM.Header.Set("Authorization", authKey)
	recSIEM := httptest.NewRecorder()
	h.ServeHTTP(recSIEM, reqSIEM)
	if recSIEM.Code != http.StatusOK || !strings.Contains(recSIEM.Body.String(), "CEF:0|SendIt|EmailSaaS|1.0|") {
		t.Fatalf("expected 200 CEF SIEM export, got %d %s", recSIEM.Code, recSIEM.Body.String())
	}

	reqMCP := httptest.NewRequest(http.MethodGet, "/v1/developer/mcp-manifest", nil)
	reqMCP.Header.Set("Authorization", authKey)
	recMCP := httptest.NewRecorder()
	h.ServeHTTP(recMCP, reqMCP)
	if recMCP.Code != http.StatusOK || !strings.Contains(recMCP.Body.String(), "send-it-email-mcp") || !strings.Contains(recMCP.Body.String(), "send_transactional_email") {
		t.Fatalf("expected 200 MCP agent manifest, got %d %s", recMCP.Code, recMCP.Body.String())
	}
}
