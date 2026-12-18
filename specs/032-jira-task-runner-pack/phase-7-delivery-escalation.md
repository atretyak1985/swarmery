# Фаза 7 — Доставка коду + ескалація в планування

| | |
|---|---|
| **Репозиторій** | `/Volumes/Work/swarmery` |
| **Гілка** | `feat/jira-pack` |
| **Залежить від** | Фаза 6 |
| **Блокує** | Фаза 8 |
| **Оцінка** | ~1 день |

## Objective

Закрити гілку `needs-fix`: делегувати фікс core-виконавцям, верифікувати, довести до PR і повернутись у Jira з самарі. І закрити гілку `too-large`: коли бюджет вичерпано, не викидати роботу, а перетворити її на план — у workspace як артефакт, у Jira як **повний текст** у коментарі.

## Design

### 1. Скіл `jira-delivery`

`plugins/jira-pack/skills/jira-delivery/SKILL.md`.

**Крок 1 — гілка.** За патерном `plugins/core/commands/new-feature-branch.md`: checkout основної гілки → pull → створення гілки → порожній push (щоб її можна було захистити). Назва: `fix/<KEY>-<slug>`, де `slug` — кебаб з заголовка тікета, обрізаний до ~40 символів. Робочий корінь — той, що резолвив `jira-config`.

**Ізоляція:** робота ведеться в окремому git worktree. У спільному чекауті `/Volumes/Work/swarmery` паралельно працюють інші сесії; створення гілки в основному дереві перемкнуло б стан для них. Це вимога, а не порада.

**Крок 2 — делегування.** Оркестратор сам код не редагує:

| Тип роботи | Виконавець | Чому |
|------------|-----------|------|
| дефект з відтвореним репро | `@debugger` | має стоп-умови (3 спроби, fix spiral, ~5 файлів) і вимогу регресійного тесту |
| зміна поведінки / невелика фіча | `@implementation-agent` | leaf-виконавець для покрокових змін |
| потрібен тест, якого немає | `@test-writer` | після фіксу, якщо `@debugger` не додав регресію |

У промпт делегованому агенту передаються: ключ і заголовок тікета, витягнуті кроки відтворення, результат прогону репро (команда + вивід), робочий корінь, гілка, і **бюджет** (`jira.budget.maxFiles`, `maxAttempts`).

**Крок 3 — верифікація.** `@verification-agent` дає структурований вердикт PASS/FAIL/PARTIAL. **Це єдиний гейт публікації**: без `PASS` не відбувається ні `push`, ні PR, ні коментаря з фіксом, ні transition. `FAIL`/`PARTIAL` після вичерпання спроб → маршрут `too-large`/ескалація (див. нижче), тікет лишається на місці.

**Крок 4 — коміт і PR.** Conventional commit із ключем тікета в темі:

```
fix(<scope>): <опис>  [<KEY>]
```

`<scope>` береться з `commitScopes` у `project.json`, якщо він там є. Далі push і PR через `@pr-generator` (він генерує title/description/чеклист і не має прав на запис — фактичне відкриття PR робить оркестратор через `gh`). У тіло PR іде посилання на тікет.

**Крок 5 — назад у Jira.** Через `jira-writeback` з Фази 6: коментар за шаблоном `comment-fix-summary.md` (root cause, що змінено, **лінк на PR**, як перевірити для QA, ризики) → перехід у `jira.qaStatus`. Картка борду → `in_review`, її `prompt` доповнюється лінком на PR.

**Dry-run.** Жодного `git push`, `gh pr create`, коміта чи створення гілки. Друкуються рядки:

```
DRY-RUN git branch fix/<KEY>-<slug> from <base>
DRY-RUN git commit "fix(<scope>): … [<KEY>]"  (files: N)
DRY-RUN git push origin fix/<KEY>-<slug>
DRY-RUN gh pr create --title "…" --body "…"
```

Делегування виконавцям у dry-run **не запускається взагалі** — режим призначений перевіряти контур, а не витрачати бюджет на реальний фікс.

### 2. Скіл `jira-escalation`

`plugins/jira-pack/skills/jira-escalation/SKILL.md`.

**Тригери ескалації** (будь-який):

