package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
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

// DataStoresConfig holds shared datastore, cache, event bus, and OLAP settings for all Go services.
type DataStoresConfig struct {
	DatabaseURL        string
	PGAutoMigrate      bool
	PGMigrationsDir    string
	ValkeyURL          string
	NATSURL            string
	ClickHouseURL      string
	ClickHouseUser     string
	ClickHousePassword string
	ClickHouseDB       string
	StateFilePath      string
	WorkerTickInterval time.Duration
}

// LoadDataStoresConfig loads shared PostgreSQL, Valkey, NATS, ClickHouse, and file fallback settings.
func LoadDataStoresConfig() DataStoresConfig {
	dataFile := strings.TrimSpace(os.Getenv("SENDIT_DATA_FILE"))
	if dataFile == "" {
		dataFile = strings.TrimSpace(os.Getenv("SENDIT_STATE_FILE"))
	}
	valkeyURL := strings.TrimSpace(os.Getenv("VALKEY_URL"))
	if valkeyURL == "" {
		valkeyURL = strings.TrimSpace(os.Getenv("REDIS_URL"))
	}
	pgAutoMigrate := true
	if raw := strings.TrimSpace(os.Getenv("PG_AUTO_MIGRATE")); raw != "" {
		pgAutoMigrate = strings.EqualFold(raw, "true") || raw == "1"
	}
	migDir := strings.TrimSpace(os.Getenv("PG_MIGRATIONS_DIR"))
	if migDir == "" {
		migDir = "infra/migrations/postgres"
	}
	chDB := strings.TrimSpace(os.Getenv("CLICKHOUSE_DB"))
	if chDB == "" {
		chDB = "sendit"
	}
	tick := 5 * time.Second
	if raw := strings.TrimSpace(os.Getenv("WORKER_TICK_SECONDS")); raw != "" {
		if secs, err := strconv.Atoi(raw); err == nil && secs >= 1 && secs <= 300 {
			tick = time.Duration(secs) * time.Second
		}
	}
	return DataStoresConfig{
		DatabaseURL:        strings.TrimSpace(os.Getenv("DATABASE_URL")),
		PGAutoMigrate:      pgAutoMigrate,
		PGMigrationsDir:    migDir,
		ValkeyURL:          valkeyURL,
		NATSURL:            strings.TrimSpace(os.Getenv("NATS_URL")),
		ClickHouseURL:      strings.TrimRight(strings.TrimSpace(os.Getenv("CLICKHOUSE_URL")), "/"),
		ClickHouseUser:     strings.TrimSpace(os.Getenv("CLICKHOUSE_USER")),
		ClickHousePassword: strings.TrimSpace(os.Getenv("CLICKHOUSE_PASSWORD")),
		ClickHouseDB:       chDB,
		StateFilePath:      dataFile,
		WorkerTickInterval: tick,
	}
}

// IngestConfig holds typed runtime configuration for the HTTP Ingest API service.
type IngestConfig struct {
	DataStoresConfig
	SendItEnv                string
	ListenAddr               string
	GuardEngineURL           string
	InternalGuardToken       string
	AIAdjudicatorURL         string
	InternalAdjudicatorToken string
	MailHostname             string
	MaildirRoot              string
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
	ds := LoadDataStoresConfig()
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
	var allowedOrigins []string
	for _, raw := range strings.Split(os.Getenv("ALLOWED_CORS_ORIGINS"), ",") {
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			allowedOrigins = append(allowedOrigins, trimmed)
		}
	}
	return IngestConfig{
		DataStoresConfig:         ds,
		SendItEnv:                strings.TrimSpace(os.Getenv("SENDIT_ENV")),
		ListenAddr:               listenAddr,
		GuardEngineURL:           guardURL,
		InternalGuardToken:       strings.TrimSpace(os.Getenv("INTERNAL_GUARD_TOKEN")),
		AIAdjudicatorURL:         strings.TrimRight(strings.TrimSpace(os.Getenv("AI_ADJUDICATOR_URL")), "/"),
		InternalAdjudicatorToken: strings.TrimSpace(os.Getenv("INTERNAL_ADJUDICATOR_TOKEN")),
		MailHostname:             strings.TrimSpace(os.Getenv("MAIL_HOSTNAME")),
		MaildirRoot:              strings.TrimSpace(os.Getenv("SENDIT_MAILDIR_ROOT")),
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
	DataStoresConfig
	ListenAddr            string
	ImplicitTLSAddr       string
	GuardEngineURL        string
	InternalGuardToken    string
	MailHostname          string
	TLSCertPath           string
	TLSKeyPath            string
	RequireTLS            bool
	EnforceDomainApproval bool
}

// LoadSMTPConfig reads SMTP Ingress configuration and fails closed when TLS is required without cert/key.
func LoadSMTPConfig() (SMTPConfig, error) {
	ds := LoadDataStoresConfig()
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
		DataStoresConfig:      ds,
		ListenAddr:            listenAddr,
		ImplicitTLSAddr:       implicitTLSAddr,
		GuardEngineURL:        guardURL,
		InternalGuardToken:    strings.TrimSpace(os.Getenv("INTERNAL_GUARD_TOKEN")),
		MailHostname:          hostname,
		TLSCertPath:           certFile,
		TLSKeyPath:            keyFile,
		RequireTLS:            requireTLS,
		EnforceDomainApproval: strings.EqualFold(strings.TrimSpace(os.Getenv("ENFORCE_DOMAIN_APPROVAL")), "true"),
	}, nil
}
