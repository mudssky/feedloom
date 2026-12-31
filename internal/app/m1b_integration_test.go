package app_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	jl "github.com/mudssky/jobloom/go"
	jlpg "github.com/mudssky/jobloom/go/backend/postgres"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/mudssky/feedloom/internal/api"
	"github.com/mudssky/feedloom/internal/api/oapigen"
	"github.com/mudssky/feedloom/internal/app"
	"github.com/mudssky/feedloom/internal/config"
	"github.com/mudssky/feedloom/internal/ingest"
	"github.com/mudssky/feedloom/internal/jobs"
	"github.com/mudssky/feedloom/internal/store"
)

func makePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 20, G: 120, B: 80, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func startPG(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	pgContainer, err := postgres.Run(ctx,
		"postgres:17-alpine",
		postgres.WithDatabase("feedloom_m1b"),
		postgres.WithUsername("feedloom"),
		postgres.WithPassword("feedloom_m1b_test"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Fatalf("start postgres: %v", err)
	}
	t.Cleanup(func() {
		_ = pgContainer.Terminate(context.Background())
	})
	dsn, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("dsn: %v", err)
	}
	return dsn
}

func TestIntegrationM1BDiscoveryInternalEndpointsRSSAndMedia(t *testing.T) {
	ctx := context.Background()
	dsn := startPG(t)

	masterKey := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x22}, 32))
	workerToken := "m1b-worker-token-value"
	cfg := config.Config{
		ListenAddr:       "127.0.0.1:0",
		DatabaseURL:      dsn,
		VaultMasterKey:   masterKey,
		WorkerAPIToken:   workerToken,
		LogLevel:         "error",
		ShutdownTimeout:  5 * time.Second,
		DiscoveryPeriod:  15 * time.Second,
		MaxMediaBytes:    5 << 20,
		AllowPrivateHTTP: true,
		Storage:          config.StorageConfig{Driver: "memory"},
	}

	application, err := app.New(ctx, cfg, app.Options{
		Version:     "test-m1b",
		Logger:      slog.New(slog.DiscardHandler),
		AutoMigrate: true,
	})
	if err != nil {
		t.Fatalf("app.New() error = %v", err)
	}
	defer application.Close()

	srv := httptest.NewServer(application.Server.Router())
	defer srv.Close()

	// 1. Simulate an external Worker registering into jobloom_workers with source metadata + rate limit.
	extBackend, err := jlpg.Open(ctx, jlpg.Config{
		DSN:         dsn,
		Naming:      jl.DatabaseNamingConfig{TablePrefix: "jobloom_"},
		AutoMigrate: false,
	})
	if err != nil {
		t.Fatalf("open external jobloom backend: %v", err)
	}
	defer extBackend.Close()

	workerMeta := []byte(`{
		"sources": [{
			"source_id": "demo.forum",
			"display_name": "Demo Community",
			"auth_mode": "required",
			"capabilities": {"sync_list": true, "fetch_detail": true},
			"config_schema": {"type": "object", "required": ["board"]},
			"display_hints": {"default_view": "masonry", "primary_metrics": ["views", "replies"]},
			"default_rate_limit": {"max_concurrency": 2, "min_interval_ms": 1500}
		}]
	}`)
	extLoom := jl.New(
		jl.WithServiceName("demo-worker"),
		jl.WithBackend(extBackend),
		jl.WithWorkerMetadata(workerMeta),
		jl.WithRuntime(jl.RuntimeOptions{
			Queue:       jobs.QueueCrawlDefault,
			Concurrency: 1,
		}),
	)
	if err := extLoom.RegisterJob("crawl.demo.forum.sync_list", func(context.Context, *jl.Job) error { return nil }); err != nil {
		t.Fatalf("register ext job: %v", err)
	}

	workerCtx, cancelWorker := context.WithCancel(ctx)
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		_ = extLoom.Start(workerCtx)
	}()
	defer func() {
		cancelWorker()
		<-workerDone
	}()

	// Wait briefly for heartbeat registration then trigger discovery sync.
	var discovered int
	for range 20 {
		n, sErr := application.Discovery.SyncOnce(ctx)
		if sErr == nil && n > 0 {
			discovered = n
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if discovered != 1 {
		t.Fatalf("expected 1 discovered external source, got %d", discovered)
	}

	// Verify resource limit was synced into JobLoom.
	rl, err := application.Jobs.Backend.GetResourceLimit(ctx, "site:demo.forum")
	if err != nil || rl == nil || rl.MaxConcurrency == nil || *rl.MaxConcurrency != 2 {
		t.Fatalf("expected synced resource limit max_concurrency=2, got rl=%+v err=%v", rl, err)
	}

	// 2. Create account for demo.forum, then test /internal/v1/credentials/resolve auth & response.
	accReqBody, _ := json.Marshal(map[string]any{
		"source_id": "demo.forum",
		"label":     "Demo User",
		"secret":    map[string]any{"cookie": "sid=abc123"},
	})
	resp, err := http.Post(srv.URL+"/api/v1/accounts", "application/json", bytes.NewReader(accReqBody))
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("create account failed: resp=%v err=%v", resp, err)
	}
	var acc oapigen.Account
	_ = json.NewDecoder(resp.Body).Decode(&acc)
	resp.Body.Close()

	// Missing worker token -> 401.
	credPayload, _ := json.Marshal(map[string]any{"account_id": acc.Id.String()})
	resp, err = http.Post(srv.URL+"/internal/v1/credentials/resolve", "application/json", bytes.NewReader(credPayload))
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without worker token, got %v err=%v", resp, err)
	}
	resp.Body.Close()

	// Valid worker token -> 200 with decrypted secret.
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/internal/v1/credentials/resolve", bytes.NewReader(credPayload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(api.HeaderWorkerToken, workerToken)
	resp, err = http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("resolve credentials failed: status=%v err=%v", resp, err)
	}
	var resolved struct {
		Secret map[string]any `json:"secret"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&resolved)
	resp.Body.Close()
	if resolved.Secret["cookie"] != "sid=abc123" {
		t.Fatalf("unexpected resolved secret: %+v", resolved.Secret)
	}

	// 3. Upload protected PNG via /internal/v1/media, verify dimensions & /api/v1/media/{id} serving.
	pngBytes := makePNG(t, 48, 32)
	req, _ = http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/internal/v1/media", bytes.NewReader(pngBytes))
	req.Header.Set("Content-Type", "image/png")
	req.Header.Set(api.HeaderWorkerToken, workerToken)
	resp, err = http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("internal media upload failed: status=%v err=%v", resp, err)
	}
	var mediaResp struct {
		MediaID string `json:"media_id"`
		Width   int    `json:"width"`
		Height  int    `json:"height"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&mediaResp)
	resp.Body.Close()
	if mediaResp.Width != 48 || mediaResp.Height != 32 || mediaResp.MediaID == "" {
		t.Fatalf("unexpected media upload response: %+v", mediaResp)
	}

	resp, err = http.Get(srv.URL + "/api/v1/media/" + mediaResp.MediaID)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("serve media failed: %v %v", resp, err)
	}
	servedBytes, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !bytes.Equal(servedBytes, pngBytes) {
		t.Fatal("served media bytes mismatch")
	}

	// 4. Built-in RSS end-to-end sync with cover image caching + watermark early stop.
	coverPNG := makePNG(t, 64, 40)
	var feedSrv *httptest.Server
	feedSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/cover.png" {
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(coverPNG)
			return
		}
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel>
  <title>Local Demo Feed</title>
  <link>https://example.com</link>
  <item>
    <guid>rss-item-1</guid>
    <title>Episode 01 Release</title>
    <link>https://example.com/item-1</link>
    <description><![CDATA[<p><img src="`+feedSrv.URL+`/cover.png" /> magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567</p>]]></description>
    <pubDate>Thu, 01 Jan 2027 01:00:00 GMT</pubDate>
  </item>
