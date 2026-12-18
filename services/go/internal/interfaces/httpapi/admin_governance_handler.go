package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/send-it/sendit-core/internal/application/dto"
	"github.com/send-it/sendit-core/internal/modules/governance"
)

func requiredPermissionForApprovalAction(actionType string) string {
	switch strings.TrimSpace(actionType) {
	case "killswitch.toggle":
		return "admin:killswitch:execute"
	case "guard_rule.enforce":
		return "admin:guard_rules:manage"
	case "suppression.delist":
		return "admin:guard_rules:manage"
	case "workspace.unfreeze":
		return "admin:guard:unfreeze"
	case "billing.override":
		return "admin:billing:manage"
	case "rbac.elevate":
		return "admin:rbac:manage"
	default:
		return ""
	}
}

func (s *Server) registerAdminGovernanceRoutes(mux *http.ServeMux) {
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
	mux.HandleFunc("POST /v1/admin/suppressions/delist", s.handleAdminDelistGlobalSuppression)
}

func (s *Server) handleAdminListApprovals(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:approvals:read", false); !ok {
		return
	}
	status := r.URL.Query().Get("status")
	items := s.governance.ListApprovals(status)
	writeJSON(w, http.StatusOK, map[string]any{
		"pending_count": s.governance.PendingApprovalCount(),
		"count":         len(items),
		"items":         items,
	})
}

