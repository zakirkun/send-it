package customerportal

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/send-it/sendit-core/internal/infrastructure/config"
	"github.com/send-it/sendit-core/internal/infrastructure/crypto/totp"
)

const (
	userPBKDF2Iterations = 100_000
	gmailClipBytes       = 102400 // 100 KiB / ~102 KB Gmail clipping threshold
)

// WorkspaceRoleScopes maps Customer Workspace RBAC roles to canonical API scopes.
var WorkspaceRoleScopes = map[string][]string{
	"owner":     {"*"},
	"admin":     {"emails:send", "emails:read", "guard:check", "guard:manage", "domains:manage", "webhooks:manage", "keys:manage", "campaigns:write", "contacts:write", "templates:manage", "streams:manage", "team:manage", "verify:run", "billing:manage"},
	"developer": {"emails:send", "emails:read", "guard:check", "domains:manage", "webhooks:manage", "keys:manage", "templates:manage", "streams:manage", "verify:run"},
	"marketer":  {"emails:send", "emails:read", "guard:check", "campaigns:write", "contacts:write", "templates:manage", "verify:run"},
	"billing":   {"emails:read", "billing:manage"},
	"readonly":  {"emails:read", "guard:check"},
}

// --- 1. Customer Accounts, Sessions & Workspace Team RBAC ---

type CustomerUser struct {
	ID           string    `json:"id"`
	Email        string    `json:"email"`
	FullName     string    `json:"full_name"`
	PasswordHash string    `json:"-"`
	PasswordSalt string    `json:"-"`
	TOTPSecret   string    `json:"-"`
	MFAEnabled   bool      `json:"mfa_enabled"`
	WorkspaceID  string    `json:"workspace_id"`
	Role         string    `json:"role"` // owner | admin | developer | marketer | billing | readonly
	CreatedAt    time.Time `json:"created_at"`
}

type CustomerSession struct {
	ID          string    `json:"id"`
	UserID      string    `json:"user_id"`
	Email       string    `json:"email"`
	WorkspaceID string    `json:"workspace_id"`
	Role        string    `json:"role"`
	Scopes      []string  `json:"scopes"`
	ExpiresAt   time.Time `json:"expires_at"`
	Revoked     bool      `json:"revoked"`
	CreatedAt   time.Time `json:"created_at"`
}

