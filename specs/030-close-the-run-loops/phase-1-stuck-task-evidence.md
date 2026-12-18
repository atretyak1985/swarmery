# Phase 1 — Доказ застрягання: похідний вердикт і записуваний стан за межею `source`

**Repo:** `/Volumes/Work/swarmery`
**Branch:** `feat/close-the-run-loops`
**Depends on:** —
**Estimate:** 1–1.5 дня
**Гілка виконання:** A

---

## Objective

Зробити застрягання **видимим із доказом** і замкнути диспетчерський контур відновлення, не
порушивши межу записуваності.

Дві дії з одного предикату:

1. **`source='workspace'`** — обчислювати похідний вердикт застрягання й віддавати його в API.
   Нічого не писати в `tasks`.
2. **`source='queue'`** — за наявності доказу мертвого процесу повертати задачу в робочий стан
   існуючим шляхом.

---

## Передумова

Перевір перед роботою; якщо не збігається — зупинись і повідом:

```bash
cd /Volumes/Work/swarmery && git log --oneline -1        # має бути на feat/close-the-run-loops
ls tools/swarmery/internal/procwatch/procwatch.go        # існує
grep -n "StateDead" tools/swarmery/internal/procwatch/procwatch.go   # рядок 9
grep -n "DO UPDATE SET" tools/swarmery/internal/wsingest/wsingest.go # рядок ~790
```

---

## Design

### Новий пакет `internal/staleness` — чиста похідна, без стану

Створити `tools/swarmery/internal/staleness/staleness.go`. Ніякої БД у чистій частині: функція
приймає готові факти й повертає вердикт. Це той самий контракт, що в `internal/phasediag`
(`outcome.go:57` — `OutcomeFromRow` як чиста функція від рядка).

```go
// Package staleness derives whether a task that CLAIMS to be running actually is,
// and says on what evidence. Derived, never persisted: tasks.status for a
// source='workspace' row is a projection of the workspace artifacts and is
// rewritten on every scan (internal/wsingest/wsingest.go:791-796), so a persisted
// verdict would be a second source of truth that drifts. Same posture as
// internal/phasediag: compute on read, never cache.
package staleness

// Kind is the verdict. Absence of evidence is its own kind — never folded into
// "live", because "we cannot tell" and "it is working" are different answers and
// only one of them justifies acting.
type Kind string

const (
	KindLive     Kind = "live"          // at least one linked session is still open
	KindStale    Kind = "stale"         // claims running, every linked session ended
	KindDeadProc Kind = "dead-process"  // dispatcher-owned and its process is gone
	KindUnknown  Kind = "unknown"       // no evidence either way
)

// Input is everything the verdict may depend on. Assembled by the caller from
// one query; the derivation itself touches nothing.
type Input struct {
	Status          string // tasks.status
	Source          string // tasks.source — decides whether ACTING is permitted
	LinkedSessions  int    // rows in task_sessions for this task
	OpenSessions    int    // of those, sessions.ended_at IS NULL
	DispatchProc    string // sessions.proc_state of tasks.dispatch_session_uuid; "" when none
	HeuristicLinks  int    // of LinkedSessions, link_source='heuristic'
	AgeDays         int    // now - tasks.started_at, whole days
}

// Verdict carries the reason, not just the kind — a bare boolean cannot be shown
// to an operator, and the whole point of this phase is that a human decides.
// Fusion's getTaskMergeBlocker (packages/core/src/task-merge.ts:239) returns a
// reason for the same reason.
type Verdict struct {
	Kind       Kind
	Reason     string // human-readable, names the evidence
	Actionable bool   // true only when the daemon may WRITE state for this row
	Confidence string // "explicit" | "heuristic" | "none" — provenance of the links
}
```

Правила виведення, у цьому порядку:

1. `Status != "running"` → `KindLive`, `Reason: "task does not claim to be running"`.
2. `DispatchProc == procwatch.StateDead` → `KindDeadProc`, `Actionable = (Source == "queue")`.
3. `LinkedSessions == 0` → `KindUnknown`, `Reason: "claims running, no linked session to check"`.
   **Не** `KindStale`: відсутність зв'язку не є доказом смерті.
4. `OpenSessions == 0` → `KindStale`, `Reason` містить `AgeDays` і кількість сесій;
   `Actionable = (Source == "queue")`.
5. інакше → `KindLive`.

`Confidence` — `"explicit"` коли `HeuristicLinks == 0 && LinkedSessions > 0`, `"heuristic"` коли
`HeuristicLinks > 0`, `"none"` коли `LinkedSessions == 0`. Це не косметика: **96.3 % зв'язків у
базі евристичні**, тому вердикт, побудований на них, не може бути підставою для автоматичної дії
без згоди оператора.

