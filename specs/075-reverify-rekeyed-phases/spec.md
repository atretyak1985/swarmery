# Spec — verdicts and «Verify again» survive a phase re-key

## Problem

A phase row's identity is `(workspace_task_id, doc_path)`. When a plan is archived or a
phase doc renamed, `wsingest.applyEpics` inserts a new row and `carryAcrossRenames`
(`internal/wsingest/epics.go:1578`) hands the daemon-owned state (run_*, verdict, landing)
from the vanished row to it. The vanished row is then pruned. Two things break:

1. **A verdict that lands after the re-key is lost.** `verify.Service.VerifyPhase` stamps
   `UPDATE epic_phases SET verify_verdict=? … WHERE id=?` (`internal/verify/service.go:413`)
   with the id the run started under. If the row was re-keyed meanwhile, the UPDATE hits
   nothing and the verdict only lives in `verification_runs` (`target_key = phase:<old id>`).
2. **A re-keyed phase can never be re-verified.** The carried `run_branch` is still
   `swarm/phase-<old id>`, and `Service.AdmitReverify` refuses any row whose branch is not
   `runcore.PhaseBranch(<current id>)` (`internal/phaserun/reverify.go:145`), with
   `no-run-branch`.

Observed live 2026-10-18: a consumer plan was archived while «Verify again» graded its
phase 3. The verifier passed it (67 files, 10 min); the pass stamped dead id 40368, the
successor row 40635 kept `inconclusive`, and 40634/40635 now refuse «Verify again».

## Acceptance criteria

- [ ] **SC-1** — A phase verdict whose row was re-keyed between the start of grading and the stamp lands on the successor row: the one row of the same `workspace_task_id` whose `run_branch` equals the graded branch.
- [ ] **SC-2** — When neither the original id nor exactly one successor matches, no row is stamped and the daemon logs one warning naming the phase id, branch and verdict; `verification_runs` still records the verdict.
- [ ] **SC-3** — A stamp never touches a row outside the lineage: a different phase with a different `run_branch` is unchanged, and two rows claiming the same branch stamp neither.
- [ ] **SC-4** — «Verify again» admits a re-keyed row whose `run_branch` is `swarm/phase-<n>` for another id `n`: the worktree is the existing branch (task name derived from `run_branch`), the diff base is `run_start_point`, and the verdict lands on the current row.
- [ ] **SC-5** — «Verify again» refuses `422 no-run-branch` when `run_branch` is not of the form `swarm/phase-<digits>`, and `409 branch-busy` when another `epic_phases` row claims the same `run_branch`.
- [ ] **SC-6** — The run slot stays keyed on the current phase id, and the leftover-worktree check inspects the checkout of the derived task name.
- [ ] **SC-7** — `docs/guides/guide-plans.md` (en + uk) says a renamed or archived phase can be re-verified and that a verdict reaching a re-keyed phase follows it.
- [x] **SC-8** — Live: after install, `POST /api/epics/655/phases/{40634,40635}/verify` admits both re-keyed rows by their carried branch. Neither answer names the current-id branch, and neither is `409 branch-busy`. If the carried branch is gone from the repo, the answer is `422 no-run-branch` naming that branch. — *Reworded 2026-10-19: the original asked for a new verdict, which cannot happen because `swarm/phase-40367`/`-40368` were deleted after projectc #337/#338 merged. Met on 0.2.2-18-g5a03a242.*
