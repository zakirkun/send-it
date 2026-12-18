package engagement

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/send-it/sendit-core/internal/infrastructure/config"
	"github.com/send-it/sendit-core/internal/infrastructure/netguard"
)

// --- 1. Hosted Branded Preference Center ---

type PreferenceTopic struct {
	Key         string `json:"key"`
	NameEN      string `json:"name_en"`
	NameID      string `json:"name_id"`
	Description string `json:"description"`
	DefaultOn   bool   `json:"default_on"`
}

type PreferenceCenterConfig struct {
	WorkspaceID   string            `json:"workspace_id"`
	BrandName     string            `json:"brand_name"`
	AccentColor   string            `json:"accent_color"`
	SupportEmail  string            `json:"support_email"`
	DefaultLocale string            `json:"default_locale"`
	Topics        []PreferenceTopic `json:"topics"`
	UpdatedAt     time.Time         `json:"updated_at"`
}

type PreferenceAuditEvent struct {
	Action     string    `json:"action"` // updated_topics | changed_frequency | paused_30d | global_unsubscribe | resubscribed
	Detail     string    `json:"detail"`
	RecordedAt time.Time `json:"recorded_at"`
}

type SubscriberPreference struct {
	WorkspaceID        string                 `json:"workspace_id"`
	Email              string                 `json:"email"`
	SubscribedTopics   map[string]bool        `json:"subscribed_topics"`
	Frequency          string                 `json:"frequency"` // all | weekly_digest | paused_30d
	PausedUntil        *time.Time             `json:"paused_until,omitempty"`
	GlobalUnsubscribed bool                   `json:"global_unsubscribed"`
	History            []PreferenceAuditEvent `json:"history"`
	UpdatedAt          time.Time              `json:"updated_at"`
}

// --- 2. Contact 360°, Engagement Scoring (0-100) & Automated Sunset Policy ---

type ContactEvent struct {
	Type       string    `json:"type"` // sent | opened | clicked | sunsetted | preference_updated
	Detail     string    `json:"detail"`
	RecordedAt time.Time `json:"recorded_at"`
}

type ContactEngagement struct {
	WorkspaceID   string         `json:"workspace_id"`
	Email         string         `json:"email"`
	FullName      string         `json:"full_name,omitempty"`
	EmailsSent    int            `json:"emails_sent"`
	EmailsOpened  int            `json:"emails_opened"`
	EmailsClicked int            `json:"emails_clicked"`
	Score         int            `json:"score"` // 0..100
	Tier          string         `json:"tier"`  // VIP | Engaged | Slipping | Cold
	AutoSunsetted bool           `json:"auto_sunsetted"`
	LastSentAt    *time.Time     `json:"last_sent_at,omitempty"`
	LastOpenedAt  *time.Time     `json:"last_opened_at,omitempty"`
	LastClickedAt *time.Time     `json:"last_clicked_at,omitempty"`
	Timeline      []ContactEvent `json:"timeline"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

type SunsetPolicy struct {
	WorkspaceID         string    `json:"workspace_id"`
	Enabled             bool      `json:"enabled"`
	InactiveDays        int       `json:"inactive_days"`
	MinSendsWithoutOpen int       `json:"min_sends_without_open"`
	Action              string    `json:"action"` // suppress | tag_reengagement
	UpdatedAt           time.Time `json:"updated_at"`
}

// --- 3. Proactive Workspace Alert Rules (Slack / Discord / Telegram / Webhook / Email) ---

type AlertRule struct {
	ID              string     `json:"id"`
	WorkspaceID     string     `json:"workspace_id"`
	Name            string     `json:"name"`
	TriggerType     string     `json:"trigger_type"` // bounce_rate_spike | complaint_rate_warning | domain_dns_drift | webhook_failure_streak | quota_threshold | trust_circuit_breaker
	ThresholdPct    float64    `json:"threshold_pct"`
	Channel         string     `json:"channel"` // slack | discord | telegram | webhook | email
	Destination     string     `json:"destination"`
	Enabled         bool       `json:"enabled"`
	CooldownMinutes int        `json:"cooldown_minutes,omitempty"`
	LastTriggeredAt *time.Time `json:"last_triggered_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
}

