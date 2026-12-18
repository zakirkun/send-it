package smtpapi

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"log/slog"
	"math/big"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/send-it/sendit-core/internal/application/usecase"
	"github.com/send-it/sendit-core/internal/infrastructure/guard"
	"github.com/send-it/sendit-core/internal/infrastructure/mta"
	"github.com/send-it/sendit-core/internal/modules/apikey"
)

type stubSMTPGuard struct {
	verdict guard.GuardVerdict
}

func (s *stubSMTPGuard) Evaluate(_ context.Context, _ guard.EvaluateRequest) (guard.GuardVerdict, error) {
	return s.verdict, nil
}
func (s *stubSMTPGuard) Health(_ context.Context) error                         { return nil }
func (s *stubSMTPGuard) AddSuppression(_ context.Context, _, _, _ string) error { return nil }
func (s *stubSMTPGuard) RemoveSuppression(_ context.Context, _, _ string) error { return nil }

func makeSelfSignedTLSConfig(t *testing.T) *tls.Config {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("gen ecdsa key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "smtp.send-it.io"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"smtp.send-it.io", "localhost"},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatalf("create cert: %v", err)
	}
	return &tls.Config{
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: priv}},
		MinVersion:   tls.VersionTLS12,
	}
}

func runSMTPSession(t *testing.T, verdict guard.GuardVerdict) string {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	submitUC := usecase.NewSMTPSubmissionUseCase(
		&stubSMTPGuard{verdict: verdict},
		mta.New(mta.Config{Driver: mta.DriverNoop}),
		logger,
	)
	srv := NewServer(apikey.NewFromEnv(), submitUC, nil, false, "smtp.send-it.io", logger)
	cConn, sConn := net.Pipe()
	go srv.HandleConn(sConn, false)
	defer cConn.Close()

	r := bufio.NewReader(cConn)
	readResp := func() string {
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatalf("read smtp resp: %v", err)
		}
		return line
	}
	send := func(cmd string) {
		_, _ = cConn.Write([]byte(cmd + "\r\n"))
	}

	_ = readResp()
	send("EHLO client.local")
	for {
		line := readResp()
		if strings.HasPrefix(line, "250 ") {
			break
		}
	}

	authToken := base64.StdEncoding.EncodeToString([]byte("\x00sendit\x00sk_test_dev_sendit_001"))
	send("AUTH PLAIN " + authToken)
	if resp := readResp(); !strings.HasPrefix(resp, "235") {
		t.Fatalf("expected 235 auth ok, got: %s", resp)
	}

	send("MAIL FROM:<no-reply@acme.co.id>")
	_ = readResp()
	send("RCPT TO:<budi@gmail.com>")
	_ = readResp()
	send("DATA")
	_ = readResp()
	send("Subject: OTP Code\r\nX-SendIt-Stream: tx-default\r\n\r\nYour code is 123456.\r\n.")
	finalResp := readResp()
	send("QUIT")
	return finalResp
}

func TestSMTPSubmissionAcceptsCleanMail(t *testing.T) {
	resp := runSMTPSession(t, guard.GuardVerdict{Verdict: "pass"})
	if !strings.HasPrefix(resp, "250 2.0.0 OK") {
		t.Fatalf("expected 250 OK, got: %s", resp)
	}
}

func TestSMTPSubmissionRejectsGuardBlockedMail(t *testing.T) {
	resp := runSMTPSession(t, guard.GuardVerdict{
		Verdict:      "block",
		TriggerLayer: "L4_ai_phish",
		AIPhishScore: 0.91,
	})
	if !strings.HasPrefix(resp, "550 5.7.1 Blocked") {
		t.Fatalf("expected 550 Blocked, got: %s", resp)
	}
}

