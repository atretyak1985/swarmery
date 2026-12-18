# Фаза 4 — Preflight доступу до Jira (provider-agnostic)

| | |
|---|---|
| **Репозиторій** | `/Volumes/Work/swarmery` |
| **Гілка** | `feat/jira-pack` |
| **Залежить від** | Фаза 3 |
| **Блокує** | Фаза 6 |
| **Оцінка** | ~0.5 дня |

## Objective

Зробити перевірку доступу першим і безумовним кроком прогону: якщо Jira недосяжна — жодного write-виклику, натомість звіт, що саме недоступне і як це увімкнути. Резолв інструментів має бути **незалежним від провайдера**, бо активний канал змінюється між сесіями.

## Design

### 1. Чому не можна хардкодити префікс

`plugins/core/skills/jira-tasks/SKILL.md:27` містить:

```
ToolSearch  query: "select:mcp__plugin_atlassian_atlassian__getAccessibleAtlassianResources,…"
```

На цій машині одночасно існують два канали до одного й того ж Jira:

| Канал | Префікс інструментів | Як зʼявляється |
|-------|---------------------|----------------|
| Офіційний плагін `atlassian@claude-plugins-official` | `mcp__plugin_atlassian_atlassian__*` | `.mcp.json` плагіна → `https://mcp.atlassian.com/v1/mcp` |
| claude.ai-конектор Atlassian Rovo | `mcp__claude_ai_Atlassian_Rovo__*` | конектор у налаштуваннях claude.ai |

Імена інструментів **ідентичні**; різниться лише префікс. Протягом одного інтерв'ю доступним був то Rovo, то офіційний плагін (який просив авторизації). Хардкод дав би хибний вердикт «доступу немає» при цілком робочій Jira.

### 2. Скіл `jira-access-preflight`

`plugins/jira-pack/skills/jira-access-preflight/SKILL.md`, frontmatter у стилі core-скілів.

**Крок 1 — резолв інструментів.** Через `ToolSearch` шукати за іменами, не за префіксом:

```
ToolSearch  query: "+jira getTransitionsForJiraIssue transitionJiraIssue addCommentToJiraIssue"
ToolSearch  query: "+atlassian getAccessibleAtlassianResources getJiraIssue"
```

З результату витягнути повні імена інструментів і **зафіксувати спільний префікс на весь прогін**. Далі агент викликає виключно інструменти з цим префіксом — жодного змішування каналів у межах одного прогону (інакше коментар і transition можуть піти від різних облікових записів).

Мінімальний набір, без якого прогін неможливий:

| Інструмент | Навіщо |
|------------|--------|
| `getAccessibleAtlassianResources` | резолв `cloudId` |
| `getJiraIssue` | читання тікета, заголовка й коментарів |
| `getTransitionsForJiraIssue` | пошук QA-переходу |
| `transitionJiraIssue` | переміщення тікета |
| `addCommentToJiraIssue` | коментар з вердиктом |

Бракує **будь-якого** — це «немає доступу», навіть якщо решта є (агент, що вміє читати, але не вміє коментувати, у цьому сценарії марний і небезпечний: він дійшов би до кінця й мовчки нічого не записав).

**Крок 2 — правило пріоритету.** Якщо доступні обидва провайдери: береться той, чий `getAccessibleAtlassianResources` повертає ресурс, що збігається з `jira.baseUrl` з конфігу. Якщо збігаються обидва — пріоритет у плагінного (`mcp__plugin_*`) як явно налаштованого в проєкті, а не в обліковці claude.ai. Обраний провайдер друкується у звіті та в `prompt` картки борду.

**Крок 3 — `cloudId`.** Викликати `getAccessibleAtlassianResources` (без аргументів) і взяти `id` ресурсу, що відповідає `jira.baseUrl`. Збігу немає — це помилка доступу з окремим текстом («токен бачить сайти A, B, але не `<jira-base-url>`»), а не «Jira недоступна взагалі». Будь-який подальший `404` на викликах → перерезолвити `cloudId` один раз, і лише потім здаватись.

**Крок 4 — smoke-перевірка читання.** Прочитати цільовий тікет (`getJiraIssue` з `fields: ["summary","status","description","comment"]`). Успіх тут — єдина умова, за якої прогін іде далі.

### 3. Звіт про відсутній доступ

Якщо будь-який крок провалився — агент зупиняється і друкує структурований звіт:

```
JIRA ACCESS: FAILED
Крок, що впав:      <резолв інструментів | cloudId | читання тікета>
Що саме недоступно: <перелік відсутніх інструментів / сайтів, які видно токену>
Наслідок:           жодного коментаря, transition, гілки чи PR створено не було.

Як увімкнути:
  Варіант A — офіційний плагін Atlassian:
    1. …
  Варіант B — claude.ai-конектор Atlassian Rovo:
    1. …
  Обмеження headless: OAuth-флоу неможливий у неінтерактивній сесії — авторизуйся
  один раз в інтерактивному Claude Code (/mcp) або в налаштуваннях конекторів
  claude.ai, після чого запусти /jira-fix знову.
```

Це **не** виняткова гілка, а один із нормальних результатів прогону — вимога з початкової постановки задачі.

### 4. `references/setup.md`

`plugins/jira-pack/skills/jira-access-preflight/references/setup.md` — покрокове увімкнення обох каналів:

- офіційний плагін: увімкнення в `enabledPlugins`, `.mcp.json` вказує на `https://mcp.atlassian.com/v1/mcp`, авторизація через `/mcp` в інтерактивній сесії;
- claude.ai-конектор: увімкнення в налаштуваннях конекторів claude.ai;
- як перевірити, що доступ є (мінімальний виклик `getAccessibleAtlassianResources`);
- **обмеження headless-режиму**: у прогонах з routines/dispatch інтерактивного OAuth немає — авторизація має бути виконана заздалегідь; якщо токен протух, прогін завершиться цим самим звітом і нічого не зіпсує;
- типові помилки: `404` на всі виклики (протухлий `cloudId` після міграції сайту), видно сайт, але не проєкт (права токена), два провайдери з різними обліковками.

Нейтральність: у документі лише `<jira-base-url>`, `<PROJECT-KEY>`; жодних реальних адрес.

## Agent prompt (copy-paste)

```
Репозиторій: /Volumes/Work/swarmery
Гілка: feat/jira-pack (Фаза 3 має бути виконана: plugins/jira-pack/ уже існує зі
skills/jira-config). Працюй в ізольованому git worktree.

Прочитай спершу:
- plugins/core/skills/jira-tasks/SKILL.md (зверни увагу на рядок 27 — саме цей
  хардкод префікса ми і не повторюємо)
- plugins/jira-pack/skills/jira-config/SKILL.md (звідки береться jira.baseUrl)
- docs/NEUTRALITY.md
- plugins/core/skills/troubleshooting/SKILL.md (стиль діагностичних скілів)

Контекст, який треба врахувати дослівно:
Атлассіанські MCP-інструменти доступні мінімум через два канали з РІЗНИМИ
префіксами й ІДЕНТИЧНИМИ іменами:
  mcp__plugin_atlassian_atlassian__*     (офіційний плагін)
  mcp__claude_ai_Atlassian_Rovo__*       (claude.ai-конектор)
Активний канал змінюється між сесіями, тому резолв іде за ІМЕНЕМ інструмента.

Завдання:
1. Створи plugins/jira-pack/skills/jira-access-preflight/SKILL.md з чотирма кроками:
   (1) резолв інструментів через ToolSearch за іменами (НЕ за префіксом) і
       фіксація знайденого префікса на весь прогін — змішувати канали заборонено;
       обов'язковий набір: getAccessibleAtlassianResources, getJiraIssue,
       getTransitionsForJiraIssue, transitionJiraIssue, addCommentToJiraIssue;
       відсутність будь-якого = немає доступу;
   (2) правило пріоритету при двох активних провайдерах: збіг ресурсу з
       jira.baseUrl, при нічиї — плагінний канал; обраний провайдер друкується;
   (3) резолв cloudId через getAccessibleAtlassianResources + окремий текст
       помилки, коли токен бачить інші сайти, але не потрібний; одна спроба
       перерезолву при 404;
   (4) smoke-читання цільового тікета getJiraIssue з
       fields: ["summary","status","description","comment"].
2. Опиши формат звіту JIRA ACCESS: FAILED (крок, що впав; що саме недоступно;
   явне "жодного write-виклику не зроблено"; два варіанти увімкнення; обмеження
   headless-OAuth). Це нормальний результат прогону, а не аварія.
3. Створи references/setup.md з покроковим увімкненням обох каналів, способом
   перевірки доступу, обмеженням headless-сесій і типовими помилками
   (404 через протухлий cloudId, права токена, дві різні обліковки).
4. Використовуй лише плейсхолдери <jira-base-url> і <PROJECT-KEY>.

Перевірка:
  cd /Volumes/Work/swarmery
  bash scripts/scan-flavor.sh                     # ✓ clean
  head -6 plugins/jira-pack/skills/jira-access-preflight/SKILL.md   # frontmatter
  grep -rn "mcp__plugin_atlassian\|mcp__claude_ai_Atlassian" plugins/jira-pack/
  # обидва префікси мають зустрічатися ЛИШЕ як приклади в поясненні,
  # і в жодному місці не як єдиний очікуваний варіант

Обмеження:
- Агента й команду не створюй (Фаза 6).
- Реальних викликів до Jira не роби — це документ-скіл, а не скрипт.
- Стейдж лише явні шляхи.

Звіт: створені файли, точний перелік інструментів, які перевіряє preflight,
готовий текст звіту про відсутній доступ, і як саме фіксується префікс провайдера.
```

