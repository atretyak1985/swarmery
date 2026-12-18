# Phase 1 — Підкоманда `swarmery economics`

**Repo:** `/Volumes/Work/swarmery`
**Branch:** `feat/economics-cli` (створити worktree, не перемикати основний checkout)
**Depends on:** —
**Estimate:** 1–1.5 дня
**Гілка виконання:** A (паралельно з фазою 3)

---

## Objective

Реалізувати підкоманду `swarmery economics`, яка обчислює п'ять метрик економіки агентної системи з `~/.swarmery/swarmery.db` і виводить їх у детермінованому вигляді. Це вимірювальний інструмент для аудиту — він має пережити аудит і лишитися постійною спроможністю контрол-плейна.

Метрики (усі п'ять обрано оператором в інтерв'ю `economy-metrics`):

1. **Вартість за завершену задачу** — `turns.cost_usd`, зведений через `task_sessions` до `tasks.status='done'`.
2. **Ефективність кешу** — `tokens_cache_read` відносно `tokens_in` у розрізі `agent_name` і `model`.
3. **Вартість делегування** — розподіл витрат за `agent_name`, глибина й повторюваність із `task_delegations`.
4. **Вартість марної роботи** — `task_loops`, `tasks.retry_count`, `tasks.reverted`, задачі, застряглі в `running`.
5. **Розподіл за моделями** — фактична частка витрат за `turns.model`.

---

## Design

### Розташування коду

Новий пакет `tools/swarmery/internal/economics/` поруч із наявним `internal/cost/`. Причина розділення: `cost` відповідає за **ціноутворення одного ходу** (`ModelPrice`, `Recost`), `economics` — за **агрегацію по задачах, агентах і моделях**. Змішування зламало б однописьменну дисципліну `cost.Recost`, який пише в `turns.cost_usd`.

```
tools/swarmery/internal/economics/
  economics.go        // публічний API: Compute(db *sql.DB, opts Options) (*Report, error)
  queries.go          // SQL-запити, кожен як іменована константа
  report.go           // типи Report/Metric та детермінований текстовий рендер
  economics_test.go   // тести на фікстурній БД
  queries_test.go
```

### Публічний API

```go
// Package economics aggregates token spend from the session index into the five
// metrics the Fusion-vs-Swarmery audit is measured on. Read-only by contract:
// no statement in this package writes to the database — the daemon may be
// serving the same WAL while a report runs.
package economics

// Options bounds a report. Zero value = whole history, all projects.
type Options struct {
    Since     string // YYYY-MM-DD inclusive; "" = no lower bound
    Until     string // YYYY-MM-DD inclusive; "" = no upper bound
    ProjectID int64  // 0 = all projects
}

// Report is one snapshot. Sample carries the provenance every audit claim
// must cite: which DB, which window, how many rows backed the numbers.
type Report struct {
    GeneratedAt   string
    DBPath        string
    Sample        Sample
    CostPerTask   CostPerTaskMetric
    CacheEff      CacheEfficiencyMetric
    Delegation    DelegationMetric
    Waste         WasteMetric
    ModelMix      ModelMixMetric
}

type Sample struct {
    Sessions       int
    Turns          int
    TurnsPriced    int   // cost_usd IS NOT NULL
    TurnsUnpriced  int   // unknown model → NULL cost (cost.go honesty rule)
    TurnsNoAgent   int   // agent_name IS NULL — the delegation-attribution limit
    Tasks          int
    TasksDone      int
    Delegations    int
}

func Compute(db *sql.DB, opts Options) (*Report, error)
```

### Правило чесності (успадковане з `internal/cost`)

`internal/cost/cost.go` уже декларує: «an unknown model yields a nil cost (stored as SQL NULL), never 0 — a zero would silently corrupt aggregate sums». `economics` продовжує це правило: **жодна агрегація не підсумовує `NULL` як нуль**. Кожна метрика, на яку впливають непроціновані ходи, повертає поруч `Coverage float64` — частку рядків із ненульовою вартістю. Метрика з покриттям нижче 0.8 рендериться з позначкою `low-coverage`.

### Метрика 1 — вартість за завершену задачу

