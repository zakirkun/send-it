package dto

// DecideKYCRequest is the transport DTO for POST /v1/admin/kyc/{id}/decide.
type DecideKYCRequest struct {
	Decision   string `json:"decision"` // approve | request_info | reject_ban
	TargetTier string `json:"target_tier"`
	Note       string `json:"note"`
}

// MutateKumoQueueRequest is the transport DTO for POST /v1/admin/queues/{action}.
type MutateKumoQueueRequest struct {
	QueueName string `json:"queue_name"`
	Reason    string `json:"reason"`
}

// DeclareBreachRequest is the transport DTO for POST /v1/admin/privacy/breaches.
type DeclareBreachRequest struct {
	Title              string   `json:"title"`
	Severity           string   `json:"severity"`
	AffectedWorkspaces []string `json:"affected_workspaces"`
	ExposedDataTypes   []string `json:"exposed_data_types"`
	Summary            string   `json:"summary"`
	MitigationSteps    string   `json:"mitigation_steps"`
}

// UpdateBreachNotificationsRequest is the transport DTO for PUT /v1/admin/privacy/breaches/{id}.
type UpdateBreachNotificationsRequest struct {
	NotifiedSubjects bool   `json:"notified_subjects"`
	NotifiedKomdigi  bool   `json:"notified_komdigi"`
	NotifiedBSSN     bool   `json:"notified_bssn"`
	Status           string `json:"status"`
}

// CreateDSARRequest is the transport DTO for POST /v1/admin/privacy/dsar.
type CreateDSARRequest struct {
	WorkspaceID  string `json:"workspace_id"`
	SubjectEmail string `json:"subject_email"`
	RequestType  string `json:"request_type"`
	Regime       string `json:"regime"`
}

// CreateLegalHoldRequest is the transport DTO for POST /v1/admin/privacy/legal-holds.
type CreateLegalHoldRequest struct {
	WorkspaceID   string `json:"workspace_id"`
	Authority     string `json:"authority"`
	ReferenceCode string `json:"reference_code"`
	Reason        string `json:"reason"`
}

// PublishStatusIncidentRequest is the transport DTO for POST /v1/admin/incidents.
type PublishStatusIncidentRequest struct {
	Title              string   `json:"title"`
	Message            string   `json:"message"`
	Severity           string   `json:"severity"`
	AffectedComponents []string `json:"affected_components"`
}

// RegisterPasskeyRequest is the transport DTO for POST /v1/admin/security/passkeys.
type RegisterPasskeyRequest struct {
	AdminEmail string   `json:"admin_email"`
	Label      string   `json:"label"`
	Transports []string `json:"transports"`
}
