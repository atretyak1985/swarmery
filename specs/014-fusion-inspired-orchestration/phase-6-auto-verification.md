# Phase 6 — Auto-Verification

**Repo:** `/Volumes/Work/swarmery` (all work in `tools/swarmery/`)
**Branch:** `feat/auto-verify` (from fresh `main`, after Phase 3)
**Depends on:** Phase 1 (verdict columns), Phase 3 (dispatched runs to verify)
**Estimate:** 1.5 d

## Objective

When a dispatched session ends, a bounded **read-only** headless run grades the task's acceptance criteria and stamps `verify_verdict` = `pass | fail | inconclusive` automatically (today `outcome` is a manual PATCH). Fail spawns at most `retry budget (3, root-inherited)` fix tasks; `inconclusive` never spawns fixes (DESIGN.md §4.6). Tree-hash cache and a stale-run reaper keep it cheap and unstuck.

## Design

### Migration `internal/store/migrations/0026_verification.sql`

```sql
CREATE TABLE verification_runs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  task_id TEXT NOT NULL,
  session_id TEXT,                -- verified session
  verify_session_uuid TEXT,       -- the verifier's own headless session
  status TEXT NOT NULL,           -- running|pass|fail|inconclusive|error
  tree_hash TEXT,
  detail TEXT,                    -- verdict reasons (≤4KB, truncate)
  started_at TEXT NOT NULL,
  finished_at TEXT
);
CREATE INDEX idx_verification_task ON verification_runs(task_id);
CREATE TABLE verification_cache (
  tree_hash TEXT NOT NULL,
  task_id TEXT NOT NULL,
  verdict TEXT NOT NULL,
  created_at TEXT NOT NULL,
  PRIMARY KEY (tree_hash, task_id)
);
```

### Files

| File | Responsibility |
|---|---|
| `internal/verify/runner.go` | `Runner` interface + `ClaudeRunner`: headless `claude -p <verifier prompt> --session-id <uuid>` with cwd = task worktree; 15-min hard timeout. Mirrors `internal/improve/runner.go`. |
| `internal/verify/service.go` | `VerifyTask(taskID)`: single-flight per task; tree-hash gate; run + parse + stamp; fix-task creation; `HealStale()`; `Reap()` (running > 2h → `error`, task verdict `inconclusive`). Concurrency semaphore = 1 (`SWARMERY_VERIFY_CONCURRENCY`). Kill-switch `SWARMERY_AUTOVERIFY=0`. |
| `internal/verify/prompt.go` | Verifier prompt template (below). |
| `internal/verify/verdict.go` | Verdict parser — Fusion FN-8004 rules: scan backward for `VERDICT: PASS|FAIL|INCONCLUSIVE`; collect reason bullets on both sides of the verdict line; track code fences so diff output can't shadow it; missing/garbled → `inconclusive` (verification's fail-safe differs from merge review: we must NOT spawn fixes on parser ambiguity). |
| `internal/api/verify.go` | `POST /api/tasks/{id}/verify` (manual re-run, 202 + async seam idiom); wire auto-trigger. |

### Trigger

Dispatcher exit handler (Phase 3 `service.go`) calls `verify.Poke(taskID)` when a dispatched task lands `in_review` **without** a sentinel exit. Manual endpoint covers non-dispatched/legacy tasks.

### Flow (`VerifyTask`)

1. Gate: kill-switch; task exists, has worktree; single-flight.
2. `tree_hash = git -C <worktree> rev-parse HEAD^{tree}`; cache hit for (tree_hash, task_id) → stamp cached verdict, skip run (record a `verification_runs` row with `detail='cache'`).
3. Insert `running` row; spawn verifier (read-only prompt below); parse verdict.
4. Stamp `tasks.verify_verdict` + `verify_detail` (emit `task_updated`); insert cache row on pass/fail (never cache `inconclusive`).
5. On `fail`: root task = follow the fix chain to its origin (fix tasks carry `source='verify-fix'` and `external_id=<root task id>`); if root `retry_count` < 3 → increment root, create fix task in `todo` with prompt = original prompt + `## Verification failed\n` + reasons + same `file_scope`/`model`, `dependencies=[]`; else → root and current task `paused=1`, `dispatch_error='verify retry budget exhausted'`.
6. Dedup: an existing non-terminal fix task for the same root (query by `source+external_id`, `board_column NOT IN (done, archived)`) → reuse, don't create (Fusion R22).

### Verifier prompt (template, verbatim skeleton)

```
You are a read-only verification agent. You are in a git worktree containing completed work for this task.
TASK: {title}
ACCEPTANCE CRITERIA / ORIGINAL CONTRACT:
{prompt}

Rules:
- READ ONLY: you may run builds/tests/linters and read any file; you MUST NOT edit files, commit, or mutate git state.
- Judge only whether the acceptance criteria are met by the work on this branch (diff vs {startPoint}).
- Behavioral criteria default to FAIL unless you can confirm the behavior by running the relevant command/test here.
- If you cannot run what's needed to conclude (missing deps, broken env), the answer is INCONCLUSIVE — not FAIL.
End your reply with reason bullets and a final line exactly: VERDICT: PASS | FAIL | INCONCLUSIVE
```

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/auto-verify off fresh main (Phases 1–3 merged). Work only inside tools/swarmery/.

Read first:
- Phase doc phase-6-auto-verification.md + plan/DESIGN.md §4.6 in …/2026/07/24/fusion-inspired-orchestration/plan/.
- tools/swarmery/internal/improve/runner.go (Runner idiom), internal/provision/service.go (heal/single-flight), internal/dispatch/service.go (exit hook to extend).
- External reference: /Volumes/Work/Fusion/packages/engine/src/merger-ai-prompts.ts lines 43–159 (backward verdict parsing with fence tracking).

Tasks:
1. Migration 0026_verification.sql + store helpers (insert/update runs, cache get/put, fix-chain root lookup by source/external_id).
2. internal/verify package per the file table; verdict.go implements backward scan + both-sides reasons + fence tracking + garbled→inconclusive; exhaustive parser unit tests (verdict at end, mid-fence decoy, reasons above, reasons below, missing verdict, mixed case).
3. Service flow steps 1–6 exactly; unit tests with stub Runner: cache hit skips spawn (assert zero Runner calls), fail→fix creation with budget, budget exhaustion→paused, fix dedup, inconclusive→no fix + not cached, reaper, heal.
4. Dispatcher hook + POST /api/tasks/{id}/verify (202, requireLocalOrigin).
5. cd tools/swarmery && make test race-clean, verify package ≥85% coverage; bash scripts/scan-flavor.sh ✓ clean.

Report back: files, parser test matrix, coverage, deviations.
```

## Acceptance criteria

- [ ] Dispatched task finishing without sentinel gets a verdict stamped within one verifier run; card badge (Phase 4) reflects it.
- [ ] Re-verify with unchanged tree → cache hit, zero Runner spawns (stub-asserted + observed live via `verification_runs.detail='cache'`).
- [ ] FAIL creates exactly one fix task per root at a time; third failure pauses the chain with `verify retry budget exhausted`.
- [ ] INCONCLUSIVE (e.g. verifier killed by timeout) stamps amber verdict, creates nothing, is not cached.
- [ ] Run stuck `running` > 2h is reaped to `error` and the task stamped `inconclusive`.
- [ ] `SWARMERY_AUTOVERIFY=0` disables auto-trigger (manual endpoint still works); `make test` green race-clean; floor holds; scan-flavor ✓.
