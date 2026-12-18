package dto

import (
	"github.com/send-it/sendit-core/internal/modules/audience"
	"github.com/send-it/sendit-core/internal/modules/campaign"
)

// ProvisionDedicatedIPRequest is the transport DTO for POST /v1/ip-pools/dedicated.
type ProvisionDedicatedIPRequest struct {
	IPAddress    string `json:"ip_address"`
	PTRHostname  string `json:"ptr_hostname"`
	AutoOverflow bool   `json:"auto_overflow"`
}

// RBLCheckRequest is the transport DTO for POST /v1/deliverability/rbl-check.
type RBLCheckRequest struct {
	Target string `json:"target"`
}

// DMARCRUAWrapperRequest decodes JSON-wrapped DMARC RUA XML payloads.
type DMARCRUAWrapperRequest struct {
	XML string `json:"xml"`
}

// RecordFeedbackRequest is the transport DTO for POST /v1/deliverability/feedback.
type RecordFeedbackRequest struct {
	Recipient         string `json:"recipient"`
	RFCStatus         string `json:"rfc_status"`
	FeedbackType      string `json:"feedback_type"` // hard_bounce | spam_complaint | policy_bounce
	ISP               string `json:"isp"`
	DeliveredBaseline int    `json:"delivered_baseline"`
}

// EvaluateSegmentRequest is the transport DTO for POST /v1/audiences/{id}/segments/evaluate.
type EvaluateSegmentRequest struct {
	Name  string                 `json:"name"`
	Rules []audience.SegmentRule `json:"rules"`
}

// ConfigureABTestRequest is the transport DTO for POST /v1/campaigns/{id}/ab-setup.
type ConfigureABTestRequest struct {
	Metric   string             `json:"winning_metric"`
	VariantA campaign.ABVariant `json:"variant_a"`
	VariantB campaign.ABVariant `json:"variant_b"`
}

// PickABWinnerRequest is the transport DTO for POST /v1/campaigns/{id}/ab-winner.
type PickABWinnerRequest struct {
	SentA   int `json:"sent_a"`
	OpensA  int `json:"opens_a"`
	ClicksA int `json:"clicks_a"`
	SentB   int `json:"sent_b"`
	OpensB  int `json:"opens_b"`
	ClicksB int `json:"clicks_b"`
}

// CreateWorkspaceRequest is the transport DTO for POST /v1/workspaces.
type CreateWorkspaceRequest struct {
	Name          string `json:"name"`
	Env           string `json:"env"`
	DataRegion    string `json:"data_region"`
	DailyQuotaCap int    `json:"daily_quota_cap"`
}

// ParseInboundMIMERequest is the transport DTO for POST /v1/inbound/parse.
type ParseInboundMIMERequest struct {
	RawMIME string `json:"raw_mime"`
}
