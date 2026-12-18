package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/mail"
	"os"
	"strings"
)

const defaultMaxJSONBodyBytes int64 = 2 << 20 // 2 MiB default ceiling preventing JSON OOM DoS

func withCORS(next http.Handler) http.Handler {
	allowedRaw := strings.TrimSpace(os.Getenv("ALLOWED_CORS_ORIGINS"))
	var allowedSet map[string]bool
	if allowedRaw != "" {
		allowedSet = make(map[string]bool)
		for _, o := range strings.Split(allowedRaw, ",") {
			if t := strings.TrimSpace(o); t != "" {
				allowedSet[t] = true
			}
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if allowedSet != nil {
			if origin != "" && allowedSet[origin] {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
			}
		} else {
			w.Header().Set("Access-Control-Allow-Origin", "*")
		}
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key")
		w.Header().Set("Access-Control-Expose-Headers", "X-Auth-Required-Action, X-RateLimit-Limit, X-RateLimit-Remaining, X-RateLimit-Reset, Retry-After, X-SendIt-Trust-Tier")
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
	return json.NewDecoder(io.LimitReader(r.Body, defaultMaxJSONBodyBytes)).Decode(dst)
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
