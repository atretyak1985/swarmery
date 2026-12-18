# Phase 1 — Deleted run branch logs its tip

**Repo:** swarmery · **Branch:** the daemon's run branch (`swarm/phase-<id>`) from `main` `65cddd4a`
**Depends on:** — · **Estimate:** S
**TDD:** on

## In plain words

When the daemon force-deletes a phase's run branch, it writes only the branch name to its log, so
the commits on that branch are lost without a trace. After this phase the log line also names the
branch's last commit, which is enough to bring the work back. The phase is also the first live test
of the daemon's test-first check: the failing tests must land in their own commit before the fix.

## Objective

`phaserun.(*Service).DeleteRunBranch` resolves the run branch's tip SHA before deleting it and logs
it: `phaserun: deleted run branch <branch> at <sha> (phase=<id>)`. A tip that cannot be resolved
never blocks the delete; the line then says `at <unknown>`.

## Design

- `tools/swarmery/internal/worktree/worktree.go`: new method next to `BranchPresent` (line ~657):

  ```go
  // BranchTip returns the commit refs/heads/<branch> points at in repoRoot, or ""
  // with a nil error when the local branch does not exist.
  func (m *Manager) BranchTip(repoRoot, branch string) (string, error)
  ```

  Implement it with the same git exec helper `BranchPresent` / `DeleteBranch` use
  (`rev-parse --verify --quiet refs/heads/<branch>`); exit 1 with empty output means "absent" → `"", nil`.

- `tools/swarmery/internal/phaserun/service.go`: an optional interface beside `branchProber`
  (line ~2190), so `runcore.WorktreeManager` does not widen:

  ```go
  type branchTipper interface {
      BranchTip(repoRoot, branch string) (string, error)
  }
  ```

  In `DeleteRunBranch` (line ~2151), after `root` is resolved and BEFORE `s.Wt.DeleteBranch`:
  if `s.Wt` implements `branchTipper`, read the tip; on error or empty keep `"<unknown>"`.
  Replace the existing `log.Printf("phaserun: deleted run branch %s (phase=%d)", …)` with
  `log.Printf("phaserun: deleted run branch %s at %s (phase=%d)", branch, tip, phaseID)`.

- Callers (`tdd_rounds.go` RelaunchTDD, `api/phaserun.go`, `api/phase_state.go`,
  `repoprovider/landpoll/settle.go`) need no change.

## Forecast

```yaml
kind: posterior
areas: [tools/swarmery/internal/worktree, tools/swarmery/internal/phaserun]
size_band: S
duration_band: under-1h
outcome: on-design
risks:
  - branchTipper interface name collides with nothing existing; low risk
  - log-output capture test is global-state (log.SetOutput) — must not run parallel with other tests in the package
confidence: high
```

## Agent prompt

You work in the swarmery repository (`tools/swarmery`, Go module
`github.com/atretyak1985/swarmery/tools/swarmery`) on the daemon's run branch for this phase.

**This phase is checked test-first by the daemon.** Your FIRST commit must contain ONLY the new
`_test.go` files below, and they must FAIL at that commit (a compile failure of the test against the
missing method counts as failing). Your next commit(s) add the implementation; do not edit the
test files after the first commit. Never put tests and code in one commit.

Read first:
- `tools/swarmery/internal/worktree/worktree.go` — `BranchPresent` (~657), `DeleteBranch` (~903) and
  the git exec helper they use.
- `tools/swarmery/internal/phaserun/service.go` — `DeleteRunBranch` (~2151), `branchProber` (~2190).
- `tools/swarmery/internal/phaserun/service_test.go` — `stubWt` (~130), `TestDeleteRunBranch` (~1373),
  `fixture`, `newTestService`, `mustExec`, `itoa64`.
- `tools/swarmery/internal/worktree/*_test.go` — how existing tests build a temp git repo.

