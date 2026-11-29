package handlers

import (
	"net/http"
	"testing"
	"time"
)

// newClockedTVHandler pins the handler's clock (h.now) so bedtime is testable.
func newClockedTVHandler(t *testing.T, at time.Time) (*MachineHandler, *http.ServeMux) {
	t.Helper()
	t.Setenv("TV_PARENT_CODE", "LEFT,LEFT,RIGHT,UP,DOWN")
	h, mux := newTVTestHandler(t)
	h.now = func() time.Time { return at }
	return h, mux
}

func TestTVBedtime_PutThenStateLocksAtNight(t *testing.T) {
	_, mux := newClockedTVHandler(t, london(2026, 11, 28, 21, 0))
	w, _ := tvDo(t, mux, "PUT", "/machines/front-room-tv/tv/bedtime", `{"start":"18:30","end":"05:30","enabled":true}`, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("PUT bedtime: want 200, got %d", w.Code)
	}
	_, out := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", deviceHeaders)
	if out["state"] != "locked" || out["reason"] != "block" {
		t.Errorf("21:00: want locked for bedtime, got %v", out)
	}
	bt, _ := out["bedtime"].(map[string]any)
	if bt["start"] != "18:30" || bt["end"] != "05:30" || bt["enabled"] != true {
		t.Errorf("want the bedtime echoed back, got %v", out["bedtime"])
	}
}

func TestTVBedtime_PutRejectsBadTimes(t *testing.T) {
	_, mux := newClockedTVHandler(t, t0)
	for _, body := range []string{`{"start":"25:00","end":"05:30","enabled":true}`, `{"start":"18:30"}`, `nope`} {
		if w, _ := tvDo(t, mux, "PUT", "/machines/front-room-tv/tv/bedtime", body, nil); w.Code != http.StatusBadRequest {
			t.Errorf("body %s: want 400, got %d", body, w.Code)
		}
	}
}

func TestTVBedtime_PutOnNonTV(t *testing.T) {
	_, mux := newClockedTVHandler(t, t0)
	w, _ := tvDo(t, mux, "PUT", "/machines/doylestone02/tv/bedtime", `{"start":"18:30","end":"05:30","enabled":true}`, nil)
	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("want 422, got %d", w.Code)
	}
}

func TestTVState_RevAndUnlockOverrideInReply(t *testing.T) {
	_, mux := newClockedTVHandler(t, london(2026, 11, 29, 5, 0))
	tvDo(t, mux, "PUT", "/machines/front-room-tv/tv/bedtime", `{"start":"18:30","end":"05:30","enabled":true}`, nil)
	tvDo(t, mux, "POST", "/machines/front-room-tv/tv/unlock", "", nil)
	_, out := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", deviceHeaders)
	if out["state"] != "idle" || out["rev"] != float64(2) || out["override_until"] != "2026-11-29T05:30:00Z" {
		t.Errorf("want idle, rev 2, override until 05:30 (the block's end), got %v", out)
	}
}

// The code is the TV's secret: sent with device polls, never in dashboard reads.
func TestTVState_ParentCodeOnlyForTheTV(t *testing.T) {
	_, mux := newClockedTVHandler(t, t0)
	_, device := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", deviceHeaders)
	if device["parent_code"] != "LEFT,LEFT,RIGHT,UP,DOWN" {
		t.Errorf("device poll: want parent_code, got %v", device["parent_code"])
	}
	_, dash := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", nil)
	if _, ok := dash["parent_code"]; ok {
		t.Errorf("dashboard read must not include parent_code, got %v", dash["parent_code"])
	}
}

func TestTVCodeUnlock_FromTheTV(t *testing.T) {
	h, mux := newClockedTVHandler(t, london(2026, 11, 28, 20, 42))
	tvDo(t, mux, "POST", "/machines/front-room-tv/tv/start", `{"duration":"10m"}`, nil)
	tvDo(t, mux, "POST", "/machines/front-room-tv/tv/lock", "", nil)

	w, _ := tvDo(t, mux, "POST", "/machines/front-room-tv/tv/code-unlock", "", deviceHeaders)
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", w.Code)
	}
	_, out := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", nil)
	if out["state"] != "idle" || out["code_unlocked_at"] != "2026-11-28T20:42:00Z" {
		t.Errorf("dashboard should see idle + code_unlocked_at, got %v", out)
	}
	_ = h
}

// Only the TV can report a code unlock — the dashboard has UNLOCK for that.
func TestTVCodeUnlock_NeedsTheDeviceToken(t *testing.T) {
	_, mux := newClockedTVHandler(t, t0)
	if w, _ := tvDo(t, mux, "POST", "/machines/front-room-tv/tv/code-unlock", "", nil); w.Code != http.StatusUnauthorized {
		t.Errorf("no device token: want 401, got %d", w.Code)
	}
	if w, _ := tvDo(t, mux, "POST", "/machines/front-room-tv/tv/code-unlock", "", map[string]string{"X-Device-Token": "nope"}); w.Code != http.StatusUnauthorized {
		t.Errorf("wrong device token: want 401, got %d", w.Code)
	}
}
