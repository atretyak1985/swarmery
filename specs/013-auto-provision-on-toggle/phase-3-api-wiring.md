# Phase 3 — API: enqueue hook + provision DTO field

**Repo:** `/Volumes/Work/swarmery/tools/swarmery` | **Branch:** `feat/auto-provision-on-toggle` | **Depends on:** Phase 1, 2 | **Estimate:** 0.5 d

**Objective:** After a successful plugin **enable**, enqueue a provision job and run it async (behind the env kill-switch). Expose the latest job on the architecture DTO in `/api/tools` so the UI can render progress.

**Read first:** `internal/api/improve.go` (`spawnImprove`/`improveGo` seam), `internal/api/project_plugins.go` (`putProjectPlugin` — the enable path), `internal/api/tools_dash.go` (`architectureDTO` + the `toolsDash` loop), and how `improveGo` is declared on the Handler (grep `improveGo`).

## Task 1: spawn seam + enqueue helper

**Files:** Create `internal/api/provision.go`; Modify `internal/api/handlers.go` (add `provisionGo func(func())` seam field next to `improveGo`)

- [ ] **Step 1: Write the seam + helper** (mirrors `spawnImprove`):

```go
package api

import (
	"context"
	"log"
	"os"
	"strings"
)

// autoProvisionEnabled gates the whole behavior; SWARMERY_AUTOPROVISION=0/false
// disables it (toggle reverts to settings-only). Default: enabled.
func autoProvisionEnabled() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("SWARMERY_AUTOPROVISION")))
	return v != "0" && v != "false" && v != "off"
}

// spawnProvision runs a provision pipeline async; the provisionGo seam (nil in
// production) lets tests run it inline for determinism.
func (h *Handler) spawnProvision(fn func()) {
	if h.provisionGo != nil {
		h.provisionGo(fn)
		return
	}
	go fn()
}

// enqueueProvision is the post-enable hook: single-flight enqueue + async run.
// Best-effort — provisioning failures never fail the toggle response; they land
// on the provision_jobs row and surface in the dashboard.
func (h *Handler) enqueueProvision(projectID int64, projectPath, pack string) {
	if h.Provision == nil || !autoProvisionEnabled() {
		return
	}
	id, started, err := h.Provision.Enqueue(projectID, pack)
	if err != nil {
		log.Printf("warning: provision enqueue (project %d, %s): %v", projectID, pack, err)
		return
	}
	if !started {
		return // a job is already in flight
	}
	h.spawnProvision(func() {
		if err := h.Provision.Run(context.Background(), id, projectPath, pack); err != nil {
			log.Printf("error: provision run (project %d, %s): %v", projectID, pack, err)
		}
	})
}
```

- [ ] **Step 2:** Add `provisionGo func(func())` to the `Handler` struct next to `improveGo`.
- [ ] **Step 3:** `go build ./...` green. Commit: `feat(swarmery): provision enqueue hook + async seam + kill-switch`

## Task 2: Fire the hook from the toggle

**Files:** Modify `internal/api/project_plugins.go`; Test `internal/api/project_plugins_test.go`

- [ ] **Step 1: Write the failing test.** Set `h.provisionGo` to an inline runner and a stub provision Runner (or a real Service with a stub Runner), toggle `architecture-pack` ON for a temp project under an onboard root, and assert a `provision_jobs` row was created with a terminal status. Also: toggling OFF creates no row; toggling ON with `SWARMERY_AUTOPROVISION=0` creates no row. (Mirror the existing `putProjectPlugin` test harness — onboard roots, temp project settings.json.)
- [ ] **Step 2: Run → fail** (`go test ./internal/api -run TestPutPluginProvision`) — no enqueue yet.
- [ ] **Step 3: Implement.** In `putProjectPlugin`, after the successful `onboard.TogglePlugin` switch (the `writeJSON(... putPluginResponse ...)` success path), and only when `res.Changed && req.Enabled`, call the hook before writing the response:

```go
	if res.Changed && req.Enabled {
		h.enqueueProvision(id, target, name)
	}
	writeJSON(w, putPluginResponse{Name: name, Enabled: req.Enabled, Changed: res.Changed, Backup: res.Backup}, nil)
```

(`target` is the resolved project dir already computed earlier in the handler; `id` the project id.)

- [ ] **Step 4:** `go test ./internal/api -run TestPutPluginProvision` → PASS; full `make test` green. Commit: `feat(swarmery): enqueue provision on plugin enable`

## Task 3: provision field on the architecture DTO

**Files:** Modify `internal/api/tools_dash.go`; Test `internal/api/tools_dash_test.go`

- [ ] **Step 1: Write the failing test.** Extend the architecture feed test: seed a `provision_jobs` row (status `generating`, last_line `running architecture-map`) for a pack-enabled project and assert `/api/tools` architecture DTO carries `provision: {state:"generating", lastLine:"running architecture-map", error:""}`; a project with no job → `provision: null`.
- [ ] **Step 2: Run → fail.**
- [ ] **Step 3: Implement.** Add the DTO type and populate it in the `toolsDash` loop where the architecture DTO is appended (needs `h.Provision`, so populate in the loop, not inside the free `architectureDTO` function):

```go
type provisionDTO struct {
	State    string `json:"state"`
	LastLine string `json:"lastLine"`
	Error    string `json:"error"`
}
```
Add `Provision *provisionDTO \`json:"provision"\`` to `architectureProjectDTO`. In the loop, after `architectureDTO(...)` returns `(d, true)`:

```go
		if h.Provision != nil {
			if j, ok, jerr := h.Provision.Latest(id, architecturePack); jerr == nil && ok {
				d.Provision = &provisionDTO{State: j.Status, LastLine: j.LastLine, Error: j.Error}
			}
		}
```

(`architecturePack` is the existing const `"architecture-pack"` from PR #93 in this file.)

- [ ] **Step 4:** `go test ./internal/api -run TestToolsDashArchitecture` → PASS; `make test` green. Commit: `feat(swarmery): expose latest provision job on architecture feed`

## Acceptance criteria

- [ ] Enabling `architecture-pack` creates + runs a job (inline in tests via `provisionGo`); OFF and `SWARMERY_AUTOPROVISION=0` create no job.
- [ ] Toggle response is unchanged/unblocked by provisioning (best-effort).
- [ ] `/api/tools` architecture DTO carries `provision` (null when no job); regression tests from #93 stay green.
- [ ] `make test` green, coverage floor holds.
