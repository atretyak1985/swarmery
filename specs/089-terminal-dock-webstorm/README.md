# Термінальний док у стилі WebStorm

**Started:** 2026-11-24 · **Status:** archived

## In plain words

Термінал унизу дашборда стане схожим на вікно Terminal у WebStorm. Його можна буде згорнути однією кнопкою і повернути з тією самою живою сесією, розгорнути на всю колонку або на весь екран. Таби з Claude називатимуться за назвою сесії, а перезапуск повертатиме ту саму розмову. Таби можна буде перетягувати, міняти місцями і ділити термінал на кілька панелей горизонтально чи вертикально, як у WebStorm. Розкладка збережеться після перезавантаження, і жодна з цих дій не вбиває запущену в терміналі програму.

## Objective

Доробити нижній термінальний док SPA `tools/swarmery` (React 19 + Vite + Tailwind 4) до ергономіки WebStorm у межах п'яти рішень інтерв'ю (D-1…D-6):

- вищий хідер;
- «—» (згорнути) повністю ховає док, а повертає його StatusBar;
- «максимізувати» в колонці та справжній Fullscreen API;
- Claude-таби прив'язані до сесії через `--session-id`, а назву беруть із демона;
- рекурсивне дерево сплітів із нативним HTML5 drag-and-drop і клавіатурним меню таба.

Лише web: бекенд не змінюється. Ефективна назва сесії вже віддається як `COALESCE(s.custom_title, s.title)` (`tools/swarmery/internal/api/handlers.go:585`), а `GET /api/sessions/{id}` уже приймає UUID (`handlers.go:806-832`).

## Architecture decisions (grounded in the code)

- **PTY живе, поки змонтований XTerm.** Cleanup у `tools/swarmery/web/src/terminal/XTerm.tsx:175-186` закриває WebSocket, і демон убиває шел. Звідси правило для всього плану: згортання, максимізація, fullscreen і перенос між групами — це лише CSS, позиція й видимість. XTerm ніколи не перемонтовується. Наявний механізм — `dockView` (`TerminalDock.tsx:441`), який ховає док атрибутом `hidden`.
- **Плаский стабільний шар терміналів (фаза 4).** Усі XTerm рендеряться одним списком `state.tabs.map(tab => <div key={tab.id}>…)` під одним і тим самим батьком. Кожен такий div абсолютно позиціонується в прямокутник своєї групи, який рахує чиста функція `layoutRects` (фаза 3). Смуги табів, межі сплітів і drop-зони — окремий шар-сусід. Перенос таба змінює лише `style`, а React не перемонтовує вузол, бо батько й ключ ті самі.
- **DockState v2 (фаза 3).** `{ version: 2, open, tabs: TermTab[], layout: LayoutNode, focusedGroupId }`, де `LayoutNode = { kind:'group', id, tabIds, activeId } | { kind:'split', id, dir:'row'|'column', sizes:number[], children:LayoutNode[] }`. Масив `tabs` залишається, тому `ProjectWorkspaceLayout.tsx:153` (`dock.tabs.length`) і `openWorktreeTerminal` (дедуп за cwd) працюють як раніше. Ключ localStorage `swarmery.term.dock.<slug>` (`ProjectWorkspaceLayout.tsx:52-64`) той самий. `loadDock` мігрує v1 `{open, tabs, activeId}` в одну групу.
- **Claude-сесія (фаза 2).** `TermTab.run` залишається маркером типу (`CLAUDE_COMMAND`). Додається `TermTab.sessionId?: string`. Набраний текст рахує чиста `claudeCommandFor(tab, known)`: `claude --resume <uuid>` або `claude --session-id <uuid>`. Факт, що демон знає сесію, береться з `fetchSession(uuid)` (`web/src/api.ts:530`; 200 — знає, 404 — ні) і з WS-кадрів `session_started`/`session_updated` (`web/src/lib/ws.ts:119` `useLiveUpdates`, payload `Session` з `sessionUuid` і `title`, `web/src/api/types.ts:346-380`).
- **Взаємодія з механізмом «armed/Start» (WIP на 2026-11-24).** У робочому дереві primary checkout зараз незакомічена зміна іншої сесії. Таб, відновлений після перезавантаження, вже не набирає `run` сам, а показує смугу «Start» (`TerminalDock.tsx:98-142, 329-391`; також `XTerm.tsx` і `TerminalDock.restart.test.tsx`). Фаза 2 будує Start/Restart поверх неї. Фаза 1 не стартує, доки ця зміна не в `origin/main` (стоп-умова в Guard).
- **Максимізація (D-3).** Стан `maximized` живе в `ProjectWorkspaceLayout` (`workspace/ProjectWorkspaceLayout.tsx:116-156`): `<main hidden={maximized}>`, а док отримує `flex-1` замість фіксованої висоти. Fullscreen: `requestFullscreen()` на корені дока, синхронізація через `fullscreenchange`, а там, де є Keyboard Lock API, — `navigator.keyboard.lock(['Escape'])`. Esc потрібен Claude Code для переривання; утримання Esc виходить із fullscreen.
- **Хідер (D-6).** Глобальний хідер: підпис, «+», Claude Code, A−/A+, Clear, а праворуч «максимізувати», «fullscreen», «—». Коли група одна, її смуга табів вбудована в хідер (вигляд як зараз). Коли груп кілька, кожна має смугу над своєю панеллю. Іконок-бібліотеки в `web/package.json` немає, тому іконки — inline SVG у новому `terminal/DockIcons.tsx`.
- **Drag-and-drop (D-4).** Нативний HTML5 DnD (як `workspace/TaskCard.tsx`): `dataTransfer` з id таба. Під час перетягування над панелями з'являється прозорий шар drop-зон, щоб xterm не ковтав події. Ціль рахує чиста `dropTarget(rect, point)`. Клавіатурний еквівалент — меню таба. Ресайз меж зроблено на pointer events, як наявний handle (`TerminalDock.tsx:144-158`).

