# Фаза 3 — Скелет паку `jira-pack` + конфіг-контракт

| | |
|---|---|
| **Репозиторій** | `/Volumes/Work/swarmery` |
| **Гілка** | `feat/jira-pack` (від свіжого `dev`) |
| **Залежить від** | — |
| **Блокує** | Фази 4, 5, 6, 7, 8 |
| **Оцінка** | ~0.5 дня |

## Objective

Створити пак як одиницю дистрибуції і зафіксувати детермінований конфіг-контракт: агент у режимі `autonomy: auto` нікого не може спитати, тож усе, чого не видно з тікета, має лежати в `.claude/project.json`, а відсутність цих даних має бути гучною помилкою, а не здогадкою.

## Design

### 1. Маніфест паку

`plugins/jira-pack/.claude-plugin/plugin.json` — за формою як `plugins/graphify-pack/.claude-plugin/plugin.json`:

```json
{
  "name": "jira-pack",
  "description": "Issue-tracker pack: /jira-fix takes a ticket link, verifies tracker access, reproduces the issue, routes the fix to core executors, comments back with evidence and moves the ticket to the QA column. Opt-in; requires core and an Atlassian MCP provider enabled on the machine.",
  "version": "0.1.0",
  "author": { "name": "atretyak", "email": "user@example.com" }
}
```

Запис у `.claude-plugin/marketplace.json` (масив `plugins`, після `architecture-pack`):

```json
{
  "name": "jira-pack",
  "source": "./plugins/jira-pack",
  "description": "Issue-tracker pack: /jira-fix drives a Jira ticket end-to-end — access preflight, reproduction, delegated fix, evidence comment, QA transition. Opt-in; requires core."
}
```

**Пак не несе власного `.mcp.json`** — це прямий наслідок рішення про provider-agnostic резолв (див. Фазу 4). Не копіювати патерн `plugins/lsp-pack/.mcp.json`.

### 2. Блок `jira` у схемі оверлея

`overlays/_schema/project.schema.json` зараз має верхньорівневі ключі `name, displayName, codePath, monorepo, mainApp, apps, repos, device, domainTerms, cloud, stack, commitScopes, enabledPacks`. Додати `jira`:

```jsonc
"jira": {
  "type": "object",
  "description": "Issue-tracker contract consumed by jira-pack. Required for /jira-fix.",
  "properties": {
    "baseUrl":    { "type": "string", "description": "Site host, e.g. yourteam.atlassian.net" },
    "projectKey": { "type": "string", "description": "Ticket key prefix, e.g. ABC" },
    "qaStatus":   { "type": "string", "description": "Exact target status name the agent moves a finished ticket to" },
    "repro": {
      "type": "object",
      "description": "Commands the agent runs to reproduce. setup is optional; test is mandatory.",
      "properties": {
        "setup": { "type": "string" },
        "test":  { "type": "string" }
      },
      "required": ["test"]
    },
    "budget": {
      "type": "object",
      "description": "Autonomy limits before the run escalates to planning.",
      "properties": {
        "maxFiles":    { "type": "integer", "minimum": 1, "default": 5 },
        "maxAttempts": { "type": "integer", "minimum": 1, "default": 3 }
      }
    }
  },
  "required": ["baseUrl", "projectKey", "qaStatus", "repro"]
}
```

Дефолти `budget` навмисно збігаються зі стоп-умовами `plugins/core/agents/debugger.md` (ліміт ~5 файлів, 3 невдалі спроби) — щоб бюджет оркестратора не конфліктував із внутрішніми стоп-умовами виконавця.

`overlays/example/project.json` доповнити нейтральним прикладом:

```json
"jira": {
  "baseUrl": "<jira-base-url>",
  "projectKey": "<PROJECT-KEY>",
  "qaStatus": "QA",
  "repro": { "setup": "npm ci", "test": "npm test" },
  "budget": { "maxFiles": 5, "maxAttempts": 3 }
}
```

### 3. Скіл `jira-config`

`plugins/jira-pack/skills/jira-config/SKILL.md` — frontmatter у стилі `plugins/core/skills/jira-tasks/SKILL.md` (`name`, `description`, `version`, `owner: "swarmery-core"`).

Зміст:

