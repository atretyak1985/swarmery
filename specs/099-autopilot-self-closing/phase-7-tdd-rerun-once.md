# Phase 7 — A failed test-first check is rerun once before anyone is asked
Status: In progress
**Covers:** SC-8
**Depends on decisions:** D-2
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** — · **Estimate:** M
**Verify:** off
**Review:** on
**TDD:** on
**Effort:** high

## In plain words

Перевірка «спершу тести» запускає набори тестів, і нестабільний тест може впасти випадково. Сьогодні саме так одна така випадкова поразка відкрила питання до оператора, хоча повторний запуск одразу пройшов. Ця фаза змушує демона спершу самому один раз повторити перевірку на тому самому коміті і лише після другої поразки відкривати питання. Повтор робиться тільки для тих перевірок, які справді ганяють тести — помилку в історії комітів повтор не змінить. Для кожного коміту повтор буває не більше одного разу, тож нескінченного циклу не буде.

## Goal

`tddFollowUp` reruns a suite-running check once per branch tip before `handOverTDD` opens or refreshes a decision (SC-8).

## Out of scope

- No rerun for a `history`-class failure that does not run a suite (first commit not tests-only, tests edited after the first commit).
- No change to `maxAutoTDDRounds` or the fix-round prompt.
- No rerun of the verification (`verify`) stage — only the test-first check.
- No decision answering (phase 8).
- No schema change, no migration: the "already rerun at this tip" fact is kept in memory.

## Files to Create / Files to Modify

- Modify `tools/swarmery/internal/phaserun/tdd_rounds.go` — `tddFollowUp` returns a second signal (`rerun bool`, or an enum replacing `fix bool`) set when: the verdict is `fail` or `error`, the check is one that runs a suite (`tddcheck.CheckGreen`, the red-at-first-commit check, and every `error` verdict — read `internal/tddcheck` for the exact constants), no undecided test-first decision is open, the decision has not been answered `accept`, and `s.tddReran` holds no entry for `phaseID+"@"+<branch tip sha>`. It stores that entry and returns `rerun`; it does NOT call `handOverTDD` in that case.
- Modify `tools/swarmery/internal/phaserun/service.go` (the caller at ~line 1603) and the recheck caller in `tdd_rounds.go` (~line 597) — after the slot is released, a `rerun` signal starts `AdmitTDDRecheck(phaseID)` and spawns it (`s.spawn(start)`), exactly as the sweep does; an admission refusal logs and falls back to `handOverTDD` so a decision still opens.
- Add field `tddReran sync.Map` on `Service`.
- Create `tools/swarmery/internal/phaserun/tdd_rerun_test.go`.

## Implementation Details

