# Фаза 6 — Тріаж, обов'язкове репро, writeback + агент і команда

| | |
|---|---|
| **Репозиторій** | `/Volumes/Work/swarmery` |
| **Гілка** | `feat/jira-pack` |
| **Залежить від** | Фази 4, 5 |
| **Блокує** | Фаза 7 |
| **Оцінка** | ~1.5 дня |

## Objective

Зібрати ядро прогону: агент-оркестратор, точка входу `/jira-fix`, класифікація тікета на підставі **реального прогону репро**, і запис результату назад у Jira (коментар + перехід у QA або задокументована відмова). Після цієї фази повністю працює гілка «вже готово / не відтворюється»; гілка «треба фіксити» доводиться у Фазі 7.

## Design

### 1. Команда `/jira-fix`

`plugins/jira-pack/commands/jira-fix.md`, формат як `plugins/core/commands/new-feature-branch.md` (frontmatter `description` + `allowed-tools`).

```
/jira-fix <url|KEY> [--dry-run] [--repo <шлях>]
```

Команда — тонкий проксі: парсить аргументи, валідує форму ключа (`<PROJECT-KEY>-<число>` або URL виду `https://<jira-base-url>/browse/<KEY>`), передає керування `@jira-task-runner`. Ніякої логіки в ній не дублюється. Придатна для `claude -p "/jira-fix …"` і для кроку `ai-prompt` у routines (`tools/swarmery/internal/routines/doc.go:3` — промпт іде на stdin).

### 2. Агент `jira-task-runner`

`plugins/jira-pack/agents/jira-task-runner.md`. Frontmatter за зразком `plugins/core/agents/debugger.md`:

```yaml
---
name: jira-task-runner
description: Drive a tracker ticket end-to-end from a link — access preflight, reproduction, delegated fix, evidence comment, QA transition.
model: claude-opus-5
effort: high
permissionMode: acceptEdits
maxTurns: 60
color: blue
autonomy: auto
version: 0.1.0
owner: swarmery-core
skills:
  - jira-config
  - jira-access-preflight
  - swarmery-board-card
  - jira-triage
  - jira-writeback
  - testing
  - troubleshooting
---
```

Тіло документа — за структурою core-агентів: Role, Goal & success criteria (фальсифіковані), Stop conditions, Out of scope, Upstream/Downstream, Human gate.

**Порядок кроків (жорсткий, порушувати не можна):**

1. `jira-config` — валідація блоку `jira`, резолв робочого репозиторію.
2. `jira-access-preflight` — резолв інструментів, `cloudId`, читання тікета. Провал → звіт і зупинка.
3. `swarmery-board-card` — картка в `triage` → `in_progress`.
4. `jira-triage` — розбір тікета + **обов'язковий прогін репро** → класифікація.
5. Розвилка:
   - `already-fixed` / `cannot-reproduce` → `jira-writeback` (коментар + QA), картка → `done`;
   - `needs-info` → `jira-writeback` (коментар з питаннями, **без** transition), картка → `in_review`;
   - `needs-fix` → Фаза 7 (делегування, доставка), потім `jira-writeback`;
   - `too-large` → Фаза 7 (ескалація в планування).

**Human gate: none (`autonomy: auto`).** Це свідоме рішення оператора. Єдиний блокер публікації — зелений вердикт верифікації (Фаза 7). У тілі агента це має бути записано явно, разом із переліком незворотних дій, які він виконує без підтвердження: коментар у Jira, transition, `git push`, відкриття PR, картка на борді.

**Розмежування з core-скілом:** `plugins/core/skills/jira-tasks/SKILL.md` лишається read-only для довільних запитів; ширший write-мандат діє **тільки** в межах прогону, запущеного через `/jira-fix`. Це формулювання дублюється в обох документах (Фаза 8 править core-скіл).

### 3. Скіл `jira-triage`

`plugins/jira-pack/skills/jira-triage/SKILL.md`.

