package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

type setPasswordRequest struct {
	Password string `json:"password"`
}

// setPassword handles POST /machines/{id}/password.
//
// Two mechanisms, depending on the machine:
//
//   - General-sudo machines (e.g. joseph-laptop): SSHes in and runs
//     `sudo -S chpasswd`, piping the machine's current SSHSudoPw (for sudo
//     auth) followed by "user:newpassword" on stdin — the same technique
//     screentime-timer.py uses for its lock/unlock feature. On success, the
//     machine's SSHSudoPw is updated in-memory to the new password so
//     subsequent sudo-dependent actions (shutdown, screentime lock) keep
//     working for the rest of this process's lifetime. This does NOT
//     persist to the remote .env — update JOSEPH_SUDO_PW there too (e.g.
//     via `make set-remote-env`) before the next deploy/restart, or it'll
//     revert to the old password. (This drift is exactly what broke SET
//     PASSWORD for joseph — see Part 18.01 in the doylestone440 doc.)
//
//   - HasScopedPasswordSet machines (e.g. maker on doylestone440): SSHUser
//     has no general sudo, so `sudo -S chpasswd` isn't available at all —
//     it fails with a permission error regardless of password. Instead
//     this runs a narrow NOPASSWD-scoped wrapper script
//     (/usr/local/bin/onoffapi-set-password-<sshuser>.sh) that only ever
//     changes that one account's own password. No sudo password is needed
//     or read (NOPASSWD), and there's no SSHSudoPw to keep in sync.
func (h *MachineHandler) setPassword(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	m, ok := h.store.GetByID(id)
	if !ok {
		writeError(w, http.StatusNotFound, "machine not found")
		return
	}
	if m.SSHUser == "" || m.SSHKeyPath == "" {
		writeError(w, http.StatusUnprocessableEntity, "machine has no SSH credentials")
		return
	}
	if !m.HasScopedPasswordSet && m.SSHSudoPw == "" {
		writeError(w, http.StatusUnprocessableEntity, "machine has no sudo password on file — cannot authenticate chpasswd")
		return
	}

	var req setPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if strings.TrimSpace(req.Password) == "" {
		writeError(w, http.StatusBadRequest, "password is required")
		return
	}

	keyBytes, err := os.ReadFile(m.SSHKeyPath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("could not read SSH key: %v", err))
		return
	}
	signer, err := ssh.ParsePrivateKey(keyBytes)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not parse SSH key")
		return
	}

	cfg := &ssh.ClientConfig{
		User:            m.SSHUser,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // acceptable on a trusted LAN
		Timeout:         5 * time.Second,
	}
	client, err := ssh.Dial("tcp", effectiveIP(m, h.networkMode.Get())+":22", cfg)
	if err != nil {
		writeError(w, http.StatusBadGateway, fmt.Sprintf("SSH dial failed: %v", err))
		return
	}
	defer client.Close()

	sess, err := client.NewSession()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not open SSH session")
		return
	}
	defer sess.Close()

	var cmd string
	if m.HasScopedPasswordSet {
		// NOPASSWD-scoped wrapper, hardcoded to this account only — just the
		// new password on stdin, no sudo auth line needed.
		cmd = "sudo /usr/local/bin/onoffapi-set-password-" + m.SSHUser + ".sh"
		sess.Stdin = strings.NewReader(req.Password + "\n")
	} else {
		// sudo -S consumes the first stdin line for its own password prompt,
		// then forwards the rest of stdin to chpasswd untouched.
		cmd = "sudo -S chpasswd"
		sess.Stdin = strings.NewReader(m.SSHSudoPw + "\n" + m.SSHUser + ":" + req.Password + "\n")
	}

	if err := sess.Run(cmd); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("password change failed: %v", err))
		return
	}

	// SSHSudoPw tracks the general-sudo password used to authenticate
	// `sudo -S chpasswd` itself — irrelevant for HasScopedPasswordSet
	// machines (NOPASSWD wrapper, no sudo auth involved), so leave it alone
	// there rather than overwriting it with the account's new login password.
	if !m.HasScopedPasswordSet {
		m.SSHSudoPw = req.Password
		h.store.Update(id, m)
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "password updated"})
}
