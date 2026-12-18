# Phase 2 — Task modal → TaskBrief / RunConfig / RunLog / TaskActions

**Depends on:** 0
**Covers:** DoD 5, 6

## Goal

Розбити `TaskModal.tsx` (688 рядків) на чотири компоненти. Задача, що не бігла, відкривається без скролу, без рядків `—`, без сирого `queued`. Review loop (Re-verify / Land / Re-run with feedback / Discard, `TaskModal.tsx:490-601`) зберігається без змін в API-викликах.

## Files to create / modify

- `web/src/workspace/TaskModal.tsx` — обгортка з вкладками (≤ 150 рядків).
- `web/src/workspace/task/TaskBrief.tsx` — title, prompt як «що треба» (редагований, autosize до 6 рядків, далі скрол), блок «Джерело» (цитата `source.quote`, лінк на сесію/хід, файли `source.files`), labels read-only (редагуються в NewTaskModal — так є зараз).
- `web/src/workspace/task/RunConfig.tsx` — згорнутий рядок: `standard · sonnet (з playbook) · без агента`; розгорнуто: playbook (з `PlaybookPicker`), agent (`AgentPicker`), `advanced`: model, priority, file scope, dependencies (з `TaskFields.tsx`). Текст-підказка: «playbook задає стейджі й permission mode; model перекриває модель playbook; agent додає персону `@agent:` до промпту кожного стейджу».
- `web/src/workspace/task/RunLog.tsx` — вкладка, є лише якщо `branch || worktreePath || retryCount || verifyVerdict || dispatchError || dispatchedPrompt`: stateLabel, branch, worktree, start point, retries (тільки > 0), dispatch error, verdict + detail, `dispatchedPrompt` (згорнуто), `TaskDiff`.
- `web/src/workspace/task/TaskActions.tsx` — primary по лейну: Inbox → Run; Queued → Pause; Running → Pause / Stop; Review → Review (розгортає Land / Re-run / Discard / Re-verify); Done → Archive. Решта (Move to…, Archive, Delete, Resume) у меню «…». Save — автоматичний по blur / ⌘S з існуючим conflict guard; окремої кнопки нема.
- `web/src/workspace/boardModel.ts` — `stateLabel(task)`; `COLUMN_LABELS.todo = 'Queued'`; жодного рендеру сирого `task.status`.

## Copy-paste agent prompt

```
Context: TaskModal.tsx у tools/swarmery/web/src/workspace — один компонент на всі стани: 8 полів (title, prompt, priority, model, agent, playbook, file scope, dependencies), кнопки Save / Move to Queued / Pause / Archive / Delete, review-блок з Re-verify / Land / Re-run with feedback / Discard, read-only блок dispatcher, що показує сирий task.status ('queued') і "—" для branch/worktree у задач, які не бігли. API (фаза 0) віддає source, staleAfter, dispatchedPrompt. Семантика ручок: playbook → стейджі + permission mode; model перекриває модель playbook; agent — ортогональний префікс "@agent:" (dispatch/service.go:920-938).

Objective: Розбити на TaskBrief / RunConfig / RunLog / TaskActions у web/src/workspace/task/. TaskBrief завжди видимий: title, prompt як "що треба", блок джерела з цитатою, лінком і файлами. RunConfig — один рядок-підсумок, розгортається; advanced-секція; текст про семантику ручок. RunLog — вкладка тільки коли є історія запуску; показує dispatchedPrompt і TaskDiff. TaskActions — одна primary по лейну, решта в меню "…"; review-дії викликають ті самі API-функції (verifyBoardTask / rerunBoardTask / discardBoardTask / landBoardTask). Автозбереження замість кнопки Save з існуючим base-hash conflict guard. stateLabel замість сирого status; COLUMN_LABELS.todo = 'Queued'.

Boundaries: Не міняти API. Не чіпати TaskCard (фаза 1 паралельно) і AgentPicker (фаза 4). Тільки core Tailwind-класи.

Validation: npm run build зелений; для задачі без запусків модалка без скролу на 1440×900, без "—" і без вкладки RunLog; для задачі з verdict FAIL вкладка RunLog є і показує verdict/detail/diff/dispatchedPrompt; тести TaskActions на всі лейни; тести, що Land / Re-run / Discard / Re-verify викликають ті самі API-функції, що й до рефакторингу; grep -rn "task.status" web/src/workspace | grep -v test — порожній.
```

