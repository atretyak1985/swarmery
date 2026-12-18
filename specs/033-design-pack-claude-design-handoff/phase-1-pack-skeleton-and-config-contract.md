# Phase 1 — Скелет пака + контракт конфігурації

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` |
| **Branch** | `feat/design-pack` (створити від свіжого `dev`, працювати в ізольованому worktree) |
| **Depends on** | — |
| **Estimate** | ~0.5 дня |

## Objective

Створити каркас плагіна `design-pack` і — головне — **оголошений контракт конфігурації**: ключ `design` у `requirements.json` пака, дзеркально відтворений в `overlays/_schema/project.schema.json`, з probe-блоком для живого підбору значень. Після цієї фази пак існує, вмикається, показує форму конфігурації в дашборді й проходить усі гейти CI — навіть без жодного скіла всередині.

## Design

### 1.1 Структура каталогів

```
plugins/design-pack/
├── .claude-plugin/plugin.json      # semver 0.1.0
├── requirements.json               # контракт конфігурації (version 1)
├── README.md                       # призначення, увімкнення, обов'язковий конфіг
├── agents/                         # (порожньо до фази 4)
├── commands/                       # (порожньо до фази 4)
└── skills/                         # (порожньо до фази 3)
```

Порожні каталоги в git не зберігаються — створюйте їх у відповідних фазах, не кладіть `.gitkeep`.

### 1.2 `plugins/design-pack/.claude-plugin/plugin.json`

```json
{
  "name": "design-pack",
  "description": "Design-handoff pack: /design-implement turns an exported design (Claude Design HTML export, handoff prompt, or screenshots) into a pixel-accurate implementation in the project's own stack — token inventory from a real headless render, reuse-vs-create reconnaissance, an approval gate before any code, and a measured pixel diff against the design as the completion criterion. Opt-in; requires core.",
  "version": "0.1.0",
  "author": {
    "name": "atretyak",
    "email": "user@example.com"
  }
}
```

### 1.3 Запис у `.claude-plugin/marketplace.json`

Додати в кінець масиву `plugins` (після `jira-pack`):

```json
{
  "name": "design-pack",
  "source": "./plugins/design-pack",
  "description": "Design-handoff pack: /design-implement takes an exported design and re-expresses it in the project's stack pixel-accurately — computed-style token inventory, reuse-vs-create recon, an approval gate, and a measured pixel diff as the completion criterion. Opt-in; requires core."
}
```

**НЕ бампати `metadata.version`** — воно відстежує версію `core` (`CLAUDE.md` → Conventions), а `core` у цій роботі не змінюється. Лишити `2.11.0`.

### 1.4 Канонічний фрагмент схеми `design`

Цей JSON копіюється **дослівно** у два місця:
1. `overlays/_schema/project.schema.json` → `properties.design`
2. `plugins/design-pack/requirements.json` → `projectConfig[0].schema`

`scripts/check-plugin-requirements.sh` порівнює їх у канонічній формі (ключі рекурсивно відсортовані), тож порядок ключів і форматування не важливі, **а будь-яка різниця в тексті `description` — це червоний CI**.

```json
{
  "type": "object",
  "additionalProperties": false,
  "description": "Design-handoff contract consumed by design-pack. Required for /design-implement. This fragment is mirrored in plugins/design-pack/requirements.json, which the dashboard renders the config form from; scripts/check-plugin-requirements.sh fails CI when the two drift, so change both in one commit.",
  "properties": {
    "tokensFile": {
      "type": "string",
      "description": "Repo-relative CSS file that holds the design tokens an implementation must extend rather than duplicate, e.g. src/app/globals.css"
    },
    "componentsRoot": {
      "type": "string",
      "description": "Repo-relative directory the reuse-vs-create survey walks before anything new is built, e.g. src/components"
    },
    "routesRoot": {
      "type": "string",
      "description": "Repo-relative directory holding routable pages, e.g. src/app"
    },
    "fontLoader": {
      "type": "string",
      "enum": ["next-font", "link-tag", "self-hosted", "none"],
      "description": "How this project loads typefaces. A design font missing from the project stops the run with instructions written for this loader; it is never silently substituted."
    },
    "devCommand": {
      "type": "string",
      "description": "Command that serves the app so an implemented route can be screenshotted, e.g. npm run dev"
    },
    "devUrl": {
      "type": "string",
      "description": "Base URL devCommand serves on, e.g. http://localhost:3000. Never a shared or production origin."
    },
    "verify": {
      "type": "object",
      "additionalProperties": false,
      "description": "Check commands run after implementation. Both are mandatory.",
      "properties": {
        "lint": {
          "type": "string",
          "description": "Lint command, e.g. npm run lint"
        },
        "typecheck": {
          "type": "string",
          "description": "Type-check command, e.g. npx tsc --noEmit"
        }
      },
      "required": ["lint", "typecheck"]
    },
    "diff": {
      "type": "object",
      "additionalProperties": false,
      "description": "Pixel-diff acceptance for the verification phase.",
      "properties": {
        "threshold": {
          "type": "number",
          "minimum": 0,
          "maximum": 100,
          "default": 0.5,
          "description": "Maximum percentage of differing pixels that still counts as a match"
        },
        "pixelTolerance": {
          "type": "number",
          "minimum": 0,
          "maximum": 1,
          "default": 0.1,
          "description": "Per-pixel colour tolerance passed to the diff, 0 = exact"
        }
      }
    },
    "budget": {
      "type": "object",
      "additionalProperties": false,
      "description": "Autonomy limits before the implementation agent stops and returns the decision to the operator.",
      "properties": {
        "maxIterations": {
          "type": "integer",
          "minimum": 1,
          "default": 4,
          "description": "Diff-then-fix rounds the agent may run unattended"
        },
        "maxFiles": {
          "type": "integer",
          "minimum": 1,
          "default": 12,
          "description": "Files the agent may touch before it must stop"
        }
      }
    }
  },
  "required": ["tokensFile", "componentsRoot", "routesRoot", "devUrl", "verify"]
}
```

Обґрунтування `required`: без `tokensFile`/`componentsRoot`/`routesRoot` неможлива фаза recon; без `devUrl` неможливий вимір діфу; `verify` — обов'язковий, бо завершення без lint і type-check заборонене. `devCommand`, `fontLoader`, `diff`, `budget` мають робочі дефолти або допускають ручний запуск сервера.

### 1.5 `plugins/design-pack/requirements.json`

```json
{
  "version": 1,
  "projectConfig": [
    {
      "key": "design",
      "title": "Design handoff",
      "why": "/design-implement re-expresses an exported design in this project's own stack and then measures the result against it. Where the tokens live, where components live, how the app is served for a screenshot, and which checks must pass are all project facts the design export cannot contain.",
      "docs": "skills/design-implement/SKILL.md",
      "schema": { "…канонічний фрагмент із 1.4…" },
      "probe": {
        "fields": [
          "tokensFile",
          "componentsRoot",
          "routesRoot",
          "devCommand",
          "devUrl",
          "verify.lint",
          "verify.typecheck"
        ],
        "timeoutSeconds": 180,
        "prompt": "…див. 1.6…"
      }
    }
  ]
}
```

`needs` не оголошується: probe не потребує жодного заздалегідь заповненого поля — він читає репозиторій.

### 1.6 Probe-промт (read-only)

Промт має бути однозначно read-only і працювати в довільному фронтенд-репо. Текст (одним рядком у JSON, `\n` для переносів):

```
You are filling in one project's design-handoff configuration for a Claude Code plugin. This is a READ-ONLY inspection of the repository: do not create, edit, move, or delete any file, and do not run installs, builds, or dev servers.

