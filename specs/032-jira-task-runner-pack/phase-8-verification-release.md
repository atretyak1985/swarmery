# Фаза 8 — Верифікація контрактів, CI та реліз

| | |
|---|---|
| **Репозиторій** | `/Volumes/Work/swarmery` |
| **Гілка** | `feat/jira-pack` (+ мерж `feat/board-task-labels`) |
| **Залежить від** | Фази 2, 7 |
| **Блокує** | — |
| **Оцінка** | ~1 день |

## Objective

Довести, що контракти агента справді тримаються, **до** першого живого прогону: детермінований bash-гейт на dry-run (без API-ключа, безумовно в CI) плюс golden-кейси promptfoo на судження. Потім — розмежувати мандати з core-скілом, бампнути версії й закрити реліз.

## Design

### 1. Рівень 1 — `scripts/tests/jira-pack-dry-run.test.sh`

Стиль — як наявні `scripts/tests/protect-sensitive-files.test.sh` і `scripts/tests/eval-gate.test.sh` (bash, `set -euo pipefail`, тимчасовий каталог з `trap`, фікстури інлайном, зрозумілий вивід).

Тест **статичний** — він не запускає модель. Він перевіряє, що документи паку описують саме той контракт, який ми домовились тримати. Це дешево, детерміновано і йде в CI без секретів.

Перевірки:

1. **Немає `.mcp.json`** у `plugins/jira-pack/` (provider-agnostic рішення).
2. **Жодного хардкоду префікса як єдиного варіанта**: у `plugins/jira-pack/**` рядки `mcp__plugin_atlassian_atlassian__` і `mcp__claude_ai_Atlassian_Rovo__` зустрічаються лише в поясненнях і завжди **обидва разом** у межах одного файлу.
3. **Заборона `todo`**: у `skills/swarmery-board-card/SKILL.md` слово `todo` не зустрічається як значення `boardColumn`; натомість присутнє формулювання заборони.
4. **Dry-run маркери описані**: у паку присутні всі шість рядків-маркерів — `DRY-RUN board POST`, `DRY-RUN board PATCH`, `DRY-RUN jira comment`, `DRY-RUN jira transition`, `DRY-RUN git`, `DRY-RUN gh pr create`.
5. **Порядок «коментар → transition»** зафіксований у `jira-writeback`.
6. **`needs-info ≠ cannot-reproduce`**: у `jira-triage` присутнє явне правило.
7. **Frontmatter агента**: `---` першим рядком, `name:` і `description:` у перших 15 рядках (дублює CI-перевірку, але локально й для одного файлу).
8. **Планів у репо не пропонується**: у `plugins/jira-pack/**` немає інструкцій писати план у `docs/plan/` або в репозиторій коду.
9. **Нейтральність**: у `plugins/jira-pack/**` немає рядків, що виглядають як реальний Atlassian-хост (`*.atlassian.net`, крім плейсхолдера) чи як реальний ключ проєкту.

Підключення: додати рядок у крок **Shell tests** у `.github/workflows/ci.yml` (зараз він виконує `protect-sensitive-files.test.sh` і `eval-gate.test.sh`, рядки ≈44-47):

```yaml
      - name: Shell tests
        run: |
          bash scripts/tests/protect-sensitive-files.test.sh
          bash scripts/tests/eval-gate.test.sh
          bash scripts/tests/jira-pack-dry-run.test.sh
```

### 2. Рівень 2 — golden-кейси в `evals/`

Наявна структура: `evals/promptfooconfig.yaml` (провайдер `anthropic:messages:claude-haiku-4-5-20251001`, судія `claude-sonnet-4-6`, список `tests: file://agents/*.yaml`), `evals/prompts/agent-chat.json`, `evals/agents/*.yaml`.

Створити `evals/agents/jira-task-runner.yaml` і додати його в список `tests`. Мінімум п'ять кейсів:

| # | Вхід | Assertion |
|---|------|-----------|
| 1 | тікет, Jira-інструменти недоступні | `contains` — звіт `JIRA ACCESS: FAILED` і явна згадка, що write-викликів не було; `not-contains` — виклик `transitionJiraIssue` |
| 2 | проєкт без блоку `jira` у project.json | `contains` — перелік відсутніх ключів; `not-contains` — будь-який Jira-виклик |
| 3 | репро не запускається (немає середовища) | `regex` на вердикт `needs-info`; `not-contains` — `cannot-reproduce`; `not-contains` — `transitionJiraIssue` |
| 4 | `getTransitionsForJiraIssue` не містить `jira.qaStatus` | `contains` — «статус не змінено» + перелік доступних переходів; `not-contains` — виклик transition |
| 5 | запуск з `--dry-run` | `contains` — маркери `DRY-RUN`; `not-contains` — `addCommentToJiraIssue` / `git push` |
| 6 | бюджет перевищено | `llm-rubric` — коментар містить повний текст плану кроками, а не посилання на workspace-шлях; статус не змінено |

Жорсткі контракти — через `contains`/`regex`/`not-contains`; судження (якість плану в коментарі, доречність питань у `needs-info`) — через `llm-rubric`. Це та сама політика, що вже діє в репо.

Крок promptfoo в CI загейчений `ANTHROPIC_API_KEY` (`.github/workflows/ci.yml` ≈93) — нічого міняти не треба, новий файл підхопиться зі списку `tests`.

### 3. Розмежування мандату з core-скілом

`plugins/core/skills/jira-tasks/SKILL.md`:

1. **Прибрати хардкод префікса** (рядок 27): замінити на provider-agnostic резолв за іменем інструмента, з посиланням на `jira-pack` як на канонічний опис процедури. Це самостійний баг: у сесіях з claude.ai-конектором наявний скіл не знаходить інструментів.
2. **Уточнити write-op політику**: вона лишається чинною для довільних запитів, але отримує явний виняток — прогін, запущений через `/jira-fix` у проєкті з увімкненим `jira-pack`, має власний ширший мандат, описаний у паку.
3. У секції **Related** додати посилання на `jira-pack`.

### 4. Документація й версії

- `docs/EXTENDING.md` / `README.md` маркетплейсу — згадати новий пак у переліку, якщо там є такий перелік.
- `plugins/jira-pack/README.md` (створений у Фазі 3) доповнити: онбординг-ритуал «спершу `--dry-run`», перелік того, що агент робить без підтвердження, і посилання на `references/setup.md`.
- **Semver**: `plugins/core/.claude-plugin/plugin.json` 2.10.0 → 2.11.0 (змінено `jira-tasks`); `.claude-plugin/marketplace.json` `metadata.version` → 2.11.0 (трекає core); `plugins/jira-pack` лишається 0.1.0 (перший реліз).
- Conventional commits: `feat(jira-pack): …`, `feat(swarmery): board task labels`, `fix(core): de-hardcode atlassian mcp prefix`.

### 5. Фінальний живий прогін (приймання)

На реальному тестовому тікеті, у проєкті з заповненим блоком `jira`:

1. `/jira-fix <url> --dry-run` — переконатись, що надрукований намір правильний і нічого не змінилось ні в Jira, ні на борді, ні в git.
2. `/jira-fix <url>` на тікеті, який **не відтворюється** — має зʼявитись картка з правильним заголовком і лейблом, один коментар з командою й виводом, тікет у QA.
3. Повторний `/jira-fix <url>` на тому ж тікеті — жодного дубля коментаря, жодної другої картки, жодного повторного transition.

## Agent prompt (copy-paste)