Tasks:
1. Commit 1 (tests only) — `test(swarmery): deleted run branch logs its tip`:
   - `tools/swarmery/internal/worktree/branch_tip_test.go`: in a temp repo with one commit on a branch
     `swarm/phase-1`, `BranchTip` returns that commit's full SHA; for a branch that does not exist it
     returns `""` and a nil error.
   - `tools/swarmery/internal/phaserun/delete_branch_tip_test.go`: a stub that embeds `*stubWt` and
     adds `BranchTip` returning a fixed SHA (e.g. `"0123456789abcdef0123456789abcdef01234567"`);
     capture `log` output (`log.SetOutput` to a buffer, restored with `t.Cleanup`), call
     `DeleteRunBranch` on a row prepared like `TestDeleteRunBranch`, and assert the captured log
     contains `deleted run branch swarm/phase-<id> at 0123456789abcdef0123456789abcdef01234567`.
     A second case: a stub whose `BranchTip` returns an error still deletes the branch
     (`existed == true`) and logs `at <unknown>`.
   Run `cd tools/swarmery && go vet ./internal/worktree ./internal/phaserun` — it must FAIL
   (undefined `BranchTip`). Commit anyway: that is the red commit.
2. Commit 2 — `feat(swarmery): log a deleted run branch's tip SHA`: implement `BranchTip` and the
   `branchTipper` use in `DeleteRunBranch` as in Design.
3. Verify:
   ```bash
   cd tools/swarmery
   gofmt -l internal/worktree internal/phaserun      # prints nothing
   go vet ./internal/worktree ./internal/phaserun
   go test -count=1 ./internal/worktree ./internal/phaserun
   ```
   If the shell has `SWARMERY_ROUTE_PHASERUN` / `SWARMERY_ROUTE_POLICY` set, they do not affect these
   two packages.
4. Tick the criteria below and fill the Completion Report (commits, test output tail).

Report back: the two commit SHAs, the `go test` output tail, and anything you could not do.

## Acceptance criteria

- [x] Commit 1 holds only `internal/worktree/branch_tip_test.go` and `internal/phaserun/delete_branch_tip_test.go`, and `go vet` fails at it on the undefined `BranchTip`.
- [x] `worktree.(*Manager).BranchTip` exists and returns the tip SHA, or `""` with nil for a missing branch.
- [x] `DeleteRunBranch` logs `deleted run branch <branch> at <sha> (phase=<id>)`, and `at <unknown>` when the tip cannot be read, without blocking the delete.
- [x] `go test -count=1 ./internal/worktree ./internal/phaserun` passes at the tip of the run branch.
- [x] [MANUAL] The daemon's test-first verdict for this phase (`epic_phases.tdd_verdict`) is recorded in the Completion Report.

## Review

Round 1 — orchestrator-dispatched `@core:code-reviewer` over the PR #879 diff (the daemon ran no review: `verifyMode` is off for this phase), briefed blind (phase doc without Completion Report).

```yaml
kind: review
round: 1
verdict: PASS
complete: true
scope_left: []
findings: []
resolves: []
ids:
  - {id: "worktree.(*Manager).BranchTip", evidence: "/tmp/pr879.diff:210 (worktree.go new method after BranchPresent)"}
  - {id: "phaserun.branchTipper", evidence: "/tmp/pr879.diff:122"}
  - {id: "stubWt.DeleteBranch default existed=true", evidence: "tools/swarmery/internal/phaserun/service_test.go:275-283"}
  - {id: "mustWrite", evidence: "tools/swarmery/internal/worktree/helpers_test.go:16"}
  - {id: "production Wt is *worktree.Manager", evidence: "tools/swarmery/cmd/swarmery/main.go:2501, 2850"}
drift: []
checked_callers: []
```

## Completion Report

**Commits:**
- `9d05b1bf` — `test(swarmery): deleted run branch logs its tip` (red commit; tests only).
  `go vet ./internal/worktree ./internal/phaserun` failed at this commit on
  `m.BranchTip undefined (type *Manager has no field or method BranchTip)`, confirming the
  red state before any implementation landed.
- `1949ffcf` — `feat(swarmery): log a deleted run branch's tip SHA` (implementation).

**What shipped (D-n/SC-n ↔ Design/criteria in this doc):**
- `worktree.(*Manager).BranchTip(repoRoot, branch string) (string, error)` in
  `tools/swarmery/internal/worktree/worktree.go`, next to `BranchPresent`. Same
  `rev-parse --verify --quiet refs/heads/<branch>` probe the existing `branchExists`/`BranchPresent`
  helpers use; an absent branch is `("", nil)`, a git failure is a wrapped error.
