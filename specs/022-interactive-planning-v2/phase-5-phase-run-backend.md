# Phase 5 — Phase-run backend

Status: Done

Repo: `/Volumes/Work/swarmery` · Branch: `feat/interactive-planning-v2`
Depends on: phase 1 (migration 0034 run columns), phase 4 (activation removed)
Estimate: 1–1.5 days
Packages touched: new `tools/swarmery/internal/phaserun`, `internal/api`
(new `phaserun.go` handlers + routes), `cmd/swarmery` (service wiring)

## Objective

Execute a plan phase directly from its phase doc: headless claude in an isolated
worktree, state tracked on `epic_phases` (`run_state`, `run_session_uuid`,
`run_started_at`, `run_error`), no `tasks` row, no board involvement. Progress
(checkbox ticks) keeps flowing through wsingest as the executor edits the docs.

## Design

### 1. New package `internal/phaserun` (service.go, runner reuse)

Model on `internal/planning/service.go` (single-flight map + spawn seam + Notify)
and reuse existing building blocks — do NOT duplicate them:

```go
type Service struct {
	DB     *sql.DB
	Wt     dispatch.WorktreeManager // the interface from internal/dispatch/service.go:29
	Run    Runner                   // same shape as planning.Runner: Start(ctx, RunSpec) (*Run, error)
	UUID   func() string
	now    func() time.Time
	Go     func(func())
	Notify func(taskID int64)       // wired to the api layer's NotifyPlan → plan_updated frame

	mu     sync.Mutex
	active map[int64]run // epic_phases.id → in-flight run
}
```

- `RunSpec{Prompt, SessionUUID, Cwd string}` + a `Runner` copied from
  `internal/planning/runner.go`'s interface (ClaudeRunner with its own timeout
  `phaseRunTimeout = 60 * time.Minute`, model resolution identical to dispatch:
  phase runs use the account default unless `SWARMERY_PHASERUN_MODEL` overrides —
  keep it simple, one env knob, documented in the file header).
- `Service.Start(phaseID int64)`:
  1. Load the phase + its epic:
     `SELECT e.id, e.seq, e.name, e.doc_path, e.depends_on, e.run_state,
      t.project_id, p.path FROM epic_phases e JOIN tasks t ON t.id =
      e.workspace_task_id JOIN projects p ON p.id = t.project_id WHERE e.id=?`
     (adjust to the real schema — verify how epics.go:187 joins projects).
  2. Gates (sentinel errors → api 409s): `ErrRunning` (map or run_state='running');
     `ErrDepsUnmet` — every dep seq (JSON `depends_on`) must have a sibling row
     with `run_state='done'` OR `checkboxes_done==checkboxes_total>0` OR a legacy
     `activated_board_task_id` whose board task is done/archived; `ErrNoDoc`
     (doc_path unreadable); `ErrNoPath` (project path empty).
  3. Read the phase doc; build the prompt (§2). Acquire worktree:
     `s.Wt.Acquire(projectPath, projectSlug, "phase-"+strconv.FormatInt(phaseID,10))`
     — same call shape as dispatch's admit (`internal/dispatch/service.go:432`).
  4. UPDATE epic_phases SET run_state='running', run_session_uuid=uuid,
     run_started_at=now, run_error=NULL; Notify; spawn goroutine.
  5. Goroutine: `Run.Start` in the worktree dir → on exit: exit 0 ⇒
     `run_state='done'`; non-zero/timeout/cancel ⇒ `run_state='failed'`,
     `run_error=<stderr tail or "timeout"/"cancelled">`. Then
     `s.Wt.Remove(projectPath, acquired, /*keepBranch*/ true)` (keep the branch so
     the work survives; mirror how dispatch removes on done —
     `service.go:742-781`), release slot, Notify.
- `Service.Cancel(phaseID)` — context cancel; the goroutine's exit path stamps
  `failed/cancelled`.
