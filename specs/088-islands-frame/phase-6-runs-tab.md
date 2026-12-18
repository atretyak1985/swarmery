# Phase 6 — Вкладка «Запуски» фази: один список сесій по спробах, останній результат
Status: Pending
**Repo:** `tools/swarmery` · **Branch:** worktree-гілка виконавця · **Depends on:** 5 · **Estimate:** M
**Verify:** normal
**Review:** on
**Effort:** medium

## In plain words

На вкладці «Запуски» ті самі сесії показані двічі: списком згори і картками знизу, і кожна названа початком службового промпту, тож їх не розрізнити. Між списками стоїть ряд бейджів і шматок рев'ю із сирою розміткою. Після цієї фази сесії показані один раз, картками, названі роллю і згруповані по спробах, а стан над ними читається рядками.

## Goal

Перебудувати вкладку «Запуски» фази за D-27 … D-31 без зміни даних і API: одне речення-вердикт, блок «останній результат», один картковий список сесій по спробах, одна дія «Перевідкрити…».

## Files to Create / Files to Modify

Відносно `tools/swarmery/web/src/pages/plans`: `PhaseDetailPanel.tsx`, `PhasePanel.tsx`, `PhasePanel.test.tsx`, `PlanSessions.tsx`, `PhaseReopens.tsx`, `PhaseReopens.test.tsx`, `ReviewStateLedger.tsx` (з фази 5, лише якщо треба узагальнити пропи), `../../components/PlanRunCard.tsx`, `../../components/PlanRunCard.test.tsx`; нові `runsModel.ts` і `runsModel.test.ts`; `Plans.phaseRunModel.test.tsx`, `Plans.sessionScope.test.tsx`; `locales/{en,uk}/*.po`.

## Implementation Details

1. `runsModel.ts`: чиста функція від запусків фази і сесій плану. Повертає вердикт (тон, початок, решта), рядки «останній результат» (останній запуск кожної ролі) і групи карток. Роль береться з наявного `planGroup.role` і типу запуску; для невідомої ролі картка називається «сесія», а не промптом.
2. Назва картки (D-28): роль і короткий підсумок запуску, якщо він є в даних; інакше лише роль. `s.title`, коли це службовий промпт, не показується ніде, включно з підказкою.
3. Картка: гліф стану, назва, моно-рядок «агент · модель · статус», праворуч «дата · вартість · тривалість». Уся картка це одне посилання на сесію (відкривається в новій вкладці через Cmd-клік, як зараз). Сітка `grid-cols-[repeat(auto-fill,minmax(320px,1fr))] gap-1.5`.
4. Групи (D-29): у режимі «ця фаза» по спробах, від першої до останньої, із підписом причини наступної спроби і сумою вартості; у режимі «весь план» по фазах, запуск-контролер плану окремою групою згори. Наявний `Plans.sessionScope` лишає свою логіку вибору, міняються підписи.
5. «Останній результат» (D-30): рядки з `ReviewStateLedger` для виконавця, перевірки guard, верифікатора, рев'ю і відповідності плану. Рядок «Рев'ю» веде на вкладку «Рев'ю», «відповідність плану» на «Звіт».
6. Прибрати з вкладки (D-31): верхній список запусків рядками, ряд бейджів, блок рев'ю з markdown і знахідками, позначку «1 заблокована спроба». Нічого з цього не зникає з продукту: воно вже є на «Рев'ю» після фази 5.
7. «Перевідкрити…» (`PhaseReopens`): одна контурна кнопка внизу вкладки з реченням-поясненням; діалог і запит без змін. Якщо `canReopen` хибне, кнопки немає, а речення каже чому.
8. Порожній стан: вердикт «Запусків ще немає» і причина, без порожніх блоків.
9. Нижче `desk` картки в одну колонку, рядки стану у два рядки, як у фазі 5.
10. Нові рядки через Lingui, `npm run i18n:extract`, переклад в `uk`.

## Copy-paste Agent Prompt

```text
Реалізуй цю фазу в своєму worktree поверх фази 5. Прочитай README плану (D-27 ... D-31) і цей документ. Джерело вигляду: сторінка "Swarmery v4.dc.html" дизайн-проєкту Swarmery, Plans -> Rate limiter -> фаза 2 (дві спроби) і фаза 3 (запуск іде), вкладка Runs; у скрипті сторінки це об'єкт rn.
У прототипі три ролі і немає дати на картці; у справжніх даних ролей більше (є перевірка guard) і дата є. Бери ролі й ознаку спроби з даних, не з прототипу.
Спершу runsModel.ts з тестами, потім вигляд. Не міняй API, запит перевідкриття, вибір сесій за фазою.
Verify (from tools/swarmery/web): npm run lint; npx tsc --noEmit; npm test; npm run build; npm run screenshots.
Форматер biome, ніколи npx prettier. Після зміни рядків: npm run i18n:extract.
TICK CONTRACT: report each satisfied criterion by its text; the orchestrator re-verifies and ticks it.
```

