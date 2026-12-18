package httpapi

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/send-it/sendit-core/internal/application/dto"
	"github.com/send-it/sendit-core/internal/infrastructure/dns"
	"github.com/send-it/sendit-core/internal/infrastructure/guard"
	"github.com/send-it/sendit-core/internal/infrastructure/mta"
	"github.com/send-it/sendit-core/internal/infrastructure/ratelimit"
	"github.com/send-it/sendit-core/internal/modules/apikey"
	"github.com/send-it/sendit-core/internal/modules/customerportal"
	"github.com/send-it/sendit-core/internal/modules/domainonboarding"
	"github.com/send-it/sendit-core/internal/modules/messaging"
)

func (s *Server) registerMessagingRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /v1/status", s.handlePublicStatus)

	// Email & Guard APIs
	mux.HandleFunc("POST /v1/emails", s.handleSendEmail)
	mux.HandleFunc("POST /v1/emails/batch", s.handleBatchSend)
	mux.HandleFunc("POST /v1/guard/check", s.handleGuardCheck)
	mux.HandleFunc("GET /v1/logs", s.handleListLogs)

	// Trust Score & Circuit Breaker APIs
	mux.HandleFunc("GET /v1/trust", s.handleGetTrust)
	mux.HandleFunc("POST /v1/trust/unfreeze", s.handleUnfreezeTrust)

	// Quarantine APIs
	mux.HandleFunc("GET /v1/quarantine", s.handleListQuarantine)
	mux.HandleFunc("POST /v1/quarantine/{id}/release", s.handleReleaseQuarantine)
	mux.HandleFunc("POST /v1/quarantine/{id}/block", s.handleBlockQuarantine)

	// Suppression APIs
	mux.HandleFunc("GET /v1/suppressions", s.handleListSuppressions)
	mux.HandleFunc("POST /v1/suppressions", s.handleAddSuppression)
	mux.HandleFunc("DELETE /v1/suppressions/{email}", s.handleRemoveSuppression)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	guardStatus := "ok"
	if err := s.guard.Health(r.Context()); err != nil {
		guardStatus = "degraded: " + err.Error()
	}
	writeJSON(w, http.StatusOK, dto.HealthStatusResponse{
		Service:     "ingest-api",
		Phase:       "v1.0-enterprise",
		Status:      "ok",
		GuardEngine: guardStatus,
		MailDriver:  s.mailer.Driver(),
		MTARelay:    s.mailer.Driver() != mta.DriverNoop,
	})
}

func (s *Server) handleSendEmail(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "emails:send")
	if !ok {
		return
	}
	if !s.enforceRateLimit(w, principal, 1) {
		return
	}

	tp := s.messages.GetTrustProfile(principal.WorkspaceID, principal.TrustTier)
	if tp.AutoFrozen {
		writeError(w, http.StatusUnprocessableEntity, "workspace_frozen", tp.FreezeReason)
		return
	}

	idemKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if existing, found := s.messages.LookupIdempotency(principal.WorkspaceID, idemKey); found {
		writeJSON(w, http.StatusOK, map[string]any{
			"id":         existing.MessageID,
			"status":     existing.Status,
			"idempotent": true,
			"created_at": existing.CreatedAt.UTC().Format(time.RFC3339Nano),
		})
		return
	}

	var req dto.SendEmailRequest
	if err := decodeJSONWithLimit(w, r, 5<<20, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed JSON request body.")
		return
	}
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", err.Error())
		return
	}

	result, httpCode, err := s.processSingleEmail(r.Context(), principal, req, idemKey)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "guard_unavailable", "Send-It Guard engine is temporarily unreachable.")
		return
	}
	writeJSON(w, httpCode, result)
}

