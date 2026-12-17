package workspaces

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"
)

// Workspace represents an isolated client sub-account or environment for agencies & enterprises.
type Workspace struct {
	ID              string    `json:"id"`
	ParentWorkspace string    `json:"parent_workspace_id"`
	Name            string    `json:"name"`
	Env             string    `json:"env"` // production | staging | client
	DataRegion      string    `json:"data_region"` // ap-southeast-1 | ap-southeast-3 | eu-central-1
	DailyQuotaCap   int       `json:"daily_quota_cap"`
	Status          string    `json:"status"` // active | throttled | suspended
	CreatedAt       time.Time `json:"created_at"`
}

type Manager struct {
	mu         sync.RWMutex
	workspaces map[string]*Workspace
}

func NewManager() *Manager {
	return &Manager{workspaces: make(map[string]*Workspace)}
}

func (m *Manager) CreateSubAccount(parentID, name, env, region string, dailyCap int) (Workspace, error) {
	if strings.TrimSpace(name) == "" {
		return Workspace{}, errors.New("workspace name is required")
	}
	if env == "" {
		env = "client"
	}
	if region == "" {
		region = "ap-southeast-3" // Jakarta ID POP default for SEA agencies
	}
	if dailyCap <= 0 {
		dailyCap = 10000
	}
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	ws := &Workspace{
		ID:              "ws_sub_" + hex.EncodeToString(b),
		ParentWorkspace: parentID,
		Name:            strings.TrimSpace(name),
		Env:             env,
		DataRegion:      region,
		DailyQuotaCap:   dailyCap,
		Status:          "active",
		CreatedAt:       time.Now().UTC(),
	}
	m.mu.Lock()
	m.workspaces[ws.ID] = ws
	m.mu.Unlock()
	return *ws, nil
}

func (m *Manager) ListByParent(parentID string) []Workspace {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Workspace, 0)
	for _, ws := range m.workspaces {
		if ws.ParentWorkspace == parentID {
			out = append(out, *ws)
		}
	}
	return out
}

func (m *Manager) Get(parentID, subID string) (Workspace, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ws, ok := m.workspaces[subID]
	if !ok || ws.ParentWorkspace != parentID {
		return Workspace{}, false
	}
	return *ws, true
}

func (m *Manager) ListAll() []Workspace {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Workspace, 0, len(m.workspaces))
	for _, ws := range m.workspaces {
		out = append(out, *ws)
	}
	return out
}
