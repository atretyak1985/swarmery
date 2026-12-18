# Step 01 — `internal/toolproc`: daemon-managed serena processes

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/tool-dashboards` · **Depends on:** — · **Estimate:** 2 h

## Objective

A tested Go package that starts/stops one serena process per project, tracks state (`stopped|starting|running|failed`), captures the dashboard URL from stdout, keeps a bounded log tail, and kills all children on daemon shutdown. The serena binary is injectable so tests use a stub script.

## Design

**Files:**
- Create: `tools/swarmery/internal/toolproc/toolproc.go`
- Create: `tools/swarmery/internal/toolproc/toolproc_test.go`

Public surface (exact):

```go
package toolproc

type State string

const (
	StateStopped  State = "stopped"
	StateStarting State = "starting"
	StateRunning  State = "running"
	StateFailed   State = "failed"
)

type Status struct {
	State        State
	DashboardURL string // e.g. "http://127.0.0.1:24282/dashboard/index.html"; "" until parsed
	StartedAt    time.Time
	LogTail      []string // last ≤40 stdout+stderr lines
	Err          string   // set when State==StateFailed
}

type Config struct {
	// Command builds the argv to launch serena for a project dir. Injectable
	// for tests. Production default (DefaultCommand) returns:
	//   serena start-mcp-server --project <dir> --transport sse
	//     --host 127.0.0.1 --port <freePort> --enable-web-dashboard true
	//     --open-web-dashboard false
	Command func(projectDir string, mcpPort int) (bin string, args []string)
}

type Manager struct { /* mutex, map[projectID]*proc */ }

func NewManager(cfg Config) *Manager
func (m *Manager) Start(projectID int64, projectDir string) error // ErrAlreadyRunning if starting/running
func (m *Manager) Stop(projectID int64) error                     // SIGTERM the group; ErrNotRunning if absent
func (m *Manager) Status(projectID int64) Status                  // zero-value => StateStopped
func (m *Manager) StopAll()                                       // daemon shutdown hook
```

Behavior contract:
- `Start`: pick a free MCP port via `net.Listen("tcp", "127.0.0.1:0")` (close it, reuse the port), launch with `exec.Command`, `SysProcAttr{Setpgid: true}`, merge stdout+stderr through a scanner goroutine that (a) appends to the ring-buffer log tail, (b) regex-scans each line for `https?://[0-9.]+:[0-9]+[^\s]*` on lines containing `dashboard` (case-insensitive) → first match sets `DashboardURL` and flips `starting→running`.
- Fallback: if no URL parsed within 20s but the process is alive, probe `http://127.0.0.1:%d/dashboard/index.html` for ports 24282..24290 (1s timeout each); first HTTP 200 wins. Still nothing → stay `starting` (UI shows log tail).
- Process exit while starting/running → `StateFailed` with `Err` = exit error + last log line; a later `Start` is allowed (map entry replaced).
- `Stop`: `syscall.Kill(-pgid, syscall.SIGTERM)`, wait up to 5s, then SIGKILL the group; state → `stopped`.
- `StopAll`: Stop every entry (used from the serve shutdown path in step 02).
- All timing knobs (`urlWait`, `killWait`, probe list) are unexported vars so tests shrink them.

Tests (stub script, no real serena):
1. `TestStartParsesDashboardURL` — stub prints `Serena web dashboard started at http://127.0.0.1:PORT/dashboard/index.html` (PORT = a real httptest server so probe-free), then sleeps; expect `running` + URL within timeout.
2. `TestStartFallbackProbe` — stub prints nothing and sleeps; override probe list to a live `httptest.Server` URL port; expect `running` via probe.
3. `TestProcessExitBecomesFailed` — stub exits 1 immediately with a stderr line; expect `failed`, `Err` non-empty, log tail contains the line.
4. `TestStopTerminatesGroup` — stub sleeps; `Stop` → state `stopped`, process gone (`syscall.Kill(pid, 0)` fails) within 5s.
5. `TestDoubleStartRejected` — second `Start` while running → `ErrAlreadyRunning`.
6. `TestStopAll` — two projects running → both gone.

Stub pattern: write a bash script into `t.TempDir()`, `chmod 0755`, `Config.Command` returns it. Match the codebase test style (plain `testing`, no testify).

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery, branch feat/tool-dashboards (create from fresh main:
git checkout main && git pull --ff-only && git checkout -b feat/tool-dashboards).
Work only inside tools/swarmery.

Read first:
- tools/swarmery/internal/marketplace/marketplace.go (package doc style)
- tools/swarmery/internal/api/prockill_test.go (existing process-kill test idioms, if present)

Tasks (TDD):
1. Write tools/swarmery/internal/toolproc/toolproc_test.go with the 6 tests from
   step-01-toolproc.md (shrink unexported timing knobs in tests). Run:
     cd tools/swarmery && go test ./internal/toolproc/ — expect FAIL (undefined).
2. Implement toolproc.go per the exact public surface + behavior contract.
3. go test ./internal/toolproc/ -race — expect PASS (scanner goroutine + mutex under race detector).
4. make test — all green.
5. Commit: git add tools/swarmery/internal/toolproc && git commit -m "feat(swarmery): toolproc manager for daemon-owned serena processes"

Report: status, test output tail (-race), files, commit hash, any deviation from the surface.
```

## Acceptance criteria

- [ ] All 6 tests pass under `-race`; `make test` green.
- [ ] Public surface exactly as specified (step 02 codes against it).
- [ ] No orphan processes after test run (`pgrep -f <stub>` clean).
- [ ] Stub-injectable command; no hard dependency on a real serena binary anywhere in tests.
