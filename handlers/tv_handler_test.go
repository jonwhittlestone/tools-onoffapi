package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jonwhittlestone/tools-onoffapi/models"
)

const testTVToken = "test-device-token"
const testLivingRoomToken = "test-living-room-token"

// newTVTestHandler wires a handler with in-memory TV state and session log.
// FRONT_ROOM_TV_TOKEN is read when the seed store is built, so set it first.
func newTVTestHandler(t *testing.T) (*MachineHandler, *http.ServeMux) {
	t.Helper()
	t.Setenv("FRONT_ROOM_TV_TOKEN", testTVToken)
	t.Setenv("LIVING_ROOM_TV_TOKEN", testLivingRoomToken)
	h := NewMachineHandler(models.NewStore())
	h.tvStore = newTVStore("")
	h.sessionLog = newSessionLog("")
	h.lockImages = newLockImageStore(t.TempDir())
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)
	return h, mux
}

func tvDo(t *testing.T, mux *http.ServeMux, method, path, body string, headers map[string]string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w, out
}

var deviceHeaders = map[string]string{"X-Device-Token": testTVToken}

// --- GET /tv/state ---

func TestTVState_NotFound(t *testing.T) {
	_, mux := newTVTestHandler(t)
	w, _ := tvDo(t, mux, "GET", "/machines/unknown/tv/state", "", nil)
	if w.Code != http.StatusNotFound {
		t.Errorf("want 404, got %d", w.Code)
	}
}

func TestTVState_NotATV(t *testing.T) {
	_, mux := newTVTestHandler(t)
	w, _ := tvDo(t, mux, "GET", "/machines/doylestone02/tv/state", "", nil)
	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("want 422 for a non-TV machine, got %d", w.Code)
	}
}

func TestTVState_DeviceTokenIdle(t *testing.T) {
	_, mux := newTVTestHandler(t)
	w, out := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", deviceHeaders)
	if w.Code != http.StatusOK || out["state"] != "idle" {
		t.Errorf("want 200 idle, got %d %v", w.Code, out)
	}
}

func TestTVState_WrongDeviceToken(t *testing.T) {
	_, mux := newTVTestHandler(t)
	w, _ := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", map[string]string{"X-Device-Token": "nope"})
	if w.Code != http.StatusUnauthorized {
		t.Errorf("want 401, got %d", w.Code)
	}
}

// The living-room TV reads its own state with its own token.
func TestTVState_LivingRoomOwnToken(t *testing.T) {
	_, mux := newTVTestHandler(t)
	w, out := tvDo(t, mux, "GET", "/machines/living-room-tv/tv/state", "", map[string]string{"X-Device-Token": testLivingRoomToken})
	if w.Code != http.StatusOK || out["state"] != "idle" {
		t.Errorf("want 200 idle, got %d %v", w.Code, out)
	}
}

// Each TV's token opens only its own state: neither TV can read the other's.
func TestTVState_TokensDoNotCrossTVs(t *testing.T) {
	_, mux := newTVTestHandler(t)
	cases := []struct{ path, token string }{
		{"/machines/living-room-tv/tv/state", testTVToken},
		{"/machines/front-room-tv/tv/state", testLivingRoomToken},
	}
	for _, c := range cases {
		w, _ := tvDo(t, mux, "GET", c.path, "", map[string]string{"X-Device-Token": c.token})
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s with the other TV's token: want 401, got %d", c.path, w.Code)
		}
	}
}

// A START on one TV leaves the other idle.
func TestTV_StateIsPerTV(t *testing.T) {
	_, mux := newTVTestHandler(t)
	tvDo(t, mux, "POST", "/machines/living-room-tv/tv/start", `{"duration":"30m"}`, nil)
	_, front := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", deviceHeaders)
	_, living := tvDo(t, mux, "GET", "/machines/living-room-tv/tv/state", "", map[string]string{"X-Device-Token": testLivingRoomToken})
	if front["state"] != "idle" || living["state"] != "counting" {
		t.Errorf("want front idle and living counting, got %v and %v", front["state"], living["state"])
	}
}

// An unset token in .env must never mean "any token works".
func TestTVState_UnconfiguredTokenRejectsEverything(t *testing.T) {
	t.Setenv("FRONT_ROOM_TV_TOKEN", "")
	h := NewMachineHandler(models.NewStore())
	h.tvStore = newTVStore("")
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)
	w, _ := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", map[string]string{"X-Device-Token": "anything"})
	if w.Code != http.StatusUnauthorized {
		t.Errorf("want 401 with no token configured, got %d", w.Code)
	}
}

// Device polls are the heartbeat; dashboard reads (API key, no device token)
// show it but don't count as the TV being online.
func TestTVState_HeartbeatFromDevicePollsOnly(t *testing.T) {
	_, mux := newTVTestHandler(t)

	_, before := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", nil)
	if before["online"] != false {
		t.Errorf("dashboard read before any poll: want online=false, got %v", before["online"])
	}

	tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", deviceHeaders)

	_, after := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", nil)
	if after["online"] != true || after["last_seen"] == nil {
		t.Errorf("after a device poll: want online=true with last_seen, got %v", after)
	}
}

// --- dashboard actions ---

func TestTVStart_Counts(t *testing.T) {
	_, mux := newTVTestHandler(t)
	w, _ := tvDo(t, mux, "POST", "/machines/front-room-tv/tv/start", `{"duration":"30m"}`, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", w.Code)
	}
	_, out := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", deviceHeaders)
	if out["state"] != "counting" {
		t.Errorf("want counting, got %v", out)
	}
	if secs, _ := out["remaining_secs"].(float64); secs < 1795 || secs > 1800 {
		t.Errorf("want ~1800s left, got %v", out["remaining_secs"])
	}
}

