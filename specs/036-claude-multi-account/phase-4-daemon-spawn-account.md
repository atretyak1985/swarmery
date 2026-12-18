# Фаза 4 — `CLAUDE_CONFIG_DIR` у запусках демона і в PTY-доці

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` |
| **Branch** | `feat/spawn-under-project-account` |
| **Depends on** | Фаза 2 (`claudeacct`) |
| **Estimate** | 1 день |

---

## Objective

Кожен процес, який демон породжує від імені проєкту, має йти під акаунтом цього проєкту. Сьогодні
жоден із п'яти спавнів не задає env узагалі — усі успадковують env демона, тобто дефолтний акаунт:

| Місце | Рядок | Що зараз |
|---|---|---|
| dispatch | `internal/dispatch/runner.go:108` | `exec.CommandContext(ctx, "claude", args...)`, `cmd.Env` не задається |
| verify | `internal/verify/runner.go:92` | те саме |
| planning | `internal/planning/runner.go:87` | те саме (через `claudebin.ClaudeBin()`) |
| provision | `internal/provision/runner.go:38` | те саме |
| PTY-док | `internal/term/session.go:334` | `cmd.Env = append(os.Environ(), "TERM=xterm-256color")` — env уже формується |

## Design

### Головна пастка: dispatch і verify працюють у worktree

`dispatch.RunSpec.Cwd` — це «the task's worktree path» (`runner.go:18`), а не шлях проєкту. У worktree
немає `.claude/settings.local.json` проєкту, тож `claudeacct.EnvFor(spec.Cwd)` там мовчки поверне
`nil` і запуск піде під дефолтним акаунтом — рівно той тихий збій, який ця фаза має усунути.

Тому акаунт резолвиться **вище**, там де відомий проєкт, і їде в spec явним полем:

```go
// dispatch/runner.go, verify/runner.go — доповнення RunSpec:

    // Account is the Claude Code account key this run must execute under,
    // resolved by the CALLER from the task's PROJECT — never from Cwd. Cwd is a
    // worktree, which carries no project settings file, so resolving it here
    // would silently fall back to the default account (plan A3).
    // "" means the default account and produces no env delta.
    Account string
```

І в самому спавні:

```go
    cmd := exec.CommandContext(ctx, "claude", args...)
    cmd.Dir = spec.Cwd
    cmd.Env = append(os.Environ(), claudeacct.EnvForAccount(spec.Account)...)
```

`EnvForAccount("")` повертає `nil`, тож для непов'язаного проєкту рядок `cmd.Env` дає **точну копію**
`os.Environ()` — поведінка байт-у-байт як сьогодні. Це і є критерій «нічого не зламали».

Викликачі, які заповнюють нове поле:

- `internal/dispatch` — сервіс, що будує `RunSpec` для задачі; шлях проєкту він уже знає (задача
  належить проєкту, worktree створюється з його репо).
- `internal/verify` — той самий шлях: сервіс знає задачу і її проєкт.

### planning і provision працюють у самому проєкті

`planning.RunSpec.Cwd` — «the project path» (`runner.go:29`), а `provision.ClaudeRunner.Claude` отримує
`dir`. Для них резолв із cwd коректний, і достатньо:

```go
    cmd.Env = append(os.Environ(), claudeacct.EnvFor(spec.Cwd)...)
```

Але щоб не покладатись на цю різницю мовчки — у коментарі кожного місця явно написати, чому тут
резолв із cwd правильний, а в dispatch/verify — ні.

### PTY-док

`term.Manager.Start(cwd string, cols, rows uint16)` (`session.go:196`) і `ptyStarter.start(shell, cwd, cols, rows)`
(`session.go:60`, `session.go:331`) розширюються додатковим `env []string`, який `osPTYStarter.start`
доклеює до наявного `append(os.Environ(), "TERM=xterm-256color")`. Викликач (HTTP-хендлер термінала)
підставляє `claudeacct.EnvFor(cwd)`.

Це дає дві речі одразу: сесія дока стартує під акаунтом проєкту, і — якщо Фаза 3 пішла ВАРІАНТОМ A —
саме тут оператор запускає делегований `claude` для логіну, вже з правильним `CLAUDE_CONFIG_DIR`.

### Що НЕ входить у цю фазу

- Гаряче переприкріплення ingest-рутів (див. Фазу 3: чесна індикація `ingested` замість ризикованого рефактора).
- Перепризначення акаунта для вже запущеного процесу — акаунт фіксується на момент спавну (свідомо, ризик у README).

---

## Copy-paste промпт для агента-виконавця

```
Repo: /Volumes/Work/swarmery
Branch: створи feat/spawn-under-project-account від гілки Фази 2 (feat/claudeacct-core)

