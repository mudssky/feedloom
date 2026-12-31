// Package ingest consumes canonical FeedEntry payloads from JobLoom's ingest.entries
// queue and persists them cleanly into PostgreSQL while scheduling media caching
// and optional second-pass detail enrichment.
package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	jl "github.com/mudssky/jobloom/go"

	"github.com/mudssky/feedloom/internal/jobs"
	"github.com/mudssky/feedloom/internal/media"
	"github.com/mudssky/feedloom/internal/store"
	"github.com/mudssky/feedloom/internal/store/sqlcgen"
)

// Payload is the canonical message enqueued into ingest.entries by external Workers
// and built-in adapters.
type Payload struct {
	SubscriptionID uuid.UUID        `json:"subscription_id"`
	SourceID       string           `json:"source_id"`
	AccountID      *uuid.UUID       `json:"account_id,omitempty"`
	Entries        []CanonicalEntry `json:"entries"`
	Watermark      map[string]any   `json:"watermark,omitempty"`
	Balances       map[string]any   `json:"balances,omitempty"`
	CheckedInAt    *time.Time       `json:"checked_in_at,omitempty"`
	NextCheckinAt  *time.Time       `json:"next_checkin_at,omitempty"`
	AccountError   *AccountError    `json:"account_error,omitempty"`
	// Followups reserves optional declarative next-step suggestions for multi-hop crawlers.
	Followups []FollowupHint `json:"followups,omitempty"`
}

// AccountError signals auth expiration or anti-bot verification challenges to the control plane.
type AccountError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// FollowupHint is an optional Worker suggestion for multi-hop pagination/enrichment.
type FollowupHint struct {
	Action   string         `json:"action"`
	Payload  map[string]any `json:"payload,omitempty"`
	DedupKey string         `json:"dedup_key,omitempty"`
}

// CanonicalEntry is the normalized item schema shared across all sources.
type CanonicalEntry struct {
	ExternalID  string           `json:"external_id"`
	URL         string           `json:"url"`
	Title       string           `json:"title"`
	Author      string           `json:"author,omitempty"`
	Summary     string           `json:"summary,omitempty"`
	BodyHTML    string           `json:"body_html,omitempty"`
	BodyText    string           `json:"body_text,omitempty"`
	Comments    []map[string]any `json:"comments,omitempty"`
	PublishedAt *time.Time       `json:"published_at,omitempty"`
	LastReplyAt *time.Time       `json:"last_reply_at,omitempty"`
	HeatScore   float64          `json:"heat_score,omitempty"`
	Metrics     map[string]any   `json:"metrics,omitempty"`
	DetailState string           `json:"detail_state,omitempty"`
	Tags        []string         `json:"tags,omitempty"`
	Extra       map[string]any   `json:"extra,omitempty"`
	Lock        *LockInput       `json:"lock,omitempty"`
	Images      []ImageInput     `json:"images,omitempty"`
	Resources   []ResourceInput  `json:"resources,omitempty"`
}

// LockInput describes gated content metadata discovered during read-only sync or after unlock.
type LockInput struct {
	Kind          string `json:"kind"`
	Unlocked      bool   `json:"unlocked"`
	Cost          int    `json:"cost,omitempty"`
	Currency      string `json:"currency,omitempty"`
	CurrencyLabel string `json:"currency_label,omitempty"`
}

// ImageInput represents either an external URL to be cached by Go or a pre-uploaded media_blob_id.
type ImageInput struct {
	OriginURL   string     `json:"origin_url"`
	Referer     string     `json:"referer,omitempty"`
	MediaBlobID *uuid.UUID `json:"media_blob_id,omitempty"`
	Width       int        `json:"width,omitempty"`
	Height      int        `json:"height,omitempty"`
	IsCover     bool       `json:"is_cover,omitempty"`
}

// ResourceInput represents a structured downloadable or copyable resource clue.
type ResourceInput struct {
	Kind           string         `json:"kind"`
	Label          string         `json:"label,omitempty"`
	URL            string         `json:"url"`
	AccessCode     string         `json:"access_code,omitempty"`
	SizeBytes      *int64         `json:"size_bytes,omitempty"`
	SourceLocation string         `json:"source_location,omitempty"`
	Extra          map[string]any `json:"extra,omitempty"`
}

