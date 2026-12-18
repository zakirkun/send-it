package smtpapi

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"time"

	"github.com/send-it/sendit-core/internal/application/dto"
	"github.com/send-it/sendit-core/internal/application/usecase"
	"github.com/send-it/sendit-core/internal/modules/apikey"
)

// Server implements an RFC 5321/3207 SMTP submission delivery interface with STARTTLS,
// Implicit TLS, AUTH PLAIN verification, and Clean Architecture use-case delegation.
type Server struct {
	apiKeys    *apikey.Store
	submitMail *usecase.SMTPSubmissionUseCase
	tlsConfig  *tls.Config
	requireTLS bool
	hostname   string
	logger     *slog.Logger
}

func NewServer(
	apiKeys *apikey.Store,
	submitMail *usecase.SMTPSubmissionUseCase,
	tlsCfg *tls.Config,
	requireTLS bool,
	hostname string,
	logger *slog.Logger,
) *Server {
	if strings.TrimSpace(hostname) == "" {
		hostname = "smtp.send-it.io"
	}
	return &Server{
		apiKeys:    apiKeys,
		submitMail: submitMail,
		tlsConfig:  tlsCfg,
		requireTLS: requireTLS,
		hostname:   hostname,
		logger:     logger,
	}
}

func (s *Server) HandleConn(conn net.Conn, isTLS bool) {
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
		principal     apikey.Principal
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

			result := s.submitMail.Execute(context.Background(), dto.SMTPSubmissionRequest{
				WorkspaceID: principal.WorkspaceID,
				TrustTier:   principal.TrustTier,
				MailFrom:    mailFrom,
				Recipients:  rcptTo,
				RawData:     rawData,
			})
			writeLine(fmt.Sprintf("%d %s", result.SMTPCode, result.SMTPMessage))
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

func (s *Server) verifyAuthPlain(b64 string) (apikey.Principal, bool) {
	decoded, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return apikey.Principal{}, false
	}
	parts := strings.Split(string(decoded), "\x00")
	if len(parts) != 3 {
		return apikey.Principal{}, false
	}
	return s.apiKeys.VerifyKey(parts[2])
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
