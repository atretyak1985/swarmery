# Phase 4 — `verify_verdict` як умова просування

**Repo:** `/Volumes/Work/swarmery`
**Branch:** `feat/close-the-run-loops`
**Depends on:** Phase 2
**Estimate:** 0.5–1 день
**Гілка виконання:** B

---

## Objective

Зробити записуваний вердикт **консумованим**. Сьогодні `verify_verdict` має чотири писачі, шість
читачів і **нуль гейтів**: єдиний `WHERE` із цією колонкою (`internal/verify/service.go:646`)
охороняє власний перезапис підмітання, а не просування задачі.

Одночасно — закрити дефект, ідентичний тому, що вже лікували в `phaserun`: гейт залежностей
приймає **колонку дошки** як доказ виконання.

---

## Передумова

```bash
cd /Volumes/Work/swarmery
sed -n '361,381p' tools/swarmery/internal/dispatch/service.go   # depsSatisfied
sqlite3 "file:$HOME/.swarmery/swarmery.db?mode=ro" "SELECT COUNT(*) FROM verification_runs;"
# ФАЗА 2 мусить бути закомічена: інакше гейт стоятиме на порожній телеметрії
git log --oneline | grep -i 'poke.*verify\|revive.*verif' | head -1
```

**Якщо `verification_runs = 0` і фази 2 немає в історії — зупинись і повідом.** Гейт на порожній
телеметрії безпечний за дизайном (блокує лише на явному `fail`), але його ефект неможливо ані
побачити, ані перевірити.

---

## Design

### Дефект

`internal/dispatch/service.go:361-381`:

```go
func (s *Service) depsSatisfied(deps []string) (bool, error) {
	for _, dep := range deps {
		...
		err := s.DB.QueryRow(
			`SELECT board_column FROM tasks WHERE external_id=? LIMIT 1`, dep).Scan(&col)
		...
		if col != "done" && col != "archived" {
			return false, nil
		}
	}
	return true, nil
}
```

Залежність у колонці `done` вважається виконаною **незалежно від вердикту верифікації**. Це той
самий клас, що `phaserun.depSatisfied`, який приймав `run_state='done'` і через який чотири фази
запустились поверх нульового результату.

Друга проблема — форма відповіді: `bool`. Оператор бачить «не запускається» без причини.

### Виправлення: причина замість булевого

```go
// DepBlocker names why a dependency is not satisfied, or is nil when it is. A
// bool cannot be shown to an operator, and "blocked" without a reason is the
// state this codebase has already paid for once. Same shape as Fusion's
// getTaskMergeBlocker (packages/core/src/task-merge.ts:239), which returns the
// reason precisely so the UI can render it.
type DepBlocker struct {
	Dep    string // external_id of the blocking dependency
	Reason string // "not found" | "not done (column=X)" | "verification failed"
}
```

Правила, у цьому порядку:

1. Рядка немає → `Reason: "not found"`.
2. `board_column NOT IN ('done','archived')` → `Reason: "not done (column=" + col + ")"`.
3. `verify_verdict = 'fail'` → `Reason: "verification failed"`.
4. інакше — не блокує.

**Правило 3 блокує лише на явному `fail`.** `NULL`, `''`, `pass`, `inconclusive` **не** блокують.
Це не м'якість, а той самий інваріант, який Swarmery вже тримає у власному коді:
`internal/phasediag/outcome.go:64` реалізує «NULL baseline ⇒ zero delta, never partial» —
недоступність вимірювання не є негативним вердиктом. Fusion тримає його ж у контракті вердикту
рев'ю (`/Volumes/Work/Fusion/packages/engine/src/reviewer.ts:50`).

Гейт, що блокував би на `NULL`, зробив би дошку непрохідною в перший же день: `verify_verdict`
зараз NULL у **100 %** задач.

### Один запит замість двох

```sql
SELECT board_column, COALESCE(verify_verdict,'') FROM tasks WHERE external_id=? LIMIT 1
```

