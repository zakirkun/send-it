package automations

import "testing"

func TestTriggerDripWorkflowExecutesImmediateAndSchedulesDelayedSteps(t *testing.T) {
	mgr := NewManager()
	_, err := mgr.CreateWorkflow("ws_1", "Onboarding Drip", "user.signed_up", []Step{
		{Type: "send_email", From: "hi@acme.co.id", Subject: "Welcome {{first_name}}!", TextBody: "Hi {{first_name}}"},
		{Type: "delay", DelayMinutes: 1440},
		{Type: "send_email", From: "hi@acme.co.id", Subject: "Day 1 Tips for {{first_name}}", TextBody: "Tips"},
	})
	if err != nil {
		t.Fatalf("create workflow: %v", err)
	}

	sentCount := 0
	runs := mgr.TriggerEvent("ws_1", "user.signed_up", "budi@gmail.com", map[string]string{"first_name": "Budi"},
		func(from, to, subject, html, text string) (string, string, string) {
			sentCount++
			if subject != "Welcome Budi!" {
				t.Errorf("unexpected rendered subject: %s", subject)
			}
			return "msg_welcome_1", "executed", "queued"
		},
	)
	if len(runs) != 1 || sentCount != 1 {
		t.Fatalf("expected 1 run and 1 immediate email sent, got runs=%d sent=%d", len(runs), sentCount)
	}
	if len(runs[0].Steps) != 3 || runs[0].Steps[0].Status != "executed" || runs[0].Steps[2].Status != "scheduled" {
		t.Fatalf("unexpected step execution statuses: %+v", runs[0].Steps)
	}
}
