package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/send-it/sendit-core/internal/application/dto"
	"github.com/send-it/sendit-core/internal/modules/compliance"
)

func (s *Server) registerAdminComplianceRoutes(mux *http.ServeMux) {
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

func (s *Server) handlePublicStatus(w http.ResponseWriter, r *http.Request) {
	active := s.compliance.ListIncidents(true)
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

func (s *Server) handleAdminListKYC(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:kyc:read", false); !ok {
		return
	}
	status := r.URL.Query().Get("status")
	items := s.compliance.ListKYC(status)
	writeJSON(w, http.StatusOK, map[string]any{
		"pending_count": s.compliance.PendingKYCCount(),
		"count":         len(items),
		"items":         items,
	})
}

func (s *Server) handleAdminSubmitKYC(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:kyc:decide", false)
	if !ok {
		return
	}
	var req compliance.KYCApplication
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed KYC payload.")
		return
	}
	created, err := s.compliance.SubmitKYC(req)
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
	var req dto.DecideKYCRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed KYC decision payload.")
		return
	}
	updated, err := s.compliance.DecideKYC(id, req.Decision, req.TargetTier, req.Note, admin.Email)
	if err != nil {
		writeError(w, http.StatusBadRequest, "kyc_decision_error", err.Error())
		return
	}
	if updated.Status == "approved_graduated" {
		s.messages.PromoteTrustTier(updated.WorkspaceID, "T0", updated.GraduatedTier)
	} else if updated.Status == "rejected_banned" {
		frozen := true
		s.messages.SetTrustProfileAdmin(updated.WorkspaceID, "T0", &frozen, "KYC Rejected & Banned: "+req.Note)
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
	writeJSON(w, http.StatusOK, compliance.CheckBrandLookalike(domain))
}

func (s *Server) handleAdminQueuesAndRadar(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:queues:read", false); !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"mail_driver":     s.mailer.Driver(),
		"queues":          s.compliance.ListQueues(),
		"traffic_shaping": s.compliance.ListTrafficShaping(),
		"kumomta_lua":     s.compliance.RenderKumoMTAShapingLua(),
		"postmaster":      s.compliance.ListPostmaster(),
		"snds":            s.compliance.ListSNDS(),
	})
}

func (s *Server) handleAdminMutateQueue(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:queues:mutate", true)
	if !ok {
		return
	}
	action := r.PathValue("action")
	var req dto.MutateKumoQueueRequest
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.QueueName) == "" {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Field 'queue_name' is required.")
		return
	}
	updated, err := s.compliance.MutateQueue(req.QueueName, action)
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
	var req compliance.TrafficShapingRule
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed shaping rule payload.")
		return
	}
	saved, err := s.compliance.UpsertTrafficShaping(req, admin.Email)
	if err != nil {
		writeError(w, http.StatusBadRequest, "shaping_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.kumomta.shaping_updated", saved.MXDomain,
		"Rate="+saved.MaxConnectionRate+" MaxConn="+strconv.Itoa(saved.MaxConcurrent))
	writeJSON(w, http.StatusOK, map[string]any{
		"rule":        saved,
		"kumomta_lua": s.compliance.RenderKumoMTAShapingLua(),
	})
}

func (s *Server) handleAdminIngestPostmaster(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:queues:mutate", false)
	if !ok {
		return
	}
	var req compliance.PostmasterMetric
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed Postmaster payload.")
		return
	}
	saved, err := s.compliance.IngestPostmaster(req)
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
	var req compliance.SNDSMetric
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed SNDS payload.")
		return
	}
	saved, err := s.compliance.IngestSNDS(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "snds_error", err.Error())
		return
	}
	// Automatically drain IP in ipPools when Microsoft SNDS turns red or trap alarm fires (S4-09).
	if strings.EqualFold(saved.Color, "red") || saved.TrapAlarm {
		_, _ = s.ipPools.SetStatus(saved.IPAddress, "draining")
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.snds.ingested", saved.IPAddress,
		"Color="+saved.Color+" Traps="+strconv.Itoa(saved.SpamTrapHits))
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleAdminPrivacyOverview(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:privacy:read", false); !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"active_breaches": s.compliance.ActiveBreachCount(),
		"breaches":        s.compliance.ListBreaches(),
		"dsar_requests":   s.compliance.ListDSARs(),
		"legal_holds":     s.compliance.ListLegalHolds(),
		"incidents":       s.compliance.ListIncidents(false),
	})
}

