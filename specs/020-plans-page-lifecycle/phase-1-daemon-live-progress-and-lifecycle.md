# Phase 1 — Daemon: live progress (fsnotify + `plan_updated`) + plan lifecycle API

- **Repo:** `/Volumes/Work/swarmery` — module `tools/swarmery` (Go)
- **Branch:** `feat/plans-lifecycle` (off `dev`)
- **Depends on:** — (first phase; parallelizable with Phase 3)
- **Estimate:** 1.5 d · confidence HIGH (fsnotify pattern already exists in `internal/sysscan`)

## Objective

Kill the two dead spots that make the Plans page feel static: (a) checkbox edits in plan docs take up to 60 s to reach the DB and never push to the UI — add an fsnotify watcher over task dirs that triggers a debounced rescan and a new `plan_updated` WS message whenever a plan's content hash changes; (b) plans have no lifecycle — add a `POST /api/epics/{taskId}/lifecycle` endpoint implementing pause / resume / archive / restore as file operations (README status field edit; `working/ ↔ archive/` dir move), plus a derived plan status (`active | paused | done | archived`) on the epic DTO.

## Design

### 1. Bus: additive `plan_updated` notification — `internal/ingest/bus.go`

Append below `NoteTaskUpdated` (the constants block is additive-only):

```go
	// plans-page-lifecycle phase 1 — epics (additive): published by wsingest
	// when a task's plan/ content hash changes, and by the epic lifecycle
	// endpoint after a pause/resume/archive/restore. Reuses Notification.TaskID.
	NotePlanUpdated = "plan_updated"
```

No `Notification` struct change: reuse the existing `TaskID int64` field.

### 2. WS hydration — `internal/api/ws.go` + `docs/ws-protocol.md`

In `buildWSMessage` add a case. Payload is intentionally thin (client refetches the epic list, same pattern the Plans page already uses for `task_updated`):

```go
	case ingest.NotePlanUpdated:
		p, err := h.planUpdatedPayload(n.TaskID) // {taskId, projectId} or nil if row gone
		if err != nil {
			return nil, err
		}
		if p == nil {
			return nil, nil
		}
		payload = p
```

`planUpdatedPayload` lives in `internal/api/epics.go`; extract the task→project resolution that `listEpics` already performs (workspace → project join) into a shared helper so the JSON shape is defined once:

```go
// wsPlanPayload is the plan_updated WS payload (frozen once shipped).
type wsPlanPayload struct {
	TaskID    int64 `json:"taskId"`
	ProjectID int64 `json:"projectId"`
}
```

Document the new message in `docs/ws-protocol.md` (name, payload shape, emitters: wsingest hash-change, lifecycle endpoint) and add the union member note that `web/src/api/types.ts` picks it up in Phase 2.

### 3. Watcher + publish hook — `internal/wsingest/wsingest.go` + `internal/wsingest/epics.go`

