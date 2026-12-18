package models

import (
	"fmt"
	"strings"
)

// Automation is a Home Assistant entity that onoffapi may toggle (Feature 19).
// ID is onoffapi's own slug; EntityID is Home Assistant's. Requests only ever
// name the ID, so the allowlist below is the security boundary: no request
// can pick an entity or a service.
type Automation struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	EntityID string `json:"entity_id"`
	// StopTurnsOff is an entity to switch off when this script is stopped
	// mid-run: stopping a script skips its remaining steps, including its own
	// "off" at the end.
	StopTurnsOff string `json:"stop_turns_off,omitempty"`
}

// Domain is the part of the entity ID before the dot ("switch", "script").
func (a Automation) Domain() string {
	d, _, _ := strings.Cut(a.EntityID, ".")
	return d
}

// ToggleService picks the HA service that flips an entity's current state.
// Most domains have a native toggle; a script "toggles" by starting when
// idle and stopping when running.
func ToggleService(domain, state string) (string, error) {
	switch domain {
	case "light", "switch", "fan", "input_boolean", "automation":
		return "toggle", nil
	case "script":
		if state == "on" {
			return "turn_off", nil
		}
		return "turn_on", nil
	}
	return "", fmt.Errorf("unsupported domain %q", domain)
}

// AutomationStore is the fixed allowlist. It's read-only after seeding, so
// it needs no lock.
type AutomationStore struct {
	list []Automation
}

// NewAutomationStore seeds the Home Assistant favourites on doylestone66,
// plus the living-room bulb (added by Jon, 2026-12-18).
// To add one: find its entity ID (`make ha-entities`), add a line, redeploy.
func NewAutomationStore() *AutomationStore {
	return &AutomationStore{list: []Automation{
		{ID: "study-lamp", Name: "Study Lamp", EntityID: "switch.downstairs_study_study_lamp"},                                                            // Matter plug
		{ID: "office-climate-1h", Name: "Office Climate 1H", EntityID: "script.office_climate_1h", StopTurnsOff: "switch.office_climate_sonoff_s60zbtpg"}, // plug on, 1 h, off
		{ID: "office-climate", Name: "Office Climate", EntityID: "switch.office_climate_sonoff_s60zbtpg"},                                                 // Zigbee plug (aircon)
		{ID: "living-room-bulb", Name: "Living Room Bulb", EntityID: "light.smart_multicolor_bulb"},                                                       // Tapo multicolour bulb, Matter
	}}
}

// GetAll returns a copy of the list, in dashboard order.
func (s *AutomationStore) GetAll() []Automation {
	return append([]Automation(nil), s.list...)
}

// GetByID looks an automation up by onoffapi's ID.
func (s *AutomationStore) GetByID(id string) (Automation, bool) {
	for _, a := range s.list {
		if a.ID == id {
			return a, true
		}
	}
	return Automation{}, false
}
