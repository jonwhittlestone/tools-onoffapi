package handlers

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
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

// deviceAuthed checks X-Device-Token against this TV's secret in constant
// time, writing 401 itself. An unset token must never mean "any token works".
func (h *MachineHandler) deviceAuthed(w http.ResponseWriter, r *http.Request, m models.Machine) bool {
	tok := r.Header.Get("X-Device-Token")
	if tok == "" || m.DeviceToken == "" || subtle.ConstantTimeCompare([]byte(tok), []byte(m.DeviceToken)) != 1 {
		writeError(w, http.StatusUnauthorized, "invalid device token")
		return false
	}
	return true
}

// getTVState handles GET /machines/{id}/tv/state — polled by the TV (with
// X-Device-Token) and read by the dashboard (API key, via the middleware).
// Only device polls count as the heartbeat.
func (h *MachineHandler) getTVState(w http.ResponseWriter, r *http.Request) {
	m, ok := h.tvMachine(w, r)
	if !ok {
		return
	}
	now := h.now()
	device := r.Header.Get("X-Device-Token") != ""
	if device {
		if !h.deviceAuthed(w, r, m) {
			return
		}
		h.tvSeen.mark(m.ID, now)
	}

	v := h.tvStore.get(m.ID, now)
	resp := map[string]any{
		"state":  v.State,
		"online": false,
		"rev":    v.Rev,
	}
	if v.State == "counting" {
		resp["remaining_secs"] = v.RemainingSecs
		resp["total_secs"] = v.TotalSecs
		if v.ShowFromSecs > 0 {
			resp["show_from_secs"] = v.ShowFromSecs
		}
	}
	resp["blocks"] = v.Blocks
	if v.Reason != "" {
		resp["reason"] = v.Reason
		resp["purpose"] = v.Purpose
	}
	if v.BlockEnds != nil {
		resp["block_ends"] = v.BlockEnds.UTC().Format(time.RFC3339)
	}
	if v.Bedtime != nil {
		resp["bedtime"] = v.Bedtime
	}
	if v.OverrideUntil != nil {
		resp["override_until"] = v.OverrideUntil.UTC().Format(time.RFC3339)
	}
	if v.CodeUnlockedAt != nil {
		resp["code_unlocked_at"] = v.CodeUnlockedAt.UTC().Format(time.RFC3339)
	}
	if v.LockScreen != nil {
		resp["lock_screen"] = v.LockScreen
	}
	if v.LockStartedAt != nil {
		resp["lock_started_at"] = v.LockStartedAt.UTC().Format(time.RFC3339)
	}
	// The parent code is the TV's secret: it goes to the TV (cached for
	// offline use), never into dashboard reads.
	if code := os.Getenv("TV_PARENT_CODE"); device && code != "" {
		resp["parent_code"] = code
	}
	if seen, ok := h.tvSeen.get(m.ID); ok {
		resp["last_seen"] = seen.UTC().Format(time.RFC3339)
		resp["online"] = now.Sub(seen) <= tvOnlineWindow
	}
	writeJSON(w, http.StatusOK, resp)
}

type tvDurationRequest struct {
	Duration   string        `json:"duration"`
	LockScreen *tvLockScreen `json:"lock_screen,omitempty"` // start only
	ShowTimer  string        `json:"show_timer,omitempty"`  // start only: "whole" (default) | "last_quarter" (Feature 16)
}

// tvDuration decodes {"duration": "30m"} into seconds, writing 400 on error.
func tvDuration(w http.ResponseWriter, r *http.Request) (int, bool) {
	secs, _, _, ok := tvDurationAndLock(w, r)
	return secs, ok
}

// tvDurationAndLock also reads an optional "lock_screen" (Feature 15) and
// "show_timer" (Feature 16), writing 400 if either is invalid.
func tvDurationAndLock(w http.ResponseWriter, r *http.Request) (int, tvLockScreen, string, bool) {
	var req tvDurationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return 0, tvLockScreen{}, "", false
	}
	var ls tvLockScreen
	if req.LockScreen != nil {
		if err := req.LockScreen.validate(); err != nil {
			writeError(w, http.StatusBadRequest, "invalid lock_screen: "+err.Error())
			return 0, tvLockScreen{}, "", false
		}
		ls = req.LockScreen.normal()
	}
	if req.ShowTimer != "" && req.ShowTimer != "whole" && req.ShowTimer != "last_quarter" {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid show_timer %q", req.ShowTimer))
		return 0, tvLockScreen{}, "", false
	}
	if req.Duration == "" {
		writeError(w, http.StatusBadRequest, "duration is required")
		return 0, tvLockScreen{}, "", false
	}
	secs, err := parseDurationSecs(req.Duration)
	if err != nil || secs <= 0 {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid duration %q", req.Duration))
		return 0, tvLockScreen{}, "", false
	}
	return secs, ls, req.ShowTimer, true
}

