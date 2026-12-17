package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/send-it/sendit-core/internal/guardclient"
)

func TestPhase4AutomationsEnterpriseSSOBYOIPEFakturAndAuditChain(t *testing.T) {
	srv := newTestServer(func(_ guardclient.EvaluateRequest) guardclient.GuardVerdict {
		return guardclient.GuardVerdict{Verdict: "pass", Grade: "A", DeliverabilityScore: 98}
	})
	h := srv.Routes()

	// 1. Create Drip Automation Workflow & Fire Trigger Event
	wfBody := `{"name":"Welcome Flow","trigger_event":"user.signed_up","steps":[
		{"type":"send_email","from":"hi@acme.co.id","subject":"Welcome {{first_name}}","text_body":"Hello {{first_name}}"},
		{"type":"delay","delay_minutes":1440},
		{"type":"send_email","from":"hi@acme.co.id","subject":"Day 1 Check-in","text_body":"Need help?"}
	]}`
	reqWF := httptest.NewRequest(http.MethodPost, "/v1/automations", bytes.NewBufferString(wfBody))
	reqWF.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recWF := httptest.NewRecorder()
	h.ServeHTTP(recWF, reqWF)
	if recWF.Code != http.StatusCreated {
		t.Fatalf("create workflow failed: %d %s", recWF.Code, recWF.Body.String())
	}

	reqEv := httptest.NewRequest(http.MethodPost, "/v1/automations/events",
		bytes.NewBufferString(`{"event":"user.signed_up","recipient":"rina@gmail.com","properties":{"first_name":"Rina"}}`))
	reqEv.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recEv := httptest.NewRecorder()
	h.ServeHTTP(recEv, reqEv)
	if recEv.Code != http.StatusAccepted || !strings.Contains(recEv.Body.String(), `"triggered_runs":1`) {
		t.Fatalf("trigger automation event failed: %d %s", recEv.Code, recEv.Body.String())
	}

	// 2. Configure SAML 2.0 SSO + SCIM
	reqSSO := httptest.NewRequest(http.MethodPut, "/v1/enterprise/sso",
		bytes.NewBufferString(`{"provider":"okta","entity_id":"https://okta.acme.co.id/app/sendit","sso_url":"https://okta.acme.co.id/sso/saml","enforce_sso":true,"scim_enabled":true}`))
	reqSSO.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recSSO := httptest.NewRecorder()
	h.ServeHTTP(recSSO, reqSSO)
	if recSSO.Code != http.StatusOK || !strings.Contains(recSSO.Body.String(), "scim_live_") {
		t.Fatalf("configure SSO failed: %d %s", recSSO.Code, recSSO.Body.String())
	}

	// 3. Register BYOIP /24 + Pin EU GDPR Residency
	reqRes := httptest.NewRequest(http.MethodPut, "/v1/enterprise/residency",
		bytes.NewBufferString(`{"primary_region":"eu-central-1","zero_retention_otps":true}`))
	reqRes.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recRes := httptest.NewRecorder()
	h.ServeHTTP(recRes, reqRes)
	if recRes.Code != http.StatusOK || !strings.Contains(recRes.Body.String(), `"compliance_regime":"GDPR"`) {
		t.Fatalf("update residency failed: %d %s", recRes.Code, recRes.Body.String())
	}

	reqBYO := httptest.NewRequest(http.MethodPost, "/v1/enterprise/byoip",
		bytes.NewBufferString(`{"cidr":"198.51.100.0/24","asn":64512,"region":"eu-central-1"}`))
	reqBYO.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recBYO := httptest.NewRecorder()
	h.ServeHTTP(recBYO, reqBYO)
	if recBYO.Code != http.StatusCreated {
		t.Fatalf("register BYOIP failed: %d %s", recBYO.Code, recBYO.Body.String())
	}

	// 4. Export Indonesian Coretax e-Faktur (PMK 131/2024)
	reqEF := httptest.NewRequest(http.MethodPost, "/v1/billing/efaktur",
		bytes.NewBufferString(`{"invoice_number":"INV-2026-99","buyer_npwp":"0123.4567.8901.2345","buyer_name":"PT Nusantara Digital","harga_jual_idr":749000}`))
	reqEF.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recEF := httptest.NewRecorder()
	h.ServeHTTP(recEF, reqEF)
	if recEF.Code != http.StatusOK || !strings.Contains(recEF.Body.String(), `"kode_transaksi":"04"`) {
		t.Fatalf("efaktur export failed: %d %s", recEF.Code, recEF.Body.String())
	}

	// 5. Verify SHA-256 Tamper-Evident Audit Chain across all 5 enterprise actions
	reqAud := httptest.NewRequest(http.MethodGet, "/v1/enterprise/audit-logs/verify", nil)
	reqAud.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recAud := httptest.NewRecorder()
	h.ServeHTTP(recAud, reqAud)
	if recAud.Code != http.StatusOK || !strings.Contains(recAud.Body.String(), `"chain_valid":true`) || !strings.Contains(recAud.Body.String(), `"entries":5`) {
		t.Fatalf("expected valid 5-entry SHA-256 audit chain, got: %d %s", recAud.Code, recAud.Body.String())
	}
}
