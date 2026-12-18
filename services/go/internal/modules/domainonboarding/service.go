package domainonboarding

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"net"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/send-it/sendit-core/internal/infrastructure/crypto/dkim"
	"github.com/send-it/sendit-core/internal/infrastructure/dns"
	"github.com/send-it/sendit-core/internal/infrastructure/persistence"
)

var (
	domainLabelRe  = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
	dkimSelectorRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
)

// Onboarding statuses forming the user + admin domain approval lifecycle.
const (
	StatusDraftDNSPending        = "draft_dns_pending"
	StatusDNSVerifiedPendingAdmin = "dns_verified_pending_admin"
	StatusApprovedLive           = "approved_live"
	StatusRejected               = "rejected"
	StatusSuspended              = "suspended"
)

// Public webmail & throwaway domains cannot be onboarded as custom customer sending domains.
var disallowedPublicDomains = map[string]bool{
	"gmail.com": true, "googlemail.com": true, "yahoo.com": true, "yahoo.co.id": true,
	"ymail.com": true, "outlook.com": true, "hotmail.com": true, "live.com": true,
	"icloud.com": true, "me.com": true, "proton.me": true, "protonmail.com": true,
	"aol.com": true, "zoho.com": true, "mailinator.com": true, "tempmail.com": true,
	"yopmail.com": true, "guerrillamail.com": true, "10minutemail.com": true,
}

type DNSRecord struct {
	Purpose  string `json:"purpose"` // ownership | dkim_primary | dkim_rotation | return_path | dmarc | tracking
	Type     string `json:"type"`    // TXT | CNAME
	Host     string `json:"host"`
	Value    string `json:"value"`
	Required bool   `json:"required"`
	Verified bool   `json:"verified"`
	Hint     string `json:"hint,omitempty"`
}