```sql
-- CostPerTask: cost of every session linked to a done task.
-- link_source is carried through: heuristic links are reported separately so
-- the audit can state how much of the number rests on inference.
SELECT t.id, t.title, ts.link_source,
       SUM(tu.cost_usd)      AS cost_usd,
       SUM(tu.tokens_in)     AS tokens_in,
       SUM(tu.tokens_out)    AS tokens_out,
       COUNT(tu.id)          AS turns
FROM tasks t
JOIN task_sessions ts ON ts.task_id = t.id
JOIN turns tu        ON tu.session_id = ts.session_id
WHERE t.status = 'done'
GROUP BY t.id, ts.link_source;
```

Рендер видає: медіану, середнє, p90, мінімум, максимум, кількість задач у вибірці, і **окремо** те саме лише для `link_source='explicit'`. Причина: 31 завершена задача — мала вибірка, а евристичні зв'язки додають похибку поверх малої вибірки.

### Метрика 2 — ефективність кешу

```sql
-- CacheEfficiency: cache read share of prompt-side tokens, per agent and model.
-- tokens_in excludes cache reads in the Claude usage shape, so the ratio is
-- cache_read / (cache_read + tokens_in) — the share of prompt bytes served
-- from cache rather than re-billed at full input rate.
SELECT COALESCE(agent_name, '(main-session)') AS agent,
       COALESCE(model, '(unknown)')           AS model,
       SUM(tokens_in)            AS tokens_in,
       SUM(tokens_cache_read)    AS cache_read,
       SUM(tokens_cache_write)   AS cache_write,
       SUM(cost_usd)             AS cost_usd,
       COUNT(*)                  AS turns
FROM turns
WHERE role = 'assistant'
GROUP BY agent, model;
```

Рендер сортує за `cost_usd` спадно й показує колонку `cache_hit` = `cache_read / (cache_read + tokens_in)`. Агенти з високою вартістю й низьким `cache_hit` — це і є кандидати на правку промптів; фаза 5 інтерпретує, фаза 1 лише рахує.

### Метрика 3 — вартість делегування

Два незалежні зрізи, бо жоден сам по собі не повний:

- **За `turns.agent_name`** — скільки коштували ходи, атрибутовані сабагентам, проти ходів основної сесії. Межа достовірності — `Sample.TurnsNoAgent`.
- **За `task_delegations`** — ширина (кількість різних `agent` на задачу), глибина (`MAX(seq)`), повторюваність (той самий `agent` двічі й більше на одній задачі), кореляція `loops` і `quality`.

```sql
-- DelegationShape: width, depth and repeat rate per task.
SELECT d.task_id,
       COUNT(*)                        AS delegations,
       COUNT(DISTINCT d.agent)         AS distinct_agents,
       MAX(d.seq)                      AS max_seq,
       SUM(COALESCE(d.loops, 0))       AS loops,
       AVG(NULLIF(d.quality, 0))       AS avg_quality
FROM task_delegations d
GROUP BY d.task_id;
```

### Метрика 4 — вартість марної роботи

Марна робота визначається як сума чотирьох рахунків, кожен виводиться окремо (не згортати в одне число — визначення «марного» спірне, і звіт має показувати складові):

- `tasks.reverted = 1` — вартість усіх пов'язаних сесій.
- `tasks.retry_count > 0` — вартість понад перший прохід.
- `task_loops` — вартість задач, що мали більше одного циклу, у розрізі `loop_n`.
- Задачі в `running`, чия остання сесія завершилася (`sessions.ended_at IS NOT NULL`) або чий процес мертвий (`proc_state`) — застряглі; їхня вартість рахується як витрачена без результату.

```sql
-- Stranded: tasks stuck in running whose linked sessions have all ended.
SELECT t.id, t.title, t.started_at, t.retry_count,
       SUM(tu.cost_usd) AS cost_usd
FROM tasks t
JOIN task_sessions ts ON ts.task_id = t.id
JOIN sessions s       ON s.id = ts.session_id
JOIN turns tu         ON tu.session_id = s.id
WHERE t.status = 'running'
GROUP BY t.id
HAVING SUM(CASE WHEN s.ended_at IS NULL THEN 1 ELSE 0 END) = 0;
```

