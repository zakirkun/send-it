package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/send-it/sendit-core/internal/tier1ops"
)

func (s *Server) registerAdminWave3Routes(mux *http.ServeMux) {
	// 1. Tenant KYC, Signup Fraud Scoring & Brand Lookalike Detector
	mux.HandleFunc("GET /v1/admin/kyc", s.handleAdminListKYC)
	mux.HandleFunc("POST /v1/admin/kyc", s.handleAdminSubmitKYC)
	mux.HandleFunc("POST /v1/admin/kyc/{id}/decide", s.handleAdminDecideKYC)
	mux.HandleFunc("GET /v1/admin/kyc/brand-check", s.handleAdminBrandCheck)

	// 2. KumoMTA Live Queues, Traffic Shaping & Postmaster/SNDS Radar
	mux.HandleFunc("GET /v1/admin/queues", s.handleAdminQueuesAndRadar)
	mux.HandleFunc("POST /v1/admin/queues/{action}", s.handleAdminMutateQueue)
	mux.HandleFunc("PUT /v1/admin/queues/shaping", s.handleAdminUpsertTrafficShaping)
	mux.HandleFunc("POST /v1/admin/deliverability/postmaster", s.handleAdminIngestPostmaster)
	mux.HandleFunc("POST /v1/admin/deliverability/snds", s.handleAdminIngestSNDS)

	// 3. UU PDP 3x24h Breach War Room, DSAR Erasure Certificates, Legal Hold & Status Publisher
	mux.HandleFunc("GET /v1/admin/privacy/overview", s.handleAdminPrivacyOverview)
	mux.HandleFunc("POST /v1/admin/privacy/breaches", s.handleAdminDeclareBreach)
	mux.HandleFunc("PUT /v1/admin/privacy/breaches/{id}", s.handleAdminUpdateBreach)
	mux.HandleFunc("POST /v1/admin/privacy/dsar", s.handleAdminCreateDSAR)
	mux.HandleFunc("POST /v1/admin/privacy/dsar/{id}/fulfill", s.handleAdminFulfillDSAR)
	mux.HandleFunc("POST /v1/admin/privacy/legal-holds", s.handleAdminCreateLegalHold)
	mux.HandleFunc("POST /v1/admin/privacy/legal-holds/{id}/lift", s.handleAdminLiftLegalHold)
	mux.HandleFunc("POST /v1/admin/incidents", s.handleAdminPublishIncident)
	mux.HandleFunc("POST /v1/admin/incidents/{id}/resolve", s.handleAdminResolveIncident)

	// 4. FIDO2 / WebAuthn Passkey Hardware Security Key Registry
	mux.HandleFunc("GET /v1/admin/security/passkeys", s.handleAdminListPasskeys)
	mux.HandleFunc("POST /v1/admin/security/passkeys", s.handleAdminRegisterPasskey)
	mux.HandleFunc("DELETE /v1/admin/security/passkeys/{id}", s.handleAdminRevokePasskey)
}

// Public Status Endpoint (consumed by customer console banner & public status page)
func (s *Server) handlePublicStatus(w http.ResponseWriter, r *http.Request) {
	active := s.tier1.ListIncidents(true)
	overall := "operational"
	for _, inc := range active {
		if inc.Severity == "major_outage" {
			overall = "major_outage"
			break
		}
		if inc.Severity == "degraded" && overall != "major_outage" {
			overall = "degraded"
		} else if inc.Severity == "maintenance" && overall == "operational" {
			overall = "maintenance"
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":           overall,
		"active_incidents": active,
		"mail_driver":      s.mailer.Driver(),
	})
}

// --- 1. Tenant KYC & Brand Lookalike Vetting ---

func (s *Server) handleAdminListKYC(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:kyc:read", false); !ok {
		return
	}
	status := r.URL.Query().Get("status")
	items := s.tier1.ListKYC(status)
	writeJSON(w, http.StatusOK, map[string]any{
		"pending_count": s.tier1.PendingKYCCount(),
		"count":         len(items),
		"items":         items,
	})
}

