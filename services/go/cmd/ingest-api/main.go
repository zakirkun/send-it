package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/send-it/sendit-core/internal/adminsec"
	"github.com/send-it/sendit-core/internal/audiences"
	"github.com/send-it/sendit-core/internal/auth"
	"github.com/send-it/sendit-core/internal/automations"
	"github.com/send-it/sendit-core/internal/billing"
	"github.com/send-it/sendit-core/internal/campaigns"
	"github.com/send-it/sendit-core/internal/deliverability"
	"github.com/send-it/sendit-core/internal/dnsaudit"
	"github.com/send-it/sendit-core/internal/domains"
	"github.com/send-it/sendit-core/internal/enterprise"
	"github.com/send-it/sendit-core/internal/guardclient"
	"github.com/send-it/sendit-core/internal/inbound"
	"github.com/send-it/sendit-core/internal/ippools"
	"github.com/send-it/sendit-core/internal/opsguard"
	"github.com/send-it/sendit-core/internal/ratelimit"
	"github.com/send-it/sendit-core/internal/rbac"
	"github.com/send-it/sendit-core/internal/relay"
	"github.com/send-it/sendit-core/internal/store"
	"github.com/send-it/sendit-core/internal/tier1ops"
	"github.com/send-it/sendit-core/internal/tracking"
	"github.com/send-it/sendit-core/internal/userdx"
	"github.com/send-it/sendit-core/internal/userwave2"
	"github.com/send-it/sendit-core/internal/userwave3"
	"github.com/send-it/sendit-core/internal/verifier"
	"github.com/send-it/sendit-core/internal/webhooks"
	"github.com/send-it/sendit-core/internal/workspaces"
)

type Server struct {
	auth             *auth.Store
	guard            guardclient.Evaluator
	store            *store.MemoryStore
	mailer           *relay.Mailer
	limiter          *ratelimit.GCRALimiter
	domains          *domains.Manager
	webhooks         *webhooks.Dispatcher
	verifier         *verifier.Engine
	audiences        *audiences.Manager
	campaigns        *campaigns.Manager
	tracking         *tracking.Signer
	billing          *billing.Manager
	ipPools          *ippools.Manager
	deliverability   *deliverability.Watchdog
	workspaces       *workspaces.Manager
	inbound          *inbound.Store
	automations      *automations.Manager
	enterprise       *enterprise.Manager
	rbac             *rbac.Engine
	adminSec         *adminsec.Manager
	opsGuard         *opsguard.Manager
	tier1            *tier1ops.Manager
	userDX           *userdx.Manager
	userW2           *userwave2.Manager
	userW3           *userwave3.Manager
	aiAdjudicatorURL string
	publicBaseURL    string
	logger           *slog.Logger
}

type sendEmailRequest struct {
	Stream          string                       `json:"stream"`
	From            string                       `json:"from"`
	To              []string                     `json:"to"`
	Subject         string                       `json:"subject"`
	HTML            string                       `json:"html"`
	Text            string                       `json:"text"`
	TemplateID      string                       `json:"template_id,omitempty"`
	TemplateVersion int                          `json:"template_version,omitempty"`
	Locale          string                       `json:"locale,omitempty"`
	Variables       map[string]any               `json:"variables,omitempty"`
	SendAt          string                       `json:"send_at,omitempty"`
	Headers         map[string]string            `json:"headers"`
	Tags            map[string]string            `json:"tags"`
	Attachments     []guardclient.AttachmentMeta `json:"attachments"`
	Options         struct {
		ZeroBodyRetention bool   `json:"zero_body_retention"`
		GuardMode         string `json:"guard_mode"`
		Sandbox           bool   `json:"sandbox"`
	} `json:"options"`
}

type batchSendRequest struct {
	Messages []sendEmailRequest `json:"messages"`
}