func (s *Server) handleAdminDeclareBreach(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:privacy:manage", true)
	if !ok {
		return
	}
	var req dto.DeclareBreachRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed breach declaration JSON.")
		return
	}
	br, err := s.compliance.DeclareBreach(req.Title, req.Severity, req.AffectedWorkspaces, req.ExposedDataTypes, req.Summary, req.MitigationSteps, admin.Email)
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
	var req dto.UpdateBreachNotificationsRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed breach update JSON.")
		return
	}
	updated, err := s.compliance.UpdateBreachNotifications(id, req.NotifiedSubjects, req.NotifiedKomdigi, req.NotifiedBSSN, req.Status)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.uupdp.breach_updated", updated.ID,
		"Komdigi="+strconv.FormatBool(updated.NotifiedKomdigi)+" BSSN="+strconv.FormatBool(updated.NotifiedBSSN)+" Status="+updated.Status)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleAdminCreateDSAR(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:privacy:manage", false)
	if !ok {
		return
	}
	var req dto.CreateDSARRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed DSAR payload.")
		return
	}
	created, err := s.compliance.CreateDSAR(req.WorkspaceID, req.SubjectEmail, req.RequestType, req.Regime)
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
	res, err := s.compliance.FulfillDSAR(id, admin.Email)
	if err != nil {
		if strings.Contains(err.Error(), "legal_hold_active") {
			s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.dsar.blocked_legal_hold", id, err.Error())
			writeError(w, http.StatusConflict, "legal_hold_active", err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, "dsar_error", err.Error())
		return
	}
	if res.RequestType == "erasure" {
		_ = s.audiences.EraseDSARByEmail(res.WorkspaceID, res.SubjectEmail, r.RemoteAddr)
		_ = s.messages.ScrubSubjectPII(res.WorkspaceID, res.SubjectEmail)
		_ = s.customerPortal.ScrubSubjectPII(res.WorkspaceID, res.SubjectEmail)
		_ = s.engagement.ScrubSubjectPII(res.WorkspaceID, res.SubjectEmail)
		// Permanently suppress the erased subject so future sends are blocked (never RemoveSuppression!).
		s.messages.AddSuppression(res.WorkspaceID, res.SubjectEmail, "dsar_erasure", "")
		_ = s.guard.AddSuppression(r.Context(), res.WorkspaceID, res.SubjectEmail, "dsar_erasure")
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
	var req dto.CreateLegalHoldRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed Legal Hold payload.")
		return
	}
	lh, err := s.compliance.CreateLegalHold(req.WorkspaceID, req.Authority, req.ReferenceCode, req.Reason, admin.Email)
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
	lh, err := s.compliance.LiftLegalHold(id, admin.Email)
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
	var req dto.PublishStatusIncidentRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed incident payload.")
		return
	}
	inc, err := s.compliance.PublishIncident(req.Title, req.Message, req.Severity, req.AffectedComponents, admin.Email)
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
	inc, err := s.compliance.ResolveIncident(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.incident.resolved", inc.ID, "Resolved")
	writeJSON(w, http.StatusOK, inc)
}

func (s *Server) handleAdminListPasskeys(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:security:read", false); !ok {
		return
	}
	items := s.adminAuth.ListPasskeys()
	writeJSON(w, http.StatusOK, map[string]any{"count": len(items), "items": items})
}

func (s *Server) handleAdminRegisterPasskey(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.authenticateAdmin(w, r, "admin:security:manage", true)
	if !ok {
		return
	}
	var req dto.RegisterPasskeyRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed passkey payload.")
		return
	}
	if strings.TrimSpace(req.AdminEmail) == "" {
		req.AdminEmail = admin.Email
	}
	pk, err := s.adminAuth.RegisterPasskey(req.AdminEmail, req.Label, req.Transports)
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
	if !s.adminAuth.RevokePasskey(id) {
		writeError(w, http.StatusNotFound, "not_found", "Passkey not found.")
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, admin.Email, "admin.passkey.revoked", id, "Hardware credential revoked")
	writeJSON(w, http.StatusOK, map[string]any{"revoked": true, "id": id})
}
