package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
)

// IsDevMode returns true ONLY during `go test` runs or when SENDIT_ENV=development is explicitly set.
// Production binaries default to fail-closed (false) when SENDIT_ENV is unset, "production", "staging", etc.
func IsDevMode() bool {
	if testing.Testing() {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(os.Getenv("SENDIT_ENV")), "development")
}

// DevSeedsEnabled reports whether built-in demo credentials, dev API keys, and dev-TOTP helpers may be enabled.
// Outside `go test`, requires SENDIT_ENV=development (and not explicitly disabled).
func DevSeedsEnabled() bool {
	if testing.Testing() {
		return !strings.EqualFold(strings.TrimSpace(os.Getenv("SENDIT_DISABLE_DEV_SEEDS")), "true")
	}
	if !strings.EqualFold(strings.TrimSpace(os.Getenv("SENDIT_ENV")), "development") {
		return false
	}
	return !strings.EqualFold(strings.TrimSpace(os.Getenv("SENDIT_DISABLE_DEV_SEEDS")), "true")
}

// IngestConfig holds typed runtime configuration for the HTTP Ingest API service.
type IngestConfig struct {
	SendItEnv                string
	ListenAddr               string
	GuardEngineURL           string
	InternalGuardToken       string
	AIAdjudicatorURL         string
	InternalAdjudicatorToken string
	StateFilePath            string
	MailHostname             string
	AdminSessionSecret       string
	UserSessionSecret        string
	TrackingHMACSecret       string
	PreferenceHMACSecret     string
	KeySalt                  string
	PublicTrackingBaseURL    string
	AllowedCORSOrigins       []string
	EnforceDomainApproval    bool
}

// LoadIngestConfig reads Ingest API configuration from environment variables with safe defaults.
func LoadIngestConfig() IngestConfig {
	listenAddr := strings.TrimSpace(os.Getenv("INGEST_API_ADDR"))
	if listenAddr == "" {
		listenAddr = ":8080"
	}
	guardURL := strings.TrimSpace(os.Getenv("GUARD_ENGINE_URL"))
	if guardURL == "" {
		guardURL = "http://127.0.0.1:8081"
	}
	publicBase := strings.TrimRight(strings.TrimSpace(os.Getenv("PUBLIC_TRACKING_BASE_URL")), "/")
	if publicBase == "" {
		publicBase = "http://localhost:8080"
	}
	dataFile := strings.TrimSpace(os.Getenv("SENDIT_DATA_FILE"))
	if dataFile == "" {
		dataFile = strings.TrimSpace(os.Getenv("SENDIT_STATE_FILE"))
	}
	var allowedOrigins []string
	for _, raw := range strings.Split(os.Getenv("ALLOWED_CORS_ORIGINS"), ",") {
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			allowedOrigins = append(allowedOrigins, trimmed)
		}
	}
	return IngestConfig{
		SendItEnv:                strings.TrimSpace(os.Getenv("SENDIT_ENV")),
		ListenAddr:               listenAddr,
		GuardEngineURL:           guardURL,
		InternalGuardToken:       strings.TrimSpace(os.Getenv("INTERNAL_GUARD_TOKEN")),
		AIAdjudicatorURL:         strings.TrimRight(strings.TrimSpace(os.Getenv("AI_ADJUDICATOR_URL")), "/"),
		InternalAdjudicatorToken: strings.TrimSpace(os.Getenv("INTERNAL_ADJUDICATOR_TOKEN")),
		StateFilePath:            dataFile,
		MailHostname:             strings.TrimSpace(os.Getenv("MAIL_HOSTNAME")),
		AdminSessionSecret:       strings.TrimSpace(os.Getenv("ADMIN_SESSION_SECRET")),
		UserSessionSecret:        strings.TrimSpace(os.Getenv("USER_SESSION_SECRET")),
		TrackingHMACSecret:       strings.TrimSpace(os.Getenv("TRACKING_HMAC_SECRET")),
		PreferenceHMACSecret:     strings.TrimSpace(os.Getenv("PREFERENCE_HMAC_SECRET")),
		KeySalt:                  strings.TrimSpace(os.Getenv("SENDIT_KEY_SALT")),
		PublicTrackingBaseURL:    publicBase,
		AllowedCORSOrigins:       allowedOrigins,
		EnforceDomainApproval:    strings.EqualFold(strings.TrimSpace(os.Getenv("ENFORCE_DOMAIN_APPROVAL")), "true"),
	}
}

