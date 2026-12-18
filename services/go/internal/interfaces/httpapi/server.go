package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/send-it/sendit-core/internal/infrastructure/analytics"
	"github.com/send-it/sendit-core/internal/infrastructure/bus"
	"github.com/send-it/sendit-core/internal/infrastructure/cache"
	"github.com/send-it/sendit-core/internal/infrastructure/config"
	"github.com/send-it/sendit-core/internal/infrastructure/crypto/tracking"
	"github.com/send-it/sendit-core/internal/infrastructure/guard"
	"github.com/send-it/sendit-core/internal/infrastructure/mta"
	"github.com/send-it/sendit-core/internal/infrastructure/platform"
	"github.com/send-it/sendit-core/internal/infrastructure/ratelimit"
	"github.com/send-it/sendit-core/internal/modules/adminauth"
	"github.com/send-it/sendit-core/internal/modules/apikey"
	"github.com/send-it/sendit-core/internal/modules/audience"
	"github.com/send-it/sendit-core/internal/modules/automation"
	"github.com/send-it/sendit-core/internal/modules/billing"
	"github.com/send-it/sendit-core/internal/modules/campaign"
	"github.com/send-it/sendit-core/internal/modules/compliance"
	"github.com/send-it/sendit-core/internal/modules/customerportal"
	"github.com/send-it/sendit-core/internal/modules/deliverability"
	"github.com/send-it/sendit-core/internal/modules/domainonboarding"
	"github.com/send-it/sendit-core/internal/modules/engagement"
	"github.com/send-it/sendit-core/internal/modules/enterprise"
	"github.com/send-it/sendit-core/internal/modules/finopsstudio"
	"github.com/send-it/sendit-core/internal/modules/governance"
	"github.com/send-it/sendit-core/internal/modules/inbound"
	"github.com/send-it/sendit-core/internal/modules/ippool"
	"github.com/send-it/sendit-core/internal/modules/mailbox"
	"github.com/send-it/sendit-core/internal/modules/messaging"
	"github.com/send-it/sendit-core/internal/modules/rbac"
	"github.com/send-it/sendit-core/internal/modules/verifier"
	"github.com/send-it/sendit-core/internal/modules/webhooks"
	"github.com/send-it/sendit-core/internal/modules/workspace"
)

// Server is the HTTP REST interface adapter wiring all modular bounded contexts.
type Server struct {
	apiKeys          *apikey.Store
	guard            guard.Evaluator
	messages                 *messaging.MemoryStore
	mailer                   *mta.Mailer
	limiter                  *ratelimit.GCRALimiter
	hybridLimiter            *cache.HybridLimiter
	eventBus                 *bus.EventBus
	analytics                *analytics.BatchIngestor
	runtime                  *platform.Runtime
	cfg                      config.IngestConfig
	workerTick               time.Duration
	domains                  *domainonboarding.Manager
	webhooks         *webhooks.Dispatcher
	verifier         *verifier.Engine
	audiences        *audience.Manager
	campaigns        *campaign.Manager
	tracking         *tracking.Signer
	billing          *billing.Manager
	ipPools          *ippool.Manager
	deliverability   *deliverability.Watchdog
	workspaces       *workspace.Manager
	inbound          *inbound.Store
	mailboxes        *mailbox.Manager
	automations      *automation.Manager
	enterprise       *enterprise.Manager
	rbac             *rbac.Engine
	adminAuth        *adminauth.Manager
	governance       *governance.Manager
	compliance       *compliance.Manager
	customerPortal   *customerportal.Manager
	engagement               *engagement.Manager
	finopsStudio             *finopsstudio.Manager
	aiAdjudicatorURL         string
	internalAdjudicatorToken string
	publicBaseURL            string
	logger                   *slog.Logger
}

// NewServer constructs the HTTP REST API server with default environment configuration (used by tests).
func NewServer(
	apiKeyStore *apikey.Store,
	guardEvaluator guard.Evaluator,
	messageStore *messaging.MemoryStore,
	mailer *mta.Mailer,
	logger *slog.Logger,
) *Server {
	cfg := config.LoadIngestConfig()
	return NewServerWithRuntime(cfg, nil, apiKeyStore, guardEvaluator, messageStore, mailer, logger)
}

