# Phase 3 — Монотонна сигнатура прогресу й термінальний вихід

**Repo:** `/Volumes/Work/swarmery`
**Branch:** `feat/close-the-run-loops`
**Depends on:** Phase 1
**Estimate:** 1 день
**Гілка виконання:** A

---

## Objective

Зробити так, щоб повторна диспетчеризація без просування **закінчувалась видимо**, а не циклилась.
Сьогодні в системі немає жодного термінального стану для задачі: `SELECT DISTINCT status FROM tasks`
дає лише `done | queued | running`, а `grep -c "status='failed'"` по `internal/dispatch` та
`internal/verify` — **нуль**. Задача, яку повертають у `todo`, може повертатись безкінечно.

---

## Передумова

```bash
cd /Volumes/Work/swarmery
grep -n "func (m \*Manager) CommitsForTask" tools/swarmery/internal/worktree/trailer.go   # :21
grep -n "func (s \*Service) pauseExhausted" tools/swarmery/internal/verify/service.go     # :543
ls tools/swarmery/internal/store/migrations/ | tail -1                                    # 0044_*
test -f tools/swarmery/internal/staleness/staleness.go   # фаза 1 має бути закомічена
```

---

## Design

### Сигнатура прогресу — те, що вже вміє система

Прогресом задачі диспетчера є **коміти, що несуть її трейлер**: `worktree.CommitsForTask`
(`internal/worktree/trailer.go:21`) шукає їх через `git log --all --grep "^Swarm-Task-Id: <id>$"`.
Це вже реалізований, машинно перевірний сигнал — вводити новий не потрібно.

### High-water mark: лічильник, який неможливо обнулити дрейфом

Міграція `internal/store/migrations/0045_task_progress_high_water.sql`:

```sql
-- Monotone progress high-water for a dispatcher task: the largest number of
-- trailer-bearing commits ever observed for it. Monotone by construction — a
-- rollback, a squash or a branch delete must NOT be able to lower it, because a
-- lowerable counter turns "no progress" into "progress" and the anti-loop stops
-- working. Ported concept: Fusion executor/requeue-loop.ts:32.
ALTER TABLE tasks ADD COLUMN progress_high_water INTEGER NOT NULL DEFAULT 0;
```

Оновлення завжди через максимум, ніколи присвоєнням:

```go
// bumpProgress records the observed commit count as a high-water mark. MAX(), not
// assignment: a squash or a branch reset legitimately lowers the observable count,
// and letting the mark follow it downward would read as fresh progress on the next
// pass — the exact failure Fusion documents at executor/requeue-loop.ts:32.
_, err := s.DB.Exec(
    `UPDATE tasks SET progress_high_water = MAX(progress_high_water, ?) WHERE id = ?`,
    observed, id)
```

### Термінальний вихід — паркування, а не новий `status`

Ліміт спроб у конфіг диспетчера, за зразком `internal/verify/config.go:37`:

```go
// MaxNoProgressRetries bounds re-dispatch of a task that never advances its
// progress high-water. Fusion's equivalent bound is 6 (executor/requeue-loop.ts:10);
// ours is deliberately lower because a swarmery re-dispatch costs a full headless
// session. 0 disables the bound.
MaxNoProgressRetries int
const DefaultMaxNoProgressRetries = 3
```

Досягнувши межі — **паркуємо**, як це вже робить верифікація (`pauseExhausted`,
`internal/verify/service.go:543-547`):

```go
UPDATE tasks SET paused=1, dispatch_error='no progress after N re-dispatches' WHERE id=?
```

**Чому не `status='failed'`.** Словник статусів у БД сьогодні — `done | queued | running`, і
жодного консумента `failed` не існує: ні в дошці (`internal/api/tasks_board.go:41` тримає закритий
набір колонок), ні у фільтрах UI. Введення четвертого статусу — окрема зміна з власним ризиком
розходження вокабуляру; паркування ж **уже** видиме оператору й уже має встановлену ідіому в цьому
кодовому базі. Термінальність тут означає «цикл спинено й причина названа», а не новий стан.

### Де це вплітається

Точка, де задача повертається в `todo`, — `finishBlocked` (`internal/dispatch/service.go:745`) і
`healDeadProcess` із фази 1. Перед поверненням: зчитати спостережену кількість комітів,
порівняти з `progress_high_water`; якщо не зросла — інкрементувати `retry_count` і, за досягнення
межі, припаркувати замість повернення.

**Ефект вимірюється складовою `waste.retried`** — `qWasteRetried` рахує задачі з `retry_count > 0`
(`internal/economics/queries.go:154-158`).

---

## Agent prompt (copy-paste)

