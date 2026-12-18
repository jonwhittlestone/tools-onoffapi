package models

import "testing"

// The allowlist is the security boundary for Feature 19: onoffapi can only
// ever touch the Home Assistant entities seeded here.
func TestAutomationStore_SeedsTheAllowlist(t *testing.T) {
	s := NewAutomationStore()
	want := []Automation{
		{ID: "study-lamp", Name: "Study Lamp", EntityID: "switch.downstairs_study_study_lamp"},
		// Stopping the 1-hour script skips its own "off" step, so onoffapi
		// turns the aircon plug off itself (found in the live smoke test).
		{ID: "office-climate-1h", Name: "Office Climate 1H", EntityID: "script.office_climate_1h", StopTurnsOff: "switch.office_climate_sonoff_s60zbtpg"},
		{ID: "office-climate", Name: "Office Climate", EntityID: "switch.office_climate_sonoff_s60zbtpg"},
		{ID: "living-room-bulb", Name: "Living Room Bulb", EntityID: "light.smart_multicolor_bulb"}, // Tapo, Matter
	}
	got := s.GetAll()
	if len(got) != len(want) {
		t.Fatalf("expected %d automations, got %d", len(want), len(got))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("position %d: expected %+v, got %+v", i, want[i], got[i])
		}
	}
}

func TestAutomationStore_GetAllReturnsACopy(t *testing.T) {
	s := NewAutomationStore()
	s.GetAll()[0].EntityID = "light.somewhere_else"
	if a, _ := s.GetByID("study-lamp"); a.EntityID != "switch.downstairs_study_study_lamp" {
		t.Errorf("caller changed the allowlist: %q", a.EntityID)
	}
}

func TestAutomationStore_GetByID(t *testing.T) {
	s := NewAutomationStore()
	a, ok := s.GetByID("office-climate-1h")
	if !ok || a.EntityID != "script.office_climate_1h" {
		t.Errorf("expected office-climate-1h → script.office_climate_1h, got %+v, %v", a, ok)
	}
	if _, ok := s.GetByID("light.anything"); ok {
		t.Error("an entity ID is not an automation ID: expected not found")
	}
	if _, ok := s.GetByID("nope"); ok {
		t.Error("expected unknown id not found")
	}
}

func TestAutomation_Domain(t *testing.T) {
	cases := map[string]string{
		"switch.downstairs_study_study_lamp": "switch",
		"script.office_climate_1h":           "script",
		"nodot":                              "nodot",
	}
	for entity, want := range cases {
		if got := (Automation{EntityID: entity}).Domain(); got != want {
			t.Errorf("Domain(%q) = %q, want %q", entity, got, want)
		}
	}
}

func TestToggleService(t *testing.T) {
	cases := []struct {
		domain, state, want string
	}{
		{"light", "on", "toggle"},
		{"light", "off", "toggle"},
		{"switch", "off", "toggle"},
		{"fan", "on", "toggle"},
		{"input_boolean", "off", "toggle"},
		{"automation", "on", "toggle"},
		{"script", "off", "turn_on"}, // idle script: start it
		{"script", "on", "turn_off"}, // running script: stop it
		{"script", "unavailable", "turn_on"},
	}
	for _, c := range cases {
		got, err := ToggleService(c.domain, c.state)
		if err != nil || got != c.want {
			t.Errorf("ToggleService(%q, %q) = %q, %v; want %q", c.domain, c.state, got, err, c.want)
		}
	}
}

func TestToggleService_UnsupportedDomain(t *testing.T) {
	for _, d := range []string{"lock", "climate", "sensor", "shell_command", ""} {
		if _, err := ToggleService(d, "off"); err == nil {
			t.Errorf("ToggleService(%q) should be refused", d)
		}
	}
}

// Every seeded entity must be one we know how to toggle.
func TestAutomationStore_EverySeedIsToggleable(t *testing.T) {
	for _, a := range NewAutomationStore().GetAll() {
		if _, err := ToggleService(a.Domain(), "off"); err != nil {
			t.Errorf("%s (%s): %v", a.ID, a.EntityID, err)
		}
	}
}

// StopTurnsOff must name an entity that can be switched off.
func TestAutomationStore_StopTurnsOffIsASwitch(t *testing.T) {
	for _, a := range NewAutomationStore().GetAll() {
		if a.StopTurnsOff == "" {
			continue
		}
		if a.Domain() != "script" {
			t.Errorf("%s: StopTurnsOff only makes sense on a script", a.ID)
		}
		if d := (Automation{EntityID: a.StopTurnsOff}).Domain(); d != "switch" && d != "light" && d != "fan" && d != "input_boolean" {
			t.Errorf("%s: can't turn off %q", a.ID, a.StopTurnsOff)
		}
	}
}