func (s *Server) handleBatchSend(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "emails:send")
	if !ok {
		return
	}
	tp := s.messages.GetTrustProfile(principal.WorkspaceID, principal.TrustTier)
	if tp.AutoFrozen {
		writeError(w, http.StatusUnprocessableEntity, "workspace_frozen", tp.FreezeReason)
		return
	}

	var req dto.BatchSendRequest
	if err := decodeJSONWithLimit(w, r, 15<<20, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed JSON batch payload.")
		return
	}
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", err.Error())
		return
	}
	if !s.enforceRateLimit(w, principal, len(req.Messages)) {
		return
	}

	results := make([]map[string]any, 0, len(req.Messages))
	counts := map[string]int{"queued": 0, "quarantined": 0, "blocked": 0, "suppressed": 0, "invalid": 0}

	for idx, msg := range req.Messages {
		if strings.TrimSpace(msg.From) == "" || len(msg.To) == 0 || strings.TrimSpace(msg.Subject) == "" {
			counts["invalid"]++
			results = append(results, map[string]any{
				"index":  idx,
				"status": "invalid",
				"error":  "from, to, and subject are required",
			})
			continue
		}
		res, code, err := s.processSingleEmail(r.Context(), principal, msg, "")
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "guard_unavailable", "Send-It Guard engine is temporarily unreachable.")
			return
		}
		status := "queued"
		if code == http.StatusUnprocessableEntity {
			status = "blocked"
		} else if st, ok := res["status"].(string); ok {
			status = st
		}
		counts[status]++
		results = append(results, map[string]any{
			"index":       idx,
			"http_status": code,
			"status":      status,
			"result":      res,
		})
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"total":   len(req.Messages),
		"summary": counts,
		"results": results,
	})
}

