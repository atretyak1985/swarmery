# Phase 13 — Surprise scoring and attention

**Covers:** SC-23, SC-24

## Context

Hawkins: when input matches prediction, nothing needs attention; a mismatch is what the cortex attends to and learns from. Swarmery equivalent: compare posterior (or prior when no valid posterior) with actuals and route attention to mismatches. Precedent for advisory-only signals: `internal/trajjudge` (never gates a merge).

## Surprise vector (all deterministic)

| Component | Definition |
|-----------|-----------|
| `unexpected_areas` | share of actual areas not in forecast areas |
| `missed_areas` | share of forecast areas not touched |
| `size_miss` | band distance between forecast and actual size (0, 1, 2+ bands) |
| `duration_miss` | band distance for duration |
| `outcome_miss` | forecast `done` but actual partial/noop/failed/blocked, or the reverse |
| `test_surprise` | unexpected test failures > 0 |
| `overconfidence` | confidence × (any major miss) |

Headline index = weighted sum clipped to 0..1; weights in config, defaults documented; the UI always names the top component.

## Steps

- [x] **13.1** `internal/surprise` package: compute vector + index from forecast + actuals; store `phase_surprise`.
- [x] **13.2** Prior-vs-posterior delta stored too ("how much reading the code changed the expectation").
- [x] **13.3** Plans UI: surprise chip on phase rows (colour by index, label = top component); phase detail tab "Forecast vs actual" (areas diff, bands, outcome, divergence paragraph from the Completion Report).
- [x] **13.4** Notify event (notch + existing notify channel) above `SWARMERY_SURPRISE_NOTIFY` (default 0.6).
- [x] **13.5** Optional auto-verify above `SWARMERY_SURPRISE_AUTOVERIFY_AT` when enabled; verify prompt gets the surprise summary as a focus hint.
- [x] **13.6** retrodigest: include top surprises with `[E:phase:<id>]` citations (extend the vocabulary and retroanalysis validation accordingly).
- [x] **13.7** Tests: one fixture per component; index monotonicity; no-forecast phases produce no score (not zero).

## Agent prompt

> In /Volumes/Work/swarmery/tools/swarmery, implement surprise scoring and
> attention per this doc (table + steps 13.1–13.7). Deterministic only; advisory
> only — nothing may block a merge or a run on surprise. Done means: component
> fixtures pass, UI chip and tab render on fixtures, notify and auto-verify are
> behind their env switches, retrodigest citations validate, `make test` and
> `npm run build` green.

## Acceptance criteria

- [x] A phase with no forecast shows "no forecast", never a score.
- [x] Auto-verify off by default.

## Forecast

```yaml
kind: posterior
written_at: 2026-09-23T15:05:00Z
areas: [tools/swarmery/internal/surprise, tools/swarmery/internal/actuals, tools/swarmery/internal/phaserun, tools/swarmery/internal/verify, tools/swarmery/internal/runcore, tools/swarmery/internal/api, tools/swarmery/internal/retrodigest, tools/swarmery/internal/retroanalysis, tools/swarmery/internal/notify, tools/swarmery/internal/ingest, tools/swarmery/internal/store, tools/swarmery/internal/wsingest, tools/swarmery/cmd/swarmery, tools/swarmery/web/src, tools/swarmery/docs]
files: [tools/swarmery/internal/store/migrations/0082_phase_surprise.sql, tools/swarmery/internal/surprise/*.go, tools/swarmery/web/src/pages/Plans.tsx, tools/swarmery/web/src/api/types.ts, tools/swarmery/web/src/mock/data.ts]
size_band: XL
duration_band: 90m-4h
outcome: done
risks: ["actual areas are depth-2 truncated (tools/swarmery) while forecast areas are module-relative — matching must fall back to file paths", "auto-verify needs the run worktree, which only exists inside phaserun's exit defer, so it must run on the run-end pass only", "notch Swift client ignores unknown WS frames — daemon side only, notch rendering deferred", "retrodigest byte-budget tests may shift with a new section", "session_uuid coverage test flags the new table"]
confidence: 0.55
```

## Completion Report

All seven steps shipped. The work is commit `b9dbf31` on `swarm/plan-546`, with base `5d119a4`.

