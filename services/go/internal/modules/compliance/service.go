package compliance

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/send-it/sendit-core/internal/infrastructure/config"
)

var (
	shapingDomainRe = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9.-]{0,251}[a-z0-9])?$`)
	shapingRateRe   = regexp.MustCompile(`^[1-9][0-9]{0,5}/[smhd]$`)
	shapingBackoffRe = regexp.MustCompile(`^[1-9][0-9]{0,4}[smhd]$`)
)

// Protected Indonesian & Global high-value brands checked by the Brand Lookalike Detector.
var protectedBrands = []string{
	"bca", "klikbca", "mandiri", "livin", "bri", "brimo", "bni", "bsi",
	"tokopedia", "shopee", "bukalapak", "lazada", "gojek", "gopay", "grab", "ovo", "dana",
	"telkomsel", "indosat", "pajak", "coretax", "komdigi",
	"google", "gmail", "microsoft", "outlook", "apple", "icloud", "paypal", "stripe", "amazon",
}

var disposableSignupDomains = map[string]bool{
	"mailinator.com": true, "tempmail.com": true, "yopmail.com": true,
	"guerrillamail.com": true, "10minutemail.com": true, "sharklasers.com": true,
}

// --- 1. Tenant KYC, Signup Risk Scoring & Brand Lookalike Detector ---

type KYCApplication struct {
	ID                  string    `json:"id"`
	WorkspaceID         string    `json:"workspace_id"`
	CompanyName         string    `json:"company_name"`
	SignupEmail         string    `json:"signup_email"`
	SendingDomain       string    `json:"sending_domain"`
	Country             string    `json:"country"`
	PaymentBINCountry   string    `json:"payment_bin_country"`
	TaxIDNumber         string    `json:"tax_id_number"` // Indonesia NIB/NPWP or Global EIN
	SignupIP            string    `json:"signup_ip"`
	IsVPNOrTor          bool      `json:"is_vpn_or_tor"`
	DomainAgeDays       int       `json:"domain_age_days"`
	ExpectedMonthlyVol  int       `json:"expected_monthly_volume"`
	UseCase             string    `json:"use_case"` // transactional | broadcast | both
	FraudScore          int       `json:"fraud_score"` // 0..100
	RiskLevel           string    `json:"risk_level"`  // low | medium | high | critical
	RiskSignals         []string  `json:"risk_signals"`
	LookalikeBrand      string    `json:"lookalike_brand,omitempty"`
	Status              string    `json:"status"` // pending_review | approved_graduated | more_info_requested | rejected_banned
	GraduatedTier       string    `json:"graduated_tier,omitempty"`
	ReviewedBy          string    `json:"reviewed_by,omitempty"`
	ReviewNote          string    `json:"review_note,omitempty"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

type BrandCheckResult struct {
	Domain       string `json:"domain"`
	IsLookalike  bool   `json:"is_lookalike"`
	MatchedBrand string `json:"matched_brand,omitempty"`
	Reason       string `json:"reason"`
	RiskScore    int    `json:"risk_score"`
}

// --- 2. KumoMTA Live Queue Inspector, Traffic Shaping & Postmaster/SNDS Radar ---

type MTAQueueSnapshot struct {
	QueueName       string    `json:"queue_name"` // campaign:tenant@routing_domain
	WorkspaceID     string    `json:"workspace_id"`
	RoutingDomain   string    `json:"routing_domain"`
	ReadyCount      int       `json:"ready_count"`
	ScheduledCount  int       `json:"scheduled_count"`
	DeferredCount   int       `json:"deferred_count"`
	LastSMTPCode    string    `json:"last_smtp_code"`
	LastSMTPMessage string    `json:"last_smtp_message"`
	State           string    `json:"state"` // active | suspended
	UpdatedAt       time.Time `json:"updated_at"`
}

type TrafficShapingRule struct {
	MXDomain             string    `json:"mx_domain"`
	MaxConnectionRate    string    `json:"max_connection_rate"` // e.g. "20/m"
	MaxConcurrent        int       `json:"max_concurrent"`
	MaxDeliveriesPerConn int       `json:"max_deliveries_per_conn"`
	RetryBackoff         string    `json:"retry_backoff"`
	UpdatedBy            string    `json:"updated_by"`
	UpdatedAt            time.Time `json:"updated_at"`
}

type PostmasterMetric struct {
	Domain             string    `json:"domain"`
	WorkspaceID        string    `json:"workspace_id"`
	DomainReputation   string    `json:"domain_reputation"` // HIGH | MEDIUM | LOW | BAD
	IPReputation       string    `json:"ip_reputation"`     // HIGH | MEDIUM | LOW | BAD
	SpamRatePct        float64   `json:"spam_rate_pct"`     // Google enforces < 0.30%
	DKIMPassPct        float64   `json:"dkim_pass_pct"`
	SPFPassPct         float64   `json:"spf_pass_pct"`
	DMARCPassPct       float64   `json:"dmarc_pass_pct"`
	TLSEncryptedPct    float64   `json:"tls_encrypted_pct"`
	FeedbackIDCount    int       `json:"feedback_id_complaints"`
	GoogleCompliant    bool      `json:"google_compliant"`
	Date               string    `json:"date"`
	UpdatedAt          time.Time `json:"updated_at"`
}