func (s *Server) processSingleEmail(ctx context.Context, principal apikey.Principal, req dto.SendEmailRequest, idemKey string) (map[string]any, int, error) {
	if req.Stream == "" {
		req.Stream = "tx-default"
	}

	// Apply isolated Message Stream policies (e.g., ZeroBodyRetention on tx-otp)
	streamType := "transactional"
	if stCfg, ok := s.customerPortal.GetStream(principal.WorkspaceID, req.Stream); ok {
		streamType = stCfg.StreamType
		if stCfg.ZeroBodyRetention {
			req.Options.ZeroBodyRetention = true
		}
	} else if strings.HasPrefix(strings.ToLower(req.Stream), "mkt") || strings.Contains(strings.ToLower(req.Stream), "broadcast") {
		streamType = "broadcast"
	}

	// Render Versioned Multi-Locale Template when template_id is supplied
	var renderedMeta map[string]any
	if strings.TrimSpace(req.TemplateID) != "" {
		rendered, err := s.customerPortal.RenderTemplate(principal.WorkspaceID, req.TemplateID, req.Locale, req.TemplateVersion, req.Variables)
		if err != nil {
			return map[string]any{
				"error": map[string]any{
					"code":    "template_render_error",
					"message": err.Error(),
				},
			}, http.StatusBadRequest, nil
		}
		if strings.TrimSpace(req.Subject) == "" {
			req.Subject = rendered.Subject
		}
		req.HTML = rendered.HTMLBody
		req.Text = rendered.TextBody
		renderedMeta = map[string]any{
			"template_id": rendered.TemplateID,
			"version":     rendered.Version,
			"locale":      rendered.LocaleUsed,
		}
	}

	// Native Scheduled Send (send_at RFC 3339 future timestamp up to 72h)
	if strings.TrimSpace(req.SendAt) != "" {
		sendAt, err := time.Parse(time.RFC3339, strings.TrimSpace(req.SendAt))
		if err != nil {
			return map[string]any{
				"error": map[string]any{
					"code":    "invalid_send_at",
					"message": "send_at must be a valid RFC3339 timestamp (e.g. 2026-12-20T09:00:00Z).",
				},
			}, http.StatusBadRequest, nil
		}
		sch, err := s.customerPortal.ScheduleEmail(customerportal.ScheduledEmail{
			WorkspaceID: principal.WorkspaceID,
			Stream:      req.Stream,
			From:        req.From,
			To:          req.To,
			Subject:     req.Subject,
			HTML:        req.HTML,
			Text:        req.Text,
			TemplateID:  req.TemplateID,
			Locale:      req.Locale,
			Variables:   req.Variables,
			SendAt:      sendAt,
		})
		if err != nil {
			return map[string]any{
				"error": map[string]any{
					"code":    "schedule_error",
					"message": err.Error(),
				},
			}, http.StatusBadRequest, nil
		}
		return map[string]any{
			"id":           sch.ID,
			"scheduled_id": sch.ID,
			"status":       "scheduled",
			"stream":       sch.Stream,
			"send_at":      sch.SendAt.Format(time.RFC3339),
			"template":     renderedMeta,
		}, http.StatusAccepted, nil
	}

	// Virtual Email Testing Sandbox / Catch-All Inbox (safe dev capture, zero real egress)
	if req.Options.Sandbox || strings.HasPrefix(strings.ToLower(req.Stream), "sandbox") {
		verdict, _ := s.guard.Evaluate(ctx, guard.EvaluateRequest{
			WorkspaceID: principal.WorkspaceID,
			TrustTier:   principal.TrustTier,
			StreamType:  streamType,
			GuardMode:   req.Options.GuardMode,
			From:        req.From,
			To:          req.To,
			Subject:     req.Subject,
			HTML:        req.HTML,
			Text:        req.Text,
			Headers:     req.Headers,
			Attachments: req.Attachments,
			DryRun:      true,
		})
		captured := s.customerPortal.CaptureSandbox(customerportal.SandboxMessage{
			WorkspaceID:  principal.WorkspaceID,
			Stream:       req.Stream,
			From:         req.From,
			To:           req.To,
			Subject:      req.Subject,
			HTMLBody:     req.HTML,
			TextBody:     req.Text,
			Headers:      req.Headers,
			GuardVerdict: verdict.Verdict,
			GuardGrade:   verdict.Grade,
			SpamScore:    verdict.SpamScore,
			AIPhishScore: verdict.AIPhishScore,
		})
		return map[string]any{
			"id":            captured.ID,
			"sandbox_id":    captured.ID,
			"status":        "sandbox_captured",
			"stream":        captured.Stream,
			"html_bytes":    captured.HTMLBytes,
			"gmail_clipped": captured.GmailClipped,
			"links":         captured.Links,
			"guard":         verdict,
			"template":      renderedMeta,
			"created_at":    captured.CreatedAt.Format(time.RFC3339Nano),
		}, http.StatusAccepted, nil
	}

	// Domain Onboarding Sending Gate
	if senderDom := extractSenderDomain(req.From); senderDom != "" {
		dom, exists := s.domains.GetByDomainName(principal.WorkspaceID, senderDom)
		enforceApproval := strings.EqualFold(os.Getenv("ENFORCE_DOMAIN_APPROVAL"), "true")
		if !exists {
			if enforceApproval {
				return map[string]any{
					"error": map[string]any{
						"code":              "domain_not_approved",
						"message":           "Sending domain '" + senderDom + "' is not registered or approved in this workspace.",
						"onboarding_status": "unregistered",
					},
				}, http.StatusForbidden, nil
			}
		} else {
			if dom.OnboardingStatus == domainonboarding.StatusSuspended || dom.OnboardingStatus == domainonboarding.StatusRejected {
				return map[string]any{
					"error": map[string]any{
						"code":              "domain_not_approved",
						"message":           "Sending domain '" + senderDom + "' is " + dom.OnboardingStatus + ": " + dom.RejectionReason,
						"onboarding_status": dom.OnboardingStatus,
					},
				}, http.StatusForbidden, nil
			}
			if enforceApproval && dom.OnboardingStatus != domainonboarding.StatusApprovedLive {
				return map[string]any{
					"error": map[string]any{
						"code":              "domain_not_approved",
						"message":           "Sending domain '" + senderDom + "' must complete DNS verification and Admin approval before sending.",
						"onboarding_status": dom.OnboardingStatus,
					},
				}, http.StatusForbidden, nil
			}
		}
	}

	// Local + Admin Suppression Registry Check (ensures admin-added spam traps & DSAR erasures always block)
	for _, rcpt := range req.To {
		if sup, suppressed := s.messages.GetSuppression(principal.WorkspaceID, rcpt); suppressed {
			msgID := messaging.NewMessageID()
			now := time.Now().UTC()
			s.messages.SaveRecord(messaging.MessageRecord{
				ID: msgID, WorkspaceID: principal.WorkspaceID, Stream: req.Stream,
				From: req.From, To: req.To, Subject: req.Subject, Status: "suppressed",
				GuardVerdict: "suppressed", DeliveryBackend: "suppressed",
				ZeroBodyRetention: req.Options.ZeroBodyRetention, CreatedAt: now,
			}, idemKey)
			s.webhooks.Emit(principal.WorkspaceID, "email.suppressed", map[string]any{
				"message_id": msgID, "to": req.To, "reason": sup.Reason,
			})
			return map[string]any{
				"id":         msgID,
				"status":     "suppressed",
				"reason":     sup.Reason,
				"stream":     req.Stream,
				"created_at": now.Format(time.RFC3339Nano),
			}, http.StatusAccepted, nil
		}
	}

	// Emergency Kill Switch Gate
	ksBlocked, ksKey, ksReason, forceSESFailover := s.governance.CheckSendAllowed(streamType, req.To)
	if ksBlocked {
		return map[string]any{
			"error": map[string]any{
				"code":       "killswitch_active",
				"killswitch": ksKey,
				"message":    "Outbound send deferred by active SRE Kill Switch (" + ksKey + "): " + ksReason,
			},
		}, http.StatusServiceUnavailable, nil
	}

	verdict, err := s.guard.Evaluate(ctx, guard.EvaluateRequest{
		WorkspaceID: principal.WorkspaceID,
		TrustTier:   principal.TrustTier,
		StreamType:  streamType,
		GuardMode:   req.Options.GuardMode,
		From:        req.From,
		To:          req.To,
		Subject:     req.Subject,
		HTML:        req.HTML,
		Text:        req.Text,
		Headers:     req.Headers,
		Attachments: req.Attachments,
		DryRun:      false,
	})
	if err != nil {
		s.logger.Error("guard evaluation error", "error", err)
		return nil, http.StatusServiceUnavailable, err
	}

	// Guard Policy Studio: live shadow (dry-run) logging & enforced custom policy rules
	ruleEval := s.governance.EvaluateCustomRules(principal.WorkspaceID, req.From, req.Subject, req.Text, req.HTML)
	if ruleEval.MatchedEnforce {
		verdict.SpamScore += ruleEval.ScoreBoost
		if ruleEval.Action == "block" {
			verdict.Verdict = "block"
			verdict.Grade = "F"
			verdict.TriggerLayer = "L3_policy_studio:" + ruleEval.RuleName
		} else if verdict.Verdict == "pass" {
			verdict.Verdict = "quarantine"
			verdict.Grade = "D"
			verdict.TriggerLayer = "L3_policy_studio:" + ruleEval.RuleName
		}
	}

	msgID := messaging.NewMessageID()
	backend := s.mailer.Driver()
	if backend == mta.DriverNoop {
		backend = "kumomta"
	}
	if forceSESFailover {
		backend = "aws_ses_failover"
	} else if (principal.TrustTier == "T0" || principal.TrustTier == "T1") && backend == mta.DriverKumoMTA {
		backend = "kumomta->aws_ses"
	}

	status := "queued"
	switch verdict.Verdict {
	case "block":
		status = "blocked"
	case "quarantine":
		status = "quarantined"
	case "suppressed":
		status = "suppressed"
	}

	now := time.Now().UTC()
	s.messages.SaveRecord(messaging.MessageRecord{
		ID:                msgID,
		WorkspaceID:       principal.WorkspaceID,
		Stream:            req.Stream,
		From:              req.From,
		To:                req.To,
		Subject:           req.Subject,
		Status:            status,
		GuardVerdict:      verdict.Verdict,
		SpamScore:         verdict.SpamScore,
		AIPhishScore:      verdict.AIPhishScore,
		AIThreatCategory:  verdict.AIThreatCategory,
		DeliveryBackend:   backend,
		ZeroBodyRetention: req.Options.ZeroBodyRetention,
		CreatedAt:         now,
	}, idemKey)

	// Record Rich Activity Timeline (redacts preview automatically when ZeroBodyRetention is true)
	s.customerPortal.RecordActivity(customerportal.MessageActivity{
		MessageID:         msgID,
		WorkspaceID:       principal.WorkspaceID,
		Stream:            req.Stream,
		From:              req.From,
		To:                req.To,
		Subject:           req.Subject,
		HTMLPreview:       req.HTML,
		TextPreview:       req.Text,
		ZeroBodyRetention: req.Options.ZeroBodyRetention,
		DeliveryBackend:   backend,
		GuardVerdict:      verdict.Verdict,
		SpamScore:         verdict.SpamScore,
		Status:            status,
		Timeline: []customerportal.ActivityEvent{
			{Stage: "accepted", Detail: "Accepted on stream " + req.Stream + " via " + principal.KeyPrefix, Timestamp: now},
			{Stage: "guard_evaluated", Detail: "Verdict=" + verdict.Verdict + " Grade=" + verdict.Grade, Timestamp: now},
			{Stage: "routed_" + status, Detail: "Backend=" + backend, Timestamp: now},
		},
		CreatedAt: now,
	})

	switch verdict.Verdict {
	case "block":
		tp, newlyFrozen := s.messages.RecordGuardHardBlock(principal.WorkspaceID, principal.TrustTier, verdict.TriggerLayer)
		s.webhooks.Emit(principal.WorkspaceID, "guard.blocked", map[string]any{
			"message_id":    msgID,
			"trigger_layer": verdict.TriggerLayer,
			"spam_score":    verdict.SpamScore,
			"ai_phish":      verdict.AIPhishScore,
			"trust_score":   tp.TrustScore,
		})
		if newlyFrozen {
			s.webhooks.Emit(principal.WorkspaceID, "guard.circuit_breaker_triggered", map[string]any{
				"workspace_id": principal.WorkspaceID,
				"reason":       tp.FreezeReason,
				"trust_score":  tp.TrustScore,
			})
		}
		return map[string]any{
			"error": map[string]any{
				"code":        "guard_blocked",
				"message":     "Message blocked by Send-It Guard before touching egress IPs.",
				"message_id":  msgID,
				"guard":       verdict,
				"trust_score": tp.TrustScore,
				"auto_frozen": tp.AutoFrozen,
			},
		}, http.StatusUnprocessableEntity, nil

	case "quarantine":
		qHTML := req.HTML
		qText := req.Text
		if req.Options.ZeroBodyRetention {
			qHTML = ""
			qText = "[redacted: zero_body_retention stream]"
		}
		qItem := s.messages.AddQuarantine(messaging.QuarantineItem{
			MessageID:        msgID,
			WorkspaceID:      principal.WorkspaceID,
			Stream:           req.Stream,
			TrustTier:        principal.TrustTier,
			From:             req.From,
			To:               req.To,
			Subject:          req.Subject,
			HTMLBody:         qHTML,
			TextBody:         qText,
			Headers:          req.Headers,
			TriggerLayer:     verdict.TriggerLayer,
			SpamScore:        verdict.SpamScore,
			AIPhishScore:     verdict.AIPhishScore,
			AIThreatCategory: verdict.AIThreatCategory,
		})
		s.webhooks.Emit(principal.WorkspaceID, "guard.quarantined", map[string]any{
			"message_id":    msgID,
			"quarantine_id": qItem.ID,
			"trigger_layer": verdict.TriggerLayer,
		})
		return map[string]any{
			"id":            msgID,
			"quarantine_id": qItem.ID,
			"status":        "quarantined",
			"stream":        req.Stream,
			"guard":         verdict,
			"created_at":    now.Format(time.RFC3339Nano),
		}, http.StatusAccepted, nil

	case "suppressed":
		s.webhooks.Emit(principal.WorkspaceID, "email.suppressed", map[string]any{
			"message_id": msgID,
			"to":         req.To,
		})
		return map[string]any{
			"id":         msgID,
			"status":     "suppressed",
			"stream":     req.Stream,
			"guard":      verdict,
			"created_at": now.Format(time.RFC3339Nano),
		}, http.StatusAccepted, nil
	}

	if streamType == "broadcast" {
		s.billing.RecordUsage(principal.WorkspaceID, "mkt", int64(len(req.To)))
	} else {
		s.billing.RecordUsage(principal.WorkspaceID, "tx", int64(len(req.To)))
	}
	if s.mailer.Driver() != mta.DriverNoop {
		go s.dispatchNative(msgID, principal.WorkspaceID, req.Stream, principal.TrustTier, req.From, req.To, req.Subject, req.Text, req.HTML, req.Headers)
	}
	s.webhooks.Emit(principal.WorkspaceID, "email.accepted", map[string]any{
		"message_id": msgID,
		"stream":     req.Stream,
		"to":         req.To,
		"backend":    backend,
	})

	return map[string]any{
		"id":               msgID,
		"status":           status,
		"stream":           req.Stream,
		"delivery_backend": backend,
		"guard":            verdict,
		"created_at":       now.Format(time.RFC3339Nano),
	}, http.StatusAccepted, nil
}

