# Phase 2 — Distinguish "branch exists" from "branch is busy"

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` (module `tools/swarmery`) |
| **Branch** | `fix/worktree-branch-exists-sentinel` |
| **Depends on** | — |
| **Estimate** | 2–3 h |

## Objective

`worktree.Acquire` must not tell an operator that a branch is held by another worktree
when no worktree holds it. The two conditions have different remedies and get different
sentinels.

## Background (verified 2026-07-29)

`internal/worktree/worktree.go` returns one sentinel from two places:

```go
// worktree.go:156-158 — a genuine conflict: some OTHER path has the branch checked out
if other, ok := entries.pathForBranch(branch); ok && !samePath(other, path) {
    return Acquired{}, fmt.Errorf("%w: %s is on %s", ErrBranchBusy, other, branch)
}

// worktree.go:183-189 — the branch merely EXISTS; nothing has it checked out
if out, err := m.Git.Run(repoRoot, "worktree", "add", "-b", branch, path, startSHA); err != nil {
    if strings.Contains(out, "already exists") {
        return Acquired{}, fmt.Errorf("%w: branch %s already exists", ErrBranchBusy, branch)
    }
    …
}
```

The second case produced the message the operator actually saw:

```
worktree acquire: worktree: task branch is busy in another worktree: branch swarm/plan-72 already exists
```

`git worktree list` at that moment held no entry for `swarm/plan-72`. The remedy for the
first case is "find and release the other worktree"; for the second it is "merge or
delete the leftover branch". Collapsing them sends the operator after a worktree that
does not exist.

## Design

### 2.1 New sentinel

In the `var (…)` block at `worktree.go:15-44`, add alongside `ErrBranchBusy`:

```go
// ErrBranchExists: swarm/<taskID> already exists as a ref but is checked out in NO
// worktree. Distinct from ErrBranchBusy because the remedy differs: this one is
// resolved by reclaiming or deleting the leftover branch (ReclaimEmptyBranch does it
// automatically when the branch is empty), not by releasing another checkout.
ErrBranchExists = errors.New("worktree: task branch already exists")
```

Return it from `worktree.go:186-188`:

```go
if strings.Contains(out, "already exists") {
    return Acquired{}, fmt.Errorf("%w: %s (no worktree holds it — merge or delete it)", ErrBranchExists, branch)
}
```

`ErrBranchBusy` keeps its meaning at `worktree.go:156-158` and its doc comment is
narrowed to say so.

### 2.2 Callers

Three sites consume the error; none may regress:

- `internal/dispatch/service.go:455` — `s.failAdmission(c.ID, "worktree acquire: "+err.Error())`.
  It formats only, so it needs no change; pin that with a test.
- `internal/planrun/service.go:256` and `internal/phaserun/service.go:240` — both wrap as
  `fmt.Errorf("worktree acquire: %w", err)`. Unchanged here; Phase 3 maps them at the API.

Also update the comment at `dispatch/service.go:34`, which currently says agents rename
"instead of dying on ErrBranchBusy" — it should name whichever sentinel it actually means
after this change.

### 2.3 Tests

`internal/worktree/worktree_test.go` already asserts `ErrBranchBusy` at lines 229, 244 and
316. Line 244's case is described as "branch exists on add" — that is the case that must
flip to `ErrBranchExists`. Line 229's case (checked out elsewhere) must stay
`ErrBranchBusy`. Read `internal/worktree/integration_test.go:92` too; its comment
(*"ErrBranchBusy is reserved for the branch checked out at a DIFFERENT path"*) already
states the intended contract this phase restores.

## Agent prompt (copy-paste)

> You are implementing Phase 2 of the plan at
> `/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/29/plan-run-recovery-and-phase-status/plan/`.
>
> Repo: `/Volumes/Work/swarmery`. Branch `fix/worktree-branch-exists-sentinel` off `dev`.
> Go module: `tools/swarmery`.
>
> **Read first:**
> - `plan/phase-2-honest-worktree-errors.md` (this doc)
> - `tools/swarmery/internal/worktree/worktree.go` lines 13-44 (sentinels) and 116-192 (`Acquire`)
> - `tools/swarmery/internal/worktree/worktree_test.go` lines 200-330
> - `tools/swarmery/internal/worktree/integration_test.go` line 92 and its surrounding test
> - `tools/swarmery/internal/dispatch/service.go` lines 25-45 and 440-470
>
> **Tasks**
> 1. Add the `ErrBranchExists` sentinel with the doc comment given in the Design section.
> 2. Return it from the `already exists` path in `Acquire` (`worktree.go:186-188`), with a
>    message that does NOT claim another worktree holds the branch.
> 3. Narrow the `ErrBranchBusy` doc comment so it describes only the
>    checked-out-at-a-different-path case.
> 4. Fix the stale comment at `dispatch/service.go:34` to name the correct sentinel.
> 5. Update `worktree_test.go`: the "branch exists on add" case asserts `ErrBranchExists`;
>    the "checked out elsewhere" case still asserts `ErrBranchBusy`. Add a test asserting
>    the two are NOT `errors.Is`-interchangeable.
> 6. Add a dispatch test proving admission failure text still reaches the task row for
>    both sentinels (behaviour unchanged, message different).
>
> **Verification**
> ```bash
> cd /Volumes/Work/swarmery/tools/swarmery
> go vet ./... && go test ./...
> go test ./internal/worktree -v
> go test ./internal/dispatch -v
> grep -rn "ErrBranchBusy" --include=*.go . | grep -v _test   # every remaining site must be the checked-out case
> ```
>
> **Report back**: the final wording of both sentinel messages, the grep output from the
> last command with a one-line justification per site, and the `go test ./...` summary.

## Acceptance criteria

- [x] `worktree.ErrBranchExists` exists with a doc comment stating how its remedy differs
      from `ErrBranchBusy`.
- [x] `Acquire`'s `already exists` path returns `ErrBranchExists`, and its message does not
      contain the words "another worktree".
- [x] `Acquire`'s `pathForBranch` conflict path still returns `ErrBranchBusy` naming the
      holding path.
- [x] `errors.Is(ErrBranchExists, ErrBranchBusy)` is false in both directions, asserted by a test.
- [x] `worktree_test.go` asserts the correct sentinel per case; no test still expects
      `ErrBranchBusy` for a branch that no worktree holds.
- [x] A dispatch test proves admission-failure behaviour is unchanged for both sentinels.
- [x] The stale comment at `dispatch/service.go:34` names the sentinel that path actually hits.
- [x] `go vet ./... && go test ./...` passes in `tools/swarmery`.
