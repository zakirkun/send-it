package billing

import (
	"context"
	"encoding/json"
	"time"

	"github.com/send-it/sendit-core/internal/infrastructure/persistence"
)

type persistedBillingState struct {
	Subs   map[string]*Subscription `json:"subs"`
	Meters map[string]*UsageMeter   `json:"meters"`
}

func (m *Manager) AttachBackend(ctx context.Context, backend persistence.StateBackend) {
	if backend == nil {
		return
	}
	m.mu.Lock()
	if m.saver != nil {
		old := m.saver
		m.saver = nil
		m.mu.Unlock()
		_ = old.Close(ctx)
		m.mu.Lock()
	}
	m.backend = backend
	m.saver = persistence.NewDebouncedSaver("billing", backend, m.ExportState, 100*time.Millisecond)
	m.mu.Unlock()
	_ = m.ReloadFromBackend(ctx)
}

func (m *Manager) ReloadFromBackend(ctx context.Context) error {
	m.mu.RLock()
	backend := m.backend
	m.mu.RUnlock()
	if backend == nil || backend.BackendName() == "memory" {
		return nil
	}
	raw, ok, err := backend.LoadNamespace(ctx, "billing")
	if err != nil || !ok {
		return err
	}
	return m.ImportState(raw)
}

func (m *Manager) Flush(ctx context.Context) error {
	m.mu.RLock()
	saver := m.saver
	m.mu.RUnlock()
	if saver == nil {
		return nil
	}
	return saver.Flush(ctx)
}

func (m *Manager) markDirtyLocked() {
	if m.saver != nil {
		m.saver.MarkDirty()
	}
}

func (m *Manager) ExportState() ([]byte, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	subs := make(map[string]*Subscription, len(m.subs))
	for k, v := range m.subs {
		cp := *v
		subs[k] = &cp
	}
	meters := make(map[string]*UsageMeter, len(m.meters))
	for k, v := range m.meters {
		cp := *v
		meters[k] = &cp
	}
	return json.Marshal(persistedBillingState{Subs: subs, Meters: meters})
}

func (m *Manager) ImportState(data []byte) error {
	var st persistedBillingState
	if err := json.Unmarshal(data, &st); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if st.Subs != nil {
		m.subs = st.Subs
	}
	if st.Meters != nil {
		m.meters = st.Meters
	}
	return nil
}
