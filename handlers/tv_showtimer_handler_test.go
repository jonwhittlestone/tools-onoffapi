package handlers

import (
	"net/http"
	"testing"
)

// Feature 16: a session can show its timer only for the last 25%. The server
// sends the threshold (seconds left) fixed at start; the TV hides the box above it.

func TestShowTimer_LastQuarterReportsAQuarterWhileCounting(t *testing.T) {
	mux, clock := newMovingTVHandler(t, london(2026, 12, 1, 17, 0))
	w, out := tvDo(t, mux, "POST", "/machines/front-room-tv/tv/start", `{"duration":"1h","show_timer":"last_quarter"}`, nil)
	if w.Code != http.StatusOK || out["show_from_secs"] != float64(900) {
		t.Fatalf("start 1h last_quarter: want 200 with show_from_secs 900, got %d %v", w.Code, out)
	}
	*clock = london(2026, 12, 1, 17, 30)
	if _, st := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", deviceHeaders); st["show_from_secs"] != float64(900) {
		t.Errorf("17:30: want show_from_secs 900, got %v", st["show_from_secs"])
	}
}

func TestShowTimer_WholeOrMissingSendsNothing(t *testing.T) {
	for _, body := range []string{`{"duration":"1h"}`, `{"duration":"1h","show_timer":"whole"}`} {
		mux, _ := newMovingTVHandler(t, london(2026, 12, 1, 17, 0))
		if w, out := tvDo(t, mux, "POST", "/machines/front-room-tv/tv/start", body, nil); w.Code != http.StatusOK {
			t.Fatalf("%s: want 200, got %d", body, w.Code)
		} else if _, ok := out["show_from_secs"]; ok {
			t.Errorf("%s: want no show_from_secs, got %v", body, out["show_from_secs"])
		}
	}
}

func TestShowTimer_AddKeepsTheThreshold(t *testing.T) {
	mux, clock := newMovingTVHandler(t, london(2026, 12, 1, 17, 0))
	tvDo(t, mux, "POST", "/machines/front-room-tv/tv/start", `{"duration":"1h","show_timer":"last_quarter"}`, nil)
	*clock = london(2026, 12, 1, 17, 50)
	tvDo(t, mux, "POST", "/machines/front-room-tv/tv/add", `{"duration":"15m"}`, nil)
	if _, st := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", deviceHeaders); st["show_from_secs"] != float64(900) {
		t.Errorf("after ＋15: want show_from_secs still 900, got %v", st["show_from_secs"])
	}
}

func TestShowTimer_ClearedByAFreshStartAndUnlock(t *testing.T) {
	mux, _ := newMovingTVHandler(t, london(2026, 12, 1, 17, 0))
	tvDo(t, mux, "POST", "/machines/front-room-tv/tv/start", `{"duration":"1h","show_timer":"last_quarter"}`, nil)
	if _, out := tvDo(t, mux, "POST", "/machines/front-room-tv/tv/start", `{"duration":"30m"}`, nil); out["show_from_secs"] != nil {
		t.Errorf("a fresh whole-time start: want no show_from_secs, got %v", out["show_from_secs"])
	}
	tvDo(t, mux, "POST", "/machines/front-room-tv/tv/start", `{"duration":"1h","show_timer":"last_quarter"}`, nil)
	tvDo(t, mux, "POST", "/machines/front-room-tv/tv/unlock", "", nil)
	// ＋15 on an idle TV is a fresh start, shown the whole time.
	if _, out := tvDo(t, mux, "POST", "/machines/front-room-tv/tv/add", `{"duration":"15m"}`, nil); out["show_from_secs"] != nil {
		t.Errorf("unlock then ＋15: want no show_from_secs, got %v", out["show_from_secs"])
	}
}

func TestShowTimer_RejectsAnythingElse(t *testing.T) {
	mux, _ := newMovingTVHandler(t, london(2026, 12, 1, 17, 0))
	if w, _ := tvDo(t, mux, "POST", "/machines/front-room-tv/tv/start", `{"duration":"1h","show_timer":"half"}`, nil); w.Code != http.StatusBadRequest {
		t.Errorf("show_timer half: want 400, got %d", w.Code)
	}
	if _, st := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", nil); st["state"] != "idle" {
		t.Errorf("a rejected start must not start anything, got %v", st["state"])
	}
}
