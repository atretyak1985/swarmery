# Аудит Fusion vs Swarmery: агентна система, токени, делегування, верифікація, надійність

**Started:** 2026-07-28 · **Status:** archived

**Task-id:** `2026-07-28-fusion-vs-swarmery-agent-audit`
**Тип:** аудит + вимірювальний інструмент (без фаз реалізації покращень)
**Цільовий репозиторій змін:** `/Volumes/Work/swarmery` (тільки Phase 1)
**Репозиторій для читання:** `/Volumes/Work/Fusion` (read-only)

---

## Objective

Відповісти на чотири питання оператора доказово, а не риторично:

1. Чим Fusion кращий за Swarmery як агентна система.
2. Як працюють агенти в обох: як викликають сабагентів, скільки, як делегують, як верифікують.
3. Чи оптимізуються токени і де саме вони згоряють.
4. Яка платформа економніша — з явним зазначенням меж достовірності.

Результат — аналітичний звіт плюс постійна підкоманда `swarmery economics`, яка робить усі виміри відтворюваними однією командою. **Фази реалізації покращень Swarmery у цей план не входять** — вони плануються окремо після того, як звіт і базлайн існуватимуть (рішення оператора, інтерв'ю `phase-materialization`).

---

## Рішення інтерв'ю, зафіксовані як обмеження плану

| Рішення | Значення | Наслідок для плану |
|---|---|---|
| `deliverable-shape` | аудит + пріоритезований беклог | Phase 5 видає ранжований перелік кандидатів, не фази реалізації |
| `evidence-base` | асиметрична база, чесно позначена | Swarmery — виміряний факт; Fusion — архітектурна спроможність за кодом. Змішувати заборонено |
| `gap-axes` | усі п'ять осей глибоко | автономність, токени, делегування, верифікація, надійність |
| `enforcement-layer` | розділити за природою механізму | Phase 5 формулює правило маршрутизації шарів |
| `economy-metrics` | усі п'ять метрик | вартість/задача, кеш, делегування, марна робота, моделі |
| `measurement-artifact` | підкоманда `swarmery economics` | Phase 1 — реальна Go-розробка з тестами |
| `fusion-analysis-depth` | тришарова процедура з ескалацією | доки → FNXC → код; кандидат без підтвердження кодом не приймається |
| `backlog-consumption` | фазові документи у воркспейсі swarmery | застосовується до **наступного** плану, не цього |
| `phase-materialization` | спочатку лише аудит | цей план завершується звітом |

**Незакрите питання (`audit-decomposition`) — прийнято рішення планувальника:** декомпозиція `hybrid-parallel` — дві паралельні гілки (виміри Swarmery / аналіз Fusion) плюс спільна фаза синтезу. Обґрунтування: контекст кожної кодової бази піднімається один раз (на відміну від подільби за п'ятьма осями), критичний шлях коротший за суто послідовний варіант. Якщо оператор віддає перевагу іншій декомпозиції — це переписування README і меж фаз, зміст фаз лишається чинним.

---

## Ключові архітектурні факти, встановлені розвідкою

Ці факти вже перевірені на диску й **не потребують повторного відкриття** — фази спираються на них як на вхід.

### Fusion (`/Volumes/Work/Fusion`)

- Рантайм-оркестратор на TypeScript: `packages/engine/src/executor.ts` (20 606 рядків), `evaluator.ts`, `hold-release.ts`, `executor/requeue-loop.ts`.
- Примусовий бюджет токенів: `packages/engine/src/token-budget-enforcer.ts` (156 рядків) — `resolveTaskTokenBudget` із джерелами `task-override | project-per-size | project | global-per-size | global | none`, soft/hard-пороги, паузa задачі при перевищенні.
- Суміжні механізми економії: `packages/engine/src/context-limit-detector.ts`, `token-cap-detector.ts`, `heartbeat-prompt-trim.ts`, `session-token-usage.ts`; `packages/core/src/memory-compaction.ts`, `token-analytics.ts`, `agent-token-usage.ts`, `ai-summarize.ts`.
- Делегування: ~70 інструментів `fn_*` у `packages/engine/src/agent-tools.ts` (5 738 рядків) — явна маршрутизація замість вибору моделі.
- Надійність: `packages/engine/src/self-healing.ts` (13 022 рядки), `gridlock-detector.ts`, run-audit події, перелічені в `AGENTS.md`.
- Конденсований канал вимог: **8 288 коментарів `FNXC:*`** у `packages/**/*.ts`, згруповані за областями (`FNXC:WorkflowLifecycle` — 129, `FNXC:PlannerOversight` — 185, `FNXC:Lifecycle` — 78, `FNXC:EngineTests` — 262).
- Доки: `AGENTS.md` (43 КБ інваріантів і run-audit подій), `CONCEPTS.md` (46 КБ), `docs/architecture.md`, `docs/workflow-steps.md`, `docs/settings-reference.md`, `docs/agents.md`, `docs/testing.md`.
- **Локальних рантайм-даних немає:** `/Volumes/Work/Fusion/.fusion/tasks` і `.fusion/agents` порожні, БД відсутня. Це першопричина асиметрії доказової бази.

### Swarmery (`/Volumes/Work/swarmery`)

- Промпт-шар: 52 markdown-агенти в `plugins/*/agents/*.md` (39 у `core`), розкладка моделей у frontmatter — 9 `claude-haiku-4-5`, 21 `claude-sonnet-5`, 9 `claude-opus-5`, 2 `claude-sonnet-4-6`. Делегування виконує сама модель через нативний Task tool; лише 15 із 39 core-агентів взагалі згадують делегування.
- 17 хуків життєвого циклу в `plugins/core/hooks/` із реєстрацією в `hooks.json`: `PreToolUse`, `PostToolUse`, `SessionStart`, `SessionEnd`, `SubagentStart`, `SubagentStop`, `PreCompact`, `PostCompact`, `Notification`. Це **єдина точка впливу всередині живої сесії**.
- Go-контрол-плейн `tools/swarmery/` — 38 пакетів у `internal/`, зокрема `dispatch`, `routines`, `phaserun`, `verify`, `trajeval`, `trajjudge`, `advisor`, `improve`, `cost`, `approvals`, `worktree`, `provision`, `playbooks`.
- **`internal/dispatch` — задекларований порт Fusion.** Коментар пакета в `internal/dispatch/config.go`: «task dispatcher (fusion phase 3)», з посиланнями на «Fusion's scheduler safety (DESIGN.md §4.1/§4.4)» і «Fusion's maxConcurrent=2 / maxWorktrees=4». Уже спавнить реальні `claude -p --session-id <uuid>` у worktree `swarm/<task-id>`, має ліміти конкурентності й worktree, file-scope overlap gate, два pause-прапорці, kill-switch `SWARMERY_DISPATCH=0`, honest-exit sentinel.
- CLI-ідіома підкоманд: `cmd/swarmery/main.go` — `switch` за `os.Args[1]`, кожна команда `func cmdX(args []string) error` з `flag.NewFlagSet` + `dbFlag(fs)` + `store.Open(*dbPath)`.
- CI-гейт: `.github/workflows/swarmery-ci.yml` — `go test -coverprofile`, виключення `/(cmd/swarmery|web|internal/docsfs)/`, **поріг покриття 70%**.

### Дані `~/.swarmery/swarmery.db` (216 МБ, зріз 2026-07-28)

- `sessions` — 668 рядків; `turns` містить `tokens_in`, `tokens_out`, `tokens_cache_read`, `tokens_cache_write`, `cost_usd`, `model`, `agent_name`.
- `tasks` — **35 у `running`, 31 `done`, 2 `queued`**: застряглих більше, ніж завершених. Прямий доказ відсутності самозцілення.
- `task_delegations` — 95 рядків, поля `agent`, `phase`, `verdict`, `loops`, `quality`, `mistakes`.
- `trajectory_scores` — 301 рядок (оцінки без блокувальної сили).
- `routines` / `routine_runs` — **0 рядків** при робочому `dispatch`: код написано, цикл не замкнено.
- `agent_change_proposals` — 6 рядків.
- `task_sessions(task_id, session_id, link_source, confidence)` — зв'язок задача↔сесія, `link_source` = `explicit | heuristic`.
- `daily_rollups` — агрегати по днях/проєктах/агентах із `cost_usd`, `tokens_in/out`, `errors`, `wait_minutes`.

---

## Послідовність фаз

| # | Phase | Doc | Depends on |
|---|---|---|---|
| 1 | Підкоманда `swarmery economics` | `phase-1-economics-cli.md` | — |
| 2 | Базлайновий зріз і профіль витрат Swarmery | `phase-2-baseline-measurement.md` | 1 |
| 3 | Тришаровий аналіз Fusion по п'яти осях | `phase-3-fusion-three-tier-analysis.md` | — |
| 4 | Інвентаризація спроможностей Swarmery проти каталогу Fusion | `phase-4-swarmery-capability-inventory.md` | 3 |
| 5 | Синтез, звіт і кандидати в покращення | `phase-5-synthesis-report.md` | 2, 4 |

**Паралельність:** гілка A = фази 1→2 (Go-розробка й виміри), гілка B = фази 3→4 (аналіз коду). Гілки незалежні й запускаються одночасно.

**Критичний шлях:** 3 → 4 → 5. Фаза 3 — найбільша за обсягом читання; вона визначає загальну тривалість.

---

## Крос-фазові ризики

| Ризик | Прояв | Пом'якшення |
|---|---|---|
| Змішування факту й наміру | Твердження «Fusion економніший» без даних Fusion | Обов'язковий маркер `[виміряно]` / `[за кодом]` біля кожного твердження; перевіряється в Definition of Done фази 5 |
| Доки Fusion описують намір, не факт | Перенесення у Swarmery того, що в Fusion не працює | Правило ескалації фази 3: кандидат без підтвердження на рівні коду позначається `непідтверджено` і не потрапляє в ранжований перелік |
| Неповна атрибуція `agent_name` | Вартість сабагентів занижена або приписана основній сесії | Фаза 2 обчислює частку `turns` із `NULL agent_name` і публікує її як межу достовірності метрики делегування |
| Мала вибірка завершених задач (31 `done`) | Вартість за задачу статистично слабка | Фаза 2 публікує довірчий інтервал і розподіл, а не лише середнє; фаза 5 не подає її як точну |
| Гейт покриття Go 70% | Phase 1 валить CI | Тести пишуться разом із кодом; перевірка порогу локально до коміту |
| Робочий демон пише в ту саму БД | Гонка при вимірах | Виміри читають БД у режимі read-only; `swarmery economics` не має жодного `INSERT`/`UPDATE` |
| Дрейф зрізу даних | Числа в звіті не збігаються з повторним запуском | Кожен вивід `economics` штампується датою й обсягом вибірки; звіт цитує штамп |

---

## Definition of Done

- [x] `swarmery economics` зібраний, покритий тестами, виводить усі п'ять метрик; `go test ./...` зелений; gated-покриття ≥ 70%.
- [x] Базлайновий зріз усіх п'яти метрик зафіксовано з датою й обсягом вибірки та відтворюється однією командою.
- [x] Аналіз Fusion пройдено тришарово; кожен кандидат у покращення має посилання `file:line` на код Fusion, а не лише на доки чи FNXC-коментар.
- [x] Для кожної з п'яти осей вказано: що у Swarmery вже перенесено з Fusion, що перенесено але інертне, чого немає.
- [x] Сформульовано правило маршрутизації шарів (хуки/промпти проти Go-демона) з межами застосування.
- [x] Питання «яка платформа економніша» має явну відповідь із числами для Swarmery і явно позначеними межами достовірності для Fusion.
- [x] Звіт завершується ранжованим переліком кандидатів у покращення з оцінкою ефект/зусилля — достатнім входом для окремого плану реалізації.
- [x] Жодна фаза цього плану не реалізує покращення Swarmery поза підкомандою `economics`.
