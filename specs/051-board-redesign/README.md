# Board redesign v2 — task-id `2026-09-01-board-redesign`

**Started:** 2026-09-01 · **Status:** archived

## Objective

Борд і картка задачі мають за 5 секунд відповідати людині на «що за задача, звідки, у якому стані, що від мене треба». Диспетчер лишається сервісом під бордом: його ручки ховаються за розумними дефолтами, а не займають половину модалки.

Тригер: захоплена з сесії задача (`taskcap`) лежить в Inbox 12 днів; модалка показує 8 полів конфігурації, сирий статус `queued`, порожні `branch —` / `worktree —`, а сама задача не має ні цитати з сесії, ні дати авто-архіву.

## Prior work — що вже зроблено планом `2026-08-10-board-redesign` (усі 5 фаз закриті)

Цей план **не повторює** зроблене. Перевірено проти коду (`tools/swarmery`, `web/src/workspace`, `internal/api/tasks_board.go`, `internal/dispatch/service.go`):

| Уже є | Де |
|---|---|
| Три лейни Inbox / Working (Queued + Running) / Review + згорнута history-стрічка (Done + Archived) | `boardModel.ts:39` `BOARD_LANES`, `pages/Board.tsx:425-500` |
| Дії на картках по лейнах: Inbox → Run / Plan / Dismiss; Queued; Running; Review → Review… / Mark done | `TaskCard.tsx:155-330` |
| Review loop у модалці: Re-verify, Land, Re-run with feedback, Discard | `TaskModal.tsx:490-601`, `POST /api/board/tasks/{id}/{rerun,discard,land}` |
| Автовибір playbook (`plan-first` для >1500 байт або з deps, інакше `standard`) і штамп на картку; `quick-fix` — лише alias | `dispatch/service.go:773-820`, `playbooks/registry.go:66` |
| Sweeper: non-manual картки в `triage` архівуються через 14 днів (`SWARMERY_INBOX_TTL`) | `taskcap/sweep.go:12,30`, `cmd/swarmery/main.go:1270` |
| Порядок диспетчу priority asc → created_at asc → id asc | `dispatch/service.go:382` |
| Нова задача вимагає лише title (порожній prompt = title) | `NewTaskModal.tsx:130-142` |

## Що лишилось (реальні розриви)

1. **Провенанс захопленої задачі неповний.** Є тільки `origin` + `origin_session_id` (`migrations/0048_task_capture.sql:33-35`); цитата ходу — лише проза, дописана в `prompt` (`ingest/capture.go:533`). Немає turn id, окремої цитати, файлів. Тому UI не може показати «звідки» інакше, ніж «з сесії #N».
2. **Stale не видно.** TTL знає тільки демон; DTO не має `staleAfter`; фронт має власну константу `AMNESTY_AGE_DAYS = 7` (`boardModel.ts:208`), яка не збігається з 14-денним TTL.
3. **Словник станів роздвоєний.** Модалка рендерить сирий `task.status` (`queued`, `TaskModal.tsx:626`), меню переміщення підписує колонку `todo` як `Todo` (`boardModel.ts:20`), а лейн називає ту саму групу `Queued` (`Board.tsx:468`).
4. **Модалка — один компонент на всі стани (688 рядків).** Конфігурація диспетчера (priority, model, agent, playbook, file scope, dependencies) стоїть нарівні з brief, блок dispatcher показує `—` для задач, що не бігли, review-блок додає ще 4 кнопки.
5. **Три ручки без пояснення.** `model` перекриває playbook-модель (`service.go:920-931`), `agent` — ортогональний префікс `@agent:` до промпту, `playbook` задає стейджі й permission mode. Валідації комбінацій немає, і UI цього не пояснює.
6. **AgentPicker** — плоский список із суфіксом `· global`, перший пункт `none (plain run)`, без груп за роллю і без фільтра за увімкненими паками (`AgentPicker.tsx:54,91-96`).
7. **П'ять шляхів `INSERT INTO tasks`**, один без валідації у writer (`routines_taskcreator.go:48`); `verify-fix` origin пишеться повз `ValidOrigin` (`verify/service.go:775` vs `taskcap.go:60-64`).
8. **Фільтр один — label.** Немає «чекають мене / біжать / stale».

## Architecture decisions

