# Phase 8 — Orphaned run branches: surface work stranded under a previous id generation

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` |
| **Branch** | `feat/phase-run-diagnostics` |
| **Depends on** | Phase 3, Phase 5 |
| **Estimate** | ~2 h |

## Precondition

```bash
cd /Volumes/Work/swarmery/tools/swarmery
grep -n 'KindDepUnmerged' internal/phasediag/phasediag.go
grep -n 'PhaseBlocker' web/src/api/types.ts
```

Both must hit.

## Why

Phase 5's live verification found the plan's own Definition of Done unachievable, for a
real reason worth fixing.

Phase 3 of plan `plugin-drift-visibility` depends on seqs `[1, 2]`, which are rows **712**
and **713**. Both are fully ticked (6/6 and 8/8), so `dep-incomplete` correctly stays
silent. `dep-unmerged` then looks for `swarm/phase-712` / `swarm/phase-713` — and neither
exists. The dependency work actually lives on **`swarm/phase-697`**, a branch minted when
those same phases were rows 690/691/697, before a plan rescan deleted and re-inserted them
with new ids.

Live state confirms it:

| | |
|---|---|
| epic rows | 712, 713, 714, 715, 716, 717 |
| `swarm/phase-*` branches | 580, 690, 691, **697**, 714, 715, 716, 717 |

`580`, `690`, `691` and `697` correspond to **no row at all**; rows 712 and 713 have no
branch. So the deterministic verdict for phase 3 is empty, and `swarm/phase-697` appears in
the modal only inside the executor's own prose — exactly the evidence the deterministic
diagnosis was built to replace.

This is residue of the defect fixed in phase 1's Part 2: `wsingest.applyEpics` used to
delete and re-insert every phase row on any plan-content change, minting new ids. With the
upsert in place ids are stable and `swarm/phase-<depID>` correlates correctly **from now
on** — but every branch stranded before that fix is invisible forever, and an orphaned
branch holding commits is precisely the "where did my work go" case this plan exists to
answer. An orphan detector would have surfaced the whole incident on day one.

## Design

### 1. A sixth blocker kind

**Modify:** `tools/swarmery/internal/phasediag/phasediag.go`

```go
	// KindOrphanBranch: a swarm/phase-<id> branch whose id matches no phase row in
	// this epic — work stranded under a previous id generation (rows used to be
	// deleted and re-inserted on every plan rescan, minting new ids; see migration
	// 0041/0042 and the applyEpics upsert). Only reported when the branch holds
	// commits: an empty orphan is litter, not lost work.
	KindOrphanBranch = "orphan-branch"
```

Emitted **last** in the fixed order, after `no-criteria`. It is a plan-level fact rather
than a property of the phase being diagnosed, so it must not crowd out the phase's own
blockers.

| Field | Content |
|---|---|
| `Summary` | `swarm/phase-697 holds 2 commits but matches no phase in this plan — work stranded before the ids were stabilised` |
| `Detail` | `swarm/phase-697 → 2 commits ahead, measured against the currently checked-out branch <base>; merge or delete it` |

### 2. Detection

A new unexported helper beside `branchAhead`:

```go
// orphanBranches lists swarm/phase-<id> branches whose id matches NO epic_phases row
// at all AND that hold commits ahead of base. Empty orphans are omitted —
// they are litter the next run reclaims automatically, not lost work.
//
// The id must be absent from epic_phases ENTIRELY, not merely from this epic: ids
// are global, so an epic-scoped check would make every plan report every other
// plan's LIVE run branches. See the Scoping caveat below, which this restates.
func orphanBranches(db *sql.DB, git worktree.Git, repoRoot, base string, taskID int64) []Blocker
```

Steps: `git branch --list 'swarm/phase-*'` → parse ids → `SELECT id FROM epic_phases WHERE
workspace_task_id = ?` → set-difference → for each leftover, `branchAhead`; keep only
`ahead > 0`, capped at 5 blockers with a "+N more" line so a repo littered with old
branches cannot flood the modal.

Every branch-derived rule already in this package degrades to nothing when `base == ""`
(detached HEAD, nil git, pathless project); this one follows the same contract.

**Scoping caveat to respect:** ids are global across epics, so a `swarm/phase-<id>` branch
may legitimately belong to a *different* plan. Only report a branch whose id is absent from
`epic_phases` **entirely**, not merely absent from this epic — otherwise every plan reports
every other plan's branches. Use `SELECT 1 FROM epic_phases WHERE id = ?`.

### 3. Web

**Modify:** `web/src/api/types.ts` — add `'orphan-branch'` to `PhaseBlocker['kind']`.

`RunOutcomeModal` renders blockers generically (summary + monospace detail), so no
rendering change is required. Verify that, and add the kind to any place that switches on
`kind` — in particular the `Delete branch` action's visibility test, which currently keys
on `branch-dirty`. An orphan branch is a legitimate delete target too: extend the action to
appear for `branch-dirty` **or** `orphan-branch`, and have it delete the branch named in
the blocker rather than assuming `swarm/phase-<this phase's id>`.

