package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHAClient_EntityParsesBrightness(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/states/light.smart_multicolor_bulb":
			fmt.Fprint(w, `{"entity_id":"light.smart_multicolor_bulb","state":"on","attributes":{"brightness":128,"friendly_name":"Bulb"}}`)
		case "/api/states/switch.plug":
			fmt.Fprint(w, `{"entity_id":"switch.plug","state":"off","attributes":{}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	c := newHAClient(srv.URL, "t")
	e, err := c.Entity(context.Background(), "light.smart_multicolor_bulb")
	if err != nil || e.State != "on" || e.Brightness != 128 {
		t.Errorf("Entity = %+v, %v; want on, 128", e, err)
	}
	e, err = c.Entity(context.Background(), "switch.plug")
	if err != nil || e.State != "off" || e.Brightness != 0 {
		t.Errorf("Entity = %+v, %v; want off, 0", e, err)
	}
	if st, _ := c.State(context.Background(), "light.smart_multicolor_bulb"); st != "on" {
		t.Errorf("State still works: got %q", st)
	}
}

func TestHAClient_CallDataSendsTheWholeBody(t *testing.T) {
	var path string
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		if r.Header.Get("Authorization") != "Bearer t" || r.Header.Get("Content-Type") != "application/json" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		json.NewDecoder(r.Body).Decode(&body) //nolint:errcheck
		w.Write([]byte(`[]`))                 //nolint:errcheck
	}))
	t.Cleanup(srv.Close)
	err := newHAClient(srv.URL, "t").CallData(context.Background(), "light", "turn_on",
		map[string]any{"entity_id": "light.smart_multicolor_bulb", "brightness_pct": 50})
	if err != nil {
		t.Fatal(err)
	}
	if path != "/api/services/light/turn_on" || body["entity_id"] != "light.smart_multicolor_bulb" || body["brightness_pct"] != float64(50) {
		t.Errorf("path %q body %v", path, body)
	}
}

func TestPct255(t *testing.T) {
	for b, want := range map[int]int{0: 0, 1: 0, 3: 1, 64: 25, 128: 50, 191: 75, 255: 100} {
		if got := pct255(b); got != want {
			t.Errorf("pct255(%d) = %d, want %d", b, got, want)
		}
	}
}
