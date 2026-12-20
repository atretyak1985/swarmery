# Phase 3 — No fix run on a phase that is already merged
Status: Pending
**Covers:** SC-4
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 2 · **Estimate:** S
**Verify:** off
**Review:** off
**TDD:** on
**Effort:** high

## In plain words

Коли запит на злиття фази вже злитий, нові коміти в її гілці нікуди не потраплять. Проте демон сьогодні все одно запустив виправлення за результатами рев'ю через п'ять хвилин після злиття — і цей запуск лише змарнував час, а потім загинув разом зі своєю роботою. Ця фаза забороняє демонові починати автоматичне виправлення (після рев'ю чи після перевірки «спершу тести») для вже злитої фази. Рев'ю все одно записує свій вердикт, а що робити далі з незакритими пунктами, вирішує окрема фаза-продовження.

## Goal

`StartWith` refuses `ReviewFix` and `TDDFix` starts on a merged phase, and the review stage does not ask for one.

## Out of scope

- No change to an operator-started plain run or a `returned` run of a merged phase (the land endpoint already refuses `return` on a merged PR, `internal/api/phase_landing.go:563`).
- No cancelling of a run that is already live when the merge flips (README AD-4; phase 2 keeps its work).
- No follow-up creation (phase 6).
- No UI change, no migration.

## Files to Create / Files to Modify

- Modify `tools/swarmery/internal/phaserun/service.go` — `StartWith`: after `loadPhase`, `if (opts.ReviewFix || opts.TDDFix) && info.LandingState == landingMerged { return "", ErrPhaseMerged }`; declare `ErrPhaseMerged = errors.New("the phase's change request is already merged — a fix run would land nowhere")` beside the other `Err…` values.
- Modify `tools/swarmery/internal/phaserun/review.go` — `reviewRun`/`reviewCycle`: on a merged phase the returned `fix` is `false` and a log line says why; `startReviewFix` logs `ErrPhaseMerged` as an info line, not a warning.
- Create `tools/swarmery/internal/phaserun/merged_fix_test.go`.

## Implementation Details

`landingMerged` is already declared in `tdd_sweep.go:34`. `info.LandingState` is loaded by `loadPhase` (`service.go:2581`). `tddFollowUp` already handles merged (`tdd_rounds.go:233`) — leave it, but the guard in `StartWith` makes the rule hold for any future caller too. The review path: find where `reviewCycle` decides `fix=true` (FAIL verdict, round budget left) and add the merged check there, reading `landing_state` fresh from the DB (the merge may have flipped during the run), not from the `info` loaded at run start.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, on your run branch. First `git fetch origin main && git merge origin/main` (a merge, never a rebase) — phase 2 of this plan edits the same file.
Read first: CLAUDE.md, specs/099-autopilot-self-closing/README.md (AD-4 and "What the code says") and spec.md (SC-4), this doc.
Then read: tools/swarmery/internal/phaserun/service.go (StartWith from ~line 950, StartOptions ~600-630, loadPhase ~2560-2600), internal/phaserun/review.go (reviewRun 560, reviewCycle 578, startReviewFix 988), internal/phaserun/tdd_rounds.go 204-245, internal/phaserun/review_*_test.go for how review tests fake a verdict.
Tasks: the Files and Implementation sections. Tests first, committed alone and failing; tag tests SC-4.
Do NOT: cancel live runs, change plain or returned starts, touch the landing poller.
Verify:
  cd /Volumes/Work/swarmery/tools/swarmery && go vet ./... && go test -count=1 ./internal/phaserun/...
TICK CONTRACT: at start flip Status to In progress. The first commit holds only the new test file and it fails (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick them and do not try to perform them (no push, no PR, no merge, no production access); report done once every other criterion is ticked. When the last executable box is ticked, fill ## Completion Report (≤50 lines): what shipped, commits, verification output, deviations, and the three mandatory fields **Blocked calls**, **Delegation cost** and the one-sentence **What would have made this cheaper** — each written out even when empty, in the exact wording of core:workspace-plans resources/plan-format.md.
Cite the IDs you satisfy (D-n, SC-n) in the Completion Report; a decision you deliberately do not implement is written as `not implemented: D-n — <why>`.
Report back: the verify output and the Completion Report.
```

## Dependencies

Phase 2 (same file, `service.go`).

## Acceptance Criteria

- [ ] First commit holds only `merged_fix_test.go`, and `cd tools/swarmery && go test ./internal/phaserun -run TestMergedPhaseNoFix` fails on it
- [ ] `go test ./internal/phaserun -run TestMergedPhaseNoFix/start` passes: `StartWith` with `ReviewFix: true` and with `TDDFix: true` on a phase with `landing_state='merged'` returns `ErrPhaseMerged` and inserts no run; a plain `StartWith` on the same phase is not refused with `ErrPhaseMerged`
- [ ] `go test ./internal/phaserun -run TestMergedPhaseNoFix/review` passes: a FAIL review on a phase whose `landing_state` flips to `merged` during the run returns `fix=false` and the review verdict is still recorded
- [ ] `cd tools/swarmery && go vet ./... && go test -count=1 ./internal/phaserun/...` exit 0
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: `StartWith` is called by `startReviewFix` (`internal/phaserun/review.go:989`), the TDD fix start in `tdd_rounds.go` (`startTDDFix`, ~line 346), `Start`, and the API run handlers in `internal/api/phaserun.go`; `startReviewFix` has 1 caller (`internal/phaserun/service.go:1658`) (sources: rg)
- Reading `landing_state` fresh adds one query per review; negligible.

## Notes

Test globs are not in the guard: this phase creates a `_test.go` file.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
  - "tools/swarmery/internal/store/migrations/*.sql"
  - "scripts/tests/**/*"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Forecast

```yaml
kind: prior
written_at: 2026-12-20T12:00:00Z
areas: [tools/swarmery/internal/phaserun]
files: [tools/swarmery/internal/phaserun/service.go, tools/swarmery/internal/phaserun/review.go]
size_band: S
duration_band: 15m-90m
outcome: done
risks: ["the review fix decision may be split across reviewCycle and runAndHandle"]
confidence: 0.75
```

## Completion Report