type SNDSMetric struct {
	IPAddress        string    `json:"ip_address"`
	PoolName         string    `json:"pool_name"`
	Color            string    `json:"color"` // green | yellow | red
	ComplaintRatePct float64   `json:"complaint_rate_pct"`
	SpamTrapHits     int       `json:"spam_trap_hits"`
	FilterResult     string    `json:"filter_result"`
	SampleVolume     int       `json:"sample_volume"`
	TrapAlarm        bool      `json:"trap_alarm"`
	Date             string    `json:"date"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// --- 3. UU PDP 3x24h Breach War Room, DSAR Certificates, Legal Hold & Status Publisher ---

type BreachIncident struct {
	ID                   string    `json:"id"`
	Title                string    `json:"title"`
	Severity             string    `json:"severity"` // high | critical
	AffectedWorkspaces   []string  `json:"affected_workspaces"`
	ExposedDataTypes     []string  `json:"exposed_data_types"`
	Summary              string    `json:"summary"`
	MitigationSteps      string    `json:"mitigation_steps"`
	DiscoveredAt         time.Time `json:"discovered_at"`
	StatutoryDeadline    time.Time `json:"statutory_deadline"` // DiscoveredAt + 72h (UU PDP Article 46: 3x24 hours)
	NotifiedSubjects     bool      `json:"notified_subjects"`
	NotifiedKomdigi      bool      `json:"notified_komdigi"`
	NotifiedBSSN         bool      `json:"notified_bssn"`
	Status               string    `json:"status"` // active_countdown | notified | closed
	DeclaredBy           string    `json:"declared_by"`
	NoticeDataSubjectID  string    `json:"notice_data_subject_id"`
	NoticeRegulatorID    string    `json:"notice_regulator_id"`
	NoticeControllerEN   string    `json:"notice_controller_en"`
	UpdatedAt            time.Time `json:"updated_at"`
}

type DSARRequest struct {
	ID                 string     `json:"id"`
	WorkspaceID        string     `json:"workspace_id"`
	SubjectEmail       string     `json:"subject_email"`
	RequestType        string     `json:"request_type"` // access | rectification | portability | erasure
	Regime             string     `json:"regime"`       // UU_PDP | GDPR
	Status             string     `json:"status"`       // pending | fulfilled | blocked_legal_hold
	CertificateID      string     `json:"certificate_id,omitempty"`
	ErasureProofSHA256 string     `json:"erasure_proof_sha256,omitempty"`
	FulfilledBy        string     `json:"fulfilled_by,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
	FulfilledAt        *time.Time `json:"fulfilled_at,omitempty"`
}

