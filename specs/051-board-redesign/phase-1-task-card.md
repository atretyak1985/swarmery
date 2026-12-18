# Phase 1 — Task card: source line, attention signal, stale

**Depends on:** 0
**Covers:** DoD 4

## Goal

Картка відповідає на «що / звідки / чи треба я» без відкриття модалки. Дії по лейнах (Run / Plan / Dismiss, Queued, Running, Review) **уже є** (`TaskCard.tsx:155-330`) — не переробляти.

## Files to modify

- `web/src/workspace/TaskCard.tsx`, `TaskCard.test.tsx`
- `web/src/workspace/boardModel.ts` — чисті селектори `sourceLine(task)`, `attentionSignal(task)`, `isStale(task, now)`, `staleLabel(task, now)`; видалити `AMNESTY_AGE_DAYS` (`boardModel.ts:208`) — поріг береться з `staleAfter`.
- `web/src/api/types.ts` `BoardTask` — `source`, `staleAfter`, `dispatchedPrompt` з фази 0.

## Card layout

1. title
2. джерело + вік: `з сесії #1867 · 12 д` (лінк на `/sessions/1867`, при hover — цитата) / `план X, фаза 3` (з `planExternalId`) / `вручну` / `fix для T-12` (`verify-fix`)
3. стан + один сигнал уваги: `verdict FAIL: <detail>` / `чекає review` / `блокована T-14` / `dispatch error` / нічого
4. бейджі лише для не-дефолтних значень: priority тільки `urgent`/`high`; playbook тільки якщо не `standard`; agent тільки якщо заданий
5. існуючий блок дій лейну без змін

Stale-картка (`staleAfter` у минулому або < 3 днів): знижена прозорість, підпис «архів через N д» / «буде архівована при наступному sweep».

## Copy-paste agent prompt

```
Context: React 19 + Vite + Tailwind 4 у tools/swarmery/web. TaskCard.tsx (512 рядків) уже має дії по лейнах (TriageActions/QueuedActions/RunningActions/ReviewActions) — їх не чіпати. API (фаза 0) віддає у BoardTask нові поля source {sessionId, turnUuid, quote, files}, staleAfter, dispatchedPrompt. Фронт зараз має власну константу AMNESTY_AGE_DAYS = 7 у boardModel.ts, яка не збігається з TTL демона.

Objective: Верхня частина картки: title / рядок джерела з віком і лінком (цитата у title-атрибуті або popover) / стан + один сигнал уваги / бейджі тільки для не-дефолтних значень. Логіку sourceLine, attentionSignal, isStale, staleLabel винести в чисті функції в boardModel.ts з тестами. Stale-картки пригашені з підписом про дату архіву. AMNESTY_AGE_DAYS видалити; amnesty-банер рахує кандидатів за staleAfter.

Boundaries: Не міняти API. Не чіпати TaskModal і блоки дій лейнів. Drag-and-drop і keyboard "move to" лишаються. Тільки core Tailwind-класи, без нових залежностей.

Validation: cd web && npm run build (включно з tsc --noEmit) зелений; TaskCard.test.tsx і boardModel.test.ts покривають sourceLine для 4 origin, attentionSignal для verdict FAIL / in_review / blocked dependency / dispatchError, isStale на межі; візуально — картка ≤ 4 рядків над блоком дій у стандартній ширині лейну.
```

## Acceptance criteria (Steps)

- [x] Рядок джерела з лінком на сесію/план присутній для всіх 4 origin (тести).
- [x] Для `normal` priority, `standard` playbook і без agent бейджів немає.
- [x] `attentionSignal` повертає рівно один сигнал з пріоритетом FAIL > dispatchError > blocked > in_review (тест).
- [x] Stale-картка має знижену прозорість і текст «архів через N д»; `AMNESTY_AGE_DAYS` відсутня у коді.
- [x] **`isStale(task)` при `staleAfter === null` повертає `false`** — «не протухає», а не «протухла з епохи». Sweeper чіпає лише non-manual картки в `triage`, тож для manual / running / review задач поле буде `null` у більшості карток на борді; наївне `new Date(task.staleAfter) < now` дасть `1970` і позначить пів-борда архівним. Тест покриває чотири випадки: `null`, майбутня дата, минула дата, порожній рядок.
- [x] `npm run build` зелений; тести boardModel і TaskCard зелені.