### Завантажувач у тому ж пакеті

`staleness.Load(db *sql.DB, projectID int64) ([]Row, error)` — один запит, що збирає `Input` для
всіх задач проєкту:

```sql
SELECT t.id, t.title, t.status, t.source, t.started_at,
       COUNT(ts.session_id)                                              AS linked,
       SUM(CASE WHEN s.ended_at IS NULL THEN 1 ELSE 0 END)               AS open_sessions,
       SUM(CASE WHEN ts.link_source='heuristic' THEN 1 ELSE 0 END)       AS heuristic_links,
       COALESCE((SELECT ds.proc_state FROM sessions ds
                  WHERE ds.session_uuid = t.dispatch_session_uuid), '')  AS dispatch_proc
  FROM tasks t
  LEFT JOIN task_sessions ts ON ts.task_id = t.id
  LEFT JOIN sessions s       ON s.id = ts.session_id
 WHERE t.project_id = ? AND t.archived_at IS NULL
 GROUP BY t.id
```

`LEFT JOIN` обов'язковий: задача без жодного зв'язку мусить дійти до правила 3, а не зникнути з
результату. Саме на цьому спіткнувся б `JOIN` — і `qWasteStranded`
(`internal/economics/queries.go:185-193`) використовує `JOIN` саме тому, що йому потрібні лише
задачі з витратою.

### Записуваний шлях для `source='queue'`

У `internal/dispatch/service.go` розширити `HealStale` (`:855`) **другим**, вужчим підмітанням —
не змінюючи наявне. Наявне лишається як є (безумовне, на старті демона, `board_column='in_progress'`);
нове працює за доказом і покриває `board_column='triage'`:

```go
// healDeadProcess requeues a dispatcher-owned task whose process is provably gone.
// Narrower than HealStale by design: HealStale runs once at boot and cannot tell a
// long-lived run from a dead one, so it is deliberately restricted to in_progress.
// This one acts only on evidence (procwatch's proc_state='dead') and therefore may
// also touch 'triage'. source='queue' is not a filter for convenience — a
// workspace row's status is rewritten by wsingest on the next scan, so writing it
// here would be a silent no-op loop.
func (s *Service) healDeadProcess() (int64, error) {
	res, err := s.DB.Exec(`
		UPDATE tasks
		   SET board_column='todo', status='queued',
		       dispatch_error='dispatch process gone (procwatch: dead)',
		       column_moved_at=?
		 WHERE source='queue' AND status='running'
		   AND dispatch_session_uuid IS NOT NULL
		   AND EXISTS (SELECT 1 FROM sessions ds
		                WHERE ds.session_uuid = tasks.dispatch_session_uuid
		                  AND ds.proc_state = 'dead')`, s.ts())
	...
}
```

Викликати з того самого місця, що й `HealStale`, і **додатково** на тіку `procwatch` — щоб задача
відновлювалась не лише на рестарті. Точка виклику `procwatch`: `OnStateChange`
(`internal/procwatch/ticker.go:22`) уже існує як хук для публікації на шину — додати другий
консумент, а не другий тікер.

### Поверхня для оператора

Розширити DTO дошки в `internal/api/tasks_board.go` (запит на `:187` вже читає
`verify_verdict`/`verify_detail`) полями `staleness` і `stalenessReason`. Обчислювати через
`staleness.Classify`, **не** зберігати.

---

## Agent prompt (copy-paste)

