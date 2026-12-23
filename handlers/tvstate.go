package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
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

// tvBedtime is the pre-Feature 11 nightly window. It's read from old saved
// state (and migrated to a "Bedtime" block), and still sent to the v0.1 TV app,
// which only knows bedtime for its offline rules.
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

// tvState is the server-side truth for one TV (Feature 8). The TV app only
// ever reads it (polling GET /tv/state) or reports a parent-code unlock.
//
//	idle     → nothing on screen
//	counting → corner countdown; the TV ticks locally between polls
//	locked   → full-screen lock, media paused
//
// Blocks are applied on read: inside an enabled block's window the TV reads
// as locked, unless a parent acted while that window was already running
// (OverrideFrom falls inside it; OverrideUntil = the latest end of those windows).
type tvState struct {
	State           string        `json:"state"`
	EndsAt          *time.Time    `json:"ends_at,omitempty"`    // only while counting
	TotalSecs       int           `json:"total_secs,omitempty"` // the countdown's full length (START + any ＋time)
	Rev             int64         `json:"rev"`                  // bumped by every change; the TV keys code dismissals on it
	Blocks          []tvBlock     `json:"blocks,omitempty"`
	BlocksSeeded    bool          `json:"blocks_seeded,omitempty"`     // seeding (and bedtime migration) happens once
	SchoolRunSeeded bool          `json:"school_run_seeded,omitempty"` // Feature 15's School run block, also once
	Bedtime         *tvBedtime    `json:"bedtime,omitempty"`           // legacy: read once, migrated to a block
	OverrideFrom    *time.Time    `json:"override_from,omitempty"`
	OverrideUntil   *time.Time    `json:"override_until,omitempty"`
	CodeUnlockedAt  *time.Time    `json:"code_unlocked_at,omitempty"` // last unlocked with the parent code on the TV
	LockScreen      *tvLockScreen `json:"lock_screen,omitempty"`      // the session's lock screen (Feature 15); nil = default
	LockedAt        *time.Time    `json:"locked_at,omitempty"`        // when the session's lock began
	ShowFromSecs    int           `json:"show_from_secs,omitempty"`   // Feature 16: the TV shows its box from this many seconds left; 0 = all along
	LeadSkippedAt   *time.Time    `json:"lead_skipped_at,omitempty"`  // a parent acted while a lead-in was showing: it's replaced (Feature 17)
}

// tvView is what a poll returns: the state settled for "now".
type tvView struct {
	State          string        `json:"state"`
	RemainingSecs  int           `json:"remaining_secs,omitempty"`
	TotalSecs      int           `json:"total_secs,omitempty"` // so the TV can fade its box in across the session
	Reason         string        `json:"reason,omitempty"`     // "block" when a scheduled block is what's locking it
	Purpose        string        `json:"purpose,omitempty"`    // that block's purpose, e.g. "Bedtime"
	BlockEnds      *time.Time    `json:"block_ends,omitempty"` // when that block's window ends
	Rev            int64         `json:"rev"`
	Blocks         []tvBlock     `json:"blocks"`
	Bedtime        *tvBedtime    `json:"bedtime,omitempty"` // for the v0.1 app: the Bedtime block
	OverrideUntil  *time.Time    `json:"override_until,omitempty"`
	CodeUnlockedAt *time.Time    `json:"code_unlocked_at,omitempty"`
	LockScreen     *tvLockScreen `json:"lock_screen,omitempty"`     // while counting: what comes next; while locked: what's showing
	LockStartedAt  *time.Time    `json:"lock_started_at,omitempty"` // when the lock began: what a countdown lock counts from
	ShowFromSecs   int           `json:"show_from_secs,omitempty"`  // while counting: hide the box above this many seconds left
}

