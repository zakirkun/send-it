package mta

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"

	"github.com/send-it/sendit-core/internal/infrastructure/crypto/dkim"
)

// Driver names for native Linux email delivery.
const (
	DriverKumoMTA  = "kumomta"   // Native Linux KumoMTA local SMTP injection (127.0.0.1:2526)
	DriverSendmail = "sendmail"  // Native Linux /usr/sbin/sendmail (Postfix / Exim / OpenDKIM)
	DriverDirectMX = "direct_mx" // Pure Go native DNS MX lookup + DKIM + direct port 25 STARTTLS
	DriverNoop     = "noop"      // Safe no-op when running unit/dev tests without an MTA
)

type Config struct {
	Driver         string // kumomta | sendmail | direct_mx | noop
	Hostname       string // EHLO hostname (must match server rDNS/PTR on Linux)
	KumoSMTPAddr   string // Default 127.0.0.1:2526
	SendmailBin    string // Default /usr/sbin/sendmail
	DirectMXPort   string // Default "25" (overridable in tests)
	DirectMXDialFn func(ctx context.Context, addr string) (net.Conn, error)
	MXLookupFn     func(ctx context.Context, domain string) ([]*net.MX, error)
	DKIMSigner     *dkim.Signer
}

type Message struct {
	From      string
	To        []string
	Subject   string
	TextBody  string
	HTMLBody  string
	Stream    string
	TrustTier string
	Headers   map[string]string
}

type DeliveryResult struct {
	Driver     string `json:"driver"`
	RemoteHost string `json:"remote_host,omitempty"`
	DKIMSigned bool   `json:"dkim_signed"`
}

// Mailer dispatches approved messages through the configured native Linux delivery driver.
type Mailer struct {
	cfg Config
}

func NewFromEnv() (*Mailer, error) {
	driver := strings.ToLower(strings.TrimSpace(os.Getenv("MAIL_DRIVER")))
	kumoAddr := strings.TrimSpace(os.Getenv("KUMOMTA_SMTP_ADDR"))
	if driver == "" {
		if kumoAddr != "" {
			driver = DriverKumoMTA
		} else {
			driver = DriverNoop
		}
	}

	hostname := strings.TrimSpace(os.Getenv("MAIL_HOSTNAME"))
	if hostname == "" {
		if h, err := os.Hostname(); err == nil && h != "" {
			hostname = h
		} else {
			hostname = "mta01.send-it.io"
		}
	}

	sendmailBin := strings.TrimSpace(os.Getenv("SENDMAIL_PATH"))
	if sendmailBin == "" {
		sendmailBin = "/usr/sbin/sendmail"
	}

	var signer *dkim.Signer
	if keyPath := strings.TrimSpace(os.Getenv("DKIM_PRIVATE_KEY_PATH")); keyPath != "" {
		domain := strings.TrimSpace(os.Getenv("DKIM_DOMAIN"))
		selector := strings.TrimSpace(os.Getenv("DKIM_SELECTOR"))
		if selector == "" {
			selector = "s1"
		}
		var err error
		signer, err = dkim.LoadFromPEMFile(domain, selector, keyPath)
		if err != nil {
			return nil, fmt.Errorf("init dkim signer: %w", err)
		}
	}

	return New(Config{
		Driver:       driver,
		Hostname:     hostname,
		KumoSMTPAddr: kumoAddr,
		SendmailBin:  sendmailBin,
		DirectMXPort: "25",
		DKIMSigner:   signer,
	}), nil
}

func New(cfg Config) *Mailer {
	if cfg.Hostname == "" {
		cfg.Hostname = "mta01.send-it.io"
	}
	if cfg.SendmailBin == "" {
		cfg.SendmailBin = "/usr/sbin/sendmail"
	}
	if cfg.DirectMXPort == "" {
		cfg.DirectMXPort = "25"
	}
	if cfg.Driver == "" {
		cfg.Driver = DriverNoop
	}
	return &Mailer{cfg: cfg}
}

func (m *Mailer) Driver() string {
	return m.cfg.Driver
}

