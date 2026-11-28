package handlers

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/jonwhittlestone/tools-onoffapi/models"
)

// tvOnlineWindow: a TV counts as online if it polled within this long
// (it polls every 5 s; nothing to ping or SSH).
const tvOnlineWindow = 15 * time.Second

// tvSessionAction is the session-log action for TV countdowns.
const tvSessionAction = "tv"

// heartbeats records when each TV last polled. In memory only: after a
// restart a TV shows offline until its next poll, ~5 s later.
type heartbeats struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

func newHeartbeats() *heartbeats { return &heartbeats{seen: make(map[string]time.Time)} }

func (hb *heartbeats) mark(id string, at time.Time) {
	hb.mu.Lock()
	defer hb.mu.Unlock()
	hb.seen[id] = at
}

func (hb *heartbeats) get(id string) (time.Time, bool) {
	hb.mu.Lock()
	defer hb.mu.Unlock()
	t, ok := hb.seen[id]
	return t, ok
}

// tvMachine looks up the machine and checks it's a TV, writing 404/422 itself.
func (h *MachineHandler) tvMachine(w http.ResponseWriter, r *http.Request) (models.Machine, bool) {
	m, ok := h.store.GetByID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "machine not found")
		return m, false
	}
	if !m.HasTVScreentime {
		writeError(w, http.StatusUnprocessableEntity, "machine is not a TV")
		return m, false
	}
	return m, true
}

// getTVState handles GET /machines/{id}/tv/state — polled by the TV (with
// X-Device-Token) and read by the dashboard (API key, via the middleware).
// Only device polls count as the heartbeat.
func (h *MachineHandler) getTVState(w http.ResponseWriter, r *http.Request) {
	m, ok := h.tvMachine(w, r)
	if !ok {
		return
	}
	now := time.Now()
	if tok := r.Header.Get("X-Device-Token"); tok != "" {
		// An unset token must never mean "any token works".
		if m.DeviceToken == "" || subtle.ConstantTimeCompare([]byte(tok), []byte(m.DeviceToken)) != 1 {
			writeError(w, http.StatusUnauthorized, "invalid device token")
			return
		}
		h.tvSeen.mark(m.ID, now)
	}

	v := h.tvStore.get(m.ID, now)
	resp := map[string]any{
		"state":  v.State,
		"online": false,
	}
	if v.State == "counting" {
		resp["remaining_secs"] = v.RemainingSecs
	}
	if seen, ok := h.tvSeen.get(m.ID); ok {
		resp["last_seen"] = seen.UTC().Format(time.RFC3339)
		resp["online"] = now.Sub(seen) <= tvOnlineWindow
	}
	writeJSON(w, http.StatusOK, resp)
}

type tvDurationRequest struct {
	Duration string `json:"duration"`
}

// tvDuration decodes {"duration": "30m"} into seconds, writing 400 on error.
func tvDuration(w http.ResponseWriter, r *http.Request) (int, bool) {
	var req tvDurationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return 0, false
	}
	if req.Duration == "" {
		writeError(w, http.StatusBadRequest, "duration is required")
		return 0, false
	}
	secs, err := parseDurationSecs(req.Duration)
	if err != nil || secs <= 0 {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid duration %q", req.Duration))
		return 0, false
	}
	return secs, true
}

// startTV handles POST /machines/{id}/tv/start — begins (or replaces) a countdown.
func (h *MachineHandler) startTV(w http.ResponseWriter, r *http.Request) {
	m, ok := h.tvMachine(w, r)
	if !ok {
		return
	}
	secs, ok := tvDuration(w, r)
	if !ok {
		return
	}
	now := time.Now()
	h.sessionLog.finish(m.ID, "", now) // a replaced countdown ends here
	h.tvStore.start(m.ID, time.Duration(secs)*time.Second, now)
	h.sessionLog.start(m.ID, "", tvSessionAction, secs, now)
	writeJSON(w, http.StatusOK, h.tvStore.get(m.ID, now))
}

// addTV handles POST /machines/{id}/tv/add — ＋time. Extends a running
// countdown (and its logged session); on a locked/idle TV starts a fresh one.
func (h *MachineHandler) addTV(w http.ResponseWriter, r *http.Request) {
	m, ok := h.tvMachine(w, r)
	if !ok {
		return
	}
	secs, ok := tvDuration(w, r)
	if !ok {
		return
	}
	now := time.Now()
	wasCounting := h.tvStore.get(m.ID, now).State == "counting"
	h.tvStore.add(m.ID, time.Duration(secs)*time.Second, now)
	if wasCounting {
		h.sessionLog.extend(m.ID, "", secs)
	} else {
		h.sessionLog.start(m.ID, "", tvSessionAction, secs, now)
	}
	writeJSON(w, http.StatusOK, h.tvStore.get(m.ID, now))
}

// lockTV handles POST /machines/{id}/tv/lock — LOCK NOW.
func (h *MachineHandler) lockTV(w http.ResponseWriter, r *http.Request) {
	m, ok := h.tvMachine(w, r)
	if !ok {
		return
	}
	now := time.Now()
	h.tvStore.lock(m.ID)
	h.sessionLog.finish(m.ID, "", now)
	writeJSON(w, http.StatusOK, h.tvStore.get(m.ID, now))
}

// unlockTV handles POST /machines/{id}/tv/unlock — nothing on screen.
func (h *MachineHandler) unlockTV(w http.ResponseWriter, r *http.Request) {
	m, ok := h.tvMachine(w, r)
	if !ok {
		return
	}
	now := time.Now()
	h.tvStore.unlock(m.ID)
	h.sessionLog.finish(m.ID, "", now)
	writeJSON(w, http.StatusOK, h.tvStore.get(m.ID, now))
}
