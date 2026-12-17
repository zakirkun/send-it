package main

import (
	"encoding/json"
	"net/http"
	"net/mail"
	"strings"

	"github.com/send-it/sendit-core/internal/domains"
)

func (s *Server) registerDomainOnboardingRoutes(mux *http.ServeMux) {
	// User Self-Serve Domain Onboarding Wizard
	mux.HandleFunc("GET /v1/domains", s.handleListDomains)
	mux.HandleFunc("POST /v1/domains", s.handleCreateDomain)
	mux.HandleFunc("GET /v1/domains/{id}", s.handleGetDomain)
	mux.HandleFunc("POST /v1/domains/{id}/verify", s.handleVerifyDomain)
	mux.HandleFunc("POST /v1/domains/{id}/submit-review", s.handleSubmitDomainReview)
	mux.HandleFunc("POST /v1/domains/{id}/test-send", s.handleDomainTestSend)
	mux.HandleFunc("DELETE /v1/domains/{id}", s.handleDeleteDomain)

	// Admin Trust & Safety Domain Onboarding Queue & Controls (Requires admin:domains scope)
	mux.HandleFunc("GET /v1/admin/domains", s.handleAdminListDomains)
	mux.HandleFunc("GET /v1/admin/domains/stats", s.handleAdminDomainStats)
	mux.HandleFunc("POST /v1/admin/domains/{id}/override-dns", s.handleAdminOverrideDNS)
	mux.HandleFunc("POST /v1/admin/domains/{id}/approve", s.handleAdminApproveDomain)
	mux.HandleFunc("POST /v1/admin/domains/{id}/reject", s.handleAdminRejectDomain)
	mux.HandleFunc("POST /v1/admin/domains/{id}/suspend", s.handleAdminSuspendDomain)
}

// --- User Domain Onboarding Handlers ---

func (s *Server) handleListDomains(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "domains:manage")
	if !ok {
		return
	}
	list := s.domains.List(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{"count": len(list), "items": list})
}

func (s *Server) handleGetDomain(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "domains:manage")
	if !ok {
		return
	}
	dom, found := s.domains.Get(principal.WorkspaceID, r.PathValue("id"))
	if !found {
		writeError(w, http.StatusNotFound, "not_found", "Domain not found.")
		return
	}
	writeJSON(w, http.StatusOK, dom)
}