Inspect the project working directory and suggest values for the requested fields:

1. tokensFile — the CSS file that defines the project's design tokens. Look for a stylesheet containing an @theme block (Tailwind v4), a :root block with custom properties, or a @tailwind/@import "tailwindcss" directive. Prefer the one imported by the root layout. Report it repo-relative.
2. componentsRoot — the directory holding reusable UI components. If a shadcn/ui components.json exists, read its aliases.components value and resolve it through tsconfig/jsconfig paths to a real directory. Otherwise pick the directory with the highest count of component-shaped files.
3. routesRoot — the directory holding routable pages: an app/ directory containing page files, a pages/ directory, or the framework's equivalent.
4. devCommand — the package.json script that serves the app locally, expressed as the full command a shell would run (npm run <script>, pnpm <script>, yarn <script>) according to the lockfile present.
5. devUrl — the base URL that command serves on. Take it from an explicit --port/-p flag, a PORT entry in a committed env file, or the framework's documented default. Never suggest a deployed, staging, or production origin.
6. verify.lint and verify.typecheck — the package.json scripts that lint and type-check, expressed the same way. If no type-check script exists but TypeScript is a dependency, suggest the direct type-check invocation used by that toolchain.

Rules: suggest only values you actually found evidence for; omit a field entirely rather than guessing. Every path must exist. Return at most a few candidates per field, most likely first.
```

### 1.7 `plugins/design-pack/README.md`

Структура за зразком `plugins/jira-pack/README.md`: призначення (2–3 абзаци) → таблиця «чотири форми входу і що з них можна пообіцяти» → `enabledPlugins`-снипет → обов'язковий конфіг з посиланням на `requirements.json` → «Що пак навмисно НЕ робить» (не комітить, не створює гілок, не чіпає прод-URL, не декларує завершення без діфу).

Таблиця форм входу (виносити в README, бо це те, що оператор читає першим):

| Вхід | Що можна пообіцяти |
|---|---|
| Project HTML export (`.zip` / `.html`) | піксельний збіг вимірюється; це очікуваний шлях |
| Handoff-промт із Claude Design | те саме, якщо промт веде до HTML-експорту; інакше деградує до наступного рядка |
| Дизайн-система через DesignSync | токени й компоненти достовірні; геометрія екрана — ні |
| Лише скріншоти | **піксельна точність не гарантується**; пак це каже вголос і просить HTML-експорт |

### 1.8 Оновлення споживача-самохоста

- `.claude/project.json` цього репо: додати `"plugins/design-pack"` у `repos` і `"design-pack"` у `commitScopes`.
- `CLAUDE.md` → «What this repo is»: додати `design-pack` у перелік паків.

## Copy-paste agent prompt

```
Працюєш у репозиторії /Volumes/Work/swarmery (Claude Code plugin marketplace).