**Крок 1 — розбір тікета.** `getJiraIssue` з `fields: ["summary","description","status","issuetype","labels","components","comment"]`. Витягти: опис проблеми, кроки відтворення (секція «Steps to reproduce» або її еквівалент), очікувану/фактичну поведінку, згадані шляхи файлів і стектрейси, а також **попередні коментарі** — там часто вже написано «пофіксили в X».

**Крок 2 — обов'язковий прогін репро.** Виконати `jira.repro.setup` (якщо заданий), потім `jira.repro.test` у резолвленому робочому репозиторії, через `plugins/core/skills/testing`. Зафіксувати: точну команду, код виходу, релевантний фрагмент виводу (обрізати до змістовного — не вставляти в Jira тисячі рядків логів).

Якщо в тікеті є конкретніший спосіб відтворення (окремий тест, скрипт, CLI-виклик) — виконати **і його** додатково: `jira.repro.test` це базовий рівень, а не стеля.

**Крок 3 — класифікація.** Рівно один з п'яти станів:

| Стан | Умова | Що далі |
|------|-------|---------|
| `already-fixed` | репро проходить зелено **і** знайдено коміт/тест, що закриває описану поведінку | коментар з посиланням на коміт + доказ прогону, QA |
| `cannot-reproduce` | репро виконано, поведінка з тікета не відтворилась, пояснення чому — немає | коментар з командою та виводом, QA |
| `needs-fix` | репро червоне або поведінка відтворилась | Фаза 7 |
| `needs-info` | репро **не вдалося запустити** (немає середовища, бракує кроків, невідомий сервіс) | коментар з конкретними питаннями, **статус без змін** |
| `too-large` | обсяг очевидно перевищує `jira.budget` ще до початку робіт (епік, багатоетапна фіча) | Фаза 7, ескалація в планування |

**Найважливіше правило фази:** «не вдалося запустити репро» ≠ «не відтворюється». Перше — `needs-info` без transition, друге — `cannot-reproduce` з transition. Вердикт `cannot-reproduce` **неможливий без виконаної команди й виводу** — це перевіряється golden-кейсом у Фазі 8.

### 4. Скіл `jira-writeback`

`plugins/jira-pack/skills/jira-writeback/SKILL.md`.

**Коментар.** `addCommentToJiraIssue` з `contentFormat: "markdown"`, `cloudId`, `issueIdOrKey`, `commentBody`. Тіло будується з шаблону (див. нижче) і завжди містить прихований маркер ідемпотентності останнім рядком:

```
<!-- swarmery:jira-task-runner run=<external_id картки або timestamp-less run tag> -->
```

Перед записом — прочитати наявні коментарі (вони вже є з кроку тріажу) і, якщо маркер із тим самим ключем тікета вже стоїть у **останньому** коментарі агента з тим самим вердиктом, повторний коментар не писати, а зафіксувати «comment: skipped (identical verdict already posted)».

**Transition.** `getTransitionsForJiraIssue` → шукати перехід, чий цільовий статус **точно** дорівнює `jira.qaStatus` з конфігу (порівняння без урахування регістру й крайніх пробілів; жодного нечіткого матчу — конфіг існує саме для того, щоб не вгадувати). Знайшли → `transitionJiraIssue` з `transition: {id}`. Не знайшли → **статус не змінюється**, і в коментар додається рядок:

```
Статус не змінено: у поточному workflow немає переходу до «<jira.qaStatus>».
Доступні переходи: <перелік назв>.
```

Порядок операцій: **спершу коментар, потім transition**. Якщо transition впаде, у тікеті вже є пояснення того, що сталося; зворотний порядок лишив би тікет переміщеним і без пояснення.

**Dry-run.** Жодного виклику `addCommentToJiraIssue` / `transitionJiraIssue`. Замість цього друк:

```
DRY-RUN jira comment <KEY>
<повний текст коментаря>
DRY-RUN jira transition <KEY> → "<jira.qaStatus>" (transition id=<id> | NOT AVAILABLE)
```

`getTransitionsForJiraIssue` у dry-run викликати **можна** — це читання, і саме воно дає чесну відповідь, чи є QA-перехід.