type LegalHold struct {
	ID            string     `json:"id"`
	WorkspaceID   string     `json:"workspace_id"`
	Authority     string     `json:"authority"` // PSE Komdigi | BSSN | Court Order | Law Enforcement
	ReferenceCode string     `json:"reference_code"`
	Reason        string     `json:"reason"`
	Active        bool       `json:"active"`
	PlacedBy      string     `json:"placed_by"`
	LiftedBy      string     `json:"lifted_by,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	LiftedAt      *time.Time `json:"lifted_at,omitempty"`
}

type StatusIncident struct {
	ID                 string     `json:"id"`
	Title              string     `json:"title"`
	Message            string     `json:"message"`
	Severity           string     `json:"severity"` // maintenance | degraded | major_outage
	AffectedComponents []string   `json:"affected_components"`
	Active             bool       `json:"active"`
	PublishedBy        string     `json:"published_by"`
	CreatedAt          time.Time  `json:"created_at"`
	ResolvedAt         *time.Time `json:"resolved_at,omitempty"`
}

type Manager struct {
	mu               sync.RWMutex
	kycApps          map[string]*KYCApplication
	bannedFingerprints map[string]string
	queues           map[string]*MTAQueueSnapshot
	shaping          map[string]*TrafficShapingRule
	postmaster       map[string]*PostmasterMetric
	snds             map[string]*SNDSMetric
	breaches         map[string]*BreachIncident
	dsars            map[string]*DSARRequest
	legalHolds       map[string]*LegalHold
	incidents        map[string]*StatusIncident
}

func NewManager() *Manager {
	m := &Manager{
		kycApps:            make(map[string]*KYCApplication),
		bannedFingerprints: make(map[string]string),
		queues:             make(map[string]*MTAQueueSnapshot),
		shaping:            make(map[string]*TrafficShapingRule),
		postmaster:         make(map[string]*PostmasterMetric),
		snds:               make(map[string]*SNDSMetric),
		breaches:           make(map[string]*BreachIncident),
		dsars:              make(map[string]*DSARRequest),
		legalHolds:         make(map[string]*LegalHold),
		incidents:          make(map[string]*StatusIncident),
	}
	if config.DevSeedsEnabled() {
		m.seedDefaults()
	}
	return m
}

func newID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func (m *Manager) seedDefaults() {
	now := time.Now().UTC()
	today := now.Format("2006-01-02")

	// Seed realistic KYC vetting queue (1 clean Indonesian enterprise + 1 high-risk brand lookalike)
	_, _ = m.SubmitKYC(KYCApplication{
		ID: "kyc_id_fintech_01", WorkspaceID: "ws_nusantara_pay",
		CompanyName: "PT Nusantara Pay Digital", SignupEmail: "ops@nusantarapay.co.id",
		SendingDomain: "mail.nusantarapay.co.id", Country: "ID", PaymentBINCountry: "ID",
		TaxIDNumber: "0123456789012345", SignupIP: "103.28.14.9", IsVPNOrTor: false,
		DomainAgeDays: 420, ExpectedMonthlyVol: 150000, UseCase: "transactional",
	})
	_, _ = m.SubmitKYC(KYCApplication{
		ID: "kyc_suspect_phish_02", WorkspaceID: "ws_risky_88",
		CompanyName: "Verify Account Global", SignupEmail: "admin@yopmail.com",
		SendingDomain: "bca-verifikasi-akun.xyz", Country: "ID", PaymentBINCountry: "US",
		TaxIDNumber: "", SignupIP: "185.220.101.4", IsVPNOrTor: true,
		DomainAgeDays: 3, ExpectedMonthlyVol: 250000, UseCase: "broadcast",
	})

	// Seed KumoMTA live queues
	qSeed := []MTAQueueSnapshot{
		{
			QueueName: "tx-default:ws_demo_01@gmail.com", WorkspaceID: "ws_demo_01", RoutingDomain: "gmail.com",
			ReadyCount: 14, ScheduledCount: 2, DeferredCount: 0,
			LastSMTPCode: "250 2.0.0", LastSMTPMessage: "OK gsmtp", State: "active", UpdatedAt: now,
		},
		{
			QueueName: "mkt-promo:ws_demo_01@outlook.com", WorkspaceID: "ws_demo_01", RoutingDomain: "outlook.com",
			ReadyCount: 85, ScheduledCount: 120, DeferredCount: 19,
			LastSMTPCode: "451 4.7.650", LastSMTPMessage: "The mail server has been temporarily rate limited", State: "active", UpdatedAt: now,
		},
		{
			QueueName: "tx-default:ws_nusantara_pay@yahoo.com", WorkspaceID: "ws_nusantara_pay", RoutingDomain: "yahoo.com",
			ReadyCount: 6, ScheduledCount: 0, DeferredCount: 0,
			LastSMTPCode: "250 ok", LastSMTPMessage: "dirdel", State: "active", UpdatedAt: now,
		},
	}
	for i := range qSeed {
		cp := qSeed[i]
		m.queues[cp.QueueName] = &cp
	}

	// Seed KumoMTA per-MX traffic shaping policies
	sSeed := []TrafficShapingRule{
		{MXDomain: "gmail.com", MaxConnectionRate: "60/m", MaxConcurrent: 20, MaxDeliveriesPerConn: 50, RetryBackoff: "10m", UpdatedBy: "system", UpdatedAt: now},
		{MXDomain: "outlook.com", MaxConnectionRate: "30/m", MaxConcurrent: 10, MaxDeliveriesPerConn: 25, RetryBackoff: "15m", UpdatedBy: "system", UpdatedAt: now},
		{MXDomain: "yahoo.com", MaxConnectionRate: "25/m", MaxConcurrent: 8, MaxDeliveriesPerConn: 20, RetryBackoff: "15m", UpdatedBy: "system", UpdatedAt: now},
		{MXDomain: "telkom.net", MaxConnectionRate: "15/m", MaxConcurrent: 5, MaxDeliveriesPerConn: 15, RetryBackoff: "20m", UpdatedBy: "system", UpdatedAt: now},
	}
	for i := range sSeed {
		cp := sSeed[i]
		m.shaping[cp.MXDomain] = &cp
	}

	// Seed Google Postmaster Tools v2 & Microsoft SNDS Telemetry
	m.postmaster["send-it.io"] = &PostmasterMetric{
		Domain: "send-it.io", WorkspaceID: "ws_demo_01", DomainReputation: "HIGH", IPReputation: "HIGH",
		SpamRatePct: 0.04, DKIMPassPct: 99.8, SPFPassPct: 99.5, DMARCPassPct: 99.4, TLSEncryptedPct: 100.0,
		FeedbackIDCount: 2, GoogleCompliant: true, Date: today, UpdatedAt: now,
	}
	m.snds["198.51.100.10"] = &SNDSMetric{
		IPAddress: "198.51.100.10", PoolName: "pool_tx_shared_warm", Color: "green",
		ComplaintRatePct: 0.02, SpamTrapHits: 0, FilterResult: "Normal delivery (<10% junked)",
		SampleVolume: 48200, TrapAlarm: false, Date: today, UpdatedAt: now,
	}
	m.snds["198.51.100.20"] = &SNDSMetric{
		IPAddress: "198.51.100.20", PoolName: "pool_mkt_shared_warm", Color: "yellow",
		ComplaintRatePct: 0.14, SpamTrapHits: 1, FilterResult: "Mixed traffic — monitor list hygiene",
		SampleVolume: 31500, TrapAlarm: true, Date: today, UpdatedAt: now,
	}
}

// --- Brand Impersonation / Lookalike Detector ---

func normalizeHomoglyphs(s string) string {
	r := strings.NewReplacer(
		"0", "o", "1", "l", "3", "e", "4", "a", "5", "s", "7", "t", "@", "a",
	)
	return r.Replace(strings.ToLower(strings.TrimSpace(s)))
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	la, lb := len(ra), len(rb)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}
	prev := make([]int, lb+1)
	curr := make([]int, lb+1)
	for j := 0; j <= lb; j++ {
		prev[j] = j
	}
	for i := 1; i <= la; i++ {
		curr[0] = i
		for j := 1; j <= lb; j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			del := prev[j] + 1
			ins := curr[j-1] + 1
			sub := prev[j-1] + cost
			m := del
			if ins < m {
				m = ins
			}
			if sub < m {
				m = sub
			}
			curr[j] = m
		}
		prev, curr = curr, prev
	}
	return prev[lb]
}

// CheckBrandLookalike detects homoglyph/typo/impersonation domains targeting high-value ID & Global brands.
func CheckBrandLookalike(domain string) BrandCheckResult {
	clean := strings.ToLower(strings.TrimSpace(domain))
	if clean == "" {
		return BrandCheckResult{Domain: clean, Reason: "empty domain"}
	}
	labels := strings.Split(clean, ".")

	for _, brand := range protectedBrands {
		// Exact official root domain (e.g. bca.co.id / google.com) is flagged for manual brand ownership proof only if suspicious prefix/suffix exists
		if clean == brand+".com" || clean == brand+".co.id" || clean == brand+".id" {
			return BrandCheckResult{Domain: clean, IsLookalike: false, Reason: "Official brand root domain (requires DNS TXT ownership proof)", RiskScore: 0}
		}
		// Check hyphenated phishing patterns e.g. "bca-verifikasi-akun.xyz", "g00gle-login.net"
		for _, lbl := range labels {
			switch lbl {
			case "com", "co", "id", "net", "org", "xyz", "io", "mail", "smtp", "mx", "email", "news", "info", "app", "api", "dev", "www", "notify":
				continue
			}
			normLbl := normalizeHomoglyphs(lbl)
			parts := strings.Split(normLbl, "-")
			for _, tok := range parts {
				if tok == brand && len(parts) > 1 {
					return BrandCheckResult{
						Domain: clean, IsLookalike: true, MatchedBrand: brand,
						Reason:    fmt.Sprintf("Compound impersonation token '%s' targeting protected brand '%s'", lbl, brand),
						RiskScore: 45,
					}
				}
				if len(brand) >= 5 && len(tok) >= 4 && tok != brand && levenshtein(tok, brand) <= 1 {
					return BrandCheckResult{
						Domain: clean, IsLookalike: true, MatchedBrand: brand,
						Reason:    fmt.Sprintf("Homoglyph/typosquat token '%s' closely mimics brand '%s' (edit distance 1)", lbl, brand),
						RiskScore: 45,
					}
				}
			}
			if len(brand) >= 5 && !strings.HasSuffix(clean, "."+brand+".com") && !strings.HasSuffix(clean, "."+brand+".co.id") {
				// Avoid false positives like "livingroom.com" ("livin") or "pineapple.com" ("apple"):
				// require exact label/token match or brand + phishing lure affix (S4-19).
				if normLbl == brand {
					return BrandCheckResult{
						Domain: clean, IsLookalike: true, MatchedBrand: brand,
						Reason:    fmt.Sprintf("Domain uses protected brand label '%s' on third-party TLD", brand),
						RiskScore: 40,
					}
				}
				phishAffixes := []string{"login", "verify", "verifikasi", "secure", "akun", "auth", "otp", "support", "bank", "pay", "update", "official", "promo", "care", "help", "cs", "id"}
				if strings.HasPrefix(normLbl, brand) || strings.HasSuffix(normLbl, brand) {
					remainder := strings.TrimPrefix(strings.TrimSuffix(normLbl, brand), brand)
					for _, affix := range phishAffixes {
						if remainder == affix || strings.Contains(remainder, affix) {
							return BrandCheckResult{
								Domain: clean, IsLookalike: true, MatchedBrand: brand,
								Reason:    fmt.Sprintf("Domain label '%s' combines protected brand '%s' with phishing lure '%s'", lbl, brand, affix),
								RiskScore: 42,
							}
						}
					}
				}
			}
		}
	}
	return BrandCheckResult{Domain: clean, IsLookalike: false, Reason: "No brand lookalike impersonation detected", RiskScore: 0}
}

// --- 1. KYC Vetting Methods ---

func (m *Manager) SubmitKYC(app KYCApplication) (KYCApplication, error) {
	if strings.TrimSpace(app.WorkspaceID) == "" || strings.TrimSpace(app.CompanyName) == "" {
		return KYCApplication{}, errors.New("workspace_id and company_name are required")
	}
	now := time.Now().UTC()
	if app.ID == "" {
		app.ID = newID("kyc")
	}
	score := 0
	signals := make([]string, 0)

	// Check banned fingerprint registry first
	m.mu.RLock()
	if reason, banned := m.bannedFingerprints[strings.ToLower(strings.TrimSpace(app.SendingDomain))]; banned {
		score = 100
		signals = append(signals, "BANNED_DOMAIN_FINGERPRINT: "+reason)
	}
	m.mu.RUnlock()

	if at := strings.LastIndex(app.SignupEmail, "@"); at >= 0 {
		dom := strings.ToLower(strings.TrimSpace(app.SignupEmail[at+1:]))
		if disposableSignupDomains[dom] {
			score += 35
			signals = append(signals, "Disposable signup email domain: "+dom)
		}
	}
	if app.IsVPNOrTor {
		score += 25
		signals = append(signals, "Signup originated from VPN / Tor / Datacenter exit node")
	}
	if app.Country != "" && app.PaymentBINCountry != "" && !strings.EqualFold(app.Country, app.PaymentBINCountry) {
		score += 20
		signals = append(signals, fmt.Sprintf("Payment BIN (%s) mismatches signup country (%s)", app.PaymentBINCountry, app.Country))
	}
	if app.DomainAgeDays > 0 && app.DomainAgeDays < 30 {
		score += 15
		signals = append(signals, fmt.Sprintf("Newly registered sending domain (%d days old)", app.DomainAgeDays))
	}
	if strings.TrimSpace(app.TaxIDNumber) == "" && app.ExpectedMonthlyVol >= 50000 {
		score += 15
		signals = append(signals, "Missing NIB/NPWP/Tax ID for high-volume tier")
	}

	look := CheckBrandLookalike(app.SendingDomain)
	if look.IsLookalike {
		score += look.RiskScore
		app.LookalikeBrand = look.MatchedBrand
		signals = append(signals, "BRAND_LOOKALIKE: "+look.Reason)
	}

	if score > 100 {
		score = 100
	}
	app.FraudScore = score
	app.RiskSignals = signals
	switch {
	case score >= 75:
		app.RiskLevel = "critical"
	case score >= 50:
		app.RiskLevel = "high"
	case score >= 25:
		app.RiskLevel = "medium"
	default:
		app.RiskLevel = "low"
	}
	if app.Status == "" {
		app.Status = "pending_review"
	}
	app.CreatedAt = now
	app.UpdatedAt = now

	cp := app
	m.mu.Lock()
	m.kycApps[cp.ID] = &cp
	m.mu.Unlock()
	return cp, nil
}

func (m *Manager) ListKYC(statusFilter string) []KYCApplication {
	m.mu.RLock()
	defer m.mu.RUnlock()
	st := strings.ToLower(strings.TrimSpace(statusFilter))
	out := make([]KYCApplication, 0, len(m.kycApps))
	for _, a := range m.kycApps {
		if st != "" && st != "all" && strings.ToLower(a.Status) != st {
			continue
		}
		out = append(out, *a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].FraudScore > out[j].FraudScore })
	return out
}

func (m *Manager) PendingKYCCount() int {
	return len(m.ListKYC("pending_review"))
}

func (m *Manager) DecideKYC(id, decision, targetTier, note, actor string) (KYCApplication, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	app, ok := m.kycApps[strings.TrimSpace(id)]
	if !ok {
		return KYCApplication{}, errors.New("KYC application not found")
	}
	switch strings.ToLower(strings.TrimSpace(decision)) {
	case "approve":
		if targetTier == "" {
			targetTier = "T2"
		}
		app.Status = "approved_graduated"
		app.GraduatedTier = strings.ToUpper(targetTier)
	case "request_info":
		app.Status = "more_info_requested"
	case "reject_ban":
		app.Status = "rejected_banned"
		if app.SendingDomain != "" {
			m.bannedFingerprints[strings.ToLower(strings.TrimSpace(app.SendingDomain))] = "Rejected KYC by " + actor + ": " + note
		}
	default:
		return KYCApplication{}, errors.New("decision must be approve, request_info, or reject_ban")
	}
	app.ReviewedBy = actor
	app.ReviewNote = strings.TrimSpace(note)
	app.UpdatedAt = time.Now().UTC()
	return *app, nil
}

// --- 2. KumoMTA Queues, Shaping & Postmaster / SNDS Methods ---

func (m *Manager) ListQueues() []MTAQueueSnapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]MTAQueueSnapshot, 0, len(m.queues))
	for _, q := range m.queues {
		out = append(out, *q)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].QueueName < out[j].QueueName })
	return out
}

func (m *Manager) MutateQueue(queueName, action string) (MTAQueueSnapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	q, ok := m.queues[strings.TrimSpace(queueName)]
	if !ok {
		return MTAQueueSnapshot{}, errors.New("KumoMTA queue not found")
	}
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "suspend":
		q.State = "suspended"
	case "resume":
		q.State = "active"
	case "flush":
		q.ReadyCount += q.DeferredCount
		q.DeferredCount = 0
		q.LastSMTPMessage = "Force-flushed by Deliverability Ops (kcli rebind/flush)"
	case "drop":
		q.ReadyCount = 0
		q.ScheduledCount = 0
		q.DeferredCount = 0
		q.State = "suspended"
		q.LastSMTPMessage = "Queue purged/dropped by Deliverability Ops"
	default:
		return MTAQueueSnapshot{}, errors.New("action must be suspend, resume, flush, or drop")
	}
	q.UpdatedAt = time.Now().UTC()
	cp := *q
	// Forward live queue control command to Native Linux KumoMTA HTTP admin API when configured (S4-09).
	if adminURL := strings.TrimRight(strings.TrimSpace(os.Getenv("KUMOMTA_ADMIN_URL")), "/"); adminURL != "" {
		go forwardKumoMTAAdminAction(adminURL, cp.RoutingDomain, cp.QueueName, strings.ToLower(strings.TrimSpace(action)))
	}
	return cp, nil
}

func forwardKumoMTAAdminAction(baseURL, routingDomain, queueName, action string) {
	var path string
	var payload map[string]any
	switch action {
	case "suspend":
		path = "/api/admin/suspend/v1"
		payload = map[string]any{"domain": routingDomain, "reason": "Suspended via Send-It Admin (" + queueName + ")", "duration": "1h"}
	case "drop":
		path = "/api/admin/bounce/v1"
		payload = map[string]any{"domain": routingDomain, "reason": "Purged via Send-It Admin (" + queueName + ")"}
	case "flush":
		path = "/api/admin/rebind/v1"
		payload = map[string]any{"domain": routingDomain, "reason": "Flushed via Send-It Admin (" + queueName + ")", "data": map[string]any{}}
	default:
		return
	}
	raw, _ := json.Marshal(payload)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+path, bytes.NewReader(raw))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Do(req)
	if err == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 16<<10))
		_ = resp.Body.Close()
	}
}

func (m *Manager) ListTrafficShaping() []TrafficShapingRule {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]TrafficShapingRule, 0, len(m.shaping))
	for _, s := range m.shaping {
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].MXDomain < out[j].MXDomain })
	return out
}

func (m *Manager) UpsertTrafficShaping(rule TrafficShapingRule, actor string) (TrafficShapingRule, error) {
	rule.MXDomain = strings.ToLower(strings.TrimSpace(rule.MXDomain))
	if rule.MXDomain == "" || rule.MaxConcurrent <= 0 {
		return TrafficShapingRule{}, errors.New("mx_domain and positive max_concurrent are required")
	}
	if !shapingDomainRe.MatchString(rule.MXDomain) {
		return TrafficShapingRule{}, errors.New("invalid mx_domain syntax (must be a valid DNS domain name)")
	}
	rule.MaxConnectionRate = strings.TrimSpace(rule.MaxConnectionRate)
	if rule.MaxConnectionRate == "" {
		rule.MaxConnectionRate = "30/m"
	}
	if !shapingRateRe.MatchString(rule.MaxConnectionRate) {
		return TrafficShapingRule{}, errors.New("invalid max_connection_rate (expected format like 30/m, 500/h)")
	}
	if rule.MaxDeliveriesPerConn <= 0 {
		rule.MaxDeliveriesPerConn = 25
	}
	rule.RetryBackoff = strings.TrimSpace(rule.RetryBackoff)
	if rule.RetryBackoff == "" {
		rule.RetryBackoff = "15m"
	}
	if !shapingBackoffRe.MatchString(rule.RetryBackoff) {
		return TrafficShapingRule{}, errors.New("invalid retry_backoff (expected format like 15m, 30s, 1h)")
	}
	rule.UpdatedBy = actor
	rule.UpdatedAt = time.Now().UTC()
	cp := rule
	m.mu.Lock()
	m.shaping[cp.MXDomain] = &cp
	m.mu.Unlock()
	return cp, nil
}

func escapeLuaString(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `'`, `\'`, `"`, `\"`, "\r", "", "\n", "", "\x00", "")
	return r.Replace(s)
}

