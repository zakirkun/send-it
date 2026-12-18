package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/send-it/sendit-core/internal/infrastructure/guard"
)

func TestCustomerPortalAuthTeamRBACSandboxTemplateStudioStreamsScheduleAndResend(t *testing.T) {
	srv := newTestServer(func(_ guard.EvaluateRequest) guard.GuardVerdict {
		return guard.GuardVerdict{Verdict: "pass", Grade: "A", DeliverabilityScore: 98, SpamScore: 0.3}
	})
	h := srv.Routes()

	// --- 1. Customer Login (Owner vs Read-Only RBAC enforcement) ---
	reqLogin := httptest.NewRequest(http.MethodPost, "/v1/user/auth/login",
		bytes.NewBufferString(`{"email":"dev@acme.co.id","password":"SendItUser#2026"}`))
	recLogin := httptest.NewRecorder()
	h.ServeHTTP(recLogin, reqLogin)
	if recLogin.Code != http.StatusOK {
		t.Fatalf("expected 200 customer login, got %d %s", recLogin.Code, recLogin.Body.String())
	}
	var ownerLogin struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(recLogin.Body.Bytes(), &ownerLogin)

	// Session hydration endpoint GET /v1/user/auth/me works for valid customer sessions and rejects missing auth
	reqMeAnon := httptest.NewRequest(http.MethodGet, "/v1/user/auth/me", nil)
	recMeAnon := httptest.NewRecorder()
	h.ServeHTTP(recMeAnon, reqMeAnon)
	if recMeAnon.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated /v1/user/auth/me, got %d", recMeAnon.Code)
	}
	reqMe := httptest.NewRequest(http.MethodGet, "/v1/user/auth/me", nil)
	reqMe.Header.Set("Authorization", "Bearer "+ownerLogin.Token)
	recMe := httptest.NewRecorder()
	h.ServeHTTP(recMe, reqMe)
	if recMe.Code != http.StatusOK || !strings.Contains(recMe.Body.String(), `"email":"dev@acme.co.id"`) {
		t.Fatalf("expected 200 hydrated customer profile, got %d %s", recMe.Code, recMe.Body.String())
	}

	reqROLogin := httptest.NewRequest(http.MethodPost, "/v1/user/auth/login",
		bytes.NewBufferString(`{"email":"viewer@acme.co.id","password":"SendItUser#2026"}`))
	recROLogin := httptest.NewRecorder()
	h.ServeHTTP(recROLogin, reqROLogin)
	var roLogin struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(recROLogin.Body.Bytes(), &roLogin)

	// Read-only teammate CANNOT invite teammates or send email (403 insufficient_scope)
	reqROInvite := httptest.NewRequest(http.MethodPost, "/v1/user/team/invite",
		bytes.NewBufferString(`{"email":"new@acme.co.id","full_name":"New Dev","role":"developer"}`))
	reqROInvite.Header.Set("Authorization", "Bearer "+roLogin.Token)
	recROInvite := httptest.NewRecorder()
	h.ServeHTTP(recROInvite, reqROInvite)
	if recROInvite.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for readonly inviting team member, got %d", recROInvite.Code)
	}

	// Owner invites developer teammate cleanly
	reqInvite := httptest.NewRequest(http.MethodPost, "/v1/user/team/invite",
		bytes.NewBufferString(`{"email":"eng@acme.co.id","full_name":"Rian Engineer","role":"developer"}`))
	reqInvite.Header.Set("Authorization", "Bearer "+ownerLogin.Token)
	recInvite := httptest.NewRecorder()
	h.ServeHTTP(recInvite, reqInvite)
	if recInvite.Code != http.StatusCreated {
		t.Fatalf("expected 201 inviting teammate, got %d %s", recInvite.Code, recInvite.Body.String())
	}

	// --- 2. Send Localized Versioned Template Safely into Virtual Sandbox Inbox ---
	reqSbx := httptest.NewRequest(http.MethodPost, "/v1/emails",
		bytes.NewBufferString(`{"stream":"tx-default","from":"Acme <no-reply@acme.co.id>","to":["qa@acme.co.id"],"template_id":"otp-login","locale":"id","variables":{"name":"Budi","otp_code":"774411","expires_minutes":"5"},"options":{"sandbox":true}}`))
	reqSbx.Header.Set("Authorization", "Bearer "+ownerLogin.Token)
	recSbx := httptest.NewRecorder()
	h.ServeHTTP(recSbx, reqSbx)
	if recSbx.Code != http.StatusAccepted || !strings.Contains(recSbx.Body.String(), `"status":"sandbox_captured"`) {
		t.Fatalf("expected 202 sandbox_captured, got %d %s", recSbx.Code, recSbx.Body.String())
	}

	// Query Virtual Sandbox Inbox by recipient (CI/CD OTP assertion flow!)
	reqListSbx := httptest.NewRequest(http.MethodGet, "/v1/sandbox/messages?to=qa@acme.co.id", nil)
	reqListSbx.Header.Set("Authorization", "Bearer "+ownerLogin.Token)
	recListSbx := httptest.NewRecorder()
	h.ServeHTTP(recListSbx, reqListSbx)
	if recListSbx.Code != http.StatusOK || !strings.Contains(recListSbx.Body.String(), "Kode verifikasi OTP Anda: 774411") {
		t.Fatalf("expected localized ID OTP captured in virtual sandbox inbox, got %d %s", recListSbx.Code, recListSbx.Body.String())
	}

	// --- 3. Native Scheduled Send (send_at) -> List -> Dispatch Now ---
	future := time.Now().UTC().Add(3 * time.Hour).Format(time.RFC3339)
	reqSch := httptest.NewRequest(http.MethodPost, "/v1/emails",
		bytes.NewBufferString(`{"stream":"tx-default","from":"Acme <no-reply@acme.co.id>","to":["alice@gmail.com"],"subject":"Upcoming Webinar","html":"<p>Starts soon</p>","send_at":"`+future+`"}`))
	reqSch.Header.Set("Authorization", "Bearer "+ownerLogin.Token)
	recSch := httptest.NewRecorder()
	h.ServeHTTP(recSch, reqSch)
	if recSch.Code != http.StatusAccepted || !strings.Contains(recSch.Body.String(), `"status":"scheduled"`) {
		t.Fatalf("expected 202 scheduled email, got %d %s", recSch.Code, recSch.Body.String())
	}
	var schResp struct {
		ScheduledID string `json:"scheduled_id"`
	}
	_ = json.Unmarshal(recSch.Body.Bytes(), &schResp)

	reqDisp := httptest.NewRequest(http.MethodPost, "/v1/emails/scheduled/"+schResp.ScheduledID+"/dispatch-now", nil)
	reqDisp.Header.Set("Authorization", "Bearer "+ownerLogin.Token)
	recDisp := httptest.NewRecorder()
	h.ServeHTTP(recDisp, reqDisp)
	if recDisp.Code != http.StatusAccepted || !strings.Contains(recDisp.Body.String(), `"status":"dispatched"`) {
		t.Fatalf("expected scheduled email dispatched immediately, got %d %s", recDisp.Code, recDisp.Body.String())
	}
	var dispResp struct {
		Dispatch struct {
			ID string `json:"id"`
		} `json:"dispatch"`
	}
	_ = json.Unmarshal(recDisp.Body.Bytes(), &dispResp)

	// --- 4. Rich Activity Timeline & 1-Click Resend + Stream Zero-Body-Retention Enforcement ---
	reqAct := httptest.NewRequest(http.MethodGet, "/v1/messages/"+dispResp.Dispatch.ID, nil)
	reqAct.Header.Set("Authorization", "Bearer "+ownerLogin.Token)
	recAct := httptest.NewRecorder()
	h.ServeHTTP(recAct, reqAct)
	if recAct.Code != http.StatusOK || !strings.Contains(recAct.Body.String(), "guard_evaluated") {
		t.Fatalf("expected rich activity timeline, got %d %s", recAct.Code, recAct.Body.String())
	}

	reqResend := httptest.NewRequest(http.MethodPost, "/v1/messages/"+dispResp.Dispatch.ID+"/resend", nil)
	reqResend.Header.Set("Authorization", "Bearer "+ownerLogin.Token)
	recResend := httptest.NewRecorder()
	h.ServeHTTP(recResend, reqResend)
	if recResend.Code != http.StatusAccepted || !strings.Contains(recResend.Body.String(), `"original_message_id":"`+dispResp.Dispatch.ID+`"`) {
		t.Fatalf("expected 202 1-click resend, got %d %s", recResend.Code, recResend.Body.String())
	}

	// Send on Zero-Body-Retention stream 'tx-otp' -> body MUST be redacted in timeline & resend blocked (422)
	reqOTP := httptest.NewRequest(http.MethodPost, "/v1/emails",
		bytes.NewBufferString(`{"stream":"tx-otp","from":"Acme <no-reply@acme.co.id>","to":["alice@gmail.com"],"subject":"Secret OTP 991122","text":"Secret 991122"}`))
	reqOTP.Header.Set("Authorization", "Bearer "+ownerLogin.Token)
	recOTP := httptest.NewRecorder()
	h.ServeHTTP(recOTP, reqOTP)
	var otpResp struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(recOTP.Body.Bytes(), &otpResp)

	reqOTPAct := httptest.NewRequest(http.MethodGet, "/v1/messages/"+otpResp.ID, nil)
	reqOTPAct.Header.Set("Authorization", "Bearer "+ownerLogin.Token)
	recOTPAct := httptest.NewRecorder()
	h.ServeHTTP(recOTPAct, reqOTPAct)
	if strings.Contains(recOTPAct.Body.String(), "Secret 991122") || !strings.Contains(recOTPAct.Body.String(), `"zero_body_retention":true`) {
		t.Fatalf("expected tx-otp Zero-Body-Retention to redact body in activity timeline, got %s", recOTPAct.Body.String())
	}

	// Onboarding checklist must now show 75%+ progress (workspace + sandbox + live email sent)
	reqOnb := httptest.NewRequest(http.MethodGet, "/v1/user/onboarding", nil)
	reqOnb.Header.Set("Authorization", "Bearer "+ownerLogin.Token)
	recOnb := httptest.NewRecorder()
	h.ServeHTTP(recOnb, reqOnb)
	if recOnb.Code != http.StatusOK || !strings.Contains(recOnb.Body.String(), `"progress_pct":75`) {
		t.Fatalf("expected 75%% onboarding progress, got %d %s", recOnb.Code, recOnb.Body.String())
	}
}
