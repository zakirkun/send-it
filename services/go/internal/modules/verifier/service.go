package verifier

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/smtp"
	"sort"
	"strings"
	"time"

	"github.com/send-it/sendit-core/internal/infrastructure/netguard"
)

var disposableDomains = map[string]bool{
	"mailinator.com": true, "guerrillamail.com": true, "guerrillamail.net": true,
	"10minutemail.com": true, "tempmail.com": true, "temp-mail.org": true,
	"yopmail.com": true, "throwawaymail.com": true, "sharklasers.com": true,
	"getnada.com": true, "trashmail.com": true, "maildrop.cc": true,
	"dispostable.com": true, "fakeinbox.com": true, "moakt.com": true,
	"emailondeck.com": true, "mintemail.com": true, "burnermail.io": true,
	"tempmailo.com": true, "mohmal.com": true, "mailnesia.com": true,
}

var rolePrefixes = map[string]bool{
	"admin": true, "abuse": true, "postmaster": true, "hostmaster": true,
	"noreply": true, "no-reply": true, "support": true, "info": true,
	"sales": true, "billing": true, "security": true, "webmaster": true,
}

var typoMap = map[string]string{
	"gmial.com": "gmail.com", "gmal.com": "gmail.com", "gamil.com": "gmail.com",
	"gmail.co": "gmail.com", "yaho.com": "yahoo.com", "yahooo.com": "yahoo.com",
	"hotmial.com": "hotmail.com", "outlok.com": "outlook.com", "iclod.com": "icloud.com",
}

type Checks struct {
	SyntaxValid     bool `json:"syntax_valid"`
	MXValid         bool `json:"mx_valid"`
	SMTPDeliverable bool `json:"smtp_deliverable"`
	IsDisposable    bool `json:"is_disposable"`
	IsRoleAccount   bool `json:"is_role_account"`
	IsCatchAll      bool `json:"is_catch_all"`
}

type Result struct {
	Email         string    `json:"email"`
	Verdict       string    `json:"verdict"` // deliverable | risky | undeliverable | unknown
	RiskScore     int       `json:"risk_score"`
	DidYouMean    string    `json:"did_you_mean,omitempty"`
	Checks        Checks    `json:"checks"`
	MXHost        string    `json:"mx_host,omitempty"`
	RFCStatusCode string    `json:"rfc_status_code"`
	CheckedAt     time.Time `json:"checked_at"`
}

type SMTPProbeResult struct {
	Deliverable bool
	CatchAll    bool
	RFCStatus   string
}

// Engine verifies recipient mailboxes (syntax, typo, DEA, role, DNS MX, and optional SMTP RCPT TO + catch-all probe).
type Engine struct {
	HeloHostname string
	ProbeFrom    string
	MXLookupFn   func(ctx context.Context, domain string) ([]*net.MX, error)
	SMTPProbeFn  func(ctx context.Context, mxHost, email string) (SMTPProbeResult, error)
}

func NewEngine(heloHostname string) *Engine {
	if strings.TrimSpace(heloHostname) == "" {
		heloHostname = "verify.send-it.io"
	}
	resolver := &net.Resolver{}
	e := &Engine{
		HeloHostname: heloHostname,
		ProbeFrom:    "verify@" + heloHostname,
		MXLookupFn:   resolver.LookupMX,
	}
	e.SMTPProbeFn = e.defaultSMTPProbe
	return e
}