### Де показати причину

Причина мусить дійти до оператора, інакше сенс зміни втрачено. Мінімум: писати її в
`tasks.dispatch_error` задачі, яку не пустили, за наявною ідіомою — і покрити тестом, що причина
не порожня. Розширення DTO дошки — опційне, якщо вкладається в фазу без ризику для UI.

---

## Agent prompt (copy-paste)

```
Репозиторій: /Volumes/Work/swarmery, гілка feat/close-the-run-loops. Працюй у
/Volumes/Work/swarmery, НЕ створюй worktree.

СТОП-УМОВА: фаза 2 мусить бути закомічена в цій гілці. Перевір, що в internal/dispatch/service.go
у гілці case "done" викликається pokeVerify ПЕРЕД finishDone. Якщо ні — зупинись і повідом.

Прочитай першими:
  - цей док повністю
  - <plan>/README.md, рішення 7
  - tools/swarmery/internal/dispatch/service.go, рядки 240-275 (гейти) і 340-381 (depsSatisfied)
  - tools/swarmery/internal/phasediag/outcome.go, рядки 57-70 — інваріант «немає даних ≠ погано»
  - tools/swarmery/internal/verify/service.go, рядки 330-380 — які значення набуває verify_verdict

Задачі:

1. Зафіксуй ДО: розподіл verify_verdict по задачах і кількість задач із непорожніми dependencies:
   sqlite3 "file:$HOME/.swarmery/swarmery.db?mode=ro" "
     SELECT COALESCE(verify_verdict,'(null)'), COUNT(*) FROM tasks GROUP BY 1;
     SELECT COUNT(*) FROM tasks WHERE dependencies IS NOT NULL AND dependencies NOT IN ('','[]');"

2. Заміни depsSatisfied на функцію, що повертає (*DepBlocker, error) за розділом «Design»:
   тип DepBlocker із полями Dep і Reason, чотири правила в заданому порядку, один SQL-запит.
   Онови точку виклику (service.go:349 і гейт на :260) — гейт тепер має причину, а не булеве.

3. Причину не пусти в нікуди: запиши її в tasks.dispatch_error задачі, яку не допустили.
   Не перетирай існуючу помилку, якщо вона інша за змістом — вибери одну поведінку, опиши її
   в коментарі й покрий тестом.

4. Тести в internal/dispatch (обов'язкові, кожен окремим випадком):
   - залежність відсутня → блокує, Reason="not found"
   - залежність у колонці todo → блокує, Reason містить "column=todo"
   - залежність done + verify_verdict='fail' → БЛОКУЄ, Reason="verification failed"
   - залежність done + verify_verdict IS NULL → НЕ БЛОКУЄ  ← ключовий тест фази
   - залежність done + verify_verdict='' → НЕ БЛОКУЄ
   - залежність done + verify_verdict='inconclusive' → НЕ БЛОКУЄ
   - залежність done + verify_verdict='pass' → не блокує
   - залежність archived → не блокує
   - причина потрапила в dispatch_error

Верифікація (наведи вивід):
  cd tools/swarmery
  go vet ./... && go test ./internal/dispatch/ -run 'Dep|Gate' -v 2>&1 | grep -E '^(--- |ok|FAIL)'
  go test ./...
  go test -coverprofile=/tmp/c.out $(go list ./... | grep -vE '/web$') >/dev/null 2>&1
  grep -vE '/(cmd/swarmery|web|internal/docsfs)/' /tmp/c.out > /tmp/cg.out
  go tool cover -func=/tmp/cg.out | awk '/^total:/ {print "gated: "$3}'
  make build

  # ДОКАЗ БЕЗПЕКИ (обов'язково у звіті): на копії БД переконайся, що жодна наявна задача не
  # стала заблокованою через NULL-вердикт:
  cp ~/.swarmery/swarmery.db /tmp/gate.db
  sqlite3 /tmp/gate.db "SELECT COUNT(*) FROM tasks WHERE verify_verdict='fail';"   # очікується 0

Коміт: conventional commits. НЕ пуш, НЕ PR, НЕ мерж.

Звіт назад: числа ДО; дев'ять тестових випадків із вердиктами; підтвердження, що задач із
verify_verdict='fail' у базі нуль (тобто гейт нікого не заблокував сьогодні — це очікувано);
gated-покриття.
```

