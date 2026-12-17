package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/send-it/sendit-core/internal/billing"
	"github.com/send-it/sendit-core/internal/enterprise"
	"github.com/send-it/sendit-core/internal/relay"
	"github.com/send-it/sendit-core/internal/store"
)

func (s *Server) registerAdminWave1Routes(mux *http.ServeMux) {
	// 1. Abuse Desk, Global Quarantine, AI Adjudicator & Circuit Breaker
	mux.HandleFunc("GET /v1/admin/abuse/quarantine", s.handleAdminAbuseOverview)
	mux.HandleFunc("POST /v1/admin/abuse/quarantine/{id}/adjudicate", s.handleAdminAdjudicateQuarantine)
	mux.HandleFunc("POST /v1/admin/abuse/quarantine/{id}/release", s.handleAdminReleaseQuarantine)
	mux.HandleFunc("POST /v1/admin/abuse/quarantine/{id}/block", s.handleAdminBlockQuarantine)
	mux.HandleFunc("POST /v1/admin/abuse/workspaces/{workspace_id}/freeze", s.handleAdminFreezeWorkspace)
	mux.HandleFunc("POST /v1/admin/abuse/workspaces/{workspace_id}/unfreeze", s.handleAdminUnfreezeWorkspace)

	// 2. MTA Fleet, IP Pools, 30-Day Warmup, KumoMTA Policy & RBL Watchdog
	mux.HandleFunc("GET /v1/admin/mta/overview", s.handleAdminMTAOverview)
	mux.HandleFunc("POST /v1/admin/mta/ips", s.handleAdminProvisionIP)
	mux.HandleFunc("POST /v1/admin/mta/ips/{ip}/advance-warmup", s.handleAdminAdvanceWarmup)
	mux.HandleFunc("POST /v1/admin/mta/ips/{ip}/status", s.handleAdminSetIPStatus)
	mux.HandleFunc("POST /v1/admin/mta/rbl/check", s.handleAdminRBLCheck)

	// 3. Revenue, Dual-Currency Billing (IDR/USD), Chargeback Freeze & Coretax e-Faktur
	mux.HandleFunc("GET /v1/admin/billing/overview", s.handleAdminBillingOverview)
	mux.HandleFunc("PUT /v1/admin/billing/workspaces/{workspace_id}/subscription", s.handleAdminOverrideSubscription)
	mux.HandleFunc("POST /v1/admin/billing/efaktur", s.handleAdminGenerateEFaktur)

	// 4. Tenant 360° Directory, Trust Tier Overrides, Global Message Trace & Webhook DLQ
	mux.HandleFunc("GET /v1/admin/tenants", s.handleAdminListTenants)
	mux.HandleFunc("PUT /v1/admin/tenants/{workspace_id}/trust", s.handleAdminUpdateTenantTrust)
	mux.HandleFunc("GET /v1/admin/trace/messages", s.handleAdminMessageTrace)
	mux.HandleFunc("GET /v1/admin/webhooks/dlq", s.handleAdminWebhookDLQ)
	mux.HandleFunc("POST /v1/admin/webhooks/deliveries/{id}/replay", s.handleAdminReplayWebhook)
	mux.HandleFunc("POST /v1/admin/webhooks/endpoints/{id}/toggle", s.handleAdminToggleWebhookEndpoint)
}

