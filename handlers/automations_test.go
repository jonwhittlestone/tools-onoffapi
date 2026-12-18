package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"

	"github.com/jonwhittlestone/tools-onoffapi/models"
)

// memHA is an in-memory haClient: service calls change the state the way
// Home Assistant would, and err makes every call fail (HA down).
type memHA struct {
	mu        sync.Mutex
	states    map[string]string
	bright    map[string]int // 0–255, lights only
	lagBright int            // reads that still return the old brightness after a change
	oldBright map[string]int
	calls     []string
	err       error
}

func (m *memHA) Entity(ctx context.Context, entityID string) (haEntity, error) {
	st, err := m.State(ctx, entityID)
	if err != nil {
		return haEntity{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if old, ok := m.oldBright[entityID]; ok && m.lagBright > 0 {
		m.lagBright--
		return haEntity{State: st, Brightness: old}, nil
	}
	return haEntity{State: st, Brightness: m.bright[entityID]}, nil
}

// CallData handles light.turn_on with brightness_pct (the only use).
func (m *memHA) CallData(_ context.Context, domain, service string, data map[string]any) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	e, _ := data["entity_id"].(string)
	pct, _ := data["brightness_pct"].(int)
	m.calls = append(m.calls, domain+"."+service+" "+e+" brightness_pct="+strconv.Itoa(pct))
	if m.bright == nil {
		m.bright = map[string]int{}
	}
	m.oldBright = map[string]int{e: m.bright[e]}
	m.states[e] = "on"
	m.bright[e] = (pct*255 + 50) / 100
	return nil
}

func (m *memHA) State(_ context.Context, entityID string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return "", m.err
	}
	st, ok := m.states[entityID]
	if !ok {
		return "", errors.New("404")
	}
	return st, nil
}

func (m *memHA) Call(_ context.Context, domain, service, entityID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	m.calls = append(m.calls, domain+"."+service+" "+entityID)
	switch service {
	case "toggle":
		if m.states[entityID] == "on" {
			m.states[entityID] = "off"
		} else {
			m.states[entityID] = "on"
		}
	case "turn_on":
		m.states[entityID] = "on"
	case "turn_off":
		m.states[entityID] = "off"
	}
	return nil
}

func newMemHA() *memHA {
	return &memHA{states: map[string]string{
		"switch.downstairs_study_study_lamp":    "off",
		"script.office_climate_1h":              "off",
		"switch.office_climate_sonoff_s60zbtpg": "on",
		"light.smart_multicolor_bulb":           "off",
	}}
}

const testAPIKey = "k3y"

// automationsServer is the real wiring: routes behind RequireAPIKey.
// ha may be nil (HA_TOKEN unset).
func automationsServer(ha haClient) http.Handler {
	mux := http.NewServeMux()
	NewAutomationHandler(models.NewAutomationStore(), ha).RegisterRoutes(mux)
	return RequireAPIKey(testAPIKey, mux)
}

func doAutomations(t *testing.T, h http.Handler, method, path string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

var withKey = map[string]string{"X-API-Key": testAPIKey}

// The auth gap: RequireAPIKey used to treat any path outside /machines and
// /network-mode as a public static asset.
func TestAutomations_RequireTheAPIKey(t *testing.T) {
	h := automationsServer(newMemHA())
	for _, c := range []struct{ method, path string }{
		{"GET", "/automations"},
		{"POST", "/automations/study-lamp/toggle"},
	} {
		if w := doAutomations(t, h, c.method, c.path, nil); w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without a key: expected 401, got %d", c.method, c.path, w.Code)
		}
		if w := doAutomations(t, h, c.method, c.path, map[string]string{"X-API-Key": "wrong"}); w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s with a wrong key: expected 401, got %d", c.method, c.path, w.Code)
		}
		if w := doAutomations(t, h, c.method, c.path, map[string]string{"X-Device-Token": "tv-secret"}); w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s with a TV device token: expected 401, got %d", c.method, c.path, w.Code)
		}
	}
}

func TestAutomations_ToggleWithoutKeyDoesNotCallHA(t *testing.T) {
	ha := newMemHA()
	doAutomations(t, automationsServer(ha), "POST", "/automations/study-lamp/toggle", nil)
	if len(ha.calls) != 0 {
		t.Fatalf("HA was called without a key: %v", ha.calls)
	}
}

type automationJSON struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	EntityID string `json:"entity_id"`
	Domain   string `json:"domain"`
	State    string `json:"state"`
}

