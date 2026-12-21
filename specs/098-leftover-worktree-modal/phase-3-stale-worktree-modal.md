# Phase 3 — The modal: what blocks the run and the two actions
Status: Done
**Covers:** SC-4
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 1, 2 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** medium
**Quality:** standard — one new modal over existing data, with component tests

## In plain words

Демон уже вміє і пояснити, що заважає запуску, і виправити це, але оператор цього не бачить: дашборд досі показує сирий рядок помилки. Ця фаза додає вікно, яке відкривається, коли запуск фази відхилено через дерево від обірваного запуску. У вікні простими словами сказано, що сталося, скільки там комітів і незбережених файлів, і є дві кнопки: продовжити з цієї роботи або почати з нуля. Друга кнопка спершу показує, що саме зникне, і просить підтвердження. Після будь-якої з дій запуск повторюється сам. Те саме вікно відкривається з рядка блокера на сторінці фази, ще до натискання запуску.

## Goal

A `cannot-stack` refusal with a `worktree` object, and the `worktree-stale` blocker, both open `PhaseWorktreeStaleModal` with the two actions wired to phase 2's endpoint.

## Out of scope

- No change to the daemon.
- No change to the Needs you page (README, Next waves).
- No redesign of the phase page: one button on the existing blocker line, nothing else moves.
- `PlanUncommittedModal` and `PlanBranchDirtyModal` keep their behaviour.

## Files to Create / Files to Modify

