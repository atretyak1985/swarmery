# Phase-run outcome & diagnostics — Implementation Plan

**Started:** 2026-07-28 · **Status:** archived

> **For agentic workers:** REQUIRED SUB-SKILL: use `superpowers:subagent-driven-development` (recommended) or `superpowers:executing-plans` to implement this plan phase-by-phase. A phase's Steps are its acceptance-criteria checkboxes — tick them in this doc as you land them; the swarmery daemon reads the ticks as progress.

**Goal:** Make the Plans page tell the truth about a headless phase run — distinguish "the process exited 0" from "work actually landed", explain deterministically why nothing landed and what to do about it, and make `Retry run` work.

**Architecture:** `run_state` keeps its process meaning; a derived `runOutcome` (`completed | partial | noop | failed | running | idle`) is computed from the checkbox delta across the run, which a new `run_checkboxes_before` snapshot makes measurable. A new read-only `internal/phasediag` package turns DB + git facts into a list of typed blockers (unmerged dependency branch, incomplete dependency, leftover branch) plus the executor's own last message. The dependency gate stops accepting `run_state='done'` as proof of completion, and `phaserun.Start` reclaims a leftover empty run branch so retry is possible.

**Tech stack:** Go 1.x (`tools/swarmery`, module `github.com/atretyak1985/swarmery/tools/swarmery`), SQLite (embedded migrations under `internal/store/migrations/`), React 19 + Vite 8 + Tailwind 4 (`tools/swarmery/web`).

**Spec:** [`design.md`](design.md) — read it before starting any phase.

---

## Why this exists (the incident this plan fixes)

Plan `plugin-drift-visibility`, epic phases 712–717. Phases 3–6 each show a green
`Run done` chip with 0/7 and 0/8 criteria. All four executors ran, correctly detected
that `internal/findings` and `internal/plugindrift` do not exist on `dev` (they live only
on the unmerged branch `swarm/phase-697`), refused to write code against a failed
precondition, and exited 0. Four defects followed from one conflation:

1. `Plans.tsx:881-887` renders a green success chip for `run_state='done'` regardless of
   whether a single acceptance criterion was ticked, and offers no retry.
2. `phaserun.depSatisfied` (`internal/phaserun/service.go:369`) accepts
   `run_state == "done"` as a satisfied dependency — which is why phases 4, 5 and 6 were
   allowed to start on top of a 0/7 phase 3, burning four runs.
3. `Plans.tsx:95-105` (`computeResolvedSeqs`) repeats defect 2 client-side: a phase with
   `runState === 'done'` counts as resolved, so its dependents read as runnable in the UI
   even at 0/7.
4. `Remove(..., keepBranch=true)` leaves `swarm/phase-<id>` behind, so retry dies with
   `worktree acquire: worktree: task branch is busy in another worktree: branch swarm/phase-714 already exists`
   even when that branch holds zero commits.

## Key architecture decisions

| Decision | Rationale | Anchors |
|---|---|---|
| `runOutcome` is **derived**, not a new persisted state | `run_state` already correctly describes the process; adding a fourth persisted state would create two sources of truth to keep in sync. Derivation is a pure function of `(run_state, total, before, after)`. | `internal/api/epics.go:68-72` |
| The derivation lives in `phasediag`, and `api/epics.go` calls it | One implementation feeds both the phase DTO and the diagnosis payload — no drift between the chip and the modal. | new `internal/phasediag/outcome.go` |
| `run_checkboxes_before` is required, not optional | Without a pre-run snapshot, "the executor ticked nothing" is indistinguishable from "the phase was already partially ticked". `NULL` on historical rows reads as `0`, which is correct for 714–717. | migration `0041` |
| Diagnosis is computed on demand, never cached | Git state changes outside the daemon (the user merges a branch in a terminal); a cached blocker would be stale exactly when it matters. | new `internal/phasediag/phasediag.go` |
| Git access goes through the existing `worktree.Git` seam | Unit tests run against a scripted stub with no process spawned — the idiom `worktree` and `improve` already use. | `internal/worktree/git.go:28` |
| The base branch is resolved identically to acquisition | `symbolic-ref --short HEAD` on the repo root, the same call `worktree.Manager.resolveStartPoint` makes, so diagnosis and acquisition never disagree about "base". | `internal/worktree/worktree.go:166-184` |
| An unmerged dependency branch **warns**, never blocks | Ancestry checks are false-negative under squash-merge, and a hard block would be unfixable from the UI in that case. | `design.md` §5 |
| A leftover run branch is auto-deleted only when empty | 0 commits ahead of base means there is nothing to lose. A branch with commits is never touched without an explicit user action. | `design.md` §6 |

## Base of this work

`feat/phase-run-diagnostics` is cut from `dev` at **`cd4b3e8`** — the plan-level-runs
feature (`internal/planrun`, migration `0040_plan_runs.sql`, and a substantial `Plans.tsx`
rewrite), which was sitting uncommitted in the working tree when this plan was written
and was committed before execution started. Three consequences the plan already absorbs:

- Our migration is **`0041`**, not `0040` — that number is taken.
- Every `Plans.tsx` line anchor in phase 5 refers to the post-`cd4b3e8` file. Verify
  anchors by grepping for the symbol, never by line number alone.