### Метрика 5 — розподіл за моделями

```sql
SELECT COALESCE(model, '(unknown)') AS model,
       COUNT(*)          AS turns,
       SUM(tokens_in)    AS tokens_in,
       SUM(tokens_out)   AS tokens_out,
       SUM(cost_usd)     AS cost_usd
FROM turns
WHERE role = 'assistant'
GROUP BY model
ORDER BY cost_usd DESC;
```

### CLI

Зареєструвати `case "economics":` у `switch` в `tools/swarmery/cmd/swarmery/main.go` (поруч із `"recost"`), за наявною ідіомою:

```go
// cmdEconomics prints the five token-economy metrics the agent-system audit is
// measured on. Read-only: safe to run against a live daemon's database.
func cmdEconomics(args []string) error {
    fs := flag.NewFlagSet("economics", flag.ExitOnError)
    dbPath := dbFlag(fs)
    since := fs.String("since", "", "lower bound, YYYY-MM-DD inclusive")
    until := fs.String("until", "", "upper bound, YYYY-MM-DD inclusive")
    project := fs.Int64("project", 0, "project id filter (0 = all)")
    asJSON := fs.Bool("json", false, "emit the report as JSON instead of text")
    fs.Parse(args)
    if fs.NArg() != 0 {
        return fmt.Errorf("usage: swarmery economics [--db <path>] [--since <d>] [--until <d>] [--project <id>] [--json]")
    }
    db, err := store.Open(*dbPath)
    if err != nil {
        return err
    }
    defer db.Close()

    rep, err := economics.Compute(db, economics.Options{Since: *since, Until: *until, ProjectID: *project})
    if err != nil {
        return err
    }
    return economics.Render(os.Stdout, rep, *asJSON)
}
```

`--json` обов'язковий: фаза 2 зберігає базлайн саме в JSON, щоб пізніші зрізи порівнювалися машинно, а не оком.

### Детермінізм

`GeneratedAt` — єдине недетерміноване поле. Усе інше має бути стабільним при повторному запуску на незмінній БД: сортування завжди явне (`ORDER BY` із tie-breaker по `id`), мапи ніколи не рендеряться в порядку ітерації. Тест `TestRenderIsDeterministic` двічі рендерить один `Report` і порівнює байти, попередньо занулюючи `GeneratedAt`.

### Тести

Фікстурна БД будується в пам'яті зі схеми міграцій `internal/store` і наповнюється мінімальним набором рядків, що покриває:

- задачу `done` з двома сесіями і `link_source='explicit'`;
- задачу `done` з евристичним зв'язком;
- хід із невідомою моделлю (`cost_usd IS NULL`) — перевірка, що він не рахується як 0 і знижує `Coverage`;
- ходи з `agent_name IS NULL` і з заповненим — перевірка `TurnsNoAgent`;
- задачу `running`, усі сесії якої завершені — перевірка застряглих;
- задачу з `reverted=1` і задачу з `retry_count=2`;
- три різні моделі для `ModelMix`.

---

## Agent prompt (copy-paste)