---

## Acceptance criteria

- [x] `depsSatisfied` повертає `*DepBlocker` із причиною, а не `bool`.
- [x] Чотири правила реалізовані в заданому порядку, одним SQL-запитом.
- [x] `verify_verdict='fail'` блокує; `NULL`, `''`, `pass`, `inconclusive` — **не** блокують; усі п'ять випадків покриті окремими тестами.
- [x] Причина блокування доходить до оператора (`dispatch_error`), покрито тестом.
- [x] Коментар у коді називає інваріант «недоступність вимірювання ≠ негативний вердикт» і посилається на `internal/phasediag/outcome.go`.
- [x] Доведено на копії реальної БД, що задач із `verify_verdict='fail'` нуль — тобто зміна нікого не заблокувала сьогодні.
- [x] `go vet ./...` і `go test ./...` зелені; gated-покриття ≥ 70 %.

---

## Completion Report

**Статус:** DONE — 7/7 критеріїв. Коміт `42871ae`.

**Стан ДО:** `verify_verdict` — NULL у **всіх 75** задачах; задач із непорожніми `dependencies` —
**0**; задач із `verify_verdict='fail'` — **0**.

**Що зроблено.** `depsSatisfied` (bool) замінено на `depBlocker` (`*DepBlocker` із полями `Dep` і
`Reason`), один запит читає і колонку, і вердикт. Чотири правила в заданому порядку: не знайдено →
не done (з назвою колонки) → `verify_verdict='fail'` → не блокує. Точки виклику оновлено
(`service.go:270` гейт, `:360` резолв), поле кандидата `depsSatisfied bool` → `depBlocker *DepBlocker`.

**Ключове рішення — блокує лише явний `fail`.** `NULL`, `''`, `pass`, `inconclusive` проходять. Це
не м'якість: це той самий інваріант, що вже живе в `internal/phasediag/outcome.go` (відсутній
базлайн дає нульову дельту, а не негативний вердикт) і в контракті рев'ю Fusion
(`reviewer.ts:50` — помилка провайдера не стає вердиктом). Практична ставка: вердикт NULL у 100 %
задач, тому гейт на `NULL` зробив би дошку непрохідною в перший же бут.

**Додано те, чого док не вимагав, але без чого зміна шкідлива.** `recordDepBlock` пише причину в
`tasks.dispatch_error` — **і перезаписує лише власне попереднє повідомлення** (префікс
`blocked by dependency `). Причина: кожен прохід планувальника переоцінює ту саму заблоковану
карту, тож незахищений запис затер би справжню помилку (крах раннера, маркер паркування з фази 3)
на «чекає залежність» за секунди. Це окремий тест
(`TestDepGateNeverOverwritesAForeignError`).

**Доказ безпеки на копії живої БД:** `verify_verdict='fail'` — 0 задач, `dependencies` — 0 задач.
Тобто гейт **нікого не блокує сьогодні**: він озброєний, але не спрацьовує. Це очікуваний і
правильний результат, а не відсутність ефекту — ефект з'явиться з першим реальним `fail`.

**Верифікація.** `go vet ./...` чистий; `go test ./...` зелений; gated-покриття **80.1 %**
(поріг 70 %); `depBlocker` — 93.3 %. Дев'ять випадків: `fail` блокує / `NULL` не блокує /
`''` не блокує / `inconclusive` не блокує / `pass` проходить / `archived` проходить / невідома
залежність блокує / колонка названа в причині / причина записана / чужа помилка збережена /
порожні залежності проходять.
