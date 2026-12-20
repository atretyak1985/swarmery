# Phase 2 — The daemon resolves a leftover worktree: continue or discard
Status: Pending
**Covers:** SC-2, SC-3
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 1 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** high
**Quality:** standard — one action deletes work, so every refusal path has a test

## In plain words

Після першої частини демон уміє сказати, що заважає запуску, але виправити це оператор усе ще мусить руками в терміналі. Ця фаза додає демонові дві дії, які оператор робив би сам. Перша зберігає все: незбережені файли стають комітом у гілці фази, туди вливається свіжий стан основної гілки, і наступний запуск уже не відхиляється. Друга прибирає дерево і гілку разом з роботою, тому вона спрацьовує лише з явним підтвердженням. Жодна з дій не запускає фазу сама і не виконується, поки запуск іде.

## Goal

`POST /api/epics/{taskId}/phases/{phaseId}/worktree/resolve` performs `continue` or `discard` on a stale leftover worktree.

## Out of scope

- No dashboard change (phase 3).
- The endpoint never starts a run.
- No link route (`/api/link/…`): an orchestrator cannot call it.
- No rebase, no force-push, no change to any branch other than the phase's own `swarm/phase-<id>`.
- No schema change, no migration.

## Files to Create / Files to Modify

- Modify `tools/swarmery/internal/phaserun/staleworktree.go` (created in phase 1) — `func (s *Service) ResolveStaleWorktree(phaseID int64, action, confirm string) (StaleResolution, error)`.
- Modify `tools/swarmery/internal/phaserun/staleworktree_test.go` — real git repositories in `t.TempDir()`, as the stacking tests do.
- Create `tools/swarmery/internal/api/phase_worktree_resolve.go` + `phase_worktree_resolve_test.go` — the handler.
- Modify `tools/swarmery/internal/api/routes.go` — `mux.HandleFunc("POST /api/epics/{taskId}/phases/{phaseId}/worktree/resolve", requireLocalOrigin(h.resolvePhaseWorktree))`, next to the phase-run routes.
- Modify `tools/swarmery/internal/api/runconflict.go` — codes `not-stale`, `merge-conflict`, `commit-failed`, `confirm-mismatch`.
- Modify `tools/swarmery/web/src/api/types.ts` — request, response and the four codes.

## Implementation Details

Both actions first take the phase's run slot (the one `Start` takes) and release it on return; a held slot answers 409 `already-running`. Both then call phase 1's `StaleWorktree`; `nil` answers 409 `not-stale`.

`continue`:
1. If the worktree has uncommitted or untracked files: `git add -A` (so `.gitignore` applies) and `git commit -m "wip: <phase name>, unfinished work of the interrupted run"` in the worktree, under the repository's configured identity, hooks left on. A failing commit answers 409 `commit-failed` with git's output; nothing else is done.
2. `git merge --no-edit <missingTip>` in the worktree. On conflict: collect `git diff --name-only --diff-filter=U`, run `git merge --abort`, answer 409 `merge-conflict` with `files`. The `wip:` commit stays.
3. 200 `{"action":"continue","branch":…,"committed":true|false,"wipCommit":"<sha>"|"","mergeCommit":"<sha>"}`.

`discard`:
1. `confirm` must equal the branch name exactly, else 409 `confirm-mismatch` and nothing is touched.
2. Remove the worktree through the worktree manager (`Remove`, not keeping the branch; a dirty worktree is removed too) and delete the branch if `Remove` left it.
3. 200 `{"action":"discard","branch":…,"discardedCommits":N,"discardedFiles":M}`, the counts read before removal.

