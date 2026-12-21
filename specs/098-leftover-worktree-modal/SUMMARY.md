# Leftover worktree of an interrupted run — Summary

**Status: shipped.** 3/3 phases, SC-1…SC-4 met, 2026-12-21. Merged as #1033 (phase 1) and #1068 (phases 2 and 3). The README's `[MANUAL]` check (reproduce on a scratch plan and try both actions) is still the operator's.

## What shipped

- **The refusal and the diagnosis carry facts (phase 1).** A run refused with `cannot-stack` over a leftover worktree answers 409 with a `worktree` object (`path`, `branch`, `stackedOn`, `forkPoint`, `missingTip`, `commitsAhead`, `dirtyFiles`). The phase diagnosis reports a `worktree-stale` blocker with the same facts, instead of the `own-worktree` blocker that promised a retry would continue.
- **The daemon resolves it (phase 2).** `POST /api/epics/{taskId}/phases/{phaseId}/worktree/resolve`. `continue` turns the uncommitted files into one `wip:` commit (the worktree manager's own placed paths left out, hooks on) and merges the missing commit in. A conflict is aborted and answered 409 `merge-conflict` with the files, and the `wip:` commit is kept. `discard` with `confirm` equal to the branch name removes the worktree and deletes the branch. Both hold the phase's run slot and never start a run. The route is local-origin only and has no link route, so an orchestrator cannot call it.
- **The modal (phase 3).** `PhaseWorktreeStaleModal` says in uk/en what blocks the run and shows the counts, with «Продовжити з цієї роботи» and «Почати з нуля». The second one asks for an explicit tick first, then lists what is lost. It opens from a refused run on the Plans page, which retries the same run after a resolve. It also opens from a new `worktree-stale` line with «Розібратися» under the phase state block.

## Per-phase

| # | Phase | Landed | Notes |
|---|-------|--------|-------|
| 1 | The refusal and the diagnosis carry the leftover worktree's facts | #1033 | a leftover with its own commits is refused as branch-dirty before acquire, so the 1-commit case is tested through `StaleWorktree` |
| 2 | The daemon resolves a leftover worktree: continue or discard | #1068 | ran in a cloud session; the stale check was split so the resolve can hold the slot itself |
| 3 | The modal: what blocks the run and the two actions | #1068 | no shared renderer of diagnosis blockers exists, so the line is its own component, like `OrphanBranches` |

## Left open

- `[MANUAL]`: reproduce on a scratch plan (interrupt a run, move `main`, press run) and confirm both actions.
- `internal/phasestate` does not map `worktree-stale`. The state block's headline says nothing about the leftover; only the new line under it does.
- Next waves from the README: the Needs you page item, and the orchestrator skill raising this refusal as one operator question.
