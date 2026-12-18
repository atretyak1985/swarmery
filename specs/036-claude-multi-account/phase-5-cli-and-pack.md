# Фаза 5 — CLI `swarmery account` + маркетплейсний `accounts-pack`

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` |
| **Branch** | `feat/accounts-pack` |
| **Depends on** | Фаза 2 (`claudeacct`), Фаза 3 (провіжинінг/логін) |
| **Estimate** | 1.5 дня |

---

## Objective

Дати оператору перемикання акаунта **у власному терміналі** — через явну обгортку і через прозору
shell-функцію — і маркетплейсну поверхню (`/account`), як і було сформульовано в задачі.

Розподіл за D5: **логіка — у Go-CLI**, `bash` — тонкий шар над ним.

## Design

### Частина 1 — підкоманда `swarmery account`

`cmd/swarmery/main.go` уже диспетчеризує підкоманди плоским `switch` (`main.go:85-135`:
`ingest`, `serve`, `console`, `hook`, `hooks`, `onboard`, `attach`, …). Додаємо `account` у той самий switch;
реалізація — новий файл `cmd/swarmery/account.go`, який **лише парсить аргументи і форматує вивід**,
а всю роботу делегує `internal/claudeacct` (це важливо: `cmd/swarmery` виключений із coverage-гейту
`swarmery-ci.yml`, тож логіка там була б непокритою).

```
swarmery account list                 # усі акаунти: ключ, config dir, дефолтний?, залогінений?, план
swarmery account which [--path DIR]   # який акаунт діє для проєкту (і звідки: binding | default)
swarmery account use <key> [--path DIR]   # записати прив'язку (claudeacct.SetBinding)
swarmery account clear [--path DIR]       # прибрати прив'язку
swarmery account env [--path DIR]         # надрукувати env-рядок: CLAUDE_CONFIG_DIR=… або нічого
swarmery account exec [--path DIR] -- <cmd…>  # виконати команду під акаунтом проєкту
```

`--path` за замовчуванням `$PWD`. `account env` — це те, на чому тримаються обидві shell-поверхні:
воно друкує **нуль або один** рядок і нічого більше, тож `eval "$(swarmery account env)"` безпечний.

`account list` не показує токенів — лише `connected: yes/no` (через `usage.LoadCredsFor`, як у Фазі 3).

Важливо: `account which|use|clear|env|exec` **не звертаються до демона взагалі** — читають/пишуть файл
напряму. Демон може бути вимкнений, а термінал має працювати.

### Частина 2 — пак `accounts-pack`

Новий каталог `plugins/accounts-pack/`:

```
plugins/accounts-pack/
  .claude-plugin/plugin.json          # name, description, version 0.1.0, author (як у graphify-pack)
  commands/account.md                 # /account — список, поточний, перемикання
  bin/claude-account.sh               # обгортка: exec під акаунтом проєкту
  bin/install-shell-function.sh       # ставить/знімає shell-функцію в профілі
  hooks/hooks.json                    # SessionStart → warn-wrong-account.sh (див. Фазу 6)
  hooks/warn-wrong-account.sh         # реалізується у Фазі 6; тут — лише каркас із коректним exit 0
  README.md                           # що вмикає пак, чого він вимагає (бінарник swarmery)
```

Запис у `.claude-plugin/marketplace.json` (масив `plugins`), у тій самій формі, що інші паки:

```json
{
  "name": "accounts-pack",
  "source": "./plugins/accounts-pack",
  "description": "Multi-account pack: bind a project to one of several Claude Code accounts and run every session under it — /account, a shell wrapper, an optional shell function, and a wrong-account warning. Opt-in; requires the swarmery CLI."
}
```

#### `bin/claude-account.sh`

```bash
#!/usr/bin/env bash
# Run claude under the account bound to this project.
#
# Thin by design: every decision lives in `swarmery account`, so the shell
# surface and the daemon can never disagree about which account a project uses.
set -euo pipefail

if ! command -v swarmery >/dev/null 2>&1; then
  # Honest degradation beats a silent default: without the CLI we cannot know
  # the binding, so say so and run the default account rather than pretending.
  echo "accounts-pack: swarmery CLI not found — running under the default account" >&2
  exec claude "$@"
fi

