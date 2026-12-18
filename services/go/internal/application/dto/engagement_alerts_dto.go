package dto

// MintPreferenceTokenRequest is the transport DTO for POST /v1/preferences/token.
type MintPreferenceTokenRequest struct {
	Email string `json:"email"`
}

// PublicSavePreferencesRequest is the transport DTO for PUT /v1/preferences/{token}.
type PublicSavePreferencesRequest struct {
	SubscribedTopics   map[string]bool `json:"subscribed_topics"`
	Frequency          string          `json:"frequency"`
	GlobalUnsubscribed bool            `json:"global_unsubscribed"`
}

// RecordEngagementEventRequest is the transport DTO for POST /v1/engagement/events.
type RecordEngagementEventRequest struct {
	Email     string `json:"email"`
	FullName  string `json:"full_name"`
	EventType string `json:"event_type"` // sent | opened | clicked
	Detail    string `json:"detail"`
}

// UpdateAlertRuleRequest is the transport DTO for PUT /v1/alerts/{id}.
type UpdateAlertRuleRequest struct {
	Enabled      *bool    `json:"enabled"`
	ThresholdPct *float64 `json:"threshold_pct"`
}
