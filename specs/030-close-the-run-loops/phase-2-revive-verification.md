# Phase 2 — Оживити авто-верифікацію: сентинел `done` як перевірна заява

**Repo:** `/Volumes/Work/swarmery`
**Branch:** `feat/close-the-run-loops`
**Depends on:** —
**Estimate:** 0.5 дня
**Гілка виконання:** B

---

## Objective

Зробити так, щоб `verification_runs` перестало бути нулем. Код верифікації перенесений із Fusion
найповніше з усього в системі — включно з дедупом «Fusion R22» (`internal/verify/service.go:434`,
`:492`) і ретрай-бюджетом (`internal/verify/config.go:37`) — і **не виконався ані разу**. Це не
нова функціональність, це виправлення порядку гілок.

---

## Передумова

```bash
cd /Volumes/Work/swarmery
grep -n "doneSentinels" tools/swarmery/internal/dispatch/prompt.go        # рядок 88
grep -n "case \"done\":" tools/swarmery/internal/dispatch/service.go      # рядок 615
grep -n "func (s \*Service) pokeVerify" tools/swarmery/internal/dispatch/service.go  # рядок 692
sqlite3 "file:$HOME/.swarmery/swarmery.db?mode=ro" "SELECT COUNT(*) FROM verification_runs;"  # 0
```

---

## Design

### Дефект — точно

`internal/dispatch/service.go:610-623`:

```go
sentinel := s.classifyLastTurn(uuid)
switch sentinel.Kind {
case "done":
    s.finishDone(c, sentinel.Line)
    s.Poke()
    return                       // ← pokeVerify НЕ викликається
case "blocked":
    s.finishBlocked(c.ID, sentinel.Line)
    s.Poke()
    return
}
```

`pokeVerify(c.ID)` живе лише на шляху «без сентинела», `:648`. А `PREMISE STALE:` входить у
`doneSentinels` (`internal/dispatch/prompt.go:88`) разом із `NO-OP:`, `NOOP:`, `DUPLICATE:`,
`REDUNDANT:` — і всі **5 із 5** реальних прогонів завершились саме `PREMISE STALE:`. Тому вердикт
не з'явився жодного разу.

### Виправлення й чому саме таке

`done`-сентинел — це **заява** «робота вже на HEAD», а не доказ. Заява, яку ніхто не перевіряє,
дешевша за роботу й веде до того самого результату «задача закрита» — тому модель обрала її в
100 % випадків. Верифікація такої заяви і є сенсом контуру.

**Порядок викликів несучий.** `finishDone` (`service.go:718-726`) виконує
`UPDATE tasks SET … worktree_path=NULL`, а верифікація memoїзує на хеші дерева worktree. Тому
`pokeVerify` мусить спрацювати **до** `finishDone`:

```go
case "done":
    // A done sentinel is a CLAIM ("already on HEAD"), not proof. Grade it: this
    // is the one path where an agent closes a task without producing work, and
    // 5 of 5 real runs took it (all PREMISE STALE), which is why verify_verdict
    // was NULL for every task in the database.
    //
    // BEFORE finishDone, not after: finishDone nulls tasks.worktree_path
    // (service.go:725) and verification memoizes on the worktree tree hash, so
    // the reverse order silently grades nothing. Pinned by
    // TestDoneSentinelPokesVerifyBeforeWorktreeCleared.
    s.pokeVerify(c.ID)
    s.finishDone(c, sentinel.Line)
    s.Poke()
    return
```

`blocked` **не** чіпаємо: `finishBlocked` паркує задачу з `paused=1` для людини, і worktree
свідомо зберігається (`service.go:743-744`) — там нема заяви про виконану роботу, яку варто
перевіряти.

### Очікуваний наслідок, який треба прийняти свідомо

Частина прогонів отримає `inconclusive` — верифікатор нічого не знайде для оцінювання. Це **краще
за NULL**: NULL не відрізняє «не перевіряли» від «перевірили й нічого не знайшли». Той самий
інваріант Swarmery вже тримає у `internal/phasediag/outcome.go:64` («NULL baseline ⇒ zero delta,
never partial»), а Fusion — у контракті вердикту рев'ю
(`/Volumes/Work/Fusion/packages/engine/src/reviewer.ts:50`: помилка провайдера не стає вердиктом).

---

## Agent prompt (copy-paste)

