# Фаза 2 — Ядро: пакет `claudeacct` (виявлення акаунтів + прив'язка проєкту)

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` |
| **Branch** | `feat/claudeacct-core` |
| **Depends on** | — (стартує паралельно з Фазою 1) |
| **Estimate** | 1 день |

---

## Objective

Один Go-пакет, який відповідає на три питання і є **єдиним** їх джерелом для всіх наступних фаз:

1. Які Claude-акаунти є на цій машині? (ключ + config dir)
2. Який акаунт прив'язаний до цього проєкту?
3. Який env треба додати процесу, щоб він пішов під цим акаунтом?

Без нього кожна наступна фаза винайде свій резолв — і вони розійдуться.

## Design

### Новий пакет `tools/swarmery/internal/claudeacct`

Файл `claudeacct.go`:

```go
// Package claudeacct is the single source of truth for "which Claude Code
// account does this project run under".
//
// Accounts are keyed exactly as ingest.AccountFor keys a transcript, and an
// account's config dir is the directory that key was derived from — there is no
// second naming scheme by design: usage quota (usage.Source), ingested sessions
// (sessions.account) and spawned processes (CLAUDE_CONFIG_DIR) must agree on the
// key or the operator sees three different truths.
//
// The DEFAULT account is deliberately env-LESS: it lives in ~/.claude, which is
// where the CLI looks with no CLAUDE_CONFIG_DIR set, so binding a project to it
// must produce an empty env delta rather than an explicit variable. That keeps
// "no binding" and "bound to default" byte-identical to today's behaviour.
package claudeacct

// Account is one Claude Code subscription installed on this machine.
type Account struct {
    Key       string // ingest.AccountFor key: "default", "nabu-org", …
    ConfigDir string // ~/.claude for default, ~/.claude-<key> otherwise
    IsDefault bool
}

// Discover lists the accounts that physically exist under $HOME, in stable
// (sorted) order. It is the SAME glob cmd/swarmery/main.go already used to build
// the ingest roots — moved here so the daemon and the CLI cannot disagree about
// what accounts exist.
func Discover() []Account

// ConfigDirFor maps a key to its config dir WITHOUT touching the filesystem, so
// callers can build an env for an account that is being provisioned.
func ConfigDirFor(key string) (string, error)

// ValidKey reports whether key is usable as a config-dir suffix and as a store
// file name. Mirrors usage.safeAccountKey plus a charset restriction: the key
// becomes a directory name under $HOME, so it is validated, never trusted.
func ValidKey(key string) bool
```

Файл `binding.go`:

```go
// BindingFile is the per-project, NOT-shared settings file the binding lives in.
// It is the same tier internal/hookcfg writes to (D2 there): machine-local,
// gitignored, never carrying a decision that belongs to the whole team. Two
// engineers on one repo legitimately have different Claude accounts.
const BindingFile = ".claude/settings.local.json"

// bindingKey is the namespaced key inside that file:
//   { "swarmery": { "claudeAccount": "nabu-org" } }
// A namespace of our own, because the file's other keys belong to Claude Code's
// own settings schema and must not be shadowed.

// Binding returns the account key bound to projectPath, or "" when the project
// has no binding. A missing or malformed file is NOT an error: an unmanaged or
// hand-broken settings file must mean "default account", never a failed spawn.
func Binding(projectPath string) string

// SetBinding writes the binding, following internal/hookcfg's surgery rules
// verbatim: read-modify-write through map[string]any so every foreign key
// survives, abort WITHOUT writing on unparseable JSON, copy to .bak before the
// first write, and be idempotent (a second identical call produces no diff).
// An empty account clears the binding (and prunes the empty "swarmery" object).
func SetBinding(projectPath, account string) error

// EnvFor is what a spawner actually needs: the env DELTA for this project, to be
// appended to os.Environ(). Returns nil for an unbound project and for the
// default account — see the package doc for why that must stay empty.
func EnvFor(projectPath string) []string