## Acceptance criteria (Steps)

- [x] `TaskModal.tsx` ≤ 150 рядків; логіка у чотирьох компонентах під `task/`.
- [x] Задача без запусків: **без вертикального скролу на 1440×900** (виміряти, не оцінювати на око), без `—`, без вкладки RunLog (тест на умову показу вкладки).
- [x] Блок джерела показує цитату, лінк на сесію і файли для захопленої задачі; для ручної — «вручну».
- [x] RunConfig згорнутий за замовчуванням; підсумок відображає playbook/model/agent і джерело моделі (тест 3 комбінацій).
- [x] Одна primary-кнопка по лейну; Land / Re-run / Discard / Re-verify працюють (тести викликів API).
- [x] Автозбереження по blur / ⌘S з conflict guard; кнопки Save немає.
- [x] Сирий `task.status` не рендериться; `COLUMN_LABELS.todo === 'Queued'`.
- [x] `npm run build` зелений; нові тести зелені.
- [x] **Оновлені існуючі тести, що спираються на старий DOM модалки** (`TaskCard.test.tsx` і будь-які e2e, які шукають вузли модалки за структурою) — у ЦІЙ фазі, не окремою. Розбиття на `TaskBrief` / `RunConfig` / `RunLog` / `TaskActions` змінює дерево; ймовірність невисока, але ціна мітигації — один прохід `grep` по тестах, тож немає сенсу відкладати.

## Completion Report

**Status:** done — 9/9 criteria ticked. Branch `feat/board-phase-2-task-modal` (4 local commits, not pushed): `c8f6dbe` state vocabulary, `ecb5993` modal split, `292f2ab` tests, `b43fd55` mock fixture.

### What shipped

