# Phase 1 — Verify-truth hardening

**Repo:** /Volumes/Work/swarmery (module `tools/swarmery`)
**Branch:** `fix/board-verify-truth`
**Depends on:** —
**Estimate:** 1 day

## Objective

Make verification measure reality: persist the worktree start point at admission, diff and prompt against it (today the verifier diffs the branch against itself → always 0 files), split the overloaded retry counter, and stop the `verify-fix` origin from being able to crash the card renderer.

## Design

### 1.1 Migration `0051_task_dispatch_truth.sql`

Create `tools/swarmery/internal/store/migrations/0051_task_dispatch_truth.sql` (check `ls internal/store/migrations | tail` first; if 0051 is taken, use the next free number everywhere below):

```sql
-- start_point: the SHA the task's worktree was pinned to at admission
-- (worktree.Acquired.StartPoint). Verification diffs start_point...HEAD;
-- NULL on rows dispatched before this migration — consumers must fall back.
ALTER TABLE tasks ADD COLUMN start_point TEXT;

-- verify_retry_count: the verify fix-chain budget, split out of retry_count,
-- which the dispatcher's no-progress heal also increments. One counter for
-- two unrelated budgets meant a flaky run could silently eat the fix budget.
ALTER TABLE tasks ADD COLUMN verify_retry_count INTEGER NOT NULL DEFAULT 0;
```

### 1.2 Persist the start point — `internal/dispatch/service.go`

In `admit()` the guarded CAS UPDATE (~line 619) gains `start_point=?` bound to `acq.StartPoint`:

```go
res, err := s.DB.Exec(`
    UPDATE tasks
       SET board_column='in_progress', status='running',
           branch=?, worktree_path=?, start_point=?,
           dispatch_error=NULL, column_moved_at=?, started_at=COALESCE(started_at, ?)
     WHERE id=? AND source='queue' AND board_column='todo'
       AND paused=0 AND user_paused=0`,
    acq.Branch, acq.Path, acq.StartPoint, s.ts(), s.ts(), c.ID)
```

`Acquire` is idempotent warm-reuse, so a re-dispatch refreshes `start_point` to whatever SHA the (possibly reused) worktree is pinned to — that is the correct base for the *next* run's diff.

### 1.3 Verify against the start point — `internal/verify/service.go`

- `task` struct (~line 292) gains `startPoint string`; `loadTask` SELECT adds `COALESCE(t.start_point,'')`.
- Scope gate (~line 214) and prompt (~line 231) use it, with an explicit legacy fallback:

```go
base := tk.startPoint
if base == "" {
    // Row dispatched before 0051 — no honest base exists. Skip the scope
    // gate (an unmeasurable diff is not evidence of a huge one) and let the
    // prompt fall back to the branch name as before.
    base = tk.branch
    log.Printf("verify: task %d: no start_point recorded, diff base falls back to branch", taskID)
}
```

Then `s.Trees.DiffFileCount(tk.worktreePath, base)` — but only run the gate when `tk.startPoint != ""` (when falling back, skip the gate entirely rather than gate on a guaranteed-zero diff). And `BuildPrompt(tk.title, tk.prompt, base, strictness)` — note `BuildPrompt`'s third parameter is already named `startPoint` (`internal/verify/prompt.go:58`); we are finally passing what it asked for.

### 1.4 Split the retry budgets — `internal/verify/service.go`

`handleFail`'s budget walk (root lookup around lines 491–585) switches from `retry_count` to `verify_retry_count` for both the read (`root.retry_count >= RetryBudget`) and the increment. The `loadTask`/root-load SELECTs swap the column. `internal/dispatch` keeps `retry_count` for `HealDeadProcess`'s no-progress budget — no dispatch changes.

### 1.5 Expose both counters + fix the `verify-fix` badge

- `internal/api/tasks_board.go` `boardTaskDTO` (~line 218): add `startPoint` and `verifyRetryCount` fields (camelCase, next to `retryCount`).
- `web/src/api/types.ts:1294`: `export type TaskOrigin = 'manual' | 'session' | 'llm' | 'verify-fix';` and add `startPoint: string | null; verifyRetryCount: number;` to the `BoardTask` interface (~line 1331).
- `web/src/workspace/TaskCard.tsx:38`: `ORIGIN_BADGE` is `Record<Exclude<TaskOrigin,'manual'>, …>` and `OriginBadge` destructures `ORIGIN_BADGE[origin]` — a `verify-fix` card currently destructures `undefined` and throws. Add the entry:

```ts
'verify-fix': { label: 'fix', tip: 'Spawned by verification to repair a failed card' },
```

- `web/src/workspace/TaskModal.tsx`: in the read-only dispatcher panel, label the two counters distinctly ("dispatch retries" / "verify retries") instead of the current bare number.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery. Work in an isolated git worktree on branch fix/board-verify-truth cut from origin/main. Other agents commit to this checkout — never work on main directly, stage explicit paths only.

Read first:
- tools/swarmery/internal/dispatch/service.go (admit(), ~line 600–650)
- tools/swarmery/internal/verify/service.go (scope gate ~190–260, task struct + loadTask ~285–330, handleFail + fix-chain ~480–600)
- tools/swarmery/internal/verify/prompt.go (BuildPrompt signature, line 58)
- tools/swarmery/internal/worktree/worktree.go (Acquired.StartPoint, line 91)
- tools/swarmery/internal/api/tasks_board.go (boardTaskDTO ~line 218)
- tools/swarmery/web/src/api/types.ts (TaskOrigin ~1294, BoardTask ~1331), web/src/workspace/TaskCard.tsx (ORIGIN_BADGE line 38), web/src/workspace/TaskModal.tsx
- The design in this doc (sections 1.1–1.5) — follow it exactly.

