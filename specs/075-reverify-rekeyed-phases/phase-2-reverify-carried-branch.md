# Phase 2 — «Verify again» on re-keyed rows
Status: Done
**Covers:** SC-4, SC-5, SC-6, SC-7
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `fix/reverify-rekeyed-phases` (on top of phase 1) · **Depends on:** 1 · **Estimate:** 90m-4h
**Verify:** normal
**Review:** on

## Goal

A phase whose row was re-keyed (its `run_branch` is `swarm/phase-<old id>`) can be
re-verified. The worktree is the carried branch, and the verdict lands on the current row.

## Files to Modify

- `tools/swarmery/internal/runcore/worktrees.go` — add `PhaseTaskNameFromBranch` beside `PhaseBranch` (line 39) and `PhaseTaskName` (line 52); its test goes in that package's existing worktrees test file.
- `tools/swarmery/internal/phaserun/reverify.go` — `AdmitReverify` (120–230).
- `tools/swarmery/internal/phaserun/reverify_test.go`, `tools/swarmery/internal/api/phase_reverify_test.go`.
- `tools/swarmery/docs/guides/guide-plans.md` and `tools/swarmery/docs/guides/uk/guide-plans.md` — the «Verify again» paragraph (≈482).

## Implementation Details

**runcore.**
```go
// PhaseTaskNameFromBranch inverts PhaseBranch: "swarm/phase-<digits>" → "phase-<digits>".
// ok=false for anything else, so a hand-made or foreign branch is never guessed at.
func PhaseTaskNameFromBranch(branch string) (taskName string, ok bool)
```
Table test: `swarm/phase-40368` → `phase-40368`, ok. False for `swarm/phase-`,
`swarm/phase-12a`, `feat/x`, `swarm/plan-657` and `""`.

**AdmitReverify.** Replace the guard at line 145 (`if want := runcore.PhaseBranch(phaseID); info.RunBranch != want`) with:
1. `taskName, ok := runcore.PhaseTaskNameFromBranch(info.RunBranch)`. `!ok` ⇒ `422 no-run-branch`, `"the phase's run branch %s is not a phase run branch (swarm/phase-<id>) — it cannot be re-verified"`.
2. Ownership (D5): `SELECT id FROM epic_phases WHERE run_branch=? AND id<>? LIMIT 1`. A hit ⇒ `409 branch-busy`, `"run branch %s is also claimed by phase %d — resolve the duplicate before re-verifying"`.

Use `taskName` for `leftoverWorktree(…)` (line ≈195) and `AcquireExisting(…)` (line ≈209)
instead of `runcore.PhaseTaskName(phaseID)`. Keep `s.slotKey(phaseID)` as it is. Delete
the comment block above the old guard and replace it with one stating D4. Grep the file
for any other `PhaseTaskName(phaseID)` / `PhaseBranch(phaseID)` use on this path and
switch it the same way.

**Tests (phaserun, real git + worktree.Manager like `TestReverifyGradesTheRunIntervalAndTouchesNothing`).**
- Re-keyed row: the row's id is N, `run_branch = swarm/phase-<M>` (M≠N), and that branch exists with 2 commits. Expect `VerifyPhase` called once with `Branch == swarm/phase-<M>`, `StartPoint == run_start_point` and a worktree on that branch. Afterwards the worktree is removed, the branch kept, and the slot released.
- `run_branch = feat/foo` ⇒ `no-run-branch`.
- A second row with the same `run_branch` ⇒ `branch-busy`, and no slot is held after.
- The existing test that pinned the old "ran under a previous phase id" refusal is updated to the new behaviour; do not delete its coverage.

**API test.** `POST …/verify` on a re-keyed row ⇒ 202, and `canReverify` is true for it in `GET /api/epics`.

**End-to-end (phaserun or api, with phase 1 in).** Stub the verifier to return `pass`.
Verify that `epic_phases.verify_verdict` of the CURRENT row id becomes `pass`.

**Guide.** Append to the «Verify again» paragraph: an archived or renamed phase keeps its
run branch and can be re-verified, and a verdict that lands after such a move follows the
phase to its new row. Write the same in uk.

## Copy-paste Agent Prompt

