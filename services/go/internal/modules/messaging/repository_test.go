package messaging

import (
	"context"
	"path/filepath"
	"testing"
)

func TestTrustCircuitBreakerAutoFreezesAfterThreeBlocks(t *testing.T) {
	s := NewMemoryStore(50)

	tp1, frozen1 := s.RecordGuardHardBlock("ws_abuse", "T2", "phishing")
	if frozen1 || tp1.TrustScore != 50 {
		t.Fatalf("expected score 50 & unfrozen on 1st block, got %+v", tp1)
	}
	tp2, frozen2 := s.RecordGuardHardBlock("ws_abuse", "T2", "phishing")
	if frozen2 || tp2.TrustScore != 35 {
		t.Fatalf("expected score 35 & unfrozen on 2nd block, got %+v", tp2)
	}
	tp3, frozen3 := s.RecordGuardHardBlock("ws_abuse", "T2", "phishing")
	if !frozen3 || !tp3.AutoFrozen || tp3.TrustScore != 20 || tp3.TrustTier != "T0" {
		t.Fatalf("expected auto-freeze & T0 downgrade on 3rd block, got %+v", tp3)
	}
}

func TestAtomicDiskPersistenceRestoresState(t *testing.T) {
	tmpFile := filepath.Join(t.TempDir(), "state.json")
	s1 := NewPersistentStore(50, tmpFile)
	defer func() { _ = s1.Close(context.Background()) }()
	s1.AddSuppression("ws_1", "bad@example.com", "hard_bounce", "5.1.1")
	q := s1.AddQuarantine(QuarantineItem{
		MessageID:   "msg_abc",
		WorkspaceID: "ws_1",
		From:        "a@b.com",
		To:          []string{"c@d.com"},
		Subject:     "Gray Zone",
	})
	if err := s1.Flush(context.Background()); err != nil {
		t.Fatalf("Flush failed: %v", err)
	}

	s2 := NewPersistentStore(50, tmpFile)
	defer func() { _ = s2.Close(context.Background()) }()
	if len(s2.ListSuppressions("ws_1")) != 1 {
		t.Fatalf("expected suppression persisted to disk")
	}
	if len(s2.ListQuarantine("ws_1")) != 1 || s2.ListQuarantine("ws_1")[0].ID != q.ID {
		t.Fatalf("expected quarantine item persisted to disk")
	}
}
