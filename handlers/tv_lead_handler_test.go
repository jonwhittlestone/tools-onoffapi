package handlers

import (
	"net/http"
	"testing"
	"time"
)

// Feature 17: a block can be counted down to beforehand. Between the lead-in's
// start (the end of the block before it that day, else midnight) and the
// block's start, an idle TV reads as counting to the block, with a
// show_from_secs threshold for "Last 25% only". A parent action replaces it.

func schoolRunWithLead(lead string) string {
	return `{"purpose":"School run","start":"07:45","end":"08:15","days":[1,2,3,4,5],"enabled":true,"lead":"` + lead + `",` +
		`"lock_screen":{"kind":"countdown","purpose":"Let's leave for school","minutes":30,"audio":true}}`
}

const livingRoomBedtime = `{"purpose":"Bedtime","start":"19:30","end":"06:00","days":[0,1,2,3,4,5,6],"enabled":true}`

// leadTV: the living room's mornings — Bedtime ending 06:00 (unless bedtime is
// false) and School run at 07:45 with the given lead — set up at 05:00 Tuesday.
func leadTV(t *testing.T, lead string, bedtime bool) (*http.ServeMux, *time.Time) {
	t.Helper()
	mux, clock := newMovingTVHandler(t, london(2026, 12, 1, 5, 0))
	if bedtime {
		if w, out := tvDo(t, mux, "POST", "/machines/front-room-tv/tv/blocks", livingRoomBedtime, nil); w.Code != http.StatusCreated {
			t.Fatalf("POST Bedtime: want 201, got %d %v", w.Code, out)
		}
	}
	if w, out := tvDo(t, mux, "PUT", "/machines/front-room-tv/tv/blocks/school-run", schoolRunWithLead(lead), nil); w.Code != http.StatusOK {
		t.Fatalf("PUT School run: want 200, got %d %v", w.Code, out)
	}
	return mux, clock
}

func tvStateAt(t *testing.T, mux *http.ServeMux, clock *time.Time, at time.Time) map[string]any {
	t.Helper()
	*clock = at
	_, st := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", deviceHeaders)
	return st
}

func TestLead_LastQuarterCountsToTheBlockFromBedtimesEnd(t *testing.T) {
	mux, clock := leadTV(t, "last_quarter", true)
	st := tvStateAt(t, mux, clock, london(2026, 12, 1, 7, 0))
	if st["state"] != "counting" || st["reason"] != "lead" || st["purpose"] != "School run" {
		t.Fatalf("07:00: want counting to School run, got %v", st)
	}
	// 06:00 → 07:45 is 6300 s; 2700 s left; the box from a quarter, 1575 s.
	if st["remaining_secs"] != float64(2700) || st["total_secs"] != float64(6300) || st["show_from_secs"] != float64(1575) {
		t.Errorf("07:00: want 2700 of 6300 s, shown from 1575, got %v %v %v", st["remaining_secs"], st["total_secs"], st["show_from_secs"])
	}
	// What comes next is School run's countdown, so the TV goes straight to it at zero.
	if ls := lockScreenOf(t, st); ls["purpose"] != "Let's leave for school" {
		t.Errorf("07:00: want School run's lock screen next, got %v", ls)
	}
}

func TestLead_BedtimeStillLocksBeforeItEnds(t *testing.T) {
	mux, clock := leadTV(t, "last_quarter", true)
	if st := tvStateAt(t, mux, clock, london(2026, 12, 1, 5, 59)); st["state"] != "locked" || st["purpose"] != "Bedtime" {
		t.Errorf("05:59: want locked by Bedtime, got %v %v", st["state"], st["purpose"])
	}
}

func TestLead_WholeTimeHasNoThreshold(t *testing.T) {
	mux, clock := leadTV(t, "whole", true)
	st := tvStateAt(t, mux, clock, london(2026, 12, 1, 6, 0))
	if st["state"] != "counting" || st["remaining_secs"] != float64(6300) {
		t.Fatalf("06:00: want counting 6300 s to School run, got %v", st)
	}
	if _, ok := st["show_from_secs"]; ok {
		t.Errorf("whole: want no show_from_secs, got %v", st["show_from_secs"])
	}
}

func TestLead_OffOrMissingIsIdle(t *testing.T) {
	for _, lead := range []string{"", "off"} {
		mux, clock := leadTV(t, lead, true)
		if st := tvStateAt(t, mux, clock, london(2026, 12, 1, 7, 0)); st["state"] != "idle" {
			t.Errorf("lead %q at 07:00: want idle, got %v", lead, st["state"])
		}
	}
}

