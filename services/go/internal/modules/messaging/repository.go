package messaging

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/send-it/sendit-core/internal/infrastructure/persistence"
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
	AdminFrozen      bool        `json:"admin_frozen,omitempty"` // True when frozen by Trust & Safety / KYC / Chargeback (blocks self-unfreeze)
	FreezeReason     string      `json:"freeze_reason,omitempty"`
	RecentBlockTimes []time.Time `json:"recent_block_times,omitempty"`
	UpdatedAt        time.Time   `json:"updated_at"`
}

func cloneRecord(r MessageRecord) MessageRecord {
	cp := r
	if r.To != nil {
		cp.To = append([]string(nil), r.To...)
	}
	return cp
}

func cloneQuarantine(q *QuarantineItem) QuarantineItem {
	if q == nil {
		return QuarantineItem{}
	}
	cp := *q
	if q.To != nil {
		cp.To = append([]string(nil), q.To...)
	}
	if q.Headers != nil {
		cp.Headers = make(map[string]string, len(q.Headers))
		for k, v := range q.Headers {
			cp.Headers[k] = v
		}
	}
	if q.ResolvedAt != nil {
		t := *q.ResolvedAt
		cp.ResolvedAt = &t
	}
	return cp
}

func cloneTrust(tp *TrustProfile) TrustProfile {
	if tp == nil {
		return TrustProfile{}
	}
	cp := *tp
	if tp.RecentBlockTimes != nil {
		cp.RecentBlockTimes = append([]time.Time(nil), tp.RecentBlockTimes...)
	}
	return cp
}

