package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/send-it/sendit-core/internal/application/dto"
	"github.com/send-it/sendit-core/internal/modules/customerportal"
)

func (s *Server) registerCustomerPortalRoutes(mux *http.ServeMux) {
	// 1. Customer Account Auth, TOTP MFA, Guided Onboarding & Workspace Team RBAC
	mux.HandleFunc("POST /v1/user/auth/register", s.handleUserRegister)
	mux.HandleFunc("POST /v1/user/auth/login", s.handleUserLogin)
	mux.HandleFunc("GET /v1/user/auth/me", s.handleUserMe)
	mux.HandleFunc("POST /v1/user/auth/logout", s.handleUserLogout)
	mux.HandleFunc("POST /v1/user/auth/mfa/enable", s.handleUserEnableMFA)
	mux.HandleFunc("POST /v1/user/auth/mfa/confirm", s.handleUserConfirmMFA)
	mux.HandleFunc("GET /v1/user/onboarding", s.handleUserOnboarding)
	mux.HandleFunc("GET /v1/user/team", s.handleUserListTeam)
	mux.HandleFunc("POST /v1/user/team/invite", s.handleUserInviteTeam)
	mux.HandleFunc("PUT /v1/user/team/{id}/role", s.handleUserUpdateTeamRole)
	mux.HandleFunc("DELETE /v1/user/team/{id}", s.handleUserRemoveTeam)

	// 2. Virtual Email Testing Sandbox / Catch-All Inbox
	mux.HandleFunc("GET /v1/sandbox/messages", s.handleListSandbox)
	mux.HandleFunc("DELETE /v1/sandbox/messages", s.handleClearSandbox)
	mux.HandleFunc("DELETE /v1/sandbox/messages/{id}", s.handleDeleteSandboxMessage)

	// 3. Versioned Email Template Studio with Multi-Locale Localization
	mux.HandleFunc("GET /v1/template-studio", s.handleListTemplateStudio)
	mux.HandleFunc("POST /v1/template-studio", s.handleCreateTemplateStudio)
	mux.HandleFunc("POST /v1/template-studio/{id}/versions", s.handleAddTemplateVersion)
	mux.HandleFunc("POST /v1/template-studio/{id}/rollback", s.handleRollbackTemplate)
	mux.HandleFunc("POST /v1/template-studio/{id}/render", s.handleRenderTemplateStudio)

	// 4. Message Streams, Scheduled Sends (send_at) & Rich Activity Timeline + 1-Click Resend
	mux.HandleFunc("GET /v1/streams", s.handleListStreams)
	mux.HandleFunc("POST /v1/streams", s.handleUpsertStream)
	mux.HandleFunc("GET /v1/emails/scheduled", s.handleListScheduledEmails)
	mux.HandleFunc("DELETE /v1/emails/scheduled/{id}", s.handleCancelScheduledEmail)
	mux.HandleFunc("POST /v1/emails/scheduled/{id}/dispatch-now", s.handleDispatchScheduledNow)
	mux.HandleFunc("GET /v1/messages/{id}", s.handleGetMessageActivity)
	mux.HandleFunc("POST /v1/messages/{id}/resend", s.handleResendMessage)
}

func (s *Server) handleUserRegister(w http.ResponseWriter, r *http.Request) {
	var req dto.RegisterCustomerRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed registration payload.")
		return
	}
	u, sess, tok, err := s.customerPortal.Register(req.Email, req.FullName, req.Password, req.WorkspaceName)
	if err != nil {
		writeError(w, http.StatusBadRequest, "register_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(u.WorkspaceID, u.Email, "user.registered", u.ID, "Role=owner Workspace="+u.WorkspaceID)
	writeJSON(w, http.StatusCreated, map[string]any{
		"token":      tok,
		"user":       u,
		"session":    sess,
		"onboarding": s.computeOnboardingChecklist(u.WorkspaceID),
	})
}

func (s *Server) handleUserLogin(w http.ResponseWriter, r *http.Request) {
	var req dto.LoginCustomerRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed login JSON.")
		return
	}
	u, sess, tok, err := s.customerPortal.Login(req.Email, req.Password, req.TOTPCode)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "login_failed", err.Error())
		return
	}
	s.enterprise.AppendAudit(u.WorkspaceID, u.Email, "user.login", sess.ID, "Role="+u.Role)
	writeJSON(w, http.StatusOK, map[string]any{
		"token":      tok,
		"user":       u,
		"session":    sess,
		"onboarding": s.computeOnboardingChecklist(u.WorkspaceID),
	})
}

