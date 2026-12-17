package main

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/send-it/sendit-core/internal/adminsec"
	"github.com/send-it/sendit-core/internal/rbac"
)

const platformAdminAuditScope = "_platform_admin"

func (s *Server) registerAdminPanelRoutes(mux *http.ServeMux) {
	// Admin Authentication, RFC 6238 TOTP & Step-Up MFA
	mux.HandleFunc("POST /v1/admin/auth/login", s.handleAdminLogin)
	mux.HandleFunc("GET /v1/admin/auth/dev-totp", s.handleAdminDevTOTP)
	mux.HandleFunc("POST /v1/admin/auth/step-up", s.handleAdminStepUpMFA)
	mux.HandleFunc("POST /v1/admin/auth/logout", s.handleAdminLogout)

	// Server-Driven Navigation (SDUI) & Executive Ops Overview
	mux.HandleFunc("GET /v1/admin/me/navigation", s.handleAdminMyNavigation)
	mux.HandleFunc("GET /v1/admin/overview", s.handleAdminOverview)

	// Real Dynamic RBAC: Permissions Catalog, Roles CRUD, Admin Users CRUD
	mux.HandleFunc("GET /v1/admin/rbac/permissions", s.handleAdminListPermissions)
	mux.HandleFunc("GET /v1/admin/rbac/roles", s.handleAdminListRoles)
	mux.HandleFunc("POST /v1/admin/rbac/roles", s.handleAdminCreateRole)
	mux.HandleFunc("PUT /v1/admin/rbac/roles/{id}", s.handleAdminUpdateRole)
	mux.HandleFunc("DELETE /v1/admin/rbac/roles/{id}", s.handleAdminDeleteRole)
	mux.HandleFunc("GET /v1/admin/rbac/users", s.handleAdminListUsers)
	mux.HandleFunc("POST /v1/admin/rbac/users", s.handleAdminCreateUser)
	mux.HandleFunc("PUT /v1/admin/rbac/users/{id}", s.handleAdminUpdateUser)

	// Server-Driven Dynamic Menu CRUD
	mux.HandleFunc("GET /v1/admin/menus", s.handleAdminListAllMenus)
	mux.HandleFunc("POST /v1/admin/menus", s.handleAdminUpsertMenu)
	mux.HandleFunc("PUT /v1/admin/menus/{id}", s.handleAdminUpsertMenu)
	mux.HandleFunc("DELETE /v1/admin/menus/{id}", s.handleAdminDeleteMenu)

	// Admin Security Center: Sessions, Global IP CIDR Policy, JIT Tenant Impersonation, Audit Chain
	mux.HandleFunc("GET /v1/admin/security/sessions", s.handleAdminListSessions)
	mux.HandleFunc("DELETE /v1/admin/security/sessions/{id}", s.handleAdminRevokeSession)
	mux.HandleFunc("GET /v1/admin/security/policy", s.handleAdminGetSecurityPolicy)
	mux.HandleFunc("PUT /v1/admin/security/policy", s.handleAdminUpdateSecurityPolicy)
	mux.HandleFunc("POST /v1/admin/tenants/{workspace_id}/impersonate", s.handleAdminImpersonateTenant)
	mux.HandleFunc("GET /v1/admin/tenants/impersonations", s.handleAdminListImpersonations)
	mux.HandleFunc("GET /v1/admin/audit-logs", s.handleAdminAuditLogs)
	mux.HandleFunc("GET /v1/admin/audit-logs/verify", s.handleAdminVerifyAuditLogs)

	// Wave 1 Operational Panels (Abuse Desk, MTA Fleet, Billing/e-Faktur, Tenant 360°, Message Trace & Webhook DLQ)
	s.registerAdminWave1Routes(mux)

	// Wave 2 Safety Guardrails (Maker-Checker Four-Eyes Approvals, Kill Switches, Feature Flags/Quotas, Guard Policy Studio)
	s.registerAdminWave2Routes(mux)

	// Wave 3 Tier-1 Scale & Regional Compliance (KYC Vetting, KumoMTA Queues/Postmaster/SNDS, UU PDP/DSAR/Legal Hold, Status, Passkeys)
	s.registerAdminWave3Routes(mux)
}