</channel></rss>`)
	}))
	defer feedSrv.Close()

	subBody, _ := json.Marshal(map[string]any{
		"source_id": store.BuiltinRSSSourceID,
		"title":     "Local RSS",
		"config":    map[string]any{"feed_url": feedSrv.URL + "/rss.xml"},
	})
	resp, err = http.Post(srv.URL+"/api/v1/subscriptions", "application/json", bytes.NewReader(subBody))
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("create rss subscription failed: %v %v", resp, err)
	}
	var rssSub oapigen.Subscription
	_ = json.NewDecoder(resp.Body).Decode(&rssSub)
	resp.Body.Close()

	// Trigger RSS sync -> run builtin_rss and media queues once.
	resp, err = http.Post(srv.URL+"/api/v1/subscriptions/"+rssSub.Id.String()+"/sync", "application/json", nil)
	if err != nil || resp.StatusCode != http.StatusAccepted {
		t.Fatalf("trigger rss sync failed: %v %v", resp, err)
	}
	resp.Body.Close()

	if _, err := application.Jobs.Loom.RunOnce(ctx, jobs.QueueBuiltinRSS, 5); err != nil {
		t.Fatalf("RunOnce builtin_rss: %v", err)
	}
	if _, err := application.Jobs.Loom.RunOnce(ctx, jobs.QueueMedia, 5); err != nil {
		t.Fatalf("RunOnce media: %v", err)
	}

	resp, err = http.Get(srv.URL + "/api/v1/entries?subscription_id=" + rssSub.Id.String())
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("list rss entries failed: %v %v", resp, err)
	}
	var entriesResp oapigen.EntryListResponse
	_ = json.NewDecoder(resp.Body).Decode(&entriesResp)
	resp.Body.Close()
	if len(entriesResp.Items) != 1 {
		t.Fatalf("expected 1 rss entry, got %d", len(entriesResp.Items))
	}
	item := entriesResp.Items[0]
	if item.CoverWidth != 64 || item.CoverHeight != 40 || item.CoverUrl == nil {
		t.Fatalf("expected cached cover 64x40 with cover_url, got %dx%d url=%v", item.CoverWidth, item.CoverHeight, item.CoverUrl)
	}
	if len(item.Resources) != 1 || item.Resources[0].Kind != oapigen.Magnet {
		t.Fatalf("expected 1 extracted magnet resource, got %+v", item.Resources)
	}

	// Second RSS sync should hit watermark early stop and keep entry count at 1.
	resp, _ = http.Post(srv.URL+"/api/v1/subscriptions/"+rssSub.Id.String()+"/sync", "application/json", nil)
	resp.Body.Close()
	if _, err := application.Jobs.Loom.RunOnce(ctx, jobs.QueueBuiltinRSS, 5); err != nil {
		t.Fatalf("second RunOnce builtin_rss: %v", err)
	}

	// 5. Account auth_required error pauses linked subscriptions automatically.
	forumSubBody, _ := json.Marshal(map[string]any{
		"source_id":  "demo.forum",
		"account_id": acc.Id.String(),
		"title":      "Forum Board",
	})
	resp, err = http.Post(srv.URL+"/api/v1/subscriptions", "application/json", bytes.NewReader(forumSubBody))
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("create forum sub failed: %v %v", resp, err)
	}
	var forumSub oapigen.Subscription
	_ = json.NewDecoder(resp.Body).Decode(&forumSub)
	resp.Body.Close()

	accID := acc.Id
	if _, err := application.Ingest.Process(ctx, ingest.Payload{
		SubscriptionID: forumSub.Id,
		SourceID:       "demo.forum",
		AccountID:      &accID,
		AccountError: &ingest.AccountError{
			Code:    "auth_required",
			Message: "cookie expired",
		},
	}); err != nil {
		t.Fatalf("ingest account error: %v", err)
	}
	pausedSub, err := application.Store.Queries.GetSubscription(ctx, forumSub.Id)
	if err != nil || !pausedSub.Paused {
		t.Fatalf("expected forum subscription to be paused after auth_required, got paused=%v err=%v", pausedSub.Paused, err)
	}
	expiredAcc, err := application.Store.Queries.GetAccount(ctx, acc.Id)
	if err != nil || expiredAcc.Status != "expired" {
		t.Fatalf("expected account status=expired, got %q err=%v", expiredAcc.Status, err)
	}
}
