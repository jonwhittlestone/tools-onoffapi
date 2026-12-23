# tools-onoffapi — Design Spec

## Overview

A Go REST API hosted on `doylestonex` (Raspberry Pi, `howapped.zapto.org`) that allows remote power control of home machines — starting with `doylestone02` (192.168.0.203, MAC `58:47:ca:70:62:27`).

The project is built in three features, each shipped as a series of incremental commits to aid learning Go.

---

## Target Machine Context

| Machine | IP | MAC | Notes |
|---------|----|-----|-------|
| doylestone02 | 192.168.0.203 | 58:47:ca:70:62:27 | Auto-shuts down 23:59 via systemd timer. WoL enabled via nmcli. |

**doylestone02 SSH:**
```bash
ssh -i ~/.ssh/id_onoffapi_shutdown_doylestone02 jon@192.168.0.203
```

**doylestone02 shutdown (remote):**
```bash
ssh -i ~/.ssh/id_onoffapi_shutdown_doylestone02 jon@192.168.0.203 "sudo poweroff"
```

---

## Prerequisites

### 1. Install Go

Download the latest stable Go from https://go.dev/dl/

**On Linux/Pi:**
```bash
wget https://go.dev/dl/go1.22.4.linux-amd64.tar.gz
sudo rm -rf /usr/local/go
sudo tar -C /usr/local -xzf go1.22.4.linux-amd64.tar.gz

# Add to ~/.bashrc or ~/.zshrc:
export PATH=$PATH:/usr/local/go/bin
export GOPATH=$HOME/go
export PATH=$PATH:$GOPATH/bin

source ~/.bashrc
go version  # should print go1.22.x
```

**On Mac:**
```bash
brew install go
go version
```

### 2. Install VS Code Go extension

In VS Code: Extensions → search **"Go"** → install the official Go extension by the Go Team at Google.

On first open of a `.go` file, VS Code will prompt to install Go tools — accept all. This installs:
- `gopls` — language server (autocomplete, go to definition)
- `dlv` — debugger
- `staticcheck` — linter
- `goimports` — auto-format + auto-import

**Disable format-on-save for Markdown files**

`gopls` analyses Go code blocks inside `.md` files as if they were real Go code. It will flag illustrative snippets (e.g. an import block shown in isolation) as errors and `goimports` will silently strip those lines on save.

Add the following to `.vscode/settings.json` to prevent this:

```json
"[markdown]": {
    "editor.formatOnSave": false
}
```

### 3. Install Docker (for deployment)

```bash
# Ubuntu/Pi
sudo apt update && sudo apt install -y docker.io docker-compose
sudo usermod -aG docker $USER
# Log out and back in
docker --version
```

**Mac:** Install Docker Desktop from https://docker.com

### 4. Install make

```bash
# Ubuntu
sudo apt install make

# Mac (already present via Xcode tools)
make --version
```

### 5. Install wakeonlan (for Feature 3, on doylestonex)

```bash
sudo apt install wakeonlan
```

---

## Dependencies philosophy

This project uses **zero external Go packages** — only the standard library.

Rationale: Go's standard library is unusually complete. `net/http` (Go 1.22) has built-in method+path routing, `encoding/json` handles all serialisation, and `net/http/httptest` provides a full test harness. Adding a framework like Gin or Echo would reduce boilerplate slightly but obscure what Go itself is doing — which defeats the learning goal.

When you're comfortable with standard library patterns, Gin/Chi are worth evaluating for larger projects.

---

## Security

All routes except `GET /health` require an `X-API-Key` header. The server refuses to start if `API_KEY` is not set in the environment.

```bash
# Correct call
curl -H "X-API-Key: your-key" https://howapped.zapto.org/onoffapi/machines

# Missing key → 401
curl https://howapped.zapto.org/onoffapi/machines
```

**Generating a strong key:**
```bash
openssl rand -hex 32
```

Set this value as `API_KEY` in `.env` on doylestonex and in the GitHub Actions secret (`Settings → Secrets`) if you ever need it in CI.

---

## Go Concepts Cheatsheet (for FastAPI/Django developers)

| Python / FastAPI concept | Go equivalent |
|--------------------------|---------------|
| `pip install` | `go get` |
| `requirements.txt` | `go.mod` + `go.sum` |
| virtual environment | Go modules handle isolation |
| `@app.get("/path")` | `mux.HandleFunc("GET /path", handler)` |
| `def handler(req, res)` | `func handler(w http.ResponseWriter, r *http.Request)` |
| `pydantic` model | `struct` with json tags |
| `pytest` | `go test ./...` |
| `uvicorn main:app` | `go run main.go` |
| `docker build` | same |

**Key Go rules for newcomers:**
- Variables declared but not used → **compile error**
- Imports not used → **compile error**
- `gofmt` / `goimports` handles formatting — never argue with it
- Error handling is explicit: `if err != nil { ... }` — no exceptions
- Exported names (public) start with **capital letter**: `Machine`, `GetAll`
- Unexported (private) start lowercase: `store`, `findByID`

---

## Project Structure

```
tools-onoffapi/
├── main.go                    # Entry point — starts HTTP server, registers routes
├── go.mod                     # Module definition (like package.json)
├── go.sum                     # Dependency checksums (auto-managed, commit this)
├── Makefile                   # build / run / test shortcuts
├── Dockerfile                 # Multi-stage build → small production image
├── docker-compose.yml         # Local + production container config
├── .github/
│   └── workflows/
│       └── ci.yml             # GitHub Actions — runs tests on push
├── deploy/
│   └── deploy.sh              # rsync + SSH deploy to doylestonex
├── design/
│   └── spec.md                # This file
├── handlers/
│   ├── machines.go            # HTTP handler functions for /machines routes
│   └── machines_test.go       # Unit tests using net/http/httptest
└── models/
    └── machine.go             # Machine struct + in-memory store
```

---

## API Design

Base URL: `https://howapped.zapto.org/onoffapi`

### Health

| Method | Path | Response |
|--------|------|----------|
| GET | `/health` | `{"status": "ok"}` |

### Machines (Feature 1 — CRUD)

| Method | Path | Description |
|--------|------|-------------|
| GET | `/machines` | List all machines |
| GET | `/machines/{id}` | Get one machine |
| POST | `/machines` | Register a new machine |
| PUT | `/machines/{id}` | Update a machine |
| DELETE | `/machines/{id}` | Remove a machine |

### Power Control (Feature 3)

| Method | Path | Description |
|--------|------|-------------|
| POST | `/machines/{id}/wake` | Send WoL magic packet |
| POST | `/machines/{id}/shutdown` | SSH shutdown command |

---

## Machine Model

```json
{
  "id": "doylestone02",
  "name": "doylestone02",
  "ip": "192.168.0.203",
  "mac": "58:47:ca:70:62:27",
  "ssh_user": "jon",
  "ssh_key_path": "/home/jon/.ssh/id_onoffapi_shutdown_doylestone02",
  "notes": "Gaming/media PC. Auto-shuts down at 23:59."
}
```

---

## Incremental Commit Plan

Each commit is a self-contained, working step. Build and test after each one.

---

### Commit 1 — Hello Go: module init + health endpoint

**What you learn:** Go module system, basic HTTP server, JSON response, `http.HandleFunc`

**Files added:** `go.mod`, `main.go`

`main.go` at this commit imports **only standard library** packages — no local packages exist yet.

```go
// main.go
package main

import (
	"log"
	"net/http"
)

func main() {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}`))
	})

	log.Println("onoffapi listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}
```

```bash
go mod tidy          # nothing to fetch — stdlib only
go run main.go
curl localhost:8080/health
```

Expected: `{"status":"ok"}`

---

#### Relevant Docs

- [`net/http` — ServeMux](https://pkg.go.dev/net/http#ServeMux)
- [`net/http` — ServeMux.HandleFunc](https://pkg.go.dev/net/http#ServeMux.HandleFunc)
- [`net/http` — HandlerFunc](https://pkg.go.dev/net/http#HandlerFunc)

**What is a mux?**
`ServeMux` is an HTTP request *multiplexer* — it holds a table of URL patterns and their associated handlers. When a request arrives, it finds the most specific matching pattern and calls its handler. Think of it as Go's equivalent of FastAPI's `APIRouter` or Django's `urlpatterns`. You create one with `http.NewServeMux()` rather than using the struct's zero value directly.

**What is `HandleFunc`?**
`mux.HandleFunc(pattern, fn)` registers a plain function as the handler for a URL pattern. The function must have the signature `func(http.ResponseWriter, *http.Request)`. So yes — the second argument is a callback: Go calls it each time a request matches the pattern. In Commit 1 we pass an anonymous function inline; in later commits we pass named methods instead.

**`HandleFunc` vs `HandlerFunc` — easily confused**
| | What it is | What it does |
|---|---|---|
| `mux.HandleFunc(pattern, fn)` | A method on ServeMux | Registers a function as a route handler |
| `http.HandlerFunc(fn)` | A type adapter | Converts a plain function into an `http.Handler` interface value |

You use `HandleFunc` (the method) to register routes. You use `HandlerFunc` (the type) when a function expects an `http.Handler` but you only have a plain function — which comes up in Commit 5 when writing middleware.

#### Troubleshooting

**`go mod tidy` fails with "no matching versions for query latest" for `handlers` and `models`**

_Symptom:_ After checking out at Commit 1 and running `go mod tidy`, Go tries to resolve the `handlers` and `models` packages as external modules and fails:

```
go: github.com/jonwhittlestone/tools-onoffapi imports
        github.com/jonwhittlestone/tools-onoffapi/handlers: no matching versions for query "latest"
```

_Cause:_ The `main.go` committed at this step already imports `handlers` and `models` (the full, final version of the file was committed rather than the Commit 1-only health-endpoint version). `go mod tidy` sees those import paths and, because the directories don't exist yet, tries to fetch them as external modules — which don't exist on the module proxy.

_Fix:_ Commit 1's `main.go` should only contain the health endpoint, with no imports of local packages. The full `main.go` (with handlers/models wired up) belongs in Commit 3 or later, once those packages exist. If you've already committed the wrong file, either amend the commit or accept that `go mod tidy` must be run after Commits 2–3 are in place (i.e. once `handlers/` and `models/` directories exist on disk).

---

### Commit 2 — Machine model + in-memory store

**What you learn:** Go structs, JSON struct tags, maps as a simple in-memory data store, `sync.RWMutex` for concurrency safety, package organisation

**Files added:** `models/machine.go`

`main.go` is **unchanged** from Commit 1 — there are no HTTP routes for machines yet. The data layer exists but nothing wires it in.

```go
// models/machine.go
package models

import "sync"

type Machine struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	IP         string `json:"ip"`
	MAC        string `json:"mac"`
	SSHUser    string `json:"ssh_user,omitempty"`
	SSHKeyPath string `json:"ssh_key_path,omitempty"`
	Notes      string `json:"notes,omitempty"`
}

type Store struct {
	mu       sync.RWMutex
	machines map[string]Machine
}

func NewStore() *Store {
	s := &Store{machines: make(map[string]Machine)}
	s.machines["doylestone02"] = Machine{
		ID:         "doylestone02",
		Name:       "doylestone02",
		IP:         "192.168.0.203",
		MAC:        "58:47:ca:70:62:27",
		SSHUser:    "jon",
		SSHKeyPath: "/home/jon/.ssh/id_onoffapi_shutdown_doylestone02",
		Notes:      "Gaming/media PC. Auto-shuts down at 23:59 via systemd timer.",
	}
	return s
}

func (s *Store) GetAll() []Machine {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := make([]Machine, 0, len(s.machines))
	for _, m := range s.machines {
		list = append(list, m)
	}
	return list
}

func (s *Store) GetByID(id string) (Machine, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	m, ok := s.machines[id]
	return m, ok
}
```

```bash
go build ./...   # verifies models package compiles — no server changes yet
```

---

### Commit 3 — GET /machines and GET /machines/{id}

**What you learn:** Handler functions, path parameters (Go 1.22 `{id}` syntax), JSON encoding, 404 handling

**Files added:** `handlers/machines.go`
**Files modified:** `main.go`

`handlers/machines.go` at this commit has **read-only** handlers. Write operations come in Commit 4.

```go
// handlers/machines.go (Commit 3 — GET only)
package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/jonwhittlestone/tools-onoffapi/models"
)

type MachineHandler struct {
	store *models.Store
}

func NewMachineHandler(store *models.Store) *MachineHandler {
	return &MachineHandler{store: store}
}

// RegisterRoutes — GET routes only at this commit
func (h *MachineHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /machines", h.listMachines)
	mux.HandleFunc("GET /machines/{id}", h.getMachine)
}

func (h *MachineHandler) listMachines(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.store.GetAll())
}

func (h *MachineHandler) getMachine(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	machine, ok := h.store.GetByID(id)
	if !ok {
		writeError(w, http.StatusNotFound, "machine not found")
		return
	}
	writeJSON(w, http.StatusOK, machine)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
```

`main.go` is updated to import `handlers` and `models` — no middleware yet, so no `API_KEY` requirement.

```go
// main.go (Commit 3)
package main

import (
	"log"
	"net/http"

	"github.com/jonwhittlestone/tools-onoffapi/handlers"
	"github.com/jonwhittlestone/tools-onoffapi/models"
)

func main() {
	store := models.NewStore()
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}`))
	})

	machineHandler := handlers.NewMachineHandler(store)
	machineHandler.RegisterRoutes(mux)

	log.Println("onoffapi listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}
```

```bash
go run main.go
curl localhost:8080/health
curl localhost:8080/machines
curl localhost:8080/machines/doylestone02
curl localhost:8080/machines/unknown   # 404
```


### Troubleshooting

**Go code snippets in spec.md show red underlines and lines are removed on save**

_Symptom:_ Editing a Go code block in this file causes red underlines on import lines, and saving strips those lines silently.

_Cause:_ `gopls` analyses Go code blocks inside `.md` files as real Go. Illustrative snippets (e.g. an import block shown in isolation without the rest of the file) are flagged as errors, and `goimports` removes the "unused" imports on save — exactly as it would in a `.go` file.

_Fix:_ Add the following to `.vscode/settings.json` to disable format-on-save for Markdown files (see Prerequisites §2):

```json
"[markdown]": {
    "editor.formatOnSave": false
}
```

---

### Commit 4 — POST, PUT, DELETE handlers

**What you learn:** Reading request body (`json.NewDecoder`), HTTP status codes, mutating the store

**Files modified:** `handlers/machines.go`, `models/machine.go` (add `Create`, `Update`, `Delete` methods)

`main.go` is **unchanged** — `RegisterRoutes` is extended to cover all routes and the new store methods are called internally.

Add to `models/machine.go`:

```go
func (s *Store) Create(m Machine) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.machines[m.ID]; exists {
		return false
	}
	s.machines[m.ID] = m
	return true
}

func (s *Store) Update(id string, m Machine) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.machines[id]; !exists {
		return false
	}
	m.ID = id
	s.machines[id] = m
	return true
}

func (s *Store) Delete(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.machines[id]; !exists {
		return false
	}
	delete(s.machines, id)
	return true
}
```

Update `RegisterRoutes` and add write handlers to `handlers/machines.go`:

```go
func (h *MachineHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /machines", h.listMachines)
	mux.HandleFunc("GET /machines/{id}", h.getMachine)
	mux.HandleFunc("POST /machines", h.createMachine)
	mux.HandleFunc("PUT /machines/{id}", h.updateMachine)
	mux.HandleFunc("DELETE /machines/{id}", h.deleteMachine)
}

func (h *MachineHandler) createMachine(w http.ResponseWriter, r *http.Request) {
	var m models.Machine
	if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if m.ID == "" || m.Name == "" || m.IP == "" || m.MAC == "" {
		writeError(w, http.StatusBadRequest, "id, name, ip and mac are required")
		return
	}
	if !h.store.Create(m) {
		writeError(w, http.StatusConflict, "machine with that id already exists")
		return
	}
	writeJSON(w, http.StatusCreated, m)
}

func (h *MachineHandler) updateMachine(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var m models.Machine
	if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if !h.store.Update(id, m) {
		writeError(w, http.StatusNotFound, "machine not found")
		return
	}
	updated, _ := h.store.GetByID(id)
	writeJSON(w, http.StatusOK, updated)
}

func (h *MachineHandler) deleteMachine(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !h.store.Delete(id) {
		writeError(w, http.StatusNotFound, "machine not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
```

```bash
go run main.go

# Create
curl -X POST localhost:8080/machines \
  -H 'Content-Type: application/json' \
  -d '{"id":"test","name":"test","ip":"192.168.0.99","mac":"aa:bb:cc:dd:ee:ff"}'

# Update
curl -X PUT localhost:8080/machines/test \
  -H 'Content-Type: application/json' \
  -d '{"name":"test-updated","ip":"192.168.0.99","mac":"aa:bb:cc:dd:ee:ff"}'

# Delete
curl -X DELETE localhost:8080/machines/test
```

---

### Commit 5 — API key middleware

**What you learn:** Go middleware pattern — wrapping `http.Handler` to add cross-cutting behaviour, reading environment variables

**Files added:** `handlers/middleware.go`
**Files modified:** `main.go`

```go
// handlers/middleware.go
package handlers

import "net/http"

func RequireAPIKey(apiKey string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			next.ServeHTTP(w, r)
			return
		}
		key := r.Header.Get("X-API-Key")
		if key == "" || key != apiKey {
			writeError(w, http.StatusUnauthorized, "missing or invalid API key")
			return
		}
		next.ServeHTTP(w, r)
	})
}
```

`main.go` gains the `API_KEY` env-var guard and wraps the mux with the middleware:

```go
// main.go (Commit 5 — final state)
package main

import (
	"log"
	"net/http"
	"os"

	"github.com/jonwhittlestone/tools-onoffapi/handlers"
	"github.com/jonwhittlestone/tools-onoffapi/models"
)

func main() {
	store := models.NewStore()
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}`))
	})

	machineHandler := handlers.NewMachineHandler(store)
	machineHandler.RegisterRoutes(mux)

	apiKey := os.Getenv("API_KEY")
	if apiKey == "" {
		log.Fatal("API_KEY environment variable is required")
	}

	protected := handlers.RequireAPIKey(apiKey, mux)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("onoffapi listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, protected))
}
```

```bash
export API_KEY=devkey
go run main.go

curl localhost:8080/health                            # no auth required
curl localhost:8080/machines                          # 401 — missing key
curl -H 'X-API-Key: devkey' localhost:8080/machines  # 200
```

---

### Commit 6 — Unit tests

**What you learn:** Go's built-in `testing` package, `net/http/httptest` for handler testing, table-driven tests

**Files added:** `handlers/machines_test.go`, `handlers/middleware_test.go`

```bash
go test ./...         # run all tests
go test -v ./...      # verbose output
go test -cover ./...  # with coverage %
```

#### Using Delve for step debugging

Go's equivalent of Python's `ipdb` is [Delve](https://github.com/go-delve/delve) (`dlv`). The VS Code Go extension bundles it — no separate install needed.

Add `.vscode/launch.json` to the project root:

```json
{
    "version": "0.2.0",
    "configurations": [
        {
            "name": "Run onoffapi",
            "type": "go",
            "request": "launch",
            "mode": "auto",
            "program": "${workspaceFolder}",
            "env": {
                "API_KEY": "devkey",
                "PORT": "8080"
            }
        }
    ]
}
```

Then:
1. Click in the gutter next to any line to set a breakpoint (red dot)
2. Press **F5** — VS Code compiles and launches with Delve attached
3. Hit the endpoint with `curl` — execution pauses at your breakpoint
4. Use the debug toolbar to step through code

| `ipdb` | VS Code + Delve |
|--------|----------------|
| `import ipdb; ipdb.set_trace()` | Click gutter to set breakpoint |
| `n` next line | F10 step over |
| `s` step into | F11 step into |
| `c` continue | F5 continue |
| `p variable` | Hover over variable, or the Variables panel |

---

### Commit 7 — Makefile

**What you learn:** Make targets as a project CLI — same pattern as the kaizen project

**Files added:** `Makefile`

```bash
make run      # go run main.go
make build    # compile binary to ./bin/onoffapi
make test     # go test ./...
make fmt      # gofmt + goimports
```

---

### Commit 8 — Dockerfile + docker-compose.yml

**What you learn:** Multi-stage Go Docker build (builder → minimal final image), how Go compiles to a single static binary

**Files added:** `Dockerfile`, `docker-compose.yml`

```bash
make docker-build
make docker-up
curl localhost:8082/health
make docker-down
```

Port `8082` chosen to avoid clashing with kaizen (3001) and browsernotes.

---

### Commit 9 — GitHub Actions CI

**What you learn:** CI pipeline for Go — install Go, run tests, report pass/fail on every push

**Files added:** `.github/workflows/ci.yml`

Push to GitHub — check the Actions tab. Tests run automatically on every PR and push to main.

---

### Commit 10 — Deploy script

**What you learn:** How to ship a Go binary to a remote server via rsync + SSH, then restart via docker-compose

**Files added:** `deploy/deploy.sh`, `deploy/onoffapi-traefik.yml`
**Files modified:** `docker-compose.yml`

```bash
make deploy   # rsyncs project, installs Traefik config, restarts container on doylestonex
```

#### Traefik configuration (doylestonex)

doylestonex runs Traefik v3 as a reverse proxy with the **file provider** — each app drops a `.yml` file into `~/traefik/config/dynamic/` and Traefik picks it up immediately via its file watcher (no restart needed).

**`deploy/onoffapi-traefik.yml`** defines two routers:

| Router | Entrypoint | Rule | Middlewares |
|--------|-----------|------|-------------|
| `onoffapi` | `web` (port 80) | `Host + PathPrefix(/onoffapi)` | `https-redirect` |
| `onoffapi-secure` | `websecure` (port 443) | `Host + PathPrefix(/onoffapi)` | `onoffapi-strip-prefix` + TLS |

The `stripPrefix` middleware rewrites `/onoffapi/health` → `/health` before forwarding to the container, so the Go router sees clean paths.

The service URL uses the Docker container name: `http://onoffapi:8080`. This works because all app containers join the shared `proxy` Docker network, which Traefik is also on.

**`docker-compose.yml`** already declares:
```yaml
networks:
  proxy:
    external: true   # shared Traefik proxy network
```

**`deploy/deploy.sh`** copies the Traefik config on every deploy:
```bash
scp deploy/onoffapi-traefik.yml "$REMOTE_USER@$REMOTE_HOST:$HOME/traefik/config/dynamic/onoffapi.yml"
```

After a successful deploy, the API is reachable at:
```
https://howapped.zapto.org/onoffapi/health
```

---

## Feature 2 — Simple Frontend

A minimal HTML/JS single-page app served by the Go API itself (no separate server needed). Shows a list of registered machines with Wake / Shutdown buttons.

Served at: `GET /` → serves `static/index.html`

Tech: vanilla HTML + `fetch()` calls to the REST API. No React/Vue — keep it simple and deployable as static files embedded in the Go binary.

---

## Feature 2 — Incremental Commit Plan

---

### Commit 11 — Embed static files + serve index.html

**What you learn:** Go's `//go:embed` directive, `embed.FS`, serving embedded static files with `http.FileServer` — the whole frontend ships inside the compiled binary, no separate file server needed.

**Files added:** `static/index.html`
**Files modified:** `main.go`, `handlers/middleware.go`, `deploy/deploy.sh`

```html
<!-- static/index.html — minimal shell, just proves the route works -->
<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <title>onoffapi</title>
</head>
<body>
    <h1>onoffapi</h1>
    <p>Machine control panel — loading…</p>
</body>
</html>
```

Add to `main.go` (the `//go:embed` directive must appear immediately above the `var`):

```go
import (
    "embed"
    "io/fs"
    // ... existing imports ...
)

//go:embed static
var staticFiles embed.FS

func main() {
    // ... existing store / mux setup ...

    // Serve embedded static files at GET /
    staticFS, _ := fs.Sub(staticFiles, "static")
    mux.Handle("GET /", http.FileServer(http.FS(staticFS)))

    // ... existing route registration and server start ...
}
```

`handlers/middleware.go` — only `/machines` routes require an API key; the frontend and `/health` are public:

```go
import (
    "net/http"
    "strings"
)

func RequireAPIKey(apiKey string, next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        // Public routes — no API key required
        if r.URL.Path == "/health" || !strings.HasPrefix(r.URL.Path, "/machines") {
            next.ServeHTTP(w, r)
            return
        }
        key := r.Header.Get("X-API-Key")
        if key == "" || key != apiKey {
            writeError(w, http.StatusUnauthorized, "missing or invalid API key")
            return
        }
        next.ServeHTTP(w, r)
    })
}
```

`deploy/deploy.sh` — use `--build` to force `podman-compose` to rebuild the image from source on every deploy:

```bash
podman-compose down || true && podman-compose up -d --build
```

```bash
go run main.go
open http://localhost:8080        # shows the page, no API key needed
curl localhost:8080/machines      # 401 — still protected
```

#### Relevant Docs