- `branchTipper` optional interface in `tools/swarmery/internal/phaserun/service.go`, beside
  `branchProber`. `DeleteRunBranch` type-asserts `s.Wt` against it before calling `s.Wt.DeleteBranch`,
  defaulting `tip` to `"<unknown>"` when the manager doesn't implement it, the probe errors, or it
  returns `""`.
- The log line changed from `phaserun: deleted run branch %s (phase=%d)` to
  `phaserun: deleted run branch %s at %s (phase=%d)`. The tip probe happens before the delete and
  never gates it — `DeleteBranch` runs and `existed`/`err` are returned exactly as before.
- Callers (`tdd_rounds.go`, `api/phaserun.go`, `api/phase_state.go`, `landpoll/settle.go`) needed no
  change, as the Design predicted — none of them inspect the log line's shape.

**Tests added:**
- `tools/swarmery/internal/worktree/branch_tip_test.go` — `TestBranchTipIntegration`: real temp git
  repo, one commit on `swarm/phase-1`; asserts `BranchTip` returns that commit's full SHA for the
  present branch and `("", nil)` for `swarm/phase-missing`. Skipped under `-short` / without `git` on
  PATH, matching the existing `*Integration` tests in the package.
- `tools/swarmery/internal/phaserun/delete_branch_tip_test.go` — `stubWtWithTip` embeds `*stubWt` and
  adds `BranchTip`; `TestDeleteRunBranch_LogsTip` asserts the captured `log` output contains
  `deleted run branch swarm/phase-<id> at <fixed-sha>`; `TestDeleteRunBranch_UnknownTipStillDeletes`
  asserts a `BranchTip` error still deletes the branch (`existed == true`) and logs `at <unknown>`.
  `log.SetOutput` is restored via `t.Cleanup`.

**Verification output:**
```
$ gofmt -l internal/worktree internal/phaserun
(nothing)
$ go vet ./internal/worktree ./internal/phaserun
(nothing)
$ go test -count=1 ./internal/worktree ./internal/phaserun
ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree	37.214s
ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun	285.664s
```
The repo had no `SWARMERY_ROUTE_PHASERUN` / `SWARMERY_ROUTE_POLICY` set in this shell, so the note in
the Agent prompt about them not affecting these two packages was not exercised either way.

**Deviations / deferrals:**
- None from the Design. The implementation matches the sketched method signature, interface shape,
  and log format exactly.
- [MANUAL] `epic_phases.tdd_verdict` is not something this run can read or set — the daemon computes
  it after the run ends from the branch's own commit history (first commit = tests only, failing;
  later commits = the fix). Based on the two commits above, the expected verdict is a pass
  (test-first), but recording the actual stored value is left to the operator/daemon, per this
  criterion's [MANUAL] label.
- not implemented: none — all non-MANUAL Design items and acceptance criteria are covered.

**Test-first verdict (recorded by the route-D orchestrator, 2026-12-08T22:11Z):**
`sqlite3 -readonly ~/.swarmery/swarmery.db "select id, tdd_mode, tdd_verdict, tdd_detail, tdd_head, tdd_fix_round from epic_phases where id=92717"` →
```
92717|on|pass|{"class":"","check":"","files":[],"commit":"","output":"","suite":"","reason":""}|1949ffcf3e76c2bad62d659899130d44048f43e0|0
```
`tdd_verdict = pass` at `tdd_head = 1949ffcf` (the implementation commit), fix round 0. The verdict
arrived ~7 min after the run ended (run end 22:03:46Z, verdict seen 22:11:16Z). A pass carries an
empty `tdd_detail`, so the row does not record which red/green runs the check made.

**Blocked calls:** none.

**Delegation cost:** one daemon phase run (session `8a26f5c4`), 21:53:40Z → 22:03:46Z (~10 min);
the platform did not report a cost to the orchestrator.

**What would have made this cheaper:** nothing material; the only wait was the ~7 min TDD check after the run ended.

**Where reality diverged:** nothing diverged from the Forecast's `on-design` prediction; the only
surprise was `go test ./internal/phaserun` taking ~4m45s under this sandbox's I/O, well past the
Forecast's `under-1h` duration band but not a correctness or design deviation.