## Phase sequencing

| # | Phase | Doc | Depends on | Size | Parallelizable |
|---|-------|-----|------------|------|----------------|
| 1 | Хідер і керування вікном (згорнути, максимізувати, fullscreen) | `phase-1-header-window-controls.md` | — | M | так, з 3 |
| 2 | Claude-таб прив'язаний до сесії, назва з демона | `phase-2-claude-session-binding.md` | 1 | M | так, з 3 |
| 3 | Модель DockState v2: дерево сплітів, міграція, чисті операції | `phase-3-layout-tree-model.md` | — | M | так, з 1 і 2 |
| 4 | Рендер сплітів, drag-and-drop, меню таба | `phase-4-splits-dnd-render.md` | 2, 3 | L | ні |
| 5 | Quality gate: збірка, тести, i18n, жива перевірка | `phase-5-quality-gate.md` | 4 | S | ні |

**Critical path:** 1 → 2 → 4 → 5. Фаза 3 створює лише нові файли (`terminal/layout.ts` і тест), тож може йти паралельно з 1–2 і має бути злита до старту 4.

## Decisions

- **D-1** (expensive, decided) — Яку модель розділення (split) терміналу будуємо? → Дерево сплітів як у WebStorm (reason: Модель визначає збережений у localStorage формат DockState і архітектуру рендеру XTerm; зміна після реалізації означає ще одну міграцію і переписування drag-and-drop.)
- **D-2** (cheap, decided) — Звідки Claude-таб бере назву сесії? → Прив'язка до сесії через --session-id + назва з демона (reason: Зачіпає лише логіку назви таба та одне додаткове опційне поле в TermTab; зміна джерела потім — локальна переробка без міграції даних.)
- **D-3** (cheap, decided) — Що саме займає термінал у режимі «на весь екран»? → Обидва: максимізація в колонці + справжній Fullscreen API (reason: Лише CSS-стан і кнопка в хідері, без збереженого формату; змінити область розгортання потім — локальна правка.)
- **D-4** (expensive, decided) — На чому будуємо перетягування табів і drop-зони сплітів? → Нативний HTML5 DnD + контекстне меню таба для клавіатури (reason: Рушій перетягування — фундамент усього шару взаємодії сплітів; заміна після реалізації означає переписати drag-логіку, drop-зони та їхні тести.)
- **D-5** (cheap, decided) — Як виглядає термінал після натискання «—» (згорнути)? → Повністю сховати, як WebStorm (повернення через StatusBar «Terminal») (reason: Лише UI-стан дока; додати або прибрати режим «смуга хідера» потім — локальна правка без міграції даних.)
- **D-6** (cheap, decided) — Як розкласти хідер і смуги табів, коли док розділено на групи? → Глобальний хідер + власна смуга табів у кожній групі (reason: Чисто презентаційне рішення над тим самим деревом DockState v2; перенесення кнопок чи смуг потім — локальна правка компонентів.)

## Cross-cutting risks

- **Перемонтування XTerm = вбита сесія.** Будь-яка зміна батька або ключа XTerm-вузла закриває PTY. Фаза 4 має тест, що рахує монтування фейкового XTerm (патерн `TerminalDock.restart.test.tsx:20-39`) при переносі, спліті та злитті.
- **Паралельна незакомічена робота в `TerminalDock.tsx` / `XTerm.tsx`.** Інша сесія зараз їх редагує. Фаза 1 стартує лише після того, як ця зміна в `origin/main`, інакше буде конфлікт.
- **Esc у fullscreen.** Без Keyboard Lock (Safari/Firefox) Esc виходить із fullscreen і не доходить до Claude Code. Це прийнятно й задокументовано в підказці кнопки.
- **Міграція localStorage.** Пошкоджений v2 не повинен ламати сторінку: `normalizeDock` і fallback `emptyDock()`, так само як `loadDock` робить зараз.
- **i18n.** Нові рядки потрібно видобути (`npm run i18n:extract`) і перекласти в `locales/uk/*.po`. Lingui 6 CLI мовчки нічого не робить на Node < 22.18. Форматер — biome; ніколи не запускати `npx prettier` у `web/`.
- **Тести локалей у worktree фаз.** Відомо, що 40 тестів локалей падають у daemon-worktree через dynamic import `.mjs`; у свіжому worktree після `npm ci` вони проходять. Перед тим як вважати падіння регресією, перезапустити `npm ci`.

## Definition of Done

- Усі SC-1…SC-16 зі `spec.md` відмічені.
- `npm run build`, `npm test`, `npm run lint` і `npm run i18n:check` у `tools/swarmery/web` зелені.
- Жива перевірка на `:7777` після `make install` (фаза 5, [MANUAL]): згортання, максимізація і fullscreen зберігають сесію; Claude-таб отримує назву; спліт перетягуванням і після перезавантаження.
- Зміни злиті в `main` через PR, і кожен PR заповнює `.github/PULL_REQUEST_TEMPLATE.md` з реальним виводом гейтів.
