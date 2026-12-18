# Phase-run outcome & diagnostics — plan summary

**Status:** all 8 phases landed. 107 of 108 acceptance criteria ticked; the one
remaining is a `[MANUAL]` live-browser check, DEFERRED (see below).

**Branch:** `swarm/plan-71` in the worktree
`/Users/dev/.swarmery/worktrees/-Volumes-Work-swarmery/plan-71`,
cut from `dev` at `9c7694c`. **Not pushed, no PR, not merged** — this was a headless
run with no human in session, so every ASK-gated operation was left to the operator.

## What shipped in this session

Phases 1–6 were already landed and merged into `dev` before this session (the plan's
own 409-`code` work, `9c87ea4`, is in the base commit). This session closed phases 7
and 8.

| Commit | What |
|---|---|
| `22518da` | Phase 7 — web client switched to the 409 `code` discriminator; `attachPhaseDiag` given a real end-to-end test; the three shipped-without-a-test worktree guards covered |
| `cf1d638` | Phase 8 — orphaned run branches surfaced (`KindOrphanBranch`), the `own-worktree` / `branch-dirty` split, the orphan-cleanup sibling route, web wiring; plus both phase-7 review findings |
| `51276cc` | Hardening — the orphan route's live-phase-row guard binds its id as `int64` rather than relying on SQLite's implicit affinity |
| `6e1447d` | Test — the orphan route's unattached-daemon 503 |

## The defect chain this closes

The plan existed because four phases of `plugin-drift-visibility` showed a green
`Run done` chip at 0/7 criteria. Phase 8 finished the last link: the dependency work
sat on `swarm/phase-697`, minted when those phases were rows 690/691/697, before a
plan rescan re-created them with new ids. `dep-unmerged` correctly stayed silent —
it correlates `swarm/phase-<depID>`, and no such branch exists — so the
deterministic diagnosis said nothing while the executor's prose named the branch.
That is the exact inversion `phasediag` was built to remove, and an orphan detector
now catches it.

Two design points worth carrying forward:

- **Orphan scoping is global, not per-epic.** Phase ids are global, so checking
  `SELECT 1 FROM epic_phases WHERE id = ?` against the whole table is what keeps one
  plan from reporting (and offering to delete) another plan's live run branch.
- **`branch-dirty` no longer over-claims.** Commit `8b9fa7b` had made "branch holds
  commits" ambiguous: a crash leftover at the run's *own* worktree retries fine and
  cannot be deleted. It now gets its own non-alarming kind with no delete action,
  and `branch-dirty` is reserved for a leftover that genuinely blocks a retry.

## Verification (on `6e1447d`)

- `go vet ./...` — clean
- `make test` — exit 0, zero `FAIL`
- `go test ./internal/phasediag/ -cover` — **94.8%** (CI floor is 70%)
- `cd web && npm run build` — clean, includes `tsc --noEmit`
- `make build` — binary produced

## Independent review

The whole-branch diff was reviewed by a fresh reviewer against both phase docs:
**APPROVED (spec) / APPROVED (quality)** — phase 7 13/13, phase 8 12/12, zero
CRITICAL and zero IMPORTANT findings. One documentation-only MINOR: phase 8's
Design §2 prose calls `orphanBranches` "scoped to the epic", contradicting that
same doc's later Scoping caveat and acceptance criterion 4. The **code** is global,
which is the correct reading — the doc contradicts itself, and no code change is
warranted.

The reviewer's scaling note, for the record: a diagnosis issues one
`SELECT 1 FROM epic_phases WHERE id = ?` per `swarm/phase-*` branch found. Harmless
at current scale; a repo with hundreds of stale run branches would notice.

## Open items for the operator

1. **Nothing is pushed or merged.** `swarm/plan-71` is four commits ahead of
   `dev@9c7694c`. Review and integrate as you see fit.
2. **One DEFERRED criterion** — phase 5's criterion 13: the live Plans-page check
   (phase 3 of `plugin-drift-visibility` renders `ran · no progress`; the modal names
   `swarm/phase-697`). It needs a running daemon and a browser, neither available in
   a headless session. The plan's own Definition of Done has the same item, restated
   mid-execution once phase 5's live check proved the original wording unachievable.
   Phase 8 is what makes the restated version true; **it has not been observed live.**
3. **Restart the daemon after installing.** `AttachPhaseDiag` gained a second
   argument (the ownership seam) and `Diagnose` a third — a stale binary will not
   emit `own-worktree` or `orphan-branch` at all.

## Execution note — a real finding about the runner

Every executor subagent dispatched in this session was force-isolated by the harness
into a worktree based on **`main` (`86e3e9a`)**, which does not contain the plan's own
landed work (`internal/api/runconflict.go` is absent there). A diff cut against that
base would have been unsound to reconcile, and writes to controller-prepared paths
were blocked. Phases 7 and 8 were therefore implemented **inline by the controller**,
with subagents used only for read-only audit and review — which is where they worked
well: the phase-7 review caught two genuine gaps the controller had missed and
mis-ticked (a leftover field-presence sniff in `Plans.tsx`, and sentinels with no
status-code test), both since fixed.

This is worth fixing in the runner: an executor that cannot see its own plan's
dependencies reproduces precisely the no-op run this plan was written to diagnose.

## Operator warning — two controllers ran this one plan

A second headless session executed this same plan concurrently in worktree
`plan-72` (that branch moved to `a176997` mid-run), and content this controller did
not write appeared repeatedly inside **its** worktree, `plan-71`:

- a duplicate `deleteOrphanRunBranch` handler beside the controller's own;
- a **second `DELETE …/orphan-branch` mux registration** — `http.ServeMux` panics on
  conflicting patterns, so this would have crashed the daemon at startup;
- a duplicate orphan test block, causing build-breaking redeclarations;
- two constants for one concept (`codeBranchLivePhase` / `codeBranchNotOrphan`).

Each was reduced to a single implementation and re-verified. Phase 8 was then
committed by the other writer moments before this controller's own commit, so the
tree went clean underneath it; `cf1d638` was inspected afterwards (14 files, +1148,
every phase-8 symbol present) and `HEAD` re-verified green.

Nothing appears to have been lost, and the final review's concurrency sweep came
back clean on every item — but that outcome was luck, not design. **Do not run two
controllers against one plan directory.** The duplicate mux registration in
particular is a defect that a green `make test` would not have caught, because the
panic happens in daemon startup rather than in any test.
