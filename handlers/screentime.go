package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jonwhittlestone/tools-onoffapi/models"
	"golang.org/x/crypto/ssh"
)

// resolveScreentimeUser maps a `?user=` query value to the OS-level
// credentials it should act as. "" (or a value matching the machine's
// top-level SSHUser) resolves to the machine's own SSH credentials — its
// IsAdmin flag comes from the machine record itself (NOT assumed true; e.g.
// doylestone440's SSHUser "maker" has no sudo there, unlike joseph-laptop's
// "joseph"). Any other value must match one of the machine's registered
// ScreentimeUsers.
func resolveScreentimeUser(m models.Machine, userID string) (models.ScreentimeUser, bool) {
	if userID == "" || userID == m.SSHUser {
		// Machines with no SSH credentials at all still resolve here (empty
		// SSHUser/SSHKeyPath) so the caller's own credential check reports the
		// right "missing SSH credentials" error instead of "unknown user".
		return models.ScreentimeUser{
			ID:                m.SSHUser,
			SSHUser:           m.SSHUser,
			SSHKeyPath:        m.SSHKeyPath,
			IsAdmin:           m.IsAdmin,
			HasAccountLockout: m.HasAccountLockout,
		}, true
	}
	for _, su := range m.ScreentimeUsers {
		if su.ID == userID {
			return su, true
		}
	}
	return models.ScreentimeUser{}, false
}

// screentimeStoreKey namespaces timer state per (machine, OS user) so two
// screentime profiles on the same machine don't collide.
func screentimeStoreKey(machineID string, su models.ScreentimeUser) string {
	return machineID + ":" + su.ID
}

// screentimeStatePath is the /tmp state file screentime-timer.py writes,
// namespaced per OS user so concurrent profiles on one machine don't clobber
// each other's state.
func screentimeStatePath(su models.ScreentimeUser) string {
	return "/tmp/screentime-state-" + su.SSHUser
}

// screentimeStatus holds the server-side record of a running timer.
// Stored when a timer starts; cleared when it stops or expires.
type screentimeStatus struct {
	startedAt time.Time
	totalSecs int
	action    string
}

// screentimeStatusJSON is used solely for file persistence.
type screentimeStatusJSON struct {
	StartedAt time.Time `json:"started_at"`
	TotalSecs int       `json:"total_secs"`
	Action    string    `json:"action"`
}

// remoteStateCache holds the last SSH-read result from /tmp/screentime-state on the target machine.
type remoteStateCache struct {
	checkedAt     time.Time
	remainingSecs int
	running       bool
}

const (
	// liveCheckInterval is how often we SSH-verify an active timer is still running.
	// Detects CLI stops (ssh joseph python3 ~/screentime-timer.py --stop).
	liveCheckInterval = 30 * time.Second
	// liveCheckGrace skips the liveness check for this long after a timer starts.
	// The Python child takes ~200ms to write /tmp/screentime-state after forking;
	// without a grace period the first GET after POST can catch that window and
	// falsely conclude the timer died.
	liveCheckGrace = 10 * time.Second
	// remoteStateTTL is how long we cache an SSH read of /tmp/screentime-state
	// when the API has no recorded timer (e.g. timer started via CLI/SSH).
	remoteStateTTL = 10 * time.Second
)

// screentimeStore is a thread-safe in-memory map of machine ID → active timer.
// State is persisted to stateFile on every write so it survives container restarts.
type screentimeStore struct {
	mu          sync.RWMutex
	timers      map[string]screentimeStatus
	stateFile   string
	checkMu     sync.Mutex
	lastCheck   map[string]time.Time        // last liveness check per machine
	remoteCache map[string]remoteStateCache // last direct SSH read per machine
}

func newScreentimeStore(stateFile string) *screentimeStore {
	s := &screentimeStore{
		timers:      make(map[string]screentimeStatus),
		stateFile:   stateFile,
		lastCheck:   make(map[string]time.Time),
		remoteCache: make(map[string]remoteStateCache),
	}
	s.loadFromFile()
	return s
}

func (s *screentimeStore) set(id string, st screentimeStatus) {
	s.mu.Lock()
	s.timers[id] = st
	s.mu.Unlock()
	s.saveToFile()
}

func (s *screentimeStore) get(id string) (screentimeStatus, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	st, ok := s.timers[id]
	return st, ok
}

func (s *screentimeStore) clear(id string) {
	s.mu.Lock()
	delete(s.timers, id)
	s.mu.Unlock()
	s.saveToFile()
}

