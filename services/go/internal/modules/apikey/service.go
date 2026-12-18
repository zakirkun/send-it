package apikey

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/send-it/sendit-core/internal/infrastructure/config"
	"github.com/send-it/sendit-core/internal/infrastructure/persistence"
)

// Principal represents an authenticated Send-It API or SMTP key.
type Principal struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	KeyPrefix   string     `json:"key_prefix"`
	KeyHash     string     `json:"-"`
	KeyType     string     `json:"key_type"` // api | smtp
	WorkspaceID string     `json:"workspace_id"`
	TrustTier   string     `json:"trust_tier"` // T0..T4
	Scopes      []string   `json:"scopes"`
	IPAllowlist []string   `json:"ip_allowlist,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	LastUsedAt  *time.Time `json:"last_used_at,omitempty"`
	RevokedAt   *time.Time `json:"revoked_at,omitempty"`
}

func clonePrincipal(p *Principal) Principal {
	if p == nil {
		return Principal{}
	}
	cp := *p
	if p.Scopes != nil {
		cp.Scopes = append([]string(nil), p.Scopes...)
	}
	if p.IPAllowlist != nil {
		cp.IPAllowlist = append([]string(nil), p.IPAllowlist...)
	}
	if p.ExpiresAt != nil {
		t := *p.ExpiresAt
		cp.ExpiresAt = &t
	}
	if p.LastUsedAt != nil {
		t := *p.LastUsedAt
		cp.LastUsedAt = &t
	}
	if p.RevokedAt != nil {
		t := *p.RevokedAt
		cp.RevokedAt = &t
	}
	return cp
}

// Store verifies and manages salted SHA-256 hashed scoped API & SMTP keys.
type Store struct {
	mu      sync.RWMutex
	salt    string
	byHash  map[string]*Principal
	byID    map[string]*Principal
	backend persistence.StateBackend
	saver   *persistence.DebouncedSaver
}

type persistedPrincipal struct {
	Principal
	StoredKeyHash string `json:"key_hash"`
}

// AttachBackend connects PostgreSQL or file persistence so API/SMTP keys survive restarts
// and stay live-synchronized between ingest-api and smtp-ingress.
func (s *Store) AttachBackend(ctx context.Context, backend persistence.StateBackend) {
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
	s.saver = persistence.NewDebouncedSaver("apikeys", backend, s.ExportState, 100*time.Millisecond)
	s.mu.Unlock()
	_ = s.ReloadFromBackend(ctx)
}

func (s *Store) ReloadFromBackend(ctx context.Context) error {
	s.mu.RLock()
	backend := s.backend
	s.mu.RUnlock()
	if backend == nil || backend.BackendName() == "memory" {
		return nil
	}
	raw, ok, err := backend.LoadNamespace(ctx, "apikeys")
	if err != nil || !ok {
		return err
	}
	return s.ImportState(raw)
}

func (s *Store) Flush(ctx context.Context) error {
	s.mu.RLock()
	saver := s.saver
	s.mu.RUnlock()
	if saver == nil {
		return nil
	}
	return saver.Flush(ctx)
}

func (s *Store) ExportState() ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]persistedPrincipal, 0, len(s.byID))
	for _, p := range s.byID {
		items = append(items, persistedPrincipal{
			Principal:     clonePrincipal(p),
			StoredKeyHash: p.KeyHash,
		})
	}
	return json.Marshal(items)
}

func (s *Store) ImportState(data []byte) error {
	var items []persistedPrincipal
	if err := json.Unmarshal(data, &items); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, item := range items {
		p := clonePrincipal(&item.Principal)
		p.KeyHash = item.StoredKeyHash
		if p.ID == "" || p.KeyHash == "" {
			continue
		}
		ptr := &p
		s.byID[p.ID] = ptr
		if p.RevokedAt == nil {
			s.byHash[p.KeyHash] = ptr
		} else {
			delete(s.byHash, p.KeyHash)
		}
	}
	return nil
}

func NewFromEnv() *Store {
	salt := strings.TrimSpace(os.Getenv("SENDIT_KEY_SALT"))
	if salt == "" {
		if config.IsDevMode() {
			salt = "sendit-phase1-default-salt"
		} else {
			rnd := make([]byte, 32)
			_, _ = rand.Read(rnd)
			salt = hex.EncodeToString(rnd)
		}
	}
	s := &Store{
		salt:   salt,
		byHash: make(map[string]*Principal),
		byID:   make(map[string]*Principal),
	}

	raw := strings.TrimSpace(os.Getenv("SENDIT_DEV_API_KEYS"))
	if raw == "" && config.DevSeedsEnabled() {
		raw = "sk_test_dev_sendit_001:ws_dev_default:T2,sk_live_dev_sendit_t0:ws_dev_sandbox:T0"
	}
	if raw != "" && config.DevSeedsEnabled() {
		for idx, entry := range strings.Split(raw, ",") {
			parts := strings.Split(strings.TrimSpace(entry), ":")
			if len(parts) != 3 {
				continue
			}
			key := strings.TrimSpace(parts[0])
			if key == "" {
				continue
			}
			s.registerRawKey(
				fmt.Sprintf("key_seed_%d", idx),
				"Default Dev Key",
				key,
				"api",
				strings.TrimSpace(parts[1]),
				strings.TrimSpace(parts[2]),
				[]string{"*"},
				nil,
				nil,
			)
		}
	}
	return s
}

func (s *Store) hashKey(rawKey string) string {
	sum := sha256.Sum256([]byte(s.salt + ":" + strings.TrimSpace(rawKey)))
	return hex.EncodeToString(sum[:])
}

func (s *Store) registerRawKey(id, name, rawKey, keyType, workspaceID, tier string, scopes, allowlist []string, expiresAt *time.Time) *Principal {
	prefix := rawKey
	if len(prefix) > 14 {
		prefix = prefix[:14]
	}
	h := s.hashKey(rawKey)
	p := &Principal{
		ID:          id,
		Name:        strings.TrimSpace(name),
		KeyPrefix:   prefix,
		KeyHash:     h,
		KeyType:     keyType,
		WorkspaceID: workspaceID,
		TrustTier:   tier,
		Scopes:      append([]string(nil), scopes...),
		IPAllowlist: append([]string(nil), allowlist...),
		CreatedAt:   time.Now().UTC(),
		ExpiresAt:   expiresAt,
	}
	s.mu.Lock()
	s.byHash[h] = p
	s.byID[id] = p
	saver := s.saver
	s.mu.Unlock()
	if saver != nil {
		saver.MarkDirty()
	}
	return p
}

// IssueKey generates a cryptographically random API/SMTP key, stores only its salted SHA-256 hash,
// and returns the plaintext secret ONCE along with the stored metadata.
func (s *Store) IssueKey(workspaceID, trustTier, name, keyType, envPrefix string, scopes, ipAllowlist []string) (Principal, string, error) {
	return s.IssueExpiringKey(workspaceID, trustTier, name, keyType, envPrefix, scopes, ipAllowlist, 0)
}

// IssueExpiringKey issues a key that automatically expires after ttl (e.g. 15m JIT impersonation tokens).
// If ttl <= 0, the key does not expire until revoked.
func (s *Store) IssueExpiringKey(workspaceID, trustTier, name, keyType, envPrefix string, scopes, ipAllowlist []string, ttl time.Duration) (Principal, string, error) {
	if strings.TrimSpace(name) == "" {
		return Principal{}, "", errors.New("key name is required")
	}
	if keyType != "smtp" {
		keyType = "api"
	}
	if envPrefix != "sk_test_" {
		envPrefix = "sk_live_"
	}
	cleanScopes := make([]string, 0, len(scopes))
	for _, sc := range scopes {
		trimmed := strings.TrimSpace(sc)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(strings.ToLower(trimmed), "admin:") {
			return Principal{}, "", errors.New("customer API keys cannot be granted admin:* scopes")
		}
		cleanScopes = append(cleanScopes, trimmed)
	}
	if len(cleanScopes) == 0 {
		cleanScopes = []string{"emails:send", "guard:check"}
	}
	cleanAllowlist := make([]string, 0, len(ipAllowlist))
	for _, cidr := range ipAllowlist {
		trimmed := strings.TrimSpace(cidr)
		if trimmed == "" {
			continue
		}
		if _, _, err := net.ParseCIDR(trimmed); err != nil {
			if ip := net.ParseIP(trimmed); ip == nil {
				return Principal{}, "", errors.New("invalid IP/CIDR in ip_allowlist: " + trimmed)
			}
		}
		cleanAllowlist = append(cleanAllowlist, trimmed)
	}

	secretBytes := make([]byte, 24)
	if _, err := rand.Read(secretBytes); err != nil {
		return Principal{}, "", err
	}
	idBytes := make([]byte, 8)
	if _, err := rand.Read(idBytes); err != nil {
		return Principal{}, "", err
	}

	var expiresAt *time.Time
	if ttl > 0 {
		exp := time.Now().UTC().Add(ttl)
		expiresAt = &exp
	}

	plaintext := envPrefix + hex.EncodeToString(secretBytes)
	id := "key_" + hex.EncodeToString(idBytes)
	p := s.registerRawKey(id, name, plaintext, keyType, workspaceID, trustTier, cleanScopes, cleanAllowlist, expiresAt)
	return clonePrincipal(p), plaintext, nil
}

func (s *Store) ListByWorkspace(workspaceID string) []Principal {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Principal, 0)
	for _, p := range s.byID {
		if p.WorkspaceID == workspaceID {
			out = append(out, clonePrincipal(p))
		}
	}
	return out
}

func (s *Store) RevokeKey(workspaceID, keyID string) bool {
	s.mu.Lock()
	p, ok := s.byID[keyID]
	if !ok || p.WorkspaceID != workspaceID || p.RevokedAt != nil {
		s.mu.Unlock()
		return false
	}
	now := time.Now().UTC()
	p.RevokedAt = &now
	delete(s.byHash, p.KeyHash)
	saver := s.saver
	s.mu.Unlock()
	if saver != nil {
		saver.MarkDirty()
	}
	return true
}

func (s *Store) VerifyBearer(headerValue string) (Principal, bool) {
	if !strings.HasPrefix(headerValue, "Bearer ") {
		return Principal{}, false
	}
	token := strings.TrimSpace(strings.TrimPrefix(headerValue, "Bearer "))
	if token == "" {
		return Principal{}, false
	}
	return s.VerifyKey(token)
}

func (s *Store) VerifyKey(key string) (Principal, bool) {
	if strings.TrimSpace(key) == "" {
		return Principal{}, false
	}
	h := s.hashKey(key)
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.byHash[h]
	if !ok || p.RevokedAt != nil {
		return Principal{}, false
	}
	if p.ExpiresAt != nil && now.After(*p.ExpiresAt) {
		delete(s.byHash, h)
		return Principal{}, false
	}
	p.LastUsedAt = &now
	return clonePrincipal(p), true
}

// HasScope checks whether the customer principal holds the required customer scope.
// Customer wildcard "*" NEVER matches platform "admin:*" scopes.
func (p Principal) HasScope(required string) bool {
	req := strings.TrimSpace(required)
	if strings.HasPrefix(strings.ToLower(req), "admin:") {
		return false
	}
	if req == "" {
		return true
	}
	for _, sc := range p.Scopes {
		if sc == "*" || sc == req {
			return true
		}
	}
	return false
}

func (p Principal) AllowsRemoteAddr(remoteAddr string) bool {
	if len(p.IPAllowlist) == 0 {
		return true
	}
	host := remoteAddr
	if h, _, err := net.SplitHostPort(remoteAddr); err == nil {
		host = h
	}
	ip := net.ParseIP(strings.TrimSpace(host))
	if ip == nil {
		return false
	}
	for _, entry := range p.IPAllowlist {
		if _, network, err := net.ParseCIDR(entry); err == nil {
			if network.Contains(ip) {
				return true
			}
			continue
		}
		if exact := net.ParseIP(entry); exact != nil && exact.Equal(ip) {
			return true
		}
	}
	return false
}
