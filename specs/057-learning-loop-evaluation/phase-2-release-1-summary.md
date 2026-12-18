# Phase 2: release 1 summary

**Repo:** none (workspace only) · **Branch:** — · **Depends on:** 1 · **Estimate:** 30 min · **Earliest:** 2026-10-01
**Moved from:** opus-5-5-and-learning-loop 8.4

## Objective

Write the Opus 5.5 readiness summary that 8.4 asked for. Three of its four inputs
already exist; the fourth is the fallbacks detected in the first week after the
release.

## Design

Inputs already recorded in the archived plan:
- **Cost delta (phase 1):** +$451.30 (+5.1%) on the same 30-day turns; 38% of
  cache-write tokens were 1h writes.
- **Early stops (phase 3, final numbers from this plan's phase 1):** 56% of `done`
  runs before the loop (85% in the last 30 days), 0 of 4 after as of 2026-09-24.
- **Sweep headline (phase 7):**
  - `medium` is enough for tech-lead, planner, code-reviewer and security-auditor.
  - implementation-agent stays `high`.
  - The debugger moved to opus/medium (100% vs 0% on sonnet/high).
  - Shipped in core 3.9.0.

The missing input is safeguard fallbacks in the first week (2026-09-24 → 2026-10-01):

```sql
SELECT date(e.ts) AS day, count(*) AS fallbacks, count(DISTINCT e.session_id) AS sessions
  FROM events e
 WHERE e.type = 'model_fallback' AND e.ts >= '2026-09-24' AND e.ts < '2026-10-01'
 GROUP BY 1 ORDER BY 1;
```

Also count runs stamped `blocked` because the last turn ended in `refusal`
(`turns.stop_reason = 'refusal'`), and sessions with `modelFellBack` (the chip fixed
in #379).

## Agent prompt

> On or after 2026-10-01, write the release 1 summary for swarmery.
>
> 1. Run the SQL above, plus a count of `turns.stop_reason = 'refusal'` in the same
>    window, with `sqlite3 -readonly ~/.swarmery/swarmery.db`.
> 2. Take the early-stop numbers from this plan's phase 1 Completion Report.
> 3. Write the Completion Report below: one short paragraph per input (cost delta,
>    early stops, sweep headline, fallbacks), each with its number and its source.
> 4. Report back with the summary. No code changes.

## Acceptance criteria

- [x] **2.1** The first week's fallbacks are counted (per day, and total sessions
  affected), along with refusal-stamped runs.
- [x] **2.2** The Completion Report summarises all four inputs, each with a number
  and its source.

## Completion Report

### Release 1 summary — weekly driver run, 2026-10-01 (window 2026-09-24 → 2026-10-01, closed)

**Status: done.** 2.1 and 2.2 are ticked. No code was changed, nothing was
committed, and the DB was only read (`sqlite3 -readonly ~/.swarmery/swarmery.db`).

**Cost delta.** On the same 30-day turns, Opus 5.5 costs **+$451.30 (+5.1%)**, and
**38%** of cache-write tokens were 1h writes. Source: the archived plan
`opus-5-5-and-learning-loop`, phase 1 report (repeated in this doc's Design).

**Early stops.** Before the continuation loop, **56%** of `done` runs stopped early
(48/85 all time) and **85%** in the last 30 days (29/34). After the loop: **0 early
stops in 33 run records**. 7 of those runs were stamped `done`, all with every
criterion ticked, and 26 ended `blocked` with a named reason. Source: this plan's
phase 1 Completion Report (re-measured 2026-09-27T21:25Z).

**Sweep headline.** `medium` effort is enough for tech-lead, planner, code-reviewer
and security-auditor. implementation-agent stays at `high`. The debugger moved to
opus/medium, which scored 100% against 0% on sonnet/high. This shipped in core
3.9.0. Effort data from live engine runs agrees: medium passed 3/3 S-sized code
phases, and high passed 3/3 at about 56% more cost (phase 1, 1.2). Source: the
archived plan's phase 7 report.

**Fallbacks and refusals (2.1).** There were **0 safeguard fallbacks** in the first
week, so **0 sessions were affected**, and **0 runs were blocked by a model refusal**.

| day | `model_fallback` events | sessions | `turns.stop_reason='refusal'` | assistant turns ingested | of which Opus 5.5 |
|---|---|---|---|---|---|
| 2026-09-24 | 0 | 0 | 0 | 1,366 | 1,316 |
| 2026-09-25 | 0 | 0 | 0 | 296 | 272 |
| 2026-09-26 | 0 | 0 | 0 | 1,415 | 1,405 |
| 2026-09-27 | 0 | 0 | 0 | 6,230 | 5,460 |
| 2026-09-28 | 0 | 0 | 0 | 2,153 | 2,084 |
| 2026-09-29 | 0 | 0 | 0 | 1,521 | 1,468 |
| 2026-09-30 | 0 | 0 | 0 | 2,320 | 2,236 |
| **total** | **0** | **0** | **0** | **15,301** | **14,241** |

Queries:
- the Design SQL, which returned no rows;
- `SELECT type, count(*) FROM events WHERE type LIKE '%fallback%' OR type LIKE '%refus%'`,
  which also returned no rows, so these events have never occurred at all, not
  just in this window;
- `SELECT stop_reason, count(*) FROM turns WHERE started_at` in the window, which
  gives `tool_use` 7,749, `''` 7,271, `end_turn` 1,173, `stop_sequence` 41 and
  `refusal` 0.

Cross-checks:
- **The zero is real, not an ingest outage.** Ingest wrote assistant turns every
  day of the window (table above), and 93% of them were Opus 5.5.
  `ingest.go:670` maps `model_refusal_fallback` records to `model_fallback`
  events, so a real fallback would have been stored.
- **`phase_actuals.model_fallback` agrees.** It is 0 on all 28 actuals rows
  computed in the window.
- **Refusal-stamped runs: 0.** Two `run_events` in the window mention "refusal"
  (ids 4 and 5, 2026-09-24 09:07Z). Both are about the `.env` permission-refusal
  text in a phase's criterion, not a model refusal.
- **The `modelFellBack` chip (#379):** 1 session in the window has a different
  first and last model. It is session 2931, `claude-sonnet-5` → 
  `claude-haiku-4-5-20251001`, with 2 assistant turns 6 s apart. `IsFallback`
  would flag it, but there is no `model_refusal_fallback` record. It is a
  short helper session that switched models, not a safeguard fallback.

**Reading.** Opus 5.5's first week had no safeguard fallbacks and no refusals
across 14,241 Opus 5.5 turns. Release-1 readiness holds: a 5.1% cost increase,
0% early stops after the loop (down from 56%/85%), and no fallback activity.

**Found / proposal for the operator (not applied):** the `modelFellBack` chip uses
first model vs last model, so a short session that legitimately switches
sonnet → haiku shows as a fallback with no fallback record behind it. Consider
gating the chip on a `model_fallback` event existing for the session. This is a
code change, so it's the operator's call.

---

### Earlier dispatches (before the date gate)

**Status: BLOCKED — dispatched before the phase's date gate.** Run started
2026-09-24T18:09Z; the phase header says **Earliest: 2026-10-01** and the agent
prompt says "On or after 2026-10-01". The input still missing is the safeguard
fallbacks over 2026-09-24 → 2026-10-01, and that window opened only about 18 hours
before this run. Counting now would record a partial first day as if it were the
whole week, so no queries were run and no criteria were ticked.

- **2.1:** not done. The window has not closed. Also, the query reads
  `~/.swarmery/swarmery.db`, which is outside this worktree's sandbox root, so a
  headless worktree run may be refused access to it. Run this phase from a session
  that can read the live DB, or lend in a read-only DB snapshot.
- **2.2:** not done. It depends on 2.1. The other three inputs (cost delta +$451.30 /
  +5.1%; early stops 56% before the loop → 0 of 4 after; sweep headline shipped in
  core 3.9.0) are already in the Design section and need no new work.
- **Forecast:** this doc has no `## Forecast` section or `kind: prior` block, so no
  posterior was added.
- **Files / commits:** none. This phase is workspace-only and makes no code changes.

**To unblock:** dispatch again on or after 2026-10-01, with read access to the live
daemon DB.

**Re-check:** a later pass in this run read the clock again (`date -u` →
2026-09-24T18:09Z). The gate still holds, so there were no queries, no ticks and no
commits.

**Re-dispatch 2026-09-24T18:10Z:** the clock (`date -u`) reads 2026-09-24T18:10Z,
still 6+ days before the gate. The outcome is the same: no queries, no ticks, no
commits. Re-dispatching before 2026-10-01 will keep producing this result, so the
scheduler should hold this phase until then.

**Re-dispatch 2026-09-24T18:11Z (third attempt):** `date -u` reads
2026-09-24T18:11Z. The gate still holds, so again no queries, no ticks and no
commits. Three dispatches in about 2 minutes suggests the scheduler ignores the
phase header's `**Earliest:**` field. That is worth fixing on the dispatcher side;
until it is fixed, hold this phase by hand until 2026-10-01.

**Re-dispatch 2026-09-26T19:13Z (fourth attempt):** `date -u` reads
2026-09-26T19:13Z. That is still about 4.5 days before the gate, and the fallback
window (2026-09-24 → 2026-10-01) is only about 2.8 days old. The outcome is the
same: no queries, no ticks and no commits. The dispatcher is still ignoring
`**Earliest:**`. The first dispatch that can succeed is on or after
2026-10-01T00:00Z, and it needs read access to `~/.swarmery/swarmery.db`.