```
Репозиторій: /Volumes/Work/swarmery
Гілка: feat/economics-cli — створи ізольований worktree, НЕ перемикай основний checkout з main.
  wt switch --create feat/economics-cli
  (фолбек: git worktree add -b feat/economics-cli ../swarmery-worktrees/economics-cli main)

Прочитай спершу:
  - CLAUDE.md (розділ "Commands" і "Hard rules")
  - tools/swarmery/cmd/swarmery/main.go — ідіома реєстрації підкоманд: switch за os.Args[1],
    func cmdX(args []string) error, flag.NewFlagSet, dbFlag(fs), store.Open(*dbPath).
    Читай cmdIngest (рядок ~227) і cmdRecost (~253) як зразок.
  - tools/swarmery/internal/cost/cost.go — правило чесності: невідома модель дає nil cost,
    ніколи 0. Твій пакет успадковує це правило.
  - tools/swarmery/internal/cost/recost.go — як пакет ходить у БД.
  - tools/swarmery/internal/store/ — store.Open, схема міграцій, однописьменна дисципліна.
  - .github/workflows/swarmery-ci.yml — гейт покриття: go test -coverprofile, виключення
    /(cmd/swarmery|web|internal/docsfs)/, поріг 70%.

Задача: реалізувати підкоманду `swarmery economics` — п'ять метрик економіки токенів.

1. Створи пакет tools/swarmery/internal/economics/ з файлами economics.go, queries.go,
   report.go і тестами economics_test.go, queries_test.go.

2. Реалізуй Compute(db *sql.DB, opts Options) (*Report, error). Типи Options/Report/Sample —
   за специфікацією у phase-1-economics-cli.md, розділ "Публічний API". Пакет READ-ONLY:
   жодного INSERT/UPDATE/DELETE. Демон може обслуговувати ту саму БД під час запуску.

3. Реалізуй п'ять метрик рівно за SQL-запитами з розділу "Design" того ж документа:
   CostPerTask (з розділенням explicit/heuristic за task_sessions.link_source),
   CacheEfficiency (cache_read / (cache_read + tokens_in) по agent_name і model),
   Delegation (два зрізи: за turns.agent_name і за task_delegations),
   Waste (reverted, retry_count, task_loops, застряглі running),
   ModelMix (розподіл вартості за turns.model).

4. Кожна метрика, на яку впливають непроціновані ходи, повертає Coverage float64 — частку
   рядків із ненульовою вартістю. Coverage < 0.8 рендериться з позначкою "low-coverage".
   НЕ підсумовуй NULL як нуль ніде.

5. Реалізуй Render(w io.Writer, rep *Report, asJSON bool) error. Текстовий вивід —
   вирівняні таблиці; JSON — повний Report. Вивід детермінований: явний ORDER BY з
   tie-breaker по id, жодного рендеру мап у порядку ітерації.

6. Зареєструй case "economics": у switch у cmd/swarmery/main.go і додай cmdEconomics за
   зразком із документа. Онови текст --help.

7. Напиши тести на фікстурній БД у пам'яті, зібраній зі схеми internal/store. Мінімальне
   покриття випадків — перелік у розділі "Тести" документа (задача done з explicit і з
   heuristic зв'язком; хід із невідомою моделлю; ходи з agent_name NULL і не-NULL;
   задача running з усіма завершеними сесіями; reverted=1; retry_count=2; три моделі).
   Обов'язково TestRenderIsDeterministic: двічі рендерить один Report із зануленим
   GeneratedAt і порівнює байти.

8. Додай FNXC-коментарі за конвенцією проєкту в шапці кожного нового файлу: дата у форматі
   yyyy-MM-dd-hh:mm і формулювання вимоги, чому цей код існує.

Верифікація (усе має бути зелене перед комітом):
  cd tools/swarmery
  go vet ./...
  go test ./internal/economics/... -v
  go test -coverprofile=coverage.out ./...
  grep -vE '/(cmd/swarmery|web|internal/docsfs)/' coverage.out > coverage.gated.out
  go tool cover -func=coverage.gated.out | awk '/^total:/ {print $3}'   # має бути >= 70%
  make build
  ./swarmery economics --db ~/.swarmery/swarmery.db | head -60
  ./swarmery economics --db ~/.swarmery/swarmery.db --json | head -30

Коміт: conventional commits, scope відповідно до CLAUDE.md. Бампи semver плагінів НЕ потрібні —
зміна лише в tools/swarmery, який не є плагіном.

Звіт назад: шлях worktree, назва гілки, вивід gated-покриття у відсотках, і перші 60 рядків
текстового виводу economics на реальній БД.
```

---

## Acceptance criteria

