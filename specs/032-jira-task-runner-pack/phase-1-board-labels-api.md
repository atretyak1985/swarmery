# Фаза 1 — Лейбли карток борду: сховище + API

| | |
|---|---|
| **Репозиторій** | `/Volumes/Work/swarmery` (модуль `tools/swarmery`) |
| **Гілка** | `feat/board-task-labels` (від свіжого `dev`) |
| **Залежить від** | — |
| **Блокує** | Фаза 2 (UI), Фаза 5 (скіл картки борду) |
| **Оцінка** | ~0.5 дня |

## Objective

Додати картці борду справжні лейбли: колонку в БД, підтримку в `POST`/`PATCH /api/board/tasks`, поле в DTO і фільтр у списковому ендпоінті. Без цього агент не має чим позначити картку, створену з Jira-тікета.

## Design

### 1. Міграція `0049_task_labels.sql`

Наступний вільний номер — `0049` (останній наявний: `0048_task_capture.sql`). Міграції застосовуються в порядку імен файлів через `//go:embed migrations/*.sql` (`tools/swarmery/internal/store/migrate.go:13-16`), тому достатньо покласти файл у каталог.

Зразок для форми даних — теги проєкту (`tools/swarmery/internal/store/migrations/0015_project_meta.sql:8`):

```sql
-- 0049: board task labels — free-form marks on a card, JSON array of lowercase
-- strings ('["jira-ticket"]'). Mirrors projects.tags (0015): storage is a TEXT
-- column holding compact JSON, not a join table — the board reads every card in
-- one query and a second table would buy nothing but a join.
--
-- Existing cards get '[]' and render exactly as before.

ALTER TABLE tasks ADD COLUMN labels TEXT NOT NULL DEFAULT '[]';
```

Індекс не додаємо: фільтрація за лейблом іде по вже завантаженому набору карток проєкту (борд і так читає всі рядки колонок), а SQLite-індекс по JSON-тексту тут не допоміг би.

### 2. Нормалізація значень

Правило (чисте, юніт-тестоване, поруч із `normalizePriority` у `tools/swarmery/internal/api/tasks_board.go:80`):

```go
// normalizeLabels lowercases, trims, drops empties and de-duplicates while
// preserving first-seen order. Rejects labels longer than 40 chars or holding
// characters outside [a-z0-9-_]. nil → empty slice (stored as "[]").
func normalizeLabels(xs []string) ([]string, error)
```

Обмеження: максимум 10 лейблів на картку, довжина ≤ 40, дозволені символи `a-z0-9-_`. Помилка → `400` з людським текстом (патерн `badRequest(w, err)`).

### 3. `POST /api/board/tasks`

Файл `tools/swarmery/internal/api/tasks_board.go`, функція `createBoardTask` (≈рядок 418):

- у анонімний `body` struct додати `Labels []string \`json:"labels"\``;
- після `normalizePriority` викликати `normalizeLabels`, потім `marshalStringList` (наявний хелпер, рядок ≈118);
- у `INSERT INTO tasks (...)` (≈рядок 507) додати колонку `labels` і відповідний плейсхолдер.

### 4. `PATCH /api/board/tasks/{id}`

Функція `patchBoardTask` (≈рядок 536): додати `Labels *[]string \`json:"labels"\`` і, за аналогією з `FileScope`/`Dependencies`, гілку, що нормалізує, маршалить і додає `labels = ?` у `sets`. Лейбли **не** капчур-owned: на відміну від `origin`/`captureKey` їх патчити можна.

### 5. DTO + читання

- `boardTaskDTO` (≈рядок 153): додати `Labels []string \`json:"labels"\`` — поле масиву, ніколи не `null` у відповіді.
- `boardTaskSelect` (≈рядок 200): додати `t.labels` у список колонок (у той самий порядок, що й у `scanBoardTask`).
- `scanBoardTask`: сканувати в локальний `labels string` і розпакувати через наявний `unmarshalStringList` (порожньо/NULL → `[]string{}`).

### 6. Фільтр у `GET /api/board/tasks`

