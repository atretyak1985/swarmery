# Мультирепо-корінь прогону: план і фаза мають запускатися в справжньому git-репо

**Started:** 2026-07-30 · **Status:** archived

**Task-id:** `2026-07-30-multirepo-run-root`
**Тип:** реалізація (дефект + відсутня можливість)
**Цільовий репозиторій:** `/Volumes/Work/swarmery` (Go + React, `tools/swarmery`)
**Гілка:** `feat/multirepo-run-root`
**Тригер:** `▶ Run plan` для задачі 48 (`sk-next Map/Flight-View Performance Remediation`) падає з
`reclaim run branch: worktree: probe branch swarm/plan-48: … fatal: not a git repository`

---

## Objective

Навчити прогін плану й прогін фази **резолвити корінь git-репозиторію**, замість того щоб сліпо
брати `projects.path`. Сьогодні `projects.path` для мультирепо-проєкту — це парасолькова тека
(`/Volumes/Work/ProjectA`), яка git-репозиторієм **не є**, тому кожен запуск падає ще на етапі
admission — до створення worktree, до запису в `plan_runs`, з сирим `fatal:` у UI.

Виміряно на момент планування (`~/.swarmery/swarmery.db`):

- `tasks.id=48` → `projects.id=8`, `path=/Volumes/Work/ProjectA`; `git -C /Volumes/Work/ProjectA rev-parse`
  → `fatal: not a git repository (or any parent up to mount point /Volumes)`.
- У теці 11 підрепозиторіїв (`sk-next`, `sk-controlbox`, `dk-infrastructure`, …), кожен зі своїм `.git`.
- `SELECT * FROM plan_runs WHERE workspace_task_id=48` → **0 рядків**: демон цей план ніколи не
  запускав (фази 1–4 позначені зробленими вручну).
- Наслідок ширший за одну задачу: **жоден** план чи фаза проєкту ProjectA не запускається з дашборда.

Джерело істини вже існує в документах і в overlay — просто ніхто його не читає:

- `plan/README.md` (задача 48) має колонку `Repo` у таблиці послідовності фаз: `sk-next`,
  `sk-next (+ helm)`.
- Кожен phase-док має заголовок `| **Repo** | \`sk-next\` (\`/Volumes/Work/ProjectA/sk-next\`) |`.
- `swarmery-workspace/ProjectA/overlay/project.json` і `/Volumes/Work/ProjectA/.claude/project.json`
  обидва оголошують `"mainApp": "sk-next"` та `"repos": [...]`; схема це підтримує
  (`overlays/_schema/project.schema.json:12-17` — `codePath` = «корінь репо(зиторіїв)», `repos` =
  «workspace-relative code paths»).

---

## Ключові архітектурні факти (за кодом — перевірити номери рядків перед правкою)

**Де саме ламається.** Обидві поверхні прогону передають `info.ProjectPath` у worktree-механіку:

- `tools/swarmery/internal/planrun/service.go:243` — `s.Wt.ReclaimEmptyBranch(info.ProjectPath, branch)`;
  `:253` — `s.Wt.Acquire(info.ProjectPath, info.ProjectSlug, taskName)`; `:265`, `:435` — те саме поле.
- `tools/swarmery/internal/phaserun/service.go:241`, `:259`, `:270`, `:297`, `:498` — дзеркально.
- `info.ProjectPath` приходить з одного SELECT: `planrun/service.go:489-502` (`JOIN projects p`),
  `phaserun/service.go:568`.
- `tools/swarmery/internal/worktree/worktree.go:400-408` — `branchExists` навмисно **не** трактує
  вивід git як «гілки немає»: непорожній stderr → помилка. Це правильна поведінка (вона ловить
  зламаний репозиторій); хибний тут — вхід, а не перевірка.

**Що НЕ читає жодна з поверхонь.** `grep -rn "repos\b" internal/{planrun,phaserun,worktree,dispatch}`
дає єдиний хіт — коментар у `dispatch/service.go:482`. Поле `repos` з `project.json` у шляху прогону
не використовується взагалі.

