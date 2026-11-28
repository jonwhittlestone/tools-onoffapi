package handlers

import (
	"path/filepath"
	"testing"
	"time"
)

// Bedtime is evaluated in Europe/London (GMT/BST); the container itself is UTC.
// Nov 2026 is GMT (UTC+0); June 2026 is BST (UTC+1).

func london(y int, mo time.Month, d, h, m int) time.Time {
	return time.Date(y, mo, d, h, m, 0, 0, tvLocation)
}

var frontRoomBedtime = tvBedtime{Start: "18:30", End: "05:30", Enabled: true}

func newBedtimeStore(t *testing.T) *tvStore {
	t.Helper()
	s := newTVStore("")
	if err := s.setBedtime(tv, frontRoomBedtime, london(2026, 11, 28, 12, 0)); err != nil {
		t.Fatalf("setBedtime: %v", err)
	}
	return s
}

func TestBedtime_OffByDefault(t *testing.T) {
	s := newTVStore("")
	if got := s.get(tv, london(2026, 11, 28, 22, 0)); got.State != "idle" {
		t.Errorf("no bedtime set: want idle at 22:00, got %+v", got)
	}
}

func TestBedtime_LocksInsideWindowSpanningMidnight(t *testing.T) {
	s := newBedtimeStore(t)
	cases := []struct {
		at   time.Time
		want string
	}{
		{london(2026, 11, 28, 18, 29), "idle"},
		{london(2026, 11, 28, 18, 30), "locked"},
		{london(2026, 11, 28, 23, 59), "locked"},
		{london(2026, 11, 29, 0, 0), "locked"},
		{london(2026, 11, 29, 5, 29), "locked"},
		{london(2026, 11, 29, 5, 30), "idle"},
		{london(2026, 11, 29, 12, 0), "idle"},
	}
	for _, c := range cases {
		got := s.get(tv, c.at)
		if got.State != c.want {
			t.Errorf("%s: want %s, got %+v", c.at.Format("Jan 2 15:04"), c.want, got)
		}
		if c.want == "locked" && got.Reason != "bedtime" {
			t.Errorf("%s: want reason bedtime, got %q", c.at.Format("Jan 2 15:04"), got.Reason)
		}
	}
}

// 18:30 in June is 17:30 UTC: the window must follow the clocks going forward.
func TestBedtime_FollowsBST(t *testing.T) {
	s := newBedtimeStore(t)
	if got := s.get(tv, time.Date(2026, 6, 15, 17, 15, 0, 0, time.UTC)); got.State != "idle" {
		t.Errorf("18:15 BST: want idle, got %+v", got)
	}
	if got := s.get(tv, time.Date(2026, 6, 15, 17, 45, 0, 0, time.UTC)); got.State != "locked" {
		t.Errorf("18:45 BST: want locked, got %+v", got)
	}
}

func TestBedtime_Disabled(t *testing.T) {
	s := newTVStore("")
	s.setBedtime(tv, tvBedtime{Start: "18:30", End: "05:30", Enabled: false}, t0)
	if got := s.get(tv, london(2026, 11, 28, 22, 0)); got.State != "idle" {
		t.Errorf("disabled: want idle, got %+v", got)
	}
}

func TestBedtime_Validation(t *testing.T) {
	s := newTVStore("")
	for _, b := range []tvBedtime{
		{Start: "25:00", End: "05:30", Enabled: true},
		{Start: "18:30", End: "5.30", Enabled: true},
		{Start: "18:30", End: "18:30", Enabled: true},
		{Start: "", End: "05:30", Enabled: true},
	} {
		if err := s.setBedtime(tv, b, t0); err == nil {
			t.Errorf("want an error for %+v", b)
		}
	}
}

// Morning override: unlocking at 05:00 keeps the TV usable until bedtime starts again.
func TestBedtime_MorningUnlockLastsUntilNextBedtime(t *testing.T) {
	s := newBedtimeStore(t)
	s.unlock(tv, london(2026, 11, 29, 5, 0))

	if got := s.get(tv, london(2026, 11, 29, 5, 10)); got.State != "idle" {
		t.Errorf("05:10 after unlock: want idle, got %+v", got)
	}
	got := s.get(tv, london(2026, 11, 29, 12, 0))
	if got.OverrideUntil == nil || !got.OverrideUntil.Equal(london(2026, 11, 29, 18, 30)) {
		t.Errorf("want override until 18:30 today, got %v", got.OverrideUntil)
	}
	if got := s.get(tv, london(2026, 11, 29, 18, 31)); got.State != "locked" {
		t.Errorf("18:31 the next bedtime: want locked again, got %+v", got)
	}
}

