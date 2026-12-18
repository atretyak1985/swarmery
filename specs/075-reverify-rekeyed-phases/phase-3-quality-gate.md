# Phase 3 — Quality gate + live dogfood
Status: Done
**Covers:** SC-1, SC-4, SC-8
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `fix/reverify-rekeyed-phases` (read-only checks; fixes as new commits) · **Depends on:** 1, 2 · **Estimate:** 30-90m
**Verify:** strict
**Review:** off

## Goal

Prove the change set green, prepare the PR, and, after merge and install, re-verify the
two archived consumer phases from the 2026-10-18 incident.

## Files to Create

- `plan/pr-body.md` — the filled PR template.

## Files to Modify

None, unless a gate fails. Then make the smallest fix as a new commit on the branch.

## Implementation Details

These are the repo's gates plus the PR template's Gates section. The live legs are
`[LAND]`/`[MANUAL]`: merging, `make install`, and the two API calls.

Live dogfood (operator, after install):
```
curl -s -X POST localhost:7777/api/epics/655/phases/40634/verify
curl -s -X POST localhost:7777/api/epics/655/phases/40635/verify
sqlite3 -readonly ~/.swarmery/swarmery.db "select id,verify_verdict,substr(verify_detail,1,120) from epic_phases where id in (40634,40635)"
```
Both POSTs answer 202. Once the verifier finishes, neither row reads `inconclusive` with
the old 40-file detail. Phase ids can change again if the plan is re-ingested, so look
them up first:
`select id,seq from epic_phases where workspace_task_id=655`.

## Copy-paste Agent Prompt

```text
You are running the quality gate (Phase 3) of the plan at
/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/18/reverify-rekeyed-phases/plan/
in /Volumes/Work/swarmery (isolated worktree), branch fix/reverify-rekeyed-phases (phases 1–2 committed).

Read first: plan/README.md, plan/spec.md, both earlier phase docs and their Completion Reports,
.github/PULL_REQUEST_TEMPLATE.md.

Tasks (use <worktree> = your worktree path; never symlink web/node_modules — npm ci instead):
1. make -C <worktree>/tools/swarmery build
2. env -u SWARMERY_ROUTE_POLICY -u SWARMERY_ROUTE_MODE -u SWARMERY_ROUTE_PHASERUN make -C <worktree>/tools/swarmery test
   (re-run any load-flaky failure alone before calling it real; name it in the report)
3. bash <worktree>/scripts/scan-flavor.sh
4. bash <worktree>/scripts/docgen/apply-counts.sh --check
5. bash <worktree>/scripts/docgen/check-coverage.sh
6. bash <worktree>/scripts/validate-agent-refs.sh
7. each scripts/tests/*.test.sh — report pass/fail counts
8. Spot-check SC-1..SC-7 against `git diff main...HEAD` and the tests named in phases 1–2.
9. Write plan/pr-body.md from the template with the real pasted output of every gate. Do NOT push or open the PR.

TICK CONTRACT: the platform renders this doc live. At start flip Status: to In progress.
The moment a task's verification passes, edit THIS phase doc (by the path your execution
contract gave you) and flip every Acceptance Criteria checkbox it satisfies - [ ] → - [x],
one edit per task, never batched. [LAND]/[MANUAL] criteria are not yours. When the last
executable checkbox is ticked, fill ## Completion Report (what shipped, commits,
verification output, deviations, Blocked calls, Delegation cost, What would have made this
cheaper — ≤50 lines), and write plan/SUMMARY.md.

Report back: each gate's result line, fixes made, the pr-body.md path.
```

## Dependencies

Phases 1 and 2 committed on `fix/reverify-rekeyed-phases`.

## Acceptance Criteria

- [x] `make build` green in `tools/swarmery`.
- [x] `make test` green (env-stripped; any load-flaky test re-run alone and named).
- [x] `scan-flavor.sh` reports `✓ clean`; `apply-counts.sh --check`, `check-coverage.sh`, `validate-agent-refs.sh` exit 0; `scripts/tests/*.test.sh` all pass.
- [x] `plan/pr-body.md` holds the filled PR template with the pasted gate output.
- [x] [LAND] PR `fix/reverify-rekeyed-phases` merged into `main` with green `gh pr checks`. — #587 MERGED 2026-10-19T10:42Z (`314a5b7e`; CI, swarmery-ci, CodeQL green). It carried only the phase 1–2 commits (rebased as `f4e6be3f`, `cd4fa96a`); the gate's race fix `84cb8c37` (refuse a second re-verification of a branch re-keyed mid-grading) was committed on `swarm/plan-659` after the PR was opened, so it landed separately: cherry-picked as `78f1c146`, PR #590 MERGED 2026-10-19T11:19Z (`4f6a5e68`; build, validate, CodeQL green).
- [x] [MANUAL] After `make install`, `POST /api/epics/655/phases/{40634,40635}/verify` admits both re-keyed rows by their carried branch: neither answer names `swarm/phase-40634`/`-40635`, and neither is `409 branch-busy`. When the carried branch is gone from the repo, the answer is `422 no-run-branch` naming that carried branch. — *Reworded 2026-10-19 by operator decision; the original asked for a new verdict on both rows, which cannot happen once the branches are deleted.* Met on 0.2.2-17-gefe32c74 and again on 0.2.2-18-g5a03a242: both POSTs answered 422 `no-run-branch` naming `swarm/phase-40367` / `swarm/phase-40368`. This confirms admission now derives the task from the carried branch (pre-fix it would have named `swarm/phase-40634`/`-40635`), but those branches were deleted after projectc #337/#338 merged, so there is nothing to grade; both rows stay `inconclusive`. The verdict-follows-the-row stamp path (SC-2/3) was not exercised live.

