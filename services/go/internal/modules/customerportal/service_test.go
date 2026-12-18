package customerportal

import (
	"strings"
	"testing"
	"time"
)

func TestCustomerAuthSandboxTemplateVersioningLocalizationAndScheduling(t *testing.T) {
	mgr := NewManager("test-secret")

	// 1. Customer Registration, Login, Session Validation & Team RBAC
	u, sess, tok, err := mgr.Register("founder@startup.id", "Rina Founder", "SuperPass#2026", "Startup ID")
	if err != nil || !strings.HasPrefix(tok, "usrsess_") || sess.Role != "owner" {
		t.Fatalf("register customer failed: %+v err=%v", u, err)
	}
	validated, ok := mgr.ValidateSession("Bearer " + tok)
	if !ok || validated.WorkspaceID != u.WorkspaceID {
		t.Fatalf("expected valid signed customer session")
	}
	mem, err := mgr.InviteTeamMember(u.WorkspaceID, "eng@startup.id", "Andi Dev", "developer", u.Email)
	if err != nil || mem.Role != "developer" {
		t.Fatalf("invite team member failed: %v", err)
	}
	if _, err := mgr.UpdateTeamMemberRole(u.WorkspaceID, mem.ID, "admin"); err != nil {
		t.Fatalf("update member role failed: %v", err)
	}

	// 2. Virtual Sandbox Inbox captures links & Gmail 102KB clipping flag
	largeHTML := "<p>Visit https://send-it.io/verify</p>" + strings.Repeat("a", 105000)
	sbx := mgr.CaptureSandbox(SandboxMessage{
		WorkspaceID: u.WorkspaceID, Stream: "tx-otp", From: "no-reply@startup.id",
		To: []string{"qa@startup.id"}, Subject: "Large Test", HTMLBody: largeHTML,
	})
	if !sbx.GmailClipped || len(sbx.Links) != 1 || sbx.Links[0] != "https://send-it.io/verify" {
		t.Fatalf("expected gmail_clipped=true and 1 extracted link, got %+v", sbx)
	}

	// 3. Versioned Template Studio + Localization (en/id) + Rollback
	renderedID, err := mgr.RenderTemplate("ws_dev_default", "otp-login", "id", 0, map[string]any{
		"name": "Budi", "otp_code": "889900", "expires_minutes": "5",
	})
	if err != nil || renderedID.LocaleUsed != "id" || !strings.Contains(renderedID.Subject, "889900") {
		t.Fatalf("expected localized ID template render, got %+v err=%v", renderedID, err)
	}

	// Publish v2 then roll back to v1 -> produces v3 matching v1
	_, err = mgr.AddTemplateVersion("ws_dev_default", "tpl_otp_login", "v2 change", map[string]LocalizedContent{
		"en": {Subject: "V2 Code {{otp_code}}", HTMLBody: "<p>V2</p>"},
	}, nil, true, "dev@acme.co.id")
	if err != nil {
		t.Fatalf("add v2 failed: %v", err)
	}
	rolled, err := mgr.RollbackTemplate("ws_dev_default", "tpl_otp_login", 1, "dev@acme.co.id")
	if err != nil || rolled.PublishedVersion != 3 {
		t.Fatalf("expected rollback to publish v3, got %+v err=%v", rolled, err)
	}
	renderedAfterRollback, _ := mgr.RenderTemplate("ws_dev_default", "tpl_otp_login", "id", 0, map[string]any{"otp_code": "111222"})
	if !strings.Contains(renderedAfterRollback.Subject, "Kode verifikasi") {
		t.Fatalf("expected v1 ID copy restored after rollback, got: %s", renderedAfterRollback.Subject)
	}

	// 4. Scheduled Email validation (<= 72h) & cancelation
	sch, err := mgr.ScheduleEmail(ScheduledEmail{
		WorkspaceID: u.WorkspaceID, Stream: "tx-default", From: "hi@startup.id", To: []string{"user@gmail.com"},
		Subject: "Scheduled Reminder", SendAt: time.Now().UTC().Add(2 * time.Hour),
	})
	if err != nil || sch.Status != "scheduled" {
		t.Fatalf("schedule email failed: %v", err)
	}
	if cancelled, err := mgr.CancelScheduled(u.WorkspaceID, sch.ID); err != nil || cancelled.Status != "cancelled" {
		t.Fatalf("cancel scheduled failed: %+v err=%v", cancelled, err)
	}
}