`listBoardTasks` (≈рядок 336) вже має опційні фільтри. Додати `?label=<slug>`: нормалізувати вхідне значення тим самим `normalizeLabels` (один елемент) і відфільтрувати вже зчитані рядки в Go — цього достатньо на масштабах борду і не тягне JSON-функції SQLite.

### 7. Тести

У `tools/swarmery/internal/api/tasks_board_test.go` (наявний файл із тестами борду):

- round-trip: `POST` з `labels:["Jira-Ticket"," jira-ticket "]` → у відповіді рівно `["jira-ticket"]`;
- `POST` без `labels` → `[]` у відповіді, не `null`;
- `PATCH` з `labels:[]` очищає мітки;
- `POST` з 11 лейблами або лейблом `"has space"` → `400`;
- `GET /api/board/tasks?label=jira-ticket` повертає лише марковані картки;
- окремий тест на міграцію: БД, створена до 0049, після `Migrate` має колонку `labels` зі значенням `'[]'` для наявних рядків.

Юніт-тест на `normalizeLabels` — у тому ж стилі, що наявні pure-тести (`normalizePriority`, `marshalStringList`).

## Agent prompt (copy-paste)

```
Репозиторій: /Volumes/Work/swarmery
Робота ведеться в ІЗОЛЬОВАНОМУ git worktree від свіжого dev — у цьому чекауті
паралельно працюють інші сесії. Гілка: feat/board-task-labels.

Прочитай спершу:
- tools/swarmery/internal/store/migrations/0015_project_meta.sql (зразок JSON-масиву тегів)
- tools/swarmery/internal/store/migrate.go (як застосовуються міграції)
- tools/swarmery/internal/api/tasks_board.go (createBoardTask, patchBoardTask,
  boardTaskDTO, boardTaskSelect, scanBoardTask, marshalStringList/unmarshalStringList,
  normalizePriority)
- tools/swarmery/internal/api/tasks_board_test.go (стиль тестів борду)
- /Volumes/Work/swarmery/CLAUDE.md (розділ про tools/swarmery і гейт покриття)

Завдання:
1. Створи tools/swarmery/internal/store/migrations/0049_task_labels.sql:
   ALTER TABLE tasks ADD COLUMN labels TEXT NOT NULL DEFAULT '[]';
   з коментарем-шапкою в стилі сусідніх міграцій (що це, чому TEXT+JSON, а не
   окрема таблиця, що буде з наявними картками).
2. У tasks_board.go додай чисту функцію normalizeLabels([]string) ([]string, error):
   trim + lowercase, викидає порожні, дедуплікує зі збереженням порядку першої
   появи, забороняє >10 елементів, довжину >40 і символи поза [a-z0-9-_].
3. Підтримай labels у createBoardTask: поле в body, нормалізація, marshalStringList,
   колонка в INSERT.
4. Підтримай labels у patchBoardTask: *[]string, нормалізація, додавання
   "labels = ?" у sets. Лейбли патчаться вільно (це НЕ capture-owned поле —
   не додавай їх до заборони поруч з origin/captureKey).
5. Додай Labels []string `json:"labels"` у boardTaskDTO, t.labels у boardTaskSelect
   і розпакування через unmarshalStringList у scanBoardTask. Відповідь ніколи не
   містить null — тільки [].
6. Додай фільтр ?label=<slug> у listBoardTasks (нормалізуй вхід тим самим
   правилом; фільтруй у Go, не в SQL).
7. Тести в tools/swarmery/internal/api/tasks_board_test.go: round-trip нормалізації,
   дефолт [] замість null, очищення через PATCH, 400 на завеликий/некоректний
   лейбл, фільтр ?label=, і тест міграції на БД, створеній до 0049.
   Плюс юніт-тест на normalizeLabels.

Перевірка (усе має бути зелене):
  cd /Volumes/Work/swarmery/tools/swarmery
  make test
  go test ./internal/api -run Board -v
  go test ./internal/store -v
  go test ./... -coverprofile=/tmp/c.out && go tool cover -func=/tmp/c.out | tail -1
  (покриття по модулю без cmd/swarmery, web, internal/docsfs має лишитись ≥70% —
   swarmery-ci.yml не запускається на PR у dev, тому це локальний гейт)

Обмеження:
- Не чіпай web/ — UI це Фаза 2.
- Не чіпай dispatch/, verify/ — семантика диспетчера не змінюється.
- Стейдж лише явні шляхи, які ти створив/змінив. Ніякого git add -A.
- Не комітити нічого, крім цієї фази.

Звіт: перелік змінених файлів, вивід make test і рядок сумарного покриття,
приклади JSON-відповідей POST/PATCH з лейблами, і що саме перевіряє кожен новий тест.
```