// collectKnownWorkspaces aggregates all workspace IDs observed across domains, trust profiles, billing, messages, and sub-accounts.
func (s *Server) collectKnownWorkspaces() []string {
	set := map[string]bool{
		"ws_demo_01": true,
	}
	for _, tp := range s.store.ListAllTrustProfiles() {
		if tp.WorkspaceID != "" {
			set[tp.WorkspaceID] = true
		}
	}
	for _, d := range s.domains.AdminList("") {
		if d.WorkspaceID != "" {
			set[d.WorkspaceID] = true
		}
	}
	for _, sub := range s.billing.ListAllSubscriptions() {
		if sub.WorkspaceID != "" {
			set[sub.WorkspaceID] = true
		}
	}
	for _, ws := range s.workspaces.ListAll() {
		if ws.ID != "" {
			set[ws.ID] = true
		}
		if ws.ParentWorkspace != "" {
			set[ws.ParentWorkspace] = true
		}
	}
	for _, rec := range s.store.SearchRecords("", "", "", 200) {
		if rec.WorkspaceID != "" {
			set[rec.WorkspaceID] = true
		}
	}
	out := make([]string, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// --- 1. Abuse Desk, Quarantine & AI Adjudicator ---

func (s *Server) handleAdminAbuseOverview(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:guard:read", false); !ok {
		return
	}
	statusFilter := r.URL.Query().Get("status")
	items := s.store.ListAllQuarantine(statusFilter)
	allQ := s.store.ListAllQuarantine("")
	pendingCount := 0
	for _, q := range allQ {
		if q.Status == "pending_review" {
			pendingCount++
		}
	}

	wsIDs := s.collectKnownWorkspaces()
	trustProfiles := make([]store.TrustProfile, 0, len(wsIDs))
	frozenCount := 0
	for _, wsID := range wsIDs {
		tp := s.store.GetTrustProfile(wsID, "T1")
		if tp.AutoFrozen {
			frozenCount++
		}
		trustProfiles = append(trustProfiles, tp)
	}

	suppressions := s.store.ListAllSuppressions(r.URL.Query().Get("suppression_q"))
	if len(suppressions) > 50 {
		suppressions = suppressions[:50]
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"pending_count":      pendingCount,
		"total_quarantine":   len(allQ),
		"frozen_workspaces":  frozenCount,
		"quarantine_items":   items,
		"trust_profiles":     trustProfiles,
		"suppressions_count": len(suppressions),
		"suppressions":       suppressions,
	})
}

func (s *Server) handleAdminAdjudicateQuarantine(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:guard:adjudicate", false)
	if !ok {
		return
	}
	targetID := r.PathValue("id")
	found, exists := s.store.GetQuarantineByID(targetID)
	if !exists {
		writeError(w, http.StatusNotFound, "not_found", "Quarantine item not found.")
		return
	}

	if s.aiAdjudicatorURL != "" {
		payload, _ := json.Marshal(map[string]any{
			"quarantine_id":      found.ID,
			"workspace_id":       found.WorkspaceID,
			"trust_tier":         found.TrustTier,
			"sender":             found.From,
			"subject":            found.Subject,
			"text_body":          found.TextBody,
			"html_body":          found.HTMLBody,
			"spam_score":         found.SpamScore,
			"ai_phish_score":     found.AIPhishScore,
			"ai_threat_category": found.AIThreatCategory,
		})
		httpClient := &http.Client{Timeout: 8 * time.Second}
		if resp, err := httpClient.Post(s.aiAdjudicatorURL+"/internal/v1/adjudicate", "application/json", bytes.NewReader(payload)); err == nil {
			defer resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				var out map[string]any
				if json.NewDecoder(resp.Body).Decode(&out) == nil {
					s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.quarantine.adjudicated", found.ID, "Provider=python_ai_adjudicator Workspace="+found.WorkspaceID)
					writeJSON(w, http.StatusOK, out)
					return
				}
			}
		}
	}

	rec := "escalate"
	confidence := 0.71
	en := "Ambiguous gray-zone email; recommend manual Trust & Safety verification before release."
	idText := "Email zona abu-abu; disarankan verifikasi manual oleh tim Trust & Safety sebelum dilepas."
	if found.AIPhishScore >= 0.75 || found.SpamScore >= 7.5 {
		rec = "block"
		confidence = 0.94
		en = "High phishing/spam risk detected across Guard signals; confirm permanent block and monitor tenant."
		idText = "Risiko phishing/spam tinggi terdeteksi oleh Send-It Guard; konfirmasi blokir permanen dan pantau tenant."
	} else if found.AIPhishScore < 0.45 && found.SpamScore < 6.0 {
		rec = "release"
		confidence = 0.89
		en = "Low phishing probability with benign content context; safe to release to Native Linux MTA."
		idText = "Probabilitas phishing rendah dengan konteks wajar; aman dilepas ke Native Linux MTA."
	}

	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.quarantine.adjudicated", found.ID, "Recommendation="+rec+" Workspace="+found.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{
		"quarantine_id":  found.ID,
		"workspace_id":   found.WorkspaceID,
		"recommendation": rec,
		"confidence":     confidence,
		"provider":       "builtin_contextual_fallback",
		"explanation_en": en,
		"explanation_id": idText,
	})
}

