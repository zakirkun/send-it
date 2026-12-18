package finopsstudio

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"math"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/send-it/sendit-core/internal/modules/billing"
	"github.com/send-it/sendit-core/internal/modules/enterprise"
)

var (
	hexColorRe = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)
	npwpDigitsRe = regexp.MustCompile(`^[0-9]{15,16}$`)
)

func sanitizeAccentColor(raw, fallback string) string {
	trimmed := strings.TrimSpace(raw)
	if hexColorRe.MatchString(trimmed) {
		return trimmed
	}
	return fallback
}

func sanitizeButtonURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "https://send-it.io", nil
	}
	if strings.ContainsAny(trimmed, "\r\n\t") {
		return "", errors.New("button_url contains invalid control characters")
	}
	// Permit template placeholder URLs like {{action_url}} while rejecting javascript:/data: schemes.
	if strings.HasPrefix(trimmed, "{{") && strings.HasSuffix(trimmed, "}}") {
		return trimmed, nil
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", errors.New("invalid button_url syntax")
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https":
		if strings.TrimSpace(parsed.Hostname()) == "" {
			return "", errors.New("button_url must include a valid host")
		}
		return trimmed, nil
	case "mailto":
		if strings.TrimSpace(parsed.Opaque) == "" {
			return "", errors.New("invalid mailto button_url")
		}
		return trimmed, nil
	default:
		return "", fmt.Errorf("disallowed button_url scheme %q (only https, http, or mailto allowed)", parsed.Scheme)
	}
}

// --- 1. Visual Block Email Builder & AI Send-Time Optimization (STO) ---

type EmailBlock struct {
	ID          string            `json:"id"`
	Type        string            `json:"type"` // header | hero | text | cta_button | invoice_summary | divider | compliance_footer
	Heading     string            `json:"heading,omitempty"`
	Body        string            `json:"body,omitempty"`
	ButtonLabel string            `json:"button_label,omitempty"`
	ButtonURL   string            `json:"button_url,omitempty"`
	AccentColor string            `json:"accent_color,omitempty"`
	Meta        map[string]string `json:"meta,omitempty"`
}

type CompiledEmailDesign struct {
	HTML         string `json:"html"`
	Text         string `json:"text"`
	HTMLBytes    int    `json:"html_bytes"`
	GmailClipped bool   `json:"gmail_clipped"`
	BlockCount   int    `json:"block_count"`
}

type RecipientSTOSlot struct {
	Email            string    `json:"email"`
	RecommendedHour  int       `json:"recommended_local_hour"` // 0..23
	ScheduledAtUTC   time.Time `json:"scheduled_at_utc"`
	ConfidencePct    int       `json:"confidence_pct"`
	Rationale        string    `json:"rationale"`
}

type STOPlan struct {
	Timezone           string             `json:"timezone"`
	TotalRecipients    int                `json:"total_recipients"`
	ExpectedOpenLiftPct float64           `json:"expected_open_lift_pct"`
	WindowHours        int                `json:"window_hours"`
	Slots              []RecipientSTOSlot `json:"slots"`
	GeneratedAt        time.Time          `json:"generated_at"`
}

// --- 2. Self-Service Billing Forecast, Hard Spend Caps & Indonesian PKP Tax Profile ---