func (m *Mailer) Send(ctx context.Context, msg Message) (DeliveryResult, error) {
	if m == nil || m.cfg.Driver == DriverNoop {
		return DeliveryResult{Driver: DriverNoop}, nil
	}

	envelopeFrom, err := parseEnvelopeAddress(msg.From)
	if err != nil {
		return DeliveryResult{}, fmt.Errorf("invalid from address: %w", err)
	}
	cleanRecipients := make([]string, 0, len(msg.To))
	for _, r := range msg.To {
		addr, rErr := parseEnvelopeAddress(r)
		if rErr != nil {
			return DeliveryResult{}, fmt.Errorf("invalid recipient %q: %w", r, rErr)
		}
		cleanRecipients = append(cleanRecipients, addr)
	}
	if len(cleanRecipients) == 0 {
		return DeliveryResult{}, errors.New("at least one recipient is required")
	}

	rawMIME := buildRFC5322(msg, m.cfg.Hostname)
	dkimSigned := false
	if m.cfg.DKIMSigner != nil {
		signed, sErr := m.cfg.DKIMSigner.Sign(rawMIME)
		if sErr != nil {
			return DeliveryResult{}, fmt.Errorf("dkim sign: %w", sErr)
		}
		rawMIME = signed
		dkimSigned = true
	}

	switch m.cfg.Driver {
	case DriverKumoMTA:
		if m.cfg.KumoSMTPAddr == "" {
			return DeliveryResult{}, errors.New("KUMOMTA_SMTP_ADDR is required for kumomta driver")
		}
		if err := sendViaLocalSMTP(ctx, m.cfg.KumoSMTPAddr, m.cfg.Hostname, envelopeFrom, cleanRecipients, rawMIME, false); err != nil {
			return DeliveryResult{}, fmt.Errorf("kumomta relay (%s): %w", m.cfg.KumoSMTPAddr, err)
		}
		return DeliveryResult{Driver: DriverKumoMTA, RemoteHost: m.cfg.KumoSMTPAddr, DKIMSigned: dkimSigned}, nil

	case DriverSendmail:
		if err := sendViaNativeSendmail(ctx, m.cfg.SendmailBin, envelopeFrom, cleanRecipients, rawMIME); err != nil {
			return DeliveryResult{}, err
		}
		return DeliveryResult{Driver: DriverSendmail, RemoteHost: m.cfg.SendmailBin, DKIMSigned: dkimSigned}, nil

	case DriverDirectMX:
		host, err := m.sendDirectMX(ctx, envelopeFrom, cleanRecipients, rawMIME)
		if err != nil {
			return DeliveryResult{}, err
		}
		return DeliveryResult{Driver: DriverDirectMX, RemoteHost: host, DKIMSigned: dkimSigned}, nil

	default:
		return DeliveryResult{}, fmt.Errorf("unsupported MAIL_DRIVER %q (use kumomta, sendmail, direct_mx, or noop)", m.cfg.Driver)
	}
}

