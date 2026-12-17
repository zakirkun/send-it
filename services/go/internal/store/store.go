package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type MessageRecord struct {
	ID                string    `json:"id"`
	WorkspaceID       string    `json:"workspace_id"`
	Stream            string    `json:"stream"`
	From              string    `json:"from"`
	To                []string  `json:"to"`
	Subject           string    `json:"subject"`
	Status            string    `json:"status"`
	GuardVerdict      string    `json:"guard_verdict"`
	SpamScore         float64   `json:"spam_score"`
	AIPhishScore      float64   `json:"ai_phish_score"`
	AIThreatCategory  string    `json:"ai_threat_category"`
	DeliveryBackend   string    `json:"delivery_backend"`
	ZeroBodyRetention bool      `json:"zero_body_retention"`
	CreatedAt         time.Time `json:"created_at"`
}

type QuarantineItem struct {
	ID               string            `json:"id"`
	MessageID        string            `json:"message_id"`
	WorkspaceID      string            `json:"workspace_id"`
	Stream           string            `json:"stream"`
	TrustTier        string            `json:"trust_tier"`
	From             string            `json:"from"`
	To               []string          `json:"to"`
	Subject          string            `json:"subject"`
	HTMLBody         string            `json:"html_body,omitempty"`
	TextBody         string            `json:"text_body,omitempty"`
	Headers          map[string]string `json:"headers,omitempty"`
	TriggerLayer     string            `json:"trigger_layer"`
	SpamScore        float64           `json:"spam_score"`
	AIPhishScore     float64           `json:"ai_phish_score"`
	AIThreatCategory string            `json:"ai_threat_category"`
	Status           string            `json:"status"` // pending_review | released | blocked
	CreatedAt        time.Time         `json:"created_at"`
	ResolvedAt       *time.Time        `json:"resolved_at,omitempty"`
}

type SuppressionEntry struct {
	WorkspaceID string    `json:"workspace_id"`
	Email       string    `json:"email"`
	Reason      string    `json:"reason"` // hard_bounce | spam_complaint | unsubscribe | manual
	RFCStatus   string    `json:"rfc_status,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

type TrustProfile struct {
	WorkspaceID      string      `json:"workspace_id"`
	TrustScore       int         `json:"trust_score"` // 0..100
	TrustTier        string      `json:"trust_tier"`  // T0..T4
	HardBlocks10Min  int         `json:"hard_blocks_10m"`
	AutoFrozen       bool        `json:"auto_frozen"`
	FreezeReason     string      `json:"freeze_reason,omitempty"`
	RecentBlockTimes []time.Time `json:"-"`
	UpdatedAt        time.Time   `json:"updated_at"`
}

type IdempotencyEntry struct {
	MessageID string    `json:"message_id"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

type diskSnapshot struct {
	Records      []MessageRecord              `json:"records"`
	Quarantine   map[string]*QuarantineItem   `json:"quarantine"`
	Suppressions map[string]*SuppressionEntry `json:"suppressions"`
	Trust        map[string]*TrustProfile     `json:"trust"`
}

// MemoryStore is a concurrency-safe Phase 1 store with optional atomic JSON disk persistence
// (SENDIT_DATA_FILE) and clean repository boundaries ready for PostgreSQL 17 pgx swap.
type MemoryStore struct {
	mu           sync.RWMutex
	records      []MessageRecord
	idempotency  map[string]IdempotencyEntry
	quarantine   map[string]*QuarantineItem
	suppressions map[string]*SuppressionEntry // key: workspace_id + ":" + lowercase_email
	trust        map[string]*TrustProfile
	maxRecords   int
	persistPath  string
}

func NewMemoryStore(maxRecords int) *MemoryStore {
	return NewPersistentStore(maxRecords, "")
}

func NewPersistentStore(maxRecords int, persistPath string) *MemoryStore {
	if maxRecords <= 0 {
		maxRecords = 500
	}
	s := &MemoryStore{
		records:      make([]MessageRecord, 0, maxRecords),
		idempotency:  make(map[string]IdempotencyEntry),
		quarantine:   make(map[string]*QuarantineItem),
		suppressions: make(map[string]*SuppressionEntry),
		trust:        make(map[string]*TrustProfile),
		maxRecords:   maxRecords,
		persistPath:  strings.TrimSpace(persistPath),
	}
	if s.persistPath != "" {
		s.loadSnapshot()
	}
	return s
}

func NewMessageID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return "msg_" + hex.EncodeToString(b[:12])
}

func NewQuarantineID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return "qrn_" + hex.EncodeToString(b[:8])
}

