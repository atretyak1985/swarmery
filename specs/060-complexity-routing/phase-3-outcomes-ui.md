# Phase 3 — Outcome join, API and UI
Status: Done

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/complexity-routing` · **Depends on:** Phase 2 · **Estimate:** 3–4 h

## Goal

Make shadow data readable: fill each `route_decisions` row's outcome, verify
status and cost once its run is terminal; serve a per-tier report; show the
route pick on the task card and a Routing section beside forecast calibration.

## Files to Create / Files to Modify

Create:
- `tools/swarmery/internal/route/settle.go` + `settle_test.go` — `Settle(db) (n int, err error)`
- `tools/swarmery/internal/route/report.go` + `report_test.go` — `Report(db, surface string, days int) (ReportResult, error)`
- `tools/swarmery/internal/api/route.go` + `route_test.go` — `GET /api/route/report`, `GET /api/route/decision?subject=`
- `tools/swarmery/web/src/pages/RoutingReport.tsx` (+ `.test.tsx`)

Modify:
- `tools/swarmery/internal/api/routes.go` — register both routes next to `GET /api/calibration` (`routes.go:136`)
- `tools/swarmery/web/src/pages/LessonsCalibration.tsx` — link/tab to the Routing report
- `tools/swarmery/web/src/workspace/task/RunConfig.tsx` — a read-only "Route" line: tier, pick, `won_rung`, reasons on hover

## Implementation Details

**Settle (pull, not hooks).** Rows with `outcome IS NULL` are settled lazily,
bounded to 500 per call, at the start of each report request and once on
daemon start. No new hooks in dispatch/verify/actuals — one query per surface:

- dispatch: `subject='task:<id>'` → `tasks.state` terminal (`done`, `failed`,
  `blocked`, `review`) ⇒ `outcome=state`; latest `verification_runs.status`
  for the task in (`pass`,`fail`,`inconclusive`) ⇒ `verify_status`; cost =
  `SUM(turns.cost_usd)` over sessions whose uuid = `session_uuid`.
- phaserun: `phase_actuals` row with the same `session_uuid` ⇒ `outcome`,
  `verify_verdict`, `cost_usd` copied as-is.
- Non-terminal ⇒ leave NULL. NULL cost stays NULL (unknown ≠ 0).

**Report.** Grouped by `(surface, tier)` and, separately, by `(surface,
used_model)`. Per group: `n`, failure rate (`outcome` in failed/blocked/partial
or `verify_status='fail'`), mean and p90 cost, and `agree` = share of rows
where `pick_model == used_model` (normalise with `planning.ResolveModel`).
Groups with `n < calibration.MinSamples` are **not returned**; the result
carries `hiddenGroups` instead — same rule as `internal/calibration`.

**"Would it have been cheaper/safer" view.** For shadow rows where pick ≠ used,
list the two cells side by side: e.g. "tier S, picked haiku, ran sonnet: 43
runs, 2% fail, $0.21 mean". This is the evidence phase 4's flip relies on.

**UI.** `RoutingReport.tsx`: two tables (by tier, by model), empty state
"Not enough runs yet (n < 20 per group)" when everything is hidden. Tokens
from the existing design system; no new colours. RunConfig line reads
`Route: M · sonnet/medium · standard (shadow — card model won)`.

## Copy-paste Agent Prompt

```text
Repo: /Volumes/Work/swarmery  Branch: feat/complexity-routing (phase 2 in it)
Plan dir: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/09/27/complexity-routing/plan/

Read first:
- this phase doc
- tools/swarmery/internal/calibration/calibration.go (MinSamples gate, hidden groups)
- tools/swarmery/internal/api/routes.go ~130-140 and the calibration handler
- tools/swarmery/web/src/pages/LessonsCalibration.tsx (page idiom, fetch hooks)
- tools/swarmery/web/src/workspace/task/RunConfig.tsx
Formatter for web/ is biome — NEVER run npx prettier there (it breaks the glossary drift test).

Tasks:
1. route/settle.go + tests: dispatch row settles from tasks/verification_runs/turns; phase row from
   phase_actuals; non-terminal stays NULL; NULL cost stays NULL; 500-row bound.