- [`embed` package](https://pkg.go.dev/embed) — `//go:embed` directive and `embed.FS`
- [`io/fs.Sub`](https://pkg.go.dev/io/fs#Sub) — strips the `static/` prefix so `/index.html` is served at `/`, not `/static/index.html`
- [`http.FileServer`](https://pkg.go.dev/net/http#FileServer) — serves an `fs.FS` over HTTP

#### Troubleshooting

**`pattern static: no matching files found` at build time**

The `//go:embed static` directive requires the `static/` directory to exist and contain at least one file at compile time. Create `static/index.html` before running `go build` or `go run`.

**Deployed container serves stale binary after `make deploy`**

_Symptom:_ Source files are correct on doylestonex but the running container behaves as if built from old code.

_Cause:_ `podman-compose up -d` without `--build` reuses the cached image (`tools-onoffapi_onoffapi:latest`) from the previous build, even if source files have changed on disk.

_Fix:_ Always pass `--build` to force a rebuild: `podman-compose up -d --build`. This is already set in `deploy/deploy.sh`.

---

### Commit 12 — Machine list UI

**What you learn:** `fetch()` with custom headers, rendering JSON into the DOM, handling the API key from the browser.

**Files modified:** `static/index.html`
**Files added:** `static/style.css`

```html
<!-- static/index.html (Commit 12) -->
<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <title>onoffapi</title>
    <link rel="stylesheet" href="style.css">
</head>
<body>
    <h1>Machines</h1>
    <div id="machines"></div>

    <script>
        const apiKey = localStorage.getItem('apiKey') || prompt('Enter API key:');
        localStorage.setItem('apiKey', apiKey);

        async function loadMachines() {
            const res = await fetch('/machines', {
                headers: { 'X-API-Key': apiKey }
            });
            if (!res.ok) { document.getElementById('machines').textContent = 'Error: ' + res.status; return; }
            const machines = await res.json();
            document.getElementById('machines').innerHTML = machines.map(m => `
                <div class="machine">
                    <h2>${m.name}</h2>
                    <p><strong>IP:</strong> ${m.ip}</p>
                    <p><strong>MAC:</strong> ${m.mac}</p>
                    ${m.notes ? `<p>${m.notes}</p>` : ''}
                </div>
            `).join('');
        }

        loadMachines();
    </script>
</body>
</html>
```

```css
/* static/style.css */
body { font-family: sans-serif; max-width: 800px; margin: 2rem auto; padding: 0 1rem; }
.machine { border: 1px solid #ddd; border-radius: 6px; padding: 1rem; margin: 1rem 0; }
.machine h2 { margin: 0 0 0.5rem; }
button { margin-right: 0.5rem; padding: 0.4rem 1rem; cursor: pointer; }
```

```bash
go run main.go
# Open http://localhost:8080 — enter API key when prompted, machine list renders
```

---

### Commit 12b — Login page

**What you learn:** Gating UI behind a localStorage-persisted session, replacing `prompt()` with a real HTML form, showing/hiding sections with `display` toggling.

**Files modified:** `static/index.html`, `static/style.css`

The API key doubles as the password. On first visit the login form is shown; on submit the key is stored in `localStorage` and the machine list loads. On subsequent visits the stored key is used directly — no login required. A logout button clears the key and returns to the login form.

```html
<!-- static/index.html (Commit 12b) -->
<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <title>onoffapi</title>
    <link rel="stylesheet" href="./style.css">
</head>
<body>
    <div id="login">
        <h1>onoffapi</h1>
        <form id="login-form">
            <label for="password">API key</label>
            <input type="password" id="password" placeholder="Enter API key" autofocus>
            <button type="submit">Login</button>
        </form>
        <p id="login-error" class="error"></p>
    </div>

    <div id="app" style="display:none">
        <h1>Machines <button id="logout">Logout</button></h1>
        <div id="machines"></div>
    </div>

    <script>
        let apiKey = localStorage.getItem('apiKey');

        async function loadMachines() {
            const res = await fetch('./machines', {
                headers: { 'X-API-Key': apiKey }
            });
            if (!res.ok) {
                if (res.status === 401) { logout(); return; }
                document.getElementById('machines').textContent = 'Error: ' + res.status;
                return;
            }
            const machines = await res.json();
            document.getElementById('machines').innerHTML = machines.map(m => `
                <div class="machine">
                    <h2>${m.name}</h2>
                    <p><strong>IP:</strong> ${m.ip}</p>
                    <p><strong>MAC:</strong> ${m.mac}</p>
                    ${m.notes ? `<p>${m.notes}</p>` : ''}
                </div>
            `).join('');
        }

        function showApp() {
            document.getElementById('login').style.display = 'none';
            document.getElementById('app').style.display = '';
            loadMachines();
        }

        function logout() {
            localStorage.removeItem('apiKey');
            apiKey = null;
            document.getElementById('app').style.display = 'none';
            document.getElementById('login').style.display = '';
            document.getElementById('password').value = '';
        }

        document.getElementById('login-form').addEventListener('submit', async e => {
            e.preventDefault();
            apiKey = document.getElementById('password').value.trim();
            const res = await fetch('./machines', { headers: { 'X-API-Key': apiKey } });
            if (!res.ok) {
                document.getElementById('login-error').textContent = 'Invalid API key';
                return;
            }
            localStorage.setItem('apiKey', apiKey);
            showApp();
        });

        document.getElementById('logout').addEventListener('click', logout);

        if (apiKey) { showApp(); } else { document.getElementById('login').style.display = ''; }
    </script>
</body>
</html>
```

```css
/* additions to static/style.css */
#login { max-width: 360px; margin: 4rem auto; padding: 2rem; border: 1px solid #ddd; border-radius: 8px; }
#login h1 { margin-top: 0; }
#login input { display: block; width: 100%; padding: 0.5rem; margin: 0.5rem 0 1rem; box-sizing: border-box; }
.error { color: #c00; min-height: 1.2em; }
#logout { float: right; font-size: 0.8rem; }
```

```bash
go run main.go
# Open http://localhost:8080 — login form shown on first visit
# Enter API key → machine list renders
# Refresh — machine list shown directly (key persisted in localStorage)
```

---

### Commit 13 — Wake / Shutdown action buttons

**What you learn:** `fetch()` POST requests from the browser, button loading state, graceful error display. The endpoints themselves come in Feature 3 — buttons return 404 until then.

**Files modified:** `static/index.html`

Add Wake and Shutdown buttons to each machine card:

```javascript
// Replace the machine card innerHTML in loadMachines() with:
`<div class="machine">
    <h2>${m.name}</h2>
    <p><strong>IP:</strong> ${m.ip}</p>
    <p><strong>MAC:</strong> ${m.mac}</p>
    ${m.notes ? `<p>${m.notes}</p>` : ''}
    <button onclick="action('${m.id}', 'wake', this)">Wake</button>
    <button onclick="action('${m.id}', 'shutdown', this)">Shutdown</button>
    <span class="status" id="status-${m.id}"></span>
</div>`

// Add the action() function:
async function action(id, cmd, btn) {
    btn.disabled = true;
    const statusEl = document.getElementById('status-' + id);
    statusEl.textContent = cmd + '…';
    try {
        const res = await fetch('/machines/' + id + '/' + cmd, {
            method: 'POST',
            headers: { 'X-API-Key': apiKey }
        });
        statusEl.textContent = res.ok ? 'OK' : 'Error ' + res.status;
    } catch (e) {
        statusEl.textContent = 'Network error';
    } finally {
        btn.disabled = false;
    }
}
```

```css
/* Add to style.css */
.status { margin-left: 0.5rem; font-style: italic; color: #555; }
button:disabled { opacity: 0.5; cursor: not-allowed; }
```

```bash
go run main.go
# Wake/Shutdown buttons appear — return 404 until Feature 3 adds the routes
```

---

## Feature 3 — Wake and Shutdown

The ☀️ WAKE and 🌙 SHUTDOWN buttons from Feature 2 currently return 404. Feature 3 implements the two POST endpoints that back them. Both run on doylestonex, which is on the same LAN as the machines being controlled.

---

### Commit 14 — Wake-on-LAN endpoint

**What you learn:** UDP networking with Go's `net` package, constructing a fixed-layout binary packet by hand, broadcast addresses.

**Files added:** `handlers/wake.go`, `handlers/wake_test.go`
**Files modified:** `handlers/machines.go` (register route)

A WoL magic packet is exactly 102 bytes:
- 6 bytes of `0xFF`
- The 6-byte MAC address repeated 16 times

It is sent as a UDP datagram to the broadcast address `255.255.255.255:9`. No external tool or library is needed — pure stdlib.

```go
// handlers/wake.go
package handlers

import (
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"strings"
)

func buildMagicPacket(mac string) ([]byte, error) {
	parts := strings.Split(strings.ReplaceAll(mac, "-", ":"), ":")
	if len(parts) != 6 {
		return nil, fmt.Errorf("invalid MAC address: %s", mac)
	}
	macBytes, err := hex.DecodeString(strings.Join(parts, ""))
	if err != nil {
		return nil, fmt.Errorf("invalid MAC address: %w", err)
	}

	pkt := make([]byte, 102)
	for i := 0; i < 6; i++ {
		pkt[i] = 0xFF
	}
	for i := 1; i <= 16; i++ {
		copy(pkt[i*6:], macBytes)
	}
	return pkt, nil
}

func (h *MachineHandler) wake(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	m, ok := h.store.GetByID(id)
	if !ok {
		writeError(w, http.StatusNotFound, "machine not found")
		return
	}

	pkt, err := buildMagicPacket(m.MAC)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	conn, err := net.Dial("udp", "255.255.255.255:9")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not open UDP socket")
		return
	}
	defer conn.Close()
	conn.Write(pkt)

	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"status":"wake packet sent"}`))
}
```

Register in `handlers/machines.go`:

```go
// Add inside RegisterRoutes:
mux.HandleFunc("POST /machines/{id}/wake", h.wake)
```

```go
// handlers/wake_test.go
package handlers_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jonwhittlestone/tools-onoffapi/handlers"
	"github.com/jonwhittlestone/tools-onoffapi/models"
)

func TestBuildMagicPacket(t *testing.T) {
	// Valid MAC — packet must be 102 bytes, first 6 = 0xFF, bytes 6-11 = MAC
	pkt, err := handlers.BuildMagicPacketExported("58:47:ca:70:62:27")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pkt) != 102 {
		t.Fatalf("expected 102 bytes, got %d", len(pkt))
	}
	for i := 0; i < 6; i++ {
		if pkt[i] != 0xFF {
			t.Fatalf("byte %d: expected 0xFF, got %02x", i, pkt[i])
		}
	}
}

func TestWakeNotFound(t *testing.T) {
	store := models.NewStore()
	h := handlers.NewMachineHandler(store)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	req := httptest.NewRequest("POST", "/machines/unknown/wake", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}
```

> **Note on exported test helper:** To test `buildMagicPacket` (unexported), either move the test into package `handlers` (not `handlers_test`) or export a thin wrapper. The example above uses a wrapper `BuildMagicPacketExported` — add it as a `export_test.go` file in the handlers package.

```bash
go test ./handlers/...
# POST /machines/doylestone02/wake → {"status":"wake packet sent"}
```

---

#### Testing WoL to 192.168.0.203 from another Claude Code session

**Pre-condition:** doylestone02 (192.168.0.203) must be powered off before running this test. The API must be deployed and running on doylestonex.

**Instructions for Claude:**

1. Confirm the deployed API is healthy:
   ```bash
   curl -sf https://howapped.zapto.org/onoffapi/health
   # expect: {"status":"ok"}
   ```

2. Hit the wake endpoint with the API key:
   ```bash
   curl -s -X POST https://howapped.zapto.org/onoffapi/machines/doylestone02/wake \
     -H "X-API-Key: f4e286dad0a26425b4db82b47459f4204589900c743bc90a727548336691f297"
   # expect: {"status":"wake packet sent","broadcast":"192.168.0.255:9"}
   ```

3. Poll until doylestone02 responds to ping (allow up to 90 seconds for POST→BIOS→boot):
   ```bash
   for i in $(seq 1 18); do
     ping -c1 -W2 192.168.0.203 &>/dev/null && echo "doylestone02 is up" && break
     echo "attempt $i — still offline, waiting 5s…"; sleep 5
   done
   ```

4. If it comes up, the WoL implementation is confirmed working end-to-end.
   If it does not respond after 90 s, check:
   - WoL is enabled in doylestone02 BIOS/UEFI settings
   - The NIC power setting in the OS (on Linux: `ethtool -s eno1 wol g`)
   - That doylestonex and doylestone02 are on the same LAN segment (both on 192.168.0.0/24)


### Commit 15 — SSH shutdown endpoint

#### Pre-requisites — SSH key setup

The shutdown handler reads a private key from `SSHKeyPath` at runtime. The key is **not** embedded in the binary or the image — it is mounted into the container as a read-only volume at deploy time.

**1. Generate a keypair on doylestonex** (once):
```bash
ssh-keygen -t ed25519 -f /home/admin/.ssh/id_onoffapi_shutdown_doylestone02 -N ""
```

**2. Authorise it on doylestone02:**
```bash
ssh-copy-id -i /home/admin/.ssh/id_onoffapi_shutdown_doylestone02.pub jon@192.168.0.203
# verify:
ssh -i /home/admin/.ssh/id_onoffapi_shutdown_doylestone02 jon@192.168.0.203 "echo ok"
```

**3. Allow passwordless `sudo poweroff` on doylestone02** — the SSH session has no TTY so sudo needs `NOPASSWD`. Run this directly on doylestone02 (requires an interactive terminal — cannot be done over a non-interactive SSH session):
```bash
echo 'jon ALL=(ALL) NOPASSWD: /sbin/poweroff, /usr/sbin/poweroff' | sudo tee /etc/sudoers.d/onoffapi-poweroff
sudo chmod 440 /etc/sudoers.d/onoffapi-poweroff
```

Verify it works without a password:
```bash
sudo -n /usr/sbin/poweroff --help 2>&1 | head -1   # should NOT prompt for password
```

Then confirm end-to-end from doylestonex:
```bash
ssh -i /home/admin/.ssh/id_onoffapi_shutdown_doylestone02 jon@192.168.0.203 'sudo -n poweroff'
# machine powers off — connection drops cleanly
```

**4. Mount the key into the container** — `deploy.sh` passes `-v` to `podman run` so the key is available at the same path inside the container without being baked into the image:
```bash
-v /home/admin/.ssh/id_onoffapi_shutdown_doylestone02:/home/admin/.ssh/id_onoffapi_shutdown_doylestone02:ro
```

**5. Update `SSHKeyPath` in `models/machine.go`** to the in-container path (mirrors the host path):
```go
SSHKeyPath: "/home/admin/.ssh/id_onoffapi_shutdown_doylestone02",
```

---

**What you learn:** Adding an external Go module (`golang.org/x/crypto/ssh`), reading a PEM private key file, opening an SSH session and running a remote command.

**Files added:** `handlers/shutdown.go`, `handlers/shutdown_test.go`
**Files modified:** `handlers/machines.go` (register route), `go.mod`, `go.sum`

```go
// handlers/shutdown.go
package handlers

import (
	"fmt"
	"net/http"
	"os"
	"time"

	"golang.org/x/crypto/ssh"
)

func (h *MachineHandler) shutdown(w http.ResponseWriter, r *http.Request) {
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
	client, err := ssh.Dial("tcp", m.IP+":22", cfg)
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

	if err := sess.Run("sudo poweroff"); err != nil {
		// poweroff severs the connection — a "process exited" error is expected
		_ = err
	}

	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"status":"shutdown command sent"}`))
}
```

Register in `handlers/machines.go`:

```go
mux.HandleFunc("POST /machines/{id}/shutdown", h.shutdown)
```

Add the dependency:

```bash
go get golang.org/x/crypto/ssh
go mod tidy
```

```bash
go test ./...
# POST /machines/doylestone02/shutdown → {"status":"shutdown command sent"}
```

> **Security note:** `ssh.InsecureIgnoreHostKey()` skips host-key verification. This is acceptable here because the connection is to a fixed LAN IP managed by the same person. On an untrusted network, store and verify the expected host key instead.

---

### Commit 16 — Machine state polling (button enable/disable)

**What you learn:** `setInterval` for recurring browser-side polling, `fetch` with `AbortSignal` for timeout, conditionally enabling/disabling buttons based on state.

**Files modified:** `static/index.html`, `static/style.css`

Add a new Go endpoint `GET /machines/{id}/ping` that attempts a TCP dial to the machine's IP on port 22 (SSH port) and returns `{"reachable":true/false}`. The frontend polls this every 10 seconds per machine and reflects state in the buttons:

- **☀️ WAKE** — disabled (greyed) when machine is reachable (already on); enabled when unreachable
- **🌙 SHUTDOWN** — disabled when machine is unreachable (already off or no SSH); enabled when reachable

```go
// GET /machines/{id}/ping — lightweight reachability check via TCP dial to :22
// Returns {"reachable":true} if the SSH port answers within 2s, {"reachable":false} otherwise.
func (h *MachineHandler) ping(w http.ResponseWriter, r *http.Request) {
    id := r.PathValue("id")
    m, ok := h.store.GetByID(id)
    if !ok {
        writeError(w, http.StatusNotFound, "machine not found")
        return
    }
    conn, err := net.DialTimeout("tcp", m.IP+":22", 2*time.Second)
    reachable := err == nil
    if conn != nil {
        conn.Close()
    }
    w.Header().Set("Content-Type", "application/json")
    if reachable {
        w.Write([]byte(`{"reachable":true}`))
    } else {
        w.Write([]byte(`{"reachable":false}`))
    }
}
```

Frontend polling (added inside `loadMachines()` after rendering cards):

```javascript
// Apply reachability state to a machine card immediately
function applyState(machineId, reachable) {
    const card = document.getElementById('status-' + machineId).closest('.machine');
    card.querySelector('[data-cmd="wake"]').disabled = reachable;
    card.querySelector('[data-cmd="shutdown"]').disabled = !reachable;
    card.querySelector('.state-indicator').textContent = reachable ? '🟢 online' : '🔴 offline';
}

// Poll reachability for each machine every 10 seconds
function pollState(machineId) {
    async function check() {
        try {
            const res = await fetch('./machines/' + machineId + '/ping', {
                headers: { 'X-API-Key': apiKey },
                signal: AbortSignal.timeout(3000)
            });
            if (!res.ok) return;
            const { reachable } = await res.json();
            applyState(machineId, reachable);
        } catch (_) {}
    }
    check();
    return setInterval(check, 10000);
}
```

After a successful wake or shutdown, call `applyState` immediately so buttons reflect the new expected state without waiting for the next poll cycle. Update `action()`:

```javascript
async function action(id, cmd, btn) {
    btn.disabled = true;
    const statusEl = document.getElementById('status-' + id);
    statusEl.textContent = cmd + '…';
    try {
        const res = await fetch('./machines/' + id + '/' + cmd, {
            method: 'POST',
            headers: { 'X-API-Key': apiKey }
        });
        if (res.ok) {
            statusEl.textContent = 'OK';
            // Optimistically flip button state — poll will correct if wrong
            applyState(id, cmd === 'wake');
        } else {
            statusEl.textContent = 'Error ' + res.status;
            btn.disabled = false;
        }
    } catch (e) {
        statusEl.textContent = 'Network error';
        btn.disabled = false;
    }
}
```

> After a successful `wake`, `applyState(id, true)` disables WAKE and enables SHUTDOWN.
> After a successful `shutdown`, `applyState(id, false)` disables SHUTDOWN and enables WAKE.
> The next poll will correct state if the operation didn't actually change reachability.

Add `data-cmd` attributes to the buttons so the poll function can target them:
```html
<button data-cmd="wake"     onclick="action('${m.id}','wake',this)">☀️ WAKE</button>
<button data-cmd="shutdown" onclick="action('${m.id}','shutdown',this)">🌙 SHUTDOWN</button>
<span class="state-indicator"></span>
```

```css
/* style.css additions */
.state-indicator { font-size: 0.85rem; margin-left: 0.5rem; }
button:disabled { opacity: 0.35; cursor: not-allowed; }
```

---

### Commit 17 — Mobile viewport, responsive layout, and light/dark theme

**What you learn:** `<meta name="viewport">`, CSS `max-width` with `box-sizing`, `prefers-color-scheme` media query, toggling a `data-theme` attribute with JS, persisting user preference in `localStorage`.

**Files modified:** `static/index.html`, `static/style.css`

**1. Add viewport meta tag** to `<head>` — without this, mobile browsers render the page at ~980px and scale it down, requiring pinch-to-zoom:
```html
<meta name="viewport" content="width=device-width, initial-scale=1">
```

**2. Ensure buttons and cards fill available width** so there is no content wider than the screen:
```css
.machine-actions button { width: 100%; box-sizing: border-box; }
.machine { box-sizing: border-box; }
```

**3. Light/dark theme switcher** — CSS custom properties define both palettes; a toggle button in the app header switches between them and persists the choice in `localStorage`. Defaults to the OS preference via `prefers-color-scheme`.

```css
/* style.css — theme variables */
:root {
    --bg: #ffffff; --fg: #111111;
    --card-border: #dddddd; --muted: #555555;
}
[data-theme="dark"] {
    --bg: #1a1a1a; --fg: #eeeeee;
    --card-border: #444444; --muted: #aaaaaa;
}
@media (prefers-color-scheme: dark) {
    :root:not([data-theme="light"]) {
        --bg: #1a1a1a; --fg: #eeeeee;
        --card-border: #444444; --muted: #aaaaaa;
    }
}
body { background: var(--bg); color: var(--fg); }
.machine { border-color: var(--card-border); }
.status, .state-indicator { color: var(--muted); }
```

```html
<!-- Add theme toggle button next to logout in #app header -->
<h1>Machines <button id="theme-toggle">🌓</button> <button id="logout">Logout</button></h1>
```

```javascript
// Theme toggle — persists to localStorage, respects OS default on first visit
const root = document.documentElement;
const saved = localStorage.getItem('theme');
if (saved) root.setAttribute('data-theme', saved);

document.getElementById('theme-toggle').addEventListener('click', () => {
    const next = root.getAttribute('data-theme') === 'dark' ? 'light' : 'dark';
    root.setAttribute('data-theme', next);
    localStorage.setItem('theme', next);
});
```

```bash
# Test by opening Chrome DevTools → Toggle device toolbar (Ctrl+Shift+M)
# Select a phone preset — page should fill width with no horizontal scrollbar
# Toggle theme button — switches between light and dark, persists on reload
```

---

## Prompt/Fix 1 — Shutdown SSH

Whilst modifying `ssh bh` to be able to shutdown `doylestone02` I have broken the ability for this deployed application on `doylestonex` to be able to shutdown `doylestone02`. You may see the deployed logs for more information.

It is likely to do with the ssh key and it is no longer an authorized key between doylestone02 and doylestonex.

I will want to be able to shutdown the machine from this go service, as well as shutdown the machine from `ssh bh`. Please could you create a branch, address the issue, deploy, and allow me to smoke test. If ok, I will commit, (add the commit details with change detail as inline code in this doc - commit 18 below) including this amend to the design doc, create a PR and merge back to main.

### Commit 18

**What was fixed:** Two issues preventing the deployed service from functioning correctly after `ssh bh` key changes:

1. **Orphaned container process** — a previous `podman run --network host` deployment left a native `onoffapi` binary running as root on `doylestonex` (PID 1725, cwd `/app`). It held port 8082, causing every subsequent container start to crash with `listen tcp :8082: bind: address already in use`. Fixed by killing the orphaned process (`sudo kill 1725`); the container's `--restart unless-stopped` policy brought the containerised service up automatically.

2. **Hardcoded log port in `main.go`** — `log.Println("onoffapi listening on :8080")` was hardcoded regardless of the `PORT` env var. Changed to `log.Printf("onoffapi listening on :%s", port)`.

**SSH key status:** The `id_onoffapi_shutdown_doylestone02` key on `doylestonex` remained authorised on `doylestone02` throughout — the SSH issue described in the prompt was masked by the port-conflict crash and was not actually broken.

**Files modified:** `main.go`, `design/spec.md`

```
fix(commit-18): kill orphaned host process blocking port 8082; fix hardcoded log port
- sudo kill <pid> on doylestonex to free port 8082 held by leaked container process
- main.go: log.Printf("onoffapi listening on :%s", port) replaces hardcoded :8080
```

## Feature 4 - Suspend

PLease implement the ability to suspend machines with `systemctl suspend`. The existing ssh technique will be used that was implemented for the shutdown feature.

There should be a visual way that the user can identify the machine is in suspension.

Also, can you reinstate light/dark mode and the switcher. This seems to have been lost in the last commit.

Implement feature on appropriately named feature branch, by populating commit 19 below. Deploy, allow user to smoke test, then commit, push and create PR and merge to main.

### Commit 19

**What you learn:** Reusing the SSH handler pattern for a new power command; optimistic UI state for an action whose result can't be polled (suspended ≠ off from the network's perspective).

**Pre-requisite on doylestone02** — add a NOPASSWD sudoers entry for `systemctl suspend` (same pattern as the poweroff entry):

```bash
echo 'jon ALL=(ALL) NOPASSWD: /bin/systemctl suspend, /usr/bin/systemctl suspend' | sudo tee /etc/sudoers.d/onoffapi-suspend
sudo chmod 440 /etc/sudoers.d/onoffapi-suspend
# verify:
sudo -n systemctl suspend --help 2>&1 | head -1
```

**Files added:** `handlers/suspend.go`
**Files modified:** `handlers/machines.go` (register route), `static/index.html`, `static/style.css`, `design/spec.md`

**Changes:**
- `handlers/suspend.go` — `POST /machines/{id}/suspend` via SSH `sudo systemctl suspend`, mirrors shutdown handler
- `handlers/machines.go` — registers `POST /machines/{id}/suspend`
- `static/index.html` — adds `💤 SUSPEND` button; `applyState()` gains a `suspended` flag that shows `💤 suspended` (purple) after clicking, resetting to online/offline on next poll; reinstates light/dark theme toggle (`🌓`) with `localStorage` persistence and `prefers-color-scheme` fallback
- `static/style.css` — CSS custom properties for light/dark (`--bg`, `--fg`, `--card-border`, `--muted`); `.state-indicator.suspended` in purple; responsive button widths; themed login form inputs

---

## Fix 2 — Old Docker container winning port 8082 on reboot

After Feature 4 was deployed via Podman, the suspend button was visible immediately after deploy but disappeared after doylestonex rebooted. On reboot, an old Docker-based container (`tools-onoffapi-onoffapi-1`, created 2026-04-30, `unless-stopped` restart policy) started automatically and grabbed port 8082 before the Podman container could. The Podman container then crash-looped with `listen tcp :8082: bind: address already in use`, and the Docker container — built from the pre-Feature-4 image without the suspend button — was left serving traffic.

### Commit 20

**What was fixed:**

1. **Old Docker container removed** — `docker stop tools-onoffapi-onoffapi-1 && docker rm tools-onoffapi-onoffapi-1` on doylestonex. The container was the original April 2026 deployment before the project switched to Podman. Its `unless-stopped` policy caused it to start on every reboot and race the Podman container for port 8082.

2. **Dockerfile** — added `curl` to the `debian:bookworm-slim` final stage so the container health check (`curl -sf http://localhost:8082/health`) can run inside the container. Previously the health check always failed (container marked `unhealthy`) because `curl` was not in the slim base image.

3. **deploy.sh** — added `sudo pkill -x onoffapi || true` before `podman run` to evict any orphaned native `onoffapi` process that may be holding port 8082 (same class of issue as Commit 18).

**Files modified:** `Dockerfile`, `deploy/deploy.sh`, `design/spec.md`

```
fix(commit-20): remove old Docker container; add curl to image; kill orphan in deploy
- docker rm tools-onoffapi-onoffapi-1 on doylestonex (Apr-30 Docker deploy, unless-stopped, was winning port 8082 on reboot)
- Dockerfile: apt-get install curl in final stage so health-cmd works inside container
- deploy.sh: sudo pkill -x onoffapi before podman run to clear any orphaned host process
```

## Feature 5 — Add machine `madebyjon` (power off + lock screen)

> Please add this machine
> host: madebyjon
> ip: `192.168.0.218`
> This is my development machine. My first Lenovo! T440s.
> There is an entry in ssh config for this machine
>
> I'd like to be able to power off and lock screen remotely using tools-onoffapi
> Please implement feature with red-green TDD on a feature branch.
> Omit the coauthor trailer for commit messages and pr descriptions.
> Deploy so i can smoke test, then commit, and push and pr to main. Then merge and pull from remote.

