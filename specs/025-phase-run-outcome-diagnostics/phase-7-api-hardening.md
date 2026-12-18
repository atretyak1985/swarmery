# Phase 7 — API hardening: 409 discriminator, unmapped sentinels, honest `deleted`

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` |
| **Branch** | `feat/phase-run-diagnostics` |
| **Depends on** | Phase 4, Phase 5, and the phase-2 hardening commit (`ErrRefusedBranch`) |
| **Estimate** | ~1.5 h |

## Precondition

```bash
cd /Volumes/Work/swarmery/tools/swarmery
grep -n 'ErrBranchIsHead\|ErrRefusedBranch' internal/worktree/worktree.go
grep -n 'deletePhaseRunBranch' internal/api/phaserun.go
grep -n 'runOutcome' web/src/api/types.ts
```

All must hit — this phase touches Go and TypeScript together, and needs both sides landed.

## Why

Phase 4's review approved the phase but left five minor findings. Four are one-liners; the
fifth is a contract decision that gets more expensive the longer the client hardens against
the current shape. They are grouped here rather than scattered because two of them concern
sentinels that the phase-2 hardening commit introduced **after** phase 4 was written, so
neither phase could have mapped them.

## Design

### 1. A `code` discriminator on every 409

`POST /api/epics/{taskId}/phases/{phaseId}/run` currently answers 409 with three different
body shapes — `{error}`, `{error, unmetDeps}`, `{error, branch, commitsAhead}` — and the
client must sniff on field presence to tell them apart. That works and is stable, but it
makes every new 409 case a silent client-compat problem.

Add a stable `code` to all of them, and keep the existing fields so nothing breaks:

| Case | `code` |
|---|---|
| a run is already active | `already-running` |
| unmet dependencies | `deps-unmet` |
| run branch holds commits | `branch-dirty` |
| run branch checked out elsewhere | `branch-checked-out` |
| branch is the repo's HEAD | `branch-is-head` |
| refused: not a `swarm/` branch | `branch-refused` |
| phase doc unreadable | `doc-unreadable` |
| project has no path | `no-project-path` |

Same treatment on `DELETE …/branch`. Then switch the web client from field-sniffing to
`code`, keeping the `branch` field for display.

### 2. Map the sentinels that still fall through to 500

`worktree.ErrBranchIsHead` and `worktree.ErrRefusedBranch` (added by the phase-2 hardening
commit) can escape both `Start` and `DeleteRunBranch` through the generic `case err != nil`
arm. `ErrBranchIsHead` is the plausible one on DELETE: a user whose repo has
`swarm/phase-N` checked out as HEAD gets an opaque 500 sitting right beside the
`ErrBranchCheckedOut` case that *is* handled. Add 409 arms for both, in both switches,
**above** the generic arm.

### 3. `deleted:true` must mean something was deleted

`deletePhaseRunBranch` returns `{deleted:true, branch}` whenever `DeleteRunBranch` returns
nil — but `worktree.DeleteBranch` deliberately returns nil for a missing branch
("deleting is idempotent"). So the UI reports "deleted swarm/phase-N" for a no-op, and
clears its dirty-branch banner on nothing.

Change `phaserun.DeleteRunBranch` to `(branch string, existed bool, err error)` and echo
`existed` as `deleted`. The modal then distinguishes "deleted" from "already gone".

### 4. Attach-var reset idiom for `phasediagGit`

`AttachPhaseDiag` is a bare package-var setter with no test helper resetting it, unlike
`AttachPhaseRun`, which `attachPhaseRunWt` resets via `t.Cleanup`. No contamination today
(no test wires a git stub), but the first test that does will leak into every later test in
the package. Add an `attachPhaseDiag(t, g)` helper following the existing idiom, and use it
for at least one test that exercises a branch-derived blocker end-to-end through HTTP —
which is currently untested at the API layer.

### 5. Close the last unguarded `branch -D`

Phase 2's review added `ErrRefusedBranch` on the thesis that the namespace class should be
closed *at the boundary* rather than by trusting every caller to build the name correctly.
That thesis is applied to two of the three doors. `worktree.Manager.Remove` still issues
`git branch -D a.Branch` with no namespace check, no HEAD guard, no
`checkBranchReclaimable`. All three production callers pass `keepBranch=true` today, and
`a.Branch` normally comes from `Acquire` — but `Acquired` is an exported struct any caller
can construct.

At the top of the `!keepBranch` arm:

```go
	if taskIDForBranch(a.Branch) == "" {
		return fmt.Errorf("%w: %s", ErrRefusedBranch, a.Branch)
	}