// authenticateAdmin enforces signed revocable session, global admin IP allowlist,
// Dynamic RBAC (Explicit Deny > Allow > Default Deny), and optional fresh Step-Up MFA.
func (s *Server) authenticateAdmin(w http.ResponseWriter, r *http.Request, requiredPerm string, requireStepUp bool) (adminsec.AdminUser, adminsec.Session, bool) {
	user, sess, err := s.adminSec.ValidateSession(r.Header.Get("Authorization"), r.RemoteAddr)
	if err != nil {
		if strings.Contains(err.Error(), "admin_ip_blocked") {
			writeError(w, http.StatusForbidden, "admin_ip_blocked", "Source IP is not permitted by Admin IP CIDR allowlist.")
			return adminsec.AdminUser{}, adminsec.Session{}, false
		}
		writeError(w, http.StatusUnauthorized, "admin_unauthorized", err.Error())
		return adminsec.AdminUser{}, adminsec.Session{}, false
	}

	if requiredPerm != "" && !s.rbac.Check(user.RoleIDs, user.DenyPermissions, requiredPerm) {
		s.enterprise.AppendAudit(platformAdminAuditScope, user.Email, "rbac.denied", requiredPerm, "Dynamic RBAC denied access")
		writeError(w, http.StatusForbidden, "rbac_permission_denied", "Missing required RBAC permission (or blocked by Explicit Deny): "+requiredPerm)
		return adminsec.AdminUser{}, adminsec.Session{}, false
	}

	if requireStepUp && !s.adminSec.IsStepUpFresh(sess) {
		w.Header().Set("X-Auth-Required-Action", "STEP_UP_MFA")
		writeError(w, http.StatusForbidden, "step_up_mfa_required", "Fresh TOTP Step-Up MFA verification is required for this sensitive operation.")
		return adminsec.AdminUser{}, adminsec.Session{}, false
	}

	return user, sess, true
}

func (s *Server) liveAdminBadges() map[string]int {
	domStats := s.domains.AdminStats()
	activeSess := 0
	for _, sess := range s.adminSec.ListSessions() {
		if !sess.Revoked {
			activeSess++
		}
	}
	pendingQuarantine := len(s.store.ListAllQuarantine("pending_review"))
	degradedIPs := 0
	for _, ip := range s.ipPools.ListAll() {
		if ip.Status == "blacklisted" || ip.Status == "draining" {
			degradedIPs++
		}
	}
	failedWebhooks := len(s.webhooks.ListAllDeliveries("failed", "", 200))
	return map[string]int{
		"domains":      domStats.PendingAdminReview,
		"kyc":          s.tier1.PendingKYCCount(),
		"abuse":        pendingQuarantine,
		"guard_studio": s.opsGuard.TotalShadowHits(),
		"mta":          degradedIPs,
		"killswitches": s.opsGuard.ActiveKillSwitchCount(),
		"approvals":    s.opsGuard.PendingApprovalCount(),
		"trace":        failedWebhooks,
		"privacy":      s.tier1.ActiveBreachCount() + len(s.tier1.ListIncidents(true)),
		"security":     activeSess,
	}
}

// --- Auth, TOTP & SDUI Navigation ---

func (s *Server) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		TOTPCode string `json:"totp_code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed login JSON.")
		return
	}
	user, sess, token, err := s.adminSec.Login(req.Email, req.Password, req.TOTPCode, r.RemoteAddr, r.UserAgent())
	if err != nil {
		s.enterprise.AppendAudit(platformAdminAuditScope, req.Email, "admin.login_failed", "session", err.Error())
		writeError(w, http.StatusUnauthorized, "admin_login_failed", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, user.Email, "admin.login_success", sess.ID, "IP="+sess.IPAddress)

	nav := s.rbac.BuildNavigationForUser(user.RoleIDs, user.DenyPermissions, s.liveAdminBadges())
	perms := s.rbac.ResolveEffectivePermissions(user.RoleIDs, user.DenyPermissions)
	writeJSON(w, http.StatusOK, map[string]any{
		"token":       token,
		"user":        user,
		"session":     sess,
		"permissions": perms,
		"navigation":  nav,
	})
}

func (s *Server) handleAdminDevTOTP(w http.ResponseWriter, r *http.Request) {
	code, err := s.adminSec.DevCurrentTOTPCode(r.URL.Query().Get("email"))
	if err != nil {
		writeError(w, http.StatusForbidden, "totp_helper_unavailable", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"totp_code": code})
}

func (s *Server) handleAdminStepUpMFA(w http.ResponseWriter, r *http.Request) {
	user, sess, ok := s.authenticateAdmin(w, r, "", false)
	if !ok {
		return
	}
	var req struct {
		TOTPCode string `json:"totp_code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed step-up payload.")
		return
	}
	updated, err := s.adminSec.VerifyStepUpMFA(sess.ID, req.TOTPCode)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid_totp", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, user.Email, "admin.step_up_mfa_verified", sess.ID, "Fresh MFA window granted")
	writeJSON(w, http.StatusOK, map[string]any{"status": "verified", "session": updated})
}

