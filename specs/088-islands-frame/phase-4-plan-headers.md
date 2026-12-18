# Phase 4 — Хідери плану і фази: плашка плану, два острівці
Status: Pending
**Repo:** `tools/swarmery` · **Branch:** worktree-гілка виконавця · **Depends on:** 1 · **Estimate:** M
**Verify:** normal
**Review:** on
**Effort:** high

## In plain words

Коли відкрита фаза, на екрані три частини: хідер плану, хідер фази і вміст, і два хідери сперечаються за увагу. Після цієї фази план при відкритій фазі стає одним рядком угорі, фаза має єдиний справжній хідер, а хідер і вміст лежать двома окремими панелями.

## Goal

Реалізувати на Планах D-14 … D-17: плашка плану при відкритій фазі, хідер фази на тоні хідера, деталь із двох острівців із закріпленим верхнім.

## Files to Create / Files to Modify

Відносно `tools/swarmery/web/src`: `pages/plans/PlanHeader.tsx`, `pages/plans/PlanHeader.test.tsx`, `pages/plans/PlanDetailPanel.tsx`, `pages/plans/PhasePanel.tsx`, `pages/plans/PhasePanel.test.tsx`, `pages/plans/PhaseDetailPanel.tsx`, `pages/plans/PhaseMiniBar.tsx`, `pages/plans/PlansPlace.tsx`, `components/place/DetailHeader.tsx`, `components/place/DetailHeader.test.tsx`, `components/place/PlaceLayout.tsx`, `locales/{en,uk}/*.po`. Новий `pages/plans/PlanBar.tsx` з тестом, якщо плашку зручніше тримати окремо від `PlanHeader`.

## Implementation Details

0. Перед початком оркестратор питає оператора, чи лишається варіант D-17 (два острівці). Якщо оператор обирає смужку фактів або світлий фон хідера, пункти 4 і 5 замінюються відповідним варіантом з історії прототипу, пункти 1 … 3 не міняються.
1. Плашка плану (D-14): один рядок на `bg-surface2`, `px-7 py-[7px]`, моно 11px. Зліва підпис `plan` (uppercase, 10px), назва плану кнопкою 13px/600 з обрізанням (клік веде до списку фаз), `PhaseMiniBar` шириною 140px, `витрачено / прогноз` лише з наявних даних (v4 D-5 діє: без доларового прогнозу, якщо його немає). Справа кнопка паузи або запуску з `PlanRunControls`.
2. Повний `PlanHeader` (назва, опис, смуга, легенда, рядок фактів, README, `⋯`) при відкритій фазі не рендериться. Амберна смуга блокерів плану лишається над плашкою.
3. Хідер фази (D-15): фон `bg-bg`, нижня лінія, закінчується рядком табів. Рядок стану і рядок чисел фази повертаються (D-16). `--detail-parent-band-h` більше не потрібна для фази; якорі Docs і Insights, що читають `--detail-band-h`, не чіпати.
4. Два острівці (D-17) лише для Планів: обгортка деталі в `PlaceLayout` отримує проп, який знімає з неї рамку і фон; усередині верхній острівець (`rounded-xl border border-line bg-bg overflow-hidden`, не скролиться) і нижній (`rounded-xl border border-line bg-surface`, власний скрол, тягнеться до низу колонки), між ними `gap-2`.
5. Відкрита фаза: верхній острівець це смуга блокерів і плашка плану; нижній містить хідер фази, закріплений усередині нього (`sticky top-0`), і вміст табів.
6. Меню `⋯` повного хідера має відкриватись повністю: рендерити його через наявний `useAnchoredLayer`, щоб `overflow-hidden` острівця його не обрізав.
7. Нижче `desk` один стовпчик без острівців: плашка плану і хідер фази йдуть підряд, як смуги.
8. Нові рядки (`plan`, підказка «до всіх фаз») через Lingui, потім `npm run i18n:extract` і переклад в `uk`.

## Copy-paste Agent Prompt

