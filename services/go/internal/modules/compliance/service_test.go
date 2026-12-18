package compliance

import (
	"strings"
	"testing"
	"time"
)

func TestKYCLookalikeKumoShapingUUPDPBreachLegalHoldAndDSAR(t *testing.T) {
	mgr := NewManager()

	// 1. Brand Lookalike Detector catches Indonesian bank impersonation & homoglyph spoof
	res1 := CheckBrandLookalike("bca-verifikasi-akun.xyz")
	if !res1.IsLookalike || res1.MatchedBrand != "bca" {
		t.Fatalf("expected bca lookalike detection, got %+v", res1)
	}
	res2 := CheckBrandLookalike("g00gle-login.net")
	if !res2.IsLookalike || res2.MatchedBrand != "google" {
		t.Fatalf("expected google homoglyph detection, got %+v", res2)
	}
	resClean := CheckBrandLookalike("mail.nusantarapay.co.id")
	if resClean.IsLookalike {
		t.Fatalf("expected legitimate domain clean, got %+v", resClean)
	}

	// 2. Rejecting high-risk KYC bans domain fingerprint so resubmission scores 100
	if _, err := mgr.DecideKYC("kyc_suspect_phish_02", "reject_ban", "", "Confirmed bank phishing", "trust@send-it.io"); err != nil {
		t.Fatalf("reject_ban kyc: %v", err)
	}
	resub, _ := mgr.SubmitKYC(KYCApplication{
		WorkspaceID: "ws_repeat", CompanyName: "Sneaky Corp", SendingDomain: "bca-verifikasi-akun.xyz",
	})
	if resub.FraudScore != 100 || resub.RiskLevel != "critical" {
		t.Fatalf("expected banned fingerprint to score 100 critical, got %d (%s)", resub.FraudScore, resub.RiskLevel)
	}

	// 3. KumoMTA Queue control & Lua Traffic Shaping generation
	q, err := mgr.MutateQueue("mkt-promo:ws_demo_01@outlook.com", "flush")
	if err != nil || q.DeferredCount != 0 {
		t.Fatalf("expected flush to clear deferred count, got %+v err=%v", q, err)
	}
	lua := mgr.RenderKumoMTAShapingLua()
	if !strings.Contains(lua, "['gmail.com']") || !strings.Contains(lua, "connection_limit") {
		t.Fatalf("expected valid KumoMTA Lua shaping export, got:\n%s", lua)
	}

	// 4. UU PDP Article 46: 3x24h (72h) Breach War Room deadline & bilingual notices
	br, err := mgr.DeclareBreach("Compromised Webhook Token", "critical", []string{"ws_demo_01"}, []string{"recipient_email"}, "Token leaked in CI logs", "Revoked token and rotated secrets", "dpo@send-it.io")
	if err != nil {
		t.Fatalf("declare breach: %v", err)
	}
	delta := br.StatutoryDeadline.Sub(br.DiscoveredAt)
	if delta != 72*time.Hour {
		t.Fatalf("expected exact 72h (3x24h) statutory UU PDP deadline, got %v", delta)
	}
	if !strings.Contains(br.NoticeRegulatorID, "KOMDIGI") || !strings.Contains(br.NoticeDataSubjectID, "UU PDP Pasal 46") {
		t.Fatalf("expected Indonesian statutory notices populated")
	}

	// 5. Legal Hold MUST block DSAR erasure until lifted; after lift, SHA-256 Erasure Certificate is issued!
	hold, err := mgr.CreateLegalHold("ws_demo_01", "PSE Komdigi", "KOMDIGI-2026-881", "Preservation order for fraud investigation", "dpo@send-it.io")
	if err != nil {
		t.Fatalf("create legal hold: %v", err)
	}
	dsar, err := mgr.CreateDSAR("ws_demo_01", "budi@example.co.id", "erasure", "UU_PDP")
	if err != nil {
		t.Fatalf("create dsar: %v", err)
	}
	if _, err := mgr.FulfillDSAR(dsar.ID, "dpo@send-it.io"); err == nil || !strings.Contains(err.Error(), "legal_hold_active") {
		t.Fatalf("expected DSAR erasure blocked by active Legal Hold, got %v", err)
	}

	if _, err := mgr.LiftLegalHold(hold.ID, "dpo@send-it.io"); err != nil {
		t.Fatalf("lift legal hold: %v", err)
	}
	fulfilled, err := mgr.FulfillDSAR(dsar.ID, "dpo@send-it.io")
	if err != nil || fulfilled.Status != "fulfilled" || len(fulfilled.ErasureProofSHA256) != 64 {
		t.Fatalf("expected SHA-256 erasure certificate after hold lifted, got %+v err=%v", fulfilled, err)
	}
}
