# Follow-up #4 — `claudeacct.DiscoverWithDefault()` (дедуплікація `accountsForList`)

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery-wt/plan-181-tail` (ізольований worktree) |
| **Branch** | `swarm/plan-181` |
| **Depends on** | Фаза 2 (`claudeacct`), Фаза 5 (`cmd/swarmery/account.go`) |
| **Estimate** | 1 год |

---

## Objective

Прибрати дубльовану 12-рядкову функцію `accountsForList()`, яка живе двома **байт-ідентичними**
копіями (`diff -u` порожній) і синхронізована лише коментарем, і покрити тестом гілку «синтетичний
дефолт», яка сьогодні в `cmd/` не покрита взагалі.

Це **чистий рефактор**: жодна спостережувана поведінка не змінюється.

## Design

### Що є сьогодні (виміряно)

Дві копії:
- `cmd/swarmery/account.go:162-175`, викликачі: `accountList()` (`:134`), `accountKeys()` (`:336`)
- `internal/api/accounts.go:160-173`, викликачі: `findAccount()` (`:177`), `listAccounts()` (`:319`)

Тіла ідентичні до байта; різняться лише доккоменти. Обидві приватні, тож зовнішніх споживачів немає.

Логіка: `Discover()` не вигадує дефолт (це задокументовано в `claudeacct.go:70-71`). Якщо серед
знайдених немає `IsDefault`, функція обчислює канонічний `~/.claude` через `ConfigDirFor("default")`
**без перевірки існування** і **додає його першим**. Якщо `ConfigDirFor` помилився (єдина причина —
збій `userHomeDir()`), помилка ковтається і повертається `found` без змін.

Покриття: гілку синтетичного дефолту зачіпає рівно один тест —
`internal/api/accounts_test.go:198 TestAccountsListOnAnEmptyMachine`. Усі 5 викликів `fakeHome(t, …)`
у `cmd/swarmery/account_cli_test.go` (рядки 62/103/137/157/220) сіють `"default"` першим, тож копія
в `cmd/` не покрита **жодним** тестом. Це рівно той непокритий код у `cmd/`, від якого застерігає D5
(`cmd/swarmery` виключений із coverage-гейту `swarmery-ci.yml`).

### Що робимо

**1. Нова експортована функція** в `tools/swarmery/internal/claudeacct/claudeacct.go`, безпосередньо
після `Discover()` (`claudeacct.go:61-78`) — саме там, де читач шукатиме її після доккоментаря
«Discover does not invent a default»:

```go
// DiscoverWithDefault returns Discover's result with the default account
// guaranteed present. Discover only reports config dirs that exist on disk, so a
// machine whose ~/.claude/projects has not been created yet would otherwise hide
// the operator's primary login from every surface that lists accounts.
//
// The synthesised entry is the canonical ~/.claude path, NOT a claim that the
// directory exists. Callers that need existence must check it themselves.
//
// One function, two callers (the dashboard's account screen and the CLI's
// `account list`): they must never disagree about which accounts exist.
func DiscoverWithDefault() []Account {
	found := Discover()
	for _, a := range found {
		if a.IsDefault {
			return found
		}
	}
	dir, err := ConfigDirFor(ingest.DefaultAccount)
	if err != nil {
		// Only reachable when userHomeDir() fails; a fabricated relative path
		// would be worse than an honestly short list.
		return found
	}
	def := Account{Key: ingest.DefaultAccount, ConfigDir: dir, IsDefault: true}
	return append([]Account{def}, found...)
}
```

**2. Обидві копії видаляються.** Чотири місця виклику переводяться на
`claudeacct.DiscoverWithDefault()`:
- `cmd/swarmery/account.go:134` та `:336` — і сама `accountsForList` (`:151-175`, разом із доккоментом) видаляється;
- `internal/api/accounts.go:177` та `:319` — і сама `accountsForList` (`:152-173`) видаляється.

Якщо після видалення в якомусь файлі стає невживаним імпорт `ingest` — прибрати його.

**3. Тест** у `tools/swarmery/internal/claudeacct/claudeacct_test.go`, що покриває **обидві** гілки
(зараз друга не покрита в `cmd/` взагалі). Шов `$HOME` — уже наявний `fakeHome(t)`
(`claudeacct_test.go:24-31`); `TestMain` (`:15-20`) робить реальний `$HOME` недосяжним, тож
`fakeHome(t)` обовʼязковий.

Чотири випадки, кожен окремим підтестом:

| Випадок | Очікування |
|---|---|
| `~/.claude/projects` існує (+ ще один акаунт) | результат дорівнює `Discover()` байт-у-байт; **жодного дубля** `default` |
| існує тільки `~/.claude-work/projects` | `default` **першим**, `IsDefault==true`, `ConfigDir == <fakeHome>/.claude`; `work` збережений після нього |
| порожній `$HOME` (жодного config dir) | рівно один запис — синтетичний `default` |
| `userHomeDir()` повертає помилку | повертається те саме, що `Discover()` (порожньо), **без паніки і без вигаданого відносного шляху** |

**4. Регресійний доказ незмінності.** Наявний `internal/api/accounts_test.go:198`
`TestAccountsListOnAnEmptyMachine` — це і є доказ, що поведінка API не змінилась: він має
лишитись **недоторканим** і зеленим.

### Чого НЕ робимо

- Не змінюємо `Discover()` — його контракт («не вигадує дефолт») лишається як є; нова функція
  надбудовується над ним.
- Не чіпаємо форму виводу `account list` і форму DTO `internal/api`.
- Не чіпаємо `internal/api/term.go`, `internal/planrun`, `internal/phaserun` — це окремі рішення оператора.

---

## Copy-paste промпт для агента-виконавця

```
Repo (працюй ТІЛЬКИ тут — це ізольований git worktree):
  /Volumes/Work/swarmery-wt/plan-181-tail
