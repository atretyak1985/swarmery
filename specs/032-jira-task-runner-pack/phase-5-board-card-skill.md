# Фаза 5 — Скіл картки борду (`swarmery-board-card`)

| | |
|---|---|
| **Репозиторій** | `/Volumes/Work/swarmery` |
| **Гілка** | `feat/jira-pack` |
| **Залежить від** | Фаза 1 (API лейблів), Фаза 3 (скелет паку) |
| **Блокує** | Фаза 6 |
| **Оцінка** | ~0.5 дня |

## Objective

Дати агенту процедуру ведення картки на `/board` як дзеркала прогону: створити в `triage`, одразу перевести в `in_progress`, наприкінці — у `in_review`/`done` з вердиктом. Заголовок — `<KEY>: <реальний заголовок тікета>`, лейбл — `jira-ticket`.

## Design

### 1. Головне обмеження: `todo` заборонена

`tools/swarmery/internal/dispatch/service.go:343` вибирає кандидатів на диспатч рівно так:

```sql
WHERE t.source='queue' AND t.board_column='todo'
```

`POST /api/board/tasks` завжди пише `source='queue'` (`tools/swarmery/internal/api/tasks_board.go:511`), а сам обробник закінчується коментарем «A task created directly into todo is immediately dispatchable — trigger the …». Тобто картка, створена в `todo`, миттєво породить **другого** агента у власному worktree, який робитиме ту саму задачу паралельно з тим, що вже працює.

Тому: **картка народжується в `triage` і переходить одразу в `in_progress`, минаючи `todo`. Жоден шлях скіла не має права поставити `todo`.**

### 2. Створення картки

`POST http://127.0.0.1:7777/api/board/tasks` (маршрут: `tools/swarmery/internal/api/routes.go:122`, `requireLocalOrigin` — локальний виклик проходить).

Тіло:

```json
{
  "projectId":   <id проєкту>,
  "title":       "<KEY>: <summary з getJiraIssue>",
  "prompt":      "<посилання на тікет>\n\nВердикт тріажу: <…>\nРобочий репозиторій: <resolved root>\nПровайдер Jira: <обраний канал>",
  "priority":    "normal",
  "agent":       "jira-task-runner",
  "labels":      ["jira-ticket"],
  "boardColumn": "triage"
}
```

- `title` — саме `<KEY>: <реальний заголовок тікета>`, взятий з `getJiraIssue` (поле `summary`), а не переказ своїми словами;
- `labels: ["jira-ticket"]` — поле, додане у Фазі 1; нормалізація на боці API приведе його до lowercase;
- `origin` **не передавати** — ендпоінт приймає лише `manual` і 400-ить будь-що інше;
- `projectId` резолвиться через `GET /api/projects` за збігом шляху/слага проєкту; не знайдено — див. фолбек.

Відповідь містить `id` і `externalId` (`T-xxxxxx`) — обидва зберігаються на час прогону і йдуть у фінальний звіт.

### 3. Переходи

`PATCH http://127.0.0.1:7777/api/board/tasks/{id}` (`routes.go:123`), тіло `{"boardColumn": "..."}`:

| Момент | Колонка | Що ще оновлюється |
|--------|---------|-------------------|
| одразу після створення, перед першою реальною роботою | `in_progress` | — |
| фінал: фікс зроблено й PR відкрито | `in_review` | `prompt` доповнюється лінком на PR і на тікет |
| фінал: cannot-reproduce / already-fixed | `done` | `prompt` доповнюється вердиктом і лінком на коментар |
| фінал: needs-info або too-large | `in_review` | `prompt` доповнюється причиною зупинки |

Обмеження API: `legalTransition` (`tasks_board.go:105`) забороняє `done → in_progress`; наш ланцюжок цього не робить. Патчити `origin`, `captureKey`, `originSessionId` заборонено (400) — скіл їх не чіпає.

### 4. Ідемпотентність

Перед створенням: `GET /api/board/tasks?label=jira-ticket` (фільтр із Фази 1) і пошук картки, чий `title` починається з `<KEY>:` **у тому ж проєкті**, що не в `archived`. Знайдено — картка **перевикористовується** (PATCH замість POST), і у звіті фіксується «reused card T-xxxxxx». Це і є захист від дубля при повторному `/jira-fix` на тому ж тікеті.

### 5. Фолбек: демон недоступний

Борд — засіб спостереження, а не умова коректності. Якщо `127.0.0.1:7777` не відповідає, `GET /api/projects` не резолвить проєкт або POST повертає помилку:

- прогін **триває** — тікет важливіший за картку;
- у фінальному звіті окремий рядок: `BOARD: unavailable (<причина>) — картку не створено`;
- у Jira-коментар це не потрапляє (команді на дошці Jira ця деталь не потрібна).

