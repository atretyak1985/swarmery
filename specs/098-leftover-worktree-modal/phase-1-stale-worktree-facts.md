# Phase 1 — The refusal and the diagnosis carry the leftover worktree's facts
Status: Pending
**Covers:** SC-1
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** — · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** medium
**Quality:** standard — additive response fields and one new diagnosis kind, each with a test

## In plain words

Зараз, коли запуск фази відхилено через дерево, що лишилося від обірваного запуску, демон віддає лише одне довге речення англійською. З нього не можна зробити ні зрозуміле вікно, ні кнопку. А сторінка фази в цей час каже, що повторний запуск просто продовжить роботу, хоча його знову відхилять. Ця фаза вчить демона описувати ситуацію окремими полями: де лежить дерево, яка гілка, якого коміту їй бракує, скільки в ній комітів і незбережених файлів. Діагноз фази отримує власну назву для цього стану. Це основа для двох наступних частин.

## Goal

The `cannot-stack` 409 and the phase diagnosis both describe a stale leftover worktree in structured fields.

## Out of scope

- No endpoint that changes the worktree or the branch (phase 2).
- No dashboard change beyond the TypeScript types (phase 3).
- No change to when a run is refused: the condition in `service.go` stays as it is.
- No schema change, no migration.

## Files to Create / Files to Modify

- Modify `tools/swarmery/internal/phaserun/base.go` — next to `ErrCannotStack`: `type StaleWorktreeError struct { Path, Branch, StackedOn, ForkPoint, MissingTip string; CommitsAhead, DirtyFiles int }`, `Error()` keeping today's sentence, `Unwrap()` returning `ErrCannotStack`.
- Modify `tools/swarmery/internal/phaserun/service.go` — the check after `acquire` (`startRef != "" && acq.StartPoint != startRef`) returns `*StaleWorktreeError` wrapped as today (`worktree acquire: %w`). `CommitsAhead` = commits on the branch not reachable from `MissingTip` (`rev-list --count MissingTip..branch`); `DirtyFiles` = lines of `git status --porcelain` in the worktree. A count git cannot give is `0`, never an error: the refusal must still be returned.
- Create `tools/swarmery/internal/phaserun/staleworktree.go` — `func (s *Service) StaleWorktree(phaseID int64) (*StaleWorktreeError, error)`: read-only; answers the same facts for a phase with a leftover worktree that lacks the commit its next run would start on, `nil, nil` otherwise. It acquires nothing, stamps nothing and takes no run slot. If base resolution cannot run without side effects, compare against the base branch tip and say so in the Completion Report.
- Create `tools/swarmery/internal/phaserun/staleworktree_test.go`.
- Modify `tools/swarmery/internal/api/runconflict.go` + `phaserun.go` — the `ErrCannotStack` arm uses `errors.As` for `*StaleWorktreeError`; when it matches, the 409 body adds `"worktree": {path, branch, stackedOn, forkPoint, missingTip, commitsAhead, dirtyFiles}`. The other `ErrCannotStack` source (`base.go`, a manager that cannot stack) keeps today's body.
- Modify `tools/swarmery/internal/api/phaserun_stack_test.go` — the 409 body case.
- Modify `tools/swarmery/internal/phasediag/phasediag.go` + its test — `KindWorktreeStale = "worktree-stale"`; where `KindOwnWorktree` is emitted, emit `KindWorktreeStale` instead when the seam reports a stale worktree. Summary: `A previous run's worktree is checked out on <branch> but lacks <missingTip short>; the next run is refused until it is merged in or removed`. The blocker carries the same `worktree` object. The seam is passed the way `api/phaserun.go` already passes the own-worktree/branch-dirty split; a nil seam keeps `own-worktree`.
- Modify `tools/swarmery/web/src/api/types.ts` — `StaleWorktree` type, optional `worktree?: StaleWorktree` on the phase-run conflict body and on `PhaseBlocker`, `'worktree-stale'` in the blocker kind union.

## Implementation Details

Wire shape, identical in the 409 and in the blocker:

