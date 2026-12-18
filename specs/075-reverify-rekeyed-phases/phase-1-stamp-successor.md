# Phase 1 — Verdict follows the re-key
Status: Done
**Covers:** SC-1, SC-2, SC-3
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `fix/reverify-rekeyed-phases` (from `main`) · **Depends on:** — · **Estimate:** 30-90m
**Verify:** normal
**Review:** on

## Goal

A phase verdict that arrives after its row was re-keyed (archive, doc rename) lands on the
successor row instead of nowhere.

## Files to Create

- `tools/swarmery/internal/verify/phase_stamp.go` — `stampPhaseVerdict`.
- `tools/swarmery/internal/verify/phase_stamp_test.go`

## Files to Modify

- `tools/swarmery/internal/verify/service.go` — `VerifyPhase`'s `Stamp` closure (≈line 410) calls the helper.

## Implementation Details

```go
// stampPhaseVerdict writes a phase verdict onto the row it was graded for, or — when that
// row was re-keyed by wsingest.carryAcrossRenames while grading ran — onto its one
// successor: the row of the same workspace task carrying the graded run branch.
// Returns the id stamped (0 when none) so the caller can log a re-route.
func stampPhaseVerdict(db *sql.DB, phaseID, workspaceTaskID int64, branch string, v Verdict, detail string) (int64, error)
```

1. `UPDATE epic_phases SET verify_verdict=?, verify_detail=NULLIF(?, '') WHERE id=?`. If
   `RowsAffected()==1`, return `phaseID`.
2. If `branch == ""`, log `warn: verify: phase=%d verdict=%s not stamped — row gone and no run branch to follow` and return 0.
3. `SELECT id FROM epic_phases WHERE workspace_task_id=? AND run_branch=? LIMIT 2`.
   Exactly one ⇒ UPDATE that id, log `verify: phase=%d verdict=%s re-routed to successor phase=%d (branch %s)`, return it.
   Zero or two ⇒ log `warn: verify: phase=%d verdict=%s not stamped — %d rows carry branch %s` and return 0.

`VerifyPhase` keeps its signature. Its `Stamp` closure becomes
`_, err := stampPhaseVerdict(s.DB, req.PhaseID, req.WorkspaceTaskID, req.Branch, v, detail); return err`.
`verification_runs` bookkeeping is untouched (it already records the verdict under
`target_key = phase:<id>`).

Tests (in-memory store, the way `internal/verify` tests already open one — follow `service_test.go`):
- id present ⇒ stamped on it; the successor-lookup query never runs (assert by a second row that shares the branch staying unstamped).
- id gone, one row of the same task with that branch ⇒ that row stamped; return value is its id.
- id gone, the matching branch only on a row of ANOTHER workspace task ⇒ nothing stamped.
- id gone, two rows with the branch ⇒ nothing stamped.
- id gone, empty branch ⇒ nothing stamped.
- ordering: run `wsingest`'s re-key (or its SQL equivalent: insert successor with the carried columns, delete the old row) BEFORE the stamp ⇒ the successor gets the verdict; AFTER the stamp ⇒ the carry copies it. Both end with the verdict on the successor.

## Copy-paste Agent Prompt

```text
You are implementing Phase 1 of the plan at
/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/18/reverify-rekeyed-phases/plan/
in /Volumes/Work/swarmery (work in your isolated worktree), branch fix/reverify-rekeyed-phases from main.

Read first:
- plan/README.md (D1–D3), plan/spec.md (SC-1..SC-3)
- tools/swarmery/internal/verify/service.go (VerifyPhase ≈400, VerifyTarget, how tests open a DB in service_test.go)
- tools/swarmery/internal/wsingest/epics.go: applyEpics (≈1091), carryAcrossRenames (1578), runDerivedPhaseTables
- tools/swarmery/internal/runcore/worktree.go PhaseVerifyRequest

Tasks:
1. phase_stamp.go + table tests for the five cases.
2. The ordering test (re-key before / after the stamp).
3. Wire VerifyPhase's Stamp through the helper; existing verify tests stay green.
4. gofmt; commit `fix(verify): a phase verdict follows its row across a re-key`, explicit paths only.

Verification (use your worktree path):
- go -C /Volumes/Work/swarmery/tools/swarmery vet ./internal/verify/...
- env -u SWARMERY_ROUTE_POLICY -u SWARMERY_ROUTE_MODE -u SWARMERY_ROUTE_PHASERUN go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/verify ./internal/wsingest ./internal/phaserun -count=1

TICK CONTRACT: the platform renders this doc live. At start flip Status: to In progress.
The moment a task's verification passes, edit THIS phase doc (by the path your execution
contract gave you) and flip every Acceptance Criteria checkbox it satisfies - [ ] → - [x],
one edit per task, never batched. [LAND]/[MANUAL] criteria are not yours. When the last
executable checkbox is ticked, fill ## Completion Report (what shipped, commits,
verification output, deviations, Blocked calls, Delegation cost, What would have made this
cheaper — ≤50 lines).

Report back: commit, test output, deviations from D1–D3.
```

