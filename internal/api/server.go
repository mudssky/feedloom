// Package api implements FeedLoom's HTTP handlers over chi and oapi-codegen strict server.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	jl "github.com/mudssky/jobloom/go"

	"github.com/mudssky/feedloom/internal/api/oapigen"
	"github.com/mudssky/feedloom/internal/jobs"
	"github.com/mudssky/feedloom/internal/storage"
	"github.com/mudssky/feedloom/internal/store"
	"github.com/mudssky/feedloom/internal/store/sqlcgen"
	"github.com/mudssky/feedloom/internal/vault"
	"github.com/mudssky/feedloom/web"
)

const (
	defaultPageLimit    = 30
	maxPageLimit        = 100
	streamPreviewImages = 9
)

// Server implements oapigen.StrictServerInterface and mounts auxiliary HTTP handlers.
type Server struct {
	version        string
	logger         *slog.Logger
	store          *store.Store
	blobs          *storage.Store
	vault          *vault.Vault
	jobs           *jobs.Engine
	authPassword   string
	workerAPIToken string
	internalRouter http.Handler
}

// Config configures an API Server instance.
type Config struct {
	Version        string
	Logger         *slog.Logger
	Store          *store.Store
	Blobs          *storage.Store
	Vault          *vault.Vault
	Jobs           *jobs.Engine
	AuthPassword   string
	WorkerAPIToken string
	InternalRouter http.Handler
}

// NewServer creates a Server wired with explicit dependencies.
func NewServer(cfg Config) *Server {
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	version := cfg.Version
	if version == "" {
		version = "dev"
	}
	return &Server{
		version:        version,
		logger:         logger,
		store:          cfg.Store,
		blobs:          cfg.Blobs,
		vault:          cfg.Vault,
		jobs:           cfg.Jobs,
		authPassword:   cfg.AuthPassword,
		workerAPIToken: cfg.WorkerAPIToken,
		internalRouter: cfg.InternalRouter,
	}
}

// Router builds the root chi HTTP router including OpenAPI handlers, media streaming,
// protected internal Worker routes, and the embedded read-only /_jobloom/ UI.
func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)

	// Internal Worker endpoints use dedicated X-FeedLoom-Worker-Token auth instead of user auth.
	if s.internalRouter != nil {
		r.Route("/internal/v1", func(ir chi.Router) {
			ir.Use(WorkerTokenMiddleware(s.workerAPIToken))
			ir.Mount("/", s.internalRouter)
		})
	}

	// User-facing API, media, and read-only /_jobloom/ share the optional single-admin gate.
	r.Group(func(ur chi.Router) {
		ur.Use(AdminAuthMiddleware(s.authPassword))

		strict := oapigen.NewStrictHandlerWithOptions(s, nil, oapigen.StrictHTTPServerOptions{
			RequestErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, err error) {
				writeProblem(w, http.StatusBadRequest, "invalid_request", "Invalid request", err.Error())
			},
			ResponseErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, err error) {
				s.logger.Error("http_handler_error", "error", err)
				writeProblem(w, http.StatusInternalServerError, "internal_error", "Internal server error", "Unexpected error while handling request.")
			},
		})
		oapigen.HandlerFromMux(strict, ur)

		ur.Get("/api/v1/media/{media_id}", s.handleServeMedia)

		if s.jobs != nil {
			ur.Handle("/_jobloom", http.RedirectHandler("/_jobloom/", http.StatusPermanentRedirect))
			ur.Mount("/_jobloom/", http.StripPrefix("/_jobloom", s.jobs.ReadOnlyWebUIHandler()))
		}

		// Embedded React SPA fallback (never intercept /api/* or /internal/* paths).
		spa := web.SPAHandler()
		ur.NotFound(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/internal/") {
				writeProblem(w, http.StatusNotFound, "not_found", "Endpoint not found", "")
				return
			}
			spa.ServeHTTP(w, r)
		})
	})

	return r
}