`{"path": "/…/phase-118553", "branch": "swarm/phase-118553", "stackedOn": "main", "forkPoint": "<sha>", "missingTip": "<sha>", "commitsAhead": 1, "dirtyFiles": 8}`

Full SHAs on the wire; the client shortens them.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, branch swarm/phase-<id>. First `git fetch origin main && git merge origin/main` (a merge, never a rebase).
Read first: CLAUDE.md, specs/098-leftover-worktree-modal/README.md and spec.md (SC-1), this doc.
Then read the code you will change: tools/swarmery/internal/phaserun/service.go (the refusal after `acquire`, search ErrCannotStack), internal/phaserun/base.go, internal/api/phaserun.go (runPhase's error switch and the seams passed to phasediag), internal/api/runconflict.go, internal/phasediag/phasediag.go (KindOwnWorktree).
Tasks: do the Files and Implementation sections of this doc. Tests first, committed alone and failing. Tag the tests that prove the criterion with SC-1 in a comment.
Verify:
  cd tools/swarmery && go vet ./... && go test ./internal/phaserun/... ./internal/api/... ./internal/phasediag/...
  cd tools/swarmery/web && npm run build
TICK CONTRACT: at start flip Status to In progress. The first commit holds only the new/changed test files and they fail (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Never tick [LAND] or [MANUAL]. When the last executable box is ticked, fill ## Completion Report: what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper, Decisions not in the doc (- <what> — <file>:<line>).
Report back: the verify output and the Completion Report.
```

## Dependencies

None.

## Acceptance Criteria

- [ ] First commit holds only test files, and `cd tools/swarmery && go test ./internal/phaserun -run TestStaleWorktree` fails on it
- [ ] `cd tools/swarmery && go test ./internal/phaserun -run TestStaleWorktree` passes: a leftover worktree with 1 commit and 2 uncommitted files, whose base moved by 1 commit, yields `CommitsAhead` 1, `DirtyFiles` 2, `MissingTip` equal to the new tip, and `errors.Is(err, ErrCannotStack)` is true
- [ ] `cd tools/swarmery && go test ./internal/api -run TestRunPhaseStaleWorktree` passes: the 409 body has `code` `cannot-stack`, a non-empty `message`, and a `worktree` object with all 7 fields
- [ ] `cd tools/swarmery && go test ./internal/phasediag -run TestWorktreeStale` passes: a stale leftover yields exactly 1 blocker of kind `worktree-stale` and 0 of kind `own-worktree`; a leftover that contains the start commit still yields `own-worktree`
- [ ] `cd tools/swarmery && go vet ./... && go test ./internal/phaserun/... ./internal/api/... ./internal/phasediag/...` exit 0
- [ ] `cd tools/swarmery/web && npm run build` exits 0 with the new optional types
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: 3 callers in `phaserun`, `api` — `tools/swarmery/internal/phaserun/service.go:1233`, `tools/swarmery/internal/phaserun/base.go:992`, `tools/swarmery/internal/api/phaserun.go:357`; `KindOwnWorktree` is emitted at `tools/swarmery/internal/phasediag/phasediag.go:445` (sources: rg)
- The web shows `own-worktree` in the blocker line today; until phase 3 the new kind falls back to the generic blocker text, which is still truer than «retrying continues it».
- `StaleWorktree` runs on every diagnosis read: keep it to a few local git calls, no fetch.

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
areas: [tools/swarmery/internal/phaserun, tools/swarmery/internal/api, tools/swarmery/internal/phasediag, tools/swarmery/web/src/api]
files: [tools/swarmery/internal/phaserun/base.go, tools/swarmery/internal/phaserun/service.go, tools/swarmery/internal/phaserun/staleworktree.go, tools/swarmery/internal/api/runconflict.go, tools/swarmery/internal/api/phaserun.go, tools/swarmery/internal/phasediag/phasediag.go, tools/swarmery/web/src/api/types.ts]
size_band: M
duration_band: 30-90m
outcome: done
risks: ["base resolution may not be callable read-only from the diagnosis path", "phasediag has no access to phaserun and needs a new seam"]
confidence: 0.65
```

## Completion Report