Tasks, in order:
1. Check `ls tools/swarmery/internal/store/migrations | tail -3`; create migration 0051_task_dispatch_truth.sql (or next free number) exactly as in section 1.1.
2. Write a failing test in internal/dispatch (extend the existing admit/service tests, see service_test.go which already stubs Acquire with StartPoint "deadbeef") asserting that after admit() the row's start_point column equals the Acquired.StartPoint. Run: go test ./internal/dispatch -run TestAdmit -v — expect FAIL.
3. Apply the admit() UPDATE change (section 1.2). Re-run: expect PASS.
4. Write a failing test in internal/verify asserting: (a) when the task row has start_point set, DiffFileCount and BuildPrompt receive that value, not the branch; (b) when start_point is empty, the scope gate is skipped and the prompt falls back to the branch. The existing service_test.go fake (diffFiles field) shows the seam. Run: go test ./internal/verify -v — expect FAIL, then implement section 1.3 and re-run to PASS.
5. Write a failing test asserting handleFail reads/increments verify_retry_count and leaves retry_count untouched; implement section 1.4; re-run to PASS.
6. Apply section 1.5 (DTO + TS types + ORIGIN_BADGE + TaskModal labels). Add a TS-level guarantee: TaskCard renders a card with origin 'verify-fix' without throwing (if the web tests setup makes this awkward, the tsc build catching the widened union is the minimum bar).
7. Verify: cd tools/swarmery && go vet ./... && go test ./internal/dispatch ./internal/verify ./internal/store ./internal/api. Do NOT run make test (a pre-existing planrun TestHealStale hang blocks the full suite locally). Then cd web && npm run build (includes tsc --noEmit).
8. Commit with conventional commits (fix(swarmery): …), one logical change per commit, staging explicit paths. Push the branch and open a PR to main titled "fix(swarmery): verification diffs the persisted start point, not the branch itself".

Report back: per-task pass/fail, the exact test names added, migration number actually used, and any deviation from this doc with the reason.
```

## Acceptance criteria

- [x] Migration adds `tasks.start_point` and `tasks.verify_retry_count`; daemon boots and migrates cleanly from version 50.
- [x] `admit()` persists `Acquired.StartPoint`; covered by a unit test asserting the column value.
- [x] `verify` scope gate and `BuildPrompt` receive `start_point` when present; legacy rows (empty `start_point`) skip the gate and fall back to the branch, covered by tests for both paths.
- [x] `handleFail` budget uses `verify_retry_count` exclusively; `retry_count` remains dispatch-owned; covered by a test.
- [x] `TaskOrigin` TS union includes `verify-fix`; `ORIGIN_BADGE` has an entry for it; a `verify-fix` card renders without throwing.
- [x] `boardTaskDTO` exposes `startPoint` and `verifyRetryCount`; `TaskModal` labels the two retry counters distinctly.
- [x] `go vet ./...` and targeted package tests green; `npm run build` green; PR to `main` opened.

## Completion Report

**Status: DONE** — implemented 2026-08-11, independent review SPEC APPROVED / QUALITY APPROVED, PR [#215](https://github.com/atretyak1985/swarmery/pull/215) (`fix/board-verify-truth`, commits `7b24464` backend + `2053a3a` web) open against `main`.

**What shipped**
- Migration `0051_task_dispatch_truth.sql`: `tasks.start_point` + `tasks.verify_retry_count`; v50→51 upgrade proven by `TestMigrate0051OnPopulatedDB` against the embedded migrations FS.
- `admit()` persists `Acquired.StartPoint` in the guarded CAS UPDATE (`internal/dispatch/service.go:625-632`).
- `verify` scope gate + `BuildPrompt` receive the persisted start point; legacy rows (empty `start_point`) skip the gate and fall back to the branch, logged. The self-diff bug (base = the branch itself → always 0 files) is closed.
- Verify fix-chain budget reads/increments `verify_retry_count` on the root; `retry_count` stays dispatch-owned (`HealDeadProcess` untouched). `retryCount` was **removed** from verify's task struct entirely — the split is structurally unforgeable (reviewer's standout finding).
- Web: `TaskOrigin` + `ORIGIN_BADGE` gain `verify-fix` (crash reproduced red: `TypeError: Cannot destructure…`, then fixed; removing the entry also fails tsc). DTO exposes `startPoint`/`verifyRetryCount`; TaskModal labels "dispatch retries" / "verify retries".

**Verification:** 14 new tests (store 2, dispatch 2, verify 6, api 1, web 3); 838 Go tests pass in targeted packages; `go vet ./...` clean; `npm run build` green; reviewer independently re-ran vet + targeted tests.

**Deviations:** executor sandbox had no git (controller committed); `npm ci` run inside the worktree (lockfile byte-identical, node_modules gitignored); two small mock-data corrections beyond §1.5's letter (declared, accepted).

**Deferred / follow-ups:**
1. `internal/economics/queries.go:156,163,165,500` — "retried" waste metric reads only `retry_count`, silently loses verify churn after the split; fix = `retry_count + verify_retry_count` or two figures (reviewer ruling: defer, not a phase blocker).
2. Web tests excluded from `tsc` (pre-existing `tsconfig.json` exclusion, contradicts a header comment in `PlanRunCard.test.tsx`).