```text
You are implementing Phase 2 of the plan at
/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/18/reverify-rekeyed-phases/plan/
in /Volumes/Work/swarmery (isolated worktree), branch fix/reverify-rekeyed-phases with phase 1 committed.

Read first:
- plan/README.md (D4–D6), plan/spec.md (SC-4..SC-7), phase-1-stamp-successor.md
- tools/swarmery/internal/phaserun/reverify.go (whole file)
- tools/swarmery/internal/phaserun/reverify_test.go (fixtures: newTempRepo, fixture, readyForReverify, newTestService)
- tools/swarmery/internal/api/phase_reverify_test.go (makeReverifiable, attachReverify)
- tools/swarmery/internal/runcore — PhaseBranch / PhaseTaskName
- tools/swarmery/docs/guides/guide-plans.md ≈470–495 and its uk twin

Tasks:
1. PhaseTaskNameFromBranch + table test.
2. AdmitReverify: derived task name, ownership check; tests for re-keyed / foreign branch / duplicate owner; update the old refusal test.
3. API test (202 + canReverify on a re-keyed row) and the end-to-end verdict-on-current-row test.
4. Guide paragraph en + uk.
5. gofmt; commit `fix(phaserun): re-verify a phase whose row was re-keyed`, explicit paths only.

Verification (use your worktree path):
- go -C /Volumes/Work/swarmery/tools/swarmery vet ./internal/phaserun/... ./internal/runcore/... ./internal/api/...
- env -u SWARMERY_ROUTE_POLICY -u SWARMERY_ROUTE_MODE -u SWARMERY_ROUTE_PHASERUN go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/runcore ./internal/phaserun ./internal/api -run 'Reverify|PhaseTaskName|Doc|Guide' -count=1 -timeout 30m

TICK CONTRACT: the platform renders this doc live. At start flip Status: to In progress.
The moment a task's verification passes, edit THIS phase doc (by the path your execution
contract gave you) and flip every Acceptance Criteria checkbox it satisfies - [ ] → - [x],
one edit per task, never batched. [LAND]/[MANUAL] criteria are not yours. When the last
executable checkbox is ticked, fill ## Completion Report (what shipped, commits,
verification output, deviations, Blocked calls, Delegation cost, What would have made this
cheaper — ≤50 lines).

Report back: commit, test output, deviations from D4–D6.
```

## Dependencies

Phase 1 (`stampPhaseVerdict`) for the end-to-end assertion.

## Acceptance Criteria

- [x] `runcore.PhaseTaskNameFromBranch` exists, and its table test covers the accepted shape and the five rejected ones.
- [x] A re-keyed row (`run_branch = swarm/phase-<M>`, id N≠M) is admitted. The verifier is called once with that branch and `StartPoint == run_start_point`. Afterwards the worktree is removed, the branch kept, and the slot released.
- [x] `run_branch = feat/foo` ⇒ `422 no-run-branch`; a second row claiming the branch ⇒ `409 branch-busy` with no slot held afterwards.
- [x] The old "ran under a previous phase id" refusal test is replaced by the new behaviour (`grep -c "previous phase id" internal/phaserun/reverify.go` = 0).
- [x] API: `POST …/verify` on a re-keyed row ⇒ 202, and `canReverify` is true for it.
- [x] End-to-end: with a stubbed `pass`, the CURRENT row's `verify_verdict` becomes `pass`.
- [x] Guide en + uk updated, and the docs tests stay green.

## Notes

- Do not change `ReverifyEligible` (D6). The shape and ownership checks are admission-time only.

## Forecast

```yaml
kind: prior
written_at: 2026-10-18T20:15:00Z
areas: [internal/phaserun, internal/runcore, internal/api, docs/guides]
files: [internal/phaserun/reverify.go, internal/phaserun/reverify_test.go, internal/api/phase_reverify_test.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["the leftover-worktree path is derived from the task name in more than one place", "internal/api tests slow under load"]
confidence: 0.7
```

## Completion Report

**What shipped.** «Verify again» now admits a re-keyed row.
- `runcore.PhaseTaskNameFromBranch` (`internal/runcore/worktrees.go`) inverts `PhaseBranch`. It accepts ASCII digits only and does not use `strconv`, so `+`/`-` prefixes and overflow cannot occur.
- In `AdmitReverify` (`internal/phaserun/reverify.go`), the old id-equality guard is replaced by two checks, both before the slot is taken:
  - shape: anything other than `swarm/phase-<digits>` is refused with `422 no-run-branch`;
  - ownership: when another row claims the branch (`otherBranchOwner`, `run_branch=? AND id<>?`), it refuses with `409 branch-busy` naming that phase.
