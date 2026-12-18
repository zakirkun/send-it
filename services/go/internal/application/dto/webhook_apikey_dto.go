package dto

// CreateWebhookRequest is the transport DTO for POST /v1/webhooks.
type CreateWebhookRequest struct {
	URL    string   `json:"url"`
	Events []string `json:"events"`
}

// CreateAPIKeyRequest is the transport DTO for POST /v1/api-keys.
type CreateAPIKeyRequest struct {
	Name        string   `json:"name"`
	KeyType     string   `json:"key_type"` // api | smtp
	Env         string   `json:"env"`      // live | test
	Scopes      []string `json:"scopes"`
	IPAllowlist []string `json:"ip_allowlist"`
}