// RenderKumoMTAShapingLua generates ready-to-reload Native Linux KumoMTA Lua shaping configuration.
func (m *Manager) RenderKumoMTAShapingLua() string {
	rules := m.ListTrafficShaping()
	var sb strings.Builder
	sb.WriteString("-- Auto-generated by Send-It Admin KumoMTA Traffic Shaping Studio\nreturn {\n")
	for _, r := range rules {
		sb.WriteString(fmt.Sprintf("  ['%s'] = {\n    connection_limit = %d,\n    max_connection_rate = '%s',\n    max_deliveries_per_connection = %d,\n    retry_interval = '%s',\n  },\n",
			escapeLuaString(r.MXDomain), r.MaxConcurrent, escapeLuaString(r.MaxConnectionRate), r.MaxDeliveriesPerConn, escapeLuaString(r.RetryBackoff)))
	}
	sb.WriteString("}\n")
	return sb.String()
}

func (m *Manager) ListPostmaster() []PostmasterMetric {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]PostmasterMetric, 0, len(m.postmaster))
	for _, p := range m.postmaster {
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Domain < out[j].Domain })
	return out
}

func (m *Manager) IngestPostmaster(p PostmasterMetric) (PostmasterMetric, error) {
	p.Domain = strings.ToLower(strings.TrimSpace(p.Domain))
	if p.Domain == "" {
		return PostmasterMetric{}, errors.New("domain is required")
	}
	if p.Date == "" {
		p.Date = time.Now().UTC().Format("2006-01-02")
	}
	p.GoogleCompliant = p.SpamRatePct < 0.30 && !strings.EqualFold(p.DomainReputation, "BAD")
	p.UpdatedAt = time.Now().UTC()
	cp := p
	m.mu.Lock()
	m.postmaster[cp.Domain] = &cp
	m.mu.Unlock()
	return cp, nil
}

