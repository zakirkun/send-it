package httpapi

import (
	"encoding/json"
	"net/http"
	"net/mail"
	"strings"
)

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

func decodeJSON[T any](r *http.Request, dst *T) error {
	return json.NewDecoder(r.Body).Decode(dst)
}

func decodeJSONWithLimit[T any](w http.ResponseWriter, r *http.Request, maxBytes int64, dst *T) error {
	return json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBytes)).Decode(dst)
}

func extractSenderDomain(fromHeader string) string {
	trimmed := strings.TrimSpace(fromHeader)
	if addr, err := mail.ParseAddress(trimmed); err == nil {
		trimmed = addr.Address
	}
	parts := strings.Split(trimmed, "@")
	if len(parts) != 2 {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(parts[1]))
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}
