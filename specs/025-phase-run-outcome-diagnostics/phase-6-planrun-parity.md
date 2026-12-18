# Phase 6 — `planrun` parity: retry and teardown ordering for plan-level runs

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` |
| **Branch** | `feat/phase-run-diagnostics` |
| **Depends on** | Phase 2 |
| **Estimate** | ~1.5 h |

## Precondition

```bash
cd /Volumes/Work/swarmery/tools/swarmery
grep -n 'ReclaimEmptyBranch' internal/worktree/worktree.go internal/dispatch/service.go
grep -n 'ErrBranchDirty' internal/phaserun/service.go
```

All must hit — this phase reuses phase 2's machinery rather than re-deriving it.

## Why

Phase 2 fixed two defects in `internal/phaserun`. A review of it found `internal/planrun`
— added by commit `cd4b3e8`, and explicitly modeled on `phaserun` — carries **both**,
untouched:

1. **Plan-level runs cannot be retried at all.** `planrun/service.go:314` removes the
   worktree with `keepBranch=true`, and `:206` acquires `plan-<taskID>` with no reclaim.
   That is the identical `ErrBranchBusy` dead end phase 2 removed for phase runs: the
   second run of any plan fails and stays failed.
2. **Teardown ordering.** `planrun/service.go:212-215` still calls `release()` *before*
   `s.removeWorktree(...)`, the exact window closed at `phaserun/service.go:248-249`. Its
   test stub comments the case away as "not exercised by planrun", which is true only
   because nothing exercises retry at all.

This matters now, not later: the Plans page (`cd4b3e8`) offers `Run plan` beside the
per-phase runs, and phase 5 is about to ship a `Retry run` affordance. Shipping retry that
works on one of the two run surfaces, with no visible difference between them, is worse
than shipping neither.

## Design

`internal/planrun` gets the same three pieces `phaserun` now has, reusing the shared
`worktree` machinery — nothing is re-derived:

1. **Reclaim before acquire.** In `planrun`'s `Start`, between the single-flight slot and
   `Wt.Acquire`, call `ReclaimEmptyBranch(info.ProjectPath, "swarm/plan-"+taskID)`. On
   error release the slot and wrap; on `ahead > 0` release the slot and return a
   `*BranchDirtyError` (declare `planrun`'s own, mirroring `phaserun`'s shape, with the
   same `Base` field so the API can qualify the count).
2. **Teardown ordering.** In the run goroutine's defer, and in every `Start` failure path
   that has already acquired, remove the worktree **before** releasing the slot. Add the
   same invariant-naming comment.
3. **Explicit deletion.** `DeleteRunBranch(taskID int64) (string, error)` mirroring
   `phaserun.DeleteRunBranch`: refuses while a run is in flight (`ErrRunning`) or the
   project has no path, otherwise `Wt.DeleteBranch`.

The branch prefix differs (`swarm/plan-<taskID>` vs `swarm/phase-<id>`), so phase 2's
`swarm/` namespace guard in `checkBranchReclaimable` already admits it — verify that, do
not widen the guard.

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery
Branch: feat/phase-run-diagnostics (already checked out — do not create or switch)
Working dir: /Volumes/Work/swarmery/tools/swarmery

Read first:
  1. internal/phaserun/service.go   (the reference implementation — reclaim before
                                     Acquire, BranchDirtyError, DeleteRunBranch, and
                                     the "worktree first, slot last" teardown comment)
  2. internal/planrun/service.go    (the file you are changing)
  3. internal/planrun/service_test.go
  4. internal/worktree/worktree.go  (ReclaimEmptyBranch / DeleteBranch and the swarm/
                                     namespace guard)

Context: internal/planrun was modeled on internal/phaserun and inherited two defects that
phase 2 has since fixed in phaserun only. Plan-level runs therefore cannot be retried —
the branch swarm/plan-<taskID> survives every run and the next Acquire dies with
ErrBranchBusy — and the run goroutine still releases its single-flight slot before
removing the worktree, so a concurrent Start can warm-reuse a path that is about to be
deleted. The Plans page already offers "Run plan", and a Retry affordance is shipping.

Tasks, TDD:

1. planrun.Start: call Wt.ReclaimEmptyBranch on "swarm/plan-<taskID>" between taking the
   single-flight slot and calling Acquire. Error -> release the slot, wrap. ahead > 0 ->
   release the slot, return *BranchDirtyError. Declare planrun's own ErrBranchDirty
   sentinel and *BranchDirtyError{Branch, CommitsAhead, Base} mirroring phaserun's shape
   and Is() method.
2. Reorder every teardown that has acquired a worktree — the run goroutine's defer AND
   any Start failure path after Acquire — to remove the worktree BEFORE releasing the
   slot. Carry over phaserun's comment naming the invariant.
3. Add DeleteRunBranch(taskID int64) (string, error): ErrRunning while in flight,
   ErrNoPath when the project has no path, else Wt.DeleteBranch, returning the branch.
4. Widen planrun's WorktreeManager stub in service_test.go the way phaserun's was
   (scripted reclaim/delete behaviour, not inert), and drop the "not exercised by
   planrun" comment that is no longer true.

Tests:
 - Start reclaims an empty leftover swarm/plan-<taskID> and proceeds to Acquire.
 - Start returns *BranchDirtyError (errors.Is matches the sentinel) with the branch name
   and commit count when the stub reports commits, AND the slot is released — a second
   Start is admitted, not rejected with ErrRunning.
 - The crash-leftover case: a worktree registered at the run's OWN path on its own branch
   must still let Start proceed to Acquire (this is the regression phase 2's review
   caught in phaserun — do not reintroduce it here).
 - Teardown removes the worktree while the slot is still held (follow
   phaserun's TestRunTeardown_WorktreeRemovedBeforeSlotRelease idiom).
 - DeleteRunBranch returns ErrRunning while a run is in flight.

Verification:
  go vet ./...
  go test ./internal/planrun/... ./internal/worktree/... -v
  go test ./internal/planrun/... -race
  make test

Report back: the diff summary, which phaserun idioms you reused verbatim vs adapted and
why, full make test output, commit SHA, and status.
```

## Acceptance criteria

- [x] `planrun.Start` calls `ReclaimEmptyBranch` on `swarm/plan-<taskID>` before `Acquire`.
- [x] A leftover **empty** plan branch is reclaimed and the run proceeds (test).
- [x] A leftover branch **with commits** yields `*BranchDirtyError` carrying `Branch`, `CommitsAhead` and `Base`, and `errors.Is` matches `planrun.ErrBranchDirty` (test).
- [x] The single-flight slot is released on the dirty path — a second `Start` is admitted, not `ErrRunning` (test).
- [x] The crash-leftover case (worktree registered at the run's own path, on its own branch) still proceeds to `Acquire` (test) — the regression phase 2's review caught must not be reintroduced.
- [x] Every teardown path that has acquired removes the worktree **before** releasing the slot, with the invariant named in a comment (test follows the `phaserun` idiom).
- [x] `planrun.DeleteRunBranch(taskID)` returns `ErrRunning` in flight, `ErrNoPath` without a project path, else deletes and returns the branch (tests).
- [x] `planrun`'s test stub scripts reclaim/delete behaviour; the "not exercised by planrun" comment is gone.
- [x] The `swarm/` namespace guard admits `swarm/plan-<taskID>` unchanged (verified, guard not widened).
- [x] `go test ./internal/planrun/... -race` is clean and `make test` is green.