func (s *Server) handleServeMedia(w http.ResponseWriter, r *http.Request) {
	rawID := chi.URLParam(r, "media_id")
	id, err := uuid.Parse(rawID)
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid_media_id", "Invalid media_id", "media_id must be a valid UUID.")
		return
	}
	blobRow, err := s.store.Queries.GetMediaBlob(r.Context(), id)
	if err != nil {
		if store.IsNotFound(err) {
			writeProblem(w, http.StatusNotFound, "not_found", "Media not found", "No cached media exists for the given ID.")
			return
		}
		s.logger.Error("get_media_blob_failed", "media_id", id.String(), "error", err)
		writeProblem(w, http.StatusInternalServerError, "internal_error", "Internal error", "Failed to load media metadata.")
		return
	}

	reader, err := s.blobs.OpenReader(r.Context(), blobRow.ObjectKey)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeProblem(w, http.StatusNotFound, "not_found", "Media object missing", "Cached media payload is unavailable.")
			return
		}
		s.logger.Error("open_media_blob_failed", "media_id", id.String(), "error", err)
		writeProblem(w, http.StatusInternalServerError, "internal_error", "Internal error", "Failed to open media payload.")
		return
	}
	defer func() {
		_ = reader.Close()
	}()

	w.Header().Set("Content-Type", blobRow.ContentType)
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, reader)
}

// GetHealthz implements GET /healthz.
func (s *Server) GetHealthz(_ context.Context, _ oapigen.GetHealthzRequestObject) (oapigen.GetHealthzResponseObject, error) {
	return oapigen.GetHealthz200JSONResponse{
		Status:  "ok",
		Version: s.version,
	}, nil
}

// ListSources implements GET /api/v1/sources.
func (s *Server) ListSources(ctx context.Context, _ oapigen.ListSourcesRequestObject) (oapigen.ListSourcesResponseObject, error) {
	rows, err := s.store.Queries.ListSources(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]oapigen.Source, 0, len(rows))
	for _, row := range rows {
		items = append(items, mapSource(row))
	}
	return oapigen.ListSources200JSONResponse{Items: items}, nil
}

// ListAccounts implements GET /api/v1/accounts.
func (s *Server) ListAccounts(ctx context.Context, req oapigen.ListAccountsRequestObject) (oapigen.ListAccountsResponseObject, error) {
	rows, err := s.store.Queries.ListAccounts(ctx, req.Params.SourceId)
	if err != nil {
		return nil, err
	}
	items := make([]oapigen.Account, 0, len(rows))
	for _, row := range rows {
		items = append(items, mapAccount(row))
	}
	return oapigen.ListAccounts200JSONResponse{Items: items}, nil
}

// CreateAccount implements POST /api/v1/accounts.
func (s *Server) CreateAccount(ctx context.Context, req oapigen.CreateAccountRequestObject) (oapigen.CreateAccountResponseObject, error) {
	if req.Body == nil || strings.TrimSpace(req.Body.SourceId) == "" || strings.TrimSpace(req.Body.Label) == "" {
		return oapigen.CreateAccountdefaultApplicationProblemPlusJSONResponse{
			StatusCode: http.StatusBadRequest,
			Body:       problemPayload(http.StatusBadRequest, "invalid_argument", "Missing required fields", "source_id and label are required."),
		}, nil
	}
	if _, err := s.store.Queries.GetSource(ctx, req.Body.SourceId); err != nil {
		if store.IsNotFound(err) {
			return oapigen.CreateAccountdefaultApplicationProblemPlusJSONResponse{
				StatusCode: http.StatusNotFound,
				Body:       problemPayload(http.StatusNotFound, "source_not_found", "Source not found", "Register or discover the source before adding an account."),
			}, nil
		}
		return nil, err
	}

	id, err := store.NewID()
	if err != nil {
		return nil, err
	}
	plainSecret, err := json.Marshal(req.Body.Secret)
	if err != nil {
		return nil, err
	}
	cipherSecret, err := s.vault.Encrypt(plainSecret, []byte(id.String()))
	if err != nil {
		return nil, err
	}

	checkinEnabled := false
	if req.Body.CheckinEnabled != nil {
		checkinEnabled = *req.Body.CheckinEnabled
	}
	checkinCron := ""
	if req.Body.CheckinCron != nil {
		checkinCron = strings.TrimSpace(*req.Body.CheckinCron)
	}

	row, err := s.store.Queries.CreateAccount(ctx, sqlcgen.CreateAccountParams{
		ID:              id,
		SourceID:        req.Body.SourceId,
		Label:           strings.TrimSpace(req.Body.Label),
		Status:          "valid",
		EncryptedSecret: cipherSecret,
		BalancesJson:    []byte("{}"),
		CheckinEnabled:  checkinEnabled,
		CheckinCron:     checkinCron,
	})
	if err != nil {
		return nil, err
	}
	return oapigen.CreateAccount201JSONResponse(mapAccount(row)), nil
}