func (e *Engine) Verify(ctx context.Context, rawEmail string, runSMTPProbe bool) Result {
	now := time.Now().UTC()
	email := strings.ToLower(strings.TrimSpace(rawEmail))
	res := Result{
		Email:         email,
		Verdict:       "undeliverable",
		RiskScore:     95,
		RFCStatusCode: "5.1.3",
		CheckedAt:     now,
	}

	parts := strings.Split(email, "@")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" || !strings.Contains(parts[1], ".") ||
		strings.HasPrefix(parts[1], ".") || strings.HasSuffix(parts[1], ".") || strings.ContainsAny(email, " \t\r\n<>") {
		return res
	}
	local, domain := parts[0], parts[1]
	res.Checks.SyntaxValid = true

	if fix, ok := typoMap[domain]; ok {
		res.DidYouMean = local + "@" + fix
	}
	res.Checks.IsDisposable = disposableDomains[domain]
	res.Checks.IsRoleAccount = rolePrefixes[local]

	if res.Checks.IsDisposable {
		res.Verdict = "risky"
		res.RiskScore = 88
		res.RFCStatusCode = "5.7.1"
	}

	// DNS MX Lookup
	mxCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	mxs, err := e.MXLookupFn(mxCtx, domain)
	if err != nil || len(mxs) == 0 {
		res.Verdict = "undeliverable"
		res.RiskScore = 96
		res.RFCStatusCode = "5.1.2"
		return res
	}
	sort.Slice(mxs, func(i, j int) bool { return mxs[i].Pref < mxs[j].Pref })
	// RFC 7505 Null MX ("MX 0 ."): domain explicitly accepts no mail — never strip "." to "" and dial localhost :25!
	mxHost := strings.TrimSuffix(strings.TrimSpace(mxs[0].Host), ".")
	if mxHost == "" {
		res.Verdict = "undeliverable"
		res.RiskScore = 98
		res.RFCStatusCode = "5.1.2"
		return res
	}
	res.Checks.MXValid = true
	res.MXHost = mxHost

	if !runSMTPProbe {
		if res.Checks.IsDisposable {
			res.Verdict = "risky"
			res.RiskScore = 85
			return res
		}
		if res.Checks.IsRoleAccount {
			res.Verdict = "risky"
			res.RiskScore = 45
			res.RFCStatusCode = "2.1.5"
			return res
		}
		res.Verdict = "deliverable"
		res.RiskScore = 10
		res.RFCStatusCode = "2.1.5"
		return res
	}

	// Optional SMTP RCPT TO & Catch-All Probe (designed to run from dedicated verification IPs!)
	probeCtx, pCancel := context.WithTimeout(ctx, 4*time.Second)
	defer pCancel()
	probe, pErr := e.SMTPProbeFn(probeCtx, mxHost, email)
	if pErr != nil {
		res.Verdict = "unknown"
		res.RiskScore = 50
		res.RFCStatusCode = "4.4.1"
		return res
	}

	res.Checks.SMTPDeliverable = probe.Deliverable
	res.Checks.IsCatchAll = probe.CatchAll
	res.RFCStatusCode = probe.RFCStatus

	switch {
	case !probe.Deliverable && strings.HasPrefix(probe.RFCStatus, "4."):
		// 4xx greylisting / temporary deferral is unknown, not permanently undeliverable.
		res.Verdict = "unknown"
		res.RiskScore = 50
	case !probe.Deliverable:
		res.Verdict = "undeliverable"
		res.RiskScore = 98
	case res.Checks.IsDisposable:
		res.Verdict = "risky"
		res.RiskScore = 88
	case probe.CatchAll:
		res.Verdict = "risky"
		res.RiskScore = 55
	case res.Checks.IsRoleAccount:
		res.Verdict = "risky"
		res.RiskScore = 40
	default:
		res.Verdict = "deliverable"
		res.RiskScore = 5
	}
	return res
}

func (e *Engine) defaultSMTPProbe(ctx context.Context, mxHost, targetEmail string) (SMTPProbeResult, error) {
	if strings.TrimSpace(mxHost) == "" {
		return SMTPProbeResult{}, fmt.Errorf("empty MX host")
	}
	dialer := netguard.NewSafeDialer(3 * time.Second)
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(mxHost, "25"))
	if err != nil {
		return SMTPProbeResult{}, err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
	}

	client, err := smtp.NewClient(conn, mxHost)
	if err != nil {
		_ = conn.Close()
		return SMTPProbeResult{}, err
	}
	defer func() {
		_ = client.Quit()
		_ = client.Close()
	}()

	if err := client.Hello(e.HeloHostname); err != nil {
		return SMTPProbeResult{}, err
	}
	if err := client.Mail(e.ProbeFrom); err != nil {
		return SMTPProbeResult{}, err
	}

	// 1. Probe target mailbox (never sends DATA!)
	if err := client.Rcpt(targetEmail); err != nil {
		code := "5.1.1"
		if strings.Contains(err.Error(), "450") || strings.Contains(err.Error(), "451") {
			code = "4.2.0"
		}
		return SMTPProbeResult{Deliverable: false, RFCStatus: code}, nil
	}

	// 2. Catch-all probe using mathematically improbable local-part
	randBytes := make([]byte, 10)
	_, _ = rand.Read(randBytes)
	domain := targetEmail[strings.IndexByte(targetEmail, '@')+1:]
	fakeAddr := fmt.Sprintf("sendit-catchall-probe-%s@%s", hex.EncodeToString(randBytes), domain)
	catchAll := client.Rcpt(fakeAddr) == nil

	return SMTPProbeResult{
		Deliverable: true,
		CatchAll:    catchAll,
		RFCStatus:   "2.1.5",
	}, nil
}
