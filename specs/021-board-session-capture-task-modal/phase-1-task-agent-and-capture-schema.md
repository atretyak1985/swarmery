# Phase 1 — Schema + API: `agent`, `origin`, capture identity on board tasks

**Repo:** /Volumes/Work/swarmery
**Branch:** `feat/board-capture-schema` (off `dev`)
**Depends on:** —
**Estimate:** 0.5 day

## Objective

Add the data-model foundation for both features: an `agent` field on board tasks (dispatch-time agent selection) and capture provenance fields (`origin`, `origin_session_id`, `capture_key`) so later phases can create idempotent "suggested" cards from sessions. Expose all of it through the existing board CRUD API and the WS `task_updated` payload.

## Design

### Migration `tools/swarmery/internal/store/migrations/0036_task_capture.sql`

> Before creating: `ls tools/swarmery/internal/store/migrations/ | tail -3` — if `0036` is taken (planning-v2 merge), use the next free number and adjust everywhere below.

```sql
-- 0036_task_capture.sql — agent selection + session-capture provenance on board tasks
ALTER TABLE tasks ADD COLUMN agent TEXT;                              -- registry agent name for dispatch (e.g. 'tech-lead'); NULL = plain run
ALTER TABLE tasks ADD COLUMN origin TEXT NOT NULL DEFAULT 'manual';   -- 'manual' | 'session' | 'llm'
ALTER TABLE tasks ADD COLUMN origin_session_id INTEGER REFERENCES sessions(id); -- source session for captured cards
ALTER TABLE tasks ADD COLUMN capture_key TEXT;                        -- idempotency key: 'todo:<uuid>:<hash>' | 'sess:<uuid>' | 'llm:<uuid>:<hash>'
CREATE UNIQUE INDEX idx_tasks_capture_key ON tasks(capture_key) WHERE capture_key IS NOT NULL;
```

### API changes — `tools/swarmery/internal/api/tasks_board.go`

- `boardTaskDTO` (l.157) + `scanBoardTask` (l.191) + the SELECT in `listBoardTasks` (l.244) and `boardTaskByID` (l.221): add `agent` (`*string` → JSON `agent`), `origin` (string, JSON `origin`), `originSessionId` (`*int64`). LEFT JOIN `sessions s ON s.id = t.origin_session_id` is NOT needed for phase 1 (the drawer link in phase 5 uses the numeric id route).
- `createBoardTask` (l.280): accept optional `agent` and (for internal/capture use) `origin`, `originSessionId`, `captureKey` in the request struct. Validation:
  - `agent`: if non-empty, must exist in the `agents` registry table — `SELECT 1 FROM agents WHERE deleted = 0 AND name = ? AND (scope = 'global' OR project_id = ?)` (mirror the roster query in `internal/api/agent_hub.go` l.293–299). 400 `unknown agent` otherwise.
  - `origin`: closed set `manual|session|llm`, default `manual`. External POSTs may only send `manual` unless `captureKey` is set (capture inserts in phases 3/6 go through a shared helper, not raw HTTP — see below).
- Add a package-level helper for capture inserts (used by phases 3/4/6, keeps HTTP handler thin):
  ```go
  // insertCapturedTask inserts a suggested board card; returns (id, inserted=false) when
  // capture_key already exists (idempotent replay).
  func insertCapturedTask(db *sql.DB, in capturedTaskInput) (int64, bool, error)
  ```
  `capturedTaskInput`: ProjectID, Title, Prompt, Origin, OriginSessionID, CaptureKey. Fixed: `source='queue'`, `board_column='triage'`, priority normal, minted `external_id` via `newBoardExternalID()` (l.142). On conflict of `idx_tasks_capture_key` (use `INSERT ... ON CONFLICT(capture_key) DO NOTHING` + `changes()` check) return inserted=false.
- `patchBoardTask` (l.382): `agent` becomes a mutable field (same registry validation, empty string clears it). `origin`/`captureKey`/`originSessionId` are **immutable** via PATCH (dispatcher/capture-owned).

### Frontend types + client (no UI yet)

- `web/src/api/types.ts` `BoardTask` (l.1078–1103): add `agent: string | null`, `origin: 'manual' | 'session' | 'llm'`, `originSessionId: number | null`.
- `web/src/api.ts`: add `agent?: string` to `CreateBoardTaskInput` (l.684) and `PatchBoardTaskInput` (l.717).