func TestSMTPStartTLSUpgradeRequiredBeforeAuth(t *testing.T) {
	tlsCfg := makeSelfSignedTLSConfig(t)
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	submitUC := usecase.NewSMTPSubmissionUseCase(
		&stubSMTPGuard{verdict: guard.GuardVerdict{Verdict: "pass"}},
		mta.New(mta.Config{Driver: mta.DriverNoop}),
		logger,
	)
	srv := NewServer(apikey.NewFromEnv(), submitUC, tlsCfg, true, "smtp.send-it.io", logger)

	cConn, sConn := net.Pipe()
	go srv.HandleConn(sConn, false)
	defer cConn.Close()

	r := bufio.NewReader(cConn)
	send := func(w net.Conn, cmd string) { _, _ = w.Write([]byte(cmd + "\r\n")) }

	_, _ = r.ReadString('\n') // 220
	send(cConn, "EHLO client.local")
	sawStartTLS := false
	for {
		line, _ := r.ReadString('\n')
		if strings.Contains(line, "STARTTLS") {
			sawStartTLS = true
		}
		if strings.HasPrefix(line, "250 ") {
			break
		}
	}
	if !sawStartTLS {
		t.Fatalf("expected EHLO to advertise STARTTLS")
	}

	authToken := base64.StdEncoding.EncodeToString([]byte("\x00sendit\x00sk_test_dev_sendit_001"))
	send(cConn, "AUTH PLAIN "+authToken)
	resp, _ := r.ReadString('\n')
	if !strings.HasPrefix(resp, "530") {
		t.Fatalf("expected 530 Must issue STARTTLS first, got: %s", resp)
	}

	send(cConn, "STARTTLS")
	resp, _ = r.ReadString('\n')
	if !strings.HasPrefix(resp, "220") {
		t.Fatalf("expected 220 Ready to start TLS, got: %s", resp)
	}
	tlsClient := tls.Client(cConn, &tls.Config{InsecureSkipVerify: true})
	if err := tlsClient.Handshake(); err != nil {
		t.Fatalf("client STARTTLS handshake failed: %v", err)
	}

	tr := bufio.NewReader(tlsClient)
	send(tlsClient, "EHLO client.local")
	for {
		line, _ := tr.ReadString('\n')
		if strings.HasPrefix(line, "250 ") {
			break
		}
	}
	send(tlsClient, "AUTH PLAIN "+authToken)
	resp, _ = tr.ReadString('\n')
	if !strings.HasPrefix(resp, "235") {
		t.Fatalf("expected 235 after STARTTLS, got: %s", resp)
	}
	send(tlsClient, "QUIT")
}

func TestSMTPSmugglingBareLFRejectedAndESMTPParamsSupported(t *testing.T) {
	// S2-02: Bare ".\n" MUST NOT terminate DATA (only strict ".\r\n" terminates DATA).
	raw, err := readSMTPData(bufio.NewReader(strings.NewReader("Subject: Smuggle Test\r\n\r\nline1\r\n.\nsmuggled_cmd\r\n.\r\n")), maxSMTPDataBytes)
	if err != nil {
		t.Fatalf("unexpected readSMTPData error: %v", err)
	}
	if !strings.Contains(raw, "smuggled_cmd") {
		t.Fatalf("S2-02 REGRESSION: bare '.\\n' prematurely terminated SMTP DATA: %q", raw)
	}

	// S2-03: RFC 5321 ESMTP parameters after path must be parsed cleanly.
	addr, err := parseSMTPPath("<sender@acme.co.id> SIZE=4096 BODY=8BITMIME")
	if err != nil || addr != "sender@acme.co.id" {
		t.Fatalf("S2-03 REGRESSION: parseSMTPPath failed on ESMTP params: addr=%q err=%v", addr, err)
	}

	// S2-04: Quarantine without store MUST NOT return 250 OK silently (must return 451 tempfail).
	resp := runSMTPSession(t, guard.GuardVerdict{Verdict: "quarantine", TriggerLayer: "L4_ai_phish"})
	if !strings.HasPrefix(resp, "451") {
		t.Fatalf("S2-04 REGRESSION: quarantine without store returned %q instead of 451", resp)
	}
}