- перевищено `jira.budget.maxFiles` (зміни зачіпають більше файлів, ніж дозволено);
- перевищено `jira.budget.maxAttempts` (кількість невдалих спроб фіксу);
- `@debugger` повернув ескалацію за власними стоп-умовами (fix spiral, «після 3 невдалих спроб», «більше ніж 5 файлів»);
- `@verification-agent` дав `FAIL` після вичерпання спроб;
- тріаж ще на вході класифікував тікет як `too-large`.

**Дії при ескалації:**

1. Викликати планувальник: `@task-planner` для обсягу < ~1 тижня / ≤3 фаз, інакше `@implementation-planner`.
2. План зберігається у **приватний workspace** за hard-rule §11: `<workspace>/<project>/workspace/working/{YYYY}/{MM}/{DD}/{slug}/plan/` — ніколи не в репозиторій коду.
3. У Jira йде коментар за шаблоном `comment-too-large.md`, що містить **повний текст плану кроками**, а не посилання: workspace-шлях локальний і приватний, для команди в тікеті він марний.
4. **Статус тікета НЕ змінюється.** Гілка не створюється (або, якщо вже створена до ескалації, видаляється разом з worktree — недороблений фікс не має осідати в git).
5. Картка борду → `in_review` з причиною зупинки в `prompt`.

**Обсяг тексту плану в коментарі.** Jira приймає великі коментарі, але стіна тексту марна. Формат: мета, перелік фаз з одним абзацом на фазу, залежності, оцінка, критерії готовності. Якщо повний план перевищує ~15 тисяч символів — вставляється структура фаз повністю плюс явний рядок, що детальні фазові доки лежать у workspace-таски (з її назвою), і одна фаза наводиться повністю як зразок.

### 3. Оновлення агента

У `plugins/jira-pack/agents/jira-task-runner.md` (створеному у Фазі 6) розкрити гілки `needs-fix` і `too-large`: додати `jira-delivery` і `jira-escalation` у `skills:` і замінити плейсхолдерні посилання на реальні кроки.

## Agent prompt (copy-paste)