## Completion Report

**Status:** done — all 6 criteria ticked. Branch `feat/board-phase-1-task-card` (3 local commits, not pushed): `d0c444f` card readout, `8b16e17` tests, `f91ae9a` one clock read per card.

### What shipped

- **`web/src/api/types.ts`** — `BoardTaskSource {sessionId, turnUuid, quote, files}` + `source`/`staleAfter`/`dispatchedPrompt` on `BoardTask`. Keys and nullability checked against `boardTaskDTO` / `boardTaskKeys` in `internal/api/tasks_board.go`: all three are required keys with nullable values, `files` never null inside a non-null `source`. `staleAfter`'s doc names the null trap.
- **`web/src/workspace/boardModel.ts`** — pure selectors `sourceLine`, `attentionSignal`, `isStale`, `staleLabel`, plus `ageLabel` (the card needs the age the doc's layout asks for; the doc's signature list did not name it). `AMNESTY_AGE_DAYS` deleted.
  - `sourceLine(task)` returns `{text, target, tip}` and is **total over `TaskOrigin`** — every branch returns, so the crash mode the old `ORIGIN_BADGE` Record had is gone by construction. Order is provenance-first: verify-fix → session/llm → plan → manual. A fix card reads `fix for T-12` off its **own** `externalId`, which the verifier sets to the id of the card it repairs (`verify/service.go createFixTask`) — no extra DTO field needed.
  - `attentionSignal(task)` returns at most one of FAIL / dispatch error / blocked-by-dependency / waiting-for-review. "Blocked" and "dispatch error" are the **same** `dispatchError` column, separated by the dispatcher's own `blocked by dependency ` prefix (`dispatch/service.go depBlockPrefix`) — mirrored as the exported `DEP_BLOCK_PREFIX`.
  - `isStale`/`staleLabel` read `staleAfter` through one private `staleAfterMs`, where null **and** empty **and** unparseable all mean "never expires". `staleLabel` is null exactly when `isStale` is false, so caption and dimming cannot disagree.
- **`web/src/workspace/TaskCard.tsx`** — four rows above the untouched action block: title (+ priority dot only for urgent/high), `SourceRow` (linked source · age · archive caption), `SignalRow` (one signal), chip row. Chips now fire on non-default values only: playbook ≠ `DEFAULT_PLAYBOOK` (imported from `PlaybookPicker`, not re-declared), agent when set, verdict only when not `fail`. Stale card gets `opacity-60`. **Removed:** the ⟲ origin badge (row 2 says which session, with the quote on hover) and the bare ⚠ title glyph (row 3 says what broke, in words) — both were the same facts twice against a four-row budget.
- **`web/src/pages/Board.tsx`** — the amnesty banner now counts by `staleAfter` and derives the sweeper's TTL instead of carrying its own number: `inboxTtlMs` recovers it as `staleAfter − idleSince`, and `amnestyBefore` renders `now − TTL` in the millisecond-Z shape the server re-normalizes to. Since the server's predicate is `idleSince < before`, the banner's count and the set the write touches are now the **same set by construction** — the old pair (client 7 days, daemon 14) could not agree. `now` is frozen at mount; the cutoff can no longer be, because the TTL arrives with the first payload.
- **`web/src/mock/data.ts`** — three defaults in the single `boardTask()` fixture factory.

### Tests

