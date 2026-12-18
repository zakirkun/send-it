package dto

import "github.com/send-it/sendit-core/internal/infrastructure/guard"

// CreateMailboxRequest is the transport DTO for POST /v1/mailboxes.
type CreateMailboxRequest struct {
	LocalPart   string `json:"local_part"`
	Domain      string `json:"domain"`
	Address     string `json:"address,omitempty"`
	DisplayName string `json:"display_name"`
	QuotaMB     int64  `json:"quota_mb"`
	IsCatchAll  bool   `json:"is_catch_all"`
}

// UpdateMailboxRequest is the transport DTO for PUT /v1/mailboxes/{id} and PUT /v1/admin/mailboxes/{id}.
type UpdateMailboxRequest struct {
	DisplayName      *string `json:"display_name,omitempty"`
	QuotaMB          *int64  `json:"quota_mb,omitempty"`
	IsCatchAll       *bool   `json:"is_catch_all,omitempty"`
	AutoReplyEnabled *bool   `json:"auto_reply_enabled,omitempty"`
	AutoReplySubject *string `json:"auto_reply_subject,omitempty"`
	AutoReplyBody    *string `json:"auto_reply_body,omitempty"`
	SignatureHTML    *string `json:"signature_html,omitempty"`
	Status           *string `json:"status,omitempty"`
}

// CreateMailboxAliasRequest is the transport DTO for POST /v1/mailboxes/aliases.
type CreateMailboxAliasRequest struct {
	SourceAddress   string `json:"source_address"`
	TargetMailboxID string `json:"target_mailbox_id"`
}

// SendMailboxMessageRequest is the transport DTO for POST /v1/mailboxes/{id}/send.
type SendMailboxMessageRequest struct {
	To          []string               `json:"to"`
	CC          []string               `json:"cc,omitempty"`
	BCC         []string               `json:"bcc,omitempty"`
	Subject     string                 `json:"subject"`
	TextBody    string                 `json:"text_body"`
	HTMLBody    string                 `json:"html_body,omitempty"`
	Attachments []guard.AttachmentMeta `json:"attachments,omitempty"`
	InReplyTo   string                 `json:"in_reply_to,omitempty"`
	ThreadID    string                 `json:"thread_id,omitempty"`
	DraftID     string                 `json:"draft_id,omitempty"`
}

// SaveMailboxDraftRequest is the transport DTO for POST /v1/mailboxes/{id}/drafts.
type SaveMailboxDraftRequest struct {
	DraftID   string   `json:"draft_id,omitempty"`
	To        []string `json:"to"`
	CC        []string `json:"cc,omitempty"`
	Subject   string   `json:"subject"`
	TextBody  string   `json:"text_body"`
	HTMLBody  string   `json:"html_body,omitempty"`
	InReplyTo string   `json:"in_reply_to,omitempty"`
	ThreadID  string   `json:"thread_id,omitempty"`
}

// PatchMailboxMessageRequest is the transport DTO for PATCH /v1/mailboxes/{id}/messages/{msgId}.
type PatchMailboxMessageRequest struct {
	IsRead    *bool    `json:"is_read,omitempty"`
	IsStarred *bool    `json:"is_starred,omitempty"`
	Folder    *string  `json:"folder,omitempty"`
	Labels    []string `json:"labels,omitempty"`
	SetLabels bool     `json:"set_labels,omitempty"`
}

// EmptyMailboxFolderRequest is the transport DTO for POST /v1/mailboxes/{id}/empty-folder.
type EmptyMailboxFolderRequest struct {
	Folder string `json:"folder"`
}

// ReceiveMailboxMessageRequest is the transport DTO for POST /v1/mailboxes/receive.
type ReceiveMailboxMessageRequest struct {
	RawMIME     string `json:"raw_mime,omitempty"`
	From        string `json:"from,omitempty"`
	To          []string `json:"to,omitempty"`
	Subject     string `json:"subject,omitempty"`
	TextBody    string `json:"text_body,omitempty"`
	HTMLBody    string `json:"html_body,omitempty"`
	InReplyTo   string `json:"in_reply_to,omitempty"`
	Attachment  string `json:"attachment,omitempty"`
}