```
Репозиторій: /Volumes/Work/swarmery
Гілка: feat/jira-pack. Працюй в ізольованому git worktree.
Передумова: Фаза 6 виконана — є agents/jira-task-runner.md, commands/jira-fix.md,
skills/jira-triage, skills/jira-writeback, templates/. Якщо ні — зупинись.

Прочитай спершу:
- plugins/core/commands/new-feature-branch.md (патерн гілки від свіжого main)
- plugins/core/agents/debugger.md (стоп-умови: 3 спроби, fix spiral, ~5 файлів —
  саме вони мають узгоджуватись з jira.budget)
- plugins/core/agents/verification-agent.md (формат вердикту PASS/FAIL/PARTIAL)
- plugins/core/agents/pr-generator.md (permissionMode: plan — він НЕ пише, лише
  генерує текст PR)
- plugins/core/agents/task-planner.md і implementation-planner.md (коли який)
- /Users/dev/.claude/CLAUDE.md розділ 11 (де саме зберігаються плани)
- plugins/jira-pack/agents/jira-task-runner.md і templates/comment-fix-summary.md,
  templates/comment-too-large.md

Завдання:
1. plugins/jira-pack/skills/jira-delivery/SKILL.md:
   - гілка fix/<KEY>-<slug> від свіжого main за патерном new-feature-branch,
     в ІЗОЛЬОВАНОМУ worktree (поясни чому: спільний чекаут, паралельні сесії);
   - таблиця делегування: дефект → @debugger, зміна/фіча → @implementation-agent,
     відсутній тест → @test-writer; перелік того, що передається в промпт
     виконавцю (ключ, заголовок, кроки репро, команда+вивід прогону, корінь,
     гілка, бюджет);
   - @verification-agent як ЄДИНИЙ гейт публікації: без PASS немає ні push, ні PR,
     ні коментаря з фіксом, ні transition;
   - conventional commit з ключем тікета: fix(<scope>): <опис>  [<KEY>], scope з
     commitScopes у project.json, якщо він там є;
   - push + PR через @pr-generator (текст) і gh (фактичне відкриття), лінк на тікет
     у тілі PR;
   - повернення в Jira через jira-writeback: коментар comment-fix-summary + перехід
     у jira.qaStatus; картка борду → in_review з лінком на PR;
   - dry-run: жодних git/gh дій, друк рядків DRY-RUN git branch / commit / push /
     gh pr create; делегування виконавцям у dry-run НЕ запускається взагалі.
2. plugins/jira-pack/skills/jira-escalation/SKILL.md:
   - перелік тригерів (maxFiles, maxAttempts, ескалація від @debugger, FAIL від
     @verification-agent після вичерпання спроб, класифікація too-large на вході);
   - вибір планувальника: @task-planner (<1 тижня / ≤3 фаз) vs @implementation-planner;
   - збереження плану у ПРИВАТНИЙ workspace за hard-rule §11 (шлях
     <workspace>/<project>/workspace/working/{YYYY}/{MM}/{DD}/{slug}/plan/,
     дата = старт задачі, у назві теки НЕ дублюється дата) — ніколи не в репо коду;
   - у Jira йде ПОВНИЙ ТЕКСТ плану (не посилання) за шаблоном comment-too-large;
     формат: мета, фази по абзацу, залежності, оцінка, критерії готовності;
     правило для дуже великих планів (>~15k символів): повна структура фаз + одна
     фаза як зразок + згадка назви workspace-таски;
   - статус тікета НЕ змінюється; гілка не створюється, а вже створена —
     видаляється разом з worktree; картка борду → in_review з причиною.
3. Онови plugins/jira-pack/agents/jira-task-runner.md: додай jira-delivery і
   jira-escalation у skills: і розкрий гілки needs-fix / too-large замість
   плейсхолдерних посилань з Фази 6.

Перевірка:
  cd /Volumes/Work/swarmery
  bash scripts/scan-flavor.sh                     # ✓ clean
  grep -n "verification-agent" plugins/jira-pack/skills/jira-delivery/SKILL.md
  # вердикт PASS має бути описаний як умова КОЖНОЇ з публікаційних дій
  grep -rn "workspace/working" plugins/jira-pack/skills/jira-escalation/SKILL.md
  grep -rn "docs/plan\|tools/swarmery/docs/plan" plugins/jira-pack/ || echo "ok: планів у репо не пропонується"

Обмеження:
- Реальних git push / gh pr create в межах цієї фази не виконуй.
- Go/React не чіпай.
- Стейдж лише явні шляхи.

Звіт: створені/змінені файли; точний список умов, за яких відбувається push і PR;
формат тексту плану, що йде в Jira-коментар; що саме друкує dry-run.
```

## Acceptance criteria

- [x] `plugins/jira-pack/skills/jira-delivery/SKILL.md` описує гілку `fix/<KEY>-<slug>` від свіжого main в **ізольованому worktree**, з поясненням причини ізоляції.
- [x] Наведено таблицю делегування (`@debugger` / `@implementation-agent` / `@test-writer`) і перелік даних, що передаються виконавцю, включно з бюджетом.
- [x] `@verification-agent` зафіксований як єдиний гейт: `PASS` — необхідна умова для `push`, PR, коментаря з фіксом і transition.
- [x] Описано формат коміту з ключем тікета і використання `commitScopes` з `project.json`.
- [x] Описано відкриття PR через `@pr-generator` (текст) + `gh` (дія) і наявність лінка на тікет у PR.
- [x] Dry-run у delivery друкує `DRY-RUN git branch|commit|push` і `DRY-RUN gh pr create`, не виконуючи їх, і не запускає делегування.
- [x] `plugins/jira-pack/skills/jira-escalation/SKILL.md` перелічує всі п'ять тригерів ескалації.
- [x] Описано вибір планувальника і збереження плану у приватний workspace за hard-rule §11; ніде не пропонується писати план у репозиторій коду.
- [x] У Jira-коментар іде **повний текст плану**, а не посилання; описано формат і правило для дуже великих планів.
- [x] При ескалації статус тікета не змінюється, гілка не лишається, картка → `in_review` з причиною.
- [x] `plugins/jira-pack/agents/jira-task-runner.md` оновлено: обидва скіли в `skills:`, гілки `needs-fix` і `too-large` розкриті.
- [x] `bash scripts/scan-flavor.sh` → `✓ clean`.

