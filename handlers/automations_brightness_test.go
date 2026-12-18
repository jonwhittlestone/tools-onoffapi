package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jonwhittlestone/tools-onoffapi/models"
)

type brightJSON struct {
	ID         string `json:"id"`
	State      string `json:"state"`
	Dimmable   bool   `json:"dimmable"`
	Brightness int    `json:"brightness"`
}

func postBrightness(t *testing.T, h http.Handler, id, body string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest("POST", "/automations/"+id+"/brightness", bytes.NewBufferString(body))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func brightServer(ha haClient) http.Handler {
	mux := http.NewServeMux()
	h := NewAutomationHandler(models.NewAutomationStore(), ha)
	h.poll = time.Millisecond
	h.RegisterRoutes(mux)
	return RequireAuth(testAPIKey, testAutomationsToken, mux)
}

func TestListAutomations_BrightnessAndDimmable(t *testing.T) {
	ha := newMemHA()
	ha.states["light.smart_multicolor_bulb"] = "on"
	ha.bright = map[string]int{"light.smart_multicolor_bulb": 128}
	w := doAutomations(t, brightServer(ha), "GET", "/automations", withKey)
	var got []brightJSON
	json.Unmarshal(w.Body.Bytes(), &got) //nolint:errcheck
	byID := map[string]brightJSON{}
	for _, a := range got {
		byID[a.ID] = a
	}
	if b := byID["living-room-bulb"]; !b.Dimmable || b.Brightness != 50 {
		t.Errorf("bulb = %+v, want dimmable at 50%%", b)
	}
	if s := byID["study-lamp"]; s.Dimmable || s.Brightness != 0 {
		t.Errorf("a plug isn't dimmable: %+v", s)
	}
}

func TestListAutomations_OffBulbHasNoBrightness(t *testing.T) {
	ha := newMemHA() // bulb off
	ha.bright = map[string]int{"light.smart_multicolor_bulb": 128}
	w := doAutomations(t, brightServer(ha), "GET", "/automations", withKey)
	var got []brightJSON
	json.Unmarshal(w.Body.Bytes(), &got) //nolint:errcheck
	for _, a := range got {
		if a.ID == "living-room-bulb" && (!a.Dimmable || a.Brightness != 0) {
			t.Errorf("off bulb = %+v, want dimmable with no level", a)
		}
	}
}

func TestSetBrightness_TurnsOnAtTheLevel(t *testing.T) {
	for _, pct := range []int{25, 50, 100} {
		ha := newMemHA() // bulb off: a level turns it on
		w := postBrightness(t, brightServer(ha), "living-room-bulb", `{"percent":`+itoa(pct)+`}`, withKey)
		if w.Code != http.StatusOK {
			t.Fatalf("%d%%: %d %s", pct, w.Code, w.Body)
		}
		var got brightJSON
		json.Unmarshal(w.Body.Bytes(), &got) //nolint:errcheck
		if got.State != "on" || got.Brightness != pct {
			t.Errorf("%d%%: answered %+v", pct, got)
		}
		want := "light.turn_on light.smart_multicolor_bulb brightness_pct=" + itoa(pct)
		if len(ha.calls) != 1 || ha.calls[0] != want {
			t.Errorf("%d%%: calls %v, want %q", pct, ha.calls, want)
		}
	}
}

func TestSetBrightness_BadRequests(t *testing.T) {
	h := brightServer(newMemHA())
	for _, c := range []struct {
		id, body string
		want     int
	}{
		{"living-room-bulb", `{"percent":0}`, http.StatusBadRequest},
		{"living-room-bulb", `{"percent":101}`, http.StatusBadRequest},
		{"living-room-bulb", `nope`, http.StatusBadRequest},
		{"study-lamp", `{"percent":50}`, http.StatusUnprocessableEntity}, // a plug
		{"office-climate-1h", `{"percent":50}`, http.StatusUnprocessableEntity},
		{"nope", `{"percent":50}`, http.StatusNotFound},
	} {
		if w := postBrightness(t, h, c.id, c.body, withKey); w.Code != c.want {
			t.Errorf("%s %s: got %d, want %d", c.id, c.body, w.Code, c.want)
		}
	}
}

func TestSetBrightness_HADownOrUnconfigured(t *testing.T) {
	ha := newMemHA()
	ha.err = errors.New("down")
	if w := postBrightness(t, brightServer(ha), "living-room-bulb", `{"percent":50}`, withKey); w.Code != http.StatusServiceUnavailable {
		t.Errorf("HA down: %d", w.Code)
	}
	if w := postBrightness(t, brightServer(nil), "living-room-bulb", `{"percent":50}`, withKey); w.Code != http.StatusServiceUnavailable {
		t.Errorf("unconfigured: %d", w.Code)
	}
}

// The bulb reports its new level late, like the toggle case.
func TestSetBrightness_WaitsForTheNewLevel(t *testing.T) {
	ha := newMemHA()
	ha.states["light.smart_multicolor_bulb"] = "on"
	ha.bright = map[string]int{"light.smart_multicolor_bulb": 255}
	ha.lagBright = 3
	w := postBrightness(t, brightServer(ha), "living-room-bulb", `{"percent":25}`, withKey)
	var got brightJSON
	json.Unmarshal(w.Body.Bytes(), &got) //nolint:errcheck
	if got.Brightness != 25 {
		t.Errorf("answered %d%%, want 25%% once HA reports it", got.Brightness)
	}
}

func TestSetBrightness_AuthDoors(t *testing.T) {
	h := brightServer(newMemHA())
	if w := postBrightness(t, h, "living-room-bulb", `{"percent":50}`, nil); w.Code != http.StatusUnauthorized {
		t.Errorf("no key: %d", w.Code)
	}
	if w := postBrightness(t, h, "living-room-bulb", `{"percent":50}`, withAutomationsToken); w.Code != http.StatusOK {
		t.Errorf("scoped token (Kindle): %d", w.Code)
	}
	if w := doAutomations(t, h, "GET", "/automations/living-room-bulb/brightness", withAutomationsToken); w.Code != http.StatusUnauthorized {
		t.Errorf("scoped token GET brightness: %d", w.Code)
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

