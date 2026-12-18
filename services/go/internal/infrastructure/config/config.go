package config

import (
	"os"
	"strings"
)

// IngestConfig holds typed runtime configuration for the HTTP Ingest API service.
type IngestConfig struct {
	ListenAddr             string
	GuardEngineURL         string
	StateFilePath          string
	MailHostname           string
	TrackingHMACSecret     string
	UserSessionSecret      string
	PreferenceHMACSecret   string
	AIAdjudicatorURL       string
	PublicTrackingBaseURL  string
}

// LoadIngestConfig reads Ingest API configuration from environment variables with safe defaults.
func LoadIngestConfig() IngestConfig {
	listenAddr := strings.TrimSpace(os.Getenv("INGEST_API_ADDR"))
	if listenAddr == "" {
		listenAddr = ":8080"
	}
	guardURL := strings.TrimSpace(os.Getenv("GUARD_ENGINE_URL"))
	if guardURL == "" {
		guardURL = "http://localhost:8081"
	}
	publicBase := strings.TrimRight(strings.TrimSpace(os.Getenv("PUBLIC_TRACKING_BASE_URL")), "/")
	if publicBase == "" {
		publicBase = "http://localhost:8080"
	}
	dataFile := strings.TrimSpace(os.Getenv("SENDIT_DATA_FILE"))
	if dataFile == "" {
		dataFile = strings.TrimSpace(os.Getenv("SENDIT_STATE_FILE"))
	}
	return IngestConfig{
		ListenAddr:            listenAddr,
		GuardEngineURL:        guardURL,
		StateFilePath:         dataFile,
		MailHostname:          strings.TrimSpace(os.Getenv("MAIL_HOSTNAME")),
		TrackingHMACSecret:    strings.TrimSpace(os.Getenv("TRACKING_HMAC_SECRET")),
		UserSessionSecret:     strings.TrimSpace(os.Getenv("USER_SESSION_SECRET")),
		PreferenceHMACSecret:  strings.TrimSpace(os.Getenv("PREFERENCE_HMAC_SECRET")),
		AIAdjudicatorURL:      strings.TrimRight(strings.TrimSpace(os.Getenv("AI_ADJUDICATOR_URL")), "/"),
		PublicTrackingBaseURL: publicBase,
	}
}

// SMTPConfig holds typed runtime configuration for the SMTP Submission Ingress service.
type SMTPConfig struct {
	ListenAddr     string
	ImplicitTLSAddr string
	GuardEngineURL string
	MailHostname   string
	TLSCertPath    string
	TLSKeyPath     string
	RequireTLS     bool
}

// LoadSMTPConfig reads SMTP Ingress configuration from environment variables with safe defaults.
func LoadSMTPConfig() SMTPConfig {
	listenAddr := strings.TrimSpace(os.Getenv("SMTP_INGRESS_ADDR"))
	if listenAddr == "" {
		listenAddr = ":2525"
	}
	guardURL := strings.TrimSpace(os.Getenv("GUARD_ENGINE_URL"))
	if guardURL == "" {
		guardURL = "http://localhost:8081"
	}
	hostname := strings.TrimSpace(os.Getenv("MAIL_HOSTNAME"))
	if hostname == "" {
		hostname = "smtp.send-it.io"
	}
	certFile := strings.TrimSpace(os.Getenv("SMTP_TLS_CERT"))
	keyFile := strings.TrimSpace(os.Getenv("SMTP_TLS_KEY"))
	requireTLS := strings.EqualFold(strings.TrimSpace(os.Getenv("SMTP_REQUIRE_TLS")), "true") &&
		certFile != "" && keyFile != ""

	return SMTPConfig{
		ListenAddr:      listenAddr,
		ImplicitTLSAddr: strings.TrimSpace(os.Getenv("SMTP_TLS_ADDR")),
		GuardEngineURL:  guardURL,
		MailHostname:    hostname,
		TLSCertPath:     certFile,
		TLSKeyPath:      keyFile,
		RequireTLS:      requireTLS,
	}
}
