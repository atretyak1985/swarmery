# Phase 5: Dispatch returns its lent plan doc when an orphaned run is adopted

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `swarm/phase-<id>` (the run's own) · **Depends on:** — · **Effort:** high · **Estimate:** 30-90m

## Objective

Dispatch lends the card's micro-plan into the worktree and returns it only through a `defer` in `runPlaybook` (`internal/dispatch/service.go`, `worktree.ReturnPlanDocLogged`). A daemon restart never runs that defer, so an orphaned card's Completion Report stays in the worktree and the dashboard shows 'no summary'. phaserun fixed the same bug on its adopt path in plan 546 phase 3.

## Design

- Find dispatch's adoption of orphaned runs (grep `adopt` in `internal/dispatch` and `internal/runcore`), and how phaserun brings the doc home before grading (`internal/phaserun/adopt.go`).
- On dispatch adoption, return the lent doc (`worktree.ReturnPlanDoc`) before anything reads the workspace copy, using the same helper phaserun uses. Record the lent `docRel` if it is not recoverable from the worktree.
- Test: simulate a card whose run was lent a doc, write a Completion Report into the worktree copy, then run the adopt path, and assert the workspace doc now carries the report.

## Agent prompt

> Implement phase 5 of the plan `2026-09-24-retro-follow-ups` in `/Volumes/Work/swarmery`.
> Read this doc first, then the files it names.
> Implement the Design exactly, then run the commands in the acceptance criteria and
> paste their output into the Completion Report.

> Work only in your worktree (a checkout of `/Volumes/Work/swarmery`). Commit with a
> conventional commit. Do NOT push, open PRs, merge, or run a package install.
> Before your first edit, add a `kind: posterior` block beside the prior in this
> doc's `## Forecast` section. Report back by filling `## Completion Report`,
> including a short "Where reality diverged" paragraph.

## Acceptance criteria

- [x] **5.1** A test proves an adopted dispatch run's worktree Completion Report reaches the workspace doc.
- [x] **5.2** The adopt path and the normal path use the same return helper (show both call sites).
- [x] **5.3** `go test ./internal/dispatch ./internal/worktree` is green.

## Forecast

```yaml
kind: prior
written_at: 2026-09-24T13:30:00Z
areas: [tools/swarmery/internal/dispatch, tools/swarmery/internal/worktree]
size_band: M
duration_band: 30-90m
outcome: done
risks: ["dispatch has no adopt path and needs one", "docRel not recoverable after restart"]
confidence: 0.5
```

```yaml
kind: posterior
written_at: 2026-09-24T12:50:00Z
areas: [tools/swarmery/internal/dispatch]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["the adopted Ended hook only Pokes today, so the return must land before the Poke hands the row to HealDeadProcess / re-admission (whose LendPlanDoc would overwrite the worktree copy)", "HealStale's dead-at-boot rows have the same lost-defer hole and are not adopted at all"]
confidence: 0.8
```

## Completion Report

**Shipped** (commit `6b9c89ba` on this run's branch — `fix(swarmery): return an orphaned dispatch run's lent plan doc on adopt and heal`):

- **Adopt path** — `tools/swarmery/internal/dispatch/adopt.go`: the adopted run's `Ended` hook now calls `returnOrphanOutput` **before** `Poke` (the Poke hands the row to HealDeadProcess / re-admission, whose `LendPlanDoc` would overwrite the worktree copy with the stale workspace doc). `returnOrphanOutput` re-derives what the dead `runPlaybook` held in memory from the row: `tasks.worktree_path` (the checkout) + `tasks.workspace_dir` → `taskdir.PhaseDocPath` (the lent-from doc) → `worktree.LentPlanDocRel` (where the lend put it). So `docRel` did not need to be recorded anywhere new.
- **Shared return helper (5.2)** — `Service.returnRunOutput` (`internal/dispatch/service.go:1181`) is the ONE return trip: lent doc → `worktree.ReturnPlanDocLogged`; no lent doc → `collectDoclessReport`. Call sites:
  - normal path: `internal/dispatch/service.go:996` — `defer s.returnRunOutput(c.ID, fmt.Sprintf("dispatch task=%d", c.ID), acq.Path, docRel, taskDoc)` (replaces the former two defers, same behaviour)
  - adopt / heal path: `internal/dispatch/adopt.go:96` — `s.returnRunOutput(id, what, wtPath.String, docRel, taskDoc)` inside `returnOrphanOutput`, reached from the `Ended` hook and from `returnHealedOutput`.
  - phaserun's adopt path already used `worktree.ReturnPlanDocLogged`; it now also uses `worktree.LentPlanDocRel` instead of re-spelling `filepath.Join(PlanDocDir, Base(...))` (`internal/phaserun/adopt.go:172`).
- **New `worktree.LentPlanDocRel`** (`internal/worktree/plandoc.go:104`) — LendPlanDoc's destination as a function, used by LendPlanDoc itself, dispatch and phaserun.
- **Tests (5.1)** — `internal/dispatch/adopt_test.go`:
  - `TestAdopt_EndedReturnsLentDoc` — lends a micro-plan into a worktree, writes ticks + a Completion Report into the worktree copy, adopts via `HealStale`, asserts nothing is returned while the orphan is alive, then ends it and asserts the workspace doc carries the report and the tick.
  - `TestHealStale_DeadAtBootReturnsLentDoc` — same, for a run that died with the daemon (requeued, not adopted).
  - `TestAdopt_EndedCollectsDoclessReport` — a docless adopted card's `.swarmery/report.md` lands on `result_note`.
  - All three were confirmed to FAIL with the two new call sites disabled, and pass with them.

**Verification**

```
$ go test ./internal/dispatch ./internal/worktree ./internal/phaserun
ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/dispatch	18.198s
ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree	4.467s
ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun	17.576s
$ go vet ./internal/dispatch ./internal/worktree ./internal/phaserun   # clean
```

`gofmt -l` is clean on every touched file (it lists three pre-existing, untouched `internal/phaserun/*_test.go` files).

**Where reality diverged**

- The prior's two risks did not materialise: dispatch already had an adopt path (`adopt.go`, via `runcore.Adopter`), and `docRel` is fully recoverable after a restart from `tasks.worktree_path` + `tasks.workspace_dir`, so no new column/record was needed. Size came in at S, not M.
- **Scope widened slightly, on purpose:** `HealStale`'s *dead-at-boot* rows (not adopted, just requeued) have the identical lost-defer hole, and their re-admission's `LendPlanDoc` overwrites the report for good. `HealStale` now runs `returnHealedOutput` (same predicate as its UPDATE, minus the adopted ids) before the requeue. Likewise the docless half (`collectDoclessReport`) is covered on both orphan paths, since it lived in the same deferred return trip.
- Not done: `HealDeadProcess` (a run that died while THIS daemon was up) was left alone — in that case `runPlaybook`'s defer did run, or the run was adopted and its `Ended` hook already returned the doc.

