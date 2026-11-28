package handlers

import (
	"net/http"
	"regexp"
	"strings"
)

var tvStatePath = regexp.MustCompile(`^/machines/[^/]+/tv/state$`)

// RequireAPIKey is middleware that checks every request (except /health) carries
// a valid X-API-Key header. Returns 401 if missing or wrong.
//
// In FastAPI this would be: Depends(api_key_header)
// In Go, middleware wraps an http.Handler and returns a new http.Handler.
func RequireAPIKey(apiKey string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Public routes — no API key required
		// /health: readiness probe
		// everything else non-/machines and non-/network-mode: static frontend assets
		protected := strings.HasPrefix(r.URL.Path, "/machines") || r.URL.Path == "/network-mode"
		if r.URL.Path == "/health" || !protected {
			next.ServeHTTP(w, r)
			return
		}

		// A TV's device token opens exactly one door: GET /machines/{id}/tv/state.
		// The handler checks it against that TV's own secret (Feature 8).
		if r.Method == http.MethodGet && r.Header.Get("X-Device-Token") != "" && tvStatePath.MatchString(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		key := r.Header.Get("X-API-Key")
		if key == "" || key != apiKey {
			writeError(w, http.StatusUnauthorized, "missing or invalid API key")
			return
		}

		next.ServeHTTP(w, r)
	})
}
