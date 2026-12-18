# Phase 2 — Branch reclaim: `ReclaimEmptyBranch`, `ErrBranchDirty`, retry unblocked

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` |
| **Branch** | `feat/phase-run-diagnostics` |
| **Depends on** | Phase 1 |
| **Estimate** | ~2 h |

## Precondition

```bash
cd /Volumes/Work/swarmery/tools/swarmery
ls internal/store/migrations/0041_phase_run_outcome.sql            # phase 1 landed
grep -n 'run_checkboxes_before' internal/phaserun/service.go       # phase 1 landed
```

Both must hit. If they do not, phase 1 is not merged into this branch — stop and report
which branch holds it.

## Objective

Make `Retry run` work. Today `phaserun` tears down the worktree with `keepBranch=true`
(`service.go:264-271`), so `swarm/phase-<id>` survives; the next `Acquire` fails with
`ErrBranchBusy`. Live example: `swarm/phase-714`, `715`, `716`, `717` all exist with
**zero** commits ahead of `dev`, and all four phases are unrunnable.

Empty leftover branches are reclaimed automatically. Branches holding commits are never
touched without an explicit user action.

## Design

### 1. `worktree.Manager.ReclaimEmptyBranch`

**Modify:** `tools/swarmery/internal/worktree/worktree.go`

```go
// ErrBranchCheckedOut: the branch is checked out in a live worktree. Reclaiming it
// would yank a running task's checkout, so the caller must resolve it.
var ErrBranchCheckedOut = errors.New("worktree: branch is checked out in a worktree")

// ErrBranchIsHead: refusing to reclaim the repo's currently checked-out branch. A
// guard, not an expected condition — swarm/<taskID> is never the base branch.
var ErrBranchIsHead = errors.New("worktree: refusing to reclaim the repo's HEAD branch")

// ReclaimEmptyBranch deletes branch when it exists and holds no commits ahead of the
// repo's base branch, so a re-run can re-acquire the deterministic name swarm/<taskID>
// instead of dying on ErrBranchBusy. The base is resolved internally by
// resolveStartPoint — the same call Acquire makes — so reclaim and acquisition can
// never disagree about what "base" means.
//
// Returns the number of commits ahead when the branch HAS work: the branch is left
// untouched and the caller must not destroy it. Returns 0 when the branch was deleted
// or never existed.
func (m *Manager) ReclaimEmptyBranch(repoRoot, branch string) (int, error) {
	// Missing branch ⇒ nothing to reclaim (the common first-run case).
	if _, err := m.Git.Run(repoRoot, "show-ref", "--verify", "--quiet", "refs/heads/"+branch); err != nil {
		return 0, nil
	}

	// Guard: never delete the branch the repo itself is on.
	if head, err := m.Git.Run(repoRoot, "symbolic-ref", "--short", "HEAD"); err == nil {
		if strings.TrimSpace(head) == branch {
			return 0, fmt.Errorf("%w: %s", ErrBranchIsHead, branch)
		}
	}

	// A stale registration must not look like a live checkout — prune first (the
	// same best-effort posture Acquire uses).
	_, _ = m.Git.Run(repoRoot, "worktree", "prune")
	list, err := m.Git.Run(repoRoot, "worktree", "list", "--porcelain")
	if err != nil {
		return 0, fmt.Errorf("worktree: list worktrees: %w", err)
	}
	if path, ok := parseWorktreeList(list).pathForBranch(branch); ok {
		return 0, fmt.Errorf("%w: %s is on %s", ErrBranchCheckedOut, path, branch)
	}

	base, err := m.resolveStartPoint(repoRoot)
	if err != nil {
		return 0, err
	}
	out, err := m.Git.Run(repoRoot, "rev-list", "--count", base+"..refs/heads/"+branch)
	if err != nil {
		return 0, fmt.Errorf("worktree: count commits on %s: %w", branch, err)
	}
	ahead, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil {
		return 0, fmt.Errorf("worktree: parse commit count for %s: %q", branch, out)
	}
	if ahead > 0 {
		return ahead, nil // has work — never delete implicitly
	}
	if _, err := m.Git.Run(repoRoot, "branch", "-D", branch); err != nil {
		return 0, fmt.Errorf("worktree: delete empty branch %s: %w", branch, err)
	}
	return 0, nil
}
```

`parseWorktreeList` and `pathForBranch` already exist in this package (used by `Acquire`
at `worktree.go:120-122`). Add `strconv` to the imports.

### 2. Widen the manager seam

**Modify:** `tools/swarmery/internal/dispatch/service.go:29-32`

```go
type WorktreeManager interface {
	Acquire(repoRoot, projectSlug, taskID string) (worktree.Acquired, error)
	Remove(repoRoot string, a worktree.Acquired, keepBranch bool) error
	// ReclaimEmptyBranch deletes a leftover swarm/<taskID> branch that holds no
	// commits ahead of base, so a retry can re-acquire the deterministic name.
	// Returns the commit count when the branch has work (caller must not destroy it).
	ReclaimEmptyBranch(repoRoot, branch string) (int, error)
}
```

Every fake implementing this interface in tests must gain the method. Find them with:

```bash
grep -rln "func (.*) Acquire(repoRoot, projectSlug, taskID string)" internal/
```

The idiomatic stub returns `(0, nil)` unless the test is exercising reclaim.

### 3. `phaserun.Start` reclaims before acquiring

**Modify:** `tools/swarmery/internal/phaserun/service.go`

New sentinel + typed error next to the existing ones (`service.go:30-55`):

```go
	// ErrBranchDirty: the previous run's branch still exists and holds commits, so
	// the deterministic branch name cannot be reclaimed automatically. Returned as
	// a *BranchDirtyError, which errors.Is-matches this sentinel.
	ErrBranchDirty = errors.New("run branch has unmerged commits")
