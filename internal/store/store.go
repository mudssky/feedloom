// Package store owns PostgreSQL connectivity, embedded goose migrations,
// UUIDv7 ID generation, and sqlc-backed queries for FeedLoom.
package store

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/mudssky/feedloom/internal/store/sqlcgen"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// BuiltinRSSSourceID is the canonical source_id for FeedLoom's built-in RSS/Atom/JSON Feed adapter.
const BuiltinRSSSourceID = "builtin.rss"

// ErrNotFound is returned when a requested domain record does not exist.
var ErrNotFound = errors.New("record not found")

// Store manages the PostgreSQL pool and exposes sqlc Queries.
type Store struct {
	pool    *pgxpool.Pool
	Queries *sqlcgen.Queries
}

// Open connects to PostgreSQL using pgxpool and verifies connectivity.
func Open(ctx context.Context, dsn string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect database: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return &Store{
		pool:    pool,
		Queries: sqlcgen.New(pool),
	}, nil
}

// Close releases all pooled database connections.
func (s *Store) Close() {
	if s != nil && s.pool != nil {
		s.pool.Close()
	}
}

// Pool exposes the underlying pgxpool for health checks and low-level diagnostics.
func (s *Store) Pool() *pgxpool.Pool {
	return s.pool
}

// Migrate runs embedded goose SQL migrations against PostgreSQL and seeds built-in sources.
func (s *Store) Migrate(ctx context.Context) error {
	sub, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		return fmt.Errorf("open embedded migrations: %w", err)
	}

	db := stdlib.OpenDBFromPool(s.pool)
	defer func() {
		_ = db.Close()
	}()

	provider, err := goose.NewProvider(goose.DialectPostgres, db, sub)
	if err != nil {
		return fmt.Errorf("create goose provider: %w", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return s.SeedBuiltinSources(ctx)
}

// SeedBuiltinSources ensures the built-in RSS/Atom/JSON Feed source is registered.
func (s *Store) SeedBuiltinSources(ctx context.Context) error {
	caps, err := json.Marshal(map[string]any{
		"sync_list": true,
		"formats":   []string{"rss", "atom", "json_feed"},
	})
	if err != nil {
		return fmt.Errorf("marshal rss capabilities: %w", err)
	}
	schema, err := json.Marshal(map[string]any{
		"type":     "object",
		"required": []string{"feed_url"},
		"properties": map[string]any{
			"feed_url": map[string]any{
				"type":   "string",
				"format": "uri",
				"title":  "Feed URL",
			},
		},
	})
	if err != nil {
		return fmt.Errorf("marshal rss config schema: %w", err)
	}
	hints, err := json.Marshal(map[string]any{
		"default_view":    "split",
		"primary_metrics": []string{},
	})
	if err != nil {
		return fmt.Errorf("marshal rss display hints: %w", err)
	}

	_, err = s.Queries.UpsertSource(ctx, sqlcgen.UpsertSourceParams{
		ID:               BuiltinRSSSourceID,
		Kind:             "builtin_rss",
		DisplayName:      "RSS / Atom / JSON Feed",
		AuthMode:         "none",
		WorkerStatus:     "builtin",
		CapabilitiesJson: caps,
		ConfigSchemaJson: schema,
		DisplayHintsJson: hints,
	})
	if err != nil {
		return fmt.Errorf("seed builtin.rss source: %w", err)
	}
	return nil
}

// ExecTx runs fn inside an explicit PostgreSQL transaction and rolls back on error.
func (s *Store) ExecTx(ctx context.Context, fn func(q *sqlcgen.Queries) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	if err := fn(s.Queries.WithTx(tx)); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

// NewID generates a time-ordered UUIDv7 for new business records.
func NewID() (uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, fmt.Errorf("generate uuidv7: %w", err)
	}
	return id, nil
}

// IsNotFound reports whether err represents a missing row from pgx or Store.
func IsNotFound(err error) bool {
	return errors.Is(err, ErrNotFound) || errors.Is(err, pgx.ErrNoRows)
}