// startTV handles POST /machines/{id}/tv/start — begins (or replaces) a countdown.
func (h *MachineHandler) startTV(w http.ResponseWriter, r *http.Request) {
	m, ok := h.tvMachine(w, r)
	if !ok {
		return
	}
	secs, ls, show, ok := tvDurationAndLock(w, r)
	if !ok {
		return
	}
	if ls.Image != "" && !h.lockImages.has(ls.Image) {
		writeError(w, http.StatusBadRequest, "invalid lock_screen: that picture isn't uploaded (or was cleared away)")
		return
	}
	ls.Animated = ls.Image != "" && h.lockImages.animated(ls.Image) // the stored file says, not the dashboard
	now := h.now()
	h.sessionLog.finish(m.ID, "", now) // a replaced countdown ends here
	h.tvStore.startWith(m.ID, time.Duration(secs)*time.Second, ls, show, now)
	h.sessionLog.start(m.ID, "", tvSessionAction, secs, now)
	h.sweepLockImages(now)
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
	now := h.now()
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
	now := h.now()
	h.tvStore.lock(m.ID)
	h.sessionLog.finish(m.ID, "", now)
	h.sweepLockImages(now)
	writeJSON(w, http.StatusOK, h.tvStore.get(m.ID, now))
}

// unlockTV handles POST /machines/{id}/tv/unlock — nothing on screen.
func (h *MachineHandler) unlockTV(w http.ResponseWriter, r *http.Request) {
	m, ok := h.tvMachine(w, r)
	if !ok {
		return
	}
	now := h.now()
	h.tvStore.unlock(m.ID, now)
	h.sessionLog.finish(m.ID, "", now)
	h.sweepLockImages(now)
	writeJSON(w, http.StatusOK, h.tvStore.get(m.ID, now))
}

// codeUnlockTV handles POST /machines/{id}/tv/code-unlock — the TV reporting
// that a parent typed the code on its remote. Device token only: the
// dashboard has UNLOCK. Goes idle (an override if it's bedtime), notes when,
// and closes the logged session, so the dashboard and TV agree.
func (h *MachineHandler) codeUnlockTV(w http.ResponseWriter, r *http.Request) {
	m, ok := h.tvMachine(w, r)
	if !ok || !h.deviceAuthed(w, r, m) {
		return
	}
	now := h.now()
	h.tvSeen.mark(m.ID, now)
	h.tvStore.codeUnlock(m.ID, now)
	h.sessionLog.finish(m.ID, "", now)
	writeJSON(w, http.StatusOK, h.tvStore.get(m.ID, now))
}

// setTVBedtime handles PUT /machines/{id}/tv/bedtime {"start":"18:30","end":"05:30","enabled":true}.
// tvBlockBody decodes a block, writing 400 on bad JSON.
func tvBlockBody(w http.ResponseWriter, r *http.Request) (tvBlock, bool) {
	var b tvBlock
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return b, false
	}
	return b, true
}

// writeBlockErr maps a store error to 404 (unknown block) or 400 (invalid).
func writeBlockErr(w http.ResponseWriter, err error) {
	if errors.Is(err, errBlockNotFound) {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeError(w, http.StatusBadRequest, "invalid block: "+err.Error())
}

// addTVBlock: POST /machines/{id}/tv/blocks → 201 with the new block.
func (h *MachineHandler) addTVBlock(w http.ResponseWriter, r *http.Request) {
	m, ok := h.tvMachine(w, r)
	if !ok {
		return
	}
	b, ok := tvBlockBody(w, r)
	if !ok {
		return
	}
	saved, err := h.tvStore.addBlock(m.ID, b, h.now())
	if err != nil {
		writeBlockErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, saved)
}

// updateTVBlock: PUT /machines/{id}/tv/blocks/{bid} → 200 with the TV's state.
func (h *MachineHandler) updateTVBlock(w http.ResponseWriter, r *http.Request) {
	m, ok := h.tvMachine(w, r)
	if !ok {
		return
	}
	b, ok := tvBlockBody(w, r)
	if !ok {
		return
	}
	now := h.now()
	if err := h.tvStore.updateBlock(m.ID, r.PathValue("bid"), b, now); err != nil {
		writeBlockErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h.tvStore.get(m.ID, now))
}

// deleteTVBlock: DELETE /machines/{id}/tv/blocks/{bid} → 200 with the TV's state.
func (h *MachineHandler) deleteTVBlock(w http.ResponseWriter, r *http.Request) {
	m, ok := h.tvMachine(w, r)
	if !ok {
		return
	}
	now := h.now()
	if err := h.tvStore.deleteBlock(m.ID, r.PathValue("bid"), now); err != nil {
		writeBlockErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h.tvStore.get(m.ID, now))
}