```text
Реалізуй цю фазу в своєму worktree поверх фази 1. Прочитай README плану (D-14 ... D-18) і цей документ, а також D-14 і D-16 у плані swarmery-v4-panels-headers, які ця фаза змінює. Джерело вигляду: сторінка "Swarmery v4.dc.html" дизайн-проєкту Swarmery, місце Plans, стан списку фаз і стан відкритої фази.
Пункт 0 виконує оркестратор; не починай, доки в документі фази немає запису про вибір оператора.
Не міняй дані й логіку: запуск і пауза плану, запуск фази, критерії, гейти, deep-link на фазу, клавіші.
Verify (from tools/swarmery/web): npm run lint; npx tsc --noEmit; npm test; npm run build; npm run screenshots.
Форматер biome, ніколи npx prettier. Після зміни рядків: npm run i18n:extract.
TICK CONTRACT: report each satisfied criterion by its text; the orchestrator re-verifies and ticks it.
```

## Dependencies

Фаза 1: токен підкладки й острівець деталі в `PlaceLayout`.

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
    file: tools/swarmery/web/src/pages/plans/EpicDetail.tsx
    line: 228
    criterion: Нижче `desk` Плани виглядають як одна колонка без острівців
    test_caught: false
    evidence: PlanHeader (not nested) still renders DetailHeader bleed (-mx-4 desk:-mx-7), but the px-4/desk:px-7 wrapper in Plans.tsx was removed and the new fixed island has no horizontal padding
    note: 'plan list view at 1440: h2 left edge == island border-left; at 820px the Plans scroller scrollWidth > clientWidth'
resolves: []
ids:
  - id: useAnchoredLayer
    evidence: tools/swarmery/web/src/components/useAnchoredLayer.ts:33
  - id: SEGMENT_TONE
    evidence: tools/swarmery/web/src/pages/plans/planModel.ts (moved export)
  - id: phaseGlyph
    evidence: tools/swarmery/web/src/pages/plans/phaseLedgerModel.ts:51
drift:
  - criterion: Нижче `desk` Плани виглядають як одна колонка без острівців
    file: tools/swarmery/web/src/pages/plans/EpicDetail.tsx
    note: full plan header bleeds 16px past the column below desk and creates horizontal overflow
checked_callers:
  - tools/swarmery/web/src/pages/Plans.tsx:460
  - tools/swarmery/web/src/pages/plans/PhasePanel.tsx:192
  - tools/swarmery/web/src/pages/plans/PlanHeader.tsx:337
  - tools/swarmery/web/src/pages/Docs.tsx:233
  - tools/swarmery/web/src/pages/system/InsightsTab.tsx:166
source: daemon
written_at: "2026-11-17T20:53:23Z"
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
ids:
  - id: DetailHeader.bleed
    evidence: tools/swarmery/web/src/components/place/DetailHeader.tsx:53
drift: []
checked_callers:
  - tools/swarmery/web/src/pages/plans/EpicDetail.tsx:229
  - tools/swarmery/web/src/pages/plans/PhasePanel.tsx:192
source: daemon
written_at: "2026-11-17T21:06:18Z"
```

## Forecast

```yaml
kind: posterior
areas:
  - tools/swarmery/web/src/pages/plans/PlanHeader.tsx
  - tools/swarmery/web/src/pages/plans/PlanBar.tsx
  - tools/swarmery/web/src/pages/plans/PhaseMiniBar.tsx
  - tools/swarmery/web/src/pages/plans/PhasePanel.tsx
  - tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx
  - tools/swarmery/web/src/pages/plans/EpicDetail.tsx
  - tools/swarmery/web/src/pages/plans/phaseLedgerModel.ts
  - tools/swarmery/web/src/pages/plans/planModel.ts
  - tools/swarmery/web/src/pages/Plans.tsx
  - tools/swarmery/web/src/components/place/PlaceLayout.tsx
  - tools/swarmery/web/src/components/place/DetailHeader.tsx
  - tools/swarmery/web/src/locales/{en,uk}/plans.po