func (st tvState) view(now time.Time) tvView {
	v := tvView{State: st.State, Rev: st.Rev, Blocks: st.Blocks, CodeUnlockedAt: st.CodeUnlockedAt}
	if v.State == "" {
		v.State = "idle"
	}
	if v.Blocks == nil {
		v.Blocks = []tvBlock{}
	}
	for _, b := range st.Blocks {
		if strings.EqualFold(strings.TrimSpace(b.Purpose), "bedtime") {
			v.Bedtime = &tvBedtime{Start: b.Start, End: b.End, Enabled: b.Enabled}
			break
		}
	}
	if st.OverrideUntil != nil && now.Before(*st.OverrideUntil) {
		v.OverrideUntil = st.OverrideUntil
	}
	if b, from, end, ok := st.lockingBlock(now); ok {
		v.State, v.Reason, v.Purpose, v.BlockEnds = "locked", "block", b.Purpose, &end
		v.LockScreen, v.LockStartedAt = lockScreenOrDefault(b.LockScreen), &from
		return v
	}
	switch v.State {
	case "counting":
		if st.EndsAt != nil {
			v.RemainingSecs = int(st.EndsAt.Sub(now).Seconds())
			v.TotalSecs = st.TotalSecs
			v.ShowFromSecs = st.ShowFromSecs
		}
		v.LockScreen = lockScreenOrDefault(st.LockScreen)
	case "locked":
		v.LockScreen, v.LockStartedAt = lockScreenOrDefault(st.LockScreen), st.LockedAt
	case "idle":
		// Feature 17: counting down to a block, from the end of the block before it.
		if b, from, start, ok := st.leadIn(now); ok {
			v.State, v.Reason, v.Purpose = "counting", "lead", b.Purpose
			v.RemainingSecs, v.TotalSecs = int(start.Sub(now).Seconds()), int(start.Sub(from).Seconds())
			if b.Lead == "last_quarter" {
				v.ShowFromSecs = v.TotalSecs / 4
			}
			v.LockScreen = lockScreenOrDefault(b.LockScreen)
		}
	}
	return v
}

// leadIn is the block being counted down to now (Feature 17), with when its
// lead-in began — the latest end that day of another enabled block's window,
// before it starts, else midnight — and when it starts. A parent action while
// it was showing replaces it. The soonest block wins if two overlap.
func (st tvState) leadIn(now time.Time) (tvBlock, time.Time, time.Time, bool) {
	t := now.In(tvLocation)
	midnight := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, tvLocation)
	var found tvBlock
	var foundFrom, foundStart time.Time
	ok := false
	for _, b := range st.Blocks {
		if !b.hasLead() {
			continue
		}
		start, _, runs := b.windowOn(midnight)
		if !runs || !now.Before(start) {
			continue
		}
		from := midnight
		for _, o := range st.Blocks {
			if o.ID == b.ID {
				continue
			}
			for _, day := range []time.Time{midnight.AddDate(0, 0, -1), midnight} {
				if _, to, on := o.windowOn(day); on && to.After(from) && !to.After(start) {
					from = to
				}
			}
		}
		if now.Before(from) {
			continue
		}
		if st.LeadSkippedAt != nil && !st.LeadSkippedAt.Before(from) && st.LeadSkippedAt.Before(start) {
			continue
		}
		if !ok || start.Before(foundStart) {
			found, foundFrom, foundStart, ok = b, from, start, true
		}
	}
	return found, foundFrom, foundStart, ok
}

// lockingBlock is the enabled block locking the TV now (the one ending latest),
// skipping windows a parent overrode while they were running, with its window.
func (st tvState) lockingBlock(now time.Time) (tvBlock, time.Time, time.Time, bool) {
	var found tvBlock
	var start, latest time.Time
	ok := false
	for _, b := range st.Blocks {
		from, to, active := b.activeWindow(now)
		if !active {
			continue
		}
		if st.OverrideFrom != nil && st.OverrideUntil != nil && now.Before(*st.OverrideUntil) && !from.After(*st.OverrideFrom) {
			continue // a parent acted during this window
		}
		if !ok || to.After(latest) {
			found, start, latest, ok = b, from, to, true
		}
	}
	return found, start, latest, ok
}

// activeEnds is the latest end of the enabled windows running now, if any.
func (st tvState) activeEnds(now time.Time) (time.Time, bool) {
	var latest time.Time
	ok := false
	for _, b := range st.Blocks {
		if _, to, active := b.activeWindow(now); active && (!ok || to.After(latest)) {
			latest, ok = to, true
		}
	}
	return latest, ok
}