// EnvForAccount is EnvFor when the caller already resolved the key. Dispatch and
// verify MUST use this one: they run in a worktree whose path has no project
// settings file, so resolving from cwd there would silently yield the default
// account (see plan A3).
func EnvForAccount(key string) []string
```

### Перенесення глобу з `cmd/swarmery/main.go`

`globClaudeProjectsRoots()` (`cmd/swarmery/main.go:257`) уже робить рівно те виявлення, що нам треба:
глобить `~/.claude*/projects`, лишає тільки існуючі каталоги, повертає стабільно відсортовано.
Переносимо його реалізацію в `claudeacct` (як `Discover` + `ProjectsRoots`), а `main.go` починає
викликати пакет. Причина не дублювати: `cmd/swarmery` **виключений із coverage-гейту**
(`swarmery-ci.yml`), тобто логіка, що там лишиться, залишиться без покриття; у `internal/claudeacct`
вона покривається.

Поведінка `defaultProjectsRoots()` (env `SWARMERY_PROJECTS_ROOTS` / `SWARMERY_PROJECTS_ROOT` / `auto`)
**не змінюється** — існуючі тести `cmd/swarmery/projects_roots_test.go` мають лишитись зеленими без правок.

### `.gitignore`

`.claude/settings.local.json` у цьому репо не трекається, але в `.gitignore` явно не перелічений
(там лише `.claude/settings.local.json.bak`, рядок 29). Додати рядок `.claude/settings.local.json`
поруч. Це не косметика: D4 обіцяє «персональний вибір не тече в репо», і зараз ця обіцянка тримається
на випадковості.

### Тести (`claudeacct_test.go`, `binding_test.go`)

Обов'язковий мінімум — усе на `t.TempDir()`, жоден тест не читає реальний `$HOME`:

- `Discover` знаходить `default` + кілька `~/.claude-<key>`, сортовано, ігнорує файли й каталоги без `projects/`.
- `ConfigDirFor("default")` → `~/.claude`; `ConfigDirFor("nabu-org")` → `~/.claude-nabu-org`.
- `ValidKey` відхиляє `..`, `a/b`, `.hidden`, порожній рядок, а також ключ із пробілом.
- `Binding` на відсутньому файлі → `""`; на битому JSON → `""` (і **не** помилка).
- `SetBinding` зберігає чужі ключі (`permissions`, `hooks`, `enabledPlugins`) байт-у-байт.
- `SetBinding` на битому JSON → помилка **і файл не змінено**.
- `SetBinding` двічі з тим самим значенням → байтово ідентичний файл (ідемпотентність).
- `SetBinding` створює `.bak` перед першим записом.
- `SetBinding(path, "")` прибирає ключ і порожній об'єкт `swarmery`.
- `EnvFor` для непов'язаного проєкту → `nil`; для `default` → `nil`; для `nabu-org` → рівно один елемент `CLAUDE_CONFIG_DIR=<dir>`.
- `EnvForAccount("")` → `nil` (щоб виклик із порожнім полем `RunSpec` був безпечним).

---

## Copy-paste промпт для агента-виконавця

```
Repo: /Volumes/Work/swarmery
Branch: створи feat/claudeacct-core від актуального main (git fetch && git switch -c feat/claudeacct-core origin/main)

Читати ПЕРШИМ ділом:
  - tools/swarmery/internal/ingest/account.go            — правило ключа акаунта (AccountFor), DefaultAccount
  - tools/swarmery/cmd/swarmery/main.go:225-275          — defaultProjectsRoots + globClaudeProjectsRoots
  - tools/swarmery/cmd/swarmery/projects_roots_test.go   — контракт, який НЕ можна зламати
  - tools/swarmery/internal/hookcfg/hookcfg.go           — ЕТАЛОН хірургії над .claude/settings.local.json
                                                           (read-modify-write через map[string]any, .bak,
                                                            ідемпотентність, аборт на битому JSON)
  - tools/swarmery/internal/usage/store.go:80-110        — safeAccountKey: як валідується ключ акаунта
  - tools/swarmery/internal/usage/creds.go:76-136        — Source{Account,ConfigDir} і чому порожній ConfigDir
                                                           означає дефолтний акаунт

Завдання:

1. Створи пакет tools/swarmery/internal/claudeacct з файлами claudeacct.go і binding.go і API:
     type Account struct { Key, ConfigDir string; IsDefault bool }
     func Discover() []Account
     func ProjectsRoots() []string        // те, що сьогодні повертає globClaudeProjectsRoots
     func ConfigDirFor(key string) (string, error)
     func ValidKey(key string) bool
     const BindingFile = ".claude/settings.local.json"
     func Binding(projectPath string) string
     func SetBinding(projectPath, account string) error
     func EnvFor(projectPath string) []string
     func EnvForAccount(key string) []string
   Ключі акаунтів виводь ТИМ САМИМ правилом, що ingest.AccountFor — імпортуй ingest, не переписуй правило.
   Дефолтний акаунт МУСИТЬ давати порожній env (nil), а не CLAUDE_CONFIG_DIR=~/.claude: інакше «немає
   прив'язки» і «прив'язано до дефолту» перестануть бути байт-у-байт однаковими.
   ValidKey валідує ключ як ім'я каталогу під $HOME (без /, \, .., без ведучої крапки, без пробілів).

2. Перенеси реалізацію globClaudeProjectsRoots із cmd/swarmery/main.go у claudeacct.ProjectsRoots і зроби
   так, щоб main.go викликав пакет. Поведінка defaultProjectsRoots (env SWARMERY_PROJECTS_ROOTS /
   SWARMERY_PROJECTS_ROOT / значення "auto") НЕ змінюється — cmd/swarmery/projects_roots_test.go має
   лишитись зеленим БЕЗ правок тесту.

