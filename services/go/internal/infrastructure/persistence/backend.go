package persistence

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// StateBackend provides durable cross-restart & cross-process persistence for bounded-context state.
// Backed by PostgreSQL (`platform_state_snapshots`) in production, or atomic JSON file storage locally.
type StateBackend interface {
	LoadNamespace(ctx context.Context, namespace string) ([]byte, bool, error)
	SaveNamespace(ctx context.Context, namespace string, payload []byte) error
	BackendName() string
	Close() error
}

// NoopBackend is an in-memory-only backend used when neither DATABASE_URL nor SENDIT_DATA_FILE is set.
type NoopBackend struct{}

func (NoopBackend) LoadNamespace(_ context.Context, _ string) ([]byte, bool, error) {
	return nil, false, nil
}
func (NoopBackend) SaveNamespace(_ context.Context, _ string, _ []byte) error { return nil }
func (NoopBackend) BackendName() string                                       { return "memory" }
func (NoopBackend) Close() error                                              { return nil }

// FileBackend persists namespaced JSON snapshots atomically (write temp + rename) under a base file/dir path.
// It is safe for concurrent goroutines and avoids holding module locks during disk I/O.
type FileBackend struct {
	mu       sync.Mutex
	basePath string
	isDir    bool
}

// NewFileBackend creates a durable atomic-rename file backend.
// If basePath ends in ".json", namespace "messaging" maps directly to basePath and other namespaces
// map to "<stem>.<namespace>.json" next to it, preserving backward compatibility with SENDIT_DATA_FILE.
func NewFileBackend(basePath string) *FileBackend {
	clean := strings.TrimSpace(basePath)
	isDir := !strings.HasSuffix(strings.ToLower(clean), ".json")
	return &FileBackend{
		basePath: clean,
		isDir:    isDir,
	}
}

func (f *FileBackend) BackendName() string { return "file" }
func (f *FileBackend) Close() error        { return nil }

func (f *FileBackend) pathFor(namespace string) string {
	safeNS := sanitizeNamespace(namespace)
	if f.isDir {
		return filepath.Join(f.basePath, safeNS+".json")
	}
	if safeNS == "messaging" {
		return f.basePath
	}
	ext := filepath.Ext(f.basePath)
	stem := strings.TrimSuffix(f.basePath, ext)
	return fmt.Sprintf("%s.%s%s", stem, safeNS, ext)
}

func sanitizeNamespace(ns string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(ns)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "default"
	}
	return b.String()
}

func (f *FileBackend) LoadNamespace(_ context.Context, namespace string) ([]byte, bool, error) {
	if f.basePath == "" {
		return nil, false, nil
	}
	p := f.pathFor(namespace)
	raw, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if len(raw) == 0 {
		return nil, false, nil
	}
	return raw, true, nil
}

func (f *FileBackend) SaveNamespace(_ context.Context, namespace string, payload []byte) error {
	if f.basePath == "" || !json.Valid(payload) {
		return nil
	}
	p := f.pathFor(namespace)
	f.mu.Lock()
	defer f.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, payload, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// StateChangeNotifier is an optional hook (backed by Valkey Pub/Sub) called after a namespace is saved.
type StateChangeNotifier func(ctx context.Context, namespace string)

// NotifyingBackend wraps any StateBackend to broadcast state changes across processes (ingest-api <-> smtp-ingress).
type NotifyingBackend struct {
	inner    StateBackend
	onChange StateChangeNotifier
}

func NewNotifyingBackend(inner StateBackend, onChange StateChangeNotifier) StateBackend {
	if inner == nil {
		inner = NoopBackend{}
	}
	return &NotifyingBackend{inner: inner, onChange: onChange}
}

func (n *NotifyingBackend) LoadNamespace(ctx context.Context, namespace string) ([]byte, bool, error) {
	return n.inner.LoadNamespace(ctx, namespace)
}

func (n *NotifyingBackend) SaveNamespace(ctx context.Context, namespace string, payload []byte) error {
	if err := n.inner.SaveNamespace(ctx, namespace, payload); err != nil {
		return err
	}
	if n.onChange != nil {
		n.onChange(ctx, namespace)
	}
	return nil
}

func (n *NotifyingBackend) BackendName() string { return n.inner.BackendName() }
func (n *NotifyingBackend) Close() error        { return n.inner.Close() }