func (s *Server) dispatchNative(msgID, workspaceID, stream, trustTier, from string, to []string, subject, textBody, htmlBody string, headers map[string]string) {
	sendCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	res, sendErr := s.mailer.Send(sendCtx, mta.Message{
		From:      from,
		To:        to,
		Subject:   subject,
		TextBody:  textBody,
		HTMLBody:  htmlBody,
		Stream:    stream,
		TrustTier: trustTier,
		Headers:   headers,
	})
	if sendErr != nil {
		s.logger.Warn("native linux mail delivery failed", "message_id", msgID, "driver", s.mailer.Driver(), "error", sendErr)
		s.webhooks.Emit(workspaceID, "email.deferred", map[string]any{
			"message_id": msgID,
			"error":      sendErr.Error(),
		})
		return
	}
	s.logger.Info("native linux mail dispatched", "message_id", msgID, "driver", res.Driver, "remote", res.RemoteHost, "dkim_signed", res.DKIMSigned)
	s.webhooks.Emit(workspaceID, "email.sent", map[string]any{
		"message_id":  msgID,
		"driver":      res.Driver,
		"remote_host": res.RemoteHost,
		"dkim_signed": res.DKIMSigned,
	})
}

func (s *Server) handleGuardCheck(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "guard:check")
	if !ok {
		return
	}
	var req dto.GuardCheckRequest
	if err := decodeJSONWithLimit(w, r, 5<<20, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed JSON request body.")
		return
	}
	if req.StreamType == "" {
		req.StreamType = "broadcast"
	}
	recipients := []string{"sample@gmail.com"}
	if strings.TrimSpace(req.To) != "" {
		recipients = []string{req.To}
	}

	verdict, err := s.guard.Evaluate(r.Context(), guard.EvaluateRequest{
		WorkspaceID: principal.WorkspaceID,
		TrustTier:   principal.TrustTier,
		StreamType:  req.StreamType,
		From:        req.From,
		To:          recipients,
		Subject:     req.Subject,
		HTML:        req.HTML,
		Text:        req.Text,
		Headers:     req.Headers,
		Attachments: req.Attachments,
		DryRun:      true,
	})
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "guard_unavailable", "Send-It Guard engine is temporarily unreachable.")
		return
	}
	s.billing.RecordUsage(principal.WorkspaceID, "guard_check", 1)

	var dnsReport *dns.AuditResult
	if req.CheckDNS {
		audit := dns.InspectDomain(r.Context(), req.From)
		dnsReport = &audit
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"deliverability_score": verdict.DeliverabilityScore,
		"grade":                verdict.Grade,
		"predicted_verdict":    verdict.Verdict,
		"guard":                verdict,
		"dns_audit":            dnsReport,
	})
}

