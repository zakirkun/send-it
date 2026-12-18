package mta

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"

	"github.com/send-it/sendit-core/internal/infrastructure/config"
	"github.com/send-it/sendit-core/internal/infrastructure/crypto/dkim"
	"github.com/send-it/sendit-core/internal/infrastructure/netguard"
)

// Driver names for native Linux email delivery.
const (
	DriverKumoMTA  = "kumomta"   // Native Linux KumoMTA local SMTP injection (127.0.0.1:2526)
	DriverSendmail = "sendmail"  // Native Linux /usr/sbin/sendmail (Postfix / Exim / OpenDKIM)
	DriverDirectMX = "direct_mx" // Pure Go native DNS MX lookup + DKIM + direct port 25 STARTTLS
	DriverNoop     = "noop"      // Safe no-op when running unit/dev tests without an MTA
)

type Config struct {
	Driver          string // kumomta | sendmail | direct_mx | noop
	Hostname        string // EHLO hostname (must match server rDNS/PTR on Linux)
	KumoSMTPAddr    string // Default 127.0.0.1:2526
	KumoSMTPUser    string // Optional SMTP AUTH username (e.g. KumoMTA or AWS SES smart-host)
	KumoSMTPPass    string // Optional SMTP AUTH password
	KumoUseTLS      bool   // Enforce STARTTLS on relay when configured
	SendmailBin     string // Default /usr/sbin/sendmail
	DirectMXPort    string // Default "25" (overridable in tests)
	DirectMXDialFn  func(ctx context.Context, addr string) (net.Conn, error)
	MXLookupFn      func(ctx context.Context, domain string) ([]*net.MX, error)
	DKIMSigner      *dkim.Signer
	DKIMKeyResolver func(domain string) *dkim.Signer
}

type Attachment struct {
	Filename    string
	ContentType string
	Data        []byte
}

