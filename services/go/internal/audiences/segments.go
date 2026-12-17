package audiences

import (
	"errors"
	"strings"
	"time"
)

type SegmentRule struct {
	Field    string `json:"field"`    // email | locale | consent_status | first_name | attr:<key>
	Operator string `json:"operator"` // equals | not_equals | contains
	Value    string `json:"value"`
}

type Segment struct {
	ID             string        `json:"id"`
	WorkspaceID    string        `json:"workspace_id"`
	AudienceID     string        `json:"audience_id"`
	Name           string        `json:"name"`
	Rules          []SegmentRule `json:"rules"`
	MatchedCount   int           `json:"matched_count"`
	MatchedEmails  []string      `json:"matched_emails,omitempty"`
	CreatedAt      time.Time     `json:"created_at"`
}

// EvaluateSegment filters contacts in an audience dynamically against all rules (AND semantics).
func (m *Manager) EvaluateSegment(workspaceID, audienceID string, rules []SegmentRule) ([]Contact, error) {
	if _, ok := m.GetAudience(workspaceID, audienceID); !ok {
		return nil, errors.New("audience not found")
	}
	all := m.ListContacts(workspaceID, audienceID)
	matched := make([]Contact, 0)
	for _, c := range all {
		if c.ErasedAt != nil {
			continue
		}
		if matchesAllRules(c, rules) {
			matched = append(matched, c)
		}
	}
	return matched, nil
}

func matchesAllRules(c Contact, rules []SegmentRule) bool {
	for _, r := range rules {
		val := resolveContactField(c, r.Field)
		target := strings.ToLower(strings.TrimSpace(r.Value))
		actual := strings.ToLower(strings.TrimSpace(val))
		switch strings.ToLower(r.Operator) {
		case "equals", "eq", "=":
			if actual != target {
				return false
			}
		case "not_equals", "neq", "!=":
			if actual == target {
				return false
			}
		case "contains":
			if !strings.Contains(actual, target) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func resolveContactField(c Contact, field string) string {
	switch strings.ToLower(strings.TrimSpace(field)) {
	case "email":
		return c.Email
	case "locale":
		return c.Locale
	case "consent_status":
		return c.ConsentStatus
	case "first_name":
		return c.FirstName
	case "last_name":
		return c.LastName
	default:
		key := strings.TrimPrefix(field, "attr:")
		if c.Attributes != nil {
			return c.Attributes[key]
		}
		return ""
	}
}