madebyjon needs **shutdown** (already generic — any machine with `SSHUser`/`SSHKeyPath` gets it for free via `handlers/shutdown.go`) and a **new** capability: **lock screen** (as opposed to the existing *unlock*-screen feature built for the kids' screentime flow). `loginctl lock-session` is the mirror image of the existing `loginctl unlock-session` call in `handlers/unlockscreen.go`, so the new handler reuses `parseActiveSessionID` and the `screentimeSSH` helper rather than duplicating SSH plumbing.

### Commit 21

**What you learn:** Extending an existing SSH-command pattern (mirror of unlock → lock) with red/green TDD; registering a new dedicated per-machine SSH key in the deploy pipeline.

#### Pre-requisites — SSH key + sudoers on madebyjon

Same pattern as `id_onoffapi_shutdown_doylestone02` (Commit 15), one dedicated keypair per machine:

```bash
# On doylestonex — generate the keypair
ssh-keygen -t ed25519 -f /home/admin/.ssh/id_onoffapi_madebyjon -N ""

# Authorise it on madebyjon
ssh-copy-id -i /home/admin/.ssh/id_onoffapi_madebyjon.pub jon@192.168.0.218
# verify:
ssh -i /home/admin/.ssh/id_onoffapi_madebyjon jon@192.168.0.218 "echo ok"
```

```bash
# On madebyjon — allow passwordless poweroff (SSH session has no TTY, so sudo needs NOPASSWD)
echo 'jon ALL=(ALL) NOPASSWD: /sbin/poweroff, /usr/sbin/poweroff' | sudo tee /etc/sudoers.d/onoffapi-poweroff
sudo chmod 440 /etc/sudoers.d/onoffapi-poweroff
```

`loginctl lock-session`/`unlock-session` need no sudo — they talk to the caller's own logind session — so no further sudoers entry is needed for the lock-screen feature itself.

#### Machine registration

Add to `models/machine.go` (`NewStore`), mirroring `blackpants` — a personal laptop where Wake-on-LAN over WiFi isn't reliable, so the wake button is hidden and no MAC is recorded:

```go
// madebyjon: Jon's dev laptop (first Lenovo, T440s). WiFi-only, WoL not viable.
s.machines["madebyjon"] = Machine{
	ID:         "madebyjon",
	Name:       "madebyjon",
	IP:         "192.168.0.218",
	SSHUser:    "jon",
	SSHKeyPath: "/home/admin/.ssh/id_onoffapi_madebyjon",
	Notes:      "Jon's development machine. First Lenovo! T440s.",
	HideWake:   true,
}
```

#### Red — failing tests first

`handlers/lockscreen_test.go`, mirroring `handlers/unlockscreen_test.go`:

```go
package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jonwhittlestone/tools-onoffapi/models"
)

func TestLockScreen_NotFound(t *testing.T) {
	req := httptest.NewRequest("POST", "/machines/unknown/lock-screen", nil)
	w := httptest.NewRecorder()
	newScreentimeMux().ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestLockScreen_MissingSSHCredentials(t *testing.T) {
	store := models.NewStore()
	store.Create(models.Machine{ID: "nokeys", Name: "No Keys", IP: "192.168.0.99", MAC: "aa:bb:cc:dd:ee:ff"})
	h := NewMachineHandler(store)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	req := httptest.NewRequest("POST", "/machines/nokeys/lock-screen", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("expected 422, got %d", w.Code)
	}
}

func TestLockScreen_MissingKeyFile(t *testing.T) {
	store := models.NewStore()
	store.Create(models.Machine{
		ID: "badkey", Name: "Bad Key", IP: "192.168.0.99", MAC: "aa:bb:cc:dd:ee:ff",
		SSHUser: "jon", SSHKeyPath: "/nonexistent/id_rsa",
	})
	h := NewMachineHandler(store)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	req := httptest.NewRequest("POST", "/machines/badkey/lock-screen", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", w.Code)
	}
}
```

Run them — they fail to compile (`h.lockScreen` and the route don't exist yet). That's the "red" step.

#### Green — implement the handler

`handlers/lockscreen.go`, the mirror image of `handlers/unlockscreen.go`:

```go
package handlers

import (
	"fmt"
	"net/http"
)

// lockScreen handles POST /machines/{id}/lock-screen.
//
// Mirror image of unlockScreen (handlers/unlockscreen.go): SSHes in as the
// machine's own login user and asks systemd-logind to lock that user's
// active graphical session via `loginctl lock-session`, which emits the
// D-Bus "Lock" signal the desktop's screen shield listens for.
func (h *MachineHandler) lockScreen(w http.ResponseWriter, r *http.Request) {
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

	out, err := screentimeSSHOutput(m.SSHUser, m.SSHKeyPath, m.IP, "loginctl list-sessions --no-legend")
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("could not list sessions: %v", err))
		return
	}
	sessionID := parseActiveSessionID(out, m.SSHUser)
	if sessionID == "" {
		writeError(w, http.StatusNotFound, "no active graphical session found for this user")
		return
	}

	if err := screentimeSSH(m.SSHUser, m.SSHKeyPath, m.IP, "loginctl lock-session "+sessionID); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("lock failed: %v", err))
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "screen locked"})
}
```

Register the route in `handlers/machines.go`:

```go
mux.HandleFunc("POST /machines/{id}/lock-screen", h.lockScreen)
```

`go test ./...` should now pass — that's the "green" step.

#### Frontend — LOCK SCREEN button

Unlike `🔓 UNLOCK SCREEN` (which lives in the screentime panel, gated on `m.has_screentime`), `🔒 LOCK SCREEN` belongs next to WAKE/SUSPEND/SHUTDOWN in `machine-actions` since madebyjon isn't a screentime-managed kid machine:

```html
<!-- static/index.html — machine-actions row -->
<button data-cmd="lock-screen" onclick="action('${m.id}','lock-screen',this)">🔒 LOCK SCREEN</button>
```

The existing generic `action()` function needs one small fix: it assumed the only non-`wake`/`suspend` command was `shutdown`, so its `else` branch always marked the machine unreachable after any other action succeeded. That's wrong for `lock-screen` — locking doesn't take the machine offline — so the branch needs to be split:

```javascript
// static/index.html — action() success branch
if (cmd === 'wake') applyState(id, true, false);
else if (cmd === 'suspend') applyState(id, false, true);
else if (cmd === 'shutdown') applyState(id, false, false);
else applyState(id, true, false); // lock-screen: machine stays reachable
```

Without this, the LOCK SCREEN button would also stay disabled after a successful click (nothing re-enables it until the next 10s poll), since `applyState()` — which resets every button's `disabled` state — was previously only invoked for the three known commands.

#### Deploy — mount the new key

Add the new key to `deploy/deploy.sh`'s `podman run`, alongside the other per-machine keys:

```bash
-v /home/admin/.ssh/id_onoffapi_madebyjon:/home/admin/.ssh/id_onoffapi_madebyjon:ro \
```

```bash
make deploy
# smoke test:
curl -X POST https://howapped.zapto.org/onoffapi/machines/madebyjon/lock-screen -H "X-API-Key: ..."
curl -X POST https://howapped.zapto.org/onoffapi/machines/madebyjon/shutdown -H "X-API-Key: ..."
```

### Fix — stable dashboard ordering

**Smoke test finding:** lock-screen worked; shutdown reported success but madebyjon stayed up (the sudoers NOPASSWD step is still pending — the handler's `sess.Run` error is deliberately swallowed on the assumption any failure just means the connection dropped from a successful poweroff, so a *failed* `sudo poweroff` currently looks identical to a successful one over the API). Also flagged: the dashboard reshuffled machine order on every reload.

**Cause:** `Store.GetAll()` (`models/machine.go`) iterated the `machines map[string]Machine` directly — Go deliberately randomises map iteration order, so every page load could produce a different card order.

**Fix (TDD):** added `models/machine_test.go` first (red — asserts `GetAll()` returns machines in creation order, and that `NewStore()`'s seed order is `doylestone02, blackpants, joseph-laptop, doylestone440, madebyjon`), then added an `order []string` field to `Store` that `Create` appends to and `Delete` prunes; `GetAll` now walks `order` instead of ranging over the map (green). The seed function in `NewStore` was refactored to call `s.Create(...)` for each machine instead of assigning into the map directly, so the seed order is captured for free through the same code path every other caller uses.

```go
type Store struct {
	mu       sync.RWMutex
	machines map[string]Machine
	order    []string // insertion order of IDs — kept in sync by Create/Delete
}

func (s *Store) GetAll() []Machine {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := make([]Machine, 0, len(s.order))
	for _, id := range s.order {
		list = append(list, s.machines[id])
	}
	return list
}
```

---

## Feature 6 — Tailscale mode (control machines off the home LAN)

> As documented in `26-joseph-screentime-monitor-ssh-endlessos/main.md` (Iteration Six), we would like to install Tailscale on doylestonex so that onoffapi can control machines when connected to another LAN/through the public internet.
>
> This would involve installing tailscale on `doylestonex` and the machine in question. This would also prevent the need for having to hardcode IP addresses or reserve IP addresses on the home router.
> If there was a scenario where the tailscale service was unavailable, then we would like to revert back to using ip addresses. This means that onoffapi would require some ability to use tailscale mode and LAN mode.
> There would need to be a switch in the user interface. A global switch that would be on tailscale by default.

**Discovery:** Tailscale was already installed and running on `doylestonex`, `doylestone02`, and `madebyjon` (100.111.151.118, 100.111.143.116, and 100.105.77.123 respectively, per `tailscale status` on doylestonex). It was **not** yet on `blackpants`, `joseph-laptop`, or `doylestone440`. Per Jon's call: install on `joseph-laptop` and `doylestone440` too (leave `blackpants` on LAN-only), and build the mode switch now using whichever machines have a Tailscale address at any given time — machines without one simply always use their LAN IP, regardless of mode.

The switch is a **manual** toggle (not automatic failover) — matches the prompt's explicit wording ("a switch in the user interface... on tailscale by default").

### Commit 22

**What you learn:** A global in-memory settings store (mirrors the `Store` pattern already used for machines); a small pure function threaded through every SSH/dial call site instead of a shared "current connection" concept — keeps each handler stateless and easy to test.

#### Machine model — add a Tailscale address per machine

```go
// models/machine.go — new field on Machine
TailscaleIP string `json:"tailscale_ip,omitempty"` // stable 100.x.y.z address, empty if not on the tailnet
```

Populate it for the two machines already on the tailnet (confirmed via `tailscale status` on doylestonex):

```go
// doylestone02 seed
TailscaleIP: "100.111.143.116",

// madebyjon seed
TailscaleIP: "100.105.77.123",
```

`joseph-laptop` and `doylestone440` get theirs added once installed (see the install guide below) — until then their field stays empty, so `effectiveIP` (next section) always falls back to LAN for them, exactly like today.

#### Global network-mode store (red → green)

`models/networkmode_test.go` (red first):

```go
package models

import "testing"

func TestNetworkModeStore_DefaultsToTailscale(t *testing.T) {
	s := NewNetworkModeStore()
	if got := s.Get(); got != "tailscale" {
		t.Errorf("expected default mode tailscale, got %q", got)
	}
}

func TestNetworkModeStore_SetLAN(t *testing.T) {
	s := NewNetworkModeStore()
	if !s.Set("lan") {
		t.Fatal("expected Set(lan) to succeed")
	}
	if got := s.Get(); got != "lan" {
		t.Errorf("expected lan, got %q", got)
	}
}

func TestNetworkModeStore_RejectsInvalidMode(t *testing.T) {
	s := NewNetworkModeStore()
	if s.Set("bogus") {
		t.Fatal("expected Set(bogus) to fail")
	}
	if got := s.Get(); got != "tailscale" {
		t.Errorf("invalid Set must not change mode, got %q", got)
	}
}
```

`models/networkmode.go` (green):

```go
package models

import "sync"

// NetworkModeStore holds the single global "tailscale" vs "lan" switch that
// decides which address field (TailscaleIP vs IP) every SSH/dial call site
// uses. In-memory only — resets to the "tailscale" default on redeploy,
// same as every other piece of state in this project (no database).
type NetworkModeStore struct {
	mu   sync.RWMutex
	mode string
}

func NewNetworkModeStore() *NetworkModeStore {
	return &NetworkModeStore{mode: "tailscale"}
}

func (s *NetworkModeStore) Get() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.mode
}

// Set returns false (no-op) for anything other than "tailscale" or "lan".
func (s *NetworkModeStore) Set(mode string) bool {
	if mode != "tailscale" && mode != "lan" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mode = mode
	return true
}
```

#### `effectiveIP` + settings endpoints (red → green)

`handlers/networkmode_test.go` (red first):

```go
package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jonwhittlestone/tools-onoffapi/models"
)

func TestEffectiveIP_TailscaleModeWithAddress(t *testing.T) {
	m := models.Machine{IP: "192.168.0.218", TailscaleIP: "100.105.77.123"}
	if got := effectiveIP(m, "tailscale"); got != "100.105.77.123" {
		t.Errorf("expected tailscale IP, got %q", got)
	}
}

func TestEffectiveIP_TailscaleModeWithoutAddress_FallsBackToLAN(t *testing.T) {
	m := models.Machine{IP: "192.168.0.220"} // no TailscaleIP set
	if got := effectiveIP(m, "tailscale"); got != "192.168.0.220" {
		t.Errorf("expected LAN fallback, got %q", got)
	}
}

func TestEffectiveIP_LANMode(t *testing.T) {
	m := models.Machine{IP: "192.168.0.203", TailscaleIP: "100.111.143.116"}
	if got := effectiveIP(m, "lan"); got != "192.168.0.203" {
		t.Errorf("expected LAN IP even though tailscale is set, got %q", got)
	}
}

func TestGetNetworkMode_DefaultsToTailscale(t *testing.T) {
	req := httptest.NewRequest("GET", "/network-mode", nil)
	w := httptest.NewRecorder()
	newScreentimeMux().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"mode":"tailscale"`) {
		t.Errorf("expected default mode tailscale in body, got %s", w.Body.String())
	}
}

func TestSetNetworkMode_LAN(t *testing.T) {
	req := httptest.NewRequest("POST", "/network-mode", strings.NewReader(`{"mode":"lan"}`))
	w := httptest.NewRecorder()
	newScreentimeMux().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"mode":"lan"`) {
		t.Errorf("expected mode lan in body, got %s", w.Body.String())
	}
}

func TestSetNetworkMode_RejectsInvalid(t *testing.T) {
	req := httptest.NewRequest("POST", "/network-mode", strings.NewReader(`{"mode":"bogus"}`))
	w := httptest.NewRecorder()
	newScreentimeMux().ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}
```

`handlers/networkmode.go` (green):

```go
package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/jonwhittlestone/tools-onoffapi/models"
)

// effectiveIP returns the address to dial for m under the given mode.
// "tailscale" mode falls back to the LAN IP for any machine that has no
// TailscaleIP set (i.e. hasn't been enrolled in the tailnet yet) — so
// enabling the global switch never breaks a machine that isn't ready for it.
func effectiveIP(m models.Machine, mode string) string {
	if mode == "tailscale" && m.TailscaleIP != "" {
		return m.TailscaleIP
	}
	return m.IP
}

func (h *MachineHandler) getNetworkMode(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"mode": h.networkMode.Get()})
}

func (h *MachineHandler) setNetworkMode(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Mode string `json:"mode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if !h.networkMode.Set(body.Mode) {
		writeError(w, http.StatusBadRequest, `mode must be "tailscale" or "lan"`)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"mode": h.networkMode.Get()})
}
```

`handlers/machines.go` — add the field, initialise it, register the routes:

```go
type MachineHandler struct {
	store           *models.Store
	screentimeStore *screentimeStore
	networkMode     *models.NetworkModeStore
}

func NewMachineHandler(store *models.Store) *MachineHandler {
	return &MachineHandler{
		store:           store,
		screentimeStore: newScreentimeStore("/app/data/screentime.json"),
		networkMode:     models.NewNetworkModeStore(),
	}
}

// inside RegisterRoutes:
mux.HandleFunc("GET /network-mode", h.getNetworkMode)
mux.HandleFunc("POST /network-mode", h.setNetworkMode)
```

#### Thread `effectiveIP` through every SSH/dial call site

Every handler that dials `m.IP+":22"` or passes `m.IP` to the `screentimeSSH*` helpers switches to `effectiveIP(m, h.networkMode.Get())`. Wake (`handlers/wake.go`) is untouched — WoL magic packets are LAN-broadcast only and don't route over Tailscale, so waking always stays LAN-based regardless of mode.

Call sites updated: `handlers/suspend.go`, `handlers/shutdown.go`, `handlers/password.go`, `handlers/ping.go` (each has one `ssh.Dial`/`net.DialTimeout` using `m.IP`), `handlers/lockscreen.go`, `handlers/unlockscreen.go` (one `screentimeSSHOutput` + one `screentimeSSH` call each), and `handlers/screentime.go` (four call sites across `getScreentime`, `startScreentime`, `stopScreentime`, `unlockScreentime`).

#### Frontend — global mode switch

```html
<!-- static/index.html — app header, next to the theme toggle -->
<select id="network-mode-select" onchange="setNetworkMode(this.value)">
    <option value="tailscale">🌐 Tailscale</option>
    <option value="lan">🏠 LAN only</option>
</select>
```

```javascript
async function loadNetworkMode() {
    const res = await fetch('./network-mode', { headers: { 'X-API-Key': apiKey } });
    if (!res.ok) return;
    const { mode } = await res.json();
    document.getElementById('network-mode-select').value = mode;
}

async function setNetworkMode(mode) {
    await fetch('./network-mode', {
        method: 'POST',
        headers: { 'X-API-Key': apiKey, 'Content-Type': 'application/json' },
        body: JSON.stringify({ mode })
    });
}
```

`loadNetworkMode()` is called once from `showApp()`, alongside the existing `loadMachines()` call.

### Fix — doylestone02's LAN IP had drifted

**Smoke test finding:** toggling to `lan` mode and pinging `doylestone02` returned `{"reachable":false}`, while `tailscale` mode correctly returned `true`. Checked `ip addr` directly on the box (this project's `doylestone02` — same machine running this Claude Code session) and found its real address is `192.168.0.97`, not the `192.168.0.203` documented since the original design spec and configured in `models/machine.go`'s seed — a DHCP reassignment sometime after the initial setup, invisible until the LAN-fallback path was actually exercised (WoL uses the MAC, not the IP, and doylestone02 is rarely the *target* of a shutdown/suspend call from doylestonex, so nothing had dialled its LAN IP directly in a while).

**Fix:** updated the seed's `IP` field to `192.168.0.97` (confirmed live, 2026-07-27). Left the historical mentions of `.203` elsewhere in this doc (setup instructions, WoL test log) untouched, since they're an accurate record of what was true at the time — only the live seed value needed correcting. Jon may want a DHCP reservation on the router so this doesn't drift again.

---

### Guide — installing Tailscale headlessly on a new machine

No credentials need to be handed to Claude, and no local browser is required on the target machine:

1. **Install the package** (safe to run non-interactively over SSH — no auth needed for this step):
   ```bash
   curl -fsSL https://tailscale.com/install.sh -o /tmp/ts-install.sh
   sudo sh /tmp/ts-install.sh
   ```
2. **Bring the interface up and authenticate** — this is the one step that needs a human, but not a *local* one:
   ```bash
   sudo tailscale up
   ```
   This prints a `https://login.tailscale.com/a/...` URL to the terminal and then blocks, polling the control server. Open that URL on **any** device already signed into the same Tailscale account (phone, doylestone02's browser, etc.) and approve the new machine. The command returns as soon as it's approved — no browser or GUI needed on the machine itself.
3. **Verify:**
   ```bash
   tailscale ip -4   # prints the new stable 100.x.y.z address
   ```
4. **Register the address** — add the printed IP as `TailscaleIP` on the corresponding entry in `models/machine.go`, redeploy.

Fully-unattended alternative (skips the manual-approval step entirely): generate a reusable auth key from https://login.tailscale.com/admin/settings/keys and run `sudo tailscale up --authkey=tskey-...` instead of step 2. Optional — the interactive-URL flow above needs no key generation at all.

**Fallback for unrecognised distros (e.g. EndlessOS):** `install.sh` detects the OS via `/etc/os-release` and refuses to guess on anything not in its list — EndlessOS (`ID=endless`, `ID_LIKE="ubuntu debian"`) hits this even though it's Debian/Ubuntu-based underneath. The static binary tarball sidesteps distro detection entirely:

```bash
cd /tmp
curl -O https://pkgs.tailscale.com/stable/tailscale_1.98.9_amd64.tgz   # check https://pkgs.tailscale.com/stable/?mode=json for the current version
tar xzf tailscale_1.98.9_amd64.tgz
cd tailscale_1.98.9_amd64
```

Current tarballs (checked against 1.98.9) ship only the two binaries plus systemd unit files — no `install-system-daemon.sh` (that script existed in older releases). Install manually:

```bash
sudo cp tailscale tailscaled /usr/bin/
sudo cp systemd/tailscaled.service systemd/tailscale-wait-online.service systemd/tailscale-online.target /etc/systemd/system/
sudo mkdir -p /etc/default
sudo cp systemd/tailscaled.defaults /etc/default/tailscaled
sudo systemctl daemon-reload
sudo systemctl enable --now tailscaled
sudo tailscale up   # same auth-URL flow as step 2 above
```

**Per-machine notes from this rollout:**
- `doylestone440` — `maker` has no sudo there (see the `IsAdmin: false` comment in `models/machine.go`); Jon ran the install himself as the `jon` account (which does have sudo, confirmed via `getent group sudo`), needing an interactive sudo password Claude doesn't have.
- `joseph-laptop` — `joseph` does have sudo and Claude already holds `JOSEPH_SUDO_PW` for the existing screentime lock feature, so a scripted install was attempted first; it failed 3-attempt sudo auth (stored password didn't match what's live on the box), so Claude stopped rather than risk locking the account, and Jon did this one manually too. Also hit the unrecognised-distro error (EndlessOS) on the standard `install.sh`, worked around with the static tarball above — and then hit a **second** EndlessOS-specific wall: `/usr` itself is a read-only OSTree-managed mount (`mount` shows it `ro`, only `/` is `rw`), so `sudo cp tailscale tailscaled /usr/bin/` failed with "Read only file system" even with a correct password. Fixed by installing the binaries to `/opt/tailscale` instead (`/opt` → `/var/opt`, which lives on the writable root partition) and rewriting `tailscaled.service`'s `ExecStart` from `/usr/sbin/tailscaled` to `/opt/tailscale/tailscaled` before copying it into `/etc/systemd/system/` (`/etc` remained writable — OSTree keeps it mutable by design for local admin config, unlike `/usr`). Successfully enrolled: `100.71.164.12`.
- `doylestone440` — regular Ubuntu (not EndlessOS), so the standard `install.sh` worked with no workarounds needed. `jon` has sudo there (unlike `maker`, who onoffapi authenticates as for this machine) but needs an interactive password Claude doesn't have, so Jon ran `install.sh` + `tailscale up` himself. Successfully enrolled: `100.82.116.98` — confirmed the existing `id_maker440_screentime` key (used to authenticate as `maker`, a different account than `jon`) connects identically over the new Tailscale address, since it's the same `sshd` and `authorized_keys` regardless of which interface the connection arrives on.

### Fix — doylestone440 shutdown was broken, and its LAN IP had drifted too

