package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jonwhittlestone/tools-onoffapi/models"
)

func newScreentimeMux() *http.ServeMux {
	h := NewMachineHandler(models.NewStore())
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)
	return mux
}

func TestGetScreentime_NotFound(t *testing.T) {
	req := httptest.NewRequest("GET", "/machines/unknown/screentime", nil)
	w := httptest.NewRecorder()
	newScreentimeMux().ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestGetScreentime_NoTimer(t *testing.T) {
	req := httptest.NewRequest("GET", "/machines/doylestone02/screentime", nil)
	w := httptest.NewRecorder()
	newScreentimeMux().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
	var resp map[string]any
	json.NewDecoder(w.Body).Decode(&resp)
	if resp["active"] != false {
		t.Errorf("expected active=false, got %v", resp["active"])
	}
}

func TestStartScreentime_NotFound(t *testing.T) {
	body, _ := json.Marshal(screentimeStartRequest{Duration: "30m"})
	req := httptest.NewRequest("POST", "/machines/unknown/screentime", bytes.NewReader(body))
	w := httptest.NewRecorder()
	newScreentimeMux().ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestStartScreentime_MissingCredentials(t *testing.T) {
	store := models.NewStore()
	store.Create(models.Machine{ID: "nokeys", Name: "No Keys", IP: "192.168.0.99", MAC: "aa:bb:cc:dd:ee:ff"})
	h := NewMachineHandler(store)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	body, _ := json.Marshal(screentimeStartRequest{Duration: "30m"})
	req := httptest.NewRequest("POST", "/machines/nokeys/screentime", bytes.NewReader(body))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("expected 422, got %d", w.Code)
	}
}

func TestStartScreentime_MissingDuration(t *testing.T) {
	store := models.NewStore()
	store.Create(models.Machine{
		ID: "nodur", Name: "No Duration", IP: "192.168.0.99", MAC: "aa:bb:cc:dd:ee:ff",
		SSHUser: "jon", SSHKeyPath: "/some/key",
	})
	h := NewMachineHandler(store)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	body, _ := json.Marshal(map[string]string{})
	req := httptest.NewRequest("POST", "/machines/nodur/screentime", bytes.NewReader(body))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestStartScreentime_InvalidAction(t *testing.T) {
	store := models.NewStore()
	store.Create(models.Machine{
		ID: "m1", Name: "M1", IP: "192.168.0.99", MAC: "aa:bb:cc:dd:ee:ff",
		SSHUser: "jon", SSHKeyPath: "/some/key",
	})
	h := NewMachineHandler(store)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	body, _ := json.Marshal(screentimeStartRequest{Duration: "30m", Action: "reboot"})
	req := httptest.NewRequest("POST", "/machines/m1/screentime", bytes.NewReader(body))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestStartScreentime_InvalidDuration(t *testing.T) {
	store := models.NewStore()
	store.Create(models.Machine{
		ID: "m2", Name: "M2", IP: "192.168.0.99", MAC: "aa:bb:cc:dd:ee:ff",
		SSHUser: "jon", SSHKeyPath: "/some/key",
	})
	h := NewMachineHandler(store)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	body, _ := json.Marshal(screentimeStartRequest{Duration: "abc"})
	req := httptest.NewRequest("POST", "/machines/m2/screentime", bytes.NewReader(body))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestStartScreentime_MissingKeyFile(t *testing.T) {
	store := models.NewStore()
	store.Create(models.Machine{
		ID: "badkey", Name: "Bad Key", IP: "192.168.0.99", MAC: "aa:bb:cc:dd:ee:ff",
		SSHUser: "jon", SSHKeyPath: "/nonexistent/id_rsa",
	})
	h := NewMachineHandler(store)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	body, _ := json.Marshal(screentimeStartRequest{Duration: "30m"})
	req := httptest.NewRequest("POST", "/machines/badkey/screentime", bytes.NewReader(body))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", w.Code)
	}
}

func TestStopScreentime_NotFound(t *testing.T) {
	req := httptest.NewRequest("DELETE", "/machines/unknown/screentime", nil)
	w := httptest.NewRecorder()
	newScreentimeMux().ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestGetScreentime_UnknownUser(t *testing.T) {
	store := models.NewStore()
	store.Create(models.Machine{
		ID: "multi1", Name: "Multi1", IP: "192.168.0.99", MAC: "aa:bb:cc:dd:ee:ff",
		SSHUser: "joseph", SSHKeyPath: "/some/key",
	})
	h := NewMachineHandler(store)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	req := httptest.NewRequest("GET", "/machines/multi1/screentime?user=nobody", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestStartScreentime_UnknownUser(t *testing.T) {
	store := models.NewStore()
	store.Create(models.Machine{
		ID: "multi2", Name: "Multi2", IP: "192.168.0.99", MAC: "aa:bb:cc:dd:ee:ff",
		SSHUser: "joseph", SSHKeyPath: "/some/key",
	})
	h := NewMachineHandler(store)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	body, _ := json.Marshal(screentimeStartRequest{Duration: "30m"})
	req := httptest.NewRequest("POST", "/machines/multi2/screentime?user=nobody", bytes.NewReader(body))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestStopScreentime_UnknownUser(t *testing.T) {
	store := models.NewStore()
	store.Create(models.Machine{
		ID: "multi6", Name: "Multi6", IP: "192.168.0.99", MAC: "aa:bb:cc:dd:ee:ff",
		SSHUser: "joseph", SSHKeyPath: "/some/key",
	})
	h := NewMachineHandler(store)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	req := httptest.NewRequest("DELETE", "/machines/multi6/screentime?user=nobody", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestGetScreentime_NonAdminUserDefaultInactive(t *testing.T) {
	store := models.NewStore()
	store.Create(models.Machine{
		ID: "multi7", Name: "Multi7", IP: "192.168.0.99", MAC: "aa:bb:cc:dd:ee:ff",
		SSHUser: "joseph", SSHKeyPath: "/some/key",
		ScreentimeUsers: []models.ScreentimeUser{
			{ID: "maker", SSHUser: "maker", SSHKeyPath: ""},
		},
	})
	h := NewMachineHandler(store)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	req := httptest.NewRequest("GET", "/machines/multi7/screentime?user=maker", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
	var resp map[string]any
	json.NewDecoder(w.Body).Decode(&resp)
	if resp["active"] != false {
		t.Errorf("expected active=false, got %v", resp["active"])
	}
}

// --- account-lock action (homeworkhero screentime, [[main-homework-hero]]) ---

func TestStartScreentime_AccountLockRequiresCapability(t *testing.T) {
	store := models.NewStore()
	store.Create(models.Machine{
		ID: "multi8", Name: "Multi8", IP: "192.168.0.99", MAC: "aa:bb:cc:dd:ee:ff",
		SSHUser: "jon", SSHKeyPath: "/some/key",
		ScreentimeUsers: []models.ScreentimeUser{
			// no HasAccountLockout — account-lock must not be offered to a
			// profile that has no scoped `passwd -l/-u` sudoers grant deployed.
			{ID: "someuser", SSHUser: "someuser", SSHKeyPath: "/some/key"},
		},
	})
	h := NewMachineHandler(store)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	body, _ := json.Marshal(screentimeStartRequest{Duration: "30m", Action: "account-lock"})
	req := httptest.NewRequest("POST", "/machines/multi8/screentime?user=someuser", bytes.NewReader(body))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("expected 422, got %d: %s", w.Code, w.Body.String())
	}
}

func TestStartScreentime_AccountLockInvalidLockoutDuration(t *testing.T) {
	store := models.NewStore()
	store.Create(models.Machine{
		ID: "multi9", Name: "Multi9", IP: "192.168.0.99", MAC: "aa:bb:cc:dd:ee:ff",
		SSHUser: "jon", SSHKeyPath: "/some/key",
		ScreentimeUsers: []models.ScreentimeUser{
			{ID: "homeworkhero", SSHUser: "homeworkhero", SSHKeyPath: "/nonexistent/key", HasAccountLockout: true},
		},
	})
	h := NewMachineHandler(store)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	body, _ := json.Marshal(screentimeStartRequest{Duration: "30m", Action: "account-lock", LockoutDuration: "not-a-duration"})
	req := httptest.NewRequest("POST", "/machines/multi9/screentime?user=homeworkhero", bytes.NewReader(body))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
}

func TestStartScreentime_AccountLockDefaultsLockoutDuration(t *testing.T) {
	store := models.NewStore()
	store.Create(models.Machine{
		ID: "multi10", Name: "Multi10", IP: "192.168.0.99", MAC: "aa:bb:cc:dd:ee:ff",
		SSHUser: "jon", SSHKeyPath: "/some/key",
		ScreentimeUsers: []models.ScreentimeUser{
			// key file doesn't exist — exercises validation-then-SSH-failure
			// path (500 from the dial), proving lockout_duration defaulted and
			// parsed successfully rather than getting rejected as invalid (400).
			{ID: "homeworkhero", SSHUser: "homeworkhero", SSHKeyPath: "/nonexistent/key", HasAccountLockout: true},
		},
	})
	h := NewMachineHandler(store)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	body, _ := json.Marshal(screentimeStartRequest{Duration: "30m", Action: "account-lock"})
	req := httptest.NewRequest("POST", "/machines/multi10/screentime?user=homeworkhero", bytes.NewReader(body))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusInternalServerError {
		t.Errorf("expected 500 (validation passed, SSH dial failed), got %d: %s", w.Code, w.Body.String())
	}
}

// TestDefaultLockoutDurationIs2h pins the dashboard-specified default
// (main-homework-hero.md: "Login Disable Duration" defaults to 2h, not the
// 60m originally guessed before this was a user-configurable dashboard
// control) — a silent change to this constant should fail a test, not just
// ship unnoticed.
func TestDefaultLockoutDurationIs2h(t *testing.T) {
	if defaultLockoutDuration != "2h" {
		t.Errorf("defaultLockoutDuration = %q, want \"2h\"", defaultLockoutDuration)
	}
}

func TestBuildStartCmd_AccountLockIncludesLockoutDuration(t *testing.T) {
	got := buildStartCmd("30m", "account-lock", "60m")
	want := "python3 ~/screentime-timer.py 30m --action account-lock --lockout-duration 60m"
	if got != want {
		t.Errorf("buildStartCmd() = %q, want %q", got, want)
	}
}

func TestBuildStartCmd_NonAccountLockOmitsLockoutDuration(t *testing.T) {
	got := buildStartCmd("30m", "lock", "")
	want := "python3 ~/screentime-timer.py 30m --action lock"
	if got != want {
		t.Errorf("buildStartCmd() = %q, want %q", got, want)
	}
}

// --- stopping an account-lock even after screentime-timer.py's own
// process has died (e.g. survived a reboot — enforcement continues via
// the independent systemd timer with nothing left for --stop to signal) ---

func TestBuildStopCmd_AccountLockoutAddsFallbackUnlock(t *testing.T) {
	got := buildStopCmd("homeworkhero", true)
	want := "python3 ~/screentime-timer.py --stop ; rm -f ~/.screentime-lockout-until ; sudo -n passwd -u homeworkhero"
	if got != want {
		t.Errorf("buildStopCmd() = %q, want %q", got, want)
	}
}

func TestBuildStopCmd_NonAccountLockoutOmitsFallback(t *testing.T) {
	got := buildStopCmd("maker", false)
	want := "python3 ~/screentime-timer.py --stop"
	if got != want {
		t.Errorf("buildStopCmd() = %q, want %q", got, want)
	}
}

func TestStopScreentime_UsesAccountLockoutFallback(t *testing.T) {
	store := models.NewStore()
	store.Create(models.Machine{
		ID: "multi11", Name: "Multi11", IP: "192.168.0.99", MAC: "aa:bb:cc:dd:ee:ff",
		SSHUser: "jon", SSHKeyPath: "/some/key",
		ScreentimeUsers: []models.ScreentimeUser{
			// nonexistent key file — exercises the same
			// validation-then-SSH-failure path used elsewhere in this file;
			// proves the request reaches the SSH stage (500) rather than
			// getting rejected earlier, without needing a real SSH target.
			{ID: "homeworkhero", SSHUser: "homeworkhero", SSHKeyPath: "/nonexistent/key", HasAccountLockout: true},
		},
	})
	h := NewMachineHandler(store)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	req := httptest.NewRequest("DELETE", "/machines/multi11/screentime?user=homeworkhero", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusInternalServerError {
		t.Errorf("expected 500 (SSH dial failed), got %d: %s", w.Code, w.Body.String())
	}
}

// --- "active" must cover the whole account-lock lifecycle (countdown +
// lockout), not just the countdown — otherwise STOP TIMER gets disabled
// mid-lockout, right when it's needed. Found via live testing. ---

func TestAccountLockTrackedSecs_IncludesLockout(t *testing.T) {
	got := accountLockTrackedSecs(1800, 7200) // 30m countdown + 2h lockout
	want := 9000
	if got != want {
		t.Errorf("accountLockTrackedSecs(1800, 7200) = %d, want %d", got, want)
	}
}

func TestParseRemoteState_LockedIsRunning(t *testing.T) {
	remaining, running := parseRemoteState("LOCKED 01:58:18")
	if !running {
		t.Error("expected running=true for LOCKED state")
	}
	want := 1*3600 + 58*60 + 18
	if remaining != want {
		t.Errorf("remaining = %d, want %d", remaining, want)
	}
}

func TestParseRemoteState_DisplayStillWorks(t *testing.T) {
	remaining, running := parseRemoteState("display 00:29:59 #d0d0d0 0")
	if !running {
		t.Error("expected running=true for display state")
	}
	if remaining != 29*60+59 {
		t.Errorf("remaining = %d, want %d", remaining, 29*60+59)
	}
}

func TestParseRemoteState_FadeIsNotRunning(t *testing.T) {
	_, running := parseRemoteState("FADE Sorry, time's up")
	if running {
		t.Error("expected running=false for FADE state")
	}
}

func TestParseRemoteState_EmptyIsNotRunning(t *testing.T) {
	_, running := parseRemoteState("")
	if running {
		t.Error("expected running=false for empty state")
	}
}

func TestParseRemoteState_LockedZeroRemainingIsNotRunning(t *testing.T) {
	_, running := parseRemoteState("LOCKED 00:00:00")
	if running {
		t.Error("expected running=false once LOCKED countdown reaches zero")
	}
}

func TestParseDurationSecs(t *testing.T) {
	cases := []struct {
		input string
		want  int
	}{
		{"30m", 1800},
		{"1h", 3600},
		{"1h30m", 5400},
		{"90s", 90},
		{"2h30m15s", 9015},
		{"90", 90},
	}
	for _, c := range cases {
		got, err := parseDurationSecs(c.input)
		if err != nil {
			t.Errorf("parseDurationSecs(%q) error: %v", c.input, err)
			continue
		}
		if got != c.want {
			t.Errorf("parseDurationSecs(%q) = %d, want %d", c.input, got, c.want)
		}
	}
}
