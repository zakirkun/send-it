package campaign

import "errors"

type ABVariant struct {
	Label      string  `json:"label"` // A | B
	Subject    string  `json:"subject"`
	FromName   string  `json:"from_name,omitempty"`
	SplitPct   int     `json:"split_percentage"`
	Sent       int     `json:"sent"`
	Opens      int     `json:"opens"`
	Clicks     int     `json:"clicks"`
	OpenRate   float64 `json:"open_rate_pct"`
	IsWinner   bool    `json:"is_winner"`
}

type ABTestConfig struct {
	Enabled   bool        `json:"enabled"`
	Metric    string      `json:"winning_metric"` // open_rate | click_rate
	Variants  []ABVariant `json:"variants"`
	Winner    string      `json:"winner_label,omitempty"`
}

// ConfigureABTest attaches an A/B split test configuration to a draft campaign.
func (m *Manager) ConfigureABTest(workspaceID, campaignID, metric string, varA, varB ABVariant) (ABTestConfig, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.campaigns[campaignID]
	if !ok || c.WorkspaceID != workspaceID {
		return ABTestConfig{}, errors.New("campaign not found")
	}
	if varA.Subject == "" || varB.Subject == "" {
		return ABTestConfig{}, errors.New("both Variant A and Variant B subjects are required")
	}
	if metric == "" {
		metric = "open_rate"
	}
	varA.Label = "A"
	varB.Label = "B"
	if varA.SplitPct <= 0 && varB.SplitPct <= 0 {
		varA.SplitPct = 50
		varB.SplitPct = 50
	} else if varB.SplitPct <= 0 {
		if varA.SplitPct >= 100 {
			return ABTestConfig{}, errors.New("variant split percentage must be between 1 and 99")
		}
		varB.SplitPct = 100 - varA.SplitPct
	} else if varA.SplitPct <= 0 {
		if varB.SplitPct >= 100 {
			return ABTestConfig{}, errors.New("variant split percentage must be between 1 and 99")
		}
		varA.SplitPct = 100 - varB.SplitPct
	}
	if varA.SplitPct < 1 || varA.SplitPct > 99 || varB.SplitPct < 1 || varB.SplitPct > 99 || varA.SplitPct+varB.SplitPct != 100 {
		return ABTestConfig{}, errors.New("Variant A and Variant B split percentages must each be 1..99 and sum to 100")
	}
	cfg := &ABTestConfig{
		Enabled:  true,
		Metric:   metric,
		Variants: []ABVariant{varA, varB},
	}
	c.ABTest = cfg
	return *cfg, nil
}

// PickABWinner evaluates Variant A vs B stats and marks the winning variant.
func (m *Manager) PickABWinner(workspaceID, campaignID string, sentA, opensA, clicksA, sentB, opensB, clicksB int) (ABTestConfig, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.campaigns[campaignID]
	if !ok || c.WorkspaceID != workspaceID || c.ABTest == nil || len(c.ABTest.Variants) < 2 {
		return ABTestConfig{}, errors.New("campaign A/B test not configured")
	}
	a := &c.ABTest.Variants[0]
	b := &c.ABTest.Variants[1]
	a.Sent, a.Opens, a.Clicks = sentA, opensA, clicksA
	b.Sent, b.Opens, b.Clicks = sentB, opensB, clicksB
	if a.Sent > 0 {
		a.OpenRate = float64(a.Opens) * 100.0 / float64(a.Sent)
	}
	if b.Sent > 0 {
		b.OpenRate = float64(b.Opens) * 100.0 / float64(b.Sent)
	}

	scoreA, scoreB := a.OpenRate, b.OpenRate
	if c.ABTest.Metric == "click_rate" {
		if a.Sent > 0 {
			scoreA = float64(a.Clicks) * 100.0 / float64(a.Sent)
		}
		if b.Sent > 0 {
			scoreB = float64(b.Clicks) * 100.0 / float64(b.Sent)
		}
	}

	if scoreB > scoreA {
		b.IsWinner = true
		a.IsWinner = false
		c.ABTest.Winner = "B"
		c.Subject = b.Subject
	} else {
		a.IsWinner = true
		b.IsWinner = false
		c.ABTest.Winner = "A"
		c.Subject = a.Subject
	}
	return *c.ABTest, nil
}