func (s *Server) handleUserMe(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.customerPortal.ValidateSession(r.Header.Get("Authorization"))
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Valid customer session token required.")
		return
	}
	u, exists := s.customerPortal.GetUserByID(sess.UserID)
	if !exists {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Customer account not found.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user":       u,
		"session":    sess,
		"onboarding": s.computeOnboardingChecklist(u.WorkspaceID),
	})
}

func (s *Server) handleUserLogout(w http.ResponseWriter, r *http.Request) {
	if sess, ok := s.customerPortal.ValidateSession(r.Header.Get("Authorization")); ok {
		s.customerPortal.RevokeSession(sess.ID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"logged_out": true})
}

func (s *Server) handleUserEnableMFA(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.customerPortal.ValidateSession(r.Header.Get("Authorization"))
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Customer portal session required to enable TOTP MFA.")
		return
	}
	var req struct {
		TOTPCode string `json:"totp_code"`
	}
	_ = decodeJSON(r, &req)
	// Two-step MFA enrollment prevents customer lockout: begin returns secret/URI without activating until confirmed.
	if strings.TrimSpace(req.TOTPCode) != "" {
		if err := s.customerPortal.ConfirmMFA(sess.UserID, req.TOTPCode); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_totp", err.Error())
			return
		}
		s.enterprise.AppendAudit(sess.WorkspaceID, sess.Email, "user.mfa_enabled", sess.UserID, "TOTP RFC 6238 verified and enabled")
		writeJSON(w, http.StatusOK, map[string]any{"mfa_enabled": true, "pending_confirmation": false})
		return
	}
	secret, uri, err := s.customerPortal.BeginMFAEnrollment(sess.UserID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "mfa_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(sess.WorkspaceID, sess.Email, "user.mfa_enrollment_started", sess.UserID, "TOTP secret provisioned; awaiting confirmation code")
	writeJSON(w, http.StatusOK, map[string]any{
		"mfa_enabled":          false,
		"pending_confirmation": true,
		"totp_secret":          secret,
		"otpauth_uri":          uri,
	})
}

func (s *Server) handleUserConfirmMFA(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.customerPortal.ValidateSession(r.Header.Get("Authorization"))
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Customer portal session required to confirm TOTP MFA.")
		return
	}
	var req struct {
		TOTPCode string `json:"totp_code"`
	}
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.TOTPCode) == "" {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Field 'totp_code' (6-digit code from authenticator app) is required.")
		return
	}
	if err := s.customerPortal.ConfirmMFA(sess.UserID, req.TOTPCode); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_totp", err.Error())
		return
	}
	s.enterprise.AppendAudit(sess.WorkspaceID, sess.Email, "user.mfa_enabled", sess.UserID, "TOTP RFC 6238 confirmed and enabled")
	writeJSON(w, http.StatusOK, map[string]any{"mfa_enabled": true, "pending_confirmation": false})
}

func (s *Server) computeOnboardingChecklist(workspaceID string) map[string]any {
	sandboxCount := len(s.customerPortal.ListSandbox(workspaceID, "", ""))
	doms := s.domains.List(workspaceID)
	liveMsgs := s.messages.ListByWorkspace(workspaceID, 1)

	steps := []map[string]any{
		{"key": "workspace_created", "label": "Create Workspace & Select Data Residency", "done": true},
		{"key": "sandbox_email_sent", "label": "Send First Safe Test Email to Virtual Sandbox Inbox", "done": sandboxCount > 0},
		{"key": "domain_onboarded", "label": "Add Sending Domain (2048-bit DKIM / SPF / DMARC)", "done": len(doms) > 0},
		{"key": "live_email_sent", "label": "Send First Production Email via API or Template Studio", "done": len(liveMsgs) > 0},
	}
	completed := 0
	for _, st := range steps {
		if done, _ := st["done"].(bool); done {
			completed++
		}
	}
	return map[string]any{
		"workspace_id": workspaceID,
		"completed":    completed,
		"total":        len(steps),
		"progress_pct": completed * 100 / len(steps),
		"steps":        steps,
	}
}

func (s *Server) handleUserOnboarding(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, s.computeOnboardingChecklist(principal.WorkspaceID))
}

