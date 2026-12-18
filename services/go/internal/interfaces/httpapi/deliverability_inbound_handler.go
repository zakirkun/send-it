package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/send-it/sendit-core/internal/application/dto"
	"github.com/send-it/sendit-core/internal/infrastructure/guard"
	"github.com/send-it/sendit-core/internal/modules/audience"
	"github.com/send-it/sendit-core/internal/modules/inbound"
)

func (s *Server) registerDeliverabilityAndInboundRoutes(mux *http.ServeMux) {
	// Dedicated IP Pools & 30-Day Automated Warmup
	mux.HandleFunc("GET /v1/ip-pools", s.handleListIPPools)
	mux.HandleFunc("POST /v1/ip-pools/dedicated", s.handleProvisionDedicatedIP)
	mux.HandleFunc("POST /v1/ip-pools/{ip}/warmup/advance", s.handleAdvanceIPWarmup)
	mux.HandleFunc("POST /v1/ip-pools/{ip}/drain", s.handleDrainIP)
	mux.HandleFunc("GET /v1/ip-pools/kumomta-config", s.handleExportKumoConfig)

	// Deliverability Command Center (RBL Watchdog, DMARC RUA XML, FBL/Bounce Collector)
	mux.HandleFunc("POST /v1/deliverability/rbl-check", s.handleRBLCheck)
	mux.HandleFunc("POST /v1/deliverability/dmarc-rua", s.handleIngestDMARCRUA)
	mux.HandleFunc("GET /v1/deliverability/dmarc-rua", s.handleListDMARCRUA)
	mux.HandleFunc("POST /v1/deliverability/feedback", s.handleRecordFeedback)
	mux.HandleFunc("GET /v1/deliverability/reputation", s.handleGetReputation)

	// Dynamic Segments & A/B Split Campaigns
	mux.HandleFunc("POST /v1/audiences/{id}/segments/evaluate", s.handleEvaluateSegment)
	mux.HandleFunc("POST /v1/campaigns/{id}/ab-setup", s.handleConfigureABTest)
	mux.HandleFunc("POST /v1/campaigns/{id}/ab-winner", s.handlePickABWinner)

	// Agency Multi-Tenancy / Client Sub-Accounts
	mux.HandleFunc("GET /v1/workspaces", s.handleListWorkspaces)
	mux.HandleFunc("POST /v1/workspaces", s.handleCreateWorkspace)
	mux.HandleFunc("POST /v1/workspaces/{id}/issue-key", s.handleIssueSubAccountKey)

	// Inbound Email-to-Webhook MIME Parser (Guard Protected)
	mux.HandleFunc("POST /v1/inbound/parse", s.handleInboundParse)
	mux.HandleFunc("GET /v1/inbound/messages", s.handleListInboundMessages)
}

func (s *Server) handleListIPPools(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	list := s.ipPools.List(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{"count": len(list), "items": list})
}

func (s *Server) handleProvisionDedicatedIP(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "domains:manage")
	if !ok {
		return
	}
	var req dto.ProvisionDedicatedIPRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed JSON body.")
		return
	}
	ipRec, err := s.ipPools.ProvisionDedicatedIP(principal.WorkspaceID, req.IPAddress, req.PTRHostname, req.AutoOverflow)
	if err != nil {
		writeError(w, http.StatusBadRequest, "ip_pool_error", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, ipRec)
}

func (s *Server) handleAdvanceIPWarmup(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "domains:manage")
	if !ok {
		return
	}
	rec, err := s.ipPools.AdvanceWarmupDay(principal.WorkspaceID, r.PathValue("ip"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleDrainIP(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "domains:manage")
	if !ok {
		return
	}
	rec, err := s.ipPools.SetStatusForWorkspace(principal.WorkspaceID, r.PathValue("ip"), "draining")
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "ip_pool.drained", rec.IP, "Dedicated IP drained by workspace")
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleExportKumoConfig(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "domains:manage")
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, s.ipPools.ExportKumoMTAPolicyForWorkspace(principal.WorkspaceID))
}