// NewServerWithRuntime constructs the HTTP REST API server from a single validated config & shared PlatformRuntime
// (PostgreSQL, Valkey distributed GCRA/PubSub, NATS JetStream, ClickHouse OLAP) without double-loading env vars.
func NewServerWithRuntime(
	cfg config.IngestConfig,
	rt *platform.Runtime,
	apiKeyStore *apikey.Store,
	guardEvaluator guard.Evaluator,
	messageStore *messaging.MemoryStore,
	mailer *mta.Mailer,
	logger *slog.Logger,
) *Server {
	if mailer == nil {
		mailer = mta.New(mta.Config{Driver: mta.DriverNoop})
	}
	if logger == nil {
		logger = slog.Default()
	}
	domainsMgr := domainonboarding.NewManager()
	// Wire per-domain 2048-bit RSA DKIM signing directly into the native MTA mailer.
	mailer.SetDKIMKeyResolver(domainsMgr.GetDKIMSigner)

	govMgr := governance.NewManager()
	billingMgr := billing.NewManager()
	engagementMgr := engagement.NewManager(cfg.PreferenceHMACSecret)
	webhooksDisp := webhooks.NewDispatcher()
	mailboxMgr := mailbox.NewManager(cfg.MailHostname, cfg.MaildirRoot)

	// Wire proactive alert email transport via native MTA & webhook failure streak callback.
	engagementMgr.SetAlertEmailSender(func(ctx context.Context, to, subject, body string) error {
		if mailer.Driver() == mta.DriverNoop {
			return nil
		}
		_, err := mailer.Send(ctx, mta.Message{
			From:     "alerts@" + cfg.MailHostname,
			To:       []string{to},
			Subject:  subject,
			TextBody: body,
			Stream:   "tx-alerts",
		})
		return err
	})
	webhooksDisp.SetFailureStreakHook(func(workspaceID string, streak int, endpointURL string) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		engagementMgr.EvaluateTrigger(ctx, workspaceID, "webhook_failure_streak", float64(streak),
			"Webhook endpoint "+endpointURL+" failed "+strconv.Itoa(streak)+" consecutive deliveries")
	})

	var hybridLim *cache.HybridLimiter
	var eb *bus.EventBus
	var chIng *analytics.BatchIngestor
	if rt != nil {
		hybridLim = rt.Limiter
		eb = rt.Bus
		chIng = rt.Analytics
		bootCtx := context.Background()
		apiKeyStore.AttachBackend(bootCtx, rt.Backend)
		messageStore.AttachBackend(bootCtx, rt.Backend)
		govMgr.AttachBackend(bootCtx, rt.Backend)
		domainsMgr.AttachBackend(bootCtx, rt.Backend)
		billingMgr.AttachBackend(bootCtx, rt.Backend)
		mailboxMgr.AttachBackend(bootCtx, rt.Backend)
	}

	return &Server{
		apiKeys:                  apiKeyStore,
		guard:                    guardEvaluator,
		messages:                 messageStore,
		mailer:                   mailer,
		limiter:                  ratelimit.NewGCRALimiter(),
		hybridLimiter:            hybridLim,
		eventBus:                 eb,
		analytics:                chIng,
		runtime:                  rt,
		cfg:                      cfg,
		workerTick:               cfg.WorkerTickInterval,
		domains:                  domainsMgr,
		webhooks:                 webhooksDisp,
		verifier:                 verifier.NewEngine(cfg.MailHostname),
		audiences:                audience.NewManager(),
		campaigns:                campaign.NewManager(),
		tracking:                 tracking.NewSigner(cfg.TrackingHMACSecret),
		billing:                  billingMgr,
		ipPools:                  ippool.NewManager(),
		deliverability:           deliverability.NewWatchdog(),
		workspaces:               workspace.NewManager(),
		inbound:                  inbound.NewStore(),
		mailboxes:                mailboxMgr,
		automations:              automation.NewManager(),
		enterprise:               enterprise.NewManager(),
		rbac:                     rbac.NewEngine(),
		adminAuth:                adminauth.NewManager(),
		governance:               govMgr,
		compliance:               compliance.NewManager(),
		customerPortal:           customerportal.NewManager(cfg.UserSessionSecret),
		engagement:               engagementMgr,
		finopsStudio:             finopsstudio.NewManager(),
		aiAdjudicatorURL:         strings.TrimRight(cfg.AIAdjudicatorURL, "/"),
		internalAdjudicatorToken: cfg.InternalAdjudicatorToken,
		publicBaseURL:            cfg.PublicTrackingBaseURL,
		logger:                   logger,
	}
}