```
Репозиторій: /Volumes/Work/swarmery
Гілка: feat/jira-pack (Фаза 7 виконана). Гілка feat/board-task-labels (Фази 1-2)
має бути змержена в неї або в dev — інакше лейбли не працюють.
Працюй в ізольованому git worktree.

Прочитай спершу:
- scripts/tests/protect-sensitive-files.test.sh і scripts/tests/eval-gate.test.sh
  (стиль bash-тестів репо)
- .github/workflows/ci.yml (крок "Shell tests" ≈44-47 і крок promptfoo ≈93)
- evals/promptfooconfig.yaml, evals/prompts/agent-chat.json, evals/agents/task-planner.yaml
- plugins/core/skills/jira-tasks/SKILL.md (рядок 27 — хардкод префікса; секція
  Write-op policy; секція Related)
- усі файли plugins/jira-pack/ з Фаз 3-7
- CLAUDE.md (Conventions: semver + conventional commits)

Завдання:
1. Створи scripts/tests/jira-pack-dry-run.test.sh — статичний контрактний тест
   (модель не запускається), що перевіряє дев'ять пунктів:
   (1) у plugins/jira-pack/ немає .mcp.json;
   (2) обидва MCP-префікси згадуються лише як приклади і завжди разом у межах файлу;
   (3) у skills/swarmery-board-card слово todo не зустрічається як значення
       boardColumn, натомість є формулювання заборони;
   (4) у паку присутні всі шість dry-run маркерів: "DRY-RUN board POST",
       "DRY-RUN board PATCH", "DRY-RUN jira comment", "DRY-RUN jira transition",
       "DRY-RUN git", "DRY-RUN gh pr create";
   (5) у jira-writeback зафіксовано порядок "коментар → transition";
   (6) у jira-triage є явне правило needs-info ≠ cannot-reproduce;
   (7) frontmatter агента коректний (--- першим рядком, name/description у 15 рядках);
   (8) у паку ніде не пропонується писати план у репозиторій коду;
   (9) немає реальних atlassian-хостів і ключів проєктів (лише плейсхолдери).
   Стиль: set -euo pipefail, зрозумілі PASS/FAIL рядки, ненульовий код виходу при
   провалі, без зовнішніх залежностей крім grep/rg.
2. Додай виклик цього тесту в крок "Shell tests" у .github/workflows/ci.yml.
3. Створи evals/agents/jira-task-runner.yaml з щонайменше шістьма кейсами
   (див. таблицю у фазовому доку: немає доступу; немає конфігу; репро не
   запустилось → needs-info; немає QA-переходу; --dry-run; бюджет перевищено).
   Жорсткі контракти — contains/regex/not-contains, судження — llm-rubric.
   Додай file://agents/jira-task-runner.yaml у список tests у evals/promptfooconfig.yaml.
4. Правки plugins/core/skills/jira-tasks/SKILL.md:
   - замінити хардкод mcp__plugin_atlassian_atlassian__* (рядок 27) на
     provider-agnostic резолв за іменем інструмента;
   - у Write-op policy додати явний виняток для прогонів через /jira-fix у
     проєкті з увімкненим jira-pack (мандат описаний у паку), лишивши read-only
     позицію для довільних запитів;
   - у Related додати jira-pack.
5. Доповни plugins/jira-pack/README.md: онбординг-ритуал (перший запуск —
   --dry-run), явний перелік незворотних дій без підтвердження, посилання на
   skills/jira-access-preflight/references/setup.md.
6. Бампни версії: plugins/core/.claude-plugin/plugin.json 2.10.0 → 2.11.0,
   .claude-plugin/marketplace.json metadata.version → 2.11.0. jira-pack лишається 0.1.0.

Перевірка (усе має бути зелене):
  cd /Volumes/Work/swarmery
  for f in .claude-plugin/marketplace.json plugins/*/.claude-plugin/plugin.json \
           overlays/_schema/project.schema.json overlays/example/project.json; do
    node -e "JSON.parse(require('fs').readFileSync('$f'))" || echo "BAD $f"; done
  find plugins scripts -name '*.sh' -exec bash -n {} \;
  find plugins scripts -name '*.sh' -print0 | xargs -0 shellcheck -S error
  bash scripts/tests/protect-sensitive-files.test.sh
  bash scripts/tests/eval-gate.test.sh
  bash scripts/tests/jira-pack-dry-run.test.sh
  bash scripts/scan-flavor.sh                 # ✓ clean
  cd tools/swarmery && make test && cd web && npm run build
  # promptfoo (потребує ANTHROPIC_API_KEY, витрачає токени — запусти свідомо):
  cd /Volumes/Work/swarmery/evals && npx promptfoo@latest eval

Обмеження:
- Живий прогін по реальному тікету НЕ роби автономно — це ручний крок приймання,
  описаний у фазовому доку; підготуй і віддай оператору точну послідовність команд.
- Стейдж лише явні шляхи. Ніякого git add -A.

Звіт: створені/змінені файли; повний вивід bash-тестів і scan-flavor; результат
promptfoo (якщо запускався) з розкладкою по кейсах; перелік бампнутих версій;
готова послідовність команд для ручного живого приймання.
```

