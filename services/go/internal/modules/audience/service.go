package audience

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"sync"
	"time"
)

type Audience struct {
	ID              string    `json:"id"`
	WorkspaceID     string    `json:"workspace_id"`
	Name            string    `json:"name"`
	PhysicalAddress string    `json:"physical_address"`
	DoubleOptIn     bool      `json:"double_opt_in"`
	ContactCount    int       `json:"contact_count"`
	CreatedAt       time.Time `json:"created_at"`
}

type ConsentLog struct {
	Action      string    `json:"action"` // opt_in | opt_out | rfc8058_one_click | dsar_erase
	Source      string    `json:"source"` // api | csv_import | signup_form | rfc8058_one_click
	ActorIP     string    `json:"actor_ip,omitempty"`
	ConsentText string    `json:"consent_text,omitempty"`
	RecordedAt  time.Time `json:"recorded_at"`
}

type Contact struct {
	ID            string            `json:"id"`
	WorkspaceID   string            `json:"workspace_id"`
	AudienceID    string            `json:"audience_id"`
	Email         string            `json:"email"`
	EmailHash     string            `json:"email_hash"`
	FirstName     string            `json:"first_name,omitempty"`
	LastName      string            `json:"last_name,omitempty"`
	Locale        string            `json:"locale"`
	ConsentStatus string            `json:"consent_status"` // subscribed | unsubscribed | pending | erased
	ConsentBasis  string            `json:"consent_basis"`  // explicit_opt_in | contractual | legitimate_interest
	Attributes    map[string]string `json:"attributes,omitempty"`
	ConsentLedger []ConsentLog      `json:"consent_ledger"`
	ErasedAt      *time.Time        `json:"erased_at,omitempty"`
	CreatedAt     time.Time         `json:"created_at"`
}

type ImportSummary struct {
	TotalRows        int      `json:"total_rows"`
	Imported         int      `json:"imported"`
	SkippedInvalid   int      `json:"skipped_invalid"`
	SkippedDisposable int     `json:"skipped_disposable"`
	HygieneRatioPct  float64  `json:"hygiene_bad_ratio_pct"`
	QuarantinedList  bool     `json:"quarantined_list"`
	Warnings         []string `json:"warnings,omitempty"`
}

var deaBlockSet = map[string]bool{
	"mailinator.com": true, "guerrillamail.com": true, "10minutemail.com": true,
	"tempmail.com": true, "temp-mail.org": true, "yopmail.com": true,
	"throwawaymail.com": true, "getnada.com": true, "trashmail.com": true,
}

type Manager struct {
	mu        sync.RWMutex
	audiences map[string]*Audience
	contacts  map[string]*Contact
}

func NewManager() *Manager {
	return &Manager{
		audiences: make(map[string]*Audience),
		contacts:  make(map[string]*Contact),
	}
}

func newID(prefix string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func hashEmail(email string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))
	return hex.EncodeToString(sum[:])
}

func (m *Manager) CreateAudience(workspaceID, name, physicalAddress string, doubleOptIn bool) (Audience, error) {
	if strings.TrimSpace(name) == "" {
		return Audience{}, errors.New("audience name is required")
	}
	if strings.TrimSpace(physicalAddress) == "" {
		physicalAddress = "Jakarta, Indonesia (Update CAN-SPAM / UU PDP address)"
	}
	a := &Audience{
		ID:              newID("aud"),
		WorkspaceID:     workspaceID,
		Name:            strings.TrimSpace(name),
		PhysicalAddress: strings.TrimSpace(physicalAddress),
		DoubleOptIn:     doubleOptIn,
		CreatedAt:       time.Now().UTC(),
	}
	m.mu.Lock()
	m.audiences[a.ID] = a
	m.mu.Unlock()
	return *a, nil
}

func (m *Manager) ListAudiences(workspaceID string) []Audience {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Audience, 0)
	for _, a := range m.audiences {
		if a.WorkspaceID == workspaceID {
			cp := *a
			count := 0
			for _, c := range m.contacts {
				if c.AudienceID == a.ID && c.ErasedAt == nil {
					count++
				}
			}
			cp.ContactCount = count
			out = append(out, cp)
		}
	}
	return out
}

func (m *Manager) GetAudience(workspaceID, audienceID string) (Audience, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	a, ok := m.audiences[audienceID]
	if !ok || a.WorkspaceID != workspaceID {
		return Audience{}, false
	}
	return *a, true
}