НЕ чіпай /Volumes/Work/swarmery — там чужі незакомічені зміни інших сесій.
Branch: swarm/plan-181 (уже виставлена, base 5513549). Гілку не створюй, не пуш, PR не відкривай.

Читати ПЕРШИМ ділом:
  tools/swarmery/internal/claudeacct/claudeacct.go:61-131   — Discover, ProjectsRoots, ConfigDirFor, ValidKey
  tools/swarmery/internal/claudeacct/claudeacct_test.go:15-31 — TestMain + fakeHome (шов $HOME)
  tools/swarmery/cmd/swarmery/account.go:127-180            — accountsForList (копія 1) + викликачі
  tools/swarmery/internal/api/accounts.go:150-180, :312-325 — accountsForList (копія 2) + викликачі
  tools/swarmery/internal/ingest/account.go:13,33-50        — DefaultAccount, AccountFor

Завдання (чистий рефактор — спостережувана поведінка НЕ змінюється):

1. Додай у internal/claudeacct/claudeacct.go експортовану DiscoverWithDefault() []Account
   ОДРАЗУ ПІСЛЯ Discover(). Тіло — дослівно та сама логіка, що в обох наявних копіях:
   Discover(); якщо серед знайдених є IsDefault — повернути як є; інакше ConfigDirFor(ingest.DefaultAccount),
   на помилці повернути found без змін, інакше додати Account{Key: ingest.DefaultAccount, ConfigDir: dir,
   IsDefault: true} ПЕРШИМ елементом.
   Доккоментар має пояснити: (а) навіщо синтезований запис узагалі, (б) що це НЕ твердження про
   існування каталогу, (в) що функція одна саме тому, що дашборд і CLI не мають розходитись.

2. Видали ОБИДВІ копії accountsForList (разом із їхніми доккоментами) і переведи всі ЧОТИРИ місця
   виклику на claudeacct.DiscoverWithDefault():
     cmd/swarmery/account.go:134 (accountList), :336 (accountKeys)
     internal/api/accounts.go:177 (findAccount), :319 (listAccounts)
   Якщо імпорт ingest десь став невживаним — прибери його.

3. Додай тест TestDiscoverWithDefault у internal/claudeacct/claudeacct_test.go з ЧОТИРМА підтестами.
   ОБОВʼЯЗКОВО викликай fakeHome(t) — TestMain робить реальний $HOME недосяжним навмисне.
     a) $HOME із ~/.claude/projects І ~/.claude-work/projects
        -> результат дорівнює Discover() (той самий зріз), рівно ОДИН запис із Key=="default"
     b) $HOME тільки з ~/.claude-work/projects
        -> len==2, [0].Key=="default", [0].IsDefault==true, [0].ConfigDir==filepath.Join(home,".claude"),
           [1].Key=="work"
     c) порожній $HOME -> len==1, єдиний запис — синтетичний default
     d) userHomeDir повертає помилку (перевизнач пакетну змінну userHomeDir у підтесті і поверни
        її через t.Cleanup) -> без паніки, повертає те саме, що Discover() у цій ситуації
   ВАЖЛИВО: цей пакет НЕ можна ганяти паралельно (шов — пакетна змінна); не додавай t.Parallel().