```

```go
// BranchDirtyError names the blocking branch and how many commits would be lost, so
// the api's 409 body and the UI can offer an explicit delete-or-merge decision
// instead of silently destroying work.
type BranchDirtyError struct {
	Branch       string
	CommitsAhead int
}

func (e *BranchDirtyError) Error() string {
	return fmt.Sprintf("run branch %s has %d unmerged commit(s)", e.Branch, e.CommitsAhead)
}

func (e *BranchDirtyError) Is(target error) bool { return target == ErrBranchDirty }
```

In `Start`, between the single-flight slot and `Acquire` (`service.go:180-191`):

```go
	taskName := "phase-" + strconv.FormatInt(phaseID, 10)
	branch := "swarm/" + taskName
	ahead, err := s.Wt.ReclaimEmptyBranch(info.ProjectPath, branch)
	if err != nil {
		release()
		return "", fmt.Errorf("reclaim run branch: %w", err)
	}
	if ahead > 0 {
		release()
		return "", &BranchDirtyError{Branch: branch, CommitsAhead: ahead}
	}

	acq, err := s.Wt.Acquire(info.ProjectPath, info.ProjectSlug, taskName)
	if err != nil {
		release()
		return "", fmt.Errorf("worktree acquire: %w", err)
	}
```

The branch name is built with the same `"swarm/" + taskID` rule `worktree.branchName`
uses (`worktree.go:71`); keep the literal here rather than exporting the helper, and add
a comment saying so.

### 4. Explicit deletion for the dirty case

**Modify:** `tools/swarmery/internal/phaserun/service.go`

```go
// DeleteRunBranch force-deletes a phase's run branch, INCLUDING one that holds
// commits — the explicit user decision behind a BranchDirtyError. Refuses while the
// branch is checked out or a run is in flight for this phase.
func (s *Service) DeleteRunBranch(phaseID int64) (string, error) {
	info, err := s.loadPhase(phaseID)
	if err != nil {
		return "", err
	}
	if info.ProjectPath == "" {
		return "", ErrNoPath
	}
	s.mu.Lock()
	_, busy := s.active[phaseID]
	s.mu.Unlock()
	if busy {
		return "", ErrRunning
	}
	branch := "swarm/phase-" + strconv.FormatInt(phaseID, 10)
	if err := s.Wt.DeleteBranch(info.ProjectPath, branch); err != nil {
		return "", err
	}
	return branch, nil
}
```

This needs one more seam method — add it to `worktree.Manager` and to
`dispatch.WorktreeManager` alongside `ReclaimEmptyBranch`:

```go
// DeleteBranch force-deletes branch (git branch -D), refusing while it is checked
// out in a worktree or is the repo's HEAD branch. Unlike ReclaimEmptyBranch this
// DOES discard commits — it exists only for an explicit user decision.
func (m *Manager) DeleteBranch(repoRoot, branch string) error {
	exists, err := m.checkBranchReclaimable(repoRoot, branch)
	if err != nil {
		return err
	}
	if !exists {
		return nil // already gone — deleting is idempotent
	}
	if _, err := m.Git.Run(repoRoot, "branch", "-D", branch); err != nil {
		return fmt.Errorf("worktree: delete branch %s: %w", branch, err)
	}
	return nil
}
```

Both methods share one guard helper, so the safety logic exists exactly once:

```go
// checkBranchReclaimable reports whether branch exists and is safe to delete:
// it must not be the repo's HEAD branch and must not be checked out in any
// worktree. A missing branch is (false, nil) — nothing to do, not an error.
func (m *Manager) checkBranchReclaimable(repoRoot, branch string) (bool, error) {
	if _, err := m.Git.Run(repoRoot, "show-ref", "--verify", "--quiet", "refs/heads/"+branch); err != nil {
		return false, nil
	}
	if head, err := m.Git.Run(repoRoot, "symbolic-ref", "--short", "HEAD"); err == nil {
		if strings.TrimSpace(head) == branch {
			return false, fmt.Errorf("%w: %s", ErrBranchIsHead, branch)
		}
	}
	// A stale registration must not look like a live checkout — prune first (the
	// same best-effort posture Acquire uses).
	_, _ = m.Git.Run(repoRoot, "worktree", "prune")
	list, err := m.Git.Run(repoRoot, "worktree", "list", "--porcelain")
	if err != nil {
		return false, fmt.Errorf("worktree: list worktrees: %w", err)
	}
	if path, ok := parseWorktreeList(list).pathForBranch(branch); ok {
		return false, fmt.Errorf("%w: %s is on %s", ErrBranchCheckedOut, path, branch)
	}
	return true, nil
}
```

`ReclaimEmptyBranch`'s first three blocks above collapse into a single
`exists, err := m.checkBranchReclaimable(repoRoot, branch)` call followed by the
`rev-list --count` emptiness check — write it that way rather than duplicating the
guards.

## Carried-over cleanups from phase 1's code-quality review

These live in `internal/phaserun/service.go`, the file this phase already opens, so they
ride along rather than becoming a separate pass. None is blocking on its own.

1. **Stale package doc** — `service.go:2-4` still enumerates the tracked state as
   "run_state / run_session_uuid / run_started_at / run_error". Phase 1 added
   `run_checkboxes_before`, `run_ended_at` and `run_checkboxes_after`; the list is now the
   wrong map for the next reader. Update it, and update the migration reference in
   `internal/api/phaserun.go:5` ("migration 0034") to name 0034 + 0041 + 0042.
2. **`HealStale` stamps the restart time, not the crash time** — `service.go:298`. A run
   orphaned for three days reports a three-day duration. Say so in the `HealStale` doc
   comment, so phase 4's duration DTO knows to suppress or flag duration when
   `run_error='daemon restart'`.
3. **Tests never inject the clock** — `newTestService` (`service_test.go:156-161`) sets
   `UUID` and `Go` but not `now`, and the `run_ended_at` assertions only check `Valid` and
   `!= ""`. A garbage or wrong-format timestamp would pass. Pin `s.now` to a fixed instant,
   assert the exact string, and assert `run_ended_at >= run_started_at` — that ordering is
   what phase 4's duration actually depends on.
4. **Over-sold test comment** — `service_test.go:444-452`
   (`met via full checkboxes regardless of run_state`) would also pass on the pre-phase-1
   code, since the old predicate accepted `total>0 && done==total` too. It is a useful
   guard that `failed` does not *block*, but its comment claims it proves the new
   behaviour. Reword the comment to what it actually guards.

Out of scope, recorded so it is not lost: `plan_runs` (migration 0040) has
`run_started_at` and no end stamp, and `planrun.stamp` (`internal/planrun/service.go:301-303`)
writes none — so phases 4–5 will be able to show a duration for phase runs but not plan
runs on the same page. Worth a matching column in a follow-up.

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery
Branch: feat/phase-run-diagnostics
Working dir for all commands: /Volumes/Work/swarmery/tools/swarmery

Read first, in this order:
  1. ../../../swarmery-workspace/swarmery/workspace/working/2026/07/28/phase-run-outcome-diagnostics/plan/design.md  (section 6)
  2. internal/worktree/worktree.go       (whole file — Acquire's invariants and the
                                          parseWorktreeList/pathForBranch helpers)
  3. internal/worktree/worktree_test.go  (the scripted Git stub idiom)
  4. internal/phaserun/service.go        (Start, removeWorktree, the sentinel errors)
  5. internal/dispatch/service.go:29-32  (the WorktreeManager seam)

Context: phaserun removes a run's worktree with keepBranch=true, so swarm/phase-<id>
survives every run. A retry then dies with ErrBranchBusy. In the live repo,
swarm/phase-714, -715, -716 and -717 all exist with ZERO commits ahead of dev, and all
four phases are unrunnable. Empty branches must be reclaimed automatically; branches
with commits must never be deleted without an explicit user action.

Tasks, in order, TDD (failing test first, run it, implement, run it again):

1. internal/worktree: add ErrBranchCheckedOut and ErrBranchIsHead sentinels, an
   unexported checkBranchReclaimable(repoRoot, branch) guard helper (missing branch,
   HEAD branch, checked-out-in-a-worktree), and two exported methods on *Manager:
     ReclaimEmptyBranch(repoRoot, branch string) (int, error)
        - missing branch          -> (0, nil)
        - branch == HEAD branch   -> (0, ErrBranchIsHead)
        - checked out somewhere   -> (0, ErrBranchCheckedOut)
        - `rev-list --count <base>..refs/heads/<branch>` > 0 -> (count, nil), NO delete
        - count == 0              -> `git branch -D`, then (0, nil)
      base comes from the existing resolveStartPoint — do not add a base parameter.
     DeleteBranch(repoRoot, branch string) error
        - same three guards, then `git branch -D` unconditionally (this one DOES
          discard commits; it is the explicit user decision).
   Run `git worktree prune` before listing worktrees, mirroring Acquire.

2. internal/dispatch/service.go: add both methods to the WorktreeManager interface with
   doc comments. Then find every fake implementing that interface
   (`grep -rln "func (.*) Acquire(repoRoot, projectSlug, taskID string)" internal/`)
   and give each the new methods — returning (0, nil) / nil unless the test needs more.

3. internal/phaserun/service.go: add the ErrBranchDirty sentinel and a *BranchDirtyError
   {Branch, CommitsAhead} with Error() and Is(). In Start(), between taking the
   single-flight slot and calling Acquire, call ReclaimEmptyBranch on
   "swarm/phase-<phaseID>"; on error release the slot and wrap it; on commitsAhead > 0
   release the slot and return *BranchDirtyError. Add DeleteRunBranch(phaseID) that
   refuses while a run is in flight (ErrRunning) or the project has no path (ErrNoPath),
   and otherwise calls Wt.DeleteBranch.

4. Tests:
   internal/worktree/worktree_test.go (scripted Git stub, no real git):
     - ReclaimEmptyBranch on a missing branch: returns (0, nil), issues no `branch -D`.
     - Empty branch (rev-list --count -> "0"): deletes it, returns (0, nil).
     - Branch with commits (rev-list --count -> "3"): returns (3, nil) and issues NO
       `branch -D` (assert on the recorded command list).
     - Branch checked out in another worktree: returns ErrBranchCheckedOut, no delete.
     - Branch equals the repo HEAD branch: returns ErrBranchIsHead, no delete.
     - Non-numeric rev-list output: returns an error mentioning the branch.
     - DeleteBranch: deletes a branch WITH commits; still refuses when checked out.
   internal/phaserun/service_test.go (fake WorktreeManager):
     - Start reclaims an empty leftover branch and proceeds to Acquire.
     - Start returns *BranchDirtyError (errors.Is(err, ErrBranchDirty) is true) with
       Branch="swarm/phase-<id>" and CommitsAhead=3 when the fake reports 3, AND the
       single-flight slot is released (a second Start attempt is admitted, not 409).
     - DeleteRunBranch returns ErrRunning while a run is in flight.

Verification (paste output in your report):
  go vet ./...
  go test ./internal/worktree/... ./internal/phaserun/... ./internal/dispatch/... -v
  make test

Report back: the new exported API with doc comments, the recorded git command sequence
asserted in the empty-branch and dirty-branch tests, the list of fakes you had to widen,
and the full `make test` output.
```

