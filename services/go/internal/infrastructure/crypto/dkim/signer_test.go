package dkim

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"strings"
	"testing"
)

func TestDKIMSignAndVerify2048Bit(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(priv),
	})

	signer, err := LoadFromPEMBytes("mail.send-it.io", "s1", pemBytes)
	if err != nil {
		t.Fatalf("load signer: %v", err)
	}

	raw := []byte("From: Send-It <no-reply@mail.send-it.io>\r\n" +
		"To: budi@gmail.com\r\n" +
		"Subject: Native Linux DKIM Test\r\n" +
		"Date: Thu, 17 Dec 2026 07:59:00 +0000\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=utf-8\r\n\r\n" +
		"Your OTP code is 492810.\r\n")

	signed, err := signer.Sign(raw)
	if err != nil {
		t.Fatalf("sign message: %v", err)
	}

	signedStr := string(signed)
	if !strings.HasPrefix(signedStr, "DKIM-Signature: v=1; a=rsa-sha256; c=relaxed/relaxed; d=mail.send-it.io; s=s1;") {
		t.Fatalf("unexpected DKIM header: %s", signedStr)
	}

	// Extract b=<signature> and cryptographically verify using public key
	firstLineEnd := strings.Index(signedStr, "\r\n")
	dkimLine := signedStr[:firstLineEnd]
	bIdx := strings.Index(dkimLine, "; b=")
	if bIdx < 0 {
		t.Fatalf("missing b= tag in DKIM-Signature")
	}
	sigB64 := dkimLine[bIdx+4:]
	sigBytes, err := base64.StdEncoding.DecodeString(sigB64)
	if err != nil {
		t.Fatalf("decode signature b64: %v", err)
	}

	// Recompute canonicalized header input
	origHeaders := parseHeaders(strings.Split(string(raw), "\r\n\r\n")[0])
	var verifyBuf strings.Builder
	for _, h := range origHeaders {
		verifyBuf.WriteString(canonicalizeHeaderRelaxed(h.name, h.value))
		verifyBuf.WriteString("\r\n")
	}
	dkimPrefixVal := strings.TrimPrefix(dkimLine[:bIdx+4], "DKIM-Signature:")
	verifyBuf.WriteString(canonicalizeHeaderRelaxed("DKIM-Signature", dkimPrefixVal))

	digest := sha256.Sum256([]byte(verifyBuf.String()))
	if err := rsa.VerifyPKCS1v15(&priv.PublicKey, crypto.SHA256, digest[:], sigBytes); err != nil {
		t.Fatalf("DKIM RSA-SHA256 verification failed: %v", err)
	}
}
