# Phase 1: continuation loop and engine effort measurement

**Repo:** `/Volumes/Work/swarmery` (read-only; `tools/swarmery` only if 1.4 changes a default) · **Branch:** `main`, or `chore/engine-effort-defaults` for 1.4 · **Depends on:** — · **Estimate:** 1 h once the runs exist
**Moved from:** opus-5-5-and-learning-loop 3.7 and 7.4

## Objective

Finish the two run-based measurements:
- **3.7:** the early-stop count after the continuation loop, over at least 5 real
  phase runs.
- **7.4:** whether phaserun's effort default (`high`) and verify's (`medium`) hold
  up, over at least 3 comparable runs per setting.

## Design

Baseline, from the archived phase 3 report: before the loop, 48 of 85 `done` runs
(56%) stopped early, and 29 of 34 (85%) in the last 30 days. After the loop,
2026-09-24: 4 runs, 0 early stops, all ending `blocked` with a named reason.

- **Early stop** = a run stamped `done` while its phase doc still has unticked
  criteria. After the loop, a healthy run ends `done` with everything ticked, or
  `blocked`/`partial` with a reason.
- **Runs after the loop:** `phase_actuals` rows with `computed_at >=
  '2026-09-24T08:11Z'` (one row per run). Join `epic_phases` for `run_effort` and
  the criteria counts.
- **Comparable runs for 7.4:** runs that were not stopped by the environment. That
  excludes a `blocked` whose reason names a missing env var, a deploy, hardware or
  a sudo step. Compare pass (done with all ticked) and cost/duration per effort
  setting.

```sql
SELECT a.phase_id, e.run_effort, a.outcome, a.continuations, a.cost_usd, a.duration_s,
       e.checkboxes_done || '/' || e.checkboxes_total AS ticks, substr(e.run_error,1,120) AS reason
  FROM phase_actuals a JOIN epic_phases e ON e.id = a.phase_id
 WHERE a.computed_at >= '2026-09-24T08:11'
 ORDER BY a.computed_at;
```

## Agent prompt

> Measure the continuation loop and engine effort defaults on the swarmery live DB.
> Read first: this phase doc; the archived phase 3 and 7 reports under
> `/Volumes/Work/swarmery-workspace/swarmery/workspace/archive/2026/09/23/opus-5-5-and-learning-loop/plan/`.
>
> 1. Run the SQL above with `sqlite3 -readonly ~/.swarmery/swarmery.db`. Count
>    early stops among the runs after the loop (`outcome = 'done'` with unticked
>    criteria).
> 2. If fewer than 5 runs exist, stop and report how many are missing. Do not start
>    phase runs yourself.
> 3. For 7.4, drop environment-blocked runs, group the rest by `run_effort`, and
>    report the pass rate, median cost and median duration per group. You need at
>    least 3 per setting you compare.
> 4. If the numbers justify changing a default, change `DefaultEffort` in
>    `tools/swarmery/internal/phaserun/runner.go` or
>    `tools/swarmery/internal/verify/runner.go`, update its pin test, and run
>    `cd tools/swarmery && go test ./internal/phaserun ./internal/verify`. Otherwise
>    record "defaults kept" and why.
> 5. Report back with the tables and your decision.
>
> Do NOT push or merge.

## Acceptance criteria

- [x] **1.1** At least 5 real phase runs after the loop are listed, with the
  early-stop count and rate next to the baseline (56% all time / 85% last 30 days).
- [x] **1.2** At least 3 comparable runs per compared effort setting are tabled
  (pass rate, median cost, median duration).
- [x] **1.3** The phaserun and verify defaults are either kept with a stated reason,
  or changed with their pin test updated and `go test ./internal/phaserun
  ./internal/verify` passing.

## Forecast

```yaml
kind: posterior
areas: []            # measurement only; no code change unless the data justifies one
size_band: XS
duration_band: "<15m"
outcome: blocked     # 1.1 and 1.3 can be met now; 1.2 needs more comparable runs than exist
risks:
  - "Too few comparable runs for 7.4: 4 of the 5 post-loop runs ran at medium, and
     most were stopped by the environment (env var, deploy, sudo, SITL)"
  - "phase_actuals.outcome is phasediag's label (partial/noop), not the stamped state;
     the early-stop count has to use run_state"
confidence: high
```

## Completion Report

**Status: blocked on 1.2.** 1.1 and 1.3 are done. 1.2 can't be met yet. As of the
re-read at 2026-09-24 ~12:00Z there are 3 comparable `high` runs but only 1 `medium`,
and each setting needs at least 3.

### 1.1 Early stops after the continuation loop

