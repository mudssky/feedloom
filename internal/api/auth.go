package api

import (
	"crypto/subtle"
	"net/http"
	"strings"
)

// HeaderWorkerToken is the canonical HTTP header carrying the shared secret for internal Worker calls.
const HeaderWorkerToken = "X-Feedloom-Worker-Token" //nolint:gosec // HTTP header name, not a credential

// AdminAuthMiddleware enforces an optional single-admin bearer/basic gate when password is set.
// Health probes (/healthz) remain publicly accessible for container orchestration.
func AdminAuthMiddleware(password string) func(http.Handler) http.Handler {
	trimmed := strings.TrimSpace(password)
	return func(next http.Handler) http.Handler {
		if trimmed == "" {
			return next
		}
		expected := []byte(trimmed)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/healthz" {
				next.ServeHTTP(w, r)
				return
			}
			token := extractBearer(r.Header.Get("Authorization"))
			if token == "" {
				_, pass, ok := r.BasicAuth()
				if ok {
					token = pass
				}
			}
			if token == "" || subtle.ConstantTimeCompare([]byte(token), expected) != 1 {
				writeProblem(w, http.StatusUnauthorized, "unauthorized", "Authentication required", "Provide a valid Authorization Bearer token or Basic password.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// WorkerTokenMiddleware protects internal Worker-only endpoints with constant-time token verification.
func WorkerTokenMiddleware(expectedToken string) func(http.Handler) http.Handler {
	expected := []byte(strings.TrimSpace(expectedToken))
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got := strings.TrimSpace(r.Header.Get(HeaderWorkerToken))
			if len(expected) == 0 || got == "" || subtle.ConstantTimeCompare([]byte(got), expected) != 1 {
				writeProblem(w, http.StatusUnauthorized, "invalid_worker_token", "Invalid worker token", "Supply a valid X-Feedloom-Worker-Token header.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func extractBearer(authHeader string) string {
	prefix, rest, ok := strings.Cut(strings.TrimSpace(authHeader), " ")
	if !ok || !strings.EqualFold(prefix, "Bearer") {
		return ""
	}
	return strings.TrimSpace(rest)
}
