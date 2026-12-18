package httpapi

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/send-it/sendit-core/internal/application/dto"
	"github.com/send-it/sendit-core/internal/modules/engagement"
)

func (s *Server) registerEngagementAndAlertsRoutes(mux *http.ServeMux) {
	// 1. Hosted Branded Preference Center
	mux.HandleFunc("GET /v1/preferences-config", s.handleGetPreferenceConfig)
	mux.HandleFunc("PUT /v1/preferences-config", s.handleUpdatePreferenceConfig)
	mux.HandleFunc("POST /v1/preferences/token", s.handleMintPreferenceToken)
	mux.HandleFunc("GET /v1/preferences/{token}", s.handlePublicGetPreferences)
	mux.HandleFunc("PUT /v1/preferences/{token}", s.handlePublicSavePreferences)

	// 2. Contact 360°, Engagement Scoring (0-100) & Automated Sunset Policy
	mux.HandleFunc("GET /v1/engagement/contacts", s.handleListEngagementContacts)
	mux.HandleFunc("POST /v1/engagement/events", s.handleRecordEngagementEvent)
	mux.HandleFunc("PUT /v1/engagement/sunset-policy", s.handleUpdateSunsetPolicy)
	mux.HandleFunc("POST /v1/engagement/sunset-run", s.handleRunAutoSunset)

	// 3. Proactive Workspace Alert Rules (Slack / Discord / Telegram / Webhook / Email)
	mux.HandleFunc("GET /v1/alerts", s.handleListAlerts)
	mux.HandleFunc("POST /v1/alerts", s.handleCreateAlert)
	mux.HandleFunc("PUT /v1/alerts/{id}", s.handleUpdateAlert)
	mux.HandleFunc("DELETE /v1/alerts/{id}", s.handleDeleteAlert)
	mux.HandleFunc("POST /v1/alerts/{id}/test", s.handleTestAlert)

	// 4. Deliverability Health Coach (0-100 Actionable Bilingual Fix-It Advisor)
	mux.HandleFunc("GET /v1/deliverability/coach", s.handleDeliverabilityCoach)
}

func (s *Server) handleGetPreferenceConfig(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	cfg := s.engagement.GetPreferenceConfig(principal.WorkspaceID)
	sampleTok, _ := s.engagement.GeneratePreferenceToken(principal.WorkspaceID, "vip@nusantara.co.id")
	writeJSON(w, http.StatusOK, map[string]any{
		"config":       cfg,
		"sample_token": sampleTok,
		"sample_path":  "/preferences/" + sampleTok,
	})
}

func (s *Server) handleUpdatePreferenceConfig(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "campaigns:write")
	if !ok {
		return
	}
	var req engagement.PreferenceCenterConfig
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed preference config JSON.")
		return
	}
	req.WorkspaceID = principal.WorkspaceID
	saved, err := s.engagement.UpdatePreferenceConfig(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "preference_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "preferences.config_updated", saved.BrandName, "Topics updated")
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleMintPreferenceToken(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "campaigns:write")
	if !ok {
		return
	}
	var req dto.MintPreferenceTokenRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Field 'email' is required.")
		return
	}
	tok, err := s.engagement.GeneratePreferenceToken(principal.WorkspaceID, req.Email)
	if err != nil {
		writeError(w, http.StatusBadRequest, "token_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"email": strings.ToLower(strings.TrimSpace(req.Email)),
		"token": tok,
		"path":  "/preferences/" + tok,
	})
}

func (s *Server) handlePublicGetPreferences(w http.ResponseWriter, r *http.Request) {
	wsID, email, err := s.engagement.VerifyPreferenceToken(r.PathValue("token"))
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid_preference_token", err.Error())
		return
	}
	cfg, pref := s.engagement.GetSubscriberPreference(wsID, email)
	writeJSON(w, http.StatusOK, map[string]any{
		"config":     cfg,
		"preference": pref,
	})
}