// seed runs once per TV: a saved bedtime becomes an every-day "Bedtime" block,
// a disabled Midday 11:00 → 14:00 block is added, and an old-style bedtime
// override becomes one that covers whatever is running now. Reports whether
// anything changed.
func (st *tvState) seed(now time.Time) bool {
	changed := st.seedBlocks(now)
	if !st.SchoolRunSeeded {
		st.Blocks = append(st.Blocks, schoolRunBlock())
		st.SchoolRunSeeded, changed = true, true
	}
	return changed
}

// schoolRunBlock is COUNT-US-DOWN's weekday 07:45 run as a block (Feature 15).
// Seeded disabled: COUNT-US-DOWN keeps the school run until the cut-over.
func schoolRunBlock() tvBlock {
	return tvBlock{ID: "school-run", Purpose: "School run", Start: "07:45", End: "08:15",
		Days:       []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday},
		LockScreen: &tvLockScreen{Kind: "countdown", Purpose: "Let's leave for school", Minutes: 30, Audio: true}}
}

// seedBlocks is the Feature 11 seeding and bedtime migration.
func (st *tvState) seedBlocks(now time.Time) bool {
	if st.BlocksSeeded {
		return false
	}
	old := st.OverrideUntil
	if st.Bedtime != nil {
		st.Blocks = append(st.Blocks, tvBlock{ID: "bedtime", Purpose: "Bedtime", Start: st.Bedtime.Start, End: st.Bedtime.End,
			Days: append([]time.Weekday(nil), allWeek...), Enabled: st.Bedtime.Enabled})
		st.Bedtime = nil
	}
	st.Blocks = append(st.Blocks, tvBlock{ID: "midday", Purpose: "Midday", Start: "11:00", End: "14:00",
		Days: append([]time.Weekday(nil), allWeek...), Enabled: false})
	if st.OverrideFrom == nil {
		// An old-style override only matters if a block is running now.
		st.OverrideUntil = nil
		if until, ok := st.activeEnds(now); ok && old != nil && now.Before(*old) {
			from := now
			st.OverrideFrom, st.OverrideUntil = &from, &until
		}
	}
	st.BlocksSeeded = true
	return true
}

func newBlockID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

var errBlockNotFound = errors.New("block not found")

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
// a block — pauses the blocks running now until the latest of their ends (the
// morning unlock, or a countdown allowed in the evening). Caller holds mu.
func (s *tvStore) change(id string, now time.Time, f func(st *tvState)) {
	st := s.settle(id, now)
	if _, _, _, showing := st.leadIn(now); showing && (st.State == "idle" || st.State == "") {
		skipped := now
		st.LeadSkippedAt = &skipped // a timer, ＋time or Stop replaces the lead-in that's showing
	}
	f(&st)
	st.Rev++
	if until, ok := st.activeEnds(now); ok && st.State != "locked" {
		from := now
		st.OverrideFrom, st.OverrideUntil = &from, &until
	}
	s.states[id] = st
	s.save()
}

// start begins (or replaces) a countdown of d.
func (s *tvStore) start(id string, d time.Duration, now time.Time) {
	s.startWith(id, d, tvLockScreen{}, "", now)
}

// startWith is start with the lock screen to show when it runs out (Feature 15),
// and whether the TV shows its box all along or only for the last quarter (Feature 16).
func (s *tvStore) startWith(id string, d time.Duration, ls tvLockScreen, show string, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.change(id, now, func(st *tvState) {
		end := now.Add(d)
		st.State, st.EndsAt, st.CodeUnlockedAt = "counting", &end, nil
		st.TotalSecs = int(d.Seconds())
		st.LockScreen, st.LockedAt = ls.normal().orNil(), nil
		st.ShowFromSecs = 0
		if show == "last_quarter" {
			st.ShowFromSecs = st.TotalSecs / 4 // fixed at start: ＋time doesn't move it
		}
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
		} else {
			st.ShowFromSecs = 0 // a fresh countdown is shown all along
		}
		st.State, st.EndsAt, st.CodeUnlockedAt, st.TotalSecs = "counting", &end, nil, total
		st.LockedAt = nil // the session's lock screen carries over
	})
}