**Smoke test finding 1 — shutdown failed silently.** The `models/machine.go` comment for `doylestone440` claimed poweroff "needs no sudo... works the same as joseph-laptop", but this had apparently never actually been verified. Testing directly over SSH: `sudo poweroff` was denied outright (`maker` isn't in the sudo group, by design — this part of the comment was correct), and even a raw `systemctl poweroff` with no `sudo` prefix was denied by polkit ("requires interactive authentication"). So the shutdown button had presumably never worked for this machine.

**Fix:** same pattern as `madebyjon`'s poweroff fix — a narrow NOPASSWD sudoers entry scoped to only `poweroff`, run by Jon directly on doylestone440:
```bash
echo 'maker ALL=(ALL) NOPASSWD: /sbin/poweroff, /usr/sbin/poweroff' | sudo tee /etc/sudoers.d/onoffapi-poweroff-maker
sudo chmod 440 /etc/sudoers.d/onoffapi-poweroff-maker
```
This doesn't add `maker` to the sudo group or grant anything beyond that one command — the "no broad sudo for the kid account" design stays intact. Confirmed working: shutdown now actually powers the machine off.

**Smoke test finding 2 — LAN IP drift.** Same class of bug as doylestone02's earlier fix: `doylestone440`'s configured LAN IP (`192.168.0.220`) had drifted to `192.168.0.55`, confirmed via `tailscale status` on doylestonex showing `active; direct 192.168.0.55:...`. Updated the seed's `IP` field. Both drifts (doylestone02 and doylestone440) suggest the router isn't reserving these addresses — worth a DHCP reservation for all onoffapi-managed machines if this keeps recurring.

---

## Feature 7 — Screentime session log (joseph-laptop)

> Can we implement a log feature? On joseph-laptop, i would like to see, grouped by day, the recent timed sessions started, and completed, for how long, the modal itself could open in a modal to avoid ui clutter
>
> Follow-ups: the log should be searchable by date, and export to downloadable csv. If it's not searchable by date, the interface can just become one long list.

### Decisions (2026-11-28)

- **Scope: joseph-laptop only** (Jon's call). The backend logs every screentime session on every machine, because that costs nothing. A new opt-in flag, `Machine.HasSessionLog`, controls whether the dashboard shows the 📜 LOG button. It works the same way as `HasVolume` and is set `true` only for `joseph-laptop`. To turn it on elsewhere later, set the flag on that machine.
- **What a session is:** one `POST /machines/{id}/screentime` (START TIMER). Each session row records when it started, what was asked for (duration and action), when it ended and how long it actually ran. Its outcome is one of:
  - `running`: still counting down.
  - `completed`: ran to the end (ended at `started_at + total_secs`).
  - `stopped`: ended early, either with STOP TIMER or, if the API's 30s liveness check notices the process has gone, with a CLI `--stop`.
- **Outcomes are resolved when the log is read.** A `running` entry whose planned end has passed is marked `completed` when the log is read. This means the log is correct even if no dashboard was open polling when the timer ran out. The countdown poll in `getScreentime` doesn't need any new duty.
- **Persistence:** saved to `/app/data/screentime-sessions.json`, which is already the bind-mounted `~/onoffapi-data` volume on doylestonex. It is written atomically (tmp file then rename), the same way as `screentime.json`. Entries are kept for **365 days** and pruned on write. A 200-entry cap would have defeated the date search, because older dates would just come back empty. At about 5 sessions a day that's roughly 1,800 rows (about 300 KB) at the most, so it's fine to keep the whole file in memory.
- **Days are grouped in the browser, not the server.** The container runs in UTC. Grouping in the browser uses the viewer's local time (GMT/BST), so a 23:30 session lands on the right day without adding `time/tzdata` to the binary. The API returns a flat list, newest first.
- **Date search (added 2026-11-28):** the API takes `?from=&to=` as RFC3339 instants. The browser turns its local `<input type="date">` values into instants: `from` is the chosen day's local midnight, and `to` is the next day's local midnight (exclusive). The server stays timezone-agnostic and just compares instants. Each bound is optional. **The modal opens on the last 7 days**, so the list stays short. Picking dates narrows or moves the window, and the modal never shows the whole history in one list.
- **CSV export (added 2026-11-28):** `GET /machines/{id}/screentime/log.csv` takes the same `user`/`from`/`to` params, so **the download matches what's on screen**. It is built with `encoding/csv` and sent with `Content-Disposition: attachment; filename="screentime-joseph-laptop-joseph-2026-11-21_2026-11-28.csv"`. Columns are `date,start,end,planned_mins,actual_mins,action,outcome`, in UTC ISO-8601, because the server has no timezone. Spreadsheets handle that fine.
- **Download auth:** the API key goes only in the `X-API-Key` header. A plain `<a href>` can't send headers, so the ⬇ CSV button calls `fetch`, turns the response into a Blob, and clicks a temporary `<a download>`. The key is never put in a URL (where it would end up in Traefik's access logs), and the middleware is unchanged.
- **Known limitation:** sessions **started** from the CLI (`ssh joseph python3 ~/screentime-timer.py 30m`) never pass through the API, so they don't appear in the log. The dashboard already shows them live (through the remote state-file fallback), but it never sees when they started. Fixing that would mean `screentime-timer.py` writing its own history, which is a separate repo and out of scope.
- **No new data appears in the modal until after deploy.** The log starts empty, and there's no history to backfill.
- `/grill-me` isn't installed in this environment, so I settled the scope question with one direct question instead.

### Commit plan tracker

Branch: `feature/screentime-session-log`

| # | TDD | Commit | SHA | Status |
|---|-----|--------|-----|--------|
| 23 | 🔴 | test: session log store (record, finish, lazy-complete, date window, prune, persist) | `9b11470` | ✅ |
| 24 | 🟢 | feat: session log store | `914c21b` | ✅ |
| 25 | 🔴 | test: `GET /machines/{id}/screentime/log` (incl. `from`/`to` filter) + start/stop wiring | `595fe5c` | ✅ |
| 26 | 🟢 | feat: log endpoint with date filter, record on start/stop/CLI-stop, `HasSessionLog` flag | `5e86593` | ✅ |
| 27 | 🔴 | test: `GET .../screentime/log.csv` (header row, filter, Content-Disposition) | `e0bda52` | ✅ |
| 28 | 🟢 | feat: CSV export endpoint | `13e7614` | ✅ |
| 29 | — | feat(ui): 📜 LOG button + `<dialog>` modal grouped by day, date range search, ⬇ CSV | `b77225f` | ✅ |
| 30 | — | docs: README endpoints + diagram, `make show-session-log` | `d3591d4` | ✅ |

Then: deploy to doylestonex → smoke test → push → PR → CI green → merge → pull `main`, delete branch.

**Fix — LOG unavailable while offline (2026-11-28, after PR #42):** Jon spotted that the 📜 LOG button sat inside `.screentime-panel`, and the dashboard hides that whole panel when the machine is unreachable. So the log disappeared exactly when the laptop was off, even though the log is stored on the server and never needs the laptop. Moved it to the card's main `.machine-actions` column as `📜 SESSION LOG`, with **no** `data-cmd`, so the reachability code never disables it.

**Deploy + smoke test (2026-11-28):** deployed to doylestonex at Commit 30, health check green. Live read-only checks against the public URL all passed:
- `joseph-laptop` returns `has_session_log: true`, and `doylestone440` doesn't have the flag.
- `/screentime/log` returns `{"sessions":[]}`.
- A malformed `from` returns 400.
- `/log.csv` returns 200 `text/csv` with `attachment; filename="screentime-joseph-laptop-joseph-2026-11-21_2026-11-29.csv"` and the header row.
- No key returns 401.
- The new dialog and CSS are being served.

The modal UI was also checked before deploy in headless Chromium, with stubbed data in light and dark themes at 800px and 390px. A real START→STOP on joseph-laptop was **not** run by Claude, because it acts on Joseph's actual screen. That part is left for Jon's own smoke test.

### Commit 23 🔴 — session log store tests

**What you learn:** in Go, test files in the same package (`package handlers`) can reach unexported types. That lets the store be tested directly, with no HTTP and no SSH. A `now` parameter is passed in rather than calling `time.Now()` inside, so tests can control time.

```go
func TestSessionLog_LazyCompletesExpired(t *testing.T) {
	l := newSessionLog("") // "" = in-memory only, no file
	t0 := time.Date(2026, 11, 28, 16, 0, 0, 0, time.UTC)
	l.start("joseph-laptop", "joseph", "lock", 45*60, t0)

	var noBound time.Time // zero from/to = unbounded
	got := l.list("joseph-laptop", "joseph", noBound, noBound, t0.Add(2*time.Hour))
	if got[0].Outcome != "completed" || got[0].EndedAt.Sub(t0) != 45*time.Minute {
		t.Fatalf("want completed at +45m, got %+v", got[0])
	}
}
```

Other cases:
- `finish` sets `stopped` with the real end time.
- `finish` on an already-completed entry does nothing.
- Entries come back newest first.
- Filtering by user works (maker's sessions don't leak into joseph's).
- Entries older than 365 days are pruned.
- `list` with a `from`/`to` window returns only sessions that *started* inside `[from, to)`.
- A save-then-reload round-trip through `t.TempDir()` keeps the data.

### Commit 24 🟢 — session log store

**What you learn:** `*time.Time` with `omitempty` is the idiomatic way to say "no end yet" in JSON. A nil pointer is left out, where a zero `time.Time` would print `0001-01-01`.

```go
type sessionEntry struct {
	Machine     string     `json:"machine"`
	User        string     `json:"user"`
	Action      string     `json:"action"`
	PlannedSecs int        `json:"planned_secs"`
	StartedAt   time.Time  `json:"started_at"`
	EndedAt     *time.Time `json:"ended_at,omitempty"`
	Outcome     string     `json:"outcome"` // running | completed | stopped
}

// resolve marks overdue running entries completed at their planned end.
func (e *sessionEntry) resolve(now time.Time) {
	end := e.StartedAt.Add(time.Duration(e.PlannedSecs) * time.Second)
	if e.Outcome == "running" && !now.Before(end) {
		e.Outcome, e.EndedAt = "completed", &end
	}
}
```

### Commit 25 🔴 — endpoint tests

`GET /machines/{id}/screentime/log?user=` cases:
- Unknown machine returns 404.
- Unknown user returns 400. This reuses `resolveScreentimeUser`, the same check as the timer endpoints.
- No sessions returns `200 {"sessions": []}`. It must be `[]`, not `null`, so the JS can `.forEach` without a guard.
- An entry seeded into `h.sessionLog` comes back with `actual_secs` filled in.
- `from`/`to` filter: of 3 seeded entries over 3 days, a 1-day window returns exactly the middle one.
- A malformed `from` returns 400 `"from must be RFC3339"`.

There is also a test that `GET /machines/joseph-laptop` includes `has_session_log: true`. The start path itself can't be unit-tested past the SSH dial, the same limit as every other handler here. It gets checked in the smoke test.

### Commit 26 🟢 — wire it in

**What you learn:** the log is a second, independent store hung off `MachineHandler`. It is not folded into `screentimeStore`. The timer store holds only the *current* timer and deletes it on stop. The log keeps *history*. These are two different lifetimes, so they belong in two structs.

```go
// startScreentime, after the SSH command succeeds:
h.sessionLog.start(id, su.ID, req.Action, trackedSecs, startedAt)

// stopScreentime, after a successful stop:
h.sessionLog.finish(id, su.ID, time.Now())

// getScreentime, when the liveness check finds the process gone (CLI stop):
h.sessionLog.finish(id, su.ID, time.Now())
```

### Commit 27 🔴 — CSV endpoint tests

Cases:
- 200 with `Content-Type: text/csv`.
- A `Content-Disposition` header containing `attachment`.
- The first row is exactly the header.
- One seeded entry gives one data row.
- `from`/`to` filter the rows the same way the JSON endpoint does.

Tests parse the body back with `csv.NewReader`, not string matching, so quoting changes don't break them.

### Commit 28 🟢 — CSV endpoint

**What you learn:** `encoding/csv` writes straight to the `http.ResponseWriter`, because it accepts any `io.Writer`. Nothing is buffered into a string first. JSON and CSV share one `sessionsForRequest(r)` helper (parse params, then filter), so the two formats can't drift apart.

```go
func (h *MachineHandler) getSessionLogCSV(w http.ResponseWriter, r *http.Request) {
	sessions, userID, rerr := h.sessionsForRequest(r)
	if rerr != nil { writeError(w, rerr.status, rerr.msg); return }
	name := "screentime-" + r.PathValue("id") + "-" + userID // + "-<from>_<to>" when filtered
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.csv"`)
	cw := csv.NewWriter(w)
	cw.Write([]string{"date", "start", "end", "planned_mins", "actual_mins", "action", "outcome"})
	for _, s := range sessions { cw.Write(s.csvRow()) }
	cw.Flush()
}
```

Route note: Go 1.22's `ServeMux` treats `/screentime/log` and `/screentime/log.csv` as separate literal patterns, so there's no clash.

### Commit 29 — UI modal

**What you learn:** the native `<dialog>` element with `showModal()` gives you a backdrop, Esc-to-close, focus trapping and top-layer stacking for free, with no modal library or z-index juggling. The day grouping uses the browser's local time:

```js
const dayKey = s => new Date(s.started_at).toLocaleDateString('en-GB',
    { weekday: 'short', day: 'numeric', month: 'short' });   // "Sat 28 Nov"
const groups = Map.groupBy(sessions, dayKey);                 // insertion order = newest first
```

Each day shows a header with that day's total screen time, then one row per session:

```
Sat 28 Nov                                   1h 30m total
  16:02 → 16:47   45m        lock      ✅ completed
  14:10 → 14:55   45m / 1h   suspend   ■ stopped early
  19:30 → …       12m so far lock      ⏳ running
```

At the top of the modal is a search bar: `From [date] To [date] [Search] [⬇ CSV]`, defaulting to the last 7 days. Search fetches again with the new window, so the server does the filtering and the browser never loads the full history. ⬇ CSV downloads the same window:

```js
const res = await fetch(`./machines/${id}/screentime/log.csv?${qs}`, { headers: { 'X-API-Key': apiKey } });
const url = URL.createObjectURL(await res.blob());
const a = Object.assign(document.createElement('a'), { href: url,
    download: /filename="(.+)"/.exec(res.headers.get('Content-Disposition'))[1] });
a.click(); URL.revokeObjectURL(url);
```

If the window has no sessions, the modal says "No sessions between Sat 21 Nov and Sat 28 Nov".

The 📜 LOG button sits in the existing `.screentime-actions` row and only renders when `m.has_session_log` is set. The modal uses the existing CSS variables, so light and dark themes both work. It fits a phone screen.

### Commit 30 — docs + devex

- README: the two new endpoints, and a line about the log in the diagram.
- `make show-session-log`: `ssh doylestonex 'jq . ~/onoffapi-data/screentime-sessions.json'`, for inspecting the raw data.

---

## Feature 8 — TV screen time from the dashboard (Google TV, v0.1)

> Can onoffapi control the countdown and locking of not just (linux) machines but TVs? Today Projectivy (the launcher) plus Screen Usage (formerly TV Usage) do this, but the time limit has to be set on the TV with a code. We want to control the time from a web browser, from the same dashboard as the machines.

The full investigation, the PoC on the front-room TV (YouTube, Beeb and Plex all passed), and Jon's decisions are in the Obsidian note `26-onoffapi/main.md` → "Feature: TV screen time from the dashboard". This section is the build plan for the onoffapi side.

### How it works

The TV **pulls** its state. It has no SSH, and adb doesn't survive a reboot, so the TV app polls `GET /machines/{id}/tv/state` every 5 s over the public HTTPS URL. The server is the single source of truth. That means reboots and power cuts don't reset anything, and wireless debugging is only needed to install the app.

```
 dashboard ── POST /tv/start|add|lock|unlock ──► tvStore (state, ends_at) ── /app/data/tv-state.json
                                                     ▲
 TV app ───── GET /tv/state (X-Device-Token, 5 s) ───┘  → {"state":"counting","remaining_secs":…}
```

States:
- `idle`: nothing on screen.
- `counting`: corner box. The TV ticks locally between polls and locks at zero by itself.
- `locked`: full-screen lock and media paused.

### Decisions (2026-11-28)

- **A TV is a `Machine`** with a new `HasTVScreentime` flag, not a new top-level type. It gets the card, ordering, the session log and the online indicator for free. Its card hides the SSH-only buttons.
- **The state machine is pure and takes `now` as a parameter**, the same pattern as the session log. An overdue `counting` resolves to `locked` when read, so nothing has to run on a timer.
- **＋time while locked unlocks into a new countdown.** "A parent can add more time" is what the lock screen says, so ＋15m on a locked TV gives 15 minutes.
- **Device token:** the TV sends `X-Device-Token`, which is accepted **only** on its own `GET /tv/state`. The secret lives in `.env` (`FRONT_ROOM_TV_TOKEN`) and is never committed. A token pulled off the TV can't wake, shut down or unlock anything. It's checked in constant time (`crypto/subtle`).
- **Heartbeat:** every poll records `last_seen`, kept in memory only. The card shows 🟢 online if a poll arrived in the last 15 s. There's nothing to ping or SSH.
- **Sessions** go into the existing Feature 7 session log (`start` on START, `finish` on UNLOCK and LOCK NOW), so 📜 SESSION LOG and CSV work for the TV unchanged.
- **One TV card and one bedtime per TV.** Front room (Alice): 18:30 → 05:30. Living room (older child): different hours, set later. The living room gets added after the front room is proven, as a second machine entry with its own token.
- **Bedtime hours are set from the dashboard as and when** (Jon, 2026-11-28): start, end and on/off, stored server-side with the TV state and changeable at any time. Times are London local time, so the binary embeds `time/tzdata` and evaluates in `Europe/London` (GMT/BST), because the container itself is UTC.
- **Bedtime window (Commits 40–41):** during configured hours the state is `locked`, unless a parent unlocked tonight. This replaces Screen Usage's bedtime password on Kids streams. Screen Usage keeps its Netflix Sunday-only rule.

### Resilience: power cuts, server outages, morning override (Jon, 2026-11-28)

Requirement: allow an override in the morning so the TV comes on when needed; survive power cuts; and a server outage must never leave the TVs unusable.

| Situation | Behaviour | Where it's built |
| --- | --- | --- |
| Morning: need the TV before bedtime ends (e.g. 05:00) | 🔓 UNLOCK on the dashboard unlocks now, and the override lasts **until the next bedtime starts**. It's persisted on the server | Commits 40–41 (test: an unlock during bedtime survives a reload and expires at the next bedtime start) |
| Power cut, TV | The app starts on `BOOT_COMPLETED` and re-polls. The state is on the server, so nothing resets | Commit 37 + smoke test 39 (pull the plug) |
| Power cut, server | State, bedtime hours and override are saved to disk with atomic writes. Containers restart by themselves (shown in the August doylestonex outage) | Commits 32 ✅, 41 |
| Server unreachable, inside the cached bedtime | **Locked**, following the bedtime hours cached from the last successful poll | Commits 36–37 |
| Server unreachable, outside bedtime | Usable. A countdown already running keeps ticking and locks at zero | Commits 36–37 |
| Any lock, with or without the server | **A parent D-pad code on the remote dismisses it** (COUNT-US-DOWN F6 pattern: last-N-presses match, no visible reaction to wrong keys). Set from the dashboard and cached on the TV. This is the guaranteed escape hatch, so the TVs can never be stranded | Commits 36–37 (code matcher unit-tested), 41 (code set from the dashboard) |

**Rejected alternative:** auto-unlocking after the server has been unreachable for N minutes. It's simpler, but unplugging the router would beat the lock. ~~Pending Jon's confirmation~~ Confirmed, see below.

**Parent code confirmed (Jon, 2026-11-28): the D-pad escape hatch, using the same D-pad code as COUNT-US-DOWN.**
- **Matching:** ported from COUNT-US-DOWN's `lock/Lock.kt` (`Pad`, `CodeMatcher`): the last N presses are matched as a suffix, and locked screens show no visible reaction to wrong presses.
- **Where the code lives:** in the server's `.env` as `TV_PARENT_CODE`, set with `make set-remote-env`, and never committed. onoffapi is a public repo, and the family may have changed COUNT-US-DOWN's default on the TV. The server sends it to the TV with each poll, and the TV caches it so it still works offline.
- **To do at deploy (Commit 39):** set `TV_PARENT_CODE` to the same sequence COUNT-US-DOWN uses on the TV.


### TV countdown look: match Joseph's GNOME timer (Jon, 2026-11-28)

> with Joseph's gnome timer, it doesn't count down to the second, it changes every 10 seconds… it slowly pulsates and fades in and out… adopt the same colour scheme… some small text that's illegible on a TV when you're a few feet away… maybe the overlay in general needs to be 15% bigger

Taken from `tools-screentime-gnome-extension` (`screentime-timer.py` and `gnome43/…/extension.js`):

| | GNOME (Joseph's laptop) | TV v0.1 |
| --- | --- | --- |
| Update step | every 10 s (`step = min(10, remaining)`) | the shown time is rounded **up** to the next 10 s, so it changes every 10 s. The lock still fires at the real zero |
| Pulse | opacity 255 ↔ 60, 900 ms each way, `EASE_IN_OUT_SINE`, while `300 ≥ remaining > 180` or `remaining ≤ 60` | identical. The endpoint PoC had **left the pulse out**, and the original 22 Nov POC had it |
| Colours | `#d0d0d0`, then `#c8d400` at ≤ 60 s, then `#e8a000` at ≤ 30 s. Box `rgba(10,10,10,0.88)`, radius 12 | identical (already in `TimerStyle`) |
| Size | time 62px, caption 12px (desk monitor) | **box ×1.15**. The caption goes up to ~23px (about ⅓ of the digit height), because ×1.15 alone gives ~14px, which is still unreadable from the sofa. One constant to tune on the real TV |

Tests: Commit 36 (`TimerStyle`: 10 s rounding, pulse windows, colour thresholds, size constants). Built: Commit 37.

### Smoke test finding (2026-11-28, Commit 39): parent code leaves the dashboard saying "locked"

> but i did unlock with the remote code yet the dashboard still says locked

**Cause:** by design so far, the D-pad code dismissed the lock **on the TV only** (so it works offline) and never told the server. The server and dashboard stayed `locked` while the TV was unlocked. TV log: `parent code entered; dismissed until the next dashboard action or bedtime`. Server: `{"state":"locked"}`.

**Fix (proposed, to build alongside bedtime):**
- When the code is entered, the TV also calls `POST /machines/{id}/tv/code-unlock` with its device token. The server goes `idle`, `rev` is bumped, and the session is finished in the log. The dashboard shows "unlocked on the TV with the parent code".
- If the TV is offline, it queues the call and sends it on reconnect.
- **Trade-off:** the device token gets a second door (code-unlock, as well as reading state). The token lives in app-private storage, which can't be read without adb, so the kids can't use it. The code stays the real gate. The middleware test grows to cover exactly these two doors.

Workaround until then: press 🔓 UNLOCK on the dashboard after using the code.

### Commit 39: deployed and smoke-tested on the front-room TV (2026-11-28, 20:35–20:48)

- **Server:** `FRONT_ROOM_TV_TOKEN` was generated on doylestonex itself (48 hex chars, `.env` backed up first, never printed). onoffapi was deployed from `feature/tv-screentime`, health green. Live checks:
  - the token is never in the machine JSON;
  - a wrong token gets 401, the right token reads the state;
  - the token on `/tv/unlock` gets **401**, and on `/machines` gets **401**.
- **TV:** `make install` then `make provision` (token read over ssh). `TvService` runs in the foreground, and the server saw `last_seen` advancing every ~5–10 s.
- **With Jon at the TV:**
  - A 70 s countdown over live playback. The box is bigger and the caption legible, it moves in 10 s steps, turns yellow and pulses at 1:00, and goes amber at 0:30. The video kept playing ✅
  - The lock at 0:00 stopped the video. Back and Home were blocked, and the parent code dismissed it ✅ (TV log: `parent code entered…`). The session log recorded the 70 s and 10 s sessions as completed.
  - **Power cut:** a 10 min countdown, then the Thomson box unplugged. The dashboard showed `📴 not checking in (last 20:45)` with the server countdown still running. On power-up the **box came back by itself**, and the server showed `online` again with 418 s left ✅ **adb couldn't reconnect** (`Connection refused`, because wireless debugging's port was gone after the reboot), and the app didn't need it. That's the point of the design.
- **Findings:**
  1. The parent code doesn't update the dashboard (logged above, with the fix proposed).
  2. **On Jon's phone the TV card overflows the right edge.** ＋15 MIN, UNLOCK and the countdown box are clipped (large-text setting; my 390px headless render fitted). Fix: let the action rows and the timer row wrap (`flex-wrap`, `min-width: 0`). Planned with the bedtime UI in Commit 41.

### Commit 44: final smoke test (2026-11-28, 21:13–21:40), passed

- **`TV_PARENT_CODE`**: copied from COUNT-US-DOWN on the TV and written straight into doylestonex's `.env`, never shown. COUNT-US-DOWN had no saved code (`run-as` worked, and there was no `lock.xml`), so it's the default. The TV receives `parent_code` and dashboard reads don't.
- **Check 1, code → dashboard ✅**: the TV logged `parent code entered` and `code-unlock reported: HTTP 200`. The card showed No limit and "Unlocked with the code on the TV".
- **Check 2, bedtime ✅** (after the Commit 46 fix): Save gave `locked · bedtime` with the override cleared and the TV lock showing. UNLOCK gave `idle` with an override until 18:30 tomorrow, and the lock left the TV. ⚠️ Run by me via the API: someone had Beeb open on the "Me" profile (browsing, not playing) and was locked out for about 17 s. I should have checked the screen first.
- **Check 3, Until ✅**: a countdown to 21:19 (109 s) started and ran on the TV.
- **Fade-in ✅** (Commits 48–51): a 1 h timer shows the box at ~15%. A 4 min timer is at full strength and pulsing (5:00 to 3:00 window).
- **Follow-up idea:** the bedtime lock says "Screen time is up". It could say "It's bedtime · see you at 05:30" (the reason is already in the reply).

### Commit plan tracker

Branch: `feature/tv-screentime`. Android commits (36–38) are in `tools-tv-screentime`.

| # | Repo | TDD | Commit | SHA | Status |
|---|------|-----|--------|-----|--------|
| 31 | onoffapi | 🔴 | test: tvStore — start, add, lock, unlock, lazy lock at expiry, persist | `d16d32d` | ✅ |
| 32 | onoffapi | 🟢 | feat: tvStore | `2829d72` | ✅ |
| 33 | onoffapi | 🔴 | test: `/tv/state` device-token auth + `/tv/start`, `/add`, `/lock`, `/unlock` + session log + heartbeat | `71a0ae5` | ✅ |
| 34 | onoffapi | 🟢 | feat: TV endpoints, `front-room-tv` machine, `HasTVScreentime` | `2d30b84` | ✅ |
| 35 | onoffapi | — | feat(ui): TV panel (presets, START, ＋15m, LOCK NOW, UNLOCK, online from heartbeat) | `82b149e` | ✅ |
| 36 | tv app | 🔴 | test: `TvState` parsing and decisions, offline rules (cached bedtime), parent D-pad code matcher, GNOME look (10 s steps, pulse windows, colours, size) | `4eb14c9` (tv) | ✅ |
| 37 | tv app | 🟢 | feat: `TvService` (HTTPS, token, backoff, offline rules, parent code) + `BootReceiver` | `f7bbffc` (tv) | ✅ |
| 38 | tv app | — | devex: `make provision`, README, CI | `99c8866` (tv) | ✅ |
| 39 | both | — | deploy, install on the front-room TV, smoke test (including a reboot) | deployed 20:35 | ✅ |
| 40 | onoffapi | 🔴 | test: bedtime (Europe/London, spans midnight, BST, off by default), morning override, `rev`, `parent_code` to the TV only, `PUT /tv/bedtime`, `POST /tv/code-unlock` (device token) | `0a6bb6e` | ✅ |
| 41 | onoffapi | 🟢 | feat: all of 40; card: bedtime controls, LOCK NOW **removed** (a 1 s timer locks; `/tv/lock` endpoint kept), ■ STOP TIMER / 🔓 UNLOCK by state in its place, 🌙 bedtime + "unlocked with the code on the TV", phone wrap fix | `4a04b1e` | ✅ |
| 42 | tv app | 🔴 | test: code-unlock report — sent on code entry, queued while offline, sent once on reconnect | `63f41b5` (tv) | ✅ |
| 43 | tv app | 🟢 | feat: TvService reports code-unlocks to `POST /tv/code-unlock` | `4cc125d` (tv) | ✅ |
| 44 | both | — | deploy, set `TV_PARENT_CODE` and front-room bedtime 18:30 → 05:30, smoke test (bedtime, morning override, code-unlock on the dashboard) | smoke 21:40 | ✅ |
| 45 | onoffapi | — | feat(ui): "Until HH:MM ▶" replaces the 2h/3h presets: a 24-hour end time becomes a countdown (e.g. 08:30 at 07:00 → 90m); tomorrow if passed; correct across clock changes | `a245946` | ✅ |
| 46 | onoffapi | 🔴🟢 | fix: saving bedtime clears the override so it applies tonight (Commit 44 finding) | `a97e685` → `b60c62a` | ✅ |
| 47 | onoffapi | — | feat(ui): TV card on a two-column grid (equal-height controls), bedtime in a collapsed `<details>` with a one-line summary, short one-per-line notes ("Bedtime paused until 18:30 tomorrow"), IP line dropped for TVs (Jon: "wonky… doesn't adhere to a grid… text is clumsy") | `b801afe` | ✅ |
| 48 | onoffapi | 🔴 | test: `total_secs` follows START and ＋time | `5a78979` | ✅ |
| 49 | onoffapi | 🟢 | feat: `total_secs` in the TV reply | `9fe6787` | ✅ |
| 50 | tv app | 🔴 | test: box fades from 15% to full at 5:00 left, relative to the timer's length | `8eda1ca` (tv) | ✅ |
| 51 | tv app | 🟢 | feat: fade-in via `TimerStyle.opacity`, in the label's 10 s steps | `7a71005` (tv) | ✅ |

### Commit 35 — TV card on the dashboard

**What you learn:** a card that's driven by **someone else's polling**. The dashboard never talks to the TV. It writes state to the server and reads it back, and the 🟢 online dot comes from the TV's own polls (`last_seen`), not from ping. The countdown ticks locally between 5 s syncs, the same pattern as the screentime panel.

```js
if (m.has_tv_screentime) { startTVPoll(m.id); return; }   // no SSH, no ping for TVs
...
online.textContent = s.online ? '🟢 online' : `📴 not checking in (last ${t})`;
```

Checked against the real Go server running locally (not stubs):
- START 1h, then ＋15m, gave 75 min (`01:14:54` on the card).
- A device-token poll turned the dot 🟢. The device token on `/tv/unlock` was refused with **401** through the real middleware.
- The session log showed one running session planned at 75 min.
- The locked state renders at 390px.

Fix made during this check: the action buttons are uppercased, so "＋15m" showed as "＋15M", which reads like megabytes. It's now "＋15 MIN".

### Commit 31 🔴 — tvStore tests

**What you learn:** writing a state machine as a pure value plus transitions makes every rule a three-line test. `get` takes `now`, so "an hour later" is just `t0.Add(time.Hour)`, and the tests never sleep.

```go
func TestTVStore_ExpiredCountdownReadsAsLocked(t *testing.T) {
	s := newTVStore("")
	s.start("front-room-tv", 30*time.Minute, t0)

	got := s.get("front-room-tv", t0.Add(31*time.Minute))
	if got.State != "locked" {
		t.Fatalf("want locked after the countdown ends, got %q", got.State)
	}
}
```

### Commit 32 🟢 — tvStore

**What you learn:** the lazy transition. `get` doesn't just report state, it *settles* it. An overdue `counting` is rewritten to `locked` and saved, so the next reader (and a restart) sees the same answer. There's no background goroutine, so there's nothing to leak or race.

```go
func (s *tvStore) get(id string, now time.Time) tvView {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settle(id, now).view(now)
}

// settle is shared with add(): ＋time on an expired countdown must see "locked",
// not a stale "counting", so it starts a fresh countdown instead of extending one in the past.
func (s *tvStore) settle(id string, now time.Time) tvState {
	st := s.states[id]
	if st.State == "counting" && st.EndsAt != nil && !now.Before(*st.EndsAt) {
		st = tvState{State: "locked"}
		s.states[id] = st
		s.save()
	}
	return st
}
```

---

## Feature 9 — Collapsible cards + search (2026-11-28)

> can all cards on onoffapi be expandable/contract, and by default on page load they're not expanded. There is a search box that loads with focus, and typing "fr" would go to the matching card and expand it. (If two cards match "tv": show and expand both.)

- Cards load **collapsed** to one line: the name, a status badge (🟢/🔴/💤 for machines; for TVs, 🟢/📴 plus the countdown, 🌙 bedtime, 🔒 locked or no limit) and a chevron. Tap or Enter/Space toggles.
- A **search box, focused on load**. It matches name or id as you type: non-matching cards are hidden and **every** match is expanded ("tv" opens both TVs). An empty box (or Esc) shows all cards again, collapsed. Enter scrolls to the first match. The search is re-applied after a re-render (network-mode switch).
- Polling and controls are unchanged. Hidden cards keep updating, so a card is current when it opens.
- Checks: the filter logic was run in Node against stand-in cards (6 cases: empty, "fr", "tv", case and spaces, no match, cleared). The collapsed layout was checked in dark mode at 390px.
- Not done here: moving the laptop cards onto the TV card's grid (follow-up).

## Feature 10 — Living-room TV (2026-11-29)

