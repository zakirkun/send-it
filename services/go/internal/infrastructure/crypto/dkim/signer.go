package dkim

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// Signer signs raw RFC 5322 email messages using RFC 6376 RSA-SHA256 (relaxed/relaxed).
type Signer struct {
	Domain     string
	Selector   string
	PrivateKey *rsa.PrivateKey
}

// LoadFromPEMFile loads a PKCS#1 or PKCS#8 RSA private key from a PEM file on Linux (e.g. /etc/send-it/dkim/s1.key).
func LoadFromPEMFile(domain, selector, keyPath string) (*Signer, error) {
	if strings.TrimSpace(keyPath) == "" {
		return nil, nil
	}
	pemBytes, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, fmt.Errorf("read dkim key %s: %w", keyPath, err)
	}
	return LoadFromPEMBytes(domain, selector, pemBytes)
}

func LoadFromPEMBytes(domain, selector string, pemBytes []byte) (*Signer, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, errors.New("invalid PEM block for DKIM private key")
	}

	var priv *rsa.PrivateKey
	if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		priv = k
	} else if pkcs8, err8 := x509.ParsePKCS8PrivateKey(block.Bytes); err8 == nil {
		var ok bool
		priv, ok = pkcs8.(*rsa.PrivateKey)
		if !ok {
			return nil, errors.New("PKCS8 key is not an RSA private key")
		}
	} else {
		return nil, fmt.Errorf("parse rsa private key failed: %w", err)
	}

	if priv.N.BitLen() < 2048 {
		return nil, fmt.Errorf("DKIM key must be >= 2048 bits (got %d bits)", priv.N.BitLen())
	}
	if strings.TrimSpace(domain) == "" || strings.TrimSpace(selector) == "" {
		return nil, errors.New("DKIM domain and selector are required")
	}
	return &Signer{
		Domain:     strings.ToLower(strings.TrimSpace(domain)),
		Selector:   strings.TrimSpace(selector),
		PrivateKey: priv,
	}, nil
}

// Sign prepends a valid RFC 6376 DKIM-Signature header to a raw CRLF-delimited RFC 5322 message.
func (s *Signer) Sign(rawMessage []byte) ([]byte, error) {
	if s == nil || s.PrivateKey == nil {
		return rawMessage, nil
	}
	msgStr := normalizeCRLF(string(rawMessage))
	headerBlock, body := splitHeaderBody(msgStr)

	// 1. Body Hash (bh) with relaxed body canonicalization
	canonBody := canonicalizeBodyRelaxed(body)
	bhSum := sha256.Sum256([]byte(canonBody))
	bh := base64.StdEncoding.EncodeToString(bhSum[:])

	// 2. Collect signable headers in order of appearance
	headers := parseHeaders(headerBlock)
	want := map[string]bool{
		"from":         true,
		"to":           true,
		"subject":      true,
		"date":         true,
		"message-id":   true,
		"mime-version": true,
		"content-type": true,
	}

	var signedNames []string
	var canonHeaders strings.Builder
	for _, h := range headers {
		lowerName := strings.ToLower(h.name)
		if want[lowerName] {
			signedNames = append(signedNames, lowerName)
			canonHeaders.WriteString(canonicalizeHeaderRelaxed(h.name, h.value))
			canonHeaders.WriteString("\r\n")
		}
	}

	now := time.Now().UTC().Unix()
	dkimHeaderPrefix := fmt.Sprintf(
		"DKIM-Signature: v=1; a=rsa-sha256; c=relaxed/relaxed; d=%s; s=%s; t=%d; h=%s; bh=%s; b=",
		s.Domain,
		s.Selector,
		now,
		strings.Join(signedNames, ":"),
		bh,
	)

	// RFC 6376 §3.7: hash canonicalized signed headers + canonicalized DKIM-Signature header without trailing CRLF
	canonHeaders.WriteString(canonicalizeHeaderRelaxed("DKIM-Signature", strings.TrimPrefix(dkimHeaderPrefix, "DKIM-Signature:")))

	digest := sha256.Sum256([]byte(canonHeaders.String()))
	sigBytes, err := rsa.SignPKCS1v15(rand.Reader, s.PrivateKey, crypto.SHA256, digest[:])
	if err != nil {
		return nil, fmt.Errorf("sign dkim digest: %w", err)
	}
	sigB64 := base64.StdEncoding.EncodeToString(sigBytes)

	fullMessage := dkimHeaderPrefix + sigB64 + "\r\n" + msgStr
	return []byte(fullMessage), nil
}

type rawHeader struct {
	name  string
	value string
}

func normalizeCRLF(in string) string {
	s := strings.ReplaceAll(in, "\r\n", "\n")
	return strings.ReplaceAll(s, "\n", "\r\n")
}

func splitHeaderBody(msg string) (string, string) {
	if idx := strings.Index(msg, "\r\n\r\n"); idx >= 0 {
		return msg[:idx], msg[idx+4:]
	}
	return msg, ""
}

func parseHeaders(headerBlock string) []rawHeader {
	lines := strings.Split(headerBlock, "\r\n")
	var out []rawHeader
	for _, line := range lines {
		if line == "" {
			continue
		}
		if (line[0] == ' ' || line[0] == '\t') && len(out) > 0 {
			out[len(out)-1].value += "\r\n" + line
			continue
		}
		if colon := strings.IndexByte(line, ':'); colon > 0 {
			out = append(out, rawHeader{
				name:  strings.TrimSpace(line[:colon]),
				value: line[colon+1:],
			})
		}
	}
	return out
}

func canonicalizeHeaderRelaxed(name, value string) string {
	unfolded := strings.ReplaceAll(value, "\r\n", " ")
	fields := strings.Fields(unfolded)
	return strings.ToLower(strings.TrimSpace(name)) + ":" + strings.Join(fields, " ")
}

func canonicalizeBodyRelaxed(body string) string {
	if body == "" {
		return "\r\n"
	}
	lines := strings.Split(body, "\r\n")
	// Strip trailing empty lines per RFC 6376 §3.4.4
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return "\r\n"
	}
	var b strings.Builder
	for _, line := range lines {
		trimmedRight := strings.TrimRight(line, " \t")
		var collapsed strings.Builder
		inWSP := false
		for i := 0; i < len(trimmedRight); i++ {
			ch := trimmedRight[i]
			if ch == ' ' || ch == '\t' {
				if !inWSP {
					collapsed.WriteByte(' ')
					inWSP = true
				}
			} else {
				collapsed.WriteByte(ch)
				inWSP = false
			}
		}
		b.WriteString(collapsed.String())
		b.WriteString("\r\n")
	}
	return b.String()
}
