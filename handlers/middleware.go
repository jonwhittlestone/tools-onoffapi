package handlers

import (
	"net/http"
	"regexp"
	"strings"
)

var (
	tvStatePath      = regexp.MustCompile(`^/machines/[^/]+/tv/state$`)
	tvCodeUnlockPath = regexp.MustCompile(`^/machines/[^/]+/tv/code-unlock$`)
)

// deviceDoor reports whether r is one of the two requests a TV's token may make.
func deviceDoor(r *http.Request) bool {
	return (r.Method == http.MethodGet && tvStatePath.MatchString(r.URL.Path)) ||
		(r.Method == http.MethodPost && tvCodeUnlockPath.MatchString(r.URL.Path))
}

// RequireAPIKey is middleware that checks every request (except /health) carries
// a valid X-API-Key header. Returns 401 if missing or wrong.
//
// In FastAPI this would be: Depends(api_key_header)
// In Go, middleware wraps an http.Handler and returns a new http.Handler.
func RequireAPIKey(apiKey string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Public routes — no API key required
		// /health: readiness probe
		// everything else non-/machines, non-/automations and non-/network-mode: static frontend assets
		protected := strings.HasPrefix(r.URL.Path, "/machines") ||
			strings.HasPrefix(r.URL.Path, "/automations") ||
			r.URL.Path == "/network-mode"
		if r.URL.Path == "/health" || !protected {
			next.ServeHTTP(w, r)
			return
		}

		// A TV's device token opens exactly two doors: GET /machines/{id}/tv/state
		// and POST /machines/{id}/tv/code-unlock. The handler checks it against
		// that TV's own secret (Feature 8).
		if r.Header.Get("X-Device-Token") != "" && deviceDoor(r) {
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
