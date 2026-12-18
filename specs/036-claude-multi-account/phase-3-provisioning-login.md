# Фаза 3 — Заведення й логін другого акаунта (провіжинінг + API)

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` |
| **Branch** | `feat/claude-account-provisioning` |
| **Depends on** | Фаза 1 (вердикт спайка — гейт), Фаза 2 (`claudeacct`) |
| **Estimate** | 1.5 дня |

---

## Objective

Зробити так, щоб другий Claude-акаунт заводився **без ручного редагування файлів**: створити його
config dir, довести до залогіненого стану, і віддати дашборду чесний список акаунтів зі станом кожного.

## Гейт: вердикт Фази 1

Ця фаза має два взаємовиключні шляхи реалізації кроку «логін». **Перед стартом прочитати
`<task-dir>/research/credential-source-spike.md` і взяти звідти вердикт.**

- **ВАРІАНТ A — делегований логін** (CLI не читає файл у нестандартному config dir / читає ненадійно):
  swarmery **не пише жодного токена CLI**. `POST /api/accounts` створює каталог і повертає готову
  команду `CLAUDE_CONFIG_DIR=<dir> claude`, яку оператор запускає — у PTY-доці дашборда (Фаза 4 уже
  вміє задавати env сесії) або у власному терміналі. Стан «залогінено» визначається наявністю
  креденшела через `usage.LoadCredsFor` — тобто читанням, а не записом.
- **ВАРІАНТ B — матеріалізація** (CLI надійно читає `<CLAUDE_CONFIG_DIR>/.credentials.json`):
  логін робить наявний PKCE-флоу дашборда (`usage.StartLogin`/`CompleteLogin`), а swarmery додатково
  матеріалізує креденшел зі свого стора у config dir акаунта і оновлює його при ротації.

Спільна частина (робиться в обох варіантах) — провіжинінг, список акаунтів, видалення. Різниця
локалізована в одному місці, тому фаза не переписується наново залежно від вердикту.

## Design

### Спільне: провіжинінг config dir

Нова функція в `claudeacct` (`provision.go`):

```go
// Provision creates the config dir for a new account and returns it. It is
// deliberately minimal: an empty <dir>/projects is enough for the daemon's
// ingest glob to see the account (claudeacct.ProjectsRoots), and the CLI
// populates everything else on its first run there.
//
// Refuses an invalid key (ValidKey), refuses to touch ~/.claude (the default
// account is never "provisioned" — it already exists and is the operator's
// primary login), and is idempotent: an existing dir is success, not a conflict.
func Provision(key string) (Account, error)

