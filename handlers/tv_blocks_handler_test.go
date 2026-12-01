package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

const bedtimeJSON = `{"purpose":"Bedtime","start":"18:30","end":"05:30","days":[0,1,2,3,4,5,6],"enabled":true}`

func TestTVBlocks_PostThenStateLocksAtNight(t *testing.T) {
	_, mux := newClockedTVHandler(t, london(2026, 11, 28, 21, 0))
	w, out := tvDo(t, mux, "POST", "/machines/front-room-tv/tv/blocks", bedtimeJSON, nil)
	if w.Code != http.StatusCreated || out["id"] == "" || out["purpose"] != "Bedtime" {
		t.Fatalf("POST block: want 201 with the new block, got %d %v", w.Code, out)
	}
	_, st := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", deviceHeaders)
	if st["state"] != "locked" || st["reason"] != "block" || st["purpose"] != "Bedtime" || st["block_ends"] != "2026-11-29T05:30:00Z" {
		t.Errorf("21:00: want locked by Bedtime until 05:30, got %v", st)
	}
	blocks, _ := st["blocks"].([]any)
	if len(blocks) != 3 { // seeded Midday + School run, + Bedtime
		t.Errorf("want 2 blocks in the reply, got %v", st["blocks"])
	}
	bt, _ := st["bedtime"].(map[string]any)
	if bt["start"] != "18:30" || bt["end"] != "05:30" || bt["enabled"] != true {
		t.Errorf("want the legacy bedtime for the v0.1 app, got %v", st["bedtime"])
	}
}

func TestTVBlocks_PutAndDelete(t *testing.T) {
	_, mux := newClockedTVHandler(t, london(2026, 11, 28, 12, 0))
	_, st := tvDo(t, mux, "GET", "/machines/front-room-tv/tv/state", "", nil)
	blocks, _ := st["blocks"].([]any)
	if len(blocks) != 2 {
		t.Fatalf("want the seeded Midday and School run blocks in the dashboard read, got %v", st["blocks"])
	}
	mid := blocks[0].(map[string]any) // Midday is seeded first
	id := mid["id"].(string)

	body := `{"purpose":"Midday","start":"11:00","end":"14:00","days":[0,1,2,3,4,5,6],"enabled":true}`
	if w, out := tvDo(t, mux, "PUT", "/machines/front-room-tv/tv/blocks/"+id, body, nil); w.Code != http.StatusOK || out["state"] != "locked" || out["purpose"] != "Midday" {
		t.Errorf("PUT enabling Midday at 12:00: want 200 and locked, got %d %v", w.Code, out)
	}
	if w, out := tvDo(t, mux, "DELETE", "/machines/front-room-tv/tv/blocks/"+id, "", nil); w.Code != http.StatusOK || out["state"] != "idle" {
		t.Errorf("DELETE Midday: want 200 and idle, got %d %v", w.Code, out)
	}
}

func TestTVBlocks_BadRequests(t *testing.T) {
	_, mux := newClockedTVHandler(t, t0)
	for _, body := range []string{
		`nope`,
		`{"purpose":"x","start":"25:00","end":"05:30","days":[1],"enabled":true}`,
		`{"purpose":"x","start":"18:30","end":"05:30","days":[],"enabled":true}`,
		`{"purpose":"","start":"18:30","end":"05:30","days":[1],"enabled":true}`,
	} {
		if w, _ := tvDo(t, mux, "POST", "/machines/front-room-tv/tv/blocks", body, nil); w.Code != http.StatusBadRequest {
			t.Errorf("POST %s: want 400, got %d", body, w.Code)
		}
	}
	if w, _ := tvDo(t, mux, "PUT", "/machines/front-room-tv/tv/blocks/nope", bedtimeJSON, nil); w.Code != http.StatusNotFound {
		t.Errorf("PUT unknown block: want 404, got %d", w.Code)
	}
	if w, _ := tvDo(t, mux, "DELETE", "/machines/front-room-tv/tv/blocks/nope", "", nil); w.Code != http.StatusNotFound {
		t.Errorf("DELETE unknown block: want 404, got %d", w.Code)
	}
	if w, _ := tvDo(t, mux, "POST", "/machines/doylestone02/tv/blocks", bedtimeJSON, nil); w.Code != http.StatusUnprocessableEntity {
		t.Errorf("POST on a non-TV: want 422, got %d", w.Code)
	}
}

// Bedtime is a block now: the old endpoint is gone.
func TestTVBedtime_EndpointRemoved(t *testing.T) {
	_, mux := newClockedTVHandler(t, t0)
	if w, _ := tvDo(t, mux, "PUT", "/machines/front-room-tv/tv/bedtime", `{"start":"18:30","end":"05:30","enabled":true}`, nil); w.Code != http.StatusNotFound && w.Code != http.StatusMethodNotAllowed {
		t.Errorf("PUT /tv/bedtime: want 404/405, got %d", w.Code)
	}
}

// A TV's device token opens only its two doors, never the block editor.
func TestRequireAPIKey_DeviceTokenCannotEditBlocks(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	handler := RequireAPIKey("secret", inner)
	for _, c := range []struct{ method, path string }{
		{http.MethodPost, "/machines/front-room-tv/tv/blocks"},
		{http.MethodPut, "/machines/front-room-tv/tv/blocks/abc"},
		{http.MethodDelete, "/machines/front-room-tv/tv/blocks/abc"},
	} {
		req := httptest.NewRequest(c.method, c.path, nil)
		req.Header.Set("X-Device-Token", testTVToken)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s with a device token: want 401, got %d", c.method, c.path, w.Code)
		}
	}
}
