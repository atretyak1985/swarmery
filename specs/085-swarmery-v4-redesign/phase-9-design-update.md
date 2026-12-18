# Phase 9 — Оновлення дизайну: сторінка фази і вкладки списків
Status: Pending
**Repo:** `tools/swarmery` · **Branch:** `feat/swarmery-v4-2` · **Depends on:** 8 · **Estimate:** L
**Verify:** normal
**Review:** on
**Effort:** high

## In plain words

Дизайн v4 отримав доповнення: у фази тепер є власна сторінка, а довгі списки діляться вкладками. Зараз деталі фази зібрані в розгортці рядка, а Inbox і Plans показують усе одним потоком, тому великі списки важко читати. Після цієї фази фаза відкривається окремо, а в списках видно лише потрібний зріз. Усі дії лишаються на місці.

## Goal

Реалізувати зміни `swarmery-v4-2/changes.diff` відносно вже реалізованого v4.

## Files to Create / Files to Modify

Шляхи відносно `tools/swarmery/web/src`: `components/place/*`, `pages/Plans.tsx`, `pages/plans/*`, `pages/Sessions.tsx`, `pages/inbox/*`, `pages/NeedsYou.tsx`, `pages/health/*`, `pages/learning/*`, `pages/knowledge/*`, `pages/SystemShell.tsx`, `pages/detail/*`, локалі, тести.

## Implementation Details

1. Смуга вкладок списку: на фоні `bg3`, під шапкою, з лічильниками; `gap:2px`, рамки зверху й знизу. Sessions: all, needs you, working, done, порожні стани за дизайном. Plans: active, done, archived замість груп; порожні стани.
2. Health, Learning, Knowledge, System: `tabbed`, вкладки замість акордеона, підписи малими літерами, заголовки груп приховані. Docs і Settings лишаються акордеоном.
3. Inbox: вкладки all, видимі типи, handled by agent; у all кожна група показує до 3 рядків і рядок `more`. Типи alert і review стають окремими групами; D-15 лишається, сповіщення йдуть у вкладку alerts. `handled by agent`: вкладка з undo як головною дією, якщо дані й дія існують.
4. Сторінка фази: назва в леджері відкриває сторінку, клік по рядку розгортає. Хлібні крихти з поверненням, prev/next, заголовок, речення стану, смуга чисел, блокер, таби Story, Plain words, Criteria, Runs, Review, Report і дії праворуч. Реюз наявних `PhaseDetailPanel`, Criteria, Review, Story. Plain words бере розділ `In plain words` документа фази. Report бере Completion Report і Forecast, без вигаданих полів, D-5 діє: без доларового прогнозу.
5. Рядок під леджером: `run model · … · effort · …`, лише з реальних даних.
6. Таби деталі сесії й плану переносяться (`flex-wrap`), дії в одній групі.

## Copy-paste Agent Prompt

```text
Див. запит виконавцю цієї фази: джерело .design-verify/source/swarmery-v4-2/, токени .design-verify/tokens/swarmery-v4-2/tokens.json, різниця changes.diff.
Verify (from tools/swarmery/web): npm run lint; npx tsc --noEmit; npm test; npm run build.
TICK CONTRACT: report each satisfied criterion by its text; the orchestrator re-verifies and ticks it.
```

## Dependencies

Фаза 8.

## Acceptance Criteria

- [x] Смуга вкладок у Sessions, Plans, Inbox, Health, Learning, Knowledge, System відповідає дизайну, порожні стани є
- [x] Inbox у all обмежує групу трьома рядками з `more`, вкладка handled by agent працює на реальних даних або явно перелічена як відсутня
- [x] Сторінка фази має шість вкладок, prev/next і повернення, усі дії фази доступні
- [x] Deep links старих `?phase`/`tab` працюють
- [x] `npm run lint`, `npx tsc --noEmit`, `npm test`, `npm run build` зелені
- [x] [LAND] PR фази злито в main

## Risks

- Blast radius: `PageDetail` і `PagePlace` спільні для шести місць, `PhaseLedger` і `PhaseDetailPanel` для Plans (sources: rg)
- Тести акордеона закріплюють стару поведінку: їх оновлюємо, не видаляємо.

## Notes

`handoff.md` не оновлювався, тому джерело правди тут сам прототип.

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

## Forecast

```yaml
kind: prior
written_at: 2026-10-30T22:00:00Z
areas: [tools/swarmery/web/src]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["implementer turn cap", "report tab has fields without a data source"]
confidence: 0.6
```

## Completion Report

**Shipped:** сторінка фази з шістьма вкладками, смуга вкладок у списках, ліміт трьох рядків і handled by agent в Inbox, рядок run model, перенесення вкладок деталі. Коміти до `bfba9023`, 49 файлів.
**Verification:** tsc, lint, `npm test` 1582/1582, `make build` 0, гейти PR зелені. Diff: Plans 0.75–0.89 %, сторінка фази 0.83–1.06 %, Report 2.16 %; за порогом Needs you question і guard, Docs, Settings. Прийнято за D-14.
**Deviations:** прогноз показано діапазонами, а не доларами (D-5); кроки підсумків у Report інші; `re-run phase` немає; Review лишив наявні `PhaseReview` і `ReviewFindings`.
**Blocked calls:** none
**Delegation cost:** один виконавець, один запуск.
**What would have made this cheaper:** Nothing, it was already minimal.