The branch tip is `v.Commit` when the verdict names the tip, otherwise read it with `s.branchTip(root, info.RunBranch)` (`service.go` ~2290). The merged-phase case (`info.LandingState == landingMerged`, `tdd_rounds.go:233`) also gets the one rerun before its hand-over — that is today's exact incident. A pass on the rerun goes through the existing `VerdictPass` arm (resets rounds, closes a moot decision). The rerun's own failure at the same tip finds the map entry and hands over as today, with the question text unchanged except `after %d automatic fix round(s)` gains `and 1 automatic re-check` when a rerun happened (pass the fact to `tddQuestion`).

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, on your run branch. First `git fetch origin main && git merge origin/main` (a merge, never a rebase).
Read first: CLAUDE.md, specs/099-autopilot-self-closing/README.md (AD-8) and spec.md (SC-8), this doc.
Then read: tools/swarmery/internal/phaserun/tdd_rounds.go (whole file: tddFollowUp 204, tddQuestion 249, handOverTDD 290, AdmitTDDRecheck 564 and its caller ~597), internal/phaserun/tdd.go (tddStage, tddCheck), internal/phaserun/tdd_sweep.go (how a recheck is admitted and spawned), internal/tddcheck (Verdict, Check* and Class* constants), internal/phaserun/service.go ~1595-1665 (where tddFollowUp's result is acted on after the slot is released).
Tasks: the Files and Implementation sections. Tests first, committed alone and failing; tag tests SC-8.
Do NOT: rerun a history failure, change maxAutoTDDRounds, persist the rerun fact in the database, or answer any decision.
Verify:
  cd /Volumes/Work/swarmery/tools/swarmery && go vet ./... && go test -count=1 ./internal/phaserun/... ./internal/tddcheck/...
TICK CONTRACT: at start flip Status to In progress. The first commit holds only the new test file and it fails (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick them and do not try to perform them (no push, no PR, no merge, no production access); report done once every other criterion is ticked. When the last executable box is ticked, fill ## Completion Report (≤50 lines): what shipped, commits, verification output, deviations, and the three mandatory fields **Blocked calls**, **Delegation cost** and the one-sentence **What would have made this cheaper** — each written out even when empty, in the exact wording of core:workspace-plans resources/plan-format.md.
Cite the IDs you satisfy (D-n, SC-n) in the Completion Report; a decision you deliberately do not implement is written as `not implemented: D-n — <why>`.
Report back: the verify output and the Completion Report.
```

## Dependencies

None. Phase 8 waits for this phase (both edit `tdd_rounds.go`).

## Acceptance Criteria

- [x] First commit holds only `tdd_rerun_test.go`, and `cd tools/swarmery && go test ./internal/phaserun -run TestTDDRerunOnce` fails on it
- [x] `go test ./internal/phaserun -run TestTDDRerunOnce/flaky` passes: a fixable `green` fail at tip X followed by a pass at tip X opens 0 test-first decisions and the check ran 2 times
- [x] `go test ./internal/phaserun -run TestTDDRerunOnce/twice` passes: two `green` fails at tip X open exactly 1 decision, whose question contains `1 automatic re-check`, and the check ran 2 times (not 3)
- [x] `go test ./internal/phaserun -run TestTDDRerunOnce/merged` passes: on a phase with `landing_state='merged'`, a first fail reruns instead of handing over
- [x] `go test ./internal/phaserun -run TestTDDRerunOnce/history` passes: a history-class fail (first commit not tests-only) opens its decision at once with 0 reruns
- [x] `go test ./internal/phaserun -run TestTDDRerunOnce/newtip` passes: a fail at tip Y after a rerun at tip X earns its own rerun
- [x] `cd tools/swarmery && go vet ./... && go test -count=1 ./internal/phaserun/... ./internal/tddcheck/...` exit 0
- [x] [LAND] phase PR merged into main

## Risks

- Blast radius: `tddFollowUp` has 2 callers (`internal/phaserun/service.go:1603`, `internal/phaserun/tdd_rounds.go:597`); `handOverTDD` 2 internal callers (`tdd_rounds.go:231`, `:243`); `AdmitTDDRecheck` is also called by `internal/api/phase_decision_answer.go:300`, `internal/api/phase_tdd_check.go:41`, `internal/phaserun/adopt.go:180` and `tdd_sweep.go:106` (unchanged) (sources: rg)
- The daemon's single test slot (`tddGate`) is held twice as long for a failing phase; one rerun per tip bounds it.
- A restart forgets the in-memory fact: at most one extra rerun per tip, accepted.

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

## Review

```yaml
kind: review
round: 1
verdict: PASS
complete: true
scope_left: []
findings: []
resolves: []
ids:
  - id: tddcheck.CheckGreen
    evidence: tools/swarmery/internal/tddcheck/tddcheck.go:101
  - id: tddcheck.CheckRed
    evidence: tools/swarmery/internal/tddcheck/tddcheck.go:99
  - id: Service.branchTip
    evidence: tools/swarmery/internal/phaserun/service.go:2315
  - id: Service.planRunActive
    evidence: tools/swarmery/internal/phaserun/service.go:2577
drift: []
checked_callers:
  - tools/swarmery/internal/phaserun/service.go:1619
  - tools/swarmery/internal/phaserun/tdd_rounds.go:710
  - tools/swarmery/internal/phaserun/tdd_rounds.go:296
  - tools/swarmery/internal/phaserun/tdd_rounds.go:315
  - tools/swarmery/internal/api/phase_decision_answer.go:300
  - tools/swarmery/internal/api/phase_tdd_check.go:41
  - tools/swarmery/internal/phaserun/adopt.go:180
  - tools/swarmery/internal/phaserun/tdd_sweep.go:106
source: daemon
written_at: "2026-12-20T17:40:19Z"
```

## Forecast

```yaml
kind: prior
written_at: 2026-12-20T12:00:00Z
areas: [tools/swarmery/internal/phaserun]
files: [tools/swarmery/internal/phaserun/tdd_rounds.go, tools/swarmery/internal/phaserun/service.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["the recheck path holds a slot the rerun needs, so the rerun must start after release", "the red-at-first-commit check constant may be named differently"]
confidence: 0.6
```

```yaml
kind: posterior
written_at: 2026-12-20T17:40:00Z
areas: [tools/swarmery/internal/phaserun]
files: [tools/swarmery/internal/phaserun/tdd_rounds.go, tools/swarmery/internal/phaserun/service.go, tools/swarmery/internal/phaserun/tdd_rerun_test.go, tools/swarmery/internal/phaserun/tdd_rounds_test.go, tools/swarmery/internal/phaserun/tdd_sweep_test.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["the run path skips review/verify for a round going back to the executor; a rerun must not leave a passing run ungraded", "a refused rerun admission must not cost the phase its automatic fix round", "two existing tests pin one check per failure and change by design"]
confidence: 0.75
```

## Completion Report

**Shipped (SC-8).** `tddFollowUp` now returns `tddNext` (none / fix / rerun) in place of `fix bool`. A `fail` of `green` or `red`, or any `error`, is re-run once per `phaseID@<tip>` before a fix round or a hand-over. This applies unless a test-first decision is already open or accepted. The tip is `v.Commit` for `green`, otherwise `branchTip(RepoRoot, RunBranch)`. The rerun is checked before the merged case, so a landed phase also gets its one rerun. The fact lives in the new `Service.tddReran sync.Map`, in memory only. Both callers start `AdmitTDDRecheck` and `s.spawn(start)` after the slot is released: `startTDDRerun` in `tdd_rounds.go`, called from the run's defer in `service.go` and from the recheck closure. A pass on the rerun goes through the existing `VerdictPass` arm. A second fail at the same tip finds the entry and continues as before. The fixable question gains `and 1 automatic re-check` (`tddQuestion(v, rounds, reran)`).

**Commits.** `34431d33` test (tests only, failing: flaky/twice/merged/newtip red on the untouched code) · `80453a19` feat.

**Verification.** `cd tools/swarmery && go vet ./... && go test -count=1 ./internal/phaserun/... ./internal/tddcheck/...` → exit 0 (`ok phaserun 232.1s`, `ok tddcheck 23.7s`). `TestTDDRerunOnce/{flaky,twice,merged,history,newtip}` all PASS. `go test ./internal/api -run 'TDD|Decision'` ok. gofmt clean.

**Deviations.**
- A refused rerun admission does not go straight to `handOverTDD`. It forgets the claim and follows the verdict up again with the rerun ruled out: a fix round when one is owed, otherwise the hand-over. Going straight to `handOverTDD` would have taken the automatic fix rounds away from every phase whose rerun is refused. A decision still opens whenever the old code opened one.
- In the run path, a rerun is not treated as a round going back to the executor: review and verify still grade the tree. A rerun that passes starts nothing that would grade it later, and no review sweep exists. The cost: when the rerun fails and a fix round follows, the review and verify sessions for that tip were spent on a tree the round changes. `TestTDDFixableStartsBoundedFixRounds` now expects `1+maxAutoTDDRounds` verifier calls (it was 1).
- A pending rerun gives way to a review fix round: its claim is dropped, and the round ends with a check of its own. With no review fix, the rerun runs and the plan review still follows.
- Existing tests updated by design: `TestTDDSweep_MergedFailHandsOverWithoutAFixRound` now expects 2 checks. 4 direct `tddFollowUp` calls in `tdd_rounds_test.go` now compare against `tddNextNone`.
- No rerun when the tip cannot be read: the admission would refuse anyway.

**Decisions not in the doc**
- Refused rerun → normal follow-up without rerun (fix round or hand-over) — tools/swarmery/internal/phaserun/tdd_rounds.go:348
- Run-path rerun still grades (review/verify) — tools/swarmery/internal/phaserun/service.go:1620
- Rerun yields to a review fix round — tools/swarmery/internal/phaserun/service.go:1680
- Rerun ordered before the merged case and after the open/accepted-decision cases — tools/swarmery/internal/phaserun/tdd_rounds.go:298
- Unknown tip → no rerun — tools/swarmery/internal/phaserun/tdd_rounds.go:238

**Where reality diverged.** The prior did not anticipate how the rerun interacts with the run path's "skip grading on a fix round" rule and with the review fix round. Both were settled as listed above. The work stayed in band M.

**Blocked calls** — 1: a Bash python edit of the lent phase doc was refused by phase-guard (it protects `.swarmery/plan/**` from Bash). I made every doc edit with the Edit tool instead.

**Delegation cost** — none.

**What would have made this cheaper** — The doc could have said whether a rerun signalled at the end of a run counts as a round going back to the executor for grading.
