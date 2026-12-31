// Package app wires all FeedLoom dependencies via explicit manual dependency injection.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	jl "github.com/mudssky/jobloom/go"

	"github.com/mudssky/feedloom/internal/api"
	"github.com/mudssky/feedloom/internal/config"
	"github.com/mudssky/feedloom/internal/discovery"
	"github.com/mudssky/feedloom/internal/ingest"
	"github.com/mudssky/feedloom/internal/internalapi"
	"github.com/mudssky/feedloom/internal/jobs"
	"github.com/mudssky/feedloom/internal/media"
	"github.com/mudssky/feedloom/internal/rss"
	"github.com/mudssky/feedloom/internal/storage"
	"github.com/mudssky/feedloom/internal/store"
	"github.com/mudssky/feedloom/internal/vault"
)

// App holds all initialized long-lived components for a FeedLoom server instance.
type App struct {
	Config    config.Config
	Logger    *slog.Logger
	Store     *store.Store
	Storage   *storage.Store
	Vault     *vault.Vault
	Jobs      *jobs.Engine
	Media     *media.Service
	Discovery *discovery.Syncer
	Ingest    *ingest.Service
	RSS       *rss.Adapter
	Server    *api.Server
}

// Options configures optional hooks and metadata passed into New.
type Options struct {
	Version     string
	Logger      *slog.Logger
	AutoMigrate bool
}

// New constructs and validates all FeedLoom subsystems using explicit Manual DI.
func New(ctx context.Context, cfg config.Config, opts Options) (*App, error) {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}

	v, err := vault.New(cfg.VaultMasterKey)
	if err != nil {
		return nil, fmt.Errorf("init vault: %w", err)
	}

	st, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("init store: %w", err)
	}

	cleanup := true
	defer func() {
		if cleanup {
			st.Close()
		}
	}()

	if opts.AutoMigrate {
		if err := st.Migrate(ctx); err != nil {
			return nil, fmt.Errorf("migrate database: %w", err)
		}
	}

	blobs, err := storage.Open(ctx, cfg.Storage)
	if err != nil {
		return nil, fmt.Errorf("init storage: %w", err)
	}
	defer func() {
		if cleanup {
			_ = blobs.Close()
		}
	}()

	eng, err := jobs.Open(ctx, cfg.DatabaseURL, jobs.OpenOptions{
		ServiceName:       "feedloom",
		Concurrency:       4,
		PollInterval:      cfg.JobPollInterval,
		SchedulerInterval: cfg.JobSchedulerInterval,
	})
	if err != nil {
		return nil, fmt.Errorf("init jobloom: %w", err)
	}
	defer func() {
		if cleanup {
			_ = eng.Close()
		}
	}()

	mediaSvc := media.NewService(st, blobs, media.Options{
		MaxBytes:         cfg.MaxMediaBytes,
		AllowPrivateHTTP: cfg.AllowPrivateHTTP,
		Logger:           logger,
	})
	discSyncer := discovery.NewSyncer(st, eng.Loom, eng.Backend, logger)
	ingestSvc := ingest.NewService(st, eng.Loom, logger)
	rssAdapter := rss.NewAdapter(ingestSvc, cfg.AllowPrivateHTTP, logger)
	internalHandler := internalapi.NewHandler(st, v, mediaSvc, logger)

	if err := registerCoreJobHandlers(eng.Loom, ingestSvc, mediaSvc, rssAdapter); err != nil {
		return nil, fmt.Errorf("register job handlers: %w", err)
	}

	if cfg.AuthPassword == "" {
		logger.Warn("admin_auth_disabled", "hint", "set FEEDLOOM_AUTH_PASSWORD before exposing beyond localhost")
	}

	srv := api.NewServer(api.Config{
		Version:        opts.Version,
		Logger:         logger,
		Store:          st,
		Blobs:          blobs,
		Vault:          v,
		Jobs:           eng,
		AuthPassword:   cfg.AuthPassword,
		WorkerAPIToken: cfg.WorkerAPIToken,
		InternalRouter: internalHandler.Router(),
	})

	cleanup = false
	return &App{
		Config:    cfg,
		Logger:    logger,
		Store:     st,
		Storage:   blobs,
		Vault:     v,
		Jobs:      eng,
		Media:     mediaSvc,
		Discovery: discSyncer,
		Ingest:    ingestSvc,
		RSS:       rssAdapter,
		Server:    srv,
	}, nil
}

func registerCoreJobHandlers(loom *jl.Loom, ing *ingest.Service, m *media.Service, r *rss.Adapter) error {
	if err := loom.RegisterJob(jobs.JobTypeIngestEntries, ing.HandleJob); err != nil {
		return fmt.Errorf("register %s: %w", jobs.JobTypeIngestEntries, err)
	}
	if err := loom.RegisterJob(jobs.JobTypeMediaFetch, m.HandleFetchJob); err != nil {
		return fmt.Errorf("register %s: %w", jobs.JobTypeMediaFetch, err)
	}
	if err := loom.RegisterJob(jobs.JobTypeBuiltinRSSSync, r.HandleSyncJob); err != nil {
		return fmt.Errorf("register %s: %w", jobs.JobTypeBuiltinRSSSync, err)
	}
	return nil
}

// Close releases all owned subsystems gracefully.
func (a *App) Close() error {
	if a == nil {
		return nil
	}
	var errs []error
	if a.Jobs != nil {
		if err := a.Jobs.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if a.Storage != nil {
		if err := a.Storage.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if a.Store != nil {
		a.Store.Close()
	}
	return errors.Join(errs...)
}

// Run starts the HTTP server, worker discovery loop, and Go-side JobLoom queues
// (ingest, media, builtin_rss) until ctx is canceled.
func (a *App) Run(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var wg sync.WaitGroup
	wg.Go(func() {
		a.Discovery.Run(runCtx, a.Config.DiscoveryPeriod)
	})

	workerErrCh := make(chan error, 1)
	wg.Go(func() {
		if err := a.Jobs.Loom.Start(runCtx); err != nil && !errors.Is(err, context.Canceled) {
			workerErrCh <- err
		}
	})

	httpErr := a.ServeHTTP(runCtx)
	cancel()
	wg.Wait()

	select {
	case wErr := <-workerErrCh:
		return errors.Join(httpErr, wErr)
	default:
		return httpErr
	}
}

// ServeHTTP runs the HTTP server until ctx is canceled and shuts down gracefully.
func (a *App) ServeHTTP(ctx context.Context) error {
	httpSrv := &http.Server{
		Addr:              a.Config.ListenAddr,
		Handler:           a.Server.Router(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		a.Logger.Info("http_server_listening", "addr", a.Config.ListenAddr, "config", a.Config.String())
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), a.Config.ShutdownTimeout)
		defer cancel()
		if err := httpSrv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown http server: %w", err)
		}
		return <-errCh
	}
}
