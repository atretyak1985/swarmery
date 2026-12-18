# Phase 1 — Reverify service + endpoint
Status: Done
**Covers:** SC-1, SC-2, SC-3, SC-4, SC-5
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/phase-reverify` (from `main`) · **Depends on:** — · **Estimate:** 90m-4h
**Verify:** normal
**Review:** on

## Goal

A read-only re-verification of a finished phase's existing run branch, exposed as
`POST /api/epics/{taskId}/phases/{phaseId}/verify`, plus `canReverify` / `verifyRunning`
on the phase JSON. No executor, no reviewer, no change to `run_state`, ticks or commits.

## Files to Create

- `tools/swarmery/internal/phaserun/reverify.go` — `ReverifyEligible`, `ReverifyRefusal`, `Service.AdmitReverify`, the goroutine body.
- `tools/swarmery/internal/phaserun/reverify_test.go`
- `tools/swarmery/internal/api/phase_reverify.go` — handler.
- `tools/swarmery/internal/api/phase_reverify_test.go`

## Files to Modify

- `tools/swarmery/internal/api/routes.go` — register the route beside `…/run` (line ≈435).
- `tools/swarmery/internal/api/epics.go` — `CanReverify bool \`json:"canReverify"\``, `VerifyRunning bool \`json:"verifyRunning"\`` on the phase struct (near `CompletionState`, line ≈166) and their computation.

## Implementation Details

**Eligibility (pure).**
```go
type Eligibility struct {
    VerifyMode, VerifyVerdict, RunState, RunBranch string
    CriteriaDone, CriteriaTotal int
}
type ReverifyRefusal struct{ Status int; Code, Msg string }
func (e *ReverifyRefusal) Error() string { return e.Msg }
// nil ⇒ eligible. Order: verify-off, criteria-open, no-run-branch, already-passed, already-running.
func ReverifyEligible(e Eligibility) *ReverifyRefusal
```
`verify-off` when mode is `""`/`wsingest.VerifyOff` (422); `criteria-open` when
`!phasegate.CriteriaMetForDisplay(done,total)` (422); `no-run-branch` when `RunBranch==""` (422);
`already-passed` when verdict is `phasegate.VerdictPass` (409); `already-running` when
`RunState=="running"` (409).

**Admission (`Service.AdmitReverify(phaseID) (start func(), err error)`).** In order:
`loadPhase` → `ReverifyEligible` → `planRunActive` (`409 plan-running`) →
`s.Verify == nil` ⇒ `503` → branch exists (`s.branchTip(info.RepoRoot, info.RunBranch) != ""`,
else `422 no-run-branch`) → `s.Slots.TryAcquire(s.slotKey(phaseID), uuid, cancel)`
(`runcore.ErrBusy` ⇒ `409 already-running`; `ErrNoSlot` returned as itself) → acquire the
worktree with `ExistingBranchWorktrees.AcquireExisting(info.RepoRoot, info.ProjectSlug,
runcore.PhaseTaskName(phaseID))` (`worktree.ErrBranchBusy` ⇒ `409 branch-busy`; a manager
without `AcquireExisting` ⇒ `503`). Every refusal after the slot releases it.
If `info.RunBranch != runcore.PhaseBranch(phaseID)` (renamed doc, older row id), refuse
`422 no-run-branch` with a message naming the branch — do not guess.

`start` is the body the handler runs in a goroutine: read the doc, call
`s.Verify.VerifyPhase(context.Background(), runcore.PhaseVerifyRequest{PhaseID, WorkspaceTaskID,
Mode: info.VerifyMode, WorktreePath: acq.Path, Branch: acq.Branch,
StartPoint: info.RunStartPoint /* NOT acq.StartPoint — it is the tip (D3) */, Title: info.Name,
Prompt: doc, ProjectPath: info.ProjectPath})`, log any error, then `s.removeWorktree(info.RepoRoot, acq)`
and release the slot in a `defer`. Log lines prefixed `phaserun: phase=%d reverify`.

**Handler.** Same shape as `verifyTask` (`internal/api/verify.go:54`): parse ids, check the
phase belongs to `taskId` (404 otherwise), `AdmitReverify`; a `*phaserun.ReverifyRefusal`
renders `{"error": Msg, "code": Code}` with its status (use the helper `runPhase` uses for
coded errors in `internal/api/phaserun.go`); success ⇒ `go start()`, `202
{"status":"verifying","phaseId":id}`.

**Phase JSON.** `canReverify = ReverifyEligible(row) == nil`; `verifyRunning = EXISTS(SELECT 1
FROM verification_runs WHERE target_key = verify.PhaseKey(id) AND status='running')` — one
query per plan, not per phase.

## Copy-paste Agent Prompt