// Service persists canonical ingest batches and triggers downstream media/detail jobs.
type Service struct {
	store  *store.Store
	loom   *jl.Loom
	logger *slog.Logger
}

// NewService creates an ingest Service.
func NewService(st *store.Store, loom *jl.Loom, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		store:  st,
		loom:   loom,
		logger: logger,
	}
}

// HandleJob is the JobLoom handler for ingest.entries.
func (s *Service) HandleJob(ctx context.Context, job *jl.Job) error {
	var p Payload
	if err := json.Unmarshal(job.Payload, &p); err != nil {
		return jl.PermanentWithCode("invalid_payload", err)
	}
	count, err := s.Process(ctx, p)
	if err != nil {
		return err
	}
	res, err := json.Marshal(map[string]any{"ingested": count})
	if err == nil {
		job.Result = res
	}
	return nil
}

// Process validates and persists an ingest Payload idempotently.
func (s *Service) Process(ctx context.Context, p Payload) (int, error) {
	if p.AccountError != nil && p.AccountID != nil {
		if err := s.handleAccountError(ctx, *p.AccountID, *p.AccountError); err != nil {
			return 0, err
		}
	}
	if len(p.Balances) > 0 && p.AccountID != nil {
		balJSON, err := json.Marshal(p.Balances)
		if err == nil {
			_, _ = s.store.Queries.UpdateAccountBalances(ctx, sqlcgen.UpdateAccountBalancesParams{
				ID:            *p.AccountID,
				BalancesJson:  balJSON,
				LastCheckinAt: p.CheckedInAt,
				NextCheckinAt: p.NextCheckinAt,
			})
		}
	}

	if p.SubscriptionID == uuid.Nil {
		return 0, nil
	}
	sub, err := s.store.Queries.GetSubscription(ctx, p.SubscriptionID)
	if err != nil {
		if store.IsNotFound(err) {
			return 0, jl.PermanentWithCode("subscription_not_found", err)
		}
		return 0, err
	}

	sourceID := strings.TrimSpace(p.SourceID)
	if sourceID == "" {
		sourceID = sub.SourceID
	}

	ingested := 0
	for _, item := range p.Entries {
		if strings.TrimSpace(item.ExternalID) == "" || strings.TrimSpace(item.Title) == "" {
			continue
		}
		if err := s.ingestEntry(ctx, sub, sourceID, item); err != nil {
			return ingested, err
		}
		ingested++
	}

	if len(p.Watermark) > 0 {
		wmJSON, err := json.Marshal(p.Watermark)
		if err == nil {
			_, _ = s.store.Queries.UpdateSubscriptionWatermark(ctx, sqlcgen.UpdateSubscriptionWatermarkParams{
				ID:            sub.ID,
				WatermarkJson: wmJSON,
			})
		}
	}

	return ingested, nil
}