```
Репозиторій: /Volumes/Work/swarmery, гілка feat/close-the-run-loops. Працюй у
/Volumes/Work/swarmery, НЕ створюй worktree. Фаза 1 мусить бути закомічена — перевір
test -f tools/swarmery/internal/staleness/staleness.go, інакше зупинись.

Прочитай першими:
  - цей док повністю
  - <plan>/README.md, рішення 4, 8, 9
  - tools/swarmery/internal/worktree/trailer.go — CommitsForTask (:21) і Trailer
  - tools/swarmery/internal/verify/{config.go:30-50,service.go:500-560} — зразок бюджету
    й термінального паркування (pauseExhausted)
  - tools/swarmery/internal/dispatch/{config.go,service.go:735-760} — куди вплітати
  - tools/swarmery/internal/store/migrations/0044_*.sql — стиль міграції
  - tools/swarmery/internal/economics/queries.go:154-158 — предикат, яким фаза 6 міряє ефект

Задачі:

1. Міграція internal/store/migrations/0045_task_progress_high_water.sql рівно за розділом
   «Design» (ALTER TABLE ... DEFAULT 0, з коментарем про монотонність). Перевір, що вона
   застосовується на копії БД, а не на робочій:
     cp ~/.swarmery/swarmery.db /tmp/probe.db && ./swarmery migrate --db /tmp/probe.db
   (якщо підкоманди migrate немає — застосуй через store.Open на /tmp/probe.db у
   одноразовому тесті й напиши у звіті, як саме перевірив).

2. У internal/dispatch/config.go додай MaxNoProgressRetries + DefaultMaxNoProgressRetries=3
   з коментарем, що називає джерело (Fusion bound 6) і причину нижчого значення.
   Прочитай, чи ConfigFromEnv у цьому пакеті існує; якщо так — НЕ додавай env-перекриття
   без потреби, і напиши у звіті чому.

3. Реалізуй у internal/dispatch:
   - observedProgress(taskID) — через worktree.CommitsForTask; помилка git НЕ є нулем прогресу
     (це важливо: git-збій не сміє виглядати як відсутність прогресу). При помилці — залиш
     high-water незмінним і НЕ інкрементуй retry_count.
   - bumpProgress(id, observed) через MAX(), як у доку.
   - перед поверненням задачі в todo (finishBlocked і healDeadProcess із фази 1):
     якщо observed > high_water → bump і поверни як зараз;
     якщо observed <= high_water → retry_count++ і, коли retry_count >= MaxNoProgressRetries,
     припаркуй (paused=1, dispatch_error='no progress after N re-dispatches') замість повернення.

4. Тести в internal/dispatch (обов'язкові випадки):
   - прогрес зріс → high_water оновлено, задача повернулась у todo, retry_count не змінився
   - прогрес не зріс, retry_count < межі → повернулась у todo, retry_count інкрементовано
   - прогрес не зріс, retry_count досяг межі → ПРИПАРКОВАНА (paused=1), НЕ повернулась
   - високий high_water і НИЖЧИЙ observed (імітація squash) → high_water НЕ знизився
   - помилка git при читанні комітів → ні bump, ні інкремент retry_count, задача не припаркована
   - MaxNoProgressRetries=0 → межа вимкнена, поведінка як до фази

Верифікація (наведи вивід):
  cd tools/swarmery
  go vet ./... && go test ./internal/dispatch/ -v 2>&1 | grep -E '^(--- |ok|FAIL)'
  go test ./...
  go test -coverprofile=/tmp/c.out $(go list ./... | grep -vE '/web$') >/dev/null 2>&1
  grep -vE '/(cmd/swarmery|web|internal/docsfs)/' /tmp/c.out > /tmp/cg.out
  go tool cover -func=/tmp/cg.out | awk '/^total:/ {print "gated: "$3}'
  make build

Коміт: conventional commits. НЕ пуш, НЕ PR, НЕ мерж.

Звіт назад: чи застосувалась міграція й як перевірено; шість тестових випадків із вердиктами;
gated-покриття; і чи змінилось значення retry_count у реальній БД (очікується «ні» — задач
source='queue' у running майже немає, і це очікуваний, а не поганий результат).
```

---

## Acceptance criteria