// UpdateAccount implements PATCH /api/v1/accounts/{account_id}.
func (s *Server) UpdateAccount(ctx context.Context, req oapigen.UpdateAccountRequestObject) (oapigen.UpdateAccountResponseObject, error) {
	if req.Body == nil {
		return oapigen.UpdateAccountdefaultApplicationProblemPlusJSONResponse{
			StatusCode: http.StatusBadRequest,
			Body:       problemPayload(http.StatusBadRequest, "invalid_argument", "Empty body", "Provide fields to update."),
		}, nil
	}
	existing, err := s.store.Queries.GetAccount(ctx, req.AccountId)
	if err != nil {
		if store.IsNotFound(err) {
			return oapigen.UpdateAccountdefaultApplicationProblemPlusJSONResponse{
				StatusCode: http.StatusNotFound,
				Body:       problemPayload(http.StatusNotFound, "not_found", "Account not found", ""),
			}, nil
		}
		return nil, err
	}

	label := existing.Label
	if req.Body.Label != nil && strings.TrimSpace(*req.Body.Label) != "" {
		label = strings.TrimSpace(*req.Body.Label)
	}
	checkinEnabled := existing.CheckinEnabled
	if req.Body.CheckinEnabled != nil {
		checkinEnabled = *req.Body.CheckinEnabled
	}
	checkinCron := existing.CheckinCron
	if req.Body.CheckinCron != nil {
		checkinCron = strings.TrimSpace(*req.Body.CheckinCron)
	}

	updated := existing
	err = s.store.ExecTx(ctx, func(q *sqlcgen.Queries) error {
		row, txErr := q.UpdateAccountMeta(ctx, sqlcgen.UpdateAccountMetaParams{
			ID:             req.AccountId,
			Label:          label,
			CheckinEnabled: checkinEnabled,
			CheckinCron:    checkinCron,
		})
		if txErr != nil {
			return txErr
		}
		updated = row
		if req.Body.Secret != nil {
			plainSecret, mErr := json.Marshal(*req.Body.Secret)
			if mErr != nil {
				return mErr
			}
			cipherSecret, eErr := s.vault.Encrypt(plainSecret, []byte(req.AccountId.String()))
			if eErr != nil {
				return eErr
			}
			row, txErr = q.UpdateAccountSecret(ctx, sqlcgen.UpdateAccountSecretParams{
				ID:              req.AccountId,
				EncryptedSecret: cipherSecret,
			})
			if txErr != nil {
				return txErr
			}
			updated = row
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return oapigen.UpdateAccount200JSONResponse(mapAccount(updated)), nil
}

// DeleteAccount implements DELETE /api/v1/accounts/{account_id}.
func (s *Server) DeleteAccount(ctx context.Context, req oapigen.DeleteAccountRequestObject) (oapigen.DeleteAccountResponseObject, error) {
	n, err := s.store.Queries.DeleteAccount(ctx, req.AccountId)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return oapigen.DeleteAccountdefaultApplicationProblemPlusJSONResponse{
			StatusCode: http.StatusNotFound,
			Body:       problemPayload(http.StatusNotFound, "not_found", "Account not found", ""),
		}, nil
	}
	return oapigen.DeleteAccount204Response{}, nil
}

// ListSubscriptions implements GET /api/v1/subscriptions.
func (s *Server) ListSubscriptions(ctx context.Context, req oapigen.ListSubscriptionsRequestObject) (oapigen.ListSubscriptionsResponseObject, error) {
	rows, err := s.store.Queries.ListSubscriptions(ctx, sqlcgen.ListSubscriptionsParams{
		SourceID:  req.Params.SourceId,
		GroupName: req.Params.GroupName,
	})
	if err != nil {
		return nil, err
	}
	items := make([]oapigen.Subscription, 0, len(rows))
	for _, row := range rows {
		items = append(items, mapSubscription(row))
	}
	return oapigen.ListSubscriptions200JSONResponse{Items: items}, nil
}

// CreateSubscription implements POST /api/v1/subscriptions.
func (s *Server) CreateSubscription(ctx context.Context, req oapigen.CreateSubscriptionRequestObject) (oapigen.CreateSubscriptionResponseObject, error) {
	if req.Body == nil || strings.TrimSpace(req.Body.SourceId) == "" || strings.TrimSpace(req.Body.Title) == "" {
		return oapigen.CreateSubscriptiondefaultApplicationProblemPlusJSONResponse{
			StatusCode: http.StatusBadRequest,
			Body:       problemPayload(http.StatusBadRequest, "invalid_argument", "Missing required fields", "source_id and title are required."),
		}, nil
	}
	if _, err := s.store.Queries.GetSource(ctx, req.Body.SourceId); err != nil {
		if store.IsNotFound(err) {
			return oapigen.CreateSubscriptiondefaultApplicationProblemPlusJSONResponse{
				StatusCode: http.StatusNotFound,
				Body:       problemPayload(http.StatusNotFound, "source_not_found", "Source not found", ""),
			}, nil
		}
		return nil, err
	}

	id, err := store.NewID()
	if err != nil {
		return nil, err
	}
	var cfgMap map[string]any
	if req.Body.Config != nil {
		cfgMap = *req.Body.Config
	}
	cfgJSON, err := encodeJSONObject(cfgMap)
	if err != nil {
		return nil, err
	}
	var policyMap map[string]any
	if req.Body.UnlockPolicy != nil {
		policyMap = *req.Body.UnlockPolicy
	}
	policyJSON, err := encodeJSONObject(policyMap)
	if err != nil {
		return nil, err
	}

	groupName := ""
	if req.Body.GroupName != nil {
		groupName = strings.TrimSpace(*req.Body.GroupName)
	}
	cronExpr := "*/30 * * * *"
	if req.Body.ScheduleCron != nil && strings.TrimSpace(*req.Body.ScheduleCron) != "" {
		cronExpr = strings.TrimSpace(*req.Body.ScheduleCron)
	}
	defaultView := "list"
	if req.Body.DefaultView != nil {
		defaultView = string(*req.Body.DefaultView)
	}
	fetchMode := "auto"
	if req.Body.FetchDetailMode != nil {
		fetchMode = string(*req.Body.FetchDetailMode)
	}

	row, err := s.store.Queries.CreateSubscription(ctx, sqlcgen.CreateSubscriptionParams{
		ID:               id,
		SourceID:         req.Body.SourceId,
		AccountID:        req.Body.AccountId,
		GroupName:        groupName,
		Title:            strings.TrimSpace(req.Body.Title),
		ConfigJson:       cfgJSON,
		ScheduleCron:     cronExpr,
		DefaultView:      defaultView,
		FetchDetailMode:  fetchMode,
		UnlockPolicyJson: policyJSON,
	})
	if err != nil {
		return nil, err
	}
	return oapigen.CreateSubscription201JSONResponse(mapSubscription(row)), nil
}

// UpdateSubscription implements PATCH /api/v1/subscriptions/{subscription_id}.
func (s *Server) UpdateSubscription(ctx context.Context, req oapigen.UpdateSubscriptionRequestObject) (oapigen.UpdateSubscriptionResponseObject, error) {
	if req.Body == nil {
		return oapigen.UpdateSubscriptiondefaultApplicationProblemPlusJSONResponse{
			StatusCode: http.StatusBadRequest,
			Body:       problemPayload(http.StatusBadRequest, "invalid_argument", "Empty body", ""),
		}, nil
	}
	existing, err := s.store.Queries.GetSubscription(ctx, req.SubscriptionId)
	if err != nil {
		if store.IsNotFound(err) {
			return oapigen.UpdateSubscriptiondefaultApplicationProblemPlusJSONResponse{
				StatusCode: http.StatusNotFound,
				Body:       problemPayload(http.StatusNotFound, "not_found", "Subscription not found", ""),
			}, nil
		}
		return nil, err
	}

	params := sqlcgen.UpdateSubscriptionParams{
		ID:               existing.ID,
		AccountID:        existing.AccountID,
		GroupName:        existing.GroupName,
		Title:            existing.Title,
		ConfigJson:       existing.ConfigJson,
		ScheduleCron:     existing.ScheduleCron,
		DefaultView:      existing.DefaultView,
		FetchDetailMode:  existing.FetchDetailMode,
		UnlockPolicyJson: existing.UnlockPolicyJson,
		Paused:           existing.Paused,
		PauseReason:      existing.PauseReason,
	}
	if req.Body.AccountId != nil {
		params.AccountID = req.Body.AccountId
	}
	if req.Body.GroupName != nil {
		params.GroupName = strings.TrimSpace(*req.Body.GroupName)
	}
	if req.Body.Title != nil && strings.TrimSpace(*req.Body.Title) != "" {
		params.Title = strings.TrimSpace(*req.Body.Title)
	}
	if req.Body.Config != nil {
		cfgJSON, mErr := encodeJSONObject(*req.Body.Config)
		if mErr != nil {
			return nil, mErr
		}
		params.ConfigJson = cfgJSON
	}
	if req.Body.ScheduleCron != nil && strings.TrimSpace(*req.Body.ScheduleCron) != "" {
		params.ScheduleCron = strings.TrimSpace(*req.Body.ScheduleCron)
	}
	if req.Body.DefaultView != nil {
		params.DefaultView = string(*req.Body.DefaultView)
	}
	if req.Body.FetchDetailMode != nil {
		params.FetchDetailMode = string(*req.Body.FetchDetailMode)
	}
	if req.Body.UnlockPolicy != nil {
		policyJSON, mErr := encodeJSONObject(*req.Body.UnlockPolicy)
		if mErr != nil {
			return nil, mErr
		}
		params.UnlockPolicyJson = policyJSON
	}
	if req.Body.Paused != nil {
		params.Paused = *req.Body.Paused
	}
	if req.Body.PauseReason != nil {
		params.PauseReason = *req.Body.PauseReason
	}

	row, err := s.store.Queries.UpdateSubscription(ctx, params)
	if err != nil {
		return nil, err
	}
	return oapigen.UpdateSubscription200JSONResponse(mapSubscription(row)), nil
}

// DeleteSubscription implements DELETE /api/v1/subscriptions/{subscription_id}.
func (s *Server) DeleteSubscription(ctx context.Context, req oapigen.DeleteSubscriptionRequestObject) (oapigen.DeleteSubscriptionResponseObject, error) {
	n, err := s.store.Queries.DeleteSubscription(ctx, req.SubscriptionId)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return oapigen.DeleteSubscriptiondefaultApplicationProblemPlusJSONResponse{
			StatusCode: http.StatusNotFound,
			Body:       problemPayload(http.StatusNotFound, "not_found", "Subscription not found", ""),
		}, nil
	}
	return oapigen.DeleteSubscription204Response{}, nil
}

// TriggerSubscriptionSync implements POST /api/v1/subscriptions/{subscription_id}/sync.
func (s *Server) TriggerSubscriptionSync(ctx context.Context, req oapigen.TriggerSubscriptionSyncRequestObject) (oapigen.TriggerSubscriptionSyncResponseObject, error) {
	sub, err := s.store.Queries.GetSubscription(ctx, req.SubscriptionId)
	if err != nil {
		if store.IsNotFound(err) {
			return oapigen.TriggerSubscriptionSyncdefaultApplicationProblemPlusJSONResponse{
				StatusCode: http.StatusNotFound,
				Body:       problemPayload(http.StatusNotFound, "not_found", "Subscription not found", ""),
			}, nil
		}
		return nil, err
	}
	if s.jobs == nil {
		return oapigen.TriggerSubscriptionSyncdefaultApplicationProblemPlusJSONResponse{
			StatusCode: http.StatusServiceUnavailable,
			Body:       problemPayload(http.StatusServiceUnavailable, "jobs_unavailable", "Job queue unavailable", ""),
		}, nil
	}

	queue := jobs.QueueCrawlDefault
	jobType := "crawl." + sub.SourceID + ".sync_list"
	if sub.SourceID == store.BuiltinRSSSourceID {
		queue = jobs.QueueBuiltinRSS
		jobType = jobs.JobTypeBuiltinRSSSync
	}

	payload := map[string]any{
		"subscription_id": sub.ID.String(),
		"source_id":       sub.SourceID,
		"config":          decodeJSONObject(sub.ConfigJson),
		"watermark":       decodeJSONObject(sub.WatermarkJson),
	}
	if sub.AccountID != nil {
		payload["account_id"] = sub.AccountID.String()
	}

	outcome, err := s.jobs.Loom.Enqueue(
		ctx,
		jobType,
		payload,
		jl.WithQueue(queue),
		jl.WithConcurrencyKey("site:"+sub.SourceID),
	)
	if err != nil {
		return nil, err
	}
	return oapigen.TriggerSubscriptionSync202JSONResponse{
		JobId:          outcome.Job.ID,
		SubscriptionId: sub.ID,
	}, nil
}

// ListEntries implements GET /api/v1/entries with keyset pagination and batch-loaded previews & resources.
func (s *Server) ListEntries(ctx context.Context, req oapigen.ListEntriesRequestObject) (oapigen.ListEntriesResponseObject, error) {
	limit := defaultPageLimit
	if req.Params.Limit != nil && *req.Params.Limit > 0 {
		limit = min(*req.Params.Limit, maxPageLimit)
	}
	fetchLimit := int32(limit + 1)

	var lockKind *string
	if req.Params.LockKind != nil {
		v := string(*req.Params.LockKind)
		lockKind = &v
	}

	var cur pageCursor
	var hasCursor bool
	if req.Params.Cursor != nil && strings.TrimSpace(*req.Params.Cursor) != "" {
		parsed, err := decodeCursor(strings.TrimSpace(*req.Params.Cursor))
		if err != nil {
			return oapigen.ListEntriesdefaultApplicationProblemPlusJSONResponse{
				StatusCode: http.StatusBadRequest,
				Body:       problemPayload(http.StatusBadRequest, "invalid_cursor", "Malformed cursor", err.Error()),
			}, nil
		}
		cur = parsed
		hasCursor = true
	}

	sortHeat := req.Params.Sort != nil && *req.Params.Sort == oapigen.Heat
	rows, err := s.queryEntryRows(ctx, req.Params, lockKind, cur, hasCursor, sortHeat, fetchLimit)
	if err != nil {
		return nil, err
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}

	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}

	imgMap, resMap, err := s.loadBatchAttachments(ctx, ids, streamPreviewImages)
	if err != nil {
		return nil, err
	}

	items := make([]oapigen.EntrySummary, 0, len(rows))
	for _, r := range rows {
		items = append(items, mapEntrySummaryFromTimeRow(r, imgMap[r.ID], resMap[r.ID]))
	}

	var nextCursor *string
	if hasMore && len(rows) > 0 {
		last := rows[len(rows)-1]
		nc := pageCursor{PublishedAt: last.PublishedAt, ID: last.ID}
		if sortHeat {
			h := last.HeatScore
			nc.Heat = &h
		}
		encoded, err := encodeCursor(nc)
		if err != nil {
			return nil, err
		}
		nextCursor = &encoded
	}

	return oapigen.ListEntries200JSONResponse{
		Items:      items,
		HasMore:    hasMore,
		NextCursor: nextCursor,
	}, nil
}

