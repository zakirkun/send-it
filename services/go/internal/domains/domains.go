package domains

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
	"strings"
	"sync"
	"time"

	"github.com/send-it/sendit-core/internal/dnsaudit"
)

type DNSRecord struct {
	Purpose  string `json:"purpose"` // dkim_primary | dkim_rotation | return_path | dmarc | tracking
	Type     string `json:"type"`    // TXT | CNAME
	Host     string `json:"host"`
	Value    string `json:"value"`
	Verified bool   `json:"verified"`
}

type Domain struct {
	ID               string      `json:"id"`
	WorkspaceID      string      `json:"workspace_id"`
	DomainName       string      `json:"domain_name"`
	ReturnPathDomain string      `json:"return_path_domain"`
	TrackingDomain   string      `json:"tracking_domain"`
	DKIMSelector     string      `json:"dkim_selector"`
	SPFStatus        string      `json:"spf_status"`
	DKIMStatus       string      `json:"dkim_status"`
	DMARCStatus      string      `json:"dmarc_status"`
	MXValid          bool        `json:"mx_valid"`
	IsVerified       bool        `json:"is_verified"`
	Records          []DNSRecord `json:"records"`
	PrivateKeyPEM    string      `json:"-"` // Never serialized in HTTP responses
	LastDNSCheckAt   *time.Time  `json:"last_dns_check_at,omitempty"`
	CreatedAt        time.Time   `json:"created_at"`
}

type Manager struct {
	mu      sync.RWMutex
	domains map[string]*Domain
	txtFn   func(ctx context.Context, name string) ([]string, error)
}

func NewManager() *Manager {
	resolver := &net.Resolver{}
	return &Manager{
		domains: make(map[string]*Domain),
		txtFn:   resolver.LookupTXT,
	}
}

// Create registers a sending domain and generates real 2048-bit RSA DKIM keys (s1 & s2).
func (m *Manager) Create(workspaceID, rawDomain string) (Domain, error) {
	domain := strings.ToLower(strings.TrimSpace(rawDomain))
	if domain == "" || !strings.Contains(domain, ".") || strings.ContainsAny(domain, " /@:") {
		return Domain{}, errors.New("invalid domain name")
	}

	s1Priv, s1PubB64, err := generateDKIM2048()
	if err != nil {
		return Domain{}, err
	}
	_, s2PubB64, err := generateDKIM2048()
	if err != nil {
		return Domain{}, err
	}

	idBytes := make([]byte, 8)
	_, _ = rand.Read(idBytes)
	id := "dom_" + hex.EncodeToString(idBytes)

	d := &Domain{
		ID:               id,
		WorkspaceID:      workspaceID,
		DomainName:       domain,
		ReturnPathDomain: "bounces." + domain,
		TrackingDomain:   "track." + domain,
		DKIMSelector:     "s1",
		SPFStatus:        "pending",
		DKIMStatus:       "pending",
		DMARCStatus:      "missing",
		IsVerified:       false,
		PrivateKeyPEM:    s1Priv,
		Records: []DNSRecord{
			{
				Purpose: "dkim_primary",
				Type:    "TXT",
				Host:    "s1._domainkey." + domain,
				Value:   "v=DKIM1; k=rsa; p=" + s1PubB64,
			},
			{
				Purpose: "dkim_rotation",
				Type:    "TXT",
				Host:    "s2._domainkey." + domain,
				Value:   "v=DKIM1; k=rsa; p=" + s2PubB64,
			},
			{
				Purpose: "return_path",
				Type:    "CNAME",
				Host:    "bounces." + domain,
				Value:   "return.send-it.io",
			},
			{
				Purpose: "dmarc",
				Type:    "TXT",
				Host:    "_dmarc." + domain,
				Value:   "v=DMARC1; p=quarantine; rua=mailto:dmarc-" + id + "@rua.send-it.io; adkim=r; aspf=r;",
			},
			{
				Purpose: "tracking",
				Type:    "CNAME",
				Host:    "track." + domain,
				Value:   "trk.send-it.io",
			},
		},
		CreatedAt: time.Now().UTC(),
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.domains {
		if existing.WorkspaceID == workspaceID && existing.DomainName == domain {
			return Domain{}, errors.New("domain already exists in workspace")
		}
	}
	m.domains[id] = d
	return *d, nil
}

func (m *Manager) List(workspaceID string) []Domain {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Domain, 0)
	for _, d := range m.domains {
		if d.WorkspaceID == workspaceID {
			out = append(out, *d)
		}
	}
	return out
}

func (m *Manager) Delete(workspaceID, domainID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.domains[domainID]
	if !ok || d.WorkspaceID != workspaceID {
		return false
	}
	delete(m.domains, domainID)
	return true
}

// Verify runs live SPF, DKIM (s1._domainkey), DMARC, and MX verification against DNS.
func (m *Manager) Verify(ctx context.Context, workspaceID, domainID string) (Domain, error) {
	m.mu.Lock()
	d, ok := m.domains[domainID]
	if !ok || d.WorkspaceID != workspaceID {
		m.mu.Unlock()
		return Domain{}, errors.New("domain not found")
	}
	domainName := d.DomainName
	selectorHost := d.DKIMSelector + "._domainkey." + domainName
	m.mu.Unlock()

	audit := dnsaudit.InspectDomain(ctx, "verify@"+domainName)

	dkimVerified := false
	lookupCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	if txts, err := m.txtFn(lookupCtx, selectorHost); err == nil {
		for _, txt := range txts {
			if strings.Contains(txt, "v=DKIM1") && strings.Contains(txt, "p=") {
				dkimVerified = true
				break
			}
		}
	}

	now := time.Now().UTC()
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok = m.domains[domainID]
	if !ok {
		return Domain{}, errors.New("domain not found")
	}
	d.SPFStatus = audit.SPF
	d.DMARCStatus = audit.DMARC
	d.MXValid = audit.MXValid
	if dkimVerified {
		d.DKIMStatus = "verified"
	} else {
		d.DKIMStatus = "pending"
	}
	d.IsVerified = dkimVerified && audit.SPF == "pass"
	d.LastDNSCheckAt = &now

	for i := range d.Records {
		switch d.Records[i].Purpose {
		case "dkim_primary":
			d.Records[i].Verified = dkimVerified
		case "dmarc":
			d.Records[i].Verified = audit.DMARC == "pass"
		case "return_path":
			d.Records[i].Verified = audit.SPF == "pass"
		}
	}
	return *d, nil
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