## Dependencies

None. Phase 2 relies on this stamp for its end-to-end assertion.

## Acceptance Criteria

- [x] `stampPhaseVerdict` exists in `internal/verify/phase_stamp.go`, and `VerifyPhase`'s `Stamp` calls it — `grep -n stampPhaseVerdict tools/swarmery/internal/verify/service.go` ≥ 1.
- [x] Table test green for: id present; one same-task successor; successor only in another task; two rows with the branch; empty branch — `go test ./internal/verify -run TestStampPhaseVerdict`.
- [x] Ordering test green: the verdict ends on the successor whether the re-key runs before or after the stamp.
- [x] Re-route and not-stamped paths each log one line naming phase id, verdict and branch (asserted, or captured with `log.SetOutput` in the test).
- [x] `go vet ./internal/verify/...` clean; `go test ./internal/verify ./internal/wsingest ./internal/phaserun` green.

## Notes

- `phase_reviews` is also keyed by `phase_id` and is NOT in `runDerivedPhaseTables`, so a review recorded under the old id is orphaned by a re-key. Out of scope here; note it in the Completion Report as a follow-up.

## Forecast

```yaml
kind: prior
written_at: 2026-10-18T20:15:00Z
areas: [internal/verify]
files: [internal/verify/phase_stamp.go, internal/verify/service.go]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["verify tests may not have a wsingest-shaped epic_phases fixture"]
confidence: 0.75
```

## Completion Report

**What shipped.** `stampPhaseVerdict` (`tools/swarmery/internal/verify/phase_stamp.go`, 81 LOC) stamps by id first. When that hits no row, it follows the graded `run_branch` to exactly one row of the same `workspace_task_id` (`SELECT id … LIMIT 2`). With zero or two matches, or an empty branch, it stamps nothing and logs a `warn:` line that names the phase, the verdict and the branch. `VerifyPhase`'s `Stamp` closure now calls it (`service.go:414`); `Notify` and the `verification_runs` bookkeeping are unchanged.

**Files / commits.** `8823839c` fix(verify): a phase verdict follows its row across a re-key. It touches `internal/verify/{phase_stamp.go,phase_stamp_test.go,service.go}`: +428/−3, of which 344 lines are tests.

**Tests.** `TestStampPhaseVerdict` covers five cases, and each asserts exactly one log line. In the id-present case, a twin row on the same branch stays unstamped and nothing is logged. `TestStampPhaseVerdict_ReKeyOrdering` checks both orders: re-key before the stamp and after it. `TestStampPhaseVerdict_EmptyDetailIsNull` checks an empty detail is stored as NULL. `TestVerifyPhase_VerdictFollowsAReKeyDuringGrading` re-keys the row inside the stub runner while grading is in progress.

**Verification (controller, reconciled tree, env-stripped).**
```
go vet ./internal/verify/...   → exit 0
ok  internal/verify    27.048s
ok  internal/wsingest  20.487s
ok  internal/phaserun  87.042s
```
**Review.** @code-reviewer: SPEC PASS, QUALITY PASS. One Minor finding was left unfixed. On the re-route path, the second UPDATE's `RowsAffected` is not checked. The successor would have to vanish between the SELECT and the UPDATE for that to matter, and the store pins `SetMaxOpenConns(1)`, so the window cannot occur in practice.

**Deviations.** None from D1–D3. The log lines include the verdict, as the phase doc's formats say; D2's prose leaves it out. The ordering test uses an SQL emulation of `carryAcrossRenames`, which is unexported. The reviewer confirmed that the emulation copies `run_branch`, `verify_verdict` and `verify_detail` 1:1, as the real carry does.

**Follow-up (out of scope).** `phase_reviews` is keyed by `phase_id` and is not in `runDerivedPhaseTables`, so a re-key orphans any review recorded under the old id.

**DEFERRED.** None.

**Blocked calls.** The worktree-isolation guard refused every write and every `git -C` from the executor into the controller's worktree (`plan-659`). The executor worked in its own `agent-*` worktree and handed back `reports/phase-1.patch`. The controller applied it with `git apply --index` and re-ran vet and tests on the reconciled tree. The guard also refused `env -u …` in the executor's shell, so it set the route variables to empty strings instead. The code reads them with `os.Getenv`, where an empty value behaves like an unset one.

**Delegation cost.**
| agent | wall-clock | tokens |
|---|---|---|
| @implementation-agent | 8m 0s | 113.6k |
| @code-reviewer | 1m 24s | 58.3k |

**What would have made this cheaper.** Telling the executor up front to work in its own worktree and return a patch would have saved the probing calls it spent finding out the controller's tree was write-blocked.