func (s *Server) handleAdminSubmitKYC(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:kyc:read", false)
	if !ok {
		return
	}
	var req tier1ops.KYCApplication
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed KYC payload.")
		return
	}
	created, err := s.tier1.SubmitKYC(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "kyc_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.kyc.submitted", created.ID,
		"Domain="+created.SendingDomain+" Score="+strconv.Itoa(created.FraudScore))
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleAdminDecideKYC(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:kyc:decide", true)
	if !ok {
		return
	}
	id := r.PathValue("id")
	var req struct {
		Decision   string `json:"decision"` // approve | request_info | reject_ban
		TargetTier string `json:"target_tier"`
		Note       string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed KYC decision payload.")
		return
	}
	updated, err := s.tier1.DecideKYC(id, req.Decision, req.TargetTier, req.Note, admin.Email)
	if err != nil {
		writeError(w, http.StatusBadRequest, "kyc_decision_error", err.Error())
		return
	}
	// Apply live Trust Tier promotion or instant workspace freeze upon decision
	if updated.Status == "approved_graduated" {
		s.store.PromoteTrustTier(updated.WorkspaceID, "T0", updated.GraduatedTier)
	} else if updated.Status == "rejected_banned" {
		frozen := true
		s.store.SetTrustProfileAdmin(updated.WorkspaceID, "T0", &frozen, "KYC Rejected & Banned: "+req.Note)
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.kyc.decided", updated.ID,
		"Workspace="+updated.WorkspaceID+" Status="+updated.Status+" Tier="+updated.GraduatedTier)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleAdminBrandCheck(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:kyc:read", false); !ok {
		return
	}
	domain := r.URL.Query().Get("domain")
	writeJSON(w, http.StatusOK, tier1ops.CheckBrandLookalike(domain))
}

// --- 2. KumoMTA Queues, Traffic Shaping & Postmaster/SNDS Radar ---

func (s *Server) handleAdminQueuesAndRadar(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:queues:read", false); !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"mail_driver":       s.mailer.Driver(),
		"queues":            s.tier1.ListQueues(),
		"traffic_shaping":   s.tier1.ListTrafficShaping(),
		"kumomta_lua":       s.tier1.RenderKumoMTAShapingLua(),
		"postmaster":        s.tier1.ListPostmaster(),
		"snds":              s.tier1.ListSNDS(),
	})
}

func (s *Server) handleAdminMutateQueue(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:queues:mutate", true)
	if !ok {
		return
	}
	action := r.PathValue("action")
	var req struct {
		QueueName string `json:"queue_name"`
		Reason    string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.QueueName) == "" {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Field 'queue_name' is required.")
		return
	}
	updated, err := s.tier1.MutateQueue(req.QueueName, action)
	if err != nil {
		writeError(w, http.StatusBadRequest, "queue_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.kumomta.queue_"+action, updated.QueueName, "Reason="+strings.TrimSpace(req.Reason))
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleAdminUpsertTrafficShaping(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:queues:mutate", true)
	if !ok {
		return
	}
	var req tier1ops.TrafficShapingRule
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed shaping rule payload.")
		return
	}
	saved, err := s.tier1.UpsertTrafficShaping(req, admin.Email)
	if err != nil {
		writeError(w, http.StatusBadRequest, "shaping_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.kumomta.shaping_updated", saved.MXDomain,
		"Rate="+saved.MaxConnectionRate+" MaxConn="+strconv.Itoa(saved.MaxConcurrent))
	writeJSON(w, http.StatusOK, map[string]any{
		"rule":        saved,
		"kumomta_lua": s.tier1.RenderKumoMTAShapingLua(),
	})
}

func (s *Server) handleAdminIngestPostmaster(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:queues:mutate", false)
	if !ok {
		return
	}
	var req tier1ops.PostmasterMetric
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed Postmaster payload.")
		return
	}
	saved, err := s.tier1.IngestPostmaster(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "postmaster_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.postmaster.ingested", saved.Domain, "Rep="+saved.DomainReputation)
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleAdminIngestSNDS(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:queues:mutate", false)
	if !ok {
		return
	}
	var req tier1ops.SNDSMetric
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed SNDS payload.")
		return
	}
	saved, err := s.tier1.IngestSNDS(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "snds_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.snds.ingested", saved.IPAddress,
		"Color="+saved.Color+" Traps="+strconv.Itoa(saved.SpamTrapHits))
	writeJSON(w, http.StatusOK, saved)
}

// --- 3. UU PDP 3x24h Breach War Room, DSAR Certificates, Legal Hold & Status Publisher ---

func (s *Server) handleAdminPrivacyOverview(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:privacy:read", false); !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"active_breaches": s.tier1.ActiveBreachCount(),
		"breaches":        s.tier1.ListBreaches(),
		"dsar_requests":   s.tier1.ListDSARs(),
		"legal_holds":     s.tier1.ListLegalHolds(),
		"incidents":       s.tier1.ListIncidents(false),
	})
}

