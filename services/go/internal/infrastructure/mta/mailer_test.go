package mta

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net"
	"strings"
	"testing"

	"github.com/send-it/sendit-core/internal/infrastructure/crypto/dkim"
)

func startMockMXServer(t *testing.T) (string, <-chan string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen mock mx: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	received := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		rw := bufio.NewReadWriter(bufio.NewReader(conn), bufio.NewWriter(conn))
		write := func(s string) {
			_, _ = rw.WriteString(s + "\r\n")
			_ = rw.Flush()
		}
		write("220 mock-mx.example ESMTP ready")
		var dataBuf strings.Builder
		inData := false
		for {
			line, err := rw.ReadString('\n')
			if err != nil {
				return
			}
			if inData {
				if line == ".\r\n" || line == ".\n" {
					inData = false
					received <- dataBuf.String()
					write("250 2.0.0 OK accepted")
					continue
				}
				dataBuf.WriteString(line)
				continue
			}
			up := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(up, "EHLO"), strings.HasPrefix(up, "HELO"):
				write("250 mock-mx.example Hello")
			case strings.HasPrefix(up, "MAIL FROM:"):
				write("250 2.1.0 OK")
			case strings.HasPrefix(up, "RCPT TO:"):
				write("250 2.1.5 OK")
			case up == "DATA":
				inData = true
				write("354 Go ahead")
			case up == "QUIT":
				write("221 Bye")
				return
			}
		}
	}()

	return ln.Addr().String(), received
}

func TestDirectMXDriverDeliversDKIMSignedMIME(t *testing.T) {
	mockAddr, receivedCh := startMockMXServer(t)
	_, port, _ := net.SplitHostPort(mockAddr)

	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("gen rsa key: %v", err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(priv)})
	signer, err := dkim.LoadFromPEMBytes("mail.send-it.io", "s1", pemBytes)
	if err != nil {
		t.Fatalf("load signer: %v", err)
	}

	mailer := New(Config{
		Driver:       DriverDirectMX,
		Hostname:     "mta01.send-it.io",
		DirectMXPort: port,
		MXLookupFn: func(_ context.Context, _ string) ([]*net.MX, error) {
			return []*net.MX{{Host: "127.0.0.1.", Pref: 10}}, nil
		},
		DKIMSigner: signer,
	})

	res, err := mailer.Send(context.Background(), Message{
		From:      "Send-It <no-reply@mail.send-it.io>",
		To:        []string{"budi@example.id"},
		Subject:   "Direct MX Native Delivery Test",
		TextBody:  "OTP: 492810",
		HTMLBody:  "<p>OTP: <strong>492810</strong></p>",
		Stream:    "tx-default",
		TrustTier: "T2",
	})
	if err != nil {
		t.Fatalf("direct_mx send failed: %v", err)
	}
	if !res.DKIMSigned || res.Driver != DriverDirectMX {
		t.Fatalf("unexpected delivery result: %+v", res)
	}

	rawReceived := <-receivedCh
	if !strings.Contains(rawReceived, "DKIM-Signature: v=1; a=rsa-sha256;") {
		t.Fatalf("expected DKIM-Signature in delivered MIME, got:\n%s", rawReceived)
	}
	if !strings.Contains(rawReceived, "multipart/alternative") {
		t.Fatalf("expected multipart/alternative MIME when both HTML and text are provided")
	}
}

func TestKumoMTADriverDeliversToLocalSMTP(t *testing.T) {
	mockAddr, receivedCh := startMockMXServer(t)
	mailer := New(Config{
		Driver:       DriverKumoMTA,
		Hostname:     "mta01.send-it.io",
		KumoSMTPAddr: mockAddr,
	})

	res, err := mailer.Send(context.Background(), Message{
		From:      "no-reply@mail.send-it.io",
		To:        []string{"user@gmail.com"},
		Subject:   "KumoMTA Native Test",
		TextBody:  "Hello via KumoMTA",
		Stream:    "tx-default",
		TrustTier: "T2",
	})
	if err != nil {
		t.Fatalf("kumomta send failed: %v", err)
	}
	if res.Driver != DriverKumoMTA {
		t.Fatalf("expected kumomta driver, got %s", res.Driver)
	}
	raw := <-receivedCh
	if !strings.Contains(raw, "X-SendIt-Trust-Tier: T2") {
		t.Fatalf("expected X-SendIt-Trust-Tier header forwarded to KumoMTA")
	}
}