type TeamMember struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	Email       string    `json:"email"`
	FullName    string    `json:"full_name"`
	Role        string    `json:"role"`
	Status      string    `json:"status"` // active | invited
	InvitedBy   string    `json:"invited_by,omitempty"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// --- 2. Virtual Email Testing Sandbox / Catch-All Inbox ---

type SandboxMessage struct {
	ID           string            `json:"id"`
	WorkspaceID  string            `json:"workspace_id"`
	Stream       string            `json:"stream"`
	From         string            `json:"from"`
	To           []string          `json:"to"`
	Subject      string            `json:"subject"`
	HTMLBody     string            `json:"html_body"`
	TextBody     string            `json:"text_body"`
	Headers      map[string]string `json:"headers,omitempty"`
	HTMLBytes    int               `json:"html_bytes"`
	GmailClipped bool              `json:"gmail_clipped"`
	Links        []string          `json:"links"`
	GuardVerdict string            `json:"guard_verdict"`
	GuardGrade   string            `json:"guard_grade"`
	SpamScore    float64           `json:"spam_score"`
	AIPhishScore float64           `json:"ai_phish_score"`
	CreatedAt    time.Time         `json:"created_at"`
}

// --- 3. Versioned Email Template Studio with Localization ---

type LocalizedContent struct {
	Subject  string `json:"subject"`
	HTMLBody string `json:"html_body"`
	TextBody string `json:"text_body"`
	RTL      bool   `json:"rtl,omitempty"`
}

type TemplateVersion struct {
	Version         int                         `json:"version"`
	Status          string                      `json:"status"` // draft | published
	ChangeNote      string                      `json:"change_note"`
	Locales         map[string]LocalizedContent `json:"locales"`
	SampleVariables map[string]any              `json:"sample_variables,omitempty"`
	CreatedBy       string                      `json:"created_by"`
	CreatedAt       time.Time                   `json:"created_at"`
}

type EmailTemplate struct {
	ID               string            `json:"id"`
	WorkspaceID      string            `json:"workspace_id"`
	Slug             string            `json:"slug"`
	Name             string            `json:"name"`
	Category         string            `json:"category"` // transactional | broadcast
	DefaultLocale    string            `json:"default_locale"`
	PublishedVersion int               `json:"published_version"`
	Versions         []TemplateVersion `json:"versions"`
	UpdatedAt        time.Time         `json:"updated_at"`
}

type RenderedTemplate struct {
	TemplateID    string `json:"template_id"`
	Slug          string `json:"slug"`
	Version       int    `json:"version"`
	LocaleUsed    string `json:"locale_used"`
	Subject       string `json:"subject"`
	HTMLBody      string `json:"html_body"`
	TextBody      string `json:"text_body"`
	RTL           bool   `json:"rtl"`
	HTMLBytes     int    `json:"html_bytes"`
	GmailClipped  bool   `json:"gmail_clipped"`
	ExtractedVars []string `json:"extracted_vars,omitempty"`
}

// --- 4. Message Streams, Scheduled Send (send_at) & Rich Activity Timeline ---

type MessageStream struct {
	Slug              string    `json:"slug"`
	WorkspaceID       string    `json:"workspace_id"`
	Name              string    `json:"name"`
	StreamType        string    `json:"stream_type"` // transactional | broadcast
	TrackOpens        bool      `json:"track_opens"`
	TrackClicks       bool      `json:"track_clicks"`
	ZeroBodyRetention bool      `json:"zero_body_retention"`
	Description       string    `json:"description"`
	CreatedAt         time.Time `json:"created_at"`
}

type ScheduledEmail struct {
	ID              string         `json:"id"`
	WorkspaceID     string         `json:"workspace_id"`
	Stream          string         `json:"stream"`
	From            string         `json:"from"`
	To              []string       `json:"to"`
	Subject         string         `json:"subject"`
	HTML            string         `json:"html,omitempty"`
	Text            string         `json:"text,omitempty"`
	TemplateID      string         `json:"template_id,omitempty"`
	Locale          string         `json:"locale,omitempty"`
	Variables       map[string]any `json:"variables,omitempty"`
	SendAt          time.Time      `json:"send_at"`
	Status          string         `json:"status"` // scheduled | dispatching | dispatched | cancelled | failed | blocked
	MessageID       string         `json:"message_id,omitempty"`
	ErrorDetail     string         `json:"error_detail,omitempty"`
	CreatedAt       time.Time      `json:"created_at"`
}

type ActivityEvent struct {
	Stage     string    `json:"stage"` // accepted | guard_evaluated | dkim_signed | queued_mta | sandbox_captured | scheduled | resent | blocked | quarantined
	Detail    string    `json:"detail"`
	Timestamp time.Time `json:"timestamp"`
}

type MessageActivity struct {
	MessageID         string          `json:"message_id"`
	WorkspaceID       string          `json:"workspace_id"`
	Stream            string          `json:"stream"`
	From              string          `json:"from"`
	To                []string        `json:"to"`
	Subject           string          `json:"subject"`
	HTMLPreview       string          `json:"html_preview,omitempty"`
	TextPreview       string          `json:"text_preview,omitempty"`
	ZeroBodyRetention bool            `json:"zero_body_retention"`
	DeliveryBackend   string          `json:"delivery_backend"`
	GuardVerdict      string          `json:"guard_verdict"`
	SpamScore         float64         `json:"spam_score"`
	Status            string          `json:"status"`
	Timeline          []ActivityEvent `json:"timeline"`
	CreatedAt         time.Time       `json:"created_at"`
}

var (
	hrefPattern = regexp.MustCompile(`https?://[^\s"'<>]+`)
	varPattern  = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_.-]+)\s*\}\}`)
	wsSlugClean = regexp.MustCompile(`[^a-z0-9_]+`)
)

func cloneSession(s *CustomerSession) CustomerSession {
	if s == nil {
		return CustomerSession{}
	}
	cp := *s
	if s.Scopes != nil {
		cp.Scopes = append([]string(nil), s.Scopes...)
	}
	return cp
}

func cloneSandbox(m *SandboxMessage) SandboxMessage {
	if m == nil {
		return SandboxMessage{}
	}
	cp := *m
	if m.To != nil {
		cp.To = append([]string(nil), m.To...)
	}
	if m.Links != nil {
		cp.Links = append([]string(nil), m.Links...)
	}
	if m.Headers != nil {
		cp.Headers = make(map[string]string, len(m.Headers))
		for k, v := range m.Headers {
			cp.Headers[k] = v
		}
	}
	return cp
}

func cloneTemplate(t *EmailTemplate) EmailTemplate {
	if t == nil {
		return EmailTemplate{}
	}
	cp := *t
	if t.Versions != nil {
		cp.Versions = make([]TemplateVersion, len(t.Versions))
		for i, v := range t.Versions {
			vcp := v
			if v.Locales != nil {
				vcp.Locales = make(map[string]LocalizedContent, len(v.Locales))
				for lk, lv := range v.Locales {
					vcp.Locales[lk] = lv
				}
			}
			if v.SampleVariables != nil {
				vcp.SampleVariables = make(map[string]any, len(v.SampleVariables))
				for vk, vv := range v.SampleVariables {
					vcp.SampleVariables[vk] = vv
				}
			}
			cp.Versions[i] = vcp
		}
	}
	return cp
}

func cloneScheduled(s *ScheduledEmail) ScheduledEmail {
	if s == nil {
		return ScheduledEmail{}
	}
	cp := *s
	if s.To != nil {
		cp.To = append([]string(nil), s.To...)
	}
	if s.Variables != nil {
		cp.Variables = make(map[string]any, len(s.Variables))
		for k, v := range s.Variables {
			cp.Variables[k] = v
		}
	}
	return cp
}

func cloneActivity(a *MessageActivity) MessageActivity {
	if a == nil {
		return MessageActivity{}
	}
	cp := *a
	if a.To != nil {
		cp.To = append([]string(nil), a.To...)
	}
	if a.Timeline != nil {
		cp.Timeline = append([]ActivityEvent(nil), a.Timeline...)
	}
	return cp
}

type Manager struct {
	mu            sync.RWMutex
	signingSecret []byte
	users         map[string]*CustomerUser
	sessions      map[string]*CustomerSession
	teamMembers   map[string][]*TeamMember      // keyed by workspaceID
	sandbox       map[string][]*SandboxMessage  // keyed by workspaceID
	templates     map[string]*EmailTemplate     // keyed by template ID
	streams       map[string]*MessageStream     // keyed by workspaceID + ":" + slug
	scheduled     map[string]*ScheduledEmail    // keyed by scheduled ID
	activities    map[string]*MessageActivity   // keyed by message ID
}

func NewManager(signingSecret string) *Manager {
	trimmed := strings.TrimSpace(signingSecret)
	if trimmed == "" {
		if config.IsDevMode() {
			trimmed = "sendit-customer-portal-dev-session-secret"
		} else {
			trimmed = randomHex(32)
		}
	}
	m := &Manager{
		signingSecret: []byte(trimmed),
		users:         make(map[string]*CustomerUser),
		sessions:      make(map[string]*CustomerSession),
		teamMembers:   make(map[string][]*TeamMember),
		sandbox:       make(map[string][]*SandboxMessage),
		templates:     make(map[string]*EmailTemplate),
		streams:       make(map[string]*MessageStream),
		scheduled:     make(map[string]*ScheduledEmail),
		activities:    make(map[string]*MessageActivity),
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

	// Seed default dev workspace customer account & teammates
	_, _ = m.registerInternal("usr_demo_owner", "dev@acme.co.id", "Budi Santoso (Owner)", "SendItUser#2026", "ws_dev_default", "owner", false)
	_, _ = m.registerInternal("usr_demo_mkt", "marketer@acme.co.id", "Sari Wijaya (Marketer)", "SendItUser#2026", "ws_dev_default", "marketer", false)
	_, _ = m.registerInternal("usr_demo_ro", "viewer@acme.co.id", "Dimas (Read-Only)", "SendItUser#2026", "ws_dev_default", "readonly", false)

	// Seed default isolated Message Streams for ws_dev_default
	m.ensureDefaultStreamsLocked("ws_dev_default")

	// Seed 2 bilingual EN/ID versioned templates
	m.templates["tpl_otp_login"] = &EmailTemplate{
		ID: "tpl_otp_login", WorkspaceID: "ws_dev_default", Slug: "otp-login",
		Name: "Login OTP Verification", Category: "transactional", DefaultLocale: "en", PublishedVersion: 1,
		Versions: []TemplateVersion{
			{
				Version: 1, Status: "published", ChangeNote: "Initial bilingual EN/ID OTP template",
				SampleVariables: map[string]any{"name": "Budi", "otp_code": "492810", "expires_minutes": "5"},
				Locales: map[string]LocalizedContent{
					"en": {
						Subject:  "Your verification code is {{otp_code}}",
						HTMLBody: "<div style='font-family:sans-serif;padding:24px'><h2>Hi {{name}},</h2><p>Your one-time verification code is:</p><div style='font-size:28px;font-weight:bold;letter-spacing:4px;padding:12px 0'>{{otp_code}}</div><p>This code expires in {{expires_minutes}} minutes.</p></div>",
						TextBody: "Hi {{name}}, your verification code is {{otp_code}}. Expires in {{expires_minutes}} minutes.",
					},
					"id": {
						Subject:  "Kode verifikasi OTP Anda: {{otp_code}}",
						HTMLBody: "<div style='font-family:sans-serif;padding:24px'><h2>Halo {{name}},</h2><p>Gunakan kode verifikasi sekali pakai berikut:</p><div style='font-size:28px;font-weight:bold;letter-spacing:4px;padding:12px 0'>{{otp_code}}</div><p>Kode ini berlaku selama {{expires_minutes}} menit. Jangan bagikan kepada siapapun.</p></div>",
						TextBody: "Halo {{name}}, kode verifikasi Anda adalah {{otp_code}}. Berlaku {{expires_minutes}} menit.",
					},
				},
				CreatedBy: "dev@acme.co.id", CreatedAt: now,
			},
		},
		UpdatedAt: now,
	}

	m.templates["tpl_invoice_receipt"] = &EmailTemplate{
		ID: "tpl_invoice_receipt", WorkspaceID: "ws_dev_default", Slug: "invoice-receipt",
		Name: "Invoice & PPN Receipt", Category: "transactional", DefaultLocale: "id", PublishedVersion: 1,
		Versions: []TemplateVersion{
			{
				Version: 1, Status: "published", ChangeNote: "PMK 131/2024 Indonesian receipt template",
				SampleVariables: map[string]any{"customer_name": "PT Nusantara Digital", "invoice_no": "INV-2026-0042", "total_idr": "Rp 831.390"},
				Locales: map[string]LocalizedContent{
					"id": {
						Subject:  "Bukti Pembayaran Invoice {{invoice_no}}",
						HTMLBody: "<div style='font-family:sans-serif;padding:24px'><h2>Terima kasih, {{customer_name}}</h2><p>Pembayaran untuk invoice <strong>{{invoice_no}}</strong> sebesar <strong>{{total_idr}}</strong> (termasuk PPN 11% efektif) telah diterima.</p></div>",
						TextBody: "Terima kasih {{customer_name}}. Pembayaran invoice {{invoice_no}} sebesar {{total_idr}} telah diterima.",
					},
					"en": {
						Subject:  "Payment Receipt for Invoice {{invoice_no}}",
						HTMLBody: "<div style='font-family:sans-serif;padding:24px'><h2>Thank you, {{customer_name}}</h2><p>Your payment for invoice <strong>{{invoice_no}}</strong> totaling <strong>{{total_idr}}</strong> has been received.</p></div>",
						TextBody: "Thank you {{customer_name}}. Payment for invoice {{invoice_no}} ({{total_idr}}) received.",
					},
				},
				CreatedBy: "dev@acme.co.id", CreatedAt: now,
			},
		},
		UpdatedAt: now,
	}
}

func (m *Manager) ensureDefaultStreamsLocked(wsID string) {
	now := time.Now().UTC()
	defaults := []MessageStream{
		{Slug: "tx-default", WorkspaceID: wsID, Name: "Transactional Default", StreamType: "transactional", TrackOpens: false, TrackClicks: false, ZeroBodyRetention: false, Description: "Core transactional receipts, alerts, and notifications", CreatedAt: now},
		{Slug: "tx-otp", WorkspaceID: wsID, Name: "High-Priority Security OTP", StreamType: "transactional", TrackOpens: false, TrackClicks: false, ZeroBodyRetention: true, Description: "Zero-Body-Retention stream for OTPs & password resets", CreatedAt: now},
		{Slug: "mkt-default", WorkspaceID: wsID, Name: "Marketing Broadcasts", StreamType: "broadcast", TrackOpens: true, TrackClicks: true, ZeroBodyRetention: false, Description: "Newsletters, announcements, and RFC 8058 promotional campaigns", CreatedAt: now},
	}
	for i := range defaults {
		key := wsID + ":" + defaults[i].Slug
		if _, exists := m.streams[key]; !exists {
			cp := defaults[i]
			m.streams[key] = &cp
		}
	}
}

// --- Customer Auth & Workspace Team RBAC ---

func (m *Manager) registerInternal(id, email, fullName, password, workspaceID, role string, enableMFA bool) (CustomerUser, error) {
	normEmail := strings.ToLower(strings.TrimSpace(email))
	if normEmail == "" || !strings.Contains(normEmail, "@") || len(password) < 8 {
		return CustomerUser{}, errors.New("valid email and password (min 8 chars) are required")
	}
	if _, ok := WorkspaceRoleScopes[role]; !ok {
		role = "owner"
	}
	if workspaceID == "" {
		workspaceID = newID("ws")
	}
	if id == "" {
		id = newID("usr")
	}
	for _, existing := range m.users {
		if existing.Email == normEmail {
			return CustomerUser{}, errors.New("email is already registered")
		}
	}
	salt := randomHex(16)
	hash := pbkdf2SHA256(password, salt, userPBKDF2Iterations)
	u := &CustomerUser{
		ID:           id,
		Email:        normEmail,
		FullName:     strings.TrimSpace(fullName),
		PasswordHash: hash,
		PasswordSalt: salt,
		TOTPSecret:   totp.GenerateTOTPSecret(),
		MFAEnabled:   enableMFA,
		WorkspaceID:  workspaceID,
		Role:         role,
		CreatedAt:    time.Now().UTC(),
	}
	m.users[u.ID] = u
	m.ensureDefaultStreamsLocked(workspaceID)
	m.teamMembers[workspaceID] = append(m.teamMembers[workspaceID], &TeamMember{
		ID:          u.ID,
		WorkspaceID: workspaceID,
		Email:       u.Email,
		FullName:    u.FullName,
		Role:        u.Role,
		Status:      "active",
		UpdatedAt:   u.CreatedAt,
	})
	return *u, nil
}

func (m *Manager) Register(email, fullName, password, workspaceName string) (CustomerUser, CustomerSession, string, error) {
	normEmail := strings.ToLower(strings.TrimSpace(email))
	if normEmail == "" || !strings.Contains(normEmail, "@") || len(password) < 8 {
		return CustomerUser{}, CustomerSession{}, "", errors.New("valid email and password (min 8 chars) are required")
	}
	// Run PBKDF2 completely outside the global mutex to avoid DoS stalls.
	salt := randomHex(16)
	hash := pbkdf2SHA256(password, salt, userPBKDF2Iterations)
	totpSec := totp.GenerateTOTPSecret()

	wsID := newID("ws")
	if strings.TrimSpace(workspaceName) != "" {
		clean := wsSlugClean.ReplaceAllString(strings.ToLower(strings.TrimSpace(workspaceName)), "_")
		clean = strings.Trim(clean, "_")
		if len(clean) > 16 {
			clean = clean[:16]
		}
		if clean != "" {
			wsID = "ws_" + clean + "_" + randomHex(6)
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.users {
		if existing.Email == normEmail {
			return CustomerUser{}, CustomerSession{}, "", errors.New("email is already registered")
		}
	}
	u := &CustomerUser{
		ID:           newID("usr"),
		Email:        normEmail,
		FullName:     strings.TrimSpace(fullName),
		PasswordHash: hash,
		PasswordSalt: salt,
		TOTPSecret:   totpSec,
		MFAEnabled:   false,
		WorkspaceID:  wsID,
		Role:         "owner",
		CreatedAt:    time.Now().UTC(),
	}
	m.users[u.ID] = u
	m.ensureDefaultStreamsLocked(wsID)
	m.teamMembers[wsID] = append(m.teamMembers[wsID], &TeamMember{
		ID:          u.ID,
		WorkspaceID: wsID,
		Email:       u.Email,
		FullName:    u.FullName,
		Role:        u.Role,
		Status:      "active",
		UpdatedAt:   u.CreatedAt,
	})
	sess, tok := m.issueSessionLocked(*u)
	return *u, sess, tok, nil
}

func (m *Manager) Login(email, password, totpCode string) (CustomerUser, CustomerSession, string, error) {
	norm := strings.ToLower(strings.TrimSpace(email))

	// Phase 1: Snapshot salt/hash under RLock (never hold lock during PBKDF2!).
	m.mu.RLock()
	var (
		targetID   string
		targetSalt string
		targetHash string
	)
	for _, u := range m.users {
		if u.Email == norm {
			targetID = u.ID
			targetSalt = u.PasswordSalt
			targetHash = u.PasswordHash
			break
		}
	}
	m.mu.RUnlock()

	if targetID == "" {
		_ = pbkdf2SHA256(password, "dummy-customer-salt", userPBKDF2Iterations)
		return CustomerUser{}, CustomerSession{}, "", errors.New("invalid email or password")
	}

	// Phase 2: Compute PBKDF2 completely lock-free.
	computed := pbkdf2SHA256(password, targetSalt, userPBKDF2Iterations)
	if subtle.ConstantTimeCompare([]byte(computed), []byte(targetHash)) != 1 {
		return CustomerUser{}, CustomerSession{}, "", errors.New("invalid email or password")
	}

	// Phase 3: Re-acquire write lock for MFA check & session issuance.
	m.mu.Lock()
	defer m.mu.Unlock()
	found, exists := m.users[targetID]
	if !exists {
		return CustomerUser{}, CustomerSession{}, "", errors.New("invalid email or password")
	}
	if found.MFAEnabled && !totp.VerifyTOTPCode(found.TOTPSecret, totpCode, time.Now().UTC()) {
		return CustomerUser{}, CustomerSession{}, "", errors.New("valid 6-digit TOTP MFA code required")
	}
	sess, tok := m.issueSessionLocked(*found)
	return *found, sess, tok, nil
}

func (m *Manager) EnableMFA(userID string) (string, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[userID]
	if !ok {
		return "", "", errors.New("user not found")
	}
	if u.TOTPSecret == "" {
		u.TOTPSecret = totp.GenerateTOTPSecret()
	}
	u.MFAEnabled = true
	uri := totp.ProvisioningURI("Send-It Console", u.Email, u.TOTPSecret)
	return u.TOTPSecret, uri, nil
}

// BeginMFAEnrollment returns a TOTP secret and otpauth URI without activating MFA until ConfirmMFA succeeds.
func (m *Manager) BeginMFAEnrollment(userID string) (string, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[userID]
	if !ok {
		return "", "", errors.New("user not found")
	}
	if !u.MFAEnabled {
		u.TOTPSecret = totp.GenerateTOTPSecret()
	}
	uri := totp.ProvisioningURI("Send-It Console", u.Email, u.TOTPSecret)
	return u.TOTPSecret, uri, nil
}

// ConfirmMFA verifies a 6-digit TOTP code before activating MFA so users cannot lock themselves out.
func (m *Manager) ConfirmMFA(userID, code string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[userID]
	if !ok {
		return errors.New("user not found")
	}
	if !totp.VerifyTOTPCode(u.TOTPSecret, code, time.Now().UTC()) {
		return errors.New("invalid 6-digit TOTP verification code")
	}
	u.MFAEnabled = true
	return nil
}

func (m *Manager) issueSessionLocked(u CustomerUser) (CustomerSession, string) {
	now := time.Now().UTC()
	scopes := WorkspaceRoleScopes[u.Role]
	if len(scopes) == 0 {
		scopes = []string{"emails:read", "guard:check"}
	}
	sess := &CustomerSession{
		ID:          "csess_" + randomHex(8),
		UserID:      u.ID,
		Email:       u.Email,
		WorkspaceID: u.WorkspaceID,
		Role:        u.Role,
		Scopes:      append([]string(nil), scopes...),
		ExpiresAt:   now.Add(24 * time.Hour),
		CreatedAt:   now,
	}
	m.sessions[sess.ID] = sess
	return cloneSession(sess), m.signToken(sess.ID)
}

func (m *Manager) ValidateSession(authHeader string) (CustomerSession, bool) {
	if !strings.HasPrefix(strings.TrimSpace(authHeader), "Bearer ") {
		return CustomerSession{}, false
	}
	raw := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(authHeader), "Bearer "))
	if !strings.HasPrefix(raw, "usrsess_") {
		return CustomerSession{}, false
	}
	parts := strings.Split(strings.TrimPrefix(raw, "usrsess_"), ".")
	if len(parts) != 2 {
		return CustomerSession{}, false
	}
	sessID, sig := parts[0], parts[1]
	expected := m.computeSig(sessID)
	if subtle.ConstantTimeCompare([]byte(sig), []byte(expected)) != 1 {
		return CustomerSession{}, false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.sessions[sessID]
	if !ok || s.Revoked || time.Now().UTC().After(s.ExpiresAt) {
		return CustomerSession{}, false
	}
	if _, uExists := m.users[s.UserID]; !uExists {
		return CustomerSession{}, false
	}
	return cloneSession(s), true
}

func (m *Manager) GetUserByID(userID string) (CustomerUser, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	u, ok := m.users[userID]
	if !ok {
		return CustomerUser{}, false
	}
	return *u, true
}

func (m *Manager) RevokeSession(sessionID string) {
	m.mu.Lock()
	if s, ok := m.sessions[sessionID]; ok {
		s.Revoked = true
	}
	m.mu.Unlock()
}

func (m *Manager) signToken(sessionID string) string {
	return "usrsess_" + sessionID + "." + m.computeSig(sessionID)
}

func (m *Manager) computeSig(sessionID string) string {
	mac := hmac.New(sha256.New, m.signingSecret)
	mac.Write([]byte(sessionID))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// --- Team Member RBAC CRUD ---

func (m *Manager) ListTeam(workspaceID string) []TeamMember {
	m.mu.RLock()
	defer m.mu.RUnlock()
	src := m.teamMembers[workspaceID]
	out := make([]TeamMember, 0, len(src))
	for _, tm := range src {
		out = append(out, *tm)
	}
	return out
}

func (m *Manager) InviteTeamMember(workspaceID, email, fullName, role, invitedBy string) (TeamMember, error) {
	norm := strings.ToLower(strings.TrimSpace(email))
	if norm == "" || !strings.Contains(norm, "@") {
		return TeamMember{}, errors.New("valid teammate email is required")
	}
	cleanRole := strings.ToLower(strings.TrimSpace(role))
	if _, ok := WorkspaceRoleScopes[cleanRole]; !ok {
		return TeamMember{}, errors.New("invalid workspace role (owner, admin, developer, marketer, billing, readonly)")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.teamMembers[workspaceID] {
		if existing.Email == norm {
			return TeamMember{}, errors.New("teammate already exists in workspace")
		}
	}
	tm := &TeamMember{
		ID:          newID("mem"),
		WorkspaceID: workspaceID,
		Email:       norm,
		FullName:    strings.TrimSpace(fullName),
		Role:        cleanRole,
		Status:      "invited",
		InvitedBy:   invitedBy,
		UpdatedAt:   time.Now().UTC(),
	}
	m.teamMembers[workspaceID] = append(m.teamMembers[workspaceID], tm)
	return *tm, nil
}

func (m *Manager) revokeUserSessionsLocked(userID string) {
	for _, s := range m.sessions {
		if s.UserID == userID {
			s.Revoked = true
		}
	}
}

func (m *Manager) UpdateTeamMemberRole(workspaceID, memberID, newRole string) (TeamMember, error) {
	cleanRole := strings.ToLower(strings.TrimSpace(newRole))
	if _, ok := WorkspaceRoleScopes[cleanRole]; !ok {
		return TeamMember{}, errors.New("invalid workspace role")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, tm := range m.teamMembers[workspaceID] {
		if tm.ID == memberID {
			tm.Role = cleanRole
			tm.UpdatedAt = time.Now().UTC()
			if u, ok := m.users[tm.ID]; ok {
				u.Role = cleanRole
			}
			m.revokeUserSessionsLocked(tm.ID)
			return *tm, nil
		}
	}
	return TeamMember{}, errors.New("team member not found")
}

func (m *Manager) RemoveTeamMember(workspaceID, memberID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	list := m.teamMembers[workspaceID]
	for i, tm := range list {
		if tm.ID == memberID {
			if tm.Role == "owner" {
				return false // Protect workspace owner from accidental lockout
			}
			m.teamMembers[workspaceID] = append(list[:i], list[i+1:]...)
			m.revokeUserSessionsLocked(tm.ID)
			delete(m.users, tm.ID)
			return true
		}
	}
	return false
}

// --- 2. Virtual Sandbox Inbox ---

func (m *Manager) CaptureSandbox(msg SandboxMessage) SandboxMessage {
	if msg.ID == "" {
		msg.ID = newID("sbx")
	}
	msg.HTMLBytes = len([]byte(msg.HTMLBody))
	msg.GmailClipped = msg.HTMLBytes > gmailClipBytes
	msg.Links = dedupeStrings(hrefPattern.FindAllString(msg.HTMLBody+"\n"+msg.TextBody, 30))
	msg.CreatedAt = time.Now().UTC()

	cp := cloneSandbox(&msg)
	m.mu.Lock()
	list := append([]*SandboxMessage{&cp}, m.sandbox[cp.WorkspaceID]...)
	if len(list) > 100 {
		list = list[:100]
	}
	m.sandbox[cp.WorkspaceID] = list
	m.mu.Unlock()
	return cloneSandbox(&cp)
}

func (m *Manager) ListSandbox(workspaceID, toFilter, query string) []SandboxMessage {
	m.mu.RLock()
	defer m.mu.RUnlock()
	tf := strings.ToLower(strings.TrimSpace(toFilter))
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]SandboxMessage, 0)
	for _, s := range m.sandbox[workspaceID] {
		if tf != "" {
			matchedTo := false
			for _, r := range s.To {
				if strings.Contains(strings.ToLower(r), tf) {
					matchedTo = true
					break
				}
			}
			if !matchedTo {
				continue
			}
		}
		if q != "" && !strings.Contains(strings.ToLower(s.Subject), q) && !strings.Contains(strings.ToLower(s.TextBody), q) {
			continue
		}
		out = append(out, cloneSandbox(s))
	}
	return out
}

func (m *Manager) DeleteSandboxMessage(workspaceID, id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	list := m.sandbox[workspaceID]
	for i, s := range list {
		if s.ID == id {
			m.sandbox[workspaceID] = append(list[:i], list[i+1:]...)
			return true
		}
	}
	return false
}

func (m *Manager) ClearSandbox(workspaceID string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := len(m.sandbox[workspaceID])
	m.sandbox[workspaceID] = nil
	return n
}

// --- 3. Versioned Email Template Studio ---

func (m *Manager) ListTemplates(workspaceID string) []EmailTemplate {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]EmailTemplate, 0)
	for _, t := range m.templates {
		if t.WorkspaceID == workspaceID {
			out = append(out, cloneTemplate(t))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slug < out[j].Slug })
	return out
}

func (m *Manager) CreateTemplate(workspaceID, slug, name, category, defaultLocale string, locales map[string]LocalizedContent, sampleVars map[string]any, publish bool, actor string) (EmailTemplate, error) {
	cleanSlug := strings.ToLower(strings.TrimSpace(slug))
	if cleanSlug == "" || strings.TrimSpace(name) == "" || len(locales) == 0 {
		return EmailTemplate{}, errors.New("slug, name, and at least one locale content block are required")
	}
	if defaultLocale == "" {
		for k := range locales {
			defaultLocale = k
			break
		}
	}
	if category == "" {
		category = "transactional"
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.templates {
		if existing.WorkspaceID == workspaceID && existing.Slug == cleanSlug {
			return EmailTemplate{}, errors.New("template slug already exists in workspace")
		}
	}
	now := time.Now().UTC()
	status := "draft"
	pubVer := 0
	if publish {
		status = "published"
		pubVer = 1
	}
	tpl := &EmailTemplate{
		ID:               newID("tpl"),
		WorkspaceID:      workspaceID,
		Slug:             cleanSlug,
		Name:             strings.TrimSpace(name),
		Category:         category,
		DefaultLocale:    strings.ToLower(defaultLocale),
		PublishedVersion: pubVer,
		Versions: []TemplateVersion{
			{
				Version: 1, Status: status, ChangeNote: "Initial version",
				Locales: locales, SampleVariables: sampleVars, CreatedBy: actor, CreatedAt: now,
			},
		},
		UpdatedAt: now,
	}
	m.templates[tpl.ID] = tpl
	return cloneTemplate(tpl), nil
}

func (m *Manager) AddTemplateVersion(workspaceID, idOrSlug, changeNote string, locales map[string]LocalizedContent, sampleVars map[string]any, publish bool, actor string) (EmailTemplate, error) {
	if len(locales) == 0 {
		return EmailTemplate{}, errors.New("locales content is required")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	tpl := m.findTemplateLocked(workspaceID, idOrSlug)
	if tpl == nil {
		return EmailTemplate{}, errors.New("template not found")
	}
	nextVer := len(tpl.Versions) + 1
	status := "draft"
	if publish {
		status = "published"
		tpl.PublishedVersion = nextVer
	}
	now := time.Now().UTC()
	tpl.Versions = append(tpl.Versions, TemplateVersion{
		Version: nextVer, Status: status, ChangeNote: changeNote,
		Locales: locales, SampleVariables: sampleVars, CreatedBy: actor, CreatedAt: now,
	})
	tpl.UpdatedAt = now
	return cloneTemplate(tpl), nil
}

func (m *Manager) RollbackTemplate(workspaceID, idOrSlug string, targetVersion int, actor string) (EmailTemplate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	tpl := m.findTemplateLocked(workspaceID, idOrSlug)
	if tpl == nil {
		return EmailTemplate{}, errors.New("template not found")
	}
	var source *TemplateVersion
	for i := range tpl.Versions {
		if tpl.Versions[i].Version == targetVersion {
			source = &tpl.Versions[i]
			break
		}
	}
	if source == nil {
		return EmailTemplate{}, fmt.Errorf("version %d not found", targetVersion)
	}
	copiedLocales := make(map[string]LocalizedContent, len(source.Locales))
	for k, v := range source.Locales {
		copiedLocales[k] = v
	}
	nextVer := len(tpl.Versions) + 1
	now := time.Now().UTC()
	tpl.Versions = append(tpl.Versions, TemplateVersion{
		Version: nextVer, Status: "published",
		ChangeNote:      fmt.Sprintf("Rollback to v%d", targetVersion),
		Locales:         copiedLocales,
		SampleVariables: source.SampleVariables,
		CreatedBy:       actor, CreatedAt: now,
	})
	tpl.PublishedVersion = nextVer
	tpl.UpdatedAt = now
	return cloneTemplate(tpl), nil
}

func (m *Manager) RenderTemplate(workspaceID, idOrSlug, locale string, requestedVersion int, vars map[string]any) (RenderedTemplate, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	tpl := m.findTemplateLocked(workspaceID, idOrSlug)
	if tpl == nil {
		return RenderedTemplate{}, errors.New("template not found")
	}
	verNum := requestedVersion
	if verNum <= 0 {
		verNum = tpl.PublishedVersion
		if verNum == 0 && len(tpl.Versions) > 0 {
			verNum = tpl.Versions[len(tpl.Versions)-1].Version
		}
	}
	var tv *TemplateVersion
	for i := range tpl.Versions {
		if tpl.Versions[i].Version == verNum {
			tv = &tpl.Versions[i]
			break
		}
	}
	if tv == nil {
		return RenderedTemplate{}, fmt.Errorf("template version %d not found", verNum)
	}

	loc := strings.ToLower(strings.TrimSpace(locale))
	content, ok := tv.Locales[loc]
	if !ok {
		loc = tpl.DefaultLocale
		content, ok = tv.Locales[loc]
		if !ok {
			for k, v := range tv.Locales {
				loc, content = k, v
				break
			}
		}
	}

	extracted := extractVars(content.Subject + " " + content.HTMLBody + " " + content.TextBody)
	subj := substituteVars(content.Subject, vars)
	htmlBody := substituteVarsHTML(content.HTMLBody, vars)
	txt := substituteVars(content.TextBody, vars)
	htmlBytes := len([]byte(htmlBody))

	return RenderedTemplate{
		TemplateID:    tpl.ID,
		Slug:          tpl.Slug,
		Version:       tv.Version,
		LocaleUsed:    loc,
		Subject:       subj,
		HTMLBody:      htmlBody,
		TextBody:      txt,
		RTL:           content.RTL,
		HTMLBytes:     htmlBytes,
		GmailClipped:  htmlBytes > gmailClipBytes,
		ExtractedVars: extracted,
	}, nil
}

func (m *Manager) findTemplateLocked(workspaceID, idOrSlug string) *EmailTemplate {
	q := strings.TrimSpace(idOrSlug)
	if t, ok := m.templates[q]; ok && t.WorkspaceID == workspaceID {
		return t
	}
	lower := strings.ToLower(q)
	for _, t := range m.templates {
		if t.WorkspaceID == workspaceID && strings.ToLower(t.Slug) == lower {
			return t
		}
	}
	return nil
}

// --- 4. Message Streams, Scheduled Sends & Rich Activity Timeline ---

func (m *Manager) ListStreams(workspaceID string) []MessageStream {
	m.mu.Lock()
	m.ensureDefaultStreamsLocked(workspaceID)
	out := make([]MessageStream, 0)
	for _, s := range m.streams {
		if s.WorkspaceID == workspaceID {
			out = append(out, *s)
		}
	}
	m.mu.Unlock()
	sort.Slice(out, func(i, j int) bool { return out[i].Slug < out[j].Slug })
	return out
}

func (m *Manager) GetStream(workspaceID, slug string) (MessageStream, bool) {
	m.mu.Lock()
	m.ensureDefaultStreamsLocked(workspaceID)
	s, ok := m.streams[workspaceID+":"+strings.ToLower(strings.TrimSpace(slug))]
	m.mu.Unlock()
	if !ok {
		return MessageStream{}, false
	}
	return *s, true
}

func (m *Manager) UpsertStream(s MessageStream) (MessageStream, error) {
	s.Slug = strings.ToLower(strings.TrimSpace(s.Slug))
	if s.Slug == "" || strings.TrimSpace(s.Name) == "" {
		return MessageStream{}, errors.New("stream slug and name are required")
	}
	if s.StreamType != "broadcast" {
		s.StreamType = "transactional"
	}
	s.CreatedAt = time.Now().UTC()
	cp := s
	m.mu.Lock()
	m.streams[cp.WorkspaceID+":"+cp.Slug] = &cp
	m.mu.Unlock()
	return cp, nil
}

func (m *Manager) ScheduleEmail(se ScheduledEmail) (ScheduledEmail, error) {
	now := time.Now().UTC()
	if se.SendAt.Before(now) {
		return ScheduledEmail{}, errors.New("send_at must be in the future")
	}
	if se.SendAt.After(now.Add(72 * time.Hour)) {
		return ScheduledEmail{}, errors.New("send_at cannot exceed 72 hours into the future")
	}
	if st, ok := m.GetStream(se.WorkspaceID, se.Stream); ok && st.ZeroBodyRetention && (se.HTML != "" || se.Text != "") {
		return ScheduledEmail{}, errors.New("cannot schedule raw email bodies on a zero_body_retention stream")
	}
	se.ID = newID("sch")
	se.Status = "scheduled"
	se.CreatedAt = now
	cp := cloneScheduled(&se)
	m.mu.Lock()
	m.scheduled[cp.ID] = &cp
	m.mu.Unlock()
	return cloneScheduled(&cp), nil
}

func (m *Manager) ListScheduled(workspaceID string) []ScheduledEmail {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]ScheduledEmail, 0)
	for _, s := range m.scheduled {
		if s.WorkspaceID == workspaceID {
			out = append(out, cloneScheduled(s))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SendAt.Before(out[j].SendAt) })
	return out
}

func (m *Manager) CancelScheduled(workspaceID, id string) (ScheduledEmail, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.scheduled[id]
	if !ok || s.WorkspaceID != workspaceID {
		return ScheduledEmail{}, errors.New("scheduled email not found")
	}
	if s.Status != "scheduled" {
		return ScheduledEmail{}, errors.New("scheduled email is already " + s.Status)
	}
	s.Status = "cancelled"
	return cloneScheduled(s), nil
}

// ClaimDueScheduled atomically transitions all due scheduled emails to "dispatching".
func (m *Manager) ClaimDueScheduled(now time.Time) []ScheduledEmail {
	m.mu.Lock()
	defer m.mu.Unlock()
	due := make([]ScheduledEmail, 0)
	for _, s := range m.scheduled {
		if s.Status == "scheduled" && !s.SendAt.After(now) {
			s.Status = "dispatching"
			due = append(due, cloneScheduled(s))
		}
	}
	sort.Slice(due, func(i, j int) bool { return due[i].SendAt.Before(due[j].SendAt) })
	return due
}

// ClaimScheduledByID atomically claims a single scheduled email for immediate dispatch.
func (m *Manager) ClaimScheduledByID(workspaceID, id string) (ScheduledEmail, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.scheduled[id]
	if !ok || s.WorkspaceID != workspaceID {
		return ScheduledEmail{}, errors.New("scheduled email not found")
	}
	if s.Status != "scheduled" {
		return ScheduledEmail{}, errors.New("scheduled email is already " + s.Status)
	}
	s.Status = "dispatching"
	return cloneScheduled(s), nil
}

// MarkScheduledOutcome records the final dispatch result (dispatched | blocked | failed).
func (m *Manager) MarkScheduledOutcome(workspaceID, id, status, msgID, errDetail string) (ScheduledEmail, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.scheduled[id]
	if !ok || s.WorkspaceID != workspaceID {
		return ScheduledEmail{}, errors.New("scheduled email not found")
	}
	s.Status = status
	s.MessageID = msgID
	s.ErrorDetail = errDetail
	return cloneScheduled(s), nil
}

func (m *Manager) MarkScheduledDispatched(workspaceID, id, msgID string) (ScheduledEmail, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.scheduled[id]
	if !ok || s.WorkspaceID != workspaceID {
		return ScheduledEmail{}, errors.New("scheduled email not found")
	}
	if s.Status != "scheduled" && s.Status != "dispatching" {
		return ScheduledEmail{}, errors.New("scheduled email is already " + s.Status)
	}
	s.Status = "dispatched"
	s.MessageID = msgID
	return cloneScheduled(s), nil
}

func (m *Manager) RecordActivity(act MessageActivity) {
	if act.ZeroBodyRetention {
		act.HTMLPreview = ""
		act.TextPreview = ""
	}
	cp := cloneActivity(&act)
	m.mu.Lock()
	m.activities[cp.MessageID] = &cp
	m.mu.Unlock()
}

func (m *Manager) AppendTimelineEvent(messageID, stage, detail string) {
	m.mu.Lock()
	if act, ok := m.activities[messageID]; ok {
		act.Timeline = append(act.Timeline, ActivityEvent{
			Stage: stage, Detail: detail, Timestamp: time.Now().UTC(),
		})
	}
	m.mu.Unlock()
}

func (m *Manager) GetActivity(workspaceID, messageID string) (MessageActivity, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	act, ok := m.activities[strings.TrimSpace(messageID)]
	if !ok || act.WorkspaceID != workspaceID {
		return MessageActivity{}, false
	}
	return cloneActivity(act), true
}

// ScrubSubjectPII redacts a data subject's email/content from sandbox, scheduled, and activity stores (UU PDP DSAR).
func (m *Manager) ScrubSubjectPII(workspaceID, email string) int {
	target := strings.ToLower(strings.TrimSpace(email))
	if target == "" {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	scrubbed := 0
	for ws, msgs := range m.sandbox {
		if workspaceID != "" && ws != workspaceID {
			continue
		}
		for _, msg := range msgs {
			for i, to := range msg.To {
				if strings.EqualFold(strings.TrimSpace(to), target) {
					msg.To[i] = "[erased-dsar]"
					msg.Subject = "[erased-dsar]"
					msg.HTMLBody = ""
					msg.TextBody = ""
					scrubbed++
				}
			}
		}
	}
	for _, s := range m.scheduled {
		if workspaceID != "" && s.WorkspaceID != workspaceID {
			continue
		}
		for i, to := range s.To {
			if strings.EqualFold(strings.TrimSpace(to), target) {
				s.To[i] = "[erased-dsar]"
				s.Subject = "[erased-dsar]"
				s.HTML = ""
				s.Text = ""
				scrubbed++
			}
		}
	}
	for _, act := range m.activities {
		if workspaceID != "" && act.WorkspaceID != workspaceID {
			continue
		}
		for i, to := range act.To {
			if strings.EqualFold(strings.TrimSpace(to), target) {
				act.To[i] = "[erased-dsar]"
				act.Subject = "[erased-dsar]"
				act.HTMLPreview = ""
				act.TextPreview = ""
				scrubbed++
			}
		}
	}
	return scrubbed
}

// ListWorkspaceIDs returns all workspace IDs known via registered customer users or teams (S4-17).
func (m *Manager) ListWorkspaceIDs() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	set := make(map[string]bool)
	for _, u := range m.users {
		if u.WorkspaceID != "" {
			set[u.WorkspaceID] = true
		}
	}
	for wsID := range m.teamMembers {
		if wsID != "" {
			set[wsID] = true
		}
	}
	out := make([]string, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// --- Helpers ---

func substituteVars(tmpl string, vars map[string]any) string {
	if len(vars) == 0 {
		return tmpl
	}
	return varPattern.ReplaceAllStringFunc(tmpl, func(match string) string {
		sub := varPattern.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		if val, ok := vars[sub[1]]; ok {
			return fmt.Sprint(val)
		}
		return match
	})
}

func substituteVarsHTML(tmpl string, vars map[string]any) string {
	if len(vars) == 0 {
		return tmpl
	}
	return varPattern.ReplaceAllStringFunc(tmpl, func(match string) string {
		sub := varPattern.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		if val, ok := vars[sub[1]]; ok {
			return html.EscapeString(fmt.Sprint(val))
		}
		return match
	})
}

func extractVars(text string) []string {
	matches := varPattern.FindAllStringSubmatch(text, -1)
	seen := make(map[string]bool)
	out := make([]string, 0)
	for _, m := range matches {
		if len(m) >= 2 && !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	sort.Strings(out)
	return out
}

func dedupeStrings(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func pbkdf2SHA256(password, salt string, iter int) string {
	dk, err := pbkdf2.Key(sha256.New, password, []byte(salt), iter, 32)
	if err != nil {
		panic(err)
	}
	return hex.EncodeToString(dk)
}