- `Service.HealStale()` — on daemon start, any `run_state='running'` row becomes
  `failed` with `run_error='daemon restart'` (mirror dispatch.HealStale,
  `service.go:842`). Call it from cmd/swarmery wiring.

### 2. Phase-run prompt — `internal/phaserun/prompt.go`

```
You are executing ONE phase of an approved implementation plan, headlessly, in an isolated git worktree of the project repo (your cwd).

The phase document below is your complete contract. Follow it exactly:
- Complete the numbered tasks / acceptance criteria of THIS phase only — do not start other phases.
- As you complete each acceptance criterion, EDIT the phase document itself and tick its checkbox (- [ ] → - [x]). The document lives at: {{.DocPath}} — edit it in place (it is outside the repo; use the absolute path).
- Run the verification commands the document specifies before declaring done.
- Commit your work in the worktree with conventional commits. Do NOT push, do NOT open PRs, do NOT merge.
- If the document's premises don't match the code you find, STOP and end your reply with: PHASE BLOCKED: <one-line reason>. Otherwise end with: PHASE DONE.

PHASE DOCUMENT ({{.DocRelPath}}):
----------------------------------------
{{.DocContent}}
----------------------------------------
```

`BuildPrompt(docPath, docRelPath, docContent string) string` via text/template
(same idiom as planning's prompt.go). Tick-through-doc keeps the existing wsingest
checkbox pipeline as the progress channel (no new progress plumbing).

### 3. API — new `internal/api/phaserun.go`

- Package var + `AttachPhaseRun(s *phaserun.Service)` (idiom of
  `AttachPlanning`, `internal/api/planning.go:43`). Wire `s.Notify` to the
  existing plan-updated publisher (the same one wsingest's NotifyPlan uses) so the
  Plans page refetches on run edges.
- `POST /api/epics/{taskId}/phases/{phaseId}/run` (requireLocalOrigin) — 202
  `{status:"running", sessionUuid}`; 404 unknown phase; 409 ErrRunning/
  ErrDepsUnmet (body says which deps are unmet)/ErrNoDoc/ErrNoPath; 503 not
  attached.
- `POST /api/epics/{taskId}/phases/{phaseId}/run/cancel` — 202 / 409 nothing
  running.
- Extend the epic list DTO (`internal/api/epics.go` SELECT + `EpicPhase` struct):
  add `runState`, `runSessionUuid`, `runStartedAt`, `runError` from the new
  columns. (Frontend consumes in phase 6.)
- `cmd/swarmery`: construct `phaserun.Service` with the shared
  `worktree.Manager` + DB, call `HealStale()`, `api.AttachPhaseRun(...)` — next to
  the existing dispatch/planning wiring.

### 4. Tests — `internal/phaserun/service_test.go`, `internal/api/phaserun_test.go`

Service (fake Runner, fake WorktreeManager recording Acquire/Remove, sync Go
seam): happy path idle→running→done + worktree acquired/removed with
keepBranch=true; non-zero exit → failed + run_error; deps gate (unmet seq → ErrDepsUnmet;
met via run_state=done; met via full checkboxes; met via legacy done board task);
double-start → ErrRunning; Cancel → failed/cancelled; HealStale flips orphaned
running rows. API: route wiring + status-code matrix + DTO fields present in the
epic list response.

## Copy-paste agent prompt

```
You are implementing Phase 5 of "Interactive Planning v2" in /Volumes/Work/swarmery.
Branch feat/interactive-planning-v2. Prereqs: migration 0034 exists (internal/store/migrations/0034_planning_wizard.sql with epic_phases run columns) and the activate endpoint is already removed from internal/api/epics.go. Verify both; if either is missing, STOP and report.

READ FIRST:
1. /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/27/interactive-planning-v2/spec.md (Part 2)
2. This phase doc — Design is the contract.
3. tools/swarmery/internal/planning/{service.go,runner.go} (the service/runner idiom you are mirroring)
4. tools/swarmery/internal/dispatch/service.go — WorktreeManager interface (l.29), admit/Acquire (l.432), removeWorktree (l.742), HealStale (l.842)
5. tools/swarmery/internal/api/{planning.go,epics.go,routes.go} (Attach idiom, epic DTO, route wiring)
6. tools/swarmery/cmd/swarmery/ (service construction + wiring)

TASKS (TDD, one conventional commit per task):
1. internal/phaserun package: RunSpec/Runner/ClaudeRunner (60min timeout, SWARMERY_PHASERUN_MODEL env override) + prompt.go per Design §2 with tests.
2. phaserun.Service per Design §1 — write service tests from Design §4 first (fake runner + fake worktree manager), then implement. Deps-gate logic exactly as specified (three ways a dep can be satisfied).
3. API handlers + routes + epic DTO extension + cmd/swarmery wiring + HealStale on boot per Design §3; API tests from Design §4.
4. Verify: cd tools/swarmery && make test (green, coverage floor holds). Manual smoke if a local daemon is available: start a run on a scratch plan phase and watch epic_phases.run_state flip (report SQL output), otherwise state that smoke was skipped.

DO NOT: create tasks rows, touch tasks_board.go/dispatch scheduling, change migrations, or touch web/ (phase 6).

TICK CONTRACT (live progress — do this DURING the work, not at the end): the dashboard renders this doc's checkboxes live. The moment you START this phase (before task 1), add a line `Status: In progress` directly under the H1 of this doc — the dashboard flags the phase as in-progress from that moment; remove or leave the line once every checkbox is ticked (all-ticked = done). The moment a numbered task's verification passes, edit /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/27/interactive-planning-v2/plan/phase-5-phase-run-backend.md and flip every acceptance-criteria checkbox that task satisfies from "- [ ]" to "- [x]". One edit per completed task, immediately after its tests go green — never batched at the end.

REPORT BACK: commits, make test output, and the run-state SQL trace (or explicit smoke-skipped note).
```

## Acceptance criteria

- [x] `internal/phaserun` service: Start acquires a worktree, stamps running state + session uuid, spawns headless claude with the phase-doc prompt; exit code drives done/failed; worktree removed with branch kept
- [x] Dependency gate enforces all three satisfaction paths (run done / checkboxes complete / legacy board task done) and 409s otherwise
- [x] Cancel kills the run and stamps failed with run_error; HealStale on boot fails orphaned running rows
- [x] `POST …/run` and `…/run/cancel` wired (requireLocalOrigin) with the full status-code matrix tested; epic list DTO carries runState/runSessionUuid/runStartedAt/runError
- [x] No `tasks` rows created anywhere in the new code (assert in tests: tasks count unchanged after a full run)
- [x] `make test` green; coverage floor ≥70% holds

## Completion Report

New `internal/phaserun` package: single-flight `Service` executing one plan phase headlessly in
an isolated worktree (60min timeout, `SWARMERY_PHASERUN_MODEL` knob), three-path dependency gate
(run done / checkboxes complete / legacy board task done), Cancel + boot-time `HealStale`; API
`run`/`run/cancel` endpoints with the full 202/404/409/503 matrix; epic DTO extended with
`runState`/`runSessionUuid`/`runStartedAt`/`runError`; daemon wiring in `cmd/swarmery`.

- Commits: `699f21d` (runner+prompt), `bbe458c` (service), `caaf999` (API + DTO + wiring)
- Verification: `make test` green (38 pkgs); coverage phaserun 87.4%, api 78.1% (floor ≥70%);
  no `tasks` rows created (asserted in tests)
- Deviations: manual live smoke SKIPPED — the deployed daemon runs the dev binary without
  phaserun; smoke after merge + `make install`. Executor note: started by the planning agent
  (tasks 1–2), finished by the supervising session after the agent stalled twice.
