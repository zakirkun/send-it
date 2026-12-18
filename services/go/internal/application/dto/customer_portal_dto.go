package dto

import "github.com/send-it/sendit-core/internal/modules/customerportal"

// RegisterCustomerRequest is the transport DTO for POST /v1/user/auth/register.
type RegisterCustomerRequest struct {
	Email         string `json:"email"`
	FullName      string `json:"full_name"`
	Password      string `json:"password"`
	WorkspaceName string `json:"workspace_name"`
}

// LoginCustomerRequest is the transport DTO for POST /v1/user/auth/login.
type LoginCustomerRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	TOTPCode string `json:"totp_code"`
}

// InviteTeamMemberRequest is the transport DTO for POST /v1/user/team/invite.
type InviteTeamMemberRequest struct {
	Email    string `json:"email"`
	FullName string `json:"full_name"`
	Role     string `json:"role"`
}

// UpdateTeamMemberRoleRequest is the transport DTO for PUT /v1/user/team/{id}/role.
type UpdateTeamMemberRoleRequest struct {
	Role string `json:"role"`
}

// CreateStudioTemplateRequest is the transport DTO for POST /v1/template-studio.
type CreateStudioTemplateRequest struct {
	Slug            string                                     `json:"slug"`
	Name            string                                     `json:"name"`
	Category        string                                     `json:"category"`
	DefaultLocale   string                                     `json:"default_locale"`
	Locales         map[string]customerportal.LocalizedContent `json:"locales"`
	SampleVariables map[string]any                             `json:"sample_variables"`
	Publish         bool                                       `json:"publish"`
}

// AddTemplateVersionRequest is the transport DTO for POST /v1/template-studio/{id}/versions.
type AddTemplateVersionRequest struct {
	ChangeNote      string                                     `json:"change_note"`
	Locales         map[string]customerportal.LocalizedContent `json:"locales"`
	SampleVariables map[string]any                             `json:"sample_variables"`
	Publish         bool                                       `json:"publish"`
}

// RollbackTemplateRequest is the transport DTO for POST /v1/template-studio/{id}/rollback.
type RollbackTemplateRequest struct {
	TargetVersion int `json:"target_version"`
}

// RenderTemplateRequest is the transport DTO for POST /v1/template-studio/{id}/render.
type RenderTemplateRequest struct {
	Locale    string         `json:"locale"`
	Version   int            `json:"version"`
	Variables map[string]any `json:"variables"`
}
