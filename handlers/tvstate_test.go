package handlers

import (
	"path/filepath"
	"testing"
	"time"
)

// t0 is shared with sessionlog_test.go (2026-11-28 16:00 UTC).

const tv = "front-room-tv"

func TestTVStore_UnknownTVIsIdle(t *testing.T) {
	s := newTVStore("")
	if got := s.get(tv, t0); got.State != "idle" || got.RemainingSecs != 0 {
		t.Errorf("want idle, got %+v", got)
	}
}

func TestTVStore_StartCounts(t *testing.T) {
	s := newTVStore("")
	s.start(tv, time.Hour, t0)

	got := s.get(tv, t0.Add(10*time.Minute))
	if got.State != "counting" || got.RemainingSecs != 50*60 {
		t.Errorf("want counting with 3000s left, got %+v", got)
	}
}

func TestTVStore_ExpiredCountdownReadsAsLocked(t *testing.T) {
	s := newTVStore("")
	s.start(tv, 30*time.Minute, t0)

	got := s.get(tv, t0.Add(31*time.Minute))
	if got.State != "locked" || got.RemainingSecs != 0 {
		t.Fatalf("want locked after the countdown ends, got %+v", got)
	}
}

func TestTVStore_AddExtendsRunningCountdown(t *testing.T) {
	s := newTVStore("")
	s.start(tv, 30*time.Minute, t0)
	s.add(tv, 15*time.Minute, t0.Add(10*time.Minute))

	got := s.get(tv, t0.Add(10*time.Minute))
	if got.State != "counting" || got.RemainingSecs != 35*60 {
		t.Errorf("want 35m left (20m + 15m), got %+v", got)
	}
}

// The lock screen says "a parent can add more time" — so ＋time on a locked
// (or idle) TV starts a fresh countdown of that length.
func TestTVStore_AddWhileLockedStartsFreshCountdown(t *testing.T) {
	s := newTVStore("")
	s.start(tv, 30*time.Minute, t0)
	later := t0.Add(time.Hour) // long expired → locked
	s.add(tv, 15*time.Minute, later)

	got := s.get(tv, later)
	if got.State != "counting" || got.RemainingSecs != 15*60 {
		t.Errorf("want fresh 15m countdown, got %+v", got)
	}
}

func TestTVStore_LockNow(t *testing.T) {
	s := newTVStore("")
	s.start(tv, time.Hour, t0)
	s.lock(tv)

	if got := s.get(tv, t0.Add(time.Minute)); got.State != "locked" {
		t.Errorf("want locked, got %+v", got)
	}
}

func TestTVStore_UnlockGoesIdle(t *testing.T) {
	s := newTVStore("")
	s.lock(tv)
	s.unlock(tv, t0)

	if got := s.get(tv, t0); got.State != "idle" {
		t.Errorf("want idle, got %+v", got)
	}
}

func TestTVStore_StartReplacesExistingCountdown(t *testing.T) {
	s := newTVStore("")
	s.start(tv, time.Hour, t0)
	s.start(tv, 10*time.Minute, t0.Add(5*time.Minute))

	if got := s.get(tv, t0.Add(5*time.Minute)); got.RemainingSecs != 10*60 {
		t.Errorf("want the new 10m countdown, got %+v", got)
	}
}

func TestTVStore_TVsAreIndependent(t *testing.T) {
	s := newTVStore("")
	s.start(tv, time.Hour, t0)
	s.lock("living-room-tv")

	if got := s.get(tv, t0); got.State != "counting" {
		t.Errorf("front room: want counting, got %+v", got)
	}
	if got := s.get("living-room-tv", t0); got.State != "locked" {
		t.Errorf("living room: want locked, got %+v", got)
	}
}

// A countdown must survive a container restart — and if it expired while the
// server was down, it comes back locked, not counting.
func TestTVStore_PersistsAcrossReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tv-state.json")
	s := newTVStore(path)
	s.start(tv, 30*time.Minute, t0)

	reloaded := newTVStore(path)
	if got := reloaded.get(tv, t0.Add(10*time.Minute)); got.State != "counting" || got.RemainingSecs != 20*60 {
		t.Errorf("want counting with 20m left after reload, got %+v", got)
	}
	if got := reloaded.get(tv, t0.Add(time.Hour)); got.State != "locked" {
		t.Errorf("want locked once expired after reload, got %+v", got)
	}
}

// total_secs is the timer's full length, so the TV can fade its box in
// across the session (Jon: hardly noticeable at first, full by 5:00 left).
func TestTVStore_TotalSecsFollowsStartAndAdd(t *testing.T) {
	s := newTVStore("")
	s.start(tv, 30*time.Minute, t0)
	if got := s.get(tv, t0.Add(time.Minute)); got.TotalSecs != 30*60 {
		t.Errorf("after START 30m: want total 1800, got %+v", got)
	}
	s.add(tv, 15*time.Minute, t0.Add(time.Minute))
	if got := s.get(tv, t0.Add(time.Minute)); got.TotalSecs != 45*60 {
		t.Errorf("after ＋15m while counting: want total 2700, got %+v", got)
	}
	s.add(tv, 10*time.Minute, t0.Add(2*time.Hour)) // long expired → locked → fresh countdown
	if got := s.get(tv, t0.Add(2*time.Hour)); got.TotalSecs != 10*60 {
		t.Errorf("＋10m on a locked TV: want a fresh total of 600, got %+v", got)
	}
}

func TestTVStore_NoTotalWhenNotCounting(t *testing.T) {
	s := newTVStore("")
	s.start(tv, time.Minute, t0)
	s.unlock(tv, t0)
	if got := s.get(tv, t0); got.TotalSecs != 0 {
		t.Errorf("idle: want no total, got %+v", got)
	}
}
