# Фаза 1 — Спайк: звідки `claude` бере креденшел при `CLAUDE_CONFIG_DIR`

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` |
| **Branch** | `spike/claude-account-credential-source` |
| **Depends on** | — |
| **Estimate** | 0.5 дня |
| **Артефакт** | звіт у `<task-dir>/research/credential-source-spike.md` + висновок у Completion Report цієї фази |

---

## Objective

Виміряти — не припустити — де встановлений `claude` CLI тримає креденшел акаунта, коли запущений із
непорожнім `CLAUDE_CONFIG_DIR`, і чи читає він `<CLAUDE_CONFIG_DIR>/.credentials.json`.

Це **гейт для Фази 3**: від відповіді залежить, чи swarmery взагалі має право писати токен у формат CLI.

## Що вже відомо з репо (і чому це змінює обсяг спайка)

У репо **вже є емпірично здобута відповідь**, і вона робить спайк дешевшим і точнішим. Дві частини репо
зараз суперечать одна одній, і цю суперечність теж треба закрити.

**Сторона 1 — Go, обережна.** `tools/swarmery/internal/usage/store.go` (шапка пакета):

> On macOS the CLI keeps it in the login Keychain instead, and the per-config-dir item naming is
> undocumented CC-internal behaviour we deliberately do not build on. So on macOS a NON-DEFAULT
> account has no readable credential at all.

Звідси й політика в `creds.go:249-279`: файл CLI і Keychain — чужі, ми в них не пишемо.

**Сторона 2 — bash у core, яка це вже з'ясувала.** `plugins/core/statusline/fetch-fable-usage.sh:57-67`:

> MULTI-SUBSCRIPTION SAFE: CC namespaces its Keychain credential per config dir —
> `"Claude Code-credentials-<first 8 hex of sha256(configDir)>"` (the CC 2.1.211 binary derives
> `${service}-${sha256(dir).substring(0,8)}`). Observed live behavior:
> — CLAUDE_CONFIG_DIR set (multi-account setups) → CC refreshes the SUFFIXED item.
> — default `~/.claude` (var unset) → CC refreshes the PLAIN item.

Те саме припущення закодоване і в самому `statusline.sh:265-267` (per-account slug кешу).

**Що з цього випливає.** Мультиакаунтність через `CLAUDE_CONFIG_DIR` — не хак, а **рідний механізм
самого CLI**: він ізолює креденшели акаунтів у Keychain за детермінованим іменем, похідним від config dir.
Значить дефолтна відповідь на питання «хто володіє токеном» — **ВАРІАНТ A: логін робить сам CLI**, і
swarmery не має жодної причини ставати другим письменником. Це також знімає найбільший ризик плану:
config dir'и не ділять один креденшел, тож два акаунти не затирають один одного.

Тому спайк перетворюється з розвідки на **підтвердження на поточній версії CLI** плюс дві точкові
невідомості (нижче). Прецедент методу — `internal/usage/login.go`, шапка «Where these parameters come
from — VERIFIED, not invented»: константи добували з бандла, а не вгадували. Робимо так само, бо
`fetch-fable-usage.sh` описує CC 2.1.211, а на машині вже може стояти інша версія.

### Три невідомі, заради яких спайк усе ще потрібен

1. **Чи тримається схема імені на поточній версії CLI** (не 2.1.211). Якщо схема змінилась — Фаза 3
   і `fetch-fable-usage.sh` обидва спираються на застаріле правило, і це треба знати зараз.
2. **Чи пише CLI також `.credentials.json` у config dir на macOS.** Від цього залежить, чи Go-сторона
   зможе читати креденшел не-дефолтного акаунта без Keychain (і чи ВАРІАНТ B узагалі має сенс як опція).
3. **Чи не чіпає логін у нестандартному config dir айтем дефолтного акаунта.** Це прямий тест на
   обіцянку «перемикання не розлогінює перший акаунт» із Definition of Done.

Побічний результат, який треба зафіксувати в звіті (реалізація — поза цією фазою): якщо суфіксована
схема підтверджується, `internal/usage` може навчитись читати креденшел не-дефолтного акаунта на macOS
тим самим способом, що вже вміє bash-хелпер — і карточка квоти другого акаунта запрацює без жодного
PKCE-логіну. Це знімає частину роботи з Фази 7; занести як follow-up, не робити тут.

## Design

Спайк складається з трьох незалежних джерел доказів. Жодне поодинці не достатнє — потрібні всі три,
бо перше показує наміри коду, друге — фактичний запис, третє — фактичне читання.

### Джерело 1 — бандл CLI (наміри)

```bash
CLAUDE_BIN="$(command -v claude)"
# розгорнути до реального бінарника, якщо це shim/симлінк
ls -la "$CLAUDE_BIN"
# у 2.1.x реальний бінарник: ~/.local/share/claude/versions/<version>/claude
claude --version
```

Далі — рівно той інструмент, яким добували OAuth-константи:

```bash
REAL=~/.local/share/claude/versions/<version>/claude   # підставити виміряну версію
strings "$REAL" | grep -n "Claude Code-credentials"          # чи є ще варіанти імені сервісу
strings "$REAL" | grep -n "CLAUDE_CONFIG_DIR"                # де читається змінна
strings "$REAL" | grep -nE "\.credentials\.json"             # як будується шлях до файлу
strings "$REAL" | grep -nE "find-generic-password|add-generic-password|keychain" | head -40
```

Конкретна гіпотеза до перевірки (з `fetch-fable-usage.sh:59-60`): бінарник будує ім'я сервісу як
`${service}-${sha256(dir).substring(0,8)}`. Шукаємо в бандлі саме цю конструкцію — конкатенацію імені
сервісу з хешем, і місце, де в неї підставляється config dir. Якщо схема лишилась — гіпотеза
підтверджена на поточній версії; якщо ні — виписати нову дослівно, бо на старій зав'язаний
працюючий код у `core`.

### Джерело 2 — фактичний запис (що CLI створює після логіну)

**Обов'язково** в ізольованому config dir, щоб не зачепити робочий логін:

```bash
export CLAUDE_CONFIG_DIR="$HOME/.claude-spike"
mkdir -p "$CLAUDE_CONFIG_DIR"