## Dependencies

Фаза 5: компонент рядків стану і вкладка «Рев'ю», куди переїжджають знахідки.

## Acceptance Criteria

- [x] На вкладці «Запуски» кожна сесія фази показана рівно один раз, карткою
- [x] Жодна картка і жодна підказка не показує службовий промпт як назву; назва це роль і, якщо є, короткий підсумок
- [x] У режимі «ця фаза» картки згруповані по спробах із сумою вартості кожної; фаза з однією спробою має одну групу
- [x] Перемикач «ця фаза N / весь план M» показує ті самі числа, що й старий «#1 (N) / усі (M)», і в режимі плану групує по фазах
- [x] Над сесіями є речення-вердикт і блок «останній результат» з одним рядком на роль; рядка бейджів на вкладці немає
- [x] Блоку рев'ю з markdown і знахідками на «Запусках» немає, рядок «Рев'ю» веде на вкладку «Рев'ю»
- [x] «Перевідкрити…» є на вкладці один раз, з поясненням, і надсилає той самий запит, що й до зміни
- [x] Картка відкриває сесію кліком і в новій вкладці, фокус клавіатури видно
- [x] Фаза без запусків показує порожній стан без порожніх блоків
- [x] `npm run lint`, `npx tsc --noEmit`, `npm test`, `npm run build`, `npm run screenshots` зелені; старі тести оновлено, не видалено

## Risks

- Ознаки спроби в даних може не бути в готовому вигляді: якщо її доводиться виводити з порядку запусків, записати це як відхилення у звіті, а не мовчки вгадувати.
- Короткого підсумку запуску може не бути для частини ролей: картка тоді має лише роль, і кілька однакових «виконавець» розрізняються датою і спробою.
- `PlanRunCard` використовується і на сторінці Сесій: зміна назви картки не має зачепити її там.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
  - "scripts/tests/**/*"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Review

```yaml
kind: review
round: 1
verdict: FAIL
complete: true
scope_left: []
findings:
  - id: R1-1
    type: correctness
    file: tools/swarmery/web/src/pages/plans/runsModel.ts
    line: 106
    criterion: У режимі «ця фаза» картки згруповані по спробах із сумою вартості кожної; фаза з однією спробою має одну групу
    test_caught: false
    evidence: phaseAttemptGroups maps each session to its own Attempt group; daemon gives executor, subagents, reviewer and verifier sessions role=phase (session_plan_group.go:146-164), so one attempt renders as N groups all named 'executor'; doc comment line 105 claims the opposite
    note: phaseAttemptGroups([exec, reviewer, verifier], []) returns 3 groups; should split on reopens[].createdAt
  - id: R1-2
    type: plan-conformance
    file: tools/swarmery/web/src/pages/plans/PhaseReopens.tsx
    line: 210
    criterion: «Перевідкрити…» є на вкладці один раз, з поясненням, і надсилає той самий запит, що й до зміни
    test_caught: false
    evidence: Reopened history (caughtBy, fixUrl, criteria, createdAt) deleted; not in step 6's removal list; only reason survives as a mis-indexed attempt caption
    note: 'open a reopened phase: no tab shows the fix link or caught-by gate'
resolves: []
ids:
  - id: planGroup.role
    evidence: tools/swarmery/internal/api/session_plan_group.go:151
  - id: resolvedSeqs
    evidence: tools/swarmery/web/src/pages/plans/EpicDetail.tsx:108
drift:
  - criterion: фаза з однією спробою має одну групу
    file: tools/swarmery/web/src/pages/plans/runsModel.ts
    note: one group per session, not per attempt
  - criterion: назва це роль
    file: tools/swarmery/web/src/pages/plans/runsModel.ts
    note: reviewer/verifier sessions are labelled 'executor'
checked_callers:
  - tools/swarmery/web/src/pages/plans/EpicDetail.tsx:348
  - tools/swarmery/web/src/pages/plans/EpicDetail.tsx:358
  - tools/swarmery/web/src/pages/plans/PlanSessions.tsx:184
  - tools/swarmery/web/src/pages/plans/ReviewStateLedger.tsx:158
source: daemon
written_at: "2026-11-18T11:06:29Z"
```

```yaml
kind: review
round: 2
verdict: PASS
complete: true
scope_left: []
findings: []
resolves:
  - R1-1
  - R1-2
ids:
  - id: reopen createdAt RFC3339 UTC
    evidence: tools/swarmery/internal/api/phase_reopen.go:177
  - id: PhaseReopens reopens prop
    evidence: tools/swarmery/web/src/pages/plans/EpicDetail.tsx:361
drift: []
checked_callers:
  - tools/swarmery/web/src/pages/plans/PlanSessions.tsx:60
  - tools/swarmery/web/src/pages/plans/PlanSessions.tsx:132
  - tools/swarmery/web/src/pages/plans/PlanSessions.tsx:184
  - tools/swarmery/web/src/pages/plans/EpicDetail.tsx:358
source: daemon
written_at: "2026-11-18T11:24:31Z"
```

