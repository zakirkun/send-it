package tracking

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
)

// TransparentGIF is a minimal 43-byte 1x1 transparent GIF returned on /t/open/{token}.gif.
var TransparentGIF = []byte{
	0x47, 0x49, 0x46, 0x38, 0x39, 0x61, 0x01, 0x00, 0x01, 0x00, 0x80, 0x00, 0x00,
	0xff, 0xff, 0xff, 0x00, 0x00, 0x00, 0x21, 0xf9, 0x04, 0x01, 0x00, 0x00, 0x00,
	0x00, 0x2c, 0x00, 0x00, 0x00, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00, 0x02, 0x02,
	0x44, 0x01, 0x00, 0x3b,
}

type TokenPayload struct {
	WorkspaceID string `json:"w"`
	CampaignID  string `json:"c,omitempty"`
	MessageID   string `json:"m"`
	Email       string `json:"e"`
	TargetURL   string `json:"u,omitempty"`
}

type Signer struct {
	secret []byte
}

func NewSigner(secret string) *Signer {
	if strings.TrimSpace(secret) == "" {
		secret = "sendit-tracking-dev-secret"
	}
	return &Signer{secret: []byte(secret)}
}

func (s *Signer) Encode(p TokenPayload) (string, error) {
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
	return p, nil
}

// IsSafeRedirectURL prevents javascript:/data: open-redirect injection in click tracking.
func IsSafeRedirectURL(u string) bool {
	lower := strings.ToLower(strings.TrimSpace(u))
	return strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://")
}
