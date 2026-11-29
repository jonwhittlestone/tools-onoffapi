package handlers

import (
	"testing"
	"time"
)

// Nov 2026: Fri 27, Sat 28, Sun 29 (GMT). Helpers come from tvbedtime_test.go.

var weekend = []time.Weekday{time.Saturday, time.Sunday}

func TestBlock_Validate(t *testing.T) {
	good := tvBlock{Purpose: "Midday", Start: "11:00", End: "14:00", Days: weekend, Enabled: true}
	if err := good.validate(); err != nil {
		t.Fatalf("good block rejected: %v", err)
	}
	bad := []tvBlock{
		{Purpose: "x", Start: "11", End: "14:00", Days: weekend},
		{Purpose: "x", Start: "11:00", End: "25:00", Days: weekend},
		{Purpose: "x", Start: "11:00", End: "11:00", Days: weekend},
		{Purpose: "x", Start: "11:00", End: "14:00", Days: nil},
		{Purpose: "x", Start: "11:00", End: "14:00", Days: []time.Weekday{7}},
		{Purpose: "  ", Start: "11:00", End: "14:00", Days: weekend},
	}
	for _, b := range bad {
		if b.validate() == nil {
			t.Errorf("want an error for %+v", b)
		}
	}
}

func TestBlock_ActiveOnItsDaysOnly(t *testing.T) {
	b := tvBlock{Purpose: "Midday", Start: "11:00", End: "14:00", Days: weekend, Enabled: true}
	cases := []struct {
		at     time.Time
		active bool
	}{
		{london(2026, 11, 27, 12, 0), false}, // Friday
		{london(2026, 11, 28, 10, 59), false},
		{london(2026, 11, 28, 11, 0), true}, // Saturday
		{london(2026, 11, 28, 13, 59), true},
		{london(2026, 11, 28, 14, 0), false},
		{london(2026, 11, 29, 12, 0), true}, // Sunday
	}
	for _, c := range cases {
		end, ok := b.activeEnd(c.at)
		if ok != c.active {
			t.Errorf("%s: want active=%v, got %v", c.at.Format("Mon 15:04"), c.active, ok)
		}
		if ok && !end.Equal(london(c.at.Year(), c.at.Month(), c.at.Day(), 14, 0)) {
			t.Errorf("%s: want end 14:00 that day, got %s", c.at.Format("Mon 15:04"), end)
		}
	}
}

// A window spanning midnight belongs to the day it starts: Friday's 19:30 → 06:00
// covers Friday night and Saturday morning, but not Thursday night's tail on Friday.
func TestBlock_SpansMidnightBelongsToStartDay(t *testing.T) {
	b := tvBlock{Purpose: "Bedtime", Start: "19:30", End: "06:00", Days: []time.Weekday{time.Friday}, Enabled: true}
	cases := []struct {
		at     time.Time
		active bool
		end    time.Time
	}{
		{london(2026, 11, 27, 5, 0), false, time.Time{}}, // Fri morning = Thursday's night
		{london(2026, 11, 27, 19, 30), true, london(2026, 11, 28, 6, 0)},
		{london(2026, 11, 28, 0, 30), true, london(2026, 11, 28, 6, 0)}, // Sat 00:30
		{london(2026, 11, 28, 6, 0), false, time.Time{}},
		{london(2026, 11, 28, 20, 0), false, time.Time{}}, // Sat night: not a Friday
	}
	for _, c := range cases {
		end, ok := b.activeEnd(c.at)
		if ok != c.active || (ok && !end.Equal(c.end)) {
			t.Errorf("%s: want (%v, %s), got (%v, %s)", c.at.Format("Mon 15:04"), c.active, c.end, ok, end)
		}
	}
}

// 11:00 in June is 10:00 UTC.
func TestBlock_FollowsBST(t *testing.T) {
	b := tvBlock{Purpose: "Midday", Start: "11:00", End: "14:00", Days: allWeek, Enabled: true}
	if _, ok := b.activeEnd(time.Date(2026, 6, 15, 9, 45, 0, 0, time.UTC)); ok {
		t.Error("10:45 BST: want inactive")
	}
	if _, ok := b.activeEnd(time.Date(2026, 6, 15, 10, 15, 0, 0, time.UTC)); !ok {
		t.Error("11:15 BST: want active")
	}
}

func TestBlock_DisabledNeverActive(t *testing.T) {
	b := tvBlock{Purpose: "Midday", Start: "11:00", End: "14:00", Days: allWeek, Enabled: false}
	if _, ok := b.activeEnd(london(2026, 11, 28, 12, 0)); ok {
		t.Error("disabled block: want inactive")
	}
}