func sendViaNativeSendmail(ctx context.Context, binPath, envelopeFrom string, recipients []string, rawMIME []byte) error {
	// Guard against argument injection: addresses are RFC-parsed & separated by "--"
	if strings.HasPrefix(envelopeFrom, "-") {
		return errors.New("unsafe envelope sender")
	}
	args := make([]string, 0, len(recipients)+4)
	args = append(args, "-i", "-f", envelopeFrom, "--")
	for _, rcpt := range recipients {
		if strings.HasPrefix(rcpt, "-") {
			return fmt.Errorf("unsafe recipient %q", rcpt)
		}
		args = append(args, rcpt)
	}

	cmd := exec.CommandContext(ctx, binPath, args...)
	cmd.Stdin = bytes.NewReader(rawMIME)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("native sendmail (%s) failed: %w: %s", binPath, err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func (m *Mailer) sendDirectMX(ctx context.Context, envelopeFrom string, recipients []string, rawMIME []byte) (string, error) {
	// Group recipients by destination domain for efficient per-MX delivery
	byDomain := make(map[string][]string)
	for _, rcpt := range recipients {
		parts := strings.Split(rcpt, "@")
		if len(parts) != 2 {
			return "", fmt.Errorf("malformed recipient %q", rcpt)
		}
		domain := strings.ToLower(parts[1])
		byDomain[domain] = append(byDomain[domain], rcpt)
	}

	var lastHost string
	for domain, domainRcpts := range byDomain {
		mxHosts, err := m.resolveMXHosts(ctx, domain)
		if err != nil {
			return "", fmt.Errorf("resolve MX for %s: %w", domain, err)
		}

		var lastErr error
		delivered := false
		for _, mxHost := range mxHosts {
			addr := net.JoinHostPort(mxHost, m.cfg.DirectMXPort)
			if err := m.dialAndSendMX(ctx, addr, mxHost, envelopeFrom, domainRcpts, rawMIME); err != nil {
				lastErr = err
				continue
			}
			lastHost = addr
			delivered = true
			break
		}
		if !delivered {
			return "", fmt.Errorf("direct_mx delivery to %s failed across %d MX host(s): %w", domain, len(mxHosts), lastErr)
		}
	}
	return lastHost, nil
}

func (m *Mailer) resolveMXHosts(ctx context.Context, domain string) ([]string, error) {
	lookup := m.cfg.MXLookupFn
	if lookup == nil {
		resolver := &net.Resolver{}
		lookup = resolver.LookupMX
	}
	mxs, err := lookup(ctx, domain)
	if err != nil || len(mxs) == 0 {
		// RFC 5321 §5.1 fallback to domain A/AAAA record when no explicit MX exists
		return []string{domain}, nil
	}
	sort.Slice(mxs, func(i, j int) bool { return mxs[i].Pref < mxs[j].Pref })
	hosts := make([]string, 0, len(mxs))
	for _, mx := range mxs {
		h := strings.TrimSuffix(strings.TrimSpace(mx.Host), ".")
		if h != "" {
			hosts = append(hosts, h)
		}
	}
	if len(hosts) == 0 {
		return []string{domain}, nil
	}
	return hosts, nil
}

func (m *Mailer) dialAndSendMX(ctx context.Context, addr, serverName, envelopeFrom string, rcpts []string, rawMIME []byte) error {
	dialFn := m.cfg.DirectMXDialFn
	if dialFn == nil {
		d := &net.Dialer{Timeout: 10 * time.Second}
		dialFn = func(ctx context.Context, addr string) (net.Conn, error) {
			return d.DialContext(ctx, "tcp", addr)
		}
	}
	conn, err := dialFn(ctx, addr)
	if err != nil {
		return err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	}

	client, err := smtp.NewClient(conn, serverName)
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer client.Close()

	if err := client.Hello(m.cfg.Hostname); err != nil {
		return fmt.Errorf("EHLO %s: %w", m.cfg.Hostname, err)
	}
	// Opportunistic STARTTLS (required by Gmail/Outlook/Yahoo bulk sender standards)
	if ok, _ := client.Extension("STARTTLS"); ok {
		tlsCfg := &tls.Config{
			ServerName: serverName,
			MinVersion: tls.VersionTLS12,
		}
		if err := client.StartTLS(tlsCfg); err != nil {
			return fmt.Errorf("STARTTLS %s: %w", serverName, err)
		}
	}

	if err := client.Mail(envelopeFrom); err != nil {
		return fmt.Errorf("MAIL FROM: %w", err)
	}
	for _, r := range rcpts {
		if err := client.Rcpt(r); err != nil {
			return fmt.Errorf("RCPT TO %s: %w", r, err)
		}
	}
	wc, err := client.Data()
	if err != nil {
		return fmt.Errorf("DATA: %w", err)
	}
	if _, err := wc.Write(rawMIME); err != nil {
		_ = wc.Close()
		return fmt.Errorf("write DATA: %w", err)
	}
	if err := wc.Close(); err != nil {
		return fmt.Errorf("commit DATA: %w", err)
	}
	return client.Quit()
}

func sendViaLocalSMTP(ctx context.Context, addr, ehloHost, envelopeFrom string, rcpts []string, rawMIME []byte, tryTLS bool) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = "localhost"
	}
	d := &net.Dialer{Timeout: 5 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))

	client, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer client.Close()

	if err := client.Hello(ehloHost); err != nil {
		return err
	}
	if tryTLS {
		if ok, _ := client.Extension("STARTTLS"); ok {
			_ = client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
		}
	}
	if err := client.Mail(envelopeFrom); err != nil {
		return err
	}
	for _, r := range rcpts {
		if err := client.Rcpt(r); err != nil {
			return err
		}
	}
	wc, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := wc.Write(rawMIME); err != nil {
		_ = wc.Close()
		return err
	}
	if err := wc.Close(); err != nil {
		return err
	}
	return client.Quit()
}