| Рішення | Де | Чому |
|---|---|---|
| Групування brief / runConfig / runState робиться **чистими селекторами у фронті**, бекенд додає лише відсутні дані (`source`, `staleAfter`, `dispatchedPrompt`) | `web/src/workspace/boardModel.ts`, `internal/api/tasks_board.go` `boardTaskDTO` | DTO вже має 34 поля і стабільний wire-контракт; переливати їх у вкладені об'єкти на бекенді — ризик без користі. Форма плоска через UI, а не через API. |
| Провенанс — окремі колонки `origin_turn_uuid`, `origin_quote` (≤400 символів), `origin_files` (JSON); `prompt` перестає носити цитату як прозу | `internal/taskcap`, `internal/ingest/capture.go`, нова міграція (наступний вільний номер після `0063`) | Це і є відповідь на «що за задача». Backfill **переносить, а не копіює**: витягує цитату з існуючого `prompt` за маркером `That session opened with:` **і вирізає її з `prompt`**. Інакше нове збирання `dispatched_prompt` (title + prompt + цитата) вставить її двічі — старий `prompt` уже її містить. |
| Один конструктор `store.InsertBoardTask(Input)` з валідацією title/prompt/origin; `wsingest` — явно записаний виняток (`source='workspace'`) | `internal/store`, 4 call sites | П'ять інсертів = п'ять способів створити зламану картку. Тест-сканер `INSERT INTO tasks` фіксує список дозволених місць і падає на новому. |
| `staleAfter` рахує демон з того самого предикату, що й sweeper; фронт більше не має власного числа днів | `taskcap/sweep.go` → `StaleAfter(task, ttl)`, DTO | Одне джерело правди для «протухло». |
| Один словник станів у UI: `COLUMN_LABELS.todo = 'Queued'`, модалка показує похідний `stateLabel`, а не сирий `status` | `boardModel.ts` | `queued`/`Todo`/`Queued` — три слова про один стан. |
| Модалка = `TaskBrief` (завжди) + `RunConfig` (один рядок, розгортається) + `RunLog` (вкладка, тільки якщо бігла) + `TaskActions` (одна primary по лейну, решта в меню) | `web/src/workspace/task/` | Три аудиторії — три панелі. |
| Ручки не забороняються, а пояснюються: RunConfig показує підсумок «standard · sonnet (з playbook) · без агента» і текст, що саме перекриває що | `RunConfig.tsx` | Комбінації легітимні (agent ортогональний), тож XOR-валідація була б хибною. |
| Нова задача: два поля видимі, решта під `advanced`; при диспетчі промпт збирається з title + prompt + цитата + файли і зберігається як `dispatched_prompt` | `NewTaskModal.tsx`, `dispatch/service.go` | Людина пише «що треба», машина збирає промпт; аудит того, що реально пішло агенту. |
| AgentPicker: перший пункт «Без агента — лише стейджі playbook», групи за роллю, тільки агенти з увімкнених паків проєкту, бейдж project override | `AgentPicker.tsx`, `internal/api/agent_hub.go` (читач), **джерело правди — у плагіні** | `Auto` було б неправдою — диспетчер агента не обирає. **Мапа ролей НЕ живе в демоні**: `agent_hub.go` із захардкодженою мапою розійдеться з ростером при першій же зміні складу агентів (core 3.0 щойно змінив його з 42 на 13, і будь-яка мапа в демоні вже була б застарілою). Роль оголошує сам плагін — `plugins/<pack>/agents/roles.json` або секція в `plugin.json` `metadata` — а `agent_hub.go` читає її через наявний реєстр конфігу поряд з рештою даних пака. Тоді пак, який додає агента, приносить і його роль; демон не знає імен агентів. Агент без оголошеної ролі падає в групу `other`, а не зникає зі списку. |

Поза межами: acceptance criteria як чекбокси на картці задачі (окреме рішення після того, як source/quote покажуть, чи цього бракує); злиття `dispatch` і `phaserun` (див. рішення 6 у плані від 10 серпня).

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|---|---|---|
| 0 | Provenance, staleAfter, один конструктор (backend) | `phase-0-data-model.md` | — |
| 1 | Task card: source line, attention signal, stale | `phase-1-task-card.md` | 0 |
| 2 | Task modal → TaskBrief / RunConfig / RunLog / TaskActions | `phase-2-task-modal.md` | 0 |
| 3 | New task: два поля + dispatched prompt | `phase-3-new-task.md` | 0 |
| 4 | Agent picker | `phase-4-agent-picker.md` | 0 |
| 5 | Board: фільтри needsMe / running / stale, порожні стани | `phase-5-board-shell.md` | 1, 2 |

**Порядок усередині фази 0:** `ValidOrigin("verify-fix")` (розрив 7) — це дефект даних, а не частина міграції. Він іде **першим окремим комітом**, який можна злити самостійно, ще до колонок провенансу; решта фази будується поверх нього.

Critical path: 0 → 2 → 5. Фази 1, 2, 3 паралельні після 0 (три worktree).

Зовнішня передумова фази 4 (не фаза цього плану, тому не в колонці Depends on): крок «agent consolidation» плану `agent-system-audit-remediation` — скорочення core до ≤14 агентів. Без нього робота над picker подвоюється.