3. SetBinding копіює правила internal/hookcfg дослівно: read-modify-write через map[string]any (чужі
   ключі виживають), аборт БЕЗ запису на непарсибельному JSON, .bak перед першим записом, ідемпотентність.
   Форма ключа: {"swarmery": {"claudeAccount": "<key>"}}. Порожній account прибирає ключ і порожній
   об'єкт "swarmery".

4. Binding НЕ повертає помилку: відсутній або битий файл → "" (дефолтний акаунт). Тихий спавн під
   дефолтом кращий за впалий спавн.

5. Додай у /Volumes/Work/swarmery/.gitignore рядок `.claude/settings.local.json` (поруч із наявним
   `.claude/settings.local.json.bak`, рядок 29).

6. Тести claudeacct_test.go + binding_test.go, усе на t.TempDir(), жоден тест не читає реальний $HOME
   (для Discover винеси базовий каталог у package-var-сім, як це зроблено з usage.securityBin/storeDirEnv).
   Покрий щонайменше: Discover (сортування, ігнор каталогів без projects/), ConfigDirFor для default і
   не-default, ValidKey (.., a/b, .hidden, "", ключ із пробілом), Binding на відсутньому і на битому
   файлі, SetBinding (збереження чужих ключів permissions/hooks/enabledPlugins, аборт на битому JSON без
   зміни файлу, ідемпотентність байт-у-байт, створення .bak, очистка порожнього ключа), EnvFor (nil для
   непов'язаного, nil для default, рівно один елемент для не-default), EnvForAccount("") → nil.

Верифікація (виконати і вкласти вивід у звіт):
  cd tools/swarmery && go vet ./... && go test ./internal/claudeacct/... ./cmd/swarmery/... ./internal/hookcfg/...
  cd tools/swarmery && go test ./internal/ingest/...
  gofmt -l tools/swarmery/internal/claudeacct   # має бути порожньо
Повний `make test` НЕ є гейтом: на dev відомо зависає planrun TestHealStale — це не наша регресія.

УВАГА: у цьому чекауті паралельно працюють інші агенти. Стейдж ЛИШЕ свої файли поіменно
(tools/swarmery/internal/claudeacct/*, tools/swarmery/cmd/swarmery/main.go, .gitignore) — ніколи `git add -A`.

Коміт: `feat(swarmery): add claudeacct — account discovery and per-project binding`
Звіт назад: список файлів, вивід go test, і підтвердження, що projects_roots_test.go не правився.
```

---

## Acceptance criteria

- [x] Пакет `tools/swarmery/internal/claudeacct` існує і експортує `Account`, `Discover`, `ProjectsRoots`, `ConfigDirFor`, `ValidKey`, `BindingFile`, `Binding`, `SetBinding`, `EnvFor`, `EnvForAccount`.
- [x] Ключі акаунтів виводяться через `ingest.AccountFor` (імпорт, не копія правила).
- [x] `EnvFor` для проєкту без прив'язки і для акаунта `default` повертає `nil` — доведено тестом.
- [x] `globClaudeProjectsRoots` перенесено з `cmd/swarmery/main.go` у пакет; `cmd/swarmery/projects_roots_test.go` зелений **без правок самого тесту**.
- [x] `SetBinding` зберігає чужі ключі (`permissions`, `hooks`, `enabledPlugins`) — доведено тестом.
- [x] `SetBinding` на непарсибельному JSON повертає помилку і **не змінює файл** — доведено тестом.
- [x] `SetBinding` ідемпотентний (другий однаковий виклик → байтово той самий файл) і створює `.bak` перед першим записом — доведено тестами.
- [x] `Binding` на відсутньому і на битому файлі повертає `""` без помилки — доведено тестом.
- [x] `.gitignore` містить `.claude/settings.local.json`.
- [x] Жоден тест пакета не читає реальний `$HOME` (усе через `t.TempDir()` і тест-сім).
- [x] `go vet ./...` і `go test ./internal/claudeacct/... ./cmd/swarmery/... ./internal/hookcfg/... ./internal/ingest/...` зелені; `gofmt -l` по новому пакету порожній.

---

## Completion Report

**Статус:** DONE (усі 11 критеріїв відмічено). Виконано `@implementation-agent`, 2026-08-06.
Дерево залишено брудним і незастейдженим — коміт за контролером.

### Що зроблено

Створено `tools/swarmery/internal/claudeacct` — єдине джерело правди про акаунт проєкту.

| Файл | LOC | Що там |
|---|---|---|
| `internal/claudeacct/claudeacct.go` | 153 | `Account`, `Discover`, `ProjectsRoots`, `ConfigDirFor`, `ValidKey`, сім `userHomeDir` |
| `internal/claudeacct/binding.go` | 183 | `BindingFile`, `Binding`, `SetBinding`, `EnvFor`, `EnvForAccount` + хірургія над settings |
| `internal/claudeacct/claudeacct_test.go` | 184 | 12 тестів: discovery, dedupe, mapping, ValidKey |
| `internal/claudeacct/binding_test.go` | 375 | 15 тестів: Binding, SetBinding, Env* |
| `cmd/swarmery/main.go` | +1/−20 | глоб видалено, виклик `claudeacct.ProjectsRoots()` |
| `.gitignore` | +1 | `.claude/settings.local.json` (рядок 29) |

`cmd/swarmery/projects_roots_test.go` **не правився** (0 рядків diff) і зелений.

### Верифікація

```
go vet ./...                                  → exit 0
go test ./internal/claudeacct/...             → ok      90.9% coverage
go test ./cmd/swarmery/...                    → ok      1.200s
go test ./internal/hookcfg/...                → ok      1.353s
go test ./internal/ingest/...                 → ok      5.275s
gofmt -l internal/claudeacct                  → (порожньо)
```

27 тестів пакета, усі зелені. Додатково (не гейт, регресія суміжних пакетів):
`./internal/api/...` `./internal/usage/...` `./internal/dispatch/...` → ok.
Покриття 90.9% — вище CI-гейту 70%, у який новий пакет потрапляє.

**Мутаційна перевірка головного інваріанта.** Щоб довести, що тест не декоративний,
guard `key == ingest.DefaultAccount` у `EnvForAccount` було тимчасово зламано —
`TestEnvForUnboundAndDefaultAreBothNil` впав із
`EnvFor(default) = [CLAUDE_CONFIG_DIR=<home>/.claude], want nil`. Мутацію відкочено,
тести знову зелені. Інваріант «default → порожня дельта» тепер справді під тестом.

### Рішення, які довелося ухвалити (не були в дизайні дослівно)

1. **`EnvForAccount` спершу питає `Discover`, і лише потім `ConfigDirFor`.** Дизайн описував
   `ConfigDirFor` як чисте відображення `key → ~/.claude-<key>`. Але правило `ingest.AccountFor`
   не є ін'єктивним: каталог `~/.claude.work` (крапка, не дефіс) теж дає ключ `work`. Чисте
   відображення відправило б CLI у `~/.claude-work` — неіснуючий, розлогінений каталог, тобто
   рівно той «тихий не той акаунт», якого фаза боїться. Тому: якщо акаунт існує — беремо його
   справжній каталог; якщо ні — канонічний (кейс провіженінгу з Фази 3). Покрито двома тестами.
2. **`Binding` валідує значення через `ValidKey`.** Рукописне `"claudeAccount": "../../etc"`
   тепер читається як `""` (дефолт), а не як ключ, що йде у `filepath.Join`. Узгоджено з уже
   ухваленим «битий файл → дефолт, не помилка».
3. **`SetBinding` не переформатовує файл, якщо нічого не змінює.** Повторний виклик з тим самим
   значенням і очищення неприв'язаного проєкту виходять до запису. Ідемпотентність таким чином
   тримається на рівні map, а байтове порівняння `hookcfg` лишилось як другий бар'єр.
4. **`Discover` дедуплікує ключі** (перший у сортованому порядку виграє) — як
   `api.accountsFromRoots`, щоб дві картки не претендували на одну підписку.
5. **`Account.ConfigDir` заповнений і для `default`** (`~/.claude`), на відміну від
   `usage.Source.ConfigDir`, який для дефолту навмисне порожній. Різниця задокументована в коді,
   щоб наступний читач їх не «вирівняв»: у `usage` порожнє значення вмикає легасі-ланцюг
   резолву, тут поле суто описове.

### Відхилення від інструкції

Роботу виконано у ворктрі **`/Volumes/Work/swarmery/.claude/worktrees/agent-a50502e476050965c`**
(гілка `worktree-agent-a50502e476050965c`, база 8148a79), а не в
`~/.swarmery/worktrees/-Volumes-Work-swarmery/plan-181`: гардрейл ізоляції відхиляє будь-яку
операцію проти іншого чекауту. База та сама, файли ті самі — контролеру треба забирати diff
саме з цього шляху.

### Не зроблено / далі

- Нічого з фази не пропущено.
- Свідомо **не** чіпав `api.accountsFromRoots` і `usage.Source`: злиття їх на `claudeacct` —
  окремий крок наступних фаз, тут це був би вихід за межі.
- `make test` не ганявся цілком: `planrun TestHealStale` відомо зависає на dev (не регресія).
