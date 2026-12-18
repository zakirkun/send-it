package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/send-it/sendit-core/internal/infrastructure/crypto/tracking"
	"github.com/send-it/sendit-core/internal/infrastructure/guard"
)

func TestSprint0SecurityRegressions(t *testing.T) {
	srv := newTestServer(func(_ guard.EvaluateRequest) guard.GuardVerdict {
		return guard.GuardVerdict{Verdict: "pass", Grade: "A", DeliverabilityScore: 96}
	})
	h := srv.Routes()

	// S1-01: Self-registered customer (owner with ["*"]) CANNOT access /v1/admin/domains
	reqReg := httptest.NewRequest(http.MethodPost, "/v1/user/auth/register",
		bytes.NewBufferString(`{"email":"attacker@evil.test","full_name":"Attacker","password":"StrongPass#2026","workspace_name":"Evil Corp"}`))
	recReg := httptest.NewRecorder()
	h.ServeHTTP(recReg, reqReg)
	if recReg.Code != http.StatusCreated {
		t.Fatalf("register failed: %d %s", recReg.Code, recReg.Body.String())
	}
	var regResp struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(recReg.Body.Bytes(), &regResp)

	reqAdminTakeover := httptest.NewRequest(http.MethodGet, "/v1/admin/domains", nil)
	reqAdminTakeover.Header.Set("Authorization", "Bearer "+regResp.Token)
	recAdminTakeover := httptest.NewRecorder()
	h.ServeHTTP(recAdminTakeover, reqAdminTakeover)
	if recAdminTakeover.Code != http.StatusUnauthorized && recAdminTakeover.Code != http.StatusForbidden {
		t.Fatalf("S1-01 REGRESSION: customer token accessed /v1/admin/domains with status %d", recAdminTakeover.Code)
	}

	// S1-02: Customer CANNOT drain shared platform IP 198.51.100.10
	reqDrainShared := httptest.NewRequest(http.MethodPost, "/v1/ip-pools/198.51.100.10/drain", nil)
	reqDrainShared.Header.Set("Authorization", "Bearer "+regResp.Token)
	recDrainShared := httptest.NewRecorder()
	h.ServeHTTP(recDrainShared, reqDrainShared)
	if recDrainShared.Code != http.StatusNotFound {
		t.Fatalf("S1-02 REGRESSION: customer drained shared platform IP: %d %s", recDrainShared.Code, recDrainShared.Body.String())
	}

	// S1-03: Scope escalation & expiring JIT keys & SMTP keys rejected on HTTP
	_, restrictedKey, err := srv.apiKeys.IssueKey("ws_dev_default", "T2", "Key Mgr Only", "api", "sk_live_", []string{"keys:manage"}, nil)
	if err != nil {
		t.Fatalf("issue restricted key: %v", err)
	}
	reqEscalate := httptest.NewRequest(http.MethodPost, "/v1/api-keys",
		bytes.NewBufferString(`{"name":"Escalated","key_type":"api","scopes":["*"]}`))
	reqEscalate.Header.Set("Authorization", "Bearer "+restrictedKey)
	recEscalate := httptest.NewRecorder()
	h.ServeHTTP(recEscalate, reqEscalate)
	if recEscalate.Code != http.StatusForbidden {
		t.Fatalf("S1-03 REGRESSION: restricted key escalated to '*': %d %s", recEscalate.Code, recEscalate.Body.String())
	}

	_, smtpOnlyKey, _ := srv.apiKeys.IssueKey("ws_dev_default", "T2", "SMTP Relay", "smtp", "sk_live_", []string{"emails:send"}, nil)
	reqSMTPOnHTTP := httptest.NewRequest(http.MethodGet, "/v1/domains", nil)
	reqSMTPOnHTTP.Header.Set("Authorization", "Bearer "+smtpOnlyKey)
	recSMTPOnHTTP := httptest.NewRecorder()
	h.ServeHTTP(recSMTPOnHTTP, reqSMTPOnHTTP)
	if recSMTPOnHTTP.Code != http.StatusForbidden {
		t.Fatalf("S1-03 REGRESSION: smtp key accepted on HTTP API: %d %s", recSMTPOnHTTP.Code, recSMTPOnHTTP.Body.String())
	}

	_, expKey, _ := srv.apiKeys.IssueExpiringKey("ws_dev_default", "T2", "Short JIT", "api", "sk_test_", []string{"emails:read"}, nil, 1*time.Millisecond)
	time.Sleep(10 * time.Millisecond)
	if _, ok := srv.apiKeys.VerifyKey(expKey); ok {
		t.Fatalf("S1-03 REGRESSION: expired JIT key still verified as valid")
	}

	// S1-05: Tracking token purpose binding + open redirect hardening
	openTok, _ := srv.tracking.Encode(tracking.TokenPayload{
		Purpose: tracking.PurposeOpen, WorkspaceID: "ws_dev_default", MessageID: "m1", Email: "u@example.com",
	})
	reqCrossReplay := httptest.NewRequest(http.MethodPost, "/t/unsub/"+openTok, nil)
	recCrossReplay := httptest.NewRecorder()
	h.ServeHTTP(recCrossReplay, reqCrossReplay)
	if recCrossReplay.Code != http.StatusBadRequest {
		t.Fatalf("S1-05 REGRESSION: open token accepted on /t/unsub: %d", recCrossReplay.Code)
	}
	if tracking.IsSafeRedirectURL("https://trusted.com@evil.com/phish") || tracking.IsSafeRedirectURL("javascript:alert(1)") {
		t.Fatalf("S1-05 REGRESSION: unsafe redirect URL passed IsSafeRedirectURL")
	}

	// S1-06: Admin-frozen / chargeback-frozen workspace CANNOT self-unfreeze or reset billing status
	frozen := true
	srv.messages.SetTrustProfileAdmin("ws_dev_default", "T0", &frozen, "Abuse freeze")
	reqSelfUnfreeze := httptest.NewRequest(http.MethodPost, "/v1/trust/unfreeze", nil)
	reqSelfUnfreeze.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recSelfUnfreeze := httptest.NewRecorder()
	h.ServeHTTP(recSelfUnfreeze, reqSelfUnfreeze)
	if recSelfUnfreeze.Code != http.StatusForbidden {
		t.Fatalf("S1-06 REGRESSION: admin-frozen tenant self-unfroze: %d %s", recSelfUnfreeze.Code, recSelfUnfreeze.Body.String())
	}
	unfrozen := false
	srv.messages.SetTrustProfileAdmin("ws_dev_default", "T2", &unfrozen, "")

	_, _ = srv.billing.SetStatus("ws_dev_default", "chargeback_frozen")
	reqResetBilling := httptest.NewRequest(http.MethodPost, "/v1/billing/subscription",
		bytes.NewBufferString(`{"plan_code":"scale","currency":"USD"}`))
	reqResetBilling.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recResetBilling := httptest.NewRecorder()
	h.ServeHTTP(recResetBilling, reqResetBilling)
	if recResetBilling.Code != http.StatusForbidden {
		t.Fatalf("S1-06 REGRESSION: chargeback_frozen tenant self-reset subscription: %d %s", recResetBilling.Code, recResetBilling.Body.String())
	}
	_, _ = srv.billing.SetStatus("ws_dev_default", "active")

	// S1-10: Legal hold blocks customer DSAR erasure + Admin DSAR erasure ADDS suppression (does not remove!)
	aud, _ := srv.audiences.CreateAudience("ws_dev_default", "List A", "Jakarta", false)
	cnt, _ := srv.audiences.UpsertContact("ws_dev_default", aud.ID, "subject@example.id", "Siti", "Rahma", "id-ID", "explicit_opt_in", "api", "127.0.0.1", nil)
	lh, _ := srv.compliance.CreateLegalHold("ws_dev_default", "Komdigi", "REF-001", "Investigation", "dpo@send-it.io")

	reqEraseHeld := httptest.NewRequest(http.MethodDelete, "/v1/contacts/"+cnt.ID+"/erase", nil)
	reqEraseHeld.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recEraseHeld := httptest.NewRecorder()
	h.ServeHTTP(recEraseHeld, reqEraseHeld)
	if recEraseHeld.Code != http.StatusConflict {
		t.Fatalf("S1-10 REGRESSION: customer DSAR erased contact under active Legal Hold: %d %s", recEraseHeld.Code, recEraseHeld.Body.String())
	}
	_, _ = srv.compliance.LiftLegalHold(lh.ID, "dpo@send-it.io")

	adminToken, _ := loginAdminHelper(t, h, "superadmin@send-it.io", "SendItAdmin#2026")
	dsar, _ := srv.compliance.CreateDSAR("ws_dev_default", "erased-user@example.id", "erasure", "UU_PDP")
	reqFulfill := httptest.NewRequest(http.MethodPost, "/v1/admin/privacy/dsar/"+dsar.ID+"/fulfill", nil)
	reqFulfill.Header.Set("Authorization", "Bearer "+adminToken)
	recFulfill := httptest.NewRecorder()
	h.ServeHTTP(recFulfill, reqFulfill)
	if recFulfill.Code != http.StatusOK {
		t.Fatalf("admin DSAR fulfill failed: %d %s", recFulfill.Code, recFulfill.Body.String())
	}
	if _, suppressed := srv.messages.GetSuppression("ws_dev_default", "erased-user@example.id"); !suppressed {
		t.Fatalf("S1-10 REGRESSION: DSAR erasure did not suppress erased data subject")
	}

	// S1-16: Fail-closed Midtrans & Stripe webhooks when secrets unset
	reqMidtrans := httptest.NewRequest(http.MethodPost, "/v1/billing/webhooks/midtrans",
		bytes.NewBufferString(`{"order_id":"ord_1","status_code":"200","gross_amount":"100000"}`))
	recMidtrans := httptest.NewRecorder()
	h.ServeHTTP(recMidtrans, reqMidtrans)
	if recMidtrans.Code != http.StatusServiceUnavailable {
		t.Fatalf("S1-16 REGRESSION: Midtrans webhook failed open without secret: %d", recMidtrans.Code)
	}

	// S2-01: Unregistered/spoofed domain MUST be blocked when ENFORCE_DOMAIN_APPROVAL=true
	t.Setenv("ENFORCE_DOMAIN_APPROVAL", "true")
	reqSpoof := httptest.NewRequest(http.MethodPost, "/v1/emails",
		bytes.NewBufferString(`{"from":"ceo@bca.co.id","to":["victim@gmail.com"],"subject":"Urgent","text":"Wire money"}`))
	reqSpoof.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recSpoof := httptest.NewRecorder()
	h.ServeHTTP(recSpoof, reqSpoof)
	if recSpoof.Code != http.StatusForbidden || !strings.Contains(recSpoof.Body.String(), "domain_not_approved") {
		t.Fatalf("S2-01 REGRESSION: unregistered spoofed domain bypassed ENFORCE_DOMAIN_APPROVAL=true: %d %s", recSpoof.Code, recSpoof.Body.String())
	}

	// S4-01: Lua injection in KumoMTA shaping & XSS/javascript: injection in Visual Block Builder rejected
	reqLuaInj := httptest.NewRequest(http.MethodPut, "/v1/admin/queues/shaping",
		bytes.NewBufferString(`{"mx_domain":"gmail.com'] = {}; os.execute('id'); --","max_concurrent":10,"max_connection_rate":"10/m","retry_backoff":"5m"}`))
	reqLuaInj.Header.Set("Authorization", "Bearer "+adminToken)
	recLuaInj := httptest.NewRecorder()
	h.ServeHTTP(recLuaInj, reqLuaInj)
	if recLuaInj.Code != http.StatusBadRequest {
		t.Fatalf("S4-01 REGRESSION: Lua injection payload accepted: %d %s", recLuaInj.Code, recLuaInj.Body.String())
	}

	reqXSS := httptest.NewRequest(http.MethodPost, "/v1/builder/compile",
		bytes.NewBufferString(`{"brand_name":"Test","accent_color":"#10b981\"><script>alert(1)</script>","blocks":[{"type":"cta_button","button_label":"Click","button_url":"javascript:alert(1)"}]}`))
	reqXSS.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recXSS := httptest.NewRecorder()
	h.ServeHTTP(recXSS, reqXSS)
	if recXSS.Code != http.StatusBadRequest {
		t.Fatalf("S4-01 REGRESSION: javascript: URL in visual builder accepted: %d %s", recXSS.Code, recXSS.Body.String())
	}
}
