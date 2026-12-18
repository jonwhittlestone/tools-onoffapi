package handlers

import (
	"context"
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
type automationView struct {
	models.Automation
	Domain string `json:"domain"`
	State  string `json:"state"`
}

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

// RegisterRoutes mounts GET /automations and POST /automations/{id}/toggle.
func (h *AutomationHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /automations", h.list)
	mux.HandleFunc("POST /automations/{id}/toggle", h.toggle)
}

// list asks HA for every state in parallel; one slow or dead entity only
// turns its own card "unavailable".
func (h *AutomationHandler) list(w http.ResponseWriter, r *http.Request) {
	all := h.store.GetAll()
	out := make([]automationView, len(all))
	var wg sync.WaitGroup
	for i, a := range all {
		out[i] = automationView{Automation: a, Domain: a.Domain(), State: stateUnavailable}
		if h.ha == nil {
			continue
		}
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if st, err := h.ha.State(r.Context(), out[i].EntityID); err == nil {
				out[i].State = st
			}
		}(i)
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
	writeJSON(w, http.StatusOK, automationView{Automation: a, Domain: a.Domain(), State: after})
}
