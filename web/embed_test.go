package web_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mudssky/feedloom/web"
)

func TestSPAHandlerServesIndexAndFallback(t *testing.T) {
	h := web.SPAHandler()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "FeedLoom") {
		t.Fatalf("GET / body missing FeedLoom marker: %q", body)
	}

	// Client-side SPA route falls back cleanly.
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/entries/01942000-0000-7000-8000-000000000001", http.NoBody)
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("SPA fallback status = %d, want 200", rec2.Code)
	}
}
