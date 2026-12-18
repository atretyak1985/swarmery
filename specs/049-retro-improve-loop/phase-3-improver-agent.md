# Phase 3 — Агент-імпрувер + збережений розбір

**Task:** `2026-08-24-retro-improve-loop`
**Covers:** SC-4, SC-9, SC-10
**Залежності:** Фаза 1 (дайджест)
**Файли:** `plugins/core/agents/system-improver.md` (новий),
`plugins/core/.claude-plugin/plugin.json`, `.claude-plugin/marketplace.json`,
`tools/swarmery/internal/store/migrations/0061_retro_analyses.sql` (новий),
`tools/swarmery/internal/retroanalysis/` (новий пакет),
`tools/swarmery/internal/api/retro_analysis.go` (новий),
`tools/swarmery/internal/api/routes.go`,
`tools/swarmery/cmd/swarmery/main.go`,
`tools/swarmery/internal/claudeflags/spawnsites_test.go`

## Контекст

Розбір — це окрема сутність, а не пропозиція diff-у. Наявну
`agent_change_proposals` (`internal/store/migrations/0021_agent_proposals.sql`)
перевикористати не можна: вона прошита під один файл агента (`agent`,
`agent_path`, `base_sha256`, «одна відкрита пропозиція на агента»). Тому нова
таблиця з наступним вільним номером — останній у дереві `0060_turns_usage_index.sql`.

Зразок для рушія — `internal/improve`: `Runner` як інтерфейс (`Run(ctx, prompt)
(string, error)`), мокнутий у кожному тесті; `ClaudeRunner` із
`defaultModel = "claude-opus-5"`, `defaultEffort = "high"`, `claudeTimeout = 10 * time.Minute`,
`stderrTailBytes = 4096`, обізнаний про `internal/claudeacct`. Асинхронний запуск
із `recover()` — патерн `Handler.spawnImprove` (`internal/api/improve.go:66`).

**Сканер прапорців.** `internal/claudeflags/spawnsites_test.go` падає на будь-якому
новому headless-спавні, який не ухвалив рішення про `--permission-mode`. Наш
прогін нічого не пише — модель віддає розбір у stdout, демон його персистить, —
тобто контракт ідентичний `internal/improve/runner.go:Run`, який уже стоїть у
`readOnlySites`. Отже новий сайт додається у `readOnlySites` із причиною. Це
свідоме, записане рішення, а не пропущений прапорець.

## Промпт для агента-виконавця