That last point matters — the current `deletePhaseRunBranch(taskId, phaseId)` endpoint
derives the branch from the phase id and cannot delete an orphan whose id has no row. Either
extend the endpoint to accept an explicit branch (validated against the `swarm/` guard and
against being any live phase's branch), or add a sibling endpoint for orphan cleanup. Prefer
the sibling endpoint: it keeps the phase-scoped route incapable of naming an arbitrary
branch, which is the property phase 2's namespace guard was added to protect.

### 4. `branch-dirty`'s advice is now wrong for a state the C1 fix created — and it is live

`phasediag` emits `KindBranchDirty` — *"Branch swarm/phase-714 holds 3 commits — merge or
delete it before retrying"* — for **any** branch with commits ahead. Commit `8b9fa7b`
changed what that state means: a crash leftover checked out at the run's *own* worktree
path now **retries fine** (`Acquire` warm-reuses it) and **cannot be deleted**
(`DeleteBranch` keeps `reuseOwn=false`, so it returns `ErrBranchCheckedOut` → 409). So the
blocker tells the user to do the one thing that fails, about a situation that needs no
action.

`phasediag` never consults `git worktree list`, so it cannot currently tell the two apart.
The review that found this assumed no UI consumed `/diagnosis` yet — phase 5 has since
landed, so this text is in front of users now.

Split the case: when the branch is checked out at a worktree under the manager's `Root`
whose leaf matches the branch's task id, emit a distinct, non-alarming blocker —
`a previous run's worktree is still checked out on this branch; retrying continues it` —
and reserve `KindBranchDirty` for the genuinely blocking case, where the branch holds
commits and is *not* our own leftover. The distinction already exists in
`worktree.ownsWorktreePath`; the cheapest correct route is a small exported helper on
`worktree.Manager` rather than re-deriving path layout inside `phasediag`.

Add the kind to `PhaseBlocker['kind']` in `web/src/api/types.ts`. The modal renders blockers
generically, so no rendering change — but this kind must **not** show the `Delete branch`
action, since delete is exactly what 409s here.

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery
Branch: feat/phase-run-diagnostics (already checked out — do not create or switch)
Working dirs: /Volumes/Work/swarmery/tools/swarmery and .../tools/swarmery/web

Read first:
  1. internal/phasediag/phasediag.go   (the five existing Kind* rules, branchAhead,
                                        baseBranch, and the fixed blocker order)
  2. internal/phasediag/phasediag_test.go  (scripted worktree.Git stub idiom)
  3. internal/api/phaserun.go          (deletePhaseRunBranch — the phase-scoped route)
  4. internal/worktree/worktree.go     (DeleteBranch and the swarm/ namespace guard)
  5. web/src/components/RunOutcomeModal.tsx

Context: a phase's dependency work can sit on a swarm/phase-<id> branch whose id matches
no phase row, because rows used to be deleted and re-inserted on every plan rescan,
minting new ids. That is fixed going forward, but branches stranded beforehand are
invisible: in the live repo, swarm/phase-580/690/691/697 match no row, and 697 holds the
dependency work for a phase whose deps now read as rows 712/713. The deterministic
diagnosis therefore says nothing, while the executor's prose names the branch — the exact
inversion this package was built to remove.

Tasks, TDD:

1. Add KindOrphanBranch = "orphan-branch" to internal/phasediag, emitted LAST in the
   fixed blocker order, with the Summary/Detail wording in the plan doc.

2. Add orphanBranches(db, git, repoRoot, base, taskID): list `git branch --list
   'swarm/phase-*'`, parse ids, and report only branches whose id is absent from
   epic_phases ENTIRELY (SELECT 1 FROM epic_phases WHERE id = ?) — ids are global across
   epics, so scoping to one epic would make every plan report every other plan's
   branches. Keep only branches with commits ahead; cap at 5 with a "+N more" line.
   Degrade to nothing when base == "" (detached HEAD / nil git / pathless project), like
   every other branch-derived rule here.

3. Add a sibling HTTP endpoint for orphan cleanup that takes an explicit branch name,
   validated against the swarm/ namespace guard AND rejected if the branch belongs to any
   live phase row. Do NOT widen the existing phase-scoped delete route to accept a branch
   string — keeping that route incapable of naming an arbitrary branch is the property
   the namespace guard exists to protect.

4. web: add 'orphan-branch' to PhaseBlocker['kind']; make the modal's Delete branch action
   appear for branch-dirty OR orphan-branch, and delete the branch named in the blocker
   rather than assuming the current phase's branch.

Tests:
 - an orphan branch with commits produces exactly one orphan-branch blocker naming it,
   the count and the base
 - an orphan branch with ZERO commits produces none
 - a swarm/phase-<id> branch whose id IS a live phase row produces none, even when that
   row belongs to a different epic
 - more than five orphans yields five blockers plus a "+N more" line
 - detached HEAD yields none and no error
 - the cleanup endpoint refuses a non-swarm/ branch and refuses a live phase's branch
 - end-to-end: GET .../diagnosis on a phase in an epic with a stranded branch includes
   the blocker

Verification:
  go vet ./... && make test
  go test ./internal/phasediag/... -cover     # keep >= 70%
  cd web && npm run build
  cd .. && make build && echo BUILD_OK

Report back: the blocker wording as implemented, the scoping query you used and why, the
cleanup endpoint's guards, coverage, full make test output, commit SHA, status.
```

## Acceptance criteria

- [x] `KindOrphanBranch` exists and is emitted last in the fixed blocker order.
- [x] An orphan branch **with commits** produces exactly one blocker naming the branch, the commit count and the base (test).
- [x] An orphan branch with **zero** commits produces none (test).
- [x] A `swarm/phase-<id>` branch whose id is a live phase row produces none — **including when that row belongs to a different epic** (test).
- [x] More than five orphans yields five blockers plus a `+N more` line (test).
- [x] Detached HEAD / nil git / pathless project yields no orphan blockers and no error (test).
- [x] A cleanup endpoint accepts an explicit branch, refuses anything outside `swarm/`, and refuses a branch belonging to a live phase row (tests). The existing phase-scoped delete route still cannot name an arbitrary branch.
- [x] `web/src/api/types.ts` includes `'orphan-branch'`; the modal's `Delete branch` action appears for `branch-dirty` **or** `orphan-branch` and targets the branch named in the blocker.
- [x] End-to-end: `GET …/diagnosis` for a phase in an epic with a stranded branch includes the blocker (test).
- [x] A branch with commits that is checked out at the run's **own** worktree path yields the non-alarming "a previous run's worktree is still checked out; retrying continues it" blocker, **not** `branch-dirty`, and offers no `Delete branch` action (test) — delete returns 409 for that state.
- [x] `KindBranchDirty` is reserved for a branch with commits that is *not* our own leftover (test).
- [x] `go test ./internal/phasediag/... -cover` ≥ 70%; `make test` green; `npm run build` clean.
