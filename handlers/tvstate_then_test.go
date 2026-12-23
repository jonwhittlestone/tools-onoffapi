package handlers

import (
	"testing"
	"time"
)

// Feature 23: a timer's countdown lock with then "unlock" goes idle when the
// countdown reaches zero; without it, it stays locked, as before.

func unlockAtEnd(then string) tvLockScreen {
	return tvLockScreen{Kind: "countdown", Purpose: "Shoes on", Minutes: 10, Then: then}
}

func TestThen_UnlocksWhenTheCountdownEnds(t *testing.T) {
	s := newTVStore("")
	t0 := london(2026, 12, 23, 10, 0)
	s.startWith(tv, time.Minute, unlockAtEnd("unlock"), "", t0)
	locked := t0.Add(time.Minute)
	if v := s.get(tv, locked.Add(9*time.Minute+59*time.Second)); v.State != "locked" || v.LockScreen.Then != "unlock" {
		t.Fatalf("1 s before zero: want locked with then unlock, got %s %+v", v.State, v.LockScreen)
	}
	v := s.get(tv, locked.Add(10*time.Minute))
	if v.State != "idle" || v.LockScreen != nil || v.LockStartedAt != nil {
		t.Errorf("at zero: want idle with no lock screen, got %s %+v %v", v.State, v.LockScreen, v.LockStartedAt)
	}
	if v := s.get(tv, locked.Add(time.Hour)); v.State != "idle" {
		t.Errorf("an hour later: want still idle, got %s", v.State)
	}
}

func TestThen_StaysLockedByDefault(t *testing.T) {
	for _, then := range []string{"", "lock"} {
		s := newTVStore("")
		t0 := london(2026, 12, 23, 10, 0)
		s.startWith(tv, time.Minute, unlockAtEnd(then), "", t0)
		if v := s.get(tv, t0.Add(2*time.Hour)); v.State != "locked" {
			t.Errorf("then %q, 2 h on: want locked, got %s", then, v.State)
		}
	}
}

// Nobody read the state while it counted, locked and counted down again:
// the first read, long after, still finds the TV unlocked.
func TestThen_UnlocksEvenWhenFirstReadLongAfter(t *testing.T) {
	s := newTVStore("")
	t0 := london(2026, 12, 23, 10, 0)
	s.startWith(tv, time.Minute, unlockAtEnd("unlock"), "", t0)
	if v := s.get(tv, t0.Add(3*time.Hour)); v.State != "idle" {
		t.Errorf("first read 3 h on: want idle, got %s", v.State)
	}
}

// LOCK NOW is the default lock: it has no countdown to end.
func TestThen_LockNowStaysLocked(t *testing.T) {
	s := newTVStore("")
	t0 := london(2026, 12, 23, 10, 0)
	s.startWith(tv, time.Hour, unlockAtEnd("unlock"), "", t0)
	s.lock(tv)
	if v := s.get(tv, t0.Add(2*time.Hour)); v.State != "locked" {
		t.Errorf("LOCK NOW, 2 h on: want locked, got %s", v.State)
	}
}