- Create `tools/swarmery/web/src/components/PhaseWorktreeStaleModal.tsx` + `PhaseWorktreeStaleModal.test.tsx` — same shell, focus handling and button styles as `PlanUncommittedModal.tsx`. Props: `worktree: StaleWorktree`, `phaseName`, `onResolved(): void` (the caller retries the run), `onClose()`.
- Modify `tools/swarmery/web/src/api.ts` — `PhaseRunBranchError` gains `worktree?: StaleWorktree` (copied from the 409 body where the other fields are); `resolveStaleWorktree(taskId, phaseId, body)` posting to phase 2's endpoint and throwing an error that keeps `code` and `files`.
- Modify `tools/swarmery/web/src/pages/Plans.tsx` — in the `runEpicPhase` catch: `code === 'cannot-stack'` with `worktree` present opens the modal with a `retry` that repeats the same run call, the way `showUncommitted` does for a plan run. Without `worktree` (an older daemon) the message is shown as today.
- Modify `tools/swarmery/web/src/pages/plans/PhaseStateBlock.tsx` (or the component that renders blockers after plan 001's phase 9; follow the code) — a `worktree-stale` blocker gets a «Розібратися» button that opens the same modal; its `retry` starts the phase run with the page's current run options.
- Modify `tools/swarmery/web/src/locales/en/shared.po` + `uk/shared.po` (and `plans.po` for the blocker button).

## Implementation Details

Copy (uk; en mirrors it):

- Title: «Лишилося дерево від попереднього запуску»
- Body: «Попередній запуск цієї фази обірвався і лишив робоче дерево. Відтоді гілка `<stackedOn>` пішла далі, тому новий запуск не може стартувати, поки дерево не оновлено або не прибрано.»
- Facts, mono: `<branch>` · «коміти: N» · «незбережені файли: M» · «бракує коміту `<missingTip, 8 chars>`» · the path, selectable.
- Primary: «Продовжити з цієї роботи», with the line under it: «Незбережені файли стануть комітом у гілці фази, туди вливається `<stackedOn>`. Нічого не втрачається.»
- Danger: «Почати з нуля», with: «Дерево і гілка видаляються разом з N комітами і M файлами.» It opens a second step with a checkbox «Так, видалити цю роботу»; only then the red button is enabled. The client sends `confirm: worktree.branch`.
- `merge-conflict`: the modal stays open and lists the files under «Злиття не вдалося: конфлікт у файлах», with «Розв'яжіть його в дереві вручну або почніть з нуля». The primary button is disabled, the danger one stays.
- Any other error: its message in the modal, both buttons enabled again.
- While a request is in flight both buttons are disabled and the pressed one shows a spinner.

After a 200 the modal closes and calls `onResolved`.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, branch swarm/phase-<id>. First `git fetch origin main && git merge origin/main` (a merge, never a rebase) so phases 1 and 2 are in.
Read first: CLAUDE.md, specs/098-leftover-worktree-modal/README.md and spec.md (SC-4), this doc.
Then read the code you will change or copy from: tools/swarmery/web/src/components/PlanUncommittedModal.tsx and its test (the pattern to follow), web/src/pages/Plans.tsx (the runEpicPhase catch and showUncommitted), web/src/api.ts (PhaseRunBranchError and how the 409 body is turned into it), web/src/pages/plans/PhaseStateBlock.tsx and wherever PhaseBlocker kinds are rendered, web/src/api/types.ts (StaleWorktree from phase 1, the resolve types from phase 2).
Tasks: do the Files and Implementation sections of this doc. Tests first, committed alone and failing. Tag tests with SC-4 in a comment. Every new string gets a uk translation.
Verify:
  cd tools/swarmery/web && npm test && npm run build && npm run i18n:check && npx biome lint src
TICK CONTRACT: at start flip Status to In progress. The first commit holds only the new/changed test files and they fail (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Never tick [LAND] or [MANUAL]. When the last executable box is ticked, fill ## Completion Report: what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper, Decisions not in the doc (- <what> — <file>:<line>).
Report back: the verify output and the Completion Report.
```

## Dependencies

Phase 1 (the `worktree` object and the blocker kind), phase 2 (the endpoint).

## Acceptance Criteria

- [x] First commit holds only test files, and `cd tools/swarmery/web && npx vitest run src/components/PhaseWorktreeStaleModal.test.tsx` fails on it
- [x] `npx vitest run src/components/PhaseWorktreeStaleModal.test.tsx` passes: the modal renders the branch, `коміти: 1`, `незбережені файли: 8` and the 8-character missing commit; «Продовжити з цієї роботи» posts `{"action":"continue"}` and calls `onResolved` 1 time on 200
- [x] the same file passes: «Почати з нуля» posts nothing until the checkbox is ticked, then posts `{"action":"discard","confirm":"<branch>"}`; a 409 `merge-conflict` keeps the modal open, lists the returned files and disables the primary button
- [x] `npx vitest run src/pages/Plans` passes with a new case: a refused `runEpicPhase` with `code: 'cannot-stack'` and a `worktree` object opens the modal, and `onResolved` calls `runEpicPhase` a 2nd time with the same arguments; the same refusal without `worktree` shows the message and no modal
- [x] a component test of the blocker line passes: a `worktree-stale` blocker renders the «Розібратися» button and clicking it opens the modal; an `own-worktree` blocker renders no such button
- [x] `cd tools/swarmery/web && npm test && npm run build && npm run i18n:check && npx biome lint src` exit 0
- [x] [LAND] phase PR merged into main

## Risks

- Blast radius: 4 call sites in `web/src` — `tools/swarmery/web/src/pages/Plans.tsx:387`, `tools/swarmery/web/src/pages/Plans.tsx:452`, `tools/swarmery/web/src/pages/Plans.tsx:472`, `tools/swarmery/web/src/api.ts:2858` read `PhaseRunBranchError` (sources: rg)
- Plan 001 phases 9–15 are moving the phase page's header, blocker line and `Plans.tsx` wiring: merge `origin/main` first and attach the button to wherever blockers are rendered then, not to the file name written here.
- `src/i18n/literals.test.ts` fails on an untranslated string: every string above needs its `uk` entry.

## Notes

Test globs are not in the guard: this phase writes and changes `.test.tsx` files.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
  - "tools/swarmery/internal/**/*.go"
  - "tools/swarmery/cmd/**/*.go"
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
areas: [tools/swarmery/web/src/components, tools/swarmery/web/src/pages, tools/swarmery/web/src/locales]
files: [tools/swarmery/web/src/components/PhaseWorktreeStaleModal.tsx, tools/swarmery/web/src/api.ts, tools/swarmery/web/src/pages/Plans.tsx, tools/swarmery/web/src/pages/plans/PhaseStateBlock.tsx, tools/swarmery/web/src/locales/uk/shared.po, tools/swarmery/web/src/locales/en/shared.po]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["the blocker line may have moved by the time this runs (plan 001)", "Plans.tsx run wiring differs between the modal entry and the direct run"]
confidence: 0.6
```

## Completion Report

**Status:** done — all criteria are ticked. Satisfies **SC-4**.

**Landed:** PR #1068, squash-merged into `main` as `af76ae0d` on 2026-12-21 by the operator, with every CI job green on its head `2f8400d2` (build, validate, agent-evals, mods, secret-scan, CodeQL).

**How it ran:** in the same cloud session and PR as phase 2 (branch `claude/project-thread-w4alx8`).

**What shipped**
- `web/src/components/PhaseWorktreeStaleModal.tsx`: title «Лишилося дерево від попереднього запуску», the body sentence with `stackedOn`, the facts in mono (branch · «коміти: N» · «незбережені файли: M» · «бракує коміту <8 chars>» · the selectable path), «Продовжити з цієї роботи» with its line, «Почати з нуля» with its line opening a second step (what goes, the checkbox «Так, видалити цю роботу», the red «Видалити і почати знову» enabled only when ticked, «Назад»). `merge-conflict` keeps the modal open with «Злиття не вдалося: конфлікт у файлах», the files and «Розв'яжіть його в дереві вручну або почніть з нуля», and disables the primary button. Any other error shows its message and re-enables both. The pressed button spins and both are disabled while the request runs; Escape and the backdrop close it only when idle.
- `web/src/api.ts`: `PhaseRunBranchError.worktree` (copied from a `cannot-stack` 409 in `runConflictError`), `resolveStaleWorktree(taskId, phaseId, body)` throwing a `ResolveWorktreeError` that keeps `code` and `files`.
- `web/src/pages/Plans.tsx`: in `startRun`'s catch, `cannot-stack` with `worktree` opens the modal; `onResolved` calls the same `startRun(taskId, phaseId, force)` again. Without `worktree` the strip shows the message as before.
- `web/src/pages/plans/StaleWorktreeBlocker.tsx`, mounted in `PhaseDetailPanel` under `PhaseStateBlock`: for a phase whose run state is failed, blocked or partial it reads the diagnosis, and a `worktree-stale` blocker renders one line with «Розібратися», which opens the same modal; after a resolve it calls the panel's `onRetry`.
- uk + en entries in `locales/{en,uk}/{shared,plans}.po`.

**Commits**
- `1b081eb` test(web): the modal, its Plans retry and the blocker line — tests only; 3 files failed (the modal and the blocker did not exist; the Plans case found no dialog), the "no worktree ⇒ no modal" case passed as it should
- `958af41` feat(web): the leftover-worktree modal

**Verification**
```
$ npx vitest run src/components/PhaseWorktreeStaleModal.test.tsx src/pages/Plans.staleWorktree.test.tsx src/pages/plans/StaleWorktreeBlocker.test.tsx
      Tests  11 passed (11)
$ npm test            → Test Files 276 passed (276), Tests 2826 passed (2826)
$ npm run build       → ✓ built (exit 0; pre-existing INEFFECTIVE_DYNAMIC_IMPORT warning only)
$ npm run i18n:check  → exit 0, uk missing 0 in every catalog
$ npx biome lint src  → exit 0
$ cd tools/swarmery && make build → exit 0
```

**Where reality diverged**
- There is no single place that renders the diagnosis blockers: `PhaseStateBlock` renders the phase *state* (`internal/phasestate`), which does not know `worktree-stale`. So the blocker line is its own small component that reads the diagnosis, the way `OrphanBranches` does, placed under the state block. Nothing else on the page moved.
- The blocker's retry is the panel's existing `onRetry`, which opens the "how should this phase run?" dialog with the page's current model and effort, instead of starting the run without asking.
- The English source for the button is "Sort it out" (uk «Розібратися»), because "Resolve" already exists in the catalogs with other meanings.

**Decisions not in the doc**
- The diagnosis is fetched only for failed, blocked or partial phases — `web/src/pages/plans/StaleWorktreeBlocker.tsx` (`ASKED`)
- The modal's retry reaches the current `startRun` through a ref — `web/src/pages/Plans.tsx` (`startRunRef`)
- The danger line keeps the doc's wording without plural forms («разом з 1 комітами») — `web/src/components/PhaseWorktreeStaleModal.tsx`

**Found (not acted on)**
- `internal/phasestate` still maps nothing for `worktree-stale` (phase 1's report noted it): the state block's headline for such a phase says nothing about the leftover; only the new line does.

**Blocked calls:** none. **Delegation cost:** none — no subagents.
**What would have made this cheaper:** the doc naming where diagnosis blockers are rendered today (nowhere but `OrphanBranches`).