func TestLead_OnlyOnTheBlocksDays(t *testing.T) {
	mux, clock := leadTV(t, "last_quarter", true)
	if st := tvStateAt(t, mux, clock, london(2026, 12, 5, 7, 0)); st["state"] != "idle" { // Saturday
		t.Errorf("Saturday 07:00: want idle, got %v", st["state"])
	}
}

func TestLead_FromMidnightWithoutABlockBefore(t *testing.T) {
	mux, clock := leadTV(t, "last_quarter", false)
	st := tvStateAt(t, mux, clock, london(2026, 12, 1, 7, 0))
	if st["state"] != "counting" || st["total_secs"] != float64(27900) || st["remaining_secs"] != float64(2700) {
		t.Errorf("no Bedtime, 07:00: want 2700 of 27900 s (from midnight), got %v", st)
	}
}

func TestLead_TheBlockTakesOverAtItsStart(t *testing.T) {
	mux, clock := leadTV(t, "last_quarter", true)
	if st := tvStateAt(t, mux, clock, london(2026, 12, 1, 7, 46)); st["state"] != "locked" || st["purpose"] != "School run" {
		t.Errorf("07:46: want locked by School run, got %v %v", st["state"], st["purpose"])
	}
}

func TestLead_ATimerSetByHandWins(t *testing.T) {
	mux, clock := leadTV(t, "last_quarter", true)
	*clock = london(2026, 12, 1, 7, 0)
	tvDo(t, mux, "POST", "/machines/front-room-tv/tv/start", `{"duration":"30m"}`, nil)
	st := tvStateAt(t, mux, clock, london(2026, 12, 1, 7, 0))
	if st["state"] != "counting" || st["remaining_secs"] != float64(1800) || st["reason"] != nil || st["show_from_secs"] != nil {
		t.Errorf("hand-set 30m at 07:00: want its own countdown, got %v", st)
	}
}

func TestLead_StopCancelsThatMorningOnly(t *testing.T) {
	mux, clock := leadTV(t, "last_quarter", true)
	*clock = london(2026, 12, 1, 7, 20)
	tvDo(t, mux, "POST", "/machines/front-room-tv/tv/unlock", "", nil)
	if st := tvStateAt(t, mux, clock, london(2026, 12, 1, 7, 21)); st["state"] != "idle" {
		t.Errorf("07:21 after Stop: want idle, got %v %v", st["state"], st["reason"])
	}
	if st := tvStateAt(t, mux, clock, london(2026, 12, 2, 7, 0)); st["state"] != "counting" || st["reason"] != "lead" {
		t.Errorf("next morning 07:00: want the lead-in back, got %v %v", st["state"], st["reason"])
	}
}

func TestLead_BlockKeepsItAndRejectsAnythingElse(t *testing.T) {
	mux, _ := leadTV(t, "last_quarter", true)
	_, st := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", nil)
	found := false
	for _, b := range st["blocks"].([]any) {
		if m := b.(map[string]any); m["id"] == "school-run" {
			found = m["lead"] == "last_quarter"
		}
	}
	if !found {
		t.Errorf("want School run saved with lead last_quarter, got %v", st["blocks"])
	}
	if w, _ := tvDo(t, mux, "PUT", "/machines/front-room-tv/tv/blocks/school-run", schoolRunWithLead("soon"), nil); w.Code != http.StatusBadRequest {
		t.Errorf("lead soon: want 400, got %d", w.Code)
	}
}

// Overnight the TV is usually still locked from the evening. Unlocking it in
// the morning, before or during the lead-in, lets the lead-in run: only an
// action while the lead-in is showing replaces it.
func TestLead_UnlockingALockedTVDoesntCancelIt(t *testing.T) {
	mux, clock := leadTV(t, "last_quarter", true)
	tvDo(t, mux, "POST", "/machines/front-room-tv/tv/lock", "", nil)
	*clock = london(2026, 12, 1, 6, 30)
	tvDo(t, mux, "POST", "/machines/front-room-tv/tv/unlock", "", nil)
	if st := tvStateAt(t, mux, clock, london(2026, 12, 1, 7, 0)); st["state"] != "counting" || st["reason"] != "lead" {
		t.Errorf("unlocked at 06:30, 07:00: want the lead-in, got %v %v", st["state"], st["reason"])
	}
}
