package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/jonwhittlestone/tools-onoffapi/models"
)

// newSessionLogTestHandler gives tests the handler itself (to seed the log
// directly — the real start path can't get past the SSH dial in tests) plus
// a mux with routes registered. The log is swapped for an in-memory one.
func newSessionLogTestHandler() (*MachineHandler, *http.ServeMux) {
	h := NewMachineHandler(models.NewStore())
	h.sessionLog = newSessionLog("")
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)
	return h, mux
}

type sessionLogResp struct {
	Sessions []sessionEntry `json:"sessions"`
}

func getSessionLog(t *testing.T, mux *http.ServeMux, path string) (*httptest.ResponseRecorder, sessionLogResp) {
	t.Helper()
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
	var resp sessionLogResp
	if w.Code == http.StatusOK {
		if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
			t.Fatalf("decode: %v", err)
		}
	}
	return w, resp
}

func TestSessionLogEndpoint_NotFound(t *testing.T) {
	_, mux := newSessionLogTestHandler()
	w, _ := getSessionLog(t, mux, "/machines/unknown/screentime/log")
	if w.Code != http.StatusNotFound {
		t.Errorf("want 404, got %d", w.Code)
	}
}

func TestSessionLogEndpoint_UnknownUser(t *testing.T) {
	_, mux := newSessionLogTestHandler()
	w, _ := getSessionLog(t, mux, "/machines/joseph-laptop/screentime/log?user=nobody")
	if w.Code != http.StatusBadRequest {
		t.Errorf("want 400, got %d", w.Code)
	}
}

func TestSessionLogEndpoint_EmptyIsArrayNotNull(t *testing.T) {
	_, mux := newSessionLogTestHandler()
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/machines/joseph-laptop/screentime/log", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", w.Code)
	}
	var raw map[string]json.RawMessage
	json.NewDecoder(w.Body).Decode(&raw)
	if string(raw["sessions"]) != "[]" {
		t.Errorf("want sessions: [], got %s", raw["sessions"])
	}
}

func TestSessionLogEndpoint_ReturnsSeededSession(t *testing.T) {
	h, mux := newSessionLogTestHandler()
	h.sessionLog.start("joseph-laptop", "joseph", "lock", 45*60, time.Now().Add(-10*time.Minute))

	w, resp := getSessionLog(t, mux, "/machines/joseph-laptop/screentime/log")
	if w.Code != http.StatusOK || len(resp.Sessions) != 1 {
		t.Fatalf("want 200 with 1 session, got %d / %+v", w.Code, resp)
	}
	s := resp.Sessions[0]
	if s.Outcome != "running" || s.ActualSecs < 10*60 || s.ActualSecs > 10*60+5 {
		t.Errorf("want running ~600s so far, got %+v", s)
	}
}

func TestSessionLogEndpoint_DateWindow(t *testing.T) {
	h, mux := newSessionLogTestHandler()
	now := time.Now().UTC()
	day := 24 * time.Hour
	h.sessionLog.start("joseph-laptop", "joseph", "lock", 60, now.Add(-2*day))
	h.sessionLog.start("joseph-laptop", "joseph", "suspend", 60, now.Add(-day))
	h.sessionLog.start("joseph-laptop", "joseph", "poweroff", 60, now)

	from := now.Add(-day - time.Hour).Format(time.RFC3339)
	to := now.Add(-day + time.Hour).Format(time.RFC3339)
	q := url.Values{"from": {from}, "to": {to}}
	w, resp := getSessionLog(t, mux, "/machines/joseph-laptop/screentime/log?"+q.Encode())
	if w.Code != http.StatusOK || len(resp.Sessions) != 1 || resp.Sessions[0].Action != "suspend" {
		t.Errorf("want only the middle session, got %d / %+v", w.Code, resp)
	}
}

func TestSessionLogEndpoint_MalformedFrom(t *testing.T) {
	_, mux := newSessionLogTestHandler()
	w, _ := getSessionLog(t, mux, "/machines/joseph-laptop/screentime/log?from=yesterday")
	if w.Code != http.StatusBadRequest {
		t.Errorf("want 400, got %d", w.Code)
	}
}

func TestSessionLog_JosephLaptopHasFlag(t *testing.T) {
	_, mux := newSessionLogTestHandler()
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/machines/joseph-laptop", nil))
	var m map[string]any
	json.NewDecoder(w.Body).Decode(&m)
	if m["has_session_log"] != true {
		t.Errorf("want joseph-laptop has_session_log=true, got %v", m["has_session_log"])
	}

	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/machines/doylestone440", nil))
	m = map[string]any{}
	json.NewDecoder(w.Body).Decode(&m)
	if _, ok := m["has_session_log"]; ok {
		t.Errorf("want doylestone440 without has_session_log, got %v", m["has_session_log"])
	}
}