func (s *Server) handleAdminLogout(w http.ResponseWriter, r *http.Request) {
	user, sess, ok := s.authenticateAdmin(w, r, "", false)
	if !ok {
		return
	}
	s.adminSec.RevokeSession(sess.ID)
	s.enterprise.AppendAudit(platformAdminAuditScope, user.Email, "admin.logout", sess.ID, "Session revoked")
	writeJSON(w, http.StatusOK, map[string]any{"logged_out": true})
}

func (s *Server) handleAdminMyNavigation(w http.ResponseWriter, r *http.Request) {
	user, sess, ok := s.authenticateAdmin(w, r, "", false)
	if !ok {
		return
	}
	nav := s.rbac.BuildNavigationForUser(user.RoleIDs, user.DenyPermissions, s.liveAdminBadges())
	perms := s.rbac.ResolveEffectivePermissions(user.RoleIDs, user.DenyPermissions)
	writeJSON(w, http.StatusOK, map[string]any{
		"user":          user,
		"session":       sess,
		"step_up_fresh": s.adminSec.IsStepUpFresh(sess),
		"permissions":   perms,
		"navigation":    nav,
	})
}

func (s *Server) handleAdminOverview(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:overview:read", false); !ok {
		return
	}
	domStats := s.domains.AdminStats()
	validChain, auditCount, _ := s.enterprise.VerifyAuditChain(platformAdminAuditScope)
	activeSessions := 0
	for _, sess := range s.adminSec.ListSessions() {
		if !sess.Revoked {
			activeSessions++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"domains":             domStats,
		"ip_pools_count":      len(s.ipPools.ListAll()),
		"active_killswitches": s.opsGuard.ActiveKillSwitchCount(),
		"pending_approvals":   s.opsGuard.PendingApprovalCount(),
		"guard_shadow_hits":   s.opsGuard.TotalShadowHits(),
		"pending_kyc":         s.tier1.PendingKYCCount(),
		"active_breaches":     s.tier1.ActiveBreachCount(),
		"active_incidents":    len(s.tier1.ListIncidents(true)),
		"pending_quarantine":  len(s.store.ListAllQuarantine("pending_review")),
		"total_messages":      s.store.TotalRecordCount(),
		"failed_webhooks_dlq": len(s.webhooks.ListAllDeliveries("failed", "", 200)),
		"tenants_count":       len(s.collectKnownWorkspaces()),
		"roles_count":         len(s.rbac.ListRoles()),
		"menus_count":         len(s.rbac.ListAllMenus()),
		"admin_users":         len(s.adminSec.ListAdmins()),
		"active_sessions":     activeSessions,
		"audit_chain": map[string]any{
			"valid":   validChain,
			"entries": auditCount,
		},
		"mail_driver": s.mailer.Driver(),
	})
}

// --- Dynamic RBAC Handlers ---

func (s *Server) handleAdminListPermissions(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:rbac:read", false); !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": rbac.AllPermissions})
}

func (s *Server) handleAdminListRoles(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:rbac:read", false); !ok {
		return
	}
	roles := s.rbac.ListRoles()
	writeJSON(w, http.StatusOK, map[string]any{"count": len(roles), "items": roles})
}

