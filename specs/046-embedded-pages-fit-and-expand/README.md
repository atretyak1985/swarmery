# Fit-to-shell + expand секції для вбудованих сторінок дашборда

**Started:** 2026-08-18 · **Status:** archived

**Task id:** `2026-08-18-embedded-pages-fit-and-expand`
**Scope:** `tools/swarmery/web` (React SPA контрол-плейна). Плагіни й Go-даемон не змінюються.
**Size:** M (≈2-3 дні, 5 фаз)
**Spec:** [spec.md](./spec.md)

## Objective

Прибрати подвійний скрол і «поїхавший» тулбар на всіх вбудованих сторінках дашборда
(Architecture, Graphify, Serena, Docs), замінивши хардкод висот від вікна на CSS-only fill-режим,
і дати спільний примітив «розгорнути саму робочу секцію на весь екран» — з другим консьюмером на
сторінці Planning (секція інтерв'ю).

## Architecture decisions

**D1 — Підгонка висоти: CSS-only flex fill, без вимірювань (рішення оператора).**
Скрол-контейнер шелла на fill-роутах перестає бути скролером і віддає висоту сторінці; сторінка —
flex-колонка: тулбар `shrink-0`, робоча область `flex-1 min-h-0`. Ніяких `ResizeObserver`,
`vh`/`dvh`, магічних `-180px`. Ланцюжок від `App.tsx:244` (`h-dvh`) до сторінки вже неперервний —
бракує лише `min-h-0` у потрібних ланках.

**D2 — Оголошення fill: метадані роуту `handle: { fill: true }` + `useMatches()` (припущення).**
Інтерв'ю завершилося до відповіді на це питання, тому взято рекомендований варіант: одне джерело
правди в `src/main.tsx:136` (глобальні роути) і `:243-289` (проєктне піддерево), обидва шелли
читають `useMatches()`. Працює на параметризованих (`docs/:slug`) і splat (`system/*`) роутах,
клас відомий у першому кадрі (iframe не блимає), у шеллах немає порівнянь `pathname` рядками.
Якщо оператор захоче інше — міняється лише Фаза 1.

**D3 — Expand: спільний `<ExpandableSection>` у `src/components/ui.tsx`.**
`fixed inset-0 z-[45]` (вище хедера `z-20` у `App.tsx:246`, нижче діалогів `z-50` —
`ui.tsx:192`, `NewTaskModal.tsx:162`), Esc + кнопка close, блокування скролу `body`, повернення
фокуса на кнопку expand, `role="dialog"` + `aria-modal`. **Ключове**: діти НЕ перемонтовуються —
змінюються лише класи обгортки, як уже зроблено в `Architecture.tsx:338-360` («keep their tree
position across the toggle»). Це і зберігає стан iframe та введеної відповіді на Planning.

**D4 — Виправлення внутрішньої верстки карти — через інжектований стиль дашборда, не через шаблон.**
`Architecture.tsx:98-118` (`syncMapTheme`) вже вставляє в iframe `<style id="swarmery-embed-style">`.
Embedded-фікси (`#inspector` у потоці/абсолютно в межах видимого, страховка `html,body{height:100%}`)
додаються туди ж. Причина: це працює для **вже згенерованих** `architecture-out/architecture-map.html`
без ребілду в кожного консьюмера і не тягне semver-бамп `plugins/architecture-pack` (зараз `1.2.0`).
Правка `map.html.tpl` лишається необов'язковим follow-up для standalone-режиму.

**D5 — Docs: скролер стає власним, а не `closest('main')`.**
`Docs.tsx:122` резолвить скролер як `rootRef.current?.closest('main')` і використовує його в
`:128-130` (скрол на початок при зміні slug). У fill-режимі `<main>` більше не скролер, тому
скролером стає власний контейнер колонки статті (ref), а рейл і TOC отримують власний `overflow-y`.

**D6 — Serena — cross-origin.** Її iframe вантажить `project.dashboardUrl`
(`Serena.tsx:221-225`) — чужий origin, тому інжекція CSS всередину неможлива й не потрібна:
робимо лише зовнішній fill + expand.

**D7 — Верифікація — існуючим mock-харнесом.** У `web` немає test-runner'а (`package.json:6-12`:
`dev`/`build`/`lint`/`preview`/`screenshots`; CI `swarmery-ci.yml:29-33` робить лише `npm ci` +
`npm run build`). Тому інваріант перевіряємо в `scripts/screenshot.mjs` — там уже є
`assertNoHorizontalScroll` (`:27-56`); додаємо симетричний `assertNoNestedVerticalScroll` і
проходи по fill-роутах у mock-режимі (`VITE_MOCK=1`; фікстури Architecture/Graphify/Serena —
`src/mock/data.ts:2797-2810`).

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|---|---|---|
| 1 | Fill-режим у шеллах + `<ExpandableSection>` + інваріант у харнесі | [phase-1-fill-primitive.md](./phase-1-fill-primitive.md) | — |
| 2 | Architecture: fill-верстка, expand секції карти, embedded-фікси карти | [phase-2-architecture.md](./phase-2-architecture.md) | 1 |
| 3 | Graphify + Serena на той самий примітив | [phase-3-graphify-serena.md](./phase-3-graphify-serena.md) | 1 |
| 4 | Docs: fill-верстка, власний скролер, рейл і TOC | [phase-4-docs.md](./phase-4-docs.md) | 1 |
| 5 | Planning: expand секції інтерв'ю + фінальна перевірка | [phase-5-planning-and-sweep.md](./phase-5-planning-and-sweep.md) | 1, 2, 3, 4 |

