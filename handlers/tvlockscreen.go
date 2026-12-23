package handlers

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// tvLockScreen is what the TV shows when it locks (Feature 15): the default
// "Screen time is up", or a COUNT-US-DOWN style countdown, e.g. "Let's leave
// for school" for 30 minutes with voice cues. Sessions and blocks each carry one.
type tvLockScreen struct {
	Kind    string `json:"kind"`              // "default" | "countdown"; "" reads as default
	Purpose string `json:"purpose,omitempty"` // shown on the lock, up to 60 characters; needed without a picture
	Minutes int    `json:"minutes,omitempty"` // 10, 30 or 60: the dashboard's chips
	Audio   bool   `json:"audio,omitempty"`   // voice cues and the soundscape
	Image   string `json:"image,omitempty"`   // a lock-image id (Feature 21), with or instead of the purpose
	// Animated is set by the server from the stored file (Feature 22): a GIF or WebP from Giphy.
	Animated bool `json:"animated,omitempty"`
	// Then is what happens at zero (Feature 23): "" or "lock" stays locked; "unlock" unlocks the TV.
	Then string `json:"then,omitempty"`
}

const tvLockPurposeMax = 60

func (ls tvLockScreen) validate() error {
	switch ls.Kind {
	case "", "default":
		return nil
	case "countdown":
	default:
		return fmt.Errorf("lock screen kind %q is not default or countdown", ls.Kind)
	}
	p := strings.TrimSpace(ls.Purpose)
	if p == "" && ls.Image == "" {
		return fmt.Errorf("a countdown lock needs a purpose or a picture")
	}
	if ls.Image != "" && !lockImageIDPattern.MatchString(ls.Image) {
		return fmt.Errorf("picture %q is not a lock-image id", ls.Image)
	}
	switch ls.Then {
	case "", "lock", "unlock":
	default:
		return fmt.Errorf("then %q is not lock or unlock", ls.Then)
	}
	if utf8.RuneCountInString(p) > tvLockPurposeMax {
		return fmt.Errorf("purpose is longer than %d characters", tvLockPurposeMax)
	}
	switch ls.Minutes {
	case 10, 30, 60:
		return nil
	}
	return fmt.Errorf("countdown minutes must be 10, 30 or 60, not %d", ls.Minutes)
}

// lockScreenOrDefault is the normal form of ls, the default lock when nil.
func lockScreenOrDefault(ls *tvLockScreen) *tvLockScreen {
	n := tvLockScreen{}.normal()
	if ls != nil {
		n = ls.normal()
	}
	return &n
}

// orNil is ls as stored on a session: nil for the default lock.
func (ls tvLockScreen) orNil() *tvLockScreen {
	if ls.Kind != "countdown" {
		return nil
	}
	return &ls
}

// normal is the stored form: an explicit kind, a trimmed purpose, and nothing
// extra on a default lock.
func (ls tvLockScreen) normal() tvLockScreen {
	if ls.Kind != "countdown" {
		return tvLockScreen{Kind: "default"}
	}
	ls.Purpose = strings.TrimSpace(ls.Purpose)
	if ls.Then == "lock" {
		ls.Then = "" // the default: stays locked at zero
	}
	return ls
}
