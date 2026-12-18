# Phase 16 — A missing test-first verdict is never a dead end
Status: Done
**Covers:** SC-16
**Repo:** `swarmery` · **Branch:** `fix/tdd-verdict-never-orphaned` · **Depends on:** 14, 15 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** high

## In plain words

Фаза з `**TDD:** on` блокує залежні фази, поки не має вердикту перевірки «спершу тести». Сьогодні вердикт може зникнути трьома шляхами, і після кожного немає жодної кнопки, яка б його отримала: (1) демон перезапустили (`make install`), поки перевірка йшла: прогін уже позначено `done`, а перевірку ніхто не перезапускає (фаза 12); (2) прогін зупинився з `kind: stop`, оператор виправив сам, PR злили, а перевірка запускається лише в кінці прогону зі станом `done` (фаза 15); (3) після злиття «Verify again» вимкнений, а повторна перевірка TDD доступна тільки як відповідь на TDD-рішення, якого немає, бо немає вердикту. Через це оператор п'ять разів у цьому плані (фази 2, 7, 12, 14, 15) вимикав TDD вручну після факту. Ця фаза робить так, що фаза без вердикту завжди або отримує його сама, або показує оператору одну кнопку, яка його отримує.

## Goal

The invariant this phase establishes: **a phase with `**TDD:** on` whose run is over and whose executor work is finished never sits on "carries no verdict" without either a check queued or an operator action shown.**