func TestListAutomations_WithStates(t *testing.T) {
	w := doAutomations(t, automationsServer(newMemHA()), "GET", "/automations", withKey)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body)
	}
	var got []automationJSON
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := []automationJSON{
		{"study-lamp", "Study Lamp", "switch.downstairs_study_study_lamp", "switch", "off"},
		{"office-climate-1h", "Office Climate 1H", "script.office_climate_1h", "script", "off"},
		{"office-climate", "Office Climate", "switch.office_climate_sonoff_s60zbtpg", "switch", "on"},
		{"living-room-bulb", "Living Room Bulb", "light.smart_multicolor_bulb", "light", "off"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d automations: %+v", len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("position %d: expected %+v, got %+v", i, want[i], got[i])
		}
	}
}

func TestListAutomations_HADownStillRenders(t *testing.T) {
	ha := newMemHA()
	ha.err = errors.New("connection refused")
	w := doAutomations(t, automationsServer(ha), "GET", "/automations", withKey)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 when HA is down, got %d", w.Code)
	}
	var got []automationJSON
	json.Unmarshal(w.Body.Bytes(), &got) //nolint:errcheck
	if len(got) != 4 {
		t.Fatalf("expected all 4 automations, got %d", len(got))
	}
	for _, a := range got {
		if a.State != "unavailable" {
			t.Errorf("%s: expected unavailable, got %q", a.ID, a.State)
		}
	}
}

func TestListAutomations_NotConfigured(t *testing.T) {
	w := doAutomations(t, automationsServer(nil), "GET", "/automations", withKey)
	var got []automationJSON
	json.Unmarshal(w.Body.Bytes(), &got) //nolint:errcheck
	if w.Code != http.StatusOK || len(got) != 4 || got[0].State != "unavailable" {
		t.Fatalf("expected 200 with unavailable states, got %d %s", w.Code, w.Body)
	}
}

func TestToggleAutomation_UnknownID(t *testing.T) {
	w := doAutomations(t, automationsServer(newMemHA()), "POST", "/automations/switch.downstairs_study_study_lamp/toggle", withKey)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}

func TestToggleAutomation_NotConfigured(t *testing.T) {
	w := doAutomations(t, automationsServer(nil), "POST", "/automations/study-lamp/toggle", withKey)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", w.Code)
	}
}

func TestToggleAutomation_HADown(t *testing.T) {
	ha := newMemHA()
	ha.err = errors.New("timeout")
	w := doAutomations(t, automationsServer(ha), "POST", "/automations/study-lamp/toggle", withKey)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", w.Code)
	}
}

func TestToggleAutomation_Switch(t *testing.T) {
	ha := newMemHA()
	w := doAutomations(t, automationsServer(ha), "POST", "/automations/study-lamp/toggle", withKey)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body)
	}
	var got automationJSON
	json.Unmarshal(w.Body.Bytes(), &got) //nolint:errcheck
	if got.ID != "study-lamp" || got.State != "on" {
		t.Errorf("expected study-lamp on, got %+v", got)
	}
	if len(ha.calls) != 1 || ha.calls[0] != "switch.toggle switch.downstairs_study_study_lamp" {
		t.Errorf("calls = %v", ha.calls)
	}
}

func TestToggleAutomation_ScriptStartsThenStops(t *testing.T) {
	ha := newMemHA()
	h := automationsServer(ha)
	doAutomations(t, h, "POST", "/automations/office-climate-1h/toggle", withKey)
	w := doAutomations(t, h, "POST", "/automations/office-climate-1h/toggle", withKey)
	var got automationJSON
	json.Unmarshal(w.Body.Bytes(), &got) //nolint:errcheck
	// (a third call, the aircon plug off, is TestStoppingTheClimateScriptTurnsTheAirconOff)
	want := []string{"script.turn_on script.office_climate_1h", "script.turn_off script.office_climate_1h"}
	if len(ha.calls) < 2 || ha.calls[0] != want[0] || ha.calls[1] != want[1] {
		t.Errorf("calls = %v, want %v", ha.calls, want)
	}
	if got.State != "off" {
		t.Errorf("expected the script stopped, got %q", got.State)
	}
}

func TestToggleAutomation_GetIsNotAllowed(t *testing.T) {
	ha := newMemHA()
	w := doAutomations(t, automationsServer(ha), "GET", "/automations/study-lamp/toggle", withKey)
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected 405, got %d", w.Code)
	}
	if len(ha.calls) != 0 {
		t.Errorf("a GET toggled: %v", ha.calls)
	}
}

func TestToggleAutomation_Light(t *testing.T) {
	ha := newMemHA()
	w := doAutomations(t, automationsServer(ha), "POST", "/automations/living-room-bulb/toggle", withKey)
	var got automationJSON
	json.Unmarshal(w.Body.Bytes(), &got) //nolint:errcheck
	if w.Code != http.StatusOK || got.State != "on" {
		t.Fatalf("expected 200 on, got %d %+v", w.Code, got)
	}
	if len(ha.calls) != 1 || ha.calls[0] != "light.toggle light.smart_multicolor_bulb" {
		t.Errorf("calls = %v", ha.calls)
	}
}
