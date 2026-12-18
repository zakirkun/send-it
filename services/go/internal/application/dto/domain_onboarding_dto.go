package dto

// CreateDomainRequest is the transport DTO for POST /v1/domains.
type CreateDomainRequest struct {
	DomainName     string `json:"domain_name"`
	StreamPurpose  string `json:"stream_purpose"`
	UseCaseNotes   string `json:"use_case_notes"`
	CustomSelector string `json:"custom_selector"`
}

// SubmitDomainReviewRequest is the transport DTO for POST /v1/domains/{id}/submit-review.
type SubmitDomainReviewRequest struct {
	UseCaseNotes string `json:"use_case_notes"`
}

// DomainTestSendRequest is the transport DTO for POST /v1/domains/{id}/test-send.
type DomainTestSendRequest struct {
	To string `json:"to"`
}

// AdminOverrideDNSRequest is the transport DTO for POST /v1/admin/domains/{id}/override-dns.
type AdminOverrideDNSRequest struct {
	Note string `json:"note"`
}

// AdminApproveDomainRequest is the transport DTO for POST /v1/admin/domains/{id}/approve.
type AdminApproveDomainRequest struct {
	AssignedPool     string `json:"assigned_pool"`
	ReviewNotes      string `json:"review_notes"`
	PromoteTrustToT1 bool   `json:"promote_trust_to_t1"`
}

// AdminReasonRequest is the shared transport DTO carrying an audit reason (reject/suspend/freeze/unfreeze).
type AdminReasonRequest struct {
	Reason string `json:"reason"`
}
