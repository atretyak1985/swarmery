# Plan-run recovery & honest phase status

**Started:** 2026-07-29 · **Status:** archived

**Task id:** `2026-07-29-plan-run-recovery-and-phase-status`
**Repo:** `/Volumes/Work/swarmery` (module `tools/swarmery`, `github.com/atretyak1985/swarmery/tools/swarmery`)
**Status:** ready
**Owner:** atretyak

## Objective

Make the Plans page tell the truth about headless runs. Today a user who runs a plan
or a phase from `http://localhost:7777/p/<project>/plans` can hit four separate
failures that all present as "nothing happened, and I cannot tell why":

1. A re-index of the plan silently **destroys the run state of a live run** — the
   card falls back to `idle` / `Run phase` while the headless process is still going,
   and the process becomes unreachable (no Cancel, no session link).
2. `Acquire` reports a branch that merely **exists** as "busy in another worktree",
   which sends the operator hunting for a worktree that is not there.
3. `BranchDirtyError` — the honest, actionable refusal — has **no API mapping and no
   UI**, so it surfaces as a raw 500 string.
4. The phase card mixes **document state** and **process state** in one row
   (`in progress` + `no activity` + `Run done` at 11/12), so none of the three chips
   can be trusted on its own.

Plus one adjacent gap the same investigation surfaced: sessions spawned by a plan are
not grouped by that plan, even though the grouping key is already stored.

### Evidence this plan is built on (observed 2026-07-29)

- Daemon log `~/.swarmery/logs/swarmery.err.log`:
  `phaserun: start phase=1280 task=72 …` → `phaserun: phase=1280 … completed in 1m21.8s`.
- `epic_phases` rows for `workspace_task_id=72` are now `1290..1295`, all
  `run_state='idle'` with every `run_*` column NULL. `max(id)` over the whole table is
  `1295`. The rows `1279`/`1280` that the runs stamped no longer exist.
- `swarm/plan-72` carries 2 unmerged commits (`2966d23`, `fcd5ae3`); no worktree holds
  it; `Run plan` failed with
  `worktree acquire: worktree: task branch is busy in another worktree: branch swarm/plan-72 already exists`.

## Key architecture decisions

### D1 — Phase identity survives a doc rename; the run branch stops deriving from row id

`internal/wsingest/epics.go:469 applyEpics` upserts on `UNIQUE(workspace_task_id, doc_path)`
and then prunes by exclusion (`epics.go:543`). The file's own comment (`epics.go:456-466`)
already names the hazard and accepts it, on the assumption that a rename is *"a rare,
human, out-of-band edit"*. That assumption does not hold: plan regeneration renames the
whole doc set machine-side, mid-run.

Decision: **carry state across the rename instead of widening the identity key.** Matching
on `seq` or `name` as identity was rejected in the original design for a good reason (the
plan doc legitimately rewrites both) — that reasoning still stands for *identity*, but not
for a *one-shot carry-over* performed inside the same transaction where we can see both
the old and the new set.

Second half of the same defect: `phaserun/service.go:225` derives the run branch as
`"swarm/phase-" + phaseID`. A new row id therefore orphans the branch the run committed
to. Decision: stamp the branch explicitly in a new `epic_phases.run_branch` column
(migration `0043`; latest applied version is `42`) and read it back on teardown/cancel
instead of re-deriving it.

### D2 — "branch exists" and "branch is checked out elsewhere" are different errors

`internal/worktree/worktree.go:156-158` returns `ErrBranchBusy` for a genuine conflict
(another worktree holds the branch). `worktree.go:183-189` reuses the *same* sentinel when
`git worktree add -b` collides with a branch that exists but is checked out nowhere. Those
have different remedies, so they get different sentinels.

### D3 — The refusal to destroy work must reach the operator as an affordance, not a 500

`planrun.BranchDirtyError` (`internal/planrun/service.go:62-79`) and its phaserun twin
(`internal/phaserun/service.go:53-69`) already carry `Branch`, `CommitsAhead`, `Base`.
`internal/api/planrun.go:86-104` maps eight sentinels and does **not** map
`planrun.ErrBranchDirty`, so it falls to `writeErr(w, err)`. Decision: map it to a 409
with a structured body and give the UI a modal with the two real choices (merge it, or
discard it), reusing the existing branch-delete endpoint.

