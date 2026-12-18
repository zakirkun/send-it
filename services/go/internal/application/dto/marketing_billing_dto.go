package dto

// VerifyEmailRequest is the transport DTO for POST /v1/verify.
type VerifyEmailRequest struct {
	Email     string `json:"email"`
	SMTPProbe bool   `json:"smtp_probe"`
}

// BulkVerifyEmailsRequest is the transport DTO for POST /v1/verify/bulk.
type BulkVerifyEmailsRequest struct {
	Emails    []string `json:"emails"`
	SMTPProbe bool     `json:"smtp_probe"`
}

// CreateAudienceRequest is the transport DTO for POST /v1/audiences.
type CreateAudienceRequest struct {
	Name            string `json:"name"`
	PhysicalAddress string `json:"physical_address"`
	DoubleOptIn     bool   `json:"double_opt_in"`
}

// UpsertContactRequest is the transport DTO for POST /v1/audiences/{id}/contacts.
type UpsertContactRequest struct {
	Email        string            `json:"email"`
	FirstName    string            `json:"first_name"`
	LastName     string            `json:"last_name"`
	Locale       string            `json:"locale"`
	ConsentBasis string            `json:"consent_basis"`
	Source       string            `json:"source"`
	Attributes   map[string]string `json:"attributes"`
}

// ImportContactsCSVRequest is the transport DTO for POST /v1/audiences/{id}/import.
type ImportContactsCSVRequest struct {
	CSV string `json:"csv"`
}

// CreateBroadcastTemplateRequest is the transport DTO for POST /v1/templates.
type CreateBroadcastTemplateRequest struct {
	Name     string `json:"name"`
	Engine   string `json:"engine"`
	Subject  string `json:"subject"`
	HTMLBody string `json:"html_body"`
	TextBody string `json:"text_body"`
}

// CreateCampaignRequest is the transport DTO for POST /v1/campaigns.
type CreateCampaignRequest struct {
	Name       string `json:"name"`
	AudienceID string `json:"audience_id"`
	TemplateID string `json:"template_id"`
	From       string `json:"from"`
	Subject    string `json:"subject"`
	HTMLBody   string `json:"html_body"`
	TextBody   string `json:"text_body"`
}

// SetSubscriptionRequest is the transport DTO for POST /v1/billing/subscription.
type SetSubscriptionRequest struct {
	PlanCode string `json:"plan_code"`
	Currency string `json:"currency"` // IDR | USD
	Gateway  string `json:"gateway"`  // midtrans | xendit | stripe
}

// MidtransWebhookPayload is the transport DTO for POST /v1/billing/webhooks/midtrans.
type MidtransWebhookPayload struct {
	OrderID           string `json:"order_id"`
	StatusCode        string `json:"status_code"`
	GrossAmount       string `json:"gross_amount"`
	SignatureKey      string `json:"signature_key"`
	TransactionStatus string `json:"transaction_status"`
}