// checkAndMark returns true if a liveness check is due, updating the timestamp atomically.
func (s *screentimeStore) checkAndMark(id string) bool {
	s.checkMu.Lock()
	defer s.checkMu.Unlock()
	last, ok := s.lastCheck[id]
	if !ok || time.Since(last) >= liveCheckInterval {
		s.lastCheck[id] = time.Now()
		return true
	}
	return false
}

// getCachedRemote returns (entry, isFresh). Used for SSH-only timers.
func (s *screentimeStore) getCachedRemote(id string) (remoteStateCache, bool) {
	s.checkMu.Lock()
	defer s.checkMu.Unlock()
	e, ok := s.remoteCache[id]
	if !ok {
		return remoteStateCache{}, false
	}
	return e, time.Since(e.checkedAt) < remoteStateTTL
}

func (s *screentimeStore) setCachedRemote(id string, e remoteStateCache) {
	s.checkMu.Lock()
	defer s.checkMu.Unlock()
	s.remoteCache[id] = e
}

func (s *screentimeStore) saveToFile() {
	if s.stateFile == "" {
		return
	}
	s.mu.RLock()
	data := make(map[string]screentimeStatusJSON, len(s.timers))
	for id, st := range s.timers {
		data[id] = screentimeStatusJSON{
			StartedAt: st.startedAt,
			TotalSecs: st.totalSecs,
			Action:    st.action,
		}
	}
	s.mu.RUnlock()

	b, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		log.Printf("screentime: failed to marshal state: %v", err)
		return
	}
	tmp := s.stateFile + ".tmp"
	if err := os.WriteFile(tmp, b, 0644); err != nil {
		log.Printf("screentime: failed to write state file: %v", err)
		return
	}
	if err := os.Rename(tmp, s.stateFile); err != nil {
		log.Printf("screentime: failed to rename state file: %v", err)
	}
}

func (s *screentimeStore) loadFromFile() {
	if s.stateFile == "" {
		return
	}
	b, err := os.ReadFile(s.stateFile)
	if os.IsNotExist(err) {
		return
	}
	if err != nil {
		log.Printf("screentime: failed to read state file: %v", err)
		return
	}
	var data map[string]screentimeStatusJSON
	if err := json.Unmarshal(b, &data); err != nil {
		log.Printf("screentime: failed to parse state file: %v", err)
		return
	}
	now := time.Now()
	for id, j := range data {
		remaining := j.TotalSecs - int(now.Sub(j.StartedAt).Seconds())
		if remaining > 0 {
			s.timers[id] = screentimeStatus{
				startedAt: j.StartedAt,
				totalSecs: j.TotalSecs,
				action:    j.Action,
			}
			log.Printf("screentime: restored timer for %s (%ds remaining)", id, remaining)
		}
	}
}

type screentimeStartRequest struct {
	Duration string `json:"duration"`
	Action   string `json:"action"`
	// LockoutDuration is only meaningful when Action == "account-lock" — how
	// long the account stays locked (passwd -l) before auto-restoring
	// (passwd -u). Defaults to defaultLockoutDuration if empty.
	LockoutDuration string `json:"lockout_duration,omitempty"`
}

// defaultLockoutDuration is applied when action=account-lock and no
// lockout_duration was given in the request.
const defaultLockoutDuration = "2h"

// accountLockTrackedSecs is what getScreentime tracks as "still active" for
// an account-lock timer — countdown seconds plus lockout seconds, not just
// the countdown. The account stays genuinely locked well after the
// countdown itself ends; without this, the API reported active=false (and
// the dashboard disabled STOP TIMER) the instant the countdown hit zero,
// even mid-lockout. See main-homework-hero.md.
func accountLockTrackedSecs(totalSecs, lockoutSecs int) int {
	return totalSecs + lockoutSecs
}

