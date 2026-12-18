package campaign

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"html"
	"strings"
	"sync"
	"time"
)

type Template struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	Name        string    `json:"name"`
	Engine      string    `json:"engine"` // handlebars | react_email
	Subject     string    `json:"subject"`
	HTMLBody    string    `json:"html_body"`
	TextBody    string    `json:"text_body"`
	CreatedAt   time.Time `json:"created_at"`
}

type CampaignStats struct {
	TotalTargeted     int `json:"total_targeted"`
	Queued            int `json:"queued"`
	SkippedSuppressed int `json:"skipped_suppressed"`
	Blocked           int `json:"blocked"`
	Opens             int `json:"opens"`
	Clicks            int `json:"clicks"`
	Unsubscribes      int `json:"unsubscribes"`
}

type Campaign struct {
	ID                 string        `json:"id"`
	WorkspaceID        string        `json:"workspace_id"`
	Name               string        `json:"name"`
	AudienceID         string        `json:"audience_id"`
	TemplateID         string        `json:"template_id,omitempty"`
	From               string        `json:"from"`
	Subject            string        `json:"subject"`
	HTMLBody           string        `json:"html_body"`
	TextBody           string        `json:"text_body"`
	Status             string        `json:"status"` // draft | preflight_passed | preflight_failed | completed
	PreflightSpamScore float64       `json:"preflight_spam_score"`
	PreflightGrade     string        `json:"preflight_grade,omitempty"`
	ABTest             *ABTestConfig `json:"ab_test,omitempty"`
	Stats              CampaignStats `json:"stats"`
	CreatedAt          time.Time     `json:"created_at"`
	SentAt             *time.Time    `json:"sent_at,omitempty"`
}

type Manager struct {
	mu        sync.RWMutex
	templates map[string]*Template
	campaigns map[string]*Campaign
}

func NewManager() *Manager {
	return &Manager{
		templates: make(map[string]*Template),
		campaigns: make(map[string]*Campaign),
	}
}

func newID(prefix string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func (m *Manager) CreateTemplate(workspaceID, name, engine, subject, htmlBody, textBody string) (Template, error) {
	if strings.TrimSpace(name) == "" || strings.TrimSpace(subject) == "" {
		return Template{}, errors.New("template name and subject are required")
	}
	if engine == "" {
		engine = "handlebars"
	}
	t := &Template{
		ID:          newID("tpl"),
		WorkspaceID: workspaceID,
		Name:        strings.TrimSpace(name),
		Engine:      engine,
		Subject:     subject,
		HTMLBody:    htmlBody,
		TextBody:    textBody,
		CreatedAt:   time.Now().UTC(),
	}
	m.mu.Lock()
	m.templates[t.ID] = t
	m.mu.Unlock()
	return *t, nil
}

func (m *Manager) ListTemplates(workspaceID string) []Template {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Template, 0)
	for _, t := range m.templates {
		if t.WorkspaceID == workspaceID {
			out = append(out, *t)
		}
	}
	return out
}

func (m *Manager) GetTemplate(workspaceID, templateID string) (Template, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	t, ok := m.templates[templateID]
	if !ok || t.WorkspaceID != workspaceID {
		return Template{}, false
	}
	return *t, true
}

func (m *Manager) CreateCampaign(workspaceID, name, audienceID, templateID, from, subject, htmlBody, textBody string) (Campaign, error) {
	if strings.TrimSpace(name) == "" || strings.TrimSpace(audienceID) == "" || strings.TrimSpace(from) == "" {
		return Campaign{}, errors.New("campaign name, audience_id, and from are required")
	}
	if templateID != "" {
		if tpl, ok := m.GetTemplate(workspaceID, templateID); ok {
			if subject == "" {
				subject = tpl.Subject
			}
			if htmlBody == "" {
				htmlBody = tpl.HTMLBody
			}
			if textBody == "" {
				textBody = tpl.TextBody
			}
		} else {
			return Campaign{}, errors.New("template_id not found")
		}
	}
	if strings.TrimSpace(subject) == "" {
		return Campaign{}, errors.New("subject is required")
	}

	c := &Campaign{
		ID:          newID("cmp"),
		WorkspaceID: workspaceID,
		Name:        strings.TrimSpace(name),
		AudienceID:  audienceID,
		TemplateID:  templateID,
		From:        strings.TrimSpace(from),
		Subject:     subject,
		HTMLBody:    htmlBody,
		TextBody:    textBody,
		Status:      "draft",
		CreatedAt:   time.Now().UTC(),
	}
	m.mu.Lock()
	m.campaigns[c.ID] = c
	m.mu.Unlock()
	return *c, nil
}

func cloneCampaign(c *Campaign) Campaign {
	if c == nil {
		return Campaign{}
	}
	cp := *c
	if c.ABTest != nil {
		ab := *c.ABTest
		if c.ABTest.Variants != nil {
			ab.Variants = append([]ABVariant(nil), c.ABTest.Variants...)
		}
		cp.ABTest = &ab
	}
	if c.SentAt != nil {
		t := *c.SentAt
		cp.SentAt = &t
	}
	return cp
}

func (m *Manager) ListCampaigns(workspaceID string) []Campaign {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Campaign, 0)
	for _, c := range m.campaigns {
		if c.WorkspaceID == workspaceID {
			out = append(out, cloneCampaign(c))
		}
	}
	return out
}

func (m *Manager) GetCampaign(workspaceID, campaignID string) (Campaign, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	c, ok := m.campaigns[campaignID]
	if !ok || c.WorkspaceID != workspaceID {
		return Campaign{}, false
	}
	return cloneCampaign(c), true
}

func (m *Manager) UpdatePreflight(workspaceID, campaignID string, passed bool, spamScore float64, grade string) (Campaign, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.campaigns[campaignID]
	if !ok || c.WorkspaceID != workspaceID {
		return Campaign{}, errors.New("campaign not found")
	}
	c.PreflightSpamScore = spamScore
	c.PreflightGrade = grade
	if passed {
		c.Status = "preflight_passed"
	} else {
		c.Status = "preflight_failed"
	}
	return cloneCampaign(c), nil
}

func (m *Manager) CompleteSend(workspaceID, campaignID string, stats CampaignStats) (Campaign, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.campaigns[campaignID]
	if !ok || c.WorkspaceID != workspaceID {
		return Campaign{}, errors.New("campaign not found")
	}
	now := time.Now().UTC()
	c.Status = "completed"
	c.Stats = stats
	c.SentAt = &now
	return cloneCampaign(c), nil
}

func (m *Manager) IncrementEngagement(campaignID, metric string) {
	if campaignID == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.campaigns[campaignID]
	if !ok {
		return
	}
	switch metric {
	case "open":
		c.Stats.Opens++
	case "click":
		c.Stats.Clicks++
	case "unsub":
		c.Stats.Unsubscribes++
	}
}

// RenderVariables replaces {{key}} tokens cleanly in plain text and subjects.
func RenderVariables(input string, vars map[string]string) string {
	out := input
	for k, v := range vars {
		out = strings.ReplaceAll(out, "{{"+k+"}}", v)
		out = strings.ReplaceAll(out, "{{ "+k+" }}", v)
	}
	return out
}

// RenderVariablesHTML replaces {{key}} tokens in HTML bodies with HTML-escaped values to prevent XSS (S4-15).
func RenderVariablesHTML(input string, vars map[string]string) string {
	out := input
	for k, v := range vars {
		esc := html.EscapeString(v)
		out = strings.ReplaceAll(out, "{{"+k+"}}", esc)
		out = strings.ReplaceAll(out, "{{ "+k+" }}", esc)
	}
	return out
}