- Extend `Config` with a publish hook (keeps wsingest free of api imports; mirrors `dispatch.go`'s `s.Notify = publishTaskUpdated` pattern):

```go
type Config struct {
	WorkspaceRoot  string
	RescanInterval time.Duration
	// NotifyPlan, when non-nil, is called with the tasks.id of every task
	// whose plan/ content hash changed during a scan pass.
	NotifyPlan func(taskID int64)
}
```

- `scanEpics` (in `epics.go`) already knows when the combined plan hash changed (the `task_artifacts` kind `'plan'` gate). At the point where it decides "hash changed → re-parse and upsert", also call `s.cfg.NotifyPlan(taskID)` (nil-guarded).
- In `Scanner.Run`, mirror the `internal/sysscan/sysscan.go:251-330` pattern: create `fsnotify.NewWatcher()`; on failure log `warn: wsingest: fsnotify unavailable (%v) — rescan-only mode` and keep the 60 s ticker as-is. During each `Scan()` pass collect every indexed task dir and its `plan/` subdir and `watcher.Add` both (ignore `.backups`); on any non-Chmod event under a watched dir, debounce 500 ms, then run a full `Scan()` (it is an idempotent, hash-gated upsert — a full pass is cheap and avoids partial-scan states). Keep the periodic ticker as the convergence net.
- Update the stale comment at `wsingest.go:30-32` ("fsnotify is deliberately not used") — the E-lite scope decision is revoked by this phase.
- Wire in `cmd/swarmery/main.go` (~line 808, where `wsingest.New(db, *wsCfg)` is built for the serve path):

```go
	wsCfg.NotifyPlan = func(taskID int64) {
		bus.Publish(ingest.Notification{Type: ingest.NotePlanUpdated, TaskID: taskID})
	}
```

(use the actual bus variable name in scope there; the one-shot `scan` subcommand path at main.go:429 stays nil = no publishing).

### 4. `paused` status — `internal/wsingest/wsingest.go` `parseCard`

Extend the status switch (currently maps done/archived → `done`, active → `running`):

```go
		case strings.HasPrefix(v, "paused"):
			c.status = "paused"
```

`tasks.status` has no CHECK constraint (verified across `internal/store/migrations/*.sql`) — no migration needed. The archive-zone override (`c.archived → status "done"`) stays above this in precedence.

### 5. Derived plan status — `internal/api/epics.go` `listEpics`

Add `Status` normalization on `epicDTO` (today it passes through `running | done`). New contract, computed after the rollup:

```go
// planStatus derives the plan lifecycle state. Precedence: zone > README > rollup.
func planStatus(archived bool, taskStatus string, done, total int) string {
	switch {
	case archived:
		return "archived"
	case taskStatus == "paused":
		return "paused"
	case total > 0 && done == total:
		return "done"
	default:
		return "active"
	}
}
```

`epicDTO.Status` now always ∈ `active | paused | done | archived`. (`archived` = the task row's `archived_at IS NOT NULL`.) This is a value change on an existing JSON field — Phase 2 updates the TS union in the same PR train before anything user-visible reads it.

### 6. Lifecycle endpoint — new file `internal/api/epic_lifecycle.go` + `internal/api/routes.go`

Route (register next to the other epic routes, `routes.go:240-244`):

```go
	mux.HandleFunc("POST /api/epics/{taskId}/lifecycle", requireLocalOrigin(h.epicLifecycle))
```

Request `{"action": "pause" | "resume" | "archive" | "restore"}`; response `200 {"status": "<new derived status>"}`; `400` unknown action, `404` unknown/non-workspace task, `409` invalid transition (pause on archived, archive on archived, restore on non-archived).

Implementation (all paths resolved from the task's plan artifact: `task_artifacts` kind `'plan'` → plan dir; task dir = `filepath.Dir(planDir)`; symlink-resolve and confine exactly like `resolvePlanDoc` at `epics.go:446-488`):

- **pause / resume:** rewrite the task-card `README.md` status line in place with a backup copy under `<taskDir>/.backups/<RFC3339>/README.md` first. Line edit is a regex replace on the value only:

```go
var cardStatusRe = regexp.MustCompile(`(?mi)^(\s*-\s+\*\*(?:Статус|Status)\*\*:\s*)(\S+)`)
// pause:  cardStatusRe.ReplaceAllString(text, "${1}paused")
// resume: cardStatusRe.ReplaceAllString(text, "${1}active")
```

  If no status line matches, append `- **Статус**: paused` after the H1 (tolerant cards exist — `parseCard` warns on missing fields, it must keep parsing ours).
- **archive:** set README status to `done` and fill the completion date (`(\*\*Завершено\*\*:\s*)—` → today, mirroring `agent-work.sh` `cmd_complete` lines 163-213), then `os.MkdirAll` the mirrored `archive/YYYY/MM/DD/` path (the YYYY/MM/DD segment is preserved from the working path — `external_id` stays stable), `os.Rename` the task dir, prune now-empty `working/YYYY/MM/DD → MM → YYYY` parents. Do NOT touch INDEX.md (owned by `agent-work.sh index`).
- **restore:** reverse move `archive/... → working/...`, README status back to `active`, clear the completion date back to `—`.
- After every action: update the `tasks` row directly (`status`, `archived_at`) so the API answer is immediately consistent, then `publishPlanUpdated(taskID)` (package-level helper in `ws.go`, same shape as `publishSessionUpdated`). The next watcher/periodic scan converges on the file state (idempotent upsert keyed on `workspace_id, external_id` — `wsingest.go:653-663`).

### 7. Tests

- `internal/wsingest/wsingest_test.go`: `TestParseCardPaused` — card README with `**Статус**: paused` yields `status == "paused"`; archive-zone still wins with `done`.
- `internal/wsingest/epics_test.go`: `TestScanNotifiesPlanUpdated` — temp workspace fixture (`working/2026/07/26/demo/` with card README + `plan/README.md` phase table + `plan/phase-1-demo.md` with `- [ ]` boxes); `Config.NotifyPlan` records task ids; first `Scan()` fires (new hash), second `Scan()` is silent (unchanged), flipping `[ ]`→`[x]` in the phase doc + third `Scan()` fires again.
- `internal/api/epic_lifecycle_test.go` (follow `tasks_board_test.go` harness style): full pause → resume → archive → restore round-trip over httptest against a scanned temp workspace; asserts README rewrites, dir moves, `tasks` row updates, derived status in `GET /api/epics`, and one `plan_updated` bus frame per action (subscribe a test channel on the bus).
- `internal/api/epics_test.go` (or wherever `listEpics` tests live): `TestPlanStatusDerivation` table test over `planStatus`.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery (branch feat/plans-lifecycle off dev). Work only under tools/swarmery/.

Read first (conventions + patterns you will reuse):
1. tools/swarmery/internal/wsingest/wsingest.go (whole file — scanner contract, Config, Run loop, parseCard)
2. tools/swarmery/internal/wsingest/epics.go (plan parsing + task_artifacts 'plan' hash gate)
3. tools/swarmery/internal/sysscan/sysscan.go lines 240-340 (the fsnotify+debounce pattern to mirror)
4. tools/swarmery/internal/ingest/bus.go, internal/api/ws.go (bus + WS hydration; additive contract)
5. tools/swarmery/internal/api/epics.go (listEpics, epicDTO, resolvePlanDoc confinement, writePlanDocFile backups)
6. tools/swarmery/internal/api/routes.go lines 234-250, internal/api/tasks_board_test.go (route style + test harness)
7. plugins/core/bin/agent-work.sh lines 163-213 (cmd_complete — the archive move you are mirroring in Go)
8. The phase doc you were given (design section is binding: exact names NotePlanUpdated, wsPlanPayload, planStatus, epic_lifecycle.go).

Tasks (in order):
1. bus.go: append NotePlanUpdated = "plan_updated" (additive block, comment style matches neighbors).
2. ws.go: buildWSMessage case for NotePlanUpdated hydrating wsPlanPayload{taskId, projectId}; add publishPlanUpdated(taskID int64) next to publishSessionUpdated. Extract the workspace-task→project resolution from listEpics into a helper both call.
3. wsingest: add Config.NotifyPlan func(int64); call it (nil-guarded) in scanEpics exactly where the plan hash-change branch re-parses; add the fsnotify watcher to Scanner.Run per the design (watch each task dir + plan/ subdir, skip .backups, 500 ms debounce, full Scan() on fire, warn+degrade if watcher setup fails, keep the periodic ticker). Fix the stale "fsnotify is deliberately not used" comment.
4. cmd/swarmery/main.go serve path (~line 808): wire NotifyPlan to a bus.Publish closure. Leave the one-shot scan path (line ~429) unwired.
5. parseCard: add the "paused" status case.
6. epics.go: add planStatus() and use it for epicDTO.Status (values: active|paused|done|archived).
7. New internal/api/epic_lifecycle.go + route POST /api/epics/{taskId}/lifecycle per the design (actions pause|resume|archive|restore; README regex edits with backup; zone move with parent pruning; direct tasks-row update; publishPlanUpdated; 400/404/409 semantics).
8. docs/ws-protocol.md: document plan_updated (payload shape, emitters).
9. Tests from the design's §7 — write them alongside each piece (test-first where practical), not as a final batch.

Verification (run from tools/swarmery/):
- make test              # go vet ./... && go test ./...  — all green
- go test ./internal/wsingest -run 'TestParseCardPaused|TestScanNotifiesPlanUpdated' -v
- go test ./internal/api -run 'TestEpicLifecycle|TestPlanStatusDerivation' -v
- make build             # binary builds (docs snapshot + embed)

Report back: files touched with line counts, test names + pass output, any deviation from the design and why. Then flip the acceptance-criteria checkboxes below in THIS phase doc to [x] for every criterion you verified (edit the file directly). Do not commit .backups or fixture leftovers.
```

## Acceptance criteria

- [x] `NotePlanUpdated = "plan_updated"` exists in `internal/ingest/bus.go`, additive, and `docs/ws-protocol.md` documents payload `{taskId, projectId}` and both emitters
- [x] `buildWSMessage` hydrates `plan_updated`; `publishPlanUpdated` exists in `ws.go`
- [x] `wsingest.Config` has `NotifyPlan`; a plan-hash change during `Scan()` invokes it exactly once per changed task (proved by `TestScanNotifiesPlanUpdated`)
- [x] fsnotify watcher active in `Scanner.Run`: editing a `plan/*.md` file triggers a rescan within ~2 s (500 ms debounce), and watcher-setup failure degrades to rescan-only with a warn log
- [x] `parseCard` maps `**Статус**: paused` → `tasks.status = "paused"` (`TestParseCardPaused` passes)
- [x] `GET /api/epics` returns `status ∈ active|paused|done|archived` per `planStatus` precedence (zone > README > rollup) — `TestPlanStatusDerivation` passes
- [x] `POST /api/epics/{taskId}/lifecycle` implements pause/resume/archive/restore with README backup, mirrored-date zone move, empty-parent pruning, direct `tasks`-row update, `plan_updated` publish, and 400/404/409 semantics — `TestEpicLifecycle` round-trip passes
- [x] `make test` and `make build` green from `tools/swarmery/`