type guardCheckRequest struct {
	StreamType  string                       `json:"stream_type"`
	From        string                       `json:"from"`
	To          string                       `json:"to"`
	Subject     string                       `json:"subject"`
	HTML        string                       `json:"html"`
	Text        string                       `json:"text"`
	Headers     map[string]string            `json:"headers"`
	Attachments []guardclient.AttachmentMeta `json:"attachments"`
	CheckDNS    bool                         `json:"check_dns"`
}

func NewServer(
	authStore *auth.Store,
	guard guardclient.Evaluator,
	memStore *store.MemoryStore,
	mailer *relay.Mailer,
	logger *slog.Logger,
) *Server {
	if mailer == nil {
		mailer = relay.New(relay.Config{Driver: relay.DriverNoop})
	}
	publicBase := strings.TrimRight(os.Getenv("PUBLIC_TRACKING_BASE_URL"), "/")
	if publicBase == "" {
		publicBase = "http://localhost:8080"
	}
	return &Server{
		auth:             authStore,
		guard:            guard,
		store:            memStore,
		mailer:           mailer,
		limiter:          ratelimit.NewGCRALimiter(),
		domains:          domains.NewManager(),
		webhooks:         webhooks.NewDispatcher(),
		verifier:         verifier.NewEngine(os.Getenv("MAIL_HOSTNAME")),
		audiences:        audiences.NewManager(),
		campaigns:        campaigns.NewManager(),
		tracking:         tracking.NewSigner(os.Getenv("TRACKING_HMAC_SECRET")),
		billing:          billing.NewManager(),
		ipPools:          ippools.NewManager(),
		deliverability:   deliverability.NewWatchdog(),
		workspaces:       workspaces.NewManager(),
		inbound:          inbound.NewStore(),
		automations:      automations.NewManager(),
		enterprise:       enterprise.NewManager(),
		rbac:             rbac.NewEngine(),
		adminSec:         adminsec.NewManager(),
		opsGuard:         opsguard.NewManager(),
		tier1:            tier1ops.NewManager(),
		userDX:           userdx.NewManager(os.Getenv("USER_SESSION_SECRET")),
		userW2:           userwave2.NewManager(os.Getenv("PREFERENCE_HMAC_SECRET")),
		userW3:           userwave3.NewManager(),
		aiAdjudicatorURL: strings.TrimRight(os.Getenv("AI_ADJUDICATOR_URL"), "/"),
		publicBaseURL:    publicBase,
		logger:           logger,
	}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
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

	// Domain Onboarding & DKIM Wizard APIs (User + Admin)
	s.registerDomainOnboardingRoutes(mux)

	// Signed Webhooks APIs
	mux.HandleFunc("GET /v1/webhooks", s.handleListWebhooks)
	mux.HandleFunc("POST /v1/webhooks", s.handleCreateWebhook)
	mux.HandleFunc("DELETE /v1/webhooks/{id}", s.handleDeleteWebhook)
	mux.HandleFunc("GET /v1/webhooks/deliveries", s.handleListWebhookDeliveries)
	mux.HandleFunc("POST /v1/webhooks/deliveries/{id}/replay", s.handleReplayWebhook)

	// Scoped API Key Management
	mux.HandleFunc("GET /v1/api-keys", s.handleListAPIKeys)
	mux.HandleFunc("POST /v1/api-keys", s.handleCreateAPIKey)
	mux.HandleFunc("DELETE /v1/api-keys/{id}", s.handleRevokeAPIKey)

	// Phase 2: Verifier, Audiences/UU PDP, Templates, Broadcasts, Tracking/RFC 8058 & Billing
	s.registerPhase2Routes(mux)

	// Phase 3: Dedicated IPs & Warmup, RBL/DMARC/FBL Deliverability, Segments/A-B, Agency Sub-Accounts & Inbound MIME
	s.registerPhase3Routes(mux)

	// Phase 4: Drip Automations, Immutable Hash-Chained Audit Log, SSO/SAML, Residency/BYOIP, Coretax e-Faktur & AI Adjudicator
	s.registerPhase4Routes(mux)

	// Internal Admin Panel: Real Dynamic RBAC, Server-Driven Menus (SDUI), TOTP MFA, Step-Up Auth, Sessions & JIT Impersonation
	s.registerAdminPanelRoutes(mux)

	// Customer Console User Wave 1: Customer Auth/MFA, Team RBAC, Onboarding, Virtual Sandbox, Template Studio, Streams, Scheduling & Timeline
	s.registerUserWave1Routes(mux)

	// Customer Console User Wave 2: Hosted Preference Center, Contact 360/Engagement/Auto-Sunset, Proactive Alerts & Deliverability Coach
	s.registerUserWave2Routes(mux)

	// Customer Console User Wave 3: Visual Block Builder, AI STO, Self-Serve FinOps/NPWP/Spend Caps, SIEM Audit Export & MCP Manifest
	s.registerUserWave3Routes(mux)

	return withCORS(mux)
}