WS payload needs no wiring changes — `buildWSMessage` (`internal/api/ws.go` l.163–173) hydrates via `boardTaskByID`, which now carries the new fields.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery. Create branch feat/board-capture-schema off dev. Work only under tools/swarmery/.

Read first:
- tools/swarmery/internal/api/tasks_board.go (whole file — DTO l.157, scanBoardTask l.191, createBoardTask l.280, patchBoardTask l.382, newBoardExternalID l.142)
- tools/swarmery/internal/api/agent_hub.go l.272–340 (roster SQL over the agents table — reuse its WHERE shape for validation)
- tools/swarmery/internal/store/migrations/0024_task_board.sql and 0025_dispatch_state.sql (column conventions)
- tools/swarmery/web/src/api/types.ts l.1078–1103 and web/src/api.ts l.674–740

Tasks:
1. ls tools/swarmery/internal/store/migrations/ | tail -3; create the next-free-numbered migration (nominally 0036_task_capture.sql) exactly as specified in the phase doc: tasks.agent TEXT, tasks.origin TEXT NOT NULL DEFAULT 'manual', tasks.origin_session_id INTEGER REFERENCES sessions(id), tasks.capture_key TEXT, partial unique index idx_tasks_capture_key.
2. Extend boardTaskDTO/scanBoardTask/listBoardTasks/boardTaskByID with agent, origin, originSessionId (JSON: agent, origin, originSessionId).
3. createBoardTask: accept optional agent; validate against the agents registry (deleted=0, name match, scope global OR project_id match); 400 on unknown agent. Keep origin defaulting to 'manual' for HTTP callers.
4. Add insertCapturedTask(db, capturedTaskInput) helper in tasks_board.go per the phase doc: source='queue', board_column='triage', normal priority, minted external id, ON CONFLICT(capture_key) DO NOTHING with inserted=false on replay. It must call publishTaskUpdated(id) only when inserted.
5. patchBoardTask: make agent mutable with the same validation (empty string clears); reject attempts to patch origin/captureKey/originSessionId (400).
6. Frontend types only: BoardTask gains agent/origin/originSessionId; CreateBoardTaskInput and PatchBoardTaskInput gain agent?. No UI changes.
7. Tests in tools/swarmery/internal/api (follow existing table-driven style in tasks_board tests / projects_test.go): (a) create with valid agent persists and round-trips through GET; (b) create with unknown agent → 400; (c) insertCapturedTask twice with the same capture_key inserts once; (d) PATCH agent works, PATCH origin rejected.

Verify:
- cd tools/swarmery && make test
- cd tools/swarmery/web && npm run build
- Run git status in your worktree before finishing; commit with a conventional message (feat(swarmery): ...).

