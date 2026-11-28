package handlers

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"
)

// sessionLogRetention is how long screentime session history is kept.
// Long enough that the dashboard's date search finds real history; at a
// few sessions a day it's still only a few hundred KB.
const sessionLogRetention = 365 * 24 * time.Hour

// sessionEntry is one screentime session — one START TIMER through the API.
// Separate from screentimeStatus: that holds only the *current* timer and is
// deleted on stop; this is *history* and outlives it.
type sessionEntry struct {
	Machine     string     `json:"machine"`
	User        string     `json:"user"`
	Action      string     `json:"action"`
	PlannedSecs int        `json:"planned_secs"`
	StartedAt   time.Time  `json:"started_at"`
	EndedAt     *time.Time `json:"ended_at,omitempty"` // nil while running
	Outcome     string     `json:"outcome"`            // running | completed | stopped
	// ActualSecs is derived on read (never stored) — how long it actually
	// ran, or has run so far for a running session.
	ActualSecs int `json:"actual_secs"`
}

// resolve marks an overdue running entry completed at its planned end, so the
// log is right even if no dashboard was polling when the timer ran out.
func (e *sessionEntry) resolve(now time.Time) {
	if e.Outcome != "running" {
		return
	}
	end := e.StartedAt.Add(time.Duration(e.PlannedSecs) * time.Second)
	if !now.Before(end) {
		e.Outcome, e.EndedAt = "completed", &end
	}
}

// sessionLog is a thread-safe, file-persisted list of sessions, oldest first.
type sessionLog struct {
	mu      sync.Mutex
	entries []sessionEntry
	path    string // "" = in-memory only (tests)
}

func newSessionLog(path string) *sessionLog {
	l := &sessionLog{path: path}
	l.load()
	return l
}

// start appends a running session and prunes anything past retention.
func (l *sessionLog) start(machine, user, action string, plannedSecs int, at time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, sessionEntry{
		Machine:     machine,
		User:        user,
		Action:      action,
		PlannedSecs: plannedSecs,
		StartedAt:   at,
		Outcome:     "running",
	})
	l.prune(at)
	l.save()
}

// finish ends the most recent running session for (machine, user) as
// "stopped". If it had already run out, it resolves as "completed" instead.
// No-op when nothing is running.
func (l *sessionLog) finish(machine, user string, at time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i := len(l.entries) - 1; i >= 0; i-- {
		e := &l.entries[i]
		if e.Machine != machine || e.User != user || e.Outcome != "running" {
			continue
		}
		e.resolve(at)
		if e.Outcome == "running" {
			end := at
			e.Outcome, e.EndedAt = "stopped", &end
		}
		l.save()
		return
	}
}

// extend adds secs to the planned length of the most recent running session
// for (machine, user) — a TV's ＋time. No-op when nothing is running.
func (l *sessionLog) extend(machine, user string, secs int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i := len(l.entries) - 1; i >= 0; i-- {
		e := &l.entries[i]
		if e.Machine == machine && e.User == user && e.Outcome == "running" {
			e.PlannedSecs += secs
			l.save()
			return
		}
	}
}

// list returns (machine, user)'s sessions that started within [from, to),
// newest first. A zero from or to means unbounded on that side.
func (l *sessionLog) list(machine, user string, from, to, now time.Time) []sessionEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := []sessionEntry{} // never nil — encodes as [] not null
	for i := len(l.entries) - 1; i >= 0; i-- {
		e := &l.entries[i]
		e.resolve(now)
		if e.Machine != machine || e.User != user {
			continue
		}
		if !from.IsZero() && e.StartedAt.Before(from) {
			continue
		}
		if !to.IsZero() && !e.StartedAt.Before(to) {
			continue
		}
		c := *e
		if c.EndedAt != nil {
			c.ActualSecs = int(c.EndedAt.Sub(c.StartedAt).Seconds())
		} else {
			c.ActualSecs = int(now.Sub(c.StartedAt).Seconds())
		}
		out = append(out, c)
	}
	return out
}

// prune drops entries older than retention. Caller holds mu.
func (l *sessionLog) prune(now time.Time) {
	cutoff := now.Add(-sessionLogRetention)
	kept := l.entries[:0]
	for _, e := range l.entries {
		if !e.StartedAt.Before(cutoff) {
			kept = append(kept, e)
		}
	}
	l.entries = kept
}