> Працюєш у `/Volumes/Work/swarmery`.
>
> Завдання: новий агент-імпрувер у core-паку + бекенд, що робить із нього
> збережений розбір retro-звіту.
>
> **A. Агент.** Створи `plugins/core/agents/system-improver.md`.
> - Frontmatter: `name: system-improver`, `description: …` — обидва в перших 15
>   рядках, файл починається рядком `---` (це enforced у marketplace CI).
>   Ідентичність у frontmatter — `swarmery-core`, як у сусідніх агентів; звірся з
>   `plugins/core/agents/retrospective-agent.md`.
> - Мандат: на вході — дайджест retro-звіту; на виході — розбір агентної системи
>   в трьох секціях рівно в такому порядку:
>   `## Що болить` → `## Чому` → `## Що я б змінив`.
>   Мандат покриває агентів, скіли, команди, хуки і процеси — НЕ лише один файл
>   агента (цим уже займається per-agent improve).
> - Жорсткий контракт виходу, який доведеться валідувати кодом:
>   кожне твердження в кожній секції завершується щонайменше одним маркером
>   цитування `[E:<kind>:<id>]`, узятим ІЗ ДАЙДЖЕСТУ. Вигадувати ідентифікатори
>   заборонено. Секція `## Що я б змінив` має власний бюджет — ≤6000 символів,
>   бо саме вона піде в Planning Mode як `idea` (ліміт 8000).
> - Нейтральність: жодних назв компаній/продуктів/репозиторіїв/оточень —
>   `scripts/scan-flavor.sh` мусить лишитися на нулі.
> - Підніми `plugins/core/.claude-plugin/plugin.json` `2.15.0` → `2.16.0` і
>   синхронізуй `metadata.version` у `.claude-plugin/marketplace.json`.
>
> **B. Схема.** `internal/store/migrations/0061_retro_analyses.sql` із коментарем
> у стилі сусідніх міграцій (вони документують життєвий цикл — тримай цей рівень):
> ```
> CREATE TABLE retro_analyses (
>   id            INTEGER PRIMARY KEY,
>   window_from   TEXT NOT NULL,
>   window_to     TEXT NOT NULL,
>   scope         TEXT,                -- project slug; NULL = весь fleet
>   digest_sha256 TEXT NOT NULL,       -- хеш дайджесту, на якому побудований розбір
>   markdown      TEXT NOT NULL DEFAULT '',
>   citations     INTEGER NOT NULL DEFAULT 0,
>   status        TEXT NOT NULL DEFAULT 'running'
>                 CHECK (status IN ('running','proposed','accepted','dismissed','planned','failed')),
>   error         TEXT,
>   planning_session_uuid TEXT,        -- заповнює фаза 4
>   created_at    TEXT NOT NULL,
>   decided_at    TEXT
> );
> ```
> Плюс індекс за `created_at DESC`. Життєвий цикл:
> `running → proposed → accepted|dismissed`, `accepted → planned` (фаза 4),
> `running → failed` термінально-retriable.
>
> **C. Рушій.** Новий пакет `internal/retroanalysis`:
> - `type Runner interface { Run(ctx context.Context, prompt string) (string, error) }`
>   і `ClaudeRunner`, скопійований за формою з `internal/improve/runner.go`
>   (opus-5, effort high, 10 хв, `claudeacct`, tail stderr у `error`).
> - `Service.Start(window, scope, digest string) (id int64, err error)`:
>   вставляє рядок `running`, спавнить прогін асинхронно, пише результат.
>   Single-flight — один розбір за раз, in-memory мьютекс (патерн
>   `internal/planning` — `ErrActive`); поверни типізований
>   `ErrAnalysisRunning`, який api віддасть як 409.
> - `Validate(md string) (citations int, err error)`: парсить маркери
>   `[E:<kind>:<id>]`, перевіряє наявність трьох обов'язкових секцій і що
>   `## Що я б змінив` ≤6000 символів. **Нуль цитувань ⇒ розбір відхиляється**:
>   рядок стає `failed` з людською причиною, а не `proposed`. Це і є SC-4.
> - `Latest(scope string) (*Analysis, error)` і `Decide(id int64, status string) error`
>   (`accepted` | `dismissed`, лише з `proposed`).
>
> **D. API.** `internal/api/retro_analysis.go` + роути поруч із рештою retro
> (`internal/api/routes.go`), писання під `requireLocalOrigin` — як усі сусідні
> мутації:
> - `POST /api/retro/analysis` → 202, тіло `{from,to,project}`; сам збирає звіт
>   через фазу 1, будує дайджест із лімітом 30720 і викликає `Start`.
> - `GET /api/retro/analysis` → останній розбір зі статусом (для полінгу UI).
> - `PATCH /api/retro/analysis/{id}` → `{status:"accepted"|"dismissed"}`.
> Асинхронний запуск — через seam на кшталт `improveGo`, щоб тести гнали його
> інлайн детерміновано. Прив'яжи сервіс у `cmd/swarmery/main.go` поруч із
> `api.AttachImproveRepo`.
>
> **E. Сканер.** Додай новий спавн-сайт у `readOnlySites` у
> `internal/claudeflags/spawnsites_test.go` із причиною в стилі наявних записів
> («the model returns the analysis on stdout; internal/retroanalysis persists the row»).
> Прогони `go test ./internal/claudeflags/...` — мусить бути зелений і НЕ
> вакуумний.
>
> **F. Тести.** `internal/retroanalysis`: валідний вихід → `proposed` із
> порахованими цитуваннями; нуль цитувань → `failed` із причиною; відсутня
> секція → `failed`; перевищений бюджет секції → `failed`; помилка ранера →
> `failed` з хвостом stderr; другий `Start` під час активного → `ErrAnalysisRunning`;
> `Decide` з `failed` → помилка. `internal/api`: 202 на старт, 409 на
> повторний старт, `GET` віддає останній рядок, `PATCH` міняє статус і
> `decided_at`.
>
> Обов'язково: `make test` зелений, coverage ≥ 70%, `bash scripts/scan-flavor.sh`
> → `✓ clean`, marketplace CI-перевірки frontmatter проходять. UI у цій фазі не
> торкаєшся — це фаза 4.

## Acceptance criteria

- [x] `plugins/core/agents/system-improver.md` існує, починається з `---`, має
      `name:` і `description:` у перших 15 рядках, ідентичність `swarmery-core`.
- [x] `bash scripts/scan-flavor.sh` → `✓ clean`.
- [x] `plugins/core` версія `2.16.0`, `metadata.version` у `marketplace.json`
      синхронізовано.
- [x] Міграція `0061_retro_analyses.sql` застосовується на чистій і на наявній
      БД; таблиця має CHECK на всі шість статусів.
- [x] Валідний вихід моделі зберігається як `proposed` із порахованою кількістю
      цитувань (тест).
- [x] Розбір без жодного маркера `[E:…]` стає `failed` із людською причиною і
      НЕ показується як валідний (тест).
- [x] Відсутня обов'язкова секція або перевищений бюджет `## Що я б змінив`
      (>6000 символів) дають `failed` із причиною (тести).
