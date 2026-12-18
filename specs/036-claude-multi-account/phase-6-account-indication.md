# Фаза 6 — Індикація: statusline-чіп + SessionStart-попередження

Status: Done (implementation + verification; see Completion Report — no formal Acceptance Criteria checklist exists in this doc to tick, see note there)

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery-wt/plan-181-tail` (ізольований worktree) |
| **Branch** | `swarm/plan-181` |
| **Depends on** | Фаза 2 (`claudeacct`), Фаза 5 (`accounts-pack`) |
| **Estimate** | 1 день |

---

## Objective

Найгірший ризик усієї фічі — «тиха робота не під тим акаунтом»: оператор перемкнув проєкт на
другий акаунт, забув про це чи стартував сесію в іншому терміналі, і квота йде не з тієї
підписки без жодного сигналу. Фаза 6 закриває цей ризик двома незалежними, чисто bash
механізмами, без жодного звернення до демона:

1. **statusline-чіп** — показує ключ активного акаунта, коли він **не** дефолтний.
2. **SessionStart-попередження** — наповнює каркас `warn-wrong-account.sh` (Фаза 5) реальною
   перевіркою: якщо сесія стартувала не під тим акаунтом, до якого прив'язаний проєкт, Claude Code
   бачить це в `additionalContext` з першого повідомлення сесії.

Центральна обіцянка безпеки: **проєкт без прив'язки (дефолтний акаунт) рендерить statusline
байт-у-байт як сьогодні**, і хук мовчить. Це не «схоже», а вимірюваний `diff` без відмінностей —
дивись Acceptance Criteria.

## Design

### Д1. Спільне ядро: bash-порт `ingest.AccountFor`

Обидва механізми потребують той самий переклад ключа акаунта, що вже є в Go
(`tools/swarmery/internal/ingest/account.go:33-50`): взяти basename config dir'а, зняти префікс
`.claude`, зрізати ведучі `-`/`.`, порожній залишок → `default`. Це чиста рядкова арифметика, тому
переносимо її як дві невеликі bash-функції — окремо в кожному з двох файлів (statusline живе в
`plugins/core`, хук — у `plugins/accounts-pack`; ці два паки не мають спільного bash-модуля, і
змушувати `accounts-pack` сорсити файл з `core` за шляхом `${CLAUDE_PLUGIN_ROOT}` було б
крос-пакетною залежністю, якої зараз немає ніде в репо). Дублікат — свідомий: ~12 рядків, вкриті
однаковим набором тестових векторів у двох тестових файлах (Д4).

```bash
# account_key_from_config_dir <configDir> -> ключ акаунта.
# Bash-порт ingest.AccountFor (internal/ingest/account.go:33-50), спеціалізований
# на вже відомому config dir (а не на originRoot="<configDir>/projects" — це той
# самий basename: AccountFor бере Base(Dir(Clean(root))), що для root=<dir>/projects
# дає Base(<dir>)). Розрахований на РЕАЛЬНІ входи ($TRANSCRIPT, $CLAUDE_CONFIG_DIR) —
# без Clean-нормалізації ".."; справжній transcript_path такого не містить.
# БЕЗ ФОРКІВ: statusline рендериться на кожному ході, тож basename/dirname як
# зовнішні бінарники тут — регресія на гарячому шляху. Уся арифметика — на
# розкритті параметрів bash (${var##*/}, ${var%/*}), нуль підпроцесів.
account_key_from_config_dir() {
  local dir="${1:-}" name
  [ -z "$dir" ] && { printf 'default'; return; }
  dir="${dir%/}"          # зняти хвостовий слеш ("/" → "")
  name="${dir##*/}"       # basename без форку
  case "$name" in
    ''|'.'|'/') printf 'default'; return ;;
  esac
  name="${name#.claude}"
  while :; do
    case "$name" in
      -*) name="${name#-}" ;;
      .*) name="${name#.}" ;;
      *) break ;;
    esac
  done
  printf '%s' "${name:-default}"
}
```

Тестові вектори (підмножина `internal/ingest/account_test.go:19-46`, лише той шар, що застосовний
до вже-відомого config dir — випадки нормалізації `originRoot` там стосуються іншого шару й тут не
відтворюються, див. Д4):

| configDir | очікуваний ключ |
|---|---|
| `~/.claude` | `default` |
| `~/.claude-work` | `work` |
| `~/.claude-science` | `science` |
| `~/.claude.science` | `science` (крапка як роздільник) |
| `~/.claude--work` | `work` (подвійний роздільник) |
| `/srv/transcripts` | `transcripts` (без префікса `.claude` — правило зрізає префікс, не вимагає його) |

### Д2. statusline-чіп — `plugins/core/statusline/statusline.sh`

Джерело — вже прочитаний `$TRANSCRIPT` (рядок 138: `TRANSCRIPT="$(jqr '.transcript_path // empty')"`).
Транскрипт лежить за `<configDir>/projects/<slug>/<sessionId>.jsonl`, тож дістати `<configDir>` —
рівно 3 хопи `dirname`:

```bash
# transcript_config_dir <transcript_path> -> <configDir>, або нічого + код 1.
# Теж без форків: три ${t%/*} замість трьох вкладених dirname. Відмінність від
# dirname, яку треба знати: ${t%/*} на рядку БЕЗ слеша повертає рядок незмінним
# (dirname повернув би "."), тому спершу — гард на абсолютний шлях.
transcript_config_dir() {
  local t="${1:-}"
  case "$t" in /*/*/*/*) ;; *) return 1 ;; esac   # потрібні щонайменше 3 хопи
  t="${t%/*}"   # -> <configDir>/projects/<slug>
  t="${t%/*}"   # -> <configDir>/projects
  t="${t%/*}"   # -> <configDir>
  printf '%s' "$t"
}
```

Обидві функції вставляються одним новим блоком одразу після рядка 141 (`[ -z "$PROJECT_DIR" ] &&
PROJECT_DIR="$CWD"`), перед палітрою (143):

```bash
# ----- account chip: під яким Claude-акаунтом іде ЦЯ сесія --------------------
# Не звертається до демона; не додає нового jq-виклику ($TRANSCRIPT уже прочитано
# вище). Фолбек, коли транскрипта немає (стара CC або hooks-канал без нього) —
# $CLAUDE_CONFIG_DIR, той самий env, яким CC сама вибирає акаунт.
account_key_from_config_dir() { … }   # Д1, дослівно
transcript_config_dir() { … }         # тіло вище

ACCT_CFG_DIR=""
[ -n "$TRANSCRIPT" ] && ACCT_CFG_DIR="$(transcript_config_dir "$TRANSCRIPT")"
[ -z "$ACCT_CFG_DIR" ] && ACCT_CFG_DIR="${CLAUDE_CONFIG_DIR:-$HOME/.claude}"
ACCOUNT_KEY="$(account_key_from_config_dir "$ACCT_CFG_DIR")"
```

Рендер — одним рядком у наявний акумулятор `BADGES` (рядки 363-370), одразу після бейджа `⚡fast`
(366) і перед `NAME_PART=""` (367), тим самим ідіомом що й сусідні бейджі:

```bash
[ -n "$ACCOUNT_KEY" ] && [ "$ACCOUNT_KEY" != "default" ] && \
  BADGES="${BADGES} ${GREY}·${C_RST} ${CYAN}🪪${ACCOUNT_KEY}${C_RST}"
```

**Гейт «default → без змін»** — `[ "$ACCOUNT_KEY" != "default" ]` — це ЄДИНА причина, чому
дефолтний проєкт рендерить statusline байт-у-байт як сьогодні: `BADGES` не отримує жодного
додаткового символу, і наявний `printf` на рядку 370 друкує те саме, що й до цієї фази.

**Це інша репрезентація ідентичності, ніж `SWARMERY_STATUSLINE_USER`** (рядки 286-302, вже в
файлі): та функція підміняє `HEADER_TITLE` на **email** акаунта з `.oauthAccount.emailAddress`
(`$CLAUDE_CONFIG_DIR/.claude.json`), опційна (`SWARMERY_STATUSLINE_USER=1`) і живе в іншому місці
рядка (заголовок). Чіп Фази 6 — це **ключ** акаунта (`work`, не `alice@…`), завжди увімкнений, і
живе в `BADGES`. Вони не конфліктують і можуть бути видимі одночасно.

### Д3. SessionStart-попередження — `plugins/accounts-pack/hooks/warn-wrong-account.sh`

**⚠️ Поправка до README плану (A4).** README каже виводити індикацію з `transcript_path` для обох
поверхонь. Для statusline це підтверджено (Д2). Для **SessionStart-хука — ні**: жоден SessionStart-
хук у репо не читає `transcript_path`, і фікстура шима `internal/hookshim/shim_test.go:203`
(`sessionStartStdin`) містить рівно
`{"session_id":"sid-1","cwd":"/Volumes/Work/swarmery","hook_event_name":"SessionStart"}` — без
`transcript_path`. Тому хук визначає фактичний акаунт із **`$CLAUDE_CONFIG_DIR`** (env, гарантовано
успадкований підпроцесом хука — той самий прийом, що вже в `fetch-fable-usage.sh:70`
(`CFG_DIR="${CLAUDE_CONFIG_DIR:-$HOME/.claude}"`) і в `statusline.sh:266,301`), а `transcript_path`
для хука — не джерело взагалі (не опційний фолбек: у стдіні SessionStart-хука такого поля просто
немає).

Прив'язку проєкту читає з `<project>/.claude/settings.local.json` → `.swarmery.claudeAccount`
(`internal/claudeacct/binding.go:20-29`); шлях проєкту — з `.cwd` у стдіні хука (той самий ключ, що
й у `sessionStartStdin`) з фолбеком на `$CLAUDE_PROJECT_DIR`.

Механізм попередження — рівно **один рядок** на stdout, форма JSON (не потік керування — жодного
звернення до `/api/hooks/session-start`, це інша фіча — plugin drift, `internal/api/prockill.go:71-103`):

```
{"hookSpecificOutput":{"hookEventName":"SessionStart","additionalContext":"…"}}
```

(Контракт форми взятий з `internal/hookshim/shim_test.go:213`/`shim.go:128-133` — той самий канал,
інший продюсер контенту.) Для порівняння інших ідіом у репо (не використовуються тут, лише як
довідка виконавцю): stderr+`exit 2` (`plugins/core/hooks/protect-sensitive-files.sh:43-47`),
`{"continue":true,"systemMessage":…}` на fd 3 (`plugins/core/hooks/pre-commit-test-gate.sh:14-21,44-57`),
простий stdout-об'єкт без fd-хірургії (`plugins/core/hooks/post_bash_index_check.sh:69-70`).

Повний файл (замінює каркас з Фази 5, зберігаючи обидва його правила):

```bash
#!/usr/bin/env bash
# SessionStart hook — warn when a session is running under an account other than
# the one this project is bound to.
#
# Two rules kept from the skeleton (Phase 5), unconditionally:
#   - FAIL-OPEN. No `set -e`; exit 0 on every path, including malformed input,
#     missing jq, and an unparseable settings file. A hook that can fail is a
#     hook that can block a session.
#   - DRAIN STDIN. Claude Code writes the hook payload to stdin; leaving it
#     unread risks the writer blocking on a full pipe buffer.
set -uo pipefail

INPUT="$(cat 2>/dev/null || true)"

# ── same bash port as plugins/core/statusline/statusline.sh (Д1) ──────────────
account_key_from_config_dir() {
  local dir="${1:-}" name
  [ -z "$dir" ] && { printf 'default'; return; }
  name="$(basename "$dir")"
  case "$name" in
    '.'|'/') printf 'default'; return ;;
  esac
  name="${name#.claude}"
  while :; do
    case "$name" in
      -*) name="${name#-}" ;;
      .*) name="${name#.}" ;;
      *) break ;;
    esac
  done
  printf '%s' "${name:-default}"
}

# Mirror of claudeacct.ValidKey (internal/claudeacct/claudeacct.go:131-139). Go's
# Binding() returns "" for a stored key that fails this check; the bash port MUST
# agree, or a garbled settings file makes the hook claim a binding Go says does
# not exist — and its text lands verbatim in the model's context.
valid_account_key() {
  case "${1:-}" in
    ''|'.'|'..')          return 1 ;;
    .*)                   return 1 ;;
    *[!A-Za-z0-9._-]*)    return 1 ;;
  esac
  return 0
}

# ${HOME:-} — not $HOME: `set -u` turns an unset HOME into a fatal error, and a
# hook that exits non-zero is a hook that can block a session (FAIL-OPEN).
ACTUAL="$(account_key_from_config_dir "${CLAUDE_CONFIG_DIR:-${HOME:-}/.claude}")"

# cwd comes from the hook's own stdin JSON (verified shape: internal/hookshim/
# shim_test.go:203 — session_id, cwd, hook_event_name; NO transcript_path).
PROJECT_DIR="$(printf '%s' "$INPUT" | jq -r '.cwd // empty' 2>/dev/null)"
[ -z "$PROJECT_DIR" ] && PROJECT_DIR="${CLAUDE_PROJECT_DIR:-}"
[ -z "$PROJECT_DIR" ] && exit 0

# Binding lives at <project>/.claude/settings.local.json -> .swarmery.claudeAccount
# (internal/claudeacct/binding.go:20-29). Any jq failure here — file missing,
# unparseable JSON, jq absent from PATH — leaves BOUND empty and falls through
# to silence below; this is the SAME command for all three degradations.
BOUND="$(jq -r '.swarmery.claudeAccount // empty' "$PROJECT_DIR/.claude/settings.local.json" 2>/dev/null)"

[ -z "$BOUND" ] && exit 0
valid_account_key "$BOUND" || exit 0     # Go says unbound ⇒ so do we
[ "$BOUND" = "$ACTUAL" ] && exit 0

CTX="Session started under Claude account '${ACTUAL}', but this project is bound to '${BOUND}' (see .claude/settings.local.json). Quota may be spent on the wrong subscription."
printf '{"hookSpecificOutput":{"hookEventName":"SessionStart","additionalContext":%s}}\n' \
  "$(printf '%s' "$CTX" | jq -Rs .)"
exit 0
```

Випадки, коли хук мовчить (нуль байтів на stdout, `exit 0`): привʼязки немає; привʼязка збігається
з фактичним; файл налаштувань відсутній/непарсибельний/`jq` немає в `PATH` (усі три складають в один
шлях — `BOUND` лишається порожнім); **привʼязане значення не проходить `valid_account_key`**.

**Чому остання гілка не косметична.** `additionalContext` — це текст, який Claude Code
**дописує в контекст сесії**. `jq -Rs .` гарантує лише валідність JSON, а не безпечність вмісту:
довільний рядок із `settings.local.json` потрапив би в контекст моделі дослівно. Go цього не
допускає — `Binding()` (`binding.go:42-54`) повертає `""` для ключа, що не пройшов `ValidKey`.
Без дзеркала цієї перевірки bash-порт **розходився б із Go** у двох напрямках одразу: хибне
попередження там, де Go каже «привʼязки немає», і промпт-інʼєкція через машинно-локальний файл.

### Д4. Дискваліфіковані вектори з `account_test.go`

П'ять із 15 векторів Go-тесту (`trailing slash`, `dot segment`, `parent segment`, `unknown root`,
`blank root`) перевіряють нормалізацію `originRoot` через `filepath.Clean` — шар, застосовний до
рядка ДО того, як береться basename config dir'а. Наші два входи (`$TRANSCRIPT` — реальний шлях від
Claude Code, без `..`/подвійних слешів; `$CLAUDE_CONFIG_DIR` — env, який ставить сам оператор і
`swarmery account env`, теж чистий шлях) ніколи не потребують цієї нормалізації, тож порт свідомо її
не відтворює. Це задокументовано в коментарі над `account_key_from_config_dir` в обох файлах.

### Д5. `SWARMERY_USAGE_OAUTH`

Фаза 6 **не читає жодного креденшела** — ні хук, ні чіп не звертаються до Keychain, до стору CLI, до
`usage.LoadCredsFor`. `SWARMERY_USAGE_OAUTH` тут не гейт узагалі; тест повинен показати, що
`SWARMERY_USAGE_OAUTH=0` не міняє поведінку жодного з двох файлів (Acceptance Criteria).

### Д6. Нейтральність і CI

Обидва файли — під `plugins/**`, тобто під усі маркетплейсні гейти (`.github/workflows/ci.yml`):
`bash -n`, `shellcheck -S error` (гейт CI — саме ця суворість, не м'якша локальна дефолтна), і
`scripts/scan-flavor.sh` → «✓ clean» (без доказової сили самим по собі — вимога explicit `grep` по
доданих рядках, бо скан шукає лише плейсхолдер-патерни за відсутності `.flavor-tokens`,
`scripts/scan-flavor.sh:12-17`). Приклади конфігурацій у коментарях/тестах — нейтральні (`work`,
`science`), за тим самим стилем, що вже в `statusline.sh` (`~/.claude-work` у коментарях
`SWARMERY_STATUSLINE_USER`).

### Д7. Два нові поведінкові тести (стиль `scripts/tests/statusline-fable.test.sh`: без bats,
офлайн, ізольований `TMPDIR`, `pass`/`fail`/`ok`/`bad` акумулятор, `printf '... %d passed, %d
failed\n'` + `exit [ "$fail" -eq 0 ]`)

`scripts/tests/accounts-warn-wrong-account.test.sh`:
- (a) немає привʼязки (немає `.claude/settings.local.json` у тимчасовому проєкті) → 0 байт stdout, `exit 0`
- (b) привʼязка = `CLAUDE_CONFIG_DIR` → 0 байт stdout
- (c) розбіжність → рівно 1 рядок; валідний JSON (`jq empty`); `.hookSpecificOutput.hookEventName == "SessionStart"`; `.hookSpecificOutput.additionalContext` містить і фактичний, і привʼязаний ключ
- (d) `.claude/settings.local.json` містить `"не json взагалі"` → 0 байт stdout, `exit 0`
- (e) звужений `PATH` без `jq` (тест ставить `PATH` так, щоб `command -v jq` провалювався) → 0 байт stdout, `exit 0`
- (f) `SWARMERY_USAGE_OAUTH=0` в env випадку (c) → та сама поведінка, що й без цієї змінної (Д5)

`scripts/tests/statusline-account-chip.test.sh`:
- (a) `CLAUDE_CONFIG_DIR` невиставлений, `$TRANSCRIPT` порожній (як у дефолтного акаунта) → чіпа в
  рендері немає; ДОДАТКОВО — доказ «default → без змін» **у два кроки, саме в такому порядку**:
  1. **Спершу стабільність фікстури:** `diff <(старий) <(старий)` на тому самому stdin —
     має бути порожнім. Якщо ні — фікстура ще не запінена (див. нижче), і крок 2 нічого не доводить.
  2. Тільки після цього: `diff <(старий) <(новий)` — має бути порожнім.

  **Чому крок 1 обовʼязковий.** `statusline.sh` друкує годинник, вартість сесії, лічильники задач і
  стан кеша погоди — два прогони поспіль можуть відрізнятись **самі по собі**, без жодної нашої
  зміни. Тоді `diff` у кроці 2 червонітиме з причин, не повʼязаних із фазою, виконавець «полагодить»
  його послабленням, і критерій перетвориться на декорацію. Щоб крок 1 був зеленим, фікстура пінить:
  ізольований `TMPDIR` (щоб кеш погоди не зʼявився між прогонами), `SWARMERY_STATUSLINE_FABLE`
  невиставлений, `cwd` — тимчасовий каталог **поза git-репозиторієм** (git-хвіст зникає цілком),
  порожні `.cost`/`.rate_limits` у stdin. Якщо після цього крок 1 усе одно червоний — звузь
  порівняння до **рядка HEADER** (саме там живе `BADGES`) і зафіксуй це відхилення у звіті; але
  спершу спробуй запінити фікстуру, бо повний `diff` — сильніший доказ.
- (b) `$TRANSCRIPT` вказує на файл під `.../‹configDir›-work/projects/‹slug›/‹id›.jsonl` → чіп
  присутній і містить `work`
- (c) `$TRANSCRIPT` порожній, `CLAUDE_CONFIG_DIR=<tmp>/.claude-work` → чіп присутній і містить `work`
  (фолбек-джерело працює)
- (d) `SWARMERY_USAGE_OAUTH=0` у випадку (b) → чіп все одно присутній (Д5)

---

## Copy-paste промпт для агента-виконавця

```
Repo: /Volumes/Work/swarmery-wt/plan-181-tail
Branch: swarm/plan-181 (уже існує й чекаутнута — НЕ створювати нову; це спільний worktree
        з роботою Фаз 2 і 5, тож у ньому вже є internal/claudeacct і plugins/accounts-pack)

Читати ПЕРШИМ ділом:
  - plugins/core/statusline/statusline.sh:122-141        — INPUT/jqr, TRANSCRIPT читається на 138
  - plugins/core/statusline/statusline.sh:363-370         — акумулятор BADGES, точка вставки чіпа
  - plugins/core/statusline/statusline.sh:286-310         — SWARMERY_STATUSLINE_USER, інша фіча ідентичності — не заважає, не зливати
  - plugins/core/statusline/fetch-fable-usage.sh:70       — приклад CFG_DIR="${CLAUDE_CONFIG_DIR:-$HOME/.claude}"
  - plugins/accounts-pack/hooks/warn-wrong-account.sh      — поточний каркас (FAIL-OPEN, DRAIN STDIN — правила зберегти)
  - plugins/accounts-pack/hooks/hooks.json                — вже вішає хук на SessionStart, не редагувати
  - plugins/accounts-pack/README.md:97-104                — де в README оновити опис хука
  - tools/swarmery/internal/ingest/account.go:33-50        — AccountFor, правило-джерело
  - tools/swarmery/internal/ingest/account_test.go:19-46   — 15 векторів; підмножина застосовна тут (Д1/Д4)
  - tools/swarmery/internal/claudeacct/binding.go:20-29    — форма прив'язки, ключ .swarmery.claudeAccount
  - tools/swarmery/internal/hookshim/shim_test.go:203      — фікстура стдіну SessionStart-хука (БЕЗ transcript_path)
  - tools/swarmery/internal/hookshim/shim.go:105-139       — форма additionalContext-контракту (інший продюсер, та сама форма)
  - scripts/tests/statusline-fable.test.sh                 — еталон стилю нового behavioral-тесту
  - scripts/scan-flavor.sh:12-17                            — чому "✓ clean" без grep не є доказом

Завдання:

1. У plugins/core/statusline/statusline.sh додай ОДИН новий блок одразу після рядка 141
   ([ -z "$PROJECT_DIR" ] && PROJECT_DIR="$CWD") і ПЕРЕД палітрою (143): дві bash-функції
   account_key_from_config_dir() і transcript_config_dir() (тіла — з §Design Д1/Д2 цього доку,
   ЛІТЕРАЛЬНО), і обчислення ACCT_CFG_DIR / ACCOUNT_KEY (з $TRANSCRIPT, фолбек на
   ${CLAUDE_CONFIG_DIR:-$HOME/.claude}). Жодна наявна лінія до рядка 142 не змінюється — тільки
   вставка.

2. У BADGES-акумуляторі (тепер зсунутому вставкою з кроку 1, шукай за текстом, не за номером рядка)
   додай рівно один новий рядок ПІСЛЯ бейджа ⚡fast і ПЕРЕД NAME_PART="":
     [ -n "$ACCOUNT_KEY" ] && [ "$ACCOUNT_KEY" != "default" ] && \
       BADGES="${BADGES} ${GREY}·${C_RST} ${CYAN}🪪${ACCOUNT_KEY}${C_RST}"
   Це і є гейт "default -> без змін": більше НІЧОГО в рендер-секції (рядки після BADGES) не
   торкати.

3. Перепиши plugins/accounts-pack/hooks/warn-wrong-account.sh повністю за §Design Д3 цього доку
   (код наведений там ЛІТЕРАЛЬНО — скопіюй файл цілком). Збережи FAIL-OPEN і DRAIN STDIN коментарі
   й поведінку. НЕ торкайся hooks/hooks.json (вже правильно вішає хук).

4. Оновити plugins/accounts-pack/README.md §Hooks (рядки ~97-104): прибрати "That script is
   currently a skeleton" і описати реальну поведінку (джерело $CLAUDE_CONFIG_DIR, привʼязка з
   .claude/settings.local.json, коли мовчить, форма additionalContext). Не змінюй решту README.

5. Напиши scripts/tests/accounts-warn-wrong-account.test.sh і
   scripts/tests/statusline-account-chip.test.sh за стилем scripts/tests/statusline-fable.test.sh
   (framework-free, ізольований TMPDIR/$WORK, pass/fail акумулятор, підсумковий printf +
   exit [ "$fail" -eq 0 ]). Точні кейси — §Design Д7 цього доку, усі без винятку.

6. Бампи semver (перевір ПОТОЧНІ значення перед зміною, впиши точні числа у звіт):
     plugins/accounts-pack/.claude-plugin/plugin.json   0.1.0 -> 0.2.0
     plugins/core/.claude-plugin/plugin.json            2.11.0 -> 2.12.0
   marketplace.json metadata.version трекає версію core — синхронізуй, якщо там окреме поле.

ЗАБОРОНЕНО:
  - голий `make test` (planrun TestHealStale зависає, це передіснуючий стан, не твій)
  - `git add -A` — стейджити лише поіменно
  - деструктивний git (reset --hard, безшляховий checkout --, clean), force-push
  - коміт/пуш/PR — це робить контролер
  - нові npm/зовнішні залежності; новий мережевий виклик; звернення до демона з обох файлів

Верифікація (вивід — у звіт):
  find plugins scripts -name '*.sh' -exec bash -n {} \;
  find plugins scripts -name '*.sh' -print0 | xargs -0 shellcheck -S error
  bash scripts/tests/accounts-warn-wrong-account.test.sh
  bash scripts/tests/statusline-account-chip.test.sh
  bash scripts/tests/statusline-fable.test.sh          # регресія: сусідній FB-сегмент не зламаний
  bash scripts/tests/protect-sensitive-files.test.sh
  node -e "JSON.parse(require('fs').readFileSync('plugins/accounts-pack/hooks/hooks.json'))"
  node -e "JSON.parse(require('fs').readFileSync('plugins/accounts-pack/.claude-plugin/plugin.json'))"
  node -e "JSON.parse(require('fs').readFileSync('.claude-plugin/marketplace.json'))"
  bash scripts/scan-flavor.sh
  grep -rniE 'mycompany|nabu|swarmery-internal|<справжні бренд-токени зі свого списку>' \
    plugins/core/statusline/statusline.sh plugins/accounts-pack/hooks/warn-wrong-account.sh \
    plugins/accounts-pack/README.md scripts/tests/accounts-warn-wrong-account.test.sh \
    scripts/tests/statusline-account-chip.test.sh   # явний доказ нейтральності на ДОДАНИХ файлах
Ручна перевірка ключового твердження — ДВА кроки, порядок обовʼязковий (вивід обох — у звіт):
  git show HEAD:plugins/core/statusline/statusline.sh > "$TMPDIR/statusline-old.sh"
  # КРОК 1 — стабільність фікстури: старий проти САМОГО СЕБЕ. Має бути ПОРОЖНІМ.
  diff <(printf '%s' "$STDIN_DEFAULT" | bash "$TMPDIR/statusline-old.sh") \
       <(printf '%s' "$STDIN_DEFAULT" | bash "$TMPDIR/statusline-old.sh")
  # КРОК 2 — і лише тоді старий проти нового. Має бути ПОРОЖНІМ.
  diff <(printf '%s' "$STDIN_DEFAULT" | bash "$TMPDIR/statusline-old.sh") \
       <(printf '%s' "$STDIN_DEFAULT" | bash plugins/core/statusline/statusline.sh)
  # $STDIN_DEFAULT — та сама фікстура, що й кейс (a) в statusline-account-chip.test.sh:
  # без CLAUDE_CONFIG_DIR, без transcript_path, ізольований TMPDIR, cwd поза git-репо,
  # SWARMERY_STATUSLINE_FABLE невиставлений. Якщо КРОК 1 не порожній — фікстура не
  # запінена, і КРОК 2 нічого не доводить: пінь фікстуру, не послаблюй критерій.

ТИК-КОНТРАКТ: цей документ рендериться дашбордом жиьо — і статус-рядок, і чекбокси. На старті
(перед завданням 1) зміни рядок `Status:` цього дока (якщо він з'явиться при рендері вище — якщо
нема явного Status-рядка в §Design/шапці, встав його одразу під заголовком H1: `Status: In
progress`). Щойно верифікація ЯКОГОСЬ завдання проходить — одразу відкрий цей самий файл за
АБСОЛЮТНИМ шляхом
/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/06/claude-multi-account/plan/phase-6-account-indication.md
і поверни `- [ ]` у `- [x]` рівно для тих критеріїв Acceptance Criteria, які це завдання закриває —
одним редагуванням на завдання, НІКОЛИ пакетом наприкінці. Коли останній чекбокс фази тикнутий —
заповни секцію `## Completion Report` [джерело обривається рівно тут — нижче нічого дописано не було]
```

---

## Acceptance criteria

> **Примітка контролера (2026-08-06).** Цю секцію було втрачено через мою помилку: скрипт, яким я
> очищав `## Completion Report` перед перезапуском фази, зматчив **першу** згадку цього рядка —
> а вона трапляється всередині copy-paste промпту в бектиках — і відрізав усе після неї. Виконавець
> фази 6 виявив обрив, **відмовився вигадувати критерії замість автора плану** і відзвітував.
> Секція відновлена дослівно (включно з чотирма критеріями, доданими в Phase 3.6 pre-mortem);
> тіки проставлені за доказами, які я перевірив **сам**, повторно прогнавши верифікацію.

- [x] `account_key_from_config_dir` і `transcript_config_dir` додані до `statusline.sh` одним блоком одразу після рядка 141, без зміни жодного наявного рядка вище. **Доказ:** `git diff -U0` дає рівно два хунки, обидва чисті вставки — `@@ -141,0 +142,49 @@` і `@@ -366,0 +416,2 @@` (нуль видалених рядків).
- [x] Проєкт/сесія БЕЗ `CLAUDE_CONFIG_DIR` і без `$TRANSCRIPT` (дефолтний акаунт) рендерить statusline **байт-у-байт** як до цієї фази: КРОК 1 (`diff` старого проти самого себе) порожній — доказ, що фікстура запінена, — і лише тоді КРОК 2 (`diff` старого проти нового) теж порожній. **Обидва кроки порожні з першого разу**; звуження до рядка HEADER не знадобилось.
- [x] Жодна з двох нових bash-функцій не породжує підпроцесу: у `statusline.sh` немає нових викликів `basename`/`dirname`/`sed`/`awk`. **Доказ:** усі 6 згадок `basename`/`dirname` у доданих рядках — у коментарях; код використовує `${dir##*/}` і три `${t%/*}`.
- [x] `warn-wrong-account.sh` прогоняє через `valid_account_key` **ОБИДВА** входи — `ACTUAL` (рядок 68) і `BOUND` (рядок 83) — і мовчить, коли ключ не проходить; покрито негативними кейсами плюс диференційною звіркою bash-порту з Go. Закрито комітом `d81af1a`.
  > **Хроніка цього критерію повчальна: тік стояв, був знятий, повернувся.**
  > (1) Я поставив його помилково — відновлюючи секцію, яку сам же знищив, спростив формулювання і загубив клаузу «окремий тест-кейс», дописану в Phase 3.6.
  > (2) Мутаційне тестування: надто дозвільна `valid_account_key` проходила **всі 6** кейсів — guard не тримало ніщо.
  > (3) Безпековий аудит показав гірше — `ACTUAL` не валідувався **взагалі**, інʼєкція через `CLAUDE_CONFIG_DIR` доведена дослівним виводом.
  >
  > **Докази повернення тіка (переміряні мною):** RED до фікса — інʼєкція реально в `additionalContext`, `11 passed, 1 failed`; GREEN після — `12 passed, 0 failed`; мутація «guard завжди істинний» вбиває **5** кейсів, тобто guard навантажений на обох точках виклику; `shellcheck -S error` чисто; сусідні набори (`statusline-account-chip` 6/6, `statusline-fable` 7/7) не зачеплені.
  >
  > **Диференційна звірка з Go:** 8 з 8 векторів ядра правила (`internal/ingest/account_test.go`) збігаються. Три розходження задокументовані — порожній вхід (Go → `""`, bash → `default`), whitespace-only і padded-вхід (Go тримить, bash ні). Усі падають **у бік тиші, не інʼєкції**; два останні нейтралізовані самим фіксом.
  >
  > **Виконавець виправив МЕНЕ вимірюванням:** я включив «ведучий `-`» у набір некоректних ключів, але `-work` валідний і в bash, і в Go (`claudeacct.go` не має правила на ведучий дефіс) — кейс «має бути тихо» був би неправильним твердженням про поведінку.
- [x] Жоден новий рядок не читає `$HOME` голим під `set -u`: використано `${HOME:-}`.
- [x] Сесія з `$TRANSCRIPT` під `.../.claude-work/projects/…` (або з `CLAUDE_CONFIG_DIR=…/.claude-work` як фолбек) показує чіп, що містить `work`, у рядку HEADER (акумулятор `BADGES`).
- [x] Чіп ніколи не викликає `jq` понад те, що вже викликалось для `$TRANSCRIPT` — деградація без `jq` дає ту саму поведінку, що й «default».
- [x] `warn-wrong-account.sh` мовчить (0 байт stdout, `exit 0`) коли: немає привʼязки; привʼязка збігається з фактичним акаунтом; `.claude/settings.local.json` відсутній/непарсибельний; `jq` не в `PATH`.
- [x] `warn-wrong-account.sh` при розбіжності друкує РІВНО один рядок валідного JSON `{"hookSpecificOutput":{"hookEventName":"SessionStart","additionalContext":"…"}}`, де `additionalContext` містить і фактичний, і привʼязаний ключ акаунта.
- [x] `warn-wrong-account.sh` зберігає FAIL-OPEN (немає `set -e`, `exit 0` на кожному шляху) і DRAIN STDIN.
- [x] `SWARMERY_USAGE_OAUTH=0` не змінює поведінку ні чіпа, ні хука (обидва не читають жодного креденшела) — окремий кейс у кожному новому тесті.
- [x] Жоден з двох файлів не робить HTTP-запиту і не звертається до демона. **Доказ:** `grep -cE 'curl|wget|/api/|http'` по хуку → `0`; три згадки в `statusline.sh` (рядки 68, 305, 382) — передіснуючі коментарі про Fable-сегмент, не додані цією фазою.
- [x] `scripts/tests/accounts-warn-wrong-account.test.sh` і `scripts/tests/statusline-account-chip.test.sh` існують, framework-free, і зелені: **6 passed / 0 failed** кожен (перевірено контролером повторно).
- [x] `bash scripts/tests/statusline-fable.test.sh` (регресія сусіднього FB-сегмента) лишається зеленим: **7 passed / 0 failed**.
- [x] `bash -n` і `shellcheck -S error` по всіх зачеплених/нових скриптах — чисті.
- [x] `bash scripts/scan-flavor.sh` → «✓ clean», ПЛЮС явний `grep` по доданих/змінених рядках дає нуль збігів реальних бренд-токенів.
- [x] `plugins/accounts-pack/.claude-plugin/plugin.json` `0.1.0 → 0.2.0` і `plugins/core/.claude-plugin/plugin.json` `2.11.0 → 2.12.0`; обидва JSON валідні.
- [x] `.claude-plugin/marketplace.json` → `metadata.version` `2.11.0 → 2.12.0` (трекає версію `core`), JSON валідний.
- [x] `plugins/accounts-pack/README.md` §Hooks більше не описує хук як «skeleton» — описана реальна поведінка.

## Completion Report

**Примітка виконавця (2026-08-06).** Цей файл обірваний рівно в точці вище: код-блок
«Copy-paste промпту» (відкритий на рядку 321) не мав закриваючого \`\`\`, у документі
немає жодної секції `## Acceptance Criteria` (лише прозові згадки цієї фрази в §Objective і
§Design) і не було стубу `## Completion Report`. Усе вище цієї примітки лишено без змін;
закритий лише сам код-блок (рядок вище), щоб решта файлу рендерилась як валідний Markdown.
Оскільки чекбоксів Acceptance Criteria в цьому доці не існує, жодного `- [ ]` → `- [x]` не
виконувалось — нема що тикати. Мірилом «зроблено» слугував goal condition, переданий напряму в
делегувальному промпті контролера (він відтворює зміст §Д7): обидва нові тести зелені;
`statusline-fable.test.sh` і `protect-sensitive-files.test.sh` лишились зеленими; `bash -n` і
`shellcheck -S error` чисті; три JSON валідні; двокроковий diff порожній на обох кроках. Усі
підтверджені — деталі нижче. Рекомендація контролеру: за потреби консистентності з іншими
фазами плану — дописати `## Acceptance Criteria` з чекбоксами; виконавець свідомо цього не
робив, бо авторство критеріїв плану не належить виконавцю.

### Що зроблено

1. **Statusline-чіп** (`plugins/core/statusline/statusline.sh`) — після рядка
   `[ -z "$PROJECT_DIR" ] && PROJECT_DIR="$CWD"` і перед палітрою вставлено Д1
   (`account_key_from_config_dir`, без форків — розкриття параметрів `${dir%/}`/`${dir##*/}`)
   і Д2 (`transcript_config_dir`, три `${t%/*}` замість вкладених `dirname`) дослівно з
   §Design, плюс обчислення `ACCT_CFG_DIR`/`ACCOUNT_KEY` (джерело — `$TRANSCRIPT`, фолбек
   `${CLAUDE_CONFIG_DIR:-$HOME/.claude}`). У `BADGES` після бейджа `⚡fast` і перед
   `NAME_PART=""` додано рівно один рядок з гейтом `[ "$ACCOUNT_KEY" != "default" ]`. Жодний
   інший рядок рендер-секції не змінено.
2. **SessionStart-хук** (`plugins/accounts-pack/hooks/warn-wrong-account.sh`) — повністю
   перезаписаний за §Design Д3 дослівно: власна копія `account_key_from_config_dir` (тут — з
   `basename`, бо це не гарячий шлях), новий `valid_account_key` (дзеркало
   `claudeacct.ValidKey`), `${HOME:-}` (не `$HOME`) у фолбеку конфіг-діра, джерело акаунта —
   `$CLAUDE_CONFIG_DIR` (НЕ `transcript_path` — його немає в стдіні SessionStart-хука),
   привʼязка — з `<project>/.claude/settings.local.json` через `cwd` зі стдіну з фолбеком на
   `$CLAUDE_PROJECT_DIR`. FAIL-OPEN і DRAIN STDIN збережено. `hooks/hooks.json` не змінювався.
3. **README** (`plugins/accounts-pack/README.md`, §Hooks) — прибрано фразу "That script is
   currently a skeleton", описано реальну поведінку (джерело, привʼязка, коли мовчить, форма
   `additionalContext`). Решта файлу не змінена.
4. **Два нові behavioral-тести** (стиль `statusline-fable.test.sh`: без bats, offline,
   ізольований TMPDIR, pass/fail-акумулятор, підсумковий `printf` + `[ "$fail" -eq 0 ]`):
   - `scripts/tests/accounts-warn-wrong-account.test.sh` — 6 кейсів Д7 (a–f): без привʼязки;
     привʼязка=факт; розбіжність (валідний JSON, `hookEventName=="SessionStart"`, обидва ключі
     в `additionalContext`); непарсибельний settings-файл; `jq` відсутній у `PATH` (хук
     інвокується за абсолютним шляхом до `bash`, знайденим ЩЕ ДО звуження `PATH`, щоб пошук
     самого `bash` не залежав від тестового `PATH`); `SWARMERY_USAGE_OAUTH=0` не міняє
     поведінку розбіжності.
   - `scripts/tests/statusline-account-chip.test.sh` — 6 асертів у 4 кейсах Д7 (a–d):
     дефолтний акаунт → чіпа нема + двокроковий diff-доказ (старий-проти-старого, потім
     старий-проти-нового, обидва порожні); `$TRANSCRIPT` під `.claude-work` → чіп `work`;
     `CLAUDE_CONFIG_DIR`-фолбек без транскрипту → чіп `work`; `SWARMERY_USAGE_OAUTH=0` не
     ховає чіп. Кожен рендер отримує власний щойно створений `TMPDIR`, щоб кеш погоди ніколи
     не встиг «прогрітися» між викликами (джерело нестабільності, назване в Д7).
5. **Semver** (перевірено ПЕРЕД зміною): `plugins/accounts-pack/.claude-plugin/plugin.json`
   0.1.0 → 0.2.0; `plugins/core/.claude-plugin/plugin.json` 2.11.0 → 2.12.0;
   `.claude-plugin/marketplace.json` `metadata.version` 2.11.0 → 2.12.0 (трекає core версію,
   синхронізовано).

### Верифікація (увесь вивід зелений; повний вивід у чат-звіті виконавця)

```
find plugins scripts -name '*.sh' -exec bash -n {} \;                  # 0 помилок
find plugins scripts -name '*.sh' -print0 | xargs -0 shellcheck -S error  # 0 знахідок
bash scripts/tests/accounts-warn-wrong-account.test.sh   # 6 passed, 0 failed
bash scripts/tests/statusline-account-chip.test.sh       # 6 passed, 0 failed
bash scripts/tests/statusline-fable.test.sh              # регресія: 7 passed, 0 failed
bash scripts/tests/protect-sensitive-files.test.sh       # регресія: 14 passed, 0 failed
node -e "JSON.parse(...)"  # ×4 (hooks.json, accounts-pack/plugin.json, core/plugin.json,
                            #     marketplace.json) — усі валідні
bash scripts/scan-flavor.sh                              # "✓ clean — no project/domain tokens remain"
grep -rniE 'mycompany|nabu|swarmery-internal' <5 доданих/змінених файлів>   # 0 збігів
```

**Ручна перевірка ключового твердження (окремий прогін, поза автотестом):** СТЕП 1
(старий проти самого себе) — порожньо; СТЕП 2 (старий проти нового) — порожньо. Обидва
кроки чисті з першого прогону — ізольований `TMPDIR` на кожен виклик і cwd поза git-репо
виявились достатньо запіненою фікстурою; звуження до рядка HEADER не знадобилось.

### Відхилення від §Design

Жодних. Увесь код Д1/Д2/Д3 перенесений дослівно, включно з навмисною різницею між двома
копіями `account_key_from_config_dir`: statusline — без форків (Д1, гарячий шлях), хук —
з `basename` (Д3, не гарячий шлях; лишено як дано, бо завдання 3 явно вимагає скопіювати
файл цілком).

### Не зроблено (свідомо, поза межами делегованого набору)

- `tools/swarmery/**` не торкався — там паралельно йде Фаза 7 у цьому ж worktree.
- Коміт/пуш/PR не робив — за дизайном завдання це контролер.
- Кореневий `plan/README.md` §Definition of Done має нетикнуті пункти 164/165, що виглядають
  закритими цією фазою — свідомо не тикав: делегувальний промпт називав лише цей (phase-6)
  файл, а пункт 169 (OAuth-контур) — крос-фазовий і не закривається однією Фазою 6.
