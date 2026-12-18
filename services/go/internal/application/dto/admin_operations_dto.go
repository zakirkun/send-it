package dto

import (
	"github.com/send-it/sendit-core/internal/modules/billing"
	"github.com/send-it/sendit-core/internal/modules/messaging"
)

// AdminProvisionIPRequest is the transport DTO for POST /v1/admin/mta/ips.
type AdminProvisionIPRequest struct {
	WorkspaceID  string `json:"workspace_id"`
	IPAddress    string `json:"ip_address"`
	PTRHostname  string `json:"ptr_hostname"`
	AutoOverflow bool   `json:"auto_overflow"`
}

// AdminSetIPStatusRequest is the transport DTO for POST /v1/admin/mta/ips/{ip}/status.
type AdminSetIPStatusRequest struct {
	Status string `json:"status"` // warm | warming | draining | blacklisted
	Reason string `json:"reason"`
}

// AdminRBLCheckRequest is the transport DTO for POST /v1/admin/mta/rbl/check.
type AdminRBLCheckRequest struct {
	Target    string `json:"target"`
	AutoDrain bool   `json:"auto_drain"`
}

// AdminBillingTenantRow is the response DTO row for GET /v1/admin/billing/overview.
type AdminBillingTenantRow struct {
	WorkspaceID  string                 `json:"workspace_id"`
	Subscription billing.Subscription   `json:"subscription"`
	Usage        billing.UsageMeter     `json:"usage"`
	Invoice      billing.InvoicePreview `json:"invoice"`
	AutoFrozen   bool                   `json:"auto_frozen"`
}

// AdminOverrideSubscriptionRequest is the transport DTO for PUT /v1/admin/billing/workspaces/{workspace_id}/subscription.
type AdminOverrideSubscriptionRequest struct {
	PlanCode string `json:"plan_code"`
	Currency string `json:"currency"`
	Gateway  string `json:"gateway"`
	Status   string `json:"status"` // active | grace_period | past_due | chargeback_frozen
	Reason   string `json:"reason"`
}

// AdminGenerateEFakturRequest is the transport DTO for POST /v1/admin/billing/efaktur.
type AdminGenerateEFakturRequest struct {
	WorkspaceID   string `json:"workspace_id"`
	InvoiceNumber string `json:"invoice_number"`
	BuyerNPWP     string `json:"buyer_npwp"`
	BuyerName     string `json:"buyer_name"`
	HargaJualIDR  int64  `json:"harga_jual_idr"`
}

// TenantOverviewSummary is the response DTO row for GET /v1/admin/tenants.
type TenantOverviewSummary struct {
	WorkspaceID       string                 `json:"workspace_id"`
	Trust             messaging.TrustProfile `json:"trust"`
	PlanCode          string                 `json:"plan_code"`
	Currency          string                 `json:"currency"`
	BillingStatus     string                 `json:"billing_status"`
	DomainsCount      int                    `json:"domains_count"`
	ApprovedDomains   int                    `json:"approved_domains"`
	MessagesCount     int                    `json:"messages_count"`
	PendingQuarantine int                    `json:"pending_quarantine"`
	WebhookEndpoints  int                    `json:"webhook_endpoints"`
	BounceRatePct     float64                `json:"bounce_rate_pct"`
	ComplaintRatePct  float64                `json:"complaint_rate_pct"`
	GoogleCompliant   bool                   `json:"google_yahoo_compliant"`
}

// AdminUpdateTenantTrustRequest is the transport DTO for PUT /v1/admin/tenants/{workspace_id}/trust.
type AdminUpdateTenantTrustRequest struct {
	TrustTier    string `json:"trust_tier"` // T0..T4
	AutoFrozen   *bool  `json:"auto_frozen"`
	FreezeReason string `json:"freeze_reason"`
	Reason       string `json:"reason"`
}

// AdminToggleWebhookEndpointRequest is the transport DTO for POST /v1/admin/webhooks/endpoints/{id}/toggle.
type AdminToggleWebhookEndpointRequest struct {
	IsActive bool `json:"is_active"`
}