> are you able to see living room tv? i would like to install the screen time app and add the tv to onoffapi

- **TV:** the living-room Thomson 240G (Android 14) at `192.168.0.73`, serial `…1877`. Wireless debugging is on, at `192.168.0.73:44415`. Screen Usage (`in.codeseed.tvusage`) is installed, and Projectivy is the launcher, like the front room.
- **Shape:** a second `HasTVScreentime` machine, `living-room-tv`, with its own token, `LIVING_ROOM_TV_TOKEN`, in doylestonex's `.env`. No new endpoints. The middleware's two device doors already match any `/machines/{id}/tv/…`, and the handler checks the token against that machine only.
- **Bedtime:** set from the dashboard after the install (hours to be decided). No code is needed.
- **Left for Jon:** turn off Screen Usage's time limits on this TV, so there's one timer and one code. Keep the Play Store enabled: Screen Usage misbehaved when it was disabled (2026-11-26).

```go
// Each TV is just another seeded machine; its token comes from .env.
s.Create(Machine{
	ID: "living-room-tv", IP: "192.168.0.73",
	HideWake: true, HideSuspend: true,
	HasTVScreentime: true, HasSessionLog: true,
	DeviceToken: os.Getenv("LIVING_ROOM_TV_TOKEN"),
})
```

The tests pin the important property: **a token opens only its own TV**. The front-room token gets 401 on the living-room state, and vice versa. A START on one TV leaves the other idle.

### Commit plan tracker

Branch: `feature/living-room-tv`.

| # | Repo | TDD | Commit | SHA | Status |
|---|------|-----|--------|-----|--------|
| 52 | onoffapi | 🔴 | test: `living-room-tv` is seeded as a TV; tokens don't cross TVs; state is per TV | `8a33619` | ✅ |
| 53 | onoffapi | 🟢 | feat: `living-room-tv` machine with `LIVING_ROOM_TV_TOKEN` | `63af919` | ✅ |
| 54 | both | — | token on doylestonex, deploy, install and provision the living-room TV, smoke test | PR #46 `1e15688`, smoke 06:25 | ✅ |

### Commit 54: deployed, installed and smoke-tested on the living-room TV (2026-11-29, 06:15–06:26)

- **Server:** `LIVING_ROOM_TV_TOKEN` was generated on doylestonex itself (48 hex chars, `.env` backed up to `.env.bak-20261129-061504`, never printed). PR #46 merged as `1e15688`, deployed, health green. Live checks, run on doylestonex so the tokens never left it:
  - the right token reads `living-room-tv`'s state (200); a wrong token gets 401;
  - the front-room token on the living-room state gets **401**, and the living-room token on the front-room state gets **401**;
  - the living-room token on `/tv/unlock` and on `/machines` gets **401**;
  - the token is not in the machine JSON.
- **TV:** `make install provision DEVICE=192.168.0.73:44415 TV=living-room-tv` (app `main` `1708f44`, token read over ssh). `TvService` runs in the foreground and the server saw it `online` within seconds.
- **Smoke test:** a 1-minute START from the API. Someone had started Netflix on the TV at 06:20, so it ran over a real stream:
  - 06:24:18: the countdown box was drawn (alpha capped at 0.8, as on the front room);
  - 06:25:17: at zero the TV locked and sent media pause to Netflix;
  - 06:25:54: the parent code was entered on the TV; `code-unlock reported: HTTP 200`, and the server went `idle` with `code_unlocked_at` set.
- **Screenshots:** `screencap` returns an empty file on this TV while Netflix is playing (protected content), so the evidence is the TV's log and the server state.
- **Still to do (Jon):** set the living-room bedtime from the dashboard, and turn off Screen Usage's time limits on this TV.

## Feature 11 — Scheduled blocks for the TVs (planned 2026-11-29)

> can we add a new feature, scheduled blocks - in the onoffapi user interface for the tvs, we can create any number of scheduled blocks - like the bedtime hours are a repeated block. A user can create an adhoc block. For example, for the hours of 11am until 2pm, there should be a block in place for both tvs. These could be seeded, and disabled by default

### Decisions (Jon, 2026-11-29)

1. **Bedtime becomes a block.** Each block has a **Purpose** field. Today's bedtime becomes a block with Purpose "Bedtime". The "On" checkbox becomes **"Enabled"**.
2. **Blocks repeat on chosen weekdays** (Mon–Sun toggles). "Ad-hoc" means a parent can add their own block on the dashboard whenever something unplanned comes up. It isn't a separate one-off type.
3. **Per TV.** Each TV card has its own list of blocks. Any number per TV.
4. **Seeded:** each TV gets an 11:00 → 14:00 block, every day, **disabled**.

### Shape

- **A block** is `{id, purpose, start, end, days, enabled}`, in London time like bedtime. A block that spans midnight belongs to the day it **starts** on: a Friday 19:30 → 06:00 block runs from Friday evening to Saturday morning.
- **Locking:** inside any enabled block, the TV reads as locked with `reason: "block"` and the block's `purpose`. The dashboard shows "🔒 Midday until 14:00", and 🌙 when the purpose is "Bedtime".
- **Parent override, generalised:** START, ＋time, UNLOCK, or the parent code **during** a block pauses the blocks active right then until the **latest of their ends**. A block that starts later still applies. (Today a bedtime override runs until the next bedtime starts. The effect is the same, since bedtime has ended by then.)
- **Migration:** on load, a saved `bedtime` becomes a "Bedtime" block on all seven days, keeping its enabled flag and hours (front room 18:30 → 05:30, living room 19:30 → 06:00). The 11:00 → 14:00 block is seeded for any TV that has never had blocks. Both happen once, and `tv-state.json` is backed up before the first deploy.
- **API:** `POST /machines/{id}/tv/blocks` (add), `PUT /…/tv/blocks/{bid}` (edit), and `DELETE /…/tv/blocks/{bid}`, using the normal API key. Bad HH:MM, start = end, or no days gets 400. The device token can't reach these, which the middleware test already covers. `PUT /tv/bedtime` is removed.
- **TV compatibility:** the TVs' current app reads `bedtime` to keep enforcing it offline. Until the app is updated, the server **still sends `bedtime`**, built from the enabled "Bedtime" block. Online, the server enforces every block from day one, because the TV just follows `state`. Offline, the old app only knows bedtime. The app update (v0.2) enforces every block offline, on its days.
- **Dashboard:** "🌙 Bedtime" `<details>` becomes "🗓 Scheduled blocks". The summary shows the count and the next one (e.g. "2 blocks · next: Bedtime 19:30"). Each row has Purpose, start, end, Mon–Sun toggles, Enabled, Save and Delete. **＋ Add block** goes at the end.

```go
// One block; Days uses time.Weekday (0 = Sunday).
type tvBlock struct {
	ID      string         `json:"id"`
	Purpose string         `json:"purpose"`
	Start   string         `json:"start"` // "HH:MM", London time
	End     string         `json:"end"`
	Days    []time.Weekday `json:"days"`  // the day each window starts on
	Enabled bool           `json:"enabled"`
}

// activeEnd: if now is inside this block, when does this occurrence end?
// For a window spanning midnight, check whether it started yesterday.
func (b tvBlock) activeEnd(now time.Time) (time.Time, bool)
```

`activeEnd` replaces `contains` + `nextStart`. "Is the TV blocked?" is "does any enabled block return true?", and the override is set to the latest of the returned ends.

### Commit plan tracker

Branch: `feature/tv-scheduled-blocks` (onoffapi), then a v0.2 branch in `tools-tv-screentime`.

| # | Repo | TDD | Commit | SHA | Status |
|---|------|-----|--------|-----|--------|
| 55 | onoffapi | 🔴 | test: `tvBlock` — validate (HH:MM, start ≠ end, ≥1 day), `activeEnd` on its days, spans midnight belongs to the start day, BST, disabled never active | `934fac6` | ✅ |
| 56 | onoffapi | 🟢 | feat: `tvBlock` | `d8e76d9` | ✅ |
| 57 | onoffapi | 🔴 | test: tvStore — saved bedtime migrates to a "Bedtime" block; 11:00–14:00 seeded disabled, once; a block locks with `reason`/`purpose`; override until the active blocks end, later blocks still apply; legacy `bedtime` still sent | `0b1cfda` | ✅ |
| 58 | onoffapi | 🟢 | feat: blocks in tvStore (replace `Bedtime` + `OverrideUntil` logic) | `28eaafa` | ✅ |
| 59 | onoffapi | 🔴 | test: `POST`/`PUT`/`DELETE /tv/blocks`, 400s, 404 for an unknown block, device token 401, `PUT /tv/bedtime` gone | `358247e` | ✅ |
| 60 | onoffapi | 🟢 | feat: block endpoints | `9df26a1` | ✅ |
| 61 | onoffapi | — | feat(ui): 🗓 Scheduled blocks list (Purpose, times, weekday toggles, **Enabled**, Save/Delete, ＋ Add block); lock line uses the purpose | `dd826cd` | ✅ |

**UI check (Commit 61):** a local build at 390 px showed the list, a locked "🔒 Breakfast until 10:00" display, and the collapsed summary "3 (2 enabled)". A headless run of ＋ Add block → Save (POST) and an edit → Save (PUT) saved both to the server.
| 61a | onoffapi | 🔴🟢 | fix: migration keeps an old bedtime override only while a block is running (found in the live data before deploy: front room had an override until 18:30 at 09:26, which would have shown "paused" all day) | `01cc6fe` → `80fe6d0` | ✅ |
| 62 | onoffapi | — | back up `tv-state.json`, deploy, check both TVs' bedtimes migrated, enable the 11:00 block for a minute's test on one TV, then disable it | PR #48 `e6dfeee`, deployed 09:3x | ✅ (lock test skipped) |
| 63 | tv app | 🔴 | test: parse `blocks`; offline enforces any enabled block on its days; code dismissal lasts until the active blocks end | `5f9697c` (tv) | ✅ |
| 64 | tv app | 🟢 | feat: v0.2 blocks offline | `a0b5f63` (tv), PR #2 `94a3522` | ✅ |
| 65 | tv app | — | install on both TVs, offline smoke test (Wi-Fi off during an enabled block) | living room 09:43; front room 19:18 (as v0.3.0, Feature 12) | ✅ (offline test not done) |

### Commit 62–65: deployed (2026-11-29)

- **Backup:** `/home/admin/onoffapi-data/tv-state.json.bak-20261129-092617`. Before the deploy both TVs were counting. The front room held an old bedtime override until 18:30, which led to the 61a fix.
- **Migration, live:** front room has Bedtime 18:30 → 05:30 and living room has Bedtime 19:30 → 06:00, both every day and enabled. Each TV also has Midday 11:00 → 14:00, disabled. Both countdowns carried on, no override was left over, and the legacy `bedtime` field is still sent.
- **Lock test skipped (Jon):** both TVs were in use. The locking rules are covered by the store and handler tests.
- **TV app v0.2.0:** installed on the living-room TV at 09:43. Its foreground service came back, the box was redrawn, and the server saw it online with its countdown intact.
- **Front room:** still on v0.1.0, which keeps working because the server still sends `bedtime`. wireless debugging was off (ports open, adb "offline"), so it gets v0.2.0 next time debugging is on.
- **Offline smoke test:** not done. Turning Wi-Fi off also cuts wireless adb. Offline rules are covered by the JVM tests (`DecideTest`, `BlockTest`).

## Feature 12 — A time-left wedge in the TV's timer box (planned 2026-11-29)

> Countdown timer in top right of TV screen now shows a visual indicator as well as the number countdown. The visual indicator can take the form of a 'cheese wedge' or pizza slice to show what fraction of the total time remains. A similar concept in the gradual pomodoro graphic. The label 'screen time remaining' can be removed.
> — Jon's sketch, `~/Downloads/random (8).pdf`

### Shape (TV app only, no server change)

- **The box becomes one row:** the digits, a thin divider, then a round **wedge**, the same height as the digits, like the sketch. The "screen time remaining" caption is removed.
- **The wedge** works like a Time Timer. A filled slice starts at 12 o'clock and covers the **share of the total still left**. It starts as a full disc, is a half disc halfway through, and is gone at 0:00. The slice runs anticlockwise from 12, so as time passes its free edge creeps clockwise back to 12, like a Time Timer's red disc. A faint ring always shows the full circle.
- **Total** is the server's existing `total_secs`: START plus any ＋time. Adding time makes both the remaining time and the total bigger, so the slice grows back. If the total is unknown (0, from an older server), the wedge is hidden and only the digits show.
- **Steps and colour:** the wedge moves in the same 10 s steps as the digits. It uses the digits' colour: grey, then yellow from 1:00, then amber from 0:30. The box's existing fade-in and pulse apply to the whole box, wedge included.

```kotlin
// TimerStyle: the share of the timer still left, 1.0 → 0.0; null hides the wedge.
fun fraction(remaining: Int, total: Int): Float? =
    if (total <= 0) null else (remaining.toFloat() / total).coerceIn(0f, 1f)

// TimeWedge.onDraw: Canvas angles are degrees clockwise from 3 o'clock, so 12 o'clock is -90.
// A sweep of -360 × fraction draws the slice anticlockwise from 12, matching a Time Timer.
canvas.drawArc(oval, -90f, -360f * fraction, true /* useCenter → a wedge, not an arc */, fill)
```

### Commit plan tracker

Branch: `feature/v0.3-wedge` in `tools-tv-screentime`.

| # | Repo | TDD | Commit | SHA | Status |
|---|------|-----|--------|-----|--------|
| 66 | tv app | 🔴 | test: `TimerStyle.fraction` — 1 at the start, 0.5 halfway, 0 at the end, clamped when remaining > total, null for an unknown total | `a35495d` (tv) | ✅ |
| 67 | tv app | 🟢 | feat: `TimerStyle.fraction` | `271ff62` (tv) | ✅ |
| 68 | tv app | — | feat(ui): `TimeWedge` view beside the digits, caption removed; v0.3.0 (versionCode 4); README updated | `11a51d7` (tv), PR #3 `6d7444a` | ✅ |
| 69 | tv app | — | install on the living-room TV (and the front room once wireless debugging is on), check the box on screen | both TVs 19:18 | 🟡 Jon to eyeball |

### Commit 69: installed (2026-11-29 19:18)

- **Both TVs on v0.3.0.** The front room's wireless debugging answered on port 5555 this evening, so it skipped v0.2.0 and went straight to v0.3.0, which also closes Feature 11's #65.
- **Living room:** counting (36 s left of 5:00) on Netflix. The service restarted, and the `TvTimer` overlay is now 456×115 px, one row. Netflix blanks `screencap`, so the wedge itself wasn't seen. Jon to look at it during the next countdown.
- **Front room:** locked (bedtime) when installed. The lock came back after the restart.
- **Preview (Jon, 2026-11-29):** a mock rendered from the app's sizes and colours, with the TV's own Roboto font. The faded box at the start is hard to see, wedge included. Jon: "level of visibility is fine", so the fade stays.

## Feature 13 — Adult mode (dropped 2026-11-29)

> new feature : adult mode: enable it from dashboard. It will hide timer on screen

Planned as a per-TV setting that only hides the timer box, with the countdown and blocks still locking. **Dropped (Jon):** ■ Stop timer already hides the box for adults. It ends the countdown, so nothing locks at 0:00, and it pauses a bedtime or block running at the time until that block ends. A hidden countdown that still locks would only catch adults out mid-film.

## Feature 14 — Theme: Light / Dark / System (2026-12-01)

> can you add a light, dark, system theme mode toggle to the dashboard, and deploy

- **Before:** Commit 17's 🌓 button only flipped between light and dark. Once pressed, it saved a choice, and there was no way back to following the device.
- **Now:** a `<select>` next to the network mode: 🌓 System / ☀️ Light / 🌙 Dark. System removes `data-theme` and the saved choice, so `prefers-color-scheme` decides. Light and Dark set `data-theme` and are saved in `localStorage` as before.
- **System-mode gaps fixed:** three rules only applied when Dark was picked by hand: the timer display background, the lock badge colour and the TV form fields. Each now has a `prefers-color-scheme` twin. `color-scheme` is set on the root, so dropdowns, inputs and scrollbars follow the theme.
- **Checked:** a headless Chromium run against a local build, with the device in light and in dark. All four choices (System → Light → Dark → System) gave the right background and survived a reload.

## Feature 15 — Countdown lock screens: COUNT-US-DOWN moves into the screen-time app (planned 2026-12-01)

> Jon's sketch, `random_9.pdf` (reMarkable, 2026-12-01): "Merging tools-countusdown and tools-tv-screentime. When configuring a screentime session, if there was extra config params for specifying the behaviour of the final lock screen, the count-us-down app could be amalgamated into the screentime app and then uninstalled/deprecated. This behaviour would also be added to the scheduled block interface as well." The audio is school-specific, so the phrases should be reworded to be generic. A wizard: the user must choose a time limit, then the lock screen behaviour, then **Save** to persist, at which point the steps collapse and the block is activated. The same goes for scheduled blocks. Scaffold a weekday block on both TVs with a 30-minute countdown on the lock screen. The mockup is rough, with many nested boxes; open to suggestions for mobile. Preview links can just be generated images that open in a new browser window. Later: uninstall COUNT-US-DOWN once happy, and give the screen-time app some marketing polish.

**Why (2026-11-30):** with both apps on a TV, the 07:40 warning box sat on top of the screen-time box, and at 07:45 the screen-time lock covered COUNT-US-DOWN's takeover. One app that owns the screen can't clash with itself.

### Decisions (Jon, 2026-12-01)

