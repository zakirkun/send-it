package store

import (
	"crypto/rand"
	"encoding/hex"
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

type IdempotencyEntry struct {
	MessageID string
	Status    string
	CreatedAt time.Time
}

// MemoryStore holds Phase 0 recent logs & idempotency keys (Valkey/Postgres/ClickHouse seam).
type MemoryStore struct {
	mu          sync.RWMutex
	records     []MessageRecord
	idempotency map[string]IdempotencyEntry
	maxRecords  int
}

func NewMemoryStore(maxRecords int) *MemoryStore {
	if maxRecords <= 0 {
		maxRecords = 200
	}
	return &MemoryStore{
		records:     make([]MessageRecord, 0, maxRecords),
		idempotency: make(map[string]IdempotencyEntry),
		maxRecords:  maxRecords,
	}
}

func NewMessageID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return "msg_" + hex.EncodeToString(b[:12])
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
	defer s.mu.Unlock()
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