func (s *Server) handleUserListTeam(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	members := s.customerPortal.ListTeam(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{
		"workspace_id": principal.WorkspaceID,
		"count":        len(members),
		"items":        members,
		"role_scopes":  customerportal.WorkspaceRoleScopes,
	})
}

func callerIsWorkspaceOwner(scopes []string) bool {
	for _, sc := range scopes {
		if sc == "*" {
			return true
		}
	}
	return false
}

func (s *Server) handleUserInviteTeam(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "team:manage")
	if !ok {
		return
	}
	var req dto.InviteTeamMemberRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed invite payload.")
		return
	}
	if strings.EqualFold(strings.TrimSpace(req.Role), "owner") && !callerIsWorkspaceOwner(principal.Scopes) {
		writeError(w, http.StatusForbidden, "owner_role_restricted", "Only workspace owners can invite another owner.")
		return
	}
	mem, err := s.customerPortal.InviteTeamMember(principal.WorkspaceID, req.Email, req.FullName, req.Role, principal.KeyPrefix)
	if err != nil {
		writeError(w, http.StatusBadRequest, "team_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "team.member_invited", mem.Email, "Role="+mem.Role)
	writeJSON(w, http.StatusCreated, mem)
}

func (s *Server) handleUserUpdateTeamRole(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "team:manage")
	if !ok {
		return
	}
	var req dto.UpdateTeamMemberRoleRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Field 'role' is required.")
		return
	}
	if strings.EqualFold(strings.TrimSpace(req.Role), "owner") && !callerIsWorkspaceOwner(principal.Scopes) {
		writeError(w, http.StatusForbidden, "owner_role_restricted", "Only workspace owners can promote a member to owner.")
		return
	}
	updated, err := s.customerPortal.UpdateTeamMemberRole(principal.WorkspaceID, r.PathValue("id"), req.Role)
	if err != nil {
		writeError(w, http.StatusBadRequest, "team_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "team.role_updated", updated.Email, "Role="+updated.Role)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleUserRemoveTeam(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "team:manage")
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !s.customerPortal.RemoveTeamMember(principal.WorkspaceID, id) {
		writeError(w, http.StatusBadRequest, "team_error", "Member not found or cannot remove workspace owner.")
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "team.member_removed", id, "Removed from workspace")
	writeJSON(w, http.StatusOK, map[string]any{"removed": true, "id": id})
}

func (s *Server) handleListSandbox(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	items := s.customerPortal.ListSandbox(principal.WorkspaceID, r.URL.Query().Get("to"), r.URL.Query().Get("q"))
	writeJSON(w, http.StatusOK, map[string]any{"count": len(items), "items": items})
}

func (s *Server) handleClearSandbox(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "emails:send")
	if !ok {
		return
	}
	n := s.customerPortal.ClearSandbox(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{"cleared": n})
}

