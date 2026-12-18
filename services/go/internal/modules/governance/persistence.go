package governance

import (
	"context"
	"encoding/json"
	"regexp"
	"time"

	"github.com/send-it/sendit-core/internal/infrastructure/persistence"
)

type persistedGovernanceState struct {
	KillSwitches map[string]*KillSwitch      `json:"kill_switches"`
	Flags        map[string]*FeatureFlag     `json:"flags"`
	Quotas       map[string]*QuotaOverride   `json:"quotas"`
	Thresholds   GuardThresholds             `json:"thresholds"`
	Rules        map[string]*GuardRule       `json:"rules"`
	Approvals    map[string]*ApprovalRequest `json:"approvals"`
}

// AttachBackend connects PostgreSQL or atomic file persistence so kill switches, feature flags,
// quota overrides, guard rules, and approvals survive restarts and sync to smtp-ingress.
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
	m.saver = persistence.NewDebouncedSaver("governance", backend, m.ExportState, 100*time.Millisecond)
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
	raw, ok, err := backend.LoadNamespace(ctx, "governance")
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
	ks := make(map[string]*KillSwitch, len(m.killSwitches))
	for k, v := range m.killSwitches {
		cp := cloneKillSwitch(v)
		ks[k] = &cp
	}
	fl := make(map[string]*FeatureFlag, len(m.flags))
	for k, v := range m.flags {
		cp := cloneFlag(v)
		fl[k] = &cp
	}
	qo := make(map[string]*QuotaOverride, len(m.quotas))
	for k, v := range m.quotas {
		cp := *v
		qo[k] = &cp
	}
	rl := make(map[string]*GuardRule, len(m.rules))
	for k, v := range m.rules {
		cp := *v
		rl[k] = &cp
	}
	ap := make(map[string]*ApprovalRequest, len(m.approvals))
	for k, v := range m.approvals {
		cp := cloneApproval(v)
		ap[k] = &cp
	}
	return json.Marshal(persistedGovernanceState{
		KillSwitches: ks,
		Flags:        fl,
		Quotas:       qo,
		Thresholds:   m.thresholds,
		Rules:        rl,
		Approvals:    ap,
	})
}

func (m *Manager) ImportState(data []byte) error {
	var st persistedGovernanceState
	if err := json.Unmarshal(data, &st); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, v := range st.KillSwitches {
		if v != nil {
			cp := cloneKillSwitch(v)
			m.killSwitches[k] = &cp
		}
	}
	for k, v := range st.Flags {
		if v != nil {
			cp := cloneFlag(v)
			m.flags[k] = &cp
		}
	}
	if st.Quotas != nil {
		m.quotas = st.Quotas
	}
	if st.Thresholds.BlockSpamScore > 0 {
		m.thresholds = st.Thresholds
	}
	for k, v := range st.Rules {
		if v != nil {
			cp := *v
			if rx, err := regexp.Compile(cp.Pattern); err == nil {
				cp.compiled = rx
			}
			m.rules[k] = &cp
		}
	}
	for k, v := range st.Approvals {
		if v != nil {
			cp := cloneApproval(v)
			m.approvals[k] = &cp
		}
	}
	return nil
}
