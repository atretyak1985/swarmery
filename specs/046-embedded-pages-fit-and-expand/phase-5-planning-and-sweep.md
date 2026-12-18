# Phase 5 — Planning: expand секції інтерв'ю + фінальна перевірка

**Covers:** SC-6, SC-10
**Depends on:** Phase 1, 2, 3, 4
**Files:** `tools/swarmery/web/src/pages/PlanningMode.tsx`, `scripts/screenshot.mjs`

## Agent prompt (copy-paste)

> Працюєш у `/Volumes/Work/swarmery/tools/swarmery/web`. Фази 1-4 завершені: є
> `<ExpandableSection>` у `src/components/ui.tsx` і fill-режим для вбудованих сторінок.
>
> **1. Planning — expand секції, БЕЗ fill для сторінки.**
> Файл `src/pages/PlanningMode.tsx` (827 рядків). Сторінка лишається звичайною скрол-сторінкою
> (роут `planning` не має `handle.fill` — не додавай), бо це вертикальна стопка карток:
> intake (`:667-707`), thinking (`:709-748`), awaiting-інтерв'ю (`:750-775`), raw-reply
> (`:777-806`), `HowItWorks` (`:808`).
> Оберни у `<ExpandableSection>`:
> - секцію інтерв'ю — сітку `:754-774` (QuestionCard + RunningPlanPanel), `aria-label="planner interview"`;
> - секцію raw-reply/транскрипту `:780-805`, `aria-label="planner reply"`.
> Кнопку `⛶ expand` додай у заголовок відповідної секції (для інтерв'ю — у картку
> `runHeader('Planner is asking')` `:753`), у стилі кнопок цієї сторінки
> (`font-mono text-[11px] text-ink-dim hover:text-brand`).
> **Критично для SC-6:** `QuestionCard` (`src/pages/planning/QuestionCard.tsx`) тримає локальний
> стан відповіді (вибрані опції, текст «Other»). Тому при expand/collapse його не можна
> перемонтовувати: обгортка змінює тільки класи, `key={status.currentQuestion.id}` (`:757`)
> лишається незмінним. Перевір це вручну: введи текст → expand → collapse → текст на місці.
> У розгорнутому стані сітка `desk:grid-cols-3` має користатися висотою: QuestionCard і
> RunningPlanPanel отримують власний `overflow-y-auto` (`min-h-0`), щоб довгий список опцій
> читався без скролу всієї сторінки.
>
> **2. Фінальна перевірка (харнес).**
> У `scripts/screenshot.mjs` доведи `assertNoNestedVerticalScroll` (додано у Фазі 1) до всіх
> fill-роутів і зроби скріншоти: `/architecture`, `/graphify`, `/serena`, `/docs/<slug>` на
> 1440×900 і `/docs` на 390×844 — за патерном існуючих викликів `shot(...)` (`:71-100`).
> Іменування файлів — у стилі наявних (`architecture-desktop.png`, …). Якщо в mock-режимі iframe
> не вантажиться (шляхи `/api/...`), додай короткий коментар про це біля виклику — перевіряємо
> геометрію, а не вміст.
> Проженіть увесь набір і переконайтесь, що не-fill сторінки (`/`, `/sessions`, `/approvals`,
> `/sessions/1`) не змінилися.
>
> **3. Прибирання.** `grep -rn "calc(100vh\|calc(100dvh" src/pages/` — у чотирьох переведених
> сторінках нуль; якщо десь лишився `100vh` в інших файлах (напр. `src/pages/Overview.tsx:1231`
> `wide:min-h-[calc(100vh-56px)]`) — НЕ чіпай, це не-fill сторінка і поза обсягом; лише
> зафіксуй у Completion Report як відомий залишок.
>
> **Перевірка:** `npx tsc --noEmit`, `npm run lint`, `npm run build`, повний прогін
> `node scripts/screenshot.mjs` проти `VITE_MOCK=1 npm run dev`.

## Acceptance criteria