func (s *Server) handleRBLCheck(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "guard:check")
	if !ok {
		return
	}
	var req dto.RBLCheckRequest
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Target) == "" {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Field 'target' (IPv4 or domain) is required.")
		return
	}
	report, err := s.deliverability.CheckRBL(r.Context(), req.Target)
	if err != nil {
		writeError(w, http.StatusBadRequest, "rbl_error", err.Error())
		return
	}
	if report.ListedCount > 0 {
		if report.TargetType == "ipv4" {
			// Only update status if the checked IP is a dedicated IP owned by this workspace (prevent cross-tenant DoS).
			_, _ = s.ipPools.SetStatusForWorkspace(principal.WorkspaceID, report.Target, "blacklisted")
		}
		s.webhooks.Emit(principal.WorkspaceID, "guard.rbl_alert", map[string]any{
			"target":       report.Target,
			"listed_count": report.ListedCount,
			"hits":         report.Hits,
		})
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handleIngestDMARCRUA(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "domains:manage")
	if !ok {
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 5<<20))
	if err != nil || len(raw) == 0 {
		writeError(w, http.StatusBadRequest, "invalid_payload", "DMARC RUA XML payload is required.")
		return
	}
	xmlBytes := raw
	if strings.HasPrefix(strings.TrimSpace(string(raw)), "{") {
		var wrapper dto.DMARCRUAWrapperRequest
		if json.Unmarshal(raw, &wrapper) == nil && wrapper.XML != "" {
			xmlBytes = []byte(wrapper.XML)
		}
	}
	summary, err := s.deliverability.ParseDMARCRUA(principal.WorkspaceID, xmlBytes)
	if err != nil {
		writeError(w, http.StatusBadRequest, "dmarc_parse_error", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, summary)
}

func (s *Server) handleListDMARCRUA(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	list := s.deliverability.ListDMARCReports(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{"count": len(list), "items": list})
}

func (s *Server) handleRecordFeedback(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "guard:manage")
	if !ok {
		return
	}
	var req dto.RecordFeedbackRequest
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Recipient) == "" {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Field 'recipient' is required.")
		return
	}
	ev, snap, shouldSuppress := s.deliverability.ClassifyAndRecordFeedback(
		principal.WorkspaceID, req.Recipient, req.RFCStatus, req.FeedbackType, req.ISP, req.DeliveredBaseline,
	)
	if shouldSuppress {
		s.messages.AddSuppression(principal.WorkspaceID, ev.Recipient, ev.EventType, ev.RFCStatus)
		_ = s.guard.AddSuppression(r.Context(), principal.WorkspaceID, ev.Recipient, ev.EventType)
	}
	if ev.EventType == "spam_complaint" {
		s.webhooks.Emit(principal.WorkspaceID, "email.complained", map[string]any{
			"recipient":          ev.Recipient,
			"isp":                ev.ISP,
			"complaint_rate_pct": snap.ComplaintRatePct,
		})
	} else if ev.EventType == "hard_bounce" {
		s.webhooks.Emit(principal.WorkspaceID, "email.hard_bounced", map[string]any{
			"recipient":  ev.Recipient,
			"rfc_status": ev.RFCStatus,
		})
	}
	if snap.CircuitBreakerTrip {
		s.webhooks.Emit(principal.WorkspaceID, "guard.circuit_breaker_triggered", map[string]any{
			"workspace_id":       principal.WorkspaceID,
			"complaint_rate_pct": snap.ComplaintRatePct,
			"bounce_rate_pct":    snap.BounceRatePct,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"event":           ev,
		"reputation":      snap,
		"auto_suppressed": shouldSuppress,
	})
}

func (s *Server) handleGetReputation(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, s.deliverability.GetReputation(principal.WorkspaceID))
}

func (s *Server) handleEvaluateSegment(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "contacts:write")
	if !ok {
		return
	}
	var req dto.EvaluateSegmentRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed segment rules payload.")
		return
	}
	matched, err := s.audiences.EvaluateSegment(principal.WorkspaceID, r.PathValue("id"), req.Rules)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	emails := make([]string, 0, len(matched))
	for _, c := range matched {
		emails = append(emails, c.Email)
	}
	writeJSON(w, http.StatusOK, audience.Segment{
		WorkspaceID:   principal.WorkspaceID,
		AudienceID:    r.PathValue("id"),
		Name:          req.Name,
		Rules:         req.Rules,
		MatchedCount:  len(matched),
		MatchedEmails: emails,
		CreatedAt:     time.Now().UTC(),
	})
}

