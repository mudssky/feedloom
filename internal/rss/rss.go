// Package rss implements FeedLoom's built-in RSS / Atom / JSON Feed adapter
// powered by github.com/mmcdole/gofeed/v2 with incremental watermark early-stop.
package rss

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/mmcdole/gofeed/v2"
	jl "github.com/mudssky/jobloom/go"

	"github.com/mudssky/feedloom/internal/ingest"
	"github.com/mudssky/feedloom/internal/media"
	"github.com/mudssky/feedloom/internal/store"
)

const (
	maxFeedBytes      = 4 << 20
	maxSeenWatermark  = 100
	defaultRPCTimeout = 20 * time.Second
)

var (
	reImgSrc   = regexp.MustCompile(`(?i)<img[^>]+src=["']([^"']+)["']`)
	reHTMLTags = regexp.MustCompile(`<[^>]+>`)
	reMagnet   = regexp.MustCompile(`magnet:\?xt=urn:btih:[A-Za-z0-9]{32,40}[^\s"'<>]*`)
)

// SyncPayload is the JobLoom payload for builtin.rss.sync jobs.
type SyncPayload struct {
	SubscriptionID uuid.UUID      `json:"subscription_id"`
	Config         map[string]any `json:"config"`
	Watermark      map[string]any `json:"watermark"`
}

// Adapter fetches and parses standard RSS/Atom/JSON Feeds into FeedLoom's ingest service.
type Adapter struct {
	ingest           *ingest.Service
	logger           *slog.Logger
	allowPrivateHTTP bool
	client           *http.Client
	parser           *gofeed.Parser
}

// NewAdapter creates a built-in RSS Adapter.
func NewAdapter(ing *ingest.Service, allowPrivateHTTP bool, logger *slog.Logger) *Adapter {
	if logger == nil {
		logger = slog.Default()
	}
	return &Adapter{
		ingest:           ing,
		logger:           logger,
		allowPrivateHTTP: allowPrivateHTTP,
		client:           &http.Client{Timeout: defaultRPCTimeout},
		parser:           gofeed.NewParser(gofeed.WithMaxDocumentSize(maxFeedBytes)),
	}
}

