package domainonboarding

import (
	"context"
	"encoding/json"
	"time"

	"github.com/send-it/sendit-core/internal/infrastructure/persistence"
)

type persistedDomain struct {
	Domain
	StoredPrivateKeyPEM         string `json:"private_key_pem,omitempty"`
	StoredPrimaryPubKeyB64      string `json:"primary_pub_key_b64,omitempty"`
	StoredRotationPrivateKeyPEM string `json:"rotation_private_key_pem,omitempty"`
	StoredRotationPubKeyB64     string `json:"rotation_pub_key_b64,omitempty"`
}

// AttachBackend connects PostgreSQL or file persistence so custom domains and 2048-bit DKIM keys
// survive restarts and are shared live between ingest-api and smtp-ingress.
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
	m.saver = persistence.NewDebouncedSaver("domains", backend, m.ExportState, 100*time.Millisecond)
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
	raw, ok, err := backend.LoadNamespace(ctx, "domains")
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
	out := make([]persistedDomain, 0, len(m.domains))
	for _, d := range m.domains {
		out = append(out, persistedDomain{
			Domain:                      cloneDomain(d),
			StoredPrivateKeyPEM:         d.PrivateKeyPEM,
			StoredPrimaryPubKeyB64:      d.PrimaryPubKeyB64,
			StoredRotationPrivateKeyPEM: d.RotationPrivateKeyPEM,
			StoredRotationPubKeyB64:     d.RotationPubKeyB64,
		})
	}
	return json.Marshal(out)
}

func (m *Manager) ImportState(data []byte) error {
	var items []persistedDomain
	if err := json.Unmarshal(data, &items); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	next := make(map[string]*Domain, len(items))
	for _, item := range items {
		d := cloneDomain(&item.Domain)
		d.PrivateKeyPEM = item.StoredPrivateKeyPEM
		d.PrimaryPubKeyB64 = item.StoredPrimaryPubKeyB64
		d.RotationPrivateKeyPEM = item.StoredRotationPrivateKeyPEM
		d.RotationPubKeyB64 = item.StoredRotationPubKeyB64
		if d.ID != "" {
			next[d.ID] = &d
		}
	}
	m.domains = next
	return nil
}
