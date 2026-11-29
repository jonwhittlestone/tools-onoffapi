package models

import (
	"os"
	"sync"
)

// ScreentimeUser is an additional OS-level account on a machine that can be
// independently targeted for screen-time countdown control (its own SSH
// login, its own timer state). Only IsAdmin accounts have sudo on the box —
// non-admin accounts get suspend/poweroff/screen-lock but not the hard
// "lock account" password-swap trick, since that requires sudo.
type ScreentimeUser struct {
	ID         string `json:"id"`
	SSHUser    string `json:"ssh_user"`
	SSHKeyPath string `json:"ssh_key_path"`
	IsAdmin    bool   `json:"is_admin,omitempty"`
	// HasAccountLockout gates the "account-lock" screentime action — expiry
	// runs `passwd -l` (not suspend/poweroff/screen-lock) and auto-restores
	// with `passwd -u` after a configurable window. Independent of IsAdmin:
	// it doesn't need general sudo, just a narrow NOPASSWD sudoers rule
	// scoped to exactly `passwd -l/-u <this account>` deployed on the target
	// machine (same pattern as doylestone440's existing
	// onoffapi-poweroff-maker rule) — set this true only once that grant is
	// actually in place, not just because the feature exists in code.
	HasAccountLockout bool `json:"has_account_lockout,omitempty"`
}

// Machine represents a network-accessible machine that can be remotely controlled.
// JSON tags control how field names appear in API responses (snake_case, matching FastAPI convention).
type Machine struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	IP            string `json:"ip"`
	TailscaleIP   string `json:"tailscale_ip,omitempty"` // stable 100.x.y.z address; empty if not enrolled on the tailnet
	MAC           string `json:"mac"`
	SSHUser       string `json:"ssh_user,omitempty"`
	SSHKeyPath    string `json:"ssh_key_path,omitempty"`
	SSHSudoPw     string `json:"ssh_sudo_pw,omitempty"`
	Notes         string `json:"notes,omitempty"`
	HideWake      bool   `json:"hide_wake,omitempty"`
	HideSuspend   bool   `json:"hide_suspend,omitempty"`
	HasScreentime bool   `json:"has_screentime,omitempty"`
	HasVolume     bool   `json:"has_volume,omitempty"` // shows the volume/mute dashboard controls; SSHes as SSHUser, no sudo needed (plain pactl)
	// HasSessionLog shows the dashboard's 📜 LOG button (screentime session
	// history modal). The backend logs every machine's sessions regardless —
	// this only gates the UI.
	HasSessionLog bool `json:"has_session_log,omitempty"`
	// HasTVScreentime marks a Google TV running the onoffapi TV app (Feature 8).
	// The TV polls GET /machines/{id}/tv/state; it has no SSH, so the card shows
	// TV controls instead of the SSH-only buttons.
	HasTVScreentime bool `json:"has_tv_screentime,omitempty"`
	// DeviceToken is the TV's own secret for GET /tv/state only (from .env).
	// json:"-" — never serialised, never accepted from a request body.
	DeviceToken string `json:"-"`
	// HasScopedPasswordSet gates password-set access for machines whose
	// SSHUser has no general sudo (e.g. maker on doylestone440 — see
	// IsAdmin doc comment below). Instead of `sudo -S chpasswd` (which
	// needs SSHSudoPw to authenticate general sudo, and would fail outright
	// for a non-sudo-group user regardless of password), it runs a narrow
	// NOPASSWD-scoped wrapper script deployed on the target machine —
	// /usr/local/bin/onoffapi-set-password-<sshuser>.sh, granted via
	// /etc/sudoers.d/onoffapi-setpw-<sshuser> — that only ever changes that
	// one account's own password (same pattern as the poweroff-only and
	// homeworkhero passwd -l/-u scoped grants). No SSHSudoPw is read or
	// needed for these machines.
	HasScopedPasswordSet bool `json:"has_scoped_password_set,omitempty"`
	// IsAdmin says whether SSHUser has sudo on this machine — determines
	// whether the account-lockout trick (self-chpasswd) is available for the
	// default screentime profile (used when ScreentimeUsers is empty/unset).
	IsAdmin bool `json:"is_admin,omitempty"`
	// HasAccountLockout mirrors ScreentimeUser.HasAccountLockout for the
	// default profile (SSHUser itself, used when ScreentimeUsers is empty).
	HasAccountLockout bool             `json:"has_account_lockout,omitempty"`
	ScreentimeUsers   []ScreentimeUser `json:"screentime_users,omitempty"`
}

// Store is a simple in-memory data store backed by a map.
// sync.RWMutex allows safe concurrent reads (multiple goroutines) and exclusive writes.
// This is the Go equivalent of a module-level dict in Python.
type Store struct {
	mu       sync.RWMutex
	machines map[string]Machine
	order    []string // insertion order of IDs — map iteration order is randomised, so GetAll uses this for a stable dashboard listing
}