type OnboardingEvent struct {
	Action    string    `json:"action"` // created | dns_verified | submitted_for_review | admin_approved | admin_rejected | admin_suspended | dns_overridden
	Actor     string    `json:"actor"`
	Note      string    `json:"note,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

type CreateRequest struct {
	DomainName      string
	StreamPurpose   string // transactional | broadcast | both
	UseCaseNotes    string
	CustomSelector  string
	RequestedBy     string
}

type AdminApproveRequest struct {
	AdminActor       string
	AssignedPool     string // pool_probation_ses | pool_tx_shared_warm | pool_mkt_shared_warm | dedicated
	ReviewNotes      string
}

type Domain struct {
	ID                  string            `json:"id"`
	WorkspaceID         string            `json:"workspace_id"`
	DomainName          string            `json:"domain_name"`
	StreamPurpose       string            `json:"stream_purpose"` // transactional | broadcast | both
	UseCaseNotes        string            `json:"use_case_notes,omitempty"`
	ReturnPathDomain    string            `json:"return_path_domain"`
	TrackingDomain      string            `json:"tracking_domain"`
	DKIMSelector        string            `json:"dkim_selector"`
	VerificationToken   string            `json:"verification_token"`
	OwnershipVerified   bool              `json:"ownership_verified"`
	SPFStatus           string            `json:"spf_status"`
	DKIMStatus          string            `json:"dkim_status"`
	DMARCStatus         string            `json:"dmarc_status"`
	DMARCPolicy         string            `json:"dmarc_policy"`
	MXValid             bool              `json:"mx_valid"`
	IsVerified          bool              `json:"is_verified"`
	ChecklistProgress   int               `json:"checklist_progress_pct"` // 0..100
	OnboardingStatus    string            `json:"onboarding_status"`
	AssignedPool        string            `json:"assigned_pool"`
	ReviewedBy          string            `json:"reviewed_by,omitempty"`
	ReviewNotes         string            `json:"review_notes,omitempty"`
	RejectionReason     string            `json:"rejection_reason,omitempty"`
	Records               []DNSRecord       `json:"records"`
	History               []OnboardingEvent `json:"history"`
	PrivateKeyPEM         string            `json:"-"` // Never exposed via JSON
	PrimaryPubKeyB64      string            `json:"-"`
	RotationSelector      string            `json:"dkim_rotation_selector,omitempty"`
	RotationPrivateKeyPEM string            `json:"-"` // Retained for zero-downtime key rotation
	RotationPubKeyB64     string            `json:"-"`
	LastDNSCheckAt        *time.Time        `json:"last_dns_check_at,omitempty"`
	SubmittedForReviewAt  *time.Time        `json:"submitted_for_review_at,omitempty"`
	ApprovedAt            *time.Time        `json:"approved_at,omitempty"`
	CreatedAt             time.Time         `json:"created_at"`
}

func cloneDomain(d *Domain) Domain {
	if d == nil {
		return Domain{}
	}
	cp := *d
	if d.Records != nil {
		cp.Records = make([]DNSRecord, len(d.Records))
		copy(cp.Records, d.Records)
	}
	if d.History != nil {
		cp.History = make([]OnboardingEvent, len(d.History))
		copy(cp.History, d.History)
	}
	if d.LastDNSCheckAt != nil {
		t := *d.LastDNSCheckAt
		cp.LastDNSCheckAt = &t
	}
	if d.SubmittedForReviewAt != nil {
		t := *d.SubmittedForReviewAt
		cp.SubmittedForReviewAt = &t
	}
	if d.ApprovedAt != nil {
		t := *d.ApprovedAt
		cp.ApprovedAt = &t
	}
	return cp
}

func isValidHostname(domain string) bool {
	if len(domain) < 4 || len(domain) > 253 {
		return false
	}
	labels := strings.Split(domain, ".")
	if len(labels) < 2 {
		return false
	}
	for _, lbl := range labels {
		if !domainLabelRe.MatchString(lbl) {
			return false
		}
	}
	return true
}

type OnboardingStats struct {
	Total              int `json:"total"`
	DraftDNSPending    int `json:"draft_dns_pending"`
	PendingAdminReview int `json:"dns_verified_pending_admin"`
	ApprovedLive       int `json:"approved_live"`
	Rejected           int `json:"rejected"`
	Suspended          int `json:"suspended"`
}

type Manager struct {
	mu      sync.RWMutex
	domains map[string]*Domain
	txtFn   func(ctx context.Context, name string) ([]string, error)
	cnameFn func(ctx context.Context, name string) (string, error)
	backend persistence.StateBackend
	saver   *persistence.DebouncedSaver
}

func NewManager() *Manager {
	resolver := &net.Resolver{}
	return &Manager{
		domains: make(map[string]*Domain),
		txtFn:   resolver.LookupTXT,
		cnameFn: resolver.LookupCNAME,
	}
}

// Create starts user domain onboarding with defaults (backwards compatible helper).
func (m *Manager) Create(workspaceID, rawDomain string) (Domain, error) {
	return m.CreateOnboarding(workspaceID, CreateRequest{
		DomainName:    rawDomain,
		StreamPurpose: "both",
	})
}

// CreateOnboarding validates domain eligibility, prevents public-webmail onboarding,
// generates 2048-bit RSA DKIM keys (s1 + s2) and a unique ownership TXT token.
func (m *Manager) CreateOnboarding(workspaceID string, req CreateRequest) (Domain, error) {
	domain := strings.ToLower(strings.TrimSpace(req.DomainName))
	domain = strings.TrimPrefix(domain, "https://")
	domain = strings.TrimPrefix(domain, "http://")
	domain = strings.TrimSuffix(domain, "/")

	if !isValidHostname(domain) {
		return Domain{}, errors.New("invalid domain name (e.g. mail.yourdomain.com)")
	}
	if disallowedPublicDomains[domain] {
		return Domain{}, errors.New("public freemail/disposable domains cannot be onboarded; use your own custom domain")
	}

	purpose := strings.ToLower(strings.TrimSpace(req.StreamPurpose))
	switch purpose {
	case "transactional", "broadcast", "both":
	default:
		purpose = "both"
	}

	selector := strings.ToLower(strings.TrimSpace(req.CustomSelector))
	if selector == "" {
		selector = "s1"
	}
	if !dkimSelectorRe.MatchString(selector) {
		return Domain{}, errors.New("invalid DKIM selector (use lowercase alphanumeric and hyphens, max 32 chars)")
	}
	rotSelector := "s2"
	if selector == "s2" {
		rotSelector = "s3"
	}

	// Pre-check duplicates BEFORE expensive RSA-2048 key generation to prevent CPU DoS.
	m.mu.RLock()
	for _, existing := range m.domains {
		if existing.WorkspaceID == workspaceID && existing.DomainName == domain {
			m.mu.RUnlock()
			return Domain{}, errors.New("domain already exists in this workspace")
		}
		if existing.DomainName == domain && existing.OnboardingStatus == StatusApprovedLive {
			m.mu.RUnlock()
			return Domain{}, errors.New("domain is already actively verified and approved in another workspace")
		}
	}
	m.mu.RUnlock()

	s1Priv, s1PubB64, err := generateDKIM2048()
	if err != nil {
		return Domain{}, err
	}
	s2Priv, s2PubB64, err := generateDKIM2048()
	if err != nil {
		return Domain{}, err
	}

	idBytes := make([]byte, 8)
	_, _ = rand.Read(idBytes)
	id := "dom_" + hex.EncodeToString(idBytes)

	tokBytes := make([]byte, 12)
	_, _ = rand.Read(tokBytes)
	verifyToken := "sendit-site-verification=" + hex.EncodeToString(tokBytes)

	now := time.Now().UTC()
	actor := req.RequestedBy
	if actor == "" {
		actor = "workspace_user"
	}

	d := &Domain{
		ID:                id,
		WorkspaceID:       workspaceID,
		DomainName:        domain,
		StreamPurpose:     purpose,
		UseCaseNotes:      strings.TrimSpace(req.UseCaseNotes),
		ReturnPathDomain:  "bounces." + domain,
		TrackingDomain:    "track." + domain,
		DKIMSelector:      selector,
		VerificationToken: verifyToken,
		SPFStatus:         "pending",
		DKIMStatus:        "pending",
		DMARCStatus:       "missing",
		DMARCPolicy:       "none",
		OnboardingStatus:      StatusDraftDNSPending,
		AssignedPool:          "pool_probation_ses",
		PrivateKeyPEM:         s1Priv,
		PrimaryPubKeyB64:      s1PubB64,
		RotationSelector:      rotSelector,
		RotationPrivateKeyPEM: s2Priv,
		RotationPubKeyB64:     s2PubB64,
		Records: []DNSRecord{
			{
				Purpose:  "ownership",
				Type:     "TXT",
				Host:     "_sendit-verify." + domain,
				Value:    verifyToken,
				Required: true,
				Hint:     "Proves domain ownership and prevents cross-tenant hijacking.",
			},
			{
				Purpose:  "dkim_primary",
				Type:     "TXT",
				Host:     selector + "._domainkey." + domain,
				Value:    "v=DKIM1; k=rsa; p=" + s1PubB64,
				Required: true,
				Hint:     "2048-bit RSA primary DKIM signing key (required by Gmail/Yahoo/Outlook).",
			},
			{
				Purpose:  "dkim_rotation",
				Type:     "TXT",
				Host:     rotSelector + "._domainkey." + domain,
				Value:    "v=DKIM1; k=rsa; p=" + s2PubB64,
				Required: false,
				Hint:     "Secondary 2048-bit DKIM key for zero-downtime key rotation.",
			},
			{
				Purpose:  "return_path",
				Type:     "CNAME",
				Host:     "bounces." + domain,
				Value:    "return.send-it.io",
				Required: true,
				Hint:     "Custom aligned Return-Path for SPF alignment and automated bounce processing.",
			},
			{
				Purpose:  "dmarc",
				Type:     "TXT",
				Host:     "_dmarc." + domain,
				Value:    "v=DMARC1; p=quarantine; rua=mailto:dmarc-" + id + "@rua.send-it.io; adkim=r; aspf=r;",
				Required: true,
				Hint:     "Required by Google/Yahoo/Microsoft bulk sender mandates; enables DMARC RUA dashboard.",
			},
			{
				Purpose:  "tracking",
				Type:     "CNAME",
				Host:     "track." + domain,
				Value:    "trk.send-it.io",
				Required: false,
				Hint:     "Branded HTTPS open/click tracking & RFC 8058 unsubscribe domain.",
			},
		},
		History: []OnboardingEvent{
			{
				Action:    "created",
				Actor:     actor,
				Note:      "Domain onboarding started (" + purpose + ")",
				Timestamp: now,
			},
		},
		CreatedAt: now,
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.domains {
		if existing.WorkspaceID == workspaceID && existing.DomainName == domain {
			return Domain{}, errors.New("domain already exists in this workspace")
		}
		// Prevent duplicate live ownership across different tenants
		if existing.DomainName == domain && existing.OnboardingStatus == StatusApprovedLive {
			return Domain{}, errors.New("domain is already actively verified and approved in another workspace")
		}
	}
	m.domains[id] = d
	m.markDirtyLocked()
	return cloneDomain(d), nil
}

// GetDKIMSigner resolves a live 2048-bit RSA DKIM signer for an approved sending domain.
func (m *Manager) GetDKIMSigner(domainName string) *dkim.Signer {
	target := strings.ToLower(strings.TrimSpace(domainName))
	if target == "" {
		return nil
	}
	m.mu.RLock()
	var privPEM, selector string
	for _, d := range m.domains {
		if d.DomainName == target && d.OnboardingStatus == StatusApprovedLive && d.PrivateKeyPEM != "" {
			privPEM = d.PrivateKeyPEM
			selector = d.DKIMSelector
			break
		}
	}
	m.mu.RUnlock()
	if privPEM == "" {
		return nil
	}
	signer, err := dkim.LoadFromPEMBytes(target, selector, []byte(privPEM))
	if err != nil {
		return nil
	}
	return signer
}

func (m *Manager) List(workspaceID string) []Domain {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Domain, 0)
	for _, d := range m.domains {
		if d.WorkspaceID == workspaceID {
			out = append(out, cloneDomain(d))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (m *Manager) Get(workspaceID, domainID string) (Domain, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	d, ok := m.domains[domainID]
	if !ok || (workspaceID != "" && d.WorkspaceID != workspaceID) {
		return Domain{}, false
	}
	return cloneDomain(d), true
}

func (m *Manager) GetByDomainName(workspaceID, domainName string) (Domain, bool) {
	target := strings.ToLower(strings.TrimSpace(domainName))
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, d := range m.domains {
		if d.WorkspaceID == workspaceID && d.DomainName == target {
			return cloneDomain(d), true
		}
	}
	return Domain{}, false
}

func (m *Manager) Delete(workspaceID, domainID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.domains[domainID]
	if !ok || d.WorkspaceID != workspaceID {
		return false
	}
	delete(m.domains, domainID)
	m.markDirtyLocked()
	return true
}

// Verify runs live DNS checks across ownership TXT, DKIM TXT, Return-Path CNAME/SPF, DMARC TXT, and Tracking CNAME.
func (m *Manager) Verify(ctx context.Context, workspaceID, domainID string) (Domain, error) {
	m.mu.Lock()
	d, ok := m.domains[domainID]
	if !ok || d.WorkspaceID != workspaceID {
		m.mu.Unlock()
		return Domain{}, errors.New("domain not found")
	}
	domainName := d.DomainName
	selectorHost := d.DKIMSelector + "._domainkey." + domainName
	rotSelector := d.RotationSelector
	if rotSelector == "" {
		rotSelector = "s2"
	}
	rotSelectorHost := rotSelector + "._domainkey." + domainName
	expectedS1Pub := d.PrimaryPubKeyB64
	expectedS2Pub := d.RotationPubKeyB64
	verifyHost := "_sendit-verify." + domainName
	verifyToken := d.VerificationToken
	returnPathHost := d.ReturnPathDomain
	trackingHost := d.TrackingDomain
	m.mu.Unlock()

	audit := dns.InspectDomain(ctx, "verify@"+domainName)

	lookupCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	ownershipOK := false
	if txts, err := m.txtFn(lookupCtx, verifyHost); err == nil {
		for _, t := range txts {
			if strings.TrimSpace(t) == verifyToken {
				ownershipOK = true
				break
			}
		}
	}

	dkimVerified := false
	if txts, err := m.txtFn(lookupCtx, selectorHost); err == nil {
		for _, txt := range txts {
			if matchesDKIMPublicKey(txt, expectedS1Pub) {
				dkimVerified = true
				break
			}
		}
	}

	dkimRotationOK := false
	if expectedS2Pub != "" {
		if txts, err := m.txtFn(lookupCtx, rotSelectorHost); err == nil {
			for _, txt := range txts {
				if matchesDKIMPublicKey(txt, expectedS2Pub) {
					dkimRotationOK = true
					break
				}
			}
		}
	}

	returnPathOK := false
	if cname, err := m.cnameFn(lookupCtx, returnPathHost); err == nil {
		cleanCNAME := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(cname)), ".")
		if cleanCNAME == "return.send-it.io" {
			returnPathOK = true
		}
	}

	trackingOK := false
	if cname, err := m.cnameFn(lookupCtx, trackingHost); err == nil {
		cleanCNAME := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(cname)), ".")
		if cleanCNAME == "trk.send-it.io" {
			trackingOK = true
		}
	}

	dmarcOK := audit.DMARC == "pass"

	now := time.Now().UTC()
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok = m.domains[domainID]
	if !ok {
		return Domain{}, errors.New("domain not found")
	}
	d.OwnershipVerified = ownershipOK
	if returnPathOK {
		d.SPFStatus = "pass"
	} else {
		d.SPFStatus = audit.SPF
	}
	d.DMARCStatus = audit.DMARC
	d.DMARCPolicy = audit.DMARCPolicy
	d.MXValid = audit.MXValid
	if dkimVerified {
		d.DKIMStatus = "verified"
	} else {
		d.DKIMStatus = "pending"
	}
	d.LastDNSCheckAt = &now

	verifiedCount := 0
	for i := range d.Records {
		switch d.Records[i].Purpose {
		case "ownership":
			d.Records[i].Verified = ownershipOK
		case "dkim_primary":
			d.Records[i].Verified = dkimVerified
		case "dkim_rotation":
			d.Records[i].Verified = dkimRotationOK
		case "return_path":
			d.Records[i].Verified = returnPathOK
		case "dmarc":
			d.Records[i].Verified = dmarcOK
		case "tracking":
			d.Records[i].Verified = trackingOK
		}
		if d.Records[i].Verified {
			verifiedCount++
		}
	}
	if len(d.Records) > 0 {
		d.ChecklistProgress = (verifiedCount * 100) / len(d.Records)
	}

	// Required DNS records for core sending readiness: Ownership + DKIM Primary + Return-Path CNAME
	d.IsVerified = ownershipOK && dkimVerified && returnPathOK
	if d.IsVerified && (d.OnboardingStatus == StatusDraftDNSPending || d.OnboardingStatus == StatusRejected) {
		d.OnboardingStatus = StatusDNSVerifiedPendingAdmin
		d.SubmittedForReviewAt = &now
		d.History = append(d.History, OnboardingEvent{
			Action:    "dns_verified",
			Actor:     "dns_verifier",
			Note:      "Required DNS records verified; queued for Admin Trust & Safety review",
			Timestamp: now,
		})
	}
	m.markDirtyLocked()
	return cloneDomain(d), nil
}

func matchesDKIMPublicKey(txt, expectedPubB64 string) bool {
	if expectedPubB64 == "" {
		return false
	}
	compact := strings.NewReplacer(" ", "", "\t", "", "\"", "").Replace(txt)
	if !strings.Contains(compact, "v=DKIM1") {
		return false
	}
	for _, part := range strings.Split(compact, ";") {
		if strings.HasPrefix(part, "p=") {
			return strings.TrimPrefix(part, "p=") == expectedPubB64
		}
	}
	return false
}

// SubmitForReview allows users to explicitly submit (or resubmit after rejection) their verified domain + use-case notes.
func (m *Manager) SubmitForReview(workspaceID, domainID, useCaseNotes, actor string) (Domain, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.domains[domainID]
	if !ok || d.WorkspaceID != workspaceID {
		return Domain{}, errors.New("domain not found")
	}
	if d.OnboardingStatus == StatusSuspended {
		return Domain{}, errors.New("suspended domains require direct Trust & Safety appeal")
	}
	if d.OnboardingStatus == StatusApprovedLive {
		return Domain{}, errors.New("domain is already approved and live")
	}
	if !d.IsVerified {
		return Domain{}, errors.New("required DNS records (ownership TXT, DKIM primary, return-path CNAME) must be verified before submitting for review")
	}
	if strings.TrimSpace(useCaseNotes) != "" {
		d.UseCaseNotes = strings.TrimSpace(useCaseNotes)
	}
	now := time.Now().UTC()
	d.OnboardingStatus = StatusDNSVerifiedPendingAdmin
	d.RejectionReason = ""
	d.SubmittedForReviewAt = &now
	d.History = append(d.History, OnboardingEvent{
		Action:    "submitted_for_review",
		Actor:     actor,
		Note:      "Submitted for Admin review: " + d.UseCaseNotes,
		Timestamp: now,
	})
	m.markDirtyLocked()
	return cloneDomain(d), nil
}

// --- Admin Trust & Safety Operations ---

// AdminList returns all domains across all workspaces, optionally filtered by onboarding_status.
func (m *Manager) AdminList(statusFilter string) []Domain {
	filter := strings.ToLower(strings.TrimSpace(statusFilter))
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Domain, 0, len(m.domains))
	for _, d := range m.domains {
		if filter != "" && filter != "all" && d.OnboardingStatus != filter {
			continue
		}
		out = append(out, cloneDomain(d))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (m *Manager) AdminStats() OnboardingStats {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var st OnboardingStats
	st.Total = len(m.domains)
	for _, d := range m.domains {
		switch d.OnboardingStatus {
		case StatusDraftDNSPending:
			st.DraftDNSPending++
		case StatusDNSVerifiedPendingAdmin:
			st.PendingAdminReview++
		case StatusApprovedLive:
			st.ApprovedLive++
		case StatusRejected:
			st.Rejected++
		case StatusSuspended:
			st.Suspended++
		}
	}
	return st
}

// AdminOverrideDNS lets an admin mark DNS records verified (e.g. staging/enterprise manual verification).
func (m *Manager) AdminOverrideDNS(domainID, adminActor, note string) (Domain, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.domains[domainID]
	if !ok {
		return Domain{}, errors.New("domain not found")
	}
	now := time.Now().UTC()
	d.OwnershipVerified = true
	d.SPFStatus = "pass"
	d.DKIMStatus = "verified"
	d.DMARCStatus = "pass"
	d.DMARCPolicy = "quarantine"
	d.MXValid = true
	d.IsVerified = true
	d.ChecklistProgress = 100
	for i := range d.Records {
		d.Records[i].Verified = true
	}
	if d.OnboardingStatus == StatusDraftDNSPending {
		d.OnboardingStatus = StatusDNSVerifiedPendingAdmin
		d.SubmittedForReviewAt = &now
	}
	d.LastDNSCheckAt = &now
	d.History = append(d.History, OnboardingEvent{
		Action:    "dns_overridden",
		Actor:     adminActor,
		Note:      note,
		Timestamp: now,
	})
	m.markDirtyLocked()
	return cloneDomain(d), nil
}

// AdminApprove approves a domain for production sending and assigns its KumoMTA/SES egress pool.
func (m *Manager) AdminApprove(domainID string, req AdminApproveRequest) (Domain, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.domains[domainID]
	if !ok {
		return Domain{}, errors.New("domain not found")
	}
	// Enforce unique approved_live ownership across workspaces to prevent cross-tenant hijack.
	for _, other := range m.domains {
		if other.ID != d.ID && other.DomainName == d.DomainName && other.OnboardingStatus == StatusApprovedLive {
			return Domain{}, errors.New("domain is already approved_live in another workspace")
		}
	}
	pool := strings.TrimSpace(req.AssignedPool)
	if pool == "" {
		if d.StreamPurpose == "broadcast" {
			pool = "pool_mkt_shared_warm"
		} else {
			pool = "pool_tx_shared_warm"
		}
	}
	now := time.Now().UTC()
	d.OnboardingStatus = StatusApprovedLive
	d.AssignedPool = pool
	d.ReviewedBy = req.AdminActor
	d.ReviewNotes = strings.TrimSpace(req.ReviewNotes)
	d.RejectionReason = ""
	d.ApprovedAt = &now
	d.History = append(d.History, OnboardingEvent{
		Action:    "admin_approved",
		Actor:     req.AdminActor,
		Note:      "Approved for live sending on " + pool + " (" + d.ReviewNotes + ")",
		Timestamp: now,
	})
	m.markDirtyLocked()
	return cloneDomain(d), nil
}

// AdminReject declines a domain onboarding application with an actionable reason for the user.
func (m *Manager) AdminReject(domainID, adminActor, reason string) (Domain, error) {
	if strings.TrimSpace(reason) == "" {
		return Domain{}, errors.New("rejection reason is required")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.domains[domainID]
	if !ok {
		return Domain{}, errors.New("domain not found")
	}
	now := time.Now().UTC()
	d.OnboardingStatus = StatusRejected
	d.ReviewedBy = adminActor
	d.RejectionReason = strings.TrimSpace(reason)
	d.History = append(d.History, OnboardingEvent{
		Action:    "admin_rejected",
		Actor:     adminActor,
		Note:      d.RejectionReason,
		Timestamp: now,
	})
	m.markDirtyLocked()
	return cloneDomain(d), nil
}

// AdminSuspend immediately suspends an active domain (blocks outbound sends from that domain).
func (m *Manager) AdminSuspend(domainID, adminActor, reason string) (Domain, error) {
	if strings.TrimSpace(reason) == "" {
		reason = "Suspended by Trust & Safety admin"
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.domains[domainID]
	if !ok {
		return Domain{}, errors.New("domain not found")
	}
	now := time.Now().UTC()
	d.OnboardingStatus = StatusSuspended
	d.ReviewedBy = adminActor
	d.RejectionReason = strings.TrimSpace(reason)
	d.History = append(d.History, OnboardingEvent{
		Action:    "admin_suspended",
		Actor:     adminActor,
		Note:      d.RejectionReason,
		Timestamp: now,
	})
	m.markDirtyLocked()
	return cloneDomain(d), nil
}

func generateDKIM2048() (privPEM string, pubBase64 string, err error) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return "", "", err
	}
	privBytes := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(priv),
	})
	pubDER, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		return "", "", err
	}
	return string(privBytes), base64.StdEncoding.EncodeToString(pubDER), nil
}