```text
You are implementing Phase 1 of the plan at
/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/18/phase-reverify/plan/
in /Volumes/Work/swarmery (work in your isolated worktree), branch feat/phase-reverify from main.

Read first:
- plan/README.md (decisions D1–D7) and plan/spec.md (SC-1..SC-5)
- tools/swarmery/internal/phaserun/service.go: StartWith (611–860), verifyRun (≈1159), branchTip, continueOwnBranch, removeWorktree, loadPhase/phaseInfo (≈305)
- tools/swarmery/internal/verify/service.go: VerifyTarget scope gate (≈265–300), VerifyPhase (400)
- tools/swarmery/internal/phasegate/phasegate.go
- tools/swarmery/internal/api/verify.go (verifyTask shape), internal/api/phaserun.go (runPhase error rendering), internal/api/epics.go (phase JSON)
- tools/swarmery/internal/phaserun/verify_test.go and internal/api/phaserun_test.go for test fixtures

Tasks:
1. Write reverify.go with ReverifyEligible + ReverifyRefusal and table tests for every refusal code and the eligible case.
2. Add Service.AdmitReverify + the start body. Tests with the existing fakes: (a) start calls VerifyPhase once with StartPoint == run_start_point and the branch's worktree; (b) run_state, checkboxes and branch tip unchanged afterwards; (c) a held slot ⇒ already-running, and while a reverify holds the slot StartWith returns ErrRunning; (d) plan-running, branch-busy, missing branch ⇒ their codes; (e) the worktree is removed and the branch kept.
3. Add the handler + route; httptest for 202, 404 (phase of another task), and one coded refusal rendering {"error","code"}.
4. Add canReverify + verifyRunning to the phase JSON with a test in the epics tests.
5. gofmt; commit with conventional messages (feat(phaserun): …, feat(api): …), staging explicit paths only.

Verification (run from tools/swarmery):
- go -C /Volumes/Work/swarmery/tools/swarmery vet ./...
- go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/phaserun ./internal/api ./internal/verify ./internal/phasegate
- env -u SWARMERY_ROUTE_POLICY -u SWARMERY_ROUTE_MODE make -C /Volumes/Work/swarmery/tools/swarmery test
(Use your worktree's path in place of /Volumes/Work/swarmery if you are isolated.)

TICK CONTRACT: the platform renders this doc live. At start flip Status: to In progress.
The moment a task's verification passes, edit THIS phase doc (by the path your execution
contract gave you) and flip every Acceptance Criteria checkbox it satisfies - [ ] → - [x],
one edit per task, never batched. [LAND]/[MANUAL] criteria are not yours. When the last
executable checkbox is ticked, fill ## Completion Report (what shipped, commits,
verification output, deviations, Blocked calls, Delegation cost, What would have made this
cheaper — ≤50 lines).

Report back: commits, test output summary, any deviation from D1–D7.
```

## Dependencies

None. Consumers: phase 2 reads `canReverify`, `verifyRunning` and the endpoint.

## Acceptance Criteria

- [x] `ReverifyEligible` table test covers `verify-off`, `criteria-open`, `no-run-branch`, `already-passed`, `already-running` and the eligible case (`fail`, `inconclusive`, `""` verdicts) — `go test ./internal/phaserun -run TestReverifyEligible` green.
- [x] Re-verification calls `VerifyPhase` once with `StartPoint == run_start_point` (not the branch tip) on a worktree of the existing `swarm/phase-<id>` branch, and leaves `run_state`, `checkboxes_done` and the branch tip unchanged — `go test ./internal/phaserun -run TestReverify` green.
- [x] Slot exclusion both ways: a held slot refuses a reverify with `already-running`, and `StartWith` returns `ErrRunning` while a reverify holds it; `plan-running` and `branch-busy` refusals tested.
- [x] The worktree is removed after the verdict and the branch still exists (test asserts both).
- [x] `POST /api/epics/{taskId}/phases/{phaseId}/verify` → `202 {"status":"verifying"}`; coded refusals render `{"error","code"}` with the right status; a phase of another task → 404 — `go test ./internal/api -run TestPhaseReverify` green.
- [x] Phase JSON carries `canReverify` and `verifyRunning`, tested in `internal/api`.
- [x] `go vet ./...` clean and `make test` green (env-stripped as above); load-flaky tests re-run alone if they fail.

## Notes

- Do not touch `verify.Service` semantics; the tree-hash cache already makes an unchanged `fail` free and never caches `inconclusive`.
- Do not add a new WS event; `VerifyPhase`'s `Notify` already refreshes the plan.

## Forecast

```yaml
kind: prior
written_at: 2026-10-18T16:30:00Z
areas: [internal/phaserun, internal/api, internal/verify]
files: [internal/phaserun/reverify.go, internal/api/phase_reverify.go, internal/api/epics.go, internal/api/routes.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["phaserun fakes may lack AcquireExisting", "epics.go phase JSON assembled in more than one place"]
confidence: 0.65
```