exec swarmery account exec --path "${CLAUDE_PROJECT_DIR:-$PWD}" -- claude "$@"
```

#### `bin/install-shell-function.sh`

Ставить у профіль (`~/.zshrc` / `~/.bashrc`) блок між маркерами — за тим самим принципом ідемпотентної
хірургії, що `internal/hookcfg`: маркер, `.bak`, повторний запуск не дублює, `--uninstall` знімає рівно
свій блок.

```bash
# >>> swarmery accounts-pack >>>
claude() {
  if command -v swarmery >/dev/null 2>&1; then
    local env_line; env_line="$(swarmery account env 2>/dev/null || true)"
    if [ -n "$env_line" ]; then
      env "$env_line" command claude "$@"; return
    fi
  fi
  command claude "$@"
}
# <<< swarmery accounts-pack <<<
```

Дві властивості, без яких цього ставити не можна:
- **`command claude`**, а не `claude` — інакше нескінченна рекурсія функції;
- **тихий фолбек**: немає `swarmery`, немає прив'язки, або команда впала → звичайний `claude`, без
  жодного шуму в кожному запуску.

Скрипт **не редагує профіль сам по собі при встановленні пака** — тільки за явним запуском оператором
(`/account setup-shell`). Пак, що мовчки править `~/.zshrc`, — це не те, на що підписуються, вмикаючи пак.

#### `commands/account.md`

Команда `/account`: показує список акаунтів і поточний ефективний, перемикає (`/account use <key>`),
ставить/знімає shell-функцію (`/account setup-shell` / `--uninstall`). Тіло команди — виклики
`swarmery account …`, без власної логіки.

### Нейтральність і CI

Пак потрапляє під `plugins/**`, тобто під усі маркетплейсні гейти (`.github/workflows/ci.yml`):
валідність JSON, `bash -n`, `shellcheck -S error`, і `scripts/scan-flavor.sh` → «✓ clean».
У текстах пака — жодних брендів і жодної доменної лексики; «Claude Code» і «swarmery» тут легітимні
(це інструмент і сам фреймворк), назв компаній/репозиторіїв/регіонів — немає.

---

## Copy-paste промпт для агента-виконавця

```
Repo: /Volumes/Work/swarmery
Branch: створи feat/accounts-pack від гілки Фази 3 (feat/claude-account-provisioning)

Читати ПЕРШИМ ділом:
  - tools/swarmery/cmd/swarmery/main.go:80-140        — плоский switch підкоманд, куди додається "account"
  - tools/swarmery/internal/claudeacct/*              — уся логіка вже там (Фази 2-3)
  - plugins/graphify-pack/.claude-plugin/plugin.json  — форма маніфесту пака
  - .claude-plugin/marketplace.json                   — форма запису пака в масиві plugins
  - plugins/core/bin/agent-work.sh                    — стиль bash у цьому репо (set -euo pipefail, guard'и)
  - tools/swarmery/internal/hookcfg/hookcfg.go        — еталон ідемпотентної хірургії з маркером і .bak
  - CLAUDE.md, docs/NEUTRALITY.md, docs/EXTENDING.md  — hard rules маркетплейсу

Завдання:

1. cmd/swarmery/account.go + гілка "account" у switch main.go. Підкоманди:
     list | which | use <key> | clear | env | exec -- <cmd…>
   Спільний прапорець --path (default $PWD). УСЯ логіка — виклики internal/claudeacct (+ usage.LoadCredsFor
   для стану connected у `list`); у cmd/ лише парсинг і форматування, бо cmd/swarmery виключений із
   coverage-гейту.
   `account env` друкує РІВНО нуль або один рядок виду CLAUDE_CONFIG_DIR=<dir> — на цьому тримаються обидві
   shell-поверхні, тож жодного зайвого виводу в stdout (діагностика — у stderr).
   `account exec` додає env і робить exec; ненульовий код виходу дитини — код виходу swarmery.
   which|use|clear|env|exec НЕ звертаються до демона (термінал має працювати з вимкненим демоном).
   `list` не друкує токенів — лише ключ, config dir, isDefault, connected, plan.

2. Створи пак plugins/accounts-pack/:
   .claude-plugin/plugin.json (name accounts-pack, version 0.1.0, author як у graphify-pack),
   commands/account.md, bin/claude-account.sh, bin/install-shell-function.sh, hooks/hooks.json,
   hooks/warn-wrong-account.sh (КАРКАС: читає stdin, нічого не робить, exit 0 — наповнення у Фазі 6),
   README.md.
   Додай запис пака в .claude-plugin/marketplace.json.

3. bin/claude-account.sh — тонкий: exec swarmery account exec --path "${CLAUDE_PROJECT_DIR:-$PWD}" -- claude "$@".
   Без swarmery в PATH: одне попередження в stderr і exec claude "$@" (чесна деградація, не тихий дефолт).

4. bin/install-shell-function.sh — ставить у ~/.zshrc або ~/.bashrc блок між маркерами
   "# >>> swarmery accounts-pack >>>" / "# <<< swarmery accounts-pack <<<": ідемпотентно (повторний запуск
   не дублює), з .bak перед першим записом, з --uninstall, що знімає рівно свій блок.
   Усередині функції ОБОВ'ЯЗКОВО `command claude`, інакше рекурсія. Фолбек тихий: немає swarmery / немає
   прив'язки / помилка → звичайний claude без жодного шуму.
   Профіль редагується ТІЛЬКИ за явним запуском оператора, ніколи автоматично при вмиканні пака.

5. commands/account.md — /account: список і поточний ефективний акаунт, /account use <key>,
   /account setup-shell [--uninstall]. Тіло — виклики swarmery account, без власної логіки.

Верифікація (вивід — у звіт), це локальний еквівалент маркетплейсного CI:
  node -e "JSON.parse(require('fs').readFileSync('.claude-plugin/marketplace.json'))"
  node -e "JSON.parse(require('fs').readFileSync('plugins/accounts-pack/.claude-plugin/plugin.json'))"
  node -e "JSON.parse(require('fs').readFileSync('plugins/accounts-pack/hooks/hooks.json'))"
  find plugins/accounts-pack -name '*.sh' -exec bash -n {} \;
  find plugins/accounts-pack -name '*.sh' -print0 | xargs -0 shellcheck -S error
  bash scripts/scan-flavor.sh          # МУСИТЬ бути "✓ clean"
  cd tools/swarmery && go vet ./... && go build ./... && go test ./internal/claudeacct/... ./cmd/swarmery/...
Ручна перевірка (вклади вивід у звіт):
  cd tools/swarmery && go run ./cmd/swarmery account list
  go run ./cmd/swarmery account which --path /Volumes/Work/swarmery
  go run ./cmd/swarmery account env  --path /Volumes/Work/swarmery     # без прив'язки — порожньо

УВАГА: паралельні агенти в цьому ж чекауті. Стейдж лише свої файли поіменно, ніколи `git add -A`.

Коміт: `feat(accounts-pack): add the multi-account terminal surface and swarmery account CLI`
Звіт назад: перелік файлів пака, вивід усіх перевірок CI, і підтвердження, що scan-flavor «✓ clean».
```

---

## Acceptance criteria

- [x] `swarmery account list|which|use|clear|env|exec` працюють; уся логіка — в `internal/claudeacct`, у `cmd/swarmery/account.go` лише парсинг і вивід.
- [x] `swarmery account env` друкує рівно нуль або один рядок; для непов'язаного проєкту — нуль (перевірено вручну, вивід у звіті).
- [x] `swarmery account exec` повертає код виходу дочірнього процесу.
- [x] `which|use|clear|env|exec` працюють при **вимкненому** демоні (жодного HTTP-виклику в коді цих гілок).
- [x] `swarmery account list` не друкує токенів — лише ключ, config dir, `isDefault`, `connected`, `plan`.
- [x] Пак `plugins/accounts-pack/` створений із `plugin.json` (version `0.1.0`), `commands/account.md`, `bin/claude-account.sh`, `bin/install-shell-function.sh`, `hooks/hooks.json`, каркасом `hooks/warn-wrong-account.sh`, `README.md`.
- [x] Пак доданий у `.claude-plugin/marketplace.json`; обидва JSON валідні.
- [x] `claude-account.sh` без `swarmery` у PATH попереджає в stderr і запускає звичайний `claude` (чесна деградація).
- [x] `install-shell-function.sh` ідемпотентний, робить `.bak`, має `--uninstall`, і функція всередині використовує `command claude` (немає рекурсії) — перевірено запуском двічі підряд.
- [x] Профіль оператора не редагується автоматично при вмиканні пака — тільки за явним запуском.
- [x] `bash -n` і `shellcheck -S error` по всіх скриптах пака чисті.
- [x] `bash scripts/scan-flavor.sh` → «✓ clean».
- [x] `go vet ./... && go build ./... && go test ./internal/claudeacct/... ./cmd/swarmery/...` зелені.

---

## Completion Report

**Статус:** усі 13 критеріїв виконані. Код не закомічений (гілку і коміт веде контролер).
Повний звіт з дослівним виводом усіх перевірок — `reports/phase-5-report.md`.

### Що зроблено

**Go-CLI.** Новий `tools/swarmery/cmd/swarmery/account.go` — увесь `account`-контур
(`list | which | use <key> | clear | env | exec -- <cmd…>`) зі спільним `--path` (default `$PWD`).
У `cmd/` — лише парсинг і форматування; рішення делеговані `internal/claudeacct`, стан
`connected`/`plan` — `usage.LoadCredsFor` (RAW `rateLimitTier`, як у `api.accountRow`, щоб CLI і
дашборд не розійшлися). У `cmd/swarmery/main.go` додано рівно один case: `account`. Новий
`cmd/swarmery/account_cli_test.go` фіксує контракти виводу (герметично, з тимчасовим `$HOME`).

`env` друкує рівно нуль або один рядок — на цьому тримаються обидві shell-поверхні; діагностика
йде в stderr. `exec` — `syscall.Exec`, тож код виходу дитини є кодом виходу swarmery (виміряно: 7).
`which|use|clear|env|exec` не мають у коді жодного HTTP — термінал працює з вимкненим демоном.

**Пак `plugins/accounts-pack/`** (7 файлів): `plugin.json` (0.1.0), `README.md`,
`commands/account.md`, `bin/claude-account.sh`, `bin/install-shell-function.sh`, `hooks/hooks.json`,
каркас `hooks/warn-wrong-account.sh` (читає stdin, exit 0 — наповнення у Фазі 6). Запис пака
доданий у `.claude-plugin/marketplace.json`.

### Перевірки

Обидва JSON пака і marketplace — валідні. `bash -n` і `shellcheck -S error` чисті (і на дефолтній
суворості теж). `bash scripts/scan-flavor.sh` → «✓ clean». `go vet ./...`, `go build ./...`,
`go test ./internal/claudeacct/... ./cmd/swarmery/...` — зелені. Додатково пройдені гейти, яких не
було в списку фази: `scripts/check-plugin-requirements.sh` та всі чотири `scripts/tests/*.sh`.
Ручні прогони (вивід у звіті): `list`, `which` для зв'язаного і незв'язаного проєкту, `env`
(0 рядків без прив'язки, 1 з нею), `exec` з кодом 7, деградація `claude-account.sh` без `swarmery`,
і `install-shell-function.sh` двічі поспіль проти **тимчасового** профілю (ідемпотентно, `.bak` =
оригінал, `--uninstall` повертає файл байт-у-байт).

### Відхилення

1. **Сніпет shell-функції з §Design не працює** — `env "$env_line" command claude "$@"`: `env`
   запускає бінарник, а `command` — вбудована команда шела, тож на macOS це падає з
   `env: command: No such file or directory` при кожному виклику. Замість нього — префіксне
   присвоєння `CLAUDE_CONFIG_DIR="${line#CLAUDE_CONFIG_DIR=}" command claude "$@"` під `case`-гардом:
   портативно для bash і zsh, без рекурсії, з тихим фолбеком, і шлях із пробілом виживає (виміряно
   в обох шелах). Через це `account env` друкує рядок **сирим**, без shell-квотингу: його
   справжній споживач — присвоєння, а не `eval`.
2. **`accountsForList()` живе в `cmd/`, не в `claudeacct`** — це `Discover()` з гарантованим
   дефолтним акаунтом, дослівна копія `api.accountsForList` (`internal/api/accounts.go:160`).
   Без неї `list` ховав би основний логін оператора. `internal/` для цієї фази заморожений;
   пропозиція на майбутнє — підняти в `claudeacct.DiscoverWithDefault()` і викликати з обох
   поверхонь.
3. **`swarmery help` не згадує `account`** — брифінг дозволив у `main.go` правити лише гілку
   switch, а текст довідки живе у `usage()` поза нею. `swarmery account -h` повний.

Додатково (не в §Design, але вимагалося брифом або випливало з дисципліни хірургії):
`--profile` / `SWARMERY_ACCOUNTS_PROFILE` як шов для тестування проти тимчасового файлу, `--status`,
відмова редагувати профіль із незбалансованими маркерами, і запис **через** наявний шлях
(`cat >`), а не `mv` — бо dotfile часто є симлінком у dotfiles-репозиторій.

### Ревʼю контролера (після виконавця) — раунд 1: NEEDS CHANGES, раунд 2: APPROVED

Перше незалежне ревʼю дало **NEEDS CHANGES** через один реальний дефект, який виконавець не помітив, —
і це рівно той клас збою, заради якого існує вся фіча.

**Дефект: `account exec` дублював ключ env і мовчки програвав.** Було
`syscall.Exec(bin, argv, append(os.Environ(), claudeacct.EnvFor(dir)...))`. Якщо шел викликача вже
експортував `CLAUDE_CONFIG_DIR`, масив envp містив цей ключ ДВІЧІ. На відміну від `exec.Cmd.Env`
(Go документує last-wins і нормалізує масив перед спавном — саме тому пʼять спавнів Фази 4 коректні),
сирий `execve(2)` не нормалізує нічого: він копіює масив у дитину як є, а `getenv(3)` повертає ПЕРШЕ
збігання. Тобто застаріле значення вигравало:

```
CLAUDE_CONFIG_DIR=/old/leftover swarmery account exec --path <проєкт-привʼязаний-до-work> -- printenv CLAUDE_CONFIG_DIR
→ /old/leftover        # команда пішла НЕ ПІД ТИМ акаунтом, і жодного сигналу про це
```

Виправлено помічником `mergeEnv(base, overrides)`, який спершу прибирає з base кожен запис, чиє ІМʼЯ
задає override, і лише тоді доклеює override — тож кожен перевизначений ключ у масиві рівно один.
Порожній `overrides` повертає `base` без змін (зберігає властивість байт-у-байт passthrough).
Тест `TestAccountExecOverridesAStaleConfigDirFromTheCallersShell` ре-екзекає тестовий бінарник через
СПРАВЖНІЙ `syscall.Exec` у `/usr/bin/printenv` — саме `getenv(3)`-споживача, а не шел-білтин, бо шел
перебудовує власну таблицю змінних і замаскував би баг. Ревʼюер незалежно відкотив фікс у копії дерева
і підтвердив, що тест справді падає на регресії — тобто це сторож, а не декорація.

**Друге виправлення:** `swarmery help` тепер перелічує `account` (раніше підкоманда була невидима в
`usage()`, бо бриф виконавця обмежував правки `main.go` лише гілкою switch).

**Виправлення протоколу — хибне твердження виконавця.** У звіті виконавця сказано, що снippet плану
`env "$env_line" command claude "$@"` «не може працювати, бо `command` — це шел-білтин без бінарника».
Ревʼюер це перевірив і **спростував**: на macOS існує стоковий `/usr/bin/command` (sh-обгортка), і
снippet плану відпрацьовує з exit 0 у bash і zsh, зокрема зі шляхом із пробілом. Заміну лишаємо —
але з правильним обґрунтуванням: вона не залежить від недокументованого Apple-специфічного бінарника
в `$PATH` (на Linux або при звуженому `$PATH` його може не бути) і не платить зайвим fork/exec.
Перевірено end-to-end у bash і zsh: без рекурсії, з тихим фолбеком, зі шляхом із пробілом.

**Прийнято з follow-up:** `accountsForList()` — 12-рядкова копія `api.accountsForList` у `cmd/`, куди
логіка потрапила лише тому, що `internal/` був заморожений для цієї фази. Гілка «синтетичний дефолт»
не покрита тестом узагалі — тобто саме той непокритий код у `cmd/`, від якого застерігає D5. Винести в
`claudeacct.DiscoverWithDefault()` і перевести `internal/api` на неї (див. `SUMMARY.md`).

**Коміт:** `5513549`. Гейти на звіреному дереві контролера: `scan-flavor` → «✓ clean»,
`shellcheck -S error` тихо, `bash -n` чисто, три JSON валідні, `go vet`/`go build` OK,
`go test ./cmd/swarmery/... ./internal/claudeacct/... ./internal/api/...` — усе `ok`, `gofmt -l` порожньо.
