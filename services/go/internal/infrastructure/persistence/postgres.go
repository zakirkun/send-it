package persistence

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresBackend wraps a pgx/v5 connection pool for durable ACID state storage,
// atomic idempotency claims, and automated numbered SQL migration execution.
type PostgresBackend struct {
	pool   *pgxpool.Pool
	logger *slog.Logger
}

// ConnectPostgres opens a pgxpool.Pool with production-safe timeouts and verifies connectivity.
func ConnectPostgres(ctx context.Context, databaseURL string, logger *slog.Logger) (*PostgresBackend, error) {
	dsn := strings.TrimSpace(databaseURL)
	if dsn == "" {
		return nil, errors.New("DATABASE_URL is empty")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	cfg.MaxConns = 25
	cfg.MinConns = 2
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.MaxConnIdleTime = 5 * time.Minute
	cfg.HealthCheckPeriod = 30 * time.Second

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return &PostgresBackend{pool: pool, logger: logger}, nil
}

func (p *PostgresBackend) Pool() *pgxpool.Pool { return p.pool }
func (p *PostgresBackend) BackendName() string { return "postgres" }

func (p *PostgresBackend) Close() error {
	if p.pool != nil {
		p.pool.Close()
	}
	return nil
}

// RunMigrations executes all *.sql files in migrationsDir in lexicographical order,
// tracking applied versions in `schema_migrations` so migrations are idempotent across restarts.
func (p *PostgresBackend) RunMigrations(ctx context.Context, migrationsDir string) (int, error) {
	if p.pool == nil {
		return 0, errors.New("postgres pool not initialized")
	}
	if _, err := p.pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
	`); err != nil {
		return 0, fmt.Errorf("ensure schema_migrations: %w", err)
	}

	entries, err := os.ReadDir(migrationsDir)
	if err != nil {
		return 0, fmt.Errorf("read migrations dir %q: %w", migrationsDir, err)
	}
	files := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".sql") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)

	applied := 0
	for _, name := range files {
		var exists bool
		if err := p.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version = $1)`, name).Scan(&exists); err != nil {
			return applied, fmt.Errorf("check migration %s: %w", name, err)
		}
		if exists {
			continue
		}
		rawSQL, err := os.ReadFile(filepath.Join(migrationsDir, name))
		if err != nil {
			return applied, fmt.Errorf("read migration %s: %w", name, err)
		}
		tx, err := p.pool.BeginTx(ctx, pgx.TxOptions{})
		if err != nil {
			return applied, fmt.Errorf("begin migration %s: %w", name, err)
		}
		if _, err := tx.Exec(ctx, string(rawSQL)); err != nil {
			_ = tx.Rollback(ctx)
			return applied, fmt.Errorf("exec migration %s: %w", name, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version) VALUES ($1) ON CONFLICT DO NOTHING`, name); err != nil {
			_ = tx.Rollback(ctx)
			return applied, fmt.Errorf("record migration %s: %w", name, err)
		}
		if err := tx.Commit(ctx); err != nil {
			return applied, fmt.Errorf("commit migration %s: %w", name, err)
		}
		applied++
		if p.logger != nil {
			p.logger.Info("applied postgres migration", "version", name)
		}
	}
	return applied, nil
}

// LoadNamespace loads the durable JSONB state snapshot for a bounded context.
func (p *PostgresBackend) LoadNamespace(ctx context.Context, namespace string) ([]byte, bool, error) {
	if p.pool == nil {
		return nil, false, nil
	}
	var raw []byte
	err := p.pool.QueryRow(ctx,
		`SELECT payload FROM platform_state_snapshots WHERE namespace = $1`,
		sanitizeNamespace(namespace),
	).Scan(&raw)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return raw, len(raw) > 0, nil
}

// SaveNamespace atomically upserts a bounded-context JSONB snapshot with monotonic version tracking.
func (p *PostgresBackend) SaveNamespace(ctx context.Context, namespace string, payload []byte) error {
	if p.pool == nil || len(payload) == 0 {
		return nil
	}
	_, err := p.pool.Exec(ctx, `
		INSERT INTO platform_state_snapshots (namespace, payload, version, updated_at)
		VALUES ($1, $2::jsonb, 1, NOW())
		ON CONFLICT (namespace) DO UPDATE
		SET payload = EXCLUDED.payload,
		    version = platform_state_snapshots.version + 1,
		    updated_at = NOW()
	`, sanitizeNamespace(namespace), string(payload))
	return err
}

// ReserveIdempotency atomically claims (workspace_id, idempotency_key) in PostgreSQL.
// Returns (existingMessageID, true, nil) if already claimed, or ("", false, nil) if newly claimed.
func (p *PostgresBackend) ReserveIdempotency(ctx context.Context, workspaceID, key, messageID string) (string, bool, error) {
	if p.pool == nil || strings.TrimSpace(key) == "" {
		return "", false, nil
	}
	tag, err := p.pool.Exec(ctx, `
		INSERT INTO message_idempotency (workspace_id, idempotency_key, message_id)
		VALUES ($1, $2, $3)
		ON CONFLICT (workspace_id, idempotency_key) DO NOTHING
	`, workspaceID, key, messageID)
	if err != nil {
		return "", false, err
	}
	if tag.RowsAffected() == 1 {
		return "", false, nil
	}
	var existing string
	if err := p.pool.QueryRow(ctx,
		`SELECT message_id FROM message_idempotency WHERE workspace_id = $1 AND idempotency_key = $2`,
		workspaceID, key,
	).Scan(&existing); err != nil {
		return "", false, err
	}
	return existing, true, nil
}