## Completion Report

Commits: `c4cdb66` feat(jira-pack): add code delivery and planning escalation;
`75f1f33` fix(jira-pack): dispatch implementation-agent with a real step file
(review follow-up). Branch `swarm/plan-96`.

What shipped: `skills/jira-delivery/SKILL.md`, `skills/jira-escalation/SKILL.md`, and the
needs-fix / too-large branches of `agents/jira-task-runner.md` filled in with real steps
(both skills added to its `skills:` list).

Delivery works in its own worktree — stated as a requirement with the reason, since the
checkout is shared with parallel sessions and branching in the main tree would switch
state underneath them — and delegates rather than editing code: reproduced defect to
`@debugger`, behaviour change to `@implementation-agent`, missing test to `@test-writer`,
each receiving the ticket key and title, the extracted repro steps, the repro run's
command and output, the working root, the branch and the budget. A `PASS` from
`@verification-agent` is the sole publication gate, written as a precondition on each of
push, PR, fix comment and QA transition separately so a reader skimming to any one of them
still meets it; the implementer also added a second independent gate on
`jira.budget.maxFiles`, without which escalation's maxFiles trigger could never fire.
Escalation turns an exhausted budget into a plan rather than throwing the work away: the
plan goes only to the private workspace, the Jira comment carries its full text (a local
workspace path is useless to whoever reads the ticket) with the >~15k-char rule, the
ticket's status is untouched, any branch and worktree created before escalation are
removed, and the board card moves to `in_review` with the reason.

Verification (controller, in the reconciled tree): `scripts/scan-flavor.sh` → `✓ clean`;
`@verification-agent` referenced as gate throughout `jira-delivery`; the workspace plan
path present in `jira-escalation`; no in-repo plan location proposed anywhere in the pack;
the agent's frontmatter still valid after the edit. After the follow-up, phase 8's contract
test still passes 9/9 and the four DRY-RUN lines are byte-identical.
The reviewer traced all six safety questions and found PASS stated per action, no path to
push/PR/commit on FAIL/PARTIAL/budget exhaustion, dry-run skipping delegation entirely
(not run-and-discard) with the four line formats matching the spec exactly, escalation
behaving as specified, the five triggers numerically consistent with `debugger.md`'s own
stop conditions (3 attempts, ~5 files) and the schema defaults, and `@pr-generator`
correctly described as unable to open a PR itself (`permissionMode: plan`).
Reviewer verdict: **SPEC APPROVED**, 12/12 criteria met; quality NEEDS CHANGES on one
Important finding, fixed in `75f1f33` and re-verified.

Review follow-up (`75f1f33`): the fix delegation handed `@implementation-agent` a plain
ticket brief, which matches neither shape its mode table accepts — `step_file` for a leaf
dispatch, or `task_dir`, which its anti-nesting guard refuses outright coming from an
orchestrator. Behaviour on neither shape is undocumented: it might guess leaf mode, or
stall — and a stall on an `autonomy: auto` run is a run nobody is present to unblock. The
implementer had flagged this `[VERIFY]` rather than resolving it. Delivery now materializes
a minimal step file in the run's workspace task dir (objective, ticket, repro steps, the
repro command and output, working root, branch, budget, measurable acceptance criteria)
and dispatches `step_file` against it. `@debugger` and `@test-writer` keep the plain brief
— their documented inputs are a bug description and a target, with no mode dichotomy — so
only what needed reshaping was reshaped. Publication safety was never at stake; the
verification gate held either way. This was a liveness fix.

Deviations: `jira-escalation` gained a dry-run section the plan never specified, flagged by
the implementer as an extrapolation. The reviewer checked it against phase 8's required
six markers and found it consistent — it reuses the established `DRY-RUN jira comment`,
`DRY-RUN board PATCH` and `DRY-RUN git ...` forms. Its one novel line,
`DRY-RUN plan <planner> for <KEY>`, is additive and therefore uncovered by the CI gate;
noted rather than removed.

DEFERRED: no real `git push`, `gh pr create`, branch, commit or Jira call was performed —
by design, this phase produces documentation. The plan's own branch/push/PR leg is deferred
as for every phase of this run.