Source: `sqlite3 -readonly ~/.swarmery/swarmery.db`, `phase_actuals` rows with
`computed_at >= '2026-09-24T08:11'` joined to `epic_phases`, first read 2026-09-24
~11:55Z, re-read ~12:00Z on the continuation run.
The early-stop test uses `phase_actuals.run_state` (the stamped state). The doc's SQL
selects `a.outcome`, but that column holds phasediag's label (`partial`/`noop`), not
`done`/`blocked`. The re-read picked up two more finished first runs: 26251 (this
phase's own first run) and 26253 (phase 3 of this plan). The rerun of this phase
that was in progress at query time is left out.

| phase_id | effort | run_state | phasediag outcome | cont. | cost $ | dur s | ticks (run) | blocked reason (short) |
|---|---|---|---|---|---|---|---|---|
| 18765 | medium | blocked | partial | 0 | 0.492 | 63 | 7→10 of 12 | needs `DATABASE_URL`; spec/SUMMARY outside worktree |
| 19151 | medium | blocked | noop | 0 | 0.660 | 68 | 10→10 of 11 | fresh localdev build + sudo `minikube tunnel` |
| 19154 | medium | blocked | noop | 0 | 1.160 | 249 | 8→8 of 9 | real SITL route on a localdev deploy, no browser tool |
| 19242 | high | blocked | noop | 1 | 0.419 | 43 | 7→7 of 8 | criterion 5 can't be met by design (doc says leave unticked) |
| 14230 | medium | blocked | noop | 0 | 0.420 | 32 | 1→1 of 5 | calendar-gated until week 8 (~2026-10-28); `../metrics.md` outside worktree |
| 26253 | high | blocked | noop | 0 | 0.813 | 99 | 0→0 of 3 | 0 labelled classifier samples; gate needs ≥ 50 (data-gated) |
| 26251 | high | blocked | partial | 0 | 0.819 | 120 | 0→2 of 3 | this phase: 1.2 needs more comparable runs (data-gated) |

| window | runs stamped `done` | early stops | rate |
|---|---|---|---|
| baseline, all time (before loop) | 85 | 48 | **56%** |
| baseline, last 30 days (before loop) | 34 | 29 | **85%** |
| **after loop (2026-09-24, n=7)** | 0 | **0** | **0% (0/7 runs)** |

No run stopped early. All 7 ended `blocked` with a specific reason, and none was
stamped `done` with criteria still unticked. One continuation fired (19242), and the
run then stopped cleanly as `blocked`. This agrees with the 4-run reading from earlier
today. One caveat: none of the 7 runs was a `done` candidate. The loop has now handled
the "blocked" path correctly 7 times, but it has not yet been seen on a run that could
finish everything.

### 1.2 Engine effort comparison (7.4): not met

Comparability rule (from Design): drop a `blocked` run whose reason names a missing
env var, a deploy, hardware, or a sudo step.
- Dropped: 18765 (`DATABASE_URL`), 19151 (deploy + sudo), 19154 (deploy + SITL
  hardware/browser).
- Kept: 19242 (unsatisfiable by design), 14230 (calendar gate), 26253 (no
  labelled data) and 26251 (not enough runs). The rule keeps all four, but none of
  them says anything about effort, since no effort level could have passed any of
  them.

| effort | comparable n | pass rate (done, all ticked) | median cost $ | median dur s |
|---|---|---|---|---|
| high | 3 (19242, 26253, 26251) | 0/3 | 0.813 | 99 |
| medium | 1 (14230) | 0/1 | 0.420 | 32 |
| *(info: medium, all 4 runs incl. env-blocked)* | 4 | 0/4 | 0.576 | 65.5 |

Required: at least 3 comparable runs per setting. **Missing: 2 medium comparable
phase runs.** High reaches n=3 only on runs that measure nothing (all data-gated,
2 of them this evaluation plan's own phases), so for a real comparison both groups
need runs to be runs that can reach `done` (not
environment- or calendar-gated) to show a pass-rate difference. Verify effort (`medium`) has
**no data**: `verification_runs` holds 4 rows in total, the latest from
2026-08-14, all older than the effort pins. Nothing measures verify effort yet.

### 1.3 Decision: defaults kept

- `phaserun.DefaultEffort = "high"` (`tools/swarmery/internal/phaserun/runner.go:139`):
  **kept.** 3 comparable high runs and 1 comparable medium run, all blocked by
  something no effort level could fix. The higher high median ($0.81, 99 s) comes
  from two long analysis-only phases of this plan, not from effort, so it is not a
  signal either way. No evidence supports a change.
- `verify.DefaultEffort = "medium"` (`tools/swarmery/internal/verify/runner.go:79`):
  **kept.** There have been no verification runs since 2026-08-14, so there is
  nothing to measure.
- Pin tests are unchanged and pass:
  ```
  $ cd tools/swarmery && go test ./internal/phaserun ./internal/verify
  ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun	14.687s
  ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/verify	8.530s
  ```

### Files / commits

- No code changed and no repo commits: the decision was to keep both defaults, so
  `chore/engine-effort-defaults` was not needed. The only file edited is this phase
  doc.

### Where reality diverged

- The doc had no `## Forecast` section and no `kind: prior` block to mirror, so
  the posterior block was added under a new `## Forecast` heading.
- The Design SQL's `a.outcome` is phasediag's outcome, not the stamped run state.
  1.1 was measured with `a.run_state`. A later revision of this doc should switch
  the query to `run_state`.
- Most post-loop runs came from plans whose remaining criteria need a deploy,
  hardware, or a calendar date. That kind of run can't show an effort difference.
  To close 1.2, run 3+ phases at `high` and 3+ at `medium` on self-contained,
  code-only phases (for example with `**Effort:** medium` set in the doc), and also
  run some verifications so verify effort gets any data at all.

### Update 2026-09-24 ~13:00Z: 1.2 met (6 comparable runs)

The comparable runs came from the plan `2026-09-24-retro-follow-ups`: six
self-contained code phases written for this purpose (no deploy, hardware, date or
data gate). Three ran at `medium` and three at `high`, all in parallel, with the
continuation loop live.

| phase | effort | forecast size | end | ticks | cont. | cost $ | dur s |
|---|---|---|---|---|---|---|---|
| 1 CI compiles eval regexes | medium | S | done | 0→3 of 3 | 0 | 0.77 | 96 |
| 3 recover stuck lesson generations | medium | S | done | 0→3 of 3 | 0 | 0.84 | 117 |
| 6 backfill default roots | medium | S | done | 0→3 of 3 | 0 | 0.74 | 143 |
| 2 DTO slices never null | high | S | done | 0→3 of 3 | 0 | 1.20 | 241 |
| 4 notify default | high | XS | done | 0→3 of 3 | 0 | 0.82 | 97 |
| 5 dispatch doc return on adopt | high | M | done | 0→3 of 3 | 0 | 1.49 | 201 |

| effort | comparable n | pass rate | median cost $ | median dur s |
|---|---|---|---|---|
| medium | 3 | **3/3** | 0.77 | 117 |
| high | 3 | **3/3** | 1.20 | 201 |

Every branch was reviewed before merging. All six contain real commits with
tests, integrated in PR #385: `go test ./...` passes except the known systemspawn
flake, and gated coverage is 82.8%.

**Reading:**
- Both effort levels passed everything.
- `high` cost about 56% more and took about 70% longer (medians).
- The high group had the larger tasks (one M against three S), so the size
  confound explains part of the gap. With 3 runs a side this is not strong enough
  to move a default on its own.
- It is the first measured evidence that `medium` reaches the same outcome on
  S-sized code phases.

**Decision (1.3 stands): phaserun default kept at `high` for now.**
Recommendation: set `**Effort:** medium` in phase docs forecast XS/S. Revisit the
engine default when about 10 more code phases per level exist. The calibration
view (`/api/calibration?by=effort`) will report this once each group has 20
samples.

Continuation loop, with the 1.1 table extended: 13 runs after the loop, 0 early
stops. The 6 new runs are the first `done` candidates, and all 6 ended `done` with
every criterion ticked.

### Re-measure 2026-09-27T21:25Z UTC (2026-09-28 EEST): 1.1–1.3 stand

Source: `sqlite3 -readonly ~/.swarmery/swarmery.db`, `phase_actuals` with
`computed_at >= '2026-09-24T08:11'` joined to `epic_phases`, early-stop test on
`a.run_state` as before.

| window | run records | stamped `done` | early stops (`done` + unticked) | blocked | with a continuation |
|---|---|---|---|---|---|
| phase_actuals since the loop | 27 | 1 (26498, 6/6) | **0** | 26 | 2 (19242, 26681) |
| + the six 2026-09-24 retro-follow-ups runs (no actuals row, see below) | 6 | 6 (all 3/3) | **0** | 0 | 0 |
| **total after the loop** | **33** | **7** | **0 (0%)** | 26 | 2 |

Baseline unchanged: 56% all time, 85% in the last 30 days. After the loop there
are now 7 `done` runs, each with every criterion ticked, and no early stop in 33
run records. 26681's continuation fired and the run then stopped cleanly as
`blocked` ("the gate needs an open PR").

- **7.4 (1.2):** no new comparable data. All 18 actuals rows since
  2026-09-24T13:00Z ran at `high`; none ran at `medium`. `verification_runs` is
  still 4 rows, the latest from 2026-08-14. So the 3+3 comparison above is still
  the only one, and **both defaults stay kept (1.3)** for the reasons given
  there.
- **Found while measuring (defect, own PR):** the six retro-follow-ups `done`
  runs used in 1.2 no longer have `phase_actuals` rows, and their
  `epic_phases.run_effort` is NULL.
  - Their plan was archived. The rescan re-minted the phase rows
    (26383–26388 → 26460–26465) because `doc_path` changed.
  - `carryAcrossRenames` does not carry `run_effort`.
  - The orphan sweep in `internal/wsingest/epics.go` then deleted the actuals
    and surprise rows keyed on the old ids.
  - The 1.2 table above was recorded from the runs before the archive, so its
    numbers stand. But the DB can no longer reproduce them, and the calibration
    view has lost these six samples.
  - Fix PR: see the plan README Progress log.