// getScreentime handles GET /machines/{id}/screentime.
// When the API has no recorded timer, it falls back to reading /tmp/screentime-state
// directly from the target machine (10s cache). This shows timers started via CLI/SSH.
// When the API does have a timer, it periodically SSH-verifies it's still alive (every
// 30s, with a 10s grace period after start) to detect CLI stops.
func (h *MachineHandler) getScreentime(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	m, ok := h.store.GetByID(id)
	if !ok {
		writeError(w, http.StatusNotFound, "machine not found")
		return
	}
	su, ok := resolveScreentimeUser(m, r.URL.Query().Get("user"))
	if !ok {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("unknown screentime user %q", r.URL.Query().Get("user")))
		return
	}
	storeKey := screentimeStoreKey(id, su)
	statePath := screentimeStatePath(su)
	ip := effectiveIP(m, h.networkMode.Get())

	st, active := h.screentimeStore.get(storeKey)

	if !active {
		// No API-recorded timer. Try reading the state file on the target machine
		// so timers started via SSH are also visible in the frontend.
		if su.SSHUser == "" || su.SSHKeyPath == "" {
			writeJSON(w, http.StatusOK, map[string]bool{"active": false})
			return
		}
		entry, fresh := h.screentimeStore.getCachedRemote(storeKey)
		if !fresh {
			remaining, running, err := screentimeReadRemoteState(su.SSHUser, su.SSHKeyPath, ip, statePath)
			entry = remoteStateCache{checkedAt: time.Now(), remainingSecs: remaining, running: running}
			if err != nil {
				// SSH failed — can't determine state, assume inactive
				entry.running = false
			}
			h.screentimeStore.setCachedRemote(storeKey, entry)
		}
		if entry.running && entry.remainingSecs > 0 {
			// Adjust for time elapsed since the cache was populated so the
			// client doesn't reset its ticker to a stale value.
			adjusted := entry.remainingSecs - int(time.Since(entry.checkedAt).Seconds())
			if adjusted > 0 {
				writeJSON(w, http.StatusOK, map[string]any{
					"active":         true,
					"remaining_secs": adjusted,
					"remaining":      fmtSecs(adjusted),
					"action":         "lock",
				})
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]bool{"active": false})
		return
	}

	remainingSecs := st.totalSecs - int(time.Since(st.startedAt).Seconds())
	if remainingSecs <= 0 {
		h.screentimeStore.clear(storeKey)
		writeJSON(w, http.StatusOK, map[string]bool{"active": false})
		return
	}

	// Periodically SSH-verify the timer process is still alive.
	// Detects timers stopped via CLI without going through the API.
	// Skip during the grace period after start — the Python child takes ~200ms
	// to write /tmp/screentime-state after forking, so checking too early gives
	// false "not running" results.
	pastGrace := time.Since(st.startedAt) > liveCheckGrace
	if pastGrace && su.SSHUser != "" && su.SSHKeyPath != "" && h.screentimeStore.checkAndMark(storeKey) {
		running, err := screentimeIsRunning(su.SSHUser, su.SSHKeyPath, ip, statePath)
		if err == nil && !running {
			h.screentimeStore.clear(storeKey)
			h.sessionLog.finish(id, su.ID, time.Now()) // stopped via CLI
			writeJSON(w, http.StatusOK, map[string]bool{"active": false})
			return
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"active":         true,
		"remaining_secs": remainingSecs,
		"remaining":      fmtSecs(remainingSecs),
		"action":         st.action,
	})
}

// startScreentime handles POST /machines/{id}/screentime
func (h *MachineHandler) startScreentime(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	m, ok := h.store.GetByID(id)
	if !ok {
		writeError(w, http.StatusNotFound, "machine not found")
		return
	}
	su, ok := resolveScreentimeUser(m, r.URL.Query().Get("user"))
	if !ok {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("unknown screentime user %q", r.URL.Query().Get("user")))
		return
	}
	if su.SSHUser == "" || su.SSHKeyPath == "" {
		writeError(w, http.StatusUnprocessableEntity, "machine has no SSH credentials")
		return
	}

	var req screentimeStartRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Duration == "" {
		writeError(w, http.StatusBadRequest, "duration is required")
		return
	}
	if req.Action == "" {
		req.Action = "lock"
	}
	if req.Action != "lock" && req.Action != "suspend" && req.Action != "poweroff" && req.Action != "account-lock" {
		writeError(w, http.StatusBadRequest, "action must be lock, suspend, poweroff, or account-lock")
		return
	}
	if req.Action == "account-lock" && !su.HasAccountLockout {
		writeError(w, http.StatusUnprocessableEntity, fmt.Sprintf("account-lock is not available for screentime user %q (no passwd -l/-u sudoers grant deployed)", su.ID))
		return
	}

	totalSecs, err := parseDurationSecs(req.Duration)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid duration: %v", err))
		return
	}

	// trackedSecs is what getScreentime uses to decide "active" — for
	// account-lock this must cover the WHOLE lifecycle (countdown +
	// lockout), not just the countdown. Found via live testing: with only
	// the countdown's duration tracked, the API reported active=false the
	// moment the countdown reached zero, even though the account was still
	// genuinely locked for up to lockout_duration afterward — which
	// disabled the dashboard's STOP TIMER button right when it was most
	// needed (cancelling an in-progress lockout).
	trackedSecs := totalSecs
	if req.Action == "account-lock" {
		if req.LockoutDuration == "" {
			req.LockoutDuration = defaultLockoutDuration
		}
		lockoutSecs, err := parseDurationSecs(req.LockoutDuration)
		if err != nil {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid lockout_duration: %v", err))
			return
		}
		trackedSecs = accountLockTrackedSecs(totalSecs, lockoutSecs)
	}

	cmd := buildStartCmd(req.Duration, req.Action, req.LockoutDuration)
	startedAt := time.Now()
	if err := screentimeSSH(su.SSHUser, su.SSHKeyPath, effectiveIP(m, h.networkMode.Get()), cmd); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("command failed: %v", err))
		return
	}

	h.screentimeStore.set(screentimeStoreKey(id, su), screentimeStatus{
		startedAt: startedAt,
		totalSecs: trackedSecs,
		action:    req.Action,
	})
	h.sessionLog.start(id, su.ID, req.Action, trackedSecs, startedAt)

	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "timer started",
		"duration": req.Duration,
		// trackedSecs (countdown + lockout for account-lock), matching what
		// getScreentime will report on the next poll — keeps the dashboard's
		// initial countdown display consistent with what it settles on
		// rather than jumping once the first poll comes back.
		"total_secs": trackedSecs,
		"action":     req.Action,
	})
}

