package tracking

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/send-it/sendit-core/internal/infrastructure/config"
)

// Tracking token purposes preventing cross-endpoint token replay.
const (
	PurposeOpen  = "open"
	PurposeClick = "click"
	PurposeUnsub = "unsub"
)

// DefaultTokenTTL is the default validity window for signed open/click/unsubscribe tokens.
const DefaultTokenTTL = 30 * 24 * time.Hour

// TransparentGIF is a minimal 43-byte 1x1 transparent GIF returned on /t/open/{token}.gif.
var TransparentGIF = []byte{
	0x47, 0x49, 0x46, 0x38, 0x39, 0x61, 0x01, 0x00, 0x01, 0x00, 0x80, 0x00, 0x00,
	0xff, 0xff, 0xff, 0x00, 0x00, 0x00, 0x21, 0xf9, 0x04, 0x01, 0x00, 0x00, 0x00,
	0x00, 0x2c, 0x00, 0x00, 0x00, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00, 0x02, 0x02,
	0x44, 0x01, 0x00, 0x3b,
}

type TokenPayload struct {
	Purpose     string `json:"p,omitempty"`
	WorkspaceID string `json:"w"`
	CampaignID  string `json:"c,omitempty"`
	MessageID   string `json:"m"`
	Email       string `json:"e"`
	TargetURL   string `json:"u,omitempty"`
	ExpiresAt   int64  `json:"exp,omitempty"`
}

type Signer struct {
	secret []byte
}

func NewSigner(secret string) *Signer {
	trimmed := strings.TrimSpace(secret)
	if trimmed == "" {
		if config.IsDevMode() {
			trimmed = "sendit-tracking-dev-secret-local-only-0000"
		} else {
			// Ephemeral per-process random fallback if invoked directly outside main validation;
			// never uses a known public static secret in production.
			rnd := make([]byte, 32)
			_, _ = rand.Read(rnd)
			trimmed = hex.EncodeToString(rnd)
		}
	}
	return &Signer{secret: []byte(trimmed)}
}

func (s *Signer) Encode(p TokenPayload) (string, error) {
	if p.ExpiresAt == 0 {
		p.ExpiresAt = time.Now().UTC().Add(DefaultTokenTTL).Unix()
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	bodyB64 := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(bodyB64))
	sigB64 := base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:16])
	return bodyB64 + "." + sigB64, nil
}

func (s *Signer) Decode(token string) (TokenPayload, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return TokenPayload{}, errors.New("malformed tracking token")
	}
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(parts[0]))
	expectedSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:16])
	if !hmac.Equal([]byte(parts[1]), []byte(expectedSig)) {
		return TokenPayload{}, errors.New("invalid tracking token signature")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return TokenPayload{}, err
	}
	var p TokenPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return TokenPayload{}, err
	}
	if p.ExpiresAt > 0 && time.Now().UTC().Unix() > p.ExpiresAt {
		return TokenPayload{}, errors.New("tracking token expired")
	}
	return p, nil
}

// DecodeForPurpose decodes a tracking token and enforces both expiry and exact purpose binding.
func (s *Signer) DecodeForPurpose(token, expectedPurpose string) (TokenPayload, error) {
	p, err := s.Decode(token)
	if err != nil {
		return TokenPayload{}, err
	}
	if expectedPurpose != "" && p.Purpose != "" && p.Purpose != expectedPurpose {
		return TokenPayload{}, errors.New("tracking token purpose mismatch")
	}
	if expectedPurpose != "" && p.Purpose == "" {
		return TokenPayload{}, errors.New("tracking token missing purpose claim")
	}
	return p, nil
}

// IsSafeRedirectURL strictly parses u and prevents javascript:/data:/userinfo/CRLF/hostless open redirects.
func IsSafeRedirectURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 2048 {
		return false
	}
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] < 0x20 || trimmed[i] == 0x7f {
			return false
		}
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "https" && scheme != "http" {
		return false
	}
	if parsed.User != nil {
		return false
	}
	host := strings.TrimSpace(parsed.Hostname())
	if host == "" || strings.ContainsAny(host, " \t\r\n\\") {
		return false
	}
	return true
}