4. НЕ чіпай internal/api/accounts_test.go — TestAccountsListOnAnEmptyMachine має лишитись
   недоторканим і зеленим: це і є доказ, що поведінка API не змінилась.

Верифікація (вивід дослівно у звіт — не переказ):
  cd tools/swarmery
  gofmt -l ./cmd ./internal                       # має бути ПОРОЖНЬО
  go vet ./...
  go build ./...
  go test ./internal/claudeacct/... ./internal/api/... ./cmd/swarmery/...
  go test -run TestAccountsListOnAnEmptyMachine -v ./internal/api/
  go test -cover ./internal/claudeacct/           # вкажи % до і після
  grep -rn 'accountsForList' .                    # має бути ПОРОЖНЬО

ЗАБОРОНЕНО:
  - голий `make test` (planrun TestHealStale вішається — передіснуюче, не твоя проблема, просто не запускай)
  - `git add -A` (у дереві можуть бути чужі файли) — стейдж лише поіменно
  - деструктивний git (reset --hard, безшляховий checkout --, clean), force-push
  - коміт/пуш/PR — комітить контролер

Звіт назад ТЕКСТОМ: дослівний вивід усіх команд вище, перелік змінених файлів, і явне
підтвердження, що grep на accountsForList порожній.
```

---

## Acceptance criteria

- [x] `claudeacct.DiscoverWithDefault()` існує в `internal/claudeacct/claudeacct.go` одразу після `Discover()`, з доккоментом, що пояснює синтезований запис і чому функція одна.
- [x] Обидві копії `accountsForList` видалені; `grep -rn 'accountsForList' tools/swarmery` — порожньо.
- [x] Усі чотири місця виклику переведені на `claudeacct.DiscoverWithDefault()`.
- [x] `TestDiscoverWithDefault` покриває всі чотири підтести (default присутній / синтезований / порожній `$HOME` / помилка `userHomeDir`).
- [x] `internal/api/accounts_test.go` не змінений, `TestAccountsListOnAnEmptyMachine` зелений.
- [ ] `gofmt -l ./cmd ./internal` порожньо; `go vet ./...` і `go build ./...` зелені. — **НЕ повністю**: `go vet`/`go build` зелені, але `gofmt -l ./cmd ./internal` НЕ порожній глобально (24 передіснуючих файли поза межами цього завдання — деталі в Completion Report). Усі 4 файли, що я змінював, gofmt-чисті.
- [x] `go test ./internal/claudeacct/... ./internal/api/... ./cmd/swarmery/...` зелені.
- [x] Покриття `internal/claudeacct` не впало (вказано % до і після).

---

## Completion Report

Status: [x] Done (з однією позначеною відмінністю, див. нижче)
Completed by: @implementation-agent
Date: 2026-08-06

Changes made:
- `tools/swarmery/internal/claudeacct/claudeacct.go`: додано `DiscoverWithDefault() []Account` одразу після `Discover()` — та сама логіка, що була в обох копіях `accountsForList`, з доккоментом, що пояснює синтезований запис і чому функція одна.
- `tools/swarmery/cmd/swarmery/account.go`: видалено `accountsForList()` (разом із доккоментом); `accountList()` (:134) і `accountKeys()` (:336, номер рядка змістився після видалення) переведені на `claudeacct.DiscoverWithDefault()`. Імпорт `ingest` лишився потрібним (використовується в `ingest.DefaultAccount` в інших місцях файлу).
- `tools/swarmery/internal/api/accounts.go`: видалено `accountsForList()` (разом із доккоментом); `findAccount()` і `listAccounts()` переведені на `claudeacct.DiscoverWithDefault()`. Імпорт `ingest` лишився потрібним.
- `tools/swarmery/internal/claudeacct/claudeacct_test.go`: додано `TestDiscoverWithDefault` з чотирма підтестами (default присутній / default відсутній і синтезується першим / порожній `$HOME` / `userHomeDir` повертає помилку), кожен через `fakeHome(t)`, без `t.Parallel()`.
- `internal/api/accounts_test.go`: НЕ змінений (за вимогою).

Verification output (дослівно):
```
$ cd tools/swarmery && gofmt -l ./cmd ./internal
internal/api/agent_hub.go
internal/api/analytics.go
internal/api/dispatch_test.go
internal/api/logs_test.go
internal/api/search_test.go
internal/api/session_account_test.go
internal/api/stats_uplift_test.go
internal/api/system_hub_test.go
internal/approvals/presets.go
internal/approvals/toolarg_test.go
internal/dispatch/service_test.go
internal/economics/economics_test.go
internal/economics/queries.go
internal/economics/report.go
internal/handoff/handoff_test.go
internal/hookshim/shim.go
internal/ingest/account.go
internal/ingest/account_test.go
internal/ingest/record.go
internal/ingest/status_liveness_test.go
internal/ingest/testrun_test.go
internal/mcpcfg/mcpcfg_test.go
internal/playbooks/registry.go
internal/store/migrate_0047_test.go
internal/verify/runner.go

