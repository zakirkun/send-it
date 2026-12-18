package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/send-it/sendit-core/internal/infrastructure/guard"
)

func TestAdminComplianceKYCKumoRadarUUPDPDSARLegalHoldStatusAndPasskeys(t *testing.T) {
	srv := newTestServer(func(_ guard.EvaluateRequest) guard.GuardVerdict {
		return guard.GuardVerdict{Verdict: "pass", Grade: "A", DeliverabilityScore: 95}
	})
	h := srv.Routes()

	superToken, _ := loginAdminHelper(t, h, "superadmin@send-it.io", "SendItAdmin#2026")
	dpoToken, dpoMenus := loginAdminHelper(t, h, "dpo@send-it.io", "SendItDpo#2026")
	if dpoMenus != 5 {
		t.Fatalf("expected DPO persona to receive 5 dynamic SDUI menus (overview, kyc, tenants, privacy, audit), got %d", dpoMenus)
	}

	// DPO explicit deny on admin:mta:manage MUST reject IP provisioning (403)
	reqDPODenied := httptest.NewRequest(http.MethodPost, "/v1/admin/mta/ips",
		bytes.NewBufferString(`{"workspace_id":"ws_demo_01","ip_address":"203.0.113.90"}`))
	reqDPODenied.Header.Set("Authorization", "Bearer "+dpoToken)
	recDPODenied := httptest.NewRecorder()
	h.ServeHTTP(recDPODenied, reqDPODenied)
	if recDPODenied.Code != http.StatusForbidden {
		t.Fatalf("expected DPO blocked from admin:mta:manage, got %d", recDPODenied.Code)
	}

	// --- 1. Tenant KYC & Brand Lookalike Detector ---
	reqBrand := httptest.NewRequest(http.MethodGet, "/v1/admin/kyc/brand-check?domain=mand1ri-verifikasi.id", nil)
	reqBrand.Header.Set("Authorization", "Bearer "+superToken)
	recBrand := httptest.NewRecorder()
	h.ServeHTTP(recBrand, reqBrand)
	if recBrand.Code != http.StatusOK || !strings.Contains(recBrand.Body.String(), `"is_lookalike":true`) {
		t.Fatalf("expected homoglyph lookalike detection for mand1ri-verifikasi.id, got %d %s", recBrand.Code, recBrand.Body.String())
	}

	// Approve clean fintech KYC -> promotes ws_nusantara_pay to T2
	reqApproveKYC := httptest.NewRequest(http.MethodPost, "/v1/admin/kyc/kyc_id_fintech_01/decide",
		bytes.NewBufferString(`{"decision":"approve","target_tier":"T2","note":"Verified NPWP & corporate domain"}`))
	reqApproveKYC.Header.Set("Authorization", "Bearer "+superToken)
	recApproveKYC := httptest.NewRecorder()
	h.ServeHTTP(recApproveKYC, reqApproveKYC)
	if recApproveKYC.Code != http.StatusOK || srv.messages.GetTrustProfile("ws_nusantara_pay", "T0").TrustTier != "T2" {
		t.Fatalf("expected ws_nusantara_pay graduated to T2, got %d %s", recApproveKYC.Code, recApproveKYC.Body.String())
	}

	// Reject & Ban phishing KYC -> auto-freezes ws_risky_88
	reqBanKYC := httptest.NewRequest(http.MethodPost, "/v1/admin/kyc/kyc_suspect_phish_02/decide",
		bytes.NewBufferString(`{"decision":"reject_ban","note":"BCA brand impersonation on .xyz"}`))
	reqBanKYC.Header.Set("Authorization", "Bearer "+superToken)
	recBanKYC := httptest.NewRecorder()
	h.ServeHTTP(recBanKYC, reqBanKYC)
	if recBanKYC.Code != http.StatusOK || !srv.messages.GetTrustProfile("ws_risky_88", "T0").AutoFrozen {
		t.Fatalf("expected ws_risky_88 auto-frozen on KYC reject_ban, got %d %s", recBanKYC.Code, recBanKYC.Body.String())
	}

	// --- 2. KumoMTA Queues, Lua Traffic Shaping & Postmaster/SNDS Telemetry ---
	reqFlush := httptest.NewRequest(http.MethodPost, "/v1/admin/queues/flush",
		bytes.NewBufferString(`{"queue_name":"mkt-promo:ws_demo_01@outlook.com","reason":"Rate limit lifted"}`))
	reqFlush.Header.Set("Authorization", "Bearer "+superToken)
	recFlush := httptest.NewRecorder()
	h.ServeHTTP(recFlush, reqFlush)
	if recFlush.Code != http.StatusOK || !strings.Contains(recFlush.Body.String(), `"deferred_count":0`) {
		t.Fatalf("expected outlook.com queue flushed, got %d %s", recFlush.Code, recFlush.Body.String())
	}

	reqShape := httptest.NewRequest(http.MethodPut, "/v1/admin/queues/shaping",
		bytes.NewBufferString(`{"mx_domain":"gmail.com","max_connection_rate":"45/m","max_concurrent":15,"max_deliveries_per_conn":40,"retry_backoff":"10m"}`))
	reqShape.Header.Set("Authorization", "Bearer "+superToken)
	recShape := httptest.NewRecorder()
	h.ServeHTTP(recShape, reqShape)
	if recShape.Code != http.StatusOK || !strings.Contains(recShape.Body.String(), "max_connection_rate = '45/m'") {
		t.Fatalf("expected updated KumoMTA Lua shaping config, got %d %s", recShape.Code, recShape.Body.String())
	}

	reqSNDS := httptest.NewRequest(http.MethodPost, "/v1/admin/deliverability/snds",
		bytes.NewBufferString(`{"ip_address":"198.51.100.20","pool_name":"pool_mkt_shared_warm","color":"red","complaint_rate_pct":0.45,"spam_trap_hits":4,"filter_result":"Junked"}`))
	reqSNDS.Header.Set("Authorization", "Bearer "+superToken)
	recSNDS := httptest.NewRecorder()
	h.ServeHTTP(recSNDS, reqSNDS)
	if recSNDS.Code != http.StatusOK || !strings.Contains(recSNDS.Body.String(), `"trap_alarm":true`) {
		t.Fatalf("expected SNDS spam trap alarm, got %d %s", recSNDS.Code, recSNDS.Body.String())
	}

	// --- 3. DPO Persona: UU PDP 3x24h Breach War Room, Legal Hold Blocking DSAR Erasure, Certificate & Public Status ---
	reqBreach := httptest.NewRequest(http.MethodPost, "/v1/admin/privacy/breaches",
		bytes.NewBufferString(`{"title":"Unauthorized Webhook Log Export","severity":"critical","affected_workspaces":["ws_demo_01"],"exposed_data_types":["email_address","name"],"summary":"Misconfigured bucket ACL","mitigation_steps":"Revoked ACL and rotated keys"}`))
	reqBreach.Header.Set("Authorization", "Bearer "+dpoToken)
	recBreach := httptest.NewRecorder()
	h.ServeHTTP(recBreach, reqBreach)
	if recBreach.Code != http.StatusCreated || !strings.Contains(recBreach.Body.String(), "UU PDP Pasal 46") {
		t.Fatalf("expected 201 UU PDP breach with bilingual notices, got %d %s", recBreach.Code, recBreach.Body.String())
	}

	// Place PSE Komdigi Legal Hold on ws_demo_01
	reqHold := httptest.NewRequest(http.MethodPost, "/v1/admin/privacy/legal-holds",
		bytes.NewBufferString(`{"workspace_id":"ws_demo_01","authority":"PSE Komdigi","reference_code":"KOMDIGI-2026-404","reason":"Active cybercrime preservation order"}`))
	reqHold.Header.Set("Authorization", "Bearer "+dpoToken)
	recHold := httptest.NewRecorder()
	h.ServeHTTP(recHold, reqHold)
	var holdResp struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(recHold.Body.Bytes(), &holdResp)
	if recHold.Code != http.StatusCreated || holdResp.ID == "" {
		t.Fatalf("expected 201 Legal Hold created, got %d %s", recHold.Code, recHold.Body.String())
	}

	// Create DSAR Erasure -> MUST be blocked (409 legal_hold_active) while Legal Hold is active!
	reqDSAR := httptest.NewRequest(http.MethodPost, "/v1/admin/privacy/dsar",
		bytes.NewBufferString(`{"workspace_id":"ws_demo_01","subject_email":"user@jakarta.id","request_type":"erasure","regime":"UU_PDP"}`))
	reqDSAR.Header.Set("Authorization", "Bearer "+dpoToken)
	recDSAR := httptest.NewRecorder()
	h.ServeHTTP(recDSAR, reqDSAR)
	var dsarResp struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(recDSAR.Body.Bytes(), &dsarResp)

	reqFulfillBlocked := httptest.NewRequest(http.MethodPost, "/v1/admin/privacy/dsar/"+dsarResp.ID+"/fulfill", nil)
	reqFulfillBlocked.Header.Set("Authorization", "Bearer "+dpoToken)
	recFulfillBlocked := httptest.NewRecorder()
	h.ServeHTTP(recFulfillBlocked, reqFulfillBlocked)
	if recFulfillBlocked.Code != http.StatusConflict || !strings.Contains(recFulfillBlocked.Body.String(), "legal_hold_active") {
		t.Fatalf("expected 409 legal_hold_active blocking DSAR erasure, got %d %s", recFulfillBlocked.Code, recFulfillBlocked.Body.String())
	}

	// Lift Legal Hold -> Fulfill DSAR -> Receives SHA-256 Certificate of Erasure!
	reqLift := httptest.NewRequest(http.MethodPost, "/v1/admin/privacy/legal-holds/"+holdResp.ID+"/lift", nil)
	reqLift.Header.Set("Authorization", "Bearer "+dpoToken)
	h.ServeHTTP(httptest.NewRecorder(), reqLift)

	reqFulfillOK := httptest.NewRequest(http.MethodPost, "/v1/admin/privacy/dsar/"+dsarResp.ID+"/fulfill", nil)
	reqFulfillOK.Header.Set("Authorization", "Bearer "+dpoToken)
	recFulfillOK := httptest.NewRecorder()
	h.ServeHTTP(recFulfillOK, reqFulfillOK)
	if recFulfillOK.Code != http.StatusOK || !strings.Contains(recFulfillOK.Body.String(), "CERT-UU_PDP-") {
		t.Fatalf("expected 200 DSAR fulfilled with SHA-256 certificate, got %d %s", recFulfillOK.Code, recFulfillOK.Body.String())
	}

	// --- 4. Public Status Publisher (GET /v1/status) ---
	reqPub := httptest.NewRequest(http.MethodPost, "/v1/admin/incidents",
		bytes.NewBufferString(`{"title":"Jakarta SMTP Egress Latency","message":"Temporary routing reroute to Singapore POP","severity":"degraded","affected_components":["kumomta_jkt"]}`))
	reqPub.Header.Set("Authorization", "Bearer "+dpoToken)
	recPub := httptest.NewRecorder()
	h.ServeHTTP(recPub, reqPub)
	var incResp struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(recPub.Body.Bytes(), &incResp)

	reqStatus1 := httptest.NewRequest(http.MethodGet, "/v1/status", nil)
	recStatus1 := httptest.NewRecorder()
	h.ServeHTTP(recStatus1, reqStatus1)
	if recStatus1.Code != http.StatusOK || !strings.Contains(recStatus1.Body.String(), `"status":"degraded"`) {
		t.Fatalf("expected public /v1/status degraded, got %d %s", recStatus1.Code, recStatus1.Body.String())
	}

	reqRes := httptest.NewRequest(http.MethodPost, "/v1/admin/incidents/"+incResp.ID+"/resolve", nil)
	reqRes.Header.Set("Authorization", "Bearer "+dpoToken)
	h.ServeHTTP(httptest.NewRecorder(), reqRes)

	reqStatus2 := httptest.NewRequest(http.MethodGet, "/v1/status", nil)
	recStatus2 := httptest.NewRecorder()
	h.ServeHTTP(recStatus2, reqStatus2)
	if !strings.Contains(recStatus2.Body.String(), `"status":"operational"`) {
		t.Fatalf("expected public /v1/status operational after resolve, got %s", recStatus2.Body.String())
	}

	// --- 5. FIDO2 / WebAuthn Passkey Enrollment & Revocation + Audit Chain Verification ---
	reqPK := httptest.NewRequest(http.MethodPost, "/v1/admin/security/passkeys",
		bytes.NewBufferString(`{"admin_email":"dpo@send-it.io","label":"YubiKey 5 Nano Legal","transports":["usb"]}`))
	reqPK.Header.Set("Authorization", "Bearer "+superToken)
	recPK := httptest.NewRecorder()
	h.ServeHTTP(recPK, reqPK)
	if recPK.Code != http.StatusCreated || !strings.Contains(recPK.Body.String(), "YubiKey 5 Nano Legal") {
		t.Fatalf("expected 201 passkey registered, got %d %s", recPK.Code, recPK.Body.String())
	}

	reqVerify := httptest.NewRequest(http.MethodGet, "/v1/admin/audit-logs/verify", nil)
	reqVerify.Header.Set("Authorization", "Bearer "+dpoToken)
	recVerify := httptest.NewRecorder()
	h.ServeHTTP(recVerify, reqVerify)
	if recVerify.Code != http.StatusOK || !strings.Contains(recVerify.Body.String(), `"chain_valid":true`) {
		t.Fatalf("expected intact SHA-256 audit chain, got %d %s", recVerify.Code, recVerify.Body.String())
	}
}
