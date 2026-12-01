package handlers

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Blocks are evaluated in Europe/London (GMT/BST); the container itself is UTC.
// Nov 2026 is GMT: Fri 27, Sat 28, Sun 29. June 2026 is BST (UTC+1).

func london(y int, mo time.Month, d, h, m int) time.Time {
	return time.Date(y, mo, d, h, m, 0, 0, tvLocation)
}

var bedtimeBlock = tvBlock{Purpose: "Bedtime", Start: "18:30", End: "05:30", Days: allWeek, Enabled: true}

// newBlockStore has the seeded blocks plus an enabled 18:30 → 05:30 Bedtime every day.
func newBlockStore(t *testing.T) *tvStore {
	t.Helper()
	s := newTVStore("")
	if _, err := s.addBlock(tv, bedtimeBlock, london(2026, 11, 28, 12, 0)); err != nil {
		t.Fatalf("addBlock: %v", err)
	}
	return s
}

func blockByPurpose(v tvView, purpose string) *tvBlock {
	for i := range v.Blocks {
		if v.Blocks[i].Purpose == purpose {
			return &v.Blocks[i]
		}
	}
	return nil
}

// --- seeding and migration ---

func TestBlocks_SeededMiddayDisabled(t *testing.T) {
	s := newTVStore("")
	got := s.get(tv, london(2026, 11, 28, 12, 0))
	if got.State != "idle" {
		t.Errorf("12:00 with only the seeded block: want idle, got %+v", got)
	}
	if len(got.Blocks) != 2 {
		t.Fatalf("want two seeded blocks (Midday, School run), got %+v", got.Blocks)
	}
	b := got.Blocks[0]
	if b.ID == "" || b.Purpose != "Midday" || b.Start != "11:00" || b.End != "14:00" || len(b.Days) != 7 || b.Enabled {
		t.Errorf("want a disabled Midday 11:00 → 14:00 every day, got %+v", b)
	}
}

func TestBlocks_SavedBedtimeMigrates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tv-state.json")
	legacy := `{"front-room-tv":{"state":"idle","rev":5,"bedtime":{"start":"18:30","end":"05:30","enabled":true}}}`
	if err := os.WriteFile(path, []byte(legacy), 0644); err != nil {
		t.Fatal(err)
	}
	s := newTVStore(path)
	got := s.get(tv, london(2026, 11, 28, 21, 0))
	bed := blockByPurpose(got, "Bedtime")
	if bed == nil || bed.Start != "18:30" || bed.End != "05:30" || len(bed.Days) != 7 || !bed.Enabled {
		t.Fatalf("want the saved bedtime as an every-day Bedtime block, got %+v", got.Blocks)
	}
	if blockByPurpose(got, "Midday") == nil {
		t.Errorf("want Midday seeded alongside, got %+v", got.Blocks)
	}
	if got.State != "locked" || got.Reason != "block" || got.Purpose != "Bedtime" {
		t.Errorf("21:00: want locked by the Bedtime block, got %+v", got)
	}
	if got.Rev != 5 {
		t.Errorf("want rev kept at 5, got %d", got.Rev)
	}
}

// Seeding happens once: a deleted Midday block stays deleted after a restart.
func TestBlocks_SeedOnlyOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tv-state.json")
	s := newTVStore(path)
	mid := blockByPurpose(s.get(tv, t0), "Midday")
	if err := s.deleteBlock(tv, mid.ID, t0); err != nil {
		t.Fatalf("deleteBlock: %v", err)
	}
	if got := newTVStore(path).get(tv, t0); len(got.Blocks) != 1 || blockByPurpose(got, "Midday") != nil {
		t.Errorf("want only School run after deleting Midday and restarting, got %+v", got.Blocks)
	}
}

// --- Feature 15: the School run block (COUNT-US-DOWN's 07:45, as a block) ---

func TestBlocks_SchoolRunSeededDisabled(t *testing.T) {
	got := newTVStore("").get(tv, london(2026, 11, 30, 7, 50)) // a Monday, inside its window
	b := blockByPurpose(got, "School run")
	if b == nil {
		t.Fatalf("want a seeded School run block, got %+v", got.Blocks)
	}
	weekdays := []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday}
	if b.ID == "" || b.Start != "07:45" || b.End != "08:15" || b.Enabled || len(b.Days) != 5 {
		t.Errorf("want a disabled 07:45 → 08:15 block, got %+v", b)
	}
	for i, d := range weekdays {
		if i < len(b.Days) && b.Days[i] != d {
			t.Errorf("want Mon–Fri, got %v", b.Days)
			break
		}
	}
	want := tvLockScreen{Kind: "countdown", Purpose: "Let's leave for school", Minutes: 30, Audio: true}
	if b.LockScreen == nil || *b.LockScreen != want {
		t.Errorf("want the 30-minute school countdown, got %+v", b.LockScreen)
	}
	if got.State != "idle" {
		t.Errorf("disabled: 07:50 Monday must not lock, got %+v", got)
	}
}