func (m *Manager) ListSNDS() []SNDSMetric {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]SNDSMetric, 0, len(m.snds))
	for _, s := range m.snds {
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].IPAddress < out[j].IPAddress })
	return out
}

func (m *Manager) IngestSNDS(s SNDSMetric) (SNDSMetric, error) {
	s.IPAddress = strings.TrimSpace(s.IPAddress)
	if s.IPAddress == "" {
		return SNDSMetric{}, errors.New("ip_address is required")
	}
	if s.Date == "" {
		s.Date = time.Now().UTC().Format("2006-01-02")
	}
	s.Color = strings.ToLower(strings.TrimSpace(s.Color))
	if s.Color == "" {
		s.Color = "green"
	}
	s.TrapAlarm = s.SpamTrapHits > 0 || s.Color == "red"
	s.UpdatedAt = time.Now().UTC()
	cp := s
	m.mu.Lock()
	m.snds[cp.IPAddress] = &cp
	m.mu.Unlock()
	return cp, nil
}

// --- 3. UU PDP 3x24h Breach War Room, DSAR Certificates, Legal Hold & Status Publisher ---

func (m *Manager) DeclareBreach(title, severity string, workspaces, dataTypes []string, summary, mitigation, actor string) (BreachIncident, error) {
	if strings.TrimSpace(title) == "" || strings.TrimSpace(summary) == "" {
		return BreachIncident{}, errors.New("title and summary are required to declare a UU PDP breach")
	}
	now := time.Now().UTC()
	deadline := now.Add(72 * time.Hour) // Statutory 3 x 24 hours per UU PDP Article 46
	if severity == "" {
		severity = "high"
	}
	dataList := strings.Join(dataTypes, ", ")
	if dataList == "" {
		dataList = "Email metadata & account contact records"
	}
	wsList := strings.Join(workspaces, ", ")
	if wsList == "" {
		wsList = "platform-wide"
	}

	b := &BreachIncident{
		ID:                 newID("uupdp_br"),
		Title:              strings.TrimSpace(title),
		Severity:           strings.ToLower(strings.TrimSpace(severity)),
		AffectedWorkspaces: workspaces,
		ExposedDataTypes:   dataTypes,
		Summary:            strings.TrimSpace(summary),
		MitigationSteps:    strings.TrimSpace(mitigation),
		DiscoveredAt:       now,
		StatutoryDeadline:  deadline,
		Status:             "active_countdown",
		DeclaredBy:         actor,
		NoticeDataSubjectID: fmt.Sprintf(
			"PEMBERITAHUAN KEGAGALAN PELINDUNGAN DATA PRIBADI (UU PDP Pasal 46): Pada %s UTC, Send-It mendeteksi insiden '%s'. Jenis data terdampak: %s. Langkah mitigasi yang telah dilakukan: %s. Hubungi dpo@send-it.io untuk bantuan lanjut.",
			now.Format(time.RFC3339), title, dataList, mitigation,
		),
		NoticeRegulatorID: fmt.Sprintf(
			"LAPORAN RESMI 3x24 JAM KOMDIGI / OTORITAS PDP & BSSN (UU No. 27/2022 & PP 71/2019): Insiden '%s' (Severity: %s) ditemukan %s UTC, tenggat wajib %s UTC. Workspace terdampak: %s. Data terdampak: %s. Penanganan & pemulihan: %s.",
			title, strings.ToUpper(severity), now.Format(time.RFC3339), deadline.Format(time.RFC3339), wsList, dataList, mitigation,
		),
		NoticeControllerEN: fmt.Sprintf(
			"DATA PROCESSOR BREACH NOTIFICATION (DPA / UU PDP Art. 46 / GDPR Art. 33): Incident '%s' discovered at %s UTC affecting workspace(s): %s. Categories: %s. Containment executed: %s. Statutory 72h regulator deadline: %s UTC.",
			title, now.Format(time.RFC3339), wsList, dataList, mitigation, deadline.Format(time.RFC3339),
		),
		UpdatedAt: now,
	}
	m.mu.Lock()
	m.breaches[b.ID] = b
	m.mu.Unlock()
	return *b, nil
}