### 5. Шаблони коментарів

`plugins/jira-pack/templates/`:

| Файл | Обов'язкові блоки |
|------|-------------------|
| `comment-cannot-reproduce.md` | що перевірялось (команда), код виходу, фрагмент виводу, середовище/гілка/коміт, висновок, що робити далі, якщо баг усе ж відтворюється |
| `comment-already-fixed.md` | посилання на коміт/PR, що закрив проблему, доказовий прогін (команда + вивід), як переперевірити |
| `comment-fix-summary.md` | що було не так (root cause), що змінено, лінк на PR, як перевірити (кроки для QA), обмеження/ризики |
| `comment-needs-info.md` | що саме не вдалося запустити, який крок впав, конкретні питання списком, явна згадка, що статус не змінювався |
| `comment-too-large.md` | діагноз, чому не влізло в бюджет, **повний текст плану кроками** (не посилання), що робити далі |

Усі шаблони — з плейсхолдерами, без реальних ключів і адрес. Мова коментарів: та сама, якою написано тікет (визначається за `summary`/`description`); за неоднозначності — англійська, як робоча мова трекера.

## Agent prompt (copy-paste)

```
Репозиторій: /Volumes/Work/swarmery
Гілка: feat/jira-pack. Працюй в ізольованому git worktree.
Передумови: Фази 3, 4, 5 виконані — у plugins/jira-pack/ вже є skills/jira-config,
skills/jira-access-preflight, skills/swarmery-board-card. Якщо чогось немає — зупинись.

Прочитай спершу:
- plugins/core/agents/debugger.md (структура агента: frontmatter, Goal & success
  criteria, Stop conditions, Out of scope, Upstream/Downstream)
- plugins/core/commands/new-feature-branch.md (формат команди)
- plugins/core/skills/jira-tasks/SKILL.md (наявна read-only політика — з нею треба
  розмежуватись, а не суперечити мовчки)
- plugins/core/skills/testing/SKILL.md (як запускати тести)
- plugins/jira-pack/skills/jira-config/SKILL.md і skills/jira-access-preflight/SKILL.md
- tools/swarmery/internal/routines/doc.go (крок ai-prompt — чому потрібна команда)

Завдання:
1. plugins/jira-pack/commands/jira-fix.md — тонка команда
   /jira-fix <url|KEY> [--dry-run] [--repo <шлях>]: парсинг і валідація аргументів,
   передача керування @jira-task-runner. Ніякої дубльованої логіки.
2. plugins/jira-pack/agents/jira-task-runner.md — агент-оркестратор:
   frontmatter (name, description у перших 15 рядках — це перевіряє CI; autonomy: auto,
   permissionMode: acceptEdits, maxTurns ~60, skills: jira-config,
   jira-access-preflight, swarmery-board-card, jira-triage, jira-writeback, testing,
   troubleshooting); жорсткий порядок кроків (config → preflight → картка → тріаж →
   розвилка); секція Human gate: none з ЯВНИМ переліком незворотних дій, які агент
   робить без підтвердження; розмежування мандату з core/skills/jira-tasks;
   Upstream/Downstream з @debugger, @implementation-agent, @verification-agent,
   @pr-generator, @task-planner, @implementation-planner; стоп-умови, узгоджені з
   jira.budget і зі стоп-умовами @debugger.
3. plugins/jira-pack/skills/jira-triage/SKILL.md — розбір тікета
   (getJiraIssue з fields summary/description/status/issuetype/labels/components/comment),
   витяг кроків відтворення, ОБОВ'ЯЗКОВИЙ прогін jira.repro.setup + jira.repro.test
   через skills/testing, плюс специфічне репро з тікета, якщо воно там є;
   класифікація рівно в один з п'яти станів: already-fixed, cannot-reproduce,
   needs-fix, needs-info, too-large — з таблицею умов.
   ГОЛОВНЕ ПРАВИЛО, запиши його явно: "не вдалося запустити репро" — це needs-info
   БЕЗ transition, а не cannot-reproduce. Вердикт cannot-reproduce неможливий без
   виконаної команди й фрагмента виводу.
4. plugins/jira-pack/skills/jira-writeback/SKILL.md — коментар
   (addCommentToJiraIssue, contentFormat markdown) + transition
   (getTransitionsForJiraIssue → ТОЧНИЙ збіг цільового статусу з jira.qaStatus,
   без нечіткого матчу → transitionJiraIssue). Немає переходу — статус НЕ
   змінюється, а в коментар додається рядок з переліком доступних переходів.
   Порядок: спершу коментар, потім transition. Ідемпотентність через прихований
   HTML-маркер останнім рядком коментаря. Поведінка в dry-run: друк рядків
   "DRY-RUN jira comment <KEY>" з повним текстом і "DRY-RUN jira transition <KEY> → …";
   getTransitionsForJiraIssue у dry-run викликати можна (це читання).
5. plugins/jira-pack/templates/: comment-cannot-reproduce.md, comment-already-fixed.md,
   comment-fix-summary.md, comment-needs-info.md, comment-too-large.md — кожен з
   обов'язковими блоками (див. таблицю в фазовому доку). Мова коментаря — та сама,
   якою написано тікет; за неоднозначності англійська.

Перевірка:
  cd /Volumes/Work/swarmery
  bash scripts/scan-flavor.sh                    # ✓ clean
  head -15 plugins/jira-pack/agents/jira-task-runner.md | grep -E "^(name|description):"
  python3 - <<'PY'
  import glob
  for f in glob.glob('plugins/jira-pack/agents/*.md'):
      l=open(f).read().splitlines()
      assert l[0].strip()=='---' and any(x.startswith('name:') for x in l[:15]) \
             and any(x.startswith('description:') for x in l[:15]), f
  print('frontmatter ok')
  PY
  # Ручний прохід: перечитай ланцюжок і переконайся, що жоден шлях не веде до
  # transition без попереднього коментаря і без успішного preflight.

Обмеження:
- Гілку/коміт/PR і ескалацію в планування НЕ реалізуй — це Фаза 7. У розвилці
  needs-fix і too-large постав явне посилання на скіли jira-delivery / jira-escalation,
  які зʼявляться там.
- Реальних викликів до Jira не роби.
- Стейдж лише явні шляхи.

Звіт: створені файли; повний перелік станів класифікації з умовами; точний текст
правила "needs-info ≠ cannot-reproduce"; приклад згенерованого коментаря
cannot-reproduce; що саме друкується в dry-run.
```

