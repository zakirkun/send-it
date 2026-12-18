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

	srv := httpapi.NewServer(
		apikey.NewFromEnv(),
		guard.NewHTTPClient(cfg.GuardEngineURL),
		messaging.NewPersistentStore(1000, cfg.StateFilePath),
		mailer,
		logger,
	)

	httpServer := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           srv.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		logger.Info("shutting down ingest-api gracefully")
		_ = httpServer.Shutdown(shutdownCtx)
	}()

	logger.Info("Send-It Go ingest-api listening",
		"addr", cfg.ListenAddr,
		"guard_url", cfg.GuardEngineURL,
		"mail_driver", mailer.Driver(),
		"data_file", cfg.StateFilePath,
		"dev_mode", config.IsDevMode(),
	)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("ingest-api terminated", "error", err)
		os.Exit(1)
	}
}
