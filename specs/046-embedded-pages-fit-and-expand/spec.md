# Spec — вбудовані сторінки дашборда: fit-to-shell + expand секції

## Problem statement

Сторінки дашборда з вбудованим вмістом хардкодять висоту від розмірів **вікна**, хоча скролить
не документ, а внутрішній контейнер шелла:

| Сторінка | Файл | Хардкод |
|---|---|---|
| Architecture | `tools/swarmery/web/src/pages/Architecture.tsx:352` | `h-[calc(100vh-180px)]` |
| Graphify | `tools/swarmery/web/src/pages/Graphify.tsx:105` | `h-[calc(100vh-180px)]` |
| Serena | `tools/swarmery/web/src/pages/Serena.tsx:225` | `h-[calc(100vh-220px)]` |
| Docs | `tools/swarmery/web/src/pages/Docs.tsx:200` | `desk:max-h-[calc(100dvh-56px-26px)]` |

Справжні скролери:

- глобальний шелл — `src/App.tsx:244` (`flex h-dvh flex-col`) → `header h-14` (`:246`) →
  `<main className="min-w-0 flex-1 overflow-y-auto pb-[72px] desk:pb-0">` (`:365`);
- проєктний шелл — `src/workspace/ProjectWorkspaceLayout.tsx:209`
  `<main className="flex min-w-0 flex-1 flex-col overflow-hidden">` → мобільна таб-стрічка
  `desk:hidden` (`:211`) → `<div className="flex min-h-0 flex-1 flex-col overflow-y-auto">`
  (`:216`); нижче в тій самій колонці — `TerminalDock` і `StatusBar` (`h-9`, in-flow, не `fixed`).

Наслідки для оператора:

1. **Подвійний вертикальний скрол** — вбудована область завжди вища за доступну; колесо мишки
   робить різне залежно від позиції курсора.
2. **Тулбар їде геть** — селектор проєкту, staleness і кнопки `rebuild`/`fullscreen`
   (`Architecture.tsx:258-310`) відскролюються нагору.
3. **Карта обрізана** — `architecture-map.html` розрахована на повне вікно: `map.html.tpl:20`
   `body{height:100vh;overflow:hidden}`, `:63` `#inspector{position:fixed;bottom:20px;max-height:44vh}`,
   `:35` `#boardwrap{flex:1;overflow:auto}`, `:51` `#side{overflow-y:auto}`. У вищому за видиму
   область iframe таби (`:94`), панель Steps (`:99-105`) та інспектор виїжджають за межі видимого.
4. **Fullscreen розгортає не те** — локальний `full`-стан (`Architecture.tsx:123,338-360`) робить
   `fixed inset-0` на всій області сторінки; аналога немає в Graphify, Serena, Docs, а на Planning
   секція інтерв'ю (`PlanningMode.tsx:750-775`) лежить після скролу серед інших карток.

Корінь один: немає спільного примітива «вписатися в доступну висоту» і немає спільного примітива
«розгорнути саму секцію».

## User stories

- **Як оператор**, що читає архітектурну карту, хочу один скрол — усередині карти — і завжди
  видимий тулбар.
- **Як оператор** хочу розгортати на весь екран саму робочу секцію (карту, граф, документ,
  інтерв'ю), а не «всю сторінку», і повертатися по Esc туди, де був.
- **Як оператор** у проєктному шеллі хочу, щоб вміст не залазив під мобільну таб-стрічку і не
  обрізався над `TerminalDock`/`StatusBar`.
- **Як оператор** на Planning хочу розгорнути секцію інтерв'ю, не втративши введену відповідь.
- **Як розробник дашборда** хочу, щоб fill-режим оголошувався в одному місці й однаково працював
  в обох шеллах — без `ResizeObserver`, `vh`-математики й магічних `-180px`.

## Acceptance criteria

- [x] **SC-1** — На `/architecture`, `/p/<slug>/architecture`, `/graphify`, `/p/<slug>/graphify`, `/serena`, `/p/<slug>/serena`, `/docs`, `/docs/<slug>` вбудована область скролиться сама, а контейнер шелла і документ — ні (жодного вкладеного вертикального скролбара у вікні 1440×900).
- [x] **SC-2** — У `Architecture.tsx`, `Graphify.tsx`, `Serena.tsx`, `Docs.tsx` немає жодного `calc(100vh…)`/`calc(100dvh…)`, і для підгонки висоти не додано ні `ResizeObserver`, ні вимірювань у JS — тільки CSS flex (`h-full` + `min-h-0`).
- [x] **SC-3** — Тулбар кожної вбудованої сторінки (селектор проєкту, staleness, rebuild, expand) залишається видимим, поки вбудований вміст прокручений донизу.
- [x] **SC-4** — Expand розгортає саму робочу секцію; Esc і кнопка close повертають назад; фокус вертається на кнопку expand; `<iframe>` не ремонтується — стан вбудованого вмісту (вибраний вузол карти, позиція скролу) зберігається.
- [x] **SC-5** — Усередині вбудованої `architecture-map.html` таби, панель Steps і `#inspector` повністю в межах видимої області; `#boardwrap` і `#side` мають власний скрол, зовнішнього другого скролу немає.
- [x] **SC-6** — На `/p/<slug>/planning` секція інтерв'ю (QuestionCard + RunningPlanPanel) і секція транскрипту/raw-reply розгортаються на весь екран; введений текст і вибрані опції після expand/collapse збережені.
- [x] **SC-7** — Fill-режим оголошується один раз у таблиці роутів (`src/main.tsx`) і читається обома шеллами; у шеллах немає дубльованих списків шляхів і порівнянь `pathname` рядками.
- [x] **SC-8** — Не-fill сторінки (Overview, Board, Sessions, Approvals, Analytics, Retro, Plans, System) скролять як раніше.
- [x] **SC-9** — На Docs рейл документації та «On this page» не обрізаються в жодному шеллі; перехід на інший `docs/<slug>` скролить вміст на початок, а `#hash`-анкор і клік у TOC ведуть до правильної секції.
- [x] **SC-10** — `npx tsc --noEmit`, `npm run lint`, `npm run build` у `tools/swarmery/web` чисті; `scripts/screenshot.mjs` містить перевірку на відсутність вкладеного вертикального скролу і проходить для всіх fill-роутів.
