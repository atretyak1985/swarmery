# Phase 3 — Graphify + Serena на той самий примітив

**Covers:** SC-1, SC-2, SC-3, SC-4
**Depends on:** Phase 1
**Files:** `tools/swarmery/web/src/pages/Graphify.tsx`, `tools/swarmery/web/src/pages/Serena.tsx`

## Agent prompt (copy-paste)

> Працюєш у `/Volumes/Work/swarmery/tools/swarmery/web`. Фаза 1 дала `handle.fill` +
> `useFillRoute()` і `<ExpandableSection>`; Фаза 2 — референсну реалізацію на
> `src/pages/Architecture.tsx`. Повтори той самий патерн, не вигадуючи нового.
>
> **Graphify (`src/pages/Graphify.tsx`).**
> Корінь сторінки → flex-колонка на всю висоту; тулбарна `<Card>` (`:76-98`) — `shrink-0`;
> блок з iframe (`:99-107`) — `flex-1 min-h-0`; замість
> `h-[calc(100vh-180px)]` (`:105`) — `h-full w-full`.
> Додай кнопку `⛶ expand` у тулбар і оберни область візуалізації в `<ExpandableSection>`
> з `aria-label="graphify visualization"`. `key={project.id}` на iframe лишається як є —
> ремонт лише при зміні проєкту, не при expand.
> Стан `Empty` (`:108-116`) теж має жити у fill-колонці й не розтягувати сторінку.
>
> **Serena (`src/pages/Serena.tsx`).**
> Та сама операція: корінь → flex-колонка, картка статусу з кнопками й `details` log tail
> (`:195-217`) — `shrink-0`, блок iframe (`:218-228`) — `flex-1 min-h-0`, замість
> `h-[calc(100vh-220px)]` (`:225`) — `h-full w-full`, кнопка `⛶ expand` + `<ExpandableSection>`
> з `aria-label="serena dashboard"`.
> **Важливо:** iframe Serena вантажить `project.dashboardUrl` — це ЧУЖИЙ origin, тому
> інжекція CSS усередину неможлива й не потрібна; лише зовнішня висота та expand. Зафіксуй це
> одним коментарем, щоб наступний не шукав, чому тут немає embed-стилю.
> Врахуй, що `details` з log tail може розкриватися — при розкритті сторінка НЕ повинна
> починати скролитись цілком: дай самому `details`-вмісту обмежену висоту з власним скролом
> (у стилі решти сторінок: `max-h-…` + `overflow-y-auto`).
>
> **Перевірка:** `npx tsc --noEmit`, `npm run lint`, `npm run build`; далі `VITE_MOCK=1 npm run dev`
> і перевірка `/graphify`, `/p/<slug>/graphify`, `/serena`, `/p/<slug>/serena` у 1440×900 і 390×844
> (mock має фікстури: `src/mock/data.ts:2797-2810` — Serena одна running/одна stopped, Graphify
> один із viz і один без).

## Acceptance criteria

- [x] `grep -n "calc(100vh\|calc(100dvh" src/pages/Graphify.tsx src/pages/Serena.tsx` — нуль входжень.
- [x] `/graphify` і `/p/<slug>/graphify`: немає вкладеного вертикального скролу, тулбар (селектор проєкту + «graph built …» + expand) завжди видимий, візуалізація займає решту висоти.
- [x] `/serena` і `/p/<slug>/serena`: те саме; картка статусу з кнопками лишається видимою, iframe дашборда займає решту висоти.
- [x] Обидві сторінки мають кнопку `⛶ expand`, що розгортає саму вбудовану область; Esc/close згортають, фокус вертається на кнопку.
- [x] Expand/collapse на Graphify не перезавантажує iframe (у Network немає повторного запиту viz-файлу).
- [x] Розкритий `details` з log tail на Serena скролиться сам і не змушує сторінку скролитись цілком.
- [x] Порожні стани (`Empty` у Graphify при `hasViz === false`, Serena при `state !== 'running'`) виглядають коректно у fill-колонці — без розтягнутої пустої області з окремим скролом.
- [x] `npx tsc --noEmit`, `npm run lint`, `npm run build` — чисто.