- **`web/src/workspace/TaskModal.tsx` — 688 → 150 lines**, a shell: header (`externalId · stateLabel · created`, plan chip, close), a tab strip that exists only for a card with run history, the two brief panels or the log, and `TaskActions` as a footer. Owns Escape (suppressed while a confirm is up — `TaskActions` reports that through `onConfirming`, since the dialogs moved with the actions) and ⌘S.
- **`task/TaskBrief.tsx`** — title, prompt under the label *what needs doing* (autosizes to its content, capped at 6 rows off the element's own computed line-height, then scrolls itself), read-only labels, and the source block: `sourceLine` (reused from phase 1, not re-derived) + the captured quote + the session's touched files. Renders for a manual card too — "added by hand" is an answer; the old modal left a blank there.
- **`task/RunConfig.tsx`** — collapsed to one line (`auto playbook · model chosen at dispatch · no agent`), expanding to playbook + agent + the knob explainer, with model/priority/file scope/dependencies behind `advanced`. `runConfigSummary` is pure and exported: the model phrase distinguishes *card override* / *from playbook* / *default model* / *chosen at dispatch*, which is the fact a bare "sonnet" could not carry.
- **`task/RunLog.tsx`** — the tab, plus the exported `hasRunLog` predicate that decides it exists (branch, worktree, start point, either retry budget, verdict, dispatch error or `dispatchedPrompt`). Rows take non-nullable values, so the em-dash placeholder is unrepresentable. Carries `stateLabel`, the two separately-named retry budgets, the dispatch error, the collapsed `dispatchedPrompt` (0066), the worktree terminal, the linked-sessions link and `TaskDiff`.
- **`task/TaskActions.tsx`** — one primary per lane (Triage → Run, Queued/Running → Pause·Resume, Review → Review…, Done → Archive, Archived → Restore), everything else behind "…" (move-to menu, Archive, Pause, Delete). The review loop moved verbatim: same four API functions, same arguments, same confirm gates, same disabled-with-a-reason states.
- **`task/useTaskDraft.ts`** — the draft, autosave and conflict guard (below).
- **`web/src/workspace/boardModel.ts`** — `COLUMN_LABELS.todo = 'Queued'` (the word the Working lane already used) and `stateLabel(task)`, total over `BoardColumn`, with the two pause flags attributed separately.
- **`web/src/mock/data.ts`** — one captured Inbox card (`T-c9d8e7`) with quote, turn, files and an archive date. Without it neither phase 1's source line nor phase 2's source block has anything to render in mock mode, and the measurement below had nothing to measure.

### The conflict guard is new, not "existing"

The doc says "з існуючим conflict guard". There is no version column or ETag on `/api/board/tasks`, and the only base-hash guard in the codebase belongs to the memory-file endpoint. Autosave needs one regardless: the board holds a live WS subscription, the draft is seeded once per card id (re-seeding per frame would overwrite live typing), so a blur seconds later would PATCH a field whose server value had moved. `useTaskDraft` keeps the seed as a baseline: a field the reader has NOT touched follows the server, a field they HAVE touched whose server value moved is refused by name and their text is kept. Only dirty fields are sent. Client-side, so it cannot catch a write landing between check and PATCH — a far narrower race than the one it closes, and no API change.

### Verification (as run, in `tools/swarmery/web`)

```
npm ci                                     → 0 vulnerabilities (node_modules was absent)
npx tsc --noEmit                           → exit 0
npm run lint                               → Checked 200 files. No fixes applied. exit 0
npx vitest run (whole suite)               → 16 files, 258 tests passed (was 11 files / 195)
npm run build                              → 2562 modules, built in 302ms, exit 0
grep -rn "task.status" src/workspace | grep -v test   → empty
```

**Measured, not eyeballed** — Chrome via `playwright-core` (`channel: 'chrome'`, headless) at 1440×900 against `VITE_MOCK=1 vite`, opening the modal from the mock board:

| card | modal body scrollHeight / clientHeight | panel height | scrollers in dialog | tabs | contains `—` |
|---|---|---|---|---|---|
| `T-c9d8e7` captured, never ran | **299 / 299** | 394.6 px | none | none | no |
| `T-a1b2c3` manual, never ran | **252 / 252** | 347.3 px | none | none | no |
| `T-s1t2u3` ran, verdict FAIL | 252 / 252 | 379 px | none | brief + run log | no |

`document.documentElement` was 900/900 in every case. With a 40-line prompt pasted in, the textarea capped at `clientHeight 122px` = 6 rows at its measured 18.6875 px line-height, `overflow-y: auto`, `scrollHeight 760` — and the modal body still did not scroll (374/374, panel 469.7 px).

### Deviations / notes

- **A fifth file under `task/`**: `useTaskDraft.ts`. The doc names four components; the wrapper cannot hold the draft + autosave + guard and stay ≤ 150 lines at this codebase's comment density. It is a hook, not a fifth panel, and `TaskModal.tsx` is 150 lines exactly — squeezed there by compacting chrome attributes onto shared lines in four places, which is the one stylistic liberty this phase took.
- **No Stop verb for a Running card.** The doc asks for "Pause / Stop"; nothing in the API stops a run in place (`discard` 409s while running) and the boundary forbids adding one. The primary is Pause/Resume, whose tooltip says what it actually does.
- **`stateLabel` sits in the modal HEADER, not only in RunLog** as the doc's file list has it. A card that never ran has no RunLog, and it is exactly the card whose state was being misreported; the log does not repeat it.
- **Criterion 9 had nothing to update.** `grep -rln "TaskModal\|Move to Queued\|reviewer feedback"` over every `*.test.ts(x)` returned no file: `TaskCard.test.tsx` renders the card, never the modal, and there are no e2e suites. Verified, not assumed.
- `package.json` / `package-lock.json` unmodified — the runner was fetched with `npm i --no-save vitest jsdom @testing-library/react @testing-library/dom`, as in phase 1. `web/tsconfig.json` still excludes `*.test.ts(x)`, so `npm run build` does not type-check the suites; the runner surfaces type errors as failures.
- The measurement script was a one-off in `web/` (it must resolve `playwright-core` from that package) and was deleted after the run; nothing new is committed under `scripts/`.
- `[VERIFY]` — the terminal button, the linked-sessions link and `TaskDiff` moved into RunLog and are covered by render tests, but no live click-through against a real daemon was possible in this sandbox (mock mode has no worktree or diff endpoint).
- `[LOW-CONFIDENCE]` wording only: UI strings are English (`Queued · paused by you`, `what needs doing`, `auto playbook · model chosen at dispatch · no agent`) to match every existing label; the doc's examples are Ukrainian glosses of intent.

