package httpapi

import (
	"net/http"
	"strings"

	"github.com/send-it/sendit-core/internal/application/dto"
)

func (s *Server) registerWebhookAndAPIKeyRoutes(mux *http.ServeMux) {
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
}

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
	var req dto.CreateWebhookRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed JSON body.")
		return
	}
	ep, secret, err := s.webhooks.Register(principal.WorkspaceID, req.URL, req.Events)
	if err != nil {
		writeError(w, http.StatusBadRequest, "webhook_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "webhook.created", ep.ID, ep.URL)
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
	id := r.PathValue("id")
	if !s.webhooks.DeleteEndpoint(principal.WorkspaceID, id) {
		writeError(w, http.StatusNotFound, "not_found", "Webhook endpoint not found.")
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "webhook.deleted", id, "Webhook endpoint deleted")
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

func (s *Server) handleListAPIKeys(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "keys:manage")
	if !ok {
		return
	}
	keys := s.apiKeys.ListByWorkspace(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{"count": len(keys), "items": keys})
}

func (s *Server) handleCreateAPIKey(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "keys:manage")
	if !ok {
		return
	}
	var req dto.CreateAPIKeyRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed JSON body.")
		return
	}
	// Scope-subset validation: callers can ONLY mint scopes they already hold (never escalate to "*" or "admin:*").
	callerHasWildcard := false
	for _, s := range principal.Scopes {
		if s == "*" {
			callerHasWildcard = true
			break
		}
	}
	for _, requested := range req.Scopes {
		sc := strings.TrimSpace(requested)
		if sc == "" {
			continue
		}
		if strings.HasPrefix(strings.ToLower(sc), "admin:") {
			writeError(w, http.StatusForbidden, "scope_escalation_forbidden", "Customer API keys cannot be granted platform admin:* scopes.")
			return
		}
		if sc == "*" && !callerHasWildcard {
			writeError(w, http.StatusForbidden, "scope_escalation_forbidden", "Cannot mint wildcard '*' API key without holding wildcard scope.")
			return
		}
		if sc != "*" && !principal.HasScope(sc) {
			writeError(w, http.StatusForbidden, "scope_escalation_forbidden", "Cannot mint scope '"+sc+"' not held by caller.")
			return
		}
	}

	prefix := "sk_live_"
	if req.Env == "test" {
		prefix = "sk_test_"
	}
	meta, plaintext, err := s.apiKeys.IssueKey(principal.WorkspaceID, principal.TrustTier, req.Name, req.KeyType, prefix, req.Scopes, req.IPAllowlist)
	if err != nil {
		writeError(w, http.StatusBadRequest, "key_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "apikey.created", meta.ID, "Type="+meta.KeyType+" Scopes="+strings.Join(meta.Scopes, ","))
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
	id := r.PathValue("id")
	if !s.apiKeys.RevokeKey(principal.WorkspaceID, id) {
		writeError(w, http.StatusNotFound, "not_found", "API key not found or already revoked.")
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "apikey.revoked", id, "API key revoked")
	writeJSON(w, http.StatusOK, map[string]any{"revoked": true})
}
