package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/send-it/sendit-core/internal/guardclient"
)

func TestAdminWave2FourEyesApprovalsKillSwitchesFlagsAndGuardStudio(t *testing.T) {
	srv := newTestServer(func(_ guardclient.EvaluateRequest) guardclient.GuardVerdict {
		return guardclient.GuardVerdict{Verdict: "pass", Grade: "A", DeliverabilityScore: 96, SpamScore: 0.4}
	})
	h := srv.Routes()

	superToken, _ := loginAdminHelper(t, h, "superadmin@send-it.io", "SendItAdmin#2026")
	delivToken, _ := loginAdminHelper(t, h, "deliverability@send-it.io", "SendItMta#2026")
	supportToken, _ := loginAdminHelper(t, h, "support@send-it.io", "SendItSupport#2026")

	// --- 1. Maker-Checker (Four-Eyes) Global Kill Switch: force_global_ses_failover ---
	// Support is denied (403)
	reqSupDenied := httptest.NewRequest(http.MethodPut, "/v1/admin/killswitches/force_global_ses_failover",
		bytes.NewBufferString(`{"active":true,"reason":"Unauthorized attempt"}`))
	reqSupDenied.Header.Set("Authorization", "Bearer "+supportToken)
	recSupDenied := httptest.NewRecorder()
	h.ServeHTTP(recSupDenied, reqSupDenied)
	if recSupDenied.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for support triggering kill switch, got %d", recSupDenied.Code)
	}

	// Super Admin (Maker) triggers Four-Eyes switch -> 202 Accepted pending second approver!
	reqKS := httptest.NewRequest(http.MethodPut, "/v1/admin/killswitches/force_global_ses_failover",
		bytes.NewBufferString(`{"active":true,"reason":"DC Jakarta port 25 transit drop","ticket_ref":"INC-2026-88"}`))
	reqKS.Header.Set("Authorization", "Bearer "+superToken)
	recKS := httptest.NewRecorder()
	h.ServeHTTP(recKS, reqKS)
	if recKS.Code != http.StatusAccepted || !strings.Contains(recKS.Body.String(), "pending_four_eyes_approval") {
		t.Fatalf("expected 202 pending_four_eyes_approval, got %d %s", recKS.Code, recKS.Body.String())
	}
	var ksQueueResp struct {
		Approval struct {
			ID string `json:"id"`
		} `json:"approval"`
	}
	_ = json.Unmarshal(recKS.Body.Bytes(), &ksQueueResp)
	if ksQueueResp.Approval.ID == "" {
		t.Fatalf("expected approval id in 202 response")
	}

	// Segregation of Duties: Maker CANNOT approve their own request -> 403 self_approval_forbidden!
	reqSelfApr := httptest.NewRequest(http.MethodPost, "/v1/admin/approvals/"+ksQueueResp.Approval.ID+"/approve",
		bytes.NewBufferString(`{"note":"Trying to self approve"}`))
	reqSelfApr.Header.Set("Authorization", "Bearer "+superToken)
	recSelfApr := httptest.NewRecorder()
	h.ServeHTTP(recSelfApr, reqSelfApr)
	if recSelfApr.Code != http.StatusForbidden || !strings.Contains(recSelfApr.Body.String(), "self_approval_forbidden") {
		t.Fatalf("expected 403 self_approval_forbidden, got %d %s", recSelfApr.Code, recSelfApr.Body.String())
	}

	// Deliverability Ops (Checker != Maker) approves with fresh MFA -> executes atomically!
	reqPeerApr := httptest.NewRequest(http.MethodPost, "/v1/admin/approvals/"+ksQueueResp.Approval.ID+"/approve",
		bytes.NewBufferString(`{"note":"Verified packet loss on DC-JKT"}`))
	reqPeerApr.Header.Set("Authorization", "Bearer "+delivToken)
	recPeerApr := httptest.NewRecorder()
	h.ServeHTTP(recPeerApr, reqPeerApr)
	if recPeerApr.Code != http.StatusOK || !strings.Contains(recPeerApr.Body.String(), "approved_executed") {
		t.Fatalf("expected 200 approved_executed from second admin, got %d %s", recPeerApr.Code, recPeerApr.Body.String())
	}

	// Live Email Send Verification: email MUST now route to aws_ses_failover!
	reqSendSES := httptest.NewRequest(http.MethodPost, "/v1/emails",
		bytes.NewBufferString(`{"stream":"tx-default","from":"otp@demo.send-it.io","to":["alice@gmail.com"],"subject":"Your OTP Code","text":"Code 992120"}`))
	reqSendSES.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recSendSES := httptest.NewRecorder()
	h.ServeHTTP(recSendSES, reqSendSES)
	if recSendSES.Code != http.StatusAccepted || !strings.Contains(recSendSES.Body.String(), `"delivery_backend":"aws_ses_failover"`) {
		t.Fatalf("expected live email routed to aws_ses_failover, got %d %s", recSendSES.Code, recSendSES.Body.String())
	}

	// --- 2. Emergency Broadcast Pause: blocks mkt-promo (503) while keeping tx-default flowing (202) ---
	reqBcastPause := httptest.NewRequest(http.MethodPut, "/v1/admin/killswitches/pause_all_broadcast",
		bytes.NewBufferString(`{"active":true,"reason":"Temporary marketing pause during spam triage","ticket_ref":"INC-89"}`))
	reqBcastPause.Header.Set("Authorization", "Bearer "+delivToken)
	recBcastPause := httptest.NewRecorder()
	h.ServeHTTP(recBcastPause, reqBcastPause)
	if recBcastPause.Code != http.StatusOK {
		t.Fatalf("expected 200 activating broadcast pause, got %d %s", recBcastPause.Code, recBcastPause.Body.String())
	}

	reqSendMkt := httptest.NewRequest(http.MethodPost, "/v1/emails",
		bytes.NewBufferString(`{"stream":"mkt-promo","from":"news@demo.send-it.io","to":["alice@gmail.com"],"subject":"Flash Sale","text":"50% off today"}`))
	reqSendMkt.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recSendMkt := httptest.NewRecorder()
	h.ServeHTTP(recSendMkt, reqSendMkt)
	if recSendMkt.Code != http.StatusServiceUnavailable || !strings.Contains(recSendMkt.Body.String(), "killswitch_active") {
		t.Fatalf("expected 503 killswitch_active for broadcast stream, got %d %s", recSendMkt.Code, recSendMkt.Body.String())
	}

	// --- 3. Feature Flags & Per-Tenant Quota Overrides ---
	reqFlag := httptest.NewRequest(http.MethodPost, "/v1/admin/flags",
		bytes.NewBufferString(`{"key":"smart_send_time_ai","name":"AI Send-Time Optimization","enabled":true,"target_workspaces":["ws_dev_default"],"ticket_ref":"OPS-901"}`))
	reqFlag.Header.Set("Authorization", "Bearer "+superToken)
	recFlag := httptest.NewRecorder()
	h.ServeHTTP(recFlag, reqFlag)
	if recFlag.Code != http.StatusOK {
		t.Fatalf("expected 200 creating feature flag, got %d %s", recFlag.Code, recFlag.Body.String())
	}

	reqEvalFlag := httptest.NewRequest(http.MethodGet, "/v1/admin/flags/evaluate?key=smart_send_time_ai&workspace_id=ws_dev_default", nil)
	reqEvalFlag.Header.Set("Authorization", "Bearer "+superToken)
	recEvalFlag := httptest.NewRecorder()
	h.ServeHTTP(recEvalFlag, reqEvalFlag)
	if recEvalFlag.Code != http.StatusOK || !strings.Contains(recEvalFlag.Body.String(), `"enabled":true`) {
		t.Fatalf("expected flag evaluated enabled=true for ws_dev_default, got %d %s", recEvalFlag.Code, recEvalFlag.Body.String())
	}

	reqQuota := httptest.NewRequest(http.MethodPost, "/v1/admin/quotas",
		bytes.NewBufferString(`{"workspace_id":"ws_dev_default","daily_send_cap":500000,"burst_per_second":250,"max_batch_size":500,"ticket_ref":"ENT-77","reason":"Harbolnas 12.12 flash sale burst","ttl_hours":72}`))
	reqQuota.Header.Set("Authorization", "Bearer "+superToken)
	recQuota := httptest.NewRecorder()
	h.ServeHTTP(recQuota, reqQuota)
	if recQuota.Code != http.StatusOK || !strings.Contains(recQuota.Body.String(), `"daily_send_cap":500000`) {
		t.Fatalf("expected 200 setting quota override, got %d %s", recQuota.Code, recQuota.Body.String())
	}

	// --- 4. Send-It Guard Policy Studio: Shadow Dry-Run -> Enforce Live Pipeline Test ---
	// Seeded rule 'rule_id_pinjol_lure' starts in SHADOW mode -> message passes AND logs a shadow hit!
	reqShadowMail := httptest.NewRequest(http.MethodPost, "/v1/emails",
		bytes.NewBufferString(`{"stream":"tx-default","from":"promo@demo.send-it.io","to":["bob@gmail.com"],"subject":"Dana Cair Tanpa Syarat 50 Juta","text":"Klik segera"}`))
	reqShadowMail.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recShadowMail := httptest.NewRecorder()
	h.ServeHTTP(recShadowMail, reqShadowMail)
	if recShadowMail.Code != http.StatusAccepted {
		t.Fatalf("expected shadow rule to allow delivery (202), got %d %s", recShadowMail.Code, recShadowMail.Body.String())
	}

	reqStudio := httptest.NewRequest(http.MethodGet, "/v1/admin/guard-studio", nil)
	reqStudio.Header.Set("Authorization", "Bearer "+superToken)
	recStudio := httptest.NewRecorder()
	h.ServeHTTP(recStudio, reqStudio)
	if recStudio.Code != http.StatusOK || !strings.Contains(recStudio.Body.String(), "rule_id_pinjol_lure") || !strings.Contains(recStudio.Body.String(), "Dana Cair Tanpa Syarat") {
		t.Fatalf("expected shadow hit logged in guard-studio, got %d %s", recStudio.Code, recStudio.Body.String())
	}

	// Flip rule_id_pinjol_lure to ENFORCE -> identical email is now hard-blocked (422)!
	reqFlip := httptest.NewRequest(http.MethodPut, "/v1/admin/guard-studio/rules/rule_id_pinjol_lure",
		bytes.NewBufferString(`{"mode":"enforce","enabled":true}`))
	reqFlip.Header.Set("Authorization", "Bearer "+superToken)
	recFlip := httptest.NewRecorder()
	h.ServeHTTP(recFlip, reqFlip)
	if recFlip.Code != http.StatusOK || !strings.Contains(recFlip.Body.String(), `"mode":"enforce"`) {
		t.Fatalf("expected 200 flipping rule to enforce, got %d %s", recFlip.Code, recFlip.Body.String())
	}

	reqBlockedMail := httptest.NewRequest(http.MethodPost, "/v1/emails",
		bytes.NewBufferString(`{"stream":"tx-default","from":"promo@demo.send-it.io","to":["bob@gmail.com"],"subject":"Dana Cair Tanpa Syarat 50 Juta","text":"Klik segera"}`))
	reqBlockedMail.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recBlockedMail := httptest.NewRecorder()
	h.ServeHTTP(recBlockedMail, reqBlockedMail)
	if recBlockedMail.Code != http.StatusUnprocessableEntity || !strings.Contains(recBlockedMail.Body.String(), "L3_policy_studio:") {
		t.Fatalf("expected 422 guard_blocked by enforced Policy Studio rule, got %d %s", recBlockedMail.Code, recBlockedMail.Body.String())
	}

	// --- 5. Global Suppression Registry: Hard-blocks delisting spam_trap; allows audited bounce delist ---
	reqAddTrap := httptest.NewRequest(http.MethodPost, "/v1/admin/suppressions",
		bytes.NewBufferString(`{"workspace_id":"ws_dev_default","email":"honey@spamtrap.example","reason":"spam_trap","rfc_status":"5.7.1"}`))
	reqAddTrap.Header.Set("Authorization", "Bearer "+superToken)
	h.ServeHTTP(httptest.NewRecorder(), reqAddTrap)

	reqAddBounce := httptest.NewRequest(http.MethodPost, "/v1/admin/suppressions",
		bytes.NewBufferString(`{"workspace_id":"ws_dev_default","email":"recovered@customer.co.id","reason":"hard_bounce","rfc_status":"5.1.1"}`))
	reqAddBounce.Header.Set("Authorization", "Bearer "+superToken)
	h.ServeHTTP(httptest.NewRecorder(), reqAddBounce)

	// Attempting to delist verified spam_trap MUST return 403 spam_trap_protected!
	reqDelTrap := httptest.NewRequest(http.MethodDelete, "/v1/admin/suppressions",
		bytes.NewBufferString(`{"workspace_id":"ws_dev_default","email":"honey@spamtrap.example","reason":"Customer asked nicely"}`))
	reqDelTrap.Header.Set("Authorization", "Bearer "+superToken)
	recDelTrap := httptest.NewRecorder()
	h.ServeHTTP(recDelTrap, reqDelTrap)
	if recDelTrap.Code != http.StatusForbidden || !strings.Contains(recDelTrap.Body.String(), "spam_trap_protected") {
		t.Fatalf("expected 403 spam_trap_protected, got %d %s", recDelTrap.Code, recDelTrap.Body.String())
	}

	// Audited delist of normal hard_bounce succeeds
	reqDelBounce := httptest.NewRequest(http.MethodDelete, "/v1/admin/suppressions",
		bytes.NewBufferString(`{"workspace_id":"ws_dev_default","email":"recovered@customer.co.id","reason":"Customer fixed mailbox quota per ZD-9901"}`))
	reqDelBounce.Header.Set("Authorization", "Bearer "+superToken)
	recDelBounce := httptest.NewRecorder()
	h.ServeHTTP(recDelBounce, reqDelBounce)
	if recDelBounce.Code != http.StatusOK || !strings.Contains(recDelBounce.Body.String(), `"delisted":true`) {
		t.Fatalf("expected 200 audited delist of non-trap bounce, got %d %s", recDelBounce.Code, recDelBounce.Body.String())
	}

	// Verify platform SHA-256 audit chain integrity
	reqVerify := httptest.NewRequest(http.MethodGet, "/v1/admin/audit-logs/verify", nil)
	reqVerify.Header.Set("Authorization", "Bearer "+superToken)
	recVerify := httptest.NewRecorder()
	h.ServeHTTP(recVerify, reqVerify)
	if recVerify.Code != http.StatusOK || !strings.Contains(recVerify.Body.String(), `"chain_valid":true`) {
		t.Fatalf("expected intact SHA-256 audit chain, got %d %s", recVerify.Code, recVerify.Body.String())
	}
}
