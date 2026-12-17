package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/send-it/sendit-core/internal/automations"
	"github.com/send-it/sendit-core/internal/enterprise"
	"github.com/send-it/sendit-core/internal/store"
)

func (s *Server) registerPhase4Routes(mux *http.ServeMux) {
	// Event-Triggered Drip Automations
	mux.HandleFunc("GET /v1/automations", s.handleListAutomations)
	mux.HandleFunc("POST /v1/automations", s.handleCreateAutomation)
	mux.HandleFunc("POST /v1/automations/events", s.handleTriggerAutomationEvent)
	mux.HandleFunc("GET /v1/automations/runs", s.handleListAutomationRuns)

	// Enterprise Compliance, Hash-Chained Audit Log, SSO/SAML, Residency & BYOIP
	mux.HandleFunc("GET /v1/enterprise/audit-logs", s.handleListAuditLogs)
	mux.HandleFunc("GET /v1/enterprise/audit-logs/verify", s.handleVerifyAuditChain)
	mux.HandleFunc("GET /v1/enterprise/sso", s.handleGetSSO)
	mux.HandleFunc("PUT /v1/enterprise/sso", s.handleConfigureSSO)
	mux.HandleFunc("GET /v1/enterprise/residency", s.handleGetResidency)
	mux.HandleFunc("PUT /v1/enterprise/residency", s.handleUpdateResidency)
	mux.HandleFunc("POST /v1/enterprise/byoip", s.handleRegisterBYOIP)

	// Indonesia Coretax e-Faktur Export (PMK 131/2024: 11% effective PPN)
	mux.HandleFunc("POST /v1/billing/efaktur", s.handleGenerateEFaktur)

	// Async AI/LLM Quarantine Adjudicator Integration
	mux.HandleFunc("POST /v1/quarantine/{id}/adjudicate", s.handleAdjudicateQuarantine)
}

// --- Drip Automations ---

func (s *Server) handleListAutomations(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "campaigns:write")
	if !ok {
		return
	}
	items := s.automations.ListWorkflows(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{"count": len(items), "items": items})
}

func (s *Server) handleCreateAutomation(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "campaigns:write")
	if !ok {
		return
	}
	var req struct {
		Name         string             `json:"name"`
		TriggerEvent string             `json:"trigger_event"`
		Steps        []automations.Step `json:"steps"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed automation payload.")
		return
	}
	wf, err := s.automations.CreateWorkflow(principal.WorkspaceID, req.Name, req.TriggerEvent, req.Steps)
	if err != nil {
		writeError(w, http.StatusBadRequest, "automation_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "automation.created", wf.ID, "Trigger: "+wf.TriggerEvent)
	writeJSON(w, http.StatusCreated, wf)
}

func (s *Server) handleTriggerAutomationEvent(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "emails:send")
	if !ok {
		return
	}
	var req struct {
		Event      string            `json:"event"`
		Recipient  string            `json:"recipient"`
		Properties map[string]string `json:"properties"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Event) == "" || strings.TrimSpace(req.Recipient) == "" {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Fields 'event' and 'recipient' are required.")
		return
	}

	runs := s.automations.TriggerEvent(principal.WorkspaceID, req.Event, req.Recipient, req.Properties,
		func(from, to, subject, htmlBody, textBody string) (string, string, string) {
			if from == "" {
				from = "Send-It Automation <no-reply@send-it.io>"
			}
			res, code, err := s.processSingleEmail(r.Context(), principal, sendEmailRequest{
				Stream:  "tx-default",
				From:    from,
				To:      []string{to},
				Subject: subject,
				HTML:    htmlBody,
				Text:    textBody,
			}, "")
			if err != nil {
				return "", "skipped", err.Error()
			}
			if code == http.StatusUnprocessableEntity {
				return "", "blocked", "Blocked by Send-It Guard"
			}
			msgID, _ := res["id"].(string)
			st, _ := res["status"].(string)
			return msgID, "executed", st
		},
	)
	writeJSON(w, http.StatusAccepted, map[string]any{
		"event":          req.Event,
		"triggered_runs": len(runs),
		"runs":           runs,
	})
}

func (s *Server) handleListAutomationRuns(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "campaigns:write")
	if !ok {
		return
	}
	items := s.automations.ListRuns(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{"count": len(items), "items": items})
}

// --- Enterprise Compliance, SSO, Residency & BYOIP ---

func (s *Server) handleListAuditLogs(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	items := s.enterprise.ListAudits(principal.WorkspaceID)
	valid, total, brokenAt := s.enterprise.VerifyAuditChain(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{
		"chain_valid": valid,
		"count":       total,
		"broken_at":   brokenAt,
		"items":       items,
	})
}

func (s *Server) handleVerifyAuditChain(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	valid, total, brokenAt := s.enterprise.VerifyAuditChain(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{
		"workspace_id": principal.WorkspaceID,
		"chain_valid":  valid,
		"entries":      total,
		"broken_at":    brokenAt,
		"algorithm":    "SHA-256",
	})
}

func (s *Server) handleGetSSO(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "keys:manage")
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sso": s.enterprise.GetSSO(principal.WorkspaceID)})
}