**Куди природно лягає розібраний `Repo`.** `internal/wsingest/epics.go` уже парсить таблицю
послідовності фаз і phase-доки в `epic_phases`: регекси `:33-44`, структура `epicPhase` `:46-57`,
upsert `:507-520`. Колонки `repo` в схемі немає (перевірено `.schema epic_phases`), остання
міграція — `0045_task_progress_high_water.sql`.

**Де мапиться проєкт.** `wsingest.resolveCodePath` (`wsingest.go:288-327`) бере `codePath` з
`overlay/project.json`, далі fallback на `<projects.path>/.claude/project.json` з тим самим ім'ям,
далі basename ↔ slug. `taskProjectID` (`:747-773`) створює рядок `projects` тільки коли workspace
ще не змаплений. Тобто `projects.path` — **ключ атрибуції телеметрії** (cwd сесій), і міняти його
на під-репо не можна: сесії з cwd=`/Volumes/Work/ProjectA` створять проєкт наново, а задачі й картка
проєкту роз'їдуться. Саме тому виправлення робиться в шарі прогону, а не в мапінгу проєктів.

**Вокабуляр помилок API.** `internal/api/runconflict.go:27-61` — стабільні `code`-дискримінатори,
які парсить web-клієнт; `internal/api/planrun.go:91-135` і `internal/api/phaserun.go:120` мапять
сентинели на 409. Нові умови зобов'язані отримати свій `code`, а не приїхати як 500 або як сирий
`fatal:`.

**Промпт прогону.** `planrun/prompt.go:118-146` (`BuildPrompt`) і `phaserun/prompt.go:35-43`
рендерять текст, який агент бачить у worktree. Після зміни cwd = корінь під-репо, а шляхи в
планах написані від парасольки (`sk-next/src/components/...`) — промпт мусить це сказати явно,
інакше агент шукатиме `sk-next/src` усередині `sk-next`.

---

## Дизайн-рішення

**Р1. Резолвер живе в окремому пакеті `internal/repopath`, а не в `worktree`.** `worktree` — це
git-механіка; «який репозиторій має на увазі цей план» — це питання до документів і overlay.
Пакет чистий у ядрі (функція від готових фактів) з тонким fs-шаром, за зразком `internal/staleness`
та `internal/phasediag`.

**Р2. Порядок резолву — від найконкретнішого до найзагальнішого, з валідацією на кожному кроці:**