func (s *Server) handlePublicSavePreferences(w http.ResponseWriter, r *http.Request) {
	wsID, email, err := s.engagement.VerifyPreferenceToken(r.PathValue("token"))
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid_preference_token", err.Error())
		return
	}
	var req dto.PublicSavePreferencesRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed preference update JSON.")
		return
	}
	saved := s.engagement.SaveSubscriberPreference(wsID, email, req.SubscribedTopics, req.Frequency, req.GlobalUnsubscribed)
	if saved.GlobalUnsubscribed {
		_ = s.audiences.MarkUnsubscribed(wsID, email, "preference_center_rfc8058", r.RemoteAddr)
		s.messages.AddSuppression(wsID, email, "unsubscribe", "")
		_ = s.guard.AddSuppression(r.Context(), wsID, email, "unsubscribe")
		s.enterprise.AppendAudit(wsID, "subscriber:"+email, "preferences.global_unsubscribe", email, "Synced to UU PDP Consent Ledger & Suppression")
	} else {
		// Re-subscribing clears prior "unsubscribe" suppressions while preserving hard_bounce/spam_complaint/spam_trap (S4-07).
		if sup, exists := s.messages.GetSuppression(wsID, email); exists && sup.Reason == "unsubscribe" {
			s.messages.RemoveSuppression(wsID, email)
			_ = s.guard.RemoveSuppression(r.Context(), wsID, email)
		}
		s.enterprise.AppendAudit(wsID, "subscriber:"+email, "preferences.updated", email, "Frequency="+saved.Frequency)
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleListEngagementContacts(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	tier := r.URL.Query().Get("tier")
	items := s.engagement.ListContactsEngagement(principal.WorkspaceID, tier)
	policy := s.engagement.GetSunsetPolicy(principal.WorkspaceID)
	coldCount := 0
	for _, c := range s.engagement.ListContactsEngagement(principal.WorkspaceID, "cold") {
		if !c.AutoSunsetted {
			coldCount++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"count":             len(items),
		"active_cold_count": coldCount,
		"sunset_policy":     policy,
		"items":             items,
	})
}

func (s *Server) handleRecordEngagementEvent(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "campaigns:write")
	if !ok {
		return
	}
	var req dto.RecordEngagementEventRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed engagement event payload.")
		return
	}
	updated, err := s.engagement.RecordEngagementEvent(principal.WorkspaceID, req.Email, req.FullName, req.EventType, req.Detail)
	if err != nil {
		writeError(w, http.StatusBadRequest, "engagement_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleUpdateSunsetPolicy(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "campaigns:write")
	if !ok {
		return
	}
	var req engagement.SunsetPolicy
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed sunset policy JSON.")
		return
	}
	req.WorkspaceID = principal.WorkspaceID
	saved := s.engagement.UpdateSunsetPolicy(req)
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleRunAutoSunset(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "campaigns:write")
	if !ok {
		return
	}
	emails, policy := s.engagement.RunAutoSunset(principal.WorkspaceID)
	if policy.Action == "suppress" {
		for _, em := range emails {
			s.messages.AddSuppression(principal.WorkspaceID, em, "auto_sunset_unengaged", "")
			_ = s.guard.AddSuppression(r.Context(), principal.WorkspaceID, em, "auto_sunset_unengaged")
		}
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "engagement.auto_sunset_run", policy.Action, strings.Join(emails, ","))
	writeJSON(w, http.StatusOK, map[string]any{
		"sunsetted_count":  len(emails),
		"sunsetted_emails": emails,
		"policy":           policy,
	})
}

func (s *Server) handleListAlerts(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	rules, dels := s.engagement.ListAlerts(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{
		"rules_count": len(rules),
		"rules":       rules,
		"deliveries":  dels,
	})
}

func (s *Server) handleCreateAlert(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "webhooks:manage")
	if !ok {
		return
	}
	var req engagement.AlertRule
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed alert rule JSON.")
		return
	}
	req.WorkspaceID = principal.WorkspaceID
	created, err := s.engagement.CreateAlertRule(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "alert_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "alert.rule_created", created.ID, created.TriggerType+" -> "+created.Channel)
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateAlert(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "webhooks:manage")
	if !ok {
		return
	}
	var req dto.UpdateAlertRuleRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed alert update JSON.")
		return
	}
	updated, err := s.engagement.UpdateAlertRule(principal.WorkspaceID, r.PathValue("id"), req.Enabled, req.ThresholdPct)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteAlert(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "webhooks:manage")
	if !ok {
		return
	}
	if !s.engagement.DeleteAlertRule(principal.WorkspaceID, r.PathValue("id")) {
		writeError(w, http.StatusNotFound, "not_found", "Alert rule not found.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleTestAlert(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "webhooks:manage")
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	del, err := s.engagement.DispatchTestAlert(ctx, principal.WorkspaceID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, del)
}

func (s *Server) handleDeliverabilityCoach(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	doms := s.domains.List(principal.WorkspaceID)
	verifiedCount := 0
	enforcedDMARC := false
	for _, d := range doms {
		if d.IsVerified || d.OnboardingStatus == "approved_live" {
			verifiedCount++
		}
		if strings.EqualFold(d.DMARCPolicy, "quarantine") || strings.EqualFold(d.DMARCPolicy, "reject") {
			enforcedDMARC = true
		}
	}
	rep := s.deliverability.GetReputation(principal.WorkspaceID)
	coldActive := 0
	for _, c := range s.engagement.ListContactsEngagement(principal.WorkspaceID, "cold") {
		if !c.AutoSunsetted {
			coldActive++
		}
	}
	rules, _ := s.engagement.ListAlerts(principal.WorkspaceID)
	activeAlerts := 0
	for _, rl := range rules {
		if rl.Enabled {
			activeAlerts++
		}
	}

	report := engagement.ComputeHealthReport(engagement.HealthCoachInput{
		WorkspaceID:         principal.WorkspaceID,
		TotalDomains:        len(doms),
		VerifiedDomains:     verifiedCount,
		EnforcedDMARC:       enforcedDMARC,
		BounceRatePct:       rep.BounceRatePct,
		ComplaintRatePct:    rep.ComplaintRatePct,
		ColdContactsCount:   coldActive,
		SunsetPolicyEnabled: s.engagement.GetSunsetPolicy(principal.WorkspaceID).Enabled,
		ActiveAlertsCount:   activeAlerts,
	})
	writeJSON(w, http.StatusOK, report)
}