size_band: L
duration_band: 4h-8h
outcome: done_clean
risks:
  - PlaceLayout's new bareDetail prop had to stay off by default so Sessions/Needs
    you/Inbox/Today keep their single framed island untouched.
  - DetailHeader's stack prop (parent/child) had no callers left once the plan
    header stopped nesting above the phase band, so it was removed outright
    instead of left dead — PhasePanel now uses the component's plain default.
  - Three pre-existing tests encoded the OLD stacked-header behaviour (the full
    header's own h2 and its "✓ summary" button surviving while nested, and the
    refusal strip's old margin class) and had to be rewritten, not just the two
    the doc named (PhasePanel.test.tsx, DetailHeader.test.tsx).
confidence: 0.75
```

## Acceptance Criteria

- [x] [MANUAL] Оператор підтвердив варіант розділення хідера і вмісту на Планах (два острівці, смужка фактів або світлий фон), вибір записано в цей документ
- [x] При відкритій фазі план показаний одним рядком-плашкою з назвою, смугою фаз і кнопкою паузи або запуску; клік по назві веде до списку фаз
- [x] При відкритій фазі на екрані один хідер фази з рядком стану, числами і табами; його фон відрізняється від фону вмісту
- [x] На 1440×900 на Планах хідер і вміст це два острівці з проміжком 8px, верхній не скролиться, нижній тягнеться до низу колонки
- [x] При відкритій фазі острівців теж два: плашка плану і фаза з вмістом; хідер фази лишається видимим під час скролу вмісту
- [x] Меню `⋯` і вибір моделі відкриваються повністю, острівець їх не обрізає
- [x] Deep-link на фазу, клавіші `↑ ↓` між фазами і повернення до списку фаз працюють як до зміни
- [x] Нижче `desk` Плани виглядають як одна колонка без острівців
- [x] Сесії, Needs you, Inbox і Today не змінили рамку деталі
- [x] `npm run lint`, `npx tsc --noEmit`, `npm test`, `npm run build`, `npm run screenshots` зелені; тести двох закріплених смуг оновлено під нову будову, не видалено

## Risks

- `PlaceLayout` спільний: проп для Планів не має зачепити інші місця.
- Якорі й відступи, що рахуються від `--detail-band-h` і `--detail-parent-band-h`, після зняття другої смуги можуть зсунутись.
- Короткий вміст: нижній острівець має тягнутись до низу, інакше під ним видно підкладку.
- Плашка плану ховає README і `⋯`; якщо оператору вони потрібні з фази, додати README в плашку окремою правкою.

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

## Decisions

- **D-3** (stop: criterion-impossible) — The phase doc's point 0 and agent prompt require a recorded operator decision on the header-split variant (two islands per D-17, a fact strip, or a light header background) before implementation starts, and no such record exists anywhere in the lent phase document. → confirm-two-islands
- **D-7** (stop) — The run touched protected paths: (the guard refused 2 attempts; see guard.log). Allow (add to scope) or reject? → allow (add to scope)

## Completion Report

Shipped D-14 … D-17 as written (operator's D-3: two islands, confirmed). Covers every point of "Implementation Details" (1–8) and every non-`[MANUAL]` acceptance criterion.

**What shipped**

- **D-14 — plan bar** (`PlanBar.tsx`, new, with `PlanBar.test.tsx`): one `bg-surface2` row — `plan` eyebrow, the plan's title as a button that now leads back to the phase list (not to plan details, since the full header owns that job), `PhaseMiniBar` (new, 140px segmented bar reusing `planModel.SEGMENT_TONE`), `spent` only when known, and the caller-built pause/run action on the right. `PlanHeader.tsx` renders it instead of the full header when `nested`, via an early return; the blocker banner and paused/archived notice render above it either way.
- **D-15/D-16 — phase header**: `PhasePanel.tsx`'s `DetailHeader` dropped `stack="child"` (no more `--detail-parent-band-h` chaining — the plan above it is now a separate, non-scrolling island) and picks up the component's plain default: `bg-bg`, `border-b`, `sticky top-0` of its own scroll. Re-added the state sentence (dot + lead + note) and the numbers line (spent/forecast/runs/criteria/duration) between the name and the tabs — both existed before commit e9e84b6f dropped them for want of room with two stacked bands; `phaseLedgerModel.phaseStateLine` came back verbatim, wired from `PhaseDetailPanel.tsx`.
- **D-17 — two islands**: `PlaceLayout.tsx` gained `bareDetail` (default `false` — Sessions/Needs you/Inbox/Today/empty-Plans-state are untouched), which drops the detail pane's own border/bg/scroll in favour of `desk:flex-col desk:gap-2`, letting the caller draw two islands. `EpicDetail.tsx` now returns exactly that: a `shrink-0` fixed island holding `PlanHeader` (bar or full), and a `desk:flex-1 desk:overflow-y-auto` scrolling island holding `BackToPhases`/the run-error strip/the ledger-or-panel/`PlanSessions`. `Plans.tsx` sets `bareDetail={activeEpic !== null}`. Below `desk` both islands drop their border/bg and the content flows as one column (point 7) — verified live at 820×900.
- **Menu/model picker (point 6)**: `PlanMenu` (inside `PlanHeader.tsx`) now uses the existing `useAnchoredLayer('below')` + `createPortal(..., document.body)`, the same pattern `Explain.tsx` uses — `position: fixed`, outside the island's `overflow-hidden` DOM subtree. The model/effort `<select>`s needed no change: native dropdowns already escape container clipping.
- `DetailHeader.tsx`: removed the now-dead `stack`/`--detail-parent-band-h` mechanism (no caller left once the plan header stopped nesting above the phase band); `--detail-band-h` (read by `Docs.tsx`/`InsightsTab.tsx`) is untouched.
- i18n: new strings (`plan`'s reuse aside — `criteria`, `runs`, `spent`, the state-line lead words/notes, `phase progress`, `back to the phase list`, …) extracted and translated in `uk`; `npm run i18n:check` is clean, and `src/i18n/catalog.test.ts`'s cross-catalog glossary check passed after aligning `Failed`→`Невдача` with `shared.po`.

**Files**: `PlanHeader.tsx`, `PlanBar.tsx`+test (new), `PhaseMiniBar.tsx` (new), `PhasePanel.tsx`+test, `PhaseDetailPanel.tsx`, `EpicDetail.tsx`, `Plans.tsx`, `phaseLedgerModel.ts`, `planModel.ts`, `PlaceLayout.tsx`, `DetailHeader.tsx`+test, `locales/{en,uk}/plans.po`. Also updated three pre-existing tests whose assertions encoded the behaviour this phase deliberately replaces: `Plans.deepLink.test.tsx` ("nests the phase under the plan header" → the full header's `<h2>` no longer renders while a phase is open), `Plans.phaseRunModel.test.tsx` (the refusal strip's margin class changed with the new island padding), `Plans.reverify.test.tsx` (a done-reading phase's "✓ summary" lived only on the full header, which is gone while nested — the real regression-test intent, Run/Retry staying hidden behind Verify-again, still holds). `PlanDetailPanel.tsx` and `PlansPlace.tsx` needed no changes — the file list named them speculatively; the actual split point was `EpicDetail.tsx`/`Plans.tsx`.

**Not implemented**: nothing deferred. Decisions D-17 (two islands, confirmed by the operator's D-3) and D-14…D-16 are all implemented as specified.

**Verification** (from `tools/swarmery/web`): `npm run lint` clean; `npx tsc --noEmit` clean; `npm test` — 163 files, 1759 tests, all green (includes the 4 new `PlanBar.test.tsx` cases and the updated assertions in `PhasePanel.test.tsx`/`DetailHeader.test.tsx`); `npm run build` succeeds; `npm run screenshots` (against `VITE_MOCK=1 npm run dev`) — every existing assertion green, no new horizontal/nested-scroll regression. `npm run i18n:check` clean (0 missing in `uk`).

Beyond the doc's own verify list, also drove the real dashboard (a live daemon on :7777, real plan data) through Playwright at 1440×900 and 820×900 to confirm what a DOM assertion can't show directly: the two islands measure exactly `gap-2` (96px bottom of the top island, 104px top of the bottom one) with `border-radius: 12px`/`border: 1px` each at desk width, collapsing to `0`/`0`/transparent and touching flush below `desk:900px`; the phase header is `position: sticky; top: 0px` against its own island, in `bg-bg` (`rgb(247,245,240)`) distinct from the island's `bg-surface` (`rgb(255,255,255)`) content; the `⋯` menu renders `position: fixed` outside the island's `overflow-hidden` subtree; and `/p/swarmery/needs-you` kept its single framed island untouched.

**Where reality diverged from the forecast**: none structurally — the shape (size L, 4h-8h) held. The one surprise was scope of test fallout: the doc named two test files to update (`PhasePanel.test.tsx`, `DetailHeader.test.tsx`) for "the two pinned bands"; in practice three *other* test files (`Plans.deepLink.test.tsx`, `Plans.phaseRunModel.test.tsx`, `Plans.reverify.test.tsx`) also encoded the old stacked-header behaviour end-to-end and needed the same treatment — caught by running the full suite, not just the named files.

**Review round 1 (R1-1) — fixed**: the review's finding held. `PlanHeader.tsx:337` still passed `bleed` to `DetailHeader` for the full (not-nested) header. `bleed` exists to cancel a *padded ancestor's* `px-4 desk:px-7` with `-mx-4 desk:-mx-7` so the header's background band and bottom border reach the column's edges (see `Today.tsx`'s own `px-4 pb-6 desk:px-7` wrapper around its `bleed`ed `DetailHeader`, for contrast). Before this phase that ancestor was `Plans.tsx`'s padded detail wrapper; this phase replaced it with `EpicDetail.tsx:228`'s unpadded fixed-island div (`shrink-0 desk:overflow-hidden desk:rounded-xl desk:border desk:border-line desk:bg-bg` — no `px-*` at all), so the stale `bleed` had nothing left to cancel: at `desk` width `overflow-hidden` clipped the negative margin, landing the header's content flush against the island's left border instead of the intended 28px inset (the review's "h2 left edge == island border-left"); below `desk` the island has neither `overflow-hidden` nor a border, so the unprefixed `-mx-4` pushed the header 16px past the column on each side and widened the Plans scroller past the viewport (the review's 820px `scrollWidth > clientWidth`). Fix: dropped the `bleed` prop (`<DetailHeader bleed flush banner={banner}>` → `<DetailHeader flush banner={banner}>`) — the island now supplies no padding for `bleed` to fight, and `DetailHeader`'s own `px-4 desk:px-7` content padding (unconditional, not part of `bleed`) is exactly the inset the island needs. `PhasePanel.tsx:192`'s `DetailHeader bleed` is untouched and still correct: its ancestor (`EpicDetail.tsx`'s *scrolling* island, line 259) still carries `px-4 ... desk:px-7`, so that bleed still has a real padding to cancel.

Verified live (Playwright against `VITE_MOCK=1 npm run dev`, mock plan `2026-07-24-fusion-orchestration` on the `swarmery` project) rather than relying on the project's `npm run screenshots` script, which does not cover `/plans` at all: at 1440×900 on the plan-detail (not-nested) view, the fixed island's left edge sits at x=255 and the `<h2>` at x=284 — a 29px inset, matching `desk:px-7`'s 28px — and `document.documentElement.scrollWidth === clientWidth` (1440); at 820×900 (below `desk`) both the document and the `PlaceLayout` scroller (`data-place-layout > div`) report `scrollWidth === clientWidth` (820), with no border/overflow-hidden on the island, confirming the one-column, no-overflow criterion for real instead of by absence of a dedicated test. The phase-open (nested, `PlanBar`) view was unaffected before and after, and was re-checked at both widths for the same two numbers to confirm no regression. Re-ran the doc's full verify list after the fix: `npm run lint`, `npx tsc --noEmit`, `npm test` (163 files / 1759 tests, all green, unchanged), `npm run build`, `npm run i18n:check` (0 missing) — all clean; `npm run screenshots` also still green (unchanged, since it does not exercise `/plans`). Acceptance criterion "Нижче `desk` Плани виглядають як одна колонка без острівців" re-verified true and left ticked. Committed as `ed40afad fix(swarmery): drop PlanHeader's stale bleed now its island has no padding`.
