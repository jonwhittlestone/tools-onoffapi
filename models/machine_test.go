package models

import "testing"

// TestGetAll_StableInsertionOrder guards against the dashboard reshuffling
// machine cards on every page load — Go map iteration order is randomised,
// so GetAll must return machines in the order they were created, not map order.
func TestGetAll_StableInsertionOrder(t *testing.T) {
	s := &Store{machines: make(map[string]Machine)}
	s.Create(Machine{ID: "c", Name: "c"})
	s.Create(Machine{ID: "a", Name: "a"})
	s.Create(Machine{ID: "b", Name: "b"})

	want := []string{"c", "a", "b"}
	for i := 0; i < 5; i++ {
		got := s.GetAll()
		if len(got) != len(want) {
			t.Fatalf("expected %d machines, got %d", len(want), len(got))
		}
		for j, id := range want {
			if got[j].ID != id {
				t.Fatalf("run %d: position %d: expected %q, got %q", i, j, id, got[j].ID)
			}
		}
	}
}

func TestGetAll_OrderSurvivesDelete(t *testing.T) {
	s := &Store{machines: make(map[string]Machine)}
	s.Create(Machine{ID: "a", Name: "a"})
	s.Create(Machine{ID: "b", Name: "b"})
	s.Create(Machine{ID: "c", Name: "c"})
	s.Delete("b")

	got := s.GetAll()
	want := []string{"a", "c"}
	if len(got) != len(want) {
		t.Fatalf("expected %d machines, got %d", len(want), len(got))
	}
	for j, id := range want {
		if got[j].ID != id {
			t.Fatalf("position %d: expected %q, got %q", j, id, got[j].ID)
		}
	}
}

func TestNewStore_SeedOrder(t *testing.T) {
	s := NewStore()
	got := s.GetAll()
	want := []string{"doylestone02", "blackpants", "joseph-laptop", "doylestone440", "madebyjon", "front-room-tv", "living-room-tv"}
	if len(got) != len(want) {
		t.Fatalf("expected %d seeded machines, got %d", len(want), len(got))
	}
	for i, id := range want {
		if got[i].ID != id {
			t.Errorf("position %d: expected %q, got %q", i, id, got[i].ID)
		}
	}
}

// TestNewStore_HomeworkheroAccountLockoutDeployed pins HasAccountLockout to
// true now that the deployment (SSH key, scoped sudoers rule,
// screentime-timer.py) is confirmed live on doylestone440 and integration-
// tested for real (main-homework-hero.md, 2026-08-07) — not just present in
// code. If this ever needs reverting to false, that should be a deliberate
// change to this test too, not a silent regression.
func TestNewStore_HomeworkheroAccountLockoutDeployed(t *testing.T) {
	s := NewStore()
	m, ok := s.GetByID("doylestone440")
	if !ok {
		t.Fatal("doylestone440 not seeded")
	}
	var hh ScreentimeUser
	found := false
	for _, su := range m.ScreentimeUsers {
		if su.ID == "homeworkhero" {
			hh = su
			found = true
		}
	}
	if !found {
		t.Fatal("homeworkhero not found in doylestone440's ScreentimeUsers")
	}
	if !hh.HasAccountLockout {
		t.Error("HasAccountLockout should be true — deployment is confirmed live")
	}
	if hh.SSHUser != "homeworkhero" {
		t.Errorf("SSHUser = %q, want \"homeworkhero\"", hh.SSHUser)
	}
}

func TestNewStore_LivingRoomTV(t *testing.T) {
	t.Setenv("LIVING_ROOM_TV_TOKEN", "lr-token")
	m, ok := NewStore().GetByID("living-room-tv")
	if !ok {
		t.Fatal("living-room-tv is not seeded")
	}
	if !m.HasTVScreentime || !m.HasSessionLog || !m.HideWake || !m.HideSuspend {
		t.Errorf("want a TV machine like front-room-tv, got %+v", m)
	}
	if m.IP != "192.168.0.73" || m.DeviceToken != "lr-token" {
		t.Errorf("want IP 192.168.0.73 and the LIVING_ROOM_TV_TOKEN token, got %q / %q", m.IP, m.DeviceToken)
	}
}