```
Репозиторій: /Volumes/Work/swarmery, гілка feat/close-the-run-loops. Працюй у
/Volumes/Work/swarmery, НЕ створюй worktree.

УВАГА про паралельність: фаза 1 теж править internal/dispatch/service.go. Перед початком
переконайся, що фаза 1 або завершена й закомічена, або ще не починалась — не працюй над цим
файлом одночасно з нею.

Прочитай першими:
  - цей док повністю
  - <plan>/README.md, рішення 5 і 6
  - tools/swarmery/internal/dispatch/service.go, рядки 604-652 (гілка сентинелів) і 692-696
    (pokeVerify) і 718-745 (finishDone / finishBlocked)
  - tools/swarmery/internal/dispatch/prompt.go, рядки 80-95 (Sentinel, doneSentinels)
  - tools/swarmery/internal/verify/service.go, рядки 330-380 (stampVerdict) — щоб зрозуміти,
    на чому memoїзується верифікація

Задачі:

1. Зафіксуй стан ДО: sqlite3 "file:$HOME/.swarmery/swarmery.db?mode=ro"
   "SELECT (SELECT COUNT(*) FROM verification_runs), (SELECT COUNT(*) FROM tasks WHERE
   verify_verdict IS NOT NULL);"  → очікується 0 і 0. Запиши у звіт.

2. У tools/swarmery/internal/dispatch/service.go, у гілці case "done", додай виклик
   s.pokeVerify(c.ID) ПЕРЕД s.finishDone(...), з коментарем рівно тієї змістовності, що в
   розділі «Design» цього доку (він мусить назвати причину порядку — finishDone обнуляє
   worktree_path на :725).
   Гілку case "blocked" НЕ чіпай.

3. Напиши тест TestDoneSentinelPokesVerifyBeforeWorktreeCleared у internal/dispatch. Він мусить
   впасти, якщо порядок поміняти. Спосіб: підстав Verifier-стаб, який у момент Poke(id) читає
   tasks.worktree_path із БД і зберігає прочитане; тест перевіряє, що воно було НЕПОРОЖНЄ.
   Тест на самий факт виклику (без порядку) недостатній — саме порядок є дефектом, який легко
   зламати рефакторингом.

4. Додай тест, що case "blocked" НЕ викликає pokeVerify.

5. Перевір за наявною ідіомою тестів пакета (dispatch/service_test.go) — не вводь новий стиль
   стабів, якщо в пакеті вже є Verifier-стаб.

Верифікація (наведи вивід):
  cd tools/swarmery
  go vet ./...
  go test ./internal/dispatch/ -run 'Sentinel|Verify' -v 2>&1 | grep -E '^(--- |ok|FAIL)'
  go test ./...
  go test -coverprofile=/tmp/c.out $(go list ./... | grep -vE '/web$') >/dev/null 2>&1
  grep -vE '/(cmd/swarmery|web|internal/docsfs)/' /tmp/c.out > /tmp/cg.out
  go tool cover -func=/tmp/cg.out | awk '/^total:/ {print "gated: "$3}'

  # доказ, що порядок ловиться: тимчасово поміняй виклики місцями, переконайся, що тест ЧЕРВОНИЙ,
  # поверни назад, переконайся, що ЗЕЛЕНИЙ. Наведи обидва виводи у звіті.

Коміт: conventional commits. НЕ пуш, НЕ PR, НЕ мерж.

Звіт назад: числа ДО; вивід обох прогонів тесту на порядок (червоний і зелений); gated-покриття;
і чи змінилась поведінка гілки "blocked" (мусить бути «ні»).
```

---

## Acceptance criteria

- [x] `pokeVerify(c.ID)` викликається в гілці `case "done"` **перед** `finishDone`.
- [x] Коментар у коді називає причину порядку — `finishDone` обнуляє `worktree_path` (`service.go:725`).
- [x] Гілка `case "blocked"` не змінена; тест доводить, що вона не поке верифікацію.
- [x] `TestDoneSentinelPokesVerifyBeforeWorktreeCleared` перевіряє саме **порядок**: стаб читає `worktree_path` у момент `Poke` і бачить непорожнє значення.
- [x] Доведено емпірично, що тест червоний при зворотному порядку — обидва виводи у звіті.
- [x] `go vet ./...` і `go test ./...` зелені; gated-покриття ≥ 70 %.
- [x] Стан `verification_runs` і кількість непорожніх `verify_verdict` зафіксовані **до** зміни.

---

## Completion Report

**Статус:** DONE — 7/7 критеріїв. Коміт `2aa36eb`.

**Стан ДО:** `verification_runs` — **0**, задач із непорожнім `verify_verdict` — **0** (із 74).

**Що зроблено.** У гілці `case "done"` (`internal/dispatch/service.go`) додано `s.pokeVerify(c.ID)`
**перед** `s.finishDone(...)`, з коментарем, що називає причину порядку: `finishDone` обнуляє
`tasks.worktree_path`, а верифікація memoїзує на хеші дерева worktree, тому зворотний порядок
оцінює **нічого**, виглядаючи при цьому правильним. Гілку `case "blocked"` не змінено.

**Доказ, що тест ловить саме порядок — обидва прогони наведені.** Тест не перевіряє факт виклику:
його стаб `probeVerifier` читає `worktree_path` **у момент** `Poke` і зберігає знімок, бо після
`finishDone` колонка вже порожня й пізніше читання не відрізнило б правильний порядок від
зламаного.

- зі **зворотним** порядком:
  `--- FAIL: TestDoneSentinelPokesVerifyBeforeWorktreeCleared`
  `service_test.go:955: worktree_path was already cleared when verification was poked: pokeVerify must run BEFORE finishDone, which nulls it`
- з **правильним**: `ok  …/internal/dispatch  2.951s`

**Другий тест:** `TestBlockedSentinelDoesNotPokeVerify` — гілка `blocked` не поке верифікацію, бо
`finishBlocked` паркує задачу для людини й свідомо зберігає worktree: заяви про виконану роботу
там немає.

**Свідомо прийнятий наслідок.** Частина прогонів тепер отримає `inconclusive`. Це краще за `NULL`:
`NULL` не відрізняє «не перевіряли» від «перевірили й нічого не знайшли». Той самий інваріант
Swarmery уже тримає в `internal/phasediag/outcome.go:64`.

**Чого ця фаза НЕ довела.** `verification_runs` лишається 0 **на цьому зрізі**, бо нових
диспетчеризованих прогонів після зміни ще не було — зміна лежить на шляху виконання, а не в даних.
Число зміниться лише після реального прогону задачі `source='queue'`; це вимірює фаза 6, і якщо
там усе ще буде 0, причиною буде відсутність прогонів, а не цей код.

**Верифікація.** `go vet ./...` чистий; `go test ./...` зелений; gated-покриття **80.1 %**
(поріг 70 %).