func (s *Server) handleCreateDomain(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "domains:manage")
	if !ok {
		return
	}
	var req struct {
		DomainName     string `json:"domain_name"`
		StreamPurpose  string `json:"stream_purpose"`
		UseCaseNotes   string `json:"use_case_notes"`
		CustomSelector string `json:"custom_selector"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed JSON body.")
		return
	}
	dom, err := s.domains.CreateOnboarding(principal.WorkspaceID, domains.CreateRequest{
		DomainName:     req.DomainName,
		StreamPurpose:  req.StreamPurpose,
		UseCaseNotes:   req.UseCaseNotes,
		CustomSelector: req.CustomSelector,
		RequestedBy:    principal.KeyPrefix,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, "domain_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "domain.onboarding_started", dom.DomainName, "Purpose="+dom.StreamPurpose)
	writeJSON(w, http.StatusCreated, dom)
}

func (s *Server) handleVerifyDomain(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "domains:manage")
	if !ok {
		return
	}
	dom, err := s.domains.Verify(r.Context(), principal.WorkspaceID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	if dom.IsVerified {
		s.webhooks.Emit(principal.WorkspaceID, "domain.dns_verified", map[string]any{
			"domain_id":         dom.ID,
			"domain_name":       dom.DomainName,
			"onboarding_status": dom.OnboardingStatus,
		})
	}
	writeJSON(w, http.StatusOK, dom)
}

func (s *Server) handleSubmitDomainReview(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "domains:manage")
	if !ok {
		return
	}
	var req struct {
		UseCaseNotes string `json:"use_case_notes"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	dom, err := s.domains.SubmitForReview(principal.WorkspaceID, r.PathValue("id"), req.UseCaseNotes, principal.KeyPrefix)
	if err != nil {
		writeError(w, http.StatusBadRequest, "domain_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "domain.submitted_for_review", dom.DomainName, dom.UseCaseNotes)
	writeJSON(w, http.StatusOK, dom)
}

func (s *Server) handleDomainTestSend(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "emails:send")
	if !ok {
		return
	}
	dom, found := s.domains.Get(principal.WorkspaceID, r.PathValue("id"))
	if !found {
		writeError(w, http.StatusNotFound, "not_found", "Domain not found.")
		return
	}
	if dom.OnboardingStatus != domains.StatusApprovedLive {
		writeError(w, http.StatusForbidden, "domain_not_approved", "Domain must be approved_live by Admin before running live test send (current: "+dom.OnboardingStatus+").")
		return
	}

	var req struct {
		To string `json:"to"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || !strings.Contains(req.To, "@") {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Valid 'to' test recipient email is required.")
		return
	}

	stream := "tx-default"
	if dom.StreamPurpose == "broadcast" {
		stream = "mkt-default"
	}
	sendReq := sendEmailRequest{
		Stream:  stream,
		From:    "Send-It Verification <no-reply@" + dom.DomainName + ">",
		To:      []string{strings.TrimSpace(req.To)},
		Subject: "Domain Onboarding Live Test — " + dom.DomainName,
		HTML:    "<p>Congratulations! Your domain <strong>" + dom.DomainName + "</strong> is approved and sending live on pool <code>" + dom.AssignedPool + "</code>.</p><p><a href=\"https://trk.send-it.io/t/unsub/test\">Unsubscribe</a></p>",
		Text:    "Congratulations! Your domain " + dom.DomainName + " is approved and sending live on pool " + dom.AssignedPool + ". Unsubscribe: https://trk.send-it.io/t/unsub/test",
		Headers: map[string]string{
			"List-Unsubscribe":      "<https://trk.send-it.io/t/unsub/test>",
			"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
		},
	}

	res, code, err := s.processSingleEmail(r.Context(), principal, sendReq, "")
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "guard_unavailable", "Send-It Guard unreachable.")
		return
	}
	writeJSON(w, code, res)
}

func (s *Server) handleDeleteDomain(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "domains:manage")
	if !ok {
		return
	}
	if !s.domains.Delete(principal.WorkspaceID, r.PathValue("id")) {
		writeError(w, http.StatusNotFound, "not_found", "Domain not found.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

// --- Admin Domain Onboarding & Trust Ops Handlers ---
// Accepts either a real Admin Session Token (evaluated via Dynamic RBAC + Step-Up MFA)
// or a legacy scoped API key with `admin:domains` scope.

func (s *Server) authenticateDomainAdmin(w http.ResponseWriter, r *http.Request, rbacPerm string, requireStepUp bool) (string, bool) {
	hdr := r.Header.Get("Authorization")
	if strings.HasPrefix(strings.TrimPrefix(hdr, "Bearer "), "admtok_") {
		adm, _, ok := s.authenticateAdmin(w, r, rbacPerm, requireStepUp)
		if !ok {
			return "", false
		}
		return adm.Email, true
	}
	p, ok := s.authenticate(w, r, "admin:domains")
	if !ok {
		return "", false
	}
	return p.KeyPrefix, true
}

func (s *Server) handleAdminListDomains(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.authenticateDomainAdmin(w, r, "admin:domains:read", false); !ok {
		return
	}
	statusFilter := r.URL.Query().Get("status")
	list := s.domains.AdminList(statusFilter)
	stats := s.domains.AdminStats()
	writeJSON(w, http.StatusOK, map[string]any{
		"stats": stats,
		"count": len(list),
		"items": list,
	})
}

func (s *Server) handleAdminDomainStats(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.authenticateDomainAdmin(w, r, "admin:domains:read", false); !ok {
		return
	}
	writeJSON(w, http.StatusOK, s.domains.AdminStats())
}

func (s *Server) handleAdminOverrideDNS(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.authenticateDomainAdmin(w, r, "admin:domains:approve", true)
	if !ok {
		return
	}
	var req struct {
		Note string `json:"note"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if strings.TrimSpace(req.Note) == "" {
		req.Note = "Manual DNS verification override by platform admin"
	}

	dom, err := s.domains.AdminOverrideDNS(r.PathValue("id"), actor, req.Note)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	s.enterprise.AppendAudit(dom.WorkspaceID, actor, "admin.domain_dns_override", dom.DomainName, req.Note)
	s.enterprise.AppendAudit(platformAdminAuditScope, actor, "admin.domain_dns_override", dom.DomainName, req.Note)
	writeJSON(w, http.StatusOK, dom)
}

func (s *Server) handleAdminApproveDomain(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.authenticateDomainAdmin(w, r, "admin:domains:approve", false)
	if !ok {
		return
	}
	var req struct {
		AssignedPool     string `json:"assigned_pool"`
		ReviewNotes      string `json:"review_notes"`
		PromoteTrustToT1 bool   `json:"promote_trust_to_t1"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	dom, err := s.domains.AdminApprove(r.PathValue("id"), domains.AdminApproveRequest{
		AdminActor:   actor,
		AssignedPool: req.AssignedPool,
		ReviewNotes:  req.ReviewNotes,
	})
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}

	var promotedTrust any
	if req.PromoteTrustToT1 {
		tp := s.store.PromoteTrustTier(dom.WorkspaceID, "T0", "T1")
		promotedTrust = tp
	}

	s.enterprise.AppendAudit(dom.WorkspaceID, actor, "admin.domain_approved", dom.DomainName, "Pool="+dom.AssignedPool)
	s.enterprise.AppendAudit(platformAdminAuditScope, actor, "admin.domain_approved", dom.DomainName, "Workspace="+dom.WorkspaceID+" Pool="+dom.AssignedPool)
	s.webhooks.Emit(dom.WorkspaceID, "domain.approved", map[string]any{
		"domain_id":     dom.ID,
		"domain_name":   dom.DomainName,
		"assigned_pool": dom.AssignedPool,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"domain":         dom,
		"trust_promoted": promotedTrust,
	})
}

func (s *Server) handleAdminRejectDomain(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.authenticateDomainAdmin(w, r, "admin:domains:approve", false)
	if !ok {
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed JSON body.")
		return
	}
	dom, err := s.domains.AdminReject(r.PathValue("id"), actor, req.Reason)
	if err != nil {
		writeError(w, http.StatusBadRequest, "domain_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(dom.WorkspaceID, actor, "admin.domain_rejected", dom.DomainName, req.Reason)
	s.enterprise.AppendAudit(platformAdminAuditScope, actor, "admin.domain_rejected", dom.DomainName, req.Reason)
	s.webhooks.Emit(dom.WorkspaceID, "domain.rejected", map[string]any{
		"domain_id":   dom.ID,
		"domain_name": dom.DomainName,
		"reason":      dom.RejectionReason,
	})
	writeJSON(w, http.StatusOK, dom)
}

func (s *Server) handleAdminSuspendDomain(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.authenticateDomainAdmin(w, r, "admin:domains:suspend", true)
	if !ok {
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	dom, err := s.domains.AdminSuspend(r.PathValue("id"), actor, req.Reason)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	s.enterprise.AppendAudit(dom.WorkspaceID, actor, "admin.domain_suspended", dom.DomainName, dom.RejectionReason)
	s.enterprise.AppendAudit(platformAdminAuditScope, actor, "admin.domain_suspended", dom.DomainName, dom.RejectionReason)
	s.webhooks.Emit(dom.WorkspaceID, "domain.suspended", map[string]any{
		"domain_id":   dom.ID,
		"domain_name": dom.DomainName,
		"reason":      dom.RejectionReason,
	})
	writeJSON(w, http.StatusOK, dom)
}

func extractSenderDomain(fromHeader string) string {
	trimmed := strings.TrimSpace(fromHeader)
	if addr, err := mail.ParseAddress(trimmed); err == nil {
		trimmed = addr.Address
	}
	parts := strings.Split(trimmed, "@")
	if len(parts) != 2 {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(parts[1]))
}
