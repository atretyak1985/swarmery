# Phase 2 — Парсинг оголошеного `Repo` у wsingest + колонка `epic_phases.repo`

**Repo:** `/Volumes/Work/swarmery`
**Branch:** `feat/multirepo-run-root`
**Depends on:** —
**Estimate:** 0.5 дня

---

## Objective

Зробити оголошений у плані репозиторій індексованим фактом. Документ лишається істиною
(`plan/README.md` → колонка `Repo`, phase-док → заголовок `| **Repo** | … |`), а БД отримує
сирий текст комірки в новій колонці `epic_phases.repo`. Резолв у абсолютний шлях тут **не**
робиться — це робота фази 3 у момент прогону, бо вона залежить від файлової системи.

---

## Передумова

Перевір перед роботою; якщо не збігається — зупинись і повідом:

```bash
cd /Volumes/Work/swarmery && git rev-parse --abbrev-ref HEAD          # feat/multirepo-run-root
ls tools/swarmery/internal/store/migrations/ | tail -2                # остання = 0045_task_progress_high_water.sql
grep -n "func phaseTableCols" tools/swarmery/internal/wsingest/epics.go   # ~145
grep -n "INSERT INTO epic_phases" tools/swarmery/internal/wsingest/epics.go  # ~507
sqlite3 ~/.swarmery/swarmery.db ".schema epic_phases" | grep -c repo   # 0 — колонки ще немає
```

---

## Design

### 1. Міграція `0046_epic_phase_repo.sql`

```sql
-- 0046: record the repository a phase declares it works in.
--
-- projects.path is the project ROOT, which for a multi-repo project is an umbrella
-- directory with no .git of its own — handing it to git is what made every plan run
-- in such a project fail admission (2026-07-30, task 48 / project ProjectA). The plan
-- format already names the repo per phase: the README sequencing table's `Repo`
-- column and each phase doc's `| **Repo** | … |` header row.
--
-- The RAW cell text is stored, not a resolved path: the doc is the source of truth,
-- and turning "`sk-next` (`/abs/sk-next`)" into a run root depends on the filesystem
-- and on project.json, which is a decision the run surface makes at Start time
-- (internal/repopath). Storing a resolved path here would freeze one machine's
-- layout into the index.
--
-- No backfill: NULL means "this phase declares nothing", which is exactly what every
-- existing row does, and resolution falls back to project.json / projects.path.
ALTER TABLE epic_phases ADD COLUMN repo TEXT;
```

### 2. Парсер таблиці — `epics.go`

- `epicPhase` (`:46-57`) → додати поле `repo string // raw declared Repo cell; "" when absent`.
- `phaseTableCols` (`:145-166`) → повертати ще й `repoCol`; у `switch` додати
  `case h == "repo" || h == "repos" || h == "repository": repoCol = i`.
  **Колонка залишається необов'язковою:** умова `ok` (`:164`) не змінюється — план без `Repo`
  індексується як зараз.
- `parsePlanTable` (`:189-241`) → якщо `cols.repo >= 0 && cols.repo < len(cells)`, покласти
  `strings.TrimSpace(cells[cols.repo])` у `phase.repo`.

### 3. Парсер phase-доку — `epics.go`

Новий чистий хелпер поруч із `parseDocStatus`:

```go
// docRepoRe matches the phase doc header row `| **Repo** | <cell> |`.
var docRepoRe = regexp.MustCompile(`(?im)^\|\s*\*\*Repos?\*\*\s*\|\s*(.+?)\s*\|\s*$`)

// parseDocRepo extracts the phase doc's own declared repo cell from its header
// block (first docStatusHeaderLines lines, stopping at the first `##` section, the
// same bound parseDocStatus uses so an embedded template further down cannot
// masquerade as the phase's own header). "" when absent. Pure; unit-tested.
func parseDocRepo(text string) string
```

Підтримати також бездротову форму `**Repo:** \`/abs/path\`` (так написані доки плану
`close-the-run-loops`): другий регекс `(?im)^\s*\*\*Repos?:\*\*\s*(.+?)\s*$` у тому ж вікні,
перевіряється після табличного.

У `parsePlan` (`:304-340`), там де вже читається тіло дока (`body, err := os.ReadFile(abs)`),
після `parseDocStatus`: `if r := parseDocRepo(string(body)); r != "" { phases[i].repo = r }`.
**Пріоритет: док перекриває таблицю** — він конкретніший і живе поруч із роботою.

### 4. Запис — `applyEpics` (`:507-524`)

Додати `repo` до списку колонок, значень і `DO UPDATE SET repo = excluded.repo`. Порожній рядок
писати як `NULL` (той самий прийом, що вже застосований для `docStatus` / `completionReport`:
`var repo any; if p.repo != "" { repo = p.repo }`).

### 5. Тести (`epics_test.go`)

- `parsePlanTable`: таблиця з колонкою `Repo` між `Phase` і `Priority` (реальна форма плану 48 —
  заголовок `| Phase | Title | Repo | Priority | Depends on | Parallelizable |`) → `repo` заповнено
  для кожного рядка; таблиця **без** `Repo` → `repo == ""` і решта полів не постраждала.
- `parseDocRepo`: табличний рядок; `**Repo:**`-форма; відсутність; `Repo` після `## `-заголовка
  (має ігноруватися); `**Repos**` у множині.
- Пріоритет: таблиця каже `sk-next`, док каже `` `other-repo` `` → перемагає док.
- `applyEpics` (табличний тест із БД, за наявним зразком у файлі): значення долітає до колонки,
  а повторний скан із прибраним `Repo` у документі занулює її в `NULL` (доки — істина, індекс не
  накопичує стале).