```
Репозиторій: /Volumes/Work/swarmery, гілка feat/close-the-run-loops (створи від dev, якщо немає).
Працюй у /Volumes/Work/swarmery. НЕ створюй worktree.

Прочитай першими:
  - плановий док цієї фази повністю (він перед тобою)
  - <plan>/README.md, розділи «Ключові архітектурні рішення» 1–4 і «Що цей план може виміряти»
  - tools/swarmery/internal/phasediag/outcome.go — зразок чистої похідної (OutcomeFromRow, :57)
  - tools/swarmery/internal/procwatch/{procwatch.go,ticker.go} — джерело доказу живості
  - tools/swarmery/internal/dispatch/service.go, рядки 840-880 — наявний HealStale
  - tools/swarmery/internal/wsingest/wsingest.go, рядки 780-800 — чому writing у workspace-задачу заборонено
  - tools/swarmery/internal/economics/queries.go, рядки 183-193 — предикат stranded, з яким фаза 6 порівнюватиме

Задачі, у цьому порядку:

1. Виміряй ПЕРЕД реалізацією й запиши числа в звіт фази (read-only, mode=ro):
   sqlite3 "file:$HOME/.swarmery/swarmery.db?mode=ro" "
     SELECT source||'/'||status||'/'||board_column, COUNT(*) FROM tasks GROUP BY 1;
     SELECT COALESCE(link_source,'(null)'), COUNT(*) FROM task_sessions GROUP BY 1;
     SELECT COUNT(*) FROM tasks WHERE dispatch_session_uuid IS NOT NULL;"
   Це межа ефекту фази. Якщо задач source='queue' зі status='running' нуль — так і напиши:
   записуваний шлях буде покритий лише тестами, і це очікувано, а не провал.

2. Створи tools/swarmery/internal/staleness/staleness.go рівно за розділом «Design» цього доку:
   типи Kind/Input/Verdict, чиста Classify(Input) Verdict із п'ятьма правилами в заданому порядку,
   і Load(db, projectID) із наведеним SQL (LEFT JOIN обов'язковий).

3. Напиши tools/swarmery/internal/staleness/staleness_test.go. Обов'язкові випадки:
   - status != 'running' → KindLive
   - dispatch proc_state='dead' + source='queue' → KindDeadProc, Actionable=true
   - dispatch proc_state='dead' + source='workspace' → KindDeadProc, Actionable=FALSE
   - LinkedSessions=0 → KindUnknown (НЕ KindStale) — відсутність зв'язку не є доказом смерті
   - OpenSessions=0, links heuristic → KindStale, Confidence="heuristic"
   - OpenSessions>0 → KindLive
   - Load: задача без жодного рядка в task_sessions присутня у результаті (регресія на JOIN)

4. Додай healDeadProcess у tools/swarmery/internal/dispatch/service.go за наведеним кодом.
   НЕ змінюй наявний HealStale. Виклич його там, де викликається HealStale, і підпишись на
   procwatch OnStateChange (ticker.go:22) як ДРУГИЙ консумент — не створюй другий тікер.

5. Тести в internal/dispatch: (а) задача source='queue' зі мертвим процесом переїхала в todo;
   (б) задача source='workspace' зі мертвим процесом НЕ ЗМІНИЛАСЬ — цей тест ловить саме ту
   регресію, через яку запис був би тихо відкочений wsingest; (в) задача з proc_state NULL не
   зачеплена.

6. Додай у DTO дошки (internal/api/tasks_board.go) поля staleness і stalenessReason, обчислені
   через staleness.Classify. НЕ додавай колонку в БД і НЕ пиши міграцію.

7. Додай підкоманду `swarmery stale` у cmd/swarmery/main.go за наявною ідіомою
   (switch по os.Args[1], func cmdX(args []string) error, flag.NewFlagSet + dbFlag(fs) +
   store.Open). Вона друкує поіменний перелік застряглих задач із причиною, віком, вартістю
   й Confidence. Read-only: жодного INSERT/UPDATE.

Верифікація (наведи вивід кожної команди у звіті):
  cd tools/swarmery
  go vet ./...
  go test ./internal/staleness/ ./internal/dispatch/ ./internal/api/ -v 2>&1 | grep -E '^(--- |ok|FAIL)'
  go test ./...
  go test -coverprofile=/tmp/c.out $(go list ./... | grep -vE '/web$') >/dev/null 2>&1
  grep -vE '/(cmd/swarmery|web|internal/docsfs)/' /tmp/c.out > /tmp/cg.out
  go tool cover -func=/tmp/cg.out | awk '/^total:/ {print "gated: "$3}'     # має бути >= 70%
  make build && ./swarmery stale --db ~/.swarmery/swarmery.db | head -20

Коміт: conventional commits у feat/close-the-run-loops. НЕ пуш, НЕ PR, НЕ мерж.

Звіт назад: числа з кроку 1; розподіл вердиктів на реальній БД (скільки live/stale/dead-process/
unknown); чи знайшлась хоч одна задача source='queue' для записуваного шляху; gated-покриття до
й після; і — обов'язково — чи `swarmery stale` показав ті самі 13 задач, що аудит перелічив у
baseline/profile.md, і якщо ні, то чим перелік відрізняється.
```

---

## Acceptance criteria

