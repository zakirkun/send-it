package dto

import "github.com/send-it/sendit-core/internal/modules/automation"

// CreateAutomationRequest is the transport DTO for POST /v1/automations.
type CreateAutomationRequest struct {
	Name         string            `json:"name"`
	TriggerEvent string            `json:"trigger_event"`
	Steps        []automation.Step `json:"steps"`
}

// TriggerAutomationEventRequest is the transport DTO for POST /v1/automations/events.
type TriggerAutomationEventRequest struct {
	Event      string            `json:"event"`
	Recipient  string            `json:"recipient"`
	Properties map[string]string `json:"properties"`
}

// ConfigureSSORequest is the transport DTO for PUT /v1/enterprise/sso.
type ConfigureSSORequest struct {
	Provider        string `json:"provider"`
	EntityID        string `json:"entity_id"`
	SSOURL          string `json:"sso_url"`
	CertFingerprint string `json:"cert_fingerprint"`
	EnforceSSO      bool   `json:"enforce_sso"`
	SCIMEnabled     bool   `json:"scim_enabled"`
}

// UpdateResidencyRequest is the transport DTO for PUT /v1/enterprise/residency.
type UpdateResidencyRequest struct {
	PrimaryRegion     string `json:"primary_region"`
	ZeroRetentionOTPs bool   `json:"zero_retention_otps"`
}

// RegisterBYOIPRequest is the transport DTO for POST /v1/enterprise/byoip.
type RegisterBYOIPRequest struct {
	CIDR   string `json:"cidr"`
	ASN    int    `json:"asn"`
	Region string `json:"region"`
}

// GenerateEFakturRequest is the transport DTO for POST /v1/billing/efaktur.
type GenerateEFakturRequest struct {
	InvoiceNumber string `json:"invoice_number"`
	BuyerNPWP     string `json:"buyer_npwp"`
	BuyerName     string `json:"buyer_name"`
	HargaJualIDR  int64  `json:"harga_jual_idr"`
}
