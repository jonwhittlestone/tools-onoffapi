package handlers

import "testing"

// Feature 23: what happens when a countdown lock reaches zero. "lock" (or
// missing) stays locked, as before; "unlock" unlocks the TV. Timer only.

func TestLockScreenThen_Validate(t *testing.T) {
	cd := func(then string) tvLockScreen {
		return tvLockScreen{Kind: "countdown", Purpose: "Shoes on", Minutes: 10, Then: then}
	}
	for _, then := range []string{"", "lock", "unlock"} {
		if err := cd(then).validate(); err != nil {
			t.Errorf("then %q rejected: %v", then, err)
		}
	}
	for _, then := range []string{"explode", "Unlock", "idle"} {
		if cd(then).validate() == nil {
			t.Errorf("want an error for then %q", then)
		}
	}
}

func TestLockScreenThen_Normal(t *testing.T) {
	// "lock" is the default, so it's stored (and sent) as nothing.
	if got := (tvLockScreen{Kind: "countdown", Purpose: "x", Minutes: 10, Then: "lock"}).normal(); got.Then != "" {
		t.Errorf(`then "lock" normalised to %q, want ""`, got.Then)
	}
	if got := (tvLockScreen{Kind: "countdown", Purpose: "x", Minutes: 10, Then: "unlock"}).normal(); got.Then != "unlock" {
		t.Errorf(`then "unlock" normalised to %q`, got.Then)
	}
	// The default lock has no countdown to end.
	if got := (tvLockScreen{Kind: "default", Then: "unlock"}).normal(); got != (tvLockScreen{Kind: "default"}) {
		t.Errorf("default normalised to %+v", got)
	}
}

// A block's lock lasts until the block ends, so it can't unlock early.
func TestLockScreenThen_NotOnABlock(t *testing.T) {
	b := bedtimeBlock
	b.LockScreen = &tvLockScreen{Kind: "countdown", Purpose: "Bedtime", Minutes: 10, Then: "unlock"}
	if b.validate() == nil {
		t.Error(`want an error for then "unlock" on a block`)
	}
	b.LockScreen.Then = "lock"
	if err := b.validate(); err != nil {
		t.Errorf(`then "lock" on a block rejected: %v`, err)
	}
}
