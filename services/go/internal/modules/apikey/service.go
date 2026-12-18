package apikey

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"os"
	"strings"
	"sync"
	"time"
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
	LastUsedAt  *time.Time `json:"last_used_at,omitempty"`
	RevokedAt   *time.Time `json:"revoked_at,omitempty"`
}

// Store verifies and manages salted SHA-256 hashed scoped API & SMTP keys.
type Store struct {
	mu     sync.RWMutex
	salt   string
	byHash map[string]*Principal
	byID   map[string]*Principal
}

func NewFromEnv() *Store {
	salt := strings.TrimSpace(os.Getenv("SENDIT_KEY_SALT"))
	if salt == "" {
		salt = "sendit-phase1-default-salt"
	}
	s := &Store{
		salt:   salt,
		byHash: make(map[string]*Principal),
		byID:   make(map[string]*Principal),
	}

	raw := os.Getenv("SENDIT_DEV_API_KEYS")
	if strings.TrimSpace(raw) == "" {
		raw = "sk_test_dev_sendit_001:ws_dev_default:T2,sk_live_dev_sendit_t0:ws_dev_sandbox:T0"
	}
	for idx, entry := range strings.Split(raw, ",") {
		parts := strings.Split(strings.TrimSpace(entry), ":")
		if len(parts) != 3 {
			continue
		}
		key := parts[0]
		s.registerRawKey("key_seed_"+string(rune('a'+idx)), "Default Dev Key", key, "api", parts[1], parts[2], []string{"*"}, nil)
	}
	return s
}

func (s *Store) hashKey(rawKey string) string {
	sum := sha256.Sum256([]byte(s.salt + ":" + strings.TrimSpace(rawKey)))
	return hex.EncodeToString(sum[:])
}

func (s *Store) registerRawKey(id, name, rawKey, keyType, workspaceID, tier string, scopes, allowlist []string) *Principal {
	prefix := rawKey
	if len(prefix) > 14 {
		prefix = prefix[:14]
	}
	h := s.hashKey(rawKey)
	p := &Principal{
		ID:          id,
		Name:        name,
		KeyPrefix:   prefix,
		KeyHash:     h,
		KeyType:     keyType,
		WorkspaceID: workspaceID,
		TrustTier:   tier,
		Scopes:      scopes,
		IPAllowlist: allowlist,
		CreatedAt:   time.Now().UTC(),
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byHash[h] = p
	s.byID[id] = p
	return p
}

// IssueKey generates a cryptographically random API/SMTP key, stores only its salted SHA-256 hash,
// and returns the plaintext secret ONCE along with the stored metadata.
func (s *Store) IssueKey(workspaceID, trustTier, name, keyType, envPrefix string, scopes, ipAllowlist []string) (Principal, string, error) {
	if strings.TrimSpace(name) == "" {
		return Principal{}, "", errors.New("key name is required")
	}
	if keyType != "smtp" {
		keyType = "api"
	}
	if envPrefix != "sk_test_" {
		envPrefix = "sk_live_"
	}
	if len(scopes) == 0 {
		scopes = []string{"emails:send", "guard:check"}
	}
	for _, cidr := range ipAllowlist {
		if _, _, err := net.ParseCIDR(cidr); err != nil {
			if ip := net.ParseIP(cidr); ip == nil {
				return Principal{}, "", errors.New("invalid IP/CIDR in ip_allowlist: " + cidr)
			}
		}
	}

	secretBytes := make([]byte, 24)
	if _, err := rand.Read(secretBytes); err != nil {
		return Principal{}, "", err
	}
	idBytes := make([]byte, 8)
	_, _ = rand.Read(idBytes)

	plaintext := envPrefix + hex.EncodeToString(secretBytes)
	id := "key_" + hex.EncodeToString(idBytes)
	p := s.registerRawKey(id, name, plaintext, keyType, workspaceID, trustTier, scopes, ipAllowlist)
	return *p, plaintext, nil
}

func (s *Store) ListByWorkspace(workspaceID string) []Principal {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Principal, 0)
	for _, p := range s.byID {
		if p.WorkspaceID == workspaceID {
			out = append(out, *p)
		}
	}
	return out
}

func (s *Store) RevokeKey(workspaceID, keyID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.byID[keyID]
	if !ok || p.WorkspaceID != workspaceID || p.RevokedAt != nil {
		return false
	}
	now := time.Now().UTC()
	p.RevokedAt = &now
	delete(s.byHash, p.KeyHash)
	return true
}

func (s *Store) VerifyBearer(headerValue string) (Principal, bool) {
	if !strings.HasPrefix(headerValue, "Bearer ") {
		return Principal{}, false
	}
	token := strings.TrimSpace(strings.TrimPrefix(headerValue, "Bearer "))
	return s.VerifyKey(token)
}

func (s *Store) VerifyKey(key string) (Principal, bool) {
	h := s.hashKey(key)
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.byHash[h]
	if !ok || p.RevokedAt != nil {
		return Principal{}, false
	}
	now := time.Now().UTC()
	p.LastUsedAt = &now
	return *p, true
}

func (p Principal) HasScope(required string) bool {
	for _, sc := range p.Scopes {
		if sc == "*" || sc == required {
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