### D4 — Document state and process state are separate columns on the card

`web/src/pages/Plans.tsx:78-91 phaseStatus` never reads `p.runState`; the `Running` block
(`Plans.tsx:932`) is rendered independently. Decision: keep them separate but make each
one say what it measures, and let a live run win the status chip.

### D5 — Sessions group by `sessions.git_branch`, no schema change

`sessions.git_branch` already holds `swarm/plan-<workspaceTaskId>` and
`swarm/phase-<epicPhaseId>` for every headless run (verified: `a44395f7 swarm/plan-72`,
`cf3e521c swarm/phase-1280`). That is the grouping key; no new column, no new ingest path.

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Preserve run state across plan re-index | `phase-1-preserve-run-state.md` | — |
| 2 | Distinguish "branch exists" from "branch busy" | `phase-2-honest-worktree-errors.md` | — |
| 3 | Surface a dirty run branch as an actionable 409 | `phase-3-branch-dirty-affordance.md` | 2 |
| 4 | Phase card separates process state from doc state | `phase-4-phase-card-truth.md` | 1 |
| 5 | Group sessions by the plan that spawned them | `phase-5-group-sessions-by-plan.md` | — |

**Critical path:** 1 → 4. Phases 2 → 3 form an independent chain; phase 5 is fully
independent and can run at any time. Phases 1, 2 and 5 may start in parallel.

## Prerequisite (not a phase)

The daemon binary in use predates the reclaim fix `0b4e8c5` (2026-07-28):

```
PID 75136  /Users/dev/.swarmery/bin/swarmery serve   (built 2026-07-29 12:55)
strings: "task branch is busy in another worktree" PRESENT
         "reclaim run branch"                      ABSENT
```

Before any phase of this plan is verified against a live daemon, run
`cd /Volumes/Work/swarmery/tools/swarmery && make install`. Also move the repo checkout
off a `swarm/*` branch (`git checkout dev`) — a repo sitting on `swarm/phase-1130` both
blocks `Acquire` for that phase and skews `reclaimBase` (`worktree.go:331-345`).

## Cross-cutting risks

| Risk | Mitigation |
|---|---|
| Phase 1 touches the ingest transaction that every plan rescan runs; a bug there corrupts every epic, not one. | Carry-over is additive (UPDATE of `run_*`/`activated_*` on an already-inserted row) and runs inside the existing `tx`. Ship with table-driven tests covering rename-mid-run, phase removed, phase added, and count changed. |
| `run_branch` (D1) introduces a second source of truth alongside the derived name. | Migration backfills `'swarm/phase-' || id` for existing rows, so old and new agree on day one; the derived form is deleted from `phaserun` in the same phase, never left as a fallback. |
| Changing `ErrBranchBusy` semantics (Phase 2) can silently alter `dispatch`'s admission behaviour. | `dispatch/service.go:455` only formats the message; assert its behaviour is unchanged with a test before touching the sentinel. |
| Go coverage gate: `swarmery-ci.yml` enforces a 70% floor excluding `cmd/swarmery`, `web`, `internal/docsfs`. | Every backend phase ships its tests in the same commit. |
| UI phases must keep `tsc --noEmit` green (part of `npm run build`). | Each UI phase runs `cd web && npm run build` as a verification step. |

## Definition of Done

- [ ] A plan re-index that renames every phase doc, executed while a phase run is in
      flight, leaves `run_state`, `run_session_uuid`, `run_started_at` and `run_branch`
      intact and the Cancel affordance reachable.
- [ ] `Acquire` against an existing-but-unchecked-out branch returns a sentinel whose
      message does not claim another worktree holds it.
- [ ] `POST /api/epics/{taskId}/run` on a plan whose branch carries commits answers 409
      with `branch` / `commitsAhead` / `base`, and the Plans page renders a modal
      offering merge or discard.
- [ ] A phase that is running never renders as `blocked` or `pending`.
- [ ] The Sessions page groups sessions under the plan that spawned them.
- [ ] `cd tools/swarmery && make test` passes; `cd tools/swarmery/web && npm run build`
      passes; marketplace CI gates (`bash scripts/scan-flavor.sh` → `✓ clean`) unaffected.