type IdempotencyEntry struct {
	MessageID string    `json:"message_id"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

type diskSnapshot struct {
	Records      []MessageRecord              `json:"records"`
	Idempotency  map[string]IdempotencyEntry  `json:"idempotency,omitempty"`
	Quarantine   map[string]*QuarantineItem   `json:"quarantine"`
	Suppressions map[string]*SuppressionEntry `json:"suppressions"`
	Trust        map[string]*TrustProfile     `json:"trust"`
}

// MemoryStore is a concurrency-safe store backed by pluggable durable StateBackend
// (PostgreSQL 17 pgx/v5 `platform_state_snapshots` or atomic JSON file persistence).
type MemoryStore struct {
	mu           sync.RWMutex
	records      []MessageRecord
	idempotency  map[string]IdempotencyEntry
	quarantine   map[string]*QuarantineItem
	suppressions map[string]*SuppressionEntry // key: workspace_id + ":" + lowercase_email
	trust        map[string]*TrustProfile
	maxRecords   int
	backend      persistence.StateBackend
	saver        *persistence.DebouncedSaver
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
		backend:      persistence.NoopBackend{},
	}
	if clean := strings.TrimSpace(persistPath); clean != "" {
		s.AttachBackend(context.Background(), persistence.NewFileBackend(clean))
	}
	return s
}

// AttachBackend connects PostgreSQL or atomic file persistence, hydrates existing state,
// and starts a debounced off-lock saver so disk/DB I/O never stalls request mutexes.
func (s *MemoryStore) AttachBackend(ctx context.Context, backend persistence.StateBackend) {
	if backend == nil {
		return
	}
	s.mu.Lock()
	if s.saver != nil {
		old := s.saver
		s.saver = nil
		s.mu.Unlock()
		_ = old.Close(ctx)
		s.mu.Lock()
	}
	s.backend = backend
	s.saver = persistence.NewDebouncedSaver("messaging", backend, s.ExportState, 100*time.Millisecond)
	s.mu.Unlock()

	_ = s.ReloadFromBackend(ctx)
}

// ReloadFromBackend refreshes in-memory state from the shared backend (PostgreSQL/file).
func (s *MemoryStore) ReloadFromBackend(ctx context.Context) error {
	s.mu.RLock()
	backend := s.backend
	s.mu.RUnlock()
	if backend == nil || backend.BackendName() == "memory" {
		return nil
	}
	data, ok, err := backend.LoadNamespace(ctx, "messaging")
	if err != nil || !ok {
		return err
	}
	return s.ImportState(data)
}

// Flush synchronously persists any buffered state changes (call during graceful shutdown).
func (s *MemoryStore) Flush(ctx context.Context) error {
	s.mu.RLock()
	saver := s.saver
	s.mu.RUnlock()
	if saver == nil {
		return nil
	}
	return saver.Flush(ctx)
}

// Close flushes pending state and stops the background debounced saver.
func (s *MemoryStore) Close(ctx context.Context) error {
	s.mu.Lock()
	saver := s.saver
	s.saver = nil
	s.mu.Unlock()
	if saver == nil {
		return nil
	}
	return saver.Close(ctx)
}

// ExportState serializes a race-free deep snapshot of messaging state for durable storage.
func (s *MemoryStore) ExportState() ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	recs := make([]MessageRecord, len(s.records))
	for i, r := range s.records {
		recs[i] = cloneRecord(r)
	}
	idem := make(map[string]IdempotencyEntry, len(s.idempotency))
	for k, v := range s.idempotency {
		idem[k] = v
	}
	quars := make(map[string]*QuarantineItem, len(s.quarantine))
	for k, v := range s.quarantine {
		cp := cloneQuarantine(v)
		quars[k] = &cp
	}
	supps := make(map[string]*SuppressionEntry, len(s.suppressions))
	for k, v := range s.suppressions {
		cp := *v
		supps[k] = &cp
	}
	trusts := make(map[string]*TrustProfile, len(s.trust))
	for k, v := range s.trust {
		cp := cloneTrust(v)
		trusts[k] = &cp
	}

	return json.Marshal(diskSnapshot{
		Records:      recs,
		Idempotency:  idem,
		Quarantine:   quars,
		Suppressions: supps,
		Trust:        trusts,
	})
}

// ImportState restores messaging state from a JSON snapshot.
func (s *MemoryStore) ImportState(data []byte) error {
	var snap diskSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if snap.Records != nil {
		s.records = snap.Records
	}
	if snap.Idempotency != nil {
		s.idempotency = snap.Idempotency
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
	return nil
}

// ReserveIdempotency atomically checks and claims an idempotency key under write lock (fixes TOCTOU race).
// Returns (existingEntry, true) if already present; otherwise reserves (messageID, status) and returns (entry, false).
func (s *MemoryStore) ReserveIdempotency(workspaceID, key, messageID, status string) (IdempotencyEntry, bool) {
	if strings.TrimSpace(key) == "" {
		return IdempotencyEntry{}, false
	}
	k := workspaceID + ":" + strings.TrimSpace(key)
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.idempotency[k]; ok {
		return existing, true
	}
	// Evict stale >24h entries when map grows large to prevent unbounded memory leaks.
	if len(s.idempotency) > 10000 {
		cutoff := time.Now().UTC().Add(-24 * time.Hour)
		for ik, iv := range s.idempotency {
			if iv.CreatedAt.Before(cutoff) {
				delete(s.idempotency, ik)
			}
		}
	}
	entry := IdempotencyEntry{
		MessageID: messageID,
		Status:    status,
		CreatedAt: time.Now().UTC(),
	}
	s.idempotency[k] = entry
	s.saveSnapshotLocked()
	return entry, false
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
	rec = cloneRecord(rec)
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
			out = append(out, cloneRecord(r))
			if len(out) >= limit {
				break
			}
		}
	}
	return out
}

// SearchRecords performs a cross-tenant Global Message Trace search for Internal Admin support/ops.
func (s *MemoryStore) SearchRecords(query, workspaceFilter, statusFilter string, limit int) []MessageRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	q := strings.ToLower(strings.TrimSpace(query))
	ws := strings.TrimSpace(workspaceFilter)
	st := strings.ToLower(strings.TrimSpace(statusFilter))

	out := make([]MessageRecord, 0, limit)
	for _, r := range s.records {
		if ws != "" && r.WorkspaceID != ws {
			continue
		}
		if st != "" && strings.ToLower(r.Status) != st && strings.ToLower(r.GuardVerdict) != st {
			continue
		}
		if q != "" {
			matched := strings.Contains(strings.ToLower(r.ID), q) ||
				strings.Contains(strings.ToLower(r.WorkspaceID), q) ||
				strings.Contains(strings.ToLower(r.From), q) ||
				strings.Contains(strings.ToLower(r.Subject), q)
			if !matched {
				for _, recip := range r.To {
					if strings.Contains(strings.ToLower(recip), q) {
						matched = true
						break
					}
				}
			}
			if !matched {
				continue
			}
		}
		out = append(out, cloneRecord(r))
		if len(out) >= limit {
			break
		}
	}
	return out
}

func (s *MemoryStore) TotalRecordCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.records)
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
	cp := cloneQuarantine(&item)
	s.mu.Lock()
	s.quarantine[cp.ID] = &cp
	s.saveSnapshotLocked()
	s.mu.Unlock()
	return cloneQuarantine(&cp)
}

func (s *MemoryStore) ListQuarantine(workspaceID string) []QuarantineItem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]QuarantineItem, 0)
	for _, q := range s.quarantine {
		if q.WorkspaceID == workspaceID {
			out = append(out, cloneQuarantine(q))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out
}

// ListAllQuarantine returns quarantine items across all workspaces (newest first), optionally filtered by status.
func (s *MemoryStore) ListAllQuarantine(statusFilter string) []QuarantineItem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	st := strings.ToLower(strings.TrimSpace(statusFilter))
	out := make([]QuarantineItem, 0, len(s.quarantine))
	for _, q := range s.quarantine {
		if st != "" && st != "all" && strings.ToLower(q.Status) != st {
			continue
		}
		out = append(out, cloneQuarantine(q))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (s *MemoryStore) GetQuarantineByID(id string) (QuarantineItem, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	q, ok := s.quarantine[strings.TrimSpace(id)]
	if !ok {
		return QuarantineItem{}, false
	}
	return cloneQuarantine(q), true
}

// ResolveQuarantineByID resolves any workspace's quarantine item from the Internal Admin Abuse Desk.
func (s *MemoryStore) ResolveQuarantineByID(id, newStatus string) (QuarantineItem, error) {
	if newStatus != "released" && newStatus != "blocked" {
		return QuarantineItem{}, errors.New("quarantine status must be 'released' or 'blocked'")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	q, ok := s.quarantine[strings.TrimSpace(id)]
	if !ok {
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
	return cloneQuarantine(q), nil
}

func (s *MemoryStore) ResolveQuarantine(workspaceID, id, newStatus string) (QuarantineItem, error) {
	if newStatus != "released" && newStatus != "blocked" {
		return QuarantineItem{}, errors.New("quarantine status must be 'released' or 'blocked'")
	}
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
	return cloneQuarantine(q), nil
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

func (s *MemoryStore) GetSuppression(workspaceID, email string) (SuppressionEntry, bool) {
	norm := strings.ToLower(strings.TrimSpace(email))
	key := workspaceID + ":" + norm
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.suppressions[key]
	if !ok {
		return SuppressionEntry{}, false
	}
	return *e, true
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
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].Email < out[j].Email
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out
}

func (s *MemoryStore) ListAllSuppressions(query string) []SuppressionEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]SuppressionEntry, 0, len(s.suppressions))
	for _, e := range s.suppressions {
		if q != "" && !strings.Contains(strings.ToLower(e.Email), q) && !strings.Contains(strings.ToLower(e.WorkspaceID), q) {
			continue
		}
		out = append(out, *e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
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
	s.mu.RLock()
	defer s.mu.RUnlock()
	tp, ok := s.trust[workspaceID]
	if !ok {
		score := initialScoreForTier(defaultTier)
		return TrustProfile{
			WorkspaceID: workspaceID,
			TrustScore:  score,
			TrustTier:   tierForScore(score),
			UpdatedAt:   time.Now().UTC(),
		}
	}
	cp := cloneTrust(tp)
	cutoff := time.Now().UTC().Add(-10 * time.Minute)
	kept := make([]time.Time, 0, len(cp.RecentBlockTimes))
	for _, ts := range cp.RecentBlockTimes {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	cp.RecentBlockTimes = kept
	cp.HardBlocks10Min = len(kept)
	return cp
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
	return cloneTrust(tp), newlyFrozen
}

func (s *MemoryStore) UnfreezeWorkspace(workspaceID, defaultTier string) TrustProfile {
	s.mu.Lock()
	defer s.mu.Unlock()
	tp := s.ensureTrustLocked(workspaceID, defaultTier)
	tp.AutoFrozen = false
	tp.AdminFrozen = false
	tp.FreezeReason = ""
	tp.RecentBlockTimes = nil
	tp.HardBlocks10Min = 0
	if tp.TrustScore < 30 {
		tp.TrustScore = 30
		tp.TrustTier = tierForScore(tp.TrustScore)
	}
	tp.UpdatedAt = time.Now().UTC()
	s.saveSnapshotLocked()
	return cloneTrust(tp)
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
	return cloneTrust(tp)
}

// ListAllTrustProfiles returns all tracked workspace Trust Profiles sorted by WorkspaceID.
func (s *MemoryStore) ListAllTrustProfiles() []TrustProfile {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]TrustProfile, 0, len(s.trust))
	for wsID := range s.trust {
		out = append(out, cloneTrust(s.ensureTrustLocked(wsID, "T1")))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].WorkspaceID < out[j].WorkspaceID })
	return out
}

// SetTrustProfileAdmin lets Trust & Safety directly set tier (T0..T4) and/or freeze/unfreeze a workspace.
func (s *MemoryStore) SetTrustProfileAdmin(workspaceID, targetTier string, frozen *bool, freezeReason string) TrustProfile {
	s.mu.Lock()
	defer s.mu.Unlock()
	tp := s.ensureTrustLocked(workspaceID, "T1")
	if strings.TrimSpace(targetTier) != "" {
		tier := strings.ToUpper(strings.TrimSpace(targetTier))
		tp.TrustScore = initialScoreForTier(tier)
		tp.TrustTier = tierForScore(tp.TrustScore)
	}
	if frozen != nil {
		tp.AutoFrozen = *frozen
		tp.AdminFrozen = *frozen
		if *frozen {
			if strings.TrimSpace(freezeReason) == "" {
				freezeReason = "Manually frozen by Trust & Safety Admin"
			}
			tp.FreezeReason = strings.TrimSpace(freezeReason)
		} else {
			tp.FreezeReason = ""
			tp.RecentBlockTimes = nil
			tp.HardBlocks10Min = 0
			if tp.TrustScore < 30 {
				tp.TrustScore = 30
				tp.TrustTier = tierForScore(tp.TrustScore)
			}
		}
	}
	tp.UpdatedAt = time.Now().UTC()
	s.saveSnapshotLocked()
	return cloneTrust(tp)
}

// ScrubSubjectPII redacts a data subject's email/bodies from message logs and quarantine items (UU PDP DSAR erasure).
func (s *MemoryStore) ScrubSubjectPII(workspaceID, email string) int {
	target := strings.ToLower(strings.TrimSpace(email))
	if target == "" {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	scrubbed := 0
	for i := range s.records {
		if workspaceID != "" && s.records[i].WorkspaceID != workspaceID {
			continue
		}
		changed := false
		for j, to := range s.records[i].To {
			if strings.EqualFold(strings.TrimSpace(to), target) {
				s.records[i].To[j] = "[erased-dsar]"
				changed = true
			}
		}
		if changed {
			s.records[i].Subject = "[erased-dsar]"
			scrubbed++
		}
	}
	for _, q := range s.quarantine {
		if workspaceID != "" && q.WorkspaceID != workspaceID {
			continue
		}
		changed := false
		for j, to := range q.To {
			if strings.EqualFold(strings.TrimSpace(to), target) {
				q.To[j] = "[erased-dsar]"
				changed = true
			}
		}
		if changed {
			q.Subject = "[erased-dsar]"
			q.HTMLBody = ""
			q.TextBody = ""
			scrubbed++
		}
	}
	if scrubbed > 0 {
		s.saveSnapshotLocked()
	}
	return scrubbed
}

func (s *MemoryStore) saveSnapshotLocked() {
	if s.saver != nil {
		s.saver.MarkDirty()
	}
}
