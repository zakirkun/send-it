package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/mail"
	"os"
	"strings"
	"time"

	"github.com/send-it/sendit-core/internal/auth"
	"github.com/send-it/sendit-core/internal/guardclient"
	"github.com/send-it/sendit-core/internal/relay"
	"github.com/send-it/sendit-core/internal/store"
)

// SMTPServer implements an RFC 5321/3207 submission server with native STARTTLS (587/2525),
// Implicit TLS (465), AUTH PLAIN, Send-It Guard evaluation, and 3-driver Native Linux mail relay.
type SMTPServer struct {
	auth       *auth.Store
	guard      guardclient.Evaluator
	mailer     *relay.Mailer
	tlsConfig  *tls.Config
	requireTLS bool
	hostname   string
	logger     *slog.Logger
}

func NewSMTPServer(
	authStore *auth.Store,
	guard guardclient.Evaluator,
	mailer *relay.Mailer,
	tlsCfg *tls.Config,
	requireTLS bool,
	logger *slog.Logger,
) *SMTPServer {
	if mailer == nil {
		mailer = relay.New(relay.Config{Driver: relay.DriverNoop})
	}
	hostname := strings.TrimSpace(os.Getenv("MAIL_HOSTNAME"))
	if hostname == "" {
		hostname = "smtp.send-it.io"
	}
	return &SMTPServer{
		auth:       authStore,
		guard:      guard,
		mailer:     mailer,
		tlsConfig:  tlsCfg,
		requireTLS: requireTLS,
		hostname:   hostname,
		logger:     logger,
	}
}

func (s *SMTPServer) HandleConn(conn net.Conn, isTLS bool) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Minute))

	activeConn := conn
	rw := bufio.NewReadWriter(bufio.NewReader(activeConn), bufio.NewWriter(activeConn))
	writeLine := func(line string) {
		_, _ = rw.WriteString(line + "\r\n")
		_ = rw.Flush()
	}

	writeLine(fmt.Sprintf("220 %s ESMTP Send-It Native Linux Submission Relay ready", s.hostname))

	var (
		principal     auth.Principal
		authenticated bool
		mailFrom      string
		rcptTo        []string
	)

	for {
		line, err := rw.ReadString('\n')
		if err != nil {
			return
		}
		trimmed := strings.TrimRight(line, "\r\n")
		upper := strings.ToUpper(trimmed)

		switch {
		case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
			writeLine(fmt.Sprintf("250-%s Hello", s.hostname))
			writeLine("250-SIZE 26214400")
			if s.tlsConfig != nil && !isTLS {
				writeLine("250-STARTTLS")
			}
			if isTLS || !s.requireTLS {
				writeLine("250 AUTH PLAIN")
			} else {
				writeLine("250 8BITMIME")
			}

		case upper == "STARTTLS":
			if isTLS {
				writeLine("503 5.5.1 TLS already active")
				continue
			}
			if s.tlsConfig == nil {
				writeLine("454 4.7.0 TLS not configured on server")
				continue
			}
			writeLine("220 2.0.0 Ready to start TLS")
			tlsConn := tls.Server(activeConn, s.tlsConfig)
			if err := tlsConn.Handshake(); err != nil {
				s.logger.Warn("STARTTLS handshake failed", "error", err)
				return
			}
			activeConn = tlsConn
			rw = bufio.NewReadWriter(bufio.NewReader(activeConn), bufio.NewWriter(activeConn))
			isTLS = true
			// RFC 3207 §4.2: reset state after TLS upgrade
			authenticated = false
			mailFrom = ""
			rcptTo = nil

		case strings.HasPrefix(upper, "AUTH PLAIN "):
			if s.requireTLS && !isTLS {
				writeLine("530 5.7.0 Must issue a STARTTLS command first")
				continue
			}
			b64 := strings.TrimSpace(trimmed[len("AUTH PLAIN "):])
			p, ok := s.verifyAuthPlain(b64)
			if !ok {
				writeLine("535 5.7.8 Authentication credentials invalid")
				continue
			}
			principal = p
			authenticated = true
			writeLine("235 2.7.0 Authentication successful")

		case strings.HasPrefix(upper, "MAIL FROM:"):
			if !authenticated {
				writeLine("530 5.7.0 Authentication required")
				continue
			}
			mailFrom = strings.Trim(strings.TrimSpace(trimmed[len("MAIL FROM:"):]), "<>")
			rcptTo = nil
			writeLine("250 2.1.0 Originator OK")

		case strings.HasPrefix(upper, "RCPT TO:"):
			if !authenticated || mailFrom == "" {
				writeLine("503 5.5.1 Bad sequence of commands")
				continue
			}
			addr := strings.Trim(strings.TrimSpace(trimmed[len("RCPT TO:"):]), "<>")
			rcptTo = append(rcptTo, addr)
			writeLine("250 2.1.5 Recipient OK")

		case upper == "DATA":
			if !authenticated || mailFrom == "" || len(rcptTo) == 0 {
				writeLine("503 5.5.1 Bad sequence of commands")
				continue
			}
			writeLine("354 End data with <CR><LF>.<CR><LF>")
			rawData, readErr := readSMTPData(rw.Reader)
			if readErr != nil {
				writeLine("451 4.3.0 Error reading message data")
				return
			}

			code, msg := s.processMessage(principal, mailFrom, rcptTo, rawData)
			writeLine(fmt.Sprintf("%d %s", code, msg))
			mailFrom = ""
			rcptTo = nil

		case upper == "RSET":
			mailFrom = ""
			rcptTo = nil
			writeLine("250 2.0.0 Reset OK")

		case upper == "NOOP":
			writeLine("250 2.0.0 OK")

		case upper == "QUIT":
			writeLine("221 2.0.0 Bye")
			return

		default:
			writeLine("502 5.5.1 Command not implemented")
		}
	}
}