func (s *Service) ingestEntry(ctx context.Context, sub sqlcgen.Subscription, sourceID string, item CanonicalEntry) error {
	eid, err := store.NewID()
	if err != nil {
		return err
	}
	publishedAt := time.Now().UTC()
	if item.PublishedAt != nil && !item.PublishedAt.IsZero() {
		publishedAt = item.PublishedAt.UTC()
	}

	detailState := normalizeDetailState(item.DetailState)
	lockKind, lockUnlocked, lockCost, lockCurr, lockLabel := normalizeLock(item.Lock)

	commentsJSON := marshalJSONOrDefault(item.Comments, "[]")
	metricsJSON := marshalJSONOrDefault(item.Metrics, "{}")
	extraJSON := marshalJSONOrDefault(item.Extra, "{}")
	tags := item.Tags
	if tags == nil {
		tags = []string{}
	}

	var coverBlobID *uuid.UUID
	var coverWidth, coverHeight int32
	for i, img := range item.Images {
		if img.MediaBlobID != nil && (img.IsCover || (coverBlobID == nil && i == 0)) {
			id := *img.MediaBlobID
			coverBlobID = &id
			coverWidth = int32(img.Width)
			coverHeight = int32(img.Height)
		}
	}

	entryRow, err := s.store.Queries.UpsertEntry(ctx, sqlcgen.UpsertEntryParams{
		ID:                eid,
		SourceID:          sourceID,
		SubscriptionID:    sub.ID,
		ExternalID:        strings.TrimSpace(item.ExternalID),
		Url:               strings.TrimSpace(item.URL),
		Title:             strings.TrimSpace(item.Title),
		Author:            strings.TrimSpace(item.Author),
		Summary:           strings.TrimSpace(item.Summary),
		BodyHtml:          item.BodyHTML,
		BodyText:          item.BodyText,
		CommentsJson:      commentsJSON,
		CoverMediaID:      coverBlobID,
		CoverWidth:        coverWidth,
		CoverHeight:       coverHeight,
		ImageCount:        int32(len(item.Images)),
		ResourceCount:     int32(len(item.Resources)),
		CommentCount:      int32(len(item.Comments)),
		PublishedAt:       publishedAt,
		LastReplyAt:       item.LastReplyAt,
		HeatScore:         item.HeatScore,
		MetricsJson:       metricsJSON,
		DetailState:       detailState,
		Tags:              tags,
		ExtraJson:         extraJSON,
		LockKind:          lockKind,
		LockUnlocked:      lockUnlocked,
		LockCost:          int32(lockCost),
		LockCurrency:      lockCurr,
		LockCurrencyLabel: lockLabel,
	})
	if err != nil {
		return fmt.Errorf("upsert entry %s: %w", item.ExternalID, err)
	}

	for idx, img := range item.Images {
		if err := s.upsertImageAndEnqueueFetch(ctx, entryRow.ID, idx, img, coverBlobID, &coverWidth, &coverHeight); err != nil {
			s.logger.Warn("ingest_image_failed", "entry_id", entryRow.ID.String(), "error", err)
		}
	}

	if err := s.upsertResources(ctx, entryRow.ID, item.Resources); err != nil {
		return err
	}

	if err := s.store.Queries.UpdateEntryCoverAndCounts(ctx, sqlcgen.UpdateEntryCoverAndCountsParams{
		EntryID:      entryRow.ID,
		CoverMediaID: coverBlobID,
		CoverWidth:   coverWidth,
		CoverHeight:  coverHeight,
	}); err != nil {
		return fmt.Errorf("refresh entry counts: %w", err)
	}

	s.maybeEnqueueDetail(ctx, sub, sourceID, entryRow)
	return nil
}

func (s *Service) upsertResources(ctx context.Context, entryID uuid.UUID, resources []ResourceInput) error {
	for _, res := range resources {
		if strings.TrimSpace(res.URL) == "" {
			continue
		}
		rid, err := store.NewID()
		if err != nil {
			return err
		}
		_, err = s.store.Queries.UpsertEntryResource(ctx, sqlcgen.UpsertEntryResourceParams{
			ID:             rid,
			EntryID:        entryID,
			Kind:           normalizeResourceKind(res.Kind),
			Label:          strings.TrimSpace(res.Label),
			Url:            strings.TrimSpace(res.URL),
			AccessCode:     strings.TrimSpace(res.AccessCode),
			SizeBytes:      res.SizeBytes,
			SourceLocation: normalizeSourceLocation(res.SourceLocation),
			ExtraJson:      marshalJSONOrDefault(res.Extra, "{}"),
		})
		if err != nil {
			s.logger.Warn("ingest_resource_failed", "entry_id", entryID.String(), "error", err)
		}
	}
	return nil
}

func (s *Service) maybeEnqueueDetail(ctx context.Context, sub sqlcgen.Subscription, sourceID string, entryRow sqlcgen.Entry) {
	if s.loom == nil || entryRow.DetailState != "list_only" || sub.FetchDetailMode != "auto" || sourceID == store.BuiltinRSSSourceID {
		return
	}
	detailPayload := map[string]any{
		"subscription_id": sub.ID.String(),
		"entry_id":        entryRow.ID.String(),
		"source_id":       sourceID,
		"external_id":     entryRow.ExternalID,
		"url":             entryRow.Url,
	}
	if sub.AccountID != nil {
		detailPayload["account_id"] = sub.AccountID.String()
	}
	_, _ = s.loom.Enqueue(
		ctx,
		"crawl."+sourceID+".fetch_detail",
		detailPayload,
		jl.WithQueue(jobs.QueueCrawlDefault),
		jl.WithDedupKey("detail:"+sourceID+":"+entryRow.ExternalID),
		jl.WithConcurrencyKey("site:"+sourceID),
	)
}