func (s *Server) authenticate(w http.ResponseWriter, r *http.Request, requiredScope string) (auth.Principal, bool) {
	authHeader := r.Header.Get("Authorization")
	// Support Customer Portal Sessions (usrsess_...) seamlessly alongside API keys (sk_...)
	if sess, ok := s.userDX.ValidateSession(authHeader); ok {
		principal := auth.Principal{
			WorkspaceID: sess.WorkspaceID,
			TrustTier:   "T2",
			KeyPrefix:   "user:" + sess.Email,
			Scopes:      sess.Scopes,
		}
		if requiredScope != "" && !principal.HasScope(requiredScope) {
			writeError(w, http.StatusForbidden, "insufficient_scope", "Workspace role '"+sess.Role+"' lacks required permission: "+requiredScope)
			return auth.Principal{}, false
		}
		tp := s.store.GetTrustProfile(principal.WorkspaceID, principal.TrustTier)
		principal.TrustTier = tp.TrustTier
		w.Header().Set("X-SendIt-Trust-Tier", principal.TrustTier)
		return principal, true
	}

	principal, ok := s.auth.VerifyBearer(authHeader)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Invalid or missing Bearer API key or customer session.")
		return auth.Principal{}, false
	}
	if !principal.AllowsRemoteAddr(r.RemoteAddr) {
		writeError(w, http.StatusForbidden, "ip_not_allowed", "Request IP is not in this API key's CIDR allowlist.")
		return auth.Principal{}, false
	}
	if requiredScope != "" && !principal.HasScope(requiredScope) {
		writeError(w, http.StatusForbidden, "insufficient_scope", "API key lacks required scope: "+requiredScope)
		return auth.Principal{}, false
	}
	tp := s.store.GetTrustProfile(principal.WorkspaceID, principal.TrustTier)
	principal.TrustTier = tp.TrustTier
	w.Header().Set("X-SendIt-Trust-Tier", principal.TrustTier)
	return principal, true
}

