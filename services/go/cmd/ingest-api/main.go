package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/send-it/sendit-core/internal/infrastructure/config"
	"github.com/send-it/sendit-core/internal/infrastructure/guard"
	"github.com/send-it/sendit-core/internal/infrastructure/mta"
	"github.com/send-it/sendit-core/internal/infrastructure/platform"
	"github.com/send-it/sendit-core/internal/interfaces/httpapi"
	"github.com/send-it/sendit-core/internal/modules/apikey"
	"github.com/send-it/sendit-core/internal/modules/messaging"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := config.LoadIngestConfig()
	if err := cfg.ValidateProduction(); err != nil {
		logger.Error("ingest-api configuration validation failed", "error", err)
		os.Exit(1)
	}

	mailer, err := mta.NewFromEnv()
	if err != nil {
		logger.Error("failed to initialize native linux mail driver", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Bootstrap PostgreSQL (pgx/v5 + migrations), Valkey (GCRA + Pub/Sub), NATS JetStream, and ClickHouse OLAP.
	rt := platform.Bootstrap(ctx, cfg.DataStoresConfig, logger)
	defer rt.Close()

	srv := httpapi.NewServerWithRuntime(
		cfg,
		rt,
		apikey.NewFromEnv(),
		guard.NewHTTPClient(cfg.GuardEngineURL),
		messaging.NewMemoryStore(1000),
		mailer,
		logger,
	)

	// Start background workers (scheduled sends, delayed drips, proactive alerts, daily warmup & auto-sunset).
	srv.StartWorkers(ctx)

	httpServer := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           srv.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		logger.Info("shutting down ingest-api gracefully")
		_ = httpServer.Shutdown(shutdownCtx)
		srv.Close(shutdownCtx)
	}()

	logger.Info("Send-It Go ingest-api listening",
		"addr", cfg.ListenAddr,
		"guard_url", cfg.GuardEngineURL,
		"mail_driver", mailer.Driver(),
		"state_backend", rt.Backend.BackendName(),
		"nats_enabled", rt.Bus != nil && rt.Bus.Enabled(),
		"clickhouse_enabled", rt.Analytics != nil && rt.Analytics.Enabled(),
		"dev_mode", config.IsDevMode(),
	)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("ingest-api terminated", "error", err)
		os.Exit(1)
	}
}