func (s *Server) handleListLogs(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "emails:read")
	if !ok {
		return
	}
	records := s.messages.ListByWorkspace(principal.WorkspaceID, 50)
	tp := s.messages.GetTrustProfile(principal.WorkspaceID, principal.TrustTier)
	writeJSON(w, http.StatusOK, map[string]any{
		"workspace_id": principal.WorkspaceID,
		"trust_tier":   tp.TrustTier,
		"trust_score":  tp.TrustScore,
		"auto_frozen":  tp.AutoFrozen,
		"count":        len(records),
		"items":        records,
	})
}

func (s *Server) handleGetTrust(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "guard:check")
	if !ok {
		return
	}
	tp := s.messages.GetTrustProfile(principal.WorkspaceID, principal.TrustTier)
	limit, burst := ratelimit.PerMinuteLimit(tp.TrustTier)
	writeJSON(w, http.StatusOK, map[string]any{
		"profile":          tp,
		"per_minute_limit": limit,
		"burst_capacity":   burst,
	})
}

func (s *Server) handleUnfreezeTrust(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "guard:manage")
	if !ok {
		return
	}
	cur := s.messages.GetTrustProfile(principal.WorkspaceID, principal.TrustTier)
	if cur.AdminFrozen {
		writeError(w, http.StatusForbidden, "admin_freeze_locked", "Workspace was frozen by Trust & Safety / KYC Compliance and requires admin review to unfreeze.")
		return
	}
	if sub := s.billing.GetSubscription(principal.WorkspaceID); sub.Status == "chargeback_frozen" {
		writeError(w, http.StatusForbidden, "chargeback_frozen", "Workspace is frozen due to a billing chargeback and cannot self-unfreeze.")
		return
	}
	tp := s.messages.UnfreezeWorkspace(principal.WorkspaceID, principal.TrustTier)
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "unfrozen",
		"profile": tp,
	})
}

