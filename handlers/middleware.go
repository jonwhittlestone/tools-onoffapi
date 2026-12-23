package handlers

import (
	"crypto/subtle"
	"net/http"
	"regexp"
	"strings"
)

var (
	tvStatePath      = regexp.MustCompile(`^/machines/[^/]+/tv/state$`)
	tvCodeUnlockPath = regexp.MustCompile(`^/machines/[^/]+/tv/code-unlock$`)
	tvLockImagePath  = regexp.MustCompile(`^/machines/[^/]+/tv/lock-images/[0-9a-f]{16}$`)
	automationsPath  = regexp.MustCompile(`^/automations(/[^/]+/(toggle|brightness))?$`)
)

// automationsDoor reports whether r is one of the two requests the scoped
// automations token (the Kindle, Features 19–20) may make: GET /automations,
// POST /automations/{id}/toggle or POST /automations/{id}/brightness.
func automationsDoor(r *http.Request) bool {
	if !automationsPath.MatchString(r.URL.Path) {
		return false
	}
	action := strings.HasSuffix(r.URL.Path, "/toggle") || strings.HasSuffix(r.URL.Path, "/brightness")
	return (r.Method == http.MethodGet && !action) || (r.Method == http.MethodPost && action)
}

// deviceDoor reports whether r is one of the three requests a TV's token may
// make: its state, a code unlock, and fetching its lock picture (Feature 21).
func deviceDoor(r *http.Request) bool {
	return (r.Method == http.MethodGet && tvStatePath.MatchString(r.URL.Path)) ||
		(r.Method == http.MethodGet && tvLockImagePath.MatchString(r.URL.Path)) ||
		(r.Method == http.MethodPost && tvCodeUnlockPath.MatchString(r.URL.Path))
}

// RequireAPIKey is middleware that checks every request (except /health) carries
// a valid X-API-Key header. Returns 401 if missing or wrong.
//
// In FastAPI this would be: Depends(api_key_header)
// In Go, middleware wraps an http.Handler and returns a new http.Handler.
func RequireAPIKey(apiKey string, next http.Handler) http.Handler {
	return RequireAuth(apiKey, "", next)
}

// RequireAuth is RequireAPIKey plus an optional scoped token: when
// automationsToken is set, an X-Automations-Token header carrying it opens
// only the automations doors. An empty automationsToken opens nothing.
func RequireAuth(apiKey, automationsToken string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Public routes — no API key required
		// /health: readiness probe
		// everything else non-/machines, non-/automations and non-/network-mode: static frontend assets
		protected := strings.HasPrefix(r.URL.Path, "/machines") ||
			strings.HasPrefix(r.URL.Path, "/automations") ||
			r.URL.Path == "/network-mode" ||
			strings.HasPrefix(r.URL.Path, "/giphy/") // Feature 22: the key, for the dashboard only (not /giphy.js)
		if r.URL.Path == "/health" || !protected {
			next.ServeHTTP(w, r)
			return
		}

		// A TV's device token opens exactly three doors: GET /machines/{id}/tv/state,
		// POST /machines/{id}/tv/code-unlock and GET /machines/{id}/tv/lock-images/{img}.
		// The handler checks it against that TV's own secret (Feature 8).
		if r.Header.Get("X-Device-Token") != "" && deviceDoor(r) {
			next.ServeHTTP(w, r)
			return
		}

		if tok := r.Header.Get("X-Automations-Token"); tok != "" && automationsToken != "" &&
			subtle.ConstantTimeCompare([]byte(tok), []byte(automationsToken)) == 1 && automationsDoor(r) {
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