## Completion Report

**Status:** DONE — усі 8 критеріїв виконано. Коміт `366cdf7` на `swarm/plan-422` (лише локально).

**Що зроблено** (точний повтор референсу з фази 2, без локальних винаходів)
- `src/pages/Graphify.tsx` (+57/−8): корінь — fill-колонка, тулбарна `Card` — `shrink-0`,
  область візуалізації обгорнута в `<ExpandableSection aria-label="graphify visualization">`
  (сама дає `flex min-h-0 flex-1 flex-col`), iframe — `h-full w-full` замість
  `h-[calc(100vh-180px)]`, `key={project.id}` без змін, `⛶ expand` у тулбарі, `Empty` —
  content-sized `shrink-0`.
- `src/pages/Serena.tsx` (+88/−29): те саме з `aria-label="serena dashboard"`, iframe
  `h-full w-full` замість `h-[calc(100vh-220px)]`; тіло `details` з log tail отримало
  `max-h-40 overflow-y-auto`; доданий коментар, що `dashboardUrl` — ЧУЖИЙ origin, тому
  інжекція CSS/теми (як в Architecture) тут неможлива, а не забута.

**Верифікація** (контролер, worktree `plan-422`, build+preview :5199)
`npx tsc --noEmit` ✅ · `npm run lint` ✅ (188) · `VITE_MOCK=1 npm run build` ✅ ·
харнес скріншотів ✅ (28 `✓`) · `grep -cE "calc\(100vh|calc\(100dvh"` у обох файлах → **0**.
Playwright-зонд — **39/39** (`reports/probes/phase-3-graphify-serena.probe.mjs`):
- 1440×900 і 390×844 × `/graphify`, `/p/swarmery/graphify`, `/serena`, `/p/swarmery/serena`:
  документ не скролить, `[data-shell-scroller]` — `overflow-y: hidden`, жоден контейнер
  шелла не скролить, картка тулбара/статусу видима;
- порожні стани (`/p/orders-api/{graphify,serena}`) — без розтягування й власного скролу;
- Graphify expand → Esc: iframe — той самий DOM-вузол, фокус повернувся на кнопку;
- Serena: оверлей із правильним `aria-label`, Esc згортає, фокус повертається;
- log tail (зупинений інстанс): `overflow-y: auto`, `max-height: 160px`; штучно роздутий до
  1376px у боксі 158px — скролиться сам (`scrollTop=400`), документ лишається 900≤900.

**Ревʼю:** APPROVED, якість **5/5** — «faithful repeat of the Phase 2 reference with no local
re-implementation». Критичних і важливих зауважень немає.

**Відхилення від плану**
- Для Serena при `state !== 'running'` НЕ додано окремий `Empty`: сторінка ніколи його там не
  мала, а нова копірайтинг-UI не специфікована планом. Ревʼю визнало це правомірним читанням
  критерію 7 (falsifiable частина — «без розтягнутої області з власним скролом» — виконана).
- Перевірка «немає повторного запиту viz-файлу» спирається на доказ «той самий DOM-вузол», бо
  в mock-режимі viz-файл узагалі не запитується (лічильник 0→0 нічого не доводив би).

**DEFERRED у фазу 5 (sweep)** — усі три виявлені ревʼю дрібниці, свідомо однаково для всіх сторінок:
- `expanded` не скидається, коли зникає сама панель (проєкт зупинили під час fullscreen) —
  та сама характеристика є і в `Architecture.tsx`, тож правити треба одноманітно, найкраще
  всередині `ExpandableSection`;
- рядок помилки `failed` на Serena без `break-all` (ризик горизонтального скролу на 390px);
- уточнити коментар про вихід із розгорнутого cross-origin фрейма (виходом є `✕ close`).