// ValidateProduction enforces fail-closed security invariants outside SENDIT_ENV=development.
func (c IngestConfig) ValidateProduction() error {
	if IsDevMode() {
		return nil
	}
	required := []struct {
		name string
		val  string
	}{
		{"ADMIN_SESSION_SECRET", c.AdminSessionSecret},
		{"USER_SESSION_SECRET", c.UserSessionSecret},
		{"TRACKING_HMAC_SECRET", c.TrackingHMACSecret},
		{"PREFERENCE_HMAC_SECRET", c.PreferenceHMACSecret},
		{"SENDIT_KEY_SALT", c.KeySalt},
	}
	var missing []string
	for _, item := range required {
		if len(item.val) < 32 {
			missing = append(missing, fmt.Sprintf("%s (must be >=32 bytes)", item.name))
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("refusing to start outside SENDIT_ENV=development without strong secrets: %s", strings.Join(missing, ", "))
	}
	return nil
}

// SMTPConfig holds typed runtime configuration for the SMTP Submission Ingress service.
type SMTPConfig struct {
	ListenAddr         string
	ImplicitTLSAddr    string
	GuardEngineURL     string
	InternalGuardToken string
	MailHostname       string
	TLSCertPath        string
	TLSKeyPath         string
	RequireTLS         bool
}

// LoadSMTPConfig reads SMTP Ingress configuration and fails closed when TLS is required without cert/key.
func LoadSMTPConfig() (SMTPConfig, error) {
	listenAddr := strings.TrimSpace(os.Getenv("SMTP_INGRESS_ADDR"))
	if listenAddr == "" {
		listenAddr = ":2525"
	}
	guardURL := strings.TrimSpace(os.Getenv("GUARD_ENGINE_URL"))
	if guardURL == "" {
		guardURL = "http://127.0.0.1:8081"
	}
	hostname := strings.TrimSpace(os.Getenv("MAIL_HOSTNAME"))
	if hostname == "" {
		hostname = "smtp.send-it.io"
	}
	certFile := strings.TrimSpace(os.Getenv("SMTP_TLS_CERT"))
	keyFile := strings.TrimSpace(os.Getenv("SMTP_TLS_KEY"))
	implicitTLSAddr := strings.TrimSpace(os.Getenv("SMTP_TLS_ADDR"))
	requireTLS := strings.EqualFold(strings.TrimSpace(os.Getenv("SMTP_REQUIRE_TLS")), "true")

	if requireTLS && (certFile == "" || keyFile == "") {
		return SMTPConfig{}, errors.New("SMTP_REQUIRE_TLS=true requires both SMTP_TLS_CERT and SMTP_TLS_KEY (refusing silent TLS downgrade)")
	}
	if implicitTLSAddr != "" && (certFile == "" || keyFile == "") {
		return SMTPConfig{}, errors.New("SMTP_TLS_ADDR requires both SMTP_TLS_CERT and SMTP_TLS_KEY")
	}
	if (certFile == "") != (keyFile == "") {
		return SMTPConfig{}, errors.New("both SMTP_TLS_CERT and SMTP_TLS_KEY must be set together")
	}

	return SMTPConfig{
		ListenAddr:         listenAddr,
		ImplicitTLSAddr:    implicitTLSAddr,
		GuardEngineURL:     guardURL,
		InternalGuardToken: strings.TrimSpace(os.Getenv("INTERNAL_GUARD_TOKEN")),
		MailHostname:       hostname,
		TLSCertPath:        certFile,
		TLSKeyPath:         keyFile,
		RequireTLS:         requireTLS,
	}, nil
}