// Routes registers all bounded-context HTTP route groups behind CORS middleware.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	s.registerMessagingRoutes(mux)
	s.registerDomainOnboardingRoutes(mux)
	s.registerWebhookAndAPIKeyRoutes(mux)
	s.registerMarketingAndBillingRoutes(mux)
	s.registerDeliverabilityAndInboundRoutes(mux)
	s.registerAutomationAndEnterpriseRoutes(mux)
	s.registerAdminSecurityAndRBACRoutes(mux)
	s.registerAdminOperationsRoutes(mux)
	s.registerAdminGovernanceRoutes(mux)
	s.registerAdminComplianceRoutes(mux)
	s.registerCustomerPortalRoutes(mux)
	s.registerEngagementAndAlertsRoutes(mux)
	s.registerStudioAndFinOpsRoutes(mux)
	s.registerMailboxRoutes(mux)

	return withCORS(mux)
}

func (s *Server) authenticate(w http.ResponseWriter, r *http.Request, requiredScope string) (apikey.Principal, bool) {
	authHeader := r.Header.Get("Authorization")
	// Support Customer Portal Sessions (usrsess_...) seamlessly alongside API keys (sk_...)
	if sess, ok := s.customerPortal.ValidateSession(authHeader); ok {
		principal := apikey.Principal{
			WorkspaceID: sess.WorkspaceID,
			TrustTier:   "T2",
			KeyPrefix:   "user:" + sess.Email,
			Scopes:      sess.Scopes,
		}
		if requiredScope != "" && !principal.HasScope(requiredScope) {
			writeError(w, http.StatusForbidden, "insufficient_scope", "Workspace role '"+sess.Role+"' lacks required permission: "+requiredScope)
			return apikey.Principal{}, false
		}
		tp := s.messages.GetTrustProfile(principal.WorkspaceID, principal.TrustTier)
		principal.TrustTier = tp.TrustTier
		w.Header().Set("X-SendIt-Trust-Tier", principal.TrustTier)
		return principal, true
	}

	principal, ok := s.apiKeys.VerifyBearer(authHeader)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Invalid or missing Bearer API key or customer session.")
		return apikey.Principal{}, false
	}
	if strings.EqualFold(principal.KeyType, "smtp") {
		writeError(w, http.StatusForbidden, "smtp_key_disallowed_on_http", "SMTP-scoped keys cannot authenticate against HTTP REST APIs.")
		return apikey.Principal{}, false
	}
	if !principal.AllowsRemoteAddr(r.RemoteAddr) {
		writeError(w, http.StatusForbidden, "ip_not_allowed", "Request IP is not in this API key's CIDR allowlist.")
		return apikey.Principal{}, false
	}
	if requiredScope != "" && !principal.HasScope(requiredScope) {
		writeError(w, http.StatusForbidden, "insufficient_scope", "API key lacks required scope: "+requiredScope)
		return apikey.Principal{}, false
	}
	tp := s.messages.GetTrustProfile(principal.WorkspaceID, principal.TrustTier)
	principal.TrustTier = tp.TrustTier
	w.Header().Set("X-SendIt-Trust-Tier", principal.TrustTier)
	return principal, true
}

func (s *Server) enforceRateLimit(w http.ResponseWriter, principal apikey.Principal, cost int) bool {
	if cost <= 0 {
		cost = 1
	}
	var dec ratelimit.Decision
	if s.hybridLimiter != nil {
		dec = s.hybridLimiter.Allow(context.Background(), principal.WorkspaceID, principal.TrustTier, cost)
	} else {
		dec = s.limiter.Allow(principal.WorkspaceID, principal.TrustTier, cost)
	}
	// Honor active admin QuotaOverride (S4-05) if elevated burst/daily cap is configured.
	if !dec.Allowed {
		if qo, ok := s.governance.GetActiveQuotaOverride(principal.WorkspaceID); ok && qo.BurstPerSecond > 0 {
			dec.Allowed = true
			dec.Limit = qo.BurstPerSecond * 60
			dec.Remaining = qo.BurstPerSecond
		}
	}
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