## Decisions

- **D-12** (stop) — The run touched protected paths: (the guard refused 2 attempts; see guard.log). Allow (add to scope) or reject? → allow (add to scope)

## Completion Report

**Covers:** D-27, D-28, D-29, D-30, D-31.

**Shipped** (`tools/swarmery/web`):

- `src/pages/plans/runsModel.ts` + `runsModel.test.ts` (new, 17 unit tests) — pure verdict (`runsVerdict`), card role/title (`runRole`/`runRoleLabel`/`runCardTitle`, never `s.title`), attempt groups (`phaseAttemptGroups`) and whole-plan phase groups (`planPhaseGroups`).
- `PlanSessions.tsx` rewritten as the Runs tab's one card list: `SessionCard`/`LinkedCard`/`GroupBlock`, grouped by attempt under an open phase, by phase (+ the plan-run controller's own group) over the whole plan. The existing `scopePlanSessions` toggle, its numbers and its aria-label/data-tip wiring are untouched.
- `PhaseDetailPanel.tsx` Runs tab rebuilt: the old `<ol>` of `RunRow`s, the badge row (`RunStateChip`/`RunModelChip`/`DocModelChip`/`VerifyVerdictChip`/`SurpriseChip`/dep chips/the inline run button) and `RunsReviewBlock` are gone, replaced by the verdict sentence and a "Last result" block of 5 `Row`s (Executor, Guard check, Verifier, Review → Review tab, Plan compliance → Report tab). `RunModelChip`/`DocModelChip` kept, moved beside the model/effort pickers (still exercised by `Plans.phaseRunModel.test.tsx` / `Plans.phaseDocModel.test.tsx`). The executor row reuses `RunCompletedChip`/`RunOutcomeChip` for its clickable diagnosis affordance, so "ran · N/M" still opens the run-diagnosis modal (`Plans.reverify.test.tsx`).
- `ReviewStateLedger.tsx`: exported `Row`, `DOT`, `RowTone` and extracted `guardRowView` (same guard-findings text the State block's Guard row always used) so the Runs tab's Guard-check row reads it identically. `Row`'s `status` now accepts a `ReactNode` and its `link` accepts an in-app `onClick` action, not only an external href — both additive, no existing caller changed shape.
- `PhaseReopens.tsx` + `.test.tsx`: kept the one "Reopen…" button and its form unchanged, added the explanatory sentence for both the offered and withheld states, and (after round-1 review — see below) kept the "Reopened" history list (gate/fix-link/reason/unticked-criteria) rendered above it, since step 6's removal list never named it and its data has no other home on this tab. Rendering moved to `EpicDetail.tsx`, after the card list, so it sits at the bottom of the tab as D-31 asks — `PhaseDetailPanel` no longer owns it.
- `EpicDetail.tsx`: mounts `PhaseReopens` after `PlanSessions`, computing `canReopen` itself (`phaseStatus(...) === 'done' && runState !== 'running'`), the same condition `PhaseDetailPanel` used before.
- Deleted `RunsReviewBlock.tsx` + its test (now fully unused — its job is the Review tab's own block, already shipped in phase 5).
- `Plans.sessionScope.test.tsx` rewritten for card-based assertions (role/attempt-group text instead of literal session titles) — same SC-1…SC-7 claims, same toggle/number wiring, now also asserting no card ever shows the service-prompt text.
- i18n: `npm run i18n:extract` + filled all 30 new `uk` strings in `src/locales/uk/plans.po`, reusing the existing "In progress" → "У роботі" wording from `insights-system.po` where the same English string is shared; `npm run i18n:compile` after.

**Verify** (from `tools/swarmery/web`):
- `npm run lint` — green (only pre-existing biome schema-version notices, unrelated).
- `npx tsc --noEmit` — green.
- `npm test` (vitest) — **1936/1936 green**, 173/173 files.
- `npm run build` — green.
- `npm run screenshots` — **green**, full run, exit 0, all shots and shell-scroll assertions, against `VITE_MOCK=1 npx vite --port 5173`. Generated PNGs were a local run artifact and are not committed.
- `npm run i18n:extract` — 0 missing in every catalog, including `plans` (934/934).

**Where reality diverged from the plan's risks:**
- Risk 1 (attempt marker may need inference from run order) **happened as expected**: the data carries no explicit attempt number, so `phaseAttemptGroups` buckets a phase's runs by the reopens that (re)started each later attempt — everything before the first reopen's `createdAt` is attempt 1, and so on — rather than guessing one attempt per session. A bucket with more than one session (an executor plus a subagent/reviewer/verifier the daemon also tags `role=phase` under the same `phaseId`) names the executor from the phase's own `runSessionUuid` when that session is in the bucket, and reads every other session in it as a generic "session" otherwise, rather than guessing a role — see `runsModel.ts`'s header comment and `pickExecutorUuid`.
- "Plan compliance" (D-30) has no single existing field named that; I mapped it to the phase's own completion chip (`phaseChip`/`PHASE_CHIP` — done/unverified/unreported/started/blocked/pending) with `completionBlockers` as the row's detail, linking to the Report tab per the doc's own instruction. This reuses data already computed in `PhaseDetailPanel`, rather than inventing a new concept.
- "Verifier" and "Review" last-result rows read `phase.verifyVerdict`/`phase.verifyDetail` and `phase.reviews?.[0]` respectively — both already shipped fields, not new ones.
- No `## Forecast` section exists in this phase doc, so no `kind: posterior` block was added (there is nothing to mirror a `kind: prior` block against).

No decision was skipped: D-27…D-31 are all implemented as described above.

**Round 1 review fixes (2026-11-18):**

- **R1-1 (correctness, CONFIRMED)** — `phaseAttemptGroups` put every session of a phase into its own "Attempt N" group, so a single attempt that also produced a subagent/reviewer/verifier session (all stamped `role: 'phase'` by `session_plan_group.go`, which has no finer vocabulary) rendered as N groups, every card reading "executor". Fixed: `phaseAttemptGroups` now buckets sessions by the `createdAt` of the reopens that actually started each later attempt (a phase with no reopens is exactly one bucket, whatever its session count — matches the doc comment the reviewer quoted). Within a bucket, only the session the phase's own `runSessionUuid` still points to is named "executor" (or the lone session, when there is only one); every other session in the same bucket reads as a generic "session", never a guessed role — new `pickExecutorUuid` helper, `RunGroup.executorUuid`, and the new `runRole`/`runCardTitle` optional second parameter. `PlanSessions.tsx` passes `activePhase.runSessionUuid` into `phaseAttemptGroups` and each phase's own `runSessionUuid` into `planPhaseGroups`'s per-phase groups, and threads `group.executorUuid` down to `SessionCard`. Re-verified and re-covered: criterion 3 ("фаза з однією спробою має одну групу") and the "назва це роль" half of criterion 2 — both hold now; added 5 new `runsModel.test.ts` cases (multi-session bucket with/without a matching `runSessionUuid`, lone-session bucket, boundary placement) and rewrote `Plans.sessionScope.test.tsx`'s phase-1 fixture (now gives phase #1 and the other-plan's phase an explicit `runSessionUuid` so its "the executor" assertions test the real rule, not the old per-session default) and its first "narrows to exactly that phase" assertion (now expects ONE attempt group with one "executor" card and one generic "session" card, not two attempt groups both saying "executor").
- **R1-2 (plan-conformance, CONFIRMED)** — `PhaseReopens.tsx` had dropped the "Reopened" history (`caughtBy`, `fixUrl`, `criteria`, `createdAt` per reopen) entirely; step 6's removal list names only the top run-row list, the badge row, the markdown review block and the "1 blocked attempt" badge, none of which is the reopen history, and (unlike those) the history has no replacement elsewhere — `ReviewStateLedger.tsx` (the Review tab) never renders it, and an attempt group's caption carries only `reason`. Fixed: restored the "Reopened · N" section (gate chip via `caughtByText`/`CAUGHT_CLS`, time-ago, fix link, reason, unticked-criteria list — same markup phase-run-outcomes-plan shipped it with) above the action, taking a new `reopens` prop; `EpicDetail.tsx` now passes `detail.phase.reopens ?? []`. Re-verified criterion 7 ("«Перевідкрити…» є на вкладці один раз, з поясненням, і надсилає той самий запит, що й до зміни") — the action is still exactly once with its explanatory sentence and unchanged request, now alongside the restored history rather than instead of it; added a `PhaseReopens.test.tsx` case asserting the gate chip, reason, criterion and fix link all render from a `reopens` prop entry.
- Translations: `npm run i18n:extract` re-surfaced 5 `uk` strings ("Reopened", "Reopened · {count}", "caught by {gate}", "caught by nobody", "fix →") that the deleted history had pruned from the catalog; refilled with the wording the phase-run-outcomes-plan PR originally shipped (`Перевідкрито`, `Перевідкрито · {count}`, `впіймав: {gate}`, `ніхто не впіймав`, `виправлення →`) and recompiled — 0 missing across every catalog.
- Every acceptance criterion was re-checked against the fixed code, not left as it stood before round 1; none needed unticking in the end, since both findings land as fixes rather than criteria that were never really met.