- [x] Пакет `tools/swarmery/internal/economics/` існує й не містить жодного `INSERT`/`UPDATE`/`DELETE`.
- [x] `swarmery economics --help` показує прапорці `--db`, `--since`, `--until`, `--project`, `--json`.
- [x] `swarmery economics --db ~/.swarmery/swarmery.db` виводить усі п'ять метрик і блок `Sample` із `Sessions`, `Turns`, `TurnsPriced`, `TurnsUnpriced`, `TurnsNoAgent`, `Tasks`, `TasksDone`, `Delegations`.
- [x] `--json` видає той самий звіт машинночитно й парситься `jq -e .` без помилки.
- [x] Метрика вартості за задачу окремо показує зріз лише за `link_source='explicit'`.
- [x] Метрика кешу виводить колонку `cache_hit` у розрізі `agent_name` × `model`, відсортовану за вартістю спадно.
- [x] Метрика марної роботи виводить чотири складові окремо, без згортання в одне число.
- [x] Жодна агрегація не рахує `NULL` як `0`; метрики з `Coverage < 0.8` позначені `low-coverage`.
- [x] `TestRenderIsDeterministic` проходить: два рендери одного `Report` побайтно однакові.
- [x] `go vet ./...` і `go test ./...` зелені; gated-покриття ≥ 70%.
- [x] `make build` успішний, бінарник запускається на реальній `~/.swarmery/swarmery.db`.
- [x] Кожен новий файл має FNXC-коментар із датою у форматі `yyyy-MM-dd-hh:mm`.

**Верифіковано 2026-07-30** на `/Volumes/Work/swarmery`, `dev@97037fb`. 12/12 PASS.
Gated-покриття **80.0 %** (поріг 70 %); пакет `economics` 84.3 % → **85.8 %** після перенесення
двох salvage-тестів (`ff6496e`). Звіт: `reports/phase-1-report.md`.

---

## Completion Report

**Статус:** DONE — 12/12 критеріїв. Повний звіт: `reports/phase-1-report.md`.

**Що зроблено.** Підкоманда `swarmery economics` — пакет `tools/swarmery/internal/economics/`
(`economics.go`, `queries.go`, `report.go`, `economics_test.go`) плюс повна обв'язка в
`cmd/swarmery/main.go` (package-doc, `case "economics":`, `cmdEconomics`, usage-текст). Виводить
усі п'ять метрик — вартість за задачу, ефективність кешу, делегування, марна робота, розподіл за
моделями — плюс блок `SAMPLE` із восьми полів провенансу. Пакет read-only за контрактом, і це
вимушено тестом `TestPackageIssuesNoWrites`, який сканує джерела регуляркою на `INSERT`/`UPDATE`/
`DELETE`.

**Верифікація — реальні числа.** `make build` PASS (бінарник 199 915 202 B); `go vet ./...`
порожній; `go test ./...` exit 0; тести пакета 12/12; **gated-покриття 80.0 % проти порога
70.0 %** за формулою CI; прогін проти живої БД (261 МБ) дав усі п'ять метрик; `--json` парситься
`jq -e .` (46 159 B, 9 ключів верхнього рівня). Підтверджено незалежно на CI: `swarmery-ci / build`
→ `gated coverage (excl. entrypoint & embed): 80.0%`.

**Що з фази вийшло понад план.** Фаза 1 фактично виконувалась двічі: перший прогін загинув разом
із worktree (див. `logs/run-ledger.md`), і 1388 рядків незакоміченого коду було втрачено. Уцілілий
у мертвій теці пізніший перепис тестів (стамп `23:05` проти `22:26`) було салважнуто в
`salvage/economics_test.orphaned-2026-07-29-2305.go` і **звірено рядок за рядком**: шість із восьми
його тестів виявились перейменуваннями наявних випадків і свідомо не перенесені; два були
справжніми прогалинами й залендчені окремим комітом `ff6496e`
(`TestOptionsWindowNarrowsTheSample`, `TestOptionsRejectMalformedDates`) — вони покривають
`validate()` і прив'язку scope-аргументів, до яких не торкався жоден інший тест. Це рівно та форма
дефекту, що й `a040df7`: запит, зібраний неправильно, який тихо повертає правдоподібні числа.

**Свідоме відхилення від дизайну.** `queries_test.go` не створено: розділ «Розташування коду»
фазового доку його перелічував, але жоден критерій його не вимагає, а запити покриті через
`economics_test.go` (`loadCostPerTask` 96.0 %, `loadDelegation` 87.1 %, `loadModelMix` 85.2 %).