- **Джерело**: `${CLAUDE_PROJECT_DIR}/.claude/project.json`, ключ `jira`. Читати файлом, не вгадувати.
- **Валідація**: перевіряти наявність `baseUrl`, `projectKey`, `qaStatus`, `repro.test`. Будь-чого бракує → **зупинка** з повідомленням, що перелічує саме відсутні ключі і показує готовий JSON-фрагмент для вставки. Жодних здогадок, жодних викликів Jira після провалу валідації.
- **Резолв робочого репозиторію** (реалізація відкритого припущення з README): за замовчуванням `${CLAUDE_PROJECT_DIR}`; якщо команді передано `--repo <шлях>`, використовується він, за умови що шлях існує і є git-репозиторієм. Обраний корінь друкується у звіті і потрапляє в `prompt` картки борду. Мапа «Jira-компонент → репозиторій» у цій ітерації **не** підтримується — це задокументоване обмеження, а не забутий кейс.
- **Дефолти**: `budget.maxFiles=5`, `budget.maxAttempts=3`, `repro.setup` — опційний (немає → крок пропускається, це не помилка).
- **Плейсхолдери**: у прикладах лише `<jira-base-url>` і `<PROJECT-KEY>`; реальних сайтів/ключів у паку бути не може (`docs/NEUTRALITY.md`, ратчет `scripts/scan-flavor.sh`).

### 4. README паку

`plugins/jira-pack/README.md` — короткий:

- що робить пак і як його увімкнути (`enabledPlugins: {"jira-pack@swarmery": true}`);
- який блок `jira` треба покласти в `.claude/project.json`;
- вимога до MCP-провайдера (деталі — у Фазі 4);
- жирним: **перший запуск на новому проєкті робиться з `--dry-run`**;
- явне попередження, що агент автономний: він коментує реальні тікети й рухає їх на дошці.

## Agent prompt (copy-paste)

```
Репозиторій: /Volumes/Work/swarmery
Гілка: feat/jira-pack (від свіжого dev). Працюй в ізольованому git worktree —
у цьому чекауті паралельно працюють інші сесії.

Прочитай спершу:
- /Volumes/Work/swarmery/CLAUDE.md (розділи Layout, Hard rules, Conventions)
- .claude-plugin/marketplace.json
- plugins/graphify-pack/.claude-plugin/plugin.json (зразок маніфесту паку)
- overlays/_schema/project.schema.json і overlays/example/project.json
- plugins/core/skills/jira-tasks/SKILL.md (стиль скіла + наявна read-only політика)
- plugins/core/agents/debugger.md (стоп-умови: ~5 файлів, 3 спроби — з ними
  мають збігатися дефолти budget)
- docs/NEUTRALITY.md

Завдання:
1. Створи plugins/jira-pack/.claude-plugin/plugin.json (name: jira-pack,
   version: 0.1.0, author як в інших паках, опис — вендор-нейтральний).
   НЕ створюй plugins/jira-pack/.mcp.json — пак свідомо не оголошує MCP-сервер.
2. Додай jira-pack у масив plugins у .claude-plugin/marketplace.json (opt-in,
   requires core — так само як інші паки це формулюють).
3. Розшир overlays/_schema/project.schema.json блоком "jira" з полями
   baseUrl, projectKey, qaStatus, repro{setup,test}, budget{maxFiles,maxAttempts};
   обов'язкові: baseUrl, projectKey, qaStatus, repro (усередині repro обов'язковий
   test). Дефолти budget: maxFiles=5, maxAttempts=3.
4. Додай нейтральний приклад блоку jira в overlays/example/project.json
   (тільки плейсхолдери <jira-base-url> і <PROJECT-KEY>).
5. Створи plugins/jira-pack/skills/jira-config/SKILL.md: читання й валідація
   блоку jira з ${CLAUDE_PROJECT_DIR}/.claude/project.json; при неповному конфігу —
   зупинка з переліком ВІДСУТНІХ ключів і готовим JSON-фрагментом для вставки;
   резолв робочого репозиторію (дефолт ${CLAUDE_PROJECT_DIR}, перевизначення
   аргументом --repo <шлях> з перевіркою, що це git-репозиторій); дефолти budget;
   явне обмеження: мапа "Jira-компонент → репозиторій" не підтримується.
6. Створи plugins/jira-pack/README.md: призначення, як увімкнути пак, який блок
   jira потрібен, вимога MCP-доступу, ЖИРНИМ — перший запуск робиться з --dry-run,
   попередження про автономність.

Перевірка:
  cd /Volumes/Work/swarmery
  node -e "JSON.parse(require('fs').readFileSync('.claude-plugin/marketplace.json'))"
  node -e "JSON.parse(require('fs').readFileSync('plugins/jira-pack/.claude-plugin/plugin.json'))"
  node -e "JSON.parse(require('fs').readFileSync('overlays/_schema/project.schema.json'))"
  node -e "JSON.parse(require('fs').readFileSync('overlays/example/project.json'))"
  bash scripts/scan-flavor.sh          # має бути ✓ clean
  # схема vs приклад: перевір, що example/project.json валідний відносно схеми
  # (будь-яким доступним валідатором JSON Schema або вручну по полях)

Обмеження:
- Агентів і команд у цій фазі НЕ створюй — вони у Фазах 4-7.
- tools/swarmery не чіпай.
- Жодних реальних Jira-URL, ключів проєктів чи назв команд у plugins/**.
- Стейдж лише явні шляхи. Ніякого git add -A.

Звіт: перелік створених/змінених файлів, вивід перевірок JSON і scan-flavor,
готовий фрагмент блоку jira, який споживач має вставити в свій project.json.
```