func (s *Server) handleConfigureSSO(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "keys:manage")
	if !ok {
		return
	}
	var req struct {
		Provider        string `json:"provider"`
		EntityID        string `json:"entity_id"`
		SSOURL          string `json:"sso_url"`
		CertFingerprint string `json:"cert_fingerprint"`
		EnforceSSO      bool   `json:"enforce_sso"`
		SCIMEnabled     bool   `json:"scim_enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed SSO payload.")
		return
	}
	cfg, scimPlain, err := s.enterprise.ConfigureSSO(principal.WorkspaceID, req.Provider, req.EntityID, req.SSOURL, req.CertFingerprint, req.EnforceSSO, req.SCIMEnabled)
	if err != nil {
		writeError(w, http.StatusBadRequest, "sso_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "sso.configured", cfg.Provider, "EntityID="+cfg.EntityID)
	writeJSON(w, http.StatusOK, map[string]any{
		"sso":        cfg,
		"scim_token": scimPlain, // Shown ONCE when SCIM enabled
	})
}

func (s *Server) handleGetResidency(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, s.enterprise.GetResidency(principal.WorkspaceID))
}

func (s *Server) handleUpdateResidency(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "domains:manage")
	if !ok {
		return
	}
	var req struct {
		PrimaryRegion     string `json:"primary_region"`
		ZeroRetentionOTPs bool   `json:"zero_retention_otps"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed residency payload.")
		return
	}
	res, err := s.enterprise.UpdateResidency(principal.WorkspaceID, req.PrimaryRegion, req.ZeroRetentionOTPs)
	if err != nil {
		writeError(w, http.StatusBadRequest, "residency_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "residency.updated", res.PrimaryRegion, "Regime="+res.ComplianceRegime)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleRegisterBYOIP(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "domains:manage")
	if !ok {
		return
	}
	var req struct {
		CIDR   string `json:"cidr"`
		ASN    int    `json:"asn"`
		Region string `json:"region"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed BYOIP payload.")
		return
	}
	p, err := s.enterprise.RegisterBYOIP(principal.WorkspaceID, req.CIDR, req.ASN, req.Region)
	if err != nil {
		writeError(w, http.StatusBadRequest, "byoip_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "byoip.registered", p.CIDR, "Region="+p.Region)
	writeJSON(w, http.StatusCreated, p)
}

// --- Indonesia Coretax e-Faktur Export ---

func (s *Server) handleGenerateEFaktur(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	var req struct {
		InvoiceNumber string `json:"invoice_number"`
		BuyerNPWP     string `json:"buyer_npwp"`
		BuyerName     string `json:"buyer_name"`
		HargaJualIDR  int64  `json:"harga_jual_idr"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed e-Faktur request.")
		return
	}
	if req.HargaJualIDR == 0 {
		inv := s.billing.CalculateInvoice(principal.WorkspaceID)
		if inv.Currency == "IDR" {
			req.HargaJualIDR = inv.SubtotalMinor + inv.OverageMinor
		}
	}
	ef, err := enterprise.GenerateCoreTaxEFaktur(req.InvoiceNumber, req.BuyerNPWP, req.BuyerName, req.HargaJualIDR)
	if err != nil {
		writeError(w, http.StatusBadRequest, "efaktur_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "billing.efaktur_exported", ef.InvoiceNumber, "NPWP="+ef.BuyerNPWP16)
	writeJSON(w, http.StatusOK, ef)
}

// --- Async AI Quarantine Adjudication ---

func (s *Server) handleAdjudicateQuarantine(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "guard:manage")
	if !ok {
		return
	}
	targetID := r.PathValue("id")
	var found *store.QuarantineItem
	for _, item := range s.store.ListQuarantine(principal.WorkspaceID) {
		if item.ID == targetID {
			cp := item
			found = &cp
			break
		}
	}
	if found == nil {
		writeError(w, http.StatusNotFound, "not_found", "Quarantine item not found.")
		return
	}

	// If Python FastAPI ai-adjudicator is configured, query it; otherwise run contextual fallback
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
					s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "quarantine.adjudicated", found.ID, "Provider=python_ai_adjudicator")
					writeJSON(w, http.StatusOK, out)
					return
				}
			}
		}
	}

	rec := "escalate"
	en := "Ambiguous gray-zone email; recommend manual Security Ops verification."
	idText := "Email zona abu-abu; disarankan tinjauan manual oleh tim Security Ops."
	if found.AIPhishScore >= 0.75 || found.SpamScore >= 7.5 {
		rec = "block"
		en = "High phishing/spam risk detected; recommend confirming permanent block."
		idText = "Risiko phishing/spam tinggi terdeteksi; disarankan konfirmasi blokir permanen."
	} else if found.AIPhishScore < 0.45 && found.SpamScore < 6.0 {
		rec = "release"
		en = "Low phishing probability with benign context; safe to release."
		idText = "Probabilitas phishing rendah dengan konteks wajar; aman dilepas ke MTA."
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "quarantine.adjudicated", found.ID, "Recommendation="+rec)
	writeJSON(w, http.StatusOK, map[string]any{
		"quarantine_id":  found.ID,
		"recommendation": rec,
		"provider":       "builtin_contextual_fallback",
		"explanation_en": en,
		"explanation_id": idText,
	})
}