// stopScreentime handles DELETE /machines/{id}/screentime
func (h *MachineHandler) stopScreentime(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	m, ok := h.store.GetByID(id)
	if !ok {
		writeError(w, http.StatusNotFound, "machine not found")
		return
	}
	su, ok := resolveScreentimeUser(m, r.URL.Query().Get("user"))
	if !ok {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("unknown screentime user %q", r.URL.Query().Get("user")))
		return
	}
	if su.SSHUser == "" || su.SSHKeyPath == "" {
		writeError(w, http.StatusUnprocessableEntity, "machine has no SSH credentials")
		return
	}

	cmd := buildStopCmd(su.SSHUser, su.HasAccountLockout)
	if err := screentimeSSH(su.SSHUser, su.SSHKeyPath, effectiveIP(m, h.networkMode.Get()), cmd); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("command failed: %v", err))
		return
	}

	h.screentimeStore.clear(screentimeStoreKey(id, su))
	h.sessionLog.finish(id, su.ID, time.Now())
	writeJSON(w, http.StatusOK, map[string]string{"status": "timer stopped"})
}

// buildStopCmd builds the remote stop command. screentime-timer.py's own
// --stop only works while its process is still alive to receive the
// signal — for HasAccountLockout profiles, also directly clear the durable
// lockout timestamp and restore login as a fallback, since that process
// may already be gone (e.g. the machine rebooted mid-lockout — enforcement
// continues via the independent systemd timer, see main-homework-hero.md,
// with nothing left for a plain --stop to signal). do_stop() always exits
// 0 regardless of whether it found a process, so chaining with `;` rather
// than `&&` doesn't skip this fallback either way — belt and suspenders.
func buildStopCmd(sshUser string, hasAccountLockout bool) string {
	cmd := "python3 ~/screentime-timer.py --stop"
	if hasAccountLockout {
		cmd += fmt.Sprintf(" ; rm -f ~/.screentime-lockout-until ; sudo -n passwd -u %s", sshUser)
	}
	return cmd
}

// --- helpers ---

var durationRe = regexp.MustCompile(`(\d+)([hms])`)

func parseDurationSecs(s string) (int, error) {
	s = strings.TrimSpace(s)
	matches := durationRe.FindAllStringSubmatch(s, -1)
	if len(matches) == 0 {
		n, err := strconv.Atoi(s)
		if err != nil {
			return 0, fmt.Errorf("expected format like 30m, 1h30m, 90s")
		}
		return n, nil
	}
	units := map[string]int{"h": 3600, "m": 60, "s": 1}
	total := 0
	for _, m := range matches {
		n, _ := strconv.Atoi(m[1])
		total += n * units[m[2]]
	}
	return total, nil
}

func fmtSecs(s int) string {
	h := s / 3600
	m := (s % 3600) / 60
	sec := s % 60
	return fmt.Sprintf("%02d:%02d:%02d", h, m, sec)
}

// buildStartCmd builds the remote screentime-timer.py invocation.
// lockoutDuration is only appended when action == "account-lock" — it has
// no meaning for lock/suspend/poweroff and is ignored if given for those.
func buildStartCmd(duration, action, lockoutDuration string) string {
	parts := []string{
		"python3", "~/screentime-timer.py",
		duration,
		"--action", action,
	}
	if action == "account-lock" && lockoutDuration != "" {
		parts = append(parts, "--lockout-duration", lockoutDuration)
	}
	return strings.Join(parts, " ")
}