func (s *Server) handleAdminCreateRole(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:rbac:manage", true)
	if !ok {
		return
	}
	var req struct {
		Slug        string   `json:"slug"`
		Name        string   `json:"name"`
		Description string   `json:"description"`
		Permissions []string `json:"permissions"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed role JSON.")
		return
	}
	role, err := s.rbac.CreateRole(req.Slug, req.Name, req.Description, req.Permissions)
	if err != nil {
		writeError(w, http.StatusBadRequest, "rbac_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "rbac.role_created", role.Slug, "Perms="+strings.Join(role.Permissions, ","))
	writeJSON(w, http.StatusCreated, role)
}

func (s *Server) handleAdminUpdateRole(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:rbac:manage", true)
	if !ok {
		return
	}
	var req struct {
		Name        string   `json:"name"`
		Description string   `json:"description"`
		Permissions []string `json:"permissions"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed role update JSON.")
		return
	}
	role, err := s.rbac.UpdateRole(r.PathValue("id"), req.Name, req.Description, req.Permissions)
	if err != nil {
		writeError(w, http.StatusBadRequest, "rbac_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "rbac.role_updated", role.Slug, "Perms="+strings.Join(role.Permissions, ","))
	writeJSON(w, http.StatusOK, role)
}

func (s *Server) handleAdminDeleteRole(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:rbac:manage", true)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if err := s.rbac.DeleteRole(id); err != nil {
		writeError(w, http.StatusBadRequest, "rbac_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "rbac.role_deleted", id, "Custom role deleted")
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleAdminListUsers(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:rbac:read", false); !ok {
		return
	}
	users := s.adminSec.ListAdmins()
	writeJSON(w, http.StatusOK, map[string]any{"count": len(users), "items": users})
}

func (s *Server) handleAdminCreateUser(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:rbac:manage", true)
	if !ok {
		return
	}
	var req struct {
		Email           string   `json:"email"`
		FullName        string   `json:"full_name"`
		Password        string   `json:"password"`
		RoleIDs         []string `json:"role_ids"`
		DenyPermissions []string `json:"deny_permissions"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed admin user JSON.")
		return
	}
	u, totpSecret, otpURI, err := s.adminSec.CreateAdmin(req.Email, req.FullName, req.Password, req.RoleIDs, req.DenyPermissions)
	if err != nil {
		writeError(w, http.StatusBadRequest, "admin_user_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "rbac.admin_created", u.Email, "Roles="+strings.Join(u.RoleIDs, ","))
	writeJSON(w, http.StatusCreated, map[string]any{
		"user":        u,
		"totp_secret": totpSecret,
		"otpauth_uri": otpURI,
	})
}

func (s *Server) handleAdminUpdateUser(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:rbac:manage", true)
	if !ok {
		return
	}
	var req struct {
		RoleIDs         []string `json:"role_ids"`
		DenyPermissions []string `json:"deny_permissions"`
		IsActive        *bool    `json:"is_active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed admin user update JSON.")
		return
	}
	u, err := s.adminSec.UpdateAdminAccess(r.PathValue("id"), req.RoleIDs, req.DenyPermissions, req.IsActive)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "rbac.admin_updated", u.Email,
		"Roles="+strings.Join(u.RoleIDs, ",")+" Denies="+strings.Join(u.DenyPermissions, ","))
	writeJSON(w, http.StatusOK, u)
}

// --- Dynamic Menu Handlers ---

func (s *Server) handleAdminListAllMenus(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:rbac:read", false); !ok {
		return
	}
	menus := s.rbac.ListAllMenus()
	writeJSON(w, http.StatusOK, map[string]any{"count": len(menus), "items": menus})
}

