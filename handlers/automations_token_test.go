package handlers

import (
	"net/http"
	"testing"

	"github.com/jonwhittlestone/tools-onoffapi/models"
)

const testAutomationsToken = "kindle-t0k"

// scopedServer wires machines, automations and the network-mode route
// behind RequireAuth with both the API key and the automations token.
func scopedServer(ha haClient, automationsToken string) http.Handler {
	mux := http.NewServeMux()
	NewMachineHandler(models.NewStore()).RegisterRoutes(mux)
	NewAutomationHandler(models.NewAutomationStore(), ha).RegisterRoutes(mux)
	return RequireAuth(testAPIKey, automationsToken, mux)
}

var withAutomationsToken = map[string]string{"X-Automations-Token": testAutomationsToken}

func TestAutomationsToken_OpensItsTwoDoors(t *testing.T) {
	ha := newMemHA()
	h := scopedServer(ha, testAutomationsToken)
	if w := doAutomations(t, h, "GET", "/automations", withAutomationsToken); w.Code != http.StatusOK {
		t.Errorf("GET /automations: expected 200, got %d", w.Code)
	}
	if w := doAutomations(t, h, "POST", "/automations/study-lamp/toggle", withAutomationsToken); w.Code != http.StatusOK {
		t.Errorf("POST toggle: expected 200, got %d", w.Code)
	}
	if len(ha.calls) != 1 {
		t.Errorf("expected one HA call, got %v", ha.calls)
	}
}

func TestAutomationsToken_WrongTokenIs401(t *testing.T) {
	h := scopedServer(newMemHA(), testAutomationsToken)
	w := doAutomations(t, h, "GET", "/automations", map[string]string{"X-Automations-Token": "guess"})
	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}
}

// The token must not open anything else: no machines, no TV doors.
func TestAutomationsToken_OpensNothingElse(t *testing.T) {
	h := scopedServer(newMemHA(), testAutomationsToken)
	for _, c := range []struct{ method, path string }{
		{"GET", "/machines"},
		{"GET", "/machines/doylestone02"},
		{"POST", "/machines/doylestone02/shutdown"},
		{"POST", "/machines/doylestone02/wake"},
		{"GET", "/network-mode"},
		{"GET", "/machines/front-room-tv/tv/state"},
		{"POST", "/machines/front-room-tv/tv/code-unlock"},
		{"GET", "/automations/study-lamp/toggle"},
		{"POST", "/automations"},
	} {
		w := doAutomations(t, h, c.method, c.path, withAutomationsToken)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s with the automations token: expected 401, got %d", c.method, c.path, w.Code)
		}
	}
}

// With AUTOMATIONS_TOKEN unset, an empty header mustn't match an empty secret.
func TestAutomationsToken_UnsetOpensNothing(t *testing.T) {
	h := scopedServer(newMemHA(), "")
	for _, hdr := range []map[string]string{
		{"X-Automations-Token": ""},
		{"X-Automations-Token": "anything"},
	} {
		if w := doAutomations(t, h, "GET", "/automations", hdr); w.Code != http.StatusUnauthorized {
			t.Errorf("token %q with AUTOMATIONS_TOKEN unset: expected 401, got %d", hdr["X-Automations-Token"], w.Code)
		}
	}
}

func TestAutomationsToken_APIKeyStillWorks(t *testing.T) {
	h := scopedServer(newMemHA(), testAutomationsToken)
	if w := doAutomations(t, h, "GET", "/automations", withKey); w.Code != http.StatusOK {
		t.Errorf("API key on /automations: expected 200, got %d", w.Code)
	}
	if w := doAutomations(t, h, "GET", "/machines", withKey); w.Code != http.StatusOK {
		t.Errorf("API key on /machines: expected 200, got %d", w.Code)
	}
}