func (s *Server) handleListQuarantine(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "guard:check")
	if !ok {
		return
	}
	items := s.messages.ListQuarantine(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{"count": len(items), "items": items})
}

func (s *Server) handleReleaseQuarantine(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "guard:manage")
	if !ok {
		return
	}
	id := r.PathValue("id")
	q, err := s.messages.ResolveQuarantine(principal.WorkspaceID, id, "released")
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	if s.mailer.Driver() != mta.DriverNoop {
		go s.dispatchNative(q.MessageID, q.WorkspaceID, q.Stream, q.TrustTier, q.From, q.To, q.Subject, q.TextBody, q.HTMLBody, q.Headers)
	}
	s.webhooks.Emit(principal.WorkspaceID, "guard.quarantine_released", map[string]any{
		"quarantine_id": q.ID,
		"message_id":    q.MessageID,
	})
	writeJSON(w, http.StatusOK, q)
}

func (s *Server) handleBlockQuarantine(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "guard:manage")
	if !ok {
		return
	}
	id := r.PathValue("id")
	q, err := s.messages.ResolveQuarantine(principal.WorkspaceID, id, "blocked")
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, q)
}

func (s *Server) handleListSuppressions(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "guard:check")
	if !ok {
		return
	}
	items := s.messages.ListSuppressions(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{"count": len(items), "items": items})
}

func (s *Server) handleAddSuppression(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "guard:manage")
	if !ok {
		return
	}
	var req dto.AddSuppressionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Valid 'email' is required.")
		return
	}
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", err.Error())
		return
	}
	entry := s.messages.AddSuppression(principal.WorkspaceID, req.Email, req.Reason, req.RFCStatus)
	_ = s.guard.AddSuppression(r.Context(), principal.WorkspaceID, entry.Email, entry.Reason)
	writeJSON(w, http.StatusCreated, entry)
}

func (s *Server) handleRemoveSuppression(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "guard:manage")
	if !ok {
		return
	}
	rawEmail, _ := url.PathUnescape(r.PathValue("email"))
	if !s.messages.RemoveSuppression(principal.WorkspaceID, rawEmail) {
		writeError(w, http.StatusNotFound, "not_found", "Suppression entry not found.")
		return
	}
	_ = s.guard.RemoveSuppression(r.Context(), principal.WorkspaceID, rawEmail)
	writeJSON(w, http.StatusOK, map[string]any{"removed": true, "email": rawEmail})
}
