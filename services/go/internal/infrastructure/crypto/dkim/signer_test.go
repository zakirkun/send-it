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
	if !strings.HasPrefix(signedStr, "DKIM-Signature: v=1; a=rsa-sha256; c=relaxed/relaxed;") {
		t.Fatalf("unexpected DKIM header: %s", signedStr)
	}

	// Parse folded DKIM-Signature header & verify both bh= and cryptographic b= signature
	signedHeaderBlock, signedBody := splitHeaderBody(signedStr)
	signedHeaders := parseHeaders(signedHeaderBlock)
	if len(signedHeaders) == 0 || !strings.EqualFold(signedHeaders[0].name, "DKIM-Signature") {
		t.Fatalf("expected DKIM-Signature as first header")
	}
	dkimVal := signedHeaders[0].value
	bIdx := strings.Index(dkimVal, "b=")
	if bIdx < 0 {
		t.Fatalf("missing b= tag in DKIM-Signature")
	}
	// Strip FWS inside b= tag value
	sigB64 := strings.NewReplacer("\r", "", "\n", "", "\t", "", " ", "").Replace(dkimVal[bIdx+2:])
	sigBytes, err := base64.StdEncoding.DecodeString(sigB64)
	if err != nil {
		t.Fatalf("decode signature b64: %v", err)
	}

	// Verify bh= matches relaxed body SHA-256
	expectedBHBytes := sha256.Sum256([]byte(canonicalizeBodyRelaxed(signedBody)))
	expectedBH := base64.StdEncoding.EncodeToString(expectedBHBytes[:])
	if !strings.Contains(dkimVal, "bh="+expectedBH) {
		t.Fatalf("bh= mismatch: expected %s in %s", expectedBH, dkimVal)
	}

	// Verify all folded DKIM lines stay well under RFC 5322 998-char limit
	for _, line := range strings.Split(signedHeaderBlock, "\r\n") {
		if len(line) > 256 {
			t.Fatalf("expected folded header line, got length %d: %s", len(line), line)
		}
	}

	// Recompute canonicalized header input bottom-to-top per RFC 6376 §5.4.2
	origHeaders := parseHeaders(strings.Split(string(raw), "\r\n\r\n")[0])
	var verifyBuf strings.Builder
	for i := len(origHeaders) - 1; i >= 0; i-- {
		h := origHeaders[i]
		verifyBuf.WriteString(canonicalizeHeaderRelaxed(h.name, h.value))
		verifyBuf.WriteString("\r\n")
	}
	verifyBuf.WriteString(canonicalizeHeaderRelaxed("DKIM-Signature", dkimVal[:bIdx+2]))

	digest := sha256.Sum256([]byte(verifyBuf.String()))
	if err := rsa.VerifyPKCS1v15(&priv.PublicKey, crypto.SHA256, digest[:], sigBytes); err != nil {
		t.Fatalf("DKIM RSA-SHA256 verification failed: %v", err)
	}
}

func TestDKIMRFC6376EmptyBodyAndUnicodeWhitespace(t *testing.T) {
	// RFC 6376 §3.4.4: SHA-256 of empty body is SHA-256("") = 47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU=
	if got := canonicalizeBodyRelaxed(""); got != "" {
		t.Fatalf("expected empty canonical body, got %q", got)
	}
	if got := canonicalizeBodyRelaxed("\r\n\r\n"); got != "" {
		t.Fatalf("expected empty canonical body for blank lines, got %q", got)
	}
	sum := sha256.Sum256([]byte(canonicalizeBodyRelaxed("")))
	if got := base64.StdEncoding.EncodeToString(sum[:]); got != "47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU=" {
		t.Fatalf("unexpected empty body hash: %s", got)
	}

	// Unicode NBSP (U+00A0) must NOT be collapsed to ASCII space in relaxed header canonicalization.
	nbsp := "\u00a0"
	got := canonicalizeHeaderRelaxed("Subject", "  Hello\t  World"+nbsp+"ID  ")
	want := "subject:Hello World" + nbsp + "ID"
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}

	var nilSigner *Signer
	if _, err := nilSigner.Sign([]byte("From: a@b.com\r\n\r\nhi")); err == nil {
		t.Fatalf("expected nil signer to return an error")
	}
}