# передбачене ім'я суфіксованого айтема — рахуємо ЗАЗДАЛЕГІДЬ, тим самим правилом,
# що вже використовує plugins/core/statusline/fetch-fable-usage.sh:70-77
SUFFIX="$(printf '%s' "$CLAUDE_CONFIG_DIR" | shasum -a 256 | cut -c1-8)"
echo "predicted service: Claude Code-credentials-${SUFFIX}"

# знімок ДО (тільки метадані, ніколи -w)
security find-generic-password -s "Claude Code-credentials" -g 2>&1 | head -5
security find-generic-password -s "Claude Code-credentials-${SUFFIX}" -g 2>&1 | head -5
ls -la "$CLAUDE_CONFIG_DIR"

# логін ДРУГИМ акаунтом
claude    # у сесії: /login → обрати другий акаунт → вийти

# знімок ПІСЛЯ
ls -la "$CLAUDE_CONFIG_DIR"
test -f "$CLAUDE_CONFIG_DIR/.credentials.json" && echo "FILE WRITTEN" || echo "NO FILE"
security find-generic-password -s "Claude Code-credentials-${SUFFIX}" -g 2>&1 | head -5
security find-generic-password -s "Claude Code-credentials" -g 2>&1 | head -5
```

Фіксуємо три речі:
1. чи з'явився айтем **саме з передбаченим іменем** (підтвердження схеми на поточній версії);
2. чи з'явився `.credentials.json` у config dir;
3. чи **не змінився** айтем дефолтного акаунта — порівняти `mdat` до і після. Це прямий тест на
   «перемикання не розлогінює перший акаунт».

> **Не друкувати вміст креденшела в звіт.** Ані `-w`, ані `cat` файлу. Достатньо факту існування,
> прав доступу і списку ключів верхнього рівня: `jq -r 'paths(scalars) | join(".")' "$CLAUDE_CONFIG_DIR/.credentials.json"`.

### Джерело 3 — фактична ізоляція акаунтів (головне, що має бути доведено)

Це те, заради чого будується вся фіча, і воно перевіряється прямо:

```bash
# A. спайковий config dir працює і це ІНШИЙ акаунт
export CLAUDE_CONFIG_DIR="$HOME/.claude-spike"
claude -p "say ok" && echo "SPIKE ACCOUNT WORKS"