func (s *Server) handleAdminCreateApproval(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:approvals:read", true)
	if !ok {
		return
	}
	var req dto.CreateApprovalRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed approval request JSON.")
		return
	}
	targetPerm := requiredPermissionForApprovalAction(req.ActionType)
	if targetPerm == "" {
		writeError(w, http.StatusBadRequest, "invalid_action_type", "Unsupported Four-Eyes action_type: "+req.ActionType)
		return
	}
	if !s.rbac.Check(admin.RoleIDs, admin.DenyPermissions, targetPerm) {
		writeError(w, http.StatusForbidden, "rbac_permission_denied", "Maker lacks required target permission: "+targetPerm)
		return
	}
	created, err := s.governance.CreateApproval(governance.ApprovalRequest{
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
	var req dto.ApprovalDecisionNoteRequest
	_ = decodeJSON(r, &req)

	// Verify Checker also holds the target mutation permission before approving & executing.
	if pending, exists := s.governance.GetApproval(id); exists {
		if targetPerm := requiredPermissionForApprovalAction(pending.ActionType); targetPerm != "" {
			if !s.rbac.Check(checker.RoleIDs, checker.DenyPermissions, targetPerm) {
				writeError(w, http.StatusForbidden, "rbac_permission_denied", "Checker lacks required target permission: "+targetPerm)
				return
			}
		}
	}

	approved, err := s.governance.Approve(id, checker.Email, req.Note)
	if err != nil {
		if strings.Contains(err.Error(), "self_approval_forbidden") {
			s.enterprise.AppendAudit(platformAdminAuditScope, checker.Email, "admin.approval.self_approval_blocked", id, err.Error())
			writeError(w, http.StatusForbidden, "self_approval_forbidden", err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, "approval_error", err.Error())
		return
	}

	execResult := s.executeApprovedMutation(r.Context(), approved, checker.Email)
	s.enterprise.AppendAudit(platformAdminAuditScope, checker.Email, "admin.approval.executed", approved.ID,
		"Maker="+approved.MakerEmail+" Action="+approved.ActionType+" Target="+approved.TargetResource+" Result="+execResult)

	writeJSON(w, http.StatusOK, map[string]any{
		"approval":         approved,
		"execution_result": execResult,
	})
}

func extractStringSlice(v any) []string {
	switch raw := v.(type) {
	case []string:
		return append([]string(nil), raw...)
	case []any:
		out := make([]string, 0, len(raw))
		for _, item := range raw {
			if str, ok := item.(string); ok && strings.TrimSpace(str) != "" {
				out = append(out, strings.TrimSpace(str))
			}
		}
		return out
	default:
		return nil
	}
}

func (s *Server) executeApprovedMutation(ctx context.Context, a governance.ApprovalRequest, checkerEmail string) string {
	switch a.ActionType {
	case "killswitch.toggle":
		active, _ := a.AfterPayload["active"].(bool)
		domains := extractStringSlice(a.AfterPayload["target_domains"])
		actor := a.MakerEmail + " + " + checkerEmail
		if _, err := s.governance.SetKillSwitch(a.TargetResource, active, domains, a.Reason, a.TicketRef, actor); err != nil {
			return "error: " + err.Error()
		}
		return "killswitch=" + a.TargetResource + " active=" + strconv.FormatBool(active)

	case "guard_rule.enforce":
		mode, _ := a.AfterPayload["mode"].(string)
		if mode == "" {
			mode = "enforce"
		}
		if _, err := s.governance.UpdateGuardRuleMode(a.TargetResource, mode, nil); err != nil {
			return "error: " + err.Error()
		}
		return "rule=" + a.TargetResource + " mode=" + mode

	case "workspace.unfreeze":
		s.messages.UnfreezeWorkspace(a.TargetResource, "T1")
		return "workspace=" + a.TargetResource + " unfrozen"

	case "billing.override":
		plan, _ := a.AfterPayload["plan_code"].(string)
		curr, _ := a.AfterPayload["currency"].(string)
		gw, _ := a.AfterPayload["gateway"].(string)
		if plan != "" {
			_, _ = s.billing.AdminSetSubscription(a.TargetResource, plan, curr, gw)
		}
		return "billing_override_applied:" + a.TargetResource

	case "suppression.delist":
		wsID := strings.TrimSpace(asString(a.AfterPayload["workspace_id"]))
		email := strings.TrimSpace(asString(a.AfterPayload["email"]))
		if email == "" {
			email = a.TargetResource
		}
		existing, found := s.messages.GetSuppression(wsID, email)
		if !found {
			return "error: suppression entry not found"
		}
		if strings.EqualFold(existing.Reason, "spam_trap") {
			return "error: spam_trap_protected"
		}
		s.messages.RemoveSuppression(wsID, email)
		_ = s.guard.RemoveSuppression(ctx, wsID, email)
		return "suppression_delisted:" + wsID + ":" + email

	case "rbac.elevate":
		roles := extractStringSlice(a.AfterPayload["role_ids"])
		if len(roles) == 0 {
			return "error: role_ids required"
		}
		if _, err := s.adminAuth.UpdateAdminAccess(a.TargetResource, roles, nil, nil); err != nil {
			return "error: " + err.Error()
		}
		return "rbac_elevated:" + a.TargetResource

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
	var req dto.ApprovalDecisionNoteRequest
	_ = decodeJSON(r, &req)
	rejected, err := s.governance.Reject(id, checker.Email, req.Note)
	if err != nil {
		writeError(w, http.StatusBadRequest, "approval_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, checker.Email, "admin.approval.rejected", rejected.ID, "Note="+rejected.CheckerNote)
	writeJSON(w, http.StatusOK, rejected)
}

func (s *Server) handleAdminListKillSwitchesAndFlags(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:killswitch:read", false); !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"active_killswitches": s.governance.ActiveKillSwitchCount(),
		"killswitches":        s.governance.ListKillSwitches(),
		"feature_flags":       s.governance.ListFlags(),
		"quota_overrides":     s.governance.ListQuotaOverrides(),
	})
}

func (s *Server) handleAdminToggleKillSwitch(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:killswitch:execute", true)
	if !ok {
		return
	}
	key := r.PathValue("key")
	existing, found := s.governance.GetKillSwitch(key)
	if !found {
		writeError(w, http.StatusNotFound, "killswitch_not_found", "Unknown kill switch: "+key)
		return
	}
	var req dto.ToggleKillSwitchRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed kill switch payload.")
		return
	}
	if strings.TrimSpace(req.Reason) == "" {
		writeError(w, http.StatusBadRequest, "reason_required", "Operational reason is required to change a kill switch.")
		return
	}

	if existing.RequireFourEyes && req.Active && !existing.Active {
		apr, err := s.governance.CreateApproval(governance.ApprovalRequest{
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

	updated, err := s.governance.SetKillSwitch(key, req.Active, req.TargetDomains, req.Reason, req.TicketRef, admin.Email)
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
	var req governance.FeatureFlag
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed feature flag payload.")
		return
	}
	saved, err := s.governance.UpsertFlag(req, admin.Email)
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
			tier = s.messages.GetTrustProfile(wsID, "T1").TrustTier
		}
		if plan == "" {
			plan = s.billing.GetSubscription(wsID).PlanCode
		}
	}
	enabled, reason := s.governance.EvaluateFlag(key, wsID, tier, plan)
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
	var req dto.SetQuotaOverrideRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed quota override payload.")
		return
	}
	if req.TTLHours <= 0 {
		req.TTLHours = 168
	}
	saved, err := s.governance.SetQuotaOverride(governance.QuotaOverride{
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
	if !s.governance.DeleteQuotaOverride(wsID) {
		writeError(w, http.StatusNotFound, "quota_not_found", "No active quota override for workspace.")
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.quota.override_removed", wsID, "Reverted to plan default")
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "workspace_id": wsID})
}

func (s *Server) handleAdminGuardStudioOverview(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:guard_rules:read", false); !ok {
		return
	}
	q := r.URL.Query().Get("suppression_q")
	suppressions := s.messages.ListAllSuppressions(q)
	if len(suppressions) > 100 {
		suppressions = suppressions[:100]
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"thresholds":   s.governance.GetThresholds(),
		"rules":        s.governance.ListGuardRules(),
		"shadow_hits":  s.governance.ListShadowHits(40),
		"suppressions": suppressions,
	})
}

