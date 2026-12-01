package handlers

import (
	"net/http"
	"testing"
	"time"
)

// Feature 15: sessions and blocks carry a lock screen; a locked reply says
// which one, and when the lock began (what a countdown lock counts from).

const bathTime = `{"kind":"countdown","purpose":"Bath time","minutes":10,"audio":true}`

// newMovingTVHandler is newClockedTVHandler with a clock the test can move.
func newMovingTVHandler(t *testing.T, at time.Time) (*http.ServeMux, *time.Time) {
	t.Helper()
	h, mux := newClockedTVHandler(t, at)
	clock := at
	h.now = func() time.Time { return clock }
	return mux, &clock
}

func lockScreenOf(t *testing.T, out map[string]any) map[string]any {
	t.Helper()
	ls, ok := out["lock_screen"].(map[string]any)
	if !ok {
		t.Fatalf("want a lock_screen object, got %v", out["lock_screen"])
	}
	return ls
}

func TestLockScreen_SessionCountdownReportedWhenItRunsOut(t *testing.T) {
	mux, clock := newMovingTVHandler(t, london(2026, 11, 30, 17, 0))
	w, out := tvDo(t, mux, "POST", "/machines/front-room-tv/tv/start", `{"duration":"10m","lock_screen":`+bathTime+`}`, nil)
	if w.Code != http.StatusOK || out["state"] != "counting" {
		t.Fatalf("start: want 200 counting, got %d %v", w.Code, out)
	}
	// While counting, the dashboard can show what comes next.
	_, st := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", nil)
	if ls := lockScreenOf(t, st); ls["kind"] != "countdown" || ls["purpose"] != "Bath time" {
		t.Errorf("counting: want the session's countdown lock screen, got %v", ls)
	}
	if _, ok := st["lock_started_at"]; ok {
		t.Errorf("counting: no lock_started_at yet, got %v", st["lock_started_at"])
	}

	*clock = london(2026, 11, 30, 17, 12)
	_, st = tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", deviceHeaders)
	if st["state"] != "locked" || st["lock_started_at"] != "2026-11-30T17:10:00Z" {
		t.Fatalf("17:12: want locked since 17:10, got %v", st)
	}
	ls := lockScreenOf(t, st)
	if ls["kind"] != "countdown" || ls["purpose"] != "Bath time" || ls["minutes"] != float64(10) || ls["audio"] != true {
		t.Errorf("17:12: want the Bath time countdown, got %v", ls)
	}
}

func TestLockScreen_SessionWithoutOneIsDefault(t *testing.T) {
	mux, clock := newMovingTVHandler(t, london(2026, 11, 30, 17, 0))
	tvDo(t, mux, "POST", "/machines/front-room-tv/tv/start", `{"duration":"10m"}`, nil)
	*clock = london(2026, 11, 30, 17, 12)
	_, st := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", deviceHeaders)
	if ls := lockScreenOf(t, st); ls["kind"] != "default" || st["lock_started_at"] != "2026-11-30T17:10:00Z" {
		t.Errorf("want the default lock since 17:10, got %v", st)
	}
}

func TestLockScreen_AddKeepsTheSessionsLockScreen(t *testing.T) {
	mux, clock := newMovingTVHandler(t, london(2026, 11, 30, 17, 0))
	tvDo(t, mux, "POST", "/machines/front-room-tv/tv/start", `{"duration":"10m","lock_screen":`+bathTime+`}`, nil)
	tvDo(t, mux, "POST", "/machines/front-room-tv/tv/add", `{"duration":"15m"}`, nil)
	*clock = london(2026, 11, 30, 17, 26)
	_, st := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", deviceHeaders)
	if ls := lockScreenOf(t, st); ls["purpose"] != "Bath time" || st["lock_started_at"] != "2026-11-30T17:25:00Z" {
		t.Errorf("after ＋15: want Bath time from 17:25, got %v", st)
	}
}

func TestLockScreen_LockNowIsDefaultFromNow(t *testing.T) {
	mux, _ := newMovingTVHandler(t, london(2026, 11, 30, 17, 0))
	tvDo(t, mux, "POST", "/machines/front-room-tv/tv/start", `{"duration":"10m","lock_screen":`+bathTime+`}`, nil)
	tvDo(t, mux, "POST", "/machines/front-room-tv/tv/lock", "", nil)
	_, st := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", deviceHeaders)
	if st["state"] != "locked" || lockScreenOf(t, st)["kind"] != "default" || st["lock_started_at"] == nil {
		t.Errorf("lock now: want the default lock with a start time, got %v", st)
	}
}

