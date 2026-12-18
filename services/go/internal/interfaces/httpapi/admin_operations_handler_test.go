package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/send-it/sendit-core/internal/infrastructure/guard"
	"github.com/send-it/sendit-core/internal/modules/messaging"
)

func TestAdminOperationsAbuseMTABillingTenantTraceAndWebhookDLQ(t *testing.T) {
	srv := newTestServer(func(_ guard.EvaluateRequest) guard.GuardVerdict {
		return guard.GuardVerdict{
			Verdict:          "quarantine",
			Grade:            "D",
			SpamScore:        6.8,
			AIPhishScore:     0.81,
			AIThreatCategory: "id_bank_impersonation",
			TriggerLayer:     "L4_ai_phishing",
		}
	})
	h := srv.Routes()

	superToken, _ := loginAdminHelper(t, h, "superadmin@send-it.io", "SendItAdmin#2026")
	supportToken, _ := loginAdminHelper(t, h, "support@send-it.io", "SendItSupport#2026")

	// Seed a quarantined email + normal message record + failing webhook for cross-tenant Wave 1 admin verification
	qItem := srv.messages.AddQuarantine(messaging.QuarantineItem{
		MessageID:        "msg_wave1_phish_01",
		WorkspaceID:      "ws_suspect_id",
		Stream:           "tx-default",
		TrustTier:        "T1",
		From:             "alert@bca-verifikasi-akun.example",
		To:               []string{"victim@example.co.id"},
		Subject:          "Akun Anda Diblokir Sementara - Verifikasi Sekarang",
		TextBody:         "Segera klik tautan berikut untuk membuka blokir akun Anda.",
		HTMLBody:         "<p>Segera klik <a href='https://evil.example'>verifikasi</a></p>",
		TriggerLayer:     "L4_ai_phishing",
		SpamScore:        7.9,
		AIPhishScore:     0.88,
		AIThreatCategory: "id_bank_impersonation",
	})
	srv.messages.SaveRecord(messaging.MessageRecord{
		ID:               "msg_wave1_phish_01",
		WorkspaceID:      "ws_suspect_id",
		Stream:           "tx-default",
		From:             "alert@bca-verifikasi-akun.example",
		To:               []string{"victim@example.co.id"},
		Subject:          "Akun Anda Diblokir Sementara - Verifikasi Sekarang",
		Status:           "quarantined",
		GuardVerdict:     "quarantine",
		SpamScore:        7.9,
		AIPhishScore:     0.88,
		AIThreatCategory: "id_bank_impersonation",
		DeliveryBackend:  "kumomta",
		CreatedAt:        time.Now().UTC(),
	}, "")

	// --- 1. Abuse Desk: Support can READ but CANNOT release/freeze; Super Admin can adjudicate, block, freeze, unfreeze ---
	reqAbuseRead := httptest.NewRequest(http.MethodGet, "/v1/admin/abuse/quarantine?status=pending_review", nil)
	reqAbuseRead.Header.Set("Authorization", "Bearer "+supportToken)
	recAbuseRead := httptest.NewRecorder()
	h.ServeHTTP(recAbuseRead, reqAbuseRead)
	if recAbuseRead.Code != http.StatusOK || !strings.Contains(recAbuseRead.Body.String(), qItem.ID) {
		t.Fatalf("expected support read-only to see pending quarantine item, got %d %s", recAbuseRead.Code, recAbuseRead.Body.String())
	}

	reqAbuseDenied := httptest.NewRequest(http.MethodPost, "/v1/admin/abuse/quarantine/"+qItem.ID+"/block", nil)
	reqAbuseDenied.Header.Set("Authorization", "Bearer "+supportToken)
	recAbuseDenied := httptest.NewRecorder()
	h.ServeHTTP(recAbuseDenied, reqAbuseDenied)
	if recAbuseDenied.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for support blocking quarantine, got %d", recAbuseDenied.Code)
	}

	// Super Admin runs bilingual AI adjudication -> expects recommendation=block
	reqAdj := httptest.NewRequest(http.MethodPost, "/v1/admin/abuse/quarantine/"+qItem.ID+"/adjudicate", nil)
	reqAdj.Header.Set("Authorization", "Bearer "+superToken)
	recAdj := httptest.NewRecorder()
	h.ServeHTTP(recAdj, reqAdj)
	if recAdj.Code != http.StatusOK || !strings.Contains(recAdj.Body.String(), `"recommendation":"block"`) {
		t.Fatalf("expected AI adjudicator recommendation=block, got %d %s", recAdj.Code, recAdj.Body.String())
	}

	// Super Admin confirms permanent block + freezes ws_suspect_id + then unfreezes
	reqBlock := httptest.NewRequest(http.MethodPost, "/v1/admin/abuse/quarantine/"+qItem.ID+"/block", nil)
	reqBlock.Header.Set("Authorization", "Bearer "+superToken)
	recBlock := httptest.NewRecorder()
	h.ServeHTTP(recBlock, reqBlock)
	if recBlock.Code != http.StatusOK || !strings.Contains(recBlock.Body.String(), `"status":"blocked"`) {
		t.Fatalf("expected 200 quarantine blocked, got %d %s", recBlock.Code, recBlock.Body.String())
	}

	reqFreeze := httptest.NewRequest(http.MethodPost, "/v1/admin/abuse/workspaces/ws_suspect_id/freeze",
		bytes.NewBufferString(`{"reason":"Confirmed Indonesian banking phishing campaign"}`))
	reqFreeze.Header.Set("Authorization", "Bearer "+superToken)
	recFreeze := httptest.NewRecorder()
	h.ServeHTTP(recFreeze, reqFreeze)
	if recFreeze.Code != http.StatusOK || !strings.Contains(recFreeze.Body.String(), `"auto_frozen":true`) {
		t.Fatalf("expected workspace frozen, got %d %s", recFreeze.Code, recFreeze.Body.String())
	}

	reqUnfreeze := httptest.NewRequest(http.MethodPost, "/v1/admin/abuse/workspaces/ws_suspect_id/unfreeze",
		bytes.NewBufferString(`{"reason":"Compromised key rotated and verified"}`))
	reqUnfreeze.Header.Set("Authorization", "Bearer "+superToken)
	recUnfreeze := httptest.NewRecorder()
	h.ServeHTTP(recUnfreeze, reqUnfreeze)
	if recUnfreeze.Code != http.StatusOK || !strings.Contains(recUnfreeze.Body.String(), `"auto_frozen":false`) {
		t.Fatalf("expected workspace unfrozen, got %d %s", recUnfreeze.Code, recUnfreeze.Body.String())
	}

	// --- 2. MTA Fleet: Overview, Provision Dedicated IP, Advance Warmup Day, Drain to AWS SES ---
	reqMTA := httptest.NewRequest(http.MethodGet, "/v1/admin/mta/overview", nil)
	reqMTA.Header.Set("Authorization", "Bearer "+superToken)
	recMTA := httptest.NewRecorder()
	h.ServeHTTP(recMTA, reqMTA)
	if recMTA.Code != http.StatusOK || !strings.Contains(recMTA.Body.String(), "pool_tx_shared_warm") {
		t.Fatalf("expected 200 MTA overview with seeded pools, got %d %s", recMTA.Code, recMTA.Body.String())
	}

	reqProv := httptest.NewRequest(http.MethodPost, "/v1/admin/mta/ips",
		bytes.NewBufferString(`{"workspace_id":"ws_suspect_id","ip_address":"203.0.113.88","ptr_hostname":"mta-ded01.send-it.io","auto_overflow":true}`))
	reqProv.Header.Set("Authorization", "Bearer "+superToken)
	recProv := httptest.NewRecorder()
	h.ServeHTTP(recProv, reqProv)
	if recProv.Code != http.StatusCreated || !strings.Contains(recProv.Body.String(), `"current_day":1`) {
		t.Fatalf("expected 201 dedicated IP on day 1, got %d %s", recProv.Code, recProv.Body.String())
	}

	reqAdv := httptest.NewRequest(http.MethodPost, "/v1/admin/mta/ips/203.0.113.88/advance-warmup", nil)
	reqAdv.Header.Set("Authorization", "Bearer "+superToken)
	recAdv := httptest.NewRecorder()
	h.ServeHTTP(recAdv, reqAdv)
	if recAdv.Code != http.StatusOK || !strings.Contains(recAdv.Body.String(), `"current_day":2`) {
		t.Fatalf("expected warmup day 2, got %d %s", recAdv.Code, recAdv.Body.String())
	}

	reqDrain := httptest.NewRequest(http.MethodPost, "/v1/admin/mta/ips/203.0.113.88/status",
		bytes.NewBufferString(`{"status":"draining","reason":"RBL caution drain to AWS SES"}`))
	reqDrain.Header.Set("Authorization", "Bearer "+superToken)
	recDrain := httptest.NewRecorder()
	h.ServeHTTP(recDrain, reqDrain)
	if recDrain.Code != http.StatusOK || !strings.Contains(recDrain.Body.String(), `"status":"draining"`) {
		t.Fatalf("expected IP draining status, got %d %s", recDrain.Code, recDrain.Body.String())
	}

	// --- 3. Billing Ops & Indonesia Coretax e-Faktur (PMK 131/2024) + Chargeback Auto-Freeze ---
	reqSub := httptest.NewRequest(http.MethodPut, "/v1/admin/billing/workspaces/ws_suspect_id/subscription",
		bytes.NewBufferString(`{"plan_code":"growth","currency":"IDR","gateway":"midtrans","status":"chargeback_frozen","reason":"Midtrans dispute #CB-901"}`))
	reqSub.Header.Set("Authorization", "Bearer "+superToken)
	recSub := httptest.NewRecorder()
	h.ServeHTTP(recSub, reqSub)
	if recSub.Code != http.StatusOK || !strings.Contains(recSub.Body.String(), `"auto_frozen":true`) {
		t.Fatalf("expected chargeback_frozen to auto-freeze tenant, got %d %s", recSub.Code, recSub.Body.String())
	}
	if !srv.messages.GetTrustProfile("ws_suspect_id", "T1").AutoFrozen {
		t.Fatalf("expected ws_suspect_id trust profile to be auto-frozen after chargeback")
	}

	reqBill := httptest.NewRequest(http.MethodGet, "/v1/admin/billing/overview", nil)
	reqBill.Header.Set("Authorization", "Bearer "+superToken)
	recBill := httptest.NewRecorder()
	h.ServeHTTP(recBill, reqBill)
	if recBill.Code != http.StatusOK || !strings.Contains(recBill.Body.String(), `"chargeback_frozen":1`) {
		t.Fatalf("expected billing overview with 1 chargeback_frozen, got %d %s", recBill.Code, recBill.Body.String())
	}

	reqEF := httptest.NewRequest(http.MethodPost, "/v1/admin/billing/efaktur",
		bytes.NewBufferString(`{"workspace_id":"ws_suspect_id","invoice_number":"INV-2026-0099","buyer_npwp":"0123456789012345","buyer_name":"PT Nusantara Digital","harga_jual_idr":749000}`))
	reqEF.Header.Set("Authorization", "Bearer "+superToken)
	recEF := httptest.NewRecorder()
	h.ServeHTTP(recEF, reqEF)
	if recEF.Code != http.StatusOK || !strings.Contains(recEF.Body.String(), `"kode_transaksi":"04"`) || !strings.Contains(recEF.Body.String(), `"ppn_terutang_idr":82390`) {
		t.Fatalf("expected valid PMK 131/2024 e-Faktur with 11%% effective PPN (82390), got %d %s", recEF.Code, recEF.Body.String())
	}

	// --- 4. Tenant 360°, Global Message Trace & Webhook DLQ Replay ---
	reqTenants := httptest.NewRequest(http.MethodGet, "/v1/admin/tenants?q=ws_suspect_id", nil)
	reqTenants.Header.Set("Authorization", "Bearer "+supportToken)
	recTenants := httptest.NewRecorder()
	h.ServeHTTP(recTenants, reqTenants)
	if recTenants.Code != http.StatusOK || !strings.Contains(recTenants.Body.String(), `"workspace_id":"ws_suspect_id"`) {
		t.Fatalf("expected Tenant 360 search match, got %d %s", recTenants.Code, recTenants.Body.String())
	}

	reqTrustUp := httptest.NewRequest(http.MethodPut, "/v1/admin/tenants/ws_suspect_id/trust",
		bytes.NewBufferString(`{"trust_tier":"T3","auto_frozen":false,"reason":"Enterprise KYC cleared"}`))
	reqTrustUp.Header.Set("Authorization", "Bearer "+superToken)
	recTrustUp := httptest.NewRecorder()
	h.ServeHTTP(recTrustUp, reqTrustUp)
	if recTrustUp.Code != http.StatusOK || !strings.Contains(recTrustUp.Body.String(), `"trust_tier":"T3"`) {
		t.Fatalf("expected tenant upgraded to T3 and unfrozen, got %d %s", recTrustUp.Code, recTrustUp.Body.String())
	}

	reqTrace := httptest.NewRequest(http.MethodGet, "/v1/admin/trace/messages?q=victim@example.co.id", nil)
	reqTrace.Header.Set("Authorization", "Bearer "+supportToken)
	recTrace := httptest.NewRecorder()
	h.ServeHTTP(recTrace, reqTrace)
	if recTrace.Code != http.StatusOK || !strings.Contains(recTrace.Body.String(), "msg_wave1_phish_01") {
		t.Fatalf("expected global message trace match, got %d %s", recTrace.Code, recTrace.Body.String())
	}

	// Webhook DLQ: first call returns 500 -> becomes failed -> admin replays after receiver recovers -> delivered!
	var shouldSucceed atomic.Bool
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if shouldSucceed.Load() {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer receiver.Close()

	ep, _, err := srv.webhooks.Register("ws_suspect_id", receiver.URL, []string{"*"})
	if err != nil {
		t.Fatalf("register webhook: %v", err)
	}
	srv.webhooks.Emit("ws_suspect_id", "email.bounced", map[string]any{"message_id": "msg_wave1_phish_01"})
	// Wait briefly for initial attempt to record delivery
	deadline := time.Now().Add(2 * time.Second)
	var delID string
	for time.Now().Before(deadline) {
		dels := srv.webhooks.ListAllDeliveries("", "ws_suspect_id", 10)
		if len(dels) > 0 && dels[0].Attempts >= 1 {
			delID = dels[0].ID
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if delID == "" {
		t.Fatalf("expected webhook delivery to be recorded")
	}

	// Check DLQ endpoint returns the endpoint & delivery
	reqDLQ := httptest.NewRequest(http.MethodGet, "/v1/admin/webhooks/dlq?workspace_id=ws_suspect_id", nil)
	reqDLQ.Header.Set("Authorization", "Bearer "+superToken)
	recDLQ := httptest.NewRecorder()
	h.ServeHTTP(recDLQ, reqDLQ)
	if recDLQ.Code != http.StatusOK || !strings.Contains(recDLQ.Body.String(), delID) {
		t.Fatalf("expected DLQ list containing %s, got %d %s", delID, recDLQ.Code, recDLQ.Body.String())
	}

	// Receiver recovers -> Admin replays delivery synchronously -> status becomes delivered
	shouldSucceed.Store(true)
	reqReplay := httptest.NewRequest(http.MethodPost, "/v1/admin/webhooks/deliveries/"+delID+"/replay", nil)
	reqReplay.Header.Set("Authorization", "Bearer "+superToken)
	recReplay := httptest.NewRecorder()
	h.ServeHTTP(recReplay, reqReplay)
	var replayResp struct {
		Status         string `json:"status"`
		HTTPStatusCode int    `json:"http_status_code"`
	}
	_ = json.Unmarshal(recReplay.Body.Bytes(), &replayResp)
	if recReplay.Code != http.StatusOK || replayResp.Status != "delivered" || replayResp.HTTPStatusCode != 200 {
		t.Fatalf("expected admin webhook replay delivered (200), got %d %s", recReplay.Code, recReplay.Body.String())
	}

	// Admin pauses customer webhook endpoint
	reqToggle := httptest.NewRequest(http.MethodPost, "/v1/admin/webhooks/endpoints/"+ep.ID+"/toggle",
		bytes.NewBufferString(`{"is_active":false}`))
	reqToggle.Header.Set("Authorization", "Bearer "+superToken)
	recToggle := httptest.NewRecorder()
	h.ServeHTTP(recToggle, reqToggle)
	if recToggle.Code != http.StatusOK || !strings.Contains(recToggle.Body.String(), `"is_active":false`) {
		t.Fatalf("expected webhook endpoint paused, got %d %s", recToggle.Code, recToggle.Body.String())
	}

	// Platform SHA-256 Audit Chain must remain 100% cryptographically valid across all Wave 1 mutations
	reqVerify := httptest.NewRequest(http.MethodGet, "/v1/admin/audit-logs/verify", nil)
	reqVerify.Header.Set("Authorization", "Bearer "+superToken)
	recVerify := httptest.NewRecorder()
	h.ServeHTTP(recVerify, reqVerify)
	if recVerify.Code != http.StatusOK || !strings.Contains(recVerify.Body.String(), `"chain_valid":true`) {
		t.Fatalf("expected intact SHA-256 audit chain, got %d %s", recVerify.Code, recVerify.Body.String())
	}
}
