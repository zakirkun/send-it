package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/send-it/sendit-core/internal/auth"
	"github.com/send-it/sendit-core/internal/dnsaudit"
	"github.com/send-it/sendit-core/internal/guardclient"
	"github.com/send-it/sendit-core/internal/relay"
	"github.com/send-it/sendit-core/internal/store"
)

type Server struct {
	auth   *auth.Store
	guard  guardclient.Evaluator
	store  *store.MemoryStore
	mailer *relay.Mailer
	logger *slog.Logger
}

type sendEmailRequest struct {
	Stream      string                       `json:"stream"`
	From        string                       `json:"from"`
	To          []string                     `json:"to"`
	Subject     string                       `json:"subject"`
	HTML        string                       `json:"html"`
	Text        string                       `json:"text"`
	Headers     map[string]string            `json:"headers"`
	Tags        map[string]string            `json:"tags"`
	Attachments []guardclient.AttachmentMeta `json:"attachments"`
	Options     struct {
		ZeroBodyRetention bool   `json:"zero_body_retention"`
		GuardMode         string `json:"guard_mode"`
	} `json:"options"`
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

func NewServer(authStore *auth.Store, guard guardclient.Evaluator, memStore *store.MemoryStore, mailer *relay.Mailer, logger *slog.Logger) *Server {
	if mailer == nil {
		mailer = relay.New(relay.Config{Driver: relay.DriverNoop})
	}
	return &Server{
		auth:   authStore,
		guard:  guard,
		store:  memStore,
		mailer: mailer,
		logger: logger,
	}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("POST /v1/emails", s.handleSendEmail)
	mux.HandleFunc("POST /v1/guard/check", s.handleGuardCheck)
	mux.HandleFunc("GET /v1/logs", s.handleListLogs)
	return withCORS(mux)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	guardStatus := "ok"
	if err := s.guard.Health(r.Context()); err != nil {
		guardStatus = "degraded: " + err.Error()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"service":      "ingest-api",
		"status":       "ok",
		"guard_engine": guardStatus,
		"mail_driver":  s.mailer.Driver(),
		"mta_relay":    s.mailer.Driver() != relay.DriverNoop,
	})
}

func (s *Server) handleSendEmail(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.auth.VerifyBearer(r.Header.Get("Authorization"))
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Invalid or missing Bearer API key.")
		return
	}
	w.Header().Set("X-SendIt-Trust-Tier", principal.TrustTier)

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
	if strings.TrimSpace(req.From) == "" || len(req.To) == 0 || strings.TrimSpace(req.Subject) == "" {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Fields 'from', 'to', and 'subject' are required.")
		return
	}
	if req.Stream == "" {
		req.Stream = "tx-default"
	}

	streamType := "transactional"
	if strings.HasPrefix(strings.ToLower(req.Stream), "mkt") || strings.Contains(strings.ToLower(req.Stream), "broadcast") {
		streamType = "broadcast"
	}

	verdict, err := s.guard.Evaluate(r.Context(), guardclient.EvaluateRequest{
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
		writeError(w, http.StatusServiceUnavailable, "guard_unavailable", "Send-It Guard engine is temporarily unreachable.")
		return
	}

	msgID := store.NewMessageID()
	backend := s.mailer.Driver()
	if backend == relay.DriverNoop {
		backend = "kumomta"
	}
	if (principal.TrustTier == "T0" || principal.TrustTier == "T1") && backend == relay.DriverKumoMTA {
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

	if verdict.Verdict == "block" {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error": map[string]any{
				"code":       "guard_blocked",
				"message":    "Message blocked by Send-It Guard before touching egress IPs.",
				"message_id": msgID,
				"guard":      verdict,
			},
		})
		return
	}

	// Dispatch asynchronously via configured native Linux driver (kumomta | sendmail | direct_mx)
	if verdict.Verdict == "pass" && s.mailer.Driver() != relay.DriverNoop {
		go func() {
			sendCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			res, sendErr := s.mailer.Send(sendCtx, relay.Message{
				From:      req.From,
				To:        req.To,
				Subject:   req.Subject,
				TextBody:  req.Text,
				HTMLBody:  req.HTML,
				Stream:    req.Stream,
				TrustTier: principal.TrustTier,
				Headers:   req.Headers,
			})
			if sendErr != nil {
				s.logger.Warn("native linux mail delivery failed", "message_id", msgID, "driver", s.mailer.Driver(), "error", sendErr)
				return
			}
			s.logger.Info("native linux mail dispatched", "message_id", msgID, "driver", res.Driver, "remote", res.RemoteHost, "dkim_signed", res.DKIMSigned)
		}()
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"id":               msgID,
		"status":           status,
		"stream":           req.Stream,
		"delivery_backend": backend,
		"guard":            verdict,
		"created_at":       now.Format(time.RFC3339Nano),
	})
}

func (s *Server) handleGuardCheck(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.auth.VerifyBearer(r.Header.Get("Authorization"))
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Invalid or missing Bearer API key.")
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
	principal, ok := s.auth.VerifyBearer(r.Header.Get("Authorization"))
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Invalid or missing Bearer API key.")
		return
	}
	records := s.store.ListByWorkspace(principal.WorkspaceID, 50)
	writeJSON(w, http.StatusOK, map[string]any{
		"workspace_id": principal.WorkspaceID,
		"trust_tier":   principal.TrustTier,
		"count":        len(records),
		"items":        records,
	})
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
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

	mailer, err := relay.NewFromEnv()
	if err != nil {
		logger.Error("failed to initialize native linux mail driver", "error", err)
		os.Exit(1)
	}

	srv := NewServer(
		auth.NewFromEnv(),
		guardclient.NewHTTPClient(guardURL),
		store.NewMemoryStore(500),
		mailer,
		logger,
	)

	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	logger.Info("Send-It Go ingest-api listening", "addr", addr, "guard_url", guardURL, "mail_driver", mailer.Driver())
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("ingest-api terminated", "error", err)
		os.Exit(1)
	}
}