Читати ПЕРШИМ ділом:
  - tools/swarmery/internal/claudeacct/*             — EnvFor / EnvForAccount з Фази 2
  - tools/swarmery/internal/dispatch/runner.go       — RunSpec (рядок 15) і спавн (рядок 108); зверни увагу:
                                                       Cwd — це WORKTREE, не проєкт
  - tools/swarmery/internal/verify/runner.go         — те саме (RunSpec:15, спавн:92)
  - tools/swarmery/internal/planning/runner.go       — тут Cwd — це САМ проєкт (коментар на рядку 29)
  - tools/swarmery/internal/provision/runner.go:36-45 — Claude(ctx, dir, stdin, args...)
  - tools/swarmery/internal/term/session.go:55-70,196-230,314-340 — ptyStarter.start, Manager.Start,
                                                       osPTYStarter (рядок 334 уже формує cmd.Env)
  - tools/swarmery/internal/dispatch/runner_test.go, internal/verify/runner_test.go — як тести підміняють
                                                       бінарник claude скриптом-заглушкою

Завдання:

1. dispatch і verify: додай у RunSpec поле `Account string` з коментарем, що воно резолвиться ВИКЛИКАЧЕМ
   із ПРОЄКТА, а не з Cwd (Cwd — worktree без .claude/settings.local.json, резолв звідти мовчки дав би
   дефолтний акаунт). У спавні:
       cmd.Env = append(os.Environ(), claudeacct.EnvForAccount(spec.Account)...)
   Знайди місця, де ці RunSpec будуються (сервіси dispatch і verify), і заповни поле через
   claudeacct.Binding(<шлях проєкту задачі>).

2. planning і provision: тут cwd — це сам проєкт, тому
       cmd.Env = append(os.Environ(), claudeacct.EnvFor(spec.Cwd)...)   // planning
       cmd.Env = append(os.Environ(), claudeacct.EnvFor(dir)...)        // provision
   У КОЖНОМУ з чотирьох місць постав короткий коментар, чому тут резолв саме такий — різниця між
   worktree і проєктом має бути видима читачеві, а не прихована.

3. term: розшир ptyStarter.start і Manager.Start додатковим параметром env []string; osPTYStarter доклеює
   його до наявного append(os.Environ(), "TERM=xterm-256color"). HTTP-хендлер термінала передає
   claudeacct.EnvFor(cwd). Наявні тести term мають лишитись зеленими (за потреби — з мінімальною правкою
   сигнатури виклику, без зміни поведінки, що перевіряється).

4. Тести (обов'язкові, це і є доказ фази):
   - dispatch: RunSpec з Account="" → у процесі НЕМАЄ CLAUDE_CONFIG_DIR (env точно як os.Environ()).
   - dispatch: RunSpec з Account="nabu-org" → процес бачить CLAUDE_CONFIG_DIR=<home>/.claude-nabu-org.
   - dispatch: сценарій worktree — Cwd вказує на каталог БЕЗ .claude/settings.local.json, а Account
     заповнений; перевір, що акаунт усе одно застосовано (це прямий тест на пастку A3).
   - verify: дзеркальний набір.
   - planning + provision: env резолвиться з cwd (з прив'язкою і без).
   - term: Start із непорожнім env доносить його до спавну; із порожнім — env не змінюється.
   Для перевірки env у dispatch/verify скористайся тим самим прийомом, що вже в runner_test.go: скрипт-
   заглушка замість claude, який друкує потрібну змінну у файл/stdout.

Верифікація (вивід — у звіт):
  cd tools/swarmery && go vet ./... && go test ./internal/dispatch/... ./internal/verify/... ./internal/planning/... ./internal/provision/... ./internal/term/... ./internal/claudeacct/...
Повний `make test` НЕ гейт (planrun TestHealStale зависає на dev — не наша регресія).

УВАГА: паралельні агенти в цьому ж чекауті. Стейдж лише свої файли поіменно, ніколи `git add -A`.

Коміт: `feat(swarmery): run spawned claude processes under the project's account`
Звіт назад: перелік змінених спавнів, вивід go test, і підтвердження, що для проєкту без прив'язки env
байт-у-байт дорівнює os.Environ().
```

---

## Acceptance criteria

- [x] `dispatch.RunSpec` і `verify.RunSpec` мають поле `Account`, заповнюване викликачем зі **шляху проєкту**, з коментарем про пастку worktree.
- [x] Усі п'ять спавнів задають `cmd.Env`: `dispatch/runner.go:126`, `verify/runner.go:110`, `planning/runner.go:98`, `provision/runner.go:58`, `term/session.go:360`.
- [x] Для проєкту **без** прив'язки env спавну байт-у-байт дорівнює `os.Environ()` (немає `CLAUDE_CONFIG_DIR`) — доведено тестом для dispatch і verify.
- [x] Для прив'язаного проєкту процес бачить `CLAUDE_CONFIG_DIR=<home>/.claude-<key>` — доведено тестом для dispatch і verify.
- [x] Є прямий тест на сценарій worktree: `Cwd` без `.claude/settings.local.json` + заповнений `Account` → акаунт застосовано.
- [x] `planning` і `provision` резолвлять акаунт із cwd, і в кожному з чотирьох місць є коментар, чому резолв саме такий.
- [x] `term.Manager.Start` приймає env і доносить його до PTY; наявні тести `internal/term` зелені.
- [x] `go vet ./...` і `go test` по всіх п'яти пакетах + `claudeacct` зелені.

---

## Completion Report

**Статус:** DONE_WITH_CONCERNS — усі 8 критеріїв виконано; два зауваження нижче.
**Виконано:** @implementation-agent, 2026-08-06. Коміту НЕМА — усе лишено незастейдженим для контролера.
**Worktree:** `/Volumes/Work/swarmery/.claude/worktrees/agent-acfba3c07777e7dfe`. База `8148a79` не містила
Фази 2, тож `claudeacct` внесено через `git checkout d29f3c5 -- …` як read-only контекст (не змінювався).

### Що зроблено — п'ять спавнів

| Місце | Новий рядок | Резолв |
|---|---|---|
| `internal/dispatch/runner.go:126` | `cmd.Env = append(os.Environ(), claudeacct.EnvForAccount(spec.Account)...)` | зі **spec** — `Cwd` це worktree |
| `internal/verify/runner.go:110` | те саме | зі **spec** — `Cwd` це worktree |
| `internal/planning/runner.go:98` | `cmd.Env = append(os.Environ(), claudeacct.EnvFor(spec.Cwd)...)` | з cwd — `Cwd` це САМ проєкт |
| `internal/provision/runner.go:58` | `cmd.Env = append(os.Environ(), acctEnv...)`, де `acctEnv = claudeacct.EnvFor(dir)` при `dir != ""` | з dir — `dir` це САМ проєкт |
| `internal/term/session.go:360` | `cmd.Env = ptyEnv(env)`, `ptyEnv(extra) = append(append(os.Environ(), "TERM=xterm-256color"), extra...)` | дельту дає хендлер |

У кожному з чотирьох runner-місць є коментар, ЧОМУ резолв саме такий — різниця worktree/проєкт видима читачеві.

Викликачі нового поля: `dispatch/service.go:729` (`claudeacct.Binding(c.ProjectPath)`, читається ОДИН раз
перед циклом стадій — усі стадії одного playbook належать одному проєкту), `verify/service.go:239`
(`claudeacct.Binding(tk.projectPath)`), `api/term.go:89` (`termMgr.Start(cwd, claudeacct.EnvFor(cwd), 0, 0)`).

`ptyStarter.start` і `Manager.Start` отримали параметр `env []string`; `osPTYStarter` складає env через
новий чистий хелпер `ptyEnv`, щоб властивість «nil-дельта ⇒ байт-у-байт як раніше» була тестованою без
запуску справжнього login-shell на справжньому PTY.

### Докази

- **«Нічого не зламали»** — доведено двічі для dispatch і verify (і дзеркально для planning/provision):
  (1) поелементне порівняння самого виразу спавну з `os.Environ()` у процесі тесту; (2) дитина друкує
  `${CLAUDE_CONFIG_DIR-__UNSET__}` (без двокрапки — «не задано» відрізняється від «порожнє»). Два способи
  тому, що shell-дитина сама додає `PWD`/`SHLVL`/`_`, тож повний env порівнюваний лише в процесі.
  Кожен тест спершу прибирає `CLAUDE_CONFIG_DIR` з env самого тесту, щоб оболонка розробника не дала
  фальшивого проходу.
- **Пастка A3** — прямий тест у dispatch і verify: спершу ПЕРЕДУМОВА (у cwd немає
  `.claude/settings.local.json` І `claudeacct.EnvFor(cwd)` повертає `nil`), потім перевірка, що акаунт усе
  одно застосовано. Якщо пастка колись зникне — тест впаде голосно, а не пройде з хибної причини.
- **Попередження рецензента Фази 2** враховано: «це дефолтний акаунт?» вирішується порівнянням КЛЮЧА, ніколи
  порожнім `ConfigDir`. Тести `…DefaultAccountKeyProducesNoDelta` фіксують `Account: "default"` → жодної
  змінної. Новий код `Account.ConfigDir` не читає взагалі.

### Тести (21 новий)

dispatch 5 · verify 5 · planning 3 · provision 4 · term 4.
Нові файли: `internal/{dispatch,verify,planning,provision}/runner_account_test.go`, `internal/term/env_test.go`.
Наявні 9 тестів `internal/term` лишились зеленими (правка лише сигнатури виклику, поведінка не змінена).

### Верифікація

```
go vet ./...                                  → exit 0
go test ./internal/dispatch/... ./internal/verify/... ./internal/planning/... \
        ./internal/provision/... ./internal/term/... ./internal/claudeacct/... -count=1
ok  …/internal/dispatch  5.701s      ok  …/internal/provision   2.413s
ok  …/internal/verify    4.315s      ok  …/internal/term        5.700s
ok  …/internal/planning  4.813s      ok  …/internal/claudeacct  1.029s
                                                                → exit 0
go test ./internal/api/...           ok  …/internal/api  40.271s
```
`make test` не запускався — `planrun TestHealStale` зависає на dev (відомо, не наша регресія).

### Відхилення

- **D1 — зачеплено `internal/api/term.go` (2 хунки)**, попри межу «api не твій». `Manager.Start` змінює
  сигнатуру, а `api/term.go:83` — її ЄДИНЕ нетестове місце виклику: без правки не компілюється, тобто
  `go vet ./...` (гейт) не пройшов би. Правка мінімальна: рядок імпорту + рядок виклику з коментарем.
- **D2** — `.gitignore` і `cmd/swarmery/main.go` показані як ` M`, `internal/claudeacct/` як `??`: це
  внесена Фаза 2, не змінювалась; після checkout усе розстейджено.

### Зауваження (не зроблено свідомо)

- **C1 — док-термінал у cwd-worktree досі йде під дефолтним акаунтом.** `resolveTermCwd` пропускає і шлях
  проєкту, і `worktree_path`; для другого файлу налаштувань немає, тож `EnvFor(cwd)` → `nil`. Це та сама
  пастка A3 на поверхні дока. Design фази прямо приписує хендлеру `EnvFor(cwd)`, тож реалізовано як
  написано. Закриття потребує пошуку worktree→проєкт у хендлері, тобто зміни в `internal/api`, забороненої
  цій фазі. `Manager.Start` приймає ДЕЛЬТУ, а не резолвить сам — саме щоб це чинилось у хендлері.
- **C2 — існують ще ЧОТИРИ спавни `claude` поза переліченими п'ятьма**, у жодного немає `cmd.Env`:
  `planrun/runner.go:148` і `phaserun/runner.go:130` (обидва працюють у WORKTREE — це рівно та сама пастка
  A3, найважливіше), `improve/runner.go:64`, `routines/runner.go:62`. Поза scope цієї фази — не чіпав.
  Варті окремої фази.

Повний звіт: `reports/phase-4-report.md`.

### Ревʼю контролера (після виконавця)

Незалежне ревʼю: **SPEC APPROVED / QUALITY APPROVED**, усі 8 критеріїв MET по коду. Додатково
перевірено те, чого не було в чек-листі:

- **env-інʼєкція через ключ акаунта** — неможлива: `ValidKey` відсікає `/`, `\`, `..`, ведучу крапку,
  пробіли і недруковані символи ще до будь-якого join; елементи `cmd.Env` — окремі рядки, шелу немає.
- **nil vs порожній слайс** — усі пʼять місць роблять `append(os.Environ(), delta...)`, а
  `append(s, nil...)` у Go —но-оп; запінено тестами байт-у-байт.
- **порядок append** — дельта додається ОСТАННЬОЮ, а `exec.Cmd.Env` бере останнє значення дубльованого
  ключа, тож прив'язка виграє над успадкованим; запінено `TestPtyEnvAppendsDeltaLast`.
- **гонки** — `go test -race` по dispatch/verify/term чистий.
- D1 (правка `api/term.go`) — JUSTIFIED: це єдине нетестове місце виклику `Manager.Start`, без нього
  `go vet ./...` (гейт фази) не проходить.
- Читання `Binding` один раз ДО циклу стадій — JUSTIFIED: перепривʼязка посеред ланцюга не може
  розколоти одну задачу між двома акаунтами.

**C1 і C2 підтверджені ревʼю як РЕАЛЬНІ прогалини, які НЕ блокують цю фазу** — вони в scope'і плану,
а не у виконанні: design фази прямо приписує хендлеру `EnvFor(cwd)`, а перелік із пʼяти спавнів —
це те, що перелічив сам план. Ревʼю окремо перевірило й підтвердило, що `planrun/runner.go:148` і
`phaserun/runner.go:130` справді не мають `cmd.Env` і справді працюють у worktree — тобто відтворюють
рівно ту пастку A3, заради якої існує ця фаза. Наслідок, який треба сказати чесно: **program-level
обіцянка README «запуск, породжений демоном для цього проєкту, виконується під його акаунтом» поки
НЕ виконана повністю** — DoD цієї фази виконано, обіцянка плану — ні. Обидва пункти винесені у
follow-up (див. `SUMMARY.md`); `planrun`/`phaserun` — найпріоритетніші.

**Коміт:** `c911e5c` — `feat(swarmery): run spawned claude processes under the project's account`.