Report back: migration number actually used, new/changed function signatures, test names added, and any deviation from the doc.
```

## TICK CONTRACT

Whoever executes this phase (agent **or** human in a manual session) MUST tick the acceptance-criteria checkboxes below in THIS file (`- [ ]` → `- [x]`) as each criterion is verified, in the same commit/session as the work. Do not report completion without ticking.

## Acceptance criteria

- [x] Migration file exists with the four columns + partial unique index; `make test` applies it cleanly on a fresh DB. — `0048_task_capture.sql`; `TestMigrate0048FreshDB` / `TestMigrate0048OnPopulatedDB` PASS.
- [x] `GET /api/board/tasks` returns `agent`, `origin`, `originSessionId` for every task (defaults: `null`, `"manual"`, `null`). — `TestBoardTaskAgentSelection` asserts the GET round-trip and the defaults.
- [x] `POST /api/board/tasks` with a registry agent name persists it; unknown agent → 400 with a JSON error. — also covers soft-deleted (`deleted = 1`) agents and project-scoped names.
- [x] `insertCapturedTask` is idempotent on `capture_key` (unit test proves single insert on replay) and publishes `task_updated` only on real insert. — `TestInsertCapturedTaskIdempotent` + `TestInsertCapturedTaskPublishesOnlyOnInsert` (subscribes to the bus and asserts silence on replay).
- [x] `PATCH` can set/clear `agent` but rejects `origin`/`captureKey`/`originSessionId` changes. — `TestBoardTaskProvenanceImmutable`; a patch mixing a legal field with `origin` is rejected whole.
- [x] `make test` and `web npm run build` green; Go coverage floor (70%) still met. — `make test` exit 0 / 0 FAIL; `vite build` ✓ after `tsc --noEmit`; gated coverage 80.2% (measured on the reconciled `swarm/plan-67` tree; the implementer's 80.7% was measured on its own divergent base).

## Completion Report

**Status:** Done — spec ✅ / quality ✅ (independent review, both verdicts APPROVED, Minor findings only)
**Executed by:** @implementation-agent (leaf) → reconciled + verified by the run-plan controller
**Date:** 2026-08-01
**Commit:** `b7c441d` — feat(swarmery): add agent selection and session-capture provenance to board tasks (branch `swarm/plan-67`)

### What shipped

Data-model + API foundation for both features of this plan: dispatch-time agent selection on board cards, and capture provenance so phases 3/4/6 can mint idempotent "suggested" cards from sessions.

| File | Change |
|---|---|
| `internal/store/migrations/0048_task_capture.sql` | +37 — `tasks.agent`, `tasks.origin` (NOT NULL DEFAULT `'manual'`), `tasks.origin_session_id` → `sessions(id)`, `tasks.capture_key` + partial unique index `idx_tasks_capture_key` |
| `internal/store/migrate_0048_test.go` | +108 — fresh-DB and populated-DB migration proofs |
| `internal/api/tasks_board.go` | +188/−4 — DTO/select/scan fields, `resolveAgentName`, `validOrigin`, `insertCapturedTask` |
| `internal/api/tasks_board_capture_test.go` | +341 — 5 capture/agent tests |
| `internal/api/tasks_board_test.go` | +1 — frozen `boardTaskKeys` gains the 3 new keys |
| `web/src/api/types.ts`, `web/src/api.ts`, `web/src/mock/data.ts` | +24 — `TaskOrigin`, `BoardTask` fields, `agent?` on create/patch inputs, mock defaults |

New surface: `insertCapturedTask(db, capturedTaskInput) (int64, bool, error)` — `source='queue'`, `board_column='triage'`, minted external id, `ON CONFLICT DO NOTHING`, publishes `task_updated` only on a real insert.

### Verification (re-run by the controller on the reconciled tree, not taken on the executor's word)

- `make test` → exit 0; the 7 new tests all PASS.
- `web npm run build` (tsc --noEmit + vite) → exit 0.
- Gated coverage (CI formula, excl. `cmd/swarmery`/`web`/`internal/docsfs`) → **80.2%** vs floor 70.0.

### Deviations from the plan's design

1. **Migration number `0048`, not `0036`.** The doc's number was long stale (tree tops out at `0046`); `0047_session_account.sql` exists on a newer base not in this branch, so `0048` is the next collision-free number. This branch therefore has a numbering gap `0046 → 0048`. Verified safe: `internal/store/migrate.go` sorts filenames, parses each numeric prefix independently, and keys `applied[]` by parsed version — contiguity is never assumed.
2. **`POST /api/board/tasks` does not accept `captureKey`/`originSessionId` and 400s when `origin != 'manual'`**, against a loose reading of §Design. Confirmed correct against phases 3 and 6: both call the helper as a direct Go function, never over HTTP. Rationale: an HTTP caller free to choose a `capture_key` could permanently poison that key against real capture.
3. **`web/src/mock/data.ts` edited** (outside the doc's file list) — structurally forced, since `BoardTask` gained three required fields the mock factory constructs.

### Carried forward / deferred

- **Minor (phase 3 owns it):** `insertCapturedTask` still lives in package `api`. `phase-3-ingest-todo-capture.md` already instructs phase 3 to move it to `internal/taskcap` to break the `api → ingest → api` cycle.
- ~~`resolveAgentName`'s comment claims it mirrors the roster query in `agent_hub.go`~~ — FIXED in `b7c441d`: the comment now states the `(scope = 'global' OR project_id = ?)` predicate is specific to this validation and that the roster does no scope filtering.
- **Minor:** `insertCapturedTask` does no explicit `project_id` existence check, relying on the FK — a phase-3/6 caller passing a stale id gets a raw driver error rather than a clean one.
- **Pre-existing, not introduced here:** `go test -coverprofile ./...` exits 1 locally on `go: no such tool "covdata"` for the go:embed-only `web` package; CI excludes it. `TestStartParsesDashboardURL` (`internal/toolproc`) is a timing flake under coverage instrumentation — passes on repeat both with and without this change.