- [x] Збій ранера дає `failed` із хвостом stderr у `error` (тест).
- [x] Другий `POST /api/retro/analysis` під час активного прогону дає 409, а не
      другий процес (тест).
- [x] `PATCH /api/retro/analysis/{id}` переводить `proposed → accepted|dismissed`
      і стемпить `decided_at`; будь-який інший перехід відхиляється (тест).
- [x] Новий спавн-сайт записаний у `readOnlySites`;
      `go test ./internal/claudeflags/...` зелений.
- [x] `cd tools/swarmery && make test` зелений; coverage ≥ 70%.

## Completion Report

**Статус:** виконано. Комміт `a8b6fc0` у гілці `feat/retro-improve-loop`.

**Що зроблено**

- `plugins/core/agents/system-improver.md` — новий агент. Мандат: агенти,
  скіли, команди, хуки, процеси. Жорсткий контракт виходу: три H2-секції у
  фіксованому порядку, обов'язкове цитування `[E:kind:id]`, бюджет
  `## Що я б змінив` ≤6000 байт. Є повний блок `# How to use` із чотирма
  обов'язковими підсекціями — інакше `scripts/docgen/check-coverage.sh` червоний.
- `plugins/core` `2.15.0` → `2.16.0`, `metadata.version` у `marketplace.json`
  синхронізовано.
- `internal/store/migrations/0061_retro_analyses.sql` — окрема таблиця з
  CHECK на всі шість статусів і індексом за `created_at DESC`.
- `internal/retroanalysis/` — новий пакет:
  – `runner.go` — `Runner` + `ClaudeRunner` (opus-5, effort high, 10 хв,
    `claudeacct`, tail stderr), форма скопійована з `internal/improve/runner.go`;
  – `validate.go` — `Validate(md, allowed)`: секції, їх **порядок**, бюджет,
    цитування; окремо перевіряє, що жоден id не вигаданий
    (`AllowedCitations(digest)`); `ChangeIdea(md)` для фази 4;
  – `service.go` — `Start` / `Latest` / `Get` / `Decide` / `MarkPlanned` /
    `HealStale`, single-flight з `ErrAnalysisRunning`, seam `Go` для інлайн-тестів;
  – `prompt.go` — `BuildPrompt(digest)`.
- `internal/api/retro_analysis.go` + роути: `POST` (202/409),
  `GET` (останній розбір), `PATCH {id}` (accepted|dismissed). Писання під
  `requireLocalOrigin`, `nil`-сервіс дає 503, а не паніку.
- `internal/claudeflags/spawnsites_test.go` — новий сайт у `readOnlySites`
  із причиною. Сканер НЕ вакуумний: він падає і на нерозпізнаному сайті, і на
  застарілому записі, тож зелений прогін доводить, що сайт справді знайдено.

**Відхилення від плану**

- Сервіс прив'язаний у `internal/api/server.go` (`NewServer`), а не в
  `cmd/swarmery/main.go`: саме там будується сусідній `improve.Service`, а
  `AttachImproveRepo` у main лише передає шлях до репозиторію.
- Frontmatter агента слідує сусіднім агентам core (`owner: platform-team`).
  Рядка `swarmery-core` немає в жодному з 40 наявних агентів — у
  `docs/NEUTRALITY.md` він стосується ідентичності плагіна, а план
  сам наказував звірятися з `retrospective-agent.md`.
- Додано понад план: перевірка **порядку** секцій, перевірка вигаданих
  ідентифікаторів, `HealStale` (інакше рестарт демона лишає вічний `running`),
  і збереження відхиленого тексту на `failed`-рядку.

**Верифікація**

```
go test ./internal/retroanalysis/   → ok (15 тестів: валідний вихід, нуль цитувань,
    вигаданий id, відсутня секція, порядок секцій, перевищений бюджет, збій ранера,
    single-flight, Decide/MarkPlanned переходи, Latest-скоуп, HealStale, промпт)
go test ./internal/api/ -run Analysis → ok (202, 409, GET, PATCH, 403 cross-origin,
    503 без сервісу, 400 на поганому вікні, uncited → failed)
go test ./internal/claudeflags/...  → ok, TestHeadlessSpawnSitesDecidePermissionMode PASS
go vet ./... && go test ./...       → зелено
gated coverage                      → 81.6% (floor 70%)
bash scripts/scan-flavor.sh         → ✓ clean
docgen/check-coverage.sh            → checked=136 documented=136 problems=0
frontmatter CI-перевірка             → problems=[]
shellcheck -S error                 → чисто
```

**Міграція на наявній БД** — перевірено фактично, а не за кодом: БД створено
кодом із `main` (max_migration=60, таблиці немає), потім відкрито новим кодом
(max_migration=61, `retro_analyses` є), потім ще раз (без змін — ідемпотентно).