// A TV seeded before Feature 15 gets School run once, alongside what it has.
func TestBlocks_SchoolRunAddedToAnAlreadySeededTV(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tv-state.json")
	live := `{"front-room-tv":{"state":"idle","rev":24,"blocks_seeded":true,"blocks":[` +
		`{"id":"bedtime","purpose":"Bedtime","start":"18:30","end":"05:30","days":[0,1,2,3,4,5,6],"enabled":true},` +
		`{"id":"midday","purpose":"Midday","start":"11:00","end":"14:00","days":[6,0],"enabled":true}]}}`
	if err := os.WriteFile(path, []byte(live), 0644); err != nil {
		t.Fatal(err)
	}
	got := newTVStore(path).get(tv, t0)
	if len(got.Blocks) != 3 || blockByPurpose(got, "School run") == nil || blockByPurpose(got, "Bedtime") == nil {
		t.Fatalf("want Bedtime, Midday and the new School run, got %+v", got.Blocks)
	}
	if got.Rev != 24 {
		t.Errorf("seeding must not bump rev (it would undo a code dismissal on the TV), got %d", got.Rev)
	}
	sr := blockByPurpose(got, "School run")
	if err := newTVStore(path).deleteBlock(tv, sr.ID, t0); err != nil {
		t.Fatalf("deleteBlock: %v", err)
	}
	if again := newTVStore(path).get(tv, t0); blockByPurpose(again, "School run") != nil {
		t.Errorf("a deleted School run must stay deleted after a restart, got %+v", again.Blocks)
	}
}

// --- locking ---

func TestBlocks_LocksInsideWindowSpanningMidnight(t *testing.T) {
	s := newBlockStore(t)
	cases := []struct {
		at   time.Time
		want string
	}{
		{london(2026, 11, 28, 18, 29), "idle"},
		{london(2026, 11, 28, 18, 30), "locked"},
		{london(2026, 11, 29, 0, 0), "locked"},
		{london(2026, 11, 29, 5, 29), "locked"},
		{london(2026, 11, 29, 5, 30), "idle"},
	}
	for _, c := range cases {
		got := s.get(tv, c.at)
		if got.State != c.want {
			t.Errorf("%s: want %s, got %+v", c.at.Format("Jan 2 15:04"), c.want, got)
		}
		if c.want == "locked" && (got.Reason != "block" || got.Purpose != "Bedtime") {
			t.Errorf("%s: want reason block / purpose Bedtime, got %q / %q", c.at.Format("Jan 2 15:04"), got.Reason, got.Purpose)
		}
	}
}

func TestBlocks_EnabledMiddayLocksOnItsDays(t *testing.T) {
	s := newTVStore("")
	mid := *blockByPurpose(s.get(tv, t0), "Midday")
	mid.Enabled, mid.Days = true, weekend
	if err := s.updateBlock(tv, mid.ID, mid, t0); err != nil {
		t.Fatalf("updateBlock: %v", err)
	}
	if got := s.get(tv, london(2026, 11, 28, 12, 0)); got.State != "locked" || got.Purpose != "Midday" {
		t.Errorf("Sat 12:00: want locked for Midday, got %+v", got)
	}
	if got := s.get(tv, london(2026, 11, 27, 12, 0)); got.State != "idle" {
		t.Errorf("Fri 12:00: want idle (weekend only), got %+v", got)
	}
}

// A countdown started in the afternoon doesn't carry past bedtime.
func TestBlocks_BeatAnAfternoonCountdown(t *testing.T) {
	s := newBlockStore(t)
	s.start(tv, 3*time.Hour, london(2026, 11, 28, 17, 0))
	if got := s.get(tv, london(2026, 11, 28, 18, 31)); got.State != "locked" || got.Purpose != "Bedtime" {
		t.Errorf("18:31: want locked for Bedtime, got %+v", got)
	}
}

// --- parent overrides ---

// Unlocking at 05:00 pauses the block until its window ends; it's back the next evening.
func TestBlocks_MorningUnlockLastsUntilTheBlockEnds(t *testing.T) {
	s := newBlockStore(t)
	s.unlock(tv, london(2026, 11, 29, 5, 0))
	got := s.get(tv, london(2026, 11, 29, 5, 10))
	if got.State != "idle" || got.OverrideUntil == nil || !got.OverrideUntil.Equal(london(2026, 11, 29, 5, 30)) {
		t.Errorf("05:10: want idle with override until 05:30, got %+v", got)
	}
	if got := s.get(tv, london(2026, 11, 29, 18, 31)); got.State != "locked" {
		t.Errorf("18:31: want locked again, got %+v", got)
	}
}

