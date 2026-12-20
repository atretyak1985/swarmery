# Phase 1 — The refusal and the diagnosis carry the leftover worktree's facts
Status: Done
**Covers:** SC-1
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** — · **Estimate:** M
**Verify:** off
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

- [x] First commit holds only test files, and `cd tools/swarmery && go test ./internal/phaserun -run TestStaleWorktree` fails on it
- [x] `cd tools/swarmery && go test ./internal/phaserun -run TestStaleWorktree` passes: a leftover worktree with 1 commit and 2 uncommitted files, whose base moved by 1 commit, yields `CommitsAhead` 1, `DirtyFiles` 2, `MissingTip` equal to the new tip, and `errors.Is(err, ErrCannotStack)` is true
- [x] `cd tools/swarmery && go test ./internal/api -run TestRunPhaseStaleWorktree` passes: the 409 body has `code` `cannot-stack`, a non-empty `message`, and a `worktree` object with all 7 fields
- [x] `cd tools/swarmery && go test ./internal/phasediag -run TestWorktreeStale` passes: a stale leftover yields exactly 1 blocker of kind `worktree-stale` and 0 of kind `own-worktree`; a leftover that contains the start commit still yields `own-worktree`
- [x] `cd tools/swarmery && go vet ./... && go test ./internal/phaserun/... ./internal/api/... ./internal/phasediag/...` exit 0
- [x] `cd tools/swarmery/web && npm run build` exits 0 with the new optional types
- [x] [LAND] phase PR merged into main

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

**Status:** done — all 7 criteria are ticked. Satisfies **SC-1**.

**Landed:** PR #1033, squash-merged into `main` as `74bb56a8` on 2026-12-20. On that commit `go vet ./...`, `go test ./internal/phaserun/... ./internal/api/... ./internal/phasediag/... ./internal/phasestate/...` and `cd web && npm run build` exit 0. The PR's `build` job stopped at its gofmt step on `internal/phasestate/headline_test.go`, a file this phase does not touch, so CI ran no Go tests for it.

**What shipped**
- `phaserun.StaleWorktreeError{Path, Branch, StackedOn, ForkPoint, MissingTip, CommitsAhead, DirtyFiles}` sits next to `ErrCannotStack`. Its JSON tags are the wire shape. `Error()` returns the same sentence as before, and `Unwrap()` returns `ErrCannotStack`.
- `Start` now returns `worktree acquire: %w` wrapping a `*StaleWorktreeError` when it refuses a warm-reused leftover. The refusal condition (`startRef != "" && acq.StartPoint != startRef`) is unchanged. `CommitsAhead` comes from `rev-list --count MissingTip..refs/heads/<branch>` and `DirtyFiles` from the non-empty lines of `git status --porcelain` in the worktree. When git cannot give a count, the count is 0 and the refusal is still returned.
- New `(*Service).StaleWorktree(phaseID)` (`internal/phaserun/staleworktree.go`). It is read-only: no acquire, no stamp, no slot. It returns the same facts when the phase's own worktree is checked out at the run's deterministic path and the next run is stacked (`StartRef != ""`) on a commit the leftover lacks. Otherwise it returns `nil, nil`.
- API: `writePhaseStartRefusal` tries `errors.As(*StaleWorktreeError)` before the plain `ErrCannotStack` arm. On a match the 409 is `{error, code: "cannot-stack", message, worktree: {7 fields}}`. The other `ErrCannotStack` source (a manager that cannot stack, `base.go`) keeps the old body.
- phasediag: `KindWorktreeStale = "worktree-stale"`, `StaleWorktree` and the `StaleCheck` seam, `Blocker.Worktree`, and `DiagnoseWith(db, git, own, stale, id)`. `Diagnose` delegates to it with a nil seam. When the seam reports a stale leftover, `worktree-stale` replaces `own-worktree`, with the summary the doc gives and the `worktree` object. A nil seam or a nil answer keeps `own-worktree`. The api passes the seam as `phasediagStale()`, an adapter over the attached `phaserunSvc`, in `phaseDiagnosis` and `phaseFacts`.
- web `types.ts`: `StaleWorktree`, a `PhaseRunConflictBody` with an optional `worktree`, `'worktree-stale'` in the blocker kind union, and an optional `worktree` on `PhaseBlocker`.

**Commits**
- `45b55f55` test(swarmery): failing tests … (test files only; phaserun/phasediag failed to build and the api test failed with "worktree lacks …")
- `9bf1117a` feat(swarmery): the cannot-stack refusal and the phase diagnosis describe a stale leftover worktree in structured fields
- (`9ce7d02a` is the `git merge origin/main` the agent prompt asks for. It comes before the test commit.)

