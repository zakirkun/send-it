package persistence

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestFileBackendSaveLoadAndNotify(t *testing.T) {
	dir := t.TempDir()
	baseFile := filepath.Join(dir, "state.json")

	var notified atomic.Int32
	backend := NewNotifyingBackend(NewFileBackend(baseFile), func(_ context.Context, ns string) {
		if ns == "apikeys" {
			notified.Add(1)
		}
	})

	ctx := context.Background()
	if err := backend.SaveNamespace(ctx, "messaging", []byte(`{"records":[{"id":"msg_1"}]}`)); err != nil {
		t.Fatalf("save messaging failed: %v", err)
	}
	if err := backend.SaveNamespace(ctx, "apikeys", []byte(`{"keys":["k1"]}`)); err != nil {
		t.Fatalf("save apikeys failed: %v", err)
	}

	rawMsg, ok, err := backend.LoadNamespace(ctx, "messaging")
	if err != nil || !ok || string(rawMsg) != `{"records":[{"id":"msg_1"}]}` {
		t.Fatalf("unexpected messaging load: ok=%v err=%v raw=%q", ok, err, string(rawMsg))
	}
	rawKeys, ok, err := backend.LoadNamespace(ctx, "apikeys")
	if err != nil || !ok || string(rawKeys) != `{"keys":["k1"]}` {
		t.Fatalf("unexpected apikeys load: ok=%v err=%v raw=%q", ok, err, string(rawKeys))
	}
	if notified.Load() != 1 {
		t.Fatalf("expected state sync notification count 1, got %d", notified.Load())
	}
}
