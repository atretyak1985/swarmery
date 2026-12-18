# Phase 2 — Worktree symlink confinement
Status: Done
**Covers:** SC-5, SC-6
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `fix/worktree-symlink-confinement` · **Depends on:** — · **Estimate:** 2–3h
**Verify:** off
**Review:** off

## In plain words

When the dashboard runs an agent, it gives the agent a private copy of the project and later copies a couple of files back out of it. A repository can plant links in that copy that point at your private files. The dashboard then shows your secret keys on a card, or overwrites your shell startup file with a plan document. After this phase the dashboard refuses to follow such links in both directions and checks that names used as folder names cannot climb out of their folder. Nothing changes for normal runs.

## Goal

Close P1-3, L-4 and L-6. No file operation the daemon performs on a worktree follows a symlink out of it.

## Files to Modify

- `tools/swarmery/internal/worktree/plandoc.go` — `CollectReport` (`:61`), `LendPlanDoc` (`:84`), `ReturnPlanDoc` (`:123`).
- `tools/swarmery/internal/worktree/configsync.go` (`:95-125`) — the parent `.claude` may itself be a symlink.
- `tools/swarmery/internal/worktree/worktree.go` — `Path` (`:147`) and `Acquire*` (`:198-251`): validate `taskID`.
- `tools/swarmery/internal/dispatch/service.go` (`:864`, `s.Wt.Acquire(... c.ExternalID)`) — rely on the worktree-level validation and surface its error as an admission failure.
- New: `tools/swarmery/internal/worktree/safepath.go` (+ `safepath_test.go`), `plandoc_symlink_test.go`.

## Implementation Details

- `safepath.go` provides `func checkNoSymlink(root, rel string) error`, which runs `os.Lstat` on every component from `root` down to `rel` and returns `ErrSymlinkInWorktree` if any component is a symlink. It also provides `func openNoFollowWrite(path string, perm os.FileMode) (*os.File, error)` with `os.O_WRONLY|os.O_CREATE|os.O_TRUNC|syscall.O_NOFOLLOW`, and `func readRegular(path string, max int64) ([]byte, error)`, which requires `Lstat().Mode().IsRegular()` and reads at most max+1 bytes.
- `CollectReport`: `checkNoSymlink(wt, ReportPath)` then `readRegular`. On error it returns "" (its contract) and logs one line, `worktree: report.md refused: symlink`.
- `LendPlanDoc`: `checkNoSymlink(wt, PlanDocDir)` before `MkdirAll`, checks again after it, then `openNoFollowWrite`. An existing symlink at `dst` is an error, never followed.
- `ReturnPlanDoc`: the source `src` must pass `checkNoSymlink` and be regular. Otherwise it returns `(false, err)`, so the workspace doc (pushed to GitHub) never receives an outside file's bytes.
- `configsync`: `Lstat` the destination's parent `.claude` (and every ancestor below the worktree root). Refuse when it is a symlink.
- `validTaskID := regexp.MustCompile(`^[A-Za-z0-9._-]+$`)`, with `.` and `..` rejected and the length capped at 128. Check it in `Path`, `Acquire`, `AcquireAt` and `AcquireExisting` (`ErrInvalidTaskID`). Check the existing id generators (grep the callers) still pass.

## Copy-paste Agent Prompt

```
Fix symlink-following file operations in the swarmery daemon's worktree package. Repo /Volumes/Work/swarmery (substitute your checkout root if you run in a worktree), branch fix/worktree-symlink-confinement. Public repo: describe the fix, not an exploit path; never reference SECURITY-AUDIT-2026-10-22.md.

Read first: tools/swarmery/internal/worktree/plandoc.go, configsync.go, worktree.go (lines 100-260), tools/swarmery/internal/dispatch/service.go (lines 840-880, 1210-1225, 1425-1460), tools/swarmery/internal/phaserun/service.go (lines 945-1035), and this doc's Implementation Details.

Tasks:
1. Write plandoc_symlink_test.go FIRST, with these cases: (a) .swarmery/report.md -> <tmp>/secret makes CollectReport return "" (not the secret); (b) .swarmery/plan/phase-1-x.md pre-planted as a symlink to <tmp>/victim makes LendPlanDoc return an error and leaves victim unchanged; (c) .swarmery symlinked to <tmp>/dir gives the same refusal; (d) ReturnPlanDoc with src a symlink to <tmp>/secret returns an error and leaves the workspace doc unchanged. Confirm they FAIL on the current code and paste the failing output into the report.
2. Add safepath.go and wire it into the three functions. Tests pass.
3. configsync: a symlinked .claude parent is refused; add a test.
4. Task-id validation in worktree.go with tests for "../x", ".", "a/b", "" and a 200-char id; confirm the existing callers' generated ids pass (go test ./internal/dispatch/... ./internal/phaserun/... ./internal/planrun/...).
Do NOT: change the worktree layout, branch naming, or janitor behaviour; follow symlinks "just to be helpful".

Verify (each is one command):
- go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/worktree/...
- go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/dispatch/... ./internal/phaserun/... ./internal/planrun/...
- make -C /Volumes/Work/swarmery/tools/swarmery test

TICK CONTRACT: at start flip Status to In progress. After each task's verification passes, edit THIS phase doc (the path the execution contract gave you) and flip each satisfied criterion - [ ] -> - [x] right away, one edit per task. Criteria prefixed [LAND] or [MANUAL] are not yours: never tick or perform them (no push, no PR). You are done when every other criterion is ticked. Then fill ## Completion Report with what shipped, commits, verification output, deviations, and the mandatory Blocked calls / Delegation cost / What would have made this cheaper fields (exact wording in workspace-plans/resources/plan-format.md), each written out even when empty. Add a kind: posterior Forecast block before your first edit.

Report back: commits, the failing-then-passing test output, and any id generator that needed adjusting.
```