func (s *Server) enforceRateLimit(w http.ResponseWriter, principal auth.Principal, cost int) bool {
	dec := s.limiter.Allow(principal.WorkspaceID, principal.TrustTier, cost)
	w.Header().Set("X-RateLimit-Limit", strconv.Itoa(dec.Limit))
	w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(dec.Remaining))
	w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(dec.ResetUnix, 10))
	if !dec.Allowed {
		w.Header().Set("Retry-After", strconv.FormatInt(dec.RetryAfterSec, 10))
		writeError(w, http.StatusTooManyRequests, "rate_limit_exceeded", "Workspace velocity cap reached. Honor Retry-After or upgrade Trust Tier.")
		return false
	}
	return true
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	guardStatus := "ok"
	if err := s.guard.Health(r.Context()); err != nil {
		guardStatus = "degraded: " + err.Error()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"service":      "ingest-api",
		"phase":        "v1.0-enterprise",
		"status":       "ok",
		"guard_engine": guardStatus,
		"mail_driver":  s.mailer.Driver(),
		"mta_relay":    s.mailer.Driver() != relay.DriverNoop,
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

	tp := s.store.GetTrustProfile(principal.WorkspaceID, principal.TrustTier)
	if tp.AutoFrozen {
		writeError(w, http.StatusUnprocessableEntity, "workspace_frozen", tp.FreezeReason)
		return
	}

	idemKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if existing, found := s.store.LookupIdempotency(principal.WorkspaceID, idemKey); found {
		writeJSON(w, http.StatusOK, map[string]any{
			"id":         existing.MessageID,
			"status":     existing.Status,
			"idempotent": true,
			"created_at": existing.CreatedAt.UTC().Format(time.RFC3339Nano),
		})
		return
	}

	var req sendEmailRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 5<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed JSON request body.")
		return
	}
	if strings.TrimSpace(req.From) == "" || len(req.To) == 0 || (strings.TrimSpace(req.Subject) == "" && strings.TrimSpace(req.TemplateID) == "") {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Fields 'from', 'to', and either 'subject' or 'template_id' are required.")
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
	tp := s.store.GetTrustProfile(principal.WorkspaceID, principal.TrustTier)
	if tp.AutoFrozen {
		writeError(w, http.StatusUnprocessableEntity, "workspace_frozen", tp.FreezeReason)
		return
	}

	var req batchSendRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 15<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed JSON batch payload.")
		return
	}
	if len(req.Messages) == 0 || len(req.Messages) > 1000 {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Batch must contain between 1 and 1000 messages.")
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

func (s *Server) processSingleEmail(ctx context.Context, principal auth.Principal, req sendEmailRequest, idemKey string) (map[string]any, int, error) {
	if req.Stream == "" {
		req.Stream = "tx-default"
	}

	// User Wave 1: Apply isolated Message Stream policies (e.g., ZeroBodyRetention on tx-otp)
	streamType := "transactional"
	if stCfg, ok := s.userDX.GetStream(principal.WorkspaceID, req.Stream); ok {
		streamType = stCfg.StreamType
		if stCfg.ZeroBodyRetention {
			req.Options.ZeroBodyRetention = true
		}
	} else if strings.HasPrefix(strings.ToLower(req.Stream), "mkt") || strings.Contains(strings.ToLower(req.Stream), "broadcast") {
		streamType = "broadcast"
	}

	// User Wave 1: Render Versioned Multi-Locale Template when template_id is supplied
	var renderedMeta map[string]any
	if strings.TrimSpace(req.TemplateID) != "" {
		rendered, err := s.userDX.RenderTemplate(principal.WorkspaceID, req.TemplateID, req.Locale, req.TemplateVersion, req.Variables)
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

	// User Wave 1: Native Scheduled Send (send_at RFC 3339 future timestamp up to 72h)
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
		sch, err := s.userDX.ScheduleEmail(userdx.ScheduledEmail{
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

	// User Wave 1: Virtual Email Testing Sandbox / Catch-All Inbox (safe dev capture, zero real egress)
	if req.Options.Sandbox || strings.HasPrefix(strings.ToLower(req.Stream), "sandbox") {
		verdict, _ := s.guard.Evaluate(ctx, guardclient.EvaluateRequest{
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
		captured := s.userDX.CaptureSandbox(userdx.SandboxMessage{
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

	// Domain Onboarding Sending Gate: block sends from suspended/rejected domains (and unapproved domains when ENFORCE_DOMAIN_APPROVAL=true)
	if senderDom := extractSenderDomain(req.From); senderDom != "" {
		if dom, exists := s.domains.GetByDomainName(principal.WorkspaceID, senderDom); exists {
			if dom.OnboardingStatus == domains.StatusSuspended || dom.OnboardingStatus == domains.StatusRejected {
				return map[string]any{
					"error": map[string]any{
						"code":              "domain_not_approved",
						"message":           "Sending domain '" + senderDom + "' is " + dom.OnboardingStatus + ": " + dom.RejectionReason,
						"onboarding_status": dom.OnboardingStatus,
					},
				}, http.StatusForbidden, nil
			}
			if strings.EqualFold(os.Getenv("ENFORCE_DOMAIN_APPROVAL"), "true") && dom.OnboardingStatus != domains.StatusApprovedLive {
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

	// Wave 2 SRE Emergency Kill Switch Gate (sub-second live traffic brake & global SES failover)
	ksBlocked, ksKey, ksReason, forceSESFailover := s.opsGuard.CheckSendAllowed(streamType, req.To)
	if ksBlocked {
		return map[string]any{
			"error": map[string]any{
				"code":       "killswitch_active",
				"killswitch": ksKey,
				"message":    "Outbound send deferred by active SRE Kill Switch (" + ksKey + "): " + ksReason,
			},
		}, http.StatusServiceUnavailable, nil
	}

	verdict, err := s.guard.Evaluate(ctx, guardclient.EvaluateRequest{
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

	// Wave 2 Guard Policy Studio: live shadow (dry-run) logging & enforced custom policy rules
	ruleEval := s.opsGuard.EvaluateCustomRules(principal.WorkspaceID, req.From, req.Subject, req.Text, req.HTML)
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

	msgID := store.NewMessageID()
	backend := s.mailer.Driver()
	if backend == relay.DriverNoop {
		backend = "kumomta"
	}
	if forceSESFailover {
		backend = "aws_ses_failover"
	} else if (principal.TrustTier == "T0" || principal.TrustTier == "T1") && backend == relay.DriverKumoMTA {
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
	s.store.SaveRecord(store.MessageRecord{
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

	// User Wave 1: Record Rich Activity Timeline (redacts preview automatically when ZeroBodyRetention is true)
	s.userDX.RecordActivity(userdx.MessageActivity{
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
		Timeline: []userdx.ActivityEvent{
			{Stage: "accepted", Detail: "Accepted on stream " + req.Stream + " via " + principal.KeyPrefix, Timestamp: now},
			{Stage: "guard_evaluated", Detail: "Verdict=" + verdict.Verdict + " Grade=" + verdict.Grade, Timestamp: now},
			{Stage: "routed_" + status, Detail: "Backend=" + backend, Timestamp: now},
		},
		CreatedAt: now,
	})

	switch verdict.Verdict {
	case "block":
		tp, newlyFrozen := s.store.RecordGuardHardBlock(principal.WorkspaceID, principal.TrustTier, verdict.TriggerLayer)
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
		qItem := s.store.AddQuarantine(store.QuarantineItem{
			MessageID:        msgID,
			WorkspaceID:      principal.WorkspaceID,
			Stream:           req.Stream,
			TrustTier:        principal.TrustTier,
			From:             req.From,
			To:               req.To,
			Subject:          req.Subject,
			HTMLBody:         req.HTML,
			TextBody:         req.Text,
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

	// Verdict == pass: dispatch asynchronously via Native Linux Mailer
	if streamType == "broadcast" {
		s.billing.RecordUsage(principal.WorkspaceID, "mkt", int64(len(req.To)))
	} else {
		s.billing.RecordUsage(principal.WorkspaceID, "tx", int64(len(req.To)))
	}
	if s.mailer.Driver() != relay.DriverNoop {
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
	res, sendErr := s.mailer.Send(sendCtx, relay.Message{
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
	var req guardCheckRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 5<<20)).Decode(&req); err != nil {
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

	verdict, err := s.guard.Evaluate(r.Context(), guardclient.EvaluateRequest{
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

	var dns *dnsaudit.AuditResult
	if req.CheckDNS {
		audit := dnsaudit.InspectDomain(r.Context(), req.From)
		dns = &audit
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"deliverability_score": verdict.DeliverabilityScore,
		"grade":                verdict.Grade,
		"predicted_verdict":    verdict.Verdict,
		"guard":                verdict,
		"dns_audit":            dns,
	})
}

func (s *Server) handleListLogs(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "emails:read")
	if !ok {
		return
	}
	records := s.store.ListByWorkspace(principal.WorkspaceID, 50)
	tp := s.store.GetTrustProfile(principal.WorkspaceID, principal.TrustTier)
	writeJSON(w, http.StatusOK, map[string]any{
		"workspace_id": principal.WorkspaceID,
		"trust_tier":   tp.TrustTier,
		"trust_score":  tp.TrustScore,
		"auto_frozen":  tp.AutoFrozen,
		"count":        len(records),
		"items":        records,
	})
}

// --- Trust & Circuit Breaker Handlers ---

func (s *Server) handleGetTrust(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "guard:check")
	if !ok {
		return
	}
	tp := s.store.GetTrustProfile(principal.WorkspaceID, principal.TrustTier)
	limit, burst := ratelimit.PerMinuteLimit(tp.TrustTier)
	writeJSON(w, http.StatusOK, map[string]any{
		"profile":            tp,
		"per_minute_limit":   limit,
		"burst_capacity":     burst,
	})
}

func (s *Server) handleUnfreezeTrust(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "guard:manage")
	if !ok {
		return
	}
	tp := s.store.UnfreezeWorkspace(principal.WorkspaceID, principal.TrustTier)
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "unfrozen",
		"profile": tp,
	})
}

// --- Quarantine Handlers ---

func (s *Server) handleListQuarantine(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "guard:check")
	if !ok {
		return
	}
	items := s.store.ListQuarantine(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{"count": len(items), "items": items})
}

func (s *Server) handleReleaseQuarantine(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "guard:manage")
	if !ok {
		return
	}
	id := r.PathValue("id")
	q, err := s.store.ResolveQuarantine(principal.WorkspaceID, id, "released")
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	if s.mailer.Driver() != relay.DriverNoop {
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
	q, err := s.store.ResolveQuarantine(principal.WorkspaceID, id, "blocked")
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, q)
}

// --- Suppression Handlers ---

func (s *Server) handleListSuppressions(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "guard:check")
	if !ok {
		return
	}
	items := s.store.ListSuppressions(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{"count": len(items), "items": items})
}

func (s *Server) handleAddSuppression(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "guard:manage")
	if !ok {
		return
	}
	var req struct {
		Email     string `json:"email"`
		Reason    string `json:"reason"`
		RFCStatus string `json:"rfc_status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || !strings.Contains(req.Email, "@") {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Valid 'email' is required.")
		return
	}
	entry := s.store.AddSuppression(principal.WorkspaceID, req.Email, req.Reason, req.RFCStatus)
	_ = s.guard.AddSuppression(r.Context(), principal.WorkspaceID, entry.Email, entry.Reason)
	writeJSON(w, http.StatusCreated, entry)
}

func (s *Server) handleRemoveSuppression(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "guard:manage")
	if !ok {
		return
	}
	rawEmail, _ := url.PathUnescape(r.PathValue("email"))
	if !s.store.RemoveSuppression(principal.WorkspaceID, rawEmail) {
		writeError(w, http.StatusNotFound, "not_found", "Suppression entry not found.")
		return
	}
	_ = s.guard.RemoveSuppression(r.Context(), principal.WorkspaceID, rawEmail)
	writeJSON(w, http.StatusOK, map[string]any{"removed": true, "email": rawEmail})
}

// Domain Onboarding handlers live in domain_onboarding_handlers.go.

// --- Webhook Handlers ---

func (s *Server) handleListWebhooks(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "webhooks:manage")
	if !ok {
		return
	}
	eps := s.webhooks.ListEndpoints(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{"count": len(eps), "items": eps})
}

func (s *Server) handleCreateWebhook(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "webhooks:manage")
	if !ok {
		return
	}
	var req struct {
		URL    string   `json:"url"`
		Events []string `json:"events"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed JSON body.")
		return
	}
	ep, secret, err := s.webhooks.Register(principal.WorkspaceID, req.URL, req.Events)
	if err != nil {
		writeError(w, http.StatusBadRequest, "webhook_error", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"endpoint":       ep,
		"signing_secret": secret, // Shown ONCE — store securely!
	})
}

func (s *Server) handleDeleteWebhook(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "webhooks:manage")
	if !ok {
		return
	}
	if !s.webhooks.DeleteEndpoint(principal.WorkspaceID, r.PathValue("id")) {
		writeError(w, http.StatusNotFound, "not_found", "Webhook endpoint not found.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleListWebhookDeliveries(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "webhooks:manage")
	if !ok {
		return
	}
	items := s.webhooks.ListDeliveries(principal.WorkspaceID, 50)
	writeJSON(w, http.StatusOK, map[string]any{"count": len(items), "items": items})
}

func (s *Server) handleReplayWebhook(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "webhooks:manage")
	if !ok {
		return
	}
	del, err := s.webhooks.Replay(r.Context(), principal.WorkspaceID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, del)
}

// --- Scoped API Key Handlers ---

func (s *Server) handleListAPIKeys(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "keys:manage")
	if !ok {
		return
	}
	keys := s.auth.ListByWorkspace(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{"count": len(keys), "items": keys})
}

func (s *Server) handleCreateAPIKey(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "keys:manage")
	if !ok {
		return
	}
	var req struct {
		Name        string   `json:"name"`
		KeyType     string   `json:"key_type"` // api | smtp
		Env         string   `json:"env"`      // live | test
		Scopes      []string `json:"scopes"`
		IPAllowlist []string `json:"ip_allowlist"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed JSON body.")
		return
	}
	prefix := "sk_live_"
	if req.Env == "test" {
		prefix = "sk_test_"
	}
	meta, plaintext, err := s.auth.IssueKey(principal.WorkspaceID, principal.TrustTier, req.Name, req.KeyType, prefix, req.Scopes, req.IPAllowlist)
	if err != nil {
		writeError(w, http.StatusBadRequest, "key_error", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"key":       meta,
		"plaintext": plaintext, // Shown ONCE — stored only as salted SHA-256 hash!
	})
}

func (s *Server) handleRevokeAPIKey(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "keys:manage")
	if !ok {
		return
	}
	if !s.auth.RevokeKey(principal.WorkspaceID, r.PathValue("id")) {
		writeError(w, http.StatusNotFound, "not_found", "API key not found or already revoked.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"revoked": true})
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key")
		w.Header().Set("Access-Control-Expose-Headers", "X-Auth-Required-Action, X-RateLimit-Limit, X-RateLimit-Remaining, X-SendIt-Trust-Tier")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, code int, errCode, message string) {
	writeJSON(w, code, map[string]any{
		"error": map[string]any{
			"code":    errCode,
			"message": message,
		},
	})
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	addr := os.Getenv("INGEST_API_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	guardURL := os.Getenv("GUARD_ENGINE_URL")
	if guardURL == "" {
		guardURL = "http://localhost:8081"
	}
	dataFile := os.Getenv("SENDIT_DATA_FILE")

	mailer, err := relay.NewFromEnv()
	if err != nil {
		logger.Error("failed to initialize native linux mail driver", "error", err)
		os.Exit(1)
	}

	srv := NewServer(
		auth.NewFromEnv(),
		guardclient.NewHTTPClient(guardURL),
		store.NewPersistentStore(1000, dataFile),
		mailer,
		logger,
	)

	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	logger.Info("Send-It Go ingest-api (Phase 1 MVP) listening",
		"addr", addr,
		"guard_url", guardURL,
		"mail_driver", mailer.Driver(),
		"data_file", dataFile,
	)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("ingest-api terminated", "error", err)
		os.Exit(1)
	}
}
