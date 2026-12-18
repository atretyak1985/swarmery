# Plan — verdicts and «Verify again» survive a phase re-key

**Started:** 2026-10-18 · **Status:** active

## Objective

Make a phase verdict follow its row across an archive or doc rename, and let
«Verify again» grade a phase whose row was re-keyed. Follow-up to #554 / #566.
WHAT/WHY and SC ids: `spec.md`.

## Key architecture decisions

- **D1 — The lineage key is `run_branch`.** `carryAcrossRenames`
  (`internal/wsingest/epics.go:1578`) copies `run_branch` 1:1 onto the successor and
  refuses ambiguous matches, so within one `workspace_task_id` a branch names exactly one
  live row of a phase's lineage. No new column, no migration, no move table.
- **D2 — Stamp by id, then by lineage.** `VerifyPhase`'s `Stamp`
  (`internal/verify/service.go:400–420`) keeps `WHERE id=?`. On `RowsAffected()==0` it runs
  a second UPDATE `WHERE workspace_task_id=? AND run_branch=?` guarded to exactly one
  match: first `SELECT id … LIMIT 2`; one row ⇒ stamp it and log
  `verify: phase=<old> verdict re-routed to successor phase=<new> (branch …)`; zero or two ⇒
  stamp nothing and log a warning (SC-2/3). The branch comes from
  `runcore.PhaseVerifyRequest.Branch`, which both `verifyRun` and `reverifyBody` already set.
  `Notify` is unchanged: it is keyed on `WorkspaceTaskID`, which a re-key keeps.
- **D3 — The fallback lives in one helper.** `stampPhaseVerdict(db, phaseID, taskID, branch,
  verdict, detail) (stampedID int64, err error)` in `internal/verify/phase_stamp.go`. It is
  table-tested in isolation, and `VerifyPhase` calls it. Other id-keyed stamps (phaserun
  run-end columns, `phase_reviews`) are out of scope: runs are spared by the prune's
  running-guard, and reviews are recorded in this plan's Notes as a follow-up.
- **D4 — Reverify derives the task name from `run_branch`.** In `AdmitReverify`
  (`internal/phaserun/reverify.go:120`) the guard at line 145 becomes:
  `taskName, ok := runcore.PhaseTaskNameFromBranch(info.RunBranch)`. That is a new function
  beside `PhaseBranch`/`PhaseTaskName` in `internal/runcore`: it accepts exactly
  `swarm/phase-<digits>` and returns `phase-<digits>`. `!ok` ⇒ `422 no-run-branch`.
  `taskName` then feeds `leftoverWorktree` (line 195) and `AcquireExisting` (line 209)
  in place of `runcore.PhaseTaskName(phaseID)`. The slot stays `s.slotKey(phaseID)`
  (current id, SC-6), so a phase run of the same current row still excludes it.
- **D5 — One owner per branch.** Before taking the slot, `AdmitReverify` counts
  `epic_phases` rows with `run_branch = ? AND id <> ?`. Any ⇒ `409 branch-busy` with a
  message naming the other row. This keeps two rows from grading one branch, and it is what
  makes D2's lineage match safe.
- **D6 — Eligibility is unchanged.** `ReverifyEligible` (row facts) still only requires a
  non-empty `run_branch`; the branch-shape and ownership checks are admission-time, like
  the existing branch-exists check. So `canReverify` stays true for re-keyed rows and the
  endpoint explains a rare refusal.

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Verdict follows the re-key | `phase-1-stamp-successor.md` | — |
| 2 | «Verify again» on re-keyed rows | `phase-2-reverify-carried-branch.md` | 1 |
| 3 | Quality gate + live dogfood | `phase-3-quality-gate.md` | 1, 2 |

Critical path: 1 → 2 → 3. Phase 2's end-to-end test needs phase 1's stamp to see the
verdict on the current row. One branch, `fix/reverify-rekeyed-phases` from `main`
(which already contains #566), one PR.

## Cross-cutting risks

- **SQLite write ordering.** The ingest transaction (snapshot → upsert → carry → prune) and
  the stamp are serialized by SQLite. The fallback must be correct whether the stamp lands
  before the carry (the carry copies it) or after it (the fallback finds the successor).
  Phase 1 tests both orders.
- **Shared checkout.** Other sessions commit in `/Volumes/Work/swarmery`; executors use an
  isolated worktree and stage explicit paths. `git -C <abs>`, never a parallel `cd`.
- **Executor env.** Run `make test` with
  `env -u SWARMERY_ROUTE_POLICY -u SWARMERY_ROUTE_MODE -u SWARMERY_ROUTE_PHASERUN`.
  `internal/api` needs `-timeout 30m` under load. Never symlink `web/node_modules` where
  `make build` runs.
- **Verifier cost.** SC-8 spends two verifier runs (opus).

## Definition of Done

- Phases 1–2 fully ticked. Phase 3 ticked except `[LAND]`/`[MANUAL]`. Every phase has a
  Completion Report.
- `make build && make test` green; PR `fix/reverify-rekeyed-phases` open with the template
  filled.
- After merge + `make install`: 40634 and 40635 carry fresh verdicts (SC-8).
