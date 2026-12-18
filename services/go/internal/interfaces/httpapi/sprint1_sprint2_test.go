package httpapi

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/send-it/sendit-core/internal/infrastructure/dns"
	"github.com/send-it/sendit-core/internal/infrastructure/guard"
	"github.com/send-it/sendit-core/internal/modules/automation"
	"github.com/send-it/sendit-core/internal/modules/campaign"
	"github.com/send-it/sendit-core/internal/modules/customerportal"
	"github.com/send-it/sendit-core/internal/modules/engagement"
	"github.com/send-it/sendit-core/internal/modules/finopsstudio"
)

func newPassTestServer() *Server {
	return newTestServer(func(_ guard.EvaluateRequest) guard.GuardVerdict {
		return guard.GuardVerdict{Verdict: "pass", Grade: "A", DeliverabilityScore: 96}
	})
}

func TestSprint1_ScheduledAndDelayedDripWorkers(t *testing.T) {
	srv := newPassTestServer()
	defer srv.Close(context.Background())

	// 1. Schedule an email 1 minute in the future, then run worker with future clock -> claims & dispatches once.
	sendAt := time.Now().UTC().Add(1 * time.Minute)
	sch, err := srv.customerPortal.ScheduleEmail(customerportal.ScheduledEmail{
		WorkspaceID: "ws_dev_default",
		Stream:      "tx-default",
		From:        "Acme <no-reply@acme.co.id>",
		To:          []string{"budi@gmail.com"},
		Subject:     "Scheduled Reminder",
		Text:        "Your invoice is ready.",
		SendAt:      sendAt,
	})
	if err != nil {
		t.Fatalf("ScheduleEmail failed: %v", err)
	}
	if dispatched := srv.ProcessDueScheduledEmails(context.Background(), sendAt.Add(5*time.Second)); dispatched != 1 {
		t.Fatalf("expected 1 due scheduled email claimed, got %d", dispatched)
	}
	// Second tick must NOT double-dispatch!
	if dispatchedAgain := srv.ProcessDueScheduledEmails(context.Background(), sendAt.Add(10*time.Second)); dispatchedAgain != 0 {
		t.Fatalf("expected 0 duplicate scheduled dispatches, got %d", dispatchedAgain)
	}
	items := srv.customerPortal.ListScheduled("ws_dev_default")
	if len(items) != 1 || items[0].ID != sch.ID || items[0].Status != "dispatched" {
		t.Fatalf("expected scheduled item status=dispatched, got %+v", items)
	}

	// 2. Create delayed drip automation workflow (10m delay -> send_email), trigger, then run worker at +15m.
	_, err = srv.automations.CreateWorkflow("ws_dev_default", "Onboarding Drip", "user.signed_up", []automation.Step{
		{Type: "delay", DelayMinutes: 10},
		{Type: "send_email", From: "Acme <no-reply@acme.co.id>", Subject: "Welcome {{name}}", TextBody: "Hi {{name}}!"},
	})
	if err != nil {
		t.Fatalf("CreateWorkflow failed: %v", err)
	}
	runs := srv.automations.TriggerEvent("ws_dev_default", "user.signed_up", "siti@gmail.com", map[string]string{"name": "Siti"},
		func(from, to, subject, htmlBody, textBody string) (string, string, string) {
			return "immediate", "executed", "queued"
		},
	)
	if len(runs) != 1 || runs[0].Steps[1].Status != "scheduled" {
		t.Fatalf("expected delayed step status=scheduled initially, got %+v", runs)
	}
	if jobsRun := srv.ProcessDueAutomationJobs(context.Background(), time.Now().UTC().Add(15*time.Minute)); jobsRun != 1 {
		t.Fatalf("expected 1 due delayed automation job processed, got %d", jobsRun)
	}
	updatedRuns := srv.automations.ListRuns("ws_dev_default")
	if len(updatedRuns) == 0 || updatedRuns[0].Steps[1].Status != "executed" {
		t.Fatalf("expected delayed drip step status=executed after worker run, got %+v", updatedRuns)
	}
}