**State (2026-09-06):** phases 0, 1, 2, 3, 5 merged (PRs #292, #299, #301, #300, #302). Only phase 4 (agent picker) remains, gated on the agent-consolidation precondition (core ≤ 14 agents). Follow-ups recorded in the phase 3 and 5 reports: `{task_title}` playbook var, verify-fix provenance inheritance, dependency-blocked cards matching needsMe via dispatch-error, live check of pendingApprovalCount against a parked agent.

## Risks

| Ризик | Ймовірність | Вплив | Мітигація |
|---|---|---|---|
| Номер міграції зайнятий іншою гілкою | середня | низький | Виконавець перевіряє `ls internal/store/migrations \| tail -1` перед комітом; зараз останній — `0063_recommendation_resolved.sql` (0030 пропущений — не перевикористовувати). |
| Backfill цитат з `prompt` зачепить ручні задачі | низька | середній | Backfill тільки для `origin IN ('session','llm')` і тільки за точним маркером; тест на фікстурі з ручним prompt. |
| Спільний checkout `/Volumes/Work/swarmery`, паралельні сесії (зокрема фаза 3 audit-remediation переписує `plugins/core/agents`) | висока | середній | Кожна фаза — окремий worktree і гілка; `git add` лише явних шляхів під `tools/swarmery/`. |
| Розбиття `TaskModal` зламає review loop (Land/Re-run/Discard) | середня | високий | Review-дії переносяться в `TaskActions` без зміни API-викликів; тести на всі чотири дії до і після. |
| `make test` зависає на `planrun TestHealStale` | відома | низький | Цільові пакети `go test ./internal/{store,taskcap,api,dispatch}/...` + `go vet ./...`. |

## Definition of Done

- [ ] `GET /api/board/tasks` віддає `source {sessionId, turnUuid, quote, files}`, `staleAfter`, `dispatchedPrompt`; `AMNESTY_AGE_DAYS` у фронті видалено.
- [ ] Один конструктор для board-інсертів; тест-сканер `INSERT INTO tasks` зелений зі списком винятків.
- [ ] `verify-fix` — у `ValidOrigin`; жодного інсерту з порожнім title/prompt не існує (тест на кожен call site).
- [ ] Картка показує рядок джерела з цитатою і лінком на хід сесії; stale-картка пригашена з датою.
- [ ] Модалка: `TaskModal.tsx` ≤ 150 рядків; жодного сирого `task.status`; для задачі, що не бігла, немає вкладки RunLog і рядків `—`.
- [ ] Одна primary-дія по лейну в модалці; review-дії працюють як раніше (тести).
- [ ] Нова задача: два поля видимі; `dispatchedPrompt` видно в RunLog після диспетчу.
- [ ] AgentPicker згрупований, фільтрує за увімкненими паками, без суфікса `· global`.
- [ ] Фільтри `?f=needsMe|running|stale` працюють; порожні лейни мають підпис.
- [ ] `go vet ./...` + цільові тести зелені, coverage ≥ 70%; `cd web && npm run build` зелений.


## Ревʼю плану (2026-09-02)

Сім зауважень від операторського ревʼю, усі внесені в документи вище:

| # | Зауваження | Куди внесено |
|---|---|---|
| 1 | Backfill цитати міг **подвоїти** її: рішення 2 виносить цитату в колонку, але якщо не вирізати її зі старого `prompt`, нове збирання `dispatched_prompt` (title + prompt + цитата) вставить її двічі | Рішення 2 у README + два критерії у фазі 0 (перенесення на міграції та `Count == 1` з боку `dispatch`) |
| 2 | `staleAfter` буде `null` для більшості карток (sweeper чіпає лише non-manual у `triage`) — фронт мусить читати це як «не протухає», а не «протухла з 1970» | Критерій `isStale(task)` у фазі 1, 4 випадки |
| 3 | `needsMe` був обіцяний, але не визначений | Новий розділ «Предикат `needsMe`» у фазі 5 з чотирма диз'юнктами і SQL для `pendingApprovalCount` |
| 4 | Мапа ролей агентів у демоні = дрейф: core 3.0 щойно змінив ростер 42 → 13, і будь-яка захардкоджена мапа вже застаріла б | Рішення 9 переписане: джерело правди в плагіні, демон лише читає |
| 5 | «Модалка без скролу» не перевіряється без вьюпорта | Фаза 2: 1440×900, «виміряти, не оцінювати на око» |
| 6 | Ризику «розбиття модалки ламає існуючі тести/e2e» не було в таблиці | Фаза 2: окремий критерій — оновити тести в тій самій фазі |
| 7 | `verify-fix` повз `ValidOrigin` — це дефект даних, а не частина міграції | Нота після таблиці фаз: перший окремий коміт фази 0, зливається самостійно |

**Зауваження 3 вирішилось краще, ніж передбачало ревʼю.** Воно допускало, що
звʼязку задача↔approval може не бути, і тоді фільтр чесно обмежується
Review + FAIL. Звʼязок є: `permission_requests.session_id` → `sessions(id)`, а
`tasks.session_id` — це сесія запуску (пре-генерується диспетчером,
`0025_dispatch_state.sql`). Тож pending approval у `needsMe` включається
по-справжньому. Пастка, яку варто знати: `origin_session_id` (`0048`) для цього
не годиться — це сесія, з якої картку *захопили*, а не в якій вона *біжить*.

**Зовнішня передумова фази 4 виконана.** «Фаза стає дешевою після скорочення
core» — скорочення відбулось: core 3.0.0 злитий у `main` (PR #272), ростер 13
агентів. Фаза 4 розблокована — з поправкою на рішення 4 вище: роль оголошує
плагін, не демон.