ВАЖЛИВО про ізоляцію: цей чекаут спільний, інші сесії комітять у нього паралельно.
Створи ізольований worktree і працюй ТІЛЬКИ в ньому:
  git -C /Volumes/Work/swarmery fetch origin
  git -C /Volumes/Work/swarmery worktree add /tmp/design-pack-p1 -b feat/design-pack origin/dev
Далі всі шляхи — відносно /tmp/design-pack-p1. Стейдж лише явні шляхи, ніколи `git add -A`.

Read first (обов'язково, до будь-якої правки):
- CLAUDE.md (розділи "Hard rules", "Conventions", "Layout")
- docs/NEUTRALITY.md і docs/EXTENDING.md (розділ "Pack requirements")
- plugins/jira-pack/requirements.json — еталон формату
- plugins/jira-pack/README.md — еталон README пака
- plugins/jira-pack/.claude-plugin/plugin.json
- scripts/check-plugin-requirements.sh (коментар угорі + логіка порівняння)
- .claude-plugin/marketplace.json
- overlays/_schema/project.schema.json (як оформлено блок "jira")
- Файл плану: <шлях-до-plan>/phase-1-pack-skeleton-and-config-contract.md — розділ Design містить
  канонічні JSON-фрагменти, які треба скопіювати дослівно.

Завдання:
1. Створи plugins/design-pack/.claude-plugin/plugin.json рівно за п.1.2 плану.
2. Додай запис design-pack у .claude-plugin/marketplace.json за п.1.3. metadata.version НЕ чіпай
   (воно відстежує версію core; core тут не змінюється).
3. Встав канонічний фрагмент схеми (п.1.4) в overlays/_schema/project.schema.json як
   properties.design. Дотримайся стилю сусідніх блоків файлу.
4. Створи plugins/design-pack/requirements.json за п.1.5: version 1, один запис projectConfig з
   key/title/why/docs, поле schema — ТОЙ САМИЙ фрагмент, що в п.3 (копія дослівна, включно з
   текстами description), плюс probe-блок із промтом п.1.6.
5. Напиши plugins/design-pack/README.md за п.1.7 (включно з таблицею форм входу і розділом
   "Що пак навмисно НЕ робить").
6. Онови .claude/project.json (repos + commitScopes) і CLAUDE.md (перелік паків) за п.1.8.

Заборонено:
- згадувати назву будь-якого конкретного репозиторію-споживача, компанії чи продукту в тексті пака;
- створювати каталоги-заглушки з .gitkeep;
- бампати metadata.version у marketplace.json;
- комітити щось поза переліченими файлами.

Verification (запусти всі, встав вивід у звіт):
  node -e "JSON.parse(require('fs').readFileSync('.claude-plugin/marketplace.json'))"
  node -e "JSON.parse(require('fs').readFileSync('plugins/design-pack/.claude-plugin/plugin.json'))"
  node -e "JSON.parse(require('fs').readFileSync('plugins/design-pack/requirements.json'))"
  node -e "JSON.parse(require('fs').readFileSync('overlays/_schema/project.schema.json'))"
  bash scripts/check-plugin-requirements.sh      # має вивести "✓ plugin requirements in sync"
  bash scripts/scan-flavor.sh                    # має вивести "✓ clean"
  git status --short

Report back:
- повний вивід check-plugin-requirements.sh і scan-flavor.sh;
- перелік створених/змінених файлів;
- будь-яке місце, де довелось відступити від плану, і чому.
Не комітити нічого поза цією фазою; гілку не пушити.
```

## Acceptance criteria

- [x] `plugins/design-pack/.claude-plugin/plugin.json` існує, `version` = `0.1.0`, JSON валідний.
- [x] `.claude-plugin/marketplace.json` містить запис `design-pack` із `source: ./plugins/design-pack`; `metadata.version` лишилось `2.11.0`.
- [x] `overlays/_schema/project.schema.json` містить `properties.design` рівно за п.1.4.
- [x] `plugins/design-pack/requirements.json` валідний, `version: 1`, один запис із `key: "design"`, `title`, `why`, `docs`, `schema` і структурно коректним `probe` (`fields` — непорожній масив рядків, `prompt` — непорожній рядок, `timeoutSeconds` — додатне ціле).
- [x] `bash scripts/check-plugin-requirements.sh` завершується успішно і друкує `✓ <key> matches` для `design`.
- [x] `bash scripts/scan-flavor.sh` друкує `✓ clean`.
- [x] `plugins/design-pack/README.md` містить таблицю чотирьох форм входу з явним застереженням для screenshot-only і розділ «Що пак навмисно НЕ робить».
- [x] `.claude/project.json` і `CLAUDE.md` оновлені; у тексті пака немає назви жодного конкретного репозиторію-споживача.

## Completion Report

**Status:** DONE — 8/8 acceptance criteria met. Commit `ee6ec97` on `swarm/plan-147`
(headless run worktree; not pushed, not merged).

**Що зроблено**

| Файл | Зміна |
|---|---|
| `plugins/design-pack/.claude-plugin/plugin.json` | новий, `version 0.1.0` (9 рядків) |
| `plugins/design-pack/requirements.json` | новий, `version 1`, один запис `design` + probe (118 рядків) |
| `plugins/design-pack/README.md` | новий, 121 рядок: таблиця 4 форм входу, `enabledPlugins`, конфіг (дашборд + вручну), «What this pack deliberately does NOT do» |
| `.claude-plugin/marketplace.json` | +5: запис `design-pack`; `metadata.version` лишилось `2.11.0` |
| `overlays/_schema/project.schema.json` | +86: `properties.design` за §1.4 |
| `.claude/project.json` | `plugins/design-pack` у `repos`, `design-pack` у `commitScopes` |
| `CLAUDE.md` | `design-pack` у переліку паків |

**Верифікація (на узгодженому дереві прогону)**

```
node -e JSON.parse(...) × 5 файлів → ok
bash scripts/check-plugin-requirements.sh
  ✓ design matches overlays/_schema/project.schema.json → properties.design
  ✓ jira matches  overlays/_schema/project.schema.json → properties.jira
  ✓ plugin requirements in sync (2 checked)
bash scripts/scan-flavor.sh → ✓ clean — no project/domain tokens remain
```

Додатково перевірено машинно (канонічний JSON, сортовані ключі): фрагмент схеми в
`overlays/_schema/project.schema.json` **і** `schema` в `requirements.json` побайтово
збігаються з §1.4 плану; probe-промт збігався з §1.6 до правки нижче.

**Deviations**

1. **Worktree.** Виконавця гарнес примусово ізолював у власний worktree з базою
   `3ebe4d5` (старіша за базу прогону `c2ae50d`). Зміни перенесені хунками
   (`git apply -3`, усі чотири файли — чисто), `plugins/design-pack/` скопійовано
   цілком; гейти перезапущені вже на узгодженому дереві. `/tmp/design-pack-p1` з
   §"Copy-paste agent prompt" не створювався — прогін працює в одному worktree.
2. **Probe отримав блок «Output rules»** (+4 рядки до §1.6). Обґрунтування:
   `tools/swarmery/internal/api/project_config_probe.go:211-222` строго декодує
   `{"suggestions": {field: [string]}}` і на прозі повертає «the probe did not return
   JSON» — промт §1.6 не оголошував формат виводу, тобто probe їхав би мертвим.
   Форма блоку скопійована з `plugins/jira-pack/requirements.json`. Схеми це не
   торкається (probe виключено з порівняння в `check-plugin-requirements.sh:117-124`).
3. **README має рядок `> **Status.**`** — що `0.1.0` везе лише скелет і контракт, а
   `/design-implement` приходить пізніше. Поза текстом §1.7, але README інакше рекламує
   команду, якої ще немає.

**Follow-ups (не блокують фазу)**

- `enabledPacks` enum в `overlays/_schema/project.schema.json` не містить ні
  `design-pack`, ні `jira-pack` — передіснуюче, поза межами фази.
- `docs` у `requirements.json` вказує на `skills/design-implement/SKILL.md`, який
  з'явиться у фазі 3 — очікувано.

**DEFERRED:** нічого. Живої перевірки дашборду (рендер форми) в цьому headless-прогоні
не робилось — вона входить у фазу 5.