## Acceptance criteria

- [x] `plugins/jira-pack/commands/jira-fix.md` існує, приймає `<url|KEY>`, `--dry-run`, `--repo`, має frontmatter `description` + `allowed-tools` і не дублює логіку агента.
- [x] `plugins/jira-pack/agents/jira-task-runner.md` має `---` першим рядком і `name:` + `description:` у перших 15 рядках (проходить CI-перевірку frontmatter).
- [x] Frontmatter агента містить `autonomy: auto` і перелік скілів; у тілі є секція **Human gate: none** з явним переліком незворотних дій.
- [x] У тілі агента зафіксовано жорсткий порядок: config → preflight → картка → тріаж → розвилка; жоден шлях не веде до write-виклику раніше за успішний preflight.
- [x] `jira-triage` описує обов'язковий прогін `jira.repro.setup` + `jira.repro.test` і додаткове репро з тікета, коли воно там описане.
- [x] Класифікація має рівно п'ять станів з таблицею умов, і правило «не вдалося запустити ≠ не відтворюється» записане явно.
- [x] `jira-writeback` шукає перехід **точним** збігом з `jira.qaStatus`; за відсутності — статус не змінюється, а коментар містить перелік доступних переходів.
- [x] Порядок «коментар → transition» зафіксовано, з поясненням чому саме такий.
- [x] Описано ідемпотентність через прихований маркер у тілі коментаря.
- [x] Dry-run друкує `DRY-RUN jira comment` і `DRY-RUN jira transition` і не викликає жодного write-інструмента.
- [x] П'ять шаблонів у `plugins/jira-pack/templates/` створені, кожен містить свої обов'язкові блоки.
- [x] `bash scripts/scan-flavor.sh` → `✓ clean`.

