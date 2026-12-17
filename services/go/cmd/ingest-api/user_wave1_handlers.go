package main

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/send-it/sendit-core/internal/userdx"
)

func (s *Server) registerUserWave1Routes(mux *http.ServeMux) {
	// 1. Customer Account Auth, TOTP MFA, Guided Onboarding & Workspace Team RBAC
	mux.HandleFunc("POST /v1/user/auth/register", s.handleUserRegister)
	mux.HandleFunc("POST /v1/user/auth/login", s.handleUserLogin)
	mux.HandleFunc("POST /v1/user/auth/logout", s.handleUserLogout)
	mux.HandleFunc("POST /v1/user/auth/mfa/enable", s.handleUserEnableMFA)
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

// --- 1. Customer Auth, Onboarding & Workspace Team RBAC ---

func (s *Server) handleUserRegister(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email         string `json:"email"`
		FullName      string `json:"full_name"`
		Password      string `json:"password"`
		WorkspaceName string `json:"workspace_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed registration payload.")
		return
	}
	u, sess, tok, err := s.userDX.Register(req.Email, req.FullName, req.Password, req.WorkspaceName)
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
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		TOTPCode string `json:"totp_code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed login JSON.")
		return
	}
	u, sess, tok, err := s.userDX.Login(req.Email, req.Password, req.TOTPCode)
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

func (s *Server) handleUserLogout(w http.ResponseWriter, r *http.Request) {
	if sess, ok := s.userDX.ValidateSession(r.Header.Get("Authorization")); ok {
		s.userDX.RevokeSession(sess.ID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"logged_out": true})
}

func (s *Server) handleUserEnableMFA(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.userDX.ValidateSession(r.Header.Get("Authorization"))
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Customer portal session required to enable TOTP MFA.")
		return
	}
	secret, uri, err := s.userDX.EnableMFA(sess.UserID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "mfa_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(sess.WorkspaceID, sess.Email, "user.mfa_enabled", sess.UserID, "TOTP RFC 6238 enabled")
	writeJSON(w, http.StatusOK, map[string]any{"mfa_enabled": true, "totp_secret": secret, "otpauth_uri": uri})
}

func (s *Server) computeOnboardingChecklist(workspaceID string) map[string]any {
	sandboxCount := len(s.userDX.ListSandbox(workspaceID, "", ""))
	doms := s.domains.List(workspaceID)
	liveMsgs := s.store.ListByWorkspace(workspaceID, 1)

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
	members := s.userDX.ListTeam(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{
		"workspace_id": principal.WorkspaceID,
		"count":        len(members),
		"items":        members,
		"role_scopes":  userdx.WorkspaceRoleScopes,
	})
}

func (s *Server) handleUserInviteTeam(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "team:manage")
	if !ok {
		return
	}
	var req struct {
		Email    string `json:"email"`
		FullName string `json:"full_name"`
		Role     string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed invite payload.")
		return
	}
	mem, err := s.userDX.InviteTeamMember(principal.WorkspaceID, req.Email, req.FullName, req.Role, principal.KeyPrefix)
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
	var req struct {
		Role string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Field 'role' is required.")
		return
	}
	updated, err := s.userDX.UpdateTeamMemberRole(principal.WorkspaceID, r.PathValue("id"), req.Role)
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
	if !s.userDX.RemoveTeamMember(principal.WorkspaceID, id) {
		writeError(w, http.StatusBadRequest, "team_error", "Member not found or cannot remove workspace owner.")
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "team.member_removed", id, "Removed from workspace")
	writeJSON(w, http.StatusOK, map[string]any{"removed": true, "id": id})
}

// --- 2. Virtual Sandbox Inbox ---

func (s *Server) handleListSandbox(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	items := s.userDX.ListSandbox(principal.WorkspaceID, r.URL.Query().Get("to"), r.URL.Query().Get("q"))
	writeJSON(w, http.StatusOK, map[string]any{"count": len(items), "items": items})
}

func (s *Server) handleClearSandbox(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "emails:send")
	if !ok {
		return
	}
	n := s.userDX.ClearSandbox(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{"cleared": n})
}

