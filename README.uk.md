<div align="center">

<a href="https://atretyak1985.github.io/swarmery/uk/"><img src="site/favicon.svg" width="72" alt="Swarmery"></a>

# Swarmery

### Керуйте агентами Claude Code як флотом — а не як купою вкладок у терміналі.

[English](README.md) · **Українська**

Swarmery — це застосунок і дашборд для Claude Code. Він показує всі сесії на вашій машині в одному вікні, підказує, які
з них чекають на вас, і дає відповісти просто там. Більша робота починається з плану: агенти виконують його фаза за фазою,
кожну в окремому git worktree, а ви бачите, скільки це коштувало. Сесії, плани й історія лишаються на вашій машині. Акаунт не потрібен.

**[Завантажити](#завантажити)** · **[Сайт](https://atretyak1985.github.io/swarmery/uk/)** · **[Можливості](https://atretyak1985.github.io/swarmery/uk/features/)** · **[Відео](https://atretyak1985.github.io/swarmery/uk/videos/)** · **[Плагіни](https://atretyak1985.github.io/swarmery/uk/plugins/)** · **[Почати](https://atretyak1985.github.io/swarmery/uk/install/)** · **[Документація](docs/TOUR.md)** · **[Блог](https://swarmery.substack.com)** · **[X @SwarmeryDev](https://x.com/SwarmeryDev)**

[![Фреймворк: Apache-2.0](https://img.shields.io/badge/framework-Apache--2.0-blue)](LICENSE) [![Центр керування: PolyForm NC](https://img.shields.io/badge/control%20plane-PolyForm%20NC%201.0.0-blue)](tools/swarmery/LICENSE) [![CI маркетплейсу](https://github.com/atretyak1985/swarmery/actions/workflows/ci.yml/badge.svg)](https://github.com/atretyak1985/swarmery/actions/workflows/ci.yml) [![CI центру керування](https://github.com/atretyak1985/swarmery/actions/workflows/swarmery-ci.yml/badge.svg)](https://github.com/atretyak1985/swarmery/actions/workflows/swarmery-ci.yml) ![Лише локально](https://img.shields.io/badge/data-100%25%20local-brightgreen) ![Go](https://img.shields.io/badge/Go-1.25-00ADD8) ![React](https://img.shields.io/badge/React-19-61DAFB)

<img src="docs/screenshots/readme/today.webp" width="900" alt="Сторінка Today: що чекає на вас, що працює зараз і скільки коштували останні сім днів">

<sub>На скриншотах вигадані проєкти. Краще подивитися? <a href="https://atretyak1985.github.io/swarmery/uk/videos/">75-секундний тур і шість епізодів</a> є на сайті; вони показують попередній вигляд дашборду.</sub>

</div>

## Завантажити

| Система | Інсталятор |
|---|---|
| **macOS** (Apple Silicon та Intel) | [Swarmery-0.1.0-macos-universal.dmg](https://github.com/atretyak1985/swarmery/releases/download/desktop-v0.1.0/Swarmery-0.1.0-macos-universal.dmg) |
| **Windows** 10/11, x64 (потрібен WSL2) | [Swarmery-0.1.0-windows-x64-setup.exe](https://github.com/atretyak1985/swarmery/releases/download/desktop-v0.1.0/Swarmery-0.1.0-windows-x64-setup.exe) |
| **Linux** або macOS без застосунку | [одна команда](#швидкий-старт) в терміналі |

Під час першого запуску застосунок запропонує встановити потрібну йому фонову службу. Далі він сам повідомляє про нову
версію й оновлюється, коли ви погодитеся. Усі версії: [застосунок](https://github.com/atretyak1985/swarmery/releases?q=desktop-v) ·
[служба](https://github.com/atretyak1985/swarmery/releases?q=swarmery-v).

> [!NOTE]
> Застосунок ще не підписаний Apple чи Microsoft, тому система один раз попередить. **macOS:** перетягніть
> Swarmery в Applications, відкрийте, натисніть **Done**, а потім **Open Anyway** у **System Settings → Privacy & Security**.
> Або виконайте `xattr -d com.apple.quarantine /Applications/Swarmery.app`.
> **Windows:** **More info** → **Run anyway**. Докладніше: [tools/desktop/README.md](tools/desktop/README.md).

## Швидкий старт

Встановили застосунок? Відкрийте його: сесії, які ви вже запускали, будуть там. Якщо хочете дашборд у браузері:

```bash
curl -fsSL https://raw.githubusercontent.com/atretyak1985/swarmery/main/scripts/install.sh | bash
swarmery serve                            # далі відкрийте http://localhost:7777
```

Swarmery читає транскрипти, які Claude Code і так пише в `~/.claude/projects/`, тож нічого додатково налаштовувати
не треба. Щоб прочитати скрипт перед запуском:

```bash
url=https://raw.githubusercontent.com/atretyak1985/swarmery/main/scripts/install.sh
curl -fsSL "$url" -o install.sh && less install.sh && bash install.sh
```

Далі [налаштуйте проєкт](#налаштування-проєкту): одна команда пише його конфіг `.claude/`.

## Що він робить

- **Видно все.** Кожна сесія в кожному проєкті наживо: що робить агент, що він змінив і скільки це коштувало.
- **Відповіді в одному місці.** Запити дозволу й питання агентів чекають в одній черзі; запит, що повторюється, можна перетворити на правило.
- **Передавайте роботу цілими частинами.** Запустіть одну фазу плану або весь план. Кожна фаза працює у власному git worktree, а результат оцінює окрема перевірка.
- **Покращуйте агентів.** Swarmery порівнює кожен запуск із прогнозом і пропонує уроки та зміни; без вашої згоди нічого не застосується.
- **Спільні агенти для всіх проєктів.** Маркетплейс плагінів Claude Code: `core` і пакети на вибір, оновлення через `/plugin update`.

Тур місце за місцем — у [docs/TOUR.md](docs/TOUR.md).

### Needs you — [епізод 2](https://atretyak1985.github.io/swarmery/uk/features/inbox/)

Усе, що чекає на ваше рішення, в одному списку. Дайте відповідь агентові, вибравши варіант, або дозвольте команду один раз чи для всього проєкту. Можна працювати з клавіатури.

<table><tr><td width="50%" valign="top"><a href="docs/screenshots/readme/question.webp"><img src="docs/screenshots/readme/question.webp" alt="Агент питає, а не вгадує; ваш вибір стає відповіддю"></a><br><sub>Агент питає, а не вгадує; ваш вибір стає відповіддю</sub></td><td width="50%" valign="top"><a href="docs/screenshots/readme/permission.webp"><img src="docs/screenshots/readme/permission.webp" alt="Команда чекає, доки ви її дозволите"></a><br><sub>Команда чекає, доки ви її дозволите</sub></td></tr></table>

### Сесії — [епізод 4](https://atretyak1985.github.io/swarmery/uk/features/sessions/)

Сесії згруповано за тим, що їм потрібно: чекають на вас, працюють, завершені. Відкрийте сесію, щоб прочитати чат, пройти її кроки, переглянути дифф і відповісти.

<table><tr><td width="50%" valign="top"><a href="docs/screenshots/readme/session.webp"><img src="docs/screenshots/readme/session.webp" alt="Одна сесія: чат, вартість і що вона змінила"></a><br><sub>Одна сесія: чат, вартість і що вона змінила</sub></td><td width="50%" valign="top"><a href="docs/screenshots/readme/steps.webp"><img src="docs/screenshots/readme/steps.webp" alt="Кожен крок, разом із помилкою, яку агент виправив"></a><br><sub>Кожен крок, разом із помилкою, яку агент виправив</sub></td></tr></table>

### Плани — [епізод 1](https://atretyak1985.github.io/swarmery/uk/features/planning/)

Опишіть, що потрібно. Планувальник ставить по одному питанню й пише план: фази, залежності між ними й ознаки, за якими видно, що фазу завершено. План лежить у вашому репозиторії звичайним Markdown.

<table><tr><td width="50%" valign="top"><a href="docs/screenshots/readme/plan.webp"><img src="docs/screenshots/readme/plan.webp" alt="План: що вже готово, що можна запускати й що чекає"></a><br><sub>План: що вже готово, що можна запускати й що чекає</sub></td><td width="50%" valign="top"><a href="docs/screenshots/readme/phase.webp"><img src="docs/screenshots/readme/phase.webp" alt="Одна фаза та її критерії приймання"></a><br><sub>Одна фаза та її критерії приймання</sub></td></tr></table>

### Здоров’я — [епізод 3](https://atretyak1985.github.io/swarmery/uk/features/health/)

Куди пішли гроші й токени за проєктом, моделлю чи агентом, і що сповільнювало агентів: заборонені інструменти, повторювані помилки, час очікування на вас.

<a href="docs/screenshots/readme/health.webp"><img src="docs/screenshots/readme/health.webp" width="900" alt="Витрати за два тижні одним реченням і проєкт, на який пішло найбільше"></a>

### Навчання і знання — [епізоди 5](https://atretyak1985.github.io/swarmery/uk/features/learning/) і [6](https://atretyak1985.github.io/swarmery/uk/features/knowledge/)

**Learning** збирає уроки із запусків, що розійшлися з прогнозом, разом із доказами. **Knowledge** тримає в одному редакторі те, що проєкт знає про себе: інструкції, нотатки пам’яті й карту архітектури.

## Навіщо

Ви відкриваєте п’ять сесій Claude Code у трьох репозиторіях. Одна чекає на запит дозволу,
якого ви так і не побачили. Ще одна спалила $20, знову й знову запускаючи той самий тест, що падає. Третя закінчила годину тому.
Дізнаєтеся ви про це, перебираючи вкладки терміналу.

Swarmery дає цьому флоту одне вікно — а потім замикає цикл.

---

## Налаштування проєкту

Інсталятор завантажує бінарник релізу для вашої платформи (macOS і Linux, amd64 і arm64),
звіряє його з `SHA256SUMS` і кладе в `~/.local/bin` (`SWARMERY_INSTALL_DIR` змінює теку,
`SWARMERY_VERSION` фіксує реліз). Готові бінарники — на сторінці
[Releases](https://github.com/atretyak1985/swarmery/releases); збірка з коду описана в розділі
[Робота над самим swarmery](#робота-над-самим-swarmery).

`swarmery install` реєструє сервіс launchd (macOS) або юніт `systemd --user` (Linux), тож демон
стартує разом із машиною. Запускайте його знову після кожного встановлення релізу: сервіс і хуки
проєкту запускають копію з `~/.swarmery/bin`, а не ту, яку щойно замінив інсталятор
([деталі](tools/swarmery/README.md#install-as-a-service-and-upgrading-it)).

Swarmery спостерігає саме за CLI `claude`. Якщо його ще немає, встановіть окремо.

### 1 — Підключіть проєкт

З будь-якого репозиторію одна ідемпотентна команда пише його конфіг `.claude/` і виділяє
простір імен у робочому просторі:

```bash
cd /path/to/your/project
swarmery onboard <project-slug> [pack ...]
#   пакети: web-pack | iot-pack | uav-pack | infra-pack | lsp-pack
#           claude-eng-pack | graphify-pack | graft-pack | architecture-pack
#           jira-pack | accounts-pack | design-pack | review-pack
```

Потім відкрийте нову сесію Claude Code і прийміть запит довіри до маркетплейсу `swarmery` —
проєкт з’явиться в дашборді.
(`scripts/init.sh` — двійник цієї команди на чистому bash.)

Робочі артефакти — плани, теки задач, ретроспективи — за замовчуванням лягають у `$HOME/swarmery-workspace`.
Інше місце задає `SWARMERY_WORKSPACE_ROOT` (демон) / `AGENT_WORKSPACE_ROOT`
(плагіни).

> [!TIP]
> **Ігноруйте `.serena/` і `.swarmery/` на рівні машини, а не в кожному проєкті.** `.serena/` (стан
> мовного сервера Serena MCP, `lsp-pack`) і `.swarmery/` (документ фази, який swarmery тимчасово кладе
> у worktree запуску фази — `internal/worktree/plandoc.go`; прибирається разом із worktree
> і не має його пережити) можуть опинитися в дереві *будь-якого* підключеного проєкту, а не лише
> того, де ви їх помітили вперше. Жоден не ігнорується за замовчуванням, тож широкий `git add -A` —
> або власний коміт фонового запуску — може справді їх закомітити; таке вже траплялося. Додайте обидва
> до **глобального** git ignore, а не до відстежуваного `.gitignore` кожного проєкту:
> ```
> **/.serena/
> **/.swarmery/
> ```
> Git за замовчуванням читає `~/.config/git/ignore`, налаштовувати `core.excludesfile` не треба.

### 2 — Перенаправте запити дозволу в дашборд (необов’язково)

```bash
swarmery hooks install       # встановлює шим хуків PreToolUse / Stop
```

Тепер кожен запит дозволу й `AskUserQuestion` з’являється в **Needs you** дашборду з повним
контекстом, де б ви не були. Шим працює за принципом **fail-open**: якщо демон не запущений, шим тихо
завершується, і Claude Code, як завжди, питає вас у терміналі.

<details>
<summary><b>Увімкнути кнопку «＋ new project» у дашборді</b></summary>

Запис `.claude/` за довільним шляхом вмикається лише явно. Тому ендпоінт підключення вимкнений,
доки ви не дозволите батьківські теки, у які йому можна писати:

```bash
SWARMERY_ONBOARD_ROOTS="$HOME/projects" ./tools/swarmery/swarmery serve
# зберегти це в сервісі launchd (macOS):
./tools/swarmery/swarmery install --onboard-roots "$HOME/projects"
```

Без цього кнопка (і `POST /api/projects/onboard`) повертає `403 onboarding is disabled`.
CLI `swarmery onboard` працює завжди.

</details>

---

**Тур дашбордом місце за місцем — Today (сьогодні), Inbox (вхідні), Needs you (черга «потребує вас»), Sessions (сесії), Plans (плани),
Health (здоров’я), Learning (навчання), Knowledge (знання), Docs (документація), System (система), Settings (налаштування) — у [docs/TOUR.md](docs/TOUR.md); на
[сайті](https://atretyak1985.github.io/swarmery/uk/) кожна можливість має свою сторінку й епізод.**

---

## Як замикається цикл

```mermaid
flowchart LR
    CC["Claude Code session"] -->|JSONL transcript| ING[Ingest]
    CC -->|PreToolUse hook| APPR[Inbox approvals]
    ING --> DB[(local SQLite)]
    APPR --> DB
    DB --> UI["Dashboard :7777"]
    UI -->|approve / deny| CC
    UI -->|Run phase| DISP[Dispatcher]
    DISP -->|git worktree| AGENT["headless claude -p"]
    AGENT --> VER[Verify]
    VER --> DB
    DB --> ADV[Health advisor]
    ADV -->|agent-rewrite proposal| REVIEW["you review the diff"]
    REVIEW --> PLUGINS["plugins/** → /plugin update"]
    PLUGINS --> CC
```

Сесії дають докази, докази дають рекомендації, рекомендації стають переглянутими змінами
самих агентів, а маркетплейс доставляє ці зміни в кожен проєкт.

---

## Маркетплейс плагінів

Друга половина репозиторію. Систему агентів, скопійовану між проєктами, швидко роз’їдає: підстановки
накопичуються, файли розходяться, кожне покращення доводиться переносити N разів. Swarmery замінює це
рідним механізмом плагінів Claude Code — **з версіями semver**, **із просторами імен** (`core:tech-lead`),
**з оновленнями** (`/plugin update`). Проєкти фіксують перевірену версію й переходять на нову, коли її піднімуть.

Описи пакетів у таблиці беруться з маніфесту маркетплейсу, тому лишаються англійською.

<!-- BEGIN generated:packs -->
| Плагін | Що всередині |
|---|---|
| **`core`** | Фреймворк, незалежний від постачальника, який вмикає кожен споживач: 7 агентів з власним судженням (tech-lead, implementation-agent, researcher, code-reviewer, … — див. `plugins/core/AGENTS.md`), 42 скіли із поступовим розкриттям, 9 команд, хуки життєвого циклу й безпеки, statusline і CLI робочого простору `agent-work`, що знає про проєкт. |
| `uav-pack` | UAV/drone domain pack: MAVLink-style telemetry, mission planning, embedded/edge runtime. |
| `iot-pack` | IoT domain pack: BLE communication, device telemetry, health-metrics processing. |
| `web-pack` | Web/marketing domain pack: SEO, i18n, landing-page CRO, Figma-to-code styling. |
| `infra-pack` | Infrastructure & delivery domain pack: Kubernetes/Helm, GitOps promotion, IaC, GitLab CI, cloud CI auth (GCP + AWS), Keycloak. |
| `lsp-pack` | Semantic code-navigation pack: Serena LSP MCP server. Requires the serena binary (uv) on the machine. |
| `claude-eng-pack` | Claude-engineering pack: skills for building/auditing Claude agent systems — agent architecture, tool/MCP design, prompt engineering, Claude Code config, context reliability. |
| `graft-pack` | Context-graph pack: the graft skill plus two hooks — coverage-gated file:line locators injected into a prompt before the first grep, and a blast-radius note after every edit. Requires the graft CLI on the machine. |
| `graphify-pack` | Knowledge-graph pack: the /graphify skill — repo/folder → persistent knowledge graph with query/path/affected tools and HTML/JSON/Neo4j exports. Requires the graphify CLI on the machine. |
| `architecture-pack` | Repo-wide architecture map: /architecture-map generates a machine-readable JSON contract (layers, modules, file-anchored flows) + self-contained HTML viewer, freshness-stamped per commit; the swarmery dashboard serves both on its Architecture page. Also /visualize: turn a document or an explanation into one interactive, self-contained HTML explainer page. |
| `jira-pack` | Issue-tracker pack: /jira-fix drives any Jira ticket end-to-end — access preflight, defect-or-change triage, reproduction or test-first evidence, delegated fix/implementation, evidence comment, QA transition. Requires an Atlassian MCP provider enabled on the machine. |
| `accounts-pack` | Multi-account pack: bind a project to one of several Claude Code accounts and run every session under it — /account, a shell wrapper, an optional shell function, and a wrong-account warning. The binding is machine-local, and a binding file committed to git is ignored. Requires the swarmery CLI. |
| `design-pack` | Design pack: /design-review scores an existing UI (and how generic it looks), /design-new and /design-redesign build a direction mined from the product's own world instead of the default AI look — slop scan, three-width screenshots, a fresh-eyes review; /design-implement takes an exported design and re-expresses it in the project's stack pixel-accurately — computed-style token inventory, reuse-vs-create recon, an approval gate, and a measured pixel diff as the completion criterion. |
| `review-pack` | Pull-request review pack: /pr-review reviews a GitHub PR and posts verified inline findings, or triages the reviewer comments on it — verify each against the code, fix the valid ones behind the repo's gates, rebut the rest with file:line evidence, reply in-thread. Requires the gh CLI. |
| `swarmery-link` | Live-session sensor mod (function hooks): reports turn boundaries, tool calls by name and input hash, context fill, rate limits and cost to a local swarmery daemon over its token-guarded link API. The sensor never blocks or rewrites anything; silent when the daemon's token file is absent. With the opt-in control option the dashboard can stop the session's running turn and send it prompts; with the opt-in forecast option one haiku call per user turn predicts what the turn will touch and the daemon scores the forecast against the actual (paths and numbers only); with the opt-in approvals option a permission ask goes to the swarmery approvals queue first and an AskUserQuestion can be answered from the dashboard, the shim or the native dialog taking over whenever the daemon does not decide; with the opt-in swarm option it logs messages between sessions, keeps a shared registry of the files each session is editing (an advisory line when two live sessions edit one file), and lets the dashboard message a session; with the opt-in planBand option a band above the prompt shows the session's swarmery plan phase and its checklist (/phase opens it, criteria tick from the terminal) and a line under the answer flags an editing turn that looks off the running phase. Requires the swarmery daemon. |
| `guard-pack` | Guard mod pack (function hooks): keeps file tools inside the project's roots, redacts secret-shaped values in tool results before Claude sees them (the raw output may still be kept in the local transcript; see the pack README's Limits), routes production-deploy shell commands to the native ask dialog, and can hide agents of packs the project has not enabled. Policy comes from .claude/project.json at runtime. Needs neither core nor the swarmery daemon. |
<!-- END generated:packs -->

Кожен пакет вмикається окремо для кожного проєкту й потребує `core`, крім `guard-pack`, який працює самостійно.

### Як підключити

Одна команда з кореня проєкту (деталі — у [docs/ONBOARDING.md](docs/ONBOARDING.md)):

```bash
bash <swarmery-repo>/scripts/init.sh <project-slug> [pack ...]
```

Або вручну, у `.claude/settings.json` проєкту:

```jsonc
{
  "extraKnownMarketplaces": {
    "swarmery": { "source": { "source": "github", "repo": "atretyak1985/swarmery" } }
  },
  "enabledPlugins": {
    "core@swarmery": true,
    "web-pack@swarmery": true
  },
  "env": { "AGENT_PROJECT": "your-project" }
}
```

Потім покладіть конфіг свого проєкту в `.claude/project.json` (схема — в `overlays/_schema/`,
еталонний оверлей — в `overlays/example/`). Агенти, скіли й хуки `core` читають його під час виконання:
репозиторії, головний застосунок, хмарні налаштування, доменні терміни. **Нічого специфічного для проєкту
в плагін не вшивається** (політика: [docs/NEUTRALITY.md](docs/NEUTRALITY.md); у CI це перевіряє
`scripts/scan-flavor.sh`, який має звітувати нуль збігів).

### Моди

`swarmery-link` і `guard-pack` — це **моди**: плагіни з функціональних хуків (по одному
TypeScript-модулю хуків), які працюють усередині сесії, а не як shell-скрипти; потрібен Claude Code
2.1.287 або новіший. `swarmery-link` дає дашборду живий канал у кожну сесію: статус, заповненість
контексту й вартість у ту мить, коли вони змінюються, а з необов’язковими опціями — Stop і надсилання
промпту, погодження, повідомлення рою, смугу плану над промптом і прогноз на кожен хід. `guard-pack`
тримає файлові інструменти в межах проєкту, вирізає секрети з результатів інструментів і питає перед
розгортанням у production — і все це без демона. Обидва вимкнені, доки проєкт їх не ввімкне; опції
задаються в користувацьких налаштуваннях, а не в проєктних. Як їх увімкнути, файл токена, усі опції, що
показує `claude plugin validate` і як кожен деградує: [docs/MODS.md](docs/MODS.md).

### Принципи побудови

- **Ізоляція між проєктами.** Увімкнений swarmery нічого не забирає: власні `.claude/agents/` проєкту
  й далі перемагають за іменем — це задуманий механізм перевизначення, а не форк. Робочі артефакти живуть
  в окремому просторі імен кожного проєкту (`AGENT_WORKSPACE_ROOT` + `AGENT_PROJECT`), тож клієнти ніколи
  не ділять контекст.
- **Фреймворк ≠ робочий простір.** Плани, сесії й теки задач живуть в окремому приватному репозиторії
  робочого простору, ніколи не тут.
- **Правило просування** ([docs/EXTENDING.md](docs/EXTENDING.md)): компоненти народжуються
  локально в проєкті, переходять у доменний пакет, коли знадобляться другому проєкту, а потім у `core`, коли
  знадобляться всім. **Рух лише вгору.**
- **Явний semver** у кожному `plugin.json`: зміну, запушену без підняття версії, жоден споживач
  ніколи не отримає.

---

## Конфігурація

<details>
<summary><b>Довідник CLI</b></summary>

| Команда | Призначення |
|---|---|
| `serve` | Запускає демон і дашборд на `:7777`. |
| `onboard` / `offboard` / `attach` | Бере теку під керування swarmery (пише `.claude/`) або скасовує це. |
| `hooks install\|uninstall\|status` | Встановлює шим хуків дозволу й зупинки в налаштування Claude Code. |
| `hook <permission-request\|stop>` | Сам шим: його викликає Claude Code, завершується завжди з кодом 0. |
| `console` | Інтерактивний TUI: живий потік подій, погодження y/n, пауза диспетчера. |
| `status` / `service-status` | Знімок стану запущеного демона / стан сервісу launchd. |
| `install` / `uninstall` | Реєструє або прибирає сервіс автозапуску launchd (macOS). |
| `ingest` / `backfill` / `wscan` / `sysscan` | Разові проходи індексації (транскрипти, робочий простір, конфіг машини). |
| `backup` / `prune` / `recost` | Знімок БД (безпечно під час роботи), згортання й видалення старих рядків, переоцінка сесій. |

</details>

<details>
<summary><b>Змінні середовища</b></summary>

| Змінна | За замовчуванням | Дія |
|---|---|---|
| `SWARMERY_PORT` | `7777` | Порт, який слухає демон. |
| `SWARMERY_PROJECTS_ROOTS` | `~/.claude/projects` | Корені транскриптів через кому — по одному на кожну теку конфігу Claude Code, для машин із кількома підписками через `CLAUDE_CONFIG_DIR`. `auto` — кожен наявний `~/.claude*/projects`. Корінь, якого на цій машині немає, потрапляє в лог і пропускається. Кожна сесія отримує позначку акаунта, який називає її корінь (`~/.claude-work` → `work`, звичайний `~/.claude` → типовий), тож список сесій фільтрується за підпискою, а `GET /api/stats/breakdown?by=account` ділить вартість за тарифними планами. |
| `SWARMERY_PROJECTS_ROOT` | *(не задано)* | Застаріла форма попередньої змінної в однині; сприймається як список з одного елемента. |
| `SWARMERY_WORKSPACE_ROOT` | `~/swarmery-workspace` | Корінь приватного репозиторію робочого простору (плани, задачі). |
| `SWARMERY_EXCLUDE` | `/tmp/*,/private/tmp/*` | Шляхи проєктів через кому, які треба ігнорувати. |
| `SWARMERY_ONBOARD_ROOTS` | *(порожньо — вимкнено)* | Список дозволених батьківських тек, у яких дашборд може підключати проєкти. |
| `SWARMERY_SETTINGS_OVERLAYS` | `~/.swarmery/overlays.json` | Шлях до опису файлів налаштувань, які також діють для заданих коренів проєктів. Це для проєктів, чий набір плагінів підставляється з пріоритетом CLI (`claude --settings <file>`), а не комітиться в репозиторій. Див. [Оверлеї налаштувань](#settings-overlays) нижче. Якщо файлу немає або він зіпсований, виявлення тихо обмежується репозиторієм. Замінено прив’язкою estate (`swarmery.estate` у `.claude/settings.local.json`); лишається для налаштувань, старших за estate. |
| `SWARMERY_SYSTEM_READONLY` | `0` | `1` забороняє **будь-які** записи конфігу й пам’яті — безпечно для спільних машин. |
| `SWARMERY_DISPATCH` | on | `0`/`false`/`off` вимикає диспетчер дошка→агент. |
| `SWARMERY_AUTOVERIFY` / `SWARMERY_ROUTINES` / `SWARMERY_AUTOPROVISION` | on | Вимикачі перевірки, рутин і автопідготовки пакетів. |
| `SWARMERY_MAX_CONCURRENT` / `SWARMERY_MAX_WORKTREES` | `2` / `4` | Паралельність диспетчера й стеля для worktree. |
| `SWARMERY_DISPATCH_TIMEOUT_MIN` | `45` | Жорсткий тайм-аут на кожен запуск агента з диспетчера. |
| `SWARMERY_MICRO_PLANS` | on | `0`/`false`/`off` вимикає однофазний план, який диспетчер пише в робочий простір проєкту для кожної відправленої картки. |
| `SWARMERY_NOTIFY_URL` / `_EVENTS` / `_TELEGRAM_CHAT` | — | Вихідні вебхук-сповіщення (наприклад, коли чекає погодження). |
| `SWARMERY_CLAUDE_BIN` | `claude` | Шлях до Claude Code CLI, який запускає демон. |

`swarmery install` вшиває в plist launchd усі `SWARMERY_*`, які ви експортували.
Прапорці дублюють більшість змінних (`--port`, `--bind`, `--exclude-projects`, `--workspace-root`, …);
повний список показує `swarmery help`.

<a id="settings-overlays"></a>
**Оверлеї налаштувань.** Зазвичай swarmery вирішує, чи проєкт *керований* (і які пакети він
запускає), за власним `.claude/settings.json` проєкту. Буває, що Claude Code стартує через лаунчер,
який підставляє файл налаштувань із пріоритетом CLI — `claude --settings <file>`, — а `enabledPlugins`
навмисно тримають поза репозиторієм. Тоді демон показав би `managed: false` для проєкту, який
у кожній сесії працює з повним набором плагінів.

Оголосіть додатковий файл налаштувань і корені, до яких він застосовується, — і дашборд
накладе його поверх налаштувань самого репозиторію (за конфлікту ключів перемагає оверлей,
так само як у реальному пріоритеті сесії):

```jsonc
// ~/.swarmery/overlays.json
{
  "overlays": [
    {
      "name": "acme",                                    // label echoed as provenance
      "settingsPath": "~/launcher/orgs/acme/settings.json",
      "roots": ["~/work/acme"]                           // this project and everything under it
    }
  ]
}
```

`~` розгортається в домашню теку. Відповіді API, яких це стосується, отримують поле
`overlaySources` з назвами оверлеїв, що долучилися, тож `managed: true` завжди можна простежити
до джерела. Виявлення **дрейфу** плагінів навмисно лишається в межах репозиторію (його виправлення
пише `settings.json` репозиторію). Тому плагін, увімкнений лише оверлеєм, має статус `unknown`,
а не зелений `ok`: його ніхто не перевіряв.

</details>

---

## Межі та обмеження

Прямо, щоб згодом нічого не стало сюрпризом:

- **Один користувач, лише localhost.** Демон слухає `127.0.0.1`; ендпоінти, що змінюють стан, захищені
  перевіркою локального походження. Автентифікації й багатокористувацької моделі немає — не відкривайте його назовні.
- **Вартість не розкладається по агентах.** Транскрипти Claude Code не записують ходи субагентів,
  тож для агентів і скілів є **лічильники запусків**, а не долари. Вартість на рівні сесії
  й проєкту точна.
- **Сесії планування живуть у пам’яті.** Після перезапуску демон забуває незавершену сесію планування
  (записаний план лишається — це файл).
- **Playbooks — лише перегляд і дублювання.** Візуального редактора немає; редагуйте скопійований файл.
- **Артефакти Graphify демон лише віддає, а не будує.** Він вбудовує наявний `graph.html`;
  генерувати його — справа CLI `graphify`.
- **Автопідготовка генерує файли лише для `architecture-pack`.** Інші пакети тільки встановлюються.
- **macOS — основна платформа; автозапуск на Linux підтримується.** Демон написаний на портативному
  Go. `install` / `uninstall` / `service-status` керують launchd на macOS і юнітом `systemd --user`
  (`~/.config/systemd/user/swarmery.service`) на Linux; шлях для Linux перевірено на фейковому
  менеджері, а не на справжньому в CI.

---

## Робота над самим swarmery

**Що потрібно:** git, Go ≥ 1.25 (старіший Go сам завантажить зафіксований toolchain), Node ≥ 22.

```bash
git clone https://github.com/atretyak1985/swarmery.git
cd swarmery
bash scripts/install-swarmery.sh          # зібрати єдиний бінарник із вбудованим дашбордом
./tools/swarmery/swarmery serve           # слухає :7777
```

```bash
cd tools/swarmery
make build          # знімок документації → бандл vite → go:embed → єдиний бінарник ./swarmery
make test           # go vet ./... && go test ./...
make dev            # демон Go + dev-сервер vite (проксіює /api на :7777)
make install        # перезбирає й підміняє бінарник сервісу та перезапускає його (launchd на macOS, systemd --user на Linux)
```

Перевірки з боку маркетплейсу (повторюють [`ci.yml`](.github/workflows/ci.yml)):

```bash
find plugins scripts -name '*.sh' -exec bash -n {} \;      # синтаксис shell
bash scripts/tests/protect-sensitive-files.test.sh          # поведінка хуків
bash scripts/scan-flavor.sh                                 # перевірка нейтральності — має бути "✓ clean"
```

Встановлені плагіни запускаються з `~/.claude/plugins/cache`, **а не** з вашої робочої копії. Незавершені
зміни плагінів тестуйте через `claude --plugin-dir plugins/core` (прапорець можна повторити для кожного пакета).

Що почитати далі: [docs/ONBOARDING.md](docs/ONBOARDING.md) ·
[docs/PLUGINS.md](docs/PLUGINS.md) · [docs/EXTENDING.md](docs/EXTENDING.md) ·
[docs/NEUTRALITY.md](docs/NEUTRALITY.md) · [docs/WORKFLOW.md](docs/WORKFLOW.md) ·
[ADR 0001 — типові налаштування агентів живуть в upstream](docs/adr/0001-agent-defaults-live-upstream.md) ·
[README центру керування](tools/swarmery/README.md) · [SECURITY.md](SECURITY.md)

---

## Слідкувати за розробкою

Сайт: [atretyak1985.github.io/swarmery/uk](https://atretyak1985.github.io/swarmery/uk/) · серія «будую публічно» на [Substack](https://swarmery.substack.com) ·
новини в [X @SwarmeryDev](https://x.com/SwarmeryDev). Якщо Swarmery вам корисний, ⭐ допоможе іншим його знайти.

## Ліцензія

- Плагіни, скрипти, оверлеї й документація — **Apache-2.0** ([`LICENSE`](LICENSE)). Використовуйте будь-де, зокрема комерційно.
- Центр керування (`tools/swarmery/`) — **PolyForm Noncommercial 1.0.0** ([`tools/swarmery/LICENSE`](tools/swarmery/LICENSE)). Безкоштовно для особистого, навчального й open-source використання.