func (s *MemoryStore) LookupIdempotency(workspaceID, key string) (IdempotencyEntry, bool) {
	if key == "" {
		return IdempotencyEntry{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	entry, ok := s.idempotency[workspaceID+":"+key]
	if !ok || time.Since(entry.CreatedAt) > 24*time.Hour {
		return IdempotencyEntry{}, false
	}
	return entry, true
}

func (s *MemoryStore) SaveRecord(rec MessageRecord, idempotencyKey string) {
	s.mu.Lock()
	if idempotencyKey != "" {
		s.idempotency[rec.WorkspaceID+":"+idempotencyKey] = IdempotencyEntry{
			MessageID: rec.ID,
			Status:    rec.Status,
			CreatedAt: rec.CreatedAt,
		}
	}
	s.records = append([]MessageRecord{rec}, s.records...)
	if len(s.records) > s.maxRecords {
		s.records = s.records[:s.maxRecords]
	}
	s.saveSnapshotLocked()
	s.mu.Unlock()
}

func (s *MemoryStore) ListByWorkspace(workspaceID string, limit int) []MessageRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	out := make([]MessageRecord, 0, limit)
	for _, r := range s.records {
		if r.WorkspaceID == workspaceID {
			out = append(out, r)
			if len(out) >= limit {
				break
			}
		}
	}
	return out
}

// --- Quarantine Queue ---

func (s *MemoryStore) AddQuarantine(item QuarantineItem) QuarantineItem {
	if item.ID == "" {
		item.ID = NewQuarantineID()
	}
	if item.Status == "" {
		item.Status = "pending_review"
	}
	if item.CreatedAt.IsZero() {
		item.CreatedAt = time.Now().UTC()
	}
	cp := item
	s.mu.Lock()
	s.quarantine[cp.ID] = &cp
	s.saveSnapshotLocked()
	s.mu.Unlock()
	return cp
}

func (s *MemoryStore) ListQuarantine(workspaceID string) []QuarantineItem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]QuarantineItem, 0)
	for _, q := range s.quarantine {
		if q.WorkspaceID == workspaceID {
			out = append(out, *q)
		}
	}
	return out
}

func (s *MemoryStore) ResolveQuarantine(workspaceID, id, newStatus string) (QuarantineItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	q, ok := s.quarantine[id]
	if !ok || q.WorkspaceID != workspaceID {
		return QuarantineItem{}, errors.New("quarantine item not found")
	}
	if q.Status != "pending_review" {
		return QuarantineItem{}, errors.New("quarantine item already resolved as " + q.Status)
	}
	now := time.Now().UTC()
	q.Status = newStatus
	q.ResolvedAt = &now
	for i := range s.records {
		if s.records[i].ID == q.MessageID {
			if newStatus == "released" {
				s.records[i].Status = "queued"
				s.records[i].GuardVerdict = "pass"
			} else {
				s.records[i].Status = "blocked"
				s.records[i].GuardVerdict = "block"
			}
			break
		}
	}
	s.saveSnapshotLocked()
	return *q, nil
}

// --- Suppressions ---

func (s *MemoryStore) AddSuppression(workspaceID, email, reason, rfcStatus string) SuppressionEntry {
	norm := strings.ToLower(strings.TrimSpace(email))
	if reason == "" {
		reason = "manual"
	}
	entry := SuppressionEntry{
		WorkspaceID: workspaceID,
		Email:       norm,
		Reason:      reason,
		RFCStatus:   rfcStatus,
		CreatedAt:   time.Now().UTC(),
	}
	s.mu.Lock()
	s.suppressions[workspaceID+":"+norm] = &entry
	s.saveSnapshotLocked()
	s.mu.Unlock()
	return entry
}

func (s *MemoryStore) RemoveSuppression(workspaceID, email string) bool {
	norm := strings.ToLower(strings.TrimSpace(email))
	key := workspaceID + ":" + norm
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.suppressions[key]; !ok {
		return false
	}
	delete(s.suppressions, key)
	s.saveSnapshotLocked()
	return true
}

func (s *MemoryStore) ListSuppressions(workspaceID string) []SuppressionEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]SuppressionEntry, 0)
	for _, e := range s.suppressions {
		if e.WorkspaceID == workspaceID {
			out = append(out, *e)
		}
	}
	return out
}

// --- Dynamic Tenant Trust Profile & Auto-Circuit Breaker ---

func initialScoreForTier(tier string) int {
	switch tier {
	case "T4":
		return 95
	case "T3":
		return 82
	case "T2":
		return 65
	case "T1":
		return 42
	default:
		return 20
	}
}