---

## Agent prompt (copy-paste)

> **Repo:** `/Volumes/Work/swarmery`, гілка `feat/multirepo-run-root`.
>
> **Прочитай спершу:**
> - `tools/swarmery/internal/wsingest/epics.go` цілком — особливо `:33-57` (регекси + `epicPhase`),
>   `:145-166` (`phaseTableCols`), `:189-241` (`parsePlanTable`), `:80-117` (`parseDocStatus` —
>   зразок обмеженого вікна заголовка), `:304-340` (`parsePlan`), `:500-525` (upsert).
> - `tools/swarmery/internal/store/migrations/0045_task_progress_high_water.sql` — стиль коментаря
>   міграції (пояснює ПРИЧИНУ, не переказує SQL).
> - Реальні входи: `/Volumes/Work/swarmery-workspace/projecta/workspace/working/2026/07/24/sk-next-map-perf-remediation/plan/README.md`
>   (таблиця з колонкою `Repo`) і `phase-1-…md:5`, `phase-5-…md:5` (заголовок дока).
>
> **Завдання** — рівно за `plan/phase-2-parse-declared-repo.md`:
> 1. Додай міграцію `0046_epic_phase_repo.sql`.
> 2. Додай поле `repo` в `epicPhase`, розпізнавання колонки `Repo` в `phaseTableCols`, заповнення
>    в `parsePlanTable`.
> 3. Додай `parseDocRepo` (обидві форми) і виклик у `parsePlan` з пріоритетом дока над таблицею.
> 4. Пропиши `repo` в `INSERT … ON CONFLICT DO UPDATE` в `applyEpics`, `""` → `NULL`.
> 5. Покрий тестами всі випадки з розділу «Тести».
>
> **Заборонено:** чіпати `planrun`/`phaserun`/`worktree` (це фаза 3) і змінювати умову `ok` у
> `phaseTableCols` — план без колонки `Repo` мусить індексуватися як раніше.
>
> **Перевірка:**
> ```bash
> cd tools/swarmery
> go test ./internal/wsingest/... -cover
> make test
> make build && ./swarmery --help >/dev/null   # міграція застосовується без помилок
> sqlite3 ~/.swarmery/swarmery.db ".schema epic_phases" | grep repo   # після запуску демона
> ```
>
> **Звіт:** покриття `internal/wsingest`, і чи розпізнався `Repo` у реальному плані 48 (SQL-вибірка
> `SELECT seq, repo FROM epic_phases WHERE workspace_task_id=48` після рескану).

---

## Acceptance criteria

- [x] Міграція `0046_epic_phase_repo.sql` додає `epic_phases.repo TEXT` і застосовується чисто на існуючій БД.
- [x] `phaseTableCols` розпізнає `Repo`/`Repos`/`Repository`; план без цієї колонки індексується без змін (тест).
- [x] `parseDocRepo` розбирає обидві форми (`| **Repo** | … |` і `**Repo:** …`), ігнорує входження після `## ` (тест).
- [x] Док перекриває таблицю (тест).
- [x] `applyEpics` пише `repo`, а зникнення `Repo` з доків занулює колонку (тест).
- [x] Після рескану `SELECT seq, repo FROM epic_phases WHERE workspace_task_id=48` дає непорожній `repo` для всіх 5 фаз.
- [x] `go test ./internal/wsingest/... -cover` ≥ 70 %; `make test` зелений.

## Completion Report

Закрито 2026-07-30. Коміти `b71a98d` і `1ebb83e`, змерджено в `dev` як `40cdcae`.

- Міграція `0046_epic_phase_repo.sql` — `epic_phases.repo TEXT`, без backfill (NULL = «фаза нічого
  не оголошує», і резолв тоді падає на `project.json` → `projects.path`).
- `phaseTableCols` переписано з п'яти повернень на структуру `phaseCols` (додавання шостої колонки
  зробило б сигнатуру нечитаною). `Repo`/`Repos`/`Repository` матчаться **точно** — наявний у
  планах стовпець `Repo area` називає підсистему, а не чекаут, і його трактування як кореня
  відправило б прогін у теку `daemon`; тест це фіксує.
- `parseDocRepo` розбирає обидві форми (`| **Repo** | … |` і `**Repo:** …`) у тому ж вікні
  заголовка, що й `parseDocStatus`, — інакше `**Repo:**` усередині процитованого агентського
  промпту нижче по доку читався б як заява цієї фази.
- Пріоритет: док перекриває таблицю. `applyEpics` пише колонку, а зникнення `Repo` з доків занулює
  її в `NULL` (доки — істина, індекс не накопичує стале).

**Що з'ясувалось лише на живих даних (і чого не було в дизайні):** після встановлення демона колонка
лишилась `NULL` для всіх уже проіндексованих планів. Хеш-гейт `scanEpics` ключувався на **байтах**
плану, а змінився **парсер** — файли не мінялись, хеш збігся, і єдиний прохід, який міг заповнити
колонку, не запустився. У `planHash` домішано `parserVersion` (`1ebb83e`); після перезапуску всі
5 фаз задачі 48 отримали `repo`. Це загальне правило, а не разова латка: будь-яке розширення
парсера тепер зобов'язане бампнути константу.

Перевірка: `go test ./internal/wsingest/... -cover` → **86.0 %**; `make test` зелений;
`SELECT seq, repo FROM epic_phases WHERE workspace_task_id=48` → 5 непорожніх рядків.
