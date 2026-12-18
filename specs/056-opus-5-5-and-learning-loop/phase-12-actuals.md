# Phase 12 — Actuals extraction

**Covers:** SC-22

## Context

- numstat parsing exists in `internal/improve/apply.go:256-278` (staged tree); phase runs work on a branch in a daemon worktree (`internal/worktree`, `internal/phaserun/service.go`), so the run branch vs its base commit gives the real change set.
- Outcome: `internal/phasediag/outcome.go`; verify verdict: `internal/verify`; duration/cost: `turns` (accurate after phase 1); continuations and fallbacks: phases 3–4 (record when present, null otherwise).
- Test behaviour: `test_run` events (trajeval).

## Steps

- [x] **12.1** Extract numstat parsing into a shared helper (e.g. `internal/gitstat`), reuse from improve.
- [x] **12.2** On phase-run end, compute and store `phase_actuals(phase_run_id, files_json, areas_json, lines_added, lines_removed, size_band, duration_s, cost_usd, outcome, verify_verdict, test_failures_unexpected, continuations, model_fallback)`. Areas = top-level directories (configurable depth per project in `project.json`).
- [x] **12.3** "Unexpected test failure" = a test_run failure in a file/area not listed in the forecast risks or areas.
- [x] **12.4** Backfill command for past phase runs that still have their branches (best-effort).
- [x] **12.5** Tests with a temp git repo fixture.

## Agent prompt

> In /Volumes/Work/swarmery/tools/swarmery, record what a phase run actually
> did, deterministically, as specified in steps 12.1–12.5. No LLM calls. Done
> means: temp-repo fixture tests pass, improve still green after the helper
> extraction, `make test` green, coverage floor held.

## Acceptance criteria

- [x] Fixture run produces a `phase_actuals` row with correct files, bands, outcome.

## Forecast

```yaml
kind: posterior
written_at: 2026-09-23T14:40:00Z
areas: [tools/swarmery/internal/gitstat, tools/swarmery/internal/actuals, tools/swarmery/internal/improve, tools/swarmery/internal/phaserun, tools/swarmery/internal/store, tools/swarmery/internal/wsingest, tools/swarmery/cmd/swarmery, overlays/_schema]
files: [tools/swarmery/internal/gitstat/*.go, tools/swarmery/internal/actuals/*.go, tools/swarmery/internal/improve/apply.go, tools/swarmery/internal/phaserun/service.go, tools/swarmery/internal/store/migrations/0081_phase_actuals.sql, tools/swarmery/internal/wsingest/epics.go, tools/swarmery/cmd/swarmery/main.go, overlays/_schema/project.schema.json]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["no phase_runs table exists — a run's identity is epic_phases.id + run_session_uuid, so phase_run_id becomes session_uuid", "transcript ingest lags the process exit, so cost/tests/model fields need a settle-delay recompute", "verify_verdict on epic_phases is not reset per run — must attribute via verification_runs started after run_started_at", "area vocabulary (repo-root depth) differs from forecast areas written relative to a sub-module", "phaserun tests must stay hermetic — actuals behind a nil-able seam"]
confidence: 0.65
```

## Completion Report

All five steps shipped; commit `5d119a4` on `swarm/plan-546` (base `d814fdd`).

**What shipped**
- `internal/gitstat` (new): shared numstat parser (`ParseNumstat`, `Totals`, `Paths`); `internal/improve/apply.go` now calls it, and the improve tests passed without changes (12.1).
- `internal/actuals` (new) + `migrations/0081_phase_actuals.sql`. When a run ends, it records one row per run, keyed on the run's session uuid and indexed on `phase_id`, with no FK. It stores files and areas (git numstat of the run branch vs its start point), line counts, the phase-10 size band, duration, cost (turns), outcome (phasediag), verify verdict, test failures + unexpected ones, continuations (run_events) and model fallback (`modelid.IsFallback`). NULL means unknown. Wired into `phaserun/service.go` and `adopt.go`, advisory only: failures are logged and panics are swallowed. A second pass runs 2 minutes later and picks up transcript data that was ingested late (12.2).
- Area depth: a new `learning.areaDepth` in `overlays/_schema/project.schema.json`, default 2.
- A test failure counts as unexpected (12.3) when the file or area it points to is not in the forecast's areas, files or risks. The count is NULL when the phase has no forecast.
- `swarmery actuals backfill [--force] [--dry-run] [--verbose]` records past runs on a best-effort basis and counts skipped runs by reason (12.4).
- 16 tests in `actuals` built on a temp git repo, plus tests for `gitstat`, the migration, the hook order and the wsingest orphan sweep (12.5).

**Verification (controller re-ran)**
- `go build ./...` and `go vet ./...` were clean. `go test` passed for actuals, gitstat, improve, phaserun, store, wsingest and api.
- Acceptance: `TestRecordFixtureRun` PASS. Files `README.md` +1/−1, `assets/logo.png` binary, `internal/store/a.go` +30. The `.swarmery/` doc and a post-branch commit on `main` are correctly left out. Band S, outcome completed, verdict pass.
- Executor: full `go test ./...` green (known flake `TestRunReportsATimeoutAsSuch` passed with -count=3). Gated coverage 82.4% (floor 70), with `actuals` at 86.6%.

**Deviations**
- There is no `phase_run_id` because there is no phase_runs table. A run is identified by `session_uuid`, and `phase_id` joins it to forecasts.
- The verify verdict comes from the verification run started during this run. `epic_phases.verify_verdict` is never reset, so it can hold the previous run's verdict.
- Two extra columns: `test_failures` and `source` (run-end / run-end-settled / backfill).
- Plan runs record nothing, because they have no per-phase run to measure.
- An exemption was added in `api/session_pending.go` for the new `session_uuid` column. The guard test flagged the column, which is correct.

**Where reality diverged:** the posterior predicted L / 90m-4h / done. That held. The main surprise was the missing phase_runs table.

**[LOW-CONFIDENCE]**
- The test-output patterns for placing a failure were checked only against made-up output.
- The 2-minute settle delay is a guess.
- The hook is covered only by stubbed tests. One real phase run under the rebuilt daemon, followed by reading its `phase_actuals` row, would confirm all three.

**Found:** at the default area depth of 2, every swarmery change falls into the single area `tools/swarmery`. Setting `learning.areaDepth: 4` in this repo's `.claude/project.json` would fix that (not changed, because it's outside the phase). `internal/api/tasks_diff.go` still has its own lenient numstat parser.

**Blocked calls:** the executor had two git commands refused by the worktree guard (`git -C`, then `cd && git`); it re-ran the first from the root and dropped the second.

**Delegation cost:** 1 implementer, 306k tokens, 154 tool calls, ~21 min, plus 1 reviewer (see ledger).

**What would have made this cheaper:** the plan naming the real run identity (session uuid on epic_phases), not a nonexistent `phase_run_id`.