func TestLockScreen_UnlockClearsIt(t *testing.T) {
	mux, clock := newMovingTVHandler(t, london(2026, 11, 30, 17, 0))
	tvDo(t, mux, "POST", "/machines/front-room-tv/tv/start", `{"duration":"10m","lock_screen":`+bathTime+`}`, nil)
	*clock = london(2026, 11, 30, 17, 12)
	tvDo(t, mux, "POST", "/machines/front-room-tv/tv/unlock", "", nil)
	_, st := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", deviceHeaders)
	_, hasLS := st["lock_screen"]
	_, hasAt := st["lock_started_at"]
	if st["state"] != "idle" || hasLS || hasAt {
		t.Errorf("unlocked: want idle with no lock screen, got %v", st)
	}
}

func TestLockScreen_StartRejectsABadOne(t *testing.T) {
	mux, _ := newMovingTVHandler(t, london(2026, 11, 30, 17, 0))
	for _, ls := range []string{
		`{"kind":"countdown","purpose":"","minutes":10}`,
		`{"kind":"countdown","purpose":"Bath","minutes":15}`,
		`{"kind":"party"}`,
	} {
		if w, _ := tvDo(t, mux, "POST", "/machines/front-room-tv/tv/start", `{"duration":"10m","lock_screen":`+ls+`}`, nil); w.Code != http.StatusBadRequest {
			t.Errorf("start with %s: want 400, got %d", ls, w.Code)
		}
	}
	if _, st := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", nil); st["state"] != "idle" {
		t.Errorf("a rejected start must not start anything, got %v", st["state"])
	}
}

const schoolRunJSON = `{"purpose":"School run","start":"07:45","end":"08:15","days":[1,2,3,4,5],"enabled":true,` +
	`"lock_screen":{"kind":"countdown","purpose":"Let's leave for school","minutes":30,"audio":true}}`

func TestLockScreen_BlockCarriesItsOwn(t *testing.T) {
	mux, clock := newMovingTVHandler(t, london(2026, 11, 30, 7, 0)) // Monday
	if w, out := tvDo(t, mux, "POST", "/machines/front-room-tv/tv/blocks", schoolRunJSON, nil); w.Code != http.StatusCreated {
		t.Fatalf("POST School run: want 201, got %d %v", w.Code, out)
	} else if ls := lockScreenOf(t, out); ls["purpose"] != "Let's leave for school" {
		t.Errorf("the saved block should keep its lock screen, got %v", ls)
	}
	*clock = london(2026, 11, 30, 7, 50)
	_, st := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", deviceHeaders)
	if st["state"] != "locked" || st["purpose"] != "School run" || st["lock_started_at"] != "2026-11-30T07:45:00Z" {
		t.Fatalf("07:50: want locked by School run since 07:45, got %v", st)
	}
	ls := lockScreenOf(t, st)
	if ls["kind"] != "countdown" || ls["purpose"] != "Let's leave for school" || ls["minutes"] != float64(30) || ls["audio"] != true {
		t.Errorf("07:50: want the 30-minute countdown, got %v", ls)
	}
}

func TestLockScreen_BlockWithoutOneIsDefault(t *testing.T) {
	mux, clock := newMovingTVHandler(t, london(2026, 11, 30, 12, 0))
	tvDo(t, mux, "POST", "/machines/front-room-tv/tv/blocks", bedtimeJSON, nil)
	*clock = london(2026, 11, 30, 21, 0)
	_, st := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", deviceHeaders)
	if lockScreenOf(t, st)["kind"] != "default" || st["lock_started_at"] != "2026-11-30T18:30:00Z" {
		t.Errorf("21:00 in Bedtime: want the default lock since 18:30, got %v", st)
	}
}

func TestLockScreen_BlockRejectsABadOne(t *testing.T) {
	mux, _ := newMovingTVHandler(t, london(2026, 11, 30, 7, 0))
	body := `{"purpose":"School run","start":"07:45","end":"08:15","days":[1],"enabled":true,"lock_screen":{"kind":"countdown","purpose":"x","minutes":45}}`
	if w, _ := tvDo(t, mux, "POST", "/machines/front-room-tv/tv/blocks", body, nil); w.Code != http.StatusBadRequest {
		t.Errorf("block with 45 countdown minutes: want 400, got %d", w.Code)
	}
}