2. route/report.go + tests: grouping, failure-rate definition, agree, n<20 hidden.
3. api/route.go + tests; register in routes.go; call Settle at report start and once on daemon start.
4. RoutingReport.tsx + test (renders tables; renders empty state when all hidden); link from LessonsCalibration.
5. RunConfig route line + test.

Verify (paste output):
- go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/route/ ./internal/api/ -run 'Route|Settle|Report'
- npm --prefix /Volumes/Work/swarmery/tools/swarmery/web run build
- npm --prefix /Volumes/Work/swarmery/tools/swarmery/web test -- --run RoutingReport RunConfig

TICK CONTRACT: at start flip `Status:` to `In progress`. The moment a task's
verification passes, edit THIS phase doc and flip each Acceptance Criteria box it
satisfies `- [ ]` → `- [x]`, one edit per task, never batched. When the last box is
ticked fill `## Completion Report` (what shipped, commits, verification output,
deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines).

Report back: files, test/build output, a screenshot path of the report page if the dev server runs. Do not push.
```

## Dependencies

Phase 2 (`route_decisions` rows exist). Independent of phase 4.

## Acceptance Criteria

- [x] Settle fills terminal rows on both surfaces and leaves others NULL — `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/route/ -run TestSettle` exits 0
- [x] Report hides groups with n < 20 and computes failure rate/agree as specified — `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/route/ -run TestReport` exits 0
- [x] `GET /api/route/report` and `GET /api/route/decision` registered and tested — `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/api/ -run TestRoute` exits 0
- [x] Web build passes with the new page — `npm --prefix /Volumes/Work/swarmery/tools/swarmery/web run build` exits 0
- [x] Report page and RunConfig route line tests pass — inside `tools/swarmery/web`, after `npm i --no-save vitest jsdom @testing-library/react @testing-library/dom`, `npx vitest run RoutingReport RunConfig` exits 0 (reworded by the orchestrator: web ships no `test` npm script, the original `npm test -- --run …` form could never exit 0; re-run by the orchestrator on the merged branch → `Test Files 2 passed (2) · Tests 22 passed (22)`)

## Notes

Settle is pull-based on purpose: three terminal paths (dispatch finish*,
verify finishRun, actuals OnRecorded) would each need a hook, and a missed one
is a silent NULL forever. One idempotent query per surface cannot miss.

## Forecast

```yaml
kind: prior
written_at: 2026-09-27T21:00:00Z
areas: [internal/route, internal/api, web/src]
files: [tools/swarmery/internal/route/settle.go, tools/swarmery/internal/route/report.go, tools/swarmery/internal/api/route.go, tools/swarmery/web/src/pages/RoutingReport.tsx]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["tasks.state terminal set differs from the one assumed", "turns cost join by session uuid misses multi-stage runs"]
confidence: 0.6
```

```yaml
kind: posterior
written_at: 2026-09-28T09:40:00Z
areas: [internal/route, internal/api, cmd/swarmery, web/src]
files: [tools/swarmery/internal/route/settle.go, tools/swarmery/internal/route/report.go, tools/swarmery/internal/api/route.go, tools/swarmery/internal/api/routes.go, tools/swarmery/cmd/swarmery/main.go, tools/swarmery/web/src/api/route.ts, tools/swarmery/web/src/pages/RoutingReport.tsx, tools/swarmery/web/src/pages/LessonsCalibration.tsx, tools/swarmery/web/src/workspace/task/RunConfig.tsx, tools/swarmery/web/src/workspace/TaskModal.tsx]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["tasks has no `state` column — terminal set must be derived from status/board_column/paused/dispatch_error (confirmed by reading 0001/0024 + dispatch finish*)", "route cannot import calibration (calibration → surprise → actuals → verify → phaserun → route is a cycle); MinSamples must be mirrored + pinned by a test", "web has no `test` npm script, so the literal verify command 3 cannot exit 0 without adding a runner", "verification lands AFTER a card reaches in_review, so a one-shot settle would freeze verify_status NULL — needs a refresh window", "multi-stage dispatch cost: stages 2+ mint their own sessions; cost from the first session only undercounts"]
confidence: 0.55
```

## Completion Report

**Shipped** — commit `74031781` on worktree branch `worktree-agent-aa185c1cb84183b5a` (ff'd from `feat/complexity-routing` @ eec509c0; not pushed). 15 files, +2081/−7.
- `internal/route/settle.go` (+test): `Settle(db)` — pull-based, ≤500 rows/call, NULL rows first then newest. Dispatch: outcome from `tasks.status/board_column/paused/dispatch_error` (done | review | failed = review+dispatch_error | blocked = paused+error | cancelled; requeued/running stay NULL), verdict = latest pass/fail/inconclusive `verification_runs` on `target_key=subject` inside the run's window, cost = `SUM(turns.cost_usd)` of the first session (NULL stays NULL). Phaserun: `phase_actuals` outcome (blank → run_state), verdict, cost as-is. `superseded`/`deleted` for replaced or vanished subjects.
- `internal/route/report.go` (+test): `Report(db, surface, days)` — by (surface,tier), (surface, model that ran), divergent shadow cells (surface,tier,pick,ran) each with `pickRan` (the cell where the pick itself ran). Failure = failed/blocked/partial or verify fail; agree = normalised pick==used; mean + nearest-rank p90 over known costs; n<20 hidden with counts. `LatestDecision(db, subject)`.
- `internal/api/route.go` (+test), `routes.go`: `GET /api/route/report` (settles first), `GET /api/route/decision` (404 when none, 400 on bad subject/surface/days). `cmd/swarmery/main.go`: one Settle at daemon start.
- Web: `api/route.ts`, `pages/RoutingReport.tsx` (+test), Routing tab in `LessonsCalibration.tsx`, read-only route line (reasons on hover) in `RunConfig.tsx` (+test), `TaskModal.tsx` passes `taskId`.

**Verification**
- `go test ./internal/route/ ./internal/api/ -run 'Route|Settle|Report'` → `ok route 5.972s`, `ok api 7.579s`; `go vet` route/api/cmd clean; route coverage 95.1%.
- `npm run build` → `✓ built in 5.22s` (tsc clean).
- `npm test -- --run RoutingReport RunConfig` → **`npm error Missing script: "test"`** (web ships no test script). Documented equivalent `npx vitest run RoutingReport RunConfig` → `Test Files 2 passed (2) · Tests 22 passed (22)`. Criterion 5 left UNTICKED: its literal command cannot exit 0 without adding a runner to package.json, which is out of scope.
- `biome check` on the 7 web files: clean.

**Where reality diverged**
- `tasks.state` does not exist — the terminal set is derived from status/board_column/paused/dispatch_error (prior's first risk, confirmed).
- `route` cannot import `calibration` (cycle via surprise→actuals→verify→phaserun→route): `route.MinSamples=20` copied and pinned by `TestRouteMinSamplesMatchesCalibration`.
- Agree normalises with `modelid.Family` (knows haiku) instead of `planning.ResolveModel` (doesn't, and would pull planning's deps into route).
- Added a 7-day refresh window: verification lands after in_review, so a one-shot settle froze verify_status NULL.
- Added `superseded`/`deleted` outcomes so permanently-unsettleable rows cannot starve the 500-row batch; the report ignores them unless they carry a pass/fail verdict.
- Out-of-list files touched: `cmd/swarmery/main.go` (start-up Settle), `web/src/api/route.ts` (client), `TaskModal.tsx` (one prop).

**Deferred / known limits** — multi-stage dispatch cost counts stage 1's session only; state transitions between two Settle calls (e.g. blocked→resumed) are seen as `superseded`; no screenshot (dev server not run).

**Blocked calls** — one: `git -C <worktree> diff …` refused by the worktree-isolation guard; re-ran as plain `git diff` from the worktree.

**Delegation cost** — none; leaf mode, no subagents.

**Orchestrator note (phase 5 merge)** — criterion 5 reworded to the vitest form and ticked by the orchestrator after re-running it on the merged `feat/complexity-routing` (22/22 passed); Status flipped to Done. All five criteria re-verified on the merged branch, not taken on the executor's word.

**What would have made this cheaper** — a phase doc that named the real `tasks` columns and the web test runner instead of an assumed `tasks.state` and an `npm test` script that does not exist.