func (s *SMTPServer) verifyAuthPlain(b64 string) (auth.Principal, bool) {
	decoded, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return auth.Principal{}, false
	}
	parts := strings.Split(string(decoded), "\x00")
	if len(parts) != 3 {
		return auth.Principal{}, false
	}
	return s.auth.VerifyKey(parts[2])
}

func (s *SMTPServer) processMessage(principal auth.Principal, mailFrom string, rcptTo []string, rawData string) (int, string) {
	parsed, err := mail.ReadMessage(strings.NewReader(rawData))
	subject := "(no subject)"
	bodyText := rawData
	headers := make(map[string]string)
	stream := "tx-default"
	guardMode := ""

	if err == nil {
		if subj := parsed.Header.Get("Subject"); subj != "" {
			subject = subj
		}
		if st := parsed.Header.Get("X-SendIt-Stream"); st != "" {
			stream = st
		}
		guardMode = parsed.Header.Get("X-SendIt-Guard-Mode")
		for k, vals := range parsed.Header {
			if len(vals) > 0 {
				headers[k] = vals[0]
			}
		}
		if b, readErr := io.ReadAll(io.LimitReader(parsed.Body, 2<<20)); readErr == nil {
			bodyText = string(b)
		}
	}

	streamType := "transactional"
	if strings.HasPrefix(strings.ToLower(stream), "mkt") {
		streamType = "broadcast"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	verdict, evalErr := s.guard.Evaluate(ctx, guardclient.EvaluateRequest{
		WorkspaceID: principal.WorkspaceID,
		TrustTier:   principal.TrustTier,
		StreamType:  streamType,
		GuardMode:   guardMode,
		From:        mailFrom,
		To:          rcptTo,
		Subject:     subject,
		Text:        bodyText,
		Headers:     headers,
		DryRun:      false,
	})
	if evalErr != nil {
		return 451, "4.3.0 Send-It Guard temporarily unavailable, please retry"
	}

	if verdict.Verdict == "block" {
		return 550, fmt.Sprintf("5.7.1 Blocked by Send-It Guard (layer=%s, spam=%.1f, ai=%.2f)",
			verdict.TriggerLayer, verdict.SpamScore, verdict.AIPhishScore)
	}

	msgID := store.NewMessageID()
	if verdict.Verdict == "pass" && s.mailer.Driver() != relay.DriverNoop {
		go func() {
			sendCtx, sendCancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer sendCancel()
			if _, sendErr := s.mailer.Send(sendCtx, relay.Message{
				From:      mailFrom,
				To:        rcptTo,
				Subject:   subject,
				TextBody:  bodyText,
				Stream:    stream,
				TrustTier: principal.TrustTier,
				Headers:   headers,
			}); sendErr != nil {
				s.logger.Warn("smtp-ingress native delivery failed", "message_id", msgID, "driver", s.mailer.Driver(), "error", sendErr)
			}
		}()
	}

	return 250, fmt.Sprintf("2.0.0 OK queued as %s (guard=%s, driver=%s)", msgID, verdict.Verdict, s.mailer.Driver())
}

func readSMTPData(r *bufio.Reader) (string, error) {
	var b strings.Builder
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return "", err
		}
		if line == ".\r\n" || line == ".\n" {
			break
		}
		if strings.HasPrefix(line, "..") {
			line = line[1:]
		}
		b.WriteString(line)
	}
	return b.String(), nil
}

