# mods-link live checks — follow-up of 2026-10-19-mods-link-followups

**Started:** 2026-10-20 · **Status:** archived

## Objective

Close the two checks of `2026-10-19-mods-link-followups` that only time can
settle, so that plan could be archived on 2026-10-20 with phases 1–11 and 13 done:

1. **Link-ingest stall, live leg** (was phase 2's last `[MANUAL]`): 24 h of the
   live daemon with no new `link ingest: begin: context canceled` line, and a
   decision on the writer pool's wait time, which is *not* flat today.
2. **Calibration checkpoint** (was phase 12, Earliest 2026-11-09): keep or change
   the turn-forecast `HitBelow` threshold and the plan-drift reporting from three
   weeks of live data.

Nothing here is a code change unless a measurement demands it.

## Key decisions (grounded in the code)

- **D1 — the writer pool stays `SetMaxOpenConns(1)`.** Phase 2 of the parent plan
  fixed the stall by bounding link ingest's wait (`internal/link/events.go`,
  `link.AcquireTimeout`) and serving `/api/health` from a snapshot
  (`internal/api/health.go`), not by widening the pool
  (`internal/store/store.go`, `Open`). So `db.waitDurationMs` from
  `sql.DB.Stats()` is a cumulative counter that always grows; "flat" is judged as
  a *rate* (ms of waiting per wall-clock second), not as a constant.
- **D2 — baselines on record.**
  - Parent phase 1 repro B (180 s, real roots, before the fix): waitDurationMs
    3 190 118 → **≈17 700 ms/s**; C (300 s): 6 069 497 → ≈20 200 ms/s.
  - Live, 2026-10-20 08:36–08:37Z, daemon `0.2.2-41-g5e04824b`, uptime 3.8 h,
    while a landing-gate run loaded the machine: 9 270 792 → 9 297 302 in 60 s =
    **≈442 ms/s**, waitCount +798/min; `context canceled` lines 242 → 242.
- **D3 — the cancel-line count is the clock.** `~/.swarmery/logs/swarmery.err.log`
  lines carry no timestamps, so "0 new lines" means: record the `grep -c` count at
  T0 and compare at T0 + 24 h.
- **D4 — phase 2 (calibration) is unchanged** from the parent's phase 12,
  including its decision rules and Earliest date.

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Link-ingest live watch: T0 baseline | `phase-1-link-ingest-baseline.md` | — |
| 2 | Link-ingest live watch: T0 + 24 h readings and verdict — Earliest 2026-10-21 | `phase-2-link-ingest-24h-verdict.md` | 1 |
| 3 | Calibration checkpoint (surprise/drift) — Earliest 2026-11-09 | `phase-3-calibration-checkpoint.md` | — |

**Critical path:** 1 → 2. Phase 3 is independent. Phases 2 and 3 are time-gated
(`Earliest:`), so the daemon refuses them early (409 not-yet-earliest).

**Execution (2026-10-20):** every phase runs as a daemon phase run (headless
executor in its own session and worktree). Phase 1 is started at once; phases 2 and
3 are started by daemon routines "mods-link-live-checks: phase 2"
(2026-10-21 ~09:40Z) and "mods-link-live-checks: phase 3" (2026-11-09 ~09:00Z),
each a single `POST /api/epics/{taskId}/phases/{phaseId}/run`.

## Cross-cutting risks

- Every `make install` restarts the daemon and resets `/api/health` counters;
  phase 1's 24 h window restarts with it (record the build and uptime at T0).
- A heavily loaded machine (parallel `make test`, landing gates) inflates the
  wait rate; sample when the machine is otherwise idle, or say it was not.
- Too few forecast-enabled turns can leave calibration bins under 20 turns
  (phase 2's own risk).

## Definition of Done

- Phases 1–2: the T0 and T0 + 24 h readings, the cancel-line delta and both
  wait-rate samples are in `reports/link-live-watch.md`, with a written keep /
  investigate verdict per phase 2's rules.
- Phase 3: the parent phase 12 criteria, unchanged.
- All three phase docs have their `## Completion Report` filled; the routines are
  disabled; the task is archived.
