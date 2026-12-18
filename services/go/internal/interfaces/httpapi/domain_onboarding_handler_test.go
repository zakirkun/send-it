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

func TestUserAndAdminDomainOnboardingFullLifecycle(t *testing.T) {
	srv := newTestServer(func(_ guard.EvaluateRequest) guard.GuardVerdict {
		return guard.GuardVerdict{Verdict: "pass", Grade: "A", DeliverabilityScore: 97}
	})
	h := srv.Routes()

	// Issue a restricted non-admin user key (only domains:manage + emails:send, NO admin:domains)
	_, userKey, err := srv.apiKeys.IssueKey("ws_dev_sandbox", "T0", "Tenant User Key", "api", "sk_live_", []string{"domains:manage", "emails:send"}, nil)
	if err != nil {
		t.Fatalf("issue user key: %v", err)
	}

	// 1. User tries to onboard public freemail -> rejected (400)
	reqFree := httptest.NewRequest(http.MethodPost, "/v1/domains", bytes.NewBufferString(`{"domain_name":"gmail.com"}`))
	reqFree.Header.Set("Authorization", "Bearer "+userKey)
	recFree := httptest.NewRecorder()
	h.ServeHTTP(recFree, reqFree)
	if recFree.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 rejecting gmail.com, got %d", recFree.Code)
	}

	// 2. User registers custom domain with purpose & use-case notes -> draft_dns_pending
	reqCreate := httptest.NewRequest(http.MethodPost, "/v1/domains",
		bytes.NewBufferString(`{"domain_name":"mail.tokokita.id","stream_purpose":"transactional","use_case_notes":"OTP & Payment receipts"}`))
	reqCreate.Header.Set("Authorization", "Bearer "+userKey)
	recCreate := httptest.NewRecorder()
	h.ServeHTTP(recCreate, reqCreate)
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201 domain onboarding created, got %d %s", recCreate.Code, recCreate.Body.String())
	}
	var dom struct {
		ID               string `json:"id"`
		OnboardingStatus string `json:"onboarding_status"`
	}
	_ = json.Unmarshal(recCreate.Body.Bytes(), &dom)
	if dom.OnboardingStatus != "draft_dns_pending" {
		t.Fatalf("expected draft_dns_pending, got %s", dom.OnboardingStatus)
	}

	// 3. Even a wildcard customer API key (sk_test_dev_sendit_001) or restricted user key MUST be rejected from /v1/admin/domains!
	for _, tok := range []string{userKey, "sk_test_dev_sendit_001"} {
		reqDenied := httptest.NewRequest(http.MethodGet, "/v1/admin/domains", nil)
		reqDenied.Header.Set("Authorization", "Bearer "+tok)
		recDenied := httptest.NewRecorder()
		h.ServeHTTP(recDenied, reqDenied)
		if recDenied.Code != http.StatusUnauthorized && recDenied.Code != http.StatusForbidden {
			t.Fatalf("expected 401/403 for customer key accessing /v1/admin/domains, got %d", recDenied.Code)
		}
	}

	// 4. User cannot submit unverified domain for review before DNS is verified
	reqSubUnverified := httptest.NewRequest(http.MethodPost, "/v1/domains/"+dom.ID+"/submit-review",
		bytes.NewBufferString(`{"use_case_notes":"Premature submission"}`))
	reqSubUnverified.Header.Set("Authorization", "Bearer "+userKey)
	recSubUnverified := httptest.NewRecorder()
	h.ServeHTTP(recSubUnverified, reqSubUnverified)
	if recSubUnverified.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 rejecting unverified domain submit-review, got %d %s", recSubUnverified.Code, recSubUnverified.Body.String())
	}

	// Authenticate as real Platform Super Admin (admtok_ with fresh TOTP MFA)
	adminToken, _ := loginAdminHelper(t, h, "superadmin@send-it.io", "SendItAdmin#2026")

	// 5. Admin overrides DNS (staging) -> verifies DNS -> queues for review
	reqOv := httptest.NewRequest(http.MethodPost, "/v1/admin/domains/"+dom.ID+"/override-dns", bytes.NewBufferString(`{"note":"Verified via Cloudflare screenshot"}`))
	reqOv.Header.Set("Authorization", "Bearer "+adminToken)
	recOv := httptest.NewRecorder()
	h.ServeHTTP(recOv, reqOv)
	if recOv.Code != http.StatusOK {
		t.Fatalf("admin override-dns failed: %d %s", recOv.Code, recOv.Body.String())
	}

	// User submits verified domain notes for Admin review
	reqSub := httptest.NewRequest(http.MethodPost, "/v1/domains/"+dom.ID+"/submit-review",
		bytes.NewBufferString(`{"use_case_notes":"Verified PT Toko Kita Indonesia OTP traffic"}`))
	reqSub.Header.Set("Authorization", "Bearer "+userKey)
	recSub := httptest.NewRecorder()
	h.ServeHTTP(recSub, reqSub)
	if recSub.Code != http.StatusOK || !strings.Contains(recSub.Body.String(), "dns_verified_pending_admin") {
		t.Fatalf("submit review failed: %d %s", recSub.Code, recSub.Body.String())
	}

	// 6. Admin inspects global queue -> sees domain in pending review
	reqAdminList := httptest.NewRequest(http.MethodGet, "/v1/admin/domains?status=dns_verified_pending_admin", nil)
	reqAdminList.Header.Set("Authorization", "Bearer "+adminToken)
	recAdminList := httptest.NewRecorder()
	h.ServeHTTP(recAdminList, reqAdminList)
	if recAdminList.Code != http.StatusOK || !strings.Contains(recAdminList.Body.String(), "mail.tokokita.id") {
		t.Fatalf("admin list failed: %d %s", recAdminList.Code, recAdminList.Body.String())
	}

	// 7. Admin approves live on pool_tx_shared_warm + Promotes T0 -> T1
	reqApp := httptest.NewRequest(http.MethodPost, "/v1/admin/domains/"+dom.ID+"/approve",
		bytes.NewBufferString(`{"assigned_pool":"pool_tx_shared_warm","review_notes":"KYB OK","promote_trust_to_t1":true}`))
	reqApp.Header.Set("Authorization", "Bearer "+adminToken)
	recApp := httptest.NewRecorder()
	h.ServeHTTP(recApp, reqApp)
	if recApp.Code != http.StatusOK || !strings.Contains(recApp.Body.String(), `"onboarding_status":"approved_live"`) || !strings.Contains(recApp.Body.String(), `"trust_tier":"T1"`) {
		t.Fatalf("admin approve failed: %d %s", recApp.Code, recApp.Body.String())
	}

	// 8. User runs 1-click Live Test Send -> 202 Accepted!
	reqTest := httptest.NewRequest(http.MethodPost, "/v1/domains/"+dom.ID+"/test-send", bytes.NewBufferString(`{"to":"founder@gmail.com"}`))
	reqTest.Header.Set("Authorization", "Bearer "+userKey)
	recTest := httptest.NewRecorder()
	h.ServeHTTP(recTest, reqTest)
	if recTest.Code != http.StatusAccepted {
		t.Fatalf("expected 202 on approved domain test-send, got %d %s", recTest.Code, recTest.Body.String())
	}

	// 9. Admin Suspends Domain -> Sending from that domain must now be blocked with 403 domain_not_approved!
	reqSusp := httptest.NewRequest(http.MethodPost, "/v1/admin/domains/"+dom.ID+"/suspend", bytes.NewBufferString(`{"reason":"Compromised sender"}`))
	reqSusp.Header.Set("Authorization", "Bearer "+adminToken)
	recSusp := httptest.NewRecorder()
	h.ServeHTTP(recSusp, reqSusp)
	if recSusp.Code != http.StatusOK {
		t.Fatalf("admin suspend failed: %d %s", recSusp.Code, recSusp.Body.String())
	}

	reqSendBlocked := httptest.NewRequest(http.MethodPost, "/v1/emails",
		bytes.NewBufferString(`{"from":"no-reply@mail.tokokita.id","to":["victim@gmail.com"],"subject":"Test","text":"Hi"}`))
	reqSendBlocked.Header.Set("Authorization", "Bearer "+userKey)
	recSendBlocked := httptest.NewRecorder()
	h.ServeHTTP(recSendBlocked, reqSendBlocked)
	if recSendBlocked.Code != http.StatusForbidden || !strings.Contains(recSendBlocked.Body.String(), "domain_not_approved") {
		t.Fatalf("expected 403 domain_not_approved after admin suspend, got %d %s", recSendBlocked.Code, recSendBlocked.Body.String())
	}
}