func (s *Server) handleDeleteSandboxMessage(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "emails:send")
	if !ok {
		return
	}
	if !s.customerPortal.DeleteSandboxMessage(principal.WorkspaceID, r.PathValue("id")) {
		writeError(w, http.StatusNotFound, "not_found", "Sandbox message not found.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleListTemplateStudio(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	items := s.customerPortal.ListTemplates(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{"count": len(items), "items": items})
}

func (s *Server) handleCreateTemplateStudio(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "templates:manage")
	if !ok {
		return
	}
	var req dto.CreateStudioTemplateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed template JSON.")
		return
	}
	created, err := s.customerPortal.CreateTemplate(principal.WorkspaceID, req.Slug, req.Name, req.Category, req.DefaultLocale, req.Locales, req.SampleVariables, req.Publish, principal.KeyPrefix)
	if err != nil {
		writeError(w, http.StatusBadRequest, "template_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "template.created", created.Slug, "PublishedVer="+strconv.Itoa(created.PublishedVersion))
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleAddTemplateVersion(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "templates:manage")
	if !ok {
		return
	}
	var req dto.AddTemplateVersionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed template version JSON.")
		return
	}
	updated, err := s.customerPortal.AddTemplateVersion(principal.WorkspaceID, r.PathValue("id"), req.ChangeNote, req.Locales, req.SampleVariables, req.Publish, principal.KeyPrefix)
	if err != nil {
		writeError(w, http.StatusBadRequest, "template_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "template.version_added", updated.Slug, req.ChangeNote)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleRollbackTemplate(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "templates:manage")
	if !ok {
		return
	}
	var req dto.RollbackTemplateRequest
	if err := decodeJSON(r, &req); err != nil || req.TargetVersion <= 0 {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Positive 'target_version' is required.")
		return
	}
	updated, err := s.customerPortal.RollbackTemplate(principal.WorkspaceID, r.PathValue("id"), req.TargetVersion, principal.KeyPrefix)
	if err != nil {
		writeError(w, http.StatusBadRequest, "template_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "template.rolled_back", updated.Slug, "Restored prior version")
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleRenderTemplateStudio(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	var req dto.RenderTemplateRequest
	_ = decodeJSON(r, &req)
	rendered, err := s.customerPortal.RenderTemplate(principal.WorkspaceID, r.PathValue("id"), req.Locale, req.Version, req.Variables)
	if err != nil {
		writeError(w, http.StatusBadRequest, "template_render_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rendered)
}

func (s *Server) handleListStreams(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	items := s.customerPortal.ListStreams(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{"count": len(items), "items": items})
}

func (s *Server) handleUpsertStream(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "streams:manage")
	if !ok {
		return
	}
	var req customerportal.MessageStream
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed stream payload.")
		return
	}
	req.WorkspaceID = principal.WorkspaceID
	saved, err := s.customerPortal.UpsertStream(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "stream_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "stream.saved", saved.Slug, "Type="+saved.StreamType)
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleListScheduledEmails(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	items := s.customerPortal.ListScheduled(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{"count": len(items), "items": items})
}

func (s *Server) handleCancelScheduledEmail(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "emails:send")
	if !ok {
		return
	}
	cancelled, err := s.customerPortal.CancelScheduled(principal.WorkspaceID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "schedule_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cancelled)
}

func (s *Server) handleDispatchScheduledNow(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "emails:send")
	if !ok {
		return
	}
	if !s.enforceRateLimit(w, principal, 1) {
		return
	}
	tp := s.messages.GetTrustProfile(principal.WorkspaceID, principal.TrustTier)
	if tp.AutoFrozen || tp.AdminFrozen {
		writeError(w, http.StatusUnprocessableEntity, "workspace_frozen", tp.FreezeReason)
		return
	}
	targetID := r.PathValue("id")
	found, err := s.customerPortal.ClaimScheduledByID(principal.WorkspaceID, targetID)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	updated, res, code, dispatchErr := s.dispatchClaimedScheduled(r.Context(), principal, found)
	if dispatchErr != nil {
		writeError(w, http.StatusServiceUnavailable, "guard_unavailable", dispatchErr.Error())
		return
	}
	writeJSON(w, code, map[string]any{
		"scheduled": updated,
		"dispatch":  res,
	})
}

func (s *Server) handleGetMessageActivity(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	msgID := r.PathValue("id")
	act, exists := s.customerPortal.GetActivity(principal.WorkspaceID, msgID)
	if !exists {
		writeError(w, http.StatusNotFound, "not_found", "Message activity timeline not found.")
		return
	}
	writeJSON(w, http.StatusOK, act)
}

func (s *Server) handleResendMessage(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "emails:send")
	if !ok {
		return
	}
	msgID := r.PathValue("id")
	act, exists := s.customerPortal.GetActivity(principal.WorkspaceID, msgID)
	if !exists {
		writeError(w, http.StatusNotFound, "not_found", "Original message not found.")
		return
	}
	if act.ZeroBodyRetention {
		writeError(w, http.StatusUnprocessableEntity, "zero_body_retention", "Cannot resend a Zero-Body-Retention message because body content was intentionally not stored.")
		return
	}
	res, code, err := s.processSingleEmail(r.Context(), principal, dto.SendEmailRequest{
		Stream:  act.Stream,
		From:    act.From,
		To:      act.To,
		Subject: act.Subject,
		HTML:    act.HTMLPreview,
		Text:    act.TextPreview,
	}, "")
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "guard_unavailable", err.Error())
		return
	}
	s.customerPortal.AppendTimelineEvent(msgID, "resent", "Resent via Customer Console -> new_id="+strings.TrimSpace(asString(res["id"])))
	writeJSON(w, code, map[string]any{
		"original_message_id": msgID,
		"resend":              res,
	})
}