func (s *Server) handleConfigureABTest(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "campaigns:write")
	if !ok {
		return
	}
	var req dto.ConfigureABTestRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed A/B setup payload.")
		return
	}
	cfg, err := s.campaigns.ConfigureABTest(principal.WorkspaceID, r.PathValue("id"), req.Metric, req.VariantA, req.VariantB)
	if err != nil {
		writeError(w, http.StatusBadRequest, "ab_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handlePickABWinner(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "campaigns:write")
	if !ok {
		return
	}
	var req dto.PickABWinnerRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed A/B stats payload.")
		return
	}
	cfg, err := s.campaigns.PickABWinner(principal.WorkspaceID, r.PathValue("id"), req.SentA, req.OpensA, req.ClicksA, req.SentB, req.OpensB, req.ClicksB)
	if err != nil {
		writeError(w, http.StatusBadRequest, "ab_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handleListWorkspaces(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	items := s.workspaces.ListByParent(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{"count": len(items), "items": items})
}

func (s *Server) handleCreateWorkspace(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "keys:manage")
	if !ok {
		return
	}
	var req dto.CreateWorkspaceRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed JSON body.")
		return
	}
	ws, err := s.workspaces.CreateSubAccount(principal.WorkspaceID, req.Name, req.Env, req.DataRegion, req.DailyQuotaCap)
	if err != nil {
		writeError(w, http.StatusBadRequest, "workspace_error", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, ws)
}

func (s *Server) handleIssueSubAccountKey(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "keys:manage")
	if !ok {
		return
	}
	sub, found := s.workspaces.Get(principal.WorkspaceID, r.PathValue("id"))
	if !found {
		writeError(w, http.StatusNotFound, "not_found", "Sub-account workspace not found.")
		return
	}
	// Never escalate sub-account tier above the parent workspace's current Trust Tier.
	subTier := "T1"
	if principal.TrustTier == "T0" {
		subTier = "T0"
	}
	subScopes := append([]string(nil), principal.Scopes...)
	if len(subScopes) == 0 {
		subScopes = []string{"emails:send", "emails:read", "guard:check"}
	}
	meta, plaintext, err := s.apiKeys.IssueKey(sub.ID, subTier, sub.Name+" Primary Key", "api", "sk_live_", subScopes, nil)
	if err != nil {
		writeError(w, http.StatusBadRequest, "key_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "workspace.subaccount_key_issued", sub.ID, "Tier="+subTier)
	writeJSON(w, http.StatusCreated, map[string]any{
		"workspace": sub,
		"key":       meta,
		"plaintext": plaintext,
	})
}

func (s *Server) handleInboundParse(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "emails:send")
	if !ok {
		return
	}
	var req dto.ParseInboundMIMERequest
	if err := decodeJSONWithLimit(w, r, 15<<20, &req); err != nil || strings.TrimSpace(req.RawMIME) == "" {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Field 'raw_mime' is required.")
		return
	}
	parsed, err := inbound.ParseRawMIME(principal.WorkspaceID, req.RawMIME)
	if err != nil {
		writeError(w, http.StatusBadRequest, "mime_parse_error", err.Error())
		return
	}

	attMeta := make([]guard.AttachmentMeta, 0, len(parsed.Attachments))
	for _, a := range parsed.Attachments {
		attMeta = append(attMeta, guard.AttachmentMeta{
			Filename:    a.Filename,
			ContentType: a.ContentType,
			SizeBytes:   a.SizeBytes,
		})
	}
	if verdict, gErr := s.guard.Evaluate(r.Context(), guard.EvaluateRequest{
		WorkspaceID: principal.WorkspaceID,
		TrustTier:   principal.TrustTier,
		StreamType:  "transactional",
		From:        parsed.From,
		To:          parsed.To,
		Subject:     parsed.Subject,
		HTML:        parsed.HTMLBody,
		Text:        parsed.TextBody,
		Attachments: attMeta,
		DryRun:      true,
	}); gErr == nil {
		parsed.GuardVerdict = verdict.Verdict
		parsed.SpamScore = verdict.SpamScore
		parsed.AIPhishScore = verdict.AIPhishScore
	}

	s.inbound.Save(parsed)
	s.webhooks.Emit(principal.WorkspaceID, "inbound.received", map[string]any{
		"inbound_id":    parsed.ID,
		"from":          parsed.From,
		"subject":       parsed.Subject,
		"guard_verdict": parsed.GuardVerdict,
		"attachments":   len(parsed.Attachments),
	})
	writeJSON(w, http.StatusCreated, parsed)
}

func (s *Server) handleListInboundMessages(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "emails:read")
	if !ok {
		return
	}
	items := s.inbound.List(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{"count": len(items), "items": items})
}
