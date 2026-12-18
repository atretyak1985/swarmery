# Phase 3 — Surface a dirty run branch as an actionable 409

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` (module `tools/swarmery` + `tools/swarmery/web`) |
| **Branch** | `feat/branch-dirty-affordance` |
| **Depends on** | Phase 2 |
| **Estimate** | 5–7 h |

## Objective

When a run cannot start because its deterministic branch carries unmerged commits, the
operator must be told which branch, how many commits, against which base — and be offered
the two real choices (merge it, or discard it) without leaving the Plans page.

## Background (verified 2026-07-29)

The refusal is already modelled well in Go. `internal/planrun/service.go:62-79` and its
twin `internal/phaserun/service.go:53-69`:

```go
type BranchDirtyError struct {
    Branch       string
    CommitsAhead int
    Base         string   // the branch CommitsAhead was measured against
}
func (e *BranchDirtyError) Is(target error) bool { return target == ErrBranchDirty }
```

**Scope correction (2026-07-29, after reading the code).** An earlier draft of this doc
claimed the structured fields "never leave Go". That is wrong, and the grep behind it was
wrong: it searched `ErrBranchDirty` / `branch_dirty` / `commits_ahead`, while the code
uses the *type* `BranchDirtyError` and camelCase `commitsAhead`. The **phase** level is
already done end to end:

- `internal/api/phaserun.go:119-124` maps `*phaserun.BranchDirtyError` to a 409 with
  `error` / `branch` / `commitsAhead`, and also maps `worktree.ErrBranchCheckedOut`
  (`:128`) and `worktree.ErrDetachedHead` (`:134`);
- `web/src/api.ts:1404-1443` carries those fields on a typed `PhaseRunBranchError`;
- `web/src/components/RunOutcomeModal.tsx:161` already renders the affordance.

What is genuinely missing is the **plan** level — which is exactly what the operator hit:

- `internal/api/planrun.go:86-104` maps eight sentinels and none of the three above, so a
  dirty plan branch falls through to `case err != nil: writeErr(w, err)` → a 500 carrying
  a raw string. This is the observed failure.
- `web/src/api.ts:1515-1518` (`runEpicPlan`) throws a bare `Error(body.error)`, discarding
  any structured fields even once the server sends them.
- There is no plan-level branch-delete route (see the route inventory below).

And one gap common to both levels: `Base` is carried by both error types and dropped by
both 409 bodies, so the UI can say "2 commits ahead" but not ahead of *what* — the one
number that decides whether those commits are already safe.

Route inventory (`internal/api/routes.go:267-284`): a phase-level branch delete exists —

```
DELETE /api/epics/{taskId}/phases/{phaseId}/branch  → h.deletePhaseRunBranch
```

— but there is **no** plan-level equivalent, even though `planrun.Service` already has the
`DeleteBranch` method (`internal/planrun/service.go:407`).

## Design

### 3.1 API: bring `runPlan` to parity with `runPhase`

Mirror the three arms `runPhase` already has (`internal/api/phaserun.go:119-136`) — do not
invent a second body shape. In `internal/api/planrun.go`, add to the switch in `runPlan`
(before `case err != nil`):

```go
var dirtyErr *planrun.BranchDirtyError
…
case errors.As(err, &dirtyErr):
    writeJSONStatus(w, http.StatusConflict, map[string]any{
        "error":        dirtyErr.Error(),
        "branch":       dirtyErr.Branch,
        "commitsAhead": dirtyErr.CommitsAhead,
        "base":         dirtyErr.Base,
    })
case errors.Is(err, worktree.ErrBranchCheckedOut):
    writeClientErr(w, http.StatusConflict, "the run branch is checked out in another worktree")
case errors.Is(err, worktree.ErrDetachedHead):
    writeClientErr(w, http.StatusConflict,
        "the repo is on a detached HEAD, so the run branch cannot be measured against a base — check out a branch first")