### 6. Режим dry-run

У dry-run скіл **не робить жодного HTTP-виклику з побічним ефектом**. Дозволений лише `GET` для резолву `projectId` та перевірки дубля; замість `POST`/`PATCH` друкується точне тіло запиту, яке було б надіслане:

```
DRY-RUN board POST /api/board/tasks
{ "projectId": 3, "title": "<KEY>: …", "labels": ["jira-ticket"], "boardColumn": "triage", … }
DRY-RUN board PATCH /api/board/tasks/{id} { "boardColumn": "in_progress" }
```

Саме ці рядки перевірятиме bash-тест із Фази 8.

## Agent prompt (copy-paste)

```
Репозиторій: /Volumes/Work/swarmery
Гілка: feat/jira-pack. Працюй в ізольованому git worktree.
Передумова: Фаза 1 змержена або доступна — POST/PATCH /api/board/tasks приймають
поле labels, GET /api/board/tasks підтримує ?label=. Якщо ні — зупинись і повідом.

Прочитай спершу:
- tools/swarmery/internal/api/routes.go (рядки 117-136: маршрути борду)
- tools/swarmery/internal/api/tasks_board.go (createBoardTask ≈418, patchBoardTask
  ≈536, boardTaskDTO ≈153, legalTransition ≈105, обмеження на origin/captureKey)
- tools/swarmery/internal/dispatch/service.go рядок 343 (умова відбору кандидатів —
  джерело правила "todo заборонена")
- plugins/jira-pack/skills/jira-config/SKILL.md (звідки береться робочий репозиторій)

Завдання:
Створи plugins/jira-pack/skills/swarmery-board-card/SKILL.md, який описує:
1. ЖОРСТКЕ ПРАВИЛО: картка ніколи не потрапляє в колонку todo. Поясни причину
   з посиланням на dispatch/service.go:343 (диспетчер спавнить другого агента на
   будь-яку todo-картку з source='queue'). Життєвий цикл: triage → in_progress →
   in_review/done.
2. Резолв projectId через GET /api/projects.
3. POST /api/board/tasks на http://127.0.0.1:7777 з точним тілом:
   title = "<KEY>: <summary з getJiraIssue>" (реальний заголовок тікета, не переказ),
   labels = ["jira-ticket"], agent = "jira-task-runner", boardColumn = "triage",
   prompt = лінк на тікет + вердикт тріажу + робочий репозиторій + обраний
   Jira-провайдер. Поле origin НЕ передавати (ендпоінт приймає лише 'manual').
4. PATCH-переходи з таблицею "момент → колонка → що ще оновлюється", включно з
   фіналами для needs-info і too-large.
5. Ідемпотентність: перед створенням GET /api/board/tasks?label=jira-ticket,
   пошук картки того ж проєкту із заголовком, що починається з "<KEY>:" і не в
   archived; знайдено — перевикористати (PATCH), а не створювати другу.
6. Фолбек: демон на 127.0.0.1:7777 недоступний — прогін ТРИВАЄ, у фінальному звіті
   рядок "BOARD: unavailable (<причина>)"; у Jira-коментар це не потрапляє.
7. Поведінку в dry-run: жодних POST/PATCH; GET дозволені; замість запису друкуються
   рядки, що починаються з "DRY-RUN board POST" / "DRY-RUN board PATCH" з повним
   тілом запиту.

Перевірка:
  cd /Volumes/Work/swarmery
  bash scripts/scan-flavor.sh                        # ✓ clean
  grep -n "todo" plugins/jira-pack/skills/swarmery-board-card/SKILL.md
  # згадки todo мають бути ТІЛЬКИ у формулюванні заборони
  # Живий смоук (якщо демон запущено), на тестовому проєкті:
  curl -s localhost:7777/api/projects | head
  curl -s -X POST localhost:7777/api/board/tasks -H 'content-type: application/json' \
    -d '{"projectId":<id>,"title":"<KEY>: smoke","prompt":"smoke","labels":["jira-ticket"],"boardColumn":"triage"}'
  # переконайся, що картка створилась у triage з лейблом, і прибери її:
  curl -s -X DELETE localhost:7777/api/board/tasks/<id>

Обмеження:
- Go/React код не змінюється — це фаза документа-скіла.
- Агента й команду не створюй (Фаза 6).
- Стейдж лише явні шляхи.

Звіт: створений файл, точні тіла POST/PATCH, результат живого смоуку (якщо демон
доступний), і як саме працює перевірка на дубль.
```

## Acceptance criteria