```

### 6. Make the `swarm/plan-` reuse provably safe

`ownsWorktreePath` compares `filepath.Base(p)` against the whole task id, so a task id
containing `/` would silently fail both that check and the `Dir(Dir(p)) == root` check —
quietly re-breaking the C1 crash-leftover fix for that shape. `phaserun` (`phase-<id>`) and
`planrun` (`plan-<id>`) are both single-component, but `dispatch` passes `c.ExternalID`
straight through and nothing validates it.

Assert the precondition where the inverse is computed: `taskIDForBranch` returns `""` when
the remainder contains `/`. That turns "incidentally safe" into "provably safe" for the
`swarm/plan-` prefix phase 6 introduces.

### 7. Map the last sentinel that still 500s

Beyond `ErrBranchIsHead` and `ErrRefusedBranch` (item 2), `worktree.ErrBranchBusy` also
escapes `Start` through the generic arm. It is reachable: `ownsWorktreePath` deliberately
does not pin the project-slug component, so a leftover worktree under a *different* slug
but the same task leaf is treated as "own", reclaim returns `(0, nil)`, and `Acquire` then
rejects it with `ErrBranchBusy` — an opaque 500 where a pinned slug would have produced the
already-mapped 409. Project-slug churn is a real event in this codebase (the attribution
canonicalization that collapsed 15 project rows to 9). Map it to 409 `branch-busy`.

While there, add the test case that guards the accepted behaviour: same `Root`, same task
leaf, **different slug** → reclaim returns `(0, nil)` and `Acquire` fails loudly. The
existing tests cover a path outside `Root` and a different leaf, but not this one — the
very case the comment on `ownsWorktreePath` is defending.

### 8. Wire `phaserun.Service.Git`, or `Base` is dead weight

`phaserun.Service.Git` is an optional seam added so `BranchDirtyError.Base` can name the
branch the commit count was measured against. `cmd/swarmery/main.go` builds the service via
`NewService`, which does not set it — so **in the running daemon `Base` is always `""`**,
and the 409 cannot qualify its count. Phase 6 already wired `planrunSvc.Git = wtMgr.Git`;
do the same for `phaserun`, and only then add `base` to the 409 body (item 1's `code` work
is the natural place).

### 9. `planrun` needs the same API surface as `phaserun`

Phase 6 gave `internal/planrun` the service-side parity — `ErrBranchDirty`,
`*BranchDirtyError{Branch, CommitsAhead, Base}`, `DeleteRunBranch(taskID) (string, bool, error)`.
None of it is referenced by `internal/api/planrun.go`, so a dirty plan branch still surfaces
as a **500** and there is no delete endpoint. Mirror what `internal/api/phaserun.go` does:
the 409 arms (with the same `code` values) and a `DELETE /api/epics/{taskId}/run/branch`.

Without this, the UI's `Retry run` is honest for per-phase runs and opaque for plan-level
ones — the asymmetry phase 6 existed to remove, reintroduced one layer up.

### 10. Collapse `planrun`'s existence probe

Phase 6 could not widen `dispatch.WorktreeManager` (it was scoped read-only on
`internal/worktree`), so `DeleteRunBranch`'s `existed` is probed with its own
`rev-parse --verify --quiet` just before calling `DeleteBranch`. Item 3 changes
`worktree.DeleteBranch` to report existence anyway — once it does, delete the duplicate
probe in `planrun` and take the value from the call.

### 11. Test-global hygiene

`TestDeletePhaseRunBranch_NotAttached_503` mutates the `phaserunSvc` package var with no
cleanup. Safe today because it mirrors the pre-existing 503 test and every other test
attaches what it needs, but it is order-dependent and would break under `t.Parallel()`.
Add a `detachPhaseRun(t)` helper that saves and restores.

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery
Branch: feat/phase-run-diagnostics (already checked out — do not create or switch)
Working dirs: /Volumes/Work/swarmery/tools/swarmery (Go), .../tools/swarmery/web (TS)

Read first:
  1. internal/api/phaserun.go        (both error switches, the attach idiom)
  2. internal/phaserun/service.go    (DeleteRunBranch)
  3. internal/worktree/worktree.go   (the full sentinel set)
  4. internal/api/phasediag_test.go  (the 409 tests you are extending)
  5. web/src/api.ts                  (the client's 409 handling)

Context: phase 4's review approved the API but left five findings. Two concern sentinels
introduced after phase 4 was written, so no earlier phase could have mapped them. The
409 discriminator is the one that matters most — three different body shapes currently
arrive as 409 on the same endpoint and the client sniffs field presence to tell them
apart.

Tasks, TDD:

1. Add a stable "code" field to every 409 body on POST .../run and DELETE .../branch,
   keeping all existing fields. Codes: already-running, deps-unmet, branch-dirty,
   branch-checked-out, branch-is-head, branch-refused, doc-unreadable, no-project-path.
   Define them as Go constants, not inline string literals.

2. Add 409 arms for worktree.ErrBranchIsHead and worktree.ErrRefusedBranch to BOTH
   switches, above the generic `case err != nil` arm (an arm below it is dead code —
   assert the status code in the tests, not just the body).

3. Change phaserun.DeleteRunBranch to (branch string, existed bool, err error); have
   worktree.DeleteBranch report whether the branch existed. Echo it as the `deleted`
   field so `deleted:true` means something was actually deleted.

4. Add an attachPhaseDiag(t, g) test helper with t.Cleanup reset, mirroring
   attachPhaseRunWt, and use it for a new test that exercises a branch-derived blocker
   (dep-unmerged or branch-dirty) end-to-end through GET .../diagnosis — that path has
   no API-level coverage today.

5. Add detachPhaseRun(t) that saves and restores the package var, and use it in the
   503 tests instead of a bare AttachPhaseRun(nil).

6. web/src/api.ts + the RunOutcomeModal: branch on `code` instead of on the presence of
   `branch`. Keep reading `branch`/`commitsAhead` for display. Add the code union to
   web/src/api/types.ts.

Verification:
  go vet ./... && make test
  cd web && npm run build
  cd .. && make build && echo BUILD_OK

Report back: the code constants, the two new 409 arms with their tests' asserted status
codes, the DeleteRunBranch signature change and its callers, the new end-to-end blocker
test, the client diff, full make test output, commit SHA, status.
```

