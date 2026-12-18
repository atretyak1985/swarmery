# Step 02 — `GET /api/tools` + fenced serena start/stop + shutdown wiring

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/tool-dashboards` · **Depends on:** step 01 · **Estimate:** 2 h

## Objective

The sidebar-driving read endpoint plus fenced process control, and graceful daemon shutdown that kills toolproc children.

## Frozen API contract

`GET /api/tools` (unfenced, read-only):

```json
{
  "serena": {
    "available": true,
    "projects": [
      {"id": 11, "slug": "-Volumes-Work-swarmery", "name": null,
       "state": "running", "dashboardPath": "/api/projects/11/serena/",
       "startedAt": "2026-07-22T14:00:00Z", "logTail": ["…"], "error": ""}
    ]
  },
  "graphify": {
    "projects": [
      {"id": 11, "slug": "-Volumes-Work-swarmery", "name": null,
       "hasViz": false, "hasGraph": true, "builtAt": "2026-07-22T10:11:12Z",
       "vizPath": "/api/projects/11/graphify/graph.html"}
    ]
  }
}
```

- `serena.projects` = non-archived projects with `lsp-pack` enabled (via `projectscan.ReadPluginState` — packs contains `"lsp-pack"`); `serena.available` = `exec.LookPath("serena")` succeeds.
- `graphify.projects` = non-archived projects with `graphify-pack` enabled; `hasGraph` = `<path>/graphify-out/graph.json` exists; `hasViz` = `graph.html` exists; `builtAt` = graph.json mtime (RFC3339, omitted/null when absent).
- `dashboardPath`/`vizPath` are same-origin paths (proxy/static from step 03), NOT raw localhost URLs.
- `state`/`startedAt`/`logTail`/`error` map 1:1 from `toolproc.Status`; `startedAt` null when zero; `logTail` capped at last 10 lines here.

`POST /api/projects/{id}/serena/start` and `.../serena/stop` (fenced exactly like the plugin toggle: `requireLocalOrigin` at route, 403 empty `onboardCfg.Roots`, 404 unknown project, 403 `resolveUnderRoots`):
- start: 409 `{"error":"serena is already running for this project"}` on `ErrAlreadyRunning`; 409 `{"error":"serena binary not found — install serena first"}` when `LookPath` fails; 200 → `{"state":"starting"}`.
- stop: 409 on `ErrNotRunning`; 200 → `{"state":"stopped"}`.

## Design

**Files:**
- Create: `tools/swarmery/internal/api/tools_dash.go` (name avoids clash with existing `tools.go`)
- Create: `tools/swarmery/internal/api/tools_dash_test.go`
- Modify: `tools/swarmery/internal/api/routes.go`
- Modify: `tools/swarmery/cmd/swarmery/main.go`

Wiring pattern (mirror `AttachOnboard` / `AttachPluginCatalog` in `internal/api`):

```go
// tools_dash.go
var toolMgr *toolproc.Manager

// AttachToolManager wires the daemon-owned tool-process manager; tests attach
// a manager built on a stub command.
func AttachToolManager(m *toolproc.Manager) { toolMgr = m }
```

Handlers guard `toolMgr == nil` → 503 `{"error":"tool manager not attached"}` (mock/serve-less builds).

`main.go` (`cmdServe`): create `toolproc.NewManager(toolproc.Config{Command: toolproc.DefaultCommand})`, `api.AttachToolManager(mgr)`, and add graceful shutdown — `ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)`; on ctx.Done run `mgr.StopAll()` before exit. Read `cmdServe`'s current structure first and integrate minimally (if the http server blocks on `ListenAndServe`, run it in a goroutine and block on `<-ctx.Done()`; preserve existing behavior otherwise).

Routes:

```go
	mux.HandleFunc("GET /api/tools", h.toolsDash)
	mux.HandleFunc("POST /api/projects/{id}/serena/start", requireLocalOrigin(h.serenaStart))
	mux.HandleFunc("POST /api/projects/{id}/serena/stop", requireLocalOrigin(h.serenaStop))
```

Tests (reuse `projectsTestServer` harness + a toolproc.Manager with a stub script; reset via `t.Cleanup(func(){ AttachToolManager(nil) })`):
1. `TestToolsDashLists` — project 1 settings enable lsp-pack + graphify-pack; seed `graphify-out/graph.json` (no html) in its dir → serena project listed (`state:"stopped"`), graphify project `hasGraph:true, hasViz:false`; a project without packs appears in neither list.
2. `TestToolsDashSerenaUnavailable` — manager attached but Command points at a nonexistent binary name for LookPath check… simpler: `available` uses an injectable `var lookPathFn = exec.LookPath`; test overrides to force false and asserts `available:false`.
3. `TestSerenaStartStopLifecycle` — start (stub) → 200 starting; GET /api/tools shows running (poll ≤2s); second start → 409; stop → 200; stop again → 409.
4. `TestSerenaStartFences` — no roots → 403; project outside roots → 403; unknown id → 404.
5. `TestToolsDashNilManager` — AttachToolManager(nil) → GET /api/tools 503.

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery, branch feat/tool-dashboards (step 01 merged on branch).
Work only inside tools/swarmery.

Read first:
- tools/swarmery/internal/toolproc/toolproc.go (the surface you consume)
- tools/swarmery/internal/api/project_plugins.go + _test.go (fence order, ReadPluginState call, harness)
- tools/swarmery/internal/api/routes.go
- tools/swarmery/cmd/swarmery/main.go cmdServe (integrate signal shutdown minimally)

Tasks (TDD): tests from step-02-tools-api.md first (FAIL), then tools_dash.go +
routes + main.go wiring (PASS), then:
  cd tools/swarmery && go test ./internal/api/ -run "TestTools|TestSerena" -race
  make test
Also add toolproc.DefaultCommand to internal/toolproc if step 01 left it out —
it must build the exact argv from the plan README (serena start-mcp-server
--project <dir> --transport sse --host 127.0.0.1 --port <n>
--enable-web-dashboard true --open-web-dashboard false).
Commit: "feat(swarmery): tools dashboard API — sidebar feed + fenced serena start/stop + graceful shutdown"

Report: status, test tails, files, commit hash, how you integrated NotifyContext into cmdServe.
```

## Acceptance criteria

- [ ] Contract fields exactly as frozen (steps 04/05 code against them).
- [ ] Fence order identical to putProjectPlugin; 503 on nil manager; 409s on double start/stop and missing binary.
- [ ] `mgr.StopAll()` runs on SIGTERM/SIGINT (manually verifiable: `go run ./cmd/swarmery serve` + Ctrl-C leaves no stub/serena children).
- [ ] `make test` green under `-race` for the new tests.