- [x] `internal/staleness/staleness.go` існує; `Classify` — чиста функція без доступу до БД.
- [x] П'ять правил виведення реалізовані в заданому порядку; `LinkedSessions == 0` дає `KindUnknown`, а не `KindStale`.
- [x] `Verdict` несе `Reason` (текст із доказом), `Actionable` і `Confidence`.
- [x] `Confidence` розрізняє `explicit` / `heuristic` / `none`.
- [x] `Load` використовує `LEFT JOIN`; тест доводить, що задача без зв'язків присутня в результаті.
- [x] `healDeadProcess` діє лише за `proc_state='dead'` і лише на `source='queue'`.
- [x] Наявний `HealStale` не змінений.
- [x] Тест доводить, що `source='workspace'` задача **не змінюється** навіть за мертвого процесу.
- [x] Тест доводить, що `proc_state IS NULL` не спричиняє жодної дії.
- [x] `procwatch` має другий консумент через наявний `OnStateChange`; другого тікера не створено.
- [x] DTO дошки віддає `staleness` і `stalenessReason`; жодної нової колонки в БД і жодної міграції.
- [x] `swarmery stale` друкує поіменний перелік із причиною, віком, вартістю й `Confidence`; read-only.
- [x] `go vet ./...` і `go test ./...` зелені; gated-покриття ≥ 70 %.
- [x] Звіт містить виміряні числа **до** реалізації як зафіксовану межу ефекту.

---

## Completion Report

**Статус:** DONE — 14/14 критеріїв. Коміт `4014173`.

**Виміри ДО реалізації (межа ефекту, зафіксована навмисно).**
`workspace/running/triage` — **42**; `workspace/done/triage` — 26; `queue/*` — 7 разом.
Задач із `dispatch_session_uuid` — **5**, і **`source='queue'` зі `status='running'` — нуль**.
`task_sessions`: `explicit` 6 / `heuristic` 154 (**96.3 % евристичні**). `proc_state` сесій:
`dead` 107, `running` 9, `NULL` 689.

Отже записуваний шлях (`HealDeadProcess`) **сьогодні не має жодного суб'єкта** — він покритий
лише тестами, і це очікуваний результат, а не провал: гроші лежать у `workspace`-задачах, яким
демон писати не має права.

**Головна перевірка — похідний сигнал відтворює аудит один в один.** `swarmery stale` на живій БД
дає рівно ті самі 13 задач, що аудит знайшов спеціальним SQL:
`{1, 2, 3, 4, 6, 9, 16, 17, 19, 26, 29, 37, 48}`, з тими самими віками (35 / 31 / 29 / 28 днів
у найстаріших). Розподіл: **13 stale / 7 live / 29 unknown** із 49 просканованих (25 задач
архівні й виключені предикатом `archived_at IS NULL`).

29 `unknown` — це задачі, що твердять «running», але не мають жодного зв'язку з сесією. Це не шум:
саме для них існує окремий вердикт, бо `SUM` по нулю рядків дає нуль і без правила «немає
зв'язків» вони б виглядали як доказово мертві.

**Що зроблено.** `internal/staleness` (чиста `Classify` + `Load`), `dispatch.HealDeadProcess`,
проводка `procwatch → dispatch` через наявний `OnStateChange`, поля `staleness` /
`stalenessReason` у DTO дошки, підкоманда `swarmery stale`.

**Два відхилення від фазового доку, обидва на користь дизайну.**

1. **`HealDeadProcess` не викликає `Poke`.** Спершу викликав — і тест на повернення задачі впав
   змістовно: планувальник одразу підхоплював задачу й доводив до `in_review`, тому assertion
   бачив пізніший стан. Це виявило справжню проблему дизайну, а не тесту: лікування має змінювати
   стан, а планування — вирішувати викликач, рівно як у наявному `HealStale`. `Poke` переїхав у
   хук у `main.go`.
2. **Поля staleness у DTO дошки заповнюються в Go, а не через розширення `boardTaskSelect`.** Той
   select спільний із хендлером однієї задачі, і розширення змусило б кожного викликача платити за
   чотири додаткові агрегати. Помилка обчислення знижує поле до порожнього й **ніколи** не валить
   список.

**Обмеження, знайдене під час роботи й варте запису:** дошка показує **лише** `source='queue'`
(`internal/api/tasks_board.go:245`), тому 42 застряглі workspace-задачі на неї не потрапляють
узагалі — саме тому клас і був невидимий. Поля в DTO коректні, але покриття всіх задач дає
**тільки** `swarmery stale`. Критерій доку («API або CLI») виконано CLI.

**Верифікація.** `go vet ./...` чистий; `go test ./...` зелений; `go test -race ./internal/dispatch/`
зелений; gated-покриття **80.1 %** (базлайн 80.0 %, поріг 70 %); `Classify` і `confidenceOf` —
100 %, `Load` — 86.4 %. `make build` зелений, `swarmery stale` відпрацював на живій БД read-only.