- Plan-level runs and per-phase runs coexist: per-phase Run/Retry controls stand down
  while `epic.planRun?.runState === 'running'`.

## Integration rule (do not skip — this is what went wrong last time)

All five phases land on **one branch**, `feat/phase-run-diagnostics`, cut from `dev`.

- Each phase commits to that branch. **No phase creates its own sibling branch.**
- If a phase is executed through the Plans page's `Run phase` (which cuts
  `swarm/phase-<id>` from the repo's current branch), then before starting phase N+1 you
  **must** merge phase N's branch into `dev` (or into `feat/phase-run-diagnostics`, and
  that into `dev`). A phase whose dependency lives on an unmerged sibling branch cannot
  compile and will produce exactly the no-op run this plan exists to diagnose.
- Every phase doc below opens with a **Precondition** section naming the exact symbols
  that must exist in the working tree. Verify it before writing code; if it fails, stop
  and report which branch holds the missing work.

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|---|---|---|
| 1 | Outcome schema: migration 0041, run snapshots, dependency-gate fix | `phase-1-run-outcome-schema.md` | — |
| 2 | Branch reclaim: `ReclaimEmptyBranch`, `ErrBranchDirty`, retry unblocked | `phase-2-branch-reclaim.md` | #1 |
| 3 | `internal/phasediag`: outcome derivation + deterministic blockers | `phase-3-phasediag.md` | #1 |
| 4 | API: diagnosis endpoint, DTO fields, 409 `branchDirty`, branch deletion | `phase-4-api-diagnosis.md` | #2, #3 |
| 5 | Web: outcome chips, `RunOutcomeModal`, retry in list and rail | `phase-5-web-outcome-ui.md` | #4 |
| 6 | `planrun` parity: retry + teardown ordering for plan-level runs | `phase-6-planrun-parity.md` | #2 |
| 7 | API hardening: 409 `code` discriminator, unmapped sentinels, honest `deleted` | `phase-7-api-hardening.md` | #4, #5 |
| 8 | Orphaned run branches: surface work stranded under a previous id generation | `phase-8-orphan-branches.md` | #3, #5 |

**Critical path:** 1 → 2 → 4 → 5. Phase 3 runs in parallel with phase 2 (both depend only
on 1, and they touch disjoint files: 2 is `internal/worktree` + `internal/phaserun`,
3 is the new `internal/phasediag`). Phase 6 was added mid-execution, after phase 2's review
found that `internal/planrun` — modeled on `phaserun` — carries both of the defects phase 2
fixed. It depends only on #2 and is disjoint from #4 and #5, so it runs alongside them, but
it must land before phase 5's `Retry run` ships: otherwise retry works on per-phase runs and
silently dead-ends on plan-level ones, with nothing in the UI distinguishing the two.

## Cross-cutting risks

| Risk | Mitigation |
|---|---|
| Squash-merged dependency branch reports commits ahead → false `dep-unmerged` blocker | The blocker is advisory only; it never blocks a run. Its `Summary` says "not merged into `<base>`", which is literally true of the ancestry check. |
| `swarmery-ci.yml` gates Go coverage at 70% | Every phase ships its tests in the same commit as the code. `internal/phasediag` is a new package with no `cmd/` exemption — it must carry real coverage from the start. |
| `Plans.tsx` is already ~1000 lines | The modal lands as its own file, `web/src/components/RunOutcomeModal.tsx`, following the existing `ImproveModal` / `AttachModal` convention. Phase 5 does not grow `Plans.tsx` beyond the chip/handler changes. |
| Migration applied on a live DB with in-flight runs | `0041` only adds two nullable columns; no backfill, no rewrite. `HealStale` already fails orphaned `running` rows on startup. |
| A worktree still has the leftover branch checked out | `ReclaimEmptyBranch` runs after `worktree prune` and refuses (returns an error) rather than force-deleting a checked-out branch. |

## Definition of Done

Verified on the live database, with no manual git surgery:

- [x] Phase 3 of `plugin-drift-visibility` renders `ran · no progress`, not green `Run done`. *(verified live, phase 5)*
- [x] Its modal states that `swarm/phase-714` will be cleaned up on retry, and shows `0 of 7 criteria ticked · baseline not measured` rather than a fabricated zero. *(verified live, phase 5)*
- [ ] Its modal names `swarm/phase-697` as stranded dependency work. **Restated after phase 5's live check.** The original wording — "names it as a ticked-but-unmerged *dependency*" — is not achievable and was based on a wrong assumption. Phase 3's deps are rows 712/713, which have no branches; the work sits on `swarm/phase-697`, minted when those phases were rows 690/691/697, before the rescan re-created them with new ids. `dep-unmerged` correctly stays silent because it correlates `swarm/phase-<depID>`, and no such branch exists. Detecting branches whose id matches no row at all is a different rule — phase 8.
- [ ] `Retry run` on that phase deletes the empty `swarm/phase-714` and starts a run.
- [ ] Running phase 4 while phase 3 is 0/7 is refused with `unmetDeps: [3]`.
- [ ] `cd tools/swarmery && make test` is green.
- [ ] `cd tools/swarmery/web && npm run build` is green (includes `tsc --noEmit`).