// Remove deletes an account's config dir. Guarded the same way and NEVER
// applicable to the default account. This is the destructive operation of the
// feature, so it is explicit, never implied by a disconnect.
func Remove(key string) error
```

`Provision` створює `<dir>` з правами `0700` і `<dir>/projects` — далі config dir наповнює сам CLI.

> **Чому 0700:** config dir може отримати `.credentials.json`, тобто токен. Права мають бути такі самі,
> як у swarmery-стора (`usage/store.go`: `storeDirMode = 0o700`, `storeFileMode = 0o600`).

### Спільне: API акаунтів

Новий файл `tools/swarmery/internal/api/accounts.go`, маршрути реєструються в `internal/api/routes.go`
поруч із наявними usage-роутами (`routes.go:345-355`):

```
GET    /api/accounts                     → список акаунтів зі станом
POST   /api/accounts                     → {key} — провіжинінг нового config dir
DELETE /api/accounts/{account}           → видалення config dir (не дефолтного)
```

Кожен стейт-змінний маршрут іде під `requireLocalOrigin` — так само, як усі наявні
(`routes.go:353-355`). DTO:

```go
type accountDTO struct {
    Key        string `json:"key"`
    ConfigDir  string `json:"configDir"`
    IsDefault  bool   `json:"isDefault"`
    // Connected reports whether a credential resolves for this account —
    // usage.LoadCredsFor(ctx, Source{Key, ConfigDir}) returning nil error.
    // Deliberately NOT "has a file": on macOS the default account's credential
    // lives in the Keychain and has no file at all.
    Connected  bool   `json:"connected"`
    // Plan is the subscription tier when known (Creds.RateLimitTier), "" otherwise.
    Plan       string `json:"plan"`
    // Ingested reports whether the daemon is actually watching this account's
    // transcripts — i.e. its projects root is in the live ingest roots. An
    // account provisioned after the daemon started is NOT ingested until a
    // restart, and hiding that would make its sessions silently invisible.
    Ingested   bool   `json:"ingested"`
    // Projects lists project paths currently bound to this account.
    Projects   []string `json:"projects"`
}
```

**Жодне поле не несе токена.** Обов'язковий тест-двійник наявного
`TestUsageLoginResponsesCarryNoSecrets` (`internal/api/usage_login_test.go`) для нових ендпойнтів.

`SWARMERY_USAGE_OAUTH=0` має вимикати `Connected`-резолв так само, як вимикає наявний читальний шлях
(`usage.ErrDisabled`) — стан просто стає «невідомо», а не помилка.

### Спільне: прив'язка проєкту через API

Розширити наявний per-project контур (той самий стиль, що `internal/api/project_plugins.go`):

```
GET  /api/projects/{id}/account   → {account, configDir, effective, source}
PUT  /api/projects/{id}/account   → {account} — записує через claudeacct.SetBinding
```

`effective` — акаунт, під яким проєкт **фактично** піде (прив'язаний або `default`); `source` — `"binding"`
або `"default"`. UI (Фаза 7) показує обидва, бо «нічого не обрано» і «обрано дефолт» виглядають однаково,
а означають різне для майбутніх змін дефолту.

PUT відхиляє акаунт, якого немає в `Discover()` — інакше можна прив'язати проєкт до неіснуючого config
dir і отримати мовчазний фолбек на дефолт при кожному запуску.

### ВАРІАНТ A: делегований логін

`POST /api/accounts` повертає додатково:

```go
type provisionResultDTO struct {
    Account     accountDTO `json:"account"`
    // LoginCommand is what the operator must run to finish: the CLI's own login
    // in this account's config dir. We hand over the exact command instead of
    // performing it, because the spike showed the CLI owns this credential and a
    // second writer would be unsafe (see plan A5).
    LoginCommand string `json:"loginCommand"` // CLAUDE_CONFIG_DIR=<dir> claude
}
```

Дашборд (Фаза 7) або показує цю команду з кнопкою «копіювати», або відкриває PTY-сесію дока з уже
виставленим env — Фаза 4 додає таку можливість, і тут вона перевикористовується.

### ВАРІАНТ B: матеріалізація

Додати в `internal/usage` (де вже живе стор і власність над `FromStore`-креденшелом):

```go
// MaterializeTo writes the swarmery-owned credential for account into the CLI's
// own file inside dir, in the exact shape parseCreds reads. Only ever called for
// a NON-default account whose config dir swarmery provisioned itself, and only
// when the phase-1 spike proved the CLI reads that file — see the spike report.
//
// Atomic (same temp-file-then-rename discipline as writeStoredCreds) and 0600.
func MaterializeTo(account, dir string) error
```

Викликається після успішного `CompleteLogin` і після кожної ротації refresh-токена для
`FromStore`-креденшела. Політику з `creds.go:249-279` треба **оновити текстом у коментарі**: вона
перестає бути безумовною і стає «ми не пишемо у стор CLI для акаунтів, які створив не ти» — з
посиланням на звіт спайка.

### Ingest нового акаунта

`claudeacct.ProjectsRoots()` (Фаза 2) уже підхоплює `~/.claude-<key>/projects` глобом — але тільки
при `SWARMERY_PROJECTS_ROOTS=auto` і **тільки на старті демона** (`cmd/swarmery/main.go:225`).
Тому:

- `accountDTO.Ingested` чесно показує, що акаунт ще не спостерігається;
- відповідь `POST /api/accounts` містить підказку, що потрібен рестарт демона (`make install` / launchctl),
  якщо `Ingested == false`.

Гарячого переприкріплення ingest-рутів у цій фазі **не робимо** — це окремий, ризикованіший рефактор
пайплайна; чесна індикація дешевша і не бреше.

---

## Copy-paste промпт для агента-виконавця

```
Repo: /Volumes/Work/swarmery
Branch: створи feat/claude-account-provisioning від гілки Фази 2 (feat/claudeacct-core), а не від main

ПЕРЕД СТАРТОМ: прочитай вердикт спайка у
  /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/06/claude-multi-account/research/credential-source-spike.md
