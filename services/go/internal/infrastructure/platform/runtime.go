package platform

import (
	"context"
	"log/slog"
	"time"

	"github.com/send-it/sendit-core/internal/infrastructure/analytics"
	"github.com/send-it/sendit-core/internal/infrastructure/bus"
	"github.com/send-it/sendit-core/internal/infrastructure/cache"
	"github.com/send-it/sendit-core/internal/infrastructure/config"
	"github.com/send-it/sendit-core/internal/infrastructure/persistence"
)

// Runtime holds all shared production infrastructure clients (PostgreSQL, Valkey, NATS JetStream,
// ClickHouse batch ingestor, and durable StateBackend) shared by both ingest-api and smtp-ingress.
type Runtime struct {
	Postgres   *persistence.PostgresBackend
	Valkey     *cache.ValkeyClient
	Limiter    *cache.HybridLimiter
	Bus        *bus.EventBus
	Analytics  *analytics.BatchIngestor
	Backend    persistence.StateBackend
	Logger     *slog.Logger
}

// Bootstrap initializes configured datastores, runs SQL migrations if enabled, and wires
// cross-process Valkey Pub/Sub state notifications cleanly. Unconfigured datastores degrade
// gracefully to local file/in-memory fallbacks so development & unit tests work seamlessly.
func Bootstrap(ctx context.Context, cfg config.DataStoresConfig, logger *slog.Logger) *Runtime {
	rt := &Runtime{
		Logger:  logger,
		Backend: persistence.NoopBackend{},
	}

	if cfg.DatabaseURL != "" {
		pg, err := persistence.ConnectPostgres(ctx, cfg.DatabaseURL, logger)
		if err != nil {
			if logger != nil {
				logger.Error("postgres connection failed; falling back to local backend", "error", err)
			}
		} else {
			rt.Postgres = pg
			if cfg.PGAutoMigrate {
				migCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
				applied, migErr := pg.RunMigrations(migCtx, cfg.PGMigrationsDir)
				cancel()
				if migErr != nil && logger != nil {
					logger.Warn("postgres auto-migration warning", "dir", cfg.PGMigrationsDir, "error", migErr)
				} else if logger != nil {
					logger.Info("postgres connected & migrations verified", "applied_new", applied)
				}
			}
			rt.Backend = pg
		}
	}

	if rt.Postgres == nil && cfg.StateFilePath != "" {
		rt.Backend = persistence.NewFileBackend(cfg.StateFilePath)
	}

	if cfg.ValkeyURL != "" {
		vk, err := cache.ConnectValkey(ctx, cfg.ValkeyURL, logger)
		if err != nil {
			if logger != nil {
				logger.Warn("valkey connection failed; falling back to local GCRA limiter", "error", err)
			}
		} else {
			rt.Valkey = vk
			// Wrap StateBackend so every save broadcasts invalidation to peer instances (ingest-api <-> smtp-ingress).
			rt.Backend = persistence.NewNotifyingBackend(rt.Backend, func(pubCtx context.Context, ns string) {
				vk.PublishStateChange(pubCtx, ns)
			})
			if logger != nil {
				logger.Info("valkey connected for distributed GCRA and cross-process state sync")
			}
		}
	}
	rt.Limiter = cache.NewHybridLimiter(rt.Valkey, logger)

	if cfg.NATSURL != "" {
		eb, err := bus.ConnectNATS(cfg.NATSURL, logger)
		if err != nil {
			if logger != nil {
				logger.Warn("nats jetstream connection failed; async bus disabled", "error", err)
			}
		} else {
			rt.Bus = eb
			if logger != nil {
				logger.Info("nats jetstream connected", "stream", bus.StreamName)
			}
		}
	}

	rt.Analytics = analytics.NewBatchIngestor(analytics.ClickHouseConfig{
		BaseURL:  cfg.ClickHouseURL,
		User:     cfg.ClickHouseUser,
		Password: cfg.ClickHousePassword,
		Database: cfg.ClickHouseDB,
	}, logger)

	return rt
}

// Close flushes buffered OLAP events and closes all infrastructure connections gracefully.
func (r *Runtime) Close() {
	if r == nil {
		return
	}
	if r.Analytics != nil {
		r.Analytics.Close()
	}
	if r.Bus != nil {
		_ = r.Bus.Close()
	}
	if r.Valkey != nil {
		_ = r.Valkey.Close()
	}
	if r.Postgres != nil {
		_ = r.Postgres.Close()
	}
}