// NewStore creates a Store pre-seeded with known machines.
func NewStore() *Store {
	s := &Store{
		machines: make(map[string]Machine),
	}
	// Seed with doylestone02
	s.Create(Machine{
		ID:          "doylestone02",
		Name:        "doylestone02",
		IP:          "192.168.0.97", // drifted from the originally documented .203 — confirmed live via `ip addr` on the box itself (2026-07-27)
		TailscaleIP: "100.111.143.116",
		MAC:         "58:47:ca:70:62:27",
		SSHUser:     "jon",
		SSHKeyPath:  "/home/admin/.ssh/id_onoffapi_shutdown_doylestone02",
		Notes:       "Gaming/media PC. Auto-shuts down at 23:59 via systemd timer.",
	})
	// blackpants: handheld wifi cyberdeck — WoL unreliable over WiFi, shutdown only
	s.Create(Machine{
		ID:          "blackpants",
		Name:        "blackpants",
		IP:          "192.168.0.246",
		SSHUser:     "root",
		SSHKeyPath:  "/home/admin/.ssh/id_bh",
		Notes:       "Handheld wifi cyberdeck (doylestone02).",
		HideWake:    true,
		HideSuspend: true,
	})
	// joseph-laptop: EndlessOS laptop. WoL not viable (WiFi). Screentime managed via screentime-timer.py.
	// One-time setup: generate SSH key on this server, copy public key to joseph's authorized_keys.
	// ssh-keygen -t ed25519 -f /home/admin/.ssh/id_joseph_screentime -N ""
	// ssh-copy-id -i /home/admin/.ssh/id_joseph_screentime.pub joseph@192.168.0.102
	s.Create(Machine{
		ID:            "joseph-laptop",
		Name:          "joseph-laptop",
		IP:            "192.168.0.102",
		TailscaleIP:   "100.71.164.12",
		SSHUser:       "joseph",
		SSHKeyPath:    "/home/admin/.ssh/id_joseph_screentime",
		SSHSudoPw:     os.Getenv("JOSEPH_SUDO_PW"),
		Notes:         "Joseph's EndlessOS laptop. Screen time managed via screentime-timer.py.",
		HideWake:      true,
		HideSuspend:   true,
		HasScreentime: true,
		HasSessionLog: true,
		IsAdmin:       true, // joseph has sudo on his own laptop
	})
	// doylestone440: Ubuntu desktop (Lenovo 440), kid dev machine. SSHUser is
	// `maker` — unlike joseph, maker is NOT in the sudo group by design (see
	// the doylestone440 setup doc, Part 4), so SSHSudoPw here can't actually
	// authenticate chpasswd, and UNLOCK ACCOUNT (the removed lockout feature)
	// failed at the SSH layer. SET PASSWORD now works too (Part 18.01) via
	// the HasScopedPasswordSet wrapper-script mechanism, which needs no
	// general sudo. Suspend/screen-lock need no sudo. Poweroff DOES need sudo despite
	// an earlier assumption otherwise — `sudo poweroff` and even plain
	// `systemctl poweroff` (via polkit) are both denied for a non-sudo-group
	// user by default; fixed with a poweroff-only NOPASSWD sudoers entry
	// (/etc/sudoers.d/onoffapi-poweroff-maker on doylestone440 itself) that
	// doesn't add maker to the sudo group or grant anything beyond that one
	// command.
	// One-time setup: generate SSH key on this server, copy public key to maker's authorized_keys.
	// ssh-keygen -t ed25519 -f /home/admin/.ssh/id_maker440_screentime -N ""
	// ssh-copy-id -i /home/admin/.ssh/id_maker440_screentime.pub maker@192.168.0.220
	s.Create(Machine{
		ID:                   "doylestone440",
		Name:                 "doylestone440",
		IP:                   "192.168.0.55", // drifted from the originally documented .220 — confirmed live via `tailscale status` on doylestonex (2026-07-27)
		TailscaleIP:          "100.82.116.98",
		SSHUser:              "maker",
		SSHKeyPath:           "/home/admin/.ssh/id_maker440_screentime",
		SSHSudoPw:            os.Getenv("MAKER440_SUDO_PW"),
		Notes:                "maker's Ubuntu dev/Minecraft machine (Lenovo 440). Screen time managed via screentime-timer.py.",
		HideWake:             true,
		HideSuspend:          true,
		HasScreentime:        true,
		HasVolume:            true,
		HasScopedPasswordSet: true,  // requires /usr/local/bin/onoffapi-set-password-maker.sh + /etc/sudoers.d/onoffapi-setpw-maker on the box (Part 18.01)
		IsAdmin:              false, // maker has no sudo on doylestone440 — explicit, not just the zero value
		// homeworkhero: second OS account on this same physical machine
		// (main-homework-hero.md), same "not in sudo group" story as maker —
		// account-lock works via a narrow scoped sudoers grant instead, not
		// general sudo (see ScreentimeUser.HasAccountLockout doc comment).
		//
		// DEPLOYED and live-verified 2026-08-07 (see main-homework-hero.md):
		//   1. SSH keypair on doylestonex (id_homeworkhero440_screentime),
		//      public key in homeworkhero's authorized_keys on doylestone440
		//      — confirmed working end-to-end over the Tailscale IP.
		//   2. Scoped sudoers rule on doylestone440 (mirrors
		//      onoffapi-poweroff-maker): homeworkhero ALL=(root) NOPASSWD:
		//      /usr/bin/passwd -l homeworkhero, /usr/bin/passwd -u homeworkhero
		//      — verified via `sudo -l` AND a real lock/unlock cycle.
		//   3. screentime-timer.py (feature/account-lock-homeworkhero,
		//      tools-screentime-gnome-extension) deployed to
		//      homeworkhero@doylestone440's home, checksum-verified.
		//   4. Full integration test: `5s --action account-lock
		//      --lockout-duration 6s` run for real — state file showed
		//      "LOCKED 6", account was actually locked, then auto-restored
		//      and the process exited cleanly with the state file cleared.
		ScreentimeUsers: []ScreentimeUser{
			{
				ID:                "homeworkhero",
				SSHUser:           "homeworkhero",
				SSHKeyPath:        "/home/admin/.ssh/id_homeworkhero440_screentime",
				IsAdmin:           false,
				HasAccountLockout: true,
			},
		},
	})
	// madebyjon: Jon's dev laptop (first Lenovo, T440s). WiFi-only, WoL not viable.
	s.Create(Machine{
		ID:          "madebyjon",
		Name:        "madebyjon",
		IP:          "192.168.0.218",
		TailscaleIP: "100.105.77.123",
		SSHUser:     "jon",
		SSHKeyPath:  "/home/admin/.ssh/id_onoffapi_madebyjon",
		Notes:       "Jon's development machine. First Lenovo! T440s.",
		HideWake:    true,
	})
	// front-room-tv: Thomson 240G Google TV (Android 14), mostly Alice's.
	// No SSH — the onoffapi TV app polls GET /tv/state with its own token
	// (FRONT_ROOM_TV_TOKEN in .env). See design/spec.md Feature 8.
	s.Create(Machine{
		ID:              "front-room-tv",
		Name:            "front-room-tv",
		IP:              "192.168.0.182",
		Notes:           "Front room Google TV. Screen time set from here; the TV follows within ~5 s.",
		HideWake:        true,
		HideSuspend:     true,
		HasTVScreentime: true,
		HasSessionLog:   true,
		DeviceToken:     os.Getenv("FRONT_ROOM_TV_TOKEN"),
	})
	// living-room-tv: the second Thomson 240G, same app and setup as the
	// front room, with its own token (LIVING_ROOM_TV_TOKEN in .env).
	s.Create(Machine{
		ID:              "living-room-tv",
		Name:            "living-room-tv",
		IP:              "192.168.0.73",
		Notes:           "Living room Google TV. Screen time set from here; the TV follows within ~5 s.",
		HideWake:        true,
		HideSuspend:     true,
		HasTVScreentime: true,
		HasSessionLog:   true,
		DeviceToken:     os.Getenv("LIVING_ROOM_TV_TOKEN"),
	})
	return s
}