## Dependencies

None.

## Acceptance Criteria

- [x] the four symlink cases in `plandoc_symlink_test.go` failed before the fix (output in the report) and pass now: `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/worktree/... -run Symlink` exits 0
- [x] `grep -n "O_NOFOLLOW" /Volumes/Work/swarmery/tools/swarmery/internal/worktree/safepath.go` matches and `LendPlanDoc` uses it
- [x] configsync refuses a symlinked `.claude` parent (test name contains `Symlink`)
- [x] task-id validation rejects `..`, `.`, `a/b`, an empty id and an over-long id: `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/worktree/... -run TaskID` exits 0
- [x] `make -C /Volumes/Work/swarmery/tools/swarmery test` exits 0
- [x] [LAND] phase PR merged into main (#630, verified merged 2026-10-23)

## Notes

`worktree/memory.go` and `deplend.go` create symlinks themselves. The audit did not cover them; phase 12 re-audits them.

## Forecast

```yaml
kind: prior
written_at: 2026-10-22T12:00:00Z
areas: [tools/swarmery/internal/worktree, tools/swarmery/internal/dispatch]
files: [tools/swarmery/internal/worktree/plandoc.go, tools/swarmery/internal/worktree/configsync.go, tools/swarmery/internal/worktree/worktree.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["an id generator produces chars outside the regexp", "macOS /private/var symlinked tmp dirs trip checkNoSymlink in tests"]
confidence: 0.75
```

```yaml
kind: posterior
written_at: 2026-10-22T11:15:00Z
areas: [tools/swarmery/internal/worktree]
size_band: M
duration_band: 30m-90m
outcome: done
risks: ["dispatch/service.go needs no edit: Acquire's error already reaches failAdmission('worktree acquire: ...')", "make test load-flaky tests (planrun/api) may need a lone re-run", "StripLentBindings also writes through a worktree's .claude — folded into the configsync change"]
confidence: 0.8
```

## Completion Report

**What shipped.** All changes are in `tools/swarmery/internal/worktree/`.
- **New `safepath.go`:**
  - `checkNoSymlink` checks every path component below the worktree root and refuses a symlink.
  - `openNoFollowWrite` opens with `O_NOFOLLOW|O_NONBLOCK`, requires a regular file with exactly one link, and only then truncates.
  - `readRegular` opens with `O_NOFOLLOW`, checks the file it opened is the one it inspected, and reads at most max+1 bytes.
- **`plandoc.go`:**
  - `CollectReport` refuses a symlinked report and returns an empty result.
  - `LendPlanDoc` checks the path before and after `MkdirAll`, then writes through `openNoFollowWrite`.
  - `ReturnPlanDoc` refuses a source that is symlinked, not a regular file, or over 4 MiB. Callers only log this, so the run never fails.
- **`configsync.go`:** a symlinked `.claude` is skipped, both in the untracked-config sync and in `StripLentBindings`. Copies are created with `O_EXCL`.
- **`worktree.go`:** `checkTaskID` rejects ids outside `^[A-Za-z0-9._-]+$`, `.` and `..`, and anything over 128 characters. It runs in `Path`, so every Acquire refuses a bad id before any git call.
- **Tests:** 4 new files, about 360 lines.

**Files.** 3 changed and 5 new; the diff is `reports/phase-2-diff.txt`. Nothing is committed: the work sits in worktree `agent-a83f7d60dd114a190`, backed up to `scratchpad/phase-2-wip.patch`.

**Verification.**
- Controller run: `go vet` plus the full `go test ./...` with `-timeout 60m` exited 0 with no FAIL lines. The executor's own `make test` runs had hung in `internal/api` (`TestListApprovals`, `TestAccountsProbeIsSingleFlight`) under the load of 8 parallel agents. Both pass alone, and both pass in this run.
- Executor runs, before the fix → after:
  - the 4 plandoc symlink tests (8 subtests), both configsync tests and the 8 task-id cases all failed before and pass after;
  - `-run Symlink` and `-run TaskID` exit 0;
  - `O_NOFOLLOW` is present at `safepath.go:72,107`, and `LendPlanDoc` uses it.
- Independent review (`core:code-reviewer`) returned SPEC PASS and QUALITY PASS. It confirmed no regressions for normal runs:
  - workspace phase docs are still read the normal way, so a hard link there is not a problem;
  - a worktree root reached through a symlink (`/var` → `/private/var`) still passes, because only components below the root are checked;
  - every task-id generator produces ids the new check accepts.

**Where reality diverged.** These were all accepted in review:
- Truncation happens after the type check, not through `O_TRUNC`, so a planted hard link's target is not emptied.
- `O_NONBLOCK` stops a FIFO from hanging the daemon.
- Files with more than one hard link are refused.
- `StripLentBindings` is covered too.
- The configsync tests went into a new file.

**Deferred.**
- A race remains on intermediate directories between the check and the open. Go 1.26 `os.Root` closes it.
- `projectSlug` in `Path` is not validated.
- `memory.go` and `deplend.go` are left to the phase-12 re-audit.

**Blocked calls.** 1: the worktree guard refused `git -C <wt>`, and plain `git` worked.

**Delegation cost.**
- Executor (`core:implementation-agent`): 1 run, about 103 min wall-clock (long test waits), 90 tool calls.
- Reviewer (`core:code-reviewer`): about 2.5 min.
- Dollar cost was not reported.

**What would have made this cheaper.** Running the full Go suite when the machine was not loaded by 8 parallel agents would have avoided the false `internal/api` hangs and the re-run.