1. **At 0:00 the countdown lock stays locked.** It shows "time's up", plays the "late" cues if audio is on, and stays until the block ends or a parent unlocks it (dashboard or parent code), like COUNT-US-DOWN.
2. **Scaffold: "School run", 07:45 → 08:15, Mon–Fri, both TVs.** A countdown lock of 30 minutes, purpose "Let's leave for school", audio on. It is seeded **disabled**, because COUNT-US-DOWN still runs the school run until the cut-over (Commit 89).
3. **▶️ Save and Start starts the timer.** Step 1 picks the time limit and step 2 the lock screen. **▶️ Save and Start** (Jon's label) starts the session and collapses the steps. A block row keeps a plain **Save**, since saving a block doesn't start anything. ＋15 min and Unlock stay instant, since they act on a running timer.
4. **A block wakes the TV at its start,** out of the screensaver, as COUNT-US-DOWN's takeover does. **No 5-minute warning box** before a block.
5. **The voices are reworded to be generic** in the COUNT-US-DOWN pipeline (`pipeline/phrases.yaml`), for example "10 minutes left" and "Time's up", since the purpose is free text now. They're re-rendered with the same local Kokoro and Chatterbox voices, then copied into the screen-time app.

### Shape

- **Lock screen setting** (on a session and on each block): `{"kind": "default"}`, or `{"kind": "countdown", "purpose": "Let's leave for school", "minutes": 30, "audio": true}`. Minutes is one of 10 / 30 / 60, the mockup's chips. The purpose is 1–60 characters. A missing setting means default, so older blocks and today's app are unaffected.
- **When the lock begins** is what the countdown counts from. For a session that's the moment it runs out (`ends_at`). For a block it's the start of the current window. The poll reply gains `lock_screen` and `lock_started_at` whenever it says `locked`. Offline, the TV works both out from its cache: a session from its cached end, a block from its start time.
- **TV app (v0.4.0):** a new `Screen.CountdownLock(purpose, secsLeft, audio)` beside `Lock`. The overlay draws COUNT-US-DOWN's look, re-drawn with Views and Canvas like `TimeWedge`: a draining ring, the minutes number, the purpose, and "until 08:15". At 0:00 it shows "Time's up". The parent code dismisses it like any lock. The audio is COUNT-US-DOWN's `CueScheduler`, `VoicePicker` and ExoPlayer, moved over with their JVM tests, plus the rain/pad/pulse soundscape.
- **Waking the TV:** at a block's start the app wakes the screen and ends the screensaver, using the same `setTurnScreenOn` approach as COUNT-US-DOWN's `TakeoverActivity`. An `AlarmManager` alarm, set for the next enabled block start, makes sure it happens even between polls.
- **Dashboard, flattened for mobile:** two headed sections inside the card instead of nested boxes. **① Time limit** has the chips 30m / 1h, a duration field and "until HH:MM". **② When time's up** has a two-way switch, [🔒 Lock] [⏳ Countdown]. Countdown shows Purpose, the 10 / 30 / 60 chips and an Audio switch. A sticky **Cancel · ▶️ Save and Start** row sits at the bottom. A running timer collapses this to its current line plus ＋15 min and Unlock. Each block row gets the same ② section.
- **Previews:** "Preview" builds an SVG of the TV screen in the browser and opens it in a new tab. It shows the countdown ring with the chosen purpose and minutes, or the default lock. There's no server call, so no API key is needed in the new tab.

```go
// One setting for both sessions and blocks.
type tvLockScreen struct {
	Kind    string `json:"kind"`              // "default" | "countdown"
	Purpose string `json:"purpose,omitempty"` // shown on the lock, 1–60 chars
	Minutes int    `json:"minutes,omitempty"` // 10, 30 or 60
	Audio   bool   `json:"audio,omitempty"`
}
```

```kotlin
// Decide: a lock that has a countdown setting counts down from when the lock began.
val left = ls.minutes * 60 - Duration.between(lockStartedAt, now).seconds
Screen.CountdownLock(ls.purpose, left.coerceAtLeast(0).toInt(), ls.audio) // 0 = "time's up"
```

### Commit plan tracker

Branches: `feature/generic-voices` (COUNT-US-DOWN), `feature/tv-lock-screens` (onoffapi), `feature/v0.4-countdown-lock` (TV app).

| # | Repo | TDD | Commit | SHA | Status |
|---|------|-----|--------|-----|--------|
| 76 | countusdown | — | generic phrases in `phrases.yaml`, re-render, `audio-verify` with Whisper | `8b82876` (countusdown), PR #21 | ✅ |
| 77 | onoffapi | 🔴 | test: `tvLockScreen.validate` — default, countdown needs a purpose (1–60 chars) and 10/30/60 minutes; missing means default | `7e117a8` | ✅ |
| 78 | onoffapi | 🟢 | feat: `tvLockScreen` | `6ab5cd3` | ✅ |
| 79 | onoffapi | 🔴 | test: start / start-until take `lock_screen`; a run-out session reports it with `lock_started_at` = its end; a block carries its own and reports its window start; blocks without one read as default | `b449e4c` | ✅ |
| 80 | onoffapi | 🟢 | feat: lock screens on sessions and blocks | `beccbbb` | ✅ |
| 81 | onoffapi | 🔴 | test: "School run" seeded once on both TVs — 07:45–08:15, Mon–Fri, countdown 30 min, audio on, disabled | `f214b03` | ✅ |
| 82 | onoffapi | 🟢 | feat: seed the School run block | `64357be` | ✅ |
| 83 | onoffapi | — | feat(ui): ① Time limit / ② When time's up, ▶️ Save and Start, previews in a new tab, ② on each block row; deploy, back up `tv-state.json` first | `e49dc85`, deployed 06:02 | ✅ |
| 84 | tv app | 🔴 | test: parse `lock_screen` + `lock_started_at`; `CountdownLock` counts down from the lock's start, 0 = time's up and still locked; offline from the cached session end or block start; parent code still dismisses | `304702e` (tv) | ✅ |
| 85 | tv app | 🟢 | feat: `Screen.CountdownLock` in `Decide` | `504194f` (tv) | ✅ |
| 86 | tv app | 🔴 | test: move COUNT-US-DOWN's cue tests over (`Cues`, `VoicePicker` tiers, late cues after zero) | `23d24d6` (tv) | ✅ |
| 87 | tv app | 🟢 | feat: the cue scheduler and voice picker, plus the generic clips and soundscape as assets | `dc5b292` (tv) | ✅ |
| 88 | tv app | — | feat(ui): countdown lock overlay (ring, minutes, purpose, until, time's up), audio playback, wake at a block's start; v0.4.0 | `6a172aa` (tv), PR #4 `a4bc125` | ✅ |
| 89 | both TVs | — | install; test with a block two minutes ahead; then, with Jon's OK, enable School run and turn off COUNT-US-DOWN's 07:45 schedule (the app stays installed for now) | front room 06:23; living room, sound test and cut-over 09:0x–09:1x | ✅ |

### Commit 83: dashboard and deploy (2026-12-01)

- **Local check:** headless Chromium at 400 px against a local build. ② Countdown showed its fields. ▶️ Save and Start sent `{"duration":"20m","lock_screen":{"kind":"countdown","purpose":"Bath time","minutes":10,"audio":true}}`, the server reported it, and the steps folded behind ✎ New timer. The preview opened in a new tab. Ticking Enabled on School run and pressing Save kept its countdown lock screen. No page errors.
- **Two fixes found by that check:** `display: flex` on the new sections beat the `hidden` attribute, so `.tv-panel [hidden]` now forces `display: none`. ✎ New timer read the state before it was recorded. Also, a block row had two fields called "Purpose", so the countdown's is now "Purpose (shown on the TV)".
- **Not done:** the plan's sticky Cancel · Save row became a normal row at the end of the steps. Sticky inside a card on a phone covered the fields below it.
- **Deploy:** `tv-state.json.bak-20261201-060159`, then deployed at 06:02. Both TVs online, revs unchanged (24, 29), existing blocks kept, and School run added disabled with its 30-minute countdown.

### Living-room install, sound test and cut-over (2026-12-01)

- **Living room TV:** reachable again on 192.168.0.73:5555. v0.4.0 installed (versionCode 5), service running.
- **Sound test:** a 1-minute timer whose lock was a 10-minute "Sound test" countdown with audio. At 08:18 the box played the voice line, then the bed, over HDMI at full volume, unmuted. Jon heard nothing in the room on the first try (by the time he looked, the plain lock was back), so it was re-run at 09:03 and he heard it. The TV goes through the LG and a Sonos soundbar. Both times the plain lock was put back afterwards.
- **Overlap seen:** at 08:18 COUNT-US-DOWN's own 07:45 run was still playing its bed on the same TV, which is why the cut-over turns both changes on together.
- **Cut-over (Jon: "yes", 09:1x):**
  - School run block enabled on both TVs (`PUT …/tv/blocks/school-run`). Each box armed a `WakeReceiver` alarm for 2026-12-02 07:45.
  - COUNT-US-DOWN's School run preset set to "Starts by itself: Off" on both TVs. Neither TV had ever saved a preset (both ran on the seeds), and the lock covered the app's editor. So the app was force-stopped, which cleared its 07:40 warning and 07:45 start alarms, and `shared_prefs/presets.xml` was written via `run-as` with the three seeds, School run without a schedule: what the editor saves for "Off". The app now says "Nothing scheduled". Manual presets still work.
  - To undo: tick off School run on the dashboard, and delete `presets.xml` (`adb shell run-as uk.howapped.countusdown rm shared_prefs/presets.xml`), then open COUNT-US-DOWN once.
- **To check:** the 2026-12-02 07:45 takeover on both TVs.

## Feature 16 — Show the timer: whole time, or only the last 25% (planned 2026-12-01)

> Jon, 2026-12-01: "there should be another numbered config parameter. After step 1 (time limit) and before the final step (lock vs countdown) a parameter to show full countdown in the overlay for the entire duration, or only show the overlay for the remaining 25%. The reason behind this is that I think the timer is inadvertently making my autistic son anxious and if there's an interruption he screams that I'm wasting his time."

Mock-up approved before building (`f16-dashboard-quarter.png`, `f16-tv.png`): ① Time limit, **② Show the timer** [Whole time] [Last 25% only] with a line under it ("1h → nothing on the TV until 15 min left, then the box fades in"), ③ When time's up.

### Decisions (Jon, 2026-12-01)

1. **The wedge shows the true time left.** When the box appears at 25% left, the wedge is a quarter full, not a full wedge draining over the last quarter.
2. **The threshold is fixed at start.** "Last 25%" of a 1 h timer means "appears at 15:00 left". A ＋15 min while it's showing can hide it again until it's back under 15:00.
3. **The dashboard remembers the choice per TV** (browser storage), so "Last 25%" needn't be picked every time. Default: Whole time, today's behaviour.
4. **Blocks are unaffected.** They have no countdown box before they lock.

### Shape

- **Request:** `POST /tv/start` takes an optional `"show_timer": "whole" | "last_quarter"` (400 for anything else). Missing means whole.
- **State and poll reply:** the session keeps `show_from_secs`, the seconds left at which the TV starts showing the box (a quarter of the duration; 0 = whole time). It's sent while counting. ＋time keeps it; a fresh start, lock and unlock clear it.
- **TV app (v0.5.0):** `Decide` returns `Hidden` while the countdown is above `show_from_secs`. Once shown, the box fades from faint to full across the visible part (from `show_from_secs` down to 5:00), so it appears faint, as in the mock-up; the wedge still uses the true total.

```go
// Set once at start: ＋time doesn't move it (decision 2).
if show == "last_quarter" {
	st.ShowFromSecs = int(d.Seconds()) / 4
}
```

```kotlin
// Decide: nothing on screen until the last quarter.
if (last.showFromSecs > 0 && secs > last.showFromSecs) Screen.Hidden else Screen.Countdown(secs)
```

### Commit plan tracker

Branches: `feature/16-show-timer` (onoffapi), `feature/v0.5-show-timer` (TV app).

| # | Repo | TDD | Commit | SHA | Status |
|---|------|-----|--------|-----|--------|
| 90 | onoffapi | 🔴 | test: start takes `show_timer`; `last_quarter` reports `show_from_secs` = a quarter while counting; ＋time keeps it; a fresh start and unlock clear it; anything else is 400 | `39f8d77` | ✅ |
| 91 | onoffapi | 🟢 | feat: `show_timer` on sessions | `bb217db` | ✅ |
| 92 | onoffapi | — | feat(ui): ② Show the timer (remembered per TV), ③ When time's up; deploy, back up `tv-state.json` first | `12d62de`, deployed 09:21 | ✅ |
| 93 | tv app | 🔴 | test: parse `show_from_secs`; hidden above it, the box at or below it, offline too; the fade runs across the visible part | `84360e7` (tv) | ✅ |
| 94 | tv app | 🟢 | feat: hide the box until the last quarter; v0.5.0 | `3e145da` (tv) | ✅ |
| 95 | both TVs | — | install v0.5.0; check with a short "Last 25%" timer | 09:20, smoke test 09:24 | ✅ |

### Commits 92–95: built, deployed and installed (2026-12-01)

- **Mock-up first** (the new rule): Jon approved the mock-up and the four decisions ("All as proposed").
- **Local check:** headless Chromium at 400 px, light and dark. Steps read ① ② ③. The hint follows the limit ("1h → nothing on the TV until 15 min left…", "until" times too). ▶️ Save and Start sent `"show_timer":"last_quarter"` and the server answered `show_from_secs: 900`. The choice survived a reload; Whole time sends `"whole"`. No page errors. The hint's "15m" became "15 min" to match the mock-up.
- **A slip:** commit 91 was first made with a failing test, because `go test | tail` hid the exit code. The fix (the TV's poll reply is built separately in `getTVState` and needed `show_from_secs` too) was folded into it before pushing.
- **Deploy:** `tv-state.json.bak-20261201-092107`, then deployed at 09:21. Both TVs kept their state, revs and School run, and their 07:45 wake alarm.
- **TVs:** v0.5.0 (versionCode 6) on both, 101 JVM tests. Smoke test on the front room TV: a 2-minute "Last 25% only" timer showed nothing at 20 s and the box at 0:20 left. The plain lock was put back afterwards.


## Feature 17 — Count down to a block beforehand, e.g. to School run at 07:45 (planned 2026-12-01)

> Jon, 2026-12-01: "This block is a scheduled block that runs until 07:45, then the countdown appears for the remaining 30 mins. The overlay time until 07:45 should only become visible in the last 25% to prevent panic." Asked what the 25% is of: **from when Bedtime ends** (06:00 in the living room).

Mock-up approved (`f17b-block.png`, `f17b-tv.png`): a block row gets **Before it starts** [Off] [Whole time] [Last 25% only], with a line working out the times. On the TV the usual corner box counts down to the block's start: nothing from 06:00, the box fades in at 07:19 (26 min left), full at 5:00, then School run's countdown at 07:45. (A first mock-up, hiding the countdown inside School run itself, was a misreading.)

### Decisions (Jon, 2026-12-01)

1. **Both TVs.** Living room: 06:00 → 07:45, the box from 07:19. Front room: Bedtime ends 05:30, the box from 07:11.
2. **Timers set by hand win.** A parent action while the lead-in is showing (a timer, ＋15, Stop) replaces it for that morning. Unlocking a TV still locked from the night before doesn't: the lead-in then runs.
3. **No block before it ends that day** (e.g. Bedtime off): count from midnight.
4. **Silent,** like a timer set by hand.

### Shape

- **Block:** `"lead": "off" | "whole" | "last_quarter"` (missing = off; 400 for anything else).
- **No TV app change.** Between the lead-in's start (the latest end of another enabled block's window that ends that day before the block starts, else midnight) and the block's start, an idle TV reads as `counting`, with `reason: "lead"`, the block's `purpose`, `remaining_secs` to its start, `total_secs` for the whole lead-in, `show_from_secs` (a quarter) for Last 25% only, and the block's `lock_screen` as "what comes next". v0.5.0 already hides the box above `show_from_secs`, and at zero goes straight to the block's countdown, counting from its start.
- **Replaced by a parent:** a parent action taken while a lead-in is showing records `lead_skipped_at`; a lead-in whose window contains it isn't shown. The next morning's is.

```go
// view(): an idle TV before a block with a lead-in reads as counting to its start.
if b, from, start, ok := st.leadIn(now); ok {
	v.State, v.Reason, v.Purpose = "counting", "lead", b.Purpose
	v.RemainingSecs, v.TotalSecs = int(start.Sub(now).Seconds()), int(start.Sub(from).Seconds())
}
```

### Commit plan tracker

Branch: `feature/17-lead-in` (onoffapi only).

| # | Repo | TDD | Commit | SHA | Status |
|---|------|-----|--------|-----|--------|
| 96 | onoffapi | 🔴 | test: `lead` validated on blocks; an idle TV before School run reads as counting to 07:45 from Bedtime's end (or midnight), with `show_from_secs` a quarter for Last 25% only; off/missing, other days and Saturdays are idle; a hand-set timer wins; Stop during it cancels that morning only | `0da76df`, `d680662` | ✅ |
| 97 | onoffapi | 🟢 | feat: lead-ins before blocks | `4ab06f0`, `0b1c3a0` | ✅ |
| 98 | onoffapi | — | feat(ui): Before it starts on block rows, "until School run" on the card; deploy (back up `tv-state.json` first) | `74929e0`, deployed 10:12, again 10:23 | ✅ |
| 99 | both TVs | — | smoke test with a short test block on the front room TV; then School run → Last 25% only on both | smoke test 10:15–10:21; School run set 10:22 | ✅ |

### Commits 96–99: built, deployed and switched on (2026-12-01)

- **Numbered block steps:** Jon asked mid-build for block rows to mirror the by-hand steps. They now read ① When · ② Show the timer · ③ When it starts (mock-up re-rendered, then built and approved: "yes").
- **Local check:** headless Chromium at 400 px, light and dark. The guide line read "Before it starts: count down to 07:45 in the corner, from when Bedtime ends (06:00)", the hint "06:00 → 07:45 is 1h 45 min: nothing on the TV until 07:19 (26 min left)…". Save sent `"lead":"last_quarter"` and it was kept. A test block an hour ahead gave the card "until Test · on the TV from 00:43:30 left". No page errors.
- **Smoke test, front room TV:** a "Pre" block ending 10:17 and a "Test" block at 10:21 with Last 25% only (a 4-minute lead-in, box from 1:00 left). 10:18: counting on the server, nothing on the TV. 10:20: the box at 0:50. 10:21: Test's lock. Both blocks deleted and the plain lock put back.
- **A gap found before merging:** overnight the TVs stay locked from the evening until a parent acts. As first built, *any* parent action set `acted_at`, so pressing 🔓 Unlock in the morning would have cancelled that morning's lead-in. Fixed test-first (`d680662` → `0b1c3a0`): only an action taken while a lead-in is showing replaces it. Redeployed 10:23 (`tv-state.json.bak-20261201-102243`).
- **Switched on:** School run on both TVs → Last 25% only. Tomorrow (2026-12-02), once the TV is unlocked in the morning, the box appears at 07:19 (living room) / 07:11 (front room) and School run's countdown follows at 07:45.


## Feature 18 — Clockwise ring, British voices, 2-second polling (planned 2026-12-02)

> Jon, 2026-12-01: "the countdown timer is counting down anti clockwise but should be clockwise. also, the voices should be from England, or Southern England rather than American". 2026-12-02, on polling: a button press on the dashboard should reach the TV sooner.

### Decisions (Jon, 2026-12-02)

1. **The countdown lock's ring drains clockwise,** like the corner wedge: the gap grows clockwise from 12 o'clock. The dashboard's "What the TV will show" picture matches.
2. **Voices: Emma, George, Isabella and Fable** (Kokoro `bf_emma`, `bm_george`, `bf_isabella`, `bm_fable`), chosen from nine samples of one line. Chatterbox's default voice ("chatter", American) goes. Only Fable's clips are new; the other three are untouched.
3. **The TV asks every 2 s instead of 5 s:** about 1 s on average from a press to the TV (worst 2 s), instead of 2.5 s (worst 5 s). Back-off while the server is unreachable stays capped at 30 s. Long-polling was considered and not chosen: a bigger change for a second's gain.

### Shape

```kotlin
// CountdownLockView: a negative sweep draws anticlockwise from 12, so what's left
// shrinks back towards 12 clockwise, the way a Time Timer's disc does.
canvas.drawArc(oval, -90f, Ring.sweep(secsLeft, minutes), false, ring)
```

```yaml
# COUNT-US-DOWN pipeline/voices.yaml: all four from Kokoro's British English pipeline.
  - id: fable
    engine: kokoro
    voice: bm_fable
```

### Commit plan tracker

Branches: `feature/british-voices` (COUNT-US-DOWN), `feature/v0.6-clockwise-voices-poll` (TV app), `feature/18-clockwise-british-2s` (onoffapi).

| # | Repo | TDD | Commit | SHA | Status |
|---|------|-----|--------|-----|--------|
| 100 | COUNT-US-DOWN | 🔴 | test: every voice is a British Kokoro voice | `e44f2dc` | ✅ |
| 101 | COUNT-US-DOWN | 🟢 | feat: Fable replaces chatter; render Fable's clips, verify with Whisper | `9b61c9f` (PR #22 → `bf67470`) | ✅ |
| 102 | TV app | 🔴 | test: the ring's sweep is negative (clockwise drain); polls every 2 s with back-off to 30 s; the bundled voices are emma, george, isabella, fable | `cb758d4` | ✅ |
| 103 | TV app | 🟢 | feat: clockwise ring, 2 s polling, British voices; v0.6.0 | `843c615` (PR #6 → `83d3990`) | ✅ |
| 104 | onoffapi | — | fix(ui): the preview's ring matches; deploy | `7f0b4bb`, deployed 09:17 | ✅ |
| 105 | both TVs | — | install v0.6.0, sound test | installed 09:15–09:16; sound test not done (see below) | ⏸ |

### Commits 100–105: built, installed and deployed (2026-12-02)

- **Voices:** Fable's 42 clips rendered in under a minute (only Fable's; `--voice fable`). Whisper: 168/168 clips match their scripts.
- **A bug found on the way:** the TV's back-off was `POLL_MS shl failures` with no cap. About 25 minutes without the server (51 failures at 30 s) overflowed it to a negative delay, and the TV would have polled non-stop. Now capped, with a test running to 500 failures.
- **Dashboard:** the preview's ring is mirrored (`translate(0 1080) scale(1 -1)` after the rotate); checked at 75% left: the gap runs 12 → 3 o'clock. `tv-state.json.bak-20261202-091629` taken before deploying.
- **Installed:** v0.6.0 (versionCode 7) on both TVs. One poll each failed with HTTP 502 at 09:19:3x, during the deploy's restart; none after.
- **Sound test (09:21):** a 1-minute timer whose lock was a 10-minute "Sound test" countdown with audio, on both TVs. The front room TV was in use (BBC on screen, the lock dismissed with the parent code), so it was cancelled after 40 s, before it locked: the box went within 3 s of the cancel, which also shows the 2 s polling. The front room was left idle (unlocked), as it was in effect. The living room TV was in standby, so its plain lock was put back. The ring and voices are still to be seen and heard on a TV.

## Feature 19 — Automations: Home Assistant favourites as a first-class entity (planned 2026-12-18)

> I would like another first class entity alongside machines: automations. Under this endpoint we can select any number of home automations to invoke. […] The various automations that can be toggled via the onoffapi are the favourites (Study Lamp, OFFICE CLIMATE 1H, OFFICE CLIMATE).

### Environment audit (2026-12-18)

- Home Assistant is the Container install on **doylestone66** (Pi 5, `192.168.0.253:8123`, HA 2026.4.4), on the LAN only, with no Tailscale.
- From **doylestonex** (`192.168.0.115`, where onoffapi runs with `--network host`), `curl http://192.168.0.253:8123/api/` and `http://doylestone66.local:8123/api/` both return **401**. HA is reachable, and only the token is missing.
- **Auth gap found:** `RequireAPIKey` protects only `/machines*` and `/network-mode`. Every other path is treated as a public static asset. A new `/automations` route would be **public** unless the middleware changes. This is pinned by the first red test.

### Decisions (Jon, 2026-12-18)

1. **No Tailscale for doylestone66.** onoffapi calls HA from inside the LAN (doylestonex → doylestone66). The dashboard is already reached through doylestonex's Traefik and the API key. Plex, the phones' HA app and the browser bookmarks stay untouched. *(Claude's recommendation, accepted.)*
2. **Toggle and show the state.** Each automation card shows its live HA state (On/Off, or Running/Idle for a script), and tapping it flips that state.
3. **A fixed allowlist in code**, seeded like the machines: the three HA favourites. To add one, add a line and redeploy. The API can only touch entities on the list. It can never call an arbitrary HA service.
4. **Token:** Jon creates an HA long-lived access token, and Claude installs it in doylestonex's `.env` as `HA_TOKEN` (never printed or committed), with `HA_URL=http://192.168.0.253:8123`. The IP is used rather than `.local` because mDNS isn't guaranteed inside the podman container.
5. **Secondary goal: the Kindle (grindon) gets a switches screen** fed by onoffapi. Grindon calls onoffapi on `127.0.0.1:8082`, since both run on doylestonex. Its plan is in the Kindle project note, `## 25`.
6. **A scoped `AUTOMATIONS_TOKEN` for grindon**, not the full `API_KEY`. Sent as `X-Automations-Token`, it opens exactly two doors: `GET /automations` and `POST /automations/{id}/toggle`. If grindon's `.env` leaked, it couldn't shut down or unlock machines. This is the same idea as the TVs' device tokens.

### Shape

- **An automation** is `{id, name, entity_id}` in the allowlist. onoffapi's `id` is a slug (`study-lamp`), and `entity_id` is HA's (`light.study_lamp`). The real entity IDs are read once from `GET /api/states` after the token is installed (Step 0).
- **Toggling depends on the domain** (the part of `entity_id` before the dot):

  | Domain | HA state | Tap calls |
  |---|---|---|
  | `light`, `switch`, `fan`, `input_boolean`, `automation` | `on`/`off` | `<domain>.toggle` |
  | `script` | `on` (running) / `off` | `script.turn_on` if off, `script.turn_off` if running |
  | anything else | — | refused (the seed list is checked by a test) |

- **API** (API key required, and the TVs' device token is refused):
  - `GET /automations` → `[{id, name, entity_id, domain, state}]`. States are fetched from HA in parallel. If HA is down, each `state` is `"unavailable"`, the response is still **200**, and the dashboard still renders.
  - `POST /automations/{id}/toggle` → `200 {…, state}`, the state after the call. 404 for an unknown id, **503** if `HA_TOKEN` is unset or HA can't be reached.
- **HA client:** a small interface so the handlers can be tested against a fake HA (`httptest.Server`), with no real HA in CI:

```go
// haClient is all onoffapi needs from Home Assistant's REST API.
type haClient interface {
	State(ctx context.Context, entityID string) (string, error)            // GET  /api/states/{entity_id}
	Call(ctx context.Context, domain, service, entityID string) error      // POST /api/services/{domain}/{service}
}

// Every request carries the long-lived token as a Bearer header.
req.Header.Set("Authorization", "Bearer "+c.token)
```

- **Dashboard:** a **🏠 Automations** group below the machines, on the same collapsible-card grid (Feature 9), so the search box finds them too ("lamp" → Study Lamp). The badge shows 💡 On / Off / ⏱ Running / ⚠ unavailable. The card body has one large toggle button, and the state is re-read after each tap.
- **Devex:** `make automations` (list with states, local) and `make ha-entities` (on doylestonex: list every HA entity ID, to find new ones to add to the allowlist).

### Step 0 — before Commit 106 (Jon, then Claude)

1. **Jon:** HA → profile (bottom left) → **Security** → *Long-lived access tokens* → **Create token** named `onoffapi`. Save it to `~/ha-token` on doylestonex (`ssh doylestonex 'umask 077; cat > ~/ha-token'`, paste, Ctrl-D).
2. **Claude:** move it into `/home/admin/www/tools-onoffapi/.env` as `HA_TOKEN=…` plus `HA_URL=…`, delete `~/ha-token`, and check that `curl -H "Authorization: Bearer $HA_TOKEN" $HA_URL/api/` gives 200. Then record the three entity IDs here.

**Entity IDs (2026-12-18, from HA's `core.entity_registry` and `frontend.system_data` on doylestone66, read-only):**

| onoffapi id | Name | HA entity | What it is |
|---|---|---|---|
| `study-lamp` | Study Lamp | `switch.downstairs_study_study_lamp` | Matter smart plug |
| `office-climate-1h` | Office Climate 1H | `script.office_climate_1h` | script: plug on, wait 1 h, plug off (`mode: restart`) |
| `office-climate` | Office Climate | `switch.office_climate_sonoff_s60zbtpg` | Sonoff S60ZBTPG Zigbee plug (the aircon) |

The token wasn't at `~/ha-token` on doylestonex when building started, so it's only needed at Commit 115 (deploy).

### Commit plan tracker

Branch: `feature/19-automations` (onoffapi).

| # | Repo | TDD | Commit | SHA | Status |
|---|------|-----|--------|-----|--------|
| 106 | onoffapi | 🔴 | test: `models.Automation` — seeded allowlist has the 3 favourites, `GetByID`, `Domain()`; `toggleService(domain, state)` per the table; an unsupported domain is an error; every seeded entity's domain is supported | `b5a32bf` | ✅ |
| 107 | onoffapi | 🟢 | feat: `models/automation.go` — `AutomationStore` seeded with the real entity IDs from Step 0 | `aededfe` | ✅ |
| 108 | onoffapi | 🔴 | test: HA client against a fake HA — Bearer header, `GET /api/states/{e}` parses `state`, `POST /api/services/{d}/{s}` sends `{"entity_id": e}`, non-2xx → error, times out (2 s) | `297353a` | ✅ |
| 109 | onoffapi | 🟢 | feat: `handlers/homeassistant.go` — `httpHAClient` | `e16233d` | ✅ |
| 110 | onoffapi | 🔴 | test: `/automations` without a key → 401 (the auth gap), device token → 401; `GET` lists states, HA down → 200 with `"unavailable"`; `POST …/toggle` → 404 unknown, 503 when unconfigured or down, 200 with the new state, and the right service called for a light vs a running script | `353a72b` | ✅ |
| 111 | onoffapi | 🟢 | feat: automation handlers, middleware protects `/automations`, wired in `main.go` from `HA_URL`/`HA_TOKEN` | `c6cd85c` | ✅ |
| 112 | onoffapi | 🔴 | test: `X-Automations-Token` opens `GET /automations` and `POST /automations/{id}/toggle`; a wrong token → 401; the token on `/machines`, `/network-mode` or a TV door → 401; an unset `AUTOMATIONS_TOKEN` opens nothing | `0e7d2db` | ✅ |
| 113 | onoffapi | 🟢 | feat: `automationsDoor` in `RequireAPIKey`, `AUTOMATIONS_TOKEN` from `.env` | `960945f` | ✅ |
| 114 | onoffapi | — | feat(ui): 🏠 Automations cards (badge, toggle, search); `make automations`, `make ha-entities`; README (endpoints, `.env` keys, diagram) | `ad17426` | ✅ |
| 115 | onoffapi | — | deploy to doylestonex (with `AUTOMATIONS_TOKEN` generated there, never printed); smoke test: toggle Study Lamp on → off from the dashboard (phone, 390 px), start then stop OFFICE CLIMATE 1H, check that `/automations` without a key gets 401 over `howapped.zapto.org`, and check that the scoped token gets 200 on `/automations` and 401 on `/machines` | deployed 17:24 | ⏸ HA leg waits for the token |
| → | grindon | | **Kindle switches screen:** Commits 50a–52 in the Kindle project note (`26-kindle-now-next/main.md`, `## 25`), after 115 is live | grindon `f2e5799`, deployed 17:26 | ✅ (tiles grey until the HA token) |

### Commit notes (key concepts)

**106/107: the allowlist is the security boundary.** The handler resolves `{id}` → entity through the store, so a request can't name an entity or a service.

```go
func (a Automation) Domain() string { d, _, _ := strings.Cut(a.EntityID, "."); return d }

// toggleService picks the HA service that flips this entity's current state.
func toggleService(domain, state string) (string, error) {
	switch domain {
	case "light", "switch", "fan", "input_boolean", "automation":
		return "toggle", nil
	case "script": // a script "toggles" by starting or stopping
		if state == "on" { return "turn_off", nil }
		return "turn_on", nil
	}
	return "", fmt.Errorf("unsupported domain %q", domain)
}
```

**108/109: testing an HTTP client with `httptest.NewServer`.** The test starts a real local HTTP server that plays the part of HA and records what it received. Nothing is mocked inside the client.

```go
fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer t0k" { w.WriteHeader(401); return }
	fmt.Fprint(w, `{"entity_id":"light.study_lamp","state":"off"}`)
}))
defer fake.Close()
c := newHAClient(fake.URL, "t0k")
```

**110/111: fan-out with `sync.WaitGroup`, and failing soft.** `GET /automations` asks HA for each state concurrently, and one slow or dead entity only turns its own state into `"unavailable"`.

```go
var wg sync.WaitGroup
for i := range out {
	wg.Add(1)
	go func(i int) { defer wg.Done(); out[i].State = h.stateOrUnavailable(ctx, out[i].EntityID) }(i)
}
wg.Wait()
```

**112/113: a second door in the middleware.** It follows the TV pattern: the token is checked against a fixed set of method + path pairs, so the token can't be used anywhere else.

```go
var automationsPath = regexp.MustCompile(`^/automations(/[^/]+/toggle)?$`)

func automationsDoor(r *http.Request) bool {
	toggle := strings.HasSuffix(r.URL.Path, "/toggle")
	return automationsPath.MatchString(r.URL.Path) &&
		((r.Method == http.MethodGet && !toggle) || (r.Method == http.MethodPost && toggle))
}
// in RequireAPIKey, before the API key check (constant-time compare):
if tok := r.Header.Get("X-Automations-Token"); tok != "" && automationsToken != "" &&
	subtle.ConstantTimeCompare([]byte(tok), []byte(automationsToken)) == 1 && automationsDoor(r) {
	next.ServeHTTP(w, r); return
}
```

### Log

- **2026-12-18:** planned. Environment audit above. Decisions 1–4 taken with Jon. Waiting for Jon's review of the plan and for Step 0 (the token).
- **2026-12-18:** added a secondary goal: the Kindle switches screen (decisions 5–6, and Commits 112–113 for the scoped token). The old 112/113 became 114/115.
- **2026-12-18, building (Jon: "go until completion", so no pause per commit):** the entity IDs came from HA's registry (above), because `~/ha-token` wasn't on doylestonex yet. Commits 106–114 landed red → green in order. Each red commit failed only to compile, on the missing names. `go test -race` passes on the handler fan-out.
- **2026-12-18, UI check (114):** a local build against a fake HA (a small Python server) at 390 px in dark mode. The three cards show under 🏠 Automations with badges `💡 On` / `Idle` / `Off`. Searching "office" expanded just the two office cards, and ▶ START on Office Climate 1H called `script.turn_on`, which changed the badge to `⏱ Running` and the button to `■ STOP`. `/automations` without a key → 401.
- **2026-12-18 17:21–17:27, Commit 115 deployed without `HA_TOKEN`** (still not at `~/ha-token`). Backups: `tv-state.json.bak-20261218-172106`, plus `.env.bak-20261218-172106` for onoffapi and grindon. `AUTOMATIONS_TOKEN` was generated on doylestonex with `openssl rand -hex 24` and written to both `.env` files without being printed. `HA_URL` was added.
  - **Public (`howapped.zapto.org`):** `GET /automations` and `POST …/toggle` without a key → **401** (the auth gap is closed).
  - **Local, API key:** `/automations` lists all three as `unavailable` (no HA token yet), and `/machines` → 200.
  - **Local, scoped token:** `/automations` → **200**, `/machines` → **401**, `POST /machines/doylestone02/wake` → **401**, and toggle → **503** "home assistant is not configured".
  - **grindon (Kindle):** the log says `switches on (onoffapi http://127.0.0.1:8082)`. A simulated tap at (672,47) logged `tap: switches`, and the rendered screen showed the three tiles, greyed (onoffapi up, HA not configured). Back (215,540) logged `switchesback`, and `state.json` has `switches.open: false`.
  - **To finish (needs the token):** put `HA_TOKEN` in onoffapi's `.env`, re-run `make deploy` (podman reads `--env-file` only at `run`), then toggle Study Lamp on → off from the dashboard and from the Kindle, and start then stop Office Climate 1H.
- **2026-12-18 ~17:50, `HA_TOKEN` installed** (Jon put it at `~/ha-token`; it checked out with 200 from HA and went into `.env`, and the file was deleted). Redeployed. The live states were real.
- **Live smoke test found two bugs:**
  1. **Stale state after a toggle.** The Matter and Zigbee plugs report the new state a moment after the service call returns, so `POST …/toggle` answered with the old state.
  2. **Stopping Office Climate 1H left the aircon on.** `script.turn_off` stops the script mid-run, skipping its final `switch.turn_off`.
  - Both devices were put back with direct HA calls: Study Lamp on, aircon off.
- **Fix (branch `feature/19b-toggle-settle-and-stop`):** red `c21c743` → green `d229346`.
  - `toggle` re-reads every 150 ms, for up to 2 s, until the state changes (tested with a fake HA that reports changes late).
  - `Automation.StopTurnsOff`: stopping `office-climate-1h` also calls `switch.turn_off` on `switch.office_climate_sonoff_s60zbtpg`.
- **Retest (18:02, live):**
  - Study Lamp toggled on → off with the API key and with the scoped token. Each response showed the true new state, in 0.2–1.0 s.
  - Office Climate 1H start showed the script and the aircon on. Stop showed both off.
  - From the Kindle (grindon), simulated taps: ▦ opened the tiles, a Study Lamp tap turned it off and drew OFF, a second tap turned it on and drew the inverted ON tile, and Back closed the screen. HA's history confirms each change.
  - Someone else switched the lamp during the test (17:57:23 off, 18:01:02 off, 18:02:37 on), which is why an earlier "before" read was off. Everything was left as found: lamp on, aircon off, script idle.
- **2026-12-18 18:2x, Living Room Bulb added (Jon: yes).** HA has the Tapo Smart Multicolor Bulb in the Living Room area as `light.smart_multicolor_bulb`, added by the **Matter** integration (colour modes `color_temp`, `hs`, `xy`). onoffapi only toggles it on and off.
  - Red `5d7e27f` → green `dec4a9e`. `ToggleService` already handled `light`, so the change is one allowlist line and tests.
  - Deployed. The live list shows `living-room-bulb=on`. With the scoped token it went off (0.17 s) and then on (1.09 s, waiting for the bulb to report), ending as found.
  - The Kindle now has four tiles in a 2×2 grid (grindon `feat/switches-balanced-rows`).

### Feature 19 status (2026-12-18, end of day)

All merged to `main` and live on doylestonex:

| PR | Repo | What |
|---|---|---|
| #60 | onoffapi | automations entity, `/automations` API, dashboard cards, scoped `AUTOMATIONS_TOKEN` |
| #61 | onoffapi | toggle waits for HA to report the change; stopping Office Climate 1H turns the aircon off |
| #62 | onoffapi | Living Room Bulb (`light.smart_multicolor_bulb`, Tapo, Matter) added to the allowlist |
| #41 | grindon | Kindle ▦ switches screen (tiles), plus the fix for screens named by pointer address |
| #42 | grindon | corner icons swapped: ↻ ▦ Wi-Fi |
| #43 | grindon | tiles spread evenly over the rows (4 → 2×2) |

`.env` on doylestonex has `HA_URL`, `HA_TOKEN` and `AUTOMATIONS_TOKEN` for onoffapi, and `ONOFFAPI_URL` and `AUTOMATIONS_TOKEN` for grindon. Backups: `~/onoffapi-data/tv-state.json.bak-*` and `.env.bak-20261218-172106`.

## Feature 20 — Brightness buttons for the Living Room Bulb: 25% | 50% | 100% (planned 2026-12-18)

> can the lamp buttons contain sub switches for 25% | 50% | 100% brightness

### Decisions (Jon, 2026-12-18)

1. **Only the Living Room Bulb** gets them. It's the only dimmable light (`light`, colour modes `color_temp`/`hs`/`xy`). Study Lamp and Office Climate are smart **plugs** (`switch`) and stay on/off.
2. **Dashboard and Kindle** both get the buttons (Claude's recommendation, accepted).

### Shape

- **onoffapi API:** `POST /automations/{id}/brightness` with `{"percent": 25|50|100}` (1–100 accepted) calls `light.turn_on` with `brightness_pct`, which also turns the bulb on if it's off.
  - A non-`light` automation gets 422, an unknown id 404, and HA down 503.
  - Like `toggle`, it waits up to 2 s for HA to report the new level.
- **List:** `GET /automations` adds `brightness` (a percentage, rounded from HA's 0–255) for lights that are on, and `dimmable: true` for every `light`.
- **HA client:** a new `Entity(ctx, id)` returns the state plus `attributes.brightness`, and `State` reads through it. A new `CallData(ctx, domain, service, data)` carries `brightness_pct`.
- **Scoped token:** the Kindle's door is widened to `POST /automations/{id}/brightness`, still nothing else.
- **Dashboard card (bulb only):** under the toggle, a row of three buttons, `25%` `50%` `100%`, with the current level highlighted. The badge reads `💡 On · 50%`.
- **Kindle tile (bulb only):** the top part toggles on/off. Along the bottom edge are three strips, `25%` `50%` `100%` (about 105 × 55 px each on the 2×2 grid), with the current level drawn inverted. The label reads `ON · 50%`.
  - Action: `bright:<id>:<pct>`. Strips come before the tile in the hit list, so they win.
  - A strip tap keeps the screen open for 2 more minutes, like a tile tap.

```go
// onoffapi: one HA call sets the level (and turns it on).
h.ha.CallData(ctx, "light", "turn_on", map[string]any{"entity_id": a.EntityID, "brightness_pct": pct})

// HA reports brightness as 0–255; the dashboard and Kindle think in percent.
func pct255(b int) int { return (b*100 + 127) / 255 }

// grindon: the strip's action carries the id and the level.
const ActBrightPrefix = "bright:" // "bright:living-room-bulb:50"
```

### Commit plan tracker

Branches: `feature/20-bulb-brightness` (onoffapi), `feat/bulb-brightness` (grindon). Mockups first (Jon asked), then build.

| # | Repo | TDD | Commit | SHA | Status |
|---|------|-----|--------|-----|--------|
| 116 | onoffapi | 🔴 | test: `Entity` parses brightness; list has `brightness`/`dimmable`; `POST …/brightness` 25/50/100 → `light.turn_on brightness_pct`, 400 bad percent, 422 non-light, 404, 503; settles on the new level; the scoped token opens it, nothing more | `bd732db` | ✅ |
| 117 | onoffapi | 🟢 | feat: `Entity`, `CallData`, brightness handler, middleware door | `5fc0a3d` | ✅ |
| 118 | onoffapi | — | feat(ui): bulb card 25/50/100 row, badge `On · 50%` | `b7911ae` | ✅ |
| 119 | grindon | 🔴 | test: client `SetBrightness` and `Brightness` parse; tile `ON · 50%` + `Dimmable`; strips are hits ahead of the tile; strip tap sets the level, redraws, keeps the screen open; golden | `1e73722` (grindon) | ✅ |
| 120 | grindon | 🟢 | feat: strips on the bulb tile | `2a3d059` (grindon) | ✅ |
| 121 | both | — | deploy, live test (25 → 50 → 100 → back to the bulb's original level), PRs, merge | deployed 18:34, live-tested | ✅ (PRs below) |

### Log

- **2026-12-18:** planned. Jon asked for mockups before building; they're in the vault at `26-onoffapi/mockups/`.
- **2026-12-18:** Jon approved the mockups ("yes"). Built red → green straight through.
  - **116 red** (`bd732db`) failed only to compile, on the missing `haEntity`/`Entity`/`CallData`. **117 green** (`5fc0a3d`). `-race` is clean.
  - **118** (`b7911ae`): a local check against a fake HA at 390 px in dark mode, as in the mockup. Tapping 25% sent `light.turn_on brightness_pct=25`, the badge changed to `💡 On · 25%` and the 25% button was highlighted.
  - **grindon 119 red** (`1e73722`), **120 green** (`2a3d059`). The first golden crowded the name and level together, so the name went near the top and the level just above the strips; checked by eye, it matches the mockup. The new goldens are `switches-bulb-levels` and `switches-bulb-off`.
- **2026-12-18 18:34–18:37, deployed and live-tested** (backup `tv-state.json.bak-*`). The bulb started on at brightness 127 (about 50%), warm white 2702 K.
  - The dashboard API set 25%, then 100%. A Kindle strip tap at (585,441) logged `switch living-room-bulb set to 50%`, and the tile redrew as `ON · 50%`.
  - `study-lamp` brightness → 422.
  - HA's history shows each update. The bulb was restored to exactly 127 at 2702 K (`brightness_pct` doesn't change the colour).
- **2026-12-18 18:43, levels changed to 10 / 50 / 100** (Jon: "can you change 25% to 10%"). The API already took any 1–100, so only the buttons changed: dashboard `brightnessLevels` (`5b67502`) and grindon `view.BrightLevels`, red `b68aae1` → green `059e47b`.
  - Deployed. A live Kindle tap on the 10% strip logged `set to 10%`; HA reported brightness 26, and the tile showed `ON · 10%` with the 10% strip black.
  - The bulb was restored to its pre-test brightness of 63 at 2702 K.

## Feature 21 — A picture on the TV's countdown lock (planned 2026-12-23)

> For the TV screentime countdown there is the option to enter Purpose (shown on the TV), a text message. As an alternative memory aid, it would be good to be able to show an image of a significant size on the screen, uploaded from the onoffapi web interface. For good UX and simplicity we should be able to paste an image. Reuse the pattern from randoread's daily note page.

The same feature is planned for TV Countdown in the vault design doc (`26-tv-countdown/main.md`, Feature H). This plan covers onoffapi and the family TVs' app (`tools-tv-screentime`).

### Environment audit (2026-12-23)

- **Purpose today:** `tvLockScreen{Kind, Purpose, Minutes, Audio}` (`handlers/tvlockscreen.go`, Feature 15). A countdown needs a purpose (1–60 characters). It rides on `POST /machines/{id}/tv/start` and on blocks. The TV receives it in `lock_screen` on its 2-second `GET /machines/{id}/tv/state` poll, sent with `X-Device-Token`, and `CountdownLockView.kt` draws it above the ring. The voices don't read the purpose, so an empty purpose is safe for audio.
- **Storage:** state is `/app/data/tv-state.json`, with `/home/admin/onoffapi-data` mounted at `/app/data` on doylestonex. Images go next to it in `/app/data/lock-images/`.
- **Auth:** the dashboard uses the API key. A TV's device token opens exactly two doors (`deviceDoor` in `handlers/middleware.go`): `GET …/tv/state` and `POST …/tv/code-unlock`.
- **Preview:** `tvPreview()` draws the lock as an SVG (`tvLockSVG`) in a new tab.
- **Precedent for paste:** tools-randoread `static/clipboard-image.js`, `window.imageFromClipboard(clipboardData)` (randoread main doc 05.08, PR #44). It returns the first `image/*` `File` from `clipboardData.files` or `items`, else `null`. It's used by a `document` paste listener that shares `attachImage(file)` with a 📎 file picker, and it's unit-tested with `node --test`.

### Decisions (Jon, 2026-12-23)

1. **Image and/or text.** A countdown needs **a purpose, a picture, or both**. With neither, the dashboard refuses to start ("Give the countdown a purpose or a picture.", both fields outlined red), and the server also returns **400**, so nothing is saved.
2. **The ring and time stay visible.** Layout **A** (picture and purpose): the picture on the left, about 65% of the screen height, the purpose as a caption under it, and the ring, minutes and "until HH:MM" on the right. Layout **B** (picture only): the same without the caption, with a taller picture. Layout **C** (purpose only): unchanged. At zero, "Time's up" replaces the minutes and the picture stays.
3. **One-off countdowns only, not scheduled blocks.** A block's `lock_screen` with an image gets 400.
4. **Mock-ups approved:** `26-onoffapi/mockups/21-tv-lock-image.png` and `21-dashboard-lock-image.png` in the vault.

### Shape

- **Dashboard:** in the countdown fields, under Purpose (now "optional with a picture"):
  - A paste area: "**Paste an image** (Ctrl/⌘+V or long-press → Paste) or **📎 choose one**".
  - Pasting anywhere on the page while a countdown's fields are open attaches the image. A text-only paste is left alone.
  - Then a thumbnail with its size and **✕** to remove it.
  - The browser shrinks the image to fit 1280 × 1280 (canvas → JPEG, quality 0.85) before uploading it.
  - "What the TV will show ↗" draws layout A or B.
  - Labels with no purpose read "🖼 picture", e.g. `then ⏳ 🖼 picture, 10 min`.
- **Upload:** `POST /machines/{id}/tv/lock-images`, API key, raw body with `Content-Type: image/jpeg|png|webp`, up to 5 MB.
  - The server **decodes, scales to fit 1280 × 1280 and re-encodes as JPEG**. This also strips EXIF data, including location.
  - It stores `lock-images/<id>.jpg` and replies `201 {"image":"<id>"}`. The `<id>` is the first 16 hex characters of the SHA-256 of the stored bytes, so the same picture gets the same id.
  - Errors: 415 for another content type, 413 over 5 MB, 400 if the image won't decode.
- **Lock screen:** `tvLockScreen` gains `Image string \`json:"image,omitempty"\``. Validation:
  - A countdown needs a purpose or an image.
  - An image id must match `^[0-9a-f]{16}$` and exist on disk.
  - Blocks refuse an image.
- **Fetch:** `GET /machines/{id}/tv/lock-images/{img}` serves `image/jpeg` with `Cache-Control: private, max-age=31536000, immutable`.
  - It's open to the API key (for the preview) and to the **device token**: `deviceDoor` gains this one GET.
- **Clean-up:** after each `start`, `lock` or `unlock`, delete images that aren't the current session's `lock_screen.image` (running or locked) and are older than 1 hour. The hour lets a just-uploaded picture survive until Start is pressed.
- **TV app (`tools-tv-screentime`, v0.7.0):**
  - `LockScreen.parse` accepts an image-only countdown.
  - `Screen.CountdownLock` gains `image: String?`.
  - When the image id changes, `TvService` downloads it once with `X-Device-Token` and keeps only the current file in `filesDir/lock-image/`. It decodes it with `inSampleSize` to fit the screen.
  - A pure `LockLayout.of(w, h, hasImage, hasPurpose)` returns the rectangles for A, B or C. `CountdownLockView` draws from them.
  - If the image can't be fetched (offline), the TV shows layout C with the purpose, or the ring alone, and retries on the next poll. Being offline never unlocks it.

```go
// handlers/tvlockscreen.go: at least one of the two.
if p == "" && ls.Image == "" {
	return fmt.Errorf("a countdown lock needs a purpose or a picture")
}

// handlers/tvlockimage.go: decode whatever came in, re-encode as JPEG.
// Only pixels survive the round trip, so EXIF data (location, camera) is gone.
src, _, err := image.Decode(io.LimitReader(r.Body, 5<<20))
dst := image.NewRGBA(fit(src.Bounds(), 1280))
draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 85})
id := hex.EncodeToString(sha256Sum(buf.Bytes())[:8]) // same picture → same id
```

```js
// static/clipboard-image.js: copied from tools-randoread (05.08), tests and all.
document.addEventListener('paste', e => {
  const box = openCountdownFields();                 // null unless a countdown's fields are open
  const file = box && imageFromClipboard(e.clipboardData);
  if (!file) return;                                 // text → normal paste
  e.preventDefault();
  attachLockImage(box, file);                        // the same path as 📎
});

// Shrink in the browser before uploading: less to send from a phone.
const bmp = await createImageBitmap(file);
const k = Math.min(1, 1280 / Math.max(bmp.width, bmp.height));
canvas.width = bmp.width * k; canvas.height = bmp.height * k;
canvas.getContext('2d').drawImage(bmp, 0, 0, canvas.width, canvas.height);
canvas.toBlob(b => upload(b), 'image/jpeg', 0.85);
```

```kotlin
// core/LockLayout.kt: pure, so the three layouts are unit-tested without a screen.
fun of(w: Float, h: Float, hasImage: Boolean, hasPurpose: Boolean): LockLayout =
    if (!hasImage) centred(w, h)                       // C: today's layout
    else LockLayout(
        image = RectF(0.06f * w, 0.09f * h, 0.52f * w, if (hasPurpose) 0.74f * h else 0.91f * h),
        caption = if (hasPurpose) PointF(0.29f * w, 0.82f * h) else null,
        ringCentre = PointF(0.75f * w, 0.5f * h), ringRadius = 0.33f * h)
```

**Key concept: why the browser *and* the server shrink the image.** The browser shrinks it so a 12 MP phone photo isn't uploaded over mobile data. The server re-encodes it anyway, because it can't trust what it's sent. That fixes the size the TV downloads and strips metadata.

### Commit plan tracker

Branches: `feature/21-lock-image` (onoffapi; this plan is committed on it), `feature/v0.7-lock-image` (tools-tv-screentime).

| # | Repo | TDD | Commit | SHA | Status |
|---|------|-----|--------|-----|--------|
| 122 | onoffapi | 🔴 | test: countdown needs purpose **or** image (neither → 400 on `start`); bad or unknown image id → 400; a block with an image → 400; upload 201 + id, the same picture → the same id, 415/413/400; stored JPEG ≤ 1280 px with no EXIF; GET serves it to the device token (and nothing else new opens to it); the sweep keeps the current and the under-1-hour images | `8ac8c75` | 🔴 ✅ |
| 123 | onoffapi | 🟢 | feat: `Image` on the lock screen, upload/fetch handlers, device door, sweep (`golang.org/x/image` for `draw` and webp) | `1c6ae1a` | 🟢 ✅ |
| 124 | onoffapi | 🔴 | test(js): `imageFromClipboard` (randoread's 7 cases) and `lockScreenProblem(ls)` → "Give the countdown a purpose or a picture." or `null`; `node --test`, new `make test-js` | `65a8315` | 🔴 ✅ |
| 125 | onoffapi | 🟢 | feat(js): `static/clipboard-image.js`, `lockScreenProblem` | `f1b9f41` | 🟢 ✅ |
| 126 | onoffapi | — | feat(ui): paste area, 📎, thumbnail ✕, shrink + upload, red validation, preview A/B, "🖼 picture" labels (Playwright check at 390 px, as in the mock-up) | `511442e` | ✅ |
| 127 | tv-screentime | 🔴 | test: `LockScreen.parse` image-only and both; `Decide` passes the image; `LockLayout` A/B/C rectangles; an image id change means a fetch, the same id doesn't | `78b434f` | 🔴 ✅ |
| 128 | tv-screentime | 🟢 | feat: `LockScreen.image`, `LockLayout`, `LockImageCache` | `be9a3d3` | 🟢 ✅ |
| 129 | tv-screentime | — | feat(ui): fetch with `X-Device-Token`, draw layouts A/B, v0.7.0 | `e26f85c` | ✅ |
| 130 | both | — | deploy onoffapi (back up `tv-state.json`), install v0.7.0 on both TVs, live test (picture + purpose, picture only, purpose only, neither refused, offline fallback), PRs, CI green, merge | `6bcdac6`, `54a1383` | ✅ both TVs on v0.7.0 |

### Log

- **2026-12-23:** asked; audited onoffapi, `tools-tv-screentime` and the randoread paste pattern. Mock-ups made and approved by Jon ("yes good please proceed"), along with decisions 1–3. Planned here.
- **2026-12-23:** commit 122 (`8ac8c75`): 14 tests in `handlers/tvlockimage_test.go`, 12 red. Two already pass for now: an unknown id is refused today only because a purpose is still required, and a default lock already drops extra fields. Stubs only: `tvLockScreen.Image`, and `lockImageStore` with a no-op `sweep`. `newTVTestHandler` now puts pictures in a temp dir.
- **2026-12-23:** commit 123 (`1c6ae1a`): all tests green. What I decided while building it:
  - **`golang.org/x/image` is pinned at v0.45.0.** v0.46 and later need Go 1.26, and the Dockerfile builds on `golang:1.25-alpine`, so I didn't upgrade Go here.
  - **The sweep keeps every TV's current picture**, not only the TV that was just started. A start on the living-room TV mustn't delete the picture the front-room TV is showing. So `sweep(now, keep ...string)` takes a list, and the test's call changed to match.
  - **Whether an id exists is checked in `startTV`**, not in `validate()`. `validate()` only checks the id's shape, which keeps it a pure function.
  - **Uploads are written to a temp file and renamed**, so the TV never fetches half a picture.

```go
// A third device door: only a GET, and only of a 16-hex id.
tvLockImagePath = regexp.MustCompile(`^/machines/[^/]+/tv/lock-images/[0-9a-f]{16}$`)

// Read one byte past the limit: if it arrives, the body is too big (413).
body, _ := io.ReadAll(io.LimitReader(r.Body, lockImageMaxBytes+1))
```
- **2026-12-23:** commits 124–126 (`65a8315` 🔴, `f1b9f41` 🟢, `511442e`).
  - **JS tests:** `static/clipboard-image.js` and its 7 tests are copied from randoread. `static/lock-image.js` adds `lockScreenProblem` and `lockLabel`. `make test` now runs `test-go` and then `test-js` (`node --test`, no npm), and CI runs `make test-js` on Node 22. `test/js/load.js` runs a static script in a `vm` sandbox; randoread's fake DOM isn't needed for pure functions.
  - **UI decisions:** blocks get no Picture box, because blocks refuse pictures. The paste goes to the box being pasted into, or else to the one countdown box on show. With two TV cards open and the paste outside both, nothing happens. On a phone, long-pressing the box offers Paste because the box is `contenteditable`. Typing and dropping into it are blocked, so only a pasted image gets in. The preview draws the picture from a `blob:` URL of the shrunk copy, so it needs no API key.
  - **Checked** in headless Chromium at 390 px against a local container (`podman build`, which also proved the Dockerfile builds with `golang.org/x/image`):
    - With neither a purpose nor a picture: "Give the countdown a purpose or a picture." and 2 red outlines.
    - A paste on the page body: 1180 × 560, 79 KB, an id, and the outlines cleared.
    - Preview A and B are drawn correctly.
    - Start with a picture only: "then ⏳ 🖼 picture, 30 min", with no page errors.

```js
// A pasted image goes to the box being pasted into, else the one on show.
const pic = e.target.closest?.('.tv-picture') || (open.length === 1 ? open[0] : null);
```
- **2026-12-23:** tools-tv-screentime commits 127–129 on `feature/v0.7-lock-image` (`78b434f` 🔴 with 8 of 11 failing; `be9a3d3` 🟢; `e26f85c` v0.7.0, 117 tests green, debug APK built).
  - **`LockLayout` uses its own `Box`/`Spot`**, not `RectF`/`PointF`: android.graphics is only a stub in JVM tests. The A/B tests compare to 0.01 px, because `0.06f * 1920` isn't exactly `115.2f`.
  - **`LockImageCache` moved to 129**, as it's Android IO (`filesDir`, `HttpURLConnection`). The testable part, `LockImages.url`/`needsFetch`, stayed pure in 128.
  - **A picture id from the server is ignored unless it's 16 hex characters**, because it becomes a URL path and a file name.
  - **Until the picture arrives, or if the TV is offline,** the view draws layout C and retries every 10 s.
- **2026-12-23:** commit 130, part 1.
  - **Backed up** `tv-state.json` to `tv-state.json.bak-2026-12-23-f21`, then ran `make deploy`; the deploy is healthy.
  - **Smoke test on doylestonex**, with tokens read from `.env` and not printed:
    - Upload of a 1600×900 PNG → 201, and the GET returns a 1280×720 `image/jpeg`.
    - Fetching with the device token → 200, also through Traefik at the public URL. With no credentials → 401.
    - A device-token POST → 401, and `text/plain` → 415.
    - A start with neither a purpose nor a picture → 400 "…needs a purpose or a picture". An unknown id → 400.
    - `lock-images/` is created in `/home/admin/onoffapi-data`.
  - **No session was started** on a family TV. The TVs aren't reachable over adb (wireless debugging is off), so v0.7.0 isn't installed yet.
  - **v0.6 stays safe meanwhile:** it reads a picture-only countdown as the plain lock, so the TV still locks.
- **2026-12-23:** commit 130, part 2.
  - **Merged:** onoffapi PR #65 (`6bcdac6`, CI green including `make test-js`) and tools-tv-screentime PR #7 (`54a1383`, CI green).
  - **Living-room TV on v0.7.0:** I paired it again over Wi-Fi with Jon's code and ran `make install`, which kept its provisioning.
  - **Live test** (each was a 1 s timer into a 10-minute countdown lock; screenshots in the vault, `26-onoffapi/mockups/21-live-*.png`):
    - **A, picture and purpose:** the picture on the left, the caption under it, the ring and "10 minutes until 14:41" on the right.
    - **Fallback:** I moved the picture aside on the server right after Start, so the TV got a 404. It showed the ring alone, retried, and drew **B** (picture only) 10 s after the file was put back.
    - **C, purpose only:** "Bath time" over the ring, unchanged from Feature 15.
    - **Neither:** refused with 400 (server smoke test, part 1) and by the dashboard.
    - Then I unlocked it: idle, online, and the lock window gone.
  - **Open:** the front-room TV is still on v0.6.0. It wasn't answering (asleep or a new IP). Install with `make install DEVICE=<ip:port>` once it's back on wireless debugging.
  - **Note:** with Android TV Settings open, the screenshot doesn't include the lock: Settings hides other apps' overlays. On the Home screen it shows as normal.
- **2026-12-23:** commit 130, part 3.
  - **Front-room TV paired** again with Jon's code (14:48). Before installing v0.7.0 from `main` (`54a1383`) it was idle; `make install` kept its provisioning.
  - **Live test:** a picture with a purpose drew layout A ("Shoes and bag by the door", "10 minutes until 14:58"). Then I unlocked it: idle, and the lock window gone. Screenshot: `26-onoffapi/mockups/21-live-front-room.png`.
  - **Feature 21 is done** on both family TVs.

## Feature 22 — An animated GIF from Giphy on the countdown lock (planned 2026-12-23)

> In addition to choosing an image, an animated GIF from Giphy.

This builds on Feature 21: the GIF takes the picture's place in layouts A and B, and the ring and minutes stay.

### Environment audit (2026-12-23)

- **Feature 21 today:**
  - Every picture is re-encoded to a still JPEG (`lockImageStore.put`), which would flatten a GIF to one frame.
  - The id is 16 hex characters and the file is `lock-images/<id>.jpg`. `GET …/lock-images/{img}` always serves `image/jpeg`.
- **TV app v0.7.0:**
  - `LockImageCache` decodes with `BitmapFactory`. Given a GIF or animated WebP, that gives the first frame only, so a v0.7 TV would show a still picture rather than fail.
  - Both TVs run Android 14, so `ImageDecoder` and `AnimatedImageDrawable` (API 28+) are available. They play GIF and animated WebP.
- **Pasting can't carry a GIF:** browsers put only a still frame on the clipboard. That's why the GIF is chosen by searching.
- **Giphy API** (read 2026-12-23: developers.giphy.com docs, endpoint and schema pages):
  - **Search:** `GET https://api.giphy.com/v1/gifs/search?api_key&q&limit&rating`. `q` is at most 50 characters, and `rating` is one of `g`, `pg`, `pg-13`, `r`. The docs say: *"GIPHY requires the Search API call be made from the client side."*
  - **By id:** `GET https://api.giphy.com/v1/gifs/<gif_id>?api_key&rating`. A GIF rated above `rating` comes back with empty data.
  - **Renditions** are in `data[].images.<name>`:
    - `original` has `webp`/`webp_size` (and `mp4`), but no `url`.
    - `downsized_medium` has a GIF `url` and `size`.
    - `fixed_width` / `fixed_height` have `url`, `webp` and the sizes, at 200 px.
    - `fixed_width_still` is a still `url`.
  - **Keys:** *"All API Keys start as beta keys, which are rate limited (100 searches/API calls per hour)"*, and limit is at most 50. A production key needs an application, but 100 an hour is plenty for the family.
  - **Attribution:** I couldn't read the brand-guideline page; the summary I had says "Powered By GIPHY" should be shown wherever the API is used. I'll show the label anyway and check the guideline before shipping. Giphy's SDK analytics pingbacks are left out: this isn't their SDK, and nothing is shared or sent on.

### Decisions (Jon, 2026-12-23, plus mine where marked)

1. **Search Giphy in the dashboard:** a search box and a grid of results, tap one (Jon).
2. **Rating `g` only**, in search and when the server resolves the id (mine): the TVs are the children's.
3. **The search runs in the browser**, as Giphy requires (mine).
   - The key is in doylestonex's `.env` as `GIPHY_API_KEY`, and the dashboard fetches it from `GET /giphy/key` behind the API key. Giphy keys are client keys, so the browser seeing it is expected.
   - The dashboard only fetches it when the Giphy panel is first opened.
   - With no key set: 404, and the dashboard hides the 🔍 GIPHY button.
4. **The server fetches the GIF itself**, by Giphy id (mine).
   - The browser sends `{"giphy":"<id>"}`, not a URL. The server asks Giphy for that id (rating `g`) and downloads from the rendition URL Giphy returns. It refuses any host that isn't `*.giphy.com` (no SSRF).
   - It takes the **first rendition under 5 MB, in this order**:
     1. `original.webp`: full size and the smallest file.
     2. `downsized_medium.url`: a GIF of at most 5 MB.
     3. `fixed_height.webp`: 200 px, so a small last resort.
5. **Stored as received, not re-encoded** (mine).
   - Re-encoding an animated GIF means compositing each frame with its disposal method; that's a lot of code for no privacy gain. Giphy's files are public and carry no location data.
   - The server still checks the magic bytes (`GIF8`, or `RIFF…WEBP`), that it decodes (`gif.DecodeConfig`, or WebP's `VP8X` header), the size, and that it's at most 2000 px on the long side.
   - Same id scheme as Feature 21: the first 16 hex characters of the SHA-256. Stored as `lock-images/<id>.gif` or `.webp`, and served with the matching `Content-Type`.
6. **The TV plays it on a loop:** `ImageDecoder` → `AnimatedImageDrawable.start()`, fitted into layout A/B's picture box (mine). Stills keep working the same way: `ImageDecoder` decodes JPEG too. Offline or missing, it falls back as in Feature 21. Audio cues are unchanged.
7. **One-off countdowns only, as Feature 21:** blocks still refuse a picture.

### Shape

- **Server:**
  - `GET /giphy/key` (API key only, not the device token) → `200 {"key":"…"}` or 404.
  - `POST /machines/{id}/tv/lock-images` also accepts `Content-Type: application/json` with `{"giphy":"<id>"}`:
    - The Giphy id must match `^[A-Za-z0-9]{1,40}$`.
    - Replies `201 {"image":"<16-hex>","animated":true}`.
    - Giphy unreachable → 502. Not found, or above rating `g` → 404. No rendition under 5 MB → 422. No key → 503.
  - `lockImageStore` learns several extensions. `has`, `path`, the GET and the sweep all find `<id>.*`.
  - A `giphyClient` with an injectable base URL, as `httpHAClient` has, so tests use an `httptest` server and never call Giphy.
- **Dashboard:**
  - **Button:** in the Picture box, beside 📎, a **🔍 GIPHY** button opens a panel.
  - **Panel:** a search field (Enter or 🔍 searches, so there's no call per keystroke), a 3-column grid of `fixed_width` WebP previews (24 results, `rating=g`, `lang=en`), "Powered by GIPHY", and ✕.
  - **Choosing one:** a tap sends `{"giphy": id}`. The thumbnail then shows the animated preview with "GIF · from Giphy" and ✕.
  - **Validation and preview:** red validation as in Feature 21. The preview (A/B) shows the GIF animating in the SVG's `<image>`.
  - **Labels:** "⏳ 🎞 Shoes on" / "⏳ 🎞 GIF" when the image is animated (`lock_screen.animated`, set by the server from the stored type).
- **Lock screen JSON:** the dashboard still sends only `image`. In state replies the server adds `"animated": true` for a GIF or WebP, read from the file it stored.
- **TV app v0.8.0:**
  - `LockImageCache.load` returns a `Drawable` from `ImageDecoder` (`setTargetSize` to fit the box).
  - `CountdownLockView` draws it in `LockLayout.image` and calls `start()` when it's an `AnimatedImageDrawable`. The drawable's `Callback` redraws the view frame by frame; `show()` limits only the redraws for the text.
  - `stop()` and release when the lock goes.

```go
// handlers/giphy.go: Giphy said where the file is, but only Giphy's own hosts are fetched.
u, err := url.Parse(rendition)
if err != nil || u.Scheme != "https" || !(u.Host == "giphy.com" || strings.HasSuffix(u.Host, ".giphy.com")) {
	return nil, errNotGiphy
}

// Stored as received: just check it really is an animation we can play.
switch {
case bytes.HasPrefix(b, []byte("GIF8")):
	cfg, err := gif.DecodeConfig(bytes.NewReader(b)) // → ext "gif"
case len(b) > 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
	// → ext "webp"; the VP8X chunk's flags say whether it's animated
}
```

```js
// Search from the browser, as Giphy requires; rating g, 24 at a time, only on Enter.
const r = await fetch(`https://api.giphy.com/v1/gifs/search?api_key=${key}&q=${encodeURIComponent(q)}&limit=24&rating=g&lang=en`);
const tiles = (await r.json()).data.map(g => ({ id: g.id, src: g.images.fixed_width.webp, alt: g.title }));
```

```kotlin
// LockImageCache: ImageDecoder plays GIF and animated WebP (API 28+), and decodes JPEG as before.
val d = ImageDecoder.decodeDrawable(ImageDecoder.createSource(file)) { dec, info, _ ->
    dec.setTargetSize(fitW(info.size, maxW, maxH), fitH(info.size, maxW, maxH))
}
(d as? AnimatedImageDrawable)?.apply { repeatCount = AnimatedImageDrawable.REPEAT_INFINITE; start() }
```

**Key concept: why the server fetches the GIF rather than the browser uploading it.** The browser could download the GIF and upload it, as with a picture. But a phone would then download several MB and upload them again. Sending just the id means the server fetches it once, over doylestonex's wired connection. Sending an *id*, not a URL, is what stops the endpoint being used to make the server fetch any address it's given.

### Commit plan tracker

Branches: `feature/22-giphy-lock-gif` (onoffapi; this plan is committed on it), `feature/v0.8-animated-lock` (tools-tv-screentime).

**Step 0 (Jon):** create a Giphy app at developers.giphy.com (API, not SDK) and put its key on doylestonex with `make set-remote-env NAME=GIPHY_API_KEY VALUE=…`, in your own terminal; don't paste it here.

| # | Repo | TDD | Commit | SHA | Status |
|---|------|-----|--------|-----|--------|
| 131 | onoffapi | 🔴 | test: `GET /giphy/key` (200 with the key, 404 without, closed to the device token); import `{"giphy":id}` against a fake Giphy: picks `original.webp` ≤ 5 MB, else `downsized_medium`, else `fixed_height.webp`, else 422; rating `g` sent; a bad id → 400; a non-giphy host in the reply → refused; not GIF/WebP → 400; same GIF → same id; GET serves `image/gif`/`image/webp`; state says `animated`; the sweep removes `.gif`/`.webp` too | `ae88335` | 🔴 ✅ |
| 132 | onoffapi | 🟢 | feat: `giphyClient`, the JSON import, multi-extension store, `animated` | `92aea36` | 🟢 ✅ |
| 133 | onoffapi | 🔴 | test(js): `giphyTiles(json)` (id, WebP preview, title; skips any without `fixed_width.webp`), `lockLabel` with 🎞 | `3662888` | 🔴 ✅ |
| 134 | onoffapi | 🟢 | feat(js): `static/giphy.js` | `42d02cb` | 🟢 ✅ |
| 135 | onoffapi | — | feat(ui): 🔍 GIPHY panel, grid, "Powered by GIPHY", choose → thumbnail, preview A/B animated (Playwright at 390 px with Giphy stubbed by `page.route`) | `e23911e` | ✅ |
| 136 | tv-screentime | 🔴 | test: `fitSize` (the decode target that fits the box, never upscaled) | `9c3cd07` | 🔴 ✅ |
| 137 | tv-screentime | 🟢 | feat: `fitSize` | `82e635e` | 🟢 ✅ |
| 138 | tv-screentime | — | feat(ui): `ImageDecoder` drawable, `AnimatedImageDrawable` looping in A/B, released on unlock; v0.8.0 | `e456d4e` | ✅ |
| 139 | both | — | deploy onoffapi (back up `tv-state.json`), install v0.8.0 on both TVs, live test (GIF + purpose, GIF only, still picture unchanged, offline fallback), PRs, CI green, merge | `1e79959` (fix) | ✅ both TVs on v0.8.0, live-tested |

### Risks

- **Battery and CPU:** not an issue on mains TVs, but a 60-minute looping GIF keeps the GPU busy. `original.webp` is usually smaller than the GIF.
- **Giphy content:** rating `g` is Giphy's judgement. A parent picks every GIF anyway.
- **Giphy key is visible in the browser:** expected for a client key. The worst case is someone using up our 100 calls an hour.

### Log

- **2026-12-23:** asked; Jon chose search in the dashboard. Read Giphy's endpoint and schema docs; audited Feature 21's store and the TV's decoder. Planned here.
- **2026-12-23:** commit 131 (`ae88335`): 8 tests in `handlers/giphy_test.go`, all red.
  - **The fake Giphy is an `http.RoundTripper`.** Every request goes through it, so the tests use the real `https://api.giphy.com` and `media*.giphy.com` URLs and nothing leaves the machine. `asked` records every URL, so a refused host can be shown never to have been requested.
  - **Changed from the plan:** a file from Giphy that isn't a GIF or WebP is **502**, not 400. The fault is upstream, not in the request. A host that isn't Giphy's, plain `http`, or a lookalike such as `media1.giphy.com.evil.example` are 502 too.
  - **The test WebP is only an animated WebP's header** (RIFF, WEBP, a VP8X chunk with the animation flag, then ANIM). The server checks only that, since it stores the file without decoding it.

```go
// Every request the client makes comes here: Giphy's real hostnames, no network.
func (f *fakeGiphy) RoundTrip(r *http.Request) (*http.Response, error) {
	f.asked = append(f.asked, r.URL.String())
	…
}
```
- **2026-12-23:** Jon made a Giphy **API** key (not SDK: this feature uses none of the SDK's UI components) and set `GIPHY_API_KEY` on doylestonex himself. I checked it with one search from doylestonex without printing it: 200. The reply matched the plan: `original.webp` 189 KB, `downsized_medium` a GIF, `fixed_height.webp` at 200 px. `original` also has a GIF `url`, which isn't needed.
- **2026-12-23:** commit 132 (`92aea36`): all tests green.
  - **Redirects:** Go's `http.Client` follows them **before** the code sees the response, so checking `res.Request.URL` afterwards would be too late: the redirected address would already have been requested. `CheckRedirect: giphyRedirect` refuses a redirect off Giphy before it's followed. A ninth refusal case tests it (a 302 to `169.254.169.254`, never requested).
  - **Store:** `lockImageStore.write(b, ext)` is shared by the JPEG path and the Giphy path. `find(id)` returns the stored file and its extension, and `lockImageExts` maps the extension to the `Content-Type` it's served with.
  - **`.env.example`** gains `GIPHY_API_KEY`.

```go
// Refuse before following, not after: by then the request has been made.
CheckRedirect: func(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 || !giphyHost(req.URL) { return errGiphyUpstream }
	return nil
},
```
- **2026-12-23:** commits 133–135 (`3662888` 🔴, `42d02cb` 🟢, `e23911e`).
  - **JS tests:** `giphyTiles` also skips previews that aren't on Giphy's https hosts, and ids that aren't letters and digits. `giphySearchURL` cuts the search words to Giphy's 50 characters.
  - **Two fixes to the test harness:**
    - The `vm` sandbox has no `URL` or `URLSearchParams`, so `load.js` now passes them in.
    - Arrays made inside the sandbox have the sandbox's own `Array.prototype`, so `deepStrictEqual` rejected equal ones. `plain()` copies them out first.
  - **A bug the browser check caught:** the new `/giphy` guard in `RequireAuth` also caught the static `/giphy.js`, so the script got 401 and never loaded. The guard is now `/giphy/`, with a test that `/giphy.js` stays open.
  - **The key is fetched once, as the machine list loads,** not when the panel first opens as planned: the 🔍 GIPHY button can only be hidden if the dashboard already knows there's no key.
  - **Checked** in headless Chromium at 390 px against a local container (`GIPHY_API_KEY=dummy-key`). Giphy and the import POST were stubbed, and a real 8-frame GIF was placed in `lock-images/`:
    - The 🔍 GIPHY button shows, and a search for "shoes" gives 6 tiles with "Powered by GIPHY".
    - Choosing one sends `{"giphy":"abc0"}`, closes the panel, and the thumbnail reads "GIF · from GIPHY".
    - Start with no purpose gives "then ⏳ 🎞 GIF, 30 min". The search asked `rating=g&limit=24`, and there were no page errors.
  - **Preview:** Playwright's page-level stub didn't reach the preview's new tab, so I checked the SVG preview separately with a real public Giphy URL. It draws the GIF in layout B's box.
  - **The one 500 in the console** is `doylestone440/volume` on a local server with no SSH, and is unrelated.
- **2026-12-23:** tools-tv-screentime commits 136–138 on `feature/v0.8-animated-lock` (`9c3cd07` 🔴, `82e635e` 🟢, `e456d4e` v0.8.0, 121 tests green).
  - **`fitSize`** fits the decode size to the box, never enlarges, and is at least 1 × 1.
  - **Decoding:** `LockImageCache` uses `ImageDecoder`, so a GIF or animated WebP becomes an `AnimatedImageDrawable` set to loop for ever. The cached file is named by its id alone.
  - **Drawing:** `CountdownLockView` draws a `Drawable` and uses `verifyDrawable` so the animation's callback redraws the view frame by frame. `onDetachedFromWindow` stops the animation.
- **2026-12-23:** commit 139, part 1.
  - **Deployed** onoffapi from `feature/22-giphy-lock-gif`, after backing up `tv-state.json` to `tv-state.json.bak-2026-12-23-f22`.
  - **The live test found two bugs:**
    - The runtime image lacked `ca-certificates`, because `--no-install-recommends` skips curl's recommends. Giphy failed TLS.
    - The 502 reply passed on Go's `*url.Error` text, which includes the lookup URL and its `api_key`. **The key was printed in the session's tool output**, so Jon should rotate it.
  - **Fixed** in `1e79959`: `withoutURL()`, a generic 502 message with the detail logged without the URL, and `ca-certificates` in the Dockerfile. A new test, `TestGiphy_AnErrorNeverRepeatsTheKey`, failed before the fix and passes after it. Redeployed.
  - **Live, on doylestonex:**
    - `GET /giphy/key` → 200 with the API key; 401 with none or with a TV token. `/giphy.js` → 200.
    - A real search ("putting on shoes", rating g) and a real import → 201, `animated:true`. The TV fetches it as `image/webp`, 203 KB.
    - An unknown id → 404. No `api_key` appears in the container log.
  - **v0.8.0 is installed on both TVs.** Both were idle before.
  - **Living room, GIF with a purpose:** layout A, with "Shoes on, please", "10 minutes until 15:52", and the GIF **animating** (two captures 0.6 s apart differ). Screenshots: `26-onoffapi/mockups/22-live-gif-A1.png`, `-A2.png`. The TV was asleep at first, so I woke it for the test, then unlocked it and put it back to sleep.
  - **Still to do:**
    - Live test: a GIF only (layout B), a still picture unchanged, the offline fallback with a new GIF id (a cached id is never refetched), and a front-room check.
    - Push both branches, open PRs, wait for CI, merge, back to `main`.
    - Check Giphy's brand guidelines for the "Powered by GIPHY" wording.
- **2026-12-23:** commit 139, part 2: the rest of the live test passed.
  - **Front room, a GIF only, with the offline fallback:** I imported a new GIF ("tying shoelaces"), started the lock, and moved its file aside on the server. The TV got a 404, showed the ring alone, and retried. Once I put the file back, it drew layout **B** 22 s later, with the GIF animating (two captures 0.6 s apart differ).
  - **Living room, a still picture with a purpose:** the Feature 21 JPEG still shows in layout A. The state carries no `animated` flag.
  - **Afterwards:** both TVs were unlocked, idle and put back to sleep.
  - **Screenshots:** `22-live-fallback.png`, `22-live-gif-B-front-room.png`, `22-live-still.png`.

## Feature 23 — When the countdown ends: stay locked or unlock the TV (planned 2026-12-23)

**Ask (Jon, 2026-12-23):** add a step 3b. When the lock is a countdown, what happens when it ends: 1) nothing (stay locked), 2) the TV is unlocked. 1 is the default.

**Audit (2026-12-23):**
- **Server:** `tvStore.settle` turns `counting` into `locked` lazily, at `EndsAt`, and sets `LockedAt`. Nothing ever turns `locked` back into `idle`, apart from `/tv/unlock` and the code unlock. A countdown lock at zero stays locked: that is option 1, today's behaviour.
- **TV app:** `Decide.lockFor` gives `CountdownLock(left = 0)` after the end, and `CountdownRun` goes quiet ("late"). Offline it does the same.
- **Blocks:** each block carries its own lock screen, and its end is the block's end. A block has no "when the countdown ends" choice.

**Decisions:**
1. **The field:** `lock_screen.then` is `"lock"` (the default, and omitted when sent) or `"unlock"`. Anything else gets a 400.
2. **Sessions only:** step ③b appears only in the timer's step ③, not in a block's. `then:"unlock"` on a block gets a 400, because a block's lock lasts until the block ends.
3. **Where it happens:** `settle` also turns `locked` into `idle` once `LockedAt + minutes` has passed with `then:"unlock"`, and the session log closes at that time. The server decides, so an online TV on v0.8 unlocks at its next poll with no app update.
4. **TV app v0.9:** it reads `then`, and `Decide.lockFor` gives `Hidden` at zero. That way it unlocks on time offline too, and on the second rather than at the next poll.
5. **Dashboard:** a ③b segmented control, "🔒 Stay locked" (checked) or "🔓 Unlock the TV", with a hint below it. The label while counting ends with ", then 🔓". While the lock counts down, it reads "· ⏳ 4 min to go, then 🔓".
6. **Kindle:** unchanged.

**Mockup:** `26-onoffapi/mockups/23-step-3b.png`.

**Tracker:**

| # | repo | TDD | commit | SHA | status |
|---|---|---|---|---|---|
| 140 | onoffapi | 🔴 | test: `then` validation (`unlock` ok on a session; unknown → 400; `unlock` on a block → 400; `lock` is normalised away) | `a435484` | 🔴 ✅ |
| 141 | onoffapi | 🟢 | feat: `tvLockScreen.Then` + validate + normal | `1419723` | 🟢 ✅ |
| 142 | onoffapi | 🔴 | test: `settle` unlocks at `LockedAt + minutes` with `then:"unlock"`, stays locked without it; the session log closes at that time | `6e85c0e` | 🔴 ✅ |
| 143 | onoffapi | 🟢 | feat: the locked → idle transition in `settle`, and the log | `5514bf9` | 🟢 ✅ (no log change needed) |
| 144 | onoffapi | 🔴 | test (JS): `thenLabel(ls)` → `", then 🔓"` or `""`; `lockScreenProblem` unchanged | `db9b788` | 🔴 ✅ |
| 145 | onoffapi | 🟢 | feat(ui): `thenLabel` + the ③b control (session only) + `tvLockFromEl` reads it + labels | `363206a` | 🟢 ✅ |
| 146 | tv-screentime | 🔴 | test: `LockScreen.parse` reads `then`; `Decide` is `Hidden` at zero with unlock, `CountdownLock(0)` without | `727d731` | 🔴 ✅ |
| 147 | tv-screentime | 🟢 | feat: v0.9.0 | `ef83f0b` | 🟢 ✅ |
| 148 | both | — | deploy (back up `tv-state.json`), install v0.9.0 on both TVs, live test (10 min + unlock → idle at zero, online and on v0.8; stay locked unchanged), PRs, CI, merge | (live) | ✅ both TVs unlocked at zero |

**Snippets (key concepts):**

141: the zero value is the default, so old states and old dashboards mean "stay locked".
```go
Then string `json:"then,omitempty"` // "" or "lock": stay locked at zero; "unlock": the TV unlocks
...
case "", "lock", "unlock": // ok
default: return fmt.Errorf("then %q is not lock or unlock", ls.Then)
```

143: the same lazy transition as counting → locked, one step further.
```go
if st.State == "locked" && st.LockScreen != nil && st.LockScreen.Then == "unlock" && st.LockedAt != nil {
    if end := st.LockedAt.Add(time.Duration(st.LockScreen.Minutes) * time.Minute); !now.Before(end) {
        st.State, st.LockScreen, st.LockedAt = "idle", nil, nil
        ended = &end // the handler closes the session log at `end`
    }
}
```

147: offline, the TV doesn't wait for the server.
```kotlin
if (left == 0 && ls.unlockAtEnd) return Screen.Hidden
```

**Risks:**
- A v0.8 TV that is offline stays locked at zero until it is back online. That's acceptable: it's the safe way to fail.
- `settle` runs on reads. If nobody reads the state, the change happens at the TV's next poll (about 10 s), which is fine.

**Log:**
- **2026-12-23:** planned. Mockup made. Waiting on Jon.
- **2026-12-23:** Jon said go. 140 🔴: `TestLockScreenThen_*`, 3 tests, all failing on the stub field (unknown values accepted, `lock` kept, a block allowed to unlock).
- **2026-12-23:** Jon said "continue until slice deployment".
  - **141 🟢:** `validate` accepts `then` only as "", "lock" or "unlock". `normal` stores "lock" as "". A block with "unlock" gets a 400 ("stays locked until it ends").
  - **142 🔴:** `TestThen_*`. Two tests fail: unlocking at zero, and unlocking when the first read comes 3 h later. Two guard today's behaviour and pass already: staying locked, and LOCK NOW.
  - **143 🟢:** `settle` goes on from locked to idle.
    - **Decision 3 corrected:** the session log needs nothing. Its entry resolves as "completed" when the *screen time* ends, which is before the countdown lock, so the lock's end isn't screen time.
    - **Not done:** `Rev` doesn't bump, the same as counting → locked.
  - **144 🔴:** `test/js/then.test.js`, 4 tests. 3 fail on the stub.
  - **145 🟢:**
    - **What's built:** `thenLabel`, `tvThenFields` (timer only), `tvLockFromEl` sends `then:"unlock"` only when chosen, and `tvThen` and `tvShowing` show ", then 🔓".
    - **Local container + Playwright (390 px):**
      - ③b is hidden until ⏳ Countdown is chosen, and the hint follows the choice.
      - Start sent `"then":"unlock"`, and the state stored it.
      - The label reads "screen time remaining · then ⏳ Shoes on, please, 30 min, then 🔓".
      - There's no ③b on blocks, and Cancel resets it to Stay locked.
      - No page errors.
    - **Screenshot:** `mockups/23-step-3b-built.png`.
  - **146 🔴:** `CountdownThenTest`, 7 tests on branch `feature/v0.9-countdown-then`. Three fail on the stub: reading `then`, unlocking at zero online, and unlocking at zero offline after the screen time ran out. The guards pass: staying locked by default, and a block never unlocking early.
  - **147 🟢:** `LockScreen.unlockAtEnd` is read from `then == "unlock"`. `Decide.lockFor(…, canUnlock)` gives `Hidden` at zero; the offline block path passes `canUnlock = false`. v0.9.0 (versionCode 10), README. 128 tests pass.
  - **148, part 1:**
    - **Deployed,** after backing up `tv-state.json` to `.bak-2026-12-23-f23`.
    - **Refusals live:** `then:"explode"` → 400. A block with `then:"unlock"` → 400 ("a scheduled block stays locked until it ends…"), and nothing was created.
    - **Installed v0.9.0 on the front room.** The living room stays on v0.8.0, to show that an old app follows the server.
    - **Both started at 16:04:43** with a 1 s timer, a 10 min countdown and `then:"unlock"`. Both TVs show the countdown until 16:14.
    - **Zero at 16:14:43:**
      - At 16:14:40, both TVs still had their lock windows.
      - At 16:14:46, neither did: the front room on **v0.9** unlocked by itself, and the living room on **v0.8** unlocked at its next poll.
      - At 16:14:47, the server said `idle` for both.
      - Screenshot of the start: `mockups/23-live-start.png`.
    - **Afterwards:** v0.9.0 installed on the living room too, and both TVs put back to sleep.
    - **"Stay locked" was not re-run live.** It is today's behaviour, unchanged, and guarded by `TestThen_StaysLockedByDefault`, `TestThen_LockNowStaysLocked` and the app's `withoutItZeroStaysLocked`.

## Feature 24 — A live "What the TV will show" preview (planned 2026-12-23)

**Ask (Jon, 2026-12-23):** "what the TV will show should also show the countdown timer … along with the gif". The preview already draws the ring next to a picture or GIF (`mockups/24-preview-today.png`), but it's a still image. Jon chose **make it live**.

**Decisions:**
1. **The preview window counts down for real**, from the chosen minutes, and the GIF plays (the browser animates it).
   - The ring drains clockwise, as on the TV (`Ring.sweep`).
   - The number is whole minutes, rounded up; "minute" at 1 (`shownMinutes`).
   - "until hh:mm" is fixed at the time the preview opened.
2. **At zero, it shows Feature 23's choice:** the ring at zero (stay locked), or "🔓 The TV unlocks" (mockup `24-preview-end-unlock.png`).
3. **A ⏩ fast-forward button (proposed, not asked for):** without it you would have to watch 10–60 minutes to see the end. Drop it if you'd rather not have it.
4. **A pure `previewFrame(secsLeft, minutes)` in `lock-image.js`,** tested with node: `{number, unit, sweep}`. It mirrors the app's `Ring.sweep` and `shownMinutes`.

**Tracker:**

| # | repo | TDD | commit | SHA | status |
|---|---|---|---|---|---|
| 149 | onoffapi | 🔴 | test (JS): `previewFrame` (full at the start, `1 minute` at 0:59, `0` and sweep 0 at the end, never negative) | `7ec0963` | 🔴 ✅ |
| 150 | onoffapi | 🟢 | feat: `previewFrame` | `89ada54` | 🟢 ✅ |
| 151 | onoffapi | — | feat(ui): the preview window ticks each second; the end frame follows `then`; ⏩ | `1bf0b10` | ✅ |
| 152 | onoffapi | — | deploy, check in Playwright (and on the phone), PR, CI, merge | (deploy) | ✅ deployed; served files checked |

```js
function previewFrame(secsLeft, minutes) {
  var s = Math.max(0, secsLeft), m = Math.ceil(s / 60);
  return { number: String(m), unit: m === 1 ? "minute" : "minutes", sweep: Math.min(1, s / (minutes * 60)) };
}
```

**Log:**
- **2026-12-23:** planned after Feature 23 (the end frame needs `then`). Waiting on Jon.
- **2026-12-23:** Jon said go, with ⏩ kept. Branch `feature/24-live-preview`. 149 🔴: `test/js/preview.test.js`, 4 tests, all failing on the stub.
- **2026-12-23:**
  - **150 🟢:** `previewFrame` in `lock-image.js`. 29 JS tests pass.
  - **151:**
    - **How it works:** `tvLockSVG` tags the ring (`.pv-arc`, `data-c` holds its circumference), the number, the unit and "until". It also has a hidden `.pv-end` ("🔓 The TV unlocks"). `tvPreviewRun` updates them from the dashboard tab every 250 ms. So nothing is injected into the new window, and it stops when the window closes.
    - **⏩:** toggles 30× speed, so 10 min takes 20 s.
    - **At zero:** with "unlock", the ending shows. With "stay locked", it shows 0 minutes.
    - **Fix found in the check:** the ring is hidden when empty. A round line cap on a zero-length dash still drew a dot.
    - **Local container + Playwright:** at +2.6 s, "10 minutes" with the ring at 0.996. With ⏩, at +10 s, "5 minutes" with the ring at 0.495. At the end, the unlock ending, or 0 with the ring hidden, and the ⏩ button removed. No page errors.
    - **Screenshots:** `24-live-mid.png`, `24-live-end-unlock.png`, `24-live-end-locked.png`.
  - **152:** deployed. The live server serves `tvPreviewRun` and `previewFrame`. The TVs are unaffected: this change is dashboard-only.
