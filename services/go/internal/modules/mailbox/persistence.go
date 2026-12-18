package mailbox

import (
	"context"
	"encoding/json"
	"time"

	"github.com/send-it/sendit-core/internal/infrastructure/persistence"
)

type persistedMailbox struct {
	Mailbox
	StoredPasswordHash string `json:"app_password_hash,omitempty"`
	StoredPasswordSalt string `json:"app_password_salt,omitempty"`
}

type persistedState struct {
	Mailboxes []persistedMailbox `json:"mailboxes"`
	Aliases   []Alias            `json:"aliases"`
	Messages  []Message          `json:"messages"`
}

// AttachBackend connects PostgreSQL or file persistence so hosted mailboxes,
// aliases, credentials, and Webmail messages survive service restarts.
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
	m.saver = persistence.NewDebouncedSaver("mailboxes", backend, m.ExportState, 120*time.Millisecond)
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
	raw, ok, err := backend.LoadNamespace(ctx, "mailboxes")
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
	st := persistedState{
		Mailboxes: make([]persistedMailbox, 0, len(m.mailboxes)),
		Aliases:   make([]Alias, 0, len(m.aliases)),
		Messages:  make([]Message, 0, len(m.messages)),
	}
	for _, mb := range m.mailboxes {
		st.Mailboxes = append(st.Mailboxes, persistedMailbox{
			Mailbox:            cloneMailbox(mb),
			StoredPasswordHash: mb.AppPasswordHash,
			StoredPasswordSalt: mb.AppPasswordSalt,
		})
	}
	for _, al := range m.aliases {
		st.Aliases = append(st.Aliases, *al)
	}
	for _, msg := range m.messages {
		st.Messages = append(st.Messages, cloneMessage(msg))
	}
	return json.Marshal(st)
}

func (m *Manager) ImportState(data []byte) error {
	var st persistedState
	if err := json.Unmarshal(data, &st); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	nextMB := make(map[string]*Mailbox, len(st.Mailboxes))
	for _, pm := range st.Mailboxes {
		mb := cloneMailbox(&pm.Mailbox)
		mb.AppPasswordHash = pm.StoredPasswordHash
		mb.AppPasswordSalt = pm.StoredPasswordSalt
		if mb.ID != "" {
			nextMB[mb.ID] = &mb
		}
	}
	nextAl := make(map[string]*Alias, len(st.Aliases))
	for _, al := range st.Aliases {
		cp := al
		if cp.ID != "" {
			nextAl[cp.ID] = &cp
		}
	}
	nextMsg := make(map[string]*Message, len(st.Messages))
	for _, msg := range st.Messages {
		cp := cloneMessage(&msg)
		if cp.ID != "" {
			nextMsg[cp.ID] = &cp
		}
	}
	m.mailboxes = nextMB
	m.aliases = nextAl
	m.messages = nextMsg
	return nil
}