func TestBlocks_EveningUnlockLastsTheNight(t *testing.T) {
	s := newBlockStore(t)
	s.unlock(tv, london(2026, 11, 28, 19, 0))
	if got := s.get(tv, london(2026, 11, 29, 3, 0)); got.State != "idle" {
		t.Errorf("03:00 after a 19:00 unlock: want idle, got %+v", got)
	}
	if got := s.get(tv, london(2026, 11, 29, 18, 31)); got.State != "locked" {
		t.Errorf("next evening: want locked, got %+v", got)
	}
}

// A countdown started during a block is honoured, then locks at its own end.
func TestBlocks_StartDuringABlockCountsThenLocks(t *testing.T) {
	s := newBlockStore(t)
	s.start(tv, 30*time.Minute, london(2026, 11, 28, 19, 0))
	if got := s.get(tv, london(2026, 11, 28, 19, 10)); got.State != "counting" {
		t.Errorf("19:10: want counting, got %+v", got)
	}
	if got := s.get(tv, london(2026, 11, 28, 19, 31)); got.State != "locked" {
		t.Errorf("19:31: want locked at the countdown's end, got %+v", got)
	}
}

// An override pauses the blocks active at the time; a block that starts later still applies.
func TestBlocks_OverrideDoesNotCoverALaterBlock(t *testing.T) {
	s := newTVStore("")
	s.addBlock(tv, tvBlock{Purpose: "Midday", Start: "11:00", End: "14:00", Days: allWeek, Enabled: true}, t0)
	s.addBlock(tv, tvBlock{Purpose: "Homework", Start: "13:00", End: "16:00", Days: allWeek, Enabled: true}, t0)
	s.unlock(tv, london(2026, 11, 28, 12, 0))
	if got := s.get(tv, london(2026, 11, 28, 12, 30)); got.State != "idle" {
		t.Errorf("12:30 after unlocking Midday: want idle, got %+v", got)
	}
	if got := s.get(tv, london(2026, 11, 28, 13, 30)); got.State != "locked" || got.Purpose != "Homework" {
		t.Errorf("13:30: want locked for Homework, got %+v", got)
	}
}

// Overlapping blocks active together: the override lasts until the later one ends.
func TestBlocks_OverrideLastsUntilTheLatestActiveEnd(t *testing.T) {
	s := newTVStore("")
	s.addBlock(tv, tvBlock{Purpose: "Midday", Start: "11:00", End: "14:00", Days: allWeek, Enabled: true}, t0)
	s.addBlock(tv, tvBlock{Purpose: "Homework", Start: "12:00", End: "16:00", Days: allWeek, Enabled: true}, t0)
	s.unlock(tv, london(2026, 11, 28, 13, 0))
	got := s.get(tv, london(2026, 11, 28, 15, 0))
	if got.State != "idle" || got.OverrideUntil == nil || !got.OverrideUntil.Equal(london(2026, 11, 28, 16, 0)) {
		t.Errorf("15:00: want idle with override until 16:00, got %+v", got)
	}
}

// Saving a block re-arms it now (the Commit 44 finding, kept for blocks).
func TestBlocks_SavingClearsTheOverride(t *testing.T) {
	s := newBlockStore(t)
	s.unlock(tv, london(2026, 11, 28, 19, 0))
	bed := *blockByPurpose(s.get(tv, london(2026, 11, 28, 19, 5)), "Bedtime")
	s.updateBlock(tv, bed.ID, bed, london(2026, 11, 28, 19, 10))
	got := s.get(tv, london(2026, 11, 28, 19, 11))
	if got.State != "locked" || got.OverrideUntil != nil {
		t.Errorf("19:11 after saving: want locked, no override, got %+v", got)
	}
}

// --- editing ---

func TestBlocks_AddUpdateDelete(t *testing.T) {
	s := newTVStore("")
	b, err := s.addBlock(tv, tvBlock{Purpose: "Dinner", Start: "17:00", End: "18:00", Days: allWeek, Enabled: true}, t0)
	if err != nil || b.ID == "" {
		t.Fatalf("addBlock: want an id, got %+v, %v", b, err)
	}
	b.End = "18:15"
	if err := s.updateBlock(tv, b.ID, b, t0); err != nil {
		t.Fatalf("updateBlock: %v", err)
	}
	if got := blockByPurpose(s.get(tv, t0), "Dinner"); got == nil || got.End != "18:15" || got.ID != b.ID {
		t.Errorf("want Dinner ending 18:15 with the same id, got %+v", got)
	}
	if err := s.deleteBlock(tv, b.ID, t0); err != nil {
		t.Fatalf("deleteBlock: %v", err)
	}
	if blockByPurpose(s.get(tv, t0), "Dinner") != nil {
		t.Error("want Dinner gone")
	}
}

