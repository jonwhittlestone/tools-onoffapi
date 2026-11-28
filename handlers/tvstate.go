package handlers

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"sync"
	"time"
	_ "time/tzdata" // bedtime is London time; the container is UTC and may have no zoneinfo
)

// tvLocation is where bedtime hours are read: GMT in winter, BST in summer.
var tvLocation = func() *time.Location {
	loc, err := time.LoadLocation("Europe/London")
	if err != nil {
		panic(err) // embedded by time/tzdata, so this can't happen
	}
	return loc
}()

// tvBedtime is a nightly window in London time, e.g. 18:30 → 05:30. May span midnight.
type tvBedtime struct {
	Start   string `json:"start"` // "HH:MM"
	End     string `json:"end"`   // "HH:MM"
	Enabled bool   `json:"enabled"`
}

func parseHHMM(s string) (int, error) {
	t, err := time.Parse("15:04", s)
	if err != nil || len(s) != 5 {
		return 0, fmt.Errorf("%q is not HH:MM", s)
	}
	return t.Hour()*60 + t.Minute(), nil
}

func (b tvBedtime) validate() error {
	start, err := parseHHMM(b.Start)
	if err != nil {
		return fmt.Errorf("start: %w", err)
	}
	end, err := parseHHMM(b.End)
	if err != nil {
		return fmt.Errorf("end: %w", err)
	}
	if start == end {
		return fmt.Errorf("start and end are the same")
	}
	return nil
}

// contains reports whether now (any zone) falls inside the window in London time.
func (b tvBedtime) contains(now time.Time) bool {
	if !b.Enabled {
		return false
	}
	start, err1 := parseHHMM(b.Start)
	end, err2 := parseHHMM(b.End)
	if err1 != nil || err2 != nil {
		return false
	}
	t := now.In(tvLocation)
	m := t.Hour()*60 + t.Minute()
	if start < end {
		return m >= start && m < end
	}
	return m >= start || m < end // spans midnight
}

// nextStart is the next moment the window begins, strictly after now.
func (b tvBedtime) nextStart(now time.Time) time.Time {
	start, _ := parseHHMM(b.Start)
	t := now.In(tvLocation)
	c := time.Date(t.Year(), t.Month(), t.Day(), start/60, start%60, 0, 0, tvLocation)
	if !c.After(now) {
		c = c.AddDate(0, 0, 1)
	}
	return c
}

// tvState is the server-side truth for one TV (Feature 8). The TV app only
// ever reads it (polling GET /tv/state) or reports a parent-code unlock.
//
//	idle     → nothing on screen
//	counting → corner countdown; the TV ticks locally between polls
//	locked   → full-screen lock, media paused
//
// Bedtime is applied on read: inside the window the TV reads as locked,
// unless a parent acted during it (OverrideUntil = the next bedtime start).
type tvState struct {
	State          string     `json:"state"`
	EndsAt         *time.Time `json:"ends_at,omitempty"`    // only while counting
	TotalSecs      int        `json:"total_secs,omitempty"` // the countdown's full length (START + any ＋time)
	Rev            int64      `json:"rev"`                  // bumped by every change; the TV keys code dismissals on it
	Bedtime        *tvBedtime `json:"bedtime,omitempty"`
	OverrideUntil  *time.Time `json:"override_until,omitempty"`
	CodeUnlockedAt *time.Time `json:"code_unlocked_at,omitempty"` // last unlocked with the parent code on the TV
}

// tvView is what a poll returns: the state settled for "now".
type tvView struct {
	State          string     `json:"state"`
	RemainingSecs  int        `json:"remaining_secs,omitempty"`
	TotalSecs      int        `json:"total_secs,omitempty"` // so the TV can fade its box in across the session
	Reason         string     `json:"reason,omitempty"`     // "bedtime" when bedtime is what's locking it
	Rev            int64      `json:"rev"`
	Bedtime        *tvBedtime `json:"bedtime,omitempty"`
	OverrideUntil  *time.Time `json:"override_until,omitempty"`
	CodeUnlockedAt *time.Time `json:"code_unlocked_at,omitempty"`
}

func (st tvState) view(now time.Time) tvView {
	v := tvView{State: st.State, Rev: st.Rev, Bedtime: st.Bedtime, CodeUnlockedAt: st.CodeUnlockedAt}
	if v.State == "" {
		v.State = "idle"
	}
	if st.OverrideUntil != nil && now.Before(*st.OverrideUntil) {
		v.OverrideUntil = st.OverrideUntil
	}
	if st.Bedtime != nil && st.Bedtime.contains(now) && v.OverrideUntil == nil {
		v.State, v.Reason = "locked", "bedtime"
		return v
	}
	if v.State == "counting" && st.EndsAt != nil {
		v.RemainingSecs = int(st.EndsAt.Sub(now).Seconds())
		v.TotalSecs = st.TotalSecs
	}
	return v
}