// lock locks the TV now, cancelling any countdown. (No dashboard button since
// a 1 s timer does the same; kept for scripts.)
func (s *tvStore) lock(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.change(id, now, func(st *tvState) {
		at := now
		st.State, st.EndsAt, st.CodeUnlockedAt = "locked", nil, nil
		st.LockScreen, st.LockedAt = nil, &at // LOCK NOW is the default lock
		st.ShowFromSecs = 0
	})
}

// unlock clears everything (STOP TIMER / UNLOCK). During bedtime it's the
// morning override: the TV stays usable until bedtime next starts.
func (s *tvStore) unlock(id string, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.change(id, now, func(st *tvState) {
		st.State, st.EndsAt, st.CodeUnlockedAt = "idle", nil, nil
		st.LockScreen, st.LockedAt = nil, nil
		st.ShowFromSecs = 0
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
		st.LockScreen, st.LockedAt = nil, nil
		st.ShowFromSecs = 0
	})
}

// editBlocks applies a change to the TV's blocks. Saving re-arms blocks now
// (clears any override), so a parent can put bedtime back on tonight from the
// card (the Commit 44 finding). Caller must not hold mu.
func (s *tvStore) editBlocks(id string, now time.Time, f func(st *tvState) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.settle(id, now)
	if err := f(&st); err != nil {
		return err
	}
	st.OverrideFrom, st.OverrideUntil = nil, nil
	st.Rev++
	s.states[id] = st
	s.save()
	return nil
}

// addBlock validates b, gives it a new id and appends it.
func (s *tvStore) addBlock(id string, b tvBlock, now time.Time) (tvBlock, error) {
	if err := b.validate(); err != nil {
		return tvBlock{}, err
	}
	b.ID = newBlockID()
	b.LockScreen = lockScreenOrDefault(b.LockScreen)
	err := s.editBlocks(id, now, func(st *tvState) error {
		st.Blocks = append(st.Blocks, b)
		return nil
	})
	return b, err
}

// updateBlock replaces block bid (keeping its id).
func (s *tvStore) updateBlock(id, bid string, b tvBlock, now time.Time) error {
	if err := b.validate(); err != nil {
		return err
	}
	b.ID = bid
	b.LockScreen = lockScreenOrDefault(b.LockScreen)
	return s.editBlocks(id, now, func(st *tvState) error {
		for i := range st.Blocks {
			if st.Blocks[i].ID == bid {
				st.Blocks[i] = b
				return nil
			}
		}
		return errBlockNotFound
	})
}

// deleteBlock removes block bid.
func (s *tvStore) deleteBlock(id, bid string, now time.Time) error {
	return s.editBlocks(id, now, func(st *tvState) error {
		for i := range st.Blocks {
			if st.Blocks[i].ID == bid {
				st.Blocks = append(st.Blocks[:i], st.Blocks[i+1:]...)
				return nil
			}
		}
		return errBlockNotFound
	})
}

// get returns the TV's state settled for now (an expired countdown is
// rewritten to locked and saved, so restarts and other readers agree).
func (s *tvStore) get(id string, now time.Time) tvView {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settle(id, now).view(now)
}

// settle seeds a TV's blocks the first time it's read and applies the lazy
// counting→locked transition, then locked→idle for a countdown that unlocks
// at zero (Feature 23). Caller holds mu.
func (s *tvStore) settle(id string, now time.Time) tvState {
	st := s.states[id]
	changed := st.seed(now)
	if st.State == "counting" && st.EndsAt != nil && !now.Before(*st.EndsAt) {
		at := *st.EndsAt
		st.State, st.EndsAt, st.LockedAt = "locked", nil, &at
		changed = true
	}
	// Feature 23: a countdown lock that unlocks at zero.
	if ls := st.LockScreen; st.State == "locked" && ls != nil && ls.Then == "unlock" && st.LockedAt != nil &&
		!now.Before(st.LockedAt.Add(time.Duration(ls.Minutes)*time.Minute)) {
		st.State, st.LockScreen, st.LockedAt = "idle", nil, nil
		changed = true
	}
	if changed {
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
