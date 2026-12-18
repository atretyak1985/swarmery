# Phase 7 — Routines (Scheduled Automation)

**Repo:** `/Volumes/Work/swarmery` (daemon + small web page)
**Branch:** `feat/routines` (from fresh `main`)
**Depends on:** — (parallel with Phase 6; `create-task` step benefits from Phase 1)
**Estimate:** 1.5 d

## Objective

Cron/webhook/manual-triggered routines with typed steps (`command | ai-prompt | create-task`), catch-up policy and pruned run history — Fusion's `routine.ts`/`routine-scheduler.ts` model reduced to our needs. First consumers: nightly advisor re-run, weekly `deps-check`, architecture-map staleness refresh.

## Design

### Migration `internal/store/migrations/0027_routines.sql`

```sql
CREATE TABLE routines (
  id TEXT PRIMARY KEY,              -- "R-" + 6-char base36
  project_id TEXT,                  -- NULL = global
  name TEXT NOT NULL,
  cron_expr TEXT,                   -- NULL = manual/webhook-only
  enabled INTEGER NOT NULL DEFAULT 1,
  catch_up TEXT NOT NULL DEFAULT 'skip',   -- run_one|skip
  steps TEXT NOT NULL,              -- JSON array, see below
  webhook_token TEXT,               -- non-null enables POST trigger
  timeout_sec INTEGER NOT NULL DEFAULT 900,
  created_at TEXT NOT NULL, updated_at TEXT NOT NULL,
  last_run_at TEXT, next_run_at TEXT
);
CREATE TABLE routine_runs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  routine_id TEXT NOT NULL,
  trigger TEXT NOT NULL,            -- cron|manual|webhook
  status TEXT NOT NULL,             -- running|ok|failed|timeout
  detail TEXT,                      -- per-step results JSON (truncated 8KB)
  started_at TEXT NOT NULL, finished_at TEXT
);
CREATE INDEX idx_routine_runs ON routine_runs(routine_id, started_at DESC);
```

Step JSON: `{"type":"command","name":"...","command":"...","timeoutSec":300,"continueOnFailure":false}` | `{"type":"ai-prompt","name":"...","prompt":"...","model":"...?"}` | `{"type":"create-task","name":"...","taskTitle":"...","taskPrompt":"...","boardColumn":"triage"}`.

### Files

| File | Responsibility |
|---|---|
| `internal/routines/scheduler.go` | 60s ticker + re-entrance guard; due = `enabled AND cron_expr != '' AND next_run_at <= now`; catch-up: multiple missed → `run_one` runs once / `skip` just advances `next_run_at`. Cron parse: `github.com/robfig/cron/v3` (standard 5-field, `cron.ParseStandard`). Recompute `next_run_at` on save + after each run. |
| `internal/routines/executor.go` | Sequential steps; per-step timeout; `continueOnFailure`; `command` → `exec.CommandContext` cwd = project path (global → daemon cwd); `ai-prompt` → headless `claude -p` via a `Runner` interface (improve idiom), cwd = project path; `create-task` → store `CreateTask`. Whole-run timeout `timeout_sec`. Prune: keep newest 50 runs per routine after each insert. |
| `internal/routines/*_test.go` | Stub Runner + stub clock (`Now func() time.Time` field); due-computation, catch-up, step matrix, prune, webhook token. |
| `internal/api/routines.go` | `GET/POST /api/routines`, `PATCH/DELETE /api/routines/{id}`, `POST /api/routines/{id}/run` (manual, 202), `POST /api/hooks/routine/{id}/{token}` (webhook — token in path, constant-time compare, NO requireLocalOrigin but token-gated), `GET /api/routines/{id}/runs`. |
| `web/src/pages/Routines.tsx` | List (name, scope, cron human-readable, enabled toggle, last/next run, last status dot) + editor drawer (name, cron with validation feedback, steps builder for the three types) + run history expandable. Route: global `/routines` + reuse scoped inside `/p/{slug}` (Phase 4 layout accepts extra entries — add `Routines` to the workspace sidebar). |

### Guardrails

- `SWARMERY_ROUTINES=0` kill-switch; startup heal (`running` rows → `failed('daemon restart')`).
- Max 1 concurrent run per routine (single-flight); global cap 2 concurrent routine runs (semaphore) so a burst can't starve dispatch.
- `ai-prompt` runs are normal sessions → they show up in Sessions/analytics automatically (no extra wiring).

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/routines off fresh main. Daemon work in tools/swarmery/, UI in tools/swarmery/web/.

Read first:
- Phase doc phase-7-routines.md in …/2026/07/24/fusion-inspired-orchestration/plan/ (schema + step semantics are normative).
- tools/swarmery/internal/improve/runner.go (Runner idiom), internal/provision/service.go (heal/single-flight/kill-switch), internal/api/routes.go, an existing list+drawer page in web/src/pages for UI idiom.
- External reference: /Volumes/Work/Fusion/packages/core/src/routine.ts + /Volumes/Work/Fusion/packages/engine/src/routine-scheduler.ts (catch-up + due-query shape).

Tasks:
1. Migration 0027_routines.sql + store helpers (CRUD, due query, run insert + prune-to-50, heal).
2. go get github.com/robfig/cron/v3; scheduler.go + executor.go per file table, with injectable clock and Runner; tests: due/catch-up (run_one vs skip with 3 missed slots), each step type, continueOnFailure, per-step + whole-run timeout, prune, single-flight, global cap.
3. API per file table; webhook uses constant-time token compare and returns 202; invalid token → 404 (not 403 — don't confirm existence).
4. Routines.tsx per spec + workspace sidebar entry + mocks; npm run build green.
5. Seed nothing — but the PR description must include curl examples creating the three canonical routines (nightly advisor re-run calling POST /api/retro/advise via command step with curl; weekly deps-check ai-prompt; architecture staleness ai-prompt).
6. cd tools/swarmery && make test race-clean, routines ≥80% coverage; bash scripts/scan-flavor.sh ✓ clean.

Report back: files, test matrix, curl examples used, deviations.
```

## Acceptance criteria

- [ ] Routine with `* * * * *` fires within 60s of its slot; `run_one` after downtime runs exactly once; `skip` only advances `next_run_at`.
- [ ] All three step types execute; `ai-prompt` run appears as a normal session in the dashboard; `create-task` lands a Triage card.
- [ ] Webhook `POST /api/hooks/routine/{id}/{token}` triggers (202) with the right token, 404 with a wrong one.
- [ ] Run history capped at 50; interrupted run heals to `failed` on restart; `SWARMERY_ROUTINES=0` disables the ticker.
- [ ] UI lists/creates/edits/toggles routines and shows run history; `make test` + `npm run build` green; scan-flavor ✓.