## Completion Report

**Shipped.** `phaserun.ReverifyEligible` (pure predicate, typed `*ReverifyRefusal{Status,Code,Msg}`), `Service.AdmitReverify` (eligibility → plan-running → verifier wired → branch name/existence → run slot → leftover-worktree check → `AcquireExisting`) returning a body that calls `VerifyPhase` with `StartPoint = run_start_point` (D3) and removes only a worktree it created. `POST /api/epics/{taskId}/phases/{phaseId}/verify` (202 / coded `{"error","code"}` / 404 for a foreign phase), launched via `runcore.Go` (panic-recovered). Phase JSON gains `canReverify` + `verifyRunning` (one `verification_runs` query per plan).

**Commits** (worktree branch `swarm/plan-657`): `bbcc0a2e` feat(phaserun): re-verify a finished phase's run branch on demand · `a34979d9` fix(phaserun): never grade or delete a dirty leftover worktree on re-verify · `a469733c` fix(phaserun): ignore manager-placed untracked paths in the leftover dirty check.
Files: `internal/phaserun/reverify{,_test}.go`, `internal/api/phase_reverify{,_test}.go`, `internal/api/epics.go`, `internal/api/routes.go`, `internal/worktree/deplend{,_test}.go`.

**Verification.** `go test -run 'Reverify|StatusHasWork|ManagerPlacedPaths'` over phaserun/worktree/api: all PASS (TestReverifyEligible, …GradesTheRunIntervalAndTouchesNothing, …EmptyStartPointPassesEmpty, …SlotExclusion, …Refusals, …RefusesADirtyLeftoverWorktree, …KeepsACleanLeftoverWorktree, …IgnoresManagerPlacedUntrackedPaths, …RefusesOtherUntrackedPaths, TestPhaseReverify_{Accepted_202,PhaseOfAnotherTask_404,NotAttached_503,CodedRefusals,PhaseJSONCarriesCanReverifyAndVerifyRunning}). Full `env -u SWARMERY_ROUTE_POLICY -u SWARMERY_ROUTE_MODE -u SWARMERY_ROUTE_PHASERUN make test` → 108 packages ok, EXIT=0 (`go vet ./...` clean). First full run: `TestRunPlaybook_ResolvesTheProjectsAccountAndEstate` (internal/dispatch, untouched) failed under load, passed alone.

**Deviations.**
- New refusal `409 worktree-dirty` (not in the doc): review finding I1 — a crashed run's leftover worktree with uncommitted edits would have been graded and then `remove --force`d. A clean leftover is graded and kept; only a worktree this call created is removed.
- `worktree.ManagerPlacedPaths()` exported so the dirty check ignores untracked lent `node_modules`/`.venv`/`vendor` symlinks and copied `.claude` config (a dir-only `node_modules/` ignore does not match a symlink).
- `AdmitReverify` resolves `RepoRoot` via `runRoot` itself (loadPhase leaves it empty outside StartWith).
- The plan's `env -u` list misses `SWARMERY_ROUTE_PHASERUN`; it leaks too and breaks 6 model/effort tests unless stripped.

**Accepted minors (not fixed):** slot cancel is a no-op (`/run/cancel` does not stop a re-verify; verifier runs to its timeout); a renamed-doc phase shows `canReverify=true` but gets `422 no-run-branch` (per doc: live check, not in the pure predicate); an executor-authored untracked `.claude/project.json` in a leftover is exempt from the dirty check; a `git status` failure on a leftover yields a plain 500.

**DEFERRED:** none in this phase (live dogfood is phase 3).

**Where reality diverged.** Size stayed M, but three review rounds came from the leftover-worktree hazard the plan did not foresee; the planned risk "fakes lack AcquireExisting" was handled with real-git fixtures.

**Blocked calls:** the executor was force-isolated into a harness worktree under `/Volumes/Work/swarmery/.claude/worktrees/` and could not run git against plan-657; files were reconciled by copy, later executors seeded from `git am` of a patch series. `env -u` was refused in the executor sandbox; executors blanked the vars (`VAR=`) instead.
**Delegation cost:** @implementation-agent (impl) 25m24s, 253k tok · @code-reviewer r1 2m13s, 108k tok · @implementation-agent (fix I1+M1) 6m32s, 133k tok · @implementation-agent (placed-paths follow-up) 12m38s, 98k tok · @code-reviewer r2 1m49s, 71k tok. Dollar cost not reported by the platform.
**What would have made this cheaper:** naming the leftover-worktree hazard (StartWith's "may hold the only copy" refusal) in the plan's D2 would have folded two fix rounds into the first dispatch.