1. Оголошений у phase-доку `Repo` (абсолютний шлях у бектиках, якщо є; інакше ім'я → join з `projectPath`).
2. Колонка `Repo` таблиці послідовності фаз у `plan/README.md` (та сама нормалізація).
3. `mainApp` з `overlay/project.json`, потім з `<projectPath>/.claude/project.json`.
4. Єдиний елемент `repos[]`, якщо він там один.
5. Сам `projectPath`.

Кандидат приймається, **тільки якщо** він (а) існує, (б) містить `.git`, (в) лежить усередині
`projectPath` (або дорівнює йому). Інакше — наступний кандидат. Це робить зміну зворотно
сумісною за побудовою: для звичайного одно-репо проєкту крок 5 повертає рівно сьогоднішню
поведінку, а помилковий `Repo` у доці не може вивести прогін за межі проєкту.

**Р3. Оголошений репо зберігається в `epic_phases.repo` (міграція 0046), резолв — під час прогону.**
Док = істина, БД = індекс: wsingest пише сирий токен (`sk-next`), а перетворення на абсолютний
шлях робиться в момент `Start`, бо воно залежить від файлової системи й від `project.json`.

**Р4. План із фазами в різних репо не запускається одним прогоном — і каже про це.** `planrun`
запускає весь план в **одному** worktree; якщо незавершені фази оголошують різні репо, це не
конфлікт, який можна вгадати. Нова помилка `ErrPlanSpansRepos` перелічує репо й радить прогін
пофазно (`code: "plan-spans-repos"`). Для задачі 48 усі 5 фаз оголошують `sk-next` — вона піде
одним прогоном.

**Р5. `internal/dispatch` (картки борду) свідомо поза обсягом.** У картки немає phase-доку, з якого
можна прочитати `Repo`; для неї коректний крок — `mainApp`/`repos`, і це окреме рішення з власними
гейтами. Ризик зафіксовано нижче.

---

## Послідовність фаз

| # | Phase | Doc | Depends on |
|---|---|---|---|
| 1 | Резолвер кореня репо (`internal/repopath`) | `phase-1-repopath-resolver.md` | — |
| 2 | Парсинг `Repo` у wsingest + міграція `epic_phases.repo` | `phase-2-parse-declared-repo.md` | — |
| 3 | Підключення до planrun/phaserun + вокабуляр помилок + промпт | `phase-3-wire-run-surfaces.md` | 1, 2 |
| 4 | Наскрізна перевірка на реальному плані 48 + встановлення | `phase-4-verify-end-to-end.md` | 3 |

**Критичний шлях:** 1 → 3 → 4 (фаза 2 паралельна фазі 1; фаза 3 потребує обох).

---

## Наскрізні ризики

1. **Регресія одно-репо проєктів.** Найбільший ризик: усі інші проєкти (`swarmery`, `Fusion`,
   `projectb`, …) сьогодні працюють саме тому, що `projects.path` — це репо. Мітигація: крок 5
   резолву + обов'язковий тест «projectPath уже є репо → повертається він, навіть якщо док
   оголошує щось інше, чого немає на диску».
2. **Втеча за межі проєкту.** `Repo` — це текст із документа, тобто недовірений вхід. Мітигація:
   containment-перевірка після `filepath.EvalSymlinks` (не тільки строковий префікс) — інакше
   `../../etc` або симлінк виводить worktree куди завгодно. Тест обов'язковий.
3. **Шляхи в промпті.** cwd прогону стає під-репо, а плани посилаються на `sk-next/src/...`.
   Мітигація: фаза 3 додає в промпт явний рядок «корінь репо = X; шляхи в плані можуть бути
   з префіксом `<repo>/`».
4. **Гілки й worktree-шляхи не змінюються.** `swarm/plan-<id>` тепер живе в під-репо; шлях
   worktree лишається `<Root>/<projectSlug>/<taskID>`. Для двох різних репо одного проєкту імена
   не конфліктують (різні taskID), але dirty-branch діагностика тепер вимірюється в іншому репо —
   перевірити, що `BranchDirtyError.Base` іменує гілку саме резолвленого репо.
5. **CI-гейт покриття Go — 70 %**, і `swarmery-ci` **не запускається на PR у `dev`** (пам'ять
   `swarmery-ci-skips-dev-prs`): `make test` + `go test -cover` ганяти локально перед PR.
6. **Встановлений бінарник ≠ зібраний** (пам'ять `plan-run-recovery-plan`): перевірка у фазі 4
   робиться проти `make install`-нутого демона, інакше «виправлено» буде неправдою.

---

## Definition of Done

- [x] `▶ Run plan` для задачі 48 у дашборді стартує (202 + рядок у `plan_runs`), worktree
      створюється з коренем `/Volumes/Work/ProjectA/sk-next`.
- [x] Одно-репо проєкт (`swarmery`, задача-план з цього ж воркспейсу) запускається як раніше —
      резолв повертає `projects.path`.
- [x] Проєкт без жодного придатного кандидата дає 409 з `code: "no-repo-root"` і текстом, який
      називає перевірений шлях і причину — а не сирий `fatal: not a git repository`.
- [x] План із фазами в різних репо дає 409 `code: "plan-spans-repos"` з переліком репо.
- [x] `cd tools/swarmery && make test` зелений; `go test -cover` по нових пакетах ≥ 70 %.
- [x] `make install` виконано, перевірка у фазі 4 зроблена проти встановленого бінарника.