## Acceptance criteria

- [x] Файл `tools/swarmery/internal/store/migrations/0049_task_labels.sql` існує, застосовується `Migrate` без помилок, наявні рядки `tasks` отримують `labels = '[]'`.
- [x] `POST /api/board/tasks` з `"labels":["Jira-Ticket"," jira-ticket "]` повертає рівно `"labels":["jira-ticket"]`.
- [x] `POST` без поля `labels` повертає `"labels":[]` (не `null`), і всі наявні читання карток продовжують працювати.
- [x] `PATCH /api/board/tasks/{id}` змінює й очищає лейбли; спроба передати `origin`/`captureKey` як і раніше дає `400`.
- [x] Некоректний лейбл (пробіли, довжина >40) і більш ніж 10 лейблів дають `400` з людським поясненням.
- [x] `GET /api/board/tasks?label=jira-ticket` повертає лише марковані картки.
- [x] `go test ./internal/api -run Board` і `go test ./internal/store` зелені; `make test` зелений.
- [x] Сумарне покриття модуля (без `cmd/swarmery`, `web`, `internal/docsfs`) ≥ 70%.
- [x] Каталог `web/` не змінювався в цій фазі.

## Completion Report

Status: [x] Done
Completed by: @implementation-agent
Date: 2026-08-03
Changes made:
- `tools/swarmery/internal/store/migrations/0049_task_labels.sql`: new migration, `ALTER TABLE tasks ADD COLUMN labels TEXT NOT NULL DEFAULT '[]'` (~7 lines incl. header comment).
- `tools/swarmery/internal/api/tasks_board.go`: added `normalizeLabels`, `validLabelChars`, `containsLabel` pure helpers; wired `labels` into `boardTaskDTO`, `boardTaskSelect`, `scanBoardTask`, `createBoardTask` (body field + INSERT column), `patchBoardTask` (body field + `sets` branch), and a `?label=` filter in `listBoardTasks` (~110 lines added/changed).
- `tools/swarmery/internal/api/tasks_board_helpers_test.go`: added `TestNormalizeLabels` (10 cases + 10/11-label boundary) and `TestContainsLabel` (~65 lines).
- `tools/swarmery/internal/api/tasks_board_test.go`: added `"labels"` to the frozen `boardTaskKeys` WS-shape list; added `TestBoardTaskLabels` covering default-empty, case/whitespace/dedup normalization, 400s (too-many/space/too-long), PATCH set+clear, and the `?label=` list filter (~75 lines).
- `tools/swarmery/internal/store/migrate_0049_test.go`: new file, `TestMigrate0049FreshDB` + `TestMigrate0049OnPopulatedDB` (backfill to `'[]'`, idempotency) (~50 lines).

