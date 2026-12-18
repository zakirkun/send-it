package ippool

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

// 30-Day Progressive IP Warmup Volume Schedule (total daily emails per IPv4).
var WarmupDailyCaps = []int{
	50, 100, 200, 350, 500, // Days 1-5
	800, 1200, 2000, 3000, 4500, // Days 6-10
	6500, 9000, 12500, 17000, 23000, // Days 11-15
	30000, 40000, 52000, 68000, 88000, // Days 16-20
	110000, 140000, 175000, 220000, 275000, // Days 21-25
	330000, 400000, 480000, 560000, 650000, // Days 26-30
}

type WarmupSchedule struct {
	CurrentDay          int            `json:"current_day"` // 1..30
	DailyCapTotal       int            `json:"daily_cap_total"`
	ISPDailyCaps        map[string]int `json:"isp_daily_caps"`
	ISPSentToday        map[string]int `json:"isp_sent_today"`
	SentTodayTotal      int            `json:"sent_today_total"`
	AutoOverflowEnabled bool           `json:"auto_overflow_enabled"`
	Status              string         `json:"status"` // active | paused | completed
}

type IPAddress struct {
	ID              string          `json:"id"`
	WorkspaceID     string          `json:"workspace_id,omitempty"` // empty = shared platform pool
	PoolName        string          `json:"pool_name"`
	PoolType        string          `json:"pool_type"` // shared_tx | shared_mkt | dedicated | probation_ses
	DeliveryBackend string          `json:"delivery_backend"` // kumomta | aws_ses
	IP              string          `json:"ip_address"`
	PTRHostname     string          `json:"ptr_hostname"`
	Status          string          `json:"status"` // warming | warm | draining | blacklisted
	ReputationScore int             `json:"reputation_score"`
	SNDSColor       string          `json:"snds_color"` // green | yellow | red
	Warmup          *WarmupSchedule `json:"warmup,omitempty"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

type AllocationDecision struct {
	SelectedIP     string `json:"selected_ip"`
	PoolName       string `json:"pool_name"`
	Backend        string `json:"backend"`
	Overflowed     bool   `json:"overflowed"`
	OverflowReason string `json:"overflow_reason,omitempty"`
}

type Manager struct {
	mu  sync.RWMutex
	ips map[string]*IPAddress // keyed by IP string
}

func NewManager() *Manager {
	m := &Manager{ips: make(map[string]*IPAddress)}
	now := time.Now().UTC()
	// Seed default Hybrid MTA Pools matching docs/STACK.md
	m.ips["198.51.100.10"] = &IPAddress{
		ID: "ip_tx_01", PoolName: "pool_tx_shared_warm", PoolType: "shared_tx",
		DeliveryBackend: "kumomta", IP: "198.51.100.10", PTRHostname: "mta-tx01.send-it.io",
		Status: "warm", ReputationScore: 98, SNDSColor: "green", UpdatedAt: now,
	}
	m.ips["198.51.100.20"] = &IPAddress{
		ID: "ip_mkt_01", PoolName: "pool_mkt_shared_warm", PoolType: "shared_mkt",
		DeliveryBackend: "kumomta", IP: "198.51.100.20", PTRHostname: "mta-mkt01.send-it.io",
		Status: "warm", ReputationScore: 94, SNDSColor: "green", UpdatedAt: now,
	}
	return m
}

func buildWarmupDay(day int, overflow bool) *WarmupSchedule {
	if day < 1 {
		day = 1
	}
	status := "active"
	if day > len(WarmupDailyCaps) {
		day = len(WarmupDailyCaps)
		status = "completed"
	}
	total := WarmupDailyCaps[day-1]
	return &WarmupSchedule{
		CurrentDay:    day,
		DailyCapTotal: total,
		ISPDailyCaps: map[string]int{
			"google":    maxInt(10, int(float64(total)*0.35)),
			"microsoft": maxInt(10, int(float64(total)*0.25)),
			"yahoo":     maxInt(5, int(float64(total)*0.15)),
			"other":     maxInt(10, int(float64(total)*0.25)),
		},
		ISPSentToday: map[string]int{
			"google": 0, "microsoft": 0, "yahoo": 0, "other": 0,
		},
		AutoOverflowEnabled: overflow,
		Status:              status,
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func cloneIP(rec *IPAddress) IPAddress {
	if rec == nil {
		return IPAddress{}
	}
	cp := *rec
	if rec.Warmup != nil {
		w := *rec.Warmup
		if rec.Warmup.ISPDailyCaps != nil {
			w.ISPDailyCaps = make(map[string]int, len(rec.Warmup.ISPDailyCaps))
			for k, v := range rec.Warmup.ISPDailyCaps {
				w.ISPDailyCaps[k] = v
			}
		}
		if rec.Warmup.ISPSentToday != nil {
			w.ISPSentToday = make(map[string]int, len(rec.Warmup.ISPSentToday))
			for k, v := range rec.Warmup.ISPSentToday {
				w.ISPSentToday[k] = v
			}
		}
		cp.Warmup = &w
	}
	return cp
}

// Get returns a deep-cloned IPAddress record if it exists.
func (m *Manager) Get(ipAddr string) (IPAddress, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	rec, ok := m.ips[strings.TrimSpace(ipAddr)]
	if !ok {
		return IPAddress{}, false
	}
	return cloneIP(rec), true
}

// ProvisionDedicatedIP assigns a dedicated IPv4 address with an automated 30-day KumoMTA warmup schedule.
func (m *Manager) ProvisionDedicatedIP(workspaceID, ipAddr, ptrHostname string, autoOverflow bool) (IPAddress, error) {
	parsed := net.ParseIP(strings.TrimSpace(ipAddr))
	if parsed == nil || parsed.To4() == nil {
		return IPAddress{}, errors.New("valid IPv4 address is required (e.g. 203.0.113.45)")
	}
	ipStr := parsed.To4().String()
	if strings.TrimSpace(ptrHostname) == "" {
		ptrHostname = fmt.Sprintf("mail-%s.send-it.io", strings.ReplaceAll(ipStr, ".", "-"))
	}

	b := make([]byte, 6)
	_, _ = rand.Read(b)

	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.ips[ipStr]; exists {
		return IPAddress{}, errors.New("IP address is already provisioned")
	}
	rec := &IPAddress{
		ID:              "ip_" + hex.EncodeToString(b),
		WorkspaceID:     workspaceID,
		PoolName:        "pool_dedicated_" + workspaceID,
		PoolType:        "dedicated",
		DeliveryBackend: "kumomta",
		IP:              ipStr,
		PTRHostname:     strings.TrimSpace(ptrHostname),
		Status:          "warming",
		ReputationScore: 80,
		SNDSColor:       "green",
		Warmup:          buildWarmupDay(1, autoOverflow),
		UpdatedAt:       time.Now().UTC(),
	}
	m.ips[ipStr] = rec
	return cloneIP(rec), nil
}

func (m *Manager) List(workspaceID string) []IPAddress {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]IPAddress, 0, len(m.ips))
	for _, rec := range m.ips {
		if rec.WorkspaceID == "" || rec.WorkspaceID == workspaceID {
			out = append(out, cloneIP(rec))
		}
	}
	return out
}

// ListAll returns every shared and dedicated IPv4 address across the entire platform (Admin MTA Ops).
func (m *Manager) ListAll() []IPAddress {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]IPAddress, 0, len(m.ips))
	for _, rec := range m.ips {
		out = append(out, cloneIP(rec))
	}
	return out
}

// AdvanceWarmupDayAdmin advances a dedicated IP's 30-day warmup schedule without tenant scoping.
func (m *Manager) AdvanceWarmupDayAdmin(ipAddr string) (IPAddress, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.ips[strings.TrimSpace(ipAddr)]
	if !ok {
		return IPAddress{}, errors.New("IP address not found")
	}
	if rec.Warmup == nil {
		return cloneIP(rec), nil
	}
	nextDay := rec.Warmup.CurrentDay + 1
	rec.Warmup = buildWarmupDay(nextDay, rec.Warmup.AutoOverflowEnabled)
	if nextDay >= len(WarmupDailyCaps) {
		rec.Status = "warm"
		rec.Warmup.Status = "completed"
	}
	rec.UpdatedAt = time.Now().UTC()
	return cloneIP(rec), nil
}

// AdvanceAllActiveWarmupsDaily advances every active dedicated IP warmup plan once per UTC day
// and resets daily per-ISP send counters cleanly.
func (m *Manager) AdvanceAllActiveWarmupsDaily(todayUTC string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	advanced := 0
	now := time.Now().UTC()
	for _, rec := range m.ips {
		if rec.Warmup == nil || rec.Warmup.Status != "active" {
			continue
		}
		if rec.UpdatedAt.UTC().Format("2006-01-02") == todayUTC && rec.Warmup.SentTodayTotal == 0 {
			continue
		}
		nextDay := rec.Warmup.CurrentDay + 1
		rec.Warmup = buildWarmupDay(nextDay, rec.Warmup.AutoOverflowEnabled)
		if nextDay >= len(WarmupDailyCaps) {
			rec.Status = "warm"
			rec.Warmup.Status = "completed"
		}
		rec.UpdatedAt = now
		advanced++
	}
	return advanced
}

// AllocateForWorkspace selects the workspace's dedicated IP (if assigned) or shared warm pool and enforces warmup caps.
func (m *Manager) AllocateForWorkspace(workspaceID, streamType, recipientISP string) AllocationDecision {
	m.mu.RLock()
	var dedicatedIP string
	for ipStr, rec := range m.ips {
		if rec.WorkspaceID == workspaceID {
			dedicatedIP = ipStr
			break
		}
	}
	m.mu.RUnlock()

	if dedicatedIP != "" {
		if dec, err := m.AllocateForSend(dedicatedIP, recipientISP); err == nil {
			return dec
		}
	}
	if streamType == "broadcast" {
		if dec, err := m.AllocateForSend("198.51.100.20", recipientISP); err == nil {
			return dec
		}
	}
	if dec, err := m.AllocateForSend("198.51.100.10", recipientISP); err == nil {
		return dec
	}
	return AllocationDecision{
		SelectedIP: "198.51.100.10",
		PoolName:   "pool_tx_shared_warm",
		Backend:    "kumomta",
	}
}

// AllocateForSend enforces 30-day warmup per-ISP caps and automatically overflows to shared/SES pool.
func (m *Manager) AllocateForSend(ipAddr, recipientISP string) (AllocationDecision, error) {
	isp := normalizeISP(recipientISP)
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.ips[ipAddr]
	if !ok {
		return AllocationDecision{}, errors.New("IP not found")
	}
	if rec.Status == "blacklisted" || rec.Status == "draining" {
		return AllocationDecision{
			SelectedIP:     "aws-ses-failover",
			PoolName:       "pool_failover_ses",
			Backend:        "aws_ses",
			Overflowed:     true,
			OverflowReason: "primary IP status is " + rec.Status,
		}, nil
	}
	if rec.Warmup != nil && rec.Warmup.Status == "active" {
		capForISP := rec.Warmup.ISPDailyCaps[isp]
		sentForISP := rec.Warmup.ISPSentToday[isp]
		if sentForISP >= capForISP || rec.Warmup.SentTodayTotal >= rec.Warmup.DailyCapTotal {
			if rec.Warmup.AutoOverflowEnabled {
				return AllocationDecision{
					SelectedIP:     "198.51.100.10",
					PoolName:       "pool_tx_shared_warm",
					Backend:        "kumomta",
					Overflowed:     true,
					OverflowReason: fmt.Sprintf("warmup day %d cap reached for %s (%d/%d)", rec.Warmup.CurrentDay, isp, sentForISP, capForISP),
				}, nil
			}
			return AllocationDecision{}, fmt.Errorf("warmup cap reached for %s and auto-overflow disabled", isp)
		}
		rec.Warmup.ISPSentToday[isp]++
		rec.Warmup.SentTodayTotal++
	}
	return AllocationDecision{
		SelectedIP: rec.IP,
		PoolName:   rec.PoolName,
		Backend:    rec.DeliveryBackend,
		Overflowed: false,
	}, nil
}

func (m *Manager) AdvanceWarmupDay(workspaceID, ipAddr string) (IPAddress, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.ips[ipAddr]
	if !ok || (rec.WorkspaceID != "" && rec.WorkspaceID != workspaceID) {
		return IPAddress{}, errors.New("dedicated IP not found")
	}
	if rec.Warmup == nil {
		return cloneIP(rec), nil
	}
	nextDay := rec.Warmup.CurrentDay + 1
	rec.Warmup = buildWarmupDay(nextDay, rec.Warmup.AutoOverflowEnabled)
	if nextDay >= len(WarmupDailyCaps) {
		rec.Status = "warm"
		rec.Warmup.Status = "completed"
	}
	rec.UpdatedAt = time.Now().UTC()
	return cloneIP(rec), nil
}

// SetStatusForWorkspace enforces tenant ownership (only dedicated IPs owned by workspaceID may be mutated).
func (m *Manager) SetStatusForWorkspace(workspaceID, ipAddr, status string) (IPAddress, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.ips[strings.TrimSpace(ipAddr)]
	if !ok || rec.WorkspaceID == "" || rec.WorkspaceID != workspaceID {
		return IPAddress{}, errors.New("dedicated IP not found in workspace")
	}
	return m.applyStatusLocked(rec, status), nil
}

func (m *Manager) SetStatus(ipAddr, status string) (IPAddress, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.ips[strings.TrimSpace(ipAddr)]
	if !ok {
		return IPAddress{}, errors.New("IP not found")
	}
	return m.applyStatusLocked(rec, status), nil
}

func (m *Manager) applyStatusLocked(rec *IPAddress, status string) IPAddress {
	rec.Status = status
	if status == "blacklisted" {
		rec.ReputationScore = 10
		rec.SNDSColor = "red"
	} else if status == "draining" {
		rec.SNDSColor = "yellow"
	} else if status == "warm" {
		rec.ReputationScore = 95
		rec.SNDSColor = "green"
	}
	rec.UpdatedAt = time.Now().UTC()
	return cloneIP(rec)
}

// ExportKumoMTAPolicyForWorkspace returns a tenant-scoped KumoMTA policy snapshot (shared + caller's dedicated IPs only).
func (m *Manager) ExportKumoMTAPolicyForWorkspace(workspaceID string) map[string]any {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.exportPolicyLocked(workspaceID)
}

// ExportKumoMTAPolicy returns a global JSON snapshot consumed by Admin / KumoMTA Lua shaping scripts.
func (m *Manager) ExportKumoMTAPolicy() map[string]any {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.exportPolicyLocked("")
}

func (m *Manager) exportPolicyLocked(workspaceFilter string) map[string]any {
	pools := make(map[string][]map[string]any)
	for _, rec := range m.ips {
		if workspaceFilter != "" && rec.WorkspaceID != "" && rec.WorkspaceID != workspaceFilter {
			continue
		}
		if rec.Status == "blacklisted" || rec.Status == "draining" {
			continue
		}
		entry := map[string]any{
			"ip":           rec.IP,
			"ptr_hostname": rec.PTRHostname,
			"status":       rec.Status,
			"weight":       rec.ReputationScore,
		}
		if rec.Warmup != nil {
			capsCopy := make(map[string]int, len(rec.Warmup.ISPDailyCaps))
			for k, v := range rec.Warmup.ISPDailyCaps {
				capsCopy[k] = v
			}
			entry["warmup_day"] = rec.Warmup.CurrentDay
			entry["isp_daily_caps"] = capsCopy
		}
		pools[rec.PoolName] = append(pools[rec.PoolName], entry)
	}
	return map[string]any{
		"generated_at": time.Now().UTC().Format(time.RFC3339),
		"pools":        pools,
	}
}

func normalizeISP(isp string) string {
	switch strings.ToLower(strings.TrimSpace(isp)) {
	case "gmail", "google", "gmail.com":
		return "google"
	case "outlook", "hotmail", "microsoft", "outlook.com", "live.com":
		return "microsoft"
	case "yahoo", "yahoo.com", "ymail.com":
		return "yahoo"
	default:
		return "other"
	}
}