func TestBlocks_EditErrors(t *testing.T) {
	s := newTVStore("")
	if _, err := s.addBlock(tv, tvBlock{Purpose: "x", Start: "11:00", End: "11:00", Days: allWeek}, t0); err == nil {
		t.Error("addBlock: want a validation error")
	}
	ok := tvBlock{Purpose: "x", Start: "11:00", End: "12:00", Days: allWeek}
	if err := s.updateBlock(tv, "nope", ok, t0); err != errBlockNotFound {
		t.Errorf("updateBlock unknown id: want errBlockNotFound, got %v", err)
	}
	if err := s.deleteBlock(tv, "nope", t0); err != errBlockNotFound {
		t.Errorf("deleteBlock unknown id: want errBlockNotFound, got %v", err)
	}
}

// --- what the TVs' current app (v0.1) still reads ---

// The v0.1 app only knows "bedtime" for its offline rules, so it's still sent,
// built from the Bedtime block.
func TestBlocks_LegacyBedtimeStillSent(t *testing.T) {
	s := newBlockStore(t)
	got := s.get(tv, t0)
	if got.Bedtime == nil || got.Bedtime.Start != "18:30" || got.Bedtime.End != "05:30" || !got.Bedtime.Enabled {
		t.Errorf("want bedtime 18:30 → 05:30 enabled, got %+v", got.Bedtime)
	}
	if got := newTVStore("").get(tv, t0); got.Bedtime != nil {
		t.Errorf("no Bedtime block: want no bedtime, got %+v", got.Bedtime)
	}
}

// --- rev, code-unlock, persistence ---

func TestTVStore_RevBumpsOnEveryChange(t *testing.T) {
	s := newTVStore("")
	s.start(tv, time.Hour, t0)
	s.add(tv, time.Minute, t0)
	s.lock(tv)
	s.unlock(tv, t0)
	b, _ := s.addBlock(tv, bedtimeBlock, t0)
	s.updateBlock(tv, b.ID, b, t0)
	s.deleteBlock(tv, b.ID, t0)
	s.codeUnlock(tv, t0)
	if got := s.get(tv, t0); got.Rev != 8 {
		t.Errorf("want rev 8 after eight changes, got %d", got.Rev)
	}
}

func TestTVStore_CodeUnlock(t *testing.T) {
	s := newBlockStore(t)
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

func TestTVStore_BlocksRevOverridePersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tv-state.json")
	s := newTVStore(path)
	s.addBlock(tv, bedtimeBlock, t0)
	s.unlock(tv, london(2026, 11, 29, 5, 0))

	got := newTVStore(path).get(tv, london(2026, 11, 29, 5, 10))
	if got.State != "idle" || got.Rev != 2 || blockByPurpose(got, "Bedtime") == nil || got.OverrideUntil == nil {
		t.Errorf("want blocks, rev 2 and the override to survive a restart, got %+v", got)
	}
}

// An old-style bedtime override (until the next bedtime start) saved while no
// block is running is dropped on migration, so the card doesn't say "paused".
func TestBlocks_MigrationDropsAnIdleOverride(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tv-state.json")
	legacy := `{"front-room-tv":{"state":"idle","rev":13,"bedtime":{"start":"18:30","end":"05:30","enabled":true},"override_until":"2026-11-29T18:30:00Z"}}`
	if err := os.WriteFile(path, []byte(legacy), 0644); err != nil {
		t.Fatal(err)
	}
	got := newTVStore(path).get(tv, london(2026, 11, 29, 9, 30))
	if got.OverrideUntil != nil {
		t.Errorf("09:30, no block running: want no override, got %v", got.OverrideUntil)
	}
	if got := newTVStore(path).get(tv, london(2026, 11, 29, 18, 31)); got.State != "locked" {
		t.Errorf("18:31: want Bedtime to lock, got %+v", got)
	}
}

// Saved during bedtime, the old override keeps covering tonight's window.
func TestBlocks_MigrationKeepsARunningOverride(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tv-state.json")
	legacy := `{"front-room-tv":{"state":"idle","rev":13,"bedtime":{"start":"18:30","end":"05:30","enabled":true},"override_until":"2026-11-29T18:30:00Z"}}`
	if err := os.WriteFile(path, []byte(legacy), 0644); err != nil {
		t.Fatal(err)
	}
	s := newTVStore(path)
	if got := s.get(tv, london(2026, 11, 29, 5, 10)); got.State != "idle" {
		t.Errorf("05:10 after a morning unlock: want idle, got %+v", got)
	}
}
