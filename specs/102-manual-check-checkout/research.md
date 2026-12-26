# Research — a ready checkout for manual checks

Read from `origin/main` at `a9701f39` on 2026-12-26.

## Findings

- Phase runs already start from the fetched upstream when the local branch lags (`tools/swarmery/internal/phaserun/base.go`, `refreshUpstream`, `upstreamAhead`). Only the operator's manual checks are left without this.
- `depStateOf` in the same file tells a merged branch from an unmerged one, squash merges included.
- The janitor owns everything below the daemon's worktree root and would remove a clean detached checkout once idle (`tools/swarmery/internal/wtjanitor/classify.go`). It skips a locked one first; `internal/wtcleanup/candidates.go` does too.
- The open `[MANUAL]` count is already a column, `epic_phases.criteria_manual_open` (migration 0105).
- `splitCriterion` (`tools/swarmery/web/src/pages/plans/criteriaModel.ts`) extracts only the first command, and only for a fixed list of prefixes. A second command, or one starting with `NAME=value`, is not recognised.
- `[MANUAL]` criteria appear in two places: the Criteria tab (`PhaseCriteriaTab.tsx`) and the phase's state block (`ManualChecklist.tsx`), the latter only while the blocker is `manual-open`.

## Decision D-1 — A separate directory, not a pull

**Decision:** prepare a checkout per phase.
**Rationale:** the needed code is often on an unmerged branch, and the operator's checkout may hold edits or serve other sessions.
**Alternatives considered:** a background pull (does not bring the run branch, stops on local edits, changes files under other sessions); showing only the git commands (leaves the work to the operator).

## Decision D-2 — Updating the default branch comes last

**Decision:** an optional phase after the quality gate.
**Rationale:** useful, but it does not fix the observed failure.
**Alternatives considered:** including it in the first phase (delays the fix and is the only part that writes to the operator's checkout); leaving it out.

## Resolved unknowns

- Does this need a table? → No: the path is derived, the commit is a ref, the open count exists.
- One checkout per criterion or per phase? → Per phase: all its checks need the same commit.

## Not verified

- How long a checkout takes in a large consumer repository. Phase 4's hand check gives one measurement here.
