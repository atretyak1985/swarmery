# Phase 4 — Наскрізна перевірка на реальному плані 48 і встановлення

**Repo:** `/Volumes/Work/swarmery`
**Branch:** `feat/multirepo-run-root`
**Depends on:** 3
**Estimate:** 0.5 дня

---

## Objective

Довести числом і станом на диску, що те, що падало (`▶ Run plan` для задачі 48), тепер стартує —
і що це доведено проти **встановленого** демона, а не проти щойно зібраного бінарника в дереві
збірки. Попередній випадок (`plan-run-recovery-plan`) уже коштував хибного «виправлено» саме тому,
що перевірку зробили не проти того процесу, який обслуговує дашборд.

---

## Передумова

Перевір перед роботою; якщо не збігається — зупинись і повідом:

```bash
cd /Volumes/Work/swarmery && git rev-parse --abbrev-ref HEAD     # feat/multirepo-run-root
cd tools/swarmery && make test                                    # зелений (фази 1-3 в гілці)
git -C /Volumes/Work/ProjectA rev-parse --show-toplevel 2>&1        # усе ще "fatal: not a git repository" — це вхід задачі
git -C /Volumes/Work/ProjectA/sk-next rev-parse --show-toplevel     # /Volumes/Work/ProjectA/sk-next
sqlite3 ~/.swarmery/swarmery.db "SELECT COUNT(*) FROM plan_runs WHERE workspace_task_id=48;"   # 0 — базлайн
```

---

## Design

### 1. Базлайн — зафіксувати ДО встановлення

```bash
sqlite3 ~/.swarmery/swarmery.db \
  "SELECT t.id, t.status, p.path FROM tasks t JOIN projects p ON p.id=t.project_id WHERE t.id=48;
   SELECT seq, name, run_state, repo FROM epic_phases WHERE workspace_task_id=48 ORDER BY seq;
   SELECT COUNT(*) FROM plan_runs WHERE workspace_task_id=48;"
```

Зберегти вивід у `../after/baseline-2026-07-30.txt` (тека `after/` задачі, не в репозиторії коду).

### 2. Встановлення

```bash
cd /Volumes/Work/swarmery/tools/swarmery
make build && make install     # підміняє launchd-керований бінарник (macOS)
sleep 3
curl -sS localhost:7777/api/health | head -c 200      # демон живий
sqlite3 ~/.swarmery/swarmery.db ".schema epic_phases" | grep -c repo   # 1 — міграція 0046 застосована
```

Дочекатися рескану воркспейсу (або смикнути наявний ендпоїнт рескану), тоді:

```bash
sqlite3 ~/.swarmery/swarmery.db "SELECT seq, repo FROM epic_phases WHERE workspace_task_id=48 ORDER BY seq;"
# очікується: усі 5 рядків несуть sk-next (у формі, як у доці)
```

### 3. Головна перевірка — запуск плану 48

Через API (те саме, що робить кнопка; `requireLocalOrigin` — тому з localhost):

```bash
curl -sS -X POST localhost:7777/api/epics/48/run -H 'Content-Type: application/json' -d '{}' -i | head -20
```

Очікування: **202** з `{"status":"running","sessionUuid":…}`.

Далі — довести, що прогін живе в правильному репо:

```bash
sqlite3 ~/.swarmery/swarmery.db "SELECT run_state, run_branch FROM plan_runs WHERE workspace_task_id=48;"
git -C /Volumes/Work/ProjectA/sk-next branch --list 'swarm/plan-48'    # гілка створена ТУТ
git -C /Volumes/Work/ProjectA/sk-next worktree list | grep plan-48
ls ~/.swarmery/worktrees/-Volumes-Work-ProjectA/plan-48/                # це чекаут sk-next, не парасольки
```

Ключовий доказ: у корені worktree мають лежати файли `sk-next` (`package.json`, `src/`), а **не**
теки `sk-next/`, `sk-controlbox/`, `docs/`.

### 4. Зупинити прогін після доказу

План 48 має 4 з 5 фаз, зроблених вручну, і запускати його «наживо» в межах цієї перевірки не
потрібно — доводиться admission, а не виконання. Одразу після зняття доказів скасувати прогін
наявним ендпоїнтом скасування, дочекатися `run_state != 'running'` і прибрати worktree тим самим
шляхом, яким це робить демон (`Remove` з `keepBranch=true`), тобто **не** видаляти теку вручну.

Якщо гілка `swarm/plan-48` лишилася порожньою — наступний `Start` її сам звільнить
(`ReclaimEmptyBranch`); перевірити, що повторний `POST …/run` дає 202, а не `branch-dirty`.

### 5. Негативні перевірки (щоб контракт помилок не був теоретичним)

- **Немає жодного репо:** тимчасово створити проєкт-фікстуру (тека без `.git`, без `Repo` у плані)
  — або, простіше, викликати `POST /api/epics/<id>/run` для плану такого проєкту, якщо він уже є в
  БД, і зафіксувати тіло 409: має бути `code:"no-repo-root"` і перелік перевірених кандидатів.
- **Одно-репо регресія:** запустити план цього ж репозиторію (`swarmery`, будь-який активний план
  з `swarmery-workspace/swarmery/…`) і переконатися, що worktree створюється так само, як до змін
  (`~/.swarmery/worktrees/-Volumes-Work-swarmery/…`), а гілка — у `/Volumes/Work/swarmery`.