func (m *Manager) ListBreaches() []BreachIncident {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]BreachIncident, 0, len(m.breaches))
	for _, b := range m.breaches {
		out = append(out, *b)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DiscoveredAt.After(out[j].DiscoveredAt) })
	return out
}

func (m *Manager) UpdateBreachNotifications(id string, subjects, komdigi, bssn bool, status string) (BreachIncident, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.breaches[strings.TrimSpace(id)]
	if !ok {
		return BreachIncident{}, errors.New("breach incident not found")
	}
	b.NotifiedSubjects = subjects
	b.NotifiedKomdigi = komdigi
	b.NotifiedBSSN = bssn
	if status != "" {
		b.Status = status
	} else if subjects && komdigi {
		b.Status = "notified"
	}
	b.UpdatedAt = time.Now().UTC()
	return *b, nil
}

func (m *Manager) ActiveBreachCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	n := 0
	for _, b := range m.breaches {
		if b.Status == "active_countdown" {
			n++
		}
	}
	return n
}

func (m *Manager) CreateLegalHold(workspaceID, authority, refCode, reason, actor string) (LegalHold, error) {
	if strings.TrimSpace(workspaceID) == "" || strings.TrimSpace(refCode) == "" || strings.TrimSpace(reason) == "" {
		return LegalHold{}, errors.New("workspace_id, reference_code, and reason are required for Legal Hold")
	}
	if authority == "" {
		authority = "PSE Komdigi"
	}
	lh := &LegalHold{
		ID:            newID("hold"),
		WorkspaceID:   strings.TrimSpace(workspaceID),
		Authority:     strings.TrimSpace(authority),
		ReferenceCode: strings.TrimSpace(refCode),
		Reason:        strings.TrimSpace(reason),
		Active:        true,
		PlacedBy:      actor,
		CreatedAt:     time.Now().UTC(),
	}
	m.mu.Lock()
	m.legalHolds[lh.ID] = lh
	m.mu.Unlock()
	return *lh, nil
}