func (s *Server) handleAdminDeclareBreach(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:privacy:manage", true)
	if !ok {
		return
	}
	var req struct {
		Title              string   `json:"title"`
		Severity           string   `json:"severity"`
		AffectedWorkspaces []string `json:"affected_workspaces"`
		ExposedDataTypes   []string `json:"exposed_data_types"`
		Summary            string   `json:"summary"`
		MitigationSteps    string   `json:"mitigation_steps"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed breach declaration JSON.")
		return
	}
	br, err := s.tier1.DeclareBreach(req.Title, req.Severity, req.AffectedWorkspaces, req.ExposedDataTypes, req.Summary, req.MitigationSteps, admin.Email)
	if err != nil {
		writeError(w, http.StatusBadRequest, "breach_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.uupdp.breach_declared", br.ID,
		"Severity="+br.Severity+" Deadline72h="+br.StatutoryDeadline.Format("2006-01-02T15:04Z"))
	writeJSON(w, http.StatusCreated, br)
}

func (s *Server) handleAdminUpdateBreach(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:privacy:manage", false)
	if !ok {
		return
	}
	id := r.PathValue("id")
	var req struct {
		NotifiedSubjects bool   `json:"notified_subjects"`
		NotifiedKomdigi  bool   `json:"notified_komdigi"`
		NotifiedBSSN     bool   `json:"notified_bssn"`
		Status           string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed breach update JSON.")
		return
	}
	updated, err := s.tier1.UpdateBreachNotifications(id, req.NotifiedSubjects, req.NotifiedKomdigi, req.NotifiedBSSN, req.Status)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.uupdp.breach_updated", updated.ID,
		"Komdigi="+strconv.FormatBool(updated.NotifiedKomdigi)+" BSSN="+strconv.FormatBool(updated.NotifiedBSSN)+" Status="+updated.Status)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleAdminCreateDSAR(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:privacy:read", false)
	if !ok {
		return
	}
	var req struct {
		WorkspaceID  string `json:"workspace_id"`
		SubjectEmail string `json:"subject_email"`
		RequestType  string `json:"request_type"`
		Regime       string `json:"regime"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed DSAR payload.")
		return
	}
	created, err := s.tier1.CreateDSAR(req.WorkspaceID, req.SubjectEmail, req.RequestType, req.Regime)
	if err != nil {
		writeError(w, http.StatusBadRequest, "dsar_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.dsar.created", created.ID,
		"Workspace="+created.WorkspaceID+" Type="+created.RequestType+" Regime="+created.Regime)
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleAdminFulfillDSAR(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:privacy:manage", true)
	if !ok {
		return
	}
	id := r.PathValue("id")
	res, err := s.tier1.FulfillDSAR(id, admin.Email)
	if err != nil {
		if strings.Contains(err.Error(), "legal_hold_active") {
			s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.dsar.blocked_legal_hold", id, err.Error())
			writeError(w, http.StatusConflict, "legal_hold_active", err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, "dsar_error", err.Error())
		return
	}
	// If erasure succeeded, also erase from audiences/suppressions for the target workspace
	if res.RequestType == "erasure" {
		_ = s.audiences.EraseDSARByEmail(res.WorkspaceID, res.SubjectEmail, r.RemoteAddr)
		s.store.RemoveSuppression(res.WorkspaceID, res.SubjectEmail)
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.dsar.fulfilled", res.ID,
		"Cert="+res.CertificateID+" Proof="+res.ErasureProofSHA256[:16])
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleAdminCreateLegalHold(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:privacy:manage", true)
	if !ok {
		return
	}
	var req struct {
		WorkspaceID   string `json:"workspace_id"`
		Authority     string `json:"authority"`
		ReferenceCode string `json:"reference_code"`
		Reason        string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed Legal Hold payload.")
		return
	}
	lh, err := s.tier1.CreateLegalHold(req.WorkspaceID, req.Authority, req.ReferenceCode, req.Reason, admin.Email)
	if err != nil {
		writeError(w, http.StatusBadRequest, "legal_hold_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.legal_hold.placed", lh.ID,
		"Workspace="+lh.WorkspaceID+" Authority="+lh.Authority+" Ref="+lh.ReferenceCode)
	writeJSON(w, http.StatusCreated, lh)
}

func (s *Server) handleAdminLiftLegalHold(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:privacy:manage", true)
	if !ok {
		return
	}
	id := r.PathValue("id")
	lh, err := s.tier1.LiftLegalHold(id, admin.Email)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.legal_hold.lifted", lh.ID, "Workspace="+lh.WorkspaceID)
	writeJSON(w, http.StatusOK, lh)
}

func (s *Server) handleAdminPublishIncident(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:incidents:publish", false)
	if !ok {
		return
	}
	var req struct {
		Title              string   `json:"title"`
		Message            string   `json:"message"`
		Severity           string   `json:"severity"`
		AffectedComponents []string `json:"affected_components"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed incident payload.")
		return
	}
	inc, err := s.tier1.PublishIncident(req.Title, req.Message, req.Severity, req.AffectedComponents, admin.Email)
	if err != nil {
		writeError(w, http.StatusBadRequest, "incident_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.incident.published", inc.ID, "Severity="+inc.Severity+" Title="+inc.Title)
	writeJSON(w, http.StatusCreated, inc)
}

func (s *Server) handleAdminResolveIncident(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:incidents:publish", false)
	if !ok {
		return
	}
	id := r.PathValue("id")
	inc, err := s.tier1.ResolveIncident(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.incident.resolved", inc.ID, "Resolved")
	writeJSON(w, http.StatusOK, inc)
}

// --- 4. FIDO2 / WebAuthn Hardware Passkeys ---

func (s *Server) handleAdminListPasskeys(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:security:read", false); !ok {
		return
	}
	items := s.adminSec.ListPasskeys()
	writeJSON(w, http.StatusOK, map[string]any{"count": len(items), "items": items})
}

func (s *Server) handleAdminRegisterPasskey(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:security:manage", true)
	if !ok {
		return
	}
	var req struct {
		AdminEmail string   `json:"admin_email"`
		Label      string   `json:"label"`
		Transports []string `json:"transports"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed passkey payload.")
		return
	}
	if strings.TrimSpace(req.AdminEmail) == "" {
		req.AdminEmail = admin.Email
	}
	pk, err := s.adminSec.RegisterPasskey(req.AdminEmail, req.Label, req.Transports)
	if err != nil {
		writeError(w, http.StatusBadRequest, "passkey_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.passkey.registered", pk.ID, "Owner="+pk.AdminEmail+" Label="+pk.Label)
	writeJSON(w, http.StatusCreated, pk)
}

func (s *Server) handleAdminRevokePasskey(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:security:manage", true)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !s.adminSec.RevokePasskey(id) {
		writeError(w, http.StatusNotFound, "not_found", "Passkey not found.")
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.passkey.revoked", id, "Hardware credential revoked")
	writeJSON(w, http.StatusOK, map[string]any{"revoked": true, "id": id})
}
