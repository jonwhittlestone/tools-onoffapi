package handlers

import (
	"encoding/json"
	"log"
	"os"
	"sync"
	"time"
)

// tvState is the server-side truth for one TV (Feature 8). The TV app only
// ever reads it (polling GET /tv/state); the dashboard is the only writer.
//
//	idle     → nothing on screen
//	counting → corner countdown; the TV ticks locally between polls
//	locked   → full-screen lock, media paused
type tvState struct {
	State  string     `json:"state"`
	EndsAt *time.Time `json:"ends_at,omitempty"` // only while counting
}

// tvView is what a poll returns: the state settled for "now".
type tvView struct {
	State         string `json:"state"`
	RemainingSecs int    `json:"remaining_secs,omitempty"`
}

func (st tvState) view(now time.Time) tvView {
	if st.State == "" {
		return tvView{State: "idle"}
	}
	v := tvView{State: st.State}
	if st.State == "counting" && st.EndsAt != nil {
		v.RemainingSecs = int(st.EndsAt.Sub(now).Seconds())
	}
	return v
}

// tvStore is a thread-safe, file-persisted map of TV id → state.
// No background goroutine: get() settles an expired countdown to locked.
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

// start begins (or replaces) a countdown of d.
func (s *tvStore) start(id string, d time.Duration, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	end := now.Add(d)
	s.states[id] = tvState{State: "counting", EndsAt: &end}
	s.save()
}

// add extends a running countdown by d. On a locked or idle TV it starts a
// fresh countdown of d — the lock screen's "a parent can add more time".
func (s *tvStore) add(id string, d time.Duration, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.settle(id, now)
	end := now.Add(d)
	if st.State == "counting" {
		end = st.EndsAt.Add(d)
	}
	s.states[id] = tvState{State: "counting", EndsAt: &end}
	s.save()
}

// lock locks the TV now (LOCK NOW), cancelling any countdown.
func (s *tvStore) lock(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.states[id] = tvState{State: "locked"}
	s.save()
}

// unlock clears everything: nothing on screen.
func (s *tvStore) unlock(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.states[id] = tvState{State: "idle"}
	s.save()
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
		st = tvState{State: "locked"}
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