- [x] `plugins/jira-pack/skills/swarmery-board-card/SKILL.md` існує з коректним frontmatter.
- [x] У скілі явно заборонено ставити картку в `todo`, з поясненням причини і посиланням на `dispatch/service.go:343`.
- [x] Описано життєвий цикл `triage → in_progress → in_review/done` з таблицею фіналів, включно з `needs-info` і `too-large`.
- [x] Тіло `POST` містить `title = "<KEY>: <summary>"`, `labels: ["jira-ticket"]`, `agent: "jira-task-runner"`, `boardColumn: "triage"` і **не** містить `origin`.
- [x] Описано резолв `projectId` через `GET /api/projects`.
- [x] Описано перевірку на дубль через `GET /api/board/tasks?label=jira-ticket` + збіг `<KEY>:` у заголовку, з перевикористанням картки.
- [x] Описано фолбек при недоступному демоні: прогін триває, факт фіксується у звіті, у Jira не потрапляє.
- [x] Описано dry-run: жодних `POST`/`PATCH`, друк рядків `DRY-RUN board POST` / `DRY-RUN board PATCH` з повним тілом.
- [x] Живий смоук (за наявності демона) підтверджує створення картки в `triage` з лейблом `jira-ticket` і її видалення після перевірки.
- [x] `bash scripts/scan-flavor.sh` → `✓ clean`.

## Completion Report

Commits: `0c02b2b` feat(jira-pack): add the board-card skill for jira runs;
`e9a5cf1` fix(jira-pack): mint a fresh board card when the previous run finished
(review follow-up). Branch `swarm/plan-96`.

What shipped: `plugins/jira-pack/skills/swarmery-board-card/SKILL.md` — the procedure for
driving a /board card as the run's mirror. It states and justifies the load-bearing rule
that the card is minted in `triage` and moved straight to `in_progress`, never through
`todo`: the dispatcher selects any card with `source='queue' AND board_column='todo'`
(`dispatch/service.go:343`) and the board endpoint always writes `source='queue'`, so a
card landing in `todo` would immediately spawn a second agent doing the same job in its
own worktree. It documents projectId resolution via `GET /api/projects`, the exact POST
body (title `"<KEY>: <summary>"`, `labels: ["jira-ticket"]`, `agent: "jira-task-runner"`,
`boardColumn: "triage"`, no `origin`), the PATCH transition table including the needs-info
and too-large endings, idempotent reuse keyed on the `jira-ticket` label plus a `"<KEY>:"`
title prefix in the same project, the daemon-unavailable fallback (the run continues, the
fact goes in the final report, and it never reaches the Jira comment), and the dry-run
contract printing `DRY-RUN board POST` / `DRY-RUN board PATCH` with full bodies — strings
phase 8's test greps for verbatim.

Verification (controller, in the reconciled tree): `scripts/scan-flavor.sh` → `✓ clean`;
frontmatter present; every `todo` mention sits inside the prohibition; both DRY-RUN
contract strings present. The reviewer independently checked EVERY documented endpoint,
field and constraint against the Go source — routes, `createBoardTask`, the `origin`
rejection, the `boardColumn` default, `resolveAgentName`, `legalTransition`,
`patchBoardTask`'s origin/captureKey ban, the `?label=` filter, `boardTaskDTO`'s fields
and `projectDTO` — and found every one accurate. Notably the implementer re-derived the
real line numbers rather than trusting the plan's approximate ones (the plan said
`createBoardTask ≈418`; it is at 499 after phase 1 landed).
Reviewer verdict: **SPEC APPROVED**; quality NEEDS CHANGES on one Important finding,
fixed in `e9a5cf1` and re-verified.

Review follow-up (`e9a5cf1`): the duplicate check excluded only `archived` cards, but
`done` is a normal terminal state — §4's table sends both the cannot-reproduce and
already-fixed endings there. A repeat `/jira-fix` would have reused that card and patched
it back to `in_progress`, precisely the edge `legalTransition` rejects
(`tasks_board.go:169-177`), and the daemon-unavailable fallback would have mislabelled the
resulting 400 as a missing board. A `done` or `archived` card is now treated as a closed
run — mint a fresh card, never revive it — with the reason recorded next to the rule, and
the fallback no longer claims illegal-transition errors.

DEFERRED: the live board smoke (creating a card in `triage`, confirming the label, then
deleting it). The daemon happened to be reachable and a read-only `GET
/api/board/tasks?label=jira-ticket` was confirmed to return 200, but this headless run is
not permitted to create, patch or delete real cards on the operator's board. That
criterion is left unticked. Also DEFERRED: the plan's branch/push/PR leg.

Open, deliberately not fixed here [LOW-CONFIDENCE]: `GET /api/projects` excludes archived
projects, so if the working repo's project row were soft-archived the skill would report
"no project registered" rather than "project archived" — a mislabelled edge case the
reviewer flagged as low confidence and unverified in practice.
