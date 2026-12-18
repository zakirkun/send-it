package totp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// GenerateTOTPSecret creates a random 160-bit Base32 RFC 6238 TOTP secret.
func GenerateTOTPSecret() string {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Errorf("crypto/rand failed generating TOTP secret: %w", err))
	}
	return strings.TrimRight(base32.StdEncoding.EncodeToString(b), "=")
}

// GenerateTOTPCode computes the RFC 6238 6-digit HMAC-SHA1 TOTP code for timestamp t (30s period).
func GenerateTOTPCode(base32Secret string, t time.Time) (string, error) {
	cleaned := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(base32Secret), " ", ""))
	if cleaned == "" {
		return "", errors.New("TOTP secret must not be empty")
	}
	if pad := len(cleaned) % 8; pad != 0 {
		cleaned += strings.Repeat("=", 8-pad)
	}
	key, err := base32.StdEncoding.DecodeString(cleaned)
	if err != nil {
		return "", err
	}
	if len(key) < 10 {
		return "", errors.New("TOTP secret key too short")
	}
	unixSec := t.UTC().Unix()
	if unixSec < 0 {
		return "", errors.New("invalid negative TOTP timestamp")
	}
	counter := uint64(unixSec / 30)
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], counter)

	mac := hmac.New(sha1.New, key)
	mac.Write(buf[:])
	sum := mac.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	codeInt := (uint32(sum[offset]&0x7f) << 24) |
		(uint32(sum[offset+1]) << 16) |
		(uint32(sum[offset+2]) << 8) |
		uint32(sum[offset+3])
	return fmt.Sprintf("%06d", codeInt%1_000_000), nil
}

// VerifyTOTPCodeStep verifies a 6-digit TOTP code across [-1, 0, +1] 30s steps in constant time
// and returns the matched 30-second counter step so callers can prevent code replay.
func VerifyTOTPCodeStep(base32Secret, code string, now time.Time) (int64, bool) {
	trimmed := strings.TrimSpace(code)
	if len(trimmed) != 6 || strings.TrimSpace(base32Secret) == "" {
		return 0, false
	}
	for _, delta := range []time.Duration{-30 * time.Second, 0, 30 * time.Second} {
		candidateTime := now.Add(delta)
		expected, err := GenerateTOTPCode(base32Secret, candidateTime)
		if err == nil && subtle.ConstantTimeCompare([]byte(trimmed), []byte(expected)) == 1 {
			return candidateTime.UTC().Unix() / 30, true
		}
	}
	return 0, false
}

// VerifyTOTPCode verifies a 6-digit TOTP code across [-1, 0, +1] 30s steps in constant time.
func VerifyTOTPCode(base32Secret, code string, now time.Time) bool {
	_, ok := VerifyTOTPCodeStep(base32Secret, code, now)
	return ok
}

// ProvisioningURI returns an authenticator-app compatible otpauth:// URI (Google Authenticator / 1Password / Authy).
func ProvisioningURI(issuer, email, secret string) string {
	return fmt.Sprintf("otpauth://totp/%s:%s?secret=%s&issuer=%s&algorithm=SHA1&digits=6&period=30",
		url.PathEscape(issuer), url.PathEscape(email), url.QueryEscape(secret), url.QueryEscape(issuer))
}
