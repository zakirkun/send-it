package smtpapi

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/mail"
	"strings"
	"time"

	"github.com/send-it/sendit-core/internal/application/dto"
	"github.com/send-it/sendit-core/internal/application/usecase"
	"github.com/send-it/sendit-core/internal/modules/apikey"
)

const (
	maxSMTPCommandLineBytes = 4096
	maxSMTPDataBytes        = 25 << 20 // 25 MiB (matches advertised 250-SIZE 26214400)
	maxSMTPRecipients       = 100
	maxFailedAuthAttempts   = 5
	smtpIdleTimeout         = 2 * time.Minute
)

var (
	errLineTooLong    = errors.New("smtp line exceeds maximum length")
	errMessageTooBig  = errors.New("smtp message exceeds maximum size")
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
	if logger == nil {
		logger = slog.Default()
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
	activeConn := conn
	defer func() { _ = activeConn.Close() }()

	remoteIP := ""
	if conn.RemoteAddr() != nil {
		if host, _, err := net.SplitHostPort(conn.RemoteAddr().String()); err == nil {
			remoteIP = host
		} else {
			remoteIP = conn.RemoteAddr().String()
		}
	}

	rw := bufio.NewReadWriter(bufio.NewReaderSize(activeConn, 8192), bufio.NewWriter(activeConn))
	writeLine := func(line string) {
		safe := strings.NewReplacer("\r", "", "\n", " ").Replace(line)
		_, _ = rw.WriteString(safe + "\r\n")
		_ = rw.Flush()
	}

	_ = activeConn.SetDeadline(time.Now().Add(smtpIdleTimeout))
	writeLine(fmt.Sprintf("220 %s ESMTP Send-It Native Linux Submission Relay ready", s.hostname))

	var (
		principal     apikey.Principal
		authenticated bool
		heloSeen      bool
		failedAuths   int
		mailFrom      string
		rcptTo        []string
	)

	for {
		_ = activeConn.SetDeadline(time.Now().Add(smtpIdleTimeout))
		line, err := readBoundedLine(rw.Reader, maxSMTPCommandLineBytes)
		if err != nil {
			if errors.Is(err, errLineTooLong) {
				writeLine("500 5.5.2 Command line too long")
				return
			}
			return
		}
		trimmed := strings.TrimRight(line, "\r\n")
		upper := strings.ToUpper(trimmed)

		switch {
		case strings.HasPrefix(upper, "EHLO"):
			heloSeen = true
			writeLine(fmt.Sprintf("250-%s Hello", s.hostname))
			writeLine("250-SIZE 26214400")
			if s.tlsConfig != nil && !isTLS {
				writeLine("250-STARTTLS")
			}
			if isTLS || !s.requireTLS {
				writeLine("250 AUTH PLAIN LOGIN")
			} else {
				writeLine("250 8BITMIME")
			}

		case strings.HasPrefix(upper, "HELO"):
			heloSeen = true
			writeLine(fmt.Sprintf("250 %s Hello", s.hostname))

		case upper == "STARTTLS":
			if isTLS {
				writeLine("503 5.5.1 TLS already active")
				continue
			}
			if s.tlsConfig == nil {
				writeLine("454 4.7.0 TLS not configured on server")
				continue
			}
			// RFC 3207 / STARTTLS injection defense: reject buffered plaintext bytes pipelined after STARTTLS.
			if rw.Reader.Buffered() > 0 {
				writeLine("501 5.5.4 Cannot pipeline commands with STARTTLS")
				return
			}
			writeLine("220 2.0.0 Ready to start TLS")
			tlsConn := tls.Server(activeConn, s.tlsConfig)
			if err := tlsConn.Handshake(); err != nil {
				s.logger.Warn("STARTTLS handshake failed", "error", err)
				return
			}
			activeConn = tlsConn
			rw = bufio.NewReadWriter(bufio.NewReaderSize(activeConn, 8192), bufio.NewWriter(activeConn))
			isTLS = true
			// RFC 3207 §4.2: reset session state completely after TLS upgrade
			heloSeen = false
			authenticated = false
			mailFrom = ""
			rcptTo = nil

		case upper == "AUTH PLAIN" || strings.HasPrefix(upper, "AUTH PLAIN "):
			if s.requireTLS && !isTLS {
				writeLine("530 5.7.0 Must issue a STARTTLS command first")
				continue
			}
			var b64 string
			if upper == "AUTH PLAIN" {
				writeLine("334 ")
				_ = activeConn.SetDeadline(time.Now().Add(smtpIdleTimeout))
				respLine, rErr := readBoundedLine(rw.Reader, maxSMTPCommandLineBytes)
				if rErr != nil {
					return
				}
				b64 = strings.TrimSpace(respLine)
			} else {
				b64 = strings.TrimSpace(trimmed[len("AUTH PLAIN "):])
			}
			p, ok := s.verifyAuthPlain(b64, remoteIP)
			if !ok {
				failedAuths++
				writeLine("535 5.7.8 Authentication credentials invalid")
				if failedAuths >= maxFailedAuthAttempts {
					writeLine("421 4.7.0 Too many authentication failures")
					return
				}
				continue
			}
			failedAuths = 0
			principal = p
			authenticated = true
			writeLine("235 2.7.0 Authentication successful")

		case upper == "AUTH LOGIN" || strings.HasPrefix(upper, "AUTH LOGIN "):
			if s.requireTLS && !isTLS {
				writeLine("530 5.7.0 Must issue a STARTTLS command first")
				continue
			}
			// Step 1: Username prompt (ignored or optional if supplied inline)
			if upper == "AUTH LOGIN" {
				writeLine("334 VXNlcm5hbWU6")
				_ = activeConn.SetDeadline(time.Now().Add(smtpIdleTimeout))
				if _, rErr := readBoundedLine(rw.Reader, maxSMTPCommandLineBytes); rErr != nil {
					return
				}
			}
			// Step 2: Password prompt (Send-It API/SMTP key)
			writeLine("334 UGFzc3dvcmQ6")
			_ = activeConn.SetDeadline(time.Now().Add(smtpIdleTimeout))
			passLine, rErr := readBoundedLine(rw.Reader, maxSMTPCommandLineBytes)
			if rErr != nil {
				return
			}
			decodedPass, decErr := base64.StdEncoding.DecodeString(strings.TrimSpace(passLine))
			if decErr != nil {
				failedAuths++
				writeLine("535 5.7.8 Authentication credentials invalid")
				if failedAuths >= maxFailedAuthAttempts {
					writeLine("421 4.7.0 Too many authentication failures")
					return
				}
				continue
			}
			p, ok := s.verifySecret(string(decodedPass), remoteIP)
			if !ok {
				failedAuths++
				writeLine("535 5.7.8 Authentication credentials invalid")
				if failedAuths >= maxFailedAuthAttempts {
					writeLine("421 4.7.0 Too many authentication failures")
					return
				}
				continue
			}
			failedAuths = 0
			principal = p
			authenticated = true
			writeLine("235 2.7.0 Authentication successful")

		case strings.HasPrefix(upper, "MAIL FROM:"):
			if !heloSeen {
				writeLine("503 5.5.1 Send EHLO/HELO first")
				continue
			}
			if !authenticated {
				writeLine("530 5.7.0 Authentication required")
				continue
			}
			addr, pErr := parseSMTPPath(trimmed[len("MAIL FROM:"):])
			if pErr != nil {
				writeLine("501 5.1.7 Invalid sender syntax")
				continue
			}
			mailFrom = addr
			rcptTo = nil
			writeLine("250 2.1.0 Originator OK")

		case strings.HasPrefix(upper, "RCPT TO:"):
			if !authenticated || mailFrom == "" {
				writeLine("503 5.5.1 Bad sequence of commands")
				continue
			}
			if len(rcptTo) >= maxSMTPRecipients {
				writeLine("452 4.5.3 Too many recipients")
				continue
			}
			addr, pErr := parseSMTPPath(trimmed[len("RCPT TO:"):])
			if pErr != nil {
				writeLine("501 5.1.3 Invalid recipient syntax")
				continue
			}
			rcptTo = append(rcptTo, addr)
			writeLine("250 2.1.5 Recipient OK")

		case upper == "DATA":
			if !authenticated || mailFrom == "" || len(rcptTo) == 0 {
				writeLine("503 5.5.1 Bad sequence of commands")
				continue
			}
			writeLine("354 End data with <CR><LF>.<CR><LF>")
			_ = activeConn.SetDeadline(time.Now().Add(smtpIdleTimeout))
			rawData, readErr := readSMTPData(rw.Reader, maxSMTPDataBytes)
			if readErr != nil {
				if errors.Is(readErr, errMessageTooBig) {
					writeLine("552 5.3.4 Message size exceeds fixed maximum message size (25MB)")
					return
				}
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

func (s *Server) verifyAuthPlain(b64, remoteIP string) (apikey.Principal, bool) {
	decoded, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return apikey.Principal{}, false
	}
	parts := strings.Split(string(decoded), "\x00")
	if len(parts) != 3 {
		return apikey.Principal{}, false
	}
	return s.verifySecret(parts[2], remoteIP)
}

func (s *Server) verifySecret(secret, remoteIP string) (apikey.Principal, bool) {
	p, ok := s.apiKeys.VerifyKey(secret)
	if !ok {
		return apikey.Principal{}, false
	}
	// Accept dedicated smtp keys, or wildcard ("*") admin/dev keys; reject narrow REST-only keys.
	if p.KeyType != "smtp" {
		isWildcard := false
		for _, sc := range p.Scopes {
			if sc == "*" {
				isWildcard = true
				break
			}
		}
		if !isWildcard {
			return apikey.Principal{}, false
		}
	}
	if !p.HasScope("emails:send") {
		return apikey.Principal{}, false
	}
	if remoteIP != "" && !p.AllowsRemoteAddr(remoteIP) {
		return apikey.Principal{}, false
	}
	return p, true
}

// parseSMTPPath extracts the RFC 5321 reverse/forward-path address while cleanly ignoring ESMTP
// parameters such as SIZE=1234 or BODY=8BITMIME (e.g. "<a@b.com> SIZE=4096 BODY=8BITMIME").
func parseSMTPPath(arg string) (string, error) {
	trimmed := strings.TrimSpace(arg)
	if trimmed == "" || strings.ContainsAny(trimmed, "\r\n") {
		return "", errors.New("empty or invalid smtp path")
	}
	var candidate string
	if strings.HasPrefix(trimmed, "<") {
		end := strings.IndexByte(trimmed, '>')
		if end < 0 {
			return "", errors.New("missing closing angle bracket")
		}
		candidate = strings.TrimSpace(trimmed[1:end])
	} else {
		fields := strings.Fields(trimmed)
		if len(fields) == 0 {
			return "", errors.New("missing address")
		}
		candidate = fields[0]
	}
	if candidate == "" {
		return "", errors.New("empty smtp address")
	}
	parsed, err := mail.ParseAddress(candidate)
	if err != nil || !strings.Contains(parsed.Address, "@") {
		return "", fmt.Errorf("invalid email address %q", candidate)
	}
	return strings.TrimSpace(parsed.Address), nil
}

func readBoundedLine(r *bufio.Reader, maxBytes int) (string, error) {
	var buf []byte
	for {
		chunk, isPrefix, err := r.ReadLine()
		if err != nil {
			return "", err
		}
		buf = append(buf, chunk...)
		if len(buf) > maxBytes {
			return "", errLineTooLong
		}
		if !isPrefix {
			return string(buf), nil
		}
	}
}

// readSMTPData reads message DATA strictly enforcing RFC 5321 CRLF-dot-CRLF (".\r\n") termination
// to prevent CVE-2023-51764 SMTP smuggling via bare ".\n" sequences, with a strict byte ceiling.
func readSMTPData(r *bufio.Reader, maxBytes int) (string, error) {
	var b strings.Builder
	total := 0
	for {
		line, err := readLineStrict(r, maxSMTPCommandLineBytes*4)
		if err != nil {
			return "", err
		}
		// Strictly require CRLF terminator on end-of-DATA dot line (reject bare ".\n" as terminator).
		if line == ".\r\n" {
			break
		}
		if strings.HasPrefix(line, "..") {
			line = line[1:]
		}
		total += len(line)
		if total > maxBytes {
			return "", errMessageTooBig
		}
		b.WriteString(line)
	}
	return b.String(), nil
}

func readLineStrict(r *bufio.Reader, maxLineBytes int) (string, error) {
	var buf []byte
	for {
		frag, err := r.ReadSlice('\n')
		buf = append(buf, frag...)
		if len(buf) > maxLineBytes {
			return "", errMessageTooBig
		}
		if err == nil {
			return string(buf), nil
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		return "", err
	}
}
