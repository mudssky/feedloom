package api_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/mudssky/feedloom/internal/api/oapigen"
	"github.com/mudssky/feedloom/internal/app"
	"github.com/mudssky/feedloom/internal/config"
	"github.com/mudssky/feedloom/internal/store"
	"github.com/mudssky/feedloom/internal/store/sqlcgen"
)

func startTestPostgres(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	pgContainer, err := postgres.Run(ctx,
		"postgres:17-alpine",
		postgres.WithDatabase("feedloom_test"),
		postgres.WithUsername("feedloom"),
		postgres.WithPassword("feedloom_test_pass"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Fatalf("start postgres container: %v", err)
	}
	t.Cleanup(func() {
		_ = pgContainer.Terminate(context.Background())
	})
	dsn, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("postgres connection string: %v", err)
	}
	return dsn
}

func TestIntegrationCoreAPIAndJobLoomPostgres(t *testing.T) {
	ctx := context.Background()
	dsn := startTestPostgres(t)

	masterKey := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x11}, 32))
	adminGate := t.Name() + "-gate"
	cfg := config.Config{
		ListenAddr:      "127.0.0.1:0",
		DatabaseURL:     dsn,
		VaultMasterKey:  masterKey,
		WorkerAPIToken:  "test-worker-token",
		AuthPassword:    adminGate,
		LogLevel:        "error",
		ShutdownTimeout: 5 * time.Second,
		DiscoveryPeriod: 15 * time.Second,
		MaxMediaBytes:   10 << 20,
		Storage:         config.StorageConfig{Driver: "memory"},
	}

	application, err := app.New(ctx, cfg, app.Options{
		Version:     "test",
		Logger:      slog.New(slog.DiscardHandler),
		AutoMigrate: true,
	})
	if err != nil {
		t.Fatalf("app.New() error = %v", err)
	}
	defer application.Close()

	ts := httptest.NewServer(application.Server.Router())
	defer ts.Close()

	doReq := func(method, path string, body any, authed bool) *http.Response {
		t.Helper()
		var reader io.Reader
		if body != nil {
			b, mErr := json.Marshal(body)
			if mErr != nil {
				t.Fatalf("marshal body: %v", mErr)
			}
			reader = bytes.NewReader(b)
		}
		req, err := http.NewRequestWithContext(ctx, method, ts.URL+path, reader)
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if authed {
			req.Header.Set("Authorization", "Bearer "+adminGate)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("do %s %s: %v", method, path, err)
		}
		return resp
	}

	// 1. /healthz stays open without auth; /api/v1/sources enforces admin gate.
	resp := doReq(http.MethodGet, "/healthz", nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/healthz status = %d, want 200", resp.StatusCode)
	}
	resp.Body.Close()

	resp = doReq(http.MethodGet, "/api/v1/sources", nil, false)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated /api/v1/sources status = %d, want 401", resp.StatusCode)
	}
	resp.Body.Close()

	// 2. Built-in RSS source seeded automatically.
	resp = doReq(http.MethodGet, "/api/v1/sources", nil, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/api/v1/sources status = %d, want 200", resp.StatusCode)
	}
	var srcList oapigen.SourceListResponse
	if err := json.NewDecoder(resp.Body).Decode(&srcList); err != nil {
		t.Fatalf("decode sources: %v", err)
	}
	resp.Body.Close()
	if len(srcList.Items) != 1 || srcList.Items[0].Id != store.BuiltinRSSSourceID {
		t.Fatalf("unexpected seeded sources: %+v", srcList.Items)
	}

	// 3. Embedded read-only /_jobloom/ health endpoint works.
	resp = doReq(http.MethodGet, "/_jobloom/api/v1/health", nil, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/_jobloom/api/v1/health status = %d, want 200", resp.StatusCode)
	}
	resp.Body.Close()

	// 4. Create Account with encrypted secret; verify plaintext secret is never returned.
	resp = doReq(http.MethodPost, "/api/v1/accounts", map[string]any{
		"source_id": store.BuiltinRSSSourceID,
		"label":     "Primary Account",
		"secret":    map[string]any{"cookie": "top_secret_cookie_value"},
	}, true)
	if resp.StatusCode != http.StatusCreated {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf("create account status = %d body=%s", resp.StatusCode, raw)
	}
	rawAcc, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if strings.Contains(string(rawAcc), "top_secret_cookie_value") {
		t.Fatalf("account response leaked plaintext secret: %s", rawAcc)
	}
	var createdAcc oapigen.Account
	if err := json.Unmarshal(rawAcc, &createdAcc); err != nil {
		t.Fatalf("unmarshal account: %v", err)
	}

	// Verify stored secret decrypts cleanly with account ID as AAD.
	dbAcc, err := application.Store.Queries.GetAccount(ctx, createdAcc.Id)
	if err != nil {
		t.Fatalf("GetAccount: %v", err)
	}
	plain, err := application.Vault.Decrypt(dbAcc.EncryptedSecret, []byte(createdAcc.Id.String()))
	if err != nil || !strings.Contains(string(plain), "top_secret_cookie_value") {
		t.Fatalf("vault decrypt failed: err=%v plain=%q", err, plain)
	}

	// 5. Create Subscription and trigger sync into JobLoom.
	resp = doReq(http.MethodPost, "/api/v1/subscriptions", map[string]any{
		"source_id":    store.BuiltinRSSSourceID,
		"title":        "Demo Feed",
		"group_name":   "Tech",
		"default_view": "masonry",
		"config":       map[string]any{"feed_url": "https://example.com/rss.xml"},
	}, true)
	if resp.StatusCode != http.StatusCreated {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf("create subscription status = %d body=%s", resp.StatusCode, raw)
	}
	var sub oapigen.Subscription
	if err := json.NewDecoder(resp.Body).Decode(&sub); err != nil {
		t.Fatalf("decode sub: %v", err)
	}
	resp.Body.Close()

	resp = doReq(http.MethodPost, "/api/v1/subscriptions/"+sub.Id.String()+"/sync", nil, true)
	if resp.StatusCode != http.StatusAccepted {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf("trigger sync status = %d body=%s", resp.StatusCode, raw)
	}
	var syncResp oapigen.SyncTriggerResponse
	if err := json.NewDecoder(resp.Body).Decode(&syncResp); err != nil {
		t.Fatalf("decode syncResp: %v", err)
	}
	resp.Body.Close()
	if syncResp.JobId == "" {
		t.Fatal("expected non-empty job_id from sync trigger")
	}

	// 6. Seed 3 entries with CJK/English titles, heat scores, and resources; verify pg_trgm search + keyset pagination + state updates.
	now := time.Now().UTC().Truncate(time.Microsecond)
	samples := []struct {
		ext   string
		title string
		heat  float64
		pub   time.Time
	}{
		{"ext-1", "经典科幻剧集 4K 合集发布", 42.5, now.Add(-2 * time.Hour)},
		{"ext-2", "Go 1.26 Release Notes", 99.0, now.Add(-1 * time.Hour)},
		{"ext-3", "经典动画原声集 FLAC", 15.0, now},
	}
	for _, sm := range samples {
		eid, err := store.NewID()
		if err != nil {
			t.Fatal(err)
		}
		_, err = application.Store.Queries.UpsertEntry(ctx, sqlcgen.UpsertEntryParams{
			ID:                eid,
			SourceID:          store.BuiltinRSSSourceID,
			SubscriptionID:    sub.Id,
			ExternalID:        sm.ext,
			Url:               "https://example.com/posts/" + sm.ext,
			Title:             sm.title,
			Author:            "tester",
			Summary:           "summary for " + sm.ext,
			BodyHtml:          "<p>body</p>",
			BodyText:          "body",
			CommentsJson:      []byte(`[{"author":"alice","content":"nice"}]`),
			PublishedAt:       sm.pub,
			HeatScore:         sm.heat,
			MetricsJson:       []byte(`{"views":100}`),
			DetailState:       "fetched",
			Tags:              []string{"demo"},
			ExtraJson:         []byte(`{}`),
			LockKind:          "none",
			LockUnlocked:      true,
			LockCost:          0,
			LockCurrency:      "",
			LockCurrencyLabel: "",
		})
		if err != nil {
			t.Fatalf("UpsertEntry(%s): %v", sm.ext, err)
		}
		rid, _ := store.NewID()
		_, err = application.Store.Queries.UpsertEntryResource(ctx, sqlcgen.UpsertEntryResourceParams{
			ID:             rid,
			EntryID:        eid,
			Kind:           "magnet",
			Label:          "Main Magnet",
			Url:            "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567&dn=" + sm.ext,
			AccessCode:     "",
			SourceLocation: "post",
			ExtraJson:      []byte(`{}`),
		})
		if err != nil {
			t.Fatalf("UpsertEntryResource: %v", err)
		}
	}

	// Search Chinese substring via pg_trgm ILIKE.
	resp = doReq(http.MethodGet, "/api/v1/entries?query=%E7%BB%8F%E5%85%B8", nil, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("search status = %d", resp.StatusCode)
	}
	var searchRes oapigen.EntryListResponse
	if err := json.NewDecoder(resp.Body).Decode(&searchRes); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if len(searchRes.Items) != 2 {
		t.Fatalf("expected 2 CJK matches, got %d", len(searchRes.Items))
	}
	if len(searchRes.Items[0].Resources) != 1 {
		t.Fatalf("expected batch-attached resource on list item, got %d", len(searchRes.Items[0].Resources))
	}

	// Heat sort + cursor pagination (limit=2 -> page 1 has 2, page 2 has 1).
	resp = doReq(http.MethodGet, "/api/v1/entries?sort=heat&limit=2", nil, true)
	var page1 oapigen.EntryListResponse
	if err := json.NewDecoder(resp.Body).Decode(&page1); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if len(page1.Items) != 2 || !page1.HasMore || page1.NextCursor == nil {
		t.Fatalf("unexpected page1: len=%d has_more=%v", len(page1.Items), page1.HasMore)
	}
	if page1.Items[0].ExternalId != "ext-2" {
		t.Fatalf("expected highest heat ext-2 first, got %s", page1.Items[0].ExternalId)
	}

	resp = doReq(http.MethodGet, "/api/v1/entries?sort=heat&limit=2&cursor="+*page1.NextCursor, nil, true)
	var page2 oapigen.EntryListResponse
	if err := json.NewDecoder(resp.Body).Decode(&page2); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if len(page2.Items) != 1 || page2.HasMore || page2.Items[0].ExternalId != "ext-3" {
		t.Fatalf("unexpected page2: %+v", page2)
	}

	// Bulk mark read.
	resp = doReq(http.MethodPost, "/api/v1/entries/mark-read", map[string]any{"subscription_id": sub.Id}, true)
	var markRes oapigen.BulkMarkReadResponse
	if err := json.NewDecoder(resp.Body).Decode(&markRes); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if markRes.Updated != 3 {
		t.Fatalf("bulk mark read updated = %d, want 3", markRes.Updated)
	}
}