## Acceptance criteria

- [x] `worktree.ReclaimEmptyBranch` exists with the documented signature and resolves base via `resolveStartPoint` (no base parameter).
- [x] Reclaim on a missing branch returns `(0, nil)` and issues no `branch -D` (test asserts the recorded command list).
- [x] Reclaim deletes a branch with 0 commits ahead and returns `(0, nil)` (test).
- [x] Reclaim on a branch with 3 commits ahead returns `(3, nil)` and issues **no** delete (test).
- [x] Reclaim returns `ErrBranchCheckedOut` when the branch is live in a worktree, and `ErrBranchIsHead` for the repo's HEAD branch (tests).
- [x] `worktree.DeleteBranch` force-deletes a branch holding commits but still refuses a checked-out branch (test).
- [x] `dispatch.WorktreeManager` declares both methods and every fake in `internal/` implements them; `go vet ./...` is clean.
- [x] `phaserun.Start` calls `ReclaimEmptyBranch` before `Acquire`; a dirty branch yields `*BranchDirtyError` matching `errors.Is(err, ErrBranchDirty)` with the branch name and commit count.
- [x] The single-flight slot is released on the `BranchDirtyError` path (test: a second `Start` is not rejected with `ErrRunning`).
- [x] `phaserun.DeleteRunBranch` returns `ErrRunning` while a run is in flight and otherwise deletes the branch (test).
- [x] Carried-over cleanup: `service.go`'s package doc lists the full tracked-state set, and `api/phaserun.go:5` names migrations 0034 + 0041 + 0042.
- [x] Carried-over cleanup: `HealStale`'s doc comment states that its `run_ended_at` is the restart time, not the crash time.
- [x] Carried-over cleanup: `newTestService` pins `s.now`, and the run-timestamp assertions check the exact value plus `run_ended_at >= run_started_at`.
- [x] Carried-over cleanup: the `regardless of run_state` test comment describes what it actually guards.
- [x] `cd tools/swarmery && make test` is green.