type TaxProfile struct {
	WorkspaceID      string    `json:"workspace_id"`
	CompanyLegalName string    `json:"company_legal_name"`
	NPWP16           string    `json:"npwp_16"`
	TaxAddress       string    `json:"tax_address"`
	IsPKP            bool      `json:"is_pkp"`
	BillingEmail     string    `json:"billing_email"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type SpendCapPolicy struct {
	WorkspaceID          string    `json:"workspace_id"`
	Enabled              bool      `json:"enabled"`
	Currency             string    `json:"currency"` // IDR | USD
	HardCapMinor         int64     `json:"hard_cap_minor"`
	AlertAtPct           int       `json:"alert_at_pct"` // e.g. 80
	PauseBroadcastsOnCap bool      `json:"pause_broadcasts_on_cap"`
	UpdatedAt            time.Time `json:"updated_at"`
}

type BillingForecast struct {
	WorkspaceID           string  `json:"workspace_id"`
	PlanCode              string  `json:"plan_code"`
	Currency              string  `json:"currency"`
	PeriodMonth           string  `json:"period_month"`
	DayOfMonth            int     `json:"day_of_month"`
	CurrentEmails         int64   `json:"current_emails"`
	IncludedEmails        int64   `json:"included_emails"`
	ProjectedTotalEmails  int64   `json:"projected_total_emails"`
	ProjectedOverageEmails int64  `json:"projected_overage_emails"`
	ProjectedSubtotalMinor int64  `json:"projected_subtotal_minor"`
	ProjectedOverageMinor int64   `json:"projected_overage_minor"`
	ProjectedTaxMinor     int64   `json:"projected_tax_minor"`
	ProjectedTotalMinor   int64   `json:"projected_total_minor"`
	SpendCapUtilizationPct float64 `json:"spend_cap_utilization_pct"`
	CapWarning            bool    `json:"cap_warning"`
	CapExceeded           bool    `json:"cap_exceeded"`
}

type Manager struct {
	mu          sync.RWMutex
	taxProfiles map[string]*TaxProfile
	spendCaps   map[string]*SpendCapPolicy
}

func NewManager() *Manager {
	m := &Manager{
		taxProfiles: make(map[string]*TaxProfile),
		spendCaps:   make(map[string]*SpendCapPolicy),
	}
	m.seedDefaults()
	return m
}

func (m *Manager) seedDefaults() {
	now := time.Now().UTC()
	m.taxProfiles["ws_dev_default"] = &TaxProfile{
		WorkspaceID:      "ws_dev_default",
		CompanyLegalName: "PT Acme Teknologi Nusantara",
		NPWP16:           "0123456789012345",
		TaxAddress:       "Jl. Jend. Sudirman Kav. 52-53, Jakarta Selatan 12190",
		IsPKP:            true,
		BillingEmail:     "finance@acme.co.id",
		UpdatedAt:        now,
	}
	m.spendCaps["ws_dev_default"] = &SpendCapPolicy{
		WorkspaceID:          "ws_dev_default",
		Enabled:              true,
		Currency:             "IDR",
		HardCapMinor:         1500000, // Rp 1.500.000 hard monthly cap
		AlertAtPct:           80,
		PauseBroadcastsOnCap: true,
		UpdatedAt:            now,
	}
}

// CompileVisualBlocks turns modular visual blocks into Outlook/Gmail-safe inlined table HTML & plain text.
func CompileVisualBlocks(brandName, accentColor, locale string, blocks []EmailBlock) (CompiledEmailDesign, error) {
	if len(blocks) == 0 {
		return CompiledEmailDesign{}, errors.New("at least one visual email block is required")
	}
	if strings.TrimSpace(brandName) == "" {
		brandName = "Send-It"
	}
	accentColor = sanitizeAccentColor(accentColor, "#10b981")

	var htmlBuf strings.Builder
	var textBuf strings.Builder

	htmlBuf.WriteString(`<!DOCTYPE html><html><body style="margin:0;padding:0;background-color:#f4f4f5;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif;">`)
	htmlBuf.WriteString(`<table role="presentation" width="100%" cellspacing="0" cellpadding="0" style="background-color:#f4f4f5;padding:24px 0;"><tr><td align="center">`)
	htmlBuf.WriteString(`<table role="presentation" width="600" cellspacing="0" cellpadding="0" style="max-width:600px;width:100%;background-color:#ffffff;border-radius:12px;overflow:hidden;border:1px solid #e4e4e7;">`)

	for _, blk := range blocks {
		color := sanitizeAccentColor(blk.AccentColor, accentColor)
		hEsc := html.EscapeString(blk.Heading)
		bEsc := html.EscapeString(blk.Body)

		switch strings.ToLower(strings.TrimSpace(blk.Type)) {
		case "header":
			title := hEsc
			if title == "" {
				title = html.EscapeString(brandName)
			}
			htmlBuf.WriteString(fmt.Sprintf(
				`<tr><td style="background-color:%s;padding:20px 28px;color:#09090b;font-size:18px;font-weight:700;">%s</td></tr>`,
				color, title,
			))
			textBuf.WriteString(strings.ToUpper(blk.Heading) + "\n====================\n\n")

		case "hero":
			htmlBuf.WriteString(fmt.Sprintf(
				`<tr><td style="padding:28px 28px 12px 28px;"><h1 style="margin:0 0 10px 0;font-size:24px;line-height:1.3;color:#18181b;">%s</h1><p style="margin:0;font-size:15px;line-height:1.6;color:#3f3f46;">%s</p></td></tr>`,
				hEsc, bEsc,
			))
			textBuf.WriteString(blk.Heading + "\n" + blk.Body + "\n\n")

		case "text":
			htmlBuf.WriteString(fmt.Sprintf(
				`<tr><td style="padding:12px 28px;font-size:14px;line-height:1.65;color:#27272a;">%s</td></tr>`,
				strings.ReplaceAll(bEsc, "\n", "<br/>"),
			))
			textBuf.WriteString(blk.Body + "\n\n")

		case "cta_button":
			btnLabel := html.EscapeString(blk.ButtonLabel)
			if btnLabel == "" {
				btnLabel = "Open Link"
			}
			safeURL, urlErr := sanitizeButtonURL(blk.ButtonURL)
			if urlErr != nil {
				return CompiledEmailDesign{}, urlErr
			}
			btnURL := html.EscapeString(safeURL)
			htmlBuf.WriteString(fmt.Sprintf(
				`<tr><td align="center" style="padding:18px 28px;"><a href="%s" style="display:inline-block;background-color:%s;color:#09090b;text-decoration:none;font-weight:600;font-size:14px;padding:12px 26px;border-radius:8px;">%s</a></td></tr>`,
				btnURL, color, btnLabel,
			))
			textBuf.WriteString(fmt.Sprintf("%s: %s\n\n", blk.ButtonLabel, safeURL))

		case "invoice_summary":
			invNo := html.EscapeString(blk.Meta["invoice_no"])
			amount := html.EscapeString(blk.Meta["amount"])
			taxNote := html.EscapeString(blk.Meta["tax_note"])
			if taxNote == "" {
				taxNote = "PPN 11% Efektif (PMK 131/2024)"
			}
			htmlBuf.WriteString(fmt.Sprintf(
				`<tr><td style="padding:16px 28px;"><table width="100%%" cellspacing="0" cellpadding="8" style="background-color:#fafafa;border:1px solid #e4e4e7;border-radius:8px;font-size:13px;"><tr><td style="color:#52525b;">Invoice</td><td align="right" style="font-weight:600;color:#18181b;">%s</td></tr><tr><td style="color:#52525b;">Tax</td><td align="right" style="color:#52525b;">%s</td></tr><tr><td style="border-top:1px solid #e4e4e7;font-weight:700;color:#18181b;">Total</td><td align="right" style="border-top:1px solid #e4e4e7;font-weight:700;color:#059669;">%s</td></tr></table></td></tr>`,
				invNo, taxNote, amount,
			))
			textBuf.WriteString(fmt.Sprintf("Invoice: %s | %s | Total: %s\n\n", blk.Meta["invoice_no"], taxNote, blk.Meta["amount"]))

		case "divider":
			htmlBuf.WriteString(`<tr><td style="padding:8px 28px;"><hr style="border:none;border-top:1px solid #e4e4e7;margin:0;"/></td></tr>`)
			textBuf.WriteString("---\n\n")

		case "compliance_footer":
			unsubText := "Manage Preferences / Unsubscribe"
			if strings.EqualFold(locale, "id") {
				unsubText = "Atur Preferensi / Berhenti Berlangganan"
			}
			footerBody := bEsc
			if footerBody == "" {
				footerBody = html.EscapeString(brandName) + " · UU PDP & RFC 8058 Compliant"
			}
			htmlBuf.WriteString(fmt.Sprintf(
				`<tr><td style="background-color:#fafafa;padding:18px 28px;border-top:1px solid #e4e4e7;font-size:12px;color:#71717a;text-align:center;">%s<br/><a href="{{preference_center_url}}" style="color:#059669;">%s</a></td></tr>`,
				footerBody, unsubText,
			))
			textBuf.WriteString(fmt.Sprintf("--\n%s\n%s: {{preference_center_url}}\n", blk.Body, unsubText))
		}
	}

	htmlBuf.WriteString(`</table></td></tr></table></body></html>`)
	compiledHTML := htmlBuf.String()
	nBytes := len([]byte(compiledHTML))

	return CompiledEmailDesign{
		HTML:         compiledHTML,
		Text:         strings.TrimSpace(textBuf.String()),
		HTMLBytes:    nBytes,
		GmailClipped: nBytes > 102400,
		BlockCount:   len(blocks),
	}, nil
}

// ResolveLocation loads an IANA timezone via time.LoadLocation with graceful fixed-offset fallback
// for minimal container environments lacking full tzdata (S4-17).
func ResolveLocation(tzName string) *time.Location {
	tz := strings.TrimSpace(tzName)
	if tz == "" {
		tz = "Asia/Jakarta"
	}
	if loc, err := time.LoadLocation(tz); err == nil {
		return loc
	}
	switch tz {
	case "Asia/Jakarta", "Asia/Bangkok", "Asia/Ho_Chi_Minh":
		return time.FixedZone(tz, 7*3600)
	case "Asia/Makassar", "Asia/Singapore", "Asia/Kuala_Lumpur", "Asia/Manila":
		return time.FixedZone(tz, 8*3600)
	case "Asia/Jayapura", "Asia/Tokyo":
		return time.FixedZone(tz, 9*3600)
	case "America/New_York":
		return time.FixedZone(tz, -5*3600)
	case "Europe/London", "UTC":
		return time.UTC
	default:
		return time.FixedZone("Asia/Jakarta", 7*3600)
	}
}

// ComputeSTOPredictions produces a 24-hour individualized AI Send-Time Optimization delivery plan.
func ComputeSTOPredictions(recipients []string, tzName string, historicalHours map[string]int) (STOPlan, error) {
	if len(recipients) == 0 {
		return STOPlan{}, errors.New("at least one recipient email is required")
	}
	tzName = strings.TrimSpace(tzName)
	if tzName == "" {
		tzName = "Asia/Jakarta"
	}
	loc := ResolveLocation(tzName)

	now := time.Now().UTC()
	nowLocal := now.In(loc)
	slots := make([]RecipientSTOSlot, 0, len(recipients))
	historicalMatched := 0

	// Typical SEA & Global high-engagement local inbox hours
	defaultWindows := []int{9, 10, 13, 19, 20}

	for _, raw := range recipients {
		email := strings.ToLower(strings.TrimSpace(raw))
		if email == "" || !strings.Contains(email, "@") {
			continue
		}
		var recHour, conf int
		var rationale string
		if histHr, ok := historicalHours[email]; ok && histHr >= 0 && histHr <= 23 {
			recHour = histHr
			conf = 91
			historicalMatched++
			rationale = fmt.Sprintf("Matched historical personal open peak at %02d:00 (%s)", histHr, tzName)
		} else {
			// Deterministic cohort assignment balancing load across prime inbox windows
			sum := sha256.Sum256([]byte(email))
			recHour = defaultWindows[int(sum[0])%len(defaultWindows)]
			conf = 76
			rationale = fmt.Sprintf("Regional %s cohort prime window (%02d:00 local) — staggered to avoid ISP bursts", tzName, recHour)
		}

		// Compute next UTC timestamp matching recHour in target IANA/DST timezone
		candidateLocal := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), recHour, 0, 0, 0, loc)
		if !candidateLocal.After(nowLocal) {
			candidateLocal = candidateLocal.AddDate(0, 0, 1)
		}
		candidate := candidateLocal.UTC()
		slots = append(slots, RecipientSTOSlot{
			Email:           email,
			RecommendedHour: recHour,
			ScheduledAtUTC:  candidate,
			ConfidencePct:   conf,
			Rationale:       rationale,
		})
	}
	if len(slots) == 0 {
		return STOPlan{}, errors.New("no valid recipient email addresses found")
	}

	lift := 14.5
	if historicalMatched > 0 {
		lift += math.Min(11.5, float64(historicalMatched)/float64(len(slots))*11.5)
	}
	return STOPlan{
		Timezone:            tzName,
		TotalRecipients:     len(slots),
		ExpectedOpenLiftPct: math.Round(lift*10) / 10,
		WindowHours:         24,
		Slots:               slots,
		GeneratedAt:         now,
	}, nil
}

// --- 2. Self-Service Tax Profile, Spend Caps & Usage Forecast ---

func (m *Manager) GetTaxProfile(workspaceID string) TaxProfile {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if tp, ok := m.taxProfiles[workspaceID]; ok {
		return *tp
	}
	return TaxProfile{WorkspaceID: workspaceID, IsPKP: false, UpdatedAt: time.Now().UTC()}
}

func (m *Manager) SaveTaxProfile(tp TaxProfile) (TaxProfile, error) {
	if strings.TrimSpace(tp.WorkspaceID) == "" || strings.TrimSpace(tp.CompanyLegalName) == "" {
		return TaxProfile{}, errors.New("workspace_id and company_legal_name are required")
	}
	digits := strings.NewReplacer(".", "", "-", "", " ", "").Replace(strings.TrimSpace(tp.NPWP16))
	if tp.IsPKP && !npwpDigitsRe.MatchString(digits) {
		return TaxProfile{}, errors.New("PKP Indonesian NPWP/NIK must be 15 or 16 ASCII digits")
	}
	tp.NPWP16 = digits
	tp.UpdatedAt = time.Now().UTC()
	cp := tp
	m.mu.Lock()
	m.taxProfiles[cp.WorkspaceID] = &cp
	m.mu.Unlock()
	return cp, nil
}

func (m *Manager) GetSpendCap(workspaceID, currency string) SpendCapPolicy {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if sc, ok := m.spendCaps[workspaceID]; ok {
		return *sc
	}
	if currency == "" {
		currency = "IDR"
	}
	return SpendCapPolicy{
		WorkspaceID: workspaceID, Enabled: false, Currency: currency,
		HardCapMinor: 1000000, AlertAtPct: 80, PauseBroadcastsOnCap: true, UpdatedAt: time.Now().UTC(),
	}
}

func (m *Manager) SaveSpendCap(sc SpendCapPolicy) (SpendCapPolicy, error) {
	if strings.TrimSpace(sc.WorkspaceID) == "" || sc.HardCapMinor < 0 {
		return SpendCapPolicy{}, errors.New("valid workspace_id and non-negative hard_cap_minor required")
	}
	if sc.AlertAtPct <= 0 || sc.AlertAtPct > 100 {
		sc.AlertAtPct = 80
	}
	if sc.Currency == "" {
		sc.Currency = "IDR"
	}
	sc.UpdatedAt = time.Now().UTC()
	cp := sc
	m.mu.Lock()
	m.spendCaps[cp.WorkspaceID] = &cp
	m.mu.Unlock()
	return cp, nil
}

func ComputeBillingForecast(plan billing.Plan, sub billing.Subscription, usage billing.UsageMeter, capPolicy SpendCapPolicy, dayOfMonth int) BillingForecast {
	if dayOfMonth < 1 {
		dayOfMonth = 1
	}
	if dayOfMonth > 30 {
		dayOfMonth = 30
	}
	current := usage.TxEmailsSent + usage.MktEmailsSent
	projected := int64(math.Round(float64(current) * (30.0 / float64(dayOfMonth))))
	var projOverage int64
	if projected > plan.IncludedEmails {
		projOverage = projected - plan.IncludedEmails
	}
	overageBlocks := int64(math.Ceil(float64(projOverage) / 1000.0))

	var subtotal, overage, tax int64
	if sub.Currency == "IDR" {
		subtotal = plan.PriceIDR
		overage = overageBlocks * plan.OveragePer1kIDR
		// PMK 131/2024: 11% effective PPN (12% x 11/12)
		tax = int64(math.Round(float64(subtotal+overage) * 0.11))
	} else {
		subtotal = plan.PriceUSDCents
		overage = overageBlocks * plan.OveragePer1kCents
	}
	total := subtotal + overage + tax

	var utilPct float64
	var warn, exceeded bool
	if capPolicy.Enabled && capPolicy.HardCapMinor > 0 && strings.EqualFold(capPolicy.Currency, sub.Currency) {
		utilPct = math.Round(float64(total)*1000.0/float64(capPolicy.HardCapMinor)) / 10.0
		warn = utilPct >= float64(capPolicy.AlertAtPct)
		exceeded = total >= capPolicy.HardCapMinor
	}

	return BillingForecast{
		WorkspaceID:            sub.WorkspaceID,
		PlanCode:               sub.PlanCode,
		Currency:               sub.Currency,
		PeriodMonth:            usage.PeriodMonth,
		DayOfMonth:             dayOfMonth,
		CurrentEmails:          current,
		IncludedEmails:         plan.IncludedEmails,
		ProjectedTotalEmails:   projected,
		ProjectedOverageEmails: projOverage,
		ProjectedSubtotalMinor: subtotal,
		ProjectedOverageMinor:  overage,
		ProjectedTaxMinor:      tax,
		ProjectedTotalMinor:    total,
		SpendCapUtilizationPct: utilPct,
		CapWarning:             warn,
		CapExceeded:            exceeded,
	}
}

// CheckSpendCap evaluates live SpendCapPolicy on the send path, matching policy currency cleanly (S4-05).
func (m *Manager) CheckSpendCap(workspaceID, streamType string, plan billing.Plan, sub billing.Subscription, usage billing.UsageMeter) (blocked bool, reason string) {
	capPolicy := m.GetSpendCap(workspaceID, sub.Currency)
	if !capPolicy.Enabled || capPolicy.HardCapMinor <= 0 || !strings.EqualFold(capPolicy.Currency, sub.Currency) {
		return false, ""
	}
	if capPolicy.PauseBroadcastsOnCap && streamType != "broadcast" {
		return false, ""
	}
	current := usage.TxEmailsSent + usage.MktEmailsSent
	var overageEmails int64
	if current > plan.IncludedEmails {
		overageEmails = current - plan.IncludedEmails
	}
	overageBlocks := int64(math.Ceil(float64(overageEmails) / 1000.0))
	var currentCost int64
	if sub.Currency == "IDR" {
		subTotal := plan.PriceIDR + overageBlocks*plan.OveragePer1kIDR
		currentCost = subTotal + int64(math.Round(float64(subTotal)*0.11))
	} else {
		currentCost = plan.PriceUSDCents + overageBlocks*plan.OveragePer1kCents
	}
	if currentCost >= capPolicy.HardCapMinor {
		return true, fmt.Sprintf("Monthly spend cap reached (%d >= %d %s)", currentCost, capPolicy.HardCapMinor, sub.Currency)
	}
	return false, ""
}

// --- 3. SIEM Audit Log Exporter (CSV / NDJSON / CEF) & MCP AI-Agent Manifest ---

func ExportAuditLogs(entries []enterprise.AuditEntry, format string) (contentType, filename, body string) {
	f := strings.ToLower(strings.TrimSpace(format))
	switch f {
	case "ndjson", "jsonl":
		var sb strings.Builder
		for _, e := range entries {
			b, _ := json.Marshal(e)
			sb.Write(b)
			sb.WriteByte('\n')
		}
		return "application/x-ndjson", "sendit-audit-siem.ndjson", sb.String()

	case "cef":
		var sb strings.Builder
		for _, e := range entries {
			hashPrefix := e.EntryHash
			if len(hashPrefix) > 16 {
				hashPrefix = hashPrefix[:16]
			}
			// ArcSight / Splunk / QRadar Common Event Format (CEF:0) with proper escaping
			sb.WriteString(fmt.Sprintf("CEF:0|SendIt|EmailSaaS|1.0|%s|%s|5|suser=%s cs1=%s cs2=%s msg=%s rt=%d\n",
				escapeCEFHeader(e.Action), escapeCEFHeader(e.Action),
				escapeCEFExt(e.Actor), escapeCEFExt(e.Resource), escapeCEFExt(hashPrefix),
				escapeCEFExt(e.Detail), e.Timestamp.UnixMilli()))
		}
		return "text/plain; charset=utf-8", "sendit-audit-siem.cef", sb.String()

	default: // CSV
		var sb strings.Builder
		w := csv.NewWriter(&sb)
		_ = w.Write([]string{"sequence", "timestamp", "workspace_id", "actor", "action", "resource", "detail", "entry_hash", "prev_hash"})
		for _, e := range entries {
			_ = w.Write([]string{
				fmt.Sprintf("%d", e.Sequence),
				e.Timestamp.UTC().Format(time.RFC3339),
				neutralizeCSVCell(e.WorkspaceID), neutralizeCSVCell(e.Actor), neutralizeCSVCell(e.Action),
				neutralizeCSVCell(e.Resource), neutralizeCSVCell(e.Detail), e.EntryHash, e.PrevHash,
			})
		}
		w.Flush()
		return "text/csv; charset=utf-8", "sendit-audit-siem.csv", sb.String()
	}
}

func escapeCEFHeader(s string) string {
	return strings.NewReplacer(`\`, `\\`, `|`, `\|`, "\r", " ", "\n", " ").Replace(s)
}

func escapeCEFExt(s string) string {
	return strings.NewReplacer(`\`, `\\`, `=`, `\=`, "\r", " ", "\n", " ").Replace(s)
}

func neutralizeCSVCell(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	}
	return s
}

func BuildMCPManifest(baseURL, workspaceID string) map[string]any {
	sum := sha256.Sum256([]byte(workspaceID + "|" + baseURL))
	return map[string]any{
		"schema_version": "mcp-2025-11",
		"server_name":    "send-it-email-mcp",
		"workspace_id":   workspaceID,
		"endpoint_base":  baseURL,
		"fingerprint":    hex.EncodeToString(sum[:8]),
		"recommended_scopes": []string{"emails:send", "guard:check"},
		"tools": []map[string]any{
			{
				"name":        "send_transactional_email",
				"method":      "POST",
				"path":        "/v1/emails",
				"description": "Send a guarded transactional email or versioned multi-locale template (supports options.sandbox=true for safe agent testing).",
			},
			{
				"name":        "evaluate_email_guard",
				"method":      "POST",
				"path":        "/v1/guard/check",
				"description": "Pre-send spam, phishing, and DNS authentication check via 4-Layer Send-It Guard before dispatch.",
			},
			{
				"name":        "inspect_sandbox_inbox",
				"method":      "GET",
				"path":        "/v1/sandbox/messages",
				"description": "Read captured test emails & OTP codes from the workspace Virtual Sandbox Inbox.",
			},
			{
				"name":        "verify_recipient_email",
				"method":      "POST",
				"path":        "/v1/verify",
				"description": "Deep syntax, MX, disposable domain, and catch-all verification prior to sending.",
			},
		},
		"mcp_client_config": map[string]any{
			"mcpServers": map[string]any{
				"send-it": map[string]any{
					"url": baseURL + "/v1/developer/mcp-manifest",
					"headers": map[string]string{
						"Authorization": "Bearer sk_live_SCOPED_AGENT_KEY",
					},
				},
			},
		},
	}
}