**What shipped**
- **`internal/surprise` (new) and migration `0082_phase_surprise`.** One row per run, no foreign keys, indexed on `(phase_id, id)` and on `computed_at`.
  - It computes the seven components in the table and a 0..1 index: the weighted sum, clipped to 0..1. The index never goes down when a component goes up. A component that can't be measured stays null, never 0.
  - When a run has no forecast, no actuals, or nothing measurable, no row is written, and any stale row is deleted.
  - The forecast used is the posterior when it is valid, otherwise the prior (a post-hoc posterior falls back to the prior).
  - Outcome mapping: a forecast of `done` matches an actual `completed`. A forecast of `partial` or `blocked` matches `partial`, `noop` or `failed`.
  - Area matching works on path segments, so a forecast area written relative to a module still matches.
  - The run is scored after every actuals pass (run end, the settled pass, backfill) through `actuals.Recorder.OnRecorded` (13.1).
- **Prior→posterior delta (13.2).** Stored on the same row: areas added and dropped, band shifts, outcome and confidence changes, and a delta index.
- **Plans UI (13.3).** A surprise chip on phase rows, coloured by index and labelled with the top component; a phase with no forecast shows "no forecast". There is also a new "Forecast vs actual" tab showing bands, outcome, the area diff, the vector, prior→posterior, and the "Where reality diverged" paragraph. Mock data is included.
- **Notifications (13.4).** A `phase_surprise` WebSocket frame and webhook event fire once per run when the index is at or above `SWARMERY_SURPRISE_NOTIFY` (default 0.6; `off` disables them). Backfill never notifies.
- **Auto-verify (13.5).** Enabled only by setting `SWARMERY_SURPRISE_AUTOVERIFY_AT`. The verify prompt gets the surprise summary as a focus hint. It is skipped when the doc already verifies.
- **Retro digest (13.6).** A "Forecast surprises" section cites `[E:phase:<id>]`, and retroanalysis validation now accepts the `phase` kind.
- **Tests (13.7).** One fixture per component, index monotonicity, no forecast or no actuals → no row, notify threshold fires once, auto-verify off by default. `internal/surprise` coverage is 91.6%.

**Verification (the controller re-ran these after reconciling)**
- `go build ./...` and `go vet ./...` are clean.
- `go test ./...`: every package passes except two known flakes that don't touch this work: `systemspawn TestRunReportsATimeoutAsSuch` and `usage TestReadKeychainCreds`. Both pass on re-run with `-count=3`.
- Gated coverage is **82.6%** against a floor of 70.
- `npm run build` passes; `npx biome lint src` reports 212 files with no findings.
- Acceptance: `TestNoForecastIsNoScore` and `TestNoActualsIsNoScore` pass, and the UI shows the "no forecast" label (`Plans.tsx:352`). `TestSurpriseVerifyOffByDefault` passes.

**Deviations**
- 13.4 is only half done for the notch: the Swift client (`tools/notch`) ignores the unknown `phase_surprise` frame, so the notch receives the event but doesn't display it yet. That needs a follow-up in `tools/notch`.
- Auto-verify fires only on the run-end pass, because the settled pass runs after the worktree is gone.
- When an auto-verify run fails on a doc whose verify mode is off, the completion gate correctly ignores it, but the diagnosis view still lists it as a "verify-failed" blocker.

**Where reality diverged:** I expected the area vocabulary mismatch to be the hard part, and it was. Most of the extra work went into making the segment-prefix area match symmetric. Phase 12's review found the same mismatch in unexpected-test-failure matching, fixed in `e5628cf`.

**[LOW-CONFIDENCE]**
- The default weights and the 0.6 threshold are judgement calls.
- Extracting the divergence paragraph relies on a heuristic match on the heading.
- The UI was type-checked and linted but not viewed in a browser (DEFERRED: headless run).

**Found:**
- `forecastDTOs` in `api/epics.go` never copies `PostHocReason`, a one-line bug from phase 11.
- `plugins/core/agents/system-improver.md:29` lists the citation kinds without `phase`.

**Blocked calls:** the executor had two refused by the worktree guard (a combined `git show | gofmt`, and heredoc/Python edit scripts). It re-did both with separate commands or the Edit tool.

**Delegation cost:** 1 implementer: 331k + 361k tokens over 2 rounds after it hit the 120-turn cap, about 26 min in total. 1 reviewer (see ledger).

**What would have made this cheaper:** a shared, tested area-matching helper from phase 10 or 12. Phases 12 and 13 each wrote their own and got the same edge wrong.