## Acceptance criteria

- [x] Every 409 body on `POST …/run` and `DELETE …/branch` carries a `code`, defined as Go constants rather than inline literals, with all pre-existing fields retained.
- [x] `worktree.ErrBranchIsHead` and `worktree.ErrRefusedBranch` map to 409 in **both** switches, above the generic arm; tests assert the status code.
- [x] `phaserun.DeleteRunBranch` returns `(branch, existed, err)` and the endpoint's `deleted` reflects `existed`; a delete of a missing branch reports `deleted:false` (test).
- [x] `attachPhaseDiag(t, g)` exists with a `t.Cleanup` reset and is used by a new test that exercises a branch-derived blocker end-to-end through `GET …/diagnosis`.
- [x] `detachPhaseRun(t)` saves and restores `phaserunSvc`, and the 503 tests use it.
- [x] The web client branches on `code`, not on field presence; the code union is declared in `web/src/api/types.ts`.
- [x] `worktree.Manager.Remove`'s `!keepBranch` arm refuses a branch outside the `swarm/` namespace (test).
- [x] `taskIDForBranch` returns `""` when the remainder contains `/`, making the `swarm/plan-` reuse provably safe rather than incidentally safe (test).
- [x] `worktree.ErrBranchBusy` maps to 409 `branch-busy`; a same-`Root`, same-leaf, **different-slug** leftover is covered by a test documenting the accepted `(0, nil)` → `ErrBranchBusy` outcome.
- [x] `cmd/swarmery/main.go` sets `phaserunSvc.Git = wtMgr.Git`, and the 409 body carries the measured `base` (non-empty in a real repo — assert it, do not accept `""`).
- [x] `internal/api/planrun.go` maps `planrun.ErrBranchDirty` and the worktree sentinels to the same 409 `code`s, and exposes a plan-level branch-delete endpoint (tests).
- [x] `planrun.DeleteRunBranch`'s duplicate `rev-parse` probe is removed once `worktree.DeleteBranch` reports existence.
- [x] `make test` green, `npm run build` clean, `make build` produces a binary.