Request body: `{"action":"continue"}` or `{"action":"discard","confirm":"swarm/phase-118553"}`. Any other `action` is 400.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, branch swarm/phase-<id>. First `git fetch origin main && git merge origin/main` (a merge, never a rebase) so phase 1 is in.
Read first: CLAUDE.md, specs/098-leftover-worktree-modal/README.md and spec.md (SC-2, SC-3), this doc.
Then read the code you will change or lean on: tools/swarmery/internal/phaserun/staleworktree.go (phase 1), internal/phaserun/service.go (how Start takes and releases the run slot; DeleteRunBranch), internal/worktree/worktree.go (Remove, DeleteBranch, AcquireExisting), internal/api/phaserun.go (deletePhaseRunBranch is the closest existing handler), internal/api/routes.go, internal/phaserun/stacking_test.go (how tests build a leftover worktree).
Tasks: do the Files and Implementation sections of this doc. Tests first, committed alone and failing. Tag tests with SC-2 or SC-3 in a comment.
Verify:
  cd tools/swarmery && go vet ./... && go test ./internal/phaserun/... ./internal/api/... ./internal/worktree/...
  cd tools/swarmery/web && npm run build
TICK CONTRACT: at start flip Status to In progress. The first commit holds only the new/changed test files and they fail (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Never tick [LAND] or [MANUAL]. When the last executable box is ticked, fill ## Completion Report: what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper, Decisions not in the doc (- <what> — <file>:<line>).
Report back: the verify output and the Completion Report.
```

## Dependencies

Phase 1 (`StaleWorktree`, `StaleWorktreeError`).

## Acceptance Criteria

- [ ] First commit holds only test files, and `cd tools/swarmery && go test ./internal/phaserun -run TestResolveStaleWorktree` fails on it
- [ ] `go test ./internal/phaserun -run TestResolveStaleWorktree/continue` passes: after the call the branch has 1 new `wip:` commit holding the 2 formerly uncommitted files and 1 merge commit, `git status --porcelain` in the worktree is empty, `StaleWorktree` returns `nil`, and a following `Start` is not refused with `ErrCannotStack`
- [ ] `go test ./internal/phaserun -run TestResolveStaleWorktree/conflict` passes: a conflicting base yields the `merge-conflict` error naming the 1 conflicting file, no merge is in progress afterwards (`MERGE_HEAD` absent), and the `wip:` commit is still on the branch
- [ ] `go test ./internal/phaserun -run TestResolveStaleWorktree/discard` passes: with the right `confirm` the worktree directory and the branch are gone and the result reports `discardedCommits` 1 and `discardedFiles` 2; with a wrong `confirm` the directory, the branch tip and the uncommitted files are byte-for-byte unchanged
- [ ] `go test ./internal/phaserun -run TestResolveStaleWorktree/refusals` passes: a phase with a run in flight answers `ErrRunning` for both actions, and a phase without a stale worktree answers `not-stale`
- [ ] `go test ./internal/api -run TestResolvePhaseWorktree` passes: status and `code` for 200 continue, 200 discard, 400 unknown action, 409 `confirm-mismatch`, 409 `merge-conflict` with `files`, 409 `already-running`, and 403 without a local origin
- [ ] `cd tools/swarmery && go vet ./... && go test ./internal/phaserun/... ./internal/api/... ./internal/worktree/...` exit 0
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: 0 existing callers — the service method, the handler and the route are new; `tools/swarmery/internal/api/routes.go` gains 1 line (sources: rg)
- `git add -A` may commit a large untracked artefact the interrupted run produced. `.gitignore` applies; the response's `wipCommit` lets the operator inspect it, and review and verify still grade the branch.
- A commit hook in the consumer repository can fail the `wip:` commit: answered `commit-failed` with the output, never bypassed with `--no-verify`.
- `Remove` on a worktree with a process still inside it: the run slot check comes first, and a failing removal is returned as an error with the branch left in place.

## Notes

Test globs are not in the guard: this phase writes and changes `_test.go` files.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
  - "tools/swarmery/internal/store/migrations/*.sql"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Forecast

```yaml
kind: prior
written_at: 2026-12-20T09:40:00Z
areas: [tools/swarmery/internal/phaserun, tools/swarmery/internal/api, tools/swarmery/web/src/api]
files: [tools/swarmery/internal/phaserun/staleworktree.go, tools/swarmery/internal/api/phase_worktree_resolve.go, tools/swarmery/internal/api/routes.go, tools/swarmery/internal/api/runconflict.go, tools/swarmery/web/src/api/types.ts]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["the run slot API may not be usable outside Start without a small refactor", "removing a dirty worktree may need a force flag the manager's Remove does not pass"]
confidence: 0.6
```

## Completion Report