// save writes atomically (tmp + rename), same as screentimeStore. Caller holds mu.
func (l *sessionLog) save() {
	if l.path == "" {
		return
	}
	b, err := json.MarshalIndent(l.entries, "", "  ")
	if err != nil {
		log.Printf("sessionlog: failed to marshal: %v", err)
		return
	}
	tmp := l.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0644); err != nil {
		log.Printf("sessionlog: failed to write: %v", err)
		return
	}
	if err := os.Rename(tmp, l.path); err != nil {
		log.Printf("sessionlog: failed to rename: %v", err)
	}
}

func (l *sessionLog) load() {
	if l.path == "" {
		return
	}
	b, err := os.ReadFile(l.path)
	if os.IsNotExist(err) {
		return
	}
	if err != nil {
		log.Printf("sessionlog: failed to read: %v", err)
		return
	}
	if err := json.Unmarshal(b, &l.entries); err != nil {
		log.Printf("sessionlog: failed to parse: %v", err)
	}
}

// --- HTTP ---

// requestError carries an HTTP status alongside a message so the shared
// request parser can serve both the JSON and CSV endpoints.
type requestError struct {
	status int
	msg    string
}

// sessionsForRequest parses ?user=&from=&to= (from/to RFC3339, each
// optional) and returns the matching sessions plus the resolved user ID.
// Shared by the JSON and CSV endpoints so they can never disagree.
func (h *MachineHandler) sessionsForRequest(r *http.Request) ([]sessionEntry, string, *requestError) {
	id := r.PathValue("id")
	m, ok := h.store.GetByID(id)
	if !ok {
		return nil, "", &requestError{http.StatusNotFound, "machine not found"}
	}
	su, ok := resolveScreentimeUser(m, r.URL.Query().Get("user"))
	if !ok {
		return nil, "", &requestError{http.StatusBadRequest, fmt.Sprintf("unknown screentime user %q", r.URL.Query().Get("user"))}
	}
	var bounds [2]time.Time
	for i, name := range []string{"from", "to"} {
		v := r.URL.Query().Get(name)
		if v == "" {
			continue
		}
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return nil, "", &requestError{http.StatusBadRequest, name + " must be RFC3339"}
		}
		bounds[i] = t
	}
	return h.sessionLog.list(id, su.ID, bounds[0], bounds[1], time.Now()), su.ID, nil
}

// getSessionLog handles GET /machines/{id}/screentime/log
func (h *MachineHandler) getSessionLog(w http.ResponseWriter, r *http.Request) {
	sessions, _, rerr := h.sessionsForRequest(r)
	if rerr != nil {
		writeError(w, rerr.status, rerr.msg)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": sessions})
}

// csvRow renders one session. Times are UTC ISO-8601 — the server has no
// timezone of its own; spreadsheets convert fine. End is empty while running.
func (e sessionEntry) csvRow() []string {
	end := ""
	if e.EndedAt != nil {
		end = e.EndedAt.UTC().Format(time.RFC3339)
	}
	return []string{
		e.StartedAt.UTC().Format("2006-01-02"),
		e.StartedAt.UTC().Format(time.RFC3339),
		end,
		strconv.Itoa(int(math.Round(float64(e.PlannedSecs) / 60))),
		strconv.Itoa(int(math.Round(float64(e.ActualSecs) / 60))),
		e.Action,
		e.Outcome,
	}
}

// getSessionLogCSV handles GET /machines/{id}/screentime/log.csv — same
// params and filtering as the JSON endpoint, so the download matches what
// the dashboard is showing.
func (h *MachineHandler) getSessionLogCSV(w http.ResponseWriter, r *http.Request) {
	sessions, userID, rerr := h.sessionsForRequest(r)
	if rerr != nil {
		writeError(w, rerr.status, rerr.msg)
		return
	}
	name := "screentime-" + r.PathValue("id") + "-" + userID
	if from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to"); from != "" || to != "" {
		name += "-" + csvDatePart(from) + "_" + csvDatePart(to)
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.csv"`)
	cw := csv.NewWriter(w) // writes straight to the response — any io.Writer works
	cw.Write([]string{"date", "start", "end", "planned_mins", "actual_mins", "action", "outcome"})
	for _, s := range sessions {
		cw.Write(s.csvRow())
	}
	cw.Flush()
}

// csvDatePart turns an (already validated) RFC3339 bound into a filename-safe
// date, or "open" when that side of the window is unbounded.
func csvDatePart(v string) string {
	if v == "" {
		return "open"
	}
	t, _ := time.Parse(time.RFC3339, v)
	return t.Format("2006-01-02")
}