- [x] Міграція `0045_task_progress_high_water.sql` існує, додає `progress_high_water INTEGER NOT NULL DEFAULT 0`, застосовується на копії БД без помилки.
- [x] Коментар міграції називає причину монотонності.
- [x] Оновлення high-water завжди через `MAX(...)`; тест із «squash» доводить, що значення не знижується.
- [x] `MaxNoProgressRetries` у конфіг диспетчера з дефолтом 3; коментар називає Fusion-межу і причину відмінності.
- [x] Помилка git при читанні комітів **не** трактується як відсутність прогресу — покрито тестом.
- [x] Досягнення межі **паркує** задачу (`paused=1` + причина), а не повертає її; тест доводить.
- [x] `MaxNoProgressRetries=0` вимикає межу; покрито тестом.
- [x] Новий `status` не введений; словник статусів не змінений.
- [x] `go vet ./...` і `go test ./...` зелені; gated-покриття ≥ 70 %.

---

## Completion Report

**Статус:** DONE — 9/9 критеріїв. Коміт `7d98453`.

**Що зроблено.** Міграція `0045_task_progress_high_water.sql`; `MaxNoProgressRetries` (дефолт 3) у
конфіг диспетчера; `observedProgress` / `bumpProgress` / `chargeRetry` / `requeueDead` /
`parkNoProgress`; `HealDeadProcess` перебудовано з масового `UPDATE` на «вибери → вирішуй» із
чотирма виходами.

**Найважливіше відхилення від фазового доку — і воно виправляє сам док.** Док приписував вплітати
межу в `finishBlocked` **і** `HealDeadProcess`. Прочитавши код, я цього не зробив:
`finishBlocked` (`service.go:756-765`) уже виставляє `paused=1`, а запит `candidates`
(`service.go:307`) виключає паузовані рядки — тобто **цей шлях зациклитись не може**, і
інкремент `retry_count` там міряв би щось інше. Реальний ризик безмежного циклу — це рівно той
шлях, який додала фаза 1: процес гине → `HealDeadProcess` повертає в `todo` → диспетч запускає →
гине. Межу накладено там. `HealStale` не змінено (boot-only, і фаза 1 зафіксувала його як
недоторканий).

**Чотири виходи `HealDeadProcess`, у порядку перевірки:**

1. **сигнал непрочитний** → не змінюється **нічого**. Помилка git — це не нуль прогресу; бюджет
   ретраїв сміє витрачатись лише на доказ.
2. **прогрес зріс** → записати мітку, повернути в `todo`, ретрай **не** нараховувати.
3. **прогресу немає, під межею** → нарахувати ретрай і повернути.
4. **прогресу немає, межа досягнута** → **припаркувати** (`paused=1`) із причиною, що називає межу.

**Чому паркування, а не `status='failed'`.** Словник статусів у БД — `done | queued | running`;
набір колонок дошки закритий (`internal/api/tasks_board.go:41`), консумента для четвертого статусу
немає ні там, ні у фільтрах UI. Натомість `verify.pauseExhausted` (`internal/verify/service.go:543`)
уже встановлює паркування як термінальну форму цієї кодової бази. Термінальність тут означає «цикл
спинено й причина названа».

**`MaxNoProgressRetries` навмисно НЕ читається з env.** Сенс межі в тому, щоб застрягла задача
перестала коштувати сесії; оператор, який може підняти її змінною середовища, підніме її під час
дебагу й забуде опустити. `0` вимикає межу — поведінка до 0045.

**Ціна розширення спільного інтерфейсу, яку варто записати.** Додавання `CommitsForTask` у
`dispatch.WorktreeManager` зламало стаби в **чотирьох** місцях: `internal/phaserun`,
`internal/planrun` і двох файлах `internal/api`. Кожен допрацьовано методом, що повертає порожню
історію — це честний стаб для тестів, які high-water не перевіряють. Урок: розширення спільного
інтерфейсу коштує стільки, скільки в нього реалізаторів, і це видно лише після `go vet ./...`, не
після збірки пакета.

**Перевірка міграції — на копії, не на живій БД.** `cp ~/.swarmery/swarmery.db → probe.db`, тоді
реальний бінарник (`./swarmery stale --db probe.db`, бо `store.Open` застосовує міграції):
колонки до — **0**, після — **1**; `min=0 max=0` (бекфілу немає, як і задумано); у **живій БД
колонка так і не з'явилась** — перевірено окремо. Спроба зробити це окремою Go-програмою
провалилась і не була обхідним шляхом: `internal/` не імпортується ззовні модуля, тож правильний
спосіб — саме реальний бінарник.

**Верифікація.** `go vet ./...` чистий; `go test ./...` зелений; gated-покриття **80.1 %**
(поріг 70 %); `bumpProgress` — 100 %, `observedProgress` — 83.3 %, `parkNoProgress` — 83.3 %,
`HealDeadProcess` — 67.4 %. `make build` зелений. Шість нових випадків: прогрес зріс / немає під
межею / межа досягнута / high-water не знижується при squash / непрочитний сигнал не змінює нічого /
межа 0 вимкнена.
