package totp

import (
	"strings"
	"testing"
	"time"
)

func TestGenerateVerifyAndProvisioningURI(t *testing.T) {
	secret := GenerateTOTPSecret()
	if len(secret) < 16 {
		t.Fatalf("expected non-empty base32 secret, got %q", secret)
	}
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	code, err := GenerateTOTPCode(secret, now)
	if err != nil || len(code) != 6 {
		t.Fatalf("expected 6-digit TOTP code, got %q err=%v", code, err)
	}
	if !VerifyTOTPCode(secret, code, now) {
		t.Fatalf("expected current window TOTP verification to succeed")
	}
	if !VerifyTOTPCode(secret, code, now.Add(25*time.Second)) {
		t.Fatalf("expected adjacent +/-30s drift window verification to succeed")
	}
	if VerifyTOTPCode(secret, "000000", now.Add(5*time.Minute)) {
		t.Fatalf("expected expired invalid code to fail")
	}
	uri := ProvisioningURI("Send-It Console", "dev@acme.co.id", secret)
	if !strings.HasPrefix(uri, "otpauth://totp/") || !strings.Contains(uri, "secret="+secret) {
		t.Fatalf("unexpected provisioning URI: %s", uri)
	}
}