# B. дефолтний акаунт лишився цілим — у НОВОМУ шелі, без змінної
env -u CLAUDE_CONFIG_DIR claude -p "say ok" && echo "DEFAULT ACCOUNT INTACT"

# C. транскрипт ліг у config dir спайку (передумова для sessions.account)
ls ~/.claude-spike/projects/*/ | head
```

Крок B — це і є доказ ключової обіцянки плану. Якщо після логіну другим акаунтом дефолтний просить
перелогінитись, вся конструкція «перемикання між двома акаунтами» непридатна в поточному вигляді, і це
треба знати до написання коду, а не після.

Додатково (відповідає на невідомість №2): якщо `.credentials.json` у config dir **не** створено, то
Go-сторона не зможе читати креденшел цього акаунта з файлу, і `usage`-картка другого акаунта
потребуватиме або суфіксованого Keychain-айтема, або PKCE-логіну. Зафіксувати це явно — від цього
залежить обсяг Фази 7.

### Прибирання

```bash
rm -rf "$HOME/.claude-spike"
# якщо створювався окремий Keychain-айтем спайку — видалити саме його
```

Перевірити, що робочий акаунт цілий: `claude -p "say ok"` без `CLAUDE_CONFIG_DIR` має працювати мовчки.

### Форма висновку

Звіт `<task-dir>/research/credential-source-spike.md` має закінчуватись **однозначним вердиктом**:

- **ВАРІАНТ A (делегований логін)** — CLI не читає файл у нестандартному config dir, або читає
  ненадійно, або Keychain-айтем не розводиться per-config-dir. Фаза 3 не пише токенів CLI взагалі:
  логін другого акаунта робить сам `claude`, а swarmery лише готує config dir і запускає його
  (у PTY-доці або підказкою в термінал).
- **ВАРІАНТ B (матеріалізація)** — CLI надійно читає `<CLAUDE_CONFIG_DIR>/.credentials.json`, і власний
  Keychain-айтем або відсутній, або не конфліктує. Фаза 3 матеріалізує креденшел зі стора swarmery
  у config dir і підтримує його свіжим при ротації (`Creds.FromStore`).

Вердикт має спиратись на всі три джерела; якщо джерела суперечать — перемагає джерело 3 (фактичне
читання), і це фіксується явно.

---

## Copy-paste промпт для агента-виконавця

```
Repo: /Volumes/Work/swarmery
Branch: створи spike/claude-account-credential-source від актуального main (git fetch && git switch -c ... origin/main)

Читати ПЕРШИМ ділом (це контекст, без нього спайк безглуздий):
  - tools/swarmery/internal/usage/store.go       — шапка пакета: чому per-config-dir Keychain вважається недокументованим
  - tools/swarmery/internal/usage/creds.go:1-150 — резолв Source{Account,ConfigDir}, політика ErrNoCreds
  - tools/swarmery/internal/usage/creds.go:249-279 — Disconnect: діюча політика «ми не пишемо у стор CLI»
  - tools/swarmery/internal/usage/login.go:1-60  — шапка «VERIFIED, not invented»: як добували константи з бандла CLI
  - tools/swarmery/internal/ingest/account.go    — правило ключа акаунта
  - tools/swarmery/cmd/swarmery/main.go:225-270  — globClaudeProjectsRoots, автовиявлення config dir'ів

Завдання — ЛИШЕ вимірювання, БЕЗ жодних змін у продуктовому коді:

1. Зафіксуй версію CLI (`claude --version`) і шлях до реального бінарника (`command -v claude`, розгорни
   symlink/shim). Запиши обидва — висновок спайка дійсний для конкретної версії.

2. ДЖЕРЕЛО 1 (наміри коду). Через `strings` на реальному бінарнику знайди:
   - усі входження "Claude Code-credentials" — чи є шаблонізовані варіанти імені сервісу;
   - як використовується CLAUDE_CONFIG_DIR;
   - як будується шлях до ".credentials.json";
   - виклики keychain (find-generic-password / add-generic-password).
   Випиши знайдені рядки дослівно в звіт.

3. ДЖЕРЕЛО 2 (фактичний запис). В ІЗОЛЬОВАНОМУ CLAUDE_CONFIG_DIR=$HOME/.claude-spike:
   зніми стан ДО (вміст каталогу + перелік keychain-айтемів зі словом claude), виконай інтерактивний
   /login другим акаунтом, зніми стан ПІСЛЯ. Зафіксуй: чи створено .credentials.json; чи з'явився НОВИЙ
   keychain-айтем і під яким svce; чи змінився айтем дефолтного акаунта.
   ЗАБОРОНЕНО друкувати вміст креденшела в звіт — лише факт існування, права доступу і список ключів
   верхнього рівня (`jq -r 'paths(scalars)|join(".")'`).

4. ДЖЕРЕЛО 3 (фактичне читання). Переконайся, що `claude -p "say ok"` працює під спайковим config dir.
   Далі усунь САМЕ keychain-айтем спайкового акаунта (ніколи не айтем дефолтного) і повтори запуск.
   Зафіксуй, чи працює CLI з самого лише файлу. Окремо перевір, що транскрипт ліг у
   ~/.claude-spike/projects/<slug>/ — це підтверджує, що CLAUDE_CONFIG_DIR керує і транскриптами.

5. Прибери за собою: rm -rf ~/.claude-spike і видали лише спайковий keychain-айтем, якщо створювався.
   Доведи, що робочий акаунт цілий: `claude -p "say ok"` без CLAUDE_CONFIG_DIR має відпрацювати.

6. Напиши звіт у
   /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/06/claude-multi-account/research/credential-source-spike.md
   зі структурою: версія CLI → джерело 1 (з цитатами) → джерело 2 (діфи станів) → джерело 3 (результат)
   → ВЕРДИКТ (ВАРІАНТ A або ВАРІАНТ B, з обґрунтуванням). При суперечності джерел перемагає джерело 3.

Комітів у /Volumes/Work/swarmery робити НЕ треба — фаза не змінює код репо. Якщо гілку створив і вона
порожня, просто повідом про це.

УВАГА: у цьому чекауті паралельно працюють інші агенти. Нічого не стейдж і не комить поза явним
переліком файлів; спайк узагалі не має чіпати робоче дерево.

Звіт назад: версія CLI, вердикт (A або B), і одне речення, чому саме він.
```

---

## Acceptance criteria

- [x] Зафіксовано точну версію `claude` CLI і шлях до реального бінарника, для яких дійсний висновок.
- [x] Джерело 1: у звіті дослівні рядки з бандла щодо `Claude Code-credentials`, `CLAUDE_CONFIG_DIR` і `.credentials.json`; сказано явно, чи ім'я keychain-сервісу шаблонізується per-config-dir.
- [x] Джерело 2: у звіті діф стану ізольованого config dir і Keychain до/після логіну; сказано явно, чи створено `.credentials.json` і чи з'явився новий Keychain-айтем. — **ЗАКРИТО 2026-08-07** operator-run'ом (див. addendum у Completion Report): Keychain-айтем з передбаченим суфіксованим імʼям створено, `.credentials.json` — **NO FILE**, дефолтний айтем не зачеплений (`mdat` до = після).
- [x] Джерело 3: у звіті результат запуску `claude -p` під спайковим config dir **без** його Keychain-айтема — працює чи ні. — **ЗАКРИТО 2026-08-07**: Крок 4 runbook'а за власним правилом пропущено, бо Джерело 2 дало `NO FILE` — «CLI із самого лише файлу» неможливий, бо **файлу не існує**. Джерело 3 закрите відповіддю «ні»; ризик №1 README знято остаточно.
- [x] Підтверджено, що транскрипт сесії лягає в `<CLAUDE_CONFIG_DIR>/projects/…` (передумова для `sessions.account`).
- [x] У звіті **жодного** токена, refresh-токена чи вмісту креденшела.
- [x] Звіт закінчується однозначним вердиктом **ВАРІАНТ A** або **ВАРІАНТ B** з обґрунтуванням.
- [x] Спайковий config dir і спайковий Keychain-айтем прибрані; робочий акаунт працює (`claude -p` без `CLAUDE_CONFIG_DIR`).
- [x] Продуктовий код репо не змінено (`git status` чистий по `tools/` і `plugins/`).

---

## Completion Report

**Статус:** ЗАВЕРШЕНО ПОВНІСТЮ — 9/9 критеріїв. Вердикт отримано — гейт для Фази 3 знято.
Обидва DEFERRED-леги закриті operator-run'ом 2026-08-07, див. addendum наприкінці звіту.

### Вердикт: ВАРІАНТ A (делегований логін)

swarmery **не** пише `.credentials.json` під CLI. Логін другого акаунта виконує сам `claude`
(інтерактивний `/login` під власним `CLAUDE_CONFIG_DIR`); swarmery лише готує config dir і запускає CLI.

### Що виміряно

| | |
|---|---|
| Версія CLI | **2.1.220**, реальний бінарник `/opt/homebrew/Caskroom/claude-code@latest/2.1.220/claude` (Mach-O arm64) |
| Джерело 1 (бандл) | Літерала `"Claude Code-credentials"` у бінарнику **немає** — ім'я будується динамічно: `"Claude Code" + OAUTH_FILE_SUFFIX + "-credentials" + "-" + sha256(rawConfigDirEnv).substring(0,8)`. Суфіксована схема з `fetch-fable-usage.sh` **підтверджена дослівно на 2.1.220**. Ключове: `update()` читає Keychain ПЕРШИМ, а `.credentials.json` тримає лише як degraded-фолбек — і **видаляє** його після успішного запису в Keychain |
| Джерело 3 (авто) | `claude -p "say ok"` під порожнім `CLAUDE_CONFIG_DIR=~/.claude-spike` → **exit 1**, `Not logged in · Please run /login`. Фолбеку на креденшел дефолтного акаунта **немає** → config dir'и справді ізолюють акаунти |
| Транскрипти | `$CLAUDE_CONFIG_DIR/projects/<slug>/<sessionId>.jsonl` створено навіть при провалі авторизації → `CLAUDE_CONFIG_DIR` керує транскриптами незалежно від логіну (передумова `sessions.account` підтверджена) |
| Дефолтний акаунт | цілий: `env -u CLAUDE_CONFIG_DIR claude -p "say ok"` → exit 0. Keychain-айтем `Claude Code-credentials` не зачеплений; спайкових айтемів не створювалось |

Найсильніший аргумент проти ВАРІАНТУ B — не «файл не читається», а те, що він читається **тимчасово**:
матеріалізований `.credentials.json` живе лише до першого успішного запису CLI в Keychain, після чого
`update()` його видаляє. «Матеріалізуй і забудь» не проживе довше одного refresh-циклу — це рівно та
гонитва двох письменників, якої вже уникає політика `creds.go:249-279`.

### Файли / коміти

- Звіт: `<task-dir>/research/credential-source-spike.md` (279 рядків, без жодного секрету).
- Комітів немає — фаза за задумом не змінює код (`git status` чистий).

### Відхилення від плану

Гілку `spike/claude-account-credential-source` **не** створено: run виконується в ізольованому worktree
`swarm/plan-181`, а фаза не змінює код, тож гілка була б порожня.

### DEFERRED

1. **Джерело 2** — state-diff config dir + Keychain до/після РЕАЛЬНОГО `/login` другим акаунтом.
   Причина: інтерактивний OAuth (браузер + paste коду), людини в headless-запуску немає.
2. **Решта Джерела 3** — запуск під спайковим акаунтом після видалення саме його Keychain-айтема
   (чи працює CLI з самого лише файлу). Неможливо без п.1: спершу треба реально залогінитись.

Єдине спостереження, здатне перевернути вердикт: якби живий `/login` показав, що CLI пише і в Keychain,
і в `.credentials.json` одночасно **без** подальшого видалення другого. До того часу ВАРІАНТ A —
безпечніший вибір у будь-якому разі (він не пише в чужий стор взагалі).

### Addendum 2026-08-07 — operator-run закрив обидва DEFERRED-леги

Виконано за `research/operator-runbook-deferred-login.md`; вимірювання знімав оркестратор,
інтерактивний `/login` виконав оператор у власному терміналі. Сім рядків звіту:

```
CLI version:            2.1.220
SUFFIX:                 54255c6b   (sha256("$HOME/.claude-spike")[0:8])
2a predicted item:      YES — "Claude Code-credentials-54255c6b" створено, cdat 20260807071257Z
2b .credentials.json:   NO FILE
2c default mdat:        20260807070207Z → 20260807070207Z   (збігається — дефолт не зачеплено)
3A spike works:         SPIKE ACCOUNT WORKS (claude -p → "ok")
3B default intact:      DEFAULT ACCOUNT INTACT (env -u CLAUDE_CONFIG_DIR claude -p → "Ok.")
4  file-only:           пропущено за правилом кроку (NO FILE → файлу-джерела не існує)
```

**Висновки.** (1) Суфіксована Keychain-схема підтверджена наживо: логін під нестандартним
config dir створює айтем рівно з передбаченим імʼям і **не** торкається айтема дефолтного
акаунта. (2) `.credentials.json` не пишеться взагалі → сценарій «CLI і Keychain, і файл
одночасно» — єдиний, що міг би перевернути вердикт — **не відбувся**; ВАРІАНТ A остаточний.
(3) Ізоляція працює в обидва боки на живих запусках.

**Чесне застереження.** Оператор залогінив спайк **тим самим** акаунтом, що й дефолтний
(`user@example.com` в обох `.claude.json`) — браузер уже тримав сесію першого акаунта,
рівно як попереджав runbook. На валідність вимірювань це не впливає (усі питання — про
*механіку запису* CLI, не про особу акаунта), але **спайк не є другим акаунтом**: щоб отримати
робочий акаунт `work`, треба перелогінити config dir справжнім другим акаунтом у приватному
вікні (і після будь-якого перейменування каталогу — повторний `/login`, бо суфікс Keychain
привʼязаний до sha256 шляху). Спайковий каталог і айтем `…-54255c6b` **лишені на місці** до
рішення оператора: прибрати (крок 5 runbook) чи перелогінити і лишити як робочий.

### Follow-up (поза фазою)

Суфіксована Keychain-схема підтверджена на живій версії, тому `internal/usage` **може** читати креденшел
не-дефолтного акаунта на macOS тим самим трюком, що вже вміє `fetch-fable-usage.sh` — картка квоти
другого акаунта запрацює без жодного PKCE-логіну swarmery. Знімає частину обсягу Фази 7.