func TestSprint1_ProactiveAlertsCooldownAndDailyMaintenance(t *testing.T) {
	srv := newPassTestServer()
	defer srv.Close(context.Background())

	sentEmails := 0
	srv.engagement.SetAlertEmailSender(func(_ context.Context, to, subject, body string) error {
		sentEmails++
		return nil
	})
	_, err := srv.engagement.CreateAlertRule(engagement.AlertRule{
		WorkspaceID:     "ws_dev_default",
		Name:            "Bounce Alert",
		TriggerType:     "bounce_rate",
		ThresholdPct:    5.0,
		Channel:         "email",
		Destination:     "ops@acme.co.id",
		CooldownMinutes: 30,
	})
	if err != nil {
		t.Fatalf("CreateAlertRule failed: %v", err)
	}
	d1 := srv.engagement.EvaluateTrigger(context.Background(), "ws_dev_default", "bounce_rate", 6.5, "bounce spike")
	if len(d1) != 1 || d1[0].Status != "sent" || sentEmails != 1 {
		t.Fatalf("expected 1 real email alert sent, got %+v (sentEmails=%d)", d1, sentEmails)
	}
	// Immediate re-evaluation must be deduplicated by cooldown.
	d2 := srv.engagement.EvaluateTrigger(context.Background(), "ws_dev_default", "bounce_rate", 7.0, "bounce spike again")
	if len(d2) != 0 {
		t.Fatalf("expected cooldown to suppress duplicate alert, got %d", len(d2))
	}

	// Daily maintenance: enable sunset policy & verify cold unengaged contact gets sunsetted + suppressed.
	srv.engagement.UpdateSunsetPolicy(engagement.SunsetPolicy{
		WorkspaceID:         "ws_dev_default",
		Enabled:             true,
		InactiveDays:        30,
		MinSendsWithoutOpen: 3,
		Action:              "suppress",
	})
	for i := 0; i < 4; i++ {
		_, _ = srv.engagement.RecordEngagementEvent("ws_dev_default", "cold@example.com", "", "sent", "camp")
	}
	_, sunsetCount := srv.RunDailyMaintenance(time.Now().UTC().Add(48 * time.Hour).Format("2006-01-02"))
	if sunsetCount < 1 {
		t.Fatalf("expected at least 1 cold contact sunsetted by RunDailyMaintenance, got %d", sunsetCount)
	}
	if _, suppressed := srv.messages.GetSuppression("ws_dev_default", "cold@example.com"); !suppressed {
		t.Fatalf("expected sunsetted contact to be added to workspace suppressions")
	}
}

func TestSprint1_WebhookPerWorkspaceDLQIsolation(t *testing.T) {
	srv := newPassTestServer()
	defer srv.Close(context.Background())

	_, _, err := srv.webhooks.Register("ws_tenant_a", "https://example.com/hook-a", []string{"email.accepted"})
	if err != nil {
		t.Fatalf("register tenant A failed: %v", err)
	}
	_, _, err = srv.webhooks.Register("ws_tenant_b", "https://example.com/hook-b", []string{"email.accepted"})
	if err != nil {
		t.Fatalf("register tenant B failed: %v", err)
	}
	srv.webhooks.Emit("ws_tenant_a", "email.accepted", map[string]any{"id": "a1"})
	// Flood tenant B with 260 events (> 250 cap).
	for i := 0; i < 260; i++ {
		srv.webhooks.Emit("ws_tenant_b", "email.accepted", map[string]any{"i": i})
	}
	// Tenant A's delivery must remain untouched!
	delA := srv.webhooks.ListDeliveries("ws_tenant_a", 10)
	if len(delA) != 1 {
		t.Fatalf("expected tenant A webhook history isolated (1 item), got %d", len(delA))
	}
}

