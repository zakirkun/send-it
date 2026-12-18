package engagement

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestPreferenceTokenAutoSunsetProactiveAlertsAndHealthCoach(t *testing.T) {
	mgr := NewManager("secret-w2")

	// 1. Signed zero-login Preference Center token round-trip & tamper rejection
	tok, err := mgr.GeneratePreferenceToken("ws_dev_default", "vip@nusantara.co.id")
	if err != nil {
		t.Fatalf("generate preference token: %v", err)
	}
	ws, email, err := mgr.VerifyPreferenceToken(tok)
	if err != nil || ws != "ws_dev_default" || email != "vip@nusantara.co.id" {
		t.Fatalf("verify preference token failed: ws=%s email=%s err=%v", ws, email, err)
	}
	if _, _, err := mgr.VerifyPreferenceToken(tok + "tampered"); err == nil {
		t.Fatalf("expected tampered preference token rejected")
	}

	pref := mgr.SaveSubscriberPreference("ws_dev_default", "vip@nusantara.co.id", map[string]bool{"weekly_digest": true, "promotions": false}, "weekly_digest", false)
	if pref.Frequency != "weekly_digest" || pref.GlobalUnsubscribed {
		t.Fatalf("expected weekly_digest preference saved, got %+v", pref)
	}

	// 2. Auto-Sunset sweeps dormant Cold contact without touching VIP/Engaged contacts
	sunsetted, _ := mgr.RunAutoSunset("ws_dev_default")
	if len(sunsetted) != 1 || sunsetted[0] != "cold-user@example.com" {
		t.Fatalf("expected exactly cold-user@example.com sunsetted, got %v", sunsetted)
	}

	// 3. Proactive Alert Rule dispatches real HTTP JSON payload to Slack/Webhook receiver
	var received atomic.Bool
	hookSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received.Store(true)
		w.WriteHeader(http.StatusOK)
	}))
	defer hookSrv.Close()

	rule, err := mgr.CreateAlertRule(AlertRule{
		WorkspaceID:  "ws_dev_default",
		Name:         "Webhook Test Alert",
		TriggerType:  "complaint_rate_warning",
		ThresholdPct: 0.15,
		Channel:      "webhook",
		Destination:  hookSrv.URL,
	})
	if err != nil {
		t.Fatalf("create alert rule: %v", err)
	}
	del, err := mgr.DispatchTestAlert(context.Background(), "ws_dev_default", rule.ID)
	if err != nil || del.Status != "sent" || !received.Load() {
		t.Fatalf("expected live webhook test alert delivered, got %+v err=%v", del, err)
	}

	// 4. Deliverability Health Coach detects critical complaint breach and outputs bilingual actions
	report := ComputeHealthReport(HealthCoachInput{
		WorkspaceID: "ws_dev_default", TotalDomains: 1, VerifiedDomains: 1, EnforcedDMARC: false,
		ComplaintRatePct: 0.35, BounceRatePct: 4.2, ColdContactsCount: 2, ActiveAlertsCount: 0,
	})
	if report.Score >= 70 || len(report.Actions) < 4 {
		t.Fatalf("expected low score with >=4 fix actions, got score=%d actions=%d", report.Score, len(report.Actions))
	}
}
