package handlers

import (
	"path/filepath"
	"testing"
	"time"
)

var t0 = time.Date(2026, 11, 28, 16, 0, 0, 0, time.UTC)

// noBound is the zero time — list() treats it as "unbounded" for from/to.
var noBound time.Time

func TestSessionLog_StartRecordsRunningEntry(t *testing.T) {
	l := newSessionLog("")
	l.start("joseph-laptop", "joseph", "lock", 45*60, t0)

	got := l.list("joseph-laptop", "joseph", noBound, noBound, t0.Add(10*time.Minute))
	if len(got) != 1 {
		t.Fatalf("want 1 entry, got %d", len(got))
	}
	e := got[0]
	if e.Outcome != "running" || e.EndedAt != nil {
		t.Errorf("want running with no end, got %+v", e)
	}
	if e.Action != "lock" || e.PlannedSecs != 45*60 || !e.StartedAt.Equal(t0) {
		t.Errorf("fields not recorded: %+v", e)
	}
	if e.ActualSecs != 10*60 {
		t.Errorf("want actual_secs 600 so far, got %d", e.ActualSecs)
	}
}

func TestSessionLog_FinishMarksStoppedWithRealEnd(t *testing.T) {
	l := newSessionLog("")
	l.start("joseph-laptop", "joseph", "lock", 60*60, t0)
	l.finish("joseph-laptop", "joseph", t0.Add(20*time.Minute))

	e := l.list("joseph-laptop", "joseph", noBound, noBound, t0.Add(2*time.Hour))[0]
	if e.Outcome != "stopped" {
		t.Errorf("want stopped, got %q", e.Outcome)
	}
	if e.EndedAt == nil || !e.EndedAt.Equal(t0.Add(20*time.Minute)) {
		t.Errorf("want ended_at +20m, got %v", e.EndedAt)
	}
	if e.ActualSecs != 20*60 {
		t.Errorf("want actual_secs 1200, got %d", e.ActualSecs)
	}
}

func TestSessionLog_LazyCompletesExpired(t *testing.T) {
	l := newSessionLog("")
	l.start("joseph-laptop", "joseph", "lock", 45*60, t0)

	e := l.list("joseph-laptop", "joseph", noBound, noBound, t0.Add(2*time.Hour))[0]
	if e.Outcome != "completed" {
		t.Fatalf("want completed, got %q", e.Outcome)
	}
	if e.EndedAt == nil || e.EndedAt.Sub(t0) != 45*time.Minute {
		t.Errorf("want ended_at +45m, got %v", e.EndedAt)
	}
	if e.ActualSecs != 45*60 {
		t.Errorf("want actual_secs 2700, got %d", e.ActualSecs)
	}
}

// A STOP pressed after the timer already ran out must not rewrite a
// completed session as "stopped".
func TestSessionLog_FinishAfterExpiryStaysCompleted(t *testing.T) {
	l := newSessionLog("")
	l.start("joseph-laptop", "joseph", "lock", 30*60, t0)
	l.finish("joseph-laptop", "joseph", t0.Add(time.Hour))

	e := l.list("joseph-laptop", "joseph", noBound, noBound, t0.Add(time.Hour))[0]
	if e.Outcome != "completed" || e.EndedAt.Sub(t0) != 30*time.Minute {
		t.Errorf("want completed at +30m, got %q at %v", e.Outcome, e.EndedAt)
	}
}

func TestSessionLog_FinishWithNothingRunningIsNoop(t *testing.T) {
	l := newSessionLog("")
	l.finish("joseph-laptop", "joseph", t0) // must not panic
	if got := l.list("joseph-laptop", "joseph", noBound, noBound, t0); len(got) != 0 {
		t.Errorf("want empty, got %d", len(got))
	}
}

func TestSessionLog_NewestFirst(t *testing.T) {
	l := newSessionLog("")
	l.start("joseph-laptop", "joseph", "lock", 60, t0)
	l.start("joseph-laptop", "joseph", "suspend", 60, t0.Add(time.Hour))

	got := l.list("joseph-laptop", "joseph", noBound, noBound, t0.Add(2*time.Hour))
	if len(got) != 2 || got[0].Action != "suspend" || got[1].Action != "lock" {
		t.Errorf("want newest first, got %+v", got)
	}
}

func TestSessionLog_FiltersByMachineAndUser(t *testing.T) {
	l := newSessionLog("")
	l.start("joseph-laptop", "joseph", "lock", 60, t0)
	l.start("doylestone440", "maker", "lock", 60, t0)
	l.start("doylestone440", "homeworkhero", "lock", 60, t0)

	if got := l.list("joseph-laptop", "joseph", noBound, noBound, t0); len(got) != 1 {
		t.Errorf("joseph: want 1, got %d", len(got))
	}
	if got := l.list("doylestone440", "maker", noBound, noBound, t0); len(got) != 1 || got[0].User != "maker" {
		t.Errorf("maker: want only maker's entry, got %+v", got)
	}
}

func TestSessionLog_DateWindowIsHalfOpen(t *testing.T) {
	l := newSessionLog("")
	day := 24 * time.Hour
	l.start("joseph-laptop", "joseph", "lock", 60, t0.Add(-day)) // yesterday
	l.start("joseph-laptop", "joseph", "suspend", 60, t0)        // today
	l.start("joseph-laptop", "joseph", "poweroff", 60, t0.Add(day))

	from := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	to := from.Add(day) // exclusive
	got := l.list("joseph-laptop", "joseph", from, to, t0.Add(2*day))
	if len(got) != 1 || got[0].Action != "suspend" {
		t.Errorf("want only today's session, got %+v", got)
	}
}

func TestSessionLog_PrunesOlderThanRetention(t *testing.T) {
	l := newSessionLog("")
	old := t0.Add(-sessionLogRetention - time.Hour)
	l.start("joseph-laptop", "joseph", "lock", 60, old)
	l.start("joseph-laptop", "joseph", "suspend", 60, t0) // write triggers prune

	got := l.list("joseph-laptop", "joseph", noBound, noBound, t0)
	if len(got) != 1 || got[0].Action != "suspend" {
		t.Errorf("want old entry pruned, got %+v", got)
	}
}

func TestSessionLog_PersistsAcrossReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "screentime-sessions.json")
	l := newSessionLog(path)
	l.start("joseph-laptop", "joseph", "lock", 60*60, t0)
	l.finish("joseph-laptop", "joseph", t0.Add(15*time.Minute))

	reloaded := newSessionLog(path)
	got := reloaded.list("joseph-laptop", "joseph", noBound, noBound, t0.Add(time.Hour))
	if len(got) != 1 || got[0].Outcome != "stopped" || got[0].ActualSecs != 15*60 {
		t.Errorf("want stopped 15m entry after reload, got %+v", got)
	}
}