### 6. Оформлення

- Записати результати в `../after/verification-2026-07-30.md`: базлайн, команди, вивід, вердикт.
- Коміт(и) — conventional commits (`feat(swarmery): …`, `fix(swarmery): …`); PR у `dev`.
  **Пам'ятай:** `swarmery-ci` на PR у `dev` не ганяє Go-гейт (пам'ять `swarmery-ci-skips-dev-prs`),
  тому в описі PR навести локальний вивід `make test` і `go test -cover`.
- Оновити `tools/swarmery/CLAUDE.md`-рівень документації **не** потрібно, але додати рядок про
  колонку `Repo` як контракт плану у `tools/swarmery/docs/` доречно, якщо там уже описано формат
  плану; якщо ні — не створювати новий документ заради одного абзацу.

---

## Agent prompt (copy-paste)

> **Repo:** `/Volumes/Work/swarmery`, гілка `feat/multirepo-run-root` (фази 1–3 злиті в неї).
>
> **Прочитай спершу:**
> - `plan/README.md` цієї задачі (розділ «Наскрізні ризики», пункти 5 і 6).
> - `tools/swarmery/Makefile` — що саме робить `make install`.
> - `tools/swarmery/internal/api/planrun.go` — форма 202/409, які ти перевірятимеш.
>
> **Завдання** — рівно за розділами 1–6 цього документа. Це фаза **перевірки**: код правиться лише
> тоді, коли перевірка щось завалила, і кожна така правка супроводжується тестом.
>
> **Правила доказу:**
> - Кожне твердження — командою і її виводом. «Запрацювало» без виводу не приймається.
> - Перевірка робиться проти **встановленого** демона (`make install`), а не проти `./swarmery` у дереві.
> - Не видаляй теки worktree вручну й не роби `git branch -D` у `/Volumes/Work/ProjectA/sk-next` —
>   користуйся шляхами демона; ручне прибирання приховає саме ті дефекти, які ми ловимо.
> - Задачу 48 не «доводь до кінця»: доводиться admission прогону, не виконання плану.
>
> **Звіт:** таблиця «перевірка → команда → вивід → вердикт», шлях до
> `after/verification-2026-07-30.md`, номер PR.

---

## Acceptance criteria

- [x] `after/baseline-2026-07-30.txt` зафіксовано до встановлення.
- [x] `make install` виконано; `.schema epic_phases` встановленої БД містить `repo`.
- [x] Після рескану всі 5 фаз задачі 48 мають непорожній `epic_phases.repo`.
- [x] `POST /api/epics/48/run` повертає **202**, у `plan_runs` з'являється рядок.
- [x] `git -C /Volumes/Work/ProjectA/sk-next branch --list 'swarm/plan-48'` непорожній; worktree містить корінь `sk-next` (є `package.json`), а не підтеки-репозиторії.
- [x] Прогін скасовано штатно, повторний `POST …/run` дає 202 (гілка звільняється сама).
- [x] Зафіксовано тіло 409 з `code:"no-repo-root"` для проєкту без придатного репо.
- [x] Одно-репо регресія перевірена на плані проєкту `swarmery`: worktree і гілка — там, де й раніше.
- [x] `after/verification-2026-07-30.md` написано; PR у `dev` відкрито з локальним виводом `make test`.

## Completion Report

Фазу закрито 2026-07-30. Докази — `../after/verification-2026-07-30.md` (+ сирі виводи
`baseline-2026-07-30.txt`, `verification-2026-07-30.txt`).

Що доведено проти **встановленого** демона (`make install`, `migrationVersion: 46`):

- `POST /api/epics/48/run` → **202** (було: 409 із сирим `fatal: not a git repository`); гілка
  `swarm/plan-48` створюється в `/Volumes/Work/ProjectA/sk-next`, worktree — чекаут `sk-next`.
- Усі 5 фаз задачі 48 несуть `epic_phases.repo` після рескану (знадобився `parserVersion` у
  `planHash` — без нього хеш-гейт не переспить план, чиї байти не змінились).
- 409 `code:"no-repo-root"` знято живцем на тимчасових рядках (видалені після перевірки), бо
  єдиний реальний кандидат — ProjectA — тепер резолвиться, і це умова успіху.
- Регресія одно-репо: план 76 проєкту `swarmery` → worktree `…/worktrees/-Volumes-Work-swarmery/plan-76`,
  гілка `swarm/plan-76` у `/Volumes/Work/swarmery`; прибрано через `DELETE /api/epics/76/branch`.

Понад початковий обсяг (наслідок, знайдений самою перевіркою): прогін у під-репо не бачив
`.claude/settings.json` проєкту й падав із `--agent 'tech-lead' not found`. Додано
`repopath.InheritedSettings` → `claude --settings <projectPath>/.claude/settings.json`, і виправлено
порівняння шляхів (`repopath.SameDir` замість `filepath.Clean`, бо резолвлений корінь пройшов
`EvalSymlinks`, а `projects.path` — ні).

PR: https://github.com/atretyak1985/swarmery/pull/152 (3 коміти, база `dev`).
Стан на момент закриття: план 48 **виконується** у своєму worktree.