type AlertDelivery struct {
	ID          string    `json:"id"`
	RuleID      string    `json:"rule_id"`
	WorkspaceID string    `json:"workspace_id"`
	TriggerType string    `json:"trigger_type"`
	Channel     string    `json:"channel"`
	Destination string    `json:"destination"`
	Summary     string    `json:"summary"`
	Status      string    `json:"status"` // sent | simulated | failed
	HTTPStatus  int       `json:"http_status,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

// --- 4. Deliverability Health Coach (0-100 Actionable Advisor) ---

type HealthCoachInput struct {
	WorkspaceID         string
	TotalDomains        int
	VerifiedDomains     int
	EnforcedDMARC       bool
	BounceRatePct       float64
	ComplaintRatePct    float64
	ColdContactsCount   int
	SunsetPolicyEnabled bool
	ActiveAlertsCount   int
}

type CoachActionItem struct {
	Severity    string `json:"severity"` // critical | warning | tip
	ImpactPts   int    `json:"impact_points"`
	TitleEN     string `json:"title_en"`
	TitleID     string `json:"title_id"`
	FixStepEN   string `json:"fix_step_en"`
	FixStepID   string `json:"fix_step_id"`
	TargetTab   string `json:"target_tab"`
	TargetRoute string `json:"target_route,omitempty"`
}

type HealthCoachReport struct {
	WorkspaceID string            `json:"workspace_id"`
	Score       int               `json:"score"` // 0..100
	Grade       string            `json:"grade"` // A..F
	Status      string            `json:"status"` // excellent | good | needs_attention | critical
	Breakdown   map[string]int    `json:"breakdown"`
	Actions     []CoachActionItem `json:"actions"`
	EvaluatedAt time.Time         `json:"evaluated_at"`
}

// AlertEmailSender dispatches real alert emails via the Native Linux MTA when channel=="email".
type AlertEmailSender func(ctx context.Context, to, subject, body string) error

type Manager struct {
	mu          sync.RWMutex
	tokenSecret []byte
	prefConfigs map[string]*PreferenceCenterConfig
	prefs       map[string]*SubscriberPreference // workspaceID + ":" + email
	contacts    map[string]*ContactEngagement    // workspaceID + ":" + email
	sunsets     map[string]*SunsetPolicy
	alertRules  map[string]*AlertRule
	deliveries  map[string][]AlertDelivery
	httpClient  *http.Client
	emailSender AlertEmailSender
}

// SetAlertEmailSender wires real email alert delivery via the platform MTA.
func (m *Manager) SetAlertEmailSender(fn AlertEmailSender) {
	m.mu.Lock()
	m.emailSender = fn
	m.mu.Unlock()
}

func clonePrefConfig(c *PreferenceCenterConfig) PreferenceCenterConfig {
	if c == nil {
		return PreferenceCenterConfig{}
	}
	cp := *c
	if c.Topics != nil {
		cp.Topics = append([]PreferenceTopic(nil), c.Topics...)
	}
	return cp
}

func cloneSubPref(p *SubscriberPreference) SubscriberPreference {
	if p == nil {
		return SubscriberPreference{}
	}
	cp := *p
	if p.SubscribedTopics != nil {
		cp.SubscribedTopics = make(map[string]bool, len(p.SubscribedTopics))
		for k, v := range p.SubscribedTopics {
			cp.SubscribedTopics[k] = v
		}
	}
	if p.History != nil {
		cp.History = append([]PreferenceAuditEvent(nil), p.History...)
	}
	if p.PausedUntil != nil {
		t := *p.PausedUntil
		cp.PausedUntil = &t
	}
	return cp
}

func cloneContactEng(c *ContactEngagement) ContactEngagement {
	if c == nil {
		return ContactEngagement{}
	}
	cp := *c
	if c.Timeline != nil {
		cp.Timeline = append([]ContactEvent(nil), c.Timeline...)
	}
	if c.LastSentAt != nil {
		t := *c.LastSentAt
		cp.LastSentAt = &t
	}
	if c.LastOpenedAt != nil {
		t := *c.LastOpenedAt
		cp.LastOpenedAt = &t
	}
	if c.LastClickedAt != nil {
		t := *c.LastClickedAt
		cp.LastClickedAt = &t
	}
	return cp
}

func NewManager(tokenSecret string) *Manager {
	trimmed := strings.TrimSpace(tokenSecret)
	if trimmed == "" {
		if config.IsDevMode() {
			trimmed = "sendit-pref-center-hmac-dev-secret"
		} else {
			b := make([]byte, 32)
			_, _ = rand.Read(b)
			trimmed = hex.EncodeToString(b)
		}
	}
	m := &Manager{
		tokenSecret: []byte(trimmed),
		prefConfigs: make(map[string]*PreferenceCenterConfig),
		prefs:       make(map[string]*SubscriberPreference),
		contacts:    make(map[string]*ContactEngagement),
		sunsets:     make(map[string]*SunsetPolicy),
		alertRules:  make(map[string]*AlertRule),
		deliveries:  make(map[string][]AlertDelivery),
		httpClient:  netguard.NewSafeHTTPClient(5 * time.Second),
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
	oldDate := now.AddDate(0, 0, -120)
	recentDate := now.Add(-6 * time.Hour)

	m.ensurePrefConfigLocked("ws_dev_default")
	m.ensureSunsetPolicyLocked("ws_dev_default")

	// Seed realistic Contact 360° engagement profiles for immediate demo/testing
	m.contacts["ws_dev_default:vip@nusantara.co.id"] = &ContactEngagement{
		WorkspaceID: "ws_dev_default", Email: "vip@nusantara.co.id", FullName: "Dian Pratama (VIP)",
		EmailsSent: 12, EmailsOpened: 11, EmailsClicked: 7, Score: 94, Tier: "VIP",
		LastSentAt: &recentDate, LastOpenedAt: &recentDate, LastClickedAt: &recentDate,
		Timeline: []ContactEvent{
			{Type: "clicked", Detail: "Clicked CTA in Monthly Product Release", RecordedAt: recentDate},
			{Type: "opened", Detail: "Opened Monthly Product Release (iOS Mail)", RecordedAt: recentDate},
		},
		UpdatedAt: now,
	}
	m.contacts["ws_dev_default:engaged@acme.co.id"] = &ContactEngagement{
		WorkspaceID: "ws_dev_default", Email: "engaged@acme.co.id", FullName: "Arif Rahman",
		EmailsSent: 8, EmailsOpened: 5, EmailsClicked: 1, Score: 66, Tier: "Engaged",
		LastSentAt: &recentDate, LastOpenedAt: &recentDate,
		Timeline: []ContactEvent{
			{Type: "opened", Detail: "Opened Weekly Digest", RecordedAt: recentDate},
		},
		UpdatedAt: now,
	}
	m.contacts["ws_dev_default:cold-user@example.com"] = &ContactEngagement{
		WorkspaceID: "ws_dev_default", Email: "cold-user@example.com", FullName: "Unengaged Subscriber",
		EmailsSent: 7, EmailsOpened: 0, EmailsClicked: 0, Score: 8, Tier: "Cold",
		LastSentAt: &oldDate,
		Timeline: []ContactEvent{
			{Type: "sent", Detail: "Sent 7 broadcasts with 0 opens across 120 days", RecordedAt: oldDate},
		},
		UpdatedAt: now,
	}

	// Seed default Proactive Alert Rules
	m.alertRules["alr_complaint_015"] = &AlertRule{
		ID: "alr_complaint_015", WorkspaceID: "ws_dev_default",
		Name: "Gmail/Yahoo Pre-Cliff Complaint Warning", TriggerType: "complaint_rate_warning",
		ThresholdPct: 0.15, Channel: "slack", Destination: "#deliverability-alerts",
		Enabled: true, CreatedAt: now,
	}
	m.alertRules["alr_bounce_30"] = &AlertRule{
		ID: "alr_bounce_30", WorkspaceID: "ws_dev_default",
		Name: "Hard Bounce Spike Guard", TriggerType: "bounce_rate_spike",
		ThresholdPct: 3.0, Channel: "email", Destination: "ops@acme.co.id",
		Enabled: true, CreatedAt: now,
	}
}

func (m *Manager) ensurePrefConfigLocked(wsID string) *PreferenceCenterConfig {
	cfg, ok := m.prefConfigs[wsID]
	if !ok {
		cfg = &PreferenceCenterConfig{
			WorkspaceID:   wsID,
			BrandName:     "Send-It Workspace",
			AccentColor:   "#10b981",
			SupportEmail:  "privacy@acme.co.id",
			DefaultLocale: "en",
			Topics: []PreferenceTopic{
				{Key: "product_updates", NameEN: "Product Updates & Changelog", NameID: "Pembaruan Produk", Description: "New features, API releases, and security advisories", DefaultOn: true},
				{Key: "weekly_digest", NameEN: "Weekly Industry Digest", NameID: "Ringkasan Mingguan", Description: "Curated weekly deliverability insights", DefaultOn: true},
				{Key: "promotions", NameEN: "Promotions & Special Offers", NameID: "Promo & Penawaran Khusus", Description: "Seasonal campaigns and partner discounts", DefaultOn: false},
			},
			UpdatedAt: time.Now().UTC(),
		}
		m.prefConfigs[wsID] = cfg
	}
	return cfg
}

func (m *Manager) ensureSunsetPolicyLocked(wsID string) *SunsetPolicy {
	sp, ok := m.sunsets[wsID]
	if !ok {
		sp = &SunsetPolicy{
			WorkspaceID:         wsID,
			Enabled:             true,
			InactiveDays:        90,
			MinSendsWithoutOpen: 5,
			Action:              "suppress",
			UpdatedAt:           time.Now().UTC(),
		}
		m.sunsets[wsID] = sp
	}
	return sp
}

// --- 1. Hosted Preference Center Methods ---

func (m *Manager) GetPreferenceConfig(workspaceID string) PreferenceCenterConfig {
	m.mu.Lock()
	defer m.mu.Unlock()
	return clonePrefConfig(m.ensurePrefConfigLocked(workspaceID))
}

func (m *Manager) UpdatePreferenceConfig(cfg PreferenceCenterConfig) (PreferenceCenterConfig, error) {
	if strings.TrimSpace(cfg.WorkspaceID) == "" || strings.TrimSpace(cfg.BrandName) == "" {
		return PreferenceCenterConfig{}, errors.New("workspace_id and brand_name are required")
	}
	if cfg.AccentColor == "" {
		cfg.AccentColor = "#10b981"
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(cfg.Topics) == 0 {
		cfg.Topics = append([]PreferenceTopic(nil), m.ensurePrefConfigLocked(cfg.WorkspaceID).Topics...)
	} else {
		cfg.Topics = append([]PreferenceTopic(nil), cfg.Topics...)
	}
	cfg.UpdatedAt = time.Now().UTC()
	cp := cfg
	m.prefConfigs[cp.WorkspaceID] = &cp
	return clonePrefConfig(&cp), nil
}

// GeneratePreferenceToken signs (workspaceID|email) with HMAC-SHA256 for zero-login subscriber access.
func (m *Manager) GeneratePreferenceToken(workspaceID, email string) (string, error) {
	normEmail := strings.ToLower(strings.TrimSpace(email))
	if workspaceID == "" || !strings.Contains(normEmail, "@") {
		return "", errors.New("valid workspace_id and email are required")
	}
	payload := base64.RawURLEncoding.EncodeToString([]byte(workspaceID + "|" + normEmail))
	mac := hmac.New(sha256.New, m.tokenSecret)
	mac.Write([]byte(payload))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return payload + "." + sig, nil
}

func (m *Manager) VerifyPreferenceToken(token string) (workspaceID, email string, err error) {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 2 {
		return "", "", errors.New("malformed preference token")
	}
	mac := hmac.New(sha256.New, m.tokenSecret)
	mac.Write([]byte(parts[0]))
	expectedSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(parts[1]), []byte(expectedSig)) != 1 {
		return "", "", errors.New("invalid preference token signature")
	}
	raw, decErr := base64.RawURLEncoding.DecodeString(parts[0])
	if decErr != nil {
		return "", "", errors.New("invalid token payload")
	}
	kv := strings.SplitN(string(raw), "|", 2)
	if len(kv) != 2 {
		return "", "", errors.New("corrupt preference token")
	}
	return kv[0], kv[1], nil
}

func (m *Manager) GetSubscriberPreference(workspaceID, email string) (PreferenceCenterConfig, SubscriberPreference) {
	norm := strings.ToLower(strings.TrimSpace(email))
	m.mu.Lock()
	defer m.mu.Unlock()
	cfg := m.ensurePrefConfigLocked(workspaceID)
	key := workspaceID + ":" + norm
	pref, ok := m.prefs[key]
	if !ok {
		topics := make(map[string]bool, len(cfg.Topics))
		for _, t := range cfg.Topics {
			topics[t.Key] = t.DefaultOn
		}
		pref = &SubscriberPreference{
			WorkspaceID:      workspaceID,
			Email:            norm,
			SubscribedTopics: topics,
			Frequency:        "all",
			History:          []PreferenceAuditEvent{},
			UpdatedAt:        time.Now().UTC(),
		}
		m.prefs[key] = pref
	}
	return clonePrefConfig(cfg), cloneSubPref(pref)
}

func (m *Manager) SaveSubscriberPreference(workspaceID, email string, topics map[string]bool, frequency string, globalUnsub bool) SubscriberPreference {
	norm := strings.ToLower(strings.TrimSpace(email))
	now := time.Now().UTC()
	m.mu.Lock()
	defer m.mu.Unlock()
	cfg := m.ensurePrefConfigLocked(workspaceID)
	key := workspaceID + ":" + norm
	pref, ok := m.prefs[key]
	if !ok {
		pref = &SubscriberPreference{
			WorkspaceID:      workspaceID,
			Email:            norm,
			SubscribedTopics: make(map[string]bool),
		}
		m.prefs[key] = pref
	}
	if globalUnsub {
		pref.GlobalUnsubscribed = true
		for _, t := range cfg.Topics {
			pref.SubscribedTopics[t.Key] = false
		}
		pref.Frequency = "paused_30d"
		pref.History = append([]PreferenceAuditEvent{{Action: "global_unsubscribe", Detail: "RFC 8058 subscriber global opt-out", RecordedAt: now}}, pref.History...)
	} else {
		pref.GlobalUnsubscribed = false
		if topics != nil {
			copied := make(map[string]bool, len(topics))
			for k, v := range topics {
				copied[k] = v
			}
			pref.SubscribedTopics = copied
		}
		switch strings.ToLower(strings.TrimSpace(frequency)) {
		case "weekly_digest":
			pref.Frequency = "weekly_digest"
			pref.PausedUntil = nil
		case "paused_30d":
			pref.Frequency = "paused_30d"
			until := now.AddDate(0, 0, 30)
			pref.PausedUntil = &until
		default:
			pref.Frequency = "all"
			pref.PausedUntil = nil
		}
		pref.History = append([]PreferenceAuditEvent{{Action: "updated_topics", Detail: "Frequency=" + pref.Frequency, RecordedAt: now}}, pref.History...)
	}
	pref.UpdatedAt = now
	return cloneSubPref(pref)
}

// --- 2. Contact 360°, Engagement Scoring & Auto-Sunset ---

func computeEngagementScore(sent, opened, clicked int, lastOpened *time.Time) (int, string) {
	if sent <= 0 {
		return 50, "Engaged"
	}
	openRate := float64(opened) / float64(sent)
	if openRate > 1.0 {
		openRate = 1.0
	}
	clickRate := float64(clicked) / float64(sent)
	if clickRate > 1.0 {
		clickRate = 1.0
	}
	score := int(openRate*60.0 + clickRate*35.0)
	if lastOpened != nil && time.Since(*lastOpened) <= 14*24*time.Hour {
		score += 15
	} else if lastOpened == nil && sent >= 5 {
		score = 8
	}
	if score > 100 {
		score = 100
	}
	if score < 0 {
		score = 0
	}
	switch {
	case score >= 80:
		return score, "VIP"
	case score >= 50:
		return score, "Engaged"
	case score >= 20:
		return score, "Slipping"
	default:
		return score, "Cold"
	}
}

func (m *Manager) RecordEngagementEvent(workspaceID, email, fullName, eventType, detail string) (ContactEngagement, error) {
	norm := strings.ToLower(strings.TrimSpace(email))
	if workspaceID == "" || !strings.Contains(norm, "@") {
		return ContactEngagement{}, errors.New("valid workspace_id and email are required")
	}
	now := time.Now().UTC()
	key := workspaceID + ":" + norm
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.contacts[key]
	if !ok {
		c = &ContactEngagement{
			WorkspaceID: workspaceID,
			Email:       norm,
			FullName:    strings.TrimSpace(fullName),
			Timeline:    []ContactEvent{},
		}
		m.contacts[key] = c
	}
	if strings.TrimSpace(fullName) != "" {
		c.FullName = strings.TrimSpace(fullName)
	}
	ev := strings.ToLower(strings.TrimSpace(eventType))
	switch ev {
	case "sent":
		c.EmailsSent++
		c.LastSentAt = &now
	case "opened":
		c.EmailsOpened++
		if c.EmailsSent < c.EmailsOpened {
			c.EmailsSent = c.EmailsOpened
		}
		c.LastOpenedAt = &now
		c.AutoSunsetted = false
	case "clicked":
		c.EmailsClicked++
		c.EmailsOpened++
		if c.EmailsSent < c.EmailsOpened {
			c.EmailsSent = c.EmailsOpened
		}
		c.LastOpenedAt = &now
		c.LastClickedAt = &now
		c.AutoSunsetted = false
	default:
		return ContactEngagement{}, errors.New("event_type must be sent, opened, or clicked")
	}
	c.Score, c.Tier = computeEngagementScore(c.EmailsSent, c.EmailsOpened, c.EmailsClicked, c.LastOpenedAt)
	c.Timeline = append([]ContactEvent{{Type: ev, Detail: detail, RecordedAt: now}}, c.Timeline...)
	if len(c.Timeline) > 30 {
		c.Timeline = c.Timeline[:30]
	}
	c.UpdatedAt = now
	return cloneContactEng(c), nil
}

func (m *Manager) ListContactsEngagement(workspaceID, tierFilter string) []ContactEngagement {
	m.mu.RLock()
	defer m.mu.RUnlock()
	tf := strings.ToLower(strings.TrimSpace(tierFilter))
	out := make([]ContactEngagement, 0)
	for _, c := range m.contacts {
		if c.WorkspaceID != workspaceID {
			continue
		}
		if tf != "" && tf != "all" && strings.ToLower(c.Tier) != tf {
			continue
		}
		out = append(out, cloneContactEng(c))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	return out
}

// ScrubSubjectPII removes a data subject's engagement profile and preference records (UU PDP DSAR erasure).
func (m *Manager) ScrubSubjectPII(workspaceID, email string) int {
	norm := strings.ToLower(strings.TrimSpace(email))
	if norm == "" {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	scrubbed := 0
	for k, c := range m.contacts {
		if (workspaceID == "" || c.WorkspaceID == workspaceID) && c.Email == norm {
			delete(m.contacts, k)
			scrubbed++
		}
	}
	for k, p := range m.prefs {
		if (workspaceID == "" || p.WorkspaceID == workspaceID) && p.Email == norm {
			delete(m.prefs, k)
			scrubbed++
		}
	}
	return scrubbed
}

func (m *Manager) GetSunsetPolicy(workspaceID string) SunsetPolicy {
	m.mu.Lock()
	defer m.mu.Unlock()
	return *m.ensureSunsetPolicyLocked(workspaceID)
}

func (m *Manager) UpdateSunsetPolicy(p SunsetPolicy) SunsetPolicy {
	if p.InactiveDays < 14 {
		p.InactiveDays = 90
	}
	if p.MinSendsWithoutOpen < 1 {
		p.MinSendsWithoutOpen = 5
	}
	if p.Action != "tag_reengagement" {
		p.Action = "suppress"
	}
	p.UpdatedAt = time.Now().UTC()
	cp := p
	m.mu.Lock()
	m.sunsets[cp.WorkspaceID] = &cp
	m.mu.Unlock()
	return cp
}

// RunAutoSunset evaluates all contacts in a workspace and sunsets unengaged cold recipients.
func (m *Manager) RunAutoSunset(workspaceID string) (sunsetEmails []string, policy SunsetPolicy) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sp := m.ensureSunsetPolicyLocked(workspaceID)
	if !sp.Enabled {
		return nil, *sp
	}
	now := time.Now().UTC()
	cutoff := now.AddDate(0, 0, -sp.InactiveDays)

	for _, c := range m.contacts {
		if c.WorkspaceID != workspaceID || c.AutoSunsetted {
			continue
		}
		c.Score, c.Tier = computeEngagementScore(c.EmailsSent, c.EmailsOpened, c.EmailsClicked, c.LastOpenedAt)
		inactive := c.LastOpenedAt == nil || c.LastOpenedAt.Before(cutoff)
		if inactive && c.EmailsSent >= sp.MinSendsWithoutOpen && c.Tier == "Cold" {
			c.AutoSunsetted = true
			c.Timeline = append([]ContactEvent{{
				Type:       "sunsetted",
				Detail:     fmt.Sprintf("Auto-Sunset policy (%dd inactive, %d sends, 0 opens) -> %s", sp.InactiveDays, c.EmailsSent, sp.Action),
				RecordedAt: now,
			}}, c.Timeline...)
			c.UpdatedAt = now
			sunsetEmails = append(sunsetEmails, c.Email)
		}
	}
	sort.Strings(sunsetEmails)
	return sunsetEmails, *sp
}

// RunAutoSunsetAll executes daily auto-sunset sweeps across every workspace with an enabled policy.
func (m *Manager) RunAutoSunsetAll() map[string][]string {
	m.mu.RLock()
	wsIDs := make([]string, 0, len(m.sunsets))
	for wsID, sp := range m.sunsets {
		if sp.Enabled {
			wsIDs = append(wsIDs, wsID)
		}
	}
	m.mu.RUnlock()

	results := make(map[string][]string)
	for _, wsID := range wsIDs {
		emails, _ := m.RunAutoSunset(wsID)
		if len(emails) > 0 {
			results[wsID] = emails
		}
	}
	return results
}

// IsSubscriberBlocked checks subscriber pause & global opt-out / topic preferences before broadcast sends.
func (m *Manager) IsSubscriberBlocked(workspaceID, email, topicSlug string) (bool, string) {
	key := workspaceID + ":" + strings.ToLower(strings.TrimSpace(email))
	m.mu.RLock()
	pref, ok := m.prefs[key]
	if !ok {
		m.mu.RUnlock()
		return false, ""
	}
	cp := cloneSubPref(pref)
	m.mu.RUnlock()

	if cp.GlobalUnsubscribed {
		return true, "subscriber opted out of all communications"
	}
	if cp.PausedUntil != nil && cp.PausedUntil.After(time.Now().UTC()) {
		return true, "subscriber paused broadcasts until " + cp.PausedUntil.Format(time.RFC3339)
	}
	if topicSlug != "" && cp.SubscribedTopics != nil {
		if allowed, exists := cp.SubscribedTopics[strings.ToLower(strings.TrimSpace(topicSlug))]; exists && !allowed {
			return true, "subscriber opted out of topic " + topicSlug
		}
	}
	return false, ""
}

// --- 3. Proactive Workspace Alerts ---

func (m *Manager) ListAlerts(workspaceID string) ([]AlertRule, []AlertDelivery) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	rules := make([]AlertRule, 0)
	for _, r := range m.alertRules {
		if r.WorkspaceID == workspaceID {
			rules = append(rules, *r)
		}
	}
	sort.Slice(rules, func(i, j int) bool { return rules[i].CreatedAt.After(rules[j].CreatedAt) })
	dels := make([]AlertDelivery, len(m.deliveries[workspaceID]))
	copy(dels, m.deliveries[workspaceID])
	return rules, dels
}

func (m *Manager) CreateAlertRule(rule AlertRule) (AlertRule, error) {
	if strings.TrimSpace(rule.Name) == "" || strings.TrimSpace(rule.TriggerType) == "" || strings.TrimSpace(rule.Destination) == "" {
		return AlertRule{}, errors.New("name, trigger_type, and destination are required")
	}
	if rule.Channel == "" {
		rule.Channel = "slack"
	}
	rule.ID = newID("alr")
	rule.Enabled = true
	rule.CreatedAt = time.Now().UTC()
	cp := rule
	m.mu.Lock()
	m.alertRules[cp.ID] = &cp
	m.mu.Unlock()
	return cp, nil
}

func (m *Manager) UpdateAlertRule(workspaceID, id string, enabled *bool, threshold *float64) (AlertRule, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.alertRules[strings.TrimSpace(id)]
	if !ok || r.WorkspaceID != workspaceID {
		return AlertRule{}, errors.New("alert rule not found")
	}
	if enabled != nil {
		r.Enabled = *enabled
	}
	if threshold != nil && *threshold >= 0 {
		r.ThresholdPct = *threshold
	}
	return *r, nil
}

func (m *Manager) DeleteAlertRule(workspaceID, id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.alertRules[strings.TrimSpace(id)]
	if !ok || r.WorkspaceID != workspaceID {
		return false
	}
	delete(m.alertRules, r.ID)
	return true
}

func (m *Manager) DispatchTestAlert(ctx context.Context, workspaceID, ruleID string) (AlertDelivery, error) {
	m.mu.RLock()
	r, ok := m.alertRules[strings.TrimSpace(ruleID)]
	if !ok || r.WorkspaceID != workspaceID {
		m.mu.RUnlock()
		return AlertDelivery{}, errors.New("alert rule not found")
	}
	rule := *r
	m.mu.RUnlock()

	summary := fmt.Sprintf("[Send-It Alert Test] %s (%s >= %.2f%%) for workspace %s", rule.Name, rule.TriggerType, rule.ThresholdPct, workspaceID)
	return m.deliverAlert(ctx, rule, summary), nil
}

// EvaluateTrigger checks all enabled alert rules for (workspaceID, triggerType), enforces cooldown
// deduplication, and dispatches alerts via webhook/Slack/Discord, Telegram Bot API, or Email.
func (m *Manager) EvaluateTrigger(ctx context.Context, workspaceID, triggerType string, observedValue float64, detail string) []AlertDelivery {
	now := time.Now().UTC()
	trig := strings.ToLower(strings.TrimSpace(triggerType))

	m.mu.RLock()
	matched := make([]AlertRule, 0)
	for _, r := range m.alertRules {
		if !r.Enabled || r.WorkspaceID != workspaceID || strings.ToLower(r.TriggerType) != trig {
			continue
		}
		if observedValue < r.ThresholdPct {
			continue
		}
		cooldown := r.CooldownMinutes
		if cooldown <= 0 {
			cooldown = 15
		}
		if r.LastTriggeredAt != nil && now.Sub(*r.LastTriggeredAt) < time.Duration(cooldown)*time.Minute {
			continue
		}
		matched = append(matched, *r)
	}
	m.mu.RUnlock()

	deliveries := make([]AlertDelivery, 0, len(matched))
	for _, rule := range matched {
		summary := fmt.Sprintf("[Send-It Alert] %s: %s observed=%.2f (threshold=%.2f) — %s",
			rule.Name, rule.TriggerType, observedValue, rule.ThresholdPct, detail)
		deliveries = append(deliveries, m.deliverAlert(ctx, rule, summary))
	}
	return deliveries
}

func (m *Manager) deliverAlert(ctx context.Context, rule AlertRule, summary string) AlertDelivery {
	now := time.Now().UTC()
	del := AlertDelivery{
		ID:          newID("ald"),
		RuleID:      rule.ID,
		WorkspaceID: rule.WorkspaceID,
		TriggerType: rule.TriggerType,
		Channel:     rule.Channel,
		Destination: rule.Destination,
		Summary:     summary,
		Status:      "simulated",
		CreatedAt:   now,
	}

	dest := strings.TrimSpace(rule.Destination)
	channel := strings.ToLower(strings.TrimSpace(rule.Channel))

	switch {
	case strings.HasPrefix(dest, "http://") || strings.HasPrefix(dest, "https://"):
		if _, urlErr := netguard.ValidateOutboundURL(dest); urlErr != nil {
			del.Status = "failed"
			del.Summary = summary + " (blocked unsafe destination URL: " + urlErr.Error() + ")"
		} else {
			body, _ := json.Marshal(map[string]any{
				"text":         summary,
				"content":      summary,
				"workspace_id": rule.WorkspaceID,
				"rule_id":      rule.ID,
				"trigger_type": rule.TriggerType,
				"threshold":    rule.ThresholdPct,
			})
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, dest, bytes.NewReader(body))
			if err == nil {
				req.Header.Set("Content-Type", "application/json")
				resp, postErr := m.httpClient.Do(req)
				if postErr == nil {
					_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 32<<10))
					_ = resp.Body.Close()
					del.HTTPStatus = resp.StatusCode
					if resp.StatusCode >= 200 && resp.StatusCode < 300 {
						del.Status = "sent"
					} else {
						del.Status = "failed"
					}
				} else {
					del.Status = "failed"
				}
			}
		}

	case channel == "telegram":
		if botToken := strings.TrimSpace(os.Getenv("TELEGRAM_BOT_TOKEN")); botToken != "" {
			tgURL := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", botToken)
			body, _ := json.Marshal(map[string]string{"chat_id": dest, "text": summary})
			if req, err := http.NewRequestWithContext(ctx, http.MethodPost, tgURL, bytes.NewReader(body)); err == nil {
				req.Header.Set("Content-Type", "application/json")
				if resp, postErr := m.httpClient.Do(req); postErr == nil {
					_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 16<<10))
					_ = resp.Body.Close()
					del.HTTPStatus = resp.StatusCode
					if resp.StatusCode >= 200 && resp.StatusCode < 300 {
						del.Status = "sent"
					} else {
						del.Status = "failed"
					}
				} else {
					del.Status = "failed"
				}
			}
		}

	case channel == "email" && strings.Contains(dest, "@"):
		m.mu.RLock()
		sender := m.emailSender
		m.mu.RUnlock()
		if sender != nil {
			if err := sender(ctx, dest, "[Send-It Alert] "+rule.Name, summary); err == nil {
				del.Status = "sent"
			} else {
				del.Status = "failed"
			}
		}
	}

	m.mu.Lock()
	if existing, ok := m.alertRules[rule.ID]; ok {
		existing.LastTriggeredAt = &now
	}
	m.deliveries[rule.WorkspaceID] = append([]AlertDelivery{del}, m.deliveries[rule.WorkspaceID]...)
	if len(m.deliveries[rule.WorkspaceID]) > 50 {
		m.deliveries[rule.WorkspaceID] = m.deliveries[rule.WorkspaceID][:50]
	}
	m.mu.Unlock()
	return del
}

// --- 4. Deliverability Health Coach (0-100 Actionable Advisor) ---

func ComputeHealthReport(in HealthCoachInput) HealthCoachReport {
	score := 100
	actions := make([]CoachActionItem, 0)

	authPts := 35
	if in.TotalDomains == 0 {
		authPts = 10
		score -= 25
		actions = append(actions, CoachActionItem{
			Severity: "critical", ImpactPts: 25, TargetTab: "domains", TargetRoute: "/console/domains",
			TitleEN: "No custom sending domain onboarded", TitleID: "Belum ada domain pengirim khusus",
			FixStepEN: "Add your sending domain and publish 2048-bit DKIM + SPF TXT records.",
			FixStepID: "Tambahkan domain pengirim dan pasang DNS TXT DKIM 2048-bit + SPF.",
		})
	} else if in.VerifiedDomains == 0 {
		authPts = 18
		score -= 17
		actions = append(actions, CoachActionItem{
			Severity: "warning", ImpactPts: 17, TargetTab: "domains", TargetRoute: "/console/domains",
			TitleEN: "Sending domain pending DNS verification", TitleID: "Domain pengirim belum terverifikasi DNS",
			FixStepEN: "Complete SPF, DKIM, and DMARC checks in Domains & DKIM.",
			FixStepID: "Selesaikan verifikasi SPF, DKIM, dan DMARC di halaman Domains & DKIM.",
		})
	} else if !in.EnforcedDMARC {
		authPts = 27
		score -= 8
		actions = append(actions, CoachActionItem{
			Severity: "tip", ImpactPts: 8, TargetTab: "domains", TargetRoute: "/console/domains",
			TitleEN: "Upgrade DMARC policy from p=none to p=quarantine/reject", TitleID: "Tingkatkan kebijakan DMARC ke p=quarantine/reject",
			FixStepEN: "Publish p=quarantine after verifying DKIM/SPF alignment to unlock BIMI & stronger inbox trust.",
			FixStepID: "Pasang p=quarantine setelah alignment DKIM/SPF lulus untuk reputasi inbox lebih tinggi.",
		})
	}

	repPts := 35
	if in.ComplaintRatePct >= 0.30 {
		repPts -= 25
		score -= 25
		actions = append(actions, CoachActionItem{
			Severity: "critical", ImpactPts: 25, TargetTab: "engagement_prefs", TargetRoute: "/console/contacts",
			TitleEN: fmt.Sprintf("Spam complaint rate (%.2f%%) breaches Google/Yahoo 0.30%% limit!", in.ComplaintRatePct),
			TitleID: fmt.Sprintf("Tingkat komplain spam (%.2f%%) melampaui batas 0.30%% Google/Yahoo!", in.ComplaintRatePct),
			FixStepEN: "Pause cold broadcasts immediately, enable Preference Center topic opt-downs, and run Auto-Sunset.",
			FixStepID: "Hentikan broadcast ke kontak dingin, aktifkan Preference Center, dan jalankan Auto-Sunset.",
		})
	} else if in.ComplaintRatePct >= 0.15 {
		repPts -= 10
		score -= 10
		actions = append(actions, CoachActionItem{
			Severity: "warning", ImpactPts: 10, TargetTab: "engagement_prefs", TargetRoute: "/console/contacts",
			TitleEN: fmt.Sprintf("Complaint rate (%.2f%%) approaching 0.30%% cliff", in.ComplaintRatePct),
			TitleID: fmt.Sprintf("Komplain spam (%.2f%%) mendekati batas 0.30%%", in.ComplaintRatePct),
			FixStepEN: "Link the Hosted Preference Center so subscribers can choose weekly digests instead of marking spam.",
			FixStepID: "Sertakan tautan Hosted Preference Center agar pelanggan bisa memilih frekuensi mingguan.",
		})
	}
	if in.BounceRatePct > 3.0 {
		repPts -= 10
		score -= 10
		actions = append(actions, CoachActionItem{
			Severity: "warning", ImpactPts: 10, TargetTab: "verifier_billing", TargetRoute: "/console/billing",
			TitleEN: fmt.Sprintf("Hard bounce rate elevated (%.2f%% > 3.0%%)", in.BounceRatePct),
			TitleID: fmt.Sprintf("Hard bounce tinggi (%.2f%% > 3.0%%)", in.BounceRatePct),
			FixStepEN: "Pre-scan contact lists via Send-It Deep Verifier before launching your next broadcast.",
			FixStepID: "Bersihkan daftar email melalui Deep Verifier sebelum mengirim kampanye berikutnya.",
		})
	}

	hygienePts := 20
	if in.ColdContactsCount > 0 {
		hygienePts = 12
		score -= 8
		actions = append(actions, CoachActionItem{
			Severity: "tip", ImpactPts: 8, TargetTab: "engagement_prefs", TargetRoute: "/console/contacts",
			TitleEN: fmt.Sprintf("%d unengaged Cold contacts detected", in.ColdContactsCount),
			TitleID: fmt.Sprintf("Terdeteksi %d kontak dingin (Cold) tidak aktif", in.ColdContactsCount),
			FixStepEN: "Run 1-click Auto-Sunset Sweep to suppress dormant contacts and boost open rate.",
			FixStepID: "Jalankan Auto-Sunset Sweep 1-klik untuk menyupresi kontak tidak aktif.",
		})
	}

	alertPts := 10
	if in.ActiveAlertsCount == 0 {
		alertPts = 4
		score -= 6
		actions = append(actions, CoachActionItem{
			Severity: "tip", ImpactPts: 6, TargetTab: "coach_alerts", TargetRoute: "/console/coach",
			TitleEN: "No proactive Slack/Webhook alert rules configured", TitleID: "Belum ada aturan peringatan proaktif Slack/Webhook",
			FixStepEN: "Add a 0.15% complaint warning alert so engineering reacts before ISP blocks occur.",
			FixStepID: "Tambahkan peringatan komplain 0.15% agar tim cepat tanggap sebelum terblokir ISP.",
		})
	}

	if score < 0 {
		score = 0
	}
	grade, status := "A", "excellent"
	switch {
	case score < 55:
		grade, status = "F", "critical"
	case score < 70:
		grade, status = "D", "needs_attention"
	case score < 80:
		grade, status = "C", "needs_attention"
	case score < 90:
		grade, status = "B", "good"
	}

	return HealthCoachReport{
		WorkspaceID: in.WorkspaceID,
		Score:       score,
		Grade:       grade,
		Status:      status,
		Breakdown: map[string]int{
			"domain_authentication": authPts,
			"reputation_compliance": repPts,
			"list_hygiene":          hygienePts,
			"proactive_monitoring":  alertPts,
		},
		Actions:     actions,
		EvaluatedAt: time.Now().UTC(),
	}
}
