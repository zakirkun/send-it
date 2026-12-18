package apikey

import "testing"

func TestIssueVerifyScopeCIDRAndRevoke(t *testing.T) {
	store := NewFromEnv()
	meta, plaintext, err := store.IssueKey(
		"ws_prod",
		"T3",
		"Checkout OTP Key",
		"api",
		"sk_live_",
		[]string{"emails:send"},
		[]string{"10.20.0.0/16"},
	)
	if err != nil {
		t.Fatalf("issue key: %v", err)
	}
	if meta.KeyHash == plaintext {
		t.Fatalf("plaintext key must never be stored directly")
	}

	p, ok := store.VerifyBearer("Bearer " + plaintext)
	if !ok || p.WorkspaceID != "ws_prod" {
		t.Fatalf("expected issued key to verify")
	}
	if !p.HasScope("emails:send") || p.HasScope("domains:manage") {
		t.Fatalf("unexpected scope enforcement: %+v", p.Scopes)
	}
	if !p.AllowsRemoteAddr("10.20.4.5:55123") || p.AllowsRemoteAddr("192.168.1.5:1234") {
		t.Fatalf("unexpected CIDR allowlist enforcement")
	}

	if !store.RevokeKey("ws_prod", meta.ID) {
		t.Fatalf("expected revoke to succeed")
	}
	if _, stillValid := store.VerifyKey(plaintext); stillValid {
		t.Fatalf("revoked key must no longer verify")
	}
}
