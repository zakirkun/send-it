package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/send-it/sendit-core/internal/infrastructure/guard"
	"github.com/send-it/sendit-core/internal/modules/apikey"
	"github.com/send-it/sendit-core/internal/modules/governance"
	"github.com/send-it/sendit-core/internal/modules/messaging"
)

type failingGuardStub struct{}

func (failingGuardStub) Evaluate(_ context.Context, _ guard.EvaluateRequest) (guard.GuardVerdict, error) {
	return guard.GuardVerdict{}, errors.New("connection refused: guard-engine offline")
}
func (failingGuardStub) Health(_ context.Context) error                              { return errors.New("offline") }
func (failingGuardStub) AddSuppression(_ context.Context, _, _, _ string) error      { return nil }
func (failingGuardStub) RemoveSuppression(_ context.Context, _, _ string) error      { return nil }

func newServerWithOfflineGuard() *Server {
	return NewServer(apikey.NewFromEnv(), failingGuardStub{}, messaging.NewMemoryStore(100), nil, nil)
}

func TestGuardSafetyProtectsOutboundSendReceiveAndMailbox(t *testing.T) {
	auth := "Bearer sk_test_dev_sendit_001"

	// 1. Outbound /v1/emails with .apk malware attachment MUST be blocked (422) by Hard Safety Floor
	//    EVEN IF the external Guard Engine returns "pass" (e.g. monitor_only mode)!
	srvPassEngine := newTestServer(func(_ guard.EvaluateRequest) guard.GuardVerdict {
		return guard.GuardVerdict{Verdict: "pass", EffectiveMode: "monitor_only", Grade: "A", DeliverabilityScore: 99}
	})
	hPass := srvPassEngine.Routes()

	reqAPK := httptest.NewRequest(http.MethodPost, "/v1/emails", bytes.NewBufferString(`{
		"stream":"tx-default",
		"from":"Acme <no-reply@acme.co.id>",
		"to":["victim@gmail.com"],
		"subject":"Invoice attached",
		"text":"Open attachment",
		"attachments":[{"filename":"invoice.pdf.apk","content_type":"application/vnd.android.package-archive"}],
		"options":{"guard_mode":"monitor_only"}
	}`))
	reqAPK.Header.Set("Authorization", auth)
	recAPK := httptest.NewRecorder()
	hPass.ServeHTTP(recAPK, reqAPK)
	if recAPK.Code != http.StatusUnprocessableEntity || !strings.Contains(recAPK.Body.String(), "guard_blocked") {
		t.Fatalf("expected 422 hard-floor block on .apk even in monitor_only, got %d %s", recAPK.Code, recAPK.Body.String())
	}

	// 2. Outbound /v1/emails MUST fail CLOSED (503) when Guard Engine is offline on normal payloads,
	//    and MUST still hard-block (422) malware/XSS payloads without relying on external engine!
	srvOffline := newServerWithOfflineGuard()
	hOffline := srvOffline.Routes()

	reqNormalOffline := httptest.NewRequest(http.MethodPost, "/v1/emails", bytes.NewBufferString(`{
		"stream":"tx-default","from":"Acme <no-reply@acme.co.id>","to":["budi@gmail.com"],"subject":"Hello","text":"Clean text"
	}`))
	reqNormalOffline.Header.Set("Authorization", auth)
	recNormalOffline := httptest.NewRecorder()
	hOffline.ServeHTTP(recNormalOffline, reqNormalOffline)
	if recNormalOffline.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 fail-closed when guard-engine is offline, got %d %s", recNormalOffline.Code, recNormalOffline.Body.String())
	}

	// 3. Inbound /v1/mailboxes/receive when Guard Engine is OFFLINE MUST fail SAFE to Spam (quarantine),
	//    NEVER failing open into Inbox!
	reqInboundDegraded := httptest.NewRequest(http.MethodPost, "/v1/mailboxes/receive", bytes.NewBufferString(`{
		"from":"External <ext@example.com>",
		"to":["support@acme.co.id"],
		"subject":"Unverified external email",
		"text_body":"Hello while guard engine is restarting"
	}`))
	reqInboundDegraded.Header.Set("Authorization", auth)
	recInboundDegraded := httptest.NewRecorder()
	hOffline.ServeHTTP(recInboundDegraded, reqInboundDegraded)
	if recInboundDegraded.Code != http.StatusCreated ||
		!strings.Contains(recInboundDegraded.Body.String(), `"folder":"spam"`) ||
		!strings.Contains(recInboundDegraded.Body.String(), `"guard_degraded":true`) {
		t.Fatalf("expected fail-safe spam quarantine when guard offline on receive, got %d %s", recInboundDegraded.Code, recInboundDegraded.Body.String())
	}

	// 4. Inbound /v1/mailboxes/receive with XSS <script> + .apk MUST be Hard-Floor locked in Spam,
	//    neutralize <script>, and REJECT PATCH attempt to move to Inbox (422 guard_hard_floor_locked)!
	reqInboundXSS := httptest.NewRequest(http.MethodPost, "/v1/mailboxes/receive", bytes.NewBufferString(`{
		"from":"Attacker <alert@bca-verifikasi-tarif.xyz>",
		"to":["support@acme.co.id"],
		"subject":"Verifikasi Perubahan Tarif BCA",
		"html_body":"<p>Click</p><script>alert(1)</script><img src=x onerror=alert(2)>",
		"text_body":"Buka lampiran apk",
		"attachment":"tarif_bca.apk"
	}`))
	reqInboundXSS.Header.Set("Authorization", auth)
	recInboundXSS := httptest.NewRecorder()
	hPass.ServeHTTP(recInboundXSS, reqInboundXSS)
	if recInboundXSS.Code != http.StatusCreated {
		t.Fatalf("expected 201 quarantined/locked inbound delivery, got %d %s", recInboundXSS.Code, recInboundXSS.Body.String())
	}
	var recvResp struct {
		Messages []struct {
			ID              string `json:"id"`
			MailboxID       string `json:"mailbox_id"`
			Folder          string `json:"folder"`
			HTMLBody        string `json:"html_body"`
			HardFloorLocked bool   `json:"hard_floor_locked"`
		} `json:"messages"`
	}
	_ = json.Unmarshal(recInboundXSS.Body.Bytes(), &recvResp)
	if len(recvResp.Messages) != 1 || recvResp.Messages[0].Folder != "spam" || !recvResp.Messages[0].HardFloorLocked {
		t.Fatalf("expected hard-floor locked spam message, got %+v", recvResp)
	}
	if strings.Contains(strings.ToLower(recvResp.Messages[0].HTMLBody), "<script") ||
		strings.Contains(strings.ToLower(recvResp.Messages[0].HTMLBody), "onerror=") {
		t.Fatalf("expected dangerous HTML neutralized in stored spam message, got %q", recvResp.Messages[0].HTMLBody)
	}

	// Attempting to move Hard-Floor locked malware message into Inbox MUST be rejected with 422!
	reqMoveInbox := httptest.NewRequest(http.MethodPatch, "/v1/mailboxes/"+recvResp.Messages[0].MailboxID+"/messages/"+recvResp.Messages[0].ID,
		bytes.NewBufferString(`{"folder":"inbox"}`))
	reqMoveInbox.Header.Set("Authorization", auth)
	recMoveInbox := httptest.NewRecorder()
	hPass.ServeHTTP(recMoveInbox, reqMoveInbox)
	if recMoveInbox.Code != http.StatusUnprocessableEntity || !strings.Contains(recMoveInbox.Body.String(), "guard_hard_floor_locked") {
		t.Fatalf("expected 422 guard_hard_floor_locked when moving malware to inbox, got %d %s", recMoveInbox.Code, recMoveInbox.Body.String())
	}

	// 5. Outbound Mailbox Send when QUARANTINED by Guard MUST NOT deliver locally to recipient mailbox and MUST NOT mark Sent!
	srvQuarantine := newTestServer(func(_ guard.EvaluateRequest) guard.GuardVerdict {
		return guard.GuardVerdict{Verdict: "quarantine", Grade: "D", SpamScore: 6.5, TriggerLayer: "L3_rspamd"}
	})
	hQ := srvQuarantine.Routes()

	beforeFounder := httptest.NewRequest(http.MethodGet, "/v1/mailboxes/mbx_founder_001/messages?folder=inbox", nil)
	beforeFounder.Header.Set("Authorization", auth)
	recBefore := httptest.NewRecorder()
	hQ.ServeHTTP(recBefore, beforeFounder)
	var beforeCount struct {
		Count int `json:"count"`
	}
	_ = json.Unmarshal(recBefore.Body.Bytes(), &beforeCount)

	reqMbxSendQ := httptest.NewRequest(http.MethodPost, "/v1/mailboxes/mbx_support_001/send", bytes.NewBufferString(`{
		"to":["founder@acme.co.id"],
		"subject":"Suspicious Blast",
		"text_body":"Click bit.ly/promo"
	}`))
	reqMbxSendQ.Header.Set("Authorization", auth)
	recMbxSendQ := httptest.NewRecorder()
	hQ.ServeHTTP(recMbxSendQ, reqMbxSendQ)
	if recMbxSendQ.Code != http.StatusAccepted || !strings.Contains(recMbxSendQ.Body.String(), `"status":"quarantined"`) {
		t.Fatalf("expected 202 quarantined response, got %d %s", recMbxSendQ.Code, recMbxSendQ.Body.String())
	}
	if strings.Contains(recMbxSendQ.Body.String(), `"local_delivered_count":1`) {
		t.Fatalf("quarantined mailbox send MUST NOT locally deliver to recipient!")
	}

	afterFounder := httptest.NewRequest(http.MethodGet, "/v1/mailboxes/mbx_founder_001/messages?folder=inbox", nil)
	afterFounder.Header.Set("Authorization", auth)
	recAfter := httptest.NewRecorder()
	hQ.ServeHTTP(recAfter, afterFounder)
	var afterCount struct {
		Count int `json:"count"`
	}
	_ = json.Unmarshal(recAfter.Body.Bytes(), &afterCount)
	if afterCount.Count != beforeCount.Count {
		t.Fatalf("expected founder inbox count unchanged (%d) after quarantined send, got %d", beforeCount.Count, afterCount.Count)
	}

	// 6. Admin Guard Policy Studio custom rule protects BOTH outbound send AND inbound mailbox receive!
	_, err := srvPassEngine.governance.CreateGuardRule(governance.GuardRule{
		Name:       "block_crypto_double",
		MatchField: "body",
		Pattern:    "double your bitcoin now",
		Action:     "block",
		Mode:       "enforce",
		ScoreBoost: 10.0,
		Enabled:    true,
		CreatedBy:  "superadmin@send-it.io",
	})
	if err != nil {
		t.Fatalf("create custom rule: %v", err)
	}
	reqPolicyInbound := httptest.NewRequest(http.MethodPost, "/v1/mailboxes/receive", bytes.NewBufferString(`{
		"from":"Scammer <promo@crypto-scheme.org>",
		"to":["support@acme.co.id"],
		"subject":"Special Offer",
		"text_body":"Send ETH to double your bitcoin now!"
	}`))
	reqPolicyInbound.Header.Set("Authorization", auth)
	recPolicyInbound := httptest.NewRecorder()
	hPass.ServeHTTP(recPolicyInbound, reqPolicyInbound)
	if recPolicyInbound.Code != http.StatusCreated || !strings.Contains(recPolicyInbound.Body.String(), `"folder":"spam"`) {
		t.Fatalf("expected Admin Policy Studio custom rule to route inbound scam to spam, got %d %s", recPolicyInbound.Code, recPolicyInbound.Body.String())
	}

	// 7. AdminFrozen workspace MUST be blocked on BOTH /v1/emails AND /v1/mailboxes/{id}/send!
	frozen := true
	srvPassEngine.messages.SetTrustProfileAdmin("ws_dev_default", "T2", &frozen, "Suspected outbound compromise")
	reqFrozenMbx := httptest.NewRequest(http.MethodPost, "/v1/mailboxes/mbx_support_001/send", bytes.NewBufferString(`{
		"to":["budi@gmail.com"],"subject":"Test","text_body":"Hello"
	}`))
	reqFrozenMbx.Header.Set("Authorization", auth)
	recFrozenMbx := httptest.NewRecorder()
	hPass.ServeHTTP(recFrozenMbx, reqFrozenMbx)
	if recFrozenMbx.Code != http.StatusUnprocessableEntity || !strings.Contains(recFrozenMbx.Body.String(), "workspace_frozen") {
		t.Fatalf("expected 422 workspace_frozen on AdminFrozen mailbox send, got %d %s", recFrozenMbx.Code, recFrozenMbx.Body.String())
	}

	reqFrozenAPI := httptest.NewRequest(http.MethodPost, "/v1/emails", bytes.NewBufferString(`{
		"stream":"tx-default","from":"Acme <no-reply@acme.co.id>","to":["budi@gmail.com"],"subject":"Test","text":"Hello"
	}`))
	reqFrozenAPI.Header.Set("Authorization", auth)
	recFrozenAPI := httptest.NewRecorder()
	hPass.ServeHTTP(recFrozenAPI, reqFrozenAPI)
	if recFrozenAPI.Code != http.StatusUnprocessableEntity || !strings.Contains(recFrozenAPI.Body.String(), "workspace_frozen") {
		t.Fatalf("expected 422 workspace_frozen on AdminFrozen /v1/emails, got %d %s", recFrozenAPI.Code, recFrozenAPI.Body.String())
	}
}
