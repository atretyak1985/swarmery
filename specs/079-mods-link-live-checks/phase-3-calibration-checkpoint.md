# Phase 3 — Calibration checkpoint (turn-forecast surprise, plan drift)
Status: Done
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `chore/turn-forecast-calibration` (only if a constant changes) · **Depends on:** — · **Estimate:** S (2–3 h) · **Earliest:** 2026-11-09
**Verify:** off
**Review:** off

## Goal

Follow-up 2. After at least three weeks of live data, decide whether to keep the
turn-forecast hit threshold and the drift reporting as shipped, and write the
decision down with its numbers. Build nothing unless the numbers demand it.

## Files to Create / Files to Modify

- Only if the decision is to change it: `tools/swarmery/internal/turnforecast`,
  the `HitBelow` constant (currently `0.25`; see its comment at
  `internal/turnforecast/*.go:24`). Update the calibration tests that pin the
  boundary, and the sentence "a turn counts as a hit when its surprise is below
  0.25" in `tools/swarmery/docs/mods-link-protocol.md` §Forecast.
- Otherwise there are no repo changes. The decision goes into this doc's
  Completion Report.

## Implementation Details

The data, all read-only:
- `GET http://127.0.0.1:7777/api/insights/turn-forecasts?days=21` gives the
  calibration bins and the top surprises, from the live daemon (a GET only).
- Drift volume and outcome come from a `sqlite3 ~/.swarmery/swarmery.db ".backup <scratch>/cal.db"`
  copy (never `swarmery backup`):
  `SELECT COUNT(*), date(at) FROM link_events WHERE kind='drift' GROUP BY 2;`
  and the share of drift reports per session with a running phase.
- Decision rules:
  - Keep `HitBelow` when the hit rate rises monotonically with confidence across
    the populated bins (≥20 turns each).
  - Propose a new value when the curve is flat or inverted, and pick the
    surprise quantile that restores monotonicity.
  - Keep drift when ≤1 drift line per 10 edited turns. Otherwise record
    "drift too chatty" and the follow-up (classifier labels in
    `plugins/swarmery-link/hooks/lib/plan.ts` `DRIFT_LABELS`) for a new plan.
    Do not change it here.

## Copy-paste Agent Prompt

```text
Repo: /Volumes/Work/swarmery (if isolated, replace this prefix with your worktree root everywhere). Do not start before 2026-11-09.
Read first: tools/swarmery/internal/turnforecast (HitBelow, Calibration); tools/swarmery/docs/mods-link-protocol.md §Forecast; plugins/swarmery-link/hooks/lib/plan.ts (DRIFT_LABELS); this doc's decision rules.

Tasks:
1. Fetch the calibration JSON (read-only GET) and paste the bins.
2. Make the sqlite3 .backup copy; run the drift queries; paste results.
3. Apply the decision rules; write the decision with numbers into the Completion Report.
4. Only if HitBelow changes: branch chore/turn-forecast-calibration, change the constant + tests + doc sentence, run the verify commands.

Verify (file-backed):
- curl -s 'http://127.0.0.1:7777/api/insights/turn-forecasts?days=21'
- sqlite3 <scratch>/cal.db "SELECT COUNT(*), date(at) FROM link_events WHERE kind='drift' GROUP BY 2"
- go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/turnforecast   (only when the constant changed)

Do NOT: write to the live DB; run `swarmery backup`; change drift labels here; commit or push.

TICK CONTRACT: at start flip `Status:` to `In progress` in THIS phase doc (the path your execution contract gave you). The moment a task's verification passes, flip each Acceptance Criteria checkbox it satisfies `- [ ]` → `- [x]`, one edit per task, never batched. Criteria prefixed [LAND] or [MANUAL] are not yours: neither tick nor perform them (no push, no PR, no production access); report done once every other criterion is ticked. After reading the code and before your first edit, add a `kind: posterior` yaml block beside the prior in `## Forecast`. When the last executable criterion is ticked, fill `## Completion Report` (≤50 lines) incl. the three mandatory fields Blocked calls, Delegation cost and the one-sentence What would have made this cheaper, written out even when empty (exact wording: workspace-plans/resources/plan-format.md).

