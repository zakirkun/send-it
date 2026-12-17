package auth

import (
	"os"
	"strings"
)

// Principal represents an authenticated Send-It workspace API/SMTP key.
type Principal struct {
	KeyPrefix   string
	WorkspaceID string
	TrustTier   string // T0..T4
}

// Store verifies API & SMTP keys. Phase 0 loads configured keys; Phase 1 backs with Redis + Postgres SHA-256 hashes.
type Store struct {
	keys map[string]Principal
}

func NewFromEnv() *Store {
	raw := os.Getenv("SENDIT_DEV_API_KEYS")
	if strings.TrimSpace(raw) == "" {
		raw = "sk_test_dev_sendit_001:ws_dev_default:T2,sk_live_dev_sendit_t0:ws_dev_sandbox:T0"
	}
	s := &Store{keys: make(map[string]Principal)}
	for _, entry := range strings.Split(raw, ",") {
		parts := strings.Split(strings.TrimSpace(entry), ":")
		if len(parts) != 3 {
			continue
		}
		key := parts[0]
		prefix := key
		if len(prefix) > 12 {
			prefix = prefix[:12]
		}
		s.keys[key] = Principal{
			KeyPrefix:   prefix,
			WorkspaceID: parts[1],
			TrustTier:   parts[2],
		}
	}
	return s
}

func (s *Store) VerifyBearer(headerValue string) (Principal, bool) {
	if !strings.HasPrefix(headerValue, "Bearer ") {
		return Principal{}, false
	}
	token := strings.TrimSpace(strings.TrimPrefix(headerValue, "Bearer "))
	return s.VerifyKey(token)
}

func (s *Store) VerifyKey(key string) (Principal, bool) {
	p, ok := s.keys[strings.TrimSpace(key)]
	return p, ok
}