func TestSprint2_LivePoliciesFreeCapSpendCapAndCircuitBreaker(t *testing.T) {
	srv := newPassTestServer()
	defer srv.Close(context.Background())
	handler := srv.Routes()

	// 1. Free plan hard-stop at 3,000 emails (S4-08)
	_, _ = srv.billing.AdminSetSubscription("ws_dev_default", "free", "IDR", "midtrans")
	srv.billing.RecordUsage("ws_dev_default", "tx", 3000)

	body, _ := json.Marshal(map[string]any{
		"stream":  "tx-default",
		"from":    "Acme <no-reply@acme.co.id>",
		"to":      []string{"user@gmail.com"},
		"subject": "Over Free Quota",
		"text":    "Should be blocked by Free plan hard-stop",
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/emails", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusPaymentRequired {
		t.Fatalf("expected 402 Payment Required when Free plan 3,000 hard-stop reached, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Upgrade to Starter + enable IDR SpendCapPolicy below plan price -> broadcast send blocked (S4-05)
	_, _ = srv.billing.AdminSetSubscription("ws_dev_default", "starter", "IDR", "midtrans")
	_, _ = srv.finopsStudio.SaveSpendCap(finopsstudio.SpendCapPolicy{
		WorkspaceID:          "ws_dev_default",
		Enabled:              true,
		Currency:             "IDR",
		HardCapMinor:         100000, // Lower than starter IDR price (229,000)
		AlertAtPct:           80,
		PauseBroadcastsOnCap: true,
	})
	mktBody, _ := json.Marshal(map[string]any{
		"stream":  "mkt-promo",
		"from":    "Acme <no-reply@acme.co.id>",
		"to":      []string{"user@gmail.com"},
		"subject": "Promo",
		"text":    "Blocked by spend cap",
	})
	reqCap := httptest.NewRequest(http.MethodPost, "/v1/emails", bytes.NewReader(mktBody))
	reqCap.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recCap := httptest.NewRecorder()
	handler.ServeHTTP(recCap, reqCap)
	if recCap.Code != http.StatusPaymentRequired {
		t.Fatalf("expected 402 spend_cap_reached on broadcast over SpendCapPolicy, got %d: %s", recCap.Code, recCap.Body.String())
	}

	// 3. Deliverability CircuitBreakerTrip auto-freezes workspace (S4-12)
	for i := 0; i < 3; i++ {
		fbBody, _ := json.Marshal(map[string]any{
			"recipient":          fmt.Sprintf("complainer%d@gmail.com", i),
			"feedback_type":      "spam_complaint",
			"isp":                "gmail",
			"delivered_baseline": 100,
		})
		fbReq := httptest.NewRequest(http.MethodPost, "/v1/deliverability/feedback", bytes.NewReader(fbBody))
		fbReq.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
		fbRec := httptest.NewRecorder()
		handler.ServeHTTP(fbRec, fbReq)
		if fbRec.Code != http.StatusOK {
			t.Fatalf("feedback recording failed: %d %s", fbRec.Code, fbRec.Body.String())
		}
	}
	tp := srv.messages.GetTrustProfile("ws_dev_default", "T2")
	if !tp.AutoFrozen {
		t.Fatalf("expected deliverability CircuitBreakerTrip to auto-freeze workspace, got %+v", tp)
	}
}

func TestSprint2_CampaignPreflightGateAndPaymentWebhooks(t *testing.T) {
	srv := newPassTestServer()
	defer srv.Close(context.Background())
	handler := srv.Routes()

	// 1. Campaign in preflight_failed cannot be sent (409 Conflict — S4-11)
	aud, _ := srv.audiences.CreateAudience("ws_dev_default", "Newsletter", "Jl Sudirman Jakarta", false)
	_, _ = srv.audiences.UpsertContact("ws_dev_default", aud.ID, "budi@gmail.com", "Budi", "Santoso", "id-ID", "explicit_opt_in", "api", "127.0.0.1", nil)
	cmp, _ := srv.campaigns.CreateCampaign("ws_dev_default", "Promo", aud.ID, "", "Acme <no-reply@acme.co.id>", "Subj", "<p>Hi</p>", "Hi")
	_, _ = srv.campaigns.UpdatePreflight("ws_dev_default", cmp.ID, false, 9.5, "F")

	sendReq := httptest.NewRequest(http.MethodPost, "/v1/campaigns/"+cmp.ID+"/send", nil)
	sendReq.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	sendRec := httptest.NewRecorder()
	handler.ServeHTTP(sendRec, sendReq)
	if sendRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict launching preflight_failed campaign, got %d: %s", sendRec.Code, sendRec.Body.String())
	}

	// Mark preflight_passed + configure A/B test -> send succeeds once, second send returns 409 Conflict!
	_, _ = srv.campaigns.UpdatePreflight("ws_dev_default", cmp.ID, true, 1.0, "A")
	_, _ = srv.campaigns.ConfigureABTest("ws_dev_default", cmp.ID, "open_rate",
		campaign.ABVariant{Label: "A", Subject: "Variant A", SplitPct: 50},
		campaign.ABVariant{Label: "B", Subject: "Variant B", SplitPct: 50},
	)
	sendReq2 := httptest.NewRequest(http.MethodPost, "/v1/campaigns/"+cmp.ID+"/send", nil)
	sendReq2.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	sendRec2 := httptest.NewRecorder()
	handler.ServeHTTP(sendRec2, sendReq2)
	if sendRec2.Code != http.StatusAccepted {
		t.Fatalf("expected 202 Accepted for preflight_passed campaign, got %d: %s", sendRec2.Code, sendRec2.Body.String())
	}
	sendReq3 := httptest.NewRequest(http.MethodPost, "/v1/campaigns/"+cmp.ID+"/send", nil)
	sendReq3.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	sendRec3 := httptest.NewRecorder()
	handler.ServeHTTP(sendRec3, sendReq3)
	if sendRec3.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict on re-sending completed campaign, got %d", sendRec3.Code)
	}

	// 2. Verified Midtrans & Stripe webhooks mutate subscription idempotently (S1-16, S4-08)
	t.Setenv("MIDTRANS_SERVER_KEY", "midtrans-secret-key")
	orderID := "sub:ws_pay_test:growth:ord01"
	sigRaw := orderID + "200" + "749000.00" + "midtrans-secret-key"
	sum512 := sha512.Sum512([]byte(sigRaw))
	midPayload, _ := json.Marshal(map[string]any{
		"order_id":           orderID,
		"status_code":        "200",
		"gross_amount":       "749000.00",
		"transaction_status": "settlement",
		"signature_key":      hex.EncodeToString(sum512[:]),
	})
	mReq := httptest.NewRequest(http.MethodPost, "/v1/billing/webhooks/midtrans", bytes.NewReader(midPayload))
	mRec := httptest.NewRecorder()
	handler.ServeHTTP(mRec, mReq)
	if mRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on verified Midtrans webhook, got %d: %s", mRec.Code, mRec.Body.String())
	}
	if sub := srv.billing.GetSubscription("ws_pay_test"); sub.PlanCode != "growth" || sub.Status != "active" {
		t.Fatalf("expected Midtrans webhook to upgrade ws_pay_test to growth/active, got %+v", sub)
	}

	t.Setenv("STRIPE_WEBHOOK_SECRET", "whsec_test_stripe_secret")
	stripeBody := `{"id":"evt_dispute_1","type":"charge.dispute.created","data":{"object":{"metadata":{"workspace_id":"ws_pay_test","plan_code":"growth"}}}}`
	ts := strconv.FormatInt(time.Now().UTC().Unix(), 10)
	mac := hmac.New(sha256.New, []byte("whsec_test_stripe_secret"))
	mac.Write([]byte(ts + "." + stripeBody))
	sReq := httptest.NewRequest(http.MethodPost, "/v1/billing/webhooks/stripe", bytes.NewBufferString(stripeBody))
	sReq.Header.Set("Stripe-Signature", "t="+ts+",v1="+hex.EncodeToString(mac.Sum(nil)))
	sRec := httptest.NewRecorder()
	handler.ServeHTTP(sRec, sReq)
	if sRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on verified Stripe dispute webhook, got %d: %s", sRec.Code, sRec.Body.String())
	}
	if sub := srv.billing.GetSubscription("ws_pay_test"); sub.Status != "chargeback_frozen" {
		t.Fatalf("expected Stripe dispute webhook to mark ws_pay_test chargeback_frozen, got %+v", sub)
	}
}

func TestSprint2_DMARCSubdomainPolicyParsing(t *testing.T) {
	ok, pol := dns.ParseDMARCRecord("v=DMARC1; p=none; sp=reject; rua=mailto:dmarc@example.com")
	if !ok || pol != "none" {
		t.Fatalf("expected apex p=none even when sp=reject is present, got ok=%v policy=%q", ok, pol)
	}
	ok2, pol2 := dns.ParseDMARCRecord("v=DMARC1; rua=mailto:dmarc@example.com; p=quarantine")
	if !ok2 || pol2 != "quarantine" {
		t.Fatalf("expected p=quarantine, got ok=%v policy=%q", ok2, pol2)
	}
}
