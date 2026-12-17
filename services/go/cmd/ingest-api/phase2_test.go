package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/send-it/sendit-core/internal/guardclient"
	"github.com/send-it/sendit-core/internal/verifier"
)

func TestPhase2BroadcastCampaignRFC8058OpenUnsubAndBilling(t *testing.T) {
	srv := newTestServer(func(_ guardclient.EvaluateRequest) guardclient.GuardVerdict {
		return guardclient.GuardVerdict{Verdict: "pass", Grade: "A", DeliverabilityScore: 96, SpamScore: 0.5}
	})
	// Mock MX lookup for deterministic offline verify test
	srv.verifier.MXLookupFn = func(_ context.Context, domain string) ([]*net.MX, error) {
		return []*net.MX{{Host: "mx." + domain + ".", Pref: 10}}, nil
	}
	srv.verifier.SMTPProbeFn = func(_ context.Context, _, _ string) (verifier.SMTPProbeResult, error) {
		return verifier.SMTPProbeResult{Deliverable: true, RFCStatus: "2.1.5"}, nil
	}
	h := srv.Routes()

	// 1. Create Audience
	reqAud := httptest.NewRequest(http.MethodPost, "/v1/audiences", bytes.NewBufferString(`{"name":"ID Launch List","physical_address":"SCBD Jakarta"}`))
	reqAud.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recAud := httptest.NewRecorder()
	h.ServeHTTP(recAud, reqAud)
	if recAud.Code != http.StatusCreated {
		t.Fatalf("create audience failed: %d %s", recAud.Code, recAud.Body.String())
	}
	var aud struct{ ID string `json:"id"` }
	_ = json.Unmarshal(recAud.Body.Bytes(), &aud)

	// 2. Add Subscribed Contact
	reqCnt := httptest.NewRequest(http.MethodPost, "/v1/audiences/"+aud.ID+"/contacts", bytes.NewBufferString(`{"email":"dewi@example.co.id","first_name":"Dewi","consent_basis":"explicit_opt_in"}`))
	reqCnt.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recCnt := httptest.NewRecorder()
	h.ServeHTTP(recCnt, reqCnt)
	if recCnt.Code != http.StatusCreated {
		t.Fatalf("add contact failed: %d", recCnt.Code)
	}

	// 3. Create & Send Broadcast Campaign
	cmpBody := `{"name":"Launch Promo","audience_id":"` + aud.ID + `","from":"Acme <news@acme.co.id>","subject":"Halo {{first_name}}!","html_body":"<p>Selamat datang {{first_name}}</p>","text_body":"Halo {{first_name}}"}`
	reqCmp := httptest.NewRequest(http.MethodPost, "/v1/campaigns", bytes.NewBufferString(cmpBody))
	reqCmp.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recCmp := httptest.NewRecorder()
	h.ServeHTTP(recCmp, reqCmp)
	if recCmp.Code != http.StatusCreated {
		t.Fatalf("create campaign failed: %d %s", recCmp.Code, recCmp.Body.String())
	}
	var cmp struct{ ID string `json:"id"` }
	_ = json.Unmarshal(recCmp.Body.Bytes(), &cmp)

	reqSend := httptest.NewRequest(http.MethodPost, "/v1/campaigns/"+cmp.ID+"/send", nil)
	reqSend.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recSend := httptest.NewRecorder()
	h.ServeHTTP(recSend, reqSend)
	if recSend.Code != http.StatusAccepted {
		t.Fatalf("send campaign failed: %d %s", recSend.Code, recSend.Body.String())
	}
	var sendResp struct {
		SampleToken string `json:"sample_track_token"`
	}
	_ = json.Unmarshal(recSend.Body.Bytes(), &sendResp)
	if sendResp.SampleToken == "" {
		t.Fatalf("expected sample_track_token for open/unsub testing")
	}

	// 4. Fire Open Tracking Pixel (1x1 GIF)
	reqOpen := httptest.NewRequest(http.MethodGet, "/t/open/"+sendResp.SampleToken+".gif", nil)
	recOpen := httptest.NewRecorder()
	h.ServeHTTP(recOpen, reqOpen)
	if recOpen.Code != http.StatusOK || recOpen.Header().Get("Content-Type") != "image/gif" {
		t.Fatalf("expected 200 image/gif on open pixel, got %d %s", recOpen.Code, recOpen.Header().Get("Content-Type"))
	}

	// 5. Fire RFC 8058 One-Click Unsubscribe POST
	reqUnsub := httptest.NewRequest(http.MethodPost, "/t/unsub/"+sendResp.SampleToken, strings.NewReader("List-Unsubscribe=One-Click"))
	recUnsub := httptest.NewRecorder()
	h.ServeHTTP(recUnsub, reqUnsub)
	if recUnsub.Code != http.StatusOK || !strings.Contains(recUnsub.Body.String(), `"rfc8058":true`) {
		t.Fatalf("expected RFC 8058 unsubscribe 200, got %d %s", recUnsub.Code, recUnsub.Body.String())
	}

	// 6. Verify Email & Check Billing Summary (IDR 11% PPN)
	reqVer := httptest.NewRequest(http.MethodPost, "/v1/verify", bytes.NewBufferString(`{"email":"dewi@example.co.id","smtp_probe":true}`))
	reqVer.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recVer := httptest.NewRecorder()
	h.ServeHTTP(recVer, reqVer)
	if recVer.Code != http.StatusOK || !strings.Contains(recVer.Body.String(), `"verdict":"deliverable"`) {
		t.Fatalf("verify failed: %d %s", recVer.Code, recVer.Body.String())
	}

	reqBill := httptest.NewRequest(http.MethodGet, "/v1/billing/summary", nil)
	reqBill.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recBill := httptest.NewRecorder()
	h.ServeHTTP(recBill, reqBill)
	if recBill.Code != http.StatusOK || !strings.Contains(recBill.Body.String(), "PPN 11%") {
		t.Fatalf("expected IDR 11%% PPN billing summary, got %d %s", recBill.Code, recBill.Body.String())
	}
}
