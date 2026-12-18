package enterprise

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"net"
	"strings"
	"sync"
	"time"
)

// AuditEntry forms a tamper-evident SHA-256 hash chain (ISO 27001 / SOC 2 Type II compliance).
type AuditEntry struct {
	Sequence    int64     `json:"sequence"`
	WorkspaceID string    `json:"workspace_id"`
	Actor       string    `json:"actor"`
	Action      string    `json:"action"`
	Resource    string    `json:"resource"`
	Detail      string    `json:"detail"`
	PrevHash    string    `json:"prev_hash"`
	EntryHash   string    `json:"entry_hash"`
	Timestamp   time.Time `json:"timestamp"`
}

type SSOConfig struct {
	WorkspaceID      string    `json:"workspace_id"`
	Provider         string    `json:"provider"` // okta | google_workspace | entra_id | custom_saml
	EntityID         string    `json:"entity_id"`
	SSOURL           string    `json:"sso_url"`
	CertFingerprint  string    `json:"cert_fingerprint"`
	EnforceSSO       bool      `json:"enforce_sso"`
	SCIMEnabled      bool      `json:"scim_enabled"`
	SCIMTokenPrefix  string    `json:"scim_token_prefix,omitempty"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type BYOIPPrefix struct {
	ID         string    `json:"id"`
	CIDR       string    `json:"cidr"`       // e.g. 198.51.100.0/24
	ASN        int       `json:"asn"`        // e.g. 64512
	Region     string    `json:"region"`     // ap-southeast-3 | ap-southeast-1 | eu-central-1 | us-east-1
	RPKIStatus string    `json:"rpki_status"` // pending_roa | verified
	LOAStatus  string    `json:"loa_status"`  // pending_loa | approved
	CreatedAt  time.Time `json:"created_at"`
}

type ResidencyConfig struct {
	WorkspaceID       string        `json:"workspace_id"`
	PrimaryRegion     string        `json:"primary_region"` // ap-southeast-3 | ap-southeast-1 | eu-central-1 | us-east-1
	ComplianceRegime  string        `json:"compliance_regime"` // UU_PDP | GDPR | SOC2_GLOBAL
	ZeroRetentionOTPs bool          `json:"zero_retention_otps"`
	BYOIPPrefixes     []BYOIPPrefix `json:"byoip_prefixes"`
	UpdatedAt         time.Time     `json:"updated_at"`
}

// CoreTaxEFaktur models Indonesia PMK 131/2024 e-Faktur export (12% PPN on 11/12 DPP Nilai Lain = 11% effective).
type CoreTaxEFaktur struct {
	InvoiceNumber   string    `json:"invoice_number"`
	BuyerNPWP16     string    `json:"buyer_npwp_16"`
	BuyerName       string    `json:"buyer_name"`
	KodeTransaksi   string    `json:"kode_transaksi"` // 04 (DPP Nilai Lain per PMK 131/2024)
	HargaJualIDR    int64     `json:"harga_jual_idr"`
	DPPNilaiLainIDR int64     `json:"dpp_nilai_lain_idr"` // 11/12 x Harga Jual
	TarifPPNPct     int       `json:"tarif_ppn_pct"`      // 12%
	PPNTerutangIDR  int64     `json:"ppn_terutang_idr"`   // 12% x DPP Nilai Lain = 11% effective
	GrandTotalIDR   int64     `json:"grand_total_idr"`
	CoreTaxCSVRow   string    `json:"coretax_csv_row"`
	GeneratedAt     time.Time `json:"generated_at"`
}

var validRegions = map[string]string{
	"ap-southeast-3": "UU_PDP",
	"ap-southeast-1": "SOC2_SEA",
	"eu-central-1":   "GDPR",
	"us-east-1":      "SOC2_GLOBAL",
}

type Manager struct {
	mu        sync.RWMutex
	audits    map[string][]AuditEntry
	sso       map[string]*SSOConfig
	residency map[string]*ResidencyConfig
}

func NewManager() *Manager {
	return &Manager{
		audits:    make(map[string][]AuditEntry),
		sso:       make(map[string]*SSOConfig),
		residency: make(map[string]*ResidencyConfig),
	}
}

// AppendAudit records a tamper-evident hash-chained compliance audit entry.
func (m *Manager) AppendAudit(workspaceID, actor, action, resource, detail string) AuditEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	chain := m.audits[workspaceID]
	prevHash := "0000000000000000000000000000000000000000000000000000000000000000"
	seq := int64(1)
	if len(chain) > 0 {
		last := chain[len(chain)-1]
		prevHash = last.EntryHash
		seq = last.Sequence + 1
	}
	now := time.Now().UTC()
	entry := AuditEntry{
		Sequence:    seq,
		WorkspaceID: workspaceID,
		Actor:       actor,
		Action:      action,
		Resource:    resource,
		Detail:      detail,
		PrevHash:    prevHash,
		Timestamp:   now,
	}
	entry.EntryHash = computeEntryHash(entry)
	m.audits[workspaceID] = append(chain, entry)
	return entry
}

func computeEntryHash(e AuditEntry) string {
	raw := fmt.Sprintf("%d|%s|%s|%s|%s|%s|%s|%s",
		e.Sequence, e.WorkspaceID, e.Actor, e.Action, e.Resource, e.Detail, e.PrevHash, e.Timestamp.UTC().Format(time.RFC3339Nano))
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (m *Manager) ListAudits(workspaceID string) []AuditEntry {
	m.mu.RLock()
	defer m.mu.RUnlock()
	src := m.audits[workspaceID]
	out := make([]AuditEntry, len(src))
	// Return newest first for UI display
	for i := range src {
		out[len(src)-1-i] = src[i]
	}
	return out
}

// VerifyAuditChain recomputes every SHA-256 link in order to prove zero tampering.
func (m *Manager) VerifyAuditChain(workspaceID string) (valid bool, length int, brokenAt int64) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	chain := m.audits[workspaceID]
	expectedPrev := "0000000000000000000000000000000000000000000000000000000000000000"
	for _, entry := range chain {
		if entry.PrevHash != expectedPrev || computeEntryHash(entry) != entry.EntryHash {
			return false, len(chain), entry.Sequence
		}
		expectedPrev = entry.EntryHash
	}
	return true, len(chain), 0
}

// ConfigureSSO sets SAML 2.0 / OIDC SSO settings and optionally issues a SCIM bearer token once.
func (m *Manager) ConfigureSSO(workspaceID, provider, entityID, ssoURL, certFP string, enforce, scim bool) (SSOConfig, string, error) {
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(ssoURL)), "https://") {
		return SSOConfig{}, "", errors.New("sso_url must use https://")
	}
	if strings.TrimSpace(entityID) == "" {
		return SSOConfig{}, "", errors.New("entity_id is required")
	}
	if provider == "" {
		provider = "okta"
	}
	var scimPlain, scimPrefix string
	if scim {
		b := make([]byte, 20)
		_, _ = rand.Read(b)
		scimPlain = "scim_live_" + hex.EncodeToString(b)
		scimPrefix = scimPlain[:16] + "..."
	}
	cfg := &SSOConfig{
		WorkspaceID:     workspaceID,
		Provider:        provider,
		EntityID:        strings.TrimSpace(entityID),
		SSOURL:          strings.TrimSpace(ssoURL),
		CertFingerprint: strings.TrimSpace(certFP),
		EnforceSSO:      enforce,
		SCIMEnabled:     scim,
		SCIMTokenPrefix: scimPrefix,
		UpdatedAt:       time.Now().UTC(),
	}
	m.mu.Lock()
	m.sso[workspaceID] = cfg
	m.mu.Unlock()
	return *cfg, scimPlain, nil
}

func (m *Manager) GetSSO(workspaceID string) *SSOConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if cfg, ok := m.sso[workspaceID]; ok {
		cp := *cfg
		return &cp
	}
	return nil
}

func (m *Manager) GetResidency(workspaceID string) ResidencyConfig {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.residency[workspaceID]
	if !ok {
		r = &ResidencyConfig{
			WorkspaceID:       workspaceID,
			PrimaryRegion:     "ap-southeast-3",
			ComplianceRegime:  "UU_PDP",
			ZeroRetentionOTPs: true,
			BYOIPPrefixes:     []BYOIPPrefix{},
			UpdatedAt:         time.Now().UTC(),
		}
		m.residency[workspaceID] = r
	}
	return *r
}

func (m *Manager) UpdateResidency(workspaceID, region string, zeroRetentionOTPs bool) (ResidencyConfig, error) {
	regime, ok := validRegions[region]
	if !ok {
		return ResidencyConfig{}, errors.New("unsupported region (use ap-southeast-3, ap-southeast-1, eu-central-1, or us-east-1)")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	r, exists := m.residency[workspaceID]
	if !exists {
		r = &ResidencyConfig{WorkspaceID: workspaceID, BYOIPPrefixes: []BYOIPPrefix{}}
		m.residency[workspaceID] = r
	}
	r.PrimaryRegion = region
	r.ComplianceRegime = regime
	r.ZeroRetentionOTPs = zeroRetentionOTPs
	r.UpdatedAt = time.Now().UTC()
	return *r, nil
}

// RegisterBYOIP validates a customer BGP IPv4 prefix (/24 to /22) and ASN for hybrid VPC/BGP announcement.
func (m *Manager) RegisterBYOIP(workspaceID, cidr string, asn int, region string) (BYOIPPrefix, error) {
	ip, ipNet, err := net.ParseCIDR(strings.TrimSpace(cidr))
	if err != nil || ip.To4() == nil {
		return BYOIPPrefix{}, errors.New("valid IPv4 CIDR required (e.g. 203.0.113.0/24)")
	}
	ones, _ := ipNet.Mask.Size()
	if ones < 22 || ones > 24 {
		return BYOIPPrefix{}, errors.New("BGP BYOIP prefix length must be between /22 and /24")
	}
	if asn <= 0 {
		return BYOIPPrefix{}, errors.New("valid BGP ASN is required")
	}
	if _, ok := validRegions[region]; !ok {
		region = "ap-southeast-1"
	}

	b := make([]byte, 6)
	_, _ = rand.Read(b)
	p := BYOIPPrefix{
		ID:         "byoip_" + hex.EncodeToString(b),
		CIDR:       ipNet.String(),
		ASN:        asn,
		Region:     region,
		RPKIStatus: "pending_roa",
		LOAStatus:  "pending_loa",
		CreatedAt:  time.Now().UTC(),
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	r, exists := m.residency[workspaceID]
	if !exists {
		r = &ResidencyConfig{WorkspaceID: workspaceID, PrimaryRegion: region, ComplianceRegime: validRegions[region]}
		m.residency[workspaceID] = r
	}
	r.BYOIPPrefixes = append(r.BYOIPPrefixes, p)
	r.UpdatedAt = time.Now().UTC()
	return p, nil
}

// GenerateCoreTaxEFaktur computes Indonesian Coretax e-Faktur fields per PMK 131/2024:
// Kode Transaksi 04, DPP Nilai Lain = (11/12) x Harga Jual, PPN = 12% x DPP Nilai Lain (11% effective).
func GenerateCoreTaxEFaktur(invoiceNumber, npwp16, buyerName string, hargaJualIDR int64) (CoreTaxEFaktur, error) {
	digits := strings.NewReplacer(".", "", "-", "", " ", "").Replace(strings.TrimSpace(npwp16))
	if len(digits) != 15 && len(digits) != 16 {
		return CoreTaxEFaktur{}, errors.New("buyer_npwp must be 15 or 16 ASCII digits")
	}
	for i := 0; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			return CoreTaxEFaktur{}, errors.New("buyer_npwp must contain only ASCII digits 0-9")
		}
	}
	buyerClean := strings.TrimSpace(buyerName)
	if buyerClean == "" || hargaJualIDR <= 0 {
		return CoreTaxEFaktur{}, errors.New("buyer_name and positive harga_jual_idr are required")
	}
	if invoiceNumber == "" {
		invoiceNumber = "INV-" + time.Now().UTC().Format("20060102-150405")
	}
	dppNilaiLain := int64(math.Round(float64(hargaJualIDR) * 11.0 / 12.0))
	ppn := int64(math.Round(float64(dppNilaiLain) * 0.12))
	grandTotal := hargaJualIDR + ppn

	safeBuyer := strings.NewReplacer(",", " ", "\r", " ", "\n", " ").Replace(buyerClean)
	if safeBuyer != "" && strings.ContainsRune("=+-@\t", rune(safeBuyer[0])) {
		safeBuyer = "'" + safeBuyer
	}
	safeInv := strings.NewReplacer(",", " ", "\r", " ", "\n", " ").Replace(invoiceNumber)
	if safeInv != "" && strings.ContainsRune("=+-@\t", rune(safeInv[0])) {
		safeInv = "'" + safeInv
	}
	csvRow := fmt.Sprintf("FK,04,0,%s,%s,%s,%d,%d,%d",
		safeInv, digits, safeBuyer, hargaJualIDR, dppNilaiLain, ppn)

	return CoreTaxEFaktur{
		InvoiceNumber:   invoiceNumber,
		BuyerNPWP16:     digits,
		BuyerName:       buyerClean,
		KodeTransaksi:   "04",
		HargaJualIDR:    hargaJualIDR,
		DPPNilaiLainIDR: dppNilaiLain,
		TarifPPNPct:     12,
		PPNTerutangIDR:  ppn,
		GrandTotalIDR:   grandTotal,
		CoreTaxCSVRow:   csvRow,
		GeneratedAt:     time.Now().UTC(),
	}, nil
}