func (m *Manager) LiftLegalHold(id, actor string) (LegalHold, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	lh, ok := m.legalHolds[strings.TrimSpace(id)]
	if !ok {
		return LegalHold{}, errors.New("legal hold not found")
	}
	now := time.Now().UTC()
	lh.Active = false
	lh.LiftedBy = actor
	lh.LiftedAt = &now
	return *lh, nil
}

func (m *Manager) HasActiveLegalHold(workspaceID string) (LegalHold, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, lh := range m.legalHolds {
		if lh.Active && lh.WorkspaceID == strings.TrimSpace(workspaceID) {
			return *lh, true
		}
	}
	return LegalHold{}, false
}

func (m *Manager) ListLegalHolds() []LegalHold {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]LegalHold, 0, len(m.legalHolds))
	for _, lh := range m.legalHolds {
		out = append(out, *lh)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (m *Manager) CreateDSAR(workspaceID, subjectEmail, reqType, regime string) (DSARRequest, error) {
	if strings.TrimSpace(workspaceID) == "" || strings.TrimSpace(subjectEmail) == "" {
		return DSARRequest{}, errors.New("workspace_id and subject_email are required")
	}
	if reqType == "" {
		reqType = "erasure"
	}
	if regime == "" {
		regime = "UU_PDP"
	}
	d := &DSARRequest{
		ID:           newID("dsar"),
		WorkspaceID:  strings.TrimSpace(workspaceID),
		SubjectEmail: strings.ToLower(strings.TrimSpace(subjectEmail)),
		RequestType:  strings.ToLower(strings.TrimSpace(reqType)),
		Regime:       strings.ToUpper(strings.TrimSpace(regime)),
		Status:       "pending",
		CreatedAt:    time.Now().UTC(),
	}
	m.mu.Lock()
	m.dsars[d.ID] = d
	m.mu.Unlock()
	return *d, nil
}

// FulfillDSAR generates a SHA-256 cryptographic Certificate of Erasure unless workspace is under Legal Hold.
func (m *Manager) FulfillDSAR(id, actor string) (DSARRequest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.dsars[strings.TrimSpace(id)]
	if !ok {
		return DSARRequest{}, errors.New("DSAR request not found")
	}
	// Legal Hold strictly blocks DSAR erasure to preserve statutory forensic evidence
	if d.RequestType == "erasure" {
		for _, lh := range m.legalHolds {
			if lh.Active && lh.WorkspaceID == d.WorkspaceID {
				d.Status = "blocked_legal_hold"
				return *d, fmt.Errorf("legal_hold_active: erasure blocked by %s preservation order (%s)", lh.Authority, lh.ReferenceCode)
			}
		}
	}
	now := time.Now().UTC()
	certID := "CERT-" + strings.ToUpper(d.Regime) + "-" + now.Format("20060102") + "-" + strings.TrimPrefix(d.ID, "dsar_")
	rawProof := fmt.Sprintf("%s|%s|%s|%s|%s|%s", certID, d.WorkspaceID, d.SubjectEmail, d.RequestType, actor, now.Format(time.RFC3339Nano))
	sum := sha256.Sum256([]byte(rawProof))
	d.Status = "fulfilled"
	d.CertificateID = certID
	d.ErasureProofSHA256 = hex.EncodeToString(sum[:])
	d.FulfilledBy = actor
	d.FulfilledAt = &now
	return *d, nil
}

func (m *Manager) ListDSARs() []DSARRequest {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]DSARRequest, 0, len(m.dsars))
	for _, d := range m.dsars {
		out = append(out, *d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

// --- Public Status Page & In-App Incident Banner Publisher ---

func (m *Manager) PublishIncident(title, message, severity string, components []string, actor string) (StatusIncident, error) {
	if strings.TrimSpace(title) == "" || strings.TrimSpace(message) == "" {
		return StatusIncident{}, errors.New("title and message are required")
	}
	if severity == "" {
		severity = "degraded"
	}
	inc := &StatusIncident{
		ID:                 newID("inc"),
		Title:              strings.TrimSpace(title),
		Message:            strings.TrimSpace(message),
		Severity:           strings.ToLower(strings.TrimSpace(severity)),
		AffectedComponents: components,
		Active:             true,
		PublishedBy:        actor,
		CreatedAt:          time.Now().UTC(),
	}
	m.mu.Lock()
	m.incidents[inc.ID] = inc
	m.mu.Unlock()
	return *inc, nil
}

func (m *Manager) ResolveIncident(id string) (StatusIncident, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	inc, ok := m.incidents[strings.TrimSpace(id)]
	if !ok {
		return StatusIncident{}, errors.New("incident not found")
	}
	now := time.Now().UTC()
	inc.Active = false
	inc.ResolvedAt = &now
	return *inc, nil
}

func (m *Manager) ListIncidents(activeOnly bool) []StatusIncident {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]StatusIncident, 0, len(m.incidents))
	for _, inc := range m.incidents {
		if activeOnly && !inc.Active {
			continue
		}
		out = append(out, *inc)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}
