// Package discovery synchronizes online JobLoom external Workers into FeedLoom's
// sources catalog and configures their declared cross-process resource rate limits.
package discovery

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"time"

	jl "github.com/mudssky/jobloom/go"

	"github.com/mudssky/feedloom/internal/store"
	"github.com/mudssky/feedloom/internal/store/sqlcgen"
)

// WorkerMetadata is the JSON shape external Workers publish via JobLoom metadata_json.
type WorkerMetadata struct {
	Sources []SourceManifest `json:"sources"`
}

// SourceManifest describes one site/source capability declared by an external Worker.
type SourceManifest struct {
	SourceID         string           `json:"source_id"`
	DisplayName      string           `json:"display_name"`
	AuthMode         string           `json:"auth_mode"`
	Capabilities     map[string]any   `json:"capabilities"`
	ConfigSchema     map[string]any   `json:"config_schema"`
	DisplayHints     map[string]any   `json:"display_hints"`
	DefaultRateLimit *RateLimitConfig `json:"default_rate_limit,omitempty"`
}

// RateLimitConfig maps directly onto JobLoom's cross-process resource_limits table.
type RateLimitConfig struct {
	MaxConcurrency *int   `json:"max_concurrency,omitempty"`
	MinIntervalMS  *int64 `json:"min_interval_ms,omitempty"`
}

// Syncer reads online JobLoom workers and mirrors their declared sources into PostgreSQL.
type Syncer struct {
	store  *store.Store
	loom   *jl.Loom
	limits jl.ResourceLimitStore
	logger *slog.Logger
}

// NewSyncer creates a Syncer wired with explicit store and JobLoom dependencies.
func NewSyncer(st *store.Store, loom *jl.Loom, limits jl.ResourceLimitStore, logger *slog.Logger) *Syncer {
	if logger == nil {
		logger = slog.Default()
	}
	return &Syncer{
		store:  st,
		loom:   loom,
		limits: limits,
		logger: logger,
	}
}

// SyncOnce reads all online JobLoom workers, upserts declared sources & resource limits,
// and marks vanished worker sources as offline.
func (s *Syncer) SyncOnce(ctx context.Context) (int, error) {
	workers, err := s.loom.ListWorkers(ctx, jl.WorkerFilter{Status: jl.WorkerStatusOnline})
	if err != nil {
		return 0, err
	}

	onlineSet := make(map[string]struct{})
	synced := 0
	for _, w := range workers {
		if len(w.Metadata) == 0 {
			continue
		}
		var meta WorkerMetadata
		if err := json.Unmarshal(w.Metadata, &meta); err != nil {
			s.logger.Warn("worker_metadata_invalid", "worker_id", w.WorkerID, "error", err)
			continue
		}
		seenAt := w.LastHeartbeatAt
		for _, src := range meta.Sources {
			sourceID := strings.TrimSpace(src.SourceID)
			if sourceID == "" || sourceID == store.BuiltinRSSSourceID {
				continue
			}
			displayName := strings.TrimSpace(src.DisplayName)
			if displayName == "" {
				displayName = sourceID
			}
			authMode := normalizeAuthMode(src.AuthMode)
			capsJSON := mustMarshalObject(src.Capabilities)
			schemaJSON := mustMarshalObject(src.ConfigSchema)
			hintsJSON := mustMarshalObject(src.DisplayHints)

			if _, err := s.store.Queries.UpsertSource(ctx, sqlcgen.UpsertSourceParams{
				ID:               sourceID,
				Kind:             "worker",
				DisplayName:      displayName,
				AuthMode:         authMode,
				WorkerStatus:     "online",
				CapabilitiesJson: capsJSON,
				ConfigSchemaJson: schemaJSON,
				DisplayHintsJson: hintsJSON,
				LastSeenAt:       &seenAt,
			}); err != nil {
				s.logger.Error("upsert_discovered_source_failed", "source_id", sourceID, "error", err)
				continue
			}
			onlineSet[sourceID] = struct{}{}
			synced++

			if s.limits != nil && src.DefaultRateLimit != nil {
				s.applyRateLimit(ctx, sourceID, src.DefaultRateLimit)
			}
		}
	}

	onlineIDs := make([]string, 0, len(onlineSet))
	for id := range onlineSet {
		onlineIDs = append(onlineIDs, id)
	}
	if _, err := s.store.Queries.MarkStaleWorkerSourcesOffline(ctx, onlineIDs); err != nil {
		return synced, err
	}
	return synced, nil
}

// Run executes SyncOnce on a fixed ticker until ctx is canceled.
func (s *Syncer) Run(ctx context.Context, period time.Duration) {
	if period <= 0 {
		period = 15 * time.Second
	}
	if _, err := s.SyncOnce(ctx); err != nil {
		s.logger.Warn("initial_worker_discovery_failed", "error", err)
	}
	ticker := time.NewTicker(period)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if _, err := s.SyncOnce(ctx); err != nil {
				s.logger.Warn("worker_discovery_sync_failed", "error", err)
			}
		}
	}
}

func (s *Syncer) applyRateLimit(ctx context.Context, sourceID string, cfg *RateLimitConfig) {
	if cfg.MaxConcurrency == nil && cfg.MinIntervalMS == nil {
		return
	}
	limit := jl.ResourceLimit{
		ResourceKey:    "site:" + sourceID,
		MaxConcurrency: cfg.MaxConcurrency,
	}
	if cfg.MinIntervalMS != nil {
		d := time.Duration(*cfg.MinIntervalMS) * time.Millisecond
		limit.MinInterval = &d
	}
	if _, err := s.limits.SetResourceLimit(ctx, limit); err != nil {
		s.logger.Warn("set_source_rate_limit_failed", "source_id", sourceID, "error", err)
	}
}

func normalizeAuthMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "optional":
		return "optional"
	case "required":
		return "required"
	default:
		return "none"
	}
}

func mustMarshalObject(m map[string]any) []byte {
	if m == nil {
		return []byte("{}")
	}
	b, err := json.Marshal(m)
	if err != nil {
		return []byte("{}")
	}
	return b
}