`boardModel.test.ts` +38 cases (69 total in file), `TaskCard.test.tsx` rewritten (21 cases): `sourceLine` for all four origins incl. the plan card, the no-slug and no-session fallbacks, session-beats-plan, and a totality fence; `ageLabel`; `attentionSignal` precedence peeled one condition at a time off a card satisfying all four, plus dep-block vs real error, verdict case folding, clipping; `isStale` on null / empty / unparseable / past / inside the window / at the boundary / far future; `staleLabel` wording; `inboxTtlMs` / `amnestyBefore` / `amnestyCandidates`. DOM tests assert the real `href`s, the `opacity-60` dim, single-signal rendering, badge absence for defaults, and that the lane action blocks still render.

**Mutation-checked, not just green:** replacing `staleAfterMs` with the naive `new Date(task.staleAfter).getTime()` fails 4 tests across both suites (the null case, the caption/dim agreement, the amnesty exclusion, and the DOM dim). A first attempt at that mutation used `Date.parse('')`, which passed everything — NaN comparisons are all false, so that is *not* the defect; the epoch coercion of `new Date(null)` is.

### Verification (as run, in `tools/swarmery/web`)

```
npm ci                                            → 0 vulnerabilities (node_modules was absent)
npx tsc --noEmit                                  → exit 0
npm run lint                                      → Checked 190 files. No fixes applied. exit 0
npx vitest run boardModel.test.ts TaskCard.test.tsx → 2 files, 90 tests passed
npx vitest run (whole web suite)                  → 11 files, 195 tests passed
npm run build (tsc --noEmit && vite build)        → 2557 modules, built in 354ms, exit 0
grep -rn AMNESTY_AGE_DAYS tools/swarmery/         → prose in 2 comments only, no code reference
```

### Deviations / notes

- **`package.json` has no `test` script.** The brief named one; the web app deliberately ships no committed runner (comment in both test files), so the suites ran under `npx vitest run` with `vitest jsdom @testing-library/react @testing-library/dom` installed `--no-save`. `package.json` / `package-lock.json` are unmodified.
- **Two files outside the brief's list were edited**, both forced by the phase's own requirements: `pages/Board.tsx` (it *is* the amnesty banner the doc says must count by `staleAfter`, and it was the only consumer of the deleted constant) and `mock/data.ts` (the fixture factory for the now-required DTO fields — without it `tsc` fails). No other file touched; no Go code touched.
- **`web/tsconfig.json` excludes `*.test.ts(x)`**, so `npm run build` does **not** typecheck the suites — the stale claim to the contrary in both test-file headers is corrected. Checked separately via a temporary config extending the real one with `exclude: []`: my two files are clean; the pre-existing `src/terminal/TerminalDock.test.ts` has 2 unrelated errors, which is presumably why the exclude exists. I did not change the exclude (build-config change, out of phase).
- `sourceLine` returns a `SourceTarget` discriminant, not an href: session links must be mode-preserving (`lib/sessionHref.ts` — a hard-coded `/sessions/:id` drops the reader out of project mode), and a pure model should not know URL shapes. The card resolves it and uses `<Link>`, so the tests render inside a `MemoryRouter`.
- The plan card links to `/p/:slug/plans`, not to the plan itself: the Plans page is project-scoped only and deep-links by **numeric** task id (`?task=`), while the card carries `planExternalId`. `TaskModal.tsx:279` links `to="/plans"`, which has no fleet-mode route — pre-existing, untouched, not replicated.
- `AMNESTY_AGE_DAYS` and `amnestyCutoff` are both gone; `amnestyCandidates` changed signature (`before: string` → `nowMs: number`). Only one call site existed, and the string/number swap makes any missed one a type error rather than a silent bug.
- **[VERIFY] — not measured, only reasoned:** "card ≤ 4 rows above the action block at standard lane width" from the doc's validation note. The structure is 4 rows by construction (the 5th, the pre-existing `stalenessReason` block, is guarded to triage cards while the server only fills that field for cards *claiming to run*, so it is unreachable there — I left it alone). No browser screenshot was taken; a visual check at real lane width is worth one glance before merge.
- `[LOW-CONFIDENCE]` wording only: the UI strings are English (`from session #1867 · 12d`, `archived in 2d`, `waiting for review`) to match every existing label on the card; the doc's examples are Ukrainian glosses of intent, not literal copy.