func cloneContact(c *Contact) Contact {
	if c == nil {
		return Contact{}
	}
	cp := *c
	if c.Attributes != nil {
		cp.Attributes = make(map[string]string, len(c.Attributes))
		for k, v := range c.Attributes {
			cp.Attributes[k] = v
		}
	}
	if c.ConsentLedger != nil {
		cp.ConsentLedger = append([]ConsentLog(nil), c.ConsentLedger...)
	}
	if c.ErasedAt != nil {
		t := *c.ErasedAt
		cp.ErasedAt = &t
	}
	return cp
}

func (m *Manager) UpsertContact(
	workspaceID, audienceID, rawEmail, firstName, lastName, locale, consentBasis, source, actorIP string,
	attrs map[string]string,
) (Contact, error) {
	email := strings.ToLower(strings.TrimSpace(rawEmail))
	if !isBasicValidEmail(email) {
		return Contact{}, errors.New("invalid contact email")
	}
	if locale == "" {
		locale = "id-ID"
	}
	if consentBasis == "" {
		consentBasis = "explicit_opt_in"
	}
	if source == "" {
		source = "api"
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	aud, ok := m.audiences[audienceID]
	if !ok || aud.WorkspaceID != workspaceID {
		return Contact{}, errors.New("audience not found")
	}

	eh := hashEmail(email)
	now := time.Now().UTC()
	for _, existing := range m.contacts {
		if existing.AudienceID == audienceID && existing.EmailHash == eh {
			if existing.ErasedAt != nil {
				return Contact{}, errors.New("contact previously erased under UU PDP/GDPR DSAR; re-import blocked")
			}
			existing.FirstName = firstName
			existing.LastName = lastName
			existing.Locale = locale
			if attrs != nil {
				copied := make(map[string]string, len(attrs))
				for k, v := range attrs {
					copied[k] = v
				}
				existing.Attributes = copied
			}
			return cloneContact(existing), nil
		}
	}

	var attrsCopy map[string]string
	if attrs != nil {
		attrsCopy = make(map[string]string, len(attrs))
		for k, v := range attrs {
			attrsCopy[k] = v
		}
	}
	c := &Contact{
		ID:            newID("cnt"),
		WorkspaceID:   workspaceID,
		AudienceID:    audienceID,
		Email:         email,
		EmailHash:     eh,
		FirstName:     strings.TrimSpace(firstName),
		LastName:      strings.TrimSpace(lastName),
		Locale:        locale,
		ConsentStatus: "subscribed",
		ConsentBasis:  consentBasis,
		Attributes:    attrsCopy,
		ConsentLedger: []ConsentLog{
			{
				Action:      "opt_in",
				Source:      source,
				ActorIP:     actorIP,
				ConsentText: "Verified opt-in (" + consentBasis + ")",
				RecordedAt:  now,
			},
		},
		CreatedAt: now,
	}
	m.contacts[c.ID] = c
	return cloneContact(c), nil
}

func (m *Manager) ListContacts(workspaceID, audienceID string) []Contact {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Contact, 0)
	for _, c := range m.contacts {
		if c.WorkspaceID == workspaceID && (audienceID == "" || c.AudienceID == audienceID) {
			out = append(out, cloneContact(c))
		}
	}
	return out
}

