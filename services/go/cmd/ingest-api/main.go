package main

import (
	"log/slog"
	"net/http"
	"os"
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
	}

	logger.Info("Send-It Go ingest-api listening",
		"addr", cfg.ListenAddr,
		"guard_url", cfg.GuardEngineURL,
		"mail_driver", mailer.Driver(),
		"data_file", cfg.StateFilePath,
	)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("ingest-api terminated", "error", err)
		os.Exit(1)
	}
}
