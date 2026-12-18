package dto

// CreateApprovalRequest is the transport DTO for POST /v1/admin/approvals.
type CreateApprovalRequest struct {
	ActionType     string         `json:"action_type"`
	TargetResource string         `json:"target_resource"`
	Summary        string         `json:"summary"`
	TicketRef      string         `json:"ticket_ref"`
	Reason         string         `json:"reason"`
	BeforeSnapshot map[string]any `json:"before_snapshot"`
	AfterPayload   map[string]any `json:"after_payload"`
}

// ApprovalDecisionNoteRequest is the transport DTO for approve/reject actions.
type ApprovalDecisionNoteRequest struct {
	Note string `json:"note"`
}

// ToggleKillSwitchRequest is the transport DTO for PUT /v1/admin/killswitches/{key}.
type ToggleKillSwitchRequest struct {
	Active        bool     `json:"active"`
	TargetDomains []string `json:"target_domains"`
	Reason        string   `json:"reason"`
	TicketRef     string   `json:"ticket_ref"`
}

// SetQuotaOverrideRequest is the transport DTO for POST /v1/admin/quotas.
type SetQuotaOverrideRequest struct {
	WorkspaceID    string `json:"workspace_id"`
	DailySendCap   int    `json:"daily_send_cap"`
	BurstPerSecond int    `json:"burst_per_second"`
	MaxBatchSize   int    `json:"max_batch_size"`
	TicketRef      string `json:"ticket_ref"`
	Reason         string `json:"reason"`
	TTLHours       int    `json:"ttl_hours"`
}

// UpdateGuardRuleModeRequest is the transport DTO for PUT /v1/admin/guard-studio/rules/{id}.
type UpdateGuardRuleModeRequest struct {
	Mode    string `json:"mode"`
	Enabled *bool  `json:"enabled"`
}

// AdminAddGlobalSuppressionRequest is the transport DTO for POST /v1/admin/suppressions.
type AdminAddGlobalSuppressionRequest struct {
	WorkspaceID string `json:"workspace_id"`
	Email       string `json:"email"`
	Reason      string `json:"reason"` // hard_bounce | spam_complaint | spam_trap | manual
	RFCStatus   string `json:"rfc_status"`
}

// AdminDelistGlobalSuppressionRequest is the transport DTO for DELETE /v1/admin/suppressions.
type AdminDelistGlobalSuppressionRequest struct {
	WorkspaceID string `json:"workspace_id"`
	Email       string `json:"email"`
	Reason      string `json:"reason"`
}