func (s *Server) handleAdminReleaseQuarantine(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:guard:adjudicate", false)
	if !ok {
		return
	}
	id := r.PathValue("id")
	item, err := s.store.ResolveQuarantineByID(id, "released")
	if err != nil {
		writeError(w, http.StatusBadRequest, "quarantine_error", err.Error())
		return
	}
	if s.mailer.Driver() != relay.DriverNoop {
		go s.dispatchNative(item.MessageID, item.WorkspaceID, item.Stream, item.TrustTier, item.From, item.To, item.Subject, item.TextBody, item.HTMLBody, item.Headers)
	}
	s.webhooks.Emit(item.WorkspaceID, "guard.quarantine.released", map[string]any{
		"quarantine_id": item.ID,
		"message_id":    item.MessageID,
		"reviewed_by":   admin.Email,
	})
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.quarantine.released", item.ID, "Workspace="+item.WorkspaceID+" Msg="+item.MessageID)
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleAdminBlockQuarantine(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:guard:adjudicate", false)
	if !ok {
		return
	}
	id := r.PathValue("id")
	item, err := s.store.ResolveQuarantineByID(id, "blocked")
	if err != nil {
		writeError(w, http.StatusBadRequest, "quarantine_error", err.Error())
		return
	}
	s.webhooks.Emit(item.WorkspaceID, "guard.quarantine.blocked", map[string]any{
		"quarantine_id": item.ID,
		"message_id":    item.MessageID,
		"reviewed_by":   admin.Email,
	})
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.quarantine.blocked", item.ID, "Workspace="+item.WorkspaceID+" Msg="+item.MessageID)
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleAdminFreezeWorkspace(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:guard:unfreeze", true)
	if !ok {
		return
	}
	wsID := strings.TrimSpace(r.PathValue("workspace_id"))
	var req struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if strings.TrimSpace(req.Reason) == "" {
		writeError(w, http.StatusBadRequest, "reason_required", "Freeze reason is required for audit compliance.")
		return
	}
	frozen := true
	tp := s.store.SetTrustProfileAdmin(wsID, "", &frozen, req.Reason)
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.workspace.frozen", wsID, "Reason="+req.Reason)
	s.enterprise.AppendAudit(wsID, "admin:"+admin.Email, "workspace.frozen", wsID, "Reason="+req.Reason)
	writeJSON(w, http.StatusOK, tp)
}

func (s *Server) handleAdminUnfreezeWorkspace(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:guard:unfreeze", true)
	if !ok {
		return
	}
	wsID := strings.TrimSpace(r.PathValue("workspace_id"))
	var req struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		reason = "Cleared after Trust & Safety root-cause verification"
	}
	tp := s.store.UnfreezeWorkspace(wsID, "T1")
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.workspace.unfrozen", wsID, "Reason="+reason)
	s.enterprise.AppendAudit(wsID, "admin:"+admin.Email, "workspace.unfrozen", wsID, "Reason="+reason)
	writeJSON(w, http.StatusOK, tp)
}

// --- 2. MTA Fleet, IP Pools, 30-Day Warmup & RBL Watchdog ---

func (s *Server) handleAdminMTAOverview(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:mta:read", false); !ok {
		return
	}
	ips := s.ipPools.ListAll()
	sort.Slice(ips, func(i, j int) bool { return ips[i].IP < ips[j].IP })
	reputations := s.deliverability.ListAllReputations()
	dmarcReports := s.deliverability.ListAllDMARCReports()
	feedback := s.deliverability.ListAllFeedback(40)

	writeJSON(w, http.StatusOK, map[string]any{
		"mail_driver":       s.mailer.Driver(),
		"ips_count":         len(ips),
		"ips":               ips,
		"kumomta_policy":    s.ipPools.ExportKumoMTAPolicy(),
		"reputations":       reputations,
		"dmarc_reports":     dmarcReports,
		"recent_feedback":   feedback,
	})
}