// tvStore is a thread-safe, file-persisted map of TV id → state.
// No background goroutine: get() settles an expired countdown to locked,
// and bedtime is worked out from the clock on every read.
type tvStore struct {
	mu     sync.Mutex
	states map[string]tvState
	path   string // "" = in-memory only (tests)
}

func newTVStore(path string) *tvStore {
	s := &tvStore{states: make(map[string]tvState), path: path}
	s.load()
	return s
}

// change applies a dashboard/TV action: bumps rev, and — if it happens during
// bedtime — makes it an override until bedtime next starts (the morning
// unlock, or a countdown allowed in the evening). Caller holds mu.
func (s *tvStore) change(id string, now time.Time, f func(st *tvState)) {
	st := s.settle(id, now)
	f(&st)
	st.Rev++
	if st.Bedtime != nil && st.Bedtime.contains(now) && st.State != "locked" {
		until := st.Bedtime.nextStart(now)
		st.OverrideUntil = &until
	}
	s.states[id] = st
	s.save()
}

// start begins (or replaces) a countdown of d.
func (s *tvStore) start(id string, d time.Duration, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.change(id, now, func(st *tvState) {
		end := now.Add(d)
		st.State, st.EndsAt, st.CodeUnlockedAt = "counting", &end, nil
		st.TotalSecs = int(d.Seconds())
	})
}

// add extends a running countdown by d. On a locked or idle TV it starts a
// fresh countdown of d — the lock screen's "a parent can add more time".
func (s *tvStore) add(id string, d time.Duration, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.change(id, now, func(st *tvState) {
		end, total := now.Add(d), int(d.Seconds())
		if st.State == "counting" && st.EndsAt != nil {
			end, total = st.EndsAt.Add(d), st.TotalSecs+int(d.Seconds())
		}
		st.State, st.EndsAt, st.CodeUnlockedAt, st.TotalSecs = "counting", &end, nil, total
	})
}

// lock locks the TV now, cancelling any countdown. (No dashboard button since
// a 1 s timer does the same; kept for scripts.)
func (s *tvStore) lock(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.change(id, now, func(st *tvState) {
		st.State, st.EndsAt, st.CodeUnlockedAt = "locked", nil, nil
	})
}

// unlock clears everything (STOP TIMER / UNLOCK). During bedtime it's the
// morning override: the TV stays usable until bedtime next starts.
func (s *tvStore) unlock(id string, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.change(id, now, func(st *tvState) {
		st.State, st.EndsAt, st.CodeUnlockedAt = "idle", nil, nil
	})
}

// codeUnlock records that a parent typed the code on the TV's remote: the
// same as UNLOCK, plus a note the dashboard can show.
func (s *tvStore) codeUnlock(id string, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.change(id, now, func(st *tvState) {
		at := now
		st.State, st.EndsAt, st.CodeUnlockedAt = "idle", nil, &at
	})
}

// setBedtime saves the TV's nightly window (validated HH:MM, London time).
func (s *tvStore) setBedtime(id string, b tvBedtime, now time.Time) error {
	if err := b.validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.settle(id, now)
	st.Bedtime = &b
	st.OverrideUntil = nil // saving bedtime applies it now: re-arms it after an evening unlock
	st.Rev++
	s.states[id] = st
	s.save()
	return nil
}

// get returns the TV's state settled for now (an expired countdown is
// rewritten to locked and saved, so restarts and other readers agree).
func (s *tvStore) get(id string, now time.Time) tvView {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settle(id, now).view(now)
}

// settle applies the lazy counting→locked transition. Caller holds mu.
func (s *tvStore) settle(id string, now time.Time) tvState {
	st := s.states[id]
	if st.State == "counting" && st.EndsAt != nil && !now.Before(*st.EndsAt) {
		st.State, st.EndsAt = "locked", nil
		s.states[id] = st
		s.save()
	}
	return st
}

// save writes atomically (tmp + rename), like the other stores. Caller holds mu.
func (s *tvStore) save() {
	if s.path == "" {
		return
	}
	b, err := json.MarshalIndent(s.states, "", "  ")
	if err != nil {
		log.Printf("tvstate: failed to marshal: %v", err)
		return
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0644); err != nil {
		log.Printf("tvstate: failed to write: %v", err)
		return
	}
	if err := os.Rename(tmp, s.path); err != nil {
		log.Printf("tvstate: failed to rename: %v", err)
	}
}

func (s *tvStore) load() {
	if s.path == "" {
		return
	}
	b, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return
	}
	if err != nil {
		log.Printf("tvstate: failed to read: %v", err)
		return
	}
	if err := json.Unmarshal(b, &s.states); err != nil {
		log.Printf("tvstate: failed to parse: %v", err)
	}
}