```

`errors.As`, not a type assertion: `Start` returns the value directly today
(`planrun/service.go:250`) but the two worktree sentinels arrive through
`fmt.Errorf("reclaim run branch: %w", …)`, and `errors.Is` matches through that wrap.

`writeClientErr` (`internal/api/handlers.go:762`) writes a flat `{"error": msg}`; the
branch-dirty body keeps `error` as the human message and adds fields alongside it, so
generic client error handling still finds the message. Keep that shape — it is what
`runPhase` already emits and what `api.ts` already parses.

Add `"base": dirtyErr.Base` to the EXISTING `runPhase` arm too
(`internal/api/phaserun.go:119-124`), so both levels answer with the same fields.

### 3.2 API: plan-level branch delete

Add to `internal/api/routes.go`, next to line 279:

```go
mux.HandleFunc("DELETE /api/epics/{taskId}/branch", requireLocalOrigin(h.deletePlanRunBranch))
```

Implement `deletePlanRunBranch` in `internal/api/planrun.go` mirroring
`h.deletePhaseRunBranch` exactly (same response shape `{deleted, branch}`, same
`requireLocalOrigin`, same 503-when-unattached posture), delegating to
`planrun.Service.DeleteRunBranch` (signature `(branch string, existed bool, err error)` — NOT the phase twin's two-value shape). That method deliberately refuses while the branch is
checked out anywhere and refuses anything outside `swarm/` — keep those refusals mapped to
409, not 500.

### 3.3 Web: typed client

`web/src/api.ts:1404-1410` already defines `PhaseRunBranchError` (an `Error` carrying
`branch` / `commitsAhead`) and `runEpicPhase` already populates it. Extend rather than
replace — the existing consumers must keep working:

- add `base?: string` to `PhaseRunBranchError` and populate it in `runEpicPhase`;
- make `runEpicPlan` (`api.ts:1499-1518`) populate the same error type instead of throwing
  a bare `Error(body.error)`, which currently discards every structured field;
- add `deletePlanRunBranch(taskId)` next to the existing phase branch-delete helper.

Keep the throw-an-enriched-Error shape. Switching to a discriminated union would touch
every existing call site for no gain.

### 3.4 Web: the modal

`web/src/components/RunOutcomeModal.tsx:161` already renders a branch-dirty affordance for
a PHASE (`dirty.commitsAhead`). The plan level has no equivalent. Either extend that
component to accept a plan-level dirty error or add a sibling — decide by reading it; the
requirement is the presentation below, not a particular file. It must present:

- one sentence naming the branch, the commit count and the base it was measured against —
  the `Base` field exists precisely because *"the same branch is '3 commits ahead' of dev
  and '0 ahead' of a feature branch that already contains them"* (`planrun/service.go:59-63`);
- **Keep the work** — the primary action. Do not run git from the browser: show the exact
  copy-pasteable commands (`git log --oneline <base>..<branch>`, `git merge --no-ff <branch>`)
  and a note that re-running afterwards succeeds because the branch becomes empty and
  `ReclaimEmptyBranch` (`worktree.go:358`) removes it automatically.
- **Discard the branch** — calls the delete endpoint, behind an explicit confirm that
  states the commit count being destroyed.

Wire it from the run buttons in `web/src/pages/Plans.tsx` (plan-level around line 1593-1605,
phase-level around 1008-1023).

## Agent prompt (copy-paste)

> You are implementing Phase 3 of the plan at
> `/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/29/plan-run-recovery-and-phase-status/plan/`.
> Phase 2 of this plan must be merged first.
>
> Repo: `/Volumes/Work/swarmery`. Branch `feat/branch-dirty-affordance` off `dev`.
>
> **Read first:**
> - `plan/phase-3-branch-dirty-affordance.md` (this doc)
> - `tools/swarmery/internal/planrun/service.go` lines 40-120 and 210-260
> - `tools/swarmery/internal/phaserun/service.go` lines 40-100 and 200-250
> - `tools/swarmery/internal/api/planrun.go` (whole file) and `internal/api/phaserun.go` (whole file)
> - `tools/swarmery/internal/api/routes.go` lines 260-290
> - `tools/swarmery/internal/api/handlers.go` around line 762 (`writeClientErr`) to learn
>   the existing error-body shape
> - `tools/swarmery/web/src/api.ts` lines 1460-1540
> - `tools/swarmery/web/src/components/RunOutcomeModal.tsx` (the modal pattern to mirror)
> - `tools/swarmery/web/src/pages/Plans.tsx` lines 930-1030 and 1570-1730
>
> **Tasks**
> 1. `runPlan` (`internal/api/planrun.go`): add the three arms `runPhase` already has —
>    `*planrun.BranchDirtyError` (409 with `error`/`branch`/`commitsAhead`/`base`),
>    `worktree.ErrBranchCheckedOut`, `worktree.ErrDetachedHead`. Use `errors.As`/`errors.Is`;
>    the worktree sentinels arrive wrapped by `fmt.Errorf("reclaim run branch: %w", …)`.
> 2. Add `"base": dirtyErr.Base` to the existing `runPhase` arm (`internal/api/phaserun.go:119-124`)
>    so both levels answer identically. Do not otherwise reshape that body.
> 3. Add `DELETE /api/epics/{taskId}/branch` → `deletePlanRunBranch`, mirroring
>    `deletePhaseRunBranch` (`internal/api/phaserun.go:185-212`) and delegating to
>    `planrun.Service.DeleteRunBranch` (signature `(branch string, existed bool, err error)` — NOT the phase twin's two-value shape). Its refusals (checked out / outside `swarm/`) map to
>    409, not 500. Register it in `internal/api/routes.go` next to line 279.
> 4. `web/src/api.ts`: add `base?: string` to `PhaseRunBranchError` and populate it in
>    `runEpicPhase`; make `runEpicPlan` populate the same enriched error instead of throwing
>    a bare `Error`; add `deletePlanRunBranch(taskId)`. Do NOT convert to a discriminated
>    union — every existing call site expects a throw.
> 5. Give the PLAN-level run button the same affordance the phase level already has via
>    `RunOutcomeModal.tsx:161` — extend that component or add a sibling, your call after
>    reading it. Presentation per the Design section; the merge path shows commands and
>    never executes git.
> 6. Go tests in `internal/api`: the plan 409 body shape (all four fields), the two worktree
>    sentinel arms, and the new route's method + `requireLocalOrigin`. Note that services are
>    attached via package vars and are nil in hermetic tests — say which handlers you could
>    not cover rather than skipping silently.

> **Verification**
> ```bash
> cd /Volumes/Work/swarmery/tools/swarmery
> go vet ./... && go test ./...
> go test ./internal/api -run BranchDirty -v
> cd web && npm run build        # includes tsc --noEmit
> ```
> Manual check against a live daemon after `make install`: with `swarm/plan-<id>` holding
> commits, `Run plan` must show the modal, not a raw error string.
>
> **Report back**: the exact 409 JSON body, the new route line, the modal's two action
> labels, the test names, and both verification summaries. If any handler could not be
> covered by a hermetic test because its service is a nil package var, name it.

## Acceptance criteria

- [x] `POST /api/epics/{taskId}/run` answers **409** with `error`, `branch`, `commitsAhead`
      and `base` when the plan's run branch carries commits — not a 500.
- [x] `runPlan` also maps `worktree.ErrBranchCheckedOut` and `worktree.ErrDetachedHead` to
      409 with actionable messages, matching `runPhase`.
- [x] The existing `runPhase` branch-dirty body gains `base`; its other fields are unchanged.
- [x] `errors.As` extracts the struct; the wrapped worktree sentinels are matched with `errors.Is`.
- [x] `DELETE /api/epics/{taskId}/branch` exists, is `requireLocalOrigin`, returns
      `{deleted, branch}`, and maps `DeleteBranch`'s refusals to 409.
- [x] `PhaseRunBranchError` carries `base`; `runEpicPlan` populates the enriched error
      instead of discarding the structured fields.
- [x] The plan-level run button opens an affordance naming the branch, the commit count and
      the base, offering a keep-the-work path (commands shown, no git executed) and a
      discard path behind a confirm that states the commit count.
- [x] `go vet ./... && go test ./...` passes; `cd web && npm run build` passes.
