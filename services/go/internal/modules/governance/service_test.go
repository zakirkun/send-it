package governance

import (
	"strings"
	"testing"
	"time"
)

func TestKillSwitchesFeatureFlagsGuardShadowEnforceAndMakerChecker(t *testing.T) {
	mgr := NewManager()

	// 1. Kill Switches: broadcast pause blocks marketing while allowing transactional OTPs
	_, err := mgr.SetKillSwitch("pause_all_broadcast", true, nil, "Complaint spike investigation", "INC-401", "deliverability@send-it.io")
	if err != nil {
		t.Fatalf("set broadcast kill switch: %v", err)
	}
	if blocked, key, _, _ := mgr.CheckSendAllowed("broadcast", []string{"user@gmail.com"}); !blocked || key != "pause_all_broadcast" {
		t.Fatalf("expected broadcast traffic blocked by pause_all_broadcast")
	}
	if blocked, _, _, _ := mgr.CheckSendAllowed("transactional", []string{"user@gmail.com"}); blocked {
		t.Fatalf("expected transactional traffic to keep flowing when only broadcast is paused")
	}

	// Target MX pause blocks outlook.com but lets gmail.com through
	_, err = mgr.SetKillSwitch("pause_target_mx", true, []string{"outlook.com"}, "SNDS Yellow triage", "INC-402", "deliverability@send-it.io")
	if err != nil {
		t.Fatalf("set mx kill switch: %v", err)
	}
	if blocked, key, _, _ := mgr.CheckSendAllowed("transactional", []string{"ceo@outlook.com"}); !blocked || key != "pause_target_mx" {
		t.Fatalf("expected outlook.com destination paused")
	}
	if blocked, _, _, _ := mgr.CheckSendAllowed("transactional", []string{"ceo@gmail.com"}); blocked {
		t.Fatalf("expected gmail.com destination unaffected")
	}

	// 2. Feature Flags prerequisite check & cohort targeting
	if _, err := mgr.UpsertFlag(FeatureFlag{
		Key: "child_flag", Name: "Child Feature", Enabled: true, PrerequisiteKey: "bimi_vmc_enforcement", TicketRef: "OPS-200",
	}, "superadmin@send-it.io"); err == nil {
		t.Fatalf("expected prerequisite error when parent flag is disabled")
	}
	if ok, reason := mgr.EvaluateFlag("dedicated_ip_auto_warmup", "ws_x", "T1", "scale"); !ok || reason != "plan_targeted" {
		t.Fatalf("expected scale plan to match dedicated_ip_auto_warmup, got ok=%v reason=%s", ok, reason)
	}

	// 3. Guard Policy Studio: Shadow mode logs hit without blocking -> Flip to Enforce blocks!
	evalShadow := mgr.EvaluateCustomRules("ws_1", "promo@loan.example", "Dana Cair Tanpa Syarat Hari Ini", "Klik sekarang", "")
	if evalShadow.MatchedEnforce || len(evalShadow.ShadowMatched) == 0 {
		t.Fatalf("expected shadow hit without enforcing block, got %+v", evalShadow)
	}
	if mgr.TotalShadowHits() != 1 {
		t.Fatalf("expected 1 shadow hit recorded, got %d", mgr.TotalShadowHits())
	}

	if _, err := mgr.UpdateGuardRuleMode("rule_id_pinjol_lure", "enforce", nil); err != nil {
		t.Fatalf("flip rule to enforce: %v", err)
	}
	evalEnforce := mgr.EvaluateCustomRules("ws_1", "promo@loan.example", "Dana Cair Tanpa Syarat Hari Ini", "Klik sekarang", "")
	if !evalEnforce.MatchedEnforce || evalEnforce.Action != "block" {
		t.Fatalf("expected enforced block after mode flip, got %+v", evalEnforce)
	}

	// 4. Maker-Checker (Four-Eyes): Maker CANNOT approve own request; second admin approves cleanly!
	apr, err := mgr.CreateApproval(ApprovalRequest{
		ActionType:     "killswitch.toggle",
		TargetResource: "force_global_ses_failover",
		Summary:        "Activate Global AWS SES Failover",
		TicketRef:      "INC-500",
		Reason:         "Datacenter port 25 transit degradation",
		AfterPayload:   map[string]any{"active": true},
		MakerEmail:     "superadmin@send-it.io",
	})
	if err != nil {
		t.Fatalf("create approval: %v", err)
	}
	if _, err := mgr.Approve(apr.ID, "superadmin@send-it.io", "self approving"); err == nil || !strings.Contains(err.Error(), "self_approval_forbidden") {
		t.Fatalf("expected self_approval_forbidden when maker tries to approve own request, got: %v", err)
	}
	approved, err := mgr.Approve(apr.ID, "deliverability@send-it.io", "Confirmed packet loss on DC-JKT")
	if err != nil || approved.Status != "approved_executed" || approved.CheckerEmail != "deliverability@send-it.io" {
		t.Fatalf("expected second-person approval to succeed, got %+v err=%v", approved, err)
	}

	// 5. Expired approval (24h TTL) is rejected automatically
	expiredReq, _ := mgr.CreateApproval(ApprovalRequest{
		ActionType:     "killswitch.toggle",
		TargetResource: "pause_all_outbound",
		Reason:         "Expired test",
		MakerEmail:     "superadmin@send-it.io",
		ExpiresAt:      time.Now().UTC().Add(-1 * time.Minute),
	})
	if _, err := mgr.Approve(expiredReq.ID, "trust@send-it.io", "too late"); err == nil || !strings.Contains(err.Error(), "approval_expired") {
		t.Fatalf("expected approval_expired error, got %v", err)
	}
}
