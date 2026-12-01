package handlers

import (
	"strings"
	"testing"
)

// Feature 15: what the TV shows when it locks — the default lock, or a
// COUNT-US-DOWN style countdown with a purpose, a length and optional audio.

func TestLockScreen_Validate(t *testing.T) {
	good := []tvLockScreen{
		{},                // missing → default
		{Kind: "default"}, // explicit default
		{Kind: "countdown", Purpose: "Let's leave for school", Minutes: 30, Audio: true},
		{Kind: "countdown", Purpose: "Bath time", Minutes: 10},
		{Kind: "countdown", Purpose: strings.Repeat("x", 60), Minutes: 60},
	}
	for _, ls := range good {
		if err := ls.validate(); err != nil {
			t.Errorf("%+v rejected: %v", ls, err)
		}
	}
	bad := []tvLockScreen{
		{Kind: "fireworks"},
		{Kind: "countdown", Purpose: "", Minutes: 30},
		{Kind: "countdown", Purpose: "   ", Minutes: 30},
		{Kind: "countdown", Purpose: strings.Repeat("x", 61), Minutes: 30},
		{Kind: "countdown", Purpose: "School", Minutes: 0},
		{Kind: "countdown", Purpose: "School", Minutes: 15},
		{Kind: "countdown", Purpose: "School", Minutes: 90},
	}
	for _, ls := range bad {
		if ls.validate() == nil {
			t.Errorf("want an error for %+v", ls)
		}
	}
}

func TestLockScreen_MissingReadsAsDefault(t *testing.T) {
	if got := (tvLockScreen{}).normal(); got.Kind != "default" {
		t.Errorf("empty kind normalised to %q, want default", got.Kind)
	}
	cd := tvLockScreen{Kind: "countdown", Purpose: " School run ", Minutes: 30, Audio: true}
	if got := cd.normal(); got.Purpose != "School run" || got.Minutes != 30 || !got.Audio {
		t.Errorf("countdown normalised to %+v", got)
	}
	// A default lock carries nothing else, whatever was sent with it.
	if got := (tvLockScreen{Kind: "default", Purpose: "x", Minutes: 10, Audio: true}).normal(); got != (tvLockScreen{Kind: "default"}) {
		t.Errorf("default normalised to %+v", got)
	}
}