// GetAll returns a slice of all machines in insertion order — map iteration
// order is randomised in Go, so this uses the Store's order slice to keep
// the dashboard listing stable across requests.
func (s *Store) GetAll() []Machine {
	s.mu.RLock()
	defer s.mu.RUnlock()

	list := make([]Machine, 0, len(s.order))
	for _, id := range s.order {
		list = append(list, s.machines[id])
	}
	return list
}

// GetByID returns a machine by ID and a boolean indicating whether it was found.
// The (value, ok) pattern is idiomatic Go — same as Python's dict.get() with a default.
func (s *Store) GetByID(id string) (Machine, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	m, ok := s.machines[id]
	return m, ok
}

// Create adds a new machine. Returns false if the ID already exists.
func (s *Store) Create(m Machine) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.machines[m.ID]; exists {
		return false
	}
	s.machines[m.ID] = m
	s.order = append(s.order, m.ID)
	return true
}

// Update replaces an existing machine. Returns false if the ID does not exist.
func (s *Store) Update(id string, m Machine) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.machines[id]; !exists {
		return false
	}
	m.ID = id // ensure ID cannot be changed via update body
	s.machines[id] = m
	return true
}

// Delete removes a machine by ID. Returns false if not found.
func (s *Store) Delete(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.machines[id]; !exists {
		return false
	}
	delete(s.machines, id)
	for i, oid := range s.order {
		if oid == id {
			s.order = append(s.order[:i], s.order[i+1:]...)
			break
		}
	}
	return true
}
