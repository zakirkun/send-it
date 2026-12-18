package dto

// AdminLoginRequest is the transport DTO for POST /v1/admin/auth/login.
type AdminLoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	TOTPCode string `json:"totp_code"`
}

// AdminStepUpMFARequest is the transport DTO for POST /v1/admin/auth/step-up.
type AdminStepUpMFARequest struct {
	TOTPCode string `json:"totp_code"`
}

// CreateRoleRequest is the transport DTO for POST /v1/admin/rbac/roles.
type CreateRoleRequest struct {
	Slug        string   `json:"slug"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
}

// UpdateRoleRequest is the transport DTO for PUT /v1/admin/rbac/roles/{id}.
type UpdateRoleRequest struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
}

// CreateAdminUserRequest is the transport DTO for POST /v1/admin/rbac/users.
type CreateAdminUserRequest struct {
	Email           string   `json:"email"`
	FullName        string   `json:"full_name"`
	Password        string   `json:"password"`
	RoleIDs         []string `json:"role_ids"`
	DenyPermissions []string `json:"deny_permissions"`
}

// UpdateAdminUserRequest is the transport DTO for PUT /v1/admin/rbac/users/{id}.
type UpdateAdminUserRequest struct {
	RoleIDs         []string `json:"role_ids"`
	DenyPermissions []string `json:"deny_permissions"`
	IsActive        *bool    `json:"is_active"`
}

// UpdateSecurityPolicyRequest is the transport DTO for PUT /v1/admin/security/policy.
type UpdateSecurityPolicyRequest struct {
	RequireMFAForLogin    bool     `json:"require_mfa_for_login"`
	RequireStepUpMFA      bool     `json:"require_step_up_mfa"`
	StepUpWindowMinutes   int      `json:"step_up_window_minutes"`
	AdminIPAllowlistCIDRs []string `json:"admin_ip_allowlist_cidrs"`
}

// ImpersonateTenantRequest is the transport DTO for POST /v1/admin/tenants/{workspace_id}/impersonate.
type ImpersonateTenantRequest struct {
	TicketRef string `json:"ticket_ref"`
	Reason    string `json:"reason"`
	ReadOnly  bool   `json:"read_only"`
}