Report back: keep/change for HitBelow and drift, with the numbers.
```

## Dependencies

None in code. Time-gated: Earliest 2026-11-09 (three weeks after the 2026-10-19
install).

## Acceptance Criteria

- [x] The calibration bins for 21 days are pasted in the Completion Report, with turns per bin — all five bins n=0 (2026-10-20)
- [x] Drift counts per day and drift lines per 10 edited turns are pasted — 0 drift events in 21 days (planBand off)
- [x] A written keep/change decision for `HitBelow` and for drift, citing the decision rules — keep both; no data (operator decision 2026-10-20)
- [x] If `HitBelow` changed: `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/turnforecast` passes and the protocol doc sentence matches the new value; otherwise the report says "no code change" — not changed: "no code change"

## Notes

Moved here unchanged from `2026-10-19-mods-link-followups` phase 12 (SC-17 of
that plan's spec) on 2026-10-20 at the operator's request, so the parent could be
archived; the parent is at `archive/2026/10/19/mods-link-followups/`. Turn forecast
data has accrued since the 2026-10-19 install of `0.2.2-41` (forecast option off
by default — check that enough sessions had it on before trusting 20/bin).

## Forecast

```yaml
kind: prior
written_at: 2026-10-19T16:00:00Z
areas: [internal/turnforecast, plugins/swarmery-link/hooks/lib]
files: [internal/turnforecast/score.go]
size_band: XS
duration_band: 30-90m
outcome: done
risks: ["too few forecast-enabled turns for 20/bin"]
confidence: 0.6
```

## Completion Report

**Closed early, with no data — operator decision 2026-10-20.** Run by the operator session before the 2026-11-09 Earliest date because the data this phase needs is not being collected.

**Calibration bins** (`GET /api/insights/turn-forecasts?days=21`, 2026-10-20T09:5xZ): `{"n":0,"tooFew":true}`. Every bin — 0–0.2, 0.2–0.4, 0.4–0.6, 0.6–0.8, 0.8–1.0 — has n=0, meanConfidence null, hitRate null.

**Drift** (`sqlite3 .backup` copy of `~/.swarmery/swarmery.db`; `link_events` over 21 days):
- 0 rows with kind `drift`, and 0 with any `*forecast*` kind.
- What was recorded: `tool.call` 5090, `session.measure` 835, `turn.start` 361, `turn.complete` 281, `session.start` 60, `session.end` 44.
- Drift lines per 10 edited turns: 0, since there are no drift lines at all.

**Why:** swarmery-link's `forecast` and `planBand` options both default to `false`, and `~/.claude/settings.json` sets no `pluginConfigs` for `swarmery-link@swarmery`. So no forecast or drift event is emitted. Waiting until 2026-11-09 would produce the same n=0.

**Decision:**
- `HitBelow` stays at 0.25. The rule needs ≥20 turns per populated bin, and there are none to apply it to.
- Drift reporting stays as shipped. With 0 lines it cannot be "too chatty".
- **No code change.**

**Routine:** R-jyfwr5 ("mods-link-live-checks: phase 3", 2026-11-09) disabled (`enabled:false`, `nextRunAt:null`).

**To recalibrate later:**
1. Set `forecast: true` (and `planBand: true` for drift) under `pluginConfigs."swarmery-link@swarmery".options` in `~/.claude/settings.json`.
2. After ≥3 weeks, open a new plan from this doc's decision rules.

**Blocked calls:** none.
**Delegation cost:** none; done inline.
**What would have made this cheaper:** checking that the opt-in options feeding a time-gated phase are actually on, at the time the phase is planned.
