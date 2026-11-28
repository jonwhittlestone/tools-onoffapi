package handlers

import (
	"encoding/csv"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func getSessionLogCSV(t *testing.T, mux *http.ServeMux, path string) (*httptest.ResponseRecorder, [][]string) {
	t.Helper()
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
	if w.Code != http.StatusOK {
		return w, nil
	}
	rows, err := csv.NewReader(w.Body).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	return w, rows
}

var wantCSVHeader = []string{"date", "start", "end", "planned_mins", "actual_mins", "action", "outcome"}

func TestSessionLogCSV_HeadersAndHeaderRow(t *testing.T) {
	_, mux := newSessionLogTestHandler()
	w, rows := getSessionLogCSV(t, mux, "/machines/joseph-laptop/screentime/log.csv")
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Errorf("want text/csv, got %q", ct)
	}
	cd := w.Header().Get("Content-Disposition")
	if !strings.Contains(cd, "attachment") || !strings.Contains(cd, "screentime-joseph-laptop-joseph") {
		t.Errorf("want attachment with descriptive filename, got %q", cd)
	}
	if len(rows) != 1 || strings.Join(rows[0], ",") != strings.Join(wantCSVHeader, ",") {
		t.Errorf("want only the header row, got %v", rows)
	}
}

func TestSessionLogCSV_Row(t *testing.T) {
	h, mux := newSessionLogTestHandler()
	start := time.Date(2026, 11, 28, 16, 0, 0, 0, time.UTC)
	h.sessionLog.start("joseph-laptop", "joseph", "lock", 60*60, start)
	h.sessionLog.finish("joseph-laptop", "joseph", start.Add(20*time.Minute))

	_, rows := getSessionLogCSV(t, mux, "/machines/joseph-laptop/screentime/log.csv")
	if len(rows) != 2 {
		t.Fatalf("want header + 1 row, got %v", rows)
	}
	want := []string{"2026-11-28", "2026-11-28T16:00:00Z", "2026-11-28T16:20:00Z", "60", "20", "lock", "stopped"}
	if strings.Join(rows[1], ",") != strings.Join(want, ",") {
		t.Errorf("want %v, got %v", want, rows[1])
	}
}

func TestSessionLogCSV_RunningRowHasEmptyEnd(t *testing.T) {
	h, mux := newSessionLogTestHandler()
	h.sessionLog.start("joseph-laptop", "joseph", "lock", 60*60, time.Now().Add(-time.Minute))
	_, rows := getSessionLogCSV(t, mux, "/machines/joseph-laptop/screentime/log.csv")
	if len(rows) != 2 || rows[1][2] != "" || rows[1][6] != "running" {
		t.Errorf("want running row with empty end, got %v", rows)
	}
}

func TestSessionLogCSV_DateWindow(t *testing.T) {
	h, mux := newSessionLogTestHandler()
	now := time.Now().UTC()
	day := 24 * time.Hour
	h.sessionLog.start("joseph-laptop", "joseph", "lock", 60, now.Add(-2*day))
	h.sessionLog.start("joseph-laptop", "joseph", "suspend", 60, now.Add(-day))
	h.sessionLog.start("joseph-laptop", "joseph", "poweroff", 60, now)

	q := url.Values{
		"from": {now.Add(-day - time.Hour).Format(time.RFC3339)},
		"to":   {now.Add(-day + time.Hour).Format(time.RFC3339)},
	}
	_, rows := getSessionLogCSV(t, mux, "/machines/joseph-laptop/screentime/log.csv?"+q.Encode())
	if len(rows) != 2 || rows[1][5] != "suspend" {
		t.Errorf("want only the middle session, got %v", rows)
	}
}

func TestSessionLogCSV_NotFound(t *testing.T) {
	_, mux := newSessionLogTestHandler()
	w, _ := getSessionLogCSV(t, mux, "/machines/unknown/screentime/log.csv")
	if w.Code != http.StatusNotFound {
		t.Errorf("want 404, got %d", w.Code)
	}
}