Verification output:
- `go build ./...` — clean.
- `go test ./internal/api -run Board -v` — 12/12 PASS (incl. new `TestBoardTaskLabels`).
- `go test ./internal/api -v` (full package) — PASS, 26.08s.
- `go test ./internal/store -v` (full package) — PASS, 1.38s (incl. new `TestMigrate0049FreshDB`/`TestMigrate0049OnPopulatedDB`).
- `make test` — first run showed one unrelated FAIL (`internal/toolproc.TestStartParsesDashboardURL`, a stdout-parse timing test with zero relationship to this phase's files); re-ran `go test ./internal/toolproc` standalone and `make test` again — both green. Confirmed pre-existing flake under full-suite parallel load, not a regression from this change (`git status --porcelain` shows no files touched outside the list above).
- Coverage: `go test ./... -coverprofile=/tmp/c1.out`, then filtered the profile to drop `cmd/swarmery`, `internal/docsfs`, `tools/swarmery/web` lines before `go tool cover -func`: **`total: (statements) 80.6%`** (≥ 70% floor). Unfiltered total was 78.4%.

Example JSON responses:
```
POST /api/board/tasks {"projectId":1,"title":"jira card","prompt":"p","labels":["Jira-Ticket"," jira-ticket "]}
→ 201 {"id":2,...,"fileScope":[],"labels":["jira-ticket"],"dependencies":[],...}

POST /api/board/tasks {"projectId":1,"title":"plain","prompt":"p"}
→ 201 {"id":1,...,"labels":[],...}   // never null

PATCH /api/board/tasks/1 {"labels":["Foo","bar"]}
→ 200 {...,"labels":["foo","bar"],...}

PATCH /api/board/tasks/1 {"labels":[]}
→ 200 {...,"labels":[],...}          // clears

POST /api/board/tasks {"projectId":1,"title":"t","prompt":"p","labels":["has space"]}
→ 400 {"error":"label \"has space\": only lowercase letters, digits, - and _ are allowed"}

GET /api/board/tasks?label=jira-ticket
→ 200 [ <only the "jira card" task> ]
```

What each new test verifies:
- `TestNormalizeLabels`: trim/lowercase, empty-drop, first-seen-order dedup, char-set rejection, 40-char boundary (40 ok, 41 rejected), 10/11-label boundary, `nil`→`[]`.
- `TestContainsLabel`: membership scan incl. `nil` slice.
- `TestBoardTaskLabels`: POST default `[]` (not `null`); POST normalization round-trip; 400 on too-many/space/too-long; PATCH set then clear; PATCH-set 400 does not corrupt state; `?label=` list filter returns only matching cards; malformed `?label=` value → 400.
- `TestMigrate0049FreshDB`: column + `schema_migrations` row exist after a clean `Migrate`.
- `TestMigrate0049OnPopulatedDB`: pre-existing row backfills to `labels='[]'`; migration is idempotent on re-run.

Deviations: None from the plan's design. One incidental fix scoped strictly to the frozen `boardTaskKeys` test fixture (added `"labels"`) — required for `TestWSTaskUpdatedShape` to keep passing once the DTO gained the field; no behavioral change outside the plan. Two test files not literally named in the plan were used/created to match established repo conventions: `normalizeLabels`/`containsLabel` unit tests went into `tasks_board_helpers_test.go` (where `normalizePriority`/`marshalStringList` tests already live, matching the plan's "same style" instruction) rather than `tasks_board_test.go`; the migration test went into a new `migrate_0049_test.go` (one file per migration is the existing convention: `migrate_0048_test.go`, `migrate_0047_test.go`, …) rather than the shared `migrate_test.go`.
Deferrals: `web/src/api/types.ts` mirror is Phase 2's responsibility per the plan; not touched here.
Next step ready: Yes


Commit: `e6b1848` — feat(swarmery): add labels to board cards (storage + API), on branch `swarm/plan-96`.

Controller acceptance (run-plan, headless): implementer's work reconciled from its
harness worktree onto `swarm/plan-96` at base `e596b82`, then re-verified in the
reconciled tree (build clean; `./internal/api -run Board` OK; `./internal/store` OK;
`TestNormalizeLabels`/`TestContainsLabel` PASS; coverage 78.4% unfiltered / 80.6%
filtered). `make test` fails only on `internal/toolproc.TestStartParsesDashboardURL`,
confirmed a pre-existing timing flake (3/3 green standalone, package untouched here).
Fresh reviewer verdict: **SPEC APPROVED / QUALITY APPROVED**, 9/9 criteria covered,
no Critical or Important findings.

Deviations: label unit tests live in `tasks_board_helpers_test.go` (next to the
existing `normalizePriority`/`marshalStringList` tests) and the migration test in a
new `migrate_0049_test.go` (one-file-per-migration, as with 0047/0048), rather than
in the single files the prompt named — the plan's own "same style" instruction points
at exactly these locations. Reviewer classified this as a justified improvement.

DEFERRED: the plan's branch/PR leg (`feat/board-task-labels` off fresh `dev`, push,
PR). This headless run is confined to worktree branch `swarm/plan-96` and is
forbidden from pulling the base branch, pushing, or opening PRs.
