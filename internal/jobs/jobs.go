// Package jobs integrates FeedLoom with JobLoom over the shared PostgreSQL
// database, exposing worker discovery, queue dispatch, and the read-only Ops UI.
package jobs

import (
	"context"
	"fmt"
	"net/http"
	"time"

	jl "github.com/mudssky/jobloom/go"
	jlpg "github.com/mudssky/jobloom/go/backend/postgres"
	jlui "github.com/mudssky/jobloom/go/webui"
)

const (
	// QueueIngest receives canonical FeedEntry batches from external Workers and built-in adapters.
	QueueIngest = "ingest"
	// QueueMedia runs Go-side public image caching jobs.
	QueueMedia = "media"
	// QueueBuiltinRSS runs built-in RSS/Atom/JSON Feed sync jobs.
	QueueBuiltinRSS = "builtin_rss"
	// QueueCrawlDefault is the default queue for external site crawl jobs.
	QueueCrawlDefault = "crawl"
	// QueueInteractive prioritizes manual user-triggered syncs and unlocks.
	QueueInteractive = "interactive"

	// JobTypeIngestEntries is the canonical job type for回流 entry batches into Go control plane.
	JobTypeIngestEntries = "ingest.entries"
	// JobTypeMediaFetch downloads and caches a public external image into gocloud.dev/blob.
	JobTypeMediaFetch = "media.fetch"
	// JobTypeBuiltinRSSSync runs a built-in RSS/Atom/JSON Feed incremental sync.
	JobTypeBuiltinRSSSync = "builtin.rss.sync"
)

// Engine owns the JobLoom PostgreSQL backend and Loom facade.
type Engine struct {
	Backend *jlpg.Backend
	Loom    *jl.Loom
}

// OpenOptions configures JobLoom runtime cadence for FeedLoom.
// Because PostgreSQL LISTEN/NOTIFY wakes workers immediately on enqueue, the
// fallback poll interval defaults to 2s to keep idle database queries low.
type OpenOptions struct {
	ServiceName       string
	Concurrency       int
	PollInterval      time.Duration
	SchedulerInterval time.Duration
}

// Open initializes JobLoom against the shared PostgreSQL database (auto-migrating
// Spec v1 rev 0002 tables under the default jobloom_ prefix).
func Open(ctx context.Context, dsn string, opts OpenOptions) (*Engine, error) {
	serviceName := opts.ServiceName
	if serviceName == "" {
		serviceName = "feedloom"
	}
	concurrency := opts.Concurrency
	if concurrency <= 0 {
		concurrency = 4
	}
	pollInterval := opts.PollInterval
	if pollInterval <= 0 {
		pollInterval = 2 * time.Second
	}
	schedulerInterval := opts.SchedulerInterval
	if schedulerInterval <= 0 {
		schedulerInterval = 2 * time.Second
	}
	backend, err := jlpg.Open(ctx, jlpg.Config{
		DSN:                dsn,
		Naming:             jl.DatabaseNamingConfig{TablePrefix: "jobloom_"},
		AutoMigrate:        true,
		EnableListenNotify: true,
	})
	if err != nil {
		return nil, fmt.Errorf("open jobloom postgres backend: %w", err)
	}
	loom := jl.New(
		jl.WithServiceName(serviceName),
		jl.WithBackend(backend),
		jl.WithFairQueues(QueueIngest, QueueMedia, QueueBuiltinRSS),
		jl.WithRuntime(jl.RuntimeOptions{
			Concurrency:       concurrency,
			PollInterval:      pollInterval,
			SchedulerInterval: schedulerInterval,
		}),
	)
	return &Engine{
		Backend: backend,
		Loom:    loom,
	}, nil
}

// Close shuts down the underlying JobLoom backend.
func (e *Engine) Close() error {
	if e == nil || e.Backend == nil {
		return nil
	}
	return e.Backend.Close()
}

// ReadOnlyWebUIHandler returns a net/http handler serving the embedded JobLoom
// Ops console in read-only mode. Mount under /_jobloom/ with http.StripPrefix.
func (e *Engine) ReadOnlyWebUIHandler() http.Handler {
	ops := jl.ReadOnlyHTTPHandler(
		e.Backend,
		e.Loom.Health,
		jl.WithPublicLabels(
			"auth_required",
			"verification_required",
			"fetching",
			"parsing",
			"uploading",
			"ingesting",
		),
	)
	return jlui.Handler(ops)
}