func (s *Server) handleAdminUpdateGuardThresholds(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:guard_rules:manage", true)
	if !ok {
		return
	}
	var req governance.GuardThresholds
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed thresholds JSON.")
		return
	}
	updated, err := s.governance.UpdateThresholds(req, admin.Email)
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
	var req governance.GuardRule
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed guard rule payload.")
		return
	}
	req.CreatedBy = admin.Email
	created, err := s.governance.CreateGuardRule(req)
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
	var req dto.UpdateGuardRuleModeRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed rule update JSON.")
		return
	}
	updated, err := s.governance.UpdateGuardRuleMode(id, req.Mode, req.Enabled)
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
	if !s.governance.DeleteGuardRule(id) {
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
	var req dto.AdminAddGlobalSuppressionRequest
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Email) == "" {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Fields 'email' and 'reason' are required.")
		return
	}
	wsID := strings.TrimSpace(req.WorkspaceID)
	if wsID == "" {
		wsID = "ws_demo_01"
	}
	entry := s.messages.AddSuppression(wsID, req.Email, req.Reason, req.RFCStatus)
	_ = s.guard.AddSuppression(r.Context(), wsID, entry.Email, entry.Reason)
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.suppression.added", entry.Email,
		"Workspace="+wsID+" Reason="+entry.Reason)
	writeJSON(w, http.StatusCreated, entry)
}

func (s *Server) handleAdminDelistGlobalSuppression(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:guard_rules:manage", true)
	if !ok {
		return
	}
	var req dto.AdminDelistGlobalSuppressionRequest
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Email) == "" || strings.TrimSpace(req.WorkspaceID) == "" {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Fields 'workspace_id', 'email', and 'reason' are required.")
		return
	}
	if strings.TrimSpace(req.Reason) == "" {
		writeError(w, http.StatusBadRequest, "reason_required", "Audit justification reason is required to delist a suppressed recipient.")
		return
	}
	existing, found := s.messages.GetSuppression(req.WorkspaceID, req.Email)
	if !found {
		writeError(w, http.StatusNotFound, "not_found", "Suppression entry not found.")
		return
	}
	if strings.EqualFold(existing.Reason, "spam_trap") {
		s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.suppression.delist_blocked_spam_trap", existing.Email, "Workspace="+req.WorkspaceID)
		writeError(w, http.StatusForbidden, "spam_trap_protected", "Verified spam_trap addresses are permanently protected and cannot be delisted.")
		return
	}
	s.messages.RemoveSuppression(req.WorkspaceID, req.Email)
	_ = s.guard.RemoveSuppression(r.Context(), req.WorkspaceID, existing.Email)
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.suppression.delisted", existing.Email,
		"Workspace="+req.WorkspaceID+" PrevReason="+existing.Reason+" Justification="+req.Reason)
	writeJSON(w, http.StatusOK, map[string]any{"delisted": true, "email": existing.Email, "workspace_id": req.WorkspaceID})
}