1. **Missing-verdict sweep (the net).** A new `(*phaserun.Service).TDDSweep(now time.Time) (started []int64, err error)` finds every phase where all hold: doc `tdd_mode` is `on`; `tdd_verdict` is empty; `run_state` is not `running` and the phase holds no run slot (`s.Slots.IsActive`); `run_branch` is not empty; no open decision of any kind on the phase; no plan run active on its plan (`planRunActive`); every executable criterion is ticked (`criteria_land_open` / `[MANUAL]` may stay open — this is "the executor's work is finished", the same test `classDetail` encodes). For each it calls `AdmitTDDRecheck` and runs `start` in a goroutine; a `*ReverifyRefusal` is logged once per phase per reason and skipped. The sweep runs once at boot, right after `phaserunSvc.HealStale()` (`cmd/swarmery/main.go` ≈ line 2931), and every 10 minutes on the same ticker pattern as the verify reaper (≈ line 3306), logging `swarmery tdd sweep started (interval 10m)`.
2. **Interrupted check is re-queued.** Covered by the sweep: a check killed by a daemon restart leaves exactly the state the sweep selects (phase 12, log line `tddcheck: repo=… red=3735811` followed by `swarmery shutting down`). No separate restart path.
3. **Adopted run gets the check.** Bring in the two commits on the unpushed local branch `fix/adopted-run-tdd-check` (`ce40ae5c` test, `800f5580` fix: "run the test-first check when an adopted run settles done") — cherry-pick them, keeping their test-first order. The sweep also covers this case; the cherry-pick makes it immediate instead of ≤ 10 minutes late.
4. **Operator action without a decision.** New route `POST /api/epics/{taskID}/phases/{phaseID}/tdd-check` → `svc.AdmitTDDRecheck(phaseID)`, answers `202 {"started": true}`, refusals through `writeReverifyRefusal` (same codes as "Verify again"). It works for a landed phase: `admitOnRunBranchAbortable` already recreates a landing-deleted run branch from the remote (`restoredRunBranch`, `reverify.go:325`). The phase JSON gains `canCheckTDD bool` = TDD on ∧ verdict empty ∧ run branch recorded ∧ not running ∧ no plan run active.
5. **The blocker says what to do.** `phasegate.go` ≈ line 409, the `case "":` text becomes: `"this phase asked for the test-first check (TDD: <mode>) and carries no verdict yet — the daemon re-runs it on its own within 10 minutes once the run's work is finished, or run it now with \"Check test-first\""`. The dashboard (the phase's completion-blocker block in `web/src/pages/plans`) shows a **Check test-first** button when `canCheckTDD`, posting to the route in Goal 4 and reloading the phase; disabled with a spinner while `verifyRunning`/a check is in flight.
6. **No new silent hold.** A sweep-started check that fails stamps `fail` and opens the existing TDD decision (`tddFollowUp` → `handOverTDD`), so the operator gets relaunch / accept / off — a real decision, not a missing verdict. The sweep never starts a fix round on a landed phase: when `landing_state = 'merged'`, the follow-up only hands over (no `startTDDFix`), because new commits on a merged branch land nowhere.

## Out of scope

- No change to what the check judges (`internal/tddcheck`) or to `tddApplies` for a run that stops with executable criteria open — a `partial` run with work left is still not checked at settle (the reasoning at `tdd.go:69–77` stands); the sweep picks it up once the criteria are ticked.
- No re-queue for the verifier or the reviewer — that is `working/2026/12/10/verify-inconclusive-lifecycle` phase 4.
- No auto-`**TDD allow:**` for an operator's edit of a first-commit test; such an edit fails the check and goes to the TDD decision (Goal 6).

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/phaserun/tdd_sweep.go` + `tdd_sweep_test.go`: `TDDSweep`, its selection query, the once-per-reason refusal log.
- Modify `tools/swarmery/internal/phaserun/tdd_rounds.go` (`AdmitTDDRecheck` ≈ line 545 / its follow-up): on a merged phase the follow-up hands over and never starts a fix round.
- Cherry-pick `ce40ae5c`, `800f5580` from `fix/adopted-run-tdd-check` (touches `phaserun` adopt/settle).
- Modify `tools/swarmery/cmd/swarmery/main.go`: boot sweep after `phaserunSvc.HealStale()`; 10-minute ticker next to the verify reaper.
- Modify `tools/swarmery/internal/api/routes.go` + a new `tools/swarmery/internal/api/phase_tdd_check.go` (+ test): the route.
- Modify `tools/swarmery/internal/api/epics.go` (≈ line 258 next to `CanReverify`, ≈ line 1264 where it is set): `CanCheckTDD`.
- Modify `tools/swarmery/internal/phasegate/phasegate.go` ≈ line 409 and the golden `tools/swarmery/internal/quality/testdata/nochange/golden_test.go:128` that pins the old text.
- Modify the phase completion-blocker component under `tools/swarmery/web/src/pages/plans/` (find it with `grep -rn "completionBlockers" tools/swarmery/web/src`), its API type, and its `lingui` strings (`npm run i18n:extract` or the project's extract script; uk translation in the `.po`).
- Modify `plugins/core/skills/workspace-plans/resources/plan-format.md` (`**TDD:**` row): one sentence — a missing verdict is re-checked by the daemon; turning TDD off after the fact is for a check that cannot pass, not for a check that never ran. Bump `plugins/core/.claude-plugin/plugin.json` patch and `marketplace.json` `metadata.version`.

## Implementation Details

- Selection query reads `epic_phases` (`tdd_mode`, `tdd_verdict`, `run_state`, `run_branch`, `criteria_land_open`, `landing_state`) and the decisions table for open decisions; the executable-criteria test re-reads the doc with `criteriaInDoc` (`service.go` ≈ line 1712) — `len(c.Unticked) == 0` — never a second parser.
- `tdd_mode` in the row is what the doc says now: a doc flipped to `off` drops out of the sweep with no extra code (phases 2, 7, 12, 14, 15 of this plan must stay untouched — a test pins that an `off` row with an empty verdict is not selected).
- `AdmitTDDRecheck` already refuses `running`, a plan run, no branch and a busy branch; the sweep must not duplicate those checks beyond the cheap SQL pre-filter.
- `tddGate` (one check at a time, `tdd.go:67`) serialises the sweep's checks with run-settle checks; the sweep starts at most one admitted check per tick so a backlog does not hold the gate for an hour.
- Refusal log key = `phaseID + refusal code`, kept in memory; a restart logs once more, which is fine.
- **Extends:** phaserun: one sweep + one follow-up guard; api: one route + one field; phasegate: one message; web: one button.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery (tools/swarmery + plugins/core). Isolated worktree, run branch.
Read first:
  - this plan's README (Objective, AD list) and the Completion Reports of phases 12, 14, 15 (each ends with a
    "Closed 2026-12-10" note: they are the three ways a verdict went missing);
  - tools/swarmery/internal/phaserun/tdd.go (tddApplies, tddStage, tddCheck, tddGate)
  - tools/swarmery/internal/phaserun/tdd_rounds.go (tddFollowUp, handOverTDD, startTDDFix, AdmitTDDRecheck)
  - tools/swarmery/internal/phaserun/reverify.go (admitOnRunBranchAbortable, restoredRunBranch, ReverifyRefusal)
  - tools/swarmery/internal/phaserun/service.go (settle defer ≈ 1400–1500, criteriaInDoc ≈ 1712, classDetail)
  - tools/swarmery/internal/api/phase_decision_answer.go (answerTDDDecision: how rerun-check is wired today)
  - tools/swarmery/internal/api/epics.go (CanReverify ≈ 258 and ≈ 1264)
  - tools/swarmery/internal/phasegate/phasegate.go ≈ 395–420
  - tools/swarmery/cmd/swarmery/main.go (phaserunSvc.HealStale ≈ 2931, verify reaper ticker ≈ 3306)
  - git log --oneline main..fix/adopted-run-tdd-check  (ce40ae5c test, 800f5580 fix)
Tasks:
1. TDD — first commit ONLY tests (no non-test file, no golden that is not a test fixture):
   - phaserun tdd_sweep_test.go: selected = TDD on + empty verdict + done + branch + all executable criteria ticked
     (an open [LAND] is fine); NOT selected: TDD off with empty verdict; verdict present; running/slot held;
     open decision; plan run active; an executable criterion unticked. A selected phase gets a stamped verdict
     through the fake checker. A refusal is logged once per phase+code across two ticks. At most one check
     started per tick.
   - phaserun: a sweep-started FAIL on a phase with landing_state='merged' opens the TDD decision and starts
     NO fix round.
   - api phase_tdd_check_test.go: 202 on an eligible phase; 422 tdd-off; 409 phase-running; canCheckTDD true/false
     in the epic payload for the same fixtures.
   - phasegate: the new no-verdict text; update the nochange golden expectation in the same commit only if it is a
     _test.go file.
   - web: the blocker renders "Check test-first" when canCheckTDD, posts to the route, hides otherwise.
   Commit "test(swarmery): a missing test-first verdict is never a dead end (failing first)".
2. git cherry-pick ce40ae5c 800f5580 (keep order; resolve conflicts in favour of main's current code + the fix).
3. Implement: tdd_sweep.go; merged-phase guard in the follow-up; main.go boot + ticker; route + CanCheckTDD;
   phasegate text; web button + lingui strings (en + uk); plan-format.md sentence; core semver patch bump +
   marketplace metadata.version.
Verify (unset SWARMERY_ROUTE_PHASERUN SWARMERY_ROUTE_POLICY first):
  cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/phaserun/... ./internal/phasegate/... ./internal/quality/... -count=1 -timeout 30m
  cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api/... -count=1 -timeout 30m
  cd /Volumes/Work/swarmery/tools/swarmery/web && npm test -- --maxWorkers=3
  cd /Volumes/Work/swarmery/tools/swarmery && make build
  bash /Volumes/Work/swarmery/scripts/scan-flavor.sh
TICK CONTRACT: set Status: In progress at start; tick each criterion in THIS doc (the lent copy) right after its
check passes; [LAND] and [MANUAL] are not yours; fill ## Completion Report incl. Decisions not in the doc, Blocked
calls, Delegation cost, What would have made this cheaper.
Report back: commits, test tails, deviations.
```

## Dependencies

Phases 14 and 15 (both edit `phaserun` settle/relaunch code this phase touches; both landed). Do not run alongside phase 13 (edits `tddcheck`/`phaserun/review.go`) or `verify-inconclusive-lifecycle` phase 4 (edits `HealStale` and the boot sequence in `main.go`); rebase onto whichever lands first.

## Acceptance Criteria

- [x] `go test ./internal/phaserun/ -run 'TestTDDSweep' -count=1 -timeout 30m` passes with the selection, refusal-once, one-per-tick and merged-no-fix-round cases from the prompt
- [x] `git log --oneline main..HEAD` on the run branch contains the cherry-picked `run the test-first check when an adopted run settles done` commit, and its test passes in `go test ./internal/phaserun/... -count=1 -timeout 30m`
- [x] `go test ./internal/api/ -run 'TestPhaseTDDCheck|TestEpicPayloadCanCheckTDD' -count=1 -timeout 30m` passes (202, 422 tdd-off, 409 running, canCheckTDD true/false)
- [x] `go test ./internal/phasegate/... ./internal/quality/... -count=1` passes with the new no-verdict text
- [x] `npm test` in `tools/swarmery/web` passes, including the "Check test-first" button test
- [x] `grep -n "tdd sweep started" tools/swarmery/cmd/swarmery/main.go` matches, and `make build` succeeds
- [x] `bash scripts/scan-flavor.sh` reports `✓ clean`
- [x] [LAND] phase PR merged into main
- [x] [MANUAL] after `make install`: the daemon log shows `swarmery tdd sweep started (interval 10m)`, and a TDD-on phase with no verdict (restart the daemon during a test-first check to make one) gets a verdict without any operator action

## Risks

- Blast radius: every TDD-on phase in every plan gains an automatic check after its run; a sweep bug could start checks repeatedly. Mitigation: selection requires an empty verdict, and a stamped verdict (even `error`) removes the phase from the selection; one check per tick.
- A landed phase whose remote branch was deleted cannot be restored: `AdmitTDDRecheck` refuses `no-run-branch`, logged once; the operator turns TDD off for that phase with a reason. Named in the blocker text only if the refusal happened (out of scope to persist it).
- Cherry-pick conflicts with phase 14/15 changes in `service.go`. Mitigation: phases 14 and 15 are merged; resolve toward main.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Forecast

```yaml
kind: prior
written_at: 2026-12-10T16:30:00Z
areas: [internal/phaserun, internal/api, internal/phasegate, web/src/pages/plans, cmd/swarmery, plugins/core]
files:
  - tools/swarmery/internal/phaserun/tdd_sweep.go
  - tools/swarmery/internal/api/phase_tdd_check.go
  - tools/swarmery/internal/phasegate/phasegate.go
size_band: M
duration_band: 90m-4h
outcome: done
risks: [cherry-pick conflicts in service.go, lingui extract on Node < 22.18]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-12-10T16:20:00Z
areas: [internal/phaserun, internal/api, internal/phasegate, internal/quality, web/src/pages/plans, web/src/api, web/src/locales, cmd/swarmery, plugins/core]
files:
  - tools/swarmery/internal/phaserun/tdd_sweep.go
  - tools/swarmery/internal/phaserun/tdd_rounds.go
  - tools/swarmery/internal/phaserun/service.go
  - tools/swarmery/internal/api/phase_tdd_check.go
  - tools/swarmery/internal/api/routes.go
  - tools/swarmery/internal/api/epics.go
  - tools/swarmery/internal/phasegate/phasegate.go
  - tools/swarmery/cmd/swarmery/main.go
  - tools/swarmery/web/src/pages/plans/CheckTestFirstButton.tsx
  - tools/swarmery/web/src/pages/plans/PhaseStateBlock.tsx
  - plugins/core/skills/workspace-plans/resources/plan-format.md
  - plugins/core/.claude-plugin/plugin.json
  - .claude-plugin/marketplace.json
size_band: M
duration_band: 90m-4h
outcome: done
risks: [cherry-pick of adopt.go clean (no conflicting change on main), lingui extract on Node < 22.18, api tests slow under load]
confidence: 0.75
```

## Decisions

## Completion Report

**Covers SC-16.** A `**TDD:** on` phase whose run is over and whose executor work is finished no longer gets stuck on "carries no verdict". Either the daemon runs the check itself, or the operator gets one button that runs it.

### What shipped (Goals 1–6)
- **Goal 1, the sweep:** `tools/swarmery/internal/phaserun/tdd_sweep.go` adds `(*Service).TDDSweep(time.Time) ([]int64, error)`.
  - An SQL pre-filter picks phases where: `tdd_mode='on'`, the verdict is empty, the phase is not running, a run branch is recorded, it has no open `phase_decisions` row, and no non-orchestrate plan run is active on its plan.
  - It then skips any phase whose slot is held (`Slots.IsActive`) or that still has unticked executable criteria. The criteria are re-read with `criteriaInDoc`; open `[LAND]`/`[MANUAL]` items are allowed.
  - Admission goes through `AdmitTDDRecheck`, and the check runs via `s.Go(start)`. At most one check is admitted per tick. A full pool (`NoSlotError`) ends the tick.
  - Refusals are logged once per `phaseID/code`, kept in memory in `Service.tddSweepRefused`.
  - `TDDCheckEligible` is the pure row predicate, shared with the API.
  - In `cmd/swarmery/main.go`, a boot pass plus a `phaserun.TDDSweepInterval` (10m) ticker log `swarmery tdd sweep started (interval 10m)`.
- **Goal 2, interrupted check:** covered by the sweep. There is no separate restart path.
- **Goal 3, adopted run:** cherry-picked `ce40ae5c` → `73437501` (test) and `800f5580` → `ac27e32f` (fix), in their original order with no conflicts. `TestAdopt_*` passes.
- **Goal 4, route and flag:**
  - `POST /api/epics/{taskId}/phases/{phaseId}/tdd-check` (`internal/api/phase_tdd_check.go`, wired in `routes.go`) answers `202 {"started":true}`. Refusals go through `writeReverifyRefusal`.
  - `epicPhaseDTO.CanCheckTDD` (`canCheckTDD`) is true only when: `TDDCheckEligible` holds, the slot is not in flight (`phaserunSvc.InFlight`), and no non-orchestrate plan run is active (`applyExecutorState`).
- **Goal 5, blocker text:** the `phasegate.go` text for a missing verdict is now the one the doc specifies. The `nochange` golden is updated to match.
  - Web: new `CheckTestFirstButton.tsx`, rendered in `PhaseStateBlock`'s "Why it is stuck" controls. It shows only when `canCheckTDD`, and is disabled with a spinner while its request is in flight or `verifyRunning` is set.
  - Also added: `checkTestFirst()` in `api/phasereport.ts` and `canCheckTDD?` in `api/types.ts`.
  - Lingui strings are extracted; the uk entries are filled in `plans.po` and `shared.po`, 0 missing.
- **Goal 6, no new silent hold:** `tddFollowUp` gets a `landing_state = 'merged'` guard. A fail on a merged phase hands over to the TDD decision (relaunch / accept / off) and never starts a fix round. An unmerged fixable fail still gets its fix round (pinned by a test).
- **Docs:** `plan-format.md`'s `**TDD:**` row gains the sentence that a missing verdict is re-checked, and turning the check off is for a check that cannot pass. Core is bumped 3.42.1 → 3.42.2 in `plugin.json` and the marketplace `metadata.version`.

### Commits (`swarm/phase-99055`)
`370f7998` failing tests (TDD red) · `73437501` + `ac27e32f` cherry-pick · `03ae1fbf` phaserun sweep + merged guard · `fdb6ddd0` phasegate text · `a8a22e77` api route + canCheckTDD · `a5a32d25` main.go boot + ticker · `f6ecfd5a` web button + en/uk · `ea2f7a92` plan-format + core 3.42.2.

### Verification
- The red commit failed:
  - phaserun/api: build errors (`TDDSweep`/`CanCheckTDD` undefined).
  - phasegate/quality: FAIL.
  - vitest: the module was missing.
- `go test ./internal/phaserun/... ./internal/phasegate/... ./internal/quality/... -count=1 -timeout 30m` → `ok phaserun 86.7s`, `ok phasegate`, `ok quality`. This includes `TestTDDSweep_*` (selection, the 8 leave-alone cases, one-per-tick, refusal logged once, merged → no fix round, unmerged → fix round) and `TestAdopt_*`.
- `go test ./internal/api/... -count=1 -timeout 30m` → `ok 85.4s`, including `TestPhaseTDDCheck_Accepted_202`, `_TDDOff_422`, `_Running_409` and `TestEpicPayloadCanCheckTDD`.
- `npm test -- --maxWorkers=3` → `Test Files 213 passed`, `Tests 2327 passed`.
- `make build` → exit 0, binary built. The tree was clean afterwards.
- `scan-flavor.sh` → `✓ clean`. Both manifests parse as JSON.

### Deviations
- **The boot sweep runs later than the doc says.** The doc asks for it right after `HealStale()`. It runs instead as the first pass of the ticker goroutine, next to the verify reaper. Running it at ≈ line 2931 would start a check, and possibly a fix round via `StartWith`, on its own goroutine while `main` was still assigning `phaserunSvc.Verify/Review/Actuals/Decide…` (lines 2945–3136). That is a data race. At the new spot, every seam is wired before the first pass. The behaviour is the same: one pass at boot, then every 10 minutes.
- **Duplicate test helper removed.** My first-commit test declared `captureLog`, which was identical to a helper in `delete_branch_tip_test.go`. Editing the first-commit test would have tripped the frozen check, so I deleted the older duplicate (plus its unused `bytes`/`log` imports) in `03ae1fbf`. No first-commit test was edited.
- **`canCheckTDD` also requires the slot to be free.** "Not running" includes `!InFlight`, so the button hides while a check that was just admitted holds the slot, instead of coming back and earning a 409.
- **Button placement.** The button sits in the state block's controls row, which every tab shows, rather than inside a dedicated completion-blocker block: the web app has no component that renders `completionBlockers` directly.

### Where reality diverged
The prior forecast is accurate on size and outcome. The cherry-pick was conflict-free, and Lingui ran fine on Node 22.23. The surprises were the `main.go` wiring-order race above and the watchdog's worker budget: it counts a background `go test` against vitest's workers, so the suites had to run one after another.

### Decisions not in the doc, blocked calls, cost
- Decisions not in the doc: the four deviations above.
- Blocked calls:
  - `phase-guard` refused a Bash command that named `.swarmery/plan/`, so ticks were made with the Edit tool.
  - The swarmery watchdog stopped one vitest run because Go tests were running in parallel. I reran it alone.
- Delegation cost: none. No subagents were used.
- What would have made this cheaper:
  - Name the existing `captureLog` helper in the test prompt.
  - Say that `main.go` wires `phaserunSvc` fields after `HealStale`.

### Not mine
`[LAND]` (PR merge) and `[MANUAL]` (daemon log line, and a restart mid-check getting a verdict with no operator action) are left for the operator.
