# Phase 1 — Fill-режим у шеллах + `<ExpandableSection>` + інваріант у харнесі

**Covers:** SC-7, SC-8, SC-10
**Depends on:** —
**Files:** `tools/swarmery/web/src/main.tsx`, `src/App.tsx`, `src/workspace/ProjectWorkspaceLayout.tsx`, `src/components/ui.tsx`, `scripts/screenshot.mjs`

## Agent prompt (copy-paste)

> Працюєш у `/Volumes/Work/swarmery/tools/swarmery/web` (React 19 + Vite + Tailwind 4, біб-стиль
> проєкту — дивись сусідні файли: коментар-заголовок «чому», типізовані пропси, `JSX.Element`).
>
> **Мета:** ввести два спільні примітиви, нічого не змінюючи візуально на існуючих сторінках.
>
> **1. Fill-режим роуту.**
> Сьогодні скролять: `src/App.tsx:365` `<main className="min-w-0 flex-1 overflow-y-auto pb-[72px] desk:pb-0">`
> і `src/workspace/ProjectWorkspaceLayout.tsx:216` `<div className="flex min-h-0 flex-1 flex-col overflow-y-auto">`.
> Додай у таблицю роутів (`src/main.tsx:136` — глобальні діти `<App/>`; `:243-289` — піддерево
> `/p/:slug`) метадані `handle: { fill: true }` для роутів: `serena`, `graphify`, `architecture`,
> `docs`, `docs/:slug` (глобальні) і `architecture`, `serena`, `graphify` (проєктні). Роути
> Planning **не** позначай.
> В обох шеллах прочитай прапорець через `useMatches()` з `react-router-dom` (беремо останній
> матч із `handle.fill === true`; напиши маленький хелпер `useFillRoute()` в одному місці —
> наприклад `src/lib/fillRoute.ts` — і використай його в обох шеллах, щоб логіка не дублювалась;
> обов'язково типізуй `handle` як `unknown` і звужуй, без `any`).
> Коли `fill === true`: контейнер віддає скрол сторінці — замість `overflow-y-auto` ставиться
> `overflow-hidden`, і додаються `flex flex-col min-h-0` (у `App.tsx:365` вони частково
> відсутні). `pb-[72px] desk:pb-0` у глобальному шеллі зберігається в обох режимах.
> Коли `fill !== true` — класи побайтово ті самі, що зараз.
>
> **2. `<ExpandableSection>` у `src/components/ui.tsx`.**
> API: `{ expanded: boolean; onToggle: (next: boolean) => void; label: string; children: ReactNode; className?: string }`.
> Поведінка:
> - у звичайному стані — просто обгортка (`className` + `flex min-h-0 flex-1 flex-col`), НЕ
>   змінює позицію дітей у дереві;
> - у розгорнутому — `fixed inset-0 z-[45] flex flex-col bg-bg p-3 desk:p-4`, `role="dialog"`,
>   `aria-modal="true"`, `aria-label={label}`, кнопка `✕ close` у правому верхньому куті
>   (стиль — як зараз у `Architecture.tsx:355-360`);
> - Esc → `onToggle(false)`; `document.body.style.overflow` блокується й відновлюється
>   (переноси логіку з `Architecture.tsx:129-142`, не дублюй);
> - фокус: при розгортанні запам'ятай `document.activeElement`, при згортанні поверни фокус на
>   нього (`HTMLElement.focus()`), щоб клавіатурна навігація не втрачала місце;
> - **критично**: діти рендеряться однією й тією ж піддеревом в обох станах — змінюються ЛИШЕ
>   класи обгортки, жодного умовного рендера дітей і жодного `key`, що змінюється. Напиши це
>   коментарем у файлі (як у `Architecture.tsx:337-338`), бо від цього залежить збереження
>   стану iframe.
> Ще додай маленький `<ExpandButton>` (або експортуй готовий клас-рядок) з підписом `⛶ expand`,
> щоб усі сторінки виглядали однаково.
>
> **3. Інваріант у харнесі.**
> У `scripts/screenshot.mjs` поруч із `assertNoHorizontalScroll` (`:27-56`) додай
> `assertNoNestedVerticalScroll(page, path)`: через `page.evaluate` перевір, що
> `document.documentElement.scrollHeight <= clientHeight` І що жоден із
> `document.querySelectorAll('main, main > div')` не має `scrollHeight - clientHeight > 1`
> (тобто скролить лише щось глибше — власна область сторінки). Функцію поки лише експортуй/додай
> і виклич для одного вже готового fill-роуту, якщо він проходить; повне покриття роутами —
> Фаза 5.
>
> **Заборонено:** `ResizeObserver`, вимірювання висоти в JS, `100vh`/`100dvh` у сторінках,
> нові залежності, зміни в `plugins/**` і в Go-коді.
>
> **Перевірка:** `npx tsc --noEmit`, `npm run lint`, `npm run build`; потім
> `VITE_MOCK=1 npm run dev` в одному терміналі й `node scripts/screenshot.mjs` в іншому —
> існуючі скріншоти не мають зламатися.

## Acceptance criteria

- [x] `handle: { fill: true }` додано рівно до 8 роутів у `src/main.tsx` (глобальні `serena`, `graphify`, `architecture`, `docs`, `docs/:slug`; проєктні `architecture`, `serena`, `graphify`), Planning-роути не позначені.
- [x] Хелпер `useFillRoute()` існує в одному файлі, використовує `useMatches()`, звужує `handle` без `any`, і викликається обома шеллами — `grep` не знаходить у `App.tsx`/`ProjectWorkspaceLayout.tsx` жодного порівняння `pathname` для цієї логіки.
- [x] На fill-роуті контейнер шелла має `overflow-hidden` + `flex flex-col min-h-0`, на не-fill — `overflow-y-auto` (перевірено в DevTools/`page.evaluate` на `/architecture` vs `/sessions`).
- [x] `<ExpandableSection>` експортується з `src/components/ui.tsx`, приймає описане API, рендерить `role="dialog"` + `aria-modal` + `aria-label` у розгорнутому стані.
- [x] Esc і кнопка `✕ close` згортають секцію; `document.body.style.overflow` відновлюється до попереднього значення; фокус вертається на елемент, що був активним до розгортання.
- [x] У `ExpandableSection` діти не перемонтовуються між станами — у коді немає умовного рендера дітей і змінного `key`; це зафіксовано коментарем.
- [x] `assertNoNestedVerticalScroll` додано у `scripts/screenshot.mjs` і викликається щонайменше для одного роуту.
- [x] `npx tsc --noEmit`, `npm run lint`, `npm run build` — чисто; існуючі виклики `assertNoHorizontalScroll` продовжують проходити.
- [x] Скріншоти `/`, `/sessions`, `/approvals` у mock-режимі візуально ідентичні до змін (не-fill сторінки не зачеплені).

## Completion Report

**Status:** DONE — all 9 criteria met. Commit `30b5ecd` on `swarm/plan-422` (local only, not pushed).

**Що зроблено**
- `src/lib/fillRoute.ts` (новий) — `FillHandle`, тайп-гард `isFillHandle`, `useFillRoute()` поверх
  `useMatches()`; глибший матч виграє, `handle` звужено з `unknown` без `any`.
- `src/main.tsx` — `handle: { fill: true }` рівно на 8 роутах (5 глобальних + 3 проєктні);
  Planning і `system/*` не позначені.
- `src/App.tsx`, `src/workspace/ProjectWorkspaceLayout.tsx` — гілка fill віддає скрол сторінці
  (`overflow-hidden` + `flex flex-col min-h-0`); не-fill рядок класів побайтово той самий.
  Обидва контейнери позначені `data-shell-scroller` (шелли віддають скрол на різній глибині).
- `src/components/ui.tsx` — `ExpandableSection` (`fixed inset-0 z-[45]`, `role="dialog"`,
  `aria-modal`, Esc, `✕ close`, refcount-блокування скролу `body`, повернення фокуса,
  утримання фокуса Tab/Shift+Tab, Esc усередині same-origin iframe + переприв'язка на `load`)
  і `ExpandButton` (`aria-expanded`, гліф під `aria-hidden`). Діти НЕ перемонтовуються.
- `scripts/screenshot.mjs` — `assertNoNestedVerticalScroll` + `assertShellScroll`
  (обчислений `overflow-y` на `[data-shell-scroller]`) і контроль на не-fill `/sessions`.

**Верифікація** (виконано контролером у worktree `plan-422`, порт 5199, `VITE_MOCK=1` build+preview):
`npx tsc --noEmit` ✅ · `npm run lint` ✅ (188 файлів) · `npm run build` ✅ ·
`node scripts/screenshot.mjs` ✅ — 28 `✓`, з них `shell hands off scroll on /docs (hidden)`,
`no nested vertical scroll on /docs`, `shell keeps its scroller on /sessions (auto)`.
Крім того — одноразовий playwright-зонд на тимчасовому роуті: **36/36**
(dialog-семантика, Esc з хоста і зсередини iframe, Esc після ре-навігації фрейма, дві секції
одночасно з коректним refcount і «Esc закриває лише верхню», утримання фокуса, нуль ремаунтів).
Зонд збережено як доказ у `reports/probes/`, з репозиторію знято разом із тимчасовим роутом.

**Ревʼю та виправлення.** Spec-review: APPROVED (9/9). Quality-review дав NEEDS CHANGES; у двох
раундах виправлено: Esc не працював із фокусом у iframe (окремий слухач на same-origin
`contentDocument` + переприв'язка на `load`); блокування скролу `body` було не-реентрантним
(модульний refcount); `aria-modal` без утримання фокуса (Tab-контейнмент + `focusin`-страховка,
бо назад із фрейма фокус виходив із оверлея); неправдивий коментар «один екземпляр» щодо
`Architecture.tsx`; порожня харнес-перевірка (тепер контракт + контроль). По ходу знайдено й
виправлено реальний баг: `e.target instanceof Node` завжди false для елемента з іншого realm —
фільтр подій фрейма мовчки не спрацьовував.

**Відхилення від плану:** немає. Додано понад список файлів лише атрибут `data-shell-scroller`
у двох шеллах (обидва — у списку `**Files:**`), щоб перевірка працювала й для проєктного шелла,
де скрол віддає не `<main>`.

**DEFERRED**
- Юніт-тест інваріанта «діти не перемонтовуються» (порада ревʼю): у `web` немає test-runner'а
  (рішення D7) — зафіксовано як follow-up, покрито зондом і структурою коду.
- Проміжний стан: fill увімкнено на 8 роутах, а сторінки адаптуються у фазах 2-4. Нічого не
  публікується всередині плану — усі фази лягають в одну гілку.
- Esc не долітає з cross-origin iframe (Serena) — обмеження браузера, зафіксоване в коді (D6).
