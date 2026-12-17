package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/send-it/sendit-core/internal/opsguard"
)

func (s *Server) registerAdminWave2Routes(mux *http.ServeMux) {
	// 1. Maker-Checker (Four-Eyes Approval Queue)
	mux.HandleFunc("GET /v1/admin/approvals", s.handleAdminListApprovals)
	mux.HandleFunc("POST /v1/admin/approvals", s.handleAdminCreateApproval)
	mux.HandleFunc("POST /v1/admin/approvals/{id}/approve", s.handleAdminApproveRequest)
	mux.HandleFunc("POST /v1/admin/approvals/{id}/reject", s.handleAdminRejectRequest)

	// 2. Emergency Kill Switches, Feature Flags & Per-Tenant Quota Overrides
	mux.HandleFunc("GET /v1/admin/killswitches", s.handleAdminListKillSwitchesAndFlags)
	mux.HandleFunc("PUT /v1/admin/killswitches/{key}", s.handleAdminToggleKillSwitch)
	mux.HandleFunc("POST /v1/admin/flags", s.handleAdminUpsertFlag)
	mux.HandleFunc("GET /v1/admin/flags/evaluate", s.handleAdminEvaluateFlag)
	mux.HandleFunc("POST /v1/admin/quotas", s.handleAdminSetQuotaOverride)
	mux.HandleFunc("DELETE /v1/admin/quotas/{workspace_id}", s.handleAdminDeleteQuotaOverride)

	// 3. Send-It Guard Policy Studio & Global Suppression Registry
	mux.HandleFunc("GET /v1/admin/guard-studio", s.handleAdminGuardStudioOverview)
	mux.HandleFunc("PUT /v1/admin/guard-studio/thresholds", s.handleAdminUpdateGuardThresholds)
	mux.HandleFunc("POST /v1/admin/guard-studio/rules", s.handleAdminCreateGuardRule)
	mux.HandleFunc("PUT /v1/admin/guard-studio/rules/{id}", s.handleAdminUpdateGuardRule)
	mux.HandleFunc("DELETE /v1/admin/guard-studio/rules/{id}", s.handleAdminDeleteGuardRule)
	mux.HandleFunc("POST /v1/admin/suppressions", s.handleAdminAddGlobalSuppression)
	mux.HandleFunc("DELETE /v1/admin/suppressions", s.handleAdminDelistGlobalSuppression)
}

// --- 1. Maker-Checker (Four-Eyes Approval Queue) ---

func (s *Server) handleAdminListApprovals(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:approvals:read", false); !ok {
		return
	}
	status := r.URL.Query().Get("status")
	items := s.opsGuard.ListApprovals(status)
	writeJSON(w, http.StatusOK, map[string]any{
		"pending_count": s.opsGuard.PendingApprovalCount(),
		"count":         len(items),
		"items":         items,
	})
}

