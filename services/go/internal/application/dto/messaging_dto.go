package dto

import (
	"errors"
	"strings"

	"github.com/send-it/sendit-core/internal/infrastructure/guard"
)

// SendEmailOptionsRequest configures per-message retention, guard mode, and sandbox capture.
type SendEmailOptionsRequest struct {
	ZeroBodyRetention bool   `json:"zero_body_retention"`
	GuardMode         string `json:"guard_mode"`
	Sandbox           bool   `json:"sandbox"`
}

// SendEmailRequest is the transport DTO for POST /v1/emails.
type SendEmailRequest struct {
	Stream          string                   `json:"stream"`
	From            string                   `json:"from"`
	To              []string                 `json:"to"`
	Subject         string                   `json:"subject"`
	HTML            string                   `json:"html"`
	Text            string                   `json:"text"`
	TemplateID      string                   `json:"template_id,omitempty"`
	TemplateVersion int                      `json:"template_version,omitempty"`
	Locale          string                   `json:"locale,omitempty"`
	Variables       map[string]any           `json:"variables,omitempty"`
	SendAt          string                   `json:"send_at,omitempty"`
	Headers         map[string]string        `json:"headers"`
	Tags            map[string]string        `json:"tags"`
	Attachments     []guard.AttachmentMeta   `json:"attachments"`
	Options         SendEmailOptionsRequest  `json:"options"`
}

// Validate checks required fields and recipient limits for single-email dispatch.
func (r SendEmailRequest) Validate() error {
	if strings.TrimSpace(r.From) == "" || len(r.To) == 0 || (strings.TrimSpace(r.Subject) == "" && strings.TrimSpace(r.TemplateID) == "") {
		return errors.New("Fields 'from', 'to', and either 'subject' or 'template_id' are required.")
	}
	if len(r.To) > 100 {
		return errors.New("Maximum 100 recipients per email request.")
	}
	return nil
}

// BatchSendRequest is the transport DTO for POST /v1/emails/batch.
type BatchSendRequest struct {
	Messages []SendEmailRequest `json:"messages"`
}

// Validate enforces batch size boundaries (1..1000).
func (r BatchSendRequest) Validate() error {
	if len(r.Messages) == 0 || len(r.Messages) > 1000 {
		return errors.New("Batch must contain between 1 and 1000 messages.")
	}
	return nil
}

// GuardCheckRequest is the transport DTO for POST /v1/guard/check.
type GuardCheckRequest struct {
	StreamType  string                 `json:"stream_type"`
	From        string                 `json:"from"`
	To          string                 `json:"to"`
	Subject     string                 `json:"subject"`
	HTML        string                 `json:"html"`
	Text        string                 `json:"text"`
	Headers     map[string]string      `json:"headers"`
	Attachments []guard.AttachmentMeta `json:"attachments"`
	CheckDNS    bool                   `json:"check_dns"`
}

// AddSuppressionRequest is the transport DTO for POST /v1/suppressions.
type AddSuppressionRequest struct {
	Email     string `json:"email"`
	Reason    string `json:"reason"`
	RFCStatus string `json:"rfc_status"`
}

// Validate checks that a valid email address is provided.
func (r AddSuppressionRequest) Validate() error {
	if !strings.Contains(strings.TrimSpace(r.Email), "@") {
		return errors.New("Valid 'email' is required.")
	}
	return nil
}

// SMTPSubmissionRequest is the application DTO passed from SMTP ingress to SMTPSubmissionUseCase.
type SMTPSubmissionRequest struct {
	WorkspaceID string
	TrustTier   string
	MailFrom    string
	Recipients  []string
	RawData     string
}

// SMTPSubmissionResult is the application DTO returned by SMTPSubmissionUseCase to the SMTP transport.
type SMTPSubmissionResult struct {
	SMTPCode    int
	SMTPMessage string
	MessageID   string
	Verdict     string
}

// HealthStatusResponse is the response DTO for GET /healthz.
type HealthStatusResponse struct {
	Service     string `json:"service"`
	Phase       string `json:"phase"`
	Status      string `json:"status"`
	GuardEngine string `json:"guard_engine"`
	MailDriver  string `json:"mail_driver"`
	MTARelay    bool   `json:"mta_relay"`
}