## Acceptance criteria

- [x] `plugins/jira-pack/skills/jira-access-preflight/SKILL.md` існує з коректним frontmatter (`name`, `description`).
- [x] Скіл резолвить інструменти **за іменем** через `ToolSearch` і не містить жодного місця, де єдиним очікуваним варіантом є конкретний префікс.
- [x] Описано фіксацію префікса на весь прогін і заборону змішувати канали.
- [x] Описано детерміноване правило пріоритету при двох активних провайдерах, включно з тим, що обраний канал друкується у звіті.
- [x] Перелічено рівно п'ять обов'язкових інструментів; відсутність будь-якого трактується як «немає доступу».
- [x] Описано резолв `cloudId` і окремий текст помилки для випадку «токен бачить інші сайти».
- [x] Формат звіту `JIRA ACCESS: FAILED` містить: крок, що впав; що саме недоступне; явну гарантію, що жодного write-виклику не зроблено; два варіанти увімкнення; обмеження headless-OAuth.
- [x] `references/setup.md` покриває обидва канали, перевірку доступу, headless-обмеження і типові помилки.
- [x] `bash scripts/scan-flavor.sh` → `✓ clean`; у паку лише `<jira-base-url>` / `<PROJECT-KEY>`.

## Completion Report

Commit: `6a07918` feat(jira-pack): add provider-agnostic Jira access preflight.
Branch `swarm/plan-96`.

What shipped: `plugins/jira-pack/skills/jira-access-preflight/SKILL.md` and its
`references/setup.md`. The skill makes access verification the first unconditional step
of a run, in four steps: resolve the Atlassian MCP tools by NAME through `ToolSearch`
(never by channel prefix) and pin the derived prefix — "everything up to and including
the final `__` before the method name" — for the whole run, with an explicit ban on
calling a second prefix mid-run so a comment and a transition can never come from two
different accounts; a deterministic priority rule when both channels are live (the one
whose `getAccessibleAtlassianResources` matches `jira.baseUrl` wins, a tie goes to the
plugin channel, and the chosen channel is always printed); `cloudId` resolution with a
distinct error text for "the token can see other sites, but not `<jira-base-url>`" and
exactly one re-resolve attempt on a 404; and a smoke read of the target ticket with
`fields: ["summary","status","description","comment"]`. Any failed step stops the run
with a `JIRA ACCESS: FAILED` report naming the failed step, what is unavailable, an
explicit guarantee that no comment, transition, branch or PR was created, both
enablement options, and the headless-OAuth limitation. `references/setup.md` covers both
channels, how to verify access, the headless limitation, and the three named failure
modes (stale cloudId 404s, token permissions, two providers on different accounts).

Verification (re-run by the controller in the reconciled tree): `scripts/scan-flavor.sh`
→ `✓ clean`; frontmatter carries name+description in the first 15 lines; all four `mcp__`
occurrences are illustrative — the reviewer checked each one and confirmed none instructs
an agent to expect a specific prefix. Reviewer also confirmed `jira.baseUrl` is read under
the exact key phase 3's `jira-config` defines, with no contradiction between the skills.
Reviewer verdict: **SPEC APPROVED / QUALITY APPROVED**, 9/9 criteria met, no Critical or
Important findings.

Deviations: none.

DEFERRED: nothing functional. This phase makes no live Jira call by design — it produces
a documentation skill, so no MCP authorization was needed to complete it. The plan's
branch/push/PR leg is deferred as for every phase of this run.