func parseEnvelopeAddress(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if parsed, err := mail.ParseAddress(trimmed); err == nil {
		return strings.TrimSpace(parsed.Address), nil
	}
	if strings.Contains(trimmed, "@") && !strings.ContainsAny(trimmed, "\r\n ") {
		return strings.Trim(trimmed, "<>"), nil
	}
	return "", fmt.Errorf("invalid email address %q", raw)
}

func buildRFC5322(msg Message, hostname string) []byte {
	idBytes := make([]byte, 12)
	_, _ = rand.Read(idBytes)
	messageID := fmt.Sprintf("<%s@%s>", hex.EncodeToString(idBytes), hostname)

	var b strings.Builder
	b.WriteString("From: " + sanitizeHeader(msg.From) + "\r\n")
	b.WriteString("To: " + sanitizeHeader(strings.Join(msg.To, ", ")) + "\r\n")
	b.WriteString("Subject: " + sanitizeHeader(msg.Subject) + "\r\n")
	b.WriteString("Date: " + time.Now().UTC().Format(time.RFC1123Z) + "\r\n")
	b.WriteString("Message-ID: " + messageID + "\r\n")
	if msg.Stream != "" {
		b.WriteString("X-SendIt-Stream: " + sanitizeHeader(msg.Stream) + "\r\n")
	}
	if msg.TrustTier != "" {
		b.WriteString("X-SendIt-Trust-Tier: " + sanitizeHeader(msg.TrustTier) + "\r\n")
	}
	for k, v := range msg.Headers {
		lower := strings.ToLower(k)
		if lower == "dkim-signature" || lower == "from" || lower == "to" || lower == "subject" {
			continue
		}
		b.WriteString(sanitizeHeader(k) + ": " + sanitizeHeader(v) + "\r\n")
	}
	b.WriteString("MIME-Version: 1.0\r\n")

	hasHTML := strings.TrimSpace(msg.HTMLBody) != ""
	hasText := strings.TrimSpace(msg.TextBody) != ""

	switch {
	case hasHTML && hasText:
		boundary := "sendit_" + hex.EncodeToString(idBytes[:6])
		b.WriteString("Content-Type: multipart/alternative; boundary=\"" + boundary + "\"\r\n\r\n")
		b.WriteString("--" + boundary + "\r\n")
		b.WriteString("Content-Type: text/plain; charset=utf-8\r\n\r\n")
		b.WriteString(msg.TextBody + "\r\n")
		b.WriteString("--" + boundary + "\r\n")
		b.WriteString("Content-Type: text/html; charset=utf-8\r\n\r\n")
		b.WriteString(msg.HTMLBody + "\r\n")
		b.WriteString("--" + boundary + "--\r\n")
	case hasHTML:
		b.WriteString("Content-Type: text/html; charset=utf-8\r\n\r\n")
		b.WriteString(msg.HTMLBody + "\r\n")
	default:
		b.WriteString("Content-Type: text/plain; charset=utf-8\r\n\r\n")
		b.WriteString(msg.TextBody + "\r\n")
	}
	return []byte(b.String())
}

func sanitizeHeader(v string) string {
	v = strings.ReplaceAll(v, "\r", "")
	v = strings.ReplaceAll(v, "\n", " ")
	return strings.TrimSpace(v)
}