// ImportCSV parses CSV rows (email,first_name,last_name) with automatic Hygiene Pre-Scan.
// Rejects/quarantines the list if >15% of rows are invalid or disposable (purchased-list protection!).
func (m *Manager) ImportCSV(workspaceID, audienceID, csvData, actorIP string) (ImportSummary, error) {
	if _, ok := m.GetAudience(workspaceID, audienceID); !ok {
		return ImportSummary{}, errors.New("audience not found")
	}
	r := csv.NewReader(strings.NewReader(csvData))
	r.FieldsPerRecord = -1

	type row struct {
		email, first, last string
	}
	var validRows []row
	summary := ImportSummary{}

	rowIdx := 0
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil || len(rec) == 0 {
			continue
		}
		firstCol := strings.ToLower(strings.TrimSpace(rec[0]))
		if rowIdx == 0 && (firstCol == "email" || firstCol == "email_address") {
			rowIdx++
			continue
		}
		rowIdx++
		summary.TotalRows++

		if !isBasicValidEmail(firstCol) {
			summary.SkippedInvalid++
			continue
		}
		domain := firstCol[strings.IndexByte(firstCol, '@')+1:]
		if deaBlockSet[domain] {
			summary.SkippedDisposable++
			continue
		}
		var fn, ln string
		if len(rec) > 1 {
			fn = strings.TrimSpace(rec[1])
		}
		if len(rec) > 2 {
			ln = strings.TrimSpace(rec[2])
		}
		validRows = append(validRows, row{email: firstCol, first: fn, last: ln})
	}

	if summary.TotalRows > 0 {
		bad := summary.SkippedInvalid + summary.SkippedDisposable
		summary.HygieneRatioPct = float64(bad) * 100.0 / float64(summary.TotalRows)
		if summary.TotalRows >= 5 && summary.HygieneRatioPct > 15.0 {
			summary.QuarantinedList = true
			summary.Warnings = append(summary.Warnings, "Import rejected: >15% invalid/disposable emails detected (Send-It Hygiene Shield).")
			return summary, nil
		}
	}

	for _, vr := range validRows {
		if _, err := m.UpsertContact(workspaceID, audienceID, vr.email, vr.first, vr.last, "id-ID", "explicit_opt_in", "csv_import", actorIP, nil); err == nil {
			summary.Imported++
		}
	}
	return summary, nil
}

// MarkUnsubscribed updates contact consent status and records immutable RFC 8058 proof.
func (m *Manager) MarkUnsubscribed(workspaceID, email, source, actorIP string) int {
	eh := hashEmail(email)
	now := time.Now().UTC()
	updated := 0
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.contacts {
		if c.WorkspaceID == workspaceID && c.EmailHash == eh && c.ErasedAt == nil {
			c.ConsentStatus = "unsubscribed"
			c.ConsentLedger = append(c.ConsentLedger, ConsentLog{
				Action:     "opt_out",
				Source:     source,
				ActorIP:    actorIP,
				RecordedAt: now,
			})
			updated++
		}
	}
	return updated
}

// EraseDSAR executes UU PDP Art. 43 / GDPR Art. 17 right-to-erasure, scrubbing PII while
// retaining EmailHash so the erased user cannot be accidentally re-imported and emailed.
func (m *Manager) EraseDSAR(workspaceID, contactID, actorIP string) (erasedEmail string, contact Contact, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.contacts[contactID]
	if !ok || c.WorkspaceID != workspaceID {
		return "", Contact{}, errors.New("contact not found")
	}
	if c.ErasedAt != nil {
		return "", cloneContact(c), nil
	}
	now := time.Now().UTC()
	originalEmail := c.Email
	c.Email = "erased_" + c.ID + "@redacted.local"
	c.FirstName = ""
	c.LastName = ""
	c.Attributes = nil
	c.ConsentStatus = "erased"
	c.ErasedAt = &now
	c.ConsentLedger = append(c.ConsentLedger, ConsentLog{
		Action:      "dsar_erase",
		Source:      "api",
		ActorIP:     actorIP,
		ConsentText: "UU PDP Art. 43 / GDPR Art. 17 erasure executed; one-way hash retained for suppression",
		RecordedAt:  now,
	})
	return originalEmail, cloneContact(c), nil
}

// EraseDSARByEmail executes UU PDP Art. 43 / GDPR Art. 17 right-to-erasure across all matching email records in a workspace.
func (m *Manager) EraseDSARByEmail(workspaceID, email, actorIP string) int {
	eh := hashEmail(email)
	now := time.Now().UTC()
	erased := 0
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.contacts {
		if c.WorkspaceID == workspaceID && c.EmailHash == eh && c.ErasedAt == nil {
			c.Email = "erased_" + c.ID + "@redacted.local"
			c.FirstName = ""
			c.LastName = ""
			c.Attributes = nil
			c.ConsentStatus = "erased"
			c.ErasedAt = &now
			c.ConsentLedger = append(c.ConsentLedger, ConsentLog{
				Action:      "dsar_erase",
				Source:      "admin_dpo",
				ActorIP:     actorIP,
				ConsentText: "UU PDP Art. 43 / GDPR Art. 17 erasure executed via DPO portal",
				RecordedAt:  now,
			})
			erased++
		}
	}
	return erased
}

func isBasicValidEmail(email string) bool {
	parts := strings.Split(email, "@")
	return len(parts) == 2 && parts[0] != "" && strings.Contains(parts[1], ".") && !strings.Contains(email, " ")
}
