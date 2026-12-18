package adminauth

import (
	"testing"
	"time"
)

func TestAdminLoginTOTPLockoutStepUpRevocationAndIPAllowlist(t *testing.T) {
	mgr := NewManager()
	fakeNow := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	mgr.nowFn = func() time.Time { return fakeNow }

	// 1. Valid login with live RFC 6238 TOTP succeeds
	code, err := mgr.DevCurrentTOTPCode("superadmin@send-it.io")
	if err != nil {
		t.Fatalf("get dev totp: %v", err)
	}
	user, sess, token, err := mgr.Login("superadmin@send-it.io", "SendItAdmin#2026", code, "10.0.0.5:44312", "TestAgent")
	if err != nil || user.Email != "superadmin@send-it.io" || !sess.MFAVerified {
		t.Fatalf("expected successful admin login with MFA, err=%v", err)
	}

	// 2. Step-up MFA is fresh right after login, stale after 20 minutes, refreshed after re-verifying TOTP
	if !mgr.IsStepUpFresh(sess) {
		t.Fatalf("expected step-up MFA fresh immediately after login")
	}
	fakeNow = fakeNow.Add(20 * time.Minute)
	if mgr.IsStepUpFresh(sess) {
		t.Fatalf("expected step-up MFA stale after 20 minutes")
	}
	freshCode, _ := mgr.DevCurrentTOTPCode("superadmin@send-it.io")
	sessRefreshed, err := mgr.VerifyStepUpMFA(sess.ID, freshCode)
	if err != nil || !mgr.IsStepUpFresh(sessRefreshed) {
		t.Fatalf("expected step-up MFA refresh to succeed, err=%v", err)
	}

	// 3. Server-side session revocation invalidates token immediately
	if !mgr.RevokeSession(sess.ID) {
		t.Fatalf("expected session revoke to return true")
	}
	if _, _, err := mgr.ValidateSession("Bearer "+token, "10.0.0.5:44312"); err == nil {
		t.Fatalf("revoked admin session must fail validation immediately")
	}

	// 4. 5 consecutive bad passwords trigger 15-minute brute-force lockout
	for i := 0; i < 5; i++ {
		_, _, _, _ = mgr.Login("support@send-it.io", "WrongPassword!", "000000", "10.0.0.5:1234", "Attacker")
	}
	supportCode, _ := mgr.DevCurrentTOTPCode("support@send-it.io")
	if _, _, _, err := mgr.Login("support@send-it.io", "SendItSupport#2026", supportCode, "10.0.0.5:1234", "Legit"); err == nil {
		t.Fatalf("expected locked account to reject login during lockout window")
	}

	// 5. Global Admin IP CIDR allowlist blocks unauthorized source IPs
	if _, err := mgr.UpdatePolicy(true, true, 15, []string{"10.10.0.0/16"}); err != nil {
		t.Fatalf("update ip policy: %v", err)
	}
	if mgr.AllowsIP("192.168.1.99:5555") || !mgr.AllowsIP("10.10.5.12:5555") {
		t.Fatalf("unexpected IP allowlist enforcement")
	}
}