func TestBedtime_EveningUnlockLastsTheNight(t *testing.T) {
	s := newBedtimeStore(t)
	s.unlock(tv, london(2026, 11, 28, 19, 0))
	if got := s.get(tv, london(2026, 11, 28, 23, 0)); got.State != "idle" {
		t.Errorf("23:00 after a 19:00 unlock: want idle, got %+v", got)
	}
	if got := s.get(tv, london(2026, 11, 29, 18, 31)); got.State != "locked" {
		t.Errorf("next evening: want locked, got %+v", got)
	}
}

// A countdown started during bedtime is honoured, then locks at its own end.
func TestBedtime_StartDuringBedtimeCountsThenLocks(t *testing.T) {
	s := newBedtimeStore(t)
	s.start(tv, 30*time.Minute, london(2026, 11, 28, 19, 0))
	if got := s.get(tv, london(2026, 11, 28, 19, 10)); got.State != "counting" {
		t.Errorf("19:10: want counting, got %+v", got)
	}
	if got := s.get(tv, london(2026, 11, 28, 19, 31)); got.State != "locked" {
		t.Errorf("19:31: want locked at the countdown's end, got %+v", got)
	}
}

// A countdown started in the afternoon doesn't carry past bedtime.
func TestBedtime_BeatsAnAfternoonCountdown(t *testing.T) {
	s := newBedtimeStore(t)
	s.start(tv, 3*time.Hour, london(2026, 11, 28, 17, 0))
	got := s.get(tv, london(2026, 11, 28, 18, 31))
	if got.State != "locked" || got.Reason != "bedtime" {
		t.Errorf("18:31: want locked for bedtime, got %+v", got)
	}
}

// --- rev, code-unlock, persistence ---

func TestTVStore_RevBumpsOnEveryChange(t *testing.T) {
	s := newTVStore("")
	s.start(tv, time.Hour, t0)
	s.add(tv, time.Minute, t0)
	s.lock(tv)
	s.unlock(tv, t0)
	s.setBedtime(tv, frontRoomBedtime, t0)
	s.codeUnlock(tv, t0)
	if got := s.get(tv, t0); got.Rev != 6 {
		t.Errorf("want rev 6 after six changes, got %d", got.Rev)
	}
}

func TestTVStore_CodeUnlock(t *testing.T) {
	s := newBedtimeStore(t)
	at := london(2026, 11, 28, 20, 42)
	s.codeUnlock(tv, at)

	got := s.get(tv, london(2026, 11, 28, 21, 0))
	if got.State != "idle" {
		t.Errorf("after a code unlock during bedtime: want idle, got %+v", got)
	}
	if got.CodeUnlockedAt == nil || !got.CodeUnlockedAt.Equal(at) {
		t.Errorf("want code_unlocked_at %v, got %v", at, got.CodeUnlockedAt)
	}
}

// A later dashboard action clears the "unlocked with the code" note.
func TestTVStore_DashboardActionClearsCodeUnlockNote(t *testing.T) {
	s := newTVStore("")
	s.codeUnlock(tv, t0)
	s.start(tv, time.Hour, t0.Add(time.Minute))
	if got := s.get(tv, t0.Add(2*time.Minute)); got.CodeUnlockedAt != nil {
		t.Errorf("want the note cleared by START, got %v", got.CodeUnlockedAt)
	}
}

func TestTVStore_BedtimeRevOverridePersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tv-state.json")
	s := newTVStore(path)
	s.setBedtime(tv, frontRoomBedtime, t0)
	s.unlock(tv, london(2026, 11, 29, 5, 0))

	r := newTVStore(path)
	got := r.get(tv, london(2026, 11, 29, 6, 0))
	if got.State != "idle" || got.Rev != 2 || got.Bedtime == nil || *got.Bedtime != frontRoomBedtime || got.OverrideUntil == nil {
		t.Errorf("want bedtime, rev 2 and the override to survive a restart, got %+v", got)
	}
}

// Saving bedtime re-arms it now: after an evening unlock, a parent can put
// bedtime back on tonight from the card (smoke-test finding, Commit 44).
func TestBedtime_SavingClearsTheOverride(t *testing.T) {
	s := newBedtimeStore(t)
	s.unlock(tv, london(2026, 11, 28, 19, 0))
	if got := s.get(tv, london(2026, 11, 28, 19, 5)); got.State != "idle" {
		t.Fatalf("19:05 after unlock: want idle, got %+v", got)
	}
	s.setBedtime(tv, frontRoomBedtime, london(2026, 11, 28, 19, 10))
	got := s.get(tv, london(2026, 11, 28, 19, 11))
	if got.State != "locked" || got.Reason != "bedtime" || got.OverrideUntil != nil {
		t.Errorf("19:11 after saving bedtime: want locked for bedtime, no override, got %+v", got)
	}
}