Він визначає, який із двох шляхів кроку «логін» ти реалізуєш (ВАРІАНТ A або ВАРІАНТ B). Якщо звіту
немає — ЗУПИНИСЬ і повідом: Фаза 1 не виконана, ця фаза без неї не має права писати креденшели.

Читати ПЕРШИМ ділом:
  - tools/swarmery/internal/claudeacct/*                  — API з Фази 2
  - tools/swarmery/internal/api/usage_login.go             — еталон: як зроблені login-ендпойнти, pendingLogins,
                                                             requireLocalOrigin, гарантія «жодних секретів у відповіді»
  - tools/swarmery/internal/api/usage_login_test.go        — TestUsageLoginResponsesCarryNoSecrets (двійник обов'язковий)
  - tools/swarmery/internal/api/usage.go:120-160           — accountsFromRoots: як сьогодні будується список акаунтів
  - tools/swarmery/internal/api/routes.go:336-360          — де реєструються usage-роути і як накладається requireLocalOrigin
  - tools/swarmery/internal/api/project_plugins.go:1-60    — еталон per-project ендпойнта (GET/PUT, canWrite)
  - tools/swarmery/internal/usage/store.go                 — права 0700/0600, атомарний запис, safeAccountKey
  - tools/swarmery/internal/usage/creds.go:96-150,249-279  — LoadCredsFor і діюча політика невтручання

Завдання:

1. claudeacct/provision.go: Provision(key) (Account, error) і Remove(key) error.
   Provision створює <configDir> з 0700 і <configDir>/projects; ідемпотентний (існуючий каталог — успіх);
   відхиляє невалідний ключ (ValidKey) і будь-яку спробу зачепити дефолтний акаунт / ~/.claude.
   Remove ніколи не застосовний до дефолтного акаунта. Тести на обидва — на t.TempDir().

2. internal/api/accounts.go + реєстрація в routes.go поруч із usage-роутами:
     GET    /api/accounts
     POST   /api/accounts              (requireLocalOrigin)
     DELETE /api/accounts/{account}    (requireLocalOrigin)
   DTO: key, configDir, isDefault, connected, plan, ingested, projects.
   connected = usage.LoadCredsFor(ctx, usage.Source{Account:key, ConfigDir:dir}) без помилки — НЕ «є файл»
   (у дефолтного акаунта на macOS файлу немає взагалі, він у Keychain).
   ingested = чи projects-root цього акаунта є серед живих ingest-рутів демона; якщо ні — у відповіді
   POST додай підказку, що потрібен рестарт демона.
   plan = Creds.RateLimitTier, якщо відомий.
   При SWARMERY_USAGE_OAUTH=0 connected стає «невідомо», а не помилка (звір із usage.ErrDisabled).
   ЖОДНЕ поле не несе токена; додай тест-двійник TestUsageLoginResponsesCarryNoSecrets для цих роутів.

3. Per-project прив'язка:
     GET /api/projects/{id}/account  → {account, configDir, effective, source}
     PUT /api/projects/{id}/account  → {account}  (requireLocalOrigin)
   PUT пише через claudeacct.SetBinding і ВІДХИЛЯЄ акаунт, якого немає в Discover() (400) — інакше
   проєкт можна прив'язати до неіснуючого config dir і мовчки падати на дефолт при кожному запуску.
   Порожній account очищає прив'язку. source = "binding" | "default".

4. Крок «логін» — рівно один із двох, за вердиктом спайка:
   ВАРІАНТ A: POST /api/accounts додатково повертає loginCommand = "CLAUDE_CONFIG_DIR=<dir> claude".
              НЕ писати жодних токенів CLI. Наявний PKCE-флоу не чіпати.
   ВАРІАНТ B: додай usage.MaterializeTo(account, dir) — атомарний запис (temp+rename, 0600) креденшела
              зі стора swarmery у <dir>/.credentials.json у тій самій формі, яку читає parseCreds.
              Викликай після успішного CompleteLogin і після кожної ротації refresh-токена для
              FromStore-креденшела. ОНОВИ коментар політики в creds.go:249-279, пояснивши, що саме
              спайк дозволив, із посиланням на звіт.

5. Тести API — за зразком наявних httptest-тестів у internal/api (usage_test.go, usage_login_test.go,
   project_plugins_config_test.go). Покрий: список акаунтів на порожній і на мультиакаунтній машині,
   провіжинінг + ідемпотентність, відмову на невалідному ключі, відмову DELETE для дефолтного акаунта,
   PUT прив'язки на неіснуючий акаунт → 400, очистку прив'язки, requireLocalOrigin на всіх трьох
   стейт-змінних роутах, і «у відповідях немає секретів».

Верифікація (вивід — у звіт):
  cd tools/swarmery && go vet ./... && go test ./internal/api/... ./internal/claudeacct/... ./internal/usage/...
Повний `make test` НЕ гейт (planrun TestHealStale зависає на dev — не наша регресія).

УВАГА: паралельні агенти в цьому ж чекауті. Стейдж лише свої файли поіменно, ніколи `git add -A`.

Коміт: `feat(swarmery): provision and manage Claude accounts from the dashboard API`
Звіт назад: який ВАРІАНТ реалізовано і за яким рядком звіту спайка, перелік маршрутів, вивід go test.
```

---

## Acceptance criteria

- [x] Перед реалізацією прочитано звіт спайка; у Completion Report названо обраний ВАРІАНТ і цитату-підставу зі звіту.
- [x] `claudeacct.Provision` створює `<configDir>` (0700) і `<configDir>/projects`, ідемпотентний, відхиляє невалідний ключ і дефолтний акаунт — доведено тестами.
- [x] `claudeacct.Remove` ніколи не застосовний до дефолтного акаунта — доведено тестом.
- [x] `GET /api/accounts` повертає список із `connected`, `plan`, `ingested`, `projects`; `connected` рахується через `usage.LoadCredsFor`, а не через наявність файлу.
- [x] `ingested == false` для щойно заведеного акаунта, і відповідь `POST` містить підказку про рестарт демона.
- [x] `POST`/`DELETE /api/accounts` і `PUT /api/projects/{id}/account` захищені `requireLocalOrigin`.
- [x] `PUT /api/projects/{id}/account` відхиляє акаунт, якого немає в `Discover()` (400); порожнє значення очищає прив'язку.
- [x] `GET /api/projects/{id}/account` розрізняє `source: "binding"` і `source: "default"`.
- [x] Тест-двійник `TestUsageLoginResponsesCarryNoSecrets` покриває нові ендпойнти і зелений.
- [x] `SWARMERY_USAGE_OAUTH=0` не ламає `GET /api/accounts` — `connected` стає невідомим, а не помилкою.
- [x] **ВАРІАНТ A:** жодного запису в `.credentials.json` — доведено відсутністю такого коду і тестом, що `Provision` створює лише каталоги. **ВАРІАНТ B:** `usage.MaterializeTo` пише атомарно з правами 0600, викликається після `CompleteLogin` і після ротації, коментар політики в `creds.go` оновлено з посиланням на спайк.
- [x] `~/.claude/.credentials.json` і Keychain-айтем дефолтного акаунта не читаються на запис і не змінюються жодним новим кодом.
- [x] `go vet ./...` і `go test ./internal/api/... ./internal/claudeacct/... ./internal/usage/...` зелені.

---

## Completion Report

**Статус:** DONE · 2026-08-06 · worktree `/Volumes/Work/swarmery/.claude/worktrees/agent-a1b3e0a6b3f432e4d`
(гілка `swarm/plan-181`). Коміт НЕ зроблено — leaf-executor, дерево залишено брудним.
Розгорнутий звіт: `reports/phase-3-report.md`.

### Обраний шлях

**ВАРІАНТ A (делегований логін)** — за §ВЕРДИКТ звіту спайка:

> Джерело 3 […] показує однозначно: непорожній `CLAUDE_CONFIG_DIR` без власного keychain-айтема чи
> `.credentials.json` дає провал автентифікації, БЕЗ фолбеку на дефолтний акаунт. […] навіть якби
> swarmery матеріалізувала `<CLAUDE_CONFIG_DIR>/.credentials.json` (VARIANT B), файл працював би лише
> до першого успішного запису CLI в keychain.

Отже: `usage.MaterializeTo` не створено, `.credentials.json` не пишеться ніде, наявний PKCE-флоу і
політика `creds.go:249-279` не змінювались. `POST /api/accounts` віддає
`loginCommand = "CLAUDE_CONFIG_DIR=<dir> claude"`.

### Що зроблено

- `internal/claudeacct/provision.go` (207) — `Provision`/`Remove`, ідемпотентні, 0700, спільний
  `provisionTarget` із трьома незалежними guard-ами дефолтного акаунта; метод `Account.ProjectsRoot()`.
- `internal/api/accounts.go` (460) — 5 маршрутів, `accountDTO`, делегований `loginCommand`, чесний
  `ingested` + `hint` про рестарт демона.
- `internal/api/routes.go` (+14) — реєстрація поруч із usage-роутами.
- Тести: `provision_test.go` (260) + `accounts_test.go` (777), 42 кейси, 0 skip.

### Маршрути

```
GET    /api/accounts                 · POST /api/accounts              (requireLocalOrigin)
DELETE /api/accounts/{account}       (requireLocalOrigin)
GET    /api/projects/{id}/account    · PUT  /api/projects/{id}/account (requireLocalOrigin)
```

### Верифікація

```
go vet ./...                                                              exit 0
go test -count=1 ./internal/api/... ./internal/claudeacct/... ./internal/usage/...
ok  …/internal/api        27.852s      ok  …/internal/claudeacct   0.736s
ok  …/internal/usage       1.203s      exit 0
```

Покриття: `api` 79.3%, `claudeacct` 87.1% (гейт CI — 70%). `gofmt -l` порожньо.
Тести перевірені мутаційно: зняття guard-ів дефолтного акаунта дає реальне видалення
`~/.claude/.credentials.json`, і тест це ловить (мутації відкочені).

### Відхилення

`connected` типізовано `*bool` (`true|false|null`), бо критерій вимагає третій стан «невідомо» для
`SWARMERY_USAGE_OAUTH=0`; дефолтний акаунт завжди присутній у списку; `DELETE` додатково повертає
`danglingBindings`; `PUT` не вимагає `SWARMERY_ONBOARD_ROOTS` (ціль запису береться з таблиці
`projects`, файл — машинно-локальний `settings.local.json`). Повний перелік із обґрунтуваннями —
у `reports/phase-3-report.md`.

### Відкладено

Гаряче переприкріплення ingest-рутів — свідомо поза межами (замість нього чесний `ingested:false`).
Читання Keychain не-дефолтного акаунта за суфіксованою схемою — follow-up зі спайка; поки що на macOS
`connected` для не-дефолтного акаунта = `false`, доки оператор не під'єднає його наявним PKCE-флоу.

### Ревʼю контролера (після виконавця)

Незалежне ревʼю: **SPEC APPROVED / QUALITY APPROVED**, усі 13 критеріїв MET, перевірені по коду
(не зі слів виконавця). ВАРІАНТ A підтверджено грепом: `MaterializeTo` — нуль входжень,
`creds.go` узагалі не в changeset'і, `TestProvisionWritesOnlyDirectories` доводить, що config dir
містить рівно `[projects]`.

**Одне IMPORTANT-зауваження виправлено окремим раундом** (`accounts.go`, `accounts_test.go`):
коментар, що пояснював відсутність гейту `SWARMERY_ONBOARD_ROOTS` на `PUT /api/projects/{id}/account`,
спирався на слабкий аргумент «шлях приходить із таблиці `projects`, отже не від атакувальника».
Аргумент хибний як розрізнення: `putProjectConfig` резолвить ціль так само і гейт усе одно має.
Справжня причина (A2) — файл машинно-локальний і gitignored, тоді як гейт захищає СПІЛЬНІ файли репо.
Коментар переписано так, щоб він називав справжню причину, явно застерігав не переносити слабкий
аргумент на інші роути, і визнавав наслідок: `ingest`/`wsingest` вставляють рядок у `projects` для
БУДЬ-ЯКОГО шляху, де бачили транскрипт, тож PUT може створити `.claude/settings.local.json` у каталозі,
який ніколи явно не онбордили. Поведінку **не змінювали** (гейт не додано — так рекомендувало ревʼю),
натомість її запінено тестом `TestProjectAccountBindsAnUnOnboardedProject`.

Решта зауважень — MINOR: три guard-и дефолтного акаунта корельовані (жоден не вбивається мутацією
поодинці — це defense-in-depth під майбутні рефактори, не баг); TOCTOU між `Discover()` і
`SetBinding`/`Remove` — знехтуваний для локального однокористувацького інструмента за `requireLocalOrigin`.

**Коміт:** `55cff38` — `feat(swarmery): provision and manage Claude accounts from the dashboard API`.
Верифікація на звіреному дереві контролера: `go vet ./...` exit 0; `go test ./internal/api/...
./internal/claudeacct/... ./internal/usage/...` — усе `ok`.