## Acceptance criteria

- [x] `plugins/jira-pack/.claude-plugin/plugin.json` існує, версія `0.1.0`, JSON валідний.
- [x] `jira-pack` присутній у `.claude-plugin/marketplace.json`, JSON валідний.
- [x] У паку **немає** файлу `.mcp.json`.
- [x] `overlays/_schema/project.schema.json` містить блок `jira` з обов'язковими `baseUrl`, `projectKey`, `qaStatus`, `repro.test`; JSON валідний.
- [x] `overlays/example/project.json` містить приклад блоку `jira` і валідний відносно оновленої схеми.
- [x] `plugins/jira-pack/skills/jira-config/SKILL.md` описує: джерело конфігу, перелік обов'язкових ключів, поведінку при неповному конфігу (зупинка + перелік відсутніх), резолв робочого репозиторію з `--repo`, дефолти `budget`, обмеження щодо мапи репозиторіїв.
- [x] `plugins/jira-pack/README.md` містить інструкцію увімкнення, потрібний блок конфігу і вимогу починати з `--dry-run`.
- [x] `bash scripts/scan-flavor.sh` → `✓ clean`.
- [x] Дефолти `budget` збігаються зі стоп-умовами `plugins/core/agents/debugger.md`.

## Completion Report

Commits: `343c6e4` feat(jira-pack): add pack skeleton and jira config contract;
`732fc87` fix(jira-pack): reject unknown keys in the jira config block (review
follow-up). Branch `swarm/plan-96`.

What shipped: `plugins/jira-pack/.claude-plugin/plugin.json` at `0.1.0`; a `jira-pack`
entry in `.claude-plugin/marketplace.json`; a `jira` block in
`overlays/_schema/project.schema.json` (baseUrl, projectKey, qaStatus, repro{setup,test},
budget{maxFiles,maxAttempts}, with baseUrl/projectKey/qaStatus/repro required and `test`
required inside repro); a matching neutral example in `overlays/example/project.json`;
`plugins/jira-pack/skills/jira-config/SKILL.md` covering the config source, the required
keys, the stop-with-missing-keys behaviour including a paste-ready fragment, working-repo
resolution defaulting to `${CLAUDE_PROJECT_DIR}` and overridable by `--repo <path>` with a
git-repo check, the budget defaults, and the documented non-support of a Jira-component →
repository map; and `plugins/jira-pack/README.md`. The pack deliberately ships no
`.mcp.json` — the provider prefix is resolved at runtime in phase 4.

Verification (re-run by the controller in the reconciled tree): all four JSON files parse;
`plugins/jira-pack/.mcp.json` confirmed absent; `scripts/scan-flavor.sh` → `✓ clean`;
SKILL.md frontmatter carries name+description within the first 15 lines; the example's
`jira` block has no key outside the schema and is missing no required key.
Reviewer verified the budget defaults against `plugins/core/agents/debugger.md`
("no more than 5 files", "after 3 failed fix attempts") — they match, and schema, example,
SKILL.md and README describe one identical contract with no drift.
Reviewer verdict: **SPEC APPROVED**; quality NEEDS CHANGES on one Important finding, fixed
in `732fc87` and re-verified.

Review follow-up (`732fc87`): the new `jira`, `repro` and `budget` objects allowed
additional properties, so a typo such as `"buget"` would have validated silently — the
opposite of this pack's promise that an incomplete config fails loudly. All three now set
`"additionalProperties": false`, matching the `cloud` precedent in the same schema. This
goes one step beyond the plan's literal design snippet; recorded here as a deliberate,
reviewed improvement.

DEFERRED: the plan's branch/push/PR leg — this run commits to `swarm/plan-96` only.
