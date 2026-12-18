# Phase 3 — Dispatcher

**Repo:** `/Volumes/Work/swarmery` (all work in `tools/swarmery/`)
**Branch:** `feat/dispatcher` (from fresh `main`, after Phases 1+2 merge)
**Depends on:** Phase 1 (task columns/API), Phase 2 (`internal/worktree`)
**Estimate:** 2 d

## Objective

The daemon picks Todo tasks and runs each as a real headless Claude Code session inside a `swarm/<task-id>` worktree, with Fusion's scheduler safety (DESIGN.md §4.1, §4.4): concurrency gates, file-scope overlap blocking, event-driven scheduling with poll fallback, two pause flags, sentinel exit contract, and explicit task↔session linkage.

## Step 0 — gating spike (30 min, do first)

Verify headless session-id control on this machine:

```bash
cd /tmp && mkdir -p sw-spike && cd sw-spike && git init -q
UUID=$(uuidgen | tr 'A-Z' 'a-z')
claude -p "Reply with the word ok and nothing else." --session-id "$UUID"
ls ~/.claude/projects/*sw-spike*/"$UUID".jsonl
```

- **Confirmed** (file exists with our UUID) → primary link path: dispatcher pre-generates the UUID, stores it in `tasks.session_id` + `task_sessions(link_source='explicit')` before spawn.
- **Not supported** → fallback: after spawn, poll `sessions` for a new row whose `cwd` == the task worktree path and `started_at` ≥ spawn time; bind on first match. Implement whichever the spike proves; record the result in the PR description.

## Design

### Files

| File | Responsibility |
|---|---|
| `internal/dispatch/config.go` | `Config{MaxConcurrent(2), MaxWorktrees(4), PollInterval(15s), RunTimeout(45m)}` from env `SWARMERY_MAX_CONCURRENT`, `SWARMERY_MAX_WORKTREES`, `SWARMERY_DISPATCH` (=0 kill-switch), `SWARMERY_DISPATCH_TIMEOUT_MIN`. |
| `internal/dispatch/runner.go` | `Runner` interface `Start(ctx, RunSpec) (*Run, error)`; `ClaudeRunner` builds `claude -p <prompt> --session-id <uuid> [--model <m>]`, cwd=worktree, env passthrough; mirrors `internal/improve/runner.go`. |
| `internal/dispatch/service.go` | `Service`: `Schedule()` (re-entrant-guarded), pick logic, gates, spawn, exit handling, `Poke()` for event fast-path, startup heal. |
| `internal/dispatch/overlap.go` | `pathsOverlap(a, b []string) bool` — prefix/glob overlap of file scopes. |
| `internal/dispatch/prompt.go` | Prompt assembly: task prompt + sentinel/trailer contract block (verbatim below). |
| `internal/dispatch/*_test.go` | Stub Runner + stub worktree.Git; every gate unit-tested. |
| `internal/api/dispatch.go` | `POST /api/dispatch/pause` `{scope: "global"|"project", projectId?, paused: bool}`; `GET /api/dispatch` status (slots, active, paused flags). Wire `Poke()` into task create/patch handlers (Phase 1). |
| `internal/store/migrations/0025_dispatch_state.sql` | `dispatch_pause(scope TEXT PRIMARY KEY, paused INTEGER, updated_at TEXT)` (rows: `global`, `project:<id>`). |

### Pick logic (`Schedule()`, one pass)

1. Kill-switch / global pause / project pause → return.
2. Candidates: `board_column='todo' AND paused=0 AND user_paused=0`, dependencies all in `done|archived` (single query + in-memory dep check).
3. Order: priority (`urgent>high>normal>low`) → `created_at` asc → id.
4. Gates per candidate: active runs < MaxConcurrent; live worktrees < MaxWorktrees; `pathsOverlap(candidate.FileScope, union of active tasks' FileScope)` == false. Empty file_scope = overlaps everything except other empties in the same repo? **No** — Fusion treats undeclared scope as global: empty scope conflicts with any active task in the same project (conservative).
5. Admit: worktree.Acquire → set `branch`, `worktree_path`, generate session UUID, write `session_id` + `task_sessions(explicit)`, move to `in_progress` (emit `task_updated`), Runner.Start.
6. On process exit: exit 0 → `in_review`; nonzero/timeout → `dispatch_error` set, stay `in_progress`→`in_review` with error surfaced; killed by timeout → same + `retry_count` untouched (verification, Phase 6, owns retries). Always release the slot; keep the worktree (verification and the user need it; Remove happens on `done`/`archived` transition — add that hook to `UpdateTask` flow via a dispatcher callback).
7. Sentinel handling: if the session's last assistant text (fetch via store: last turn of the linked session) starts with `PREMISE STALE:`, `NO-OP:`, `NOOP:`, `DUPLICATE:`, or `REDUNDANT:` → move straight to `done`, `result_note` = that line, remove worktree. If it contains `BLOCKED:` → `todo` + `paused=1` + `dispatch_error` = the line.

