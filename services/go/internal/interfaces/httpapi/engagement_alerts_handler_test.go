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

func TestEngagementPreferenceCenterAutoSunsetAlertsAndHealthCoach(t *testing.T) {
	srv := newTestServer(func(_ guard.EvaluateRequest) guard.GuardVerdict {
		return guard.GuardVerdict{Verdict: "pass", Grade: "A", DeliverabilityScore: 97}
	})
	h := srv.Routes()
	authKey := "Bearer sk_test_dev_sendit_001"

	// --- 1. Mint Signed Zero-Login Preference Token & Save Public Unsubscribe ---
	reqMint := httptest.NewRequest(http.MethodPost, "/v1/preferences/token",
		bytes.NewBufferString(`{"email":"subscriber@jakarta.id"}`))
	reqMint.Header.Set("Authorization", authKey)
	recMint := httptest.NewRecorder()
	h.ServeHTTP(recMint, reqMint)
	if recMint.Code != http.StatusOK {
		t.Fatalf("mint preference token failed: %d %s", recMint.Code, recMint.Body.String())
	}
	var mintResp struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(recMint.Body.Bytes(), &mintResp)

	// Unauthenticated public subscriber opens Preference Center
	reqPubGet := httptest.NewRequest(http.MethodGet, "/v1/preferences/"+mintResp.Token, nil)
	recPubGet := httptest.NewRecorder()
	h.ServeHTTP(recPubGet, reqPubGet)
	if recPubGet.Code != http.StatusOK || !strings.Contains(recPubGet.Body.String(), "subscriber@jakarta.id") {
		t.Fatalf("expected 200 public preference center, got %d %s", recPubGet.Code, recPubGet.Body.String())
	}

	// Subscriber performs RFC 8058 Global Unsubscribe -> automatically syncs to Suppression store!
	reqPubSave := httptest.NewRequest(http.MethodPut, "/v1/preferences/"+mintResp.Token,
		bytes.NewBufferString(`{"global_unsubscribed":true}`))
	recPubSave := httptest.NewRecorder()
	h.ServeHTTP(recPubSave, reqPubSave)
	if recPubSave.Code != http.StatusOK || !strings.Contains(recPubSave.Body.String(), `"global_unsubscribed":true`) {
		t.Fatalf("expected 200 global unsubscribe saved, got %d %s", recPubSave.Code, recPubSave.Body.String())
	}
	if _, suppressed := srv.messages.GetSuppression("ws_dev_default", "subscriber@jakarta.id"); !suppressed {
		t.Fatalf("expected global unsubscribe to sync into workspace suppression store")
	}

	// --- 2. Contact 360° Engagement Scoring & 1-Click Auto-Sunset Sweep ---
	reqEng := httptest.NewRequest(http.MethodPost, "/v1/engagement/events",
		bytes.NewBufferString(`{"email":"engaged@acme.co.id","event_type":"clicked","detail":"Clicked pricing link"}`))
	reqEng.Header.Set("Authorization", authKey)
	recEng := httptest.NewRecorder()
	h.ServeHTTP(recEng, reqEng)
	if recEng.Code != http.StatusOK || !strings.Contains(recEng.Body.String(), `"emails_clicked":2`) || !strings.Contains(recEng.Body.String(), `"score":68`) {
		t.Fatalf("expected engaged@acme.co.id click count=2 score=68, got %d %s", recEng.Code, recEng.Body.String())
	}

	// Run Auto-Sunset -> automatically suppresses cold-user@example.com
	reqSunset := httptest.NewRequest(http.MethodPost, "/v1/engagement/sunset-run", nil)
	reqSunset.Header.Set("Authorization", authKey)
	recSunset := httptest.NewRecorder()
	h.ServeHTTP(recSunset, reqSunset)
	if recSunset.Code != http.StatusOK || !strings.Contains(recSunset.Body.String(), "cold-user@example.com") {
		t.Fatalf("expected cold-user@example.com sunsetted, got %d %s", recSunset.Code, recSunset.Body.String())
	}
	if _, sup := srv.messages.GetSuppression("ws_dev_default", "cold-user@example.com"); !sup {
		t.Fatalf("expected sunsetted cold contact added to suppression store")
	}

	// --- 3. Proactive Alert Rules (Create + Live Test Dispatch) ---
	reqAlert := httptest.NewRequest(http.MethodPost, "/v1/alerts",
		bytes.NewBufferString(`{"name":"Quota 80% Discord Alert","trigger_type":"quota_threshold","threshold_pct":80,"channel":"discord","destination":"#ops-email"}`))
	reqAlert.Header.Set("Authorization", authKey)
	recAlert := httptest.NewRecorder()
	h.ServeHTTP(recAlert, reqAlert)
	var alResp struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(recAlert.Body.Bytes(), &alResp)
	if recAlert.Code != http.StatusCreated || alResp.ID == "" {
		t.Fatalf("expected 201 alert created, got %d %s", recAlert.Code, recAlert.Body.String())
	}

	reqTestAlert := httptest.NewRequest(http.MethodPost, "/v1/alerts/"+alResp.ID+"/test", nil)
	reqTestAlert.Header.Set("Authorization", authKey)
	recTestAlert := httptest.NewRecorder()
	h.ServeHTTP(recTestAlert, reqTestAlert)
	if recTestAlert.Code != http.StatusOK || !strings.Contains(recTestAlert.Body.String(), "Quota 80% Discord Alert") {
		t.Fatalf("expected 200 test alert dispatch, got %d %s", recTestAlert.Code, recTestAlert.Body.String())
	}

	// --- 4. Deliverability Health Coach (0-100 Score & Bilingual Fix-It Cards) ---
	reqCoach := httptest.NewRequest(http.MethodGet, "/v1/deliverability/coach", nil)
	reqCoach.Header.Set("Authorization", authKey)
	recCoach := httptest.NewRecorder()
	h.ServeHTTP(recCoach, reqCoach)
	if recCoach.Code != http.StatusOK || !strings.Contains(recCoach.Body.String(), `"breakdown"`) || !strings.Contains(recCoach.Body.String(), "title_id") {
		t.Fatalf("expected 200 Deliverability Health Coach report, got %d %s", recCoach.Code, recCoach.Body.String())
	}
}