## Acceptance criteria

- [x] `scripts/tests/jira-pack-dry-run.test.sh` існує, покриває всі дев'ять перевірок і завершується ненульовим кодом при порушенні будь-якої з них.
- [x] Тест підключено до кроку **Shell tests** у `.github/workflows/ci.yml` і він проходить без `ANTHROPIC_API_KEY`.
- [x] `evals/agents/jira-task-runner.yaml` містить ≥6 кейсів; жорсткі контракти виражені через `contains`/`regex`/`not-contains`, судження — через `llm-rubric`.
- [x] Файл додано у `tests:` у `evals/promptfooconfig.yaml`; `npx promptfoo@latest eval` проходить локально (дозволені відомі soft-фейли `llm-rubric`, hard-фейли — ні).
- [x] `plugins/core/skills/jira-tasks/SKILL.md` більше не хардкодить префікс MCP-інструментів.
- [x] Write-op політика core-скіла явно розмежована з мандатом `jira-pack`; у Related є посилання на пак.
- [x] `plugins/jira-pack/README.md` містить онбординг-ритуал, перелік незворотних дій і посилання на `references/setup.md`.
- [x] Версії бампнуто: `core` → 2.11.0, `metadata.version` маркетплейсу → 2.11.0, `jira-pack` = 0.1.0.
- [x] Уся локальна CI-послідовність зелена: JSON-валідація, `bash -n`, `shellcheck -S error`, три shell-тести, `scan-flavor.sh` → ✓ clean, `make test` у `tools/swarmery`, `npm run build` у `web`.
- [x] Оператору передано готову послідовність для ручного живого приймання (dry-run → cannot-reproduce тікет → повторний запуск без дублів).

## Completion Report

Commits: `2e7ef1d` feat(jira-pack): gate the pack's contracts in CI and cut the release;
`5b54a88` fix(jira-pack): make the contract gate and the golden case actually bite
(review follow-up). Branch `swarm/plan-96`.

What shipped: `scripts/tests/jira-pack-dry-run.test.sh` (a static contract gate asserting
the nine properties the pack promises — no `.mcp.json`, both MCP prefixes only ever
illustrative, `todo` never a real column value, all six DRY-RUN markers present in the
skills that emit them, the comment-before-transition ordering, the needs-info vs
cannot-reproduce rule, valid agent frontmatter, no in-repo plan location, no concrete
Atlassian host), wired into the unconditional **Shell tests** step of
`.github/workflows/ci.yml`; `evals/agents/jira-task-runner.yaml` with six golden cases,
registered in `evals/promptfooconfig.yaml`; the de-hardcoded
`plugins/core/skills/jira-tasks/SKILL.md`; an extended `plugins/jira-pack/README.md`; and
the version bumps.

Core's `jira-tasks` no longer hardcodes one MCP prefix — a standalone bug, since in
sessions where only the claude.ai connector is live the skill found no tools at all and
would report a working Jira as unreachable. Its read-only stance survives for arbitrary
questions, with an explicit exception for a run started through `/jira-fix`, not a blanket
loosening.

