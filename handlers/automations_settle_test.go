package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/jonwhittlestone/tools-onoffapi/models"
)

// laggyHA is memHA whose states change late, like the real Matter and Zigbee
// plugs: after a service call, the next `lag` reads still return the old state.
type laggyHA struct {
	*memHA
	lag     int
	pending int
	old     map[string]string
}

func (l *laggyHA) Call(ctx context.Context, domain, service, entityID string) error {
	l.mu.Lock()
	l.old = map[string]string{entityID: l.states[entityID]}
	l.pending = l.lag
	l.mu.Unlock()
	return l.memHA.Call(ctx, domain, service, entityID)
}

func (l *laggyHA) State(ctx context.Context, entityID string) (string, error) {
	l.mu.Lock()
	if old, ok := l.old[entityID]; ok && l.pending > 0 {
		l.pending--
		l.mu.Unlock()
		return old, nil
	}
	l.mu.Unlock()
	return l.memHA.State(ctx, entityID)
}

func settleServer(ha haClient) http.Handler {
	mux := http.NewServeMux()
	h := NewAutomationHandler(models.NewAutomationStore(), ha)
	h.poll = time.Millisecond
	h.RegisterRoutes(mux)
	return RequireAPIKey(testAPIKey, mux)
}

func toggleState(t *testing.T, h http.Handler, id string) string {
	t.Helper()
	w := doAutomations(t, h, "POST", "/automations/"+id+"/toggle", withKey)
	if w.Code != http.StatusOK {
		t.Fatalf("toggle %s: %d %s", id, w.Code, w.Body)
	}
	var got automationJSON
	json.Unmarshal(w.Body.Bytes(), &got) //nolint:errcheck
	return got.State
}

// Found live: the lamp was on, a toggle answered "on" (stale), and the
// dashboard showed the wrong state.
func TestToggle_WaitsForHAToReportTheChange(t *testing.T) {
	ha := &laggyHA{memHA: newMemHA(), lag: 3}
	h := settleServer(ha)
	if got := toggleState(t, h, "study-lamp"); got != "on" {
		t.Errorf("off → toggle answered %q, want on", got)
	}
	if got := toggleState(t, h, "study-lamp"); got != "off" {
		t.Errorf("on → toggle answered %q, want off", got)
	}
}

func TestToggle_GivesUpWaitingAfterTheSettleTime(t *testing.T) {
	ha := &laggyHA{memHA: newMemHA(), lag: 1 << 30} // never reports the change
	mux := http.NewServeMux()
	ah := NewAutomationHandler(models.NewAutomationStore(), ha)
	ah.poll, ah.settle = time.Millisecond, 30*time.Millisecond
	ah.RegisterRoutes(mux)
	start := time.Now()
	w := doAutomations(t, RequireAPIKey(testAPIKey, mux), "POST", "/automations/study-lamp/toggle", withKey)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 even if HA is slow to report, got %d", w.Code)
	}
	if time.Since(start) > 500*time.Millisecond {
		t.Errorf("waited %v: the settle limit didn't apply", time.Since(start))
	}
}

func TestDefaultSettleIsTwoSeconds(t *testing.T) {
	h := NewAutomationHandler(models.NewAutomationStore(), nil)
	if h.settle != 2*time.Second || h.poll <= 0 {
		t.Errorf("settle %v, poll %v", h.settle, h.poll)
	}
}

// Found live: stopping OFFICE CLIMATE 1H stopped the script but left the
// aircon plug on, because the script's own "off" step never ran.
func TestStoppingTheClimateScriptTurnsTheAirconOff(t *testing.T) {
	ha := newMemHA()
	ha.states["switch.office_climate_sonoff_s60zbtpg"] = "off"
	h := settleServer(ha)

	toggleState(t, h, "office-climate-1h")                    // start
	ha.states["switch.office_climate_sonoff_s60zbtpg"] = "on" // the script's first step
	if got := toggleState(t, h, "office-climate-1h"); got != "off" {
		t.Errorf("stop answered %q", got)
	}
	want := []string{
		"script.turn_on script.office_climate_1h",
		"script.turn_off script.office_climate_1h",
		"switch.turn_off switch.office_climate_sonoff_s60zbtpg",
	}
	if len(ha.calls) != len(want) {
		t.Fatalf("calls = %v, want %v", ha.calls, want)
	}
	for i := range want {
		if ha.calls[i] != want[i] {
			t.Errorf("call %d = %q, want %q", i, ha.calls[i], want[i])
		}
	}
	if ha.states["switch.office_climate_sonoff_s60zbtpg"] != "off" {
		t.Error("the aircon was left on")
	}
}

func TestStartingTheClimateScriptDoesNotTouchTheSwitch(t *testing.T) {
	ha := newMemHA()
	toggleState(t, settleServer(ha), "office-climate-1h")
	if len(ha.calls) != 1 || ha.calls[0] != "script.turn_on script.office_climate_1h" {
		t.Errorf("calls = %v", ha.calls)
	}
}