- [x] Секція інтерв'ю на `/p/<slug>/planning` має кнопку `⛶ expand`, що розгортає саму секцію (QuestionCard + RunningPlanPanel) на весь екран; Esc/close згортають, фокус вертається на кнопку.
- [x] Введений текст у полі «Other» і вибрані опції збережені після expand → collapse (перевірено вручну на живому даемоні під час активного інтерв'ю або на mock-фікстурі awaiting_answer).
- [x] У розгорнутому стані довгий список опцій і RunningPlanPanel скролять кожен у своїй колонці; сторінка під оверлеєм не скролиться (`body` заблокований).
- [x] Секція raw-reply/транскрипту також розгортається й згортається тим самим примітивом.
- [x] Роут `planning` НЕ має `handle.fill` — сторінка Planning поза розгорнутим станом скролиться як раніше.
- [x] `assertNoNestedVerticalScroll` викликається для `/architecture`, `/graphify`, `/serena`, `/docs/<slug>` і проходить; нові скріншоти цих роутів з'явилися у `web/screenshots/`.
- [x] Повний прогін `node scripts/screenshot.mjs` зелений, включно з існуючими `assertNoHorizontalScroll` і скріншотами не-fill сторінок.
- [x] `grep -rn "calc(100vh\|calc(100dvh" src/pages/Architecture.tsx src/pages/Graphify.tsx src/pages/Serena.tsx src/pages/Docs.tsx` — нуль; будь-які залишки в інших файлах перелічені в Completion Report як поза обсягом.
- [x] `npx tsc --noEmit`, `npm run lint`, `npm run build` — чисто; усі SC-1…SC-10 зі `spec.md` відмічені.

## Completion Report

**Status:** DONE — усі 9 критеріїв виконано, SC-1…SC-10 у `spec.md` відмічені.
Коміт `11b1702` на `swarm/plan-422` (лише локально, без push).

**Що зроблено**
- `src/pages/PlanningMode.tsx` (+150/−28): секція інтерв'ю (QuestionCard + RunningPlanPanel) і
  секція raw-reply/транскрипту обгорнуті в `<ExpandableSection>` з `aria-label="planner
  interview"` / `"planner reply"`; `⛶ expand` у заголовку відповідної секції у стилі кнопок цієї
  сторінки; у розгорнутому стані колонки мають власний `overflow-y-auto` + `min-h-0`.
  `key={status.currentQuestion.id}` і структура дерева не змінюються — QuestionCard не
  перемонтовується. Роут `planning` НЕ отримав `handle.fill`, `main.tsx` не змінювався.
- `scripts/screenshot.mjs` (+37/−10): fill-інваріант тепер їде на `shot(..., { fill: true })`,
  тож роут, що отримує скріншот, автоматично отримує й перевірку. Покрито `/architecture`,
  `/graphify`, `/serena`, `/docs/neutrality`, `/p/orders-api/architecture` (1440×900) і `/docs`
  (390×844 та 1440×900) + контроль на не-fill `/sessions`.
- `src/components/ui.tsx` (+29): один уніфікований скид `expanded` при демонтажі секції
  (folded-in item a) і `className?` у `ExpandButton`, щоб Planning використовував той самий
  компонент у власному «скіні», а не власну копію семантики.
- `src/pages/Serena.tsx` (+6/−1): `break-all` на рядку помилки `failed` (folded-in item b).

**Верифікація** (контролер, worktree `plan-422`, build+preview :5199)
`npx tsc --noEmit` ✅ · `npm run lint` ✅ (188) · `node --check scripts/screenshot.mjs` ✅ ·
`VITE_MOCK=1 npm run build` ✅ · **повний прогін харнеса — 48 `✓`, 0 помилок**.
Власний зонд Planning — **22/22** (`reports/probes/phase-5-planning.probe.mjs`): planning не
fill-роут (шелл лишається `auto`); інтерв'ю доходить до `awaiting_answer`; вибір опції «Other»
відкриває текстове поле; після введення тексту expand дає `[role=dialog]` з правильним
`aria-label` і заблокованим `body`; **вузол QuestionCard — той самий DOM-елемент під час і після
згортання, введений текст і вибрана опція збережені (SC-6)**; Esc згортає, фокус повертається на
кнопку, `body` розблоковано; сторінка після цього скролить як раніше.
**Регресія:** оскільки фаза чіпала `ui.tsx`, повторно прогнано ВСІ архівні зонди попередніх фаз
проти цієї збірки — фаза 1: 36/36, фаза 2 (справжня `architecture-map.html`): 34/34,
фаза 3: 39/39, фаза 4: 31/31 — усі ALL PASS.

**Ревʼю:** спочатку NEEDS CHANGES — не через код, а через незаповнені артефакти плану
(критерій 9) і одну прогалину харнеса. Виправлено обидва: додано перевірку fill у **проєктному**
шеллі (`/p/orders-api/architecture`) — доти всі виклики були лише в глобальному шеллі, і
зламаний `min-h-0` у `ProjectWorkspaceLayout` лишив би харнес зеленим; локальний
`expandTrigger` замінено на `<ExpandButton className=…>`, щоб семантика жила в одному місці.
Ревʼю окремо перевірило найризикованішу зміну — скид `expanded` при демонтажі — і винесло
вердикт «keep as written»: cleanup виконується у commit-фазі (не під час рендера), `expandedRef`
оновлюється ефектом без deps, усі чотири споживачі гейтять тригер тією самою умовою, що й секцію,
тож секція не може змонтуватись уже розгорнутою; refcount скролу і `escStack` лишаються збалансованими.

**Відхилення / свідомі рішення**
- `runHeader` отримав необов'язковий третій аргумент `trailing` — хірургічний спосіб покласти
  тригер лише в заголовок інтерв'ю, не чіпаючи заголовки «Planner thinking» / «Writing the plan».
- Наслідок скиду `expanded` при демонтажі: після «Submit answer» блок інтерв'ю зникає на час
  роздумів планувальника, тож **наступне питання відкривається згорнутим**, а не повертає оверлей
  поверх спінера. Це задокументовано коментарем у `PlanningMode.tsx`. План цього не регламентує;
  якщо оператор захоче безперервності — секцію треба підняти так, щоб вона не демонтувалась між
  питаннями (окремий follow-up).
- У mock-режимі два стани недосяжні: raw-reply (`currentQuestion === null && rawReply !== null`)
  і достатньо довгий список опцій, щоб колонки реально прокрутились. Перше й друге виконавець
  перевірив на застабленій збірці (`page.route()`, без змін у коді); у моєму зонді колонкові
  скролери підтверджені структурно (діапазон 0 на короткому фікстурному питанні).

**Відомий залишок поза обсягом:** `src/pages/Overview.tsx:1231` `wide:min-h-[calc(100vh-56px)]` —
не-fill сторінка, план явно велів не чіпати. У чотирьох переведених сторінках `calc(100vh|100dvh)`
рівно нуль.

**Follow-ups, зафіксовані для наступних задач**
- Чи потрібен TOC на мобільному в Docs (уточнення критерію 7 фази 4).
- Вкладені скролпорти не фокусуються з клавіатури (`tabindex={0}` + `role="region"`).
- `src/pages/docsRail.ts` (`groupDocs`) — має тест, але не має споживача.
- Вбудована карта на 390px непридатна через 732px `<header>` самого артефакту
  (`plugins/architecture-pack`, поза обсягом за D4).
- Безперервність розгорнутого стану між питаннями інтерв'ю (див. вище).
