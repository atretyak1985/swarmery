# Phase 1 — Task Queue: Schema + Write API

**Repo:** `/Volumes/Work/swarmery` (all work in `tools/swarmery/`)
**Branch:** `feat/task-queue` (from fresh `main`)
**Depends on:** — (parallel with Phase 2)
**Estimate:** 1 d

## Objective

Promote the read-only `tasks` table (today: workspace-intent bridge, GET-only) into a dispatchable board queue: new columns for board state, dispatch metadata and verdicts; `POST`/`PATCH` write surface; a `task_updated` WS message. No dispatcher yet — Phase 3 consumes this.

## Design

### Migration `internal/store/migrations/0024_task_board.sql`

```sql
ALTER TABLE tasks ADD COLUMN board_column TEXT NOT NULL DEFAULT 'triage';
ALTER TABLE tasks ADD COLUMN paused INTEGER NOT NULL DEFAULT 0;
ALTER TABLE tasks ADD COLUMN user_paused INTEGER NOT NULL DEFAULT 0;
ALTER TABLE tasks ADD COLUMN dependencies TEXT NOT NULL DEFAULT '[]'; -- JSON array of task ids
ALTER TABLE tasks ADD COLUMN model TEXT;                               -- optional --model override
ALTER TABLE tasks ADD COLUMN file_scope TEXT NOT NULL DEFAULT '[]';    -- JSON array of path prefixes/globs
ALTER TABLE tasks ADD COLUMN branch TEXT;
ALTER TABLE tasks ADD COLUMN worktree_path TEXT;
ALTER TABLE tasks ADD COLUMN dispatch_error TEXT;
ALTER TABLE tasks ADD COLUMN retry_count INTEGER NOT NULL DEFAULT 0;
ALTER TABLE tasks ADD COLUMN verify_verdict TEXT;                      -- pass|fail|inconclusive
ALTER TABLE tasks ADD COLUMN verify_detail TEXT;
ALTER TABLE tasks ADD COLUMN column_moved_at TEXT;
CREATE INDEX idx_tasks_board ON tasks(project_id, board_column);
```

Board columns (closed set, validated in Go, Fusion `builtin:coding` semantics): `triage`, `todo`, `in_progress`, `in_review`, `done`, `archived`. Existing rows land in `triage` (default) — correct for workspace-imported intent rows. Priority reuses the existing `priority` column; normalize accepted values to `urgent|high|normal|low` at the write boundary.

### Store helpers `internal/store/tasks.go` (extend existing task queries)

```go
type TaskPatch struct {
    BoardColumn *string; Title *string; Prompt *string; Priority *string
    Model *string; FileScope *[]string; Dependencies *[]string
    Paused *bool; UserPaused *bool
    // dispatcher-owned (Phase 3/6): Branch, WorktreePath, DispatchError, RetryCount, VerifyVerdict, VerifyDetail, SessionID
}
func (s *Store) CreateTask(t NewTask) (Task, error)      // id: "T-" + 6-char base36, board_column=triage
func (s *Store) UpdateTask(id string, p TaskPatch) (Task, error) // sets column_moved_at on column change
func (s *Store) ListBoardTasks(projectID string) ([]Task, error)
```

Column-transition validation: any→`archived` always allowed; `done`→`in_progress` rejected (Fusion lesson: recovery rehome is dispatcher-owned, not user-facing); everything else allowed (manual board is permissive; the dispatcher, not the API, owns safety).

### API `internal/api/tasks.go` (extend)

- `POST /api/tasks` — body `{projectId, title, prompt, priority?, model?, fileScope?, dependencies?, boardColumn?}` → 201 with the row. `requireLocalOrigin`.
- `PATCH /api/tasks/{id}` — accepts the `TaskPatch` fields above (not dispatcher-owned ones); moving column emits WS.
- Extend existing `GET /api/tasks` with `?projectId=&boardColumn=` filters; response gains the new fields (camelCase JSON).

### WS `internal/api/ws.go`

Add message type `task_updated` with payload `{task: <full task DTO>}` — emitted from Create/Update paths. One type only; no per-column messages.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/task-queue off fresh main. Work only inside tools/swarmery/.

Read first:
- tools/swarmery/internal/store/migrations/0023_provision_jobs.sql (migration format + loader/test pattern)
- tools/swarmery/internal/store/ task query helpers (find the existing tasks CRUD/list code)
- tools/swarmery/internal/api/routes.go and the existing tasks GET handler (internal/api — grep "api/tasks")
- tools/swarmery/internal/api/ws.go (message envelope + broadcast helper)
- The migration store test that asserts the latest applied version — update it.

Tasks:
1. Add migration 0024_task_board.sql exactly as specified in phase-1-task-queue.md (plan dir …/2026/07/24/fusion-inspired-orchestration/plan/). Update the migration count/version assertions in store tests.
2. Add store helpers CreateTask/UpdateTask/ListBoardTasks with the TaskPatch shape from the phase doc. Validate board_column against the closed set and priority against urgent|high|normal|low; reject done→in_progress. Set column_moved_at (UTC RFC3339) whenever board_column changes. Unit-test: create, patch each field group, illegal transition, unknown column, JSON round-trip of file_scope/dependencies.
3. Add POST /api/tasks and PATCH /api/tasks/{id} handlers (requireLocalOrigin, 404 on unknown id, 400 with a message on validation errors). Extend GET /api/tasks with projectId/boardColumn filters and the new DTO fields. Handler tests via httptest against a temp store (follow the existing handler-test style in internal/api).
4. Add task_updated to the WS message types and emit it from create/patch. Test: broadcast recorded by the existing ws test harness (or a stub broadcaster if that's the current pattern).
5. Run: cd tools/swarmery && make test (race-clean, coverage ≥70%); bash scripts/scan-flavor.sh must print ✓ clean.

Report back: migration number applied, new/changed files, test counts, any deviation from the doc with a one-line reason.
```

## Acceptance criteria

- [ ] `sqlite3 <db> ".schema tasks"` shows all 13 new columns + `idx_tasks_board`; daemon boots and applies 0024 on an existing DB without data loss (existing rows: `board_column='triage'`).
- [ ] `curl -X POST localhost:7777/api/tasks -d '{"projectId":"…","title":"t","prompt":"p"}'` → 201, row in `triage`; PATCH to `todo` → 200 and `column_moved_at` set; PATCH `done`→`in_progress` → 400.
- [ ] `task_updated` observed on the WS stream for both create and patch.
- [ ] GET `/api/tasks?projectId=X&boardColumn=todo` filters correctly.
- [ ] `make test` green, race-clean, coverage floor holds; `scan-flavor.sh` ✓ clean.
