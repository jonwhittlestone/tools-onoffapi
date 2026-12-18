package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jonwhittlestone/tools-onoffapi/models"
)

// AutomationHandler serves Home Assistant favourites as onoffapi's second
// entity (Feature 19). ha is nil when HA_URL or HA_TOKEN isn't set.
type AutomationHandler struct {
	store *models.AutomationStore
	ha    haClient
	// After a service call, HA reports the new state a moment later (the
	// plugs confirm over Matter/Zigbee). toggle re-reads every poll, for up
	// to settle, until the state changes.
	settle, poll time.Duration
}

// automationView is the JSON shape of one automation with its live state.
// Lights are Dimmable; Brightness is their level in percent while on.
type automationView struct {
	models.Automation
	Domain     string `json:"domain"`
	State      string `json:"state"`
	Dimmable   bool   `json:"dimmable,omitempty"`
	Brightness int    `json:"brightness,omitempty"`
}

// newView builds the JSON for a, from HA's view of the entity (zero e: unknown).
func newView(a models.Automation, e haEntity) automationView {
	v := automationView{Automation: a, Domain: a.Domain(), State: e.State, Dimmable: a.Domain() == "light"}
	if v.State == "" {
		v.State = stateUnavailable
	}
	if v.Dimmable && v.State == "on" {
		v.Brightness = pct255(e.Brightness)
	}
	return v
}

// pct255 turns HA's 0–255 brightness into a rounded percentage.
func pct255(b int) int { return (b*100 + 127) / 255 }

// stateUnavailable is what a card shows when HA can't be asked.
const stateUnavailable = "unavailable"

// NewAutomationHandler wires the handler to an HA client (nil: not configured).
func NewAutomationHandler(store *models.AutomationStore, ha haClient) *AutomationHandler {
	return &AutomationHandler{store: store, ha: ha, settle: 2 * time.Second, poll: 150 * time.Millisecond}
}

// NewAutomationHandlerForHA builds the real client from HA_URL and HA_TOKEN.
// With either one empty, the automations list still renders, as unavailable.
func NewAutomationHandlerForHA(store *models.AutomationStore, haURL, haToken string) *AutomationHandler {
	if haURL == "" || haToken == "" {
		return NewAutomationHandler(store, nil)
	}
	return NewAutomationHandler(store, newHAClient(haURL, haToken))
}

// RegisterRoutes mounts GET /automations, POST /automations/{id}/toggle and
// POST /automations/{id}/brightness (lights only, Feature 20).
func (h *AutomationHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /automations", h.list)
	mux.HandleFunc("POST /automations/{id}/toggle", h.toggle)
	mux.HandleFunc("POST /automations/{id}/brightness", h.brightness)
}

// list asks HA for every state in parallel; one slow or dead entity only
// turns its own card "unavailable".
func (h *AutomationHandler) list(w http.ResponseWriter, r *http.Request) {
	all := h.store.GetAll()
	out := make([]automationView, len(all))
	var wg sync.WaitGroup
	for i, a := range all {
		out[i] = newView(a, haEntity{})
		if h.ha == nil {
			continue
		}
		wg.Add(1)
		go func(i int, a models.Automation) {
			defer wg.Done()
			if e, err := h.ha.Entity(r.Context(), a.EntityID); err == nil {
				out[i] = newView(a, e)
			}
		}(i, a)
	}
	wg.Wait()
	writeJSON(w, http.StatusOK, out)
}

// settled re-reads the entity until its state differs from before, or the
// settle time runs out, and returns the latest state it saw.
func (h *AutomationHandler) settled(ctx context.Context, entityID, before string) string {
	deadline := time.Now().Add(h.settle)
	for {
		st, err := h.ha.State(ctx, entityID)
		if err != nil {
			st = stateUnavailable
		}
		if st != before || !time.Now().Before(deadline) {
			return st
		}
		select {
		case <-ctx.Done():
			return st
		case <-time.After(h.poll):
		}
	}
}

// toggle reads the current state (a script needs it to choose start or
// stop), calls the matching service, then returns the state after it.
func (h *AutomationHandler) toggle(w http.ResponseWriter, r *http.Request) {
	a, ok := h.store.GetByID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "automation not found")
		return
	}
	if h.ha == nil {
		writeError(w, http.StatusServiceUnavailable, "home assistant is not configured")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	state, err := h.ha.State(ctx, a.EntityID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "home assistant: "+err.Error())
		return
	}
	service, err := models.ToggleService(a.Domain(), state)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := h.ha.Call(ctx, a.Domain(), service, a.EntityID); err != nil {
		writeError(w, http.StatusServiceUnavailable, "home assistant: "+err.Error())
		return
	}
	if service == "turn_off" && a.StopTurnsOff != "" {
		d, _, _ := strings.Cut(a.StopTurnsOff, ".")
		if err := h.ha.Call(ctx, d, "turn_off", a.StopTurnsOff); err != nil {
			writeError(w, http.StatusServiceUnavailable, "home assistant: stopped, but "+a.StopTurnsOff+" is still on: "+err.Error())
			return
		}
	}
	after := h.settled(ctx, a.EntityID, state)
	e := haEntity{State: after}
	if a.Domain() == "light" && after == "on" {
		if got, err := h.ha.Entity(ctx, a.EntityID); err == nil && got.State == "on" {
			e = got
		}
	}
	writeJSON(w, http.StatusOK, newView(a, e))
}

// brightness sets a light's level: {"percent": 1–100}. light.turn_on with
// brightness_pct also turns it on. It waits, like toggle, for HA to report
// the new level.
func (h *AutomationHandler) brightness(w http.ResponseWriter, r *http.Request) {
	a, ok := h.store.GetByID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "automation not found")
		return
	}
	var body struct {
		Percent int `json:"percent"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Percent < 1 || body.Percent > 100 {
		writeError(w, http.StatusBadRequest, "percent must be 1–100")
		return
	}
	if a.Domain() != "light" {
		writeError(w, http.StatusUnprocessableEntity, a.Name+" can't be dimmed")
		return
	}
	if h.ha == nil {
		writeError(w, http.StatusServiceUnavailable, "home assistant is not configured")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	data := map[string]any{"entity_id": a.EntityID, "brightness_pct": body.Percent}
	if err := h.ha.CallData(ctx, "light", "turn_on", data); err != nil {
		writeError(w, http.StatusServiceUnavailable, "home assistant: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, newView(a, h.settledLevel(ctx, a.EntityID, body.Percent)))
}

// settledLevel re-reads a light until it's on at about pct (±1), or the
// settle time runs out, and returns the latest reading.
func (h *AutomationHandler) settledLevel(ctx context.Context, entityID string, pct int) haEntity {
	deadline := time.Now().Add(h.settle)
	for {
		e, err := h.ha.Entity(ctx, entityID)
		if err != nil {
			e = haEntity{State: stateUnavailable}
		}
		if d := pct255(e.Brightness) - pct; (e.State == "on" && d >= -1 && d <= 1) || !time.Now().Before(deadline) {
			return e
		}
		select {
		case <-ctx.Done():
			return e
		case <-time.After(h.poll):
		}
	}
}
