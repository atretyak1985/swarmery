# Retro → розбір → план: замкнути цикл самовдосконалення

**Started:** 2026-08-24 · **Status:** archived

**Task id:** `2026-08-24-retro-improve-loop`
**Repo:** `/Volumes/Work/swarmery` (модуль `tools/swarmery` + пак `plugins/core`)
**Spec:** [`spec.md`](spec.md)
**Розмір:** M (≈1–1.5 тижня, 4 фази)

## Objective

Дати сторінці `/retro` те, чого їй бракує: здатність розповісти про себе і
наступний крок, який реально змінює систему. Оператор натискає одну кнопку,
отримує розбір усього звіту з цитуванням доказів, ухвалює його — і з ухваленого
розбору народжується багатофазний план у приватному воркспейсі, який видно на
`/plans` і виконує наявний plan-run.

Мандат розбору свідомо ширший за наявний per-agent Improve: агенти, скіли,
команди, хуки і процеси, а не рівно один `plugins/<pack>/agents/<name>.md`.

## Архітектурні рішення

### Друга стадія — наявний Planning Mode, без нового рушія

`internal/planning/service.go:169` — `Start(projectID int64, idea string)` вже
робить усе, що потрібно: спавнить headless `claude -p --session-id <uuid>` у
директорії проєкту, веде інтервʼю через `answer` / `refine` / `proceed`
(`internal/planning/state.go`), пише план у приватний воркспейс, має alive-детекцію,
`planning_sessions` як durable стан, staging ревізій (`stage.go` + `internal/planrev`).
`wsingest` підхоплює план на `/plans`, `internal/planrun` його виконує.

Наслідок: нових таблиць під плани не з'являється, нового промпту планувальника
не пишемо. Наша робота — довести розбір до `Start` як `idea`.

### Жорсткі обмеження, які диктують форму дайджесту

- `internal/api/planning.go:223` — `maxPlanningIdeaLen = 8000`. Все, що йде як
  `idea`, має влазити у 8000 символів. Сирий звіт туди не влазить.
- `internal/improve/bundle.go` — прецедент: `bundleCap = 30 * 1024` для промпту
  агента, `excerptCap = 1536` на витяг із транскрипту. Дайджест для **промпту**
  імпрувера може бути до 30 КБ; дайджест-`idea` для **планувальника** — до 8000.
  Це два різні артефакти, і плутати їх не можна.
- `internal/planning/service.go` — single-flight на проєкт (`ErrActive`). Дія з
  `/retro` конкурує зі звичайним плануванням того ж проєкту; UI мусить це чесно
  показувати (SC-7).

### Де живуть дані звіту

- `internal/api/retro.go` — `retroAgents` (скоркарти, `retroAgentWindow`,
  `agentOutcomeRates`, `delegationRates`, `latestEvals`), `retroFriction`,
  `retroLessons`, `retroTasks`, `retroRecommendations`.
- `internal/advisor/rules.go` — детермінований рушій правил R1..R9,
  `target_kind ∈ {tool, agent, error_group, process, config, project, session}`
  (`internal/store/migrations/0019_recommendations.sql` + `0038_...`). Кожна
  рекомендація вже має `detail` (людський rationale з числами) і `evidence`
  (JSON з вікном, лічильниками, `session_ids`, `source_rows`) — це готовий
  матеріал для цитувань, вигадувати нічого не треба.

SQL-хелпери звіту — методи на `api.Handler`, тому **композиція звіту лишається в
`internal/api`** (новий файл `retro_report.go`), а **чисте форматування
дайджесту виноситься в окремий пакет** `internal/retrodigest`, який приймає
структури й не знає про БД. Це тримає нову логіку під юніт-тестами і не ламає
gated coverage floor 70% (виключені лише `cmd/swarmery`, `web`, `internal/docsfs`).

### Третя стадія — новий агент + новий durable стан для розбору

Розбір — окрема сутність, не пропозиція diff-у. Таблиця
`agent_change_proposals` (`0021_agent_proposals.sql`) прошита під один файл
агента (`agent_path`, `base_sha256`, «одна відкрита пропозиція на агента»), тому
перевикористанню не підлягає. Нова міграція `0061_retro_analyses.sql`
(наступний вільний номер — останній у дереві `0060_turns_usage_index.sql`).

