# Spec — leftover worktree of an interrupted run

## Why

A phase run that dies mid-way leaves its worktree behind, on purpose: it may hold the only copy of the work. When the commit the next run must start on has moved since, the daemon refuses every restart with 409 `cannot-stack`. The dashboard has no handling for that code, so the operator sees one long English sentence, no facts and no action, and the phase's diagnosis keeps saying that a retry continues the work. The fix is three git commands in a directory the operator has to find by reading the error.

## What

The refusal and the diagnosis describe the leftover worktree in fields. The daemon can resolve it in the two ways an operator would by hand. The dashboard shows a modal that explains the block in plain language and offers both.

## Acceptance criteria

- [x] **SC-1** — A phase run refused with `cannot-stack` over a leftover worktree answers 409 with a `worktree` object (`path`, `branch`, `stackedOn`, `forkPoint`, `missingTip`, `commitsAhead`, `dirtyFiles`), and the phase's diagnosis reports a `worktree-stale` blocker with the same facts instead of `own-worktree`.
- [x] **SC-2** — `POST …/worktree/resolve` with `action: continue` commits the worktree's uncommitted files as one `wip:` commit, merges the missing commit into the phase branch, and the next run of the phase is no longer refused; a conflicting merge is aborted and answered 409 `merge-conflict` with the conflicting files, losing nothing.
- [x] **SC-3** — `POST …/worktree/resolve` with `action: discard` and `confirm` equal to the branch name removes the worktree and deletes the branch; any other `confirm` changes nothing; either action is refused while a run is in flight for the phase.
- [x] **SC-4** — The dashboard opens a modal on that refusal and from the `worktree-stale` blocker: it says in Ukrainian and English what blocks the run, shows the commit and uncommitted-file counts, and offers «Продовжити з цієї роботи» (resolves, then retries the refused run) and «Почати з нуля» (asks for confirmation, lists what is lost, then retries).
