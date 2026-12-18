# Phase 2 — Signals + shadow recording
Status: Done

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/complexity-routing` · **Depends on:** Phase 1 · **Estimate:** 3–4 h

## Goal

Every dispatched board card and every phase run computes its `route.Signals`,
calls `route.Decide`, and writes one `route_decisions` row. Nothing about the
spawn changes yet: in `shadow` the row is recorded with `applied=0`; in `off`
nothing is computed or written.

## Files to Create / Files to Modify

Create:
- `tools/swarmery/internal/store/migrations/0088_route_decisions.sql` (take the next free number if 0088 is taken; state it in the report)
- `tools/swarmery/internal/route/store.go` — `Record(db, Row) error`, `Row` struct (the one DB-touching file in the package; `Decide` stays pure)
- `tools/swarmery/internal/dispatch/route_signals.go` + `_test.go`
- `tools/swarmery/internal/phaserun/route_signals.go` + `_test.go`

Modify:
- `tools/swarmery/internal/dispatch/service.go` — in `resolvePlaybook`/run path, after the candidate is known, before the first spawn: compute signals, decide, record
- `tools/swarmery/internal/phaserun/service.go` — in `Start`, after the doc is read (near `resolveEffort`, `service.go:502`), compute, decide, record

## Implementation Details

Migration (header comment in the 0079/0083 style: why this number, why no FK):

```sql
CREATE TABLE IF NOT EXISTS route_decisions (
  id            INTEGER PRIMARY KEY,
  surface       TEXT    NOT NULL,             -- dispatch | phaserun
  subject       TEXT    NOT NULL,             -- 'task:<id>' | 'phase:<id>'
  session_uuid  TEXT    NOT NULL DEFAULT '',  -- first spawned session of the run
  mode          TEXT    NOT NULL,             -- shadow | active
  signals_json  TEXT    NOT NULL,
  score         INTEGER NOT NULL,
  tier          TEXT    NOT NULL,
  pick_model    TEXT    NOT NULL,
  pick_effort   TEXT    NOT NULL,
  pick_playbook TEXT    NOT NULL DEFAULT '',
  reasons_json  TEXT    NOT NULL DEFAULT '[]',
  applied       INTEGER NOT NULL DEFAULT 0,   -- 1 when the pick reached the spawn
  used_model    TEXT    NOT NULL DEFAULT '',  -- what actually ran
  used_effort   TEXT    NOT NULL DEFAULT '',
  used_playbook TEXT    NOT NULL DEFAULT '',
  won_rung      TEXT    NOT NULL DEFAULT '',  -- card | playbook | request | doc | route | env | default
  outcome       TEXT,                         -- filled by phase 3; NULL = unknown
  verify_status TEXT,
  cost_usd      REAL,
  outcome_at    TEXT,
  created_at    TEXT    NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_route_decisions_subject ON route_decisions(subject, id);
CREATE INDEX IF NOT EXISTS idx_route_decisions_created ON route_decisions(created_at);
```

Signals — dispatch (from the `candidate`, `service.go:340-360`):
- `PromptBytes = len(c.Prompt)`; `Deps = len(c.Dependencies)`
- `FileScope = len(c.FileScope)`, or `-1` when empty (unknown ≠ zero)
- `Areas` = distinct first-2-segment dirs of `c.FileScope` (`-1` when empty)
- `RiskPaths` = scope entries matching `migrations/`, `*.sql`, `auth`, `openapi`/`*.proto`, `go.mod`, `package.json`, `package-lock.json` (list lives in `route_signals.go`, one table)
- History: last 30 `tasks` of the same project with a terminal `verification_runs.status` in (`pass`,`fail`); `HistFailRate = fail/total`, `HistSamples = total`

Signals — phaserun:
- `ForecastSize`, `Areas`, `RiskPaths` from the phase's latest non-post-hoc `kind: prior` row in `phase_forecasts` (areas count; risks non-empty ⇒ `RiskPaths = risks`); no prior ⇒ `ForecastSize=""`, `Areas=-1`, `FileScope=-1`
- `Deps` from the phase's `depends_on` count in `epic_phases`
- History: last 30 `phase_actuals` of the same plan's project with `outcome` in (`completed`,`failed`,`partial`); failed+partial count as failures

Recording: `used_*` and `won_rung` hold what the EXISTING ladders chose (shadow never changes them) — this is what makes shadow comparable. A record failure is logged and never fails the run.

## Copy-paste Agent Prompt

```text
Repo: /Volumes/Work/swarmery  Branch: feat/complexity-routing (phase 1 merged into it)
Plan dir: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/09/27/complexity-routing/plan/

Read first:
- this phase doc (the SQL and the signal lists are the spec)
- tools/swarmery/internal/store/migrations/0079_phase_forecasts.sql and 0083_decisions.sql (header style, no-FK rationale)
- tools/swarmery/internal/dispatch/service.go 330-460 (candidate) and 925-1140 (resolvePlaybook, stage spawn, model precedence)
- tools/swarmery/internal/phaserun/service.go 355-440 (resolveModel/resolveEffort) and Start around 451-520
- tools/swarmery/internal/route/*.go (phase 1)

Tasks:
1. Add the migration (next free number; ls internal/store/migrations first).
2. Add route/store.go with Row + Record; unit-test against an in-memory store the way other store tests do.
3. dispatch/route_signals.go: signalsFor(candidate, db) + table tests (empty scope ⇒ -1, risk match, history n<5).
4. phaserun/route_signals.go: signalsForPhase(phaseID, db) + tests (no prior, post-hoc prior ignored, risks ⇒ RiskPaths).
5. Wire both call sites behind route.ModeFromEnv("SWARMERY_ROUTE_DISPATCH"/"SWARMERY_ROUTE_PHASERUN"):
   off ⇒ nothing; shadow ⇒ record with applied=0 and used_*/won_rung from the existing ladders.
   A test per surface proves a shadow run's argv (--model/--effort) is byte-identical to mode=off.

Verify (paste output):
- go -C /Volumes/Work/swarmery/tools/swarmery vet ./internal/route/ ./internal/dispatch/ ./internal/phaserun/ ./internal/store/
- go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/route/ ./internal/dispatch/ ./internal/store/
- go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/phaserun/ -run 'Route|Effort|Model|Start'
(Do NOT run make test: planrun TestHealStale hangs locally, pre-existing.)

TICK CONTRACT: at start flip `Status:` to `In progress`. The moment a task's
verification passes, edit THIS phase doc and flip each Acceptance Criteria box it
satisfies `- [ ]` → `- [x]`, one edit per task, never batched. When the last box is
ticked fill `## Completion Report` (what shipped, commits, verification output,
deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines).

Report back: migration number used, files, test output, commit sha. Do not push.
```

## Dependencies

Phase 1 (`route.Decide`, `route.ModeFromEnv`).

## Acceptance Criteria

- [x] Migration creates `route_decisions` with both indexes and no FOREIGN KEY — `grep -c "REFERENCES" <migration file>` prints 0 and `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/store/` exits 0
- [x] `route.Record` round-trips a row — `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/route/ -run TestRecord` exits 0
- [x] Dispatch signal extraction tested (unknown scope = -1, risk paths, history gate) — `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/dispatch/ -run TestRouteSignals` exits 0
- [x] Phase signal extraction tested (no prior, post-hoc ignored) — `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/phaserun/ -run TestRouteSignals` exits 0
- [x] Shadow leaves spawn argv identical to `off` on both surfaces — `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/dispatch/ ./internal/phaserun/ -run TestRouteShadowIsInert` exits 0
- [x] `off` writes no row; shadow writes exactly one per run with `applied=0` and non-empty `won_rung` — covered by `-run TestRouteRecording` in both packages, exits 0

## Notes

Signals are computed once per run (first stage), not per playbook stage.

## Forecast

```yaml
kind: prior
written_at: 2026-09-27T21:00:00Z
areas: [internal/route, internal/dispatch, internal/phaserun, internal/store]
files: [tools/swarmery/internal/store/migrations/0088_route_decisions.sql, tools/swarmery/internal/dispatch/service.go, tools/swarmery/internal/phaserun/service.go]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["migration slot collision", "phaserun history query joins across plan/project tables"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-09-27T20:57:27Z
areas: [internal/route, internal/dispatch, internal/phaserun, internal/store]
files: [tools/swarmery/internal/store/migrations/0088_route_decisions.sql, tools/swarmery/internal/route/store.go, tools/swarmery/internal/dispatch/route_signals.go, tools/swarmery/internal/phaserun/route_signals.go, tools/swarmery/internal/dispatch/service.go, tools/swarmery/internal/phaserun/service.go]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["won_rung is one column — effort rung not representable", "dispatch effort resolves inside ClaudeRunner, not on RunSpec", "tick contract may be blocked outside the worktree"]
confidence: 0.7
```

## Completion Report

_Transcribed into this doc by the orchestrating session from the executor's hand-back (the executor's own edit of this file was refused by the permission classifier)._

**Shipped:** commit `eec509c0` `feat(route): record shadow routing decisions for dispatch and phase runs` (parent `8a32fde5`), fast-forwarded into `feat/complexity-routing`. 9 files, +1389/−9. Migration **0088** (`origin/main` tops out at 0087 after a fresh fetch).

- Created: `internal/store/migrations/0088_route_decisions.sql` (no FK); `internal/route/store.go` (+test: `Row`, `Record`, rung names, `SubjectTask`/`SubjectPhase`); `internal/dispatch/route_signals.go` (+test: `signalsFor`, `riskRules`, `cardHistory`, `stageModel`, `recordRoute`); `internal/phaserun/route_signals.go` (+test: `signalsForPhase`, `applyPrior`, `phaseHistory`, `modelRung`, `recordRoute`).
- Modified: `internal/dispatch/service.go` (model ladder moved into `stageModel`, `recordRoute` in `admit` before spawn); `internal/phaserun/service.go` (`recordRoute` before spawn).

**Verification** (re-run by the orchestrator in the executor worktree):
- `go test -count=1 ./internal/route/ ./internal/dispatch/ ./internal/store/` → ok / ok / ok
- `go test -count=1 ./internal/phaserun/ -run 'Route|Effort|Model|Start'` → ok
- `grep -c REFERENCES 0088_route_decisions.sql` → 0
- Executor also: `go vet` on the four packages clean; full `./internal/phaserun/` ok; `go build ./...` clean; route coverage 98.7%.

**Deviations:**
- Phaserun records just before spawn (not beside `resolveEffort`), so a refused Start writes no row.
- `won_rung` holds the model rung only (one token); effort rung is not recorded.
- `active` behaves as shadow in this phase (warning, `mode='shadow'`, `applied=0`) — phase 4 replaces it.
- Unreadable `SWARMERY_ROUTE_POLICY` → logged, no row written.
- Dispatch history = each card's latest pass/fail verdict (inconclusive/error skipped); phaserun `FileScope` = prior's `files_json` count, empty ⇒ -1.
- Phaserun `created_at` uses the wall clock, not `s.clock()` (an extra read would shift the stepping test clock).

**Where reality diverged:** code went as forecast; the divergence was procedural — git on the named worktree and edits to this doc were both blocked, so the commit landed on the executor's own worktree branch and was fast-forwarded afterwards.

**Blocked calls:** 3 — `git -C <other worktree> status` (isolation guard); `git ls-tree origin/main …` and the edit of this doc (classifier, "Modify Shared Resources"). Worked around by committing in its own worktree and handing the doc text back.

**Delegation cost:** none (leaf run; ~13 min wall-clock).

**What would have made this cheaper:** launching the executor in the worktree that already holds the target branch, with the workspace plan dir allow-listed for edits.
