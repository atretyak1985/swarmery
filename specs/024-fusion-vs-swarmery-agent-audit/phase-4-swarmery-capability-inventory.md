# Phase 4 — Інвентаризація спроможностей Swarmery проти каталогу Fusion

**Repo:** `/Volumes/Work/swarmery` (read-only)
**Branch:** — (без змін у коді)
**Depends on:** Phase 3
**Estimate:** 1 день
**Гілка виконання:** B

---

## Objective

Пройти каталог Fusion із фази 3 механізм за механізмом і встановити для кожного точний стан у Swarmery за чотирма категоріями:

| Стан | Значення |
|---|---|
| **робочий** | еквівалент є, увімкнений і фактично працює — є сліди виконання |
| **інертний** | код написано, але він не виконується — немає слідів, вимкнений, або цикл не замкнено |
| **частковий** | еквівалент є, але слабший: не блокує, не покриває всі шляхи, або лише спостерігає |
| **відсутній** | еквівалента немає |

Ця фаза оберігає наступний план від головної помилки — пропозиції перенести те, що вже перенесено. Розвідка вже показала, що `internal/dispatch` є **задекларованим портом Fusion** («fusion phase 3», з посиланнями на «Fusion's scheduler safety»), тоді як `routines` і `phaserun` мають **0 запусків**.

---

## Design

### Джерела доказу стану

Стан не можна встановити читанням лише коду — інертний код виглядає як робочий. Кожен вердикт спирається на **два джерела**: код і слід виконання.

**Код:**
- `tools/swarmery/internal/` — 38 пакетів. Релевантні: `dispatch`, `routines`, `phaserun`, `verify`, `trajeval`, `trajjudge`, `advisor`, `improve`, `cost`, `approvals`, `worktree`, `provision`, `playbooks`, `procwatch`, `prune`, `handoff`.
- `plugins/core/hooks/` — 17 хуків і реєстрація в `hooks.json`. Єдина точка впливу всередині живої сесії.
- `plugins/*/agents/*.md` — 52 агенти; їхні промпти визначають фактичну дисципліну делегування й верифікації.
- `plugins/core/skills/` — 29 скілів; серед них `context-optimization`, `testing`, `troubleshooting`, `monitoring` прямо релевантні осям.
- `cmd/swarmery/main.go` — які підкоманди взагалі доступні оператору.

**Сліди виконання (`~/.swarmery/swarmery.db`, читати в режимі `mode=ro`):**

```sql
-- Чи виконувався механізм узагалі. Порожня таблиця при наявному коді = інертний.
SELECT 'routines'              AS t, COUNT(*) FROM routines
UNION ALL SELECT 'routine_runs',        COUNT(*) FROM routine_runs
UNION ALL SELECT 'task_delegations',    COUNT(*) FROM task_delegations
UNION ALL SELECT 'trajectory_scores',   COUNT(*) FROM trajectory_scores
UNION ALL SELECT 'trajectory_judgments',COUNT(*) FROM trajectory_judgments
UNION ALL SELECT 'trajectory_findings', COUNT(*) FROM trajectory_findings
UNION ALL SELECT 'agent_change_proposals', COUNT(*) FROM agent_change_proposals
UNION ALL SELECT 'task_retros',         COUNT(*) FROM task_retros
UNION ALL SELECT 'task_loops',          COUNT(*) FROM task_loops
UNION ALL SELECT 'approval_rules',      COUNT(*) FROM approval_rules
UNION ALL SELECT 'permission_requests', COUNT(*) FROM permission_requests
UNION ALL SELECT 'config_lint_findings',COUNT(*) FROM config_lint_findings
UNION ALL SELECT 'planning_sessions',   COUNT(*) FROM planning_sessions
UNION ALL SELECT 'retro_lessons',       COUNT(*) FROM retro_lessons
UNION ALL SELECT 'eval_runs',           COUNT(*) FROM eval_runs
UNION ALL SELECT 'dispatch_pause',      COUNT(*) FROM dispatch_pause;
```

```sql
-- Чи справді диспетчер запускав сесії: задачі з проставленим dispatch_session_uuid.
SELECT COUNT(*) AS dispatched,
       SUM(CASE WHEN dispatch_error IS NOT NULL THEN 1 ELSE 0 END) AS with_error,
       SUM(CASE WHEN verify_verdict IS NOT NULL THEN 1 ELSE 0 END) AS verified
FROM tasks WHERE dispatch_session_uuid IS NOT NULL;
```

```sql
-- Чи спрацьовували хуки: події з джерелом hook проти jsonl.
SELECT source, COUNT(*) FROM sessions GROUP BY source;
```

**Третє джерело для промпт-шару:** наявність інструкції в промпті агента ≠ її виконання. Для механізмів, реалізованих у промптах (наприклад, дисципліна делегування), доказом виконання є `task_delegations` і `turns.agent_name`, а не текст агента. Це має бути враховано у вердикті: механізм, що існує лише як речення в markdown і не має слідів у даних, — **частковий**, не робочий.

### Особливі питання, на які фаза мусить відповісти

1. **Чому `routines` має 0 запусків при робочому `dispatch`?** Прочитати `internal/routines/{scheduler.go,runner.go,executor.go,store.go}` і встановити конкретну причину: немає створених routines, планувальник не стартує в `serve`, вимкнено прапорцем, чи щось інше. Це найконкретніший розрив на осі автономності.

2. **Що фактично блокує просування у Swarmery?** Розвідка вказує на `pre-commit-test-gate.sh` як єдину реальну перепону, а `trajectory_scores` (301 оцінка) і `internal/verify` — як такі, що оцінюють без блокування. Перевірити: чи `tasks.verify_verdict` десь читається як умова, чи лише записується.

3. **Чи існує у Swarmery будь-який примус витрати токенів?** Grep по `internal/` за бюджетами, лімітами, порогами вартості. Розвідка вказує, що `internal/cost` лише рахує. Підтвердити або спростувати.

4. **Що відбувається із застряглою задачею?** 35 у `running`. Перевірити `internal/procwatch` (стеження за процесами) і `internal/prune`: чи є будь-який шлях, який повертає застряглу задачу в робочий стан, чи лише позначає.

5. **Що бачать і чого не бачать хуки.** Для кожної осі — чи є хук, який міг би стати точкою примусу. `hooks.json` реєструє `PreToolUse`, `PostToolUse`, `SessionStart`, `SessionEnd`, `SubagentStart`, `SubagentStop`, `PreCompact`, `PostCompact`, `Notification`. Прочитати `subagent-start.sh` і `subagent-stop.sh` — саме вони наповнюють `task_delegations`.

### Формат артефакту

```
<task-dir>/
  swarmery/
    inventory.md      // таблиця відповідностей механізм Fusion → стан у Swarmery
    evidence.md       // SQL-запити зі слідами виконання та їхні результати
```

Шаблон запису в `inventory.md`:

```markdown
### [Вісь 2] Примусовий бюджет токенів із soft/hard-порогами

- **Механізм Fusion:** `packages/engine/src/token-budget-enforcer.ts:38` (запис каталогу фази 3)
- **Стан у Swarmery:** відсутній
- **Найближчий еквівалент:** `tools/swarmery/internal/cost/cost.go` — рахує вартість ходу, не обмежує нічого.
- **Доказ коду:** `grep -rn "budget\|limit\|threshold" tools/swarmery/internal/cost/` — нічого схожого на поріг.
- **Доказ слідів:** немає таблиці й немає подій, що фіксували б спрацювання ліміту.
- **Що потрібно для еквівалента:** хук перед дорогою операцією або перевірка в диспетчері; шар визначить фаза 5.
```

---

## Agent prompt (copy-paste)

```
Репозиторій: /Volumes/Work/swarmery — READ-ONLY. Змін у коді ця фаза не робить.
Тека задачі: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/28/fusion-vs-swarmery-agent-audit/

Передумова: Phase 3 завершено, fusion/catalog.md існує. Якщо його немає — зупинись і повідом.

Прочитай спершу:
  - fusion/catalog.md — усі записи; це вхід цієї фази
  - plan/README.md — розділ "Swarmery" у "Ключових архітектурних фактах" (уже перевірено,
    не переоткривай)
  - plan/phase-4-swarmery-capability-inventory.md — цей документ, розділи "Джерела доказу стану"
    і "Особливі питання"
  - /Volumes/Work/swarmery/CLAUDE.md — розділи "Layout" і "Hard rules"

Задача: для КОЖНОГО запису каталогу Fusion встановити стан у Swarmery — робочий / інертний /
частковий / відсутній.

ПРАВИЛО ДВОХ ДЖЕРЕЛ: вердикт спирається і на код, і на слід виконання. Інертний код виглядає
як робочий, якщо дивитися лише на код. Механізм, що існує лише як речення в markdown-промпті
агента і не має слідів у даних, — ЧАСТКОВИЙ, не робочий.

1. Створи теку swarmery/ у теці задачі.

2. Зніми сліди виконання. Виконуй усі запити в режимі читання:
     sqlite3 'file:'$HOME'/.swarmery/swarmery.db?mode=ro' "<SQL>"
   Виконай три запити з розділу "Джерела доказу стану" документа фази (лічильники таблиць,
   диспетчеризовані задачі, source сесій) і збережи текст запиту з результатом у
   swarmery/evidence.md.

3. Прочитай релевантний код:
   - tools/swarmery/internal/: dispatch, routines, phaserun, verify, trajeval, trajjudge,
     advisor, improve, cost, approvals, worktree, provision, playbooks, procwatch, prune, handoff
   - plugins/core/hooks/*.sh і hooks.json — особливо subagent-start.sh і subagent-stop.sh,
     які наповнюють task_delegations
   - plugins/core/skills/context-optimization/, testing/, monitoring/, troubleshooting/
   - вибірку agents/*.md, релевантних до делегування й верифікації
   - cmd/swarmery/main.go — які підкоманди доступні оператору

4. Дай явні відповіді на п'ять особливих питань із однойменного розділу документа фази:
   (1) чому routines має 0 запусків при робочому dispatch — конкретна причина з коду;
   (2) що фактично блокує просування — чи tasks.verify_verdict десь читається як умова,
       чи лише записується;
   (3) чи існує будь-який примус витрати токенів — підтвердь або спростуй;
   (4) що відбувається із застряглою задачею — чи є шлях повернення в робочий стан;
   (5) що бачать і чого не бачать хуки — для кожної осі, чи є придатна точка примусу.
   Кожна відповідь — з посиланням file:line.

5. Напиши swarmery/inventory.md: по одному запису на кожен механізм із каталогу Fusion, за
   шаблоном із розділу "Формат артефакту" (Механізм Fusion / Стан / Найближчий еквівалент /
   Доказ коду / Доказ слідів / Що потрібно для еквівалента). Порядок і нумерація осей — ті
   самі, що в каталозі.

6. Додай у кінець inventory.md розділ "Уже перенесено з Fusion" — перелік місць, де Swarmery
   прямо або по суті копіює Fusion, із цитатою, що це доводить. Відомий приклад для старту:
   tools/swarmery/internal/dispatch/config.go, коментар пакета — "task dispatcher (fusion
   phase 3)" з посиланнями на "Fusion's scheduler safety (DESIGN.md §4.1/§4.4)" і
   "Fusion's maxConcurrent=2 / maxWorktrees=4". Знайди решту таких місць.

Заборонено:
  - вносити зміни у /Volumes/Work/swarmery;
  - ставити вердикт "робочий" без сліду виконання в даних;
  - пропонувати рішення — це робота фази 5. Тут лише констатація стану.

Верифікація:
  test -s swarmery/inventory.md && test -s swarmery/evidence.md
  grep -c '^### \[Вісь' swarmery/inventory.md              # має дорівнювати числу записів каталогу
  grep -cE 'Стан у Swarmery: (робочий|інертний|частковий|відсутній)' swarmery/inventory.md
  cd /Volumes/Work/swarmery && git status --porcelain      # має бути порожньо

Звіт назад: розподіл вердиктів (скільки робочих / інертних / часткових / відсутніх),
відповідь на питання про 0 запусків routines одним абзацом із file:line, і перелік місць,
де Swarmery вже копіює Fusion.
```

---

## Acceptance criteria

- [x] `swarmery/inventory.md` містить рівно стільки записів, скільки механізмів у `fusion/catalog.md`, у тому ж порядку осей.
- [x] Кожен запис має вердикт із чотирьох дозволених: робочий / інертний / частковий / відсутній.
- [x] Кожен вердикт спирається на два джерела — доказ коду (`file:line`) і доказ слідів (SQL-результат або явне «слідів немає»).
- [x] Жоден вердикт «робочий» не стоїть без сліду виконання в даних.
- [x] `swarmery/evidence.md` містить три обов'язкові запити з їхніми фактичними результатами.
- [x] Дано явну відповідь із `file:line` на всі п'ять особливих питань, зокрема конкретну причину 0 запусків `routines`.
- [x] Розділ «Уже перенесено з Fusion» перелічує місця копіювання з цитатами, включно з `internal/dispatch/config.go`.
- [x] Механізми, що існують лише як текст у промптах агентів без слідів у даних, позначені «частковий», а не «робочий».
- [x] Артефакт не містить пропозицій рішень — лише констатацію стану.
- [x] `git status --porcelain` у `/Volumes/Work/swarmery` порожній.

---

## Completion Report

**Статус:** DONE — 10/10 критеріїв. Повний звіт: `reports/phase-4-report.md` (503 р.).

**Що зроблено.** `swarmery/inventory.md` (441 р.) — по одному вердикту на кожен із 33 механізмів
каталогу, у тому ж порядку осей (6/9/5/7/6), кожен із двома джерелами доказу (код `file:line` +
слід виконання або явне «слідів немає»). `swarmery/evidence.md` (468 р.) — три обов'язкові запити
плюс їхнє перезняття і сім додаткових зрізів; БД читалась виключно як `file:…?mode=ro`.

**Розподіл вердиктів — і він є висновком.** робочий **1** · частковий **16** · інертний **8** ·
відсутній **8**. Єдиний робочий механізм на всі 33 — дельта-облік токенів (дедуп за
`turns.message_id`, 59 939 ходів, $8 884.23), і **в нього немає жодного консумента з правом на
дію**. Форма розподілу: система дуже добре **бачить** і майже ніде не **втручається**.

**Відповіді на п'ять особливих питань** (кожна перевірена власною командою проти `dev@8afe4d4`):
1. **`routines` = 0 запусків не через обрив дротів.** Планувальник стартує безумовно
   (`cmd/swarmery/main.go:1291`), тікер живий (`internal/routines/scheduler.go:98-100`), кілл-світч
   не спрацьовує. Обрив на `internal/routines/store.go:265-270`: `due()` опитує **порожню
   таблицю**. 2 375 рядків Go з тестами повністю справні й повністю невикористані — ремонтувати
   нічого, треба створити першу routine.
2. **Просування не блокує майже ніщо.** `verify_verdict` має 4 писачі, 6 читачів, **0 гейтів**;
   єдиний `WHERE` із ним (`internal/verify/service.go:646`) охороняє власний перезапис `HealStale`.
   У даних — NULL у всіх 74 задачах, `verification_runs = 0`.
3. **Примусу витрати токенів немає в жодному шарі.** Повний grep по демону дає лише ретрай-бюджет
   верифікації, байтові шапки прози й таймаути, названі «budget» у коментарі. `internal/cost`
   лише рахує. 74 сесії (9.25 %) перетнули 300k контексту й несуть 73.9 % витрати — пороги існують
   (`internal/advisor/rules.go:922`, `:925`) і самі себе називають дорадчими (`:876` — «advisor
   findings never block a merge»).
4. **Застрягла задача недосяжна за побудовою.** Шляхів назад у `todo` два, і жоден не є
   відновленням: `finishBlocked` (`internal/dispatch/service.go:745`) спрацьовує лише на честний
   sentinel агента й паркує з `paused=1`; `HealStale` (`:861`) — безумовне підмітання на старті
   демона. Причому всі 41 задача в `running` сидять у `board_column='triage'`, якого предикат
   `HealStale` (`:859-860`) навіть не бачить. **Найгостріше:** `internal/procwatch` — єдина
   підсистема з доказом живості — має **нуль** згадок `tasks` у всіх чотирьох файлах, а
   `dispatch`/`verify` не читають `proc_state`. Доказ і рішення архітектурно роз'єднані.
5. **Хуки майже нічого не можуть.** З 16 скриптів **три не зареєстровані в жодній події** —
   зокрема `pre-commit-test-gate.sh`, у якого 11 умов блокування й недосяжний `exit 2`. Реально
   відмовити може **один** — `protect-sensitive-files.sh`, і лише на матчері `Edit|Write`, тобто
   обходиться через `Bash`. Жоден із 16 не має доступу до БД.

**Виправлення, зроблене фазою до власного попереднього твердження** (дописане як запит 9, старий
текст не змінювався): `task_delegations` наповнюють **не** хуки `subagent-start.sh`/`subagent-stop.sh`
(у них немає жодного SQL і безумовний `exit 0`), а **парсер markdown** —
`internal/wsingest/artifacts.go:7`, вставка `:448-453`. Отже реєстр делегувань — самозвіт агента у
прозі: серед значень `agent` є голі цифри, рядок `same-origin image proxy (2026-06-22) ---` і навіть
розпарсений заголовок таблиці шаблону.

**Уже перенесено з Fusion.** 28 прямих названих портів плюс **18-фазна програма «fusion phase N»**
як назви власних підсистем, з атрибуцією в самих файлах. Головний висновок розподілу: **два з трьох
найповніше перенесених механізмів — «fusion phase 6» (верифікація) і «fusion phase 7» (routines) —
не виконалися ані разу**, попри те що обидва увімкнені за замовчуванням. Перенесено каркас, не
замкнені контури.

**Відхилення й межі.** Дерево рухалось тричі під час роботи (`ff6496e` → `97037fb` → `8afe4d4`);
кожне вже виписане посилання перевірене `sed -n` проти фінального HEAD, чотири зсунутих виправлено.
Знайдено механізм, якого каталог не передбачав — `internal/phasediag`: він розводить «як завершився
процес» і «чи заїхала робота» (`outcome.go:9-11`) і, на відміну від `internal/verify`, **виконується**
(`internal/api/epics.go:372`). Три вердикти є судженням про межу, не механічним висновком, і
перелічені в «Межах достовірності» звіту.