func (s *Server) handleAdminProvisionIP(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:mta:manage", true)
	if !ok {
		return
	}
	var req struct {
		WorkspaceID  string `json:"workspace_id"`
		IPAddress    string `json:"ip_address"`
		PTRHostname  string `json:"ptr_hostname"`
		AutoOverflow bool   `json:"auto_overflow"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed IP provisioning payload.")
		return
	}
	wsID := strings.TrimSpace(req.WorkspaceID)
	if wsID == "" {
		wsID = "ws_demo_01"
	}
	ip, err := s.ipPools.ProvisionDedicatedIP(wsID, req.IPAddress, req.PTRHostname, req.AutoOverflow)
	if err != nil {
		writeError(w, http.StatusBadRequest, "ip_provision_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.mta.ip_provisioned", ip.IP, "Workspace="+wsID+" PTR="+ip.PTRHostname)
	writeJSON(w, http.StatusCreated, ip)
}

func (s *Server) handleAdminAdvanceWarmup(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:mta:manage", false)
	if !ok {
		return
	}
	ipAddr := r.PathValue("ip")
	updated, err := s.ipPools.AdvanceWarmupDayAdmin(ipAddr)
	if err != nil {
		writeError(w, http.StatusNotFound, "ip_not_found", err.Error())
		return
	}
	dayStr := "completed"
	if updated.Warmup != nil {
		dayStr = strconv.Itoa(updated.Warmup.CurrentDay)
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.mta.warmup_advanced", updated.IP, "Day="+dayStr)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleAdminSetIPStatus(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:mta:manage", true)
	if !ok {
		return
	}
	ipAddr := r.PathValue("ip")
	var req struct {
		Status string `json:"status"` // warm | warming | draining | blacklisted
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed IP status payload.")
		return
	}
	st := strings.ToLower(strings.TrimSpace(req.Status))
	switch st {
	case "warm", "warming", "draining", "blacklisted":
	default:
		writeError(w, http.StatusBadRequest, "invalid_status", "Status must be warm, warming, draining, or blacklisted.")
		return
	}
	updated, err := s.ipPools.SetStatus(ipAddr, st)
	if err != nil {
		writeError(w, http.StatusNotFound, "ip_not_found", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.mta.ip_status_changed", updated.IP, "Status="+st+" Reason="+strings.TrimSpace(req.Reason))
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleAdminRBLCheck(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:mta:read", false)
	if !ok {
		return
	}
	var req struct {
		Target    string `json:"target"`
		AutoDrain bool   `json:"auto_drain"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Target) == "" {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Field 'target' (IPv4 or domain) is required.")
		return
	}
	if req.AutoDrain && !s.rbac.Check(admin.RoleIDs, admin.DenyPermissions, "admin:mta:manage") {
		writeError(w, http.StatusForbidden, "rbac_permission_denied", "auto_drain requires admin:mta:manage permission.")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	report, err := s.deliverability.CheckRBL(ctx, req.Target)
	if err != nil {
		writeError(w, http.StatusBadRequest, "rbl_error", err.Error())
		return
	}
	drained := false
	if req.AutoDrain && report.Status == "listed" && report.TargetType == "ipv4" {
		if _, setErr := s.ipPools.SetStatus(report.Target, "blacklisted"); setErr == nil {
			drained = true
			s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.mta.rbl_auto_drained", report.Target, "ListedCount="+strconv.Itoa(report.ListedCount))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"report":       report,
		"auto_drained": drained,
	})
}

// --- 3. Revenue, Dual-Currency Billing & Indonesia Coretax e-Faktur ---

type adminBillingTenantRow struct {
	WorkspaceID  string                 `json:"workspace_id"`
	Subscription billing.Subscription   `json:"subscription"`
	Usage        billing.UsageMeter     `json:"usage"`
	Invoice      billing.InvoicePreview `json:"invoice"`
	AutoFrozen   bool                   `json:"auto_frozen"`
}

func (s *Server) handleAdminBillingOverview(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:billing:read", false); !ok {
		return
	}
	wsIDs := s.collectKnownWorkspaces()
	rows := make([]adminBillingTenantRow, 0, len(wsIDs))
	var totalMRRIDR int64
	var totalMRRUSDCents int64
	var totalPPNIDR int64
	chargebackCount := 0

	for _, wsID := range wsIDs {
		sub := s.billing.GetSubscription(wsID)
		usage := s.billing.GetUsage(wsID)
		inv := s.billing.CalculateInvoice(wsID)
		tp := s.store.GetTrustProfile(wsID, "T1")
		if sub.Status == "chargeback_frozen" {
			chargebackCount++
		}
		if sub.Status == "active" || sub.Status == "grace_period" {
			if inv.Currency == "IDR" {
				totalMRRIDR += inv.SubtotalMinor + inv.OverageMinor
				totalPPNIDR += inv.TaxMinor
			} else {
				totalMRRUSDCents += inv.SubtotalMinor + inv.OverageMinor
			}
		}
		rows = append(rows, adminBillingTenantRow{
			WorkspaceID:  wsID,
			Subscription: sub,
			Usage:        usage,
			Invoice:      inv,
			AutoFrozen:   tp.AutoFrozen,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"total_mrr_idr":        totalMRRIDR,
		"total_ppn_idr":        totalPPNIDR,
		"total_mrr_usd_cents":  totalMRRUSDCents,
		"chargeback_frozen":    chargebackCount,
		"workspaces_count":     len(rows),
		"workspaces":           rows,
		"plan_catalog":         billing.Catalog,
	})
}

func (s *Server) handleAdminOverrideSubscription(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:billing:manage", true)
	if !ok {
		return
	}
	wsID := strings.TrimSpace(r.PathValue("workspace_id"))
	var req struct {
		PlanCode string `json:"plan_code"`
		Currency string `json:"currency"`
		Gateway  string `json:"gateway"`
		Status   string `json:"status"` // optional: active | grace_period | past_due | chargeback_frozen
		Reason   string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed subscription override payload.")
		return
	}

	var sub billing.Subscription
	var err error
	if strings.TrimSpace(req.PlanCode) != "" {
		sub, err = s.billing.SetSubscription(wsID, req.PlanCode, req.Currency, req.Gateway)
		if err != nil {
			writeError(w, http.StatusBadRequest, "billing_error", err.Error())
			return
		}
	} else {
		sub = s.billing.GetSubscription(wsID)
	}

	autoFrozen := false
	if strings.TrimSpace(req.Status) != "" {
		sub, err = s.billing.SetStatus(wsID, req.Status)
		if err != nil {
			writeError(w, http.StatusBadRequest, "billing_status_error", err.Error())
			return
		}
		// Chargeback / payment fraud auto-freeze protection
		if sub.Status == "chargeback_frozen" {
			frozen := true
			s.store.SetTrustProfileAdmin(wsID, "", &frozen, "Auto-frozen: Payment chargeback / billing fraud hold ("+strings.TrimSpace(req.Reason)+")")
			autoFrozen = true
		}
	}

	inv := s.billing.CalculateInvoice(wsID)
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.billing.subscription_updated", wsID, "Plan="+sub.PlanCode+" Currency="+sub.Currency+" Status="+sub.Status+" Reason="+strings.TrimSpace(req.Reason))
	writeJSON(w, http.StatusOK, map[string]any{
		"subscription": sub,
		"invoice":      inv,
		"auto_frozen":  autoFrozen,
	})
}

func (s *Server) handleAdminGenerateEFaktur(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:billing:manage", true)
	if !ok {
		return
	}
	var req struct {
		WorkspaceID   string `json:"workspace_id"`
		InvoiceNumber string `json:"invoice_number"`
		BuyerNPWP     string `json:"buyer_npwp"`
		BuyerName     string `json:"buyer_name"`
		HargaJualIDR  int64  `json:"harga_jual_idr"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed e-Faktur payload.")
		return
	}
	wsID := strings.TrimSpace(req.WorkspaceID)
	if req.HargaJualIDR == 0 && wsID != "" {
		inv := s.billing.CalculateInvoice(wsID)
		if inv.Currency == "IDR" {
			req.HargaJualIDR = inv.SubtotalMinor + inv.OverageMinor
		}
	}
	ef, err := enterprise.GenerateCoreTaxEFaktur(req.InvoiceNumber, req.BuyerNPWP, req.BuyerName, req.HargaJualIDR)
	if err != nil {
		writeError(w, http.StatusBadRequest, "efaktur_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.billing.efaktur_generated", ef.InvoiceNumber, "Workspace="+wsID+" NPWP="+ef.BuyerNPWP16)
	writeJSON(w, http.StatusOK, ef)
}

// --- 4. Tenant 360°, Global Message Trace & Webhook DLQ ---

type tenant360Summary struct {
	WorkspaceID       string             `json:"workspace_id"`
	Trust             store.TrustProfile `json:"trust"`
	PlanCode          string             `json:"plan_code"`
	Currency          string             `json:"currency"`
	BillingStatus     string             `json:"billing_status"`
	DomainsCount      int                `json:"domains_count"`
	ApprovedDomains   int                `json:"approved_domains"`
	MessagesCount     int                `json:"messages_count"`
	PendingQuarantine int                `json:"pending_quarantine"`
	WebhookEndpoints  int                `json:"webhook_endpoints"`
	BounceRatePct     float64            `json:"bounce_rate_pct"`
	ComplaintRatePct  float64            `json:"complaint_rate_pct"`
	GoogleCompliant   bool               `json:"google_yahoo_compliant"`
}

func (s *Server) handleAdminListTenants(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:tenants:read", false); !ok {
		return
	}
	query := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	wsIDs := s.collectKnownWorkspaces()

	allDomains := s.domains.AdminList("")
	allQuarantine := s.store.ListAllQuarantine("pending_review")
	allEndpoints := s.webhooks.ListAllEndpoints()

	items := make([]tenant360Summary, 0, len(wsIDs))
	for _, wsID := range wsIDs {
		if query != "" && !strings.Contains(strings.ToLower(wsID), query) {
			// Also allow matching by domain name belonging to this workspace
			matchedDomain := false
			for _, d := range allDomains {
				if d.WorkspaceID == wsID && strings.Contains(strings.ToLower(d.DomainName), query) {
					matchedDomain = true
					break
				}
			}
			if !matchedDomain {
				continue
			}
		}

		tp := s.store.GetTrustProfile(wsID, "T1")
		sub := s.billing.GetSubscription(wsID)
		rep := s.deliverability.GetReputation(wsID)
		msgs := s.store.ListByWorkspace(wsID, 100)

		domTotal, domApproved := 0, 0
		for _, d := range allDomains {
			if d.WorkspaceID == wsID {
				domTotal++
				if d.OnboardingStatus == "approved_live" {
					domApproved++
				}
			}
		}
		qPending := 0
		for _, q := range allQuarantine {
			if q.WorkspaceID == wsID {
				qPending++
			}
		}
		whCount := 0
		for _, ep := range allEndpoints {
			if ep.WorkspaceID == wsID {
				whCount++
			}
		}

		items = append(items, tenant360Summary{
			WorkspaceID:       wsID,
			Trust:             tp,
			PlanCode:          sub.PlanCode,
			Currency:          sub.Currency,
			BillingStatus:     sub.Status,
			DomainsCount:      domTotal,
			ApprovedDomains:   domApproved,
			MessagesCount:     len(msgs),
			PendingQuarantine: qPending,
			WebhookEndpoints:  whCount,
			BounceRatePct:     rep.BounceRatePct,
			ComplaintRatePct:  rep.ComplaintRatePct,
			GoogleCompliant:   rep.GoogleCompliant,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"count": len(items),
		"items": items,
	})
}

func (s *Server) handleAdminUpdateTenantTrust(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:tenants:write", true)
	if !ok {
		return
	}
	wsID := strings.TrimSpace(r.PathValue("workspace_id"))
	var req struct {
		TrustTier    string `json:"trust_tier"` // T0..T4
		AutoFrozen   *bool  `json:"auto_frozen"`
		FreezeReason string `json:"freeze_reason"`
		Reason       string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed tenant trust update payload.")
		return
	}
	reason := strings.TrimSpace(req.FreezeReason)
	if reason == "" {
		reason = strings.TrimSpace(req.Reason)
	}
	tp := s.store.SetTrustProfileAdmin(wsID, req.TrustTier, req.AutoFrozen, reason)
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.tenant.trust_updated", wsID, "Tier="+tp.TrustTier+" Frozen="+strconv.FormatBool(tp.AutoFrozen)+" Note="+reason)
	writeJSON(w, http.StatusOK, tp)
}

func (s *Server) handleAdminMessageTrace(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:trace:read", false); !ok {
		return
	}
	q := r.URL.Query().Get("q")
	ws := r.URL.Query().Get("workspace_id")
	st := r.URL.Query().Get("status")
	items := s.store.SearchRecords(q, ws, st, 80)

	writeJSON(w, http.StatusOK, map[string]any{
		"count":       len(items),
		"total_store": s.store.TotalRecordCount(),
		"mail_driver": s.mailer.Driver(),
		"items":       items,
	})
}

func (s *Server) handleAdminWebhookDLQ(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:trace:read", false); !ok {
		return
	}
	statusFilter := r.URL.Query().Get("status")
	wsFilter := r.URL.Query().Get("workspace_id")
	endpoints := s.webhooks.ListAllEndpoints()
	deliveries := s.webhooks.ListAllDeliveries(statusFilter, wsFilter, 80)
	failedCount := len(s.webhooks.ListAllDeliveries("failed", "", 200))

	writeJSON(w, http.StatusOK, map[string]any{
		"endpoints_count":  len(endpoints),
		"failed_dlq_count": failedCount,
		"endpoints":        endpoints,
		"deliveries":       deliveries,
	})
}

func (s *Server) handleAdminReplayWebhook(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:webhooks:replay", false)
	if !ok {
		return
	}
	deliveryID := r.PathValue("id")
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	replayed, err := s.webhooks.ReplayAdmin(ctx, deliveryID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "webhook_replay_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.webhook.replayed", deliveryID, "Workspace="+replayed.WorkspaceID+" Status="+replayed.Status+" HTTP="+strconv.Itoa(replayed.HTTPStatusCode))
	writeJSON(w, http.StatusOK, replayed)
}

func (s *Server) handleAdminToggleWebhookEndpoint(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:webhooks:replay", false)
	if !ok {
		return
	}
	endpointID := r.PathValue("id")
	var req struct {
		IsActive bool `json:"is_active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Field 'is_active' boolean is required.")
		return
	}
	ep, err := s.webhooks.ToggleEndpointActive(endpointID, req.IsActive)
	if err != nil {
		writeError(w, http.StatusNotFound, "endpoint_not_found", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.webhook.endpoint_toggled", ep.ID, "Workspace="+ep.WorkspaceID+" Active="+strconv.FormatBool(ep.IsActive))
	writeJSON(w, http.StatusOK, ep)
}