func (s *Server) queryEntryRows(
	ctx context.Context,
	p oapigen.ListEntriesParams,
	lockKind *string,
	cur pageCursor,
	hasCursor bool,
	sortHeat bool,
	fetchLimit int32,
) ([]sqlcgen.ListEntriesByTimeRow, error) {
	if !sortHeat {
		params := sqlcgen.ListEntriesByTimeParams{
			SourceID:       p.SourceId,
			SubscriptionID: p.SubscriptionId,
			GroupName:      p.GroupName,
			UnreadOnly:     p.UnreadOnly,
			StarredOnly:    p.StarredOnly,
			Since:          p.Since,
			LockKind:       lockKind,
			LockUnlocked:   p.LockUnlocked,
			Query:          p.Query,
			PageLimit:      fetchLimit,
		}
		if hasCursor {
			t := cur.PublishedAt
			id := cur.ID
			params.CursorTime = &t
			params.CursorID = &id
		}
		return s.store.Queries.ListEntriesByTime(ctx, params)
	}

	params := sqlcgen.ListEntriesByHeatParams{
		SourceID:       p.SourceId,
		SubscriptionID: p.SubscriptionId,
		GroupName:      p.GroupName,
		UnreadOnly:     p.UnreadOnly,
		StarredOnly:    p.StarredOnly,
		Since:          p.Since,
		LockKind:       lockKind,
		LockUnlocked:   p.LockUnlocked,
		Query:          p.Query,
		PageLimit:      fetchLimit,
	}
	if hasCursor && cur.Heat != nil {
		t := cur.PublishedAt
		id := cur.ID
		h := *cur.Heat
		params.CursorHeat = &h
		params.CursorTime = &t
		params.CursorID = &id
	}
	heatRows, err := s.store.Queries.ListEntriesByHeat(ctx, params)
	if err != nil {
		return nil, err
	}
	out := make([]sqlcgen.ListEntriesByTimeRow, 0, len(heatRows))
	for _, r := range heatRows {
		out = append(out, sqlcgen.ListEntriesByTimeRow(r))
	}
	return out, nil
}

