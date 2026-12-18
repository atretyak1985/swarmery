# Phase 2 — `internal/worktree` Package

**Repo:** `/Volumes/Work/swarmery` (all work in `tools/swarmery/`)
**Branch:** `feat/worktree-pkg` (from fresh `main`)
**Depends on:** — (parallel with Phase 1)
**Estimate:** 1 d

## Objective

A reusable worktree lifecycle package generalizing what `internal/improve/apply.go` does ad-hoc, with Fusion's hard-won invariants baked in (DESIGN.md §4.5): explicit startPoint pinning, repo-root guard, stale-lock/orphan recovery, deterministic branch naming, and the `Swarm-Task-Id` commit-trailer convention. Consumed by the dispatcher (Phase 3) and verification (Phase 6); `internal/improve` migrates to it opportunistically (not in this phase).

## Design

### Files

| File | Responsibility |
|---|---|
| `internal/worktree/git.go` | `Git` interface (`Run(dir string, args ...string) (string, error)`) + `ExecGit` real impl (exec.Command, 30s timeout, combined-output error tail). Mocked in all tests. |
| `internal/worktree/worktree.go` | `Manager` — Acquire / Remove / Prune, invariants. |
| `internal/worktree/trailer.go` | Trailer helpers. |
| `internal/worktree/*_test.go` | Stub-Git unit tests + one opt-in integration test against a real temp repo. |

### API

```go
type Manager struct {
    Git  Git
    Root string // base dir for worktrees, default: ~/.swarmery/worktrees
}
type Acquired struct {
    Path       string // <Root>/<projectSlug>/<taskID>
    Branch     string // "swarm/<taskID>"
    StartPoint string // resolved SHA the worktree was pinned to
}
func (m *Manager) Acquire(repoRoot, projectSlug, taskID string) (Acquired, error)
func (m *Manager) Remove(repoRoot string, a Acquired, keepBranch bool) error
func (m *Manager) Prune(repoRoot string) error // git worktree prune + stale-lock sweep
func Trailer(taskID string) string             // "Swarm-Task-Id: <taskID>"
func (m *Manager) CommitsForTask(repoRoot, taskID string) ([]string, error) // git log --format=%H --grep "Swarm-Task-Id: <id>" --all
```

### Invariants (each is a named test)

1. **Explicit startPoint.** Resolve `startSHA` via `git rev-parse HEAD` **run in `repoRoot`'s default branch context** (`git symbolic-ref --short HEAD` → if repo is on another branch, still pin to the SHA of the default branch tip: `git rev-parse refs/heads/<default>`); create with `git worktree add -b swarm/<taskID> <path> <startSHA>`. Never `git worktree add` without a start point (Fusion FNXC:WorktreeIsolation — ambient HEAD may sit on a sibling task branch during recovery).
2. **Repo-root guard.** If the computed path equals or contains `repoRoot` (or vice versa after `filepath.EvalSymlinks`), return an error — a runtime invariant, never rely on callers.
3. **Branch-exists conflict fails loudly.** If `swarm/<taskID>` already exists and is checked out elsewhere (`git worktree list --porcelain` contains it), return a typed `ErrBranchBusy` — no silent rename (Fusion lesson).
4. **Reuse-or-reset.** If the worktree dir exists AND `git -C <path> rev-parse --abbrev-ref HEAD` == `swarm/<taskID>` → reuse as-is. On any mismatch (foreign branch, not a worktree) → remove and recreate. Transient `git worktree list` failure → one retry, then error; never destroy on a transient probe failure.
5. **Stale-lock sweep.** Before acquisition: delete `<repoRoot>/.git/worktrees/*/index.lock` files older than 10 minutes; run `git worktree prune`. (Fusion FN-6988.)
6. **Trailer format.** `Trailer("T-abc123")` == `"Swarm-Task-Id: T-abc123"`; `CommitsForTask` greps exactly that line.

### Error taxonomy

`ErrBranchBusy`, `ErrRepoRootRefused`, `ErrNotARepo` as sentinel errors (`errors.Is`-able) — the dispatcher maps them to `dispatch_error` messages.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/worktree-pkg off fresh main. Work only inside tools/swarmery/.

Read first:
- tools/swarmery/internal/improve/apply.go — current ad-hoc worktree usage (create/cleanup, gh PR flow). You are generalizing its worktree part, NOT migrating improve in this phase.
- tools/swarmery/internal/improve/runner.go — the interface-with-real-impl + stub-in-tests idiom to mirror for Git.
- The phase doc phase-2-worktree-pkg.md in …/2026/07/24/fusion-inspired-orchestration/plan/ — the six named invariants are the spec.
- Reference (external, read-only): /Volumes/Work/Fusion/packages/engine/src/worktree-acquisition.ts — how they classify reuse vs reclaim and handle stale locks.

Tasks:
1. Create internal/worktree/{git.go,worktree.go,trailer.go} with the exact API from the phase doc.
2. Unit tests with a scripted stub Git (records calls, returns canned outputs): one test per named invariant (1–6), plus Remove (with/without keepBranch) and Prune. Table-driven where natural.
3. One integration test guarded by `if testing.Short() { t.Skip }` that builds a real temp git repo (git init, commit), acquires, commits with the trailer in the worktree, asserts CommitsForTask finds it, removes, prunes.
4. Run: cd tools/swarmery && make test (race-clean; coverage of internal/worktree must be ≥85% — it's pure logic around a mocked interface). bash scripts/scan-flavor.sh → ✓ clean.

Report back: files created, per-invariant test names, integration test runtime, any deviation with reason.
```

## Acceptance criteria

- [ ] `go test ./internal/worktree/...` green, race-clean; package coverage ≥85%.
- [ ] Integration test proves: acquire → commit with trailer → `CommitsForTask` finds it → remove → prune leaves the source repo clean (`git status --porcelain` empty in repoRoot).
- [ ] Acquire never returns a path inside/equal to repoRoot (test with `Root` maliciously set inside the repo).
- [ ] Second Acquire for the same task while first is live → `ErrBranchBusy` (not a renamed sibling branch).
- [ ] `make test` green overall; `scan-flavor.sh` ✓ clean; no changes outside `tools/swarmery/internal/worktree/`.