## Notes

- `swarmery-ci` gates Go coverage at 70%.

## Forecast

```yaml
kind: prior
written_at: 2026-10-18T20:15:00Z
areas: [tools/swarmery, scripts]
size_band: XS
duration_band: 30-90m
outcome: done
risks: ["load-flaky make test"]
confidence: 0.75
```

## Completion Report

**What shipped.** The quality gate passed on branch `swarm/plan-659`, which stands in for `fix/reverify-rekeyed-phases` because a headless run cannot create or push branches. The final whole-branch review found a cross-commit P1, now fixed in `84cb8c37`. `plan/pr-body.md` holds the filled template with the pasted gate output.

**Commits on the branch.** `8823839c` (phase 1), `fcd157da` (phase 2), `84cb8c37` fix(phaserun): refuse a second re-verification of a branch re-keyed mid-grading (+115 lines: an in-memory `reverifyBranches` claim on `phaserun.Service`, plus `TestReverifyRefusesTheSuccessorOfARowReKeyedDuringGrading`).

**Gate output.**
```
make build (copy-docs, copy-probe, npm run build [tsc+vite], build-go; npm ci skipped) → ./swarmery 0.2.1-245-gfcd157da
make test (env-stripped): vet clean; 102 ok, 7 FAIL at load ~76 — 6× "test timed out after 10m0s" + sysscan mods_test timing
  re-run alone (-p 2 -timeout 30m, load ~24): api 568s, dispatch 96s, ingest 78s, phaserun 229s, planning 46s, store 68s, sysscan 19s — all ok
scan-flavor ✓ clean · apply-counts --check exit 0 · check-coverage 111/111 · validate-agent-refs 26/0
scripts/tests: 34/35; accounts-preflight re-run alone → 35 passed, 0 failed
after 84cb8c37: phaserun ok 1070s, api -run Reverify ok 43s; red check FAILs without the claim
```
**Load-flaky, named.** The 10-minute default timeout hit `api`, `dispatch`, `ingest`, `phaserun`, `planning` and `store`. In `sysscan`, `TestScanModsParseErrorFinding`, `TestScanNeverWaitsOnModsPass`, `TestRunFillsModsTable` and `TestRunSkipsModsPassWhileRescanRuns` failed under load. `scripts/tests/accounts-preflight.test.sh` also failed under load. All of these pass when re-run alone.

**SC spot-check.** SC-1…SC-7 each have code and a test; the final reviewer gave the map, and it is in its report. SC-2's clause "verification_runs still records the verdict" is not asserted in a not-stamped case. That bookkeeping is unchanged code, so this is a coverage nit, not a gap in behaviour.

**Deviations.**
- (1) `make build` ran without its `npm ci` step, because this run forbids installs. `web/node_modules` here is a real cloned directory, not a symlink.
- (2) The branch base `ff76d199` predates #566/#569/#570 on main, and the run forbids pulling the base. It must be rebased or merged with main before the PR; the PR body notes this.
- (3) The fix `84cb8c37` adds a lock the plan did not design. D4 holds unchanged: the slot stays keyed on the current id.

**DEFERRED.**
- `[LAND]`: rebase onto main, push, open the PR with `plan/pr-body.md`, merge on green `gh pr checks`. The headless run allows no push, PR or merge.
- `[MANUAL]`: SC-8, after `make install`. POST `/api/epics/655/phases/{40634,40635}/verify`, then read their rows. A read-only DB check found 0 other owners of `swarm/phase-40367` / `swarm/phase-40368`, so neither call will get a `409 branch-busy`.

**Blocked calls.**
- The fix executor ended with "Waiting on the full-package run" and never confirmed its own tests. Its patch was on disk, so the controller applied it, verified it, and ran the red check.
- `make build` was run as its legs without `npm ci`, under the no-install constraint.
- The gate ran inline, not through @verification-agent: both earlier executors were refused writes into this worktree, and `make build` writes.

**Delegation cost.**
| agent | wall-clock | tokens |
|---|---|---|
| @code-reviewer (final branch) | 1m 23s | 80.3k |
| @implementation-agent (race fix) | 59m 20s | 114.3k |
| @code-reviewer (fix re-review) | 48s | 49.7k |

**What would have made this cheaper.** Asking the per-phase reviewers to consider a re-key landing mid-run, rather than only reviewing their own phase's diff, would have caught the slot-by-id race before the gate.

**Landing (operator, 2026-10-19).** [LAND]: #587 merged with green checks, but without `84cb8c37`. The race fix landed separately in #590 (`4f6a5e68`, 11:19Z), so all three commits are now on `main`. [MANUAL]: closed without a verdict. The carried-branch admission is confirmed live (422 names `swarm/phase-40367`/`-40368`), but those branches were deleted after projectc #337/#338 merged, so 40634/40635 stay `inconclusive` and the stamp-follows-the-row path was not exercised live.