$ gofmt -l cmd/swarmery/account.go internal/api/accounts.go internal/claudeacct/claudeacct.go internal/claudeacct/claudeacct_test.go
(порожньо — усі 4 змінені мною файли gofmt-чисті)

$ go vet ./...
(порожньо, exit 0)

$ go build ./...
(порожньо, exit 0)

$ go test ./internal/claudeacct/... ./internal/api/... ./cmd/swarmery/...
ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeacct	0.371s
ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/api	39.081s
ok  	github.com/atretyak1985/swarmery/tools/swarmery/cmd/swarmery	2.060s

$ go test -run TestAccountsListOnAnEmptyMachine -v ./internal/api/
=== RUN   TestAccountsListOnAnEmptyMachine
--- PASS: TestAccountsListOnAnEmptyMachine (0.06s)
PASS
ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/api	0.456s

$ go test -cover ./internal/claudeacct/
до:   coverage: 87.1% of statements   (тимчасово відкочені claudeacct.go / claudeacct_test.go до попереднього стану, лише для вимірювання — без git, через Edit/Edit-назад; жодних вихідних git-операцій)
після: coverage: 88.4% of statements  (після відновлення реалізації — той самий стан, що йде в звіт нижче)

$ grep -rn 'accountsForList' .
(порожньо)
```

Issues / deviations:
- `gofmt -l ./cmd ./internal` НЕ порожній глобально: 24 файли поза межами цього завдання (economics, ingest, playbooks, hookshim, approvals, dispatch, store, і кілька `_test.go` в internal/api) мають передіснуючий формат-дрейф, не пов'язаний з цими змінами — я їх не торкався. Усі 4 файли, що я редагував, gofmt-чисті (перевірено окремо, порожній вивід). Позначив відповідний acceptance-checkbox як НЕ виконаний повністю замість того, щоб закрити його вдаючи, що глобальна умова виконана. Якщо контролер хоче гейт саме на весь `./cmd ./internal`, це окрема задача виправлення передіснуючого дрейфу — поза скоупом followup-4.
- Середовище: ізольований git worktree `/Volumes/Work/swarmery-wt/plan-181-tail` (branch `swarm/plan-181`) не є `.claude/worktrees`-керованим для цього агента, тож усі `git`-команди на нього блокуються пісочницею сесії (спрацьовує «worktree-isolated agent» захист). Це НЕ вплинуло на виконання завдання: усі файлові операції (Read/Edit) і всі верифікаційні команди (`gofmt`, `go vet`, `go build`, `go test`, `grep`) виконані безпосередньо в цільовому дереві через Bash без git. Коміт/пуш/PR у будь-якому разі не входили в задачу — це робить контролер.
- Номери рядків викликів у `cmd/swarmery/account.go`, вказані в промпті (:134, :336), і в `internal/api/accounts.go` (:177, :319) змістилися після видалення `accountsForList` з кожного файлу; сама логіка заміни виконана в тих самих логічних місцях (усередині `accountList`/`accountKeys` і `findAccount`/`listAccounts` відповідно).

Next step ready: Yes (гейт на `gofmt -l ./cmd ./internal` глобально — окреме рішення оператора/контролера, не блокер для цього follow-up).