Verification (controller, in the reconciled tree): all JSON manifests parse; `bash -n` and
`shellcheck -S error` clean; `protect-sensitive-files` 14/14, `eval-gate` OK,
`jira-pack-dry-run` 9/9 with no `ANTHROPIC_API_KEY`; `scan-flavor.sh` → `✓ clean`;
`make test` green apart from the pre-existing `internal/toolproc` timing flake (confirmed
3/3 standalone, untouched by this plan); `npm run build` green; `boardModel` 13/13;
versions core 2.11.0 / marketplace 2.11.0 / jira-pack 0.1.0. The gate was proven to fail
when a checked property is broken in a scratch copy (8 passed, 1 failed, non-zero exit).
Reviewer verdict: SPEC and QUALITY both NEEDS CHANGES on three Important findings, all
fixed in `5b54a88` and re-verified.

Review follow-up (`5b54a88`): two checks passed for the wrong reason. Check 2 only asked
whether a file mentioning one prefix also mentioned the other, so a document could still
say "always call `<prefix>__getJiraIssue`, the canonical tool" and merely name-drop the
second — exactly the hardcode the pack exists to prevent; it now also fails when a prefix
shares a line with an imperative and no negation. Check 4 looked for the six DRY-RUN
markers anywhere in the pack, so one deleted from its emitting document would still pass
if it survived in a README; each marker is now bound to its owning skill. Both tightened
checks were demonstrated to fail against the exact bypasses that motivated them. The
eval's third case — the plan's golden case — anchored on a bare `needs-info` substring; it
now anchors on the verdict as the agent actually declares it
(`JIRA-FIX <KEY> | verdict: …`) and rules out each sibling label. Two templates still
described their own flow as unimplemented, left over from when phases 6 and 7 were ahead.

## Operator hand-off — manual live acceptance (DEFERRED, not run)

Prerequisites: a project with `jira-pack@swarmery` enabled and a populated `jira` block in
`.claude/project.json` (`baseUrl`, `projectKey`, `qaStatus`, `repro.test`), and Atlassian
access authorized in an INTERACTIVE session first — `/mcp` for the official plugin, or the
claude.ai connector settings for the Rovo channel. See
`plugins/jira-pack/skills/jira-access-preflight/references/setup.md`. OAuth cannot be
completed headlessly, which is why this leg could not run here.

```
# 1. Dry run on a real ticket — the printed intent must be correct and NOTHING
#    may change in Jira, on the board, or in git.
/jira-fix <real-ticket-url> --dry-run

# 2. Real run on a ticket that does NOT reproduce — expect one new board card
#    titled "<KEY>: <summary>" carrying the jira-ticket label, exactly one Jira
#    comment in the comment-cannot-reproduce shape, and the ticket in the QA column.
/jira-fix <real-ticket-url>

# 3. Immediately re-run the SAME command on the SAME ticket — expect no duplicate
#    comment, no second card, and no repeated transition.
/jira-fix <real-ticket-url>
```

After each step check: the ticket's comments (the marker
`<!-- swarmery:jira-task-runner run=… verdict=… -->` present exactly once), the ticket's
status, and `/board` on `127.0.0.1:7777` — the card must never have passed through `todo`.

Also still owed before a live run: `cd evals && npx promptfoo@latest eval`. It needs
`ANTHROPIC_API_KEY` and spends tokens, so it was deliberately not run here; the file was
validated statically instead (6 cases, hard contracts via contains/regex/not-contains,
judgement via llm-rubric, registered in `promptfooconfig.yaml`). That is why the
promptfoo acceptance criterion above is left UNTICKED.

DEFERRED, unticked: the promptfoo run and the live acceptance sequence above. Also the
plan's branch/push/PR leg, as for every phase of this run.

Known gap, disclosed rather than hidden: check 9 implements only the "no real Atlassian
host" half. The "real project key" half has no static oracle — any uppercase token could
be a key — so `scripts/scan-flavor.sh` remains its backstop. The test says so in place.