func (s *Service) upsertImageAndEnqueueFetch(
	ctx context.Context,
	entryID uuid.UUID,
	idx int,
	img ImageInput,
	coverBlobID *uuid.UUID,
	coverWidth *int32,
	coverHeight *int32,
) error {
	originURL := strings.TrimSpace(img.OriginURL)
	if originURL == "" && img.MediaBlobID != nil {
		originURL = "blob://" + img.MediaBlobID.String()
	}
	if originURL == "" {
		return nil
	}

	imgID, err := store.NewID()
	if err != nil {
		return err
	}
	fetchStatus, width, height := s.resolvePreuploadedDimensions(ctx, img, coverBlobID, coverWidth, coverHeight)

	isCover := img.IsCover || idx == 0
	row, err := s.store.Queries.UpsertEntryImage(ctx, sqlcgen.UpsertEntryImageParams{
		ID:          imgID,
		EntryID:     entryID,
		MediaBlobID: img.MediaBlobID,
		OriginUrl:   originURL,
		Referer:     strings.TrimSpace(img.Referer),
		Position:    int32(idx),
		IsCover:     isCover,
		Width:       width,
		Height:      height,
		FetchStatus: fetchStatus,
	})
	if err != nil {
		return err
	}

	if s.loom != nil && row.FetchStatus == "pending" && strings.HasPrefix(originURL, "http") {
		_, _ = s.loom.Enqueue(
			ctx,
			jobs.JobTypeMediaFetch,
			media.FetchJobPayload{
				EntryID:      entryID,
				EntryImageID: row.ID,
				OriginURL:    originURL,
				Referer:      strings.TrimSpace(img.Referer),
				IsCover:      isCover,
			},
			jl.WithQueue(jobs.QueueMedia),
			jl.WithDedupKey("media:"+row.ID.String()),
		)
	}
	return nil
}

func (s *Service) resolvePreuploadedDimensions(
	ctx context.Context,
	img ImageInput,
	coverBlobID *uuid.UUID,
	coverWidth *int32,
	coverHeight *int32,
) (string, int32, int32) {
	width := int32(img.Width)
	height := int32(img.Height)
	if img.MediaBlobID == nil {
		return "pending", width, height
	}
	if width > 0 && height > 0 {
		return "ready", width, height
	}
	bRow, err := s.store.Queries.GetMediaBlob(ctx, *img.MediaBlobID)
	if err != nil {
		return "ready", width, height
	}
	if coverBlobID != nil && *coverBlobID == bRow.ID {
		*coverWidth = bRow.Width
		*coverHeight = bRow.Height
	}
	return "ready", bRow.Width, bRow.Height
}

func (s *Service) handleAccountError(ctx context.Context, accountID uuid.UUID, ae AccountError) error {
	status := "expired"
	if ae.Code == "verification_required" {
		status = "challenge"
	}
	if _, err := s.store.Queries.UpdateAccountStatus(ctx, sqlcgen.UpdateAccountStatusParams{
		ID:            accountID,
		Status:        status,
		StatusMessage: ae.Message,
	}); err != nil {
		return err
	}
	_, err := s.store.Queries.PauseSubscriptionsByAccount(ctx, sqlcgen.PauseSubscriptionsByAccountParams{
		AccountID:   &accountID,
		PauseReason: ae.Code + ": " + ae.Message,
	})
	return err
}

func normalizeDetailState(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "fetched":
		return "fetched"
	case "failed":
		return "failed"
	default:
		return "list_only"
	}
}

func normalizeLock(l *LockInput) (kind string, unlocked bool, cost int, currency, label string) {
	if l == nil {
		return "none", true, 0, "", ""
	}
	switch strings.ToLower(strings.TrimSpace(l.Kind)) {
	case "login", "reply", "purchase", "permission":
		kind = strings.ToLower(strings.TrimSpace(l.Kind))
	default:
		return "none", true, 0, "", ""
	}
	return kind, l.Unlocked, max(l.Cost, 0), strings.TrimSpace(l.Currency), strings.TrimSpace(l.CurrencyLabel)
}

func normalizeResourceKind(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "magnet", "torrent", "pan", "direct_media":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return "link"
	}
}

func normalizeSourceLocation(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "comment", "unlocked":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return "post"
	}
}

func marshalJSONOrDefault(v any, fallback string) []byte {
	if v == nil {
		return []byte(fallback)
	}
	b, err := json.Marshal(v)
	if err != nil || string(b) == "null" {
		return []byte(fallback)
	}
	return b
}