// screentimeIsRunning checks whether the timer process is still active by testing
// for its state file. Returns (true, nil) if running, (false, nil) if cleanly
// stopped, (false, err) if SSH itself failed (unknown state — don't clear).
func screentimeIsRunning(user, keyPath, ip, statePath string) (bool, error) {
	err := screentimeSSH(user, keyPath, ip, "test -f "+statePath)
	if err == nil {
		return true, nil
	}
	var exitErr *ssh.ExitError
	if errors.As(err, &exitErr) {
		return false, nil // test exited 1 — file gone, timer stopped
	}
	return false, err // SSH failed — unknown state
}

// parseHHMMSS parses "HH:MM:SS" into total seconds. ok is false for anything
// that doesn't split into exactly 3 parts.
func parseHHMMSS(s string) (secs int, ok bool) {
	timeParts := strings.Split(s, ":")
	if len(timeParts) != 3 {
		return 0, false
	}
	h, _ := strconv.Atoi(timeParts[0])
	m, _ := strconv.Atoi(timeParts[1])
	sec, _ := strconv.Atoi(timeParts[2])
	return h*3600 + m*60 + sec, true
}

// parseRemoteState parses raw /tmp/screentime-state-<user> content into
// (remainingSecs, running) — pure function, no SSH, directly testable.
// Recognizes "display HH:MM:SS ..." (countdown) and "LOCKED HH:MM:SS"
// (account-lock lockout window — see main-homework-hero.md); everything
// else (empty, "FADE ...", unrecognized) reports not-running.
func parseRemoteState(raw string) (int, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	parts := strings.Fields(raw)
	if len(parts) < 2 {
		return 0, false
	}
	if parts[0] == "FADE" {
		return 0, false // screen is fading — effectively done
	}
	if parts[0] != "display" && parts[0] != "LOCKED" {
		return 0, false
	}
	remaining, ok := parseHHMMSS(parts[1])
	if !ok {
		return 0, false
	}
	return remaining, remaining > 0
}

// screentimeReadRemoteState SSHes to the target machine, reads
// /tmp/screentime-state-<user>, and parses it via parseRemoteState.
// Returns (remainingSecs, running, err).
func screentimeReadRemoteState(user, keyPath, ip, statePath string) (int, bool, error) {
	out, err := screentimeSSHOutput(user, keyPath, ip, "cat "+statePath+" 2>/dev/null || true")
	if err != nil {
		return 0, false, err
	}
	remaining, running := parseRemoteState(out)
	return remaining, running, nil
}

// screentimeSSHOutput is like screentimeSSH but captures and returns stdout.
func screentimeSSHOutput(user, keyPath, ip, cmd string) (string, error) {
	keyBytes, err := os.ReadFile(keyPath)
	if err != nil {
		return "", fmt.Errorf("could not read SSH key: %w", err)
	}
	signer, err := ssh.ParsePrivateKey(keyBytes)
	if err != nil {
		return "", fmt.Errorf("could not parse SSH key")
	}

	cfg := &ssh.ClientConfig{
		User:            user,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         5 * time.Second,
	}
	client, err := ssh.Dial("tcp", ip+":22", cfg)
	if err != nil {
		return "", fmt.Errorf("SSH dial failed: %w", err)
	}
	defer client.Close()

	sess, err := client.NewSession()
	if err != nil {
		return "", fmt.Errorf("could not open SSH session")
	}
	defer sess.Close()

	out, err := sess.Output(cmd)
	return string(out), err
}

// screentimeSSH opens an SSH connection to ip:22 and runs cmd, discarding output.
func screentimeSSH(user, keyPath, ip, cmd string) error {
	keyBytes, err := os.ReadFile(keyPath)
	if err != nil {
		return fmt.Errorf("could not read SSH key: %w", err)
	}
	signer, err := ssh.ParsePrivateKey(keyBytes)
	if err != nil {
		return fmt.Errorf("could not parse SSH key")
	}

	cfg := &ssh.ClientConfig{
		User:            user,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         5 * time.Second,
	}
	client, err := ssh.Dial("tcp", ip+":22", cfg)
	if err != nil {
		return fmt.Errorf("SSH dial failed: %w", err)
	}
	defer client.Close()

	sess, err := client.NewSession()
	if err != nil {
		return fmt.Errorf("could not open SSH session")
	}
	defer sess.Close()

	return sess.Run(cmd)
}