type Message struct {
	From        string
	To          []string
	Subject     string
	TextBody    string
	HTMLBody    string
	Attachments []Attachment
	RawMIME     []byte // Optional pre-formatted RFC 5322 message (e.g. from SMTP submission)
	Stream      string
	TrustTier   string
	Headers     map[string]string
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
		} else if config.IsDevMode() {
			driver = DriverNoop
		} else {
			return nil, errors.New("MAIL_DRIVER must be explicitly configured outside SENDIT_ENV=development (kumomta | sendmail | direct_mx | noop)")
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
		KumoSMTPUser: strings.TrimSpace(os.Getenv("KUMOMTA_SMTP_USER")),
		KumoSMTPPass: strings.TrimSpace(os.Getenv("KUMOMTA_SMTP_PASS")),
		KumoUseTLS:   strings.EqualFold(strings.TrimSpace(os.Getenv("KUMOMTA_SMTP_TLS")), "true"),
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

// SetDKIMKeyResolver attaches a dynamic per-domain 2048-bit DKIM key resolver (e.g. from domainonboarding).
func (m *Mailer) SetDKIMKeyResolver(resolver func(domain string) *dkim.Signer) {
	if m == nil {
		return
	}
	m.cfg.DKIMKeyResolver = resolver
}

func (m *Mailer) resolveDKIMSigner(envelopeFrom string) *dkim.Signer {
	if m.cfg.DKIMKeyResolver != nil {
		if at := strings.LastIndex(envelopeFrom, "@"); at > 0 && at < len(envelopeFrom)-1 {
			domain := strings.ToLower(strings.TrimSpace(envelopeFrom[at+1:]))
			if s := m.cfg.DKIMKeyResolver(domain); s != nil {
				return s
			}
		}
	}
	return m.cfg.DKIMSigner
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

	var rawMIME []byte
	if len(msg.RawMIME) > 0 {
		rawMIME = prepareRawMIMEForRelay(msg, m.cfg.Hostname)
	} else {
		rawMIME = buildRFC5322(msg, m.cfg.Hostname)
	}
	dkimSigned := false
	if signer := m.resolveDKIMSigner(envelopeFrom); signer != nil {
		signed, sErr := signer.Sign(rawMIME)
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
		if err := sendViaLocalSMTP(ctx, m.cfg.KumoSMTPAddr, m.cfg.Hostname, envelopeFrom, cleanRecipients, rawMIME, m.cfg.KumoUseTLS, m.cfg.KumoSMTPUser, m.cfg.KumoSMTPPass); err != nil {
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
	if err != nil {
		// Distinguish DNS NXDOMAIN/NoSuchHost vs explicit MX records; only fallback on empty MX when no error
		var dnsErr *net.DNSError
		if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
			// RFC 5321 §5.1 fallback to A/AAAA when MX RRset does not exist
			return []string{domain}, nil
		}
		return nil, err
	}
	if len(mxs) == 0 {
		return []string{domain}, nil
	}
	// RFC 7505 Null MX ("MX 0 ."): domain explicitly accepts no mail — never fallback to A/AAAA or localhost!
	if len(mxs) == 1 && (strings.TrimSpace(mxs[0].Host) == "." || strings.TrimSpace(mxs[0].Host) == "") {
		return nil, fmt.Errorf("domain %s publishes RFC 7505 Null MX (accepts no mail)", domain)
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
		return nil, fmt.Errorf("domain %s has no valid MX hosts", domain)
	}
	return hosts, nil
}

func (m *Mailer) dialAndSendMX(ctx context.Context, addr, serverName, envelopeFrom string, rcpts []string, rawMIME []byte) error {
	dialFn := m.cfg.DirectMXDialFn
	if dialFn == nil {
		d := netguard.NewSafeDialer(10 * time.Second)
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
	// Accept partial deliveries across domain recipients rather than aborting everyone on 1 bad RCPT TO (S2-11).
	acceptedRcpts := 0
	var lastRcptErr error
	for _, r := range rcpts {
		if err := client.Rcpt(r); err != nil {
			lastRcptErr = fmt.Errorf("RCPT TO %s: %w", r, err)
			continue
		}
		acceptedRcpts++
	}
	if acceptedRcpts == 0 {
		return lastRcptErr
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

func sendViaLocalSMTP(ctx context.Context, addr, ehloHost, envelopeFrom string, rcpts []string, rawMIME []byte, requireTLS bool, authUser, authPass string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = "localhost"
	}
	d := &net.Dialer{Timeout: 5 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	}

	client, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer client.Close()

	if err := client.Hello(ehloHost); err != nil {
		return err
	}
	if requireTLS || authUser != "" {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
				return fmt.Errorf("STARTTLS %s: %w", host, err)
			}
		} else if requireTLS {
			return fmt.Errorf("relay %s does not advertise required STARTTLS", host)
		}
	}
	if authUser != "" && authPass != "" {
		if err := client.Auth(smtp.PlainAuth("", authUser, authPass, host)); err != nil {
			return fmt.Errorf("SMTP AUTH %s: %w", host, err)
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
	b.WriteString("Subject: " + mime.QEncoding.Encode("utf-8", sanitizeHeader(msg.Subject)) + "\r\n")
	b.WriteString("Date: " + time.Now().UTC().Format(time.RFC1123Z) + "\r\n")
	b.WriteString("Message-ID: " + messageID + "\r\n")
	if msg.Stream != "" {
		b.WriteString("X-SendIt-Stream: " + sanitizeHeader(msg.Stream) + "\r\n")
	}
	if msg.TrustTier != "" {
		b.WriteString("X-SendIt-Trust-Tier: " + sanitizeHeader(msg.TrustTier) + "\r\n")
	}
	for k, v := range msg.Headers {
		cleanName := sanitizeHeaderName(k)
		if cleanName == "" {
			continue
		}
		lower := strings.ToLower(cleanName)
		if lower == "dkim-signature" || lower == "from" || lower == "to" || lower == "subject" ||
			lower == "date" || lower == "message-id" || lower == "mime-version" ||
			lower == "content-type" || lower == "content-transfer-encoding" ||
			strings.HasPrefix(lower, "x-sendit-guard") {
			continue
		}
		b.WriteString(cleanName + ": " + sanitizeHeader(v) + "\r\n")
	}
	b.WriteString("MIME-Version: 1.0\r\n")

	normalizeCRLF := func(s string) string {
		s = strings.ReplaceAll(s, "\r\n", "\n")
		s = strings.ReplaceAll(s, "\r", "\n")
		return strings.ReplaceAll(s, "\n", "\r\n")
	}

	if len(msg.Attachments) > 0 {
		mixBoundary := "sendit-mix-" + hex.EncodeToString(idBytes[:6])
		altBoundary := "sendit-alt-" + hex.EncodeToString(idBytes[6:])
		b.WriteString(fmt.Sprintf("Content-Type: multipart/mixed; boundary=%q\r\n\r\n", mixBoundary))
		b.WriteString("--" + mixBoundary + "\r\n")
		b.WriteString(fmt.Sprintf("Content-Type: multipart/alternative; boundary=%q\r\n\r\n", altBoundary))
		b.WriteString("--" + altBoundary + "\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n")
		b.WriteString(normalizeCRLF(msg.TextBody) + "\r\n")
		if strings.TrimSpace(msg.HTMLBody) != "" {
			b.WriteString("--" + altBoundary + "\r\nContent-Type: text/html; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n")
			b.WriteString(normalizeCRLF(msg.HTMLBody) + "\r\n")
		}
		b.WriteString("--" + altBoundary + "--\r\n")
		for _, att := range msg.Attachments {
			ct := sanitizeHeader(att.ContentType)
			if ct == "" {
				ct = "application/octet-stream"
			}
			fname := sanitizeHeader(att.Filename)
			if fname == "" {
				fname = "attachment.bin"
			}
			b.WriteString("--" + mixBoundary + "\r\n")
			b.WriteString(fmt.Sprintf("Content-Type: %s; name=%q\r\n", ct, fname))
			b.WriteString("Content-Transfer-Encoding: base64\r\n")
			b.WriteString(fmt.Sprintf("Content-Disposition: attachment; filename=%q\r\n\r\n", fname))
			b.WriteString(wrapBase6476(base64.StdEncoding.EncodeToString(att.Data)) + "\r\n")
		}
		b.WriteString("--" + mixBoundary + "--\r\n")
		return []byte(b.String())
	}

	hasHTML := strings.TrimSpace(msg.HTMLBody) != ""
	hasText := strings.TrimSpace(msg.TextBody) != ""

	switch {
	case hasHTML && hasText:
		boundary := "sendit_" + hex.EncodeToString(idBytes[:6])
		b.WriteString("Content-Type: multipart/alternative; boundary=\"" + boundary + "\"\r\n\r\n")
		b.WriteString("--" + boundary + "\r\n")
		b.WriteString("Content-Type: text/plain; charset=utf-8\r\n\r\n")
		b.WriteString(normalizeCRLF(msg.TextBody) + "\r\n")
		b.WriteString("--" + boundary + "\r\n")
		b.WriteString("Content-Type: text/html; charset=utf-8\r\n\r\n")
		b.WriteString(normalizeCRLF(msg.HTMLBody) + "\r\n")
		b.WriteString("--" + boundary + "--\r\n")
	case hasHTML:
		b.WriteString("Content-Type: text/html; charset=utf-8\r\n\r\n")
		b.WriteString(normalizeCRLF(msg.HTMLBody) + "\r\n")
	default:
		b.WriteString("Content-Type: text/plain; charset=utf-8\r\n\r\n")
		b.WriteString(normalizeCRLF(msg.TextBody) + "\r\n")
	}
	return []byte(b.String())
}

func wrapBase6476(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i += 76 {
		end := i + 76
		if end > len(s) {
			end = len(s)
		}
		if i > 0 {
			b.WriteString("\r\n")
		}
		b.WriteString(s[i:end])
	}
	return b.String()
}

// prepareRawMIMEForRelay preserves submitted RFC 5322 MIME (including HTML, multipart, attachments)
// while normalizing CRLF and prepending trusted routing headers cleanly without duplicating system headers.
func prepareRawMIMEForRelay(msg Message, hostname string) []byte {
	normalized := strings.ReplaceAll(string(msg.RawMIME), "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	normalized = strings.ReplaceAll(normalized, "\n", "\r\n")

	var prefix strings.Builder
	if msg.Stream != "" {
		prefix.WriteString("X-SendIt-Stream: " + sanitizeHeader(msg.Stream) + "\r\n")
	}
	if msg.TrustTier != "" {
		prefix.WriteString("X-SendIt-Trust-Tier: " + sanitizeHeader(msg.TrustTier) + "\r\n")
	}
	// Ensure From header exists for RFC 6376 DKIM signing
	lower := strings.ToLower(normalized)
	if !strings.HasPrefix(lower, "from:") && !strings.Contains(lower, "\r\nfrom:") {
		prefix.WriteString("From: " + sanitizeHeader(msg.From) + "\r\n")
	}
	if !strings.HasPrefix(lower, "message-id:") && !strings.Contains(lower, "\r\nmessage-id:") {
		idBytes := make([]byte, 12)
		_, _ = rand.Read(idBytes)
		prefix.WriteString(fmt.Sprintf("Message-ID: <%s@%s>\r\n", hex.EncodeToString(idBytes), hostname))
	}
	return []byte(prefix.String() + normalized)
}

func sanitizeHeaderName(name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || len(trimmed) > 76 {
		return ""
	}
	// RFC 5322 §3.6.8 ftext: printable US-ASCII 33..126 except ':' (58)
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		if c < 33 || c > 126 || c == ':' {
			return ""
		}
	}
	return trimmed
}

func sanitizeHeader(v string) string {
	v = strings.ReplaceAll(v, "\r", "")
	v = strings.ReplaceAll(v, "\n", " ")
	return strings.TrimSpace(v)
}