func (s *Server) handleDeleteSandboxMessage(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "emails:send")
	if !ok {
		return
	}
	if !s.userDX.DeleteSandboxMessage(principal.WorkspaceID, r.PathValue("id")) {
		writeError(w, http.StatusNotFound, "not_found", "Sandbox message not found.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

// --- 3. Versioned Email Template Studio ---

func (s *Server) handleListTemplateStudio(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	items := s.userDX.ListTemplates(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{"count": len(items), "items": items})
}

func (s *Server) handleCreateTemplateStudio(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "templates:manage")
	if !ok {
		return
	}
	var req struct {
		Slug            string                             `json:"slug"`
		Name            string                             `json:"name"`
		Category        string                             `json:"category"`
		DefaultLocale   string                             `json:"default_locale"`
		Locales         map[string]userdx.LocalizedContent `json:"locales"`
		SampleVariables map[string]any                     `json:"sample_variables"`
		Publish         bool                               `json:"publish"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed template JSON.")
		return
	}
	created, err := s.userDX.CreateTemplate(principal.WorkspaceID, req.Slug, req.Name, req.Category, req.DefaultLocale, req.Locales, req.SampleVariables, req.Publish, principal.KeyPrefix)
	if err != nil {
		writeError(w, http.StatusBadRequest, "template_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "template.created", created.Slug, "PublishedVer="+string(rune('0'+created.PublishedVersion)))
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleAddTemplateVersion(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "templates:manage")
	if !ok {
		return
	}
	var req struct {
		ChangeNote      string                             `json:"change_note"`
		Locales         map[string]userdx.LocalizedContent `json:"locales"`
		SampleVariables map[string]any                     `json:"sample_variables"`
		Publish         bool                               `json:"publish"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed template version JSON.")
		return
	}
	updated, err := s.userDX.AddTemplateVersion(principal.WorkspaceID, r.PathValue("id"), req.ChangeNote, req.Locales, req.SampleVariables, req.Publish, principal.KeyPrefix)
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
	var req struct {
		TargetVersion int `json:"target_version"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.TargetVersion <= 0 {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Positive 'target_version' is required.")
		return
	}
	updated, err := s.userDX.RollbackTemplate(principal.WorkspaceID, r.PathValue("id"), req.TargetVersion, principal.KeyPrefix)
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
	var req struct {
		Locale    string         `json:"locale"`
		Version   int            `json:"version"`
		Variables map[string]any `json:"variables"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	rendered, err := s.userDX.RenderTemplate(principal.WorkspaceID, r.PathValue("id"), req.Locale, req.Version, req.Variables)
	if err != nil {
		writeError(w, http.StatusBadRequest, "template_render_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rendered)
}

// --- 4. Message Streams, Scheduled Sends & Rich Activity Timeline + Resend ---

func (s *Server) handleListStreams(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	items := s.userDX.ListStreams(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{"count": len(items), "items": items})
}

func (s *Server) handleUpsertStream(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "streams:manage")
	if !ok {
		return
	}
	var req userdx.MessageStream
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed stream payload.")
		return
	}
	req.WorkspaceID = principal.WorkspaceID
	saved, err := s.userDX.UpsertStream(req)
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
	items := s.userDX.ListScheduled(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{"count": len(items), "items": items})
}

func (s *Server) handleCancelScheduledEmail(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "emails:send")
	if !ok {
		return
	}
	cancelled, err := s.userDX.CancelScheduled(principal.WorkspaceID, r.PathValue("id"))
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
	targetID := r.PathValue("id")
	var found *userdx.ScheduledEmail
	for _, item := range s.userDX.ListScheduled(principal.WorkspaceID) {
		if item.ID == targetID {
			cp := item
			found = &cp
			break
		}
	}
	if found == nil || found.Status != "scheduled" {
		writeError(w, http.StatusNotFound, "not_found", "Pending scheduled email not found.")
		return
	}
	res, code, err := s.processSingleEmail(r.Context(), principal, sendEmailRequest{
		Stream:     found.Stream,
		From:       found.From,
		To:         found.To,
		Subject:    found.Subject,
		HTML:       found.HTML,
		Text:       found.Text,
		TemplateID: found.TemplateID,
		Locale:     found.Locale,
		Variables:  found.Variables,
	}, "")
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "guard_unavailable", err.Error())
		return
	}
	msgID, _ := res["id"].(string)
	updated, _ := s.userDX.MarkScheduledDispatched(principal.WorkspaceID, targetID, msgID)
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
	act, exists := s.userDX.GetActivity(principal.WorkspaceID, msgID)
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
	act, exists := s.userDX.GetActivity(principal.WorkspaceID, msgID)
	if !exists {
		writeError(w, http.StatusNotFound, "not_found", "Original message not found.")
		return
	}
	if act.ZeroBodyRetention {
		writeError(w, http.StatusUnprocessableEntity, "zero_body_retention", "Cannot resend a Zero-Body-Retention message because body content was intentionally not stored.")
		return
	}
	res, code, err := s.processSingleEmail(r.Context(), principal, sendEmailRequest{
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
	s.userDX.AppendTimelineEvent(msgID, "resent", "Resent via Customer Console -> new_id="+strings.TrimSpace(asString(res["id"])))
	writeJSON(w, code, map[string]any{
		"original_message_id": msgID,
		"resend":              res,
	})
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}