func tierForScore(score int) string {
	switch {
	case score >= 90:
		return "T4"
	case score >= 75:
		return "T3"
	case score >= 55:
		return "T2"
	case score >= 30:
		return "T1"
	default:
		return "T0"
	}
}

func (s *MemoryStore) GetTrustProfile(workspaceID, defaultTier string) TrustProfile {
	s.mu.Lock()
	defer s.mu.Unlock()
	return *s.ensureTrustLocked(workspaceID, defaultTier)
}

func (s *MemoryStore) ensureTrustLocked(workspaceID, defaultTier string) *TrustProfile {
	tp, ok := s.trust[workspaceID]
	if !ok {
		score := initialScoreForTier(defaultTier)
		tp = &TrustProfile{
			WorkspaceID: workspaceID,
			TrustScore:  score,
			TrustTier:   tierForScore(score),
			UpdatedAt:   time.Now().UTC(),
		}
		s.trust[workspaceID] = tp
	}
	// Prune block window > 10 minutes
	cutoff := time.Now().UTC().Add(-10 * time.Minute)
	kept := tp.RecentBlockTimes[:0]
	for _, ts := range tp.RecentBlockTimes {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	tp.RecentBlockTimes = kept
	tp.HardBlocks10Min = len(kept)
	return tp
}

// RecordGuardHardBlock deducts 15 Trust Score points and auto-freezes the workspace
// if >= 3 hard Guard blocks occur within a 10-minute rolling window (docs/FLOW.md).
func (s *MemoryStore) RecordGuardHardBlock(workspaceID, defaultTier, reason string) (TrustProfile, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tp := s.ensureTrustLocked(workspaceID, defaultTier)
	now := time.Now().UTC()
	tp.RecentBlockTimes = append(tp.RecentBlockTimes, now)
	tp.HardBlocks10Min = len(tp.RecentBlockTimes)
	tp.TrustScore -= 15
	if tp.TrustScore < 0 {
		tp.TrustScore = 0
	}
	tp.TrustTier = tierForScore(tp.TrustScore)
	tp.UpdatedAt = now

	newlyFrozen := false
	if tp.HardBlocks10Min >= 3 && !tp.AutoFrozen {
		tp.AutoFrozen = true
		tp.FreezeReason = "Auto-frozen: 3+ Guard hard blocks within 10 minutes (" + reason + ")"
		newlyFrozen = true
	}
	s.saveSnapshotLocked()
	return *tp, newlyFrozen
}

func (s *MemoryStore) UnfreezeWorkspace(workspaceID, defaultTier string) TrustProfile {
	s.mu.Lock()
	defer s.mu.Unlock()
	tp := s.ensureTrustLocked(workspaceID, defaultTier)
	tp.AutoFrozen = false
	tp.FreezeReason = ""
	tp.RecentBlockTimes = nil
	tp.HardBlocks10Min = 0
	if tp.TrustScore < 30 {
		tp.TrustScore = 30
		tp.TrustTier = tierForScore(tp.TrustScore)
	}
	tp.UpdatedAt = time.Now().UTC()
	s.saveSnapshotLocked()
	return *tp
}

// PromoteTrustTier upgrades a workspace (e.g. T0 Sandbox -> T1 Probation upon Admin domain approval).
func (s *MemoryStore) PromoteTrustTier(workspaceID, defaultTier, targetTier string) TrustProfile {
	s.mu.Lock()
	defer s.mu.Unlock()
	tp := s.ensureTrustLocked(workspaceID, defaultTier)
	targetScore := initialScoreForTier(targetTier)
	if targetScore > tp.TrustScore {
		tp.TrustScore = targetScore
		tp.TrustTier = tierForScore(tp.TrustScore)
		tp.UpdatedAt = time.Now().UTC()
		s.saveSnapshotLocked()
	}
	return *tp
}

func (s *MemoryStore) saveSnapshotLocked() {
	if s.persistPath == "" {
		return
	}
	snap := diskSnapshot{
		Records:      s.records,
		Quarantine:   s.quarantine,
		Suppressions: s.suppressions,
		Trust:        s.trust,
	}
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(s.persistPath), 0o750)
	tmp := s.persistPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o640); err == nil {
		_ = os.Rename(tmp, s.persistPath)
	}
}

func (s *MemoryStore) loadSnapshot() {
	data, err := os.ReadFile(s.persistPath)
	if err != nil {
		return
	}
	var snap diskSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return
	}
	if snap.Records != nil {
		s.records = snap.Records
	}
	if snap.Quarantine != nil {
		s.quarantine = snap.Quarantine
	}
	if snap.Suppressions != nil {
		s.suppressions = snap.Suppressions
	}
	if snap.Trust != nil {
		s.trust = snap.Trust
	}
}
