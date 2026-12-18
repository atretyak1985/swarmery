# TDD verdict — live dogfood (deleted run branch logs its tip)

**Started:** 2026-12-08 · **Status:** active

## In plain words

This is the first real run of the new test-first check through the daemon. It takes one small, useful
fix and runs it as a normal plan phase with `**TDD:** on`: the agent must commit a failing test
first and only then the code that makes it pass, and the daemon checks that order on its own.

The fix itself: when a phase's run branch is force-deleted (the operator's "relaunch" answer, a
dirty-branch discard, a landed PR cleanup), the daemon logs only the branch name. The commits on it
then become unreachable with no record of where they were. After this phase the log line carries the
branch's tip commit, so the work can be recovered with `git branch <name> <sha>`.

## Objective

1. Prove the PR #877/#878 test-first check end to end on the live daemon (0.2.2-579-g65cddd4a):
   the phase gets a `tdd_verdict` of `pass`, read from `epic_phases`.
2. Ship the small fix: `phaserun.(*Service).DeleteRunBranch` logs the deleted branch's tip SHA.

## Key decisions

- **D-1 Scope is phaserun only.** `tools/swarmery/internal/phaserun/service.go` `DeleteRunBranch`
  (line ~2151) is the single place every phase-run caller goes through (`tdd_rounds.go` RelaunchTDD,
  `api/phaserun.go`, `api/phase_state.go`, `repoprovider/landpoll/settle.go`). `planrun.DeleteRunBranch`
  is left alone so the phase stays small.
- **D-2 Resolve the tip before deleting.** `git -C <root> rev-parse --verify --quiet refs/heads/<branch>`
  before `s.Wt.DeleteBranch`; a resolve failure never blocks the delete — the log then says the tip
  was unknown.
- **D-3 TDD on.** The go suite in `.claude/project.json` runs `go test -count=1 {dirs}` in
  `tools/swarmery`, so the check runs `./internal/phaserun` twice (red and green). That package is
  slow (~20 min under load); the suite timeout is 1800 s.

## Phases

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Deleted run branch logs its tip | `phase-1-deleted-branch-logs-tip.md` | — |

Critical path: phase 1.

## Risks

- The phaserun package test run is slow; two runs may take ~40 min of the TDD slot.
- If the executor commits test and code together, the verdict is `fail` (history) and the operator
  gets a relaunch/accept/tdd-off decision — that is also a valid dogfood outcome, recorded as such.

## Definition of Done

- Phase 1 criteria ticked, `epic_phases.tdd_verdict` for it read and recorded in its Completion Report.
- `go test ./internal/phaserun` passes on the run branch.