func (s *Server) handleAdminUpsertMenu(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:rbac:manage", true)
	if !ok {
		return
	}
	var item rbac.MenuItem
	if err := json.NewDecoder(r.Body).Decode(&item); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed menu item JSON.")
		return
	}
	if pathID := r.PathValue("id"); pathID != "" {
		item.ID = pathID
	}
	saved, err := s.rbac.UpsertMenu(item)
	if err != nil {
		writeError(w, http.StatusBadRequest, "menu_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "rbac.menu_upserted", saved.Key, "Perm="+saved.RequiredPermission)
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleAdminDeleteMenu(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:rbac:manage", true)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if err := s.rbac.DeleteMenu(id); err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "rbac.menu_deleted", id, "Menu deleted")
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

// --- Admin Security, Sessions, JIT Impersonation & Platform Audit ---

func (s *Server) handleAdminListSessions(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:security:read", false); !ok {
		return
	}
	sessions := s.adminSec.ListSessions()
	writeJSON(w, http.StatusOK, map[string]any{"count": len(sessions), "items": sessions})
}

func (s *Server) handleAdminRevokeSession(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:security:manage", true)
	if !ok {
		return
	}
	sessID := r.PathValue("id")
	if !s.adminSec.RevokeSession(sessID) {
		writeError(w, http.StatusNotFound, "not_found", "Session not found.")
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "security.session_revoked", sessID, "Force-revoked by security admin")
	writeJSON(w, http.StatusOK, map[string]any{"revoked": true, "session_id": sessID})
}

func (s *Server) handleAdminGetSecurityPolicy(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:security:read", false); !ok {
		return
	}
	writeJSON(w, http.StatusOK, s.adminSec.GetPolicy())
}

func (s *Server) handleAdminUpdateSecurityPolicy(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:security:manage", true)
	if !ok {
		return
	}
	var req struct {
		RequireMFAForLogin    bool     `json:"require_mfa_for_login"`
		RequireStepUpMFA      bool     `json:"require_step_up_mfa"`
		StepUpWindowMinutes   int      `json:"step_up_window_minutes"`
		AdminIPAllowlistCIDRs []string `json:"admin_ip_allowlist_cidrs"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed security policy JSON.")
		return
	}
	pol, err := s.adminSec.UpdatePolicy(req.RequireMFAForLogin, req.RequireStepUpMFA, req.StepUpWindowMinutes, req.AdminIPAllowlistCIDRs)
	if err != nil {
		writeError(w, http.StatusBadRequest, "policy_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "security.policy_updated", "global_policy",
		"CIDRs="+strings.Join(pol.AdminIPAllowlistCIDRs, ","))
	writeJSON(w, http.StatusOK, pol)
}

func (s *Server) handleAdminImpersonateTenant(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:tenants:impersonate", true)
	if !ok {
		return
	}
	targetWS := r.PathValue("workspace_id")
	var req struct {
		TicketRef string `json:"ticket_ref"`
		Reason    string `json:"reason"`
		ReadOnly  bool   `json:"read_only"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed impersonation request.")
		return
	}
	rec, err := s.adminSec.RecordImpersonation(admin, targetWS, req.TicketRef, req.Reason, req.ReadOnly)
	if err != nil {
		writeError(w, http.StatusBadRequest, "impersonation_error", err.Error())
		return
	}

	scopes := []string{"emails:read", "guard:check"}
	if !req.ReadOnly {
		scopes = []string{"emails:read", "guard:check", "domains:manage", "guard:manage"}
	}
	_, jitToken, err := s.auth.IssueKey(targetWS, "T2", "JIT Impersonation "+rec.TicketRef+" ("+admin.Email+")", "api", "sk_test_", scopes, nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "key_error", err.Error())
		return
	}

	// Dual tamper-evident SHA-256 audit log: recorded in BOTH platform admin chain & target tenant chain!
	detail := "Ticket=" + rec.TicketRef + " Reason=" + rec.Reason
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.tenant_impersonation_started", targetWS, detail)
	s.enterprise.AppendAudit(targetWS, "sendit_staff:"+admin.Email, "staff.jit_impersonation_started", targetWS, detail)

	writeJSON(w, http.StatusCreated, map[string]any{
		"impersonation":    rec,
		"temporary_api_key": jitToken,
		"scopes":           scopes,
		"banner_warning":   "IMPERSONATING TENANT " + targetWS + " — ALL ACTIONS DUAL-AUDITED (15m TTL)",
	})
}

func (s *Server) handleAdminListImpersonations(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:tenants:read", false); !ok {
		return
	}
	list := s.adminSec.ListImpersonations()
	writeJSON(w, http.StatusOK, map[string]any{"count": len(list), "items": list})
}

func (s *Server) handleAdminAuditLogs(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:audit:read", false); !ok {
		return
	}
	items := s.enterprise.ListAudits(platformAdminAuditScope)
	valid, total, broken := s.enterprise.VerifyAuditChain(platformAdminAuditScope)
	writeJSON(w, http.StatusOK, map[string]any{
		"chain_valid": valid,
		"count":       total,
		"broken_at":   broken,
		"items":       items,
	})
}

func (s *Server) handleAdminVerifyAuditLogs(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:audit:verify", false); !ok {
		return
	}
	valid, total, broken := s.enterprise.VerifyAuditChain(platformAdminAuditScope)
	writeJSON(w, http.StatusOK, map[string]any{
		"scope":       platformAdminAuditScope,
		"chain_valid": valid,
		"entries":     total,
		"broken_at":   broken,
		"algorithm":   "SHA-256",
	})
}