### Scheduling triggers

- `Poke()` called from: task create, any patch that moves a task to `todo`/unpauses, run exit, pause toggle (Fusion FN-3895: dependency completion must poke, not wait for the sweep — call `Poke()` whenever a task enters `done`).
- Poll ticker (15s) as fallback; re-entrance guard (`atomic.Bool`), overlapping ticks skip.
- Startup heal: tasks in `in_progress` with no live PID/run → `todo` + `dispatch_error='daemon restart'` (provision heal idiom).

### Prompt contract block (append to every dispatched prompt — verbatim)

```
--- EXECUTION CONTRACT (swarmery dispatcher) ---
You are running unattended inside a dedicated git worktree on branch {branch}. Work ONLY here.
- Commit your work in logical increments. Every commit message MUST end with the trailer line:
  Swarm-Task-Id: {taskID}
- Stay within this file scope if declared: {fileScope}. If a required change falls outside it, stop and end with: BLOCKED: <what and why>.
- If you discover the requested work is already done on HEAD, do NOT redo it. End your reply with: PREMISE STALE: <evidence>.
- If no changes are needed, end with: NO-OP: <reason>. If this duplicates other tracked work, end with: DUPLICATE: <task-id>.
- If you are genuinely blocked, end with: BLOCKED: <reason>. Never fake completion by skipping the remaining work.
- Do not push, do not create PRs, do not switch branches.
--- END CONTRACT ---
```

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/dispatcher off fresh main (Phases 1+2 merged). Work only inside tools/swarmery/.

Read first:
- …/2026/07/24/fusion-inspired-orchestration/plan/phase-3-dispatcher.md (this spec — the pick logic and contract block are normative) and plan/DESIGN.md §4.1/§4.4.
- tools/swarmery/internal/improve/runner.go + internal/api/improve.go (Runner + async seam idiom).
- tools/swarmery/internal/provision/service.go (job heal, single-flight, kill-switch idioms).
- tools/swarmery/internal/worktree/ (Phase 2 API).
- tools/swarmery/internal/api/tasks.go + store tasks helpers (Phase 1).
- External reference: /Volumes/Work/Fusion/packages/engine/src/scheduler.ts (lines ~294-500: overlap + admission).

Tasks:
0. Run the Step-0 spike from the phase doc; record which link path (--session-id or cwd-match) is real. Implement that one.
1. Migration 0025_dispatch_state.sql + store helpers for pause rows.
2. internal/dispatch package per the file table: config, Runner (+ClaudeRunner), overlap.go (unit-test globs/prefixes/empty-scope-conservative), prompt.go (contract block verbatim, text/template), service.go with Schedule/Poke/startup-heal and the exact pick logic.
3. Exit + sentinel handling per spec (sentinels parsed from the linked session's last assistant turn via the store).
4. API: POST /api/dispatch/pause + GET /api/dispatch; Poke() wired into task create/patch/done paths; task_updated emitted on every dispatcher-driven transition.
5. Tests (stub Runner + stub Git): admission order; both pause flags; dep gating; overlap gate (incl. empty-scope conservative rule); MaxConcurrent/MaxWorktrees; exit-0 → in_review; timeout; each sentinel; startup heal; Poke re-entrance. Target ≥80% coverage for internal/dispatch.
6. cd tools/swarmery && make test (race-clean); bash scripts/scan-flavor.sh ✓ clean.

Report back: spike outcome, files, test list, coverage %, deviations with reasons.
```

## Acceptance criteria

- [ ] Spike outcome documented; task↔session link is explicit (`task_sessions.link_source='explicit'`) for dispatched runs.
- [ ] Manual e2e on a scratch repo project: POST task → PATCH to `todo` → within 2s (Poke, not poll) task is `in_progress`, worktree exists on `swarm/T-…`, a live Claude session appears in the dashboard; on exit task is `in_review`.
- [ ] Two todo tasks with overlapping `file_scope` → second stays `todo` until first releases; disjoint scopes run concurrently (bounded by MaxConcurrent=2).
- [ ] `SWARMERY_DISPATCH=0` + restart → nothing dispatches; `POST /api/dispatch/pause {"scope":"global","paused":true}` parks new admissions immediately.
- [ ] Sentinel replies route correctly (`PREMISE STALE` → done + note; `BLOCKED` → todo+paused+error).
- [ ] Daemon restart with a task stuck `in_progress` → healed to `todo` with `dispatch_error='daemon restart'`.
- [ ] `make test` green race-clean, dispatch coverage ≥80%, floor holds; `scan-flavor.sh` ✓ clean.
