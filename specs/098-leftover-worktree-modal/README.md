# Leftover worktree of an interrupted run: say what blocks the phase and offer the fix
**Started:** 2026-12-20 · **Status:** active

## In plain words

Коли запуск фази обривається (ліміт витрат, рестарт демона), від нього лишається робоче дерево з незавершеною роботою. Якщо основна гілка за цей час пішла далі, наступний запуск цієї фази демон відхиляє, а дашборд показує лише довгий англійський рядок помилки і жодної кнопки. Оператор мусить сам здогадатися, що треба зайти в те дерево, закомітити роботу і влити свіжу основну гілку. Після цього плану сторінка фази заздалегідь каже, що лишилося дерево від попереднього запуску, а спроба запуску відкриває вікно з поясненням: що саме блокує, скільки там комітів і незбережених файлів. У вікні дві дії: продовжити з цієї роботи або почати з нуля. Робота поділена на три частини: демон описує ситуацію окремими полями, демон уміє сам її розв'язати, дашборд показує вікно. Головний ризик — дія «почати з нуля» знищує роботу, тому вона вимагає окремого підтвердження.

## Objective

A phase run refused with `cannot-stack` (a leftover worktree of the phase forks earlier than the commit the run must start on) becomes a state the operator resolves from the dashboard in one click, instead of a raw error string and manual git.

Observed on plan 001 phase 9 (2026-12-19/20): the run died on a spend limit, the worktree kept 1 commit and 8 uncommitted files, `main` moved one commit, and three restarts in a row were refused with the same 409 while the phase's diagnosis kept saying «retrying continues it».

## Architecture decisions

- **D-1 — The refusal carries facts, not only a sentence.** `tools/swarmery/internal/phaserun/service.go` (the check after `acquire`, today a `fmt.Errorf` around `ErrCannotStack`) returns a typed `*StaleWorktreeError` that still unwraps to `ErrCannotStack`. `tools/swarmery/internal/api/runconflict.go` `writeStackRefusal` adds a `worktree` object to the 409: `path`, `branch`, `stackedOn`, `forkPoint`, `missingTip`, `commitsAhead`, `dirtyFiles`. `message` stays for older clients.
- **D-2 — The diagnosis stops promising a retry that will be refused.** `tools/swarmery/internal/phasediag/phasediag.go` gains `KindWorktreeStale = "worktree-stale"`, reported instead of `own-worktree` when the leftover worktree does not contain the commit the next run would start on. Same facts as D-1 in the blocker.
- **D-3 — The daemon performs the fix, on the operator's click only.** New `POST /api/epics/{taskId}/phases/{phaseId}/worktree/resolve` (`requireLocalOrigin`) with `action: continue | discard`, implemented in a new `tools/swarmery/internal/phaserun/staleworktree.go`. It never starts a run: the client retries the run it was refused.
- **D-4 — `continue` keeps everything.** It commits the worktree's uncommitted files as one `wip:` commit under the repository's own git identity, then merges `missingTip` into the phase branch (a merge, never a rebase). A conflicting merge is aborted and answered 409 `merge-conflict` with the file list; the `wip:` commit stays.
- **D-5 — `discard` destroys work and says so.** It needs `confirm` equal to the branch name, removes the worktree and deletes the branch, and answers what it discarded. The modal lists the commits and files first.
- **D-6 — One modal, two entry points.** New `tools/swarmery/web/src/components/PhaseWorktreeStaleModal.tsx`, shaped like `PlanUncommittedModal.tsx`. It opens from the refused run in `tools/swarmery/web/src/pages/Plans.tsx` (the `runEpicPhase` catch) and from the `worktree-stale` blocker on the phase page.
- **D-7 — Autopilot never resolves it.** The endpoint is local-origin only and has no link route; an orchestrated run that meets the refusal still stops and reports.

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | The refusal and the diagnosis carry the leftover worktree's facts | `phase-1-stale-worktree-facts.md` | — |
| 2 | The daemon resolves a leftover worktree: continue or discard | `phase-2-resolve-endpoint.md` | 1 |
| 3 | The modal: what blocks the run and the two actions | `phase-3-stale-worktree-modal.md` | 1, 2 |

Critical path: 1 → 2 → 3. Nothing runs in parallel.

## Risks

- `discard` is the one destructive action in the plan: it is guarded by the branch-name confirmation (D-5), refused while a run holds the phase's slot, and covered by a test that a wrong `confirm` deletes nothing.
- `continue` commits files nobody reviewed. They go to the phase's run branch only, the next run's review and verify stages still grade them, and the commit subject starts with `wip:` so it is recognisable.
- Plan 001 (phases 9–15) is rewriting `PhasePanel.tsx`, `PhaseDetailPanel.tsx` and `Plans.tsx`. Phase 3 here touches `Plans.tsx` and the blocker line; it merges `origin/main` first and keeps its change to the run-failure handler and one button.
- The start commit of a future run is known only to base resolution in `phaserun`. If phase 1 cannot ask for it without side effects, the diagnosis compares against the base branch tip and the report says so (the 409 itself is always exact).

## Definition of Done

- All three phases done; `cd tools/swarmery && make build && make test` and `cd tools/swarmery/web && npm test` green.
- A phase with a stale leftover worktree shows the `worktree-stale` blocker, the run button opens the modal, «Продовжити з цієї роботи» makes the next run start, and «Почати з нуля» removes the worktree and the branch.
- [MANUAL] the operator reproduces the case on a scratch plan (interrupt a run, move `main`, press run) and confirms both actions.

## Next waves

- The Needs you page lists a `worktree-stale` phase as an item that blocks work, with the same two actions.
- `plugins/core/skills/run-plan/resources/daemon-orchestration.md` tells the orchestrator to raise this refusal as one operator question instead of repeating the run in later sessions (a plugin change, with its semver bump).

## Constitution check

- C-1 Vendor neutrality — complies: only `tools/swarmery/**` and `specs/` change, nothing under `plugins/**`.
- C-2 Graduation rule — complies: no plugin components added or moved.
- C-3 Template resolution — complies: no templates involved.
- C-4 Plugin semver — complies: no plugin changes, so no bump (the orchestrator change is deferred to Next waves).
- C-5 Operator gates — complies: the commit, the merge and the deletion happen only on the operator's click in the modal (D-3, D-7); each phase lands through a PR the operator merges.
- C-6 Plans in specs/ — complies: this plan lives in `specs/098-leftover-worktree-modal/`.

## Artifacts

- `spec.md` — SC-1…SC-4.
- `manifest.json` — the phase DAG.