- The derived task name now feeds both `leftoverWorktree` and `AcquireExisting`.
- `slotKey(phaseID)` and `ReverifyEligible` are unchanged, per D6.
- The guides gain one parallel sentence each in en and uk.

**Files / commits.** `fcd157da` fix(phaserun): re-verify a phase whose row was re-keyed — 7 files, +447/−12 (`runcore/worktrees{,_test}.go`, `phaserun/reverify{,_test}.go`, `api/phase_reverify_test.go`, `docs/guides/{,uk/}guide-plans.md`).

**Tests → criteria.**
| Criterion | Test |
|---|---|
| Branch shape | `TestPhaseTaskNameFromBranch` |
| Re-keyed admit; worktree removed, branch kept, slot released | `TestReverifyReKeyedRowGradesTheCarriedBranch` |
| SC-6 derived leftover | `TestReverifyReKeyedRowInspectsTheDerivedLeftover` |
| Refusals, no slot held | `TestReverifyRefusals/{foreign_branch,…non-numeric…,branch_claimed_by_another_row}`, `TestReverifyBranchBusyNamesTheOtherOwner`, `api.TestPhaseReverify_CodedRefusals` |
| API 202 + `canReverify` | `api.TestPhaseReverify_ReKeyedRow_202` |
| E2E verdict on the current row (real `verify.NewService`, only the claude runner stubbed) | `TestReverifyReKeyedRowStampsTheVerdictOnTheCurrentRow` |
| Re-key during grading | `TestReverifyVerdictFollowsAReKeyDuringGrading` |

**Verification (controller, reconciled tree, env-stripped).**
```
gofmt -l (5 changed Go files) → empty;  go vet phaserun/runcore/api → 0
ok runcore 2.153s | ok phaserun 59.729s | ok api 27.942s   (-run 'Reverify|PhaseTaskName|Doc|Guide')
grep -c "previous phase id" reverify.go → 0
make copy-docs; ok internal/docsfs 1.143s
```
The executor's full-package runs were also green, in its own worktree on the same base: phaserun 794s, runcore 110s, verify 264s.

**Review.** @code-reviewer: SPEC PASS, QUALITY PASS, with no findings. It flagged one non-blocking point. The D5 ownership query spans every task, so a leftover archived copy that still holds rows with the same branch would answer `409`. The controller checked the live DB read-only: 40634 (`swarm/phase-40367`) and 40635 (`swarm/phase-40368`) each have 0 other owners, so the dogfood is not affected.

**Deviations.** None in behaviour. The phaserun tests carry their own `rekeyRow` copy of verify's unexported test helper. Two extra refusal cases were added: `swarm/phase-12a`, and branch-busy on a re-keyed row.

**Base note.** The branch is built on `ff76d199`, which predates #566/#569/#570 on main; the run contract forbids pulling the base. #566's `reverify.go` hunks (Eligibility LandOpen/ManualOpen) do not overlap this diff, but the branch must be rebased onto main before the PR. #569 also gofmt-fixed three phaserun test files that this base still flags.

**DEFERRED.** None. The web vitest run was skipped because the worktree has no `web/node_modules`; the only guide-naming web test checks the filename-to-group mapping, not content.

**Blocked calls.** The executor was force-isolated again and handed back `reports/phase-2.patch` (applied with `git apply --index`). In its tool shell, the first foreground `api` test run hit the 10-minute tool timeout at machine load ~390; a background re-run passed.

**Delegation cost.**
| agent | wall-clock | tokens |
|---|---|---|
| @implementation-agent | 9h 10m (load ~390 on the host) | 177.3k |
| @code-reviewer | 1m 16s | 69.5k |

**What would have made this cheaper.** Running the executor when the host was not saturated (load 390) would have turned a 9-hour wall-clock into well under an hour, since the same suites took about 90 s for the controller once load fell to 24.

**Post-gate follow-up.** The final whole-branch review found that this phase's admission let a second «Verify again» onto the same branch when a re-key landed mid-grading, because the slot is keyed by id. It is fixed in `84cb8c37`, which adds a branch-keyed in-flight claim. See the Phase 3 Completion Report.