// HandleSyncJob processes a JobLoom builtin.rss.sync job.
func (a *Adapter) HandleSyncJob(ctx context.Context, job *jl.Job) error {
	var p SyncPayload
	if err := json.Unmarshal(job.Payload, &p); err != nil {
		return jl.PermanentWithCode("invalid_payload", err)
	}
	feedURL, _ := p.Config["feed_url"].(string)
	feedURL = strings.TrimSpace(feedURL)
	if feedURL == "" {
		return jl.PermanentWithCode("missing_feed_url", errors.New("subscription config requires feed_url"))
	}
	if err := media.ValidateOutboundURL(feedURL, a.allowPrivateHTTP); err != nil {
		return jl.PermanentWithCode("disallowed_url", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feedURL, http.NoBody)
	if err != nil {
		return fmt.Errorf("build feed request: %w", err)
	}
	req.Header.Set("User-Agent", "FeedLoom/0.1 (+https://github.com/mudssky/feedloom)")

	resp, err := a.client.Do(req)
	if err != nil {
		return fmt.Errorf("fetch feed %s: %w", feedURL, err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("fetch feed status %d", resp.StatusCode)
	}

	feed, err := a.parser.ParseResponse(resp)
	if err != nil {
		return fmt.Errorf("parse feed: %w", err)
	}

	seen := extractSeenIDs(p.Watermark)
	entries, newSeen := convertItems(feed.Items, seen)

	count, err := a.ingest.Process(ctx, ingest.Payload{
		SubscriptionID: p.SubscriptionID,
		SourceID:       store.BuiltinRSSSourceID,
		Entries:        entries,
		Watermark:      map[string]any{"seen_ids": newSeen},
	})
	if err != nil {
		return err
	}

	if res, mErr := json.Marshal(map[string]any{"ingested": count, "feed_title": feed.Title}); mErr == nil {
		job.Result = res
	}
	return nil
}

func convertItems(items []gofeed.Item, seen []string) ([]ingest.CanonicalEntry, []string) {
	seenSet := make(map[string]struct{}, len(seen))
	for _, s := range seen {
		seenSet[s] = struct{}{}
	}

	entries := make([]ingest.CanonicalEntry, 0, len(items))
	nextSeen := make([]string, 0, min(len(items)+len(seen), maxSeenWatermark))

	for _, item := range items {
		extID := stableExternalID(item)
		if _, already := seenSet[extID]; already {
			break
		}
		nextSeen = append(nextSeen, extID)

		bodyHTML := item.Content
		if bodyHTML == "" {
			bodyHTML = item.Description
		}
		bodyText := cleanText(bodyHTML)
		summary := truncateRunes(bodyText, 280)

		author := ""
		if len(item.Authors) > 0 {
			author = strings.TrimSpace(item.Authors[0].Name)
		}

		var pub *time.Time
		switch {
		case !item.Published.IsZero():
			t := item.Published.UTC()
			pub = &t
		case !item.Updated.IsZero():
			t := item.Updated.UTC()
			pub = &t
		}

		tags := make([]string, 0, len(item.Categories))
		for _, cat := range item.Categories {
			label := strings.TrimSpace(cat.Label)
			if label == "" {
				label = strings.TrimSpace(cat.Term)
			}
			if label != "" {
				tags = append(tags, label)
			}
		}

		imgs := extractImages(item, bodyHTML)
		res := extractResources(item, bodyHTML)

		entries = append(entries, ingest.CanonicalEntry{
			ExternalID:  extID,
			URL:         item.Link,
			Title:       strings.TrimSpace(item.Title),
			Author:      author,
			Summary:     summary,
			BodyHTML:    bodyHTML,
			BodyText:    bodyText,
			PublishedAt: pub,
			DetailState: "fetched",
			Tags:        tags,
			Images:      imgs,
			Resources:   res,
		})
	}

	for _, old := range seen {
		if len(nextSeen) >= maxSeenWatermark {
			break
		}
		if !slices.Contains(nextSeen, old) {
			nextSeen = append(nextSeen, old)
		}
	}
	return entries, nextSeen
}

func stableExternalID(item gofeed.Item) string {
	if g := strings.TrimSpace(item.ID); g != "" {
		return g
	}
	if l := strings.TrimSpace(item.Link); l != "" {
		return l
	}
	sum := sha256.Sum256([]byte(item.Title + "|" + item.PublishedRaw))
	return "sha256:" + hex.EncodeToString(sum[:16])
}

func extractImages(item gofeed.Item, bodyHTML string) []ingest.ImageInput {
	seen := make(map[string]struct{})
	out := make([]ingest.ImageInput, 0, 2)
	add := func(raw string, isCover bool) {
		u := strings.TrimSpace(raw)
		if u == "" || !strings.HasPrefix(u, "http") {
			return
		}
		if _, dup := seen[u]; dup {
			return
		}
		seen[u] = struct{}{}
		out = append(out, ingest.ImageInput{OriginURL: u, IsCover: isCover})
	}
	if item.Image.URL != "" {
		add(item.Image.URL, true)
	}
	for _, enc := range item.Enclosures {
		if strings.HasPrefix(strings.ToLower(enc.Type), "image/") {
			add(enc.URL, len(out) == 0)
		}
	}
	for _, m := range reImgSrc.FindAllStringSubmatch(bodyHTML, 6) {
		if len(m) > 1 {
			add(m[1], len(out) == 0)
		}
	}
	return out
}

func extractResources(item gofeed.Item, bodyHTML string) []ingest.ResourceInput {
	out := make([]ingest.ResourceInput, 0)
	seen := make(map[string]struct{})
	add := func(kind, label, rawURL string, sizeBytes *int64) {
		u := strings.TrimSpace(rawURL)
		if u == "" {
			return
		}
		if _, dup := seen[u]; dup {
			return
		}
		seen[u] = struct{}{}
		out = append(out, ingest.ResourceInput{
			Kind:           kind,
			Label:          label,
			URL:            u,
			SizeBytes:      sizeBytes,
			SourceLocation: "post",
		})
	}
	for _, enc := range item.Enclosures {
		ct := strings.ToLower(enc.Type)
		var sz *int64
		if enc.Length > 0 {
			v := enc.Length
			sz = &v
		}
		switch {
		case ct == "application/x-bittorrent" || strings.HasSuffix(strings.ToLower(enc.URL), ".torrent"):
			add("torrent", "Torrent", enc.URL, sz)
		case strings.HasPrefix(ct, "video/") || strings.HasPrefix(ct, "audio/"):
			add("direct_media", enc.Type, enc.URL, sz)
		}
	}
	for _, m := range reMagnet.FindAllString(bodyHTML, 10) {
		add("magnet", "Magnet", m, nil)
	}
	return out
}

func extractSeenIDs(wm map[string]any) []string {
	if wm == nil {
		return nil
	}
	raw, ok := wm["seen_ids"].([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		if s, ok := v.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

func cleanText(html string) string {
	stripped := reHTMLTags.ReplaceAllString(html, " ")
	return strings.Join(strings.Fields(stripped), " ")
}

func truncateRunes(s string, maxLen int) string {
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	return string(r[:maxLen]) + "..."
}