func TestTVStart_BadDuration(t *testing.T) {
	_, mux := newTVTestHandler(t)
	for _, body := range []string{`{}`, `{"duration":"soon"}`, `not json`} {
		w, _ := tvDo(t, mux, "POST", "/machines/front-room-tv/tv/start", body, nil)
		if w.Code != http.StatusBadRequest {
			t.Errorf("body %q: want 400, got %d", body, w.Code)
		}
	}
}

func TestTVAdd_ExtendsAndUpdatesSessionLog(t *testing.T) {
	h, mux := newTVTestHandler(t)
	tvDo(t, mux, "POST", "/machines/front-room-tv/tv/start", `{"duration":"30m"}`, nil)
	w, _ := tvDo(t, mux, "POST", "/machines/front-room-tv/tv/add", `{"duration":"15m"}`, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", w.Code)
	}
	_, out := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", deviceHeaders)
	if secs, _ := out["remaining_secs"].(float64); secs < 2695 || secs > 2700 {
		t.Errorf("want ~2700s left, got %v", out["remaining_secs"])
	}
	logged := h.sessionLog.list("front-room-tv", "", noBound, noBound, time.Now())
	if len(logged) != 1 || logged[0].PlannedSecs != 45*60 {
		t.Errorf("want one session planned 45m, got %+v", logged)
	}
}

func TestTVLock_LocksAndEndsSession(t *testing.T) {
	h, mux := newTVTestHandler(t)
	tvDo(t, mux, "POST", "/machines/front-room-tv/tv/start", `{"duration":"30m"}`, nil)
	w, _ := tvDo(t, mux, "POST", "/machines/front-room-tv/tv/lock", "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", w.Code)
	}
	_, out := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", deviceHeaders)
	if out["state"] != "locked" {
		t.Errorf("want locked, got %v", out)
	}
	logged := h.sessionLog.list("front-room-tv", "", noBound, noBound, time.Now())
	if len(logged) != 1 || logged[0].Outcome != "stopped" {
		t.Errorf("want the session stopped early, got %+v", logged)
	}
}

func TestTVUnlock_GoesIdle(t *testing.T) {
	_, mux := newTVTestHandler(t)
	tvDo(t, mux, "POST", "/machines/front-room-tv/tv/lock", "", nil)
	w, _ := tvDo(t, mux, "POST", "/machines/front-room-tv/tv/unlock", "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", w.Code)
	}
	_, out := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", deviceHeaders)
	if out["state"] != "idle" {
		t.Errorf("want idle, got %v", out)
	}
}

func TestTVActions_NotATV(t *testing.T) {
	_, mux := newTVTestHandler(t)
	for _, a := range []string{"start", "add", "lock", "unlock"} {
		w, _ := tvDo(t, mux, "POST", "/machines/doylestone02/tv/"+a, `{"duration":"5m"}`, nil)
		if w.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s on a non-TV: want 422, got %d", a, w.Code)
		}
	}
}

// --- the machine record ---

func TestTVMachine_FlagSetAndTokenNeverSerialised(t *testing.T) {
	_, mux := newTVTestHandler(t)
	req := httptest.NewRequest("GET", "/machines/front-room-tv", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", w.Code)
	}
	if strings.Contains(w.Body.String(), testTVToken) {
		t.Fatal("device token leaked in GET /machines/front-room-tv")
	}
	var m map[string]any
	json.Unmarshal(w.Body.Bytes(), &m)
	if m["has_tv_screentime"] != true {
		t.Errorf("want has_tv_screentime=true, got %v", m["has_tv_screentime"])
	}
}

// --- middleware: the device token opens exactly one door ---

func TestRequireAPIKey_DeviceTokenOpensOnlyTheTVsTwoDoors(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	mw := RequireAPIKey("secret", inner)

	cases := []struct {
		method, path string
		want         int
	}{
		{"GET", "/machines/front-room-tv/tv/state", http.StatusOK},        // handler checks the token itself
		{"POST", "/machines/front-room-tv/tv/code-unlock", http.StatusOK}, // the second, and last, door
		{"POST", "/machines/front-room-tv/tv/unlock", http.StatusUnauthorized},
		{"PUT", "/machines/front-room-tv/tv/bedtime", http.StatusUnauthorized},
		{"GET", "/machines/front-room-tv/tv/code-unlock", http.StatusUnauthorized},
		{"POST", "/machines/front-room-tv/tv/state", http.StatusUnauthorized},
		{"GET", "/machines", http.StatusUnauthorized},
		{"POST", "/machines/doylestone02/shutdown", http.StatusUnauthorized},
		{"GET", "/machines/front-room-tv/tv/state/extra", http.StatusUnauthorized},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, c.path, nil)
		req.Header.Set("X-Device-Token", "whatever")
		w := httptest.NewRecorder()
		mw.ServeHTTP(w, req)
		if w.Code != c.want {
			t.Errorf("%s %s with device token: want %d, got %d", c.method, c.path, c.want, w.Code)
		}
	}
}

func TestTVState_ReplyCarriesTotalSecs(t *testing.T) {
	_, mux := newTVTestHandler(t)
	tvDo(t, mux, "POST", "/machines/front-room-tv/tv/start", `{"duration":"1h"}`, nil)
	_, out := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", deviceHeaders)
	if out["total_secs"] != float64(3600) {
		t.Errorf("want total_secs 3600, got %v", out["total_secs"])
	}
}