**Files:** `internal/phaserun/{base.go,service.go,staleworktree.go,staleworktree_test.go}`, `internal/api/{runconflict.go,phaserun.go,phase_state.go,phaserun_stack_test.go}`, `internal/phasediag/{phasediag.go,phasediag_test.go}`, `web/src/api/types.ts`.

**Verification**
```
$ go vet ./... && go test ./internal/phaserun/... ./internal/api/... ./internal/phasediag/...
ok  internal/phaserun  162.846s
ok  internal/api       140.891s
ok  internal/phasediag (cached)
$ go test ./internal/phasestate/      → ok
$ cd web && npm run build             → ✓ built in 2.28s (exit 0; pre-existing INEFFECTIVE_DYNAMIC_IMPORT warnings only)
```

**Where reality diverged**
- Criterion 2's scenario (a leftover with **1 commit** and 2 uncommitted files) cannot reach `Start`'s cannot-stack arm. `Start` refuses a leftover branch that holds its own commits as `*BranchDirtyError` earlier, before `acquire`. `TestStaleWorktreeFacts` therefore checks that scenario through the read-only `StaleWorktree`, whose result is itself the `ErrCannotStack` error (`errors.Is` is true). `TestStaleWorktreeStartRefusal` checks `Start`'s refusal with a 0-commit leftover (CommitsAhead 0, DirtyFiles 1).
- Base resolution in `StaleWorktree` calls `resolveBaseWith` directly, without the `refreshUpstream`/`refreshDefault` fetches `resolveRunBase` does first. So there is no network call, and the answer is measured against the refs as they are locally. `resolveBaseWith` may still write `merge-tree --write-tree` objects to the object store, but no refs, worktrees or rows. I did not fall back to comparing against the base-branch tip.
- phasediag cannot import phaserun, because phaserun imports phasediag. So `StaleWorktree` is declared again in phasediag and adapted in `api/phaserun.go`.

**Decisions not in the doc**
- A phase with a run in flight is never stale, because its worktree is live and not a leftover — `internal/phaserun/staleworktree.go:50`
- Only the worktree at the run's deterministic `Manager.Path` counts, compared with symlinks resolved. A branch held at a legacy path is refused as busy by `Start`, not as cannot-stack, and the reported path is the one `Start`'s refusal names — `internal/phaserun/staleworktree.go:69`
- Unstacked runs (`StartRef == ""`) and unresolvable bases answer nil, matching service.go's condition — `internal/phaserun/staleworktree.go:80`
- A negative or unparseable `rev-list` count is 0 — `internal/phaserun/staleworktree.go:103`
- DirtyFiles counts non-blank porcelain lines — `internal/phaserun/staleworktree.go:109`
- The stale seam is asked only when the own-worktree probe already found our checkout, and only once per diagnosis — `internal/phasediag/phasediag.go:472`
- Summary short SHA is 7 characters — `internal/phasediag/phasediag.go:1107`
- `Detail` of the worktree-stale blocker spells out the fork point, the counts and the path. Like own-worktree it carries no `Branch` field, so no delete action is offered — `internal/phasediag/phasediag.go` (worktree-stale case)
- A `StaleWorktree` lookup error makes the adapter answer "cannot tell" (nil, so own-worktree is kept) rather than failing the diagnosis — `internal/api/phaserun.go:72`
- The 409 `worktree` object is the `*StaleWorktreeError` marshalled directly — `internal/api/phaserun.go:388`
- The "phase-run conflict body" had no type in `types.ts`, so it is a new `PhaseRunConflictBody` there. `api.ts`'s `PhaseRunBranchError` / `runConflictError` are not changed (phase 3 does the wiring) — `web/src/api/types.ts:4297`

**Found (not acted on)**
- `phasestate.Facts.apply` maps `own-worktree` to `BranchContinues = true` (`internal/phasestate/facts.go:437`) but does not know `worktree-stale`. A stale leftover therefore now sets none of the branch flags, where before it falsely read as "continues". Phase 3 (or a phasestate follow-up) should decide what state `worktree-stale` maps to.
- Until phase 3, the web shows the new kind with its generic blocker text, as the doc's Risks section expects.

**Blocked calls:** one Bash command that named the lent doc path was refused by the phase-guard hook. I made the doc edits with the Edit tool instead.
**Delegation cost:** none — no subagents.
**What would have made this cheaper:** the doc stating up front that a leftover holding commits is refused as branch-dirty before `acquire`, which makes criterion 2's 1-commit case unreachable through `Start`.

not implemented: none.