func (s *Server) handleAdminCreateApproval(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:approvals:read", true)
	if !ok {
		return
	}
	var req struct {
		ActionType     string         `json:"action_type"`
		TargetResource string         `json:"target_resource"`
		Summary        string         `json:"summary"`
		TicketRef      string         `json:"ticket_ref"`
		Reason         string         `json:"reason"`
		BeforeSnapshot map[string]any `json:"before_snapshot"`
		AfterPayload   map[string]any `json:"after_payload"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed approval request JSON.")
		return
	}
	created, err := s.opsGuard.CreateApproval(opsguard.ApprovalRequest{
		ActionType:     req.ActionType,
		TargetResource: req.TargetResource,
		Summary:        req.Summary,
		TicketRef:      req.TicketRef,
		Reason:         req.Reason,
		BeforeSnapshot: req.BeforeSnapshot,
		AfterPayload:   req.AfterPayload,
		MakerEmail:     admin.Email,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, "approval_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.approval.created", created.ID,
		"Action="+created.ActionType+" Target="+created.TargetResource+" Ticket="+created.TicketRef)
	writeJSON(w, http.StatusAccepted, created)
}

func (s *Server) handleAdminApproveRequest(w http.ResponseWriter, r *http.Request) {
	checker, _, ok := s.authenticateAdmin(w, r, "admin:approvals:approve", true)
	if !ok {
		return
	}
	id := r.PathValue("id")
	var req struct {
		Note string `json:"note"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	approved, err := s.opsGuard.Approve(id, checker.Email, req.Note)
	if err != nil {
		if strings.Contains(err.Error(), "self_approval_forbidden") {
			s.enterprise.AppendAudit(platformAdminAuditScope, checker.Email, "admin.approval.self_approval_blocked", id, err.Error())
			writeError(w, http.StatusForbidden, "self_approval_forbidden", err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, "approval_error", err.Error())
		return
	}

	// Atomically execute the queued high-blast-radius mutation upon verified Four-Eyes sign-off
	execResult := s.executeApprovedMutation(approved, checker.Email)
	s.enterprise.AppendAudit(platformAdminAuditScope, checker.Email, "admin.approval.executed", approved.ID,
		"Maker="+approved.MakerEmail+" Action="+approved.ActionType+" Target="+approved.TargetResource+" Result="+execResult)

	writeJSON(w, http.StatusOK, map[string]any{
		"approval":         approved,
		"execution_result": execResult,
	})
}

func (s *Server) executeApprovedMutation(a opsguard.ApprovalRequest, checkerEmail string) string {
	switch a.ActionType {
	case "killswitch.toggle":
		active, _ := a.AfterPayload["active"].(bool)
		var domains []string
		if raw, ok := a.AfterPayload["target_domains"].([]any); ok {
			for _, v := range raw {
				if str, ok := v.(string); ok {
					domains = append(domains, str)
				}
			}
		}
		actor := a.MakerEmail + " + " + checkerEmail
		if _, err := s.opsGuard.SetKillSwitch(a.TargetResource, active, domains, a.Reason, a.TicketRef, actor); err != nil {
			return "error: " + err.Error()
		}
		return "killswitch=" + a.TargetResource + " active=" + strconv.FormatBool(active)

	case "guard_rule.enforce":
		mode, _ := a.AfterPayload["mode"].(string)
		if mode == "" {
			mode = "enforce"
		}
		if _, err := s.opsGuard.UpdateGuardRuleMode(a.TargetResource, mode, nil); err != nil {
			return "error: " + err.Error()
		}
		return "rule=" + a.TargetResource + " mode=" + mode

	case "workspace.unfreeze":
		s.store.UnfreezeWorkspace(a.TargetResource, "T1")
		return "workspace=" + a.TargetResource + " unfrozen"

	case "billing.override":
		plan, _ := a.AfterPayload["plan_code"].(string)
		curr, _ := a.AfterPayload["currency"].(string)
		gw, _ := a.AfterPayload["gateway"].(string)
		if plan != "" {
			_, _ = s.billing.SetSubscription(a.TargetResource, plan, curr, gw)
		}
		return "billing_override_applied:" + a.TargetResource

	default:
		return "recorded_governance_approval"
	}
}

func (s *Server) handleAdminRejectRequest(w http.ResponseWriter, r *http.Request) {
	checker, _, ok := s.authenticateAdmin(w, r, "admin:approvals:approve", false)
	if !ok {
		return
	}
	id := r.PathValue("id")
	var req struct {
		Note string `json:"note"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	rejected, err := s.opsGuard.Reject(id, checker.Email, req.Note)
	if err != nil {
		writeError(w, http.StatusBadRequest, "approval_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, checker.Email, "admin.approval.rejected", rejected.ID, "Note="+rejected.CheckerNote)
	writeJSON(w, http.StatusOK, rejected)
}

// --- 2. Emergency Kill Switches, Feature Flags & Per-Tenant Quotas ---

func (s *Server) handleAdminListKillSwitchesAndFlags(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:killswitch:read", false); !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"active_killswitches": s.opsGuard.ActiveKillSwitchCount(),
		"killswitches":        s.opsGuard.ListKillSwitches(),
		"feature_flags":       s.opsGuard.ListFlags(),
		"quota_overrides":     s.opsGuard.ListQuotaOverrides(),
	})
}

func (s *Server) handleAdminToggleKillSwitch(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:killswitch:execute", true)
	if !ok {
		return
	}
	key := r.PathValue("key")
	existing, found := s.opsGuard.GetKillSwitch(key)
	if !found {
		writeError(w, http.StatusNotFound, "killswitch_not_found", "Unknown kill switch: "+key)
		return
	}
	var req struct {
		Active        bool     `json:"active"`
		TargetDomains []string `json:"target_domains"`
		Reason        string   `json:"reason"`
		TicketRef     string   `json:"ticket_ref"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed kill switch payload.")
		return
	}
	if strings.TrimSpace(req.Reason) == "" {
		writeError(w, http.StatusBadRequest, "reason_required", "Operational reason is required to change a kill switch.")
		return
	}

	// Activating a global Four-Eyes Kill Switch routes through the Maker-Checker Approval Queue (202 Accepted)
	if existing.RequireFourEyes && req.Active && !existing.Active {
		apr, err := s.opsGuard.CreateApproval(opsguard.ApprovalRequest{
			ActionType:     "killswitch.toggle",
			TargetResource: existing.Key,
			Summary:        "Activate Four-Eyes Kill Switch: " + existing.Name,
			TicketRef:      req.TicketRef,
			Reason:         req.Reason,
			BeforeSnapshot: map[string]any{"active": existing.Active, "target_domains": existing.TargetDomains},
			AfterPayload:   map[string]any{"active": true, "target_domains": req.TargetDomains},
			MakerEmail:     admin.Email,
		})
		if err != nil {
			writeError(w, http.StatusBadRequest, "approval_error", err.Error())
			return
		}
		s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.killswitch.queued_four_eyes", existing.Key, "ApprovalID="+apr.ID+" Ticket="+req.TicketRef)
		writeJSON(w, http.StatusAccepted, map[string]any{
			"status":   "pending_four_eyes_approval",
			"message":  "Global kill switch requires a second authorized admin (Checker != Maker) to approve.",
			"approval": apr,
		})
		return
	}

	updated, err := s.opsGuard.SetKillSwitch(key, req.Active, req.TargetDomains, req.Reason, req.TicketRef, admin.Email)
	if err != nil {
		writeError(w, http.StatusBadRequest, "killswitch_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.killswitch.updated", updated.Key,
		"Active="+strconv.FormatBool(updated.Active)+" Reason="+updated.Reason)
	writeJSON(w, http.StatusOK, map[string]any{
		"status":     "executed",
		"killswitch": updated,
	})
}

func (s *Server) handleAdminUpsertFlag(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:killswitch:execute", true)
	if !ok {
		return
	}
	var req opsguard.FeatureFlag
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed feature flag payload.")
		return
	}
	saved, err := s.opsGuard.UpsertFlag(req, admin.Email)
	if err != nil {
		writeError(w, http.StatusBadRequest, "flag_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.flag.upserted", saved.Key,
		"Enabled="+strconv.FormatBool(saved.Enabled)+" Ticket="+saved.TicketRef)
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleAdminEvaluateFlag(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:killswitch:read", false); !ok {
		return
	}
	key := r.URL.Query().Get("key")
	wsID := r.URL.Query().Get("workspace_id")
	tier := r.URL.Query().Get("trust_tier")
	plan := r.URL.Query().Get("plan_code")
	if wsID != "" && (tier == "" || plan == "") {
		if tier == "" {
			tier = s.store.GetTrustProfile(wsID, "T1").TrustTier
		}
		if plan == "" {
			plan = s.billing.GetSubscription(wsID).PlanCode
		}
	}
	enabled, reason := s.opsGuard.EvaluateFlag(key, wsID, tier, plan)
	writeJSON(w, http.StatusOK, map[string]any{
		"key":          key,
		"workspace_id": wsID,
		"trust_tier":   tier,
		"plan_code":    plan,
		"enabled":      enabled,
		"reason":       reason,
	})
}

func (s *Server) handleAdminSetQuotaOverride(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:killswitch:execute", true)
	if !ok {
		return
	}
	var req struct {
		WorkspaceID    string `json:"workspace_id"`
		DailySendCap   int    `json:"daily_send_cap"`
		BurstPerSecond int    `json:"burst_per_second"`
		MaxBatchSize   int    `json:"max_batch_size"`
		TicketRef      string `json:"ticket_ref"`
		Reason         string `json:"reason"`
		TTLHours       int    `json:"ttl_hours"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed quota override payload.")
		return
	}
	if req.TTLHours <= 0 {
		req.TTLHours = 168 // 7 days default
	}
	saved, err := s.opsGuard.SetQuotaOverride(opsguard.QuotaOverride{
		WorkspaceID:    req.WorkspaceID,
		DailySendCap:   req.DailySendCap,
		BurstPerSecond: req.BurstPerSecond,
		MaxBatchSize:   req.MaxBatchSize,
		TicketRef:      req.TicketRef,
		Reason:         req.Reason,
		ExpiresAt:      time.Now().UTC().Add(time.Duration(req.TTLHours) * time.Hour),
	}, admin.Email)
	if err != nil {
		writeError(w, http.StatusBadRequest, "quota_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.quota.override_set", saved.WorkspaceID,
		"DailyCap="+strconv.Itoa(saved.DailySendCap)+" Ticket="+saved.TicketRef)
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleAdminDeleteQuotaOverride(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:killswitch:execute", true)
	if !ok {
		return
	}
	wsID := r.PathValue("workspace_id")
	if !s.opsGuard.DeleteQuotaOverride(wsID) {
		writeError(w, http.StatusNotFound, "quota_not_found", "No active quota override for workspace.")
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.quota.override_removed", wsID, "Reverted to plan default")
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "workspace_id": wsID})
}

// --- 3. Send-It Guard Policy Studio & Global Suppression Registry ---

func (s *Server) handleAdminGuardStudioOverview(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:guard_rules:read", false); !ok {
		return
	}
	q := r.URL.Query().Get("suppression_q")
	suppressions := s.store.ListAllSuppressions(q)
	if len(suppressions) > 100 {
		suppressions = suppressions[:100]
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"thresholds":   s.opsGuard.GetThresholds(),
		"rules":        s.opsGuard.ListGuardRules(),
		"shadow_hits":  s.opsGuard.ListShadowHits(40),
		"suppressions": suppressions,
	})
}

func (s *Server) handleAdminUpdateGuardThresholds(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:guard_rules:manage", true)
	if !ok {
		return
	}
	var req opsguard.GuardThresholds
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed thresholds JSON.")
		return
	}
	updated, err := s.opsGuard.UpdateThresholds(req, admin.Email)
	if err != nil {
		writeError(w, http.StatusBadRequest, "threshold_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.guard.thresholds_updated", "global_thresholds",
		"QuarantineSpam="+strconv.FormatFloat(updated.QuarantineSpamScore, 'f', 1, 64)+" BlockSpam="+strconv.FormatFloat(updated.BlockSpamScore, 'f', 1, 64))
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleAdminCreateGuardRule(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:guard_rules:manage", true)
	if !ok {
		return
	}
	var req opsguard.GuardRule
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed guard rule payload.")
		return
	}
	req.CreatedBy = admin.Email
	created, err := s.opsGuard.CreateGuardRule(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "guard_rule_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.guard.rule_created", created.ID,
		"Name="+created.Name+" Mode="+created.Mode+" Action="+created.Action)
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleAdminUpdateGuardRule(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:guard_rules:manage", true)
	if !ok {
		return
	}
	id := r.PathValue("id")
	var req struct {
		Mode    string `json:"mode"`
		Enabled *bool  `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed rule update JSON.")
		return
	}
	updated, err := s.opsGuard.UpdateGuardRuleMode(id, req.Mode, req.Enabled)
	if err != nil {
		writeError(w, http.StatusBadRequest, "guard_rule_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.guard.rule_updated", updated.ID,
		"Mode="+updated.Mode+" Enabled="+strconv.FormatBool(updated.Enabled))
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleAdminDeleteGuardRule(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:guard_rules:manage", true)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !s.opsGuard.DeleteGuardRule(id) {
		writeError(w, http.StatusNotFound, "not_found", "Guard rule not found.")
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.guard.rule_deleted", id, "Removed from live Guard Studio")
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}

func (s *Server) handleAdminAddGlobalSuppression(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:guard_rules:manage", false)
	if !ok {
		return
	}
	var req struct {
		WorkspaceID string `json:"workspace_id"`
		Email       string `json:"email"`
		Reason      string `json:"reason"` // hard_bounce | spam_complaint | spam_trap | manual
		RFCStatus   string `json:"rfc_status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Email) == "" {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Fields 'email' and 'reason' are required.")
		return
	}
	wsID := strings.TrimSpace(req.WorkspaceID)
	if wsID == "" {
		wsID = "ws_demo_01"
	}
	entry := s.store.AddSuppression(wsID, req.Email, req.Reason, req.RFCStatus)
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.suppression.added", entry.Email,
		"Workspace="+wsID+" Reason="+entry.Reason)
	writeJSON(w, http.StatusCreated, entry)
}

func (s *Server) handleAdminDelistGlobalSuppression(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:guard_rules:manage", true)
	if !ok {
		return
	}
	var req struct {
		WorkspaceID string `json:"workspace_id"`
		Email       string `json:"email"`
		Reason      string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Email) == "" || strings.TrimSpace(req.WorkspaceID) == "" {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Fields 'workspace_id', 'email', and 'reason' are required.")
		return
	}
	if strings.TrimSpace(req.Reason) == "" {
		writeError(w, http.StatusBadRequest, "reason_required", "Audit justification reason is required to delist a suppressed recipient.")
		return
	}
	existing, found := s.store.GetSuppression(req.WorkspaceID, req.Email)
	if !found {
		writeError(w, http.StatusNotFound, "not_found", "Suppression entry not found.")
		return
	}
	// Safety Invariant: NEVER permit delisting verified spam trap addresses
	if strings.EqualFold(existing.Reason, "spam_trap") {
		s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.suppression.delist_blocked_spam_trap", existing.Email, "Workspace="+req.WorkspaceID)
		writeError(w, http.StatusForbidden, "spam_trap_protected", "Verified spam_trap addresses are permanently protected and cannot be delisted.")
		return
	}
	s.store.RemoveSuppression(req.WorkspaceID, req.Email)
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.suppression.delisted", existing.Email,
		"Workspace="+req.WorkspaceID+" PrevReason="+existing.Reason+" Justification="+req.Reason)
	writeJSON(w, http.StatusOK, map[string]any{"delisted": true, "email": existing.Email, "workspace_id": req.WorkspaceID})
}