## Completion Report

Commits: `5d96eba` feat(jira-pack): add the run core — triage, mandatory repro,
writeback; `d7a8e8a` fix(jira-pack): put the verdict in the comment idempotency marker
(review follow-up). Branch `swarm/plan-96`.

What shipped (9 files): `commands/jira-fix.md` (a thin proxy taking
`<url|KEY> [--dry-run] [--repo <path>]`, validating the argument shape and handing
control to `@jira-task-runner`, with `description` + `allowed-tools` frontmatter);
`agents/jira-task-runner.md` (frontmatter with `autonomy: auto`, `permissionMode:
acceptEdits`, `maxTurns: 60` and the skill list; a fixed step order config → preflight →
board card → triage → fork; a **Human gate: none** section enumerating the irreversible
actions it takes unattended; and an explicit delimitation against core's read-only
`jira-tasks` policy rather than a silent contradiction); `skills/jira-triage/SKILL.md`
(ticket parse, the mandatory `jira.repro.setup` + `jira.repro.test` run plus any
ticket-specific reproduction, and classification into exactly five states);
`skills/jira-writeback/SKILL.md` (comment then transition, exact `jira.qaStatus` match,
idempotency marker, dry-run printing); and the five comment templates.

The two rules that carry the phase are in the text, not implied. "Could not RUN the
reproduction" is `needs-info` and never moves the ticket; "ran it and the behaviour did
not occur" is `cannot-reproduce` and does — and a `cannot-reproduce` comment cannot be
rendered without an executed command and a captured output fragment, because the
template's required blocks demand exactly those non-placeholder fields. Comment comes
first and transition second, so a failed transition still leaves an explained ticket.

Verification (controller, in the reconciled tree): `scripts/scan-flavor.sh` → `✓ clean`;
the agent file passes the CI frontmatter gate (`---` first line, `name:`/`description:`
within 15 lines); both DRY-RUN contract strings present.
The reviewer traced all six safety-critical questions against the actual text and found:
no path reaches any write call before a successful preflight; no path transitions before
commenting (and the doc correctly explains why the pre-comment `getTransitionsForJiraIssue`
READ is not a violation); the QA match is exact with no fuzzy fallback anywhere; dry-run
fires no write tool while still allowing the transition read.
Reviewer verdict: **SPEC APPROVED**, 12/12 criteria met; quality NEEDS CHANGES on one
Important finding, fixed in `d7a8e8a` and re-verified.

Review follow-up (`d7a8e8a`): the idempotency marker carried only a run tag while the skip
rule compared verdicts, with no mechanism to recover a previous comment's verdict. Since
the tag is the board card's `externalId` — reused while the card is still open — the
needs-info → re-run → cannot-reproduce lifecycle produced an identical tag with a
different verdict, precisely the case the skill says must get a fresh comment. The verdict
now lives in the marker, spelled with the same five slugs triage assigns, so the decision
is read off the marker rather than guessed from prose. The DRY-RUN lines were left
untouched.

Deviations: the phase doc says "8 files"; the templates glob expands to five, so the true
count is nine. No behavioural deviation.

Tracked, not fixable in this phase: the reviewer noted that "cannot-reproduce is
unreachable by construction" is, today, enforced by a data dependency (the template's
required evidence blocks) plus prose — the hard mechanical backstop is phase 8's golden
test. That test is a phase 8 acceptance criterion; this note exists so it is not lost.

Open, flagged not fixed [LOW-CONFIDENCE]: `jira-fix.md` lists only `Bash` in
`allowed-tools` while its whole purpose is to delegate to an agent. No existing command in
the repo establishes whether subagent delegation needs its own entry, so nothing is being
violated — worth a sanity check the first time the command is actually exercised.

DEFERRED: no real Jira or MCP call was made — by design, this phase produces documentation
only. The plan's branch/push/PR leg is deferred as for every phase of this run.
