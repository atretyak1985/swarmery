# Spec — Land-criteria UX

## Проблема

Фаза 42105 (план tutor-bot-contract, task 694, проєкт project-e) лишилась з одним відкритим
`[LAND] PR \`feat/tutor-5-planner\` злито в \`main\``. У вкладці Criteria це голий перемикач; дія
посадки є лише у Review; Needs you таку фазу не показує (`needs_you_phases.go:38-50` бере лише
`[MANUAL]`); гілки `feat/tutor-5-planner` не існує — демон працював на `swarm/phase-42105`; а PR,
відкритий руками, `landpoll` не бачить, бо читає лише фази у `pr_open` з записаним URL.

## Історії

- Як оператор, у Criteria я бачу біля відкритого `[LAND]` дію (Review, Push + PR, посилання на PR) або пояснення, чому дії нема.
- Як оператор, у Needs you я бачу фази, яким лишилось тільки злиття.
- Як оператор, у Review я бачу, коли гілка з плану не та, що реально посадиться.
- Як автор плану, планувальник не вписує в `[LAND]` назву гілки, якої демон не використовує.
- Як оператор, PR, відкритий поза дашбордом для `swarm/phase-<id>`, з'являється у фазі сам.

## Acceptance criteria

- [ ] **SC-1** — У вкладці Criteria кожен відкритий `[LAND]`-рядок фази з Review-вкладкою має кнопку «Відкрити в Review →», що перемикає панель на `review`.
- [ ] **SC-2** — Коли `canLand(phase)` істинне і `phase.runBranch !== ''`, під відкритим `[LAND]`-рядком є «Push + open <change>», що викликає той самий land API з `action: "pr"`.
- [ ] **SC-3** — Коли `landing.state === 'pr_open'` і є `prUrl`, під `[LAND]`-рядком показано посилання з текстом `prLinkText()` («PR #N»).
- [ ] **SC-4** — Коли `phase.runBranch === ''`, під `[LAND]`-рядком є пояснення «фаза не запускалась демоном — гілки для посадки немає; познач вручну після злиття», а ручний перемикач лишається робочим.
- [ ] **SC-5** — `GET /api/epics?projectId=` віддає `runBranch` для кожної фази (`""` коли run-у не було).
- [ ] **SC-6** — `GET /api/needs-you` повертає item `kind: "awaiting_merge"` для фази, у якої всі відкриті критерії — `[LAND]`, `run_branch` непорожній і стан посадки ∈ {ready, pushed, pr_open}; не повертає для архівованого плану, для `merged`, для `returned` і для фази з відкритим виконавчим чи `[MANUAL]` критерієм.
- [ ] **SC-7** — Сторінка Needs you рендерить `awaiting_merge` з міткою «Очікує злиття»/«Awaiting merge», посиланням на вкладку Review фази і (для pr_open) посиланням на PR; лічильник сайдбара його враховує.
- [ ] **SC-8** — `GET …/phases/{id}/review` віддає `headerBranch` (значення `**Branch:**` із заголовка doc-а або `""`), а Review показує попередження, коли `headerBranch !== ''` і `headerBranch !== branch`.
- [ ] **SC-9** — Рішення «Land ніколи не пушить гілку заголовка» записане в `plan-format.md` з причинами.
- [ ] **SC-10** — `planner.md` і `plan-format.md` подають приклад `[LAND]` без назви гілки (`PR фази злито в main` / `phase PR merged into main`) і явно забороняють назву гілки в `[LAND]`; core `plugin.json` і `metadata.version` маркетплейсу підняті на один і той самий новий мінор.
- [ ] **SC-11** — `repoprovider.Provider` має `FindChangeRequest(ctx, t, head)`; GitHub і GitLab реалізації покриті тестами: відкритий має пріоритет, далі найсвіжіший злитий, закриті без злиття ігноруються, «нічого не знайдено» — не помилка.
- [ ] **SC-12** — `landpoll.RunOnce` знаходить PR для фаз ready/pushed з `run_branch`, ≤ `DiscoverMax` (дефолт 5) на тік, пропускає перевірені < 1 год тому, записує `pr_url/pr_number/pr_provider` + `pr_open` охоронним UPDATE; злитий знайдений PR переводить фазу в `merged` і тікає `[LAND]`.
- [ ] **SC-13** — `POST …/landing/refresh` для фази ready/pushed з `run_branch` виконує виявлення (200 з новим landing або 409 `no-change-request` з текстом «PR для <branch> не знайдено»); у Review для ready/pushed є кнопка «Знайти PR».
- [ ] **SC-14** — Після злиття всіх фаз на `main` зелені: `make test`, web `test` + `build` + `i18n:check`, `scan-flavor.sh`, `docgen/apply-counts.sh --check`, `validate-agent-refs.sh`.