Агент: `plugins/core/agents/system-improver.md`. Обмеження паку — CI вимагає
`name:` і `description:` у frontmatter у перших 15 рядках, `scripts/scan-flavor.sh`
має лишитися на нулі, ідентичність у frontmatter — `swarmery-core`, версія
`plugins/core/.claude-plugin/plugin.json` піднімається з `2.15.0` на `2.16.0`
(і `metadata.version` у `.claude-plugin/marketplace.json` слідом за core).

### Спавн-сайт і сканер прапорців

`internal/claudeflags/spawnsites_test.go` — сканер, який падає на будь-якому
новому headless-спавні без явного рішення про `--permission-mode`. Прогін
імпрувера **нічого не пише**: модель віддає розбір у stdout, демон його
персистить — тобто це рівно той самий контракт, що
`internal/improve/runner.go:Run`. Отже новий сайт додається у `readOnlySites` з
причиною, а не отримує прапорець. Рішення мусить бути записане явно — інакше
сканер червоний, і це правильно.

## Послідовність фаз

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Експорт звіту + детермінований дайджест | [`phase-1-report-digest.md`](phase-1-report-digest.md) | — |
| 2 | Пояснювальний шар на `/retro` | [`phase-2-explainers.md`](phase-2-explainers.md) | — |
| 3 | Агент-імпрувер + збережений розбір | [`phase-3-improver-agent.md`](phase-3-improver-agent.md) | 1 |
| 4 | Дія рівня сторінки + передача в Planning Mode | [`phase-4-page-action-handoff.md`](phase-4-page-action-handoff.md) | 3 |

**Критичний шлях:** 1 → 3 → 4. Фаза 2 незалежна (тільки UI, жодного бекенду) і
може йти паралельно будь-де; вона одна вже закриває головну скаргу «бачу якийсь
звіт і все», тому її не варто відкладати на кінець.

## Ризики

- **Розбір без доказів.** Модель легко з'їде на загальні поради («покращити
  промпт агента»). Мітигація: `evidence` кожної рекомендації вже містить
  `session_ids`/`source_rows`; промпт вимагає маркер цитування на кожне
  твердження, а валідація відхиляє розбір із нулем цитувань як `failed` із
  причиною (SC-4).
- **8000 символів — вузьке горло.** Ухвалений розбір може не влізти в `idea`.
  Мітигація: агент отримує явний бюджет на секцію «що я б змінив», і саме ця
  секція (а не весь розбір) стає `idea`; перевірка довжини — на боці демона до
  виклику `Start`, з людською помилкою замість 413.
- **Конфлікт із активним плануванням.** `ErrActive` — нормальний стан, а не
  збій. Мітигація: SC-7, окремий стан UI з посиланням на активну сесію.
- **Цільовий проєкт неочевидний.** `/retro` — fleet-wide зі скоупом
  (`useScope`), а `Start` вимагає `projectID`. Причому покращення торкаються
  репозиторію агентної системи, а не того проєкту, чиї сесії дали докази.
  Мітигація: цільовий проєкт вибирається явно в діалозі запуску, попередньо
  заповнений із поточного скоупу; порожній скоуп ⇒ вибір обов'язковий.
- **Розповзання вартості.** Ще один headless-прогін на кожне натискання.
  Мітигація: `defaultModel = claude-opus-5`, `defaultEffort = high`,
  10-хвилинний таймаут — рівно як в `internal/improve/runner.go`; single-flight
  на один розбір за раз.
- **Coverage floor 70%.** Новий Go-код у `internal/api` історично найважче
  покривати. Мітигація: чисте форматування — в `internal/retrodigest`, рішення
  про статус — у тестовному сервісі з фейковим `Runner` (патерн
  `internal/improve/runner_test.go`).

## Definition of Done

- Усі десять SC зі `spec.md` відмічені, кожен — конкретною перевіркою.
- `cd tools/swarmery && make test` зелений (`go vet ./... && go test ./...`),
  gated coverage ≥ 70%.
- `cd tools/swarmery/web && npm run build` зелений (включно з `tsc --noEmit`).
- `bash scripts/scan-flavor.sh` → `✓ clean`.
- `find plugins scripts -name '*.sh' -print0 | xargs -0 shellcheck -S error` чисто.
- `plugins/core` semver піднято, `marketplace.json metadata.version` синхронізовано.
- `internal/claudeflags` сканер зелений, новий спавн-сайт має записану причину.
- Ручна перевірка end-to-end на живому демоні: `/retro` → Improve → розбір →
  ухвалення → планувальна сесія → план видно на `/plans`.
- Все закомічено конвенційними комітами, запушено, PR змерджено в `main`.