**Критичний шлях:** 1 → 2 → 5. Фази 3 і 4 незалежні між собою й від 2 — після Фази 1 їх можна
виконувати паралельно (різні файли; спільні лише `ui.tsx` і `main.tsx`, які Фаза 1 уже зафіксувала).

## Risks

| Ризик | Наслідок | Мітигація |
|---|---|---|
| Розрив ланцюжка `min-h-0` в одній із ланок | Сторінка «схлопується» або вміст обрізається | Фаза 1 фіксує ланцюжок від `App.tsx:244`/`ProjectWorkspaceLayout.tsx:175` до `<Outlet/>`; кожна фаза перевіряє скріншотом у двох шеллах |
| Мобільний глобальний шелл: `pb-[72px]` під нижню навігацію (`App.tsx:365`) | На мобільному вміст під навбаром | Padding лишається на fill-контейнері (зменшує content-box), перевірка на 390×844 |
| Проєктний шелл: `TerminalDock` + `StatusBar` in-flow нижче | Fill-область «з'їдає» док при відкритому терміналі | Fill застосовується до `:216`, не до `<main>` `:209`; перевірка з відкритим терміналом |
| Docs: анкорна навігація прив'язана до `closest('main')` (`Docs.tsx:122`) | `#hash` і TOC перестають скролити | D5: скролер = власний ref; SC-9 перевіряє обидва шляхи (`docs/:slug` і `#hash`) |
| Вже згенеровані карти не перебудують | Фікс не дійде до наявних артефактів | D4: фікс інжектується дашбордом у будь-який артефакт |
| Regression на не-fill сторінках | Зламаний скрол там, де скарг не було | fill вмикається лише за `handle.fill`; SC-8 перевіряє 8 звичайних сторінок скріншотами |
| `z-[45]` конфліктує з майбутнім оверлеєм | Expand під/над модалкою | Один примітив, одне значення z-index, зафіксоване в коментарі `ui.tsx` |

## Definition of Done

- Усі SC-1…SC-10 зі [spec.md](./spec.md) відмічені.
- `cd tools/swarmery/web && npx tsc --noEmit && npm run lint && npm run build` — чисто.
- `VITE_MOCK=1 npm run dev` + `node scripts/screenshot.mjs` — проходить, включно з новою
  перевіркою вкладеного вертикального скролу; скріншоти fill-роутів у `web/screenshots/`.
- `grep -rn "calc(100vh\|calc(100dvh" src/pages/{Architecture,Graphify,Serena,Docs}.tsx` — нуль.
- Кожна фаза має заповнений `## Completion Report`.
- Коміти conventional (`fix(swarmery):` / `feat(swarmery):`), нічого не додано в `plugins/**`
  (крім необов'язкового follow-up по `map.html.tpl`, який у цей план не входить).