func loadTLSConfig() (*tls.Config, error) {
	certFile := strings.TrimSpace(os.Getenv("SMTP_TLS_CERT"))
	keyFile := strings.TrimSpace(os.Getenv("SMTP_TLS_KEY"))
	if certFile == "" || keyFile == "" {
		return nil, nil
	}
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, err
	}
	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
	}, nil
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	addr := os.Getenv("SMTP_INGRESS_ADDR")
	if addr == "" {
		addr = ":2525"
	}
	tlsAddr := strings.TrimSpace(os.Getenv("SMTP_TLS_ADDR")) // e.g. ":465" on Linux production
	guardURL := os.Getenv("GUARD_ENGINE_URL")
	if guardURL == "" {
		guardURL = "http://localhost:8081"
	}

	mailer, err := relay.NewFromEnv()
	if err != nil {
		logger.Error("failed to initialize native linux mail driver", "error", err)
		os.Exit(1)
	}

	tlsCfg, err := loadTLSConfig()
	if err != nil {
		logger.Error("failed to load SMTP TLS cert/key", "error", err)
		os.Exit(1)
	}
	requireTLS := strings.EqualFold(os.Getenv("SMTP_REQUIRE_TLS"), "true") && tlsCfg != nil

	srv := NewSMTPServer(auth.NewFromEnv(), guardclient.NewHTTPClient(guardURL), mailer, tlsCfg, requireTLS, logger)

	// Optional Implicit TLS (SMTPS :465) listener on Linux
	if tlsAddr != "" && tlsCfg != nil {
		go func() {
			tlsLn, lnErr := tls.Listen("tcp", tlsAddr, tlsCfg)
			if lnErr != nil {
				logger.Error("failed to bind implicit TLS SMTP port", "addr", tlsAddr, "error", lnErr)
				return
			}
			logger.Info("Send-It Go smtp-ingress Implicit TLS (SMTPS) listening", "addr", tlsAddr)
			for {
				c, accErr := tlsLn.Accept()
				if accErr != nil {
					continue
				}
				go srv.HandleConn(c, true)
			}
		}()
	}

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		logger.Error("failed to listen on SMTP address", "addr", addr, "error", err)
		os.Exit(1)
	}
	logger.Info("Send-It Go smtp-ingress listening",
		"addr", addr,
		"guard_url", guardURL,
		"mail_driver", mailer.Driver(),
		"starttls_enabled", tlsCfg != nil,
		"require_tls", requireTLS,
	)

	for {
		conn, acceptErr := ln.Accept()
		if acceptErr != nil {
			continue
		}
		go srv.HandleConn(conn, false)
	}
}
