package handlers

import (
	"fmt"
	"strings"
	"time"
)

// allWeek is every day, Sunday first (time.Weekday order).
var allWeek = []time.Weekday{time.Sunday, time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday, time.Saturday}

// tvBlock is a scheduled window when the TV is locked (Feature 11), e.g.
// "Bedtime" 19:30 → 06:00 every day, or "Midday" 11:00 → 14:00 at weekends.
// Times are London time. A window that spans midnight belongs to the day it
// starts on: Friday's 19:30 → 06:00 runs Friday night into Saturday morning.
type tvBlock struct {
	ID      string         `json:"id"`
	Purpose string         `json:"purpose"`
	Start   string         `json:"start"` // "HH:MM"
	End     string         `json:"end"`   // "HH:MM"
	Days    []time.Weekday `json:"days"`  // the days a window starts on (0 = Sunday)
	Enabled bool           `json:"enabled"`
	// LockScreen is what the TV shows during the block (Feature 15); nil = default.
	LockScreen *tvLockScreen `json:"lock_screen,omitempty"`
	// Lead counts down to the block beforehand (Feature 17): "off" (or missing),
	// "whole", or "last_quarter" — shown only for the last 25% of the lead-in.
	Lead string `json:"lead,omitempty"`
}

func (b tvBlock) validate() error {
	if strings.TrimSpace(b.Purpose) == "" {
		return fmt.Errorf("purpose is empty")
	}
	if err := (tvBedtime{Start: b.Start, End: b.End}).validate(); err != nil {
		return err
	}
	if len(b.Days) == 0 {
		return fmt.Errorf("no days chosen")
	}
	for _, d := range b.Days {
		if d < time.Sunday || d > time.Saturday {
			return fmt.Errorf("day %d is not 0–6", d)
		}
	}
	switch b.Lead {
	case "", "off", "whole", "last_quarter":
	default:
		return fmt.Errorf("lead %q is not off, whole or last_quarter", b.Lead)
	}
	if b.LockScreen != nil {
		if b.LockScreen.Image != "" {
			return fmt.Errorf("a scheduled block can't show a picture, only a one-off countdown can")
		}
		if b.LockScreen.Then == "unlock" {
			return fmt.Errorf("a scheduled block stays locked until it ends, so it can't unlock when its countdown does")
		}
		return b.LockScreen.validate()
	}
	return nil
}

func (b tvBlock) hasLead() bool { return b.Lead == "whole" || b.Lead == "last_quarter" }

func (b tvBlock) onDay(d time.Weekday) bool {
	for _, x := range b.Days {
		if x == d {
			return true
		}
	}
	return false
}

// activeEnd reports whether now is inside one of the block's windows and,
// if so, when that window ends.
func (b tvBlock) activeEnd(now time.Time) (time.Time, bool) {
	_, to, ok := b.activeWindow(now)
	return to, ok
}

// activeWindow is the window now falls in: [from, to). It checks the window
// that started today and, for one spanning midnight, the one that started yesterday.
func (b tvBlock) activeWindow(now time.Time) (time.Time, time.Time, bool) {
	if !b.Enabled {
		return time.Time{}, time.Time{}, false
	}
	start, err1 := parseHHMM(b.Start)
	end, err2 := parseHHMM(b.End)
	if err1 != nil || err2 != nil || start == end {
		return time.Time{}, time.Time{}, false
	}
	t := now.In(tvLocation)
	for _, back := range []int{0, 1} {
		day := time.Date(t.Year(), t.Month(), t.Day()-back, 0, 0, 0, 0, tvLocation)
		from, to, ok := b.windowOn(day)
		if ok && !now.Before(from) && now.Before(to) {
			return from, to, true
		}
	}
	return time.Time{}, time.Time{}, false
}

// windowOn is the window that starts on day (a London midnight), if the block
// is enabled and runs that day.
func (b tvBlock) windowOn(day time.Time) (time.Time, time.Time, bool) {
	start, err1 := parseHHMM(b.Start)
	end, err2 := parseHHMM(b.End)
	if !b.Enabled || err1 != nil || err2 != nil || start == end || !b.onDay(day.Weekday()) {
		return time.Time{}, time.Time{}, false
	}
	from := time.Date(day.Year(), day.Month(), day.Day(), start/60, start%60, 0, 0, tvLocation)
	to := time.Date(day.Year(), day.Month(), day.Day(), end/60, end%60, 0, 0, tvLocation)
	if end < start {
		to = to.AddDate(0, 0, 1) // spans midnight
	}
	return from, to, true
}