func (s *Server) loadBatchAttachments(
	ctx context.Context,
	ids []uuid.UUID,
	maxPos int32,
) (map[uuid.UUID][]oapigen.EntryImage, map[uuid.UUID][]oapigen.EntryResource, error) {
	imgMap := make(map[uuid.UUID][]oapigen.EntryImage, len(ids))
	resMap := make(map[uuid.UUID][]oapigen.EntryResource, len(ids))
	if len(ids) == 0 {
		return imgMap, resMap, nil
	}
	imgRows, err := s.store.Queries.ListEntryImagesByEntryIDs(ctx, sqlcgen.ListEntryImagesByEntryIDsParams{
		EntryIds:    ids,
		MaxPosition: maxPos,
	})
	if err != nil {
		return nil, nil, err
	}
	for _, r := range imgRows {
		imgMap[r.EntryID] = append(imgMap[r.EntryID], mapEntryImage(r))
	}
	resRows, err := s.store.Queries.ListEntryResourcesByEntryIDs(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	for _, r := range resRows {
		resMap[r.EntryID] = append(resMap[r.EntryID], mapEntryResource(r))
	}
	return imgMap, resMap, nil
}

// GetEntry implements GET /api/v1/entries/{entry_id}.
func (s *Server) GetEntry(ctx context.Context, req oapigen.GetEntryRequestObject) (oapigen.GetEntryResponseObject, error) {
	row, err := s.store.Queries.GetEntry(ctx, req.EntryId)
	if err != nil {
		if store.IsNotFound(err) {
			return oapigen.GetEntrydefaultApplicationProblemPlusJSONResponse{
				StatusCode: http.StatusNotFound,
				Body:       problemPayload(http.StatusNotFound, "not_found", "Entry not found", ""),
			}, nil
		}
		return nil, err
	}
	imgRows, err := s.store.Queries.ListAllEntryImages(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	resRows, err := s.store.Queries.ListEntryResourcesByEntryIDs(ctx, []uuid.UUID{row.ID})
	if err != nil {
		return nil, err
	}
	imgs := make([]oapigen.EntryImage, 0, len(imgRows))
	for _, r := range imgRows {
		imgs = append(imgs, mapEntryImage(r))
	}
	res := make([]oapigen.EntryResource, 0, len(resRows))
	for _, r := range resRows {
		res = append(res, mapEntryResource(r))
	}

	preview := imgs
	if len(preview) > streamPreviewImages {
		preview = preview[:streamPreviewImages]
	}

	summary := mapEntrySummaryFromFull(row, preview, res)
	detail := oapigen.EntryDetail{
		Author:         summary.Author,
		CommentCount:   summary.CommentCount,
		CoverHeight:    summary.CoverHeight,
		CoverMediaId:   summary.CoverMediaId,
		CoverUrl:       summary.CoverUrl,
		CoverWidth:     summary.CoverWidth,
		DetailState:    summary.DetailState,
		ExternalId:     summary.ExternalId,
		Extra:          summary.Extra,
		FetchedAt:      summary.FetchedAt,
		HeatScore:      summary.HeatScore,
		Id:             summary.Id,
		ImageCount:     summary.ImageCount,
		IsIgnored:      summary.IsIgnored,
		IsRead:         summary.IsRead,
		IsStarred:      summary.IsStarred,
		LastReplyAt:    summary.LastReplyAt,
		Lock:           summary.Lock,
		Metrics:        summary.Metrics,
		PreviewImages:  summary.PreviewImages,
		PublishedAt:    summary.PublishedAt,
		ReadAt:         summary.ReadAt,
		ResourceCount:  summary.ResourceCount,
		Resources:      summary.Resources,
		SourceId:       summary.SourceId,
		SubscriptionId: summary.SubscriptionId,
		Summary:        summary.Summary,
		Tags:           summary.Tags,
		Title:          summary.Title,
		Url:            summary.Url,
		BodyHtml:       row.BodyHtml,
		BodyText:       row.BodyText,
		Comments:       decodeJSONArray(row.CommentsJson),
		Images:         imgs,
	}
	return oapigen.GetEntry200JSONResponse(detail), nil
}

// UpdateEntryState implements PATCH /api/v1/entries/{entry_id}/state.
func (s *Server) UpdateEntryState(ctx context.Context, req oapigen.UpdateEntryStateRequestObject) (oapigen.UpdateEntryStateResponseObject, error) {
	if req.Body == nil {
		return oapigen.UpdateEntryStatedefaultApplicationProblemPlusJSONResponse{
			StatusCode: http.StatusBadRequest,
			Body:       problemPayload(http.StatusBadRequest, "invalid_argument", "Empty body", ""),
		}, nil
	}
	row, err := s.store.Queries.UpdateEntryState(ctx, sqlcgen.UpdateEntryStateParams{
		ID:        req.EntryId,
		IsRead:    req.Body.IsRead,
		IsStarred: req.Body.IsStarred,
		IsIgnored: req.Body.IsIgnored,
	})
	if err != nil {
		if store.IsNotFound(err) {
			return oapigen.UpdateEntryStatedefaultApplicationProblemPlusJSONResponse{
				StatusCode: http.StatusNotFound,
				Body:       problemPayload(http.StatusNotFound, "not_found", "Entry not found", ""),
			}, nil
		}
		return nil, err
	}
	imgMap, resMap, err := s.loadBatchAttachments(ctx, []uuid.UUID{row.ID}, streamPreviewImages)
	if err != nil {
		return nil, err
	}
	return oapigen.UpdateEntryState200JSONResponse(mapEntrySummaryFromFull(row, imgMap[row.ID], resMap[row.ID])), nil
}

// BulkMarkEntriesRead implements POST /api/v1/entries/mark-read.
func (s *Server) BulkMarkEntriesRead(ctx context.Context, req oapigen.BulkMarkEntriesReadRequestObject) (oapigen.BulkMarkEntriesReadResponseObject, error) {
	var params sqlcgen.BulkMarkEntriesReadParams
	if req.Body != nil {
		params.SubscriptionID = req.Body.SubscriptionId
		params.SourceID = req.Body.SourceId
		params.BeforePublishedAt = req.Body.BeforePublishedAt
	}
	updated, err := s.store.Queries.BulkMarkEntriesRead(ctx, params)
	if err != nil {
		return nil, err
	}
	return oapigen.BulkMarkEntriesRead200JSONResponse{Updated: updated}, nil
}
