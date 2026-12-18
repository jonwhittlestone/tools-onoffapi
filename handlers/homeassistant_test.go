package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fakeHA plays Home Assistant's REST API: it checks the Bearer token,
// serves /api/states/{entity_id} from a map and records service calls.
type fakeHA struct {
	token  string
	states map[string]string
	calls  []string // "domain/service entity_id"
	status int      // non-zero: answer every request with this status
}

func (f *fakeHA) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer "+f.token {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if f.status != 0 {
		w.WriteHeader(f.status)
		return
	}
	var domain, service, entity string
	switch {
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/states/"):
		entity = strings.TrimPrefix(r.URL.Path, "/api/states/")
		st, ok := f.states[entity]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		fmt.Fprintf(w, `{"entity_id":%q,"state":%q,"attributes":{}}`, entity, st)
	case r.Method == http.MethodPost && servicePath(r.URL.Path, &domain, &service):
		var body struct {
			EntityID string `json:"entity_id"`
		}
		if r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(r.Body).Decode(&body) != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		f.calls = append(f.calls, domain+"/"+service+" "+body.EntityID)
		w.Write([]byte(`[]`)) //nolint:errcheck
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// servicePath splits /api/services/{domain}/{service}.
func servicePath(p string, domain, service *string) bool {
	rest, ok := strings.CutPrefix(p, "/api/services/")
	if !ok {
		return false
	}
	*domain, *service, ok = strings.Cut(rest, "/")
	return ok && *domain != "" && *service != ""
}

func newFakeHA(t *testing.T) (*fakeHA, *httptest.Server) {
	t.Helper()
	f := &fakeHA{token: "t0k", states: map[string]string{
		"switch.downstairs_study_study_lamp":    "off",
		"script.office_climate_1h":              "on",
		"switch.office_climate_sonoff_s60zbtpg": "off",
	}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, srv
}

func TestHAClient_State(t *testing.T) {
	_, srv := newFakeHA(t)
	c := newHAClient(srv.URL, "t0k")
	got, err := c.State(context.Background(), "script.office_climate_1h")
	if err != nil || got != "on" {
		t.Fatalf("State = %q, %v; want on", got, err)
	}
}

func TestHAClient_TrailingSlashInURL(t *testing.T) {
	_, srv := newFakeHA(t)
	c := newHAClient(srv.URL+"/", "t0k")
	if _, err := c.State(context.Background(), "switch.downstairs_study_study_lamp"); err != nil {
		t.Fatalf("State with a trailing slash in HA_URL: %v", err)
	}
}

func TestHAClient_WrongTokenIsAnError(t *testing.T) {
	_, srv := newFakeHA(t)
	c := newHAClient(srv.URL, "wrong")
	if _, err := c.State(context.Background(), "script.office_climate_1h"); err == nil {
		t.Fatal("expected an error for a 401")
	}
	if err := c.Call(context.Background(), "switch", "toggle", "switch.downstairs_study_study_lamp"); err == nil {
		t.Fatal("expected an error for a 401")
	}
}

func TestHAClient_UnknownEntityIsAnError(t *testing.T) {
	_, srv := newFakeHA(t)
	c := newHAClient(srv.URL, "t0k")
	if _, err := c.State(context.Background(), "light.nowhere"); err == nil {
		t.Fatal("expected an error for a 404")
	}
}

func TestHAClient_Call(t *testing.T) {
	f, srv := newFakeHA(t)
	c := newHAClient(srv.URL, "t0k")
	if err := c.Call(context.Background(), "switch", "toggle", "switch.downstairs_study_study_lamp"); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 1 || f.calls[0] != "switch/toggle switch.downstairs_study_study_lamp" {
		t.Fatalf("calls = %v", f.calls)
	}
}

func TestHAClient_ServerErrorIsAnError(t *testing.T) {
	f, srv := newFakeHA(t)
	f.status = http.StatusInternalServerError
	c := newHAClient(srv.URL, "t0k")
	if err := c.Call(context.Background(), "script", "turn_on", "script.office_climate_1h"); err == nil {
		t.Fatal("expected an error for a 500")
	}
}

func TestHAClient_DefaultTimeoutIsTwoSeconds(t *testing.T) {
	if got := newHAClient("http://x", "t").http.Timeout; got != 2*time.Second {
		t.Fatalf("timeout = %v, want 2s", got)
	}
}

func TestHAClient_TimesOut(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
	}))
	t.Cleanup(slow.Close)
	c := newHAClient(slow.URL, "t0k")
	c.http.Timeout = 50 * time.Millisecond
	start := time.Now()
	if _, err := c.State(context.Background(), "switch.downstairs_study_study_lamp"); err == nil {
		t.Fatal("expected a timeout error")
	}
	if time.Since(start) > 250*time.Millisecond {
		t.Fatalf("took %v: the timeout didn't apply", time.Since(start))
	}
}

func TestHAClient_Unreachable(t *testing.T) {
	c := newHAClient("http://127.0.0.1:1", "t0k")
	if _, err := c.State(context.Background(), "switch.downstairs_study_study_lamp"); err == nil {
		t.Fatal("expected an error when HA is down")
	}
}
