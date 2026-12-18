# Фаза 2 — Лейбли карток борду: дашборд

| | |
|---|---|
| **Репозиторій** | `/Volumes/Work/swarmery` (`tools/swarmery/web`) |
| **Гілка** | `feat/board-task-labels` (та сама, що у Фазі 1) |
| **Залежить від** | Фаза 1 |
| **Блокує** | Фаза 8 (реліз) |
| **Оцінка** | ~0.5 дня |

## Objective

Зробити лейбл видимим і корисним: бейдж на картці, фільтр на сторінці борду, поле в модалці створення задачі. Без цього мітка `jira-ticket` існує лише в БД, і вимога «помічати картки лейблом» не виконана з точки зору оператора.

## Design

### 1. Типи

`tools/swarmery/web/src/api/types.ts`, інтерфейс `BoardTask` (≈рядок 1296) дзеркалить `boardTaskDTO`. Додати:

```ts
  /** Free-form card marks (0049). Lowercase slugs; empty array, never null. */
  labels: string[];
```

Там само знайти тип тіла створення задачі (той, що містить `boardColumn?: string`, ≈рядок 2250) і додати `labels?: string[]`.

### 2. Бейдж на картці

`tools/swarmery/web/src/workspace/TaskCard.tsx` уже має набір бейджів: `VerdictBadge` (≈рядок 26), `OriginBadge` (≈рядок 43) і рядок їх рендеру (≈рядок 158, поряд з `task.origin !== 'manual' && …`).

Додати `LabelBadge` у тому ж візуальному ключі, що `OriginBadge`, і рендерити всі `task.labels` у тому ж рядку, після origin/verdict. Вимоги:

- бейдж — маленький чип із текстом лейбла, без окремої іконки;
- лейбл `jira-ticket` отримує стабільний акцентний колір (детермінований, наприклад за хешем рядка), щоб jira-картки читались з одного погляду;
- порожній масив нічого не рендерить — картки без лейблів виглядають рівно як раніше;
- при >3 лейблах показувати перші 3 і `+N` з тултипом на повний перелік (щоб картка не розповзалась).

### 3. Фільтр на сторінці борду

`tools/swarmery/web/src/pages/Board.tsx` (271 рядок) має заголовок з перемикачем `board | graph` (`BoardView`, ≈рядок 30) і мемо `byColumn` (≈рядок 55), що розкладає `board.tasks` по колонках.

Додати у шапку борду фільтр за лейблом:

- стан `const [labelFilter, setLabelFilter] = useState<string | null>(null)`;
- список доступних лейблів виводиться з `board.tasks` (унікальні, відсортовані) — окремого запиту не треба;
- `byColumn` враховує `labelFilter` (фільтрація до розкладання по колонках), щоб `Archived`-гілка й сортування `done` лишились незмінними;
- фільтр відображається в URL через наявний `useSearchParams` (`?label=jira-ticket`), щоб посилання на «усі jira-картки» можна було зберегти;
- скидання фільтра — окрема кнопка/хрестик; активний фільтр візуально помітний.

Серверний фільтр `?label=` з Фази 1 у цій ітерації **не** використовується сторінкою борду (борд і так тримає весь набір карток проєкту) — він потрібен агенту й зовнішнім споживачам API.

### 4. Модалка створення задачі

`tools/swarmery/web/src/workspace/NewTaskModal.tsx` дозволяє задати prompt, agent, model, priority, playbook, file scope, dependencies і колонку приземлення. Додати просте поле лейблів (введення через кому або чипи), що йде в тіло `POST`. Це необов'язково для jira-сценарію (агент б'є в API напряму), але без нього людина не зможе відтворити те, що робить агент, — і фільтр лишиться напівпорожнім.

### 5. Демо-режим

Board має демо-режим від фікстур (`VITE_MOCK`). Оновити фікстури так, щоб хоча б одна картка мала `labels: ['jira-ticket']` — інакше бейдж і фільтр не видно без живого демона.

## Agent prompt (copy-paste)

```
Репозиторій: /Volumes/Work/swarmery
Гілка: feat/board-task-labels (продовження Фази 1 — колонка labels, API і DTO вже
є; якщо їх немає, зупинись і повідом: фаза не готова до старту).
Працюй в ізольованому git worktree: у цьому чекауті паралельно працюють інші сесії.

Прочитай спершу:
- tools/swarmery/web/src/api/types.ts (інтерфейс BoardTask ≈1296 і тип тіла
  створення задачі з boardColumn?: string ≈2250)
- tools/swarmery/web/src/workspace/TaskCard.tsx (VerdictBadge ≈26, OriginBadge ≈43,
  рядок рендеру бейджів ≈158)
- tools/swarmery/web/src/pages/Board.tsx (BoardView ≈30, byColumn ≈55, useSearchParams)
- tools/swarmery/web/src/workspace/NewTaskModal.tsx
- tools/swarmery/internal/api/tasks_board.go (щоб типи точно збігалися з DTO)

Завдання:
1. types.ts: додай labels: string[] у BoardTask (коментар: 0049, lowercase slugs,
   порожній масив, ніколи null) і labels?: string[] у тіло створення задачі.
2. TaskCard.tsx: додай LabelBadge у стилі наявного OriginBadge і рендер усіх
   task.labels у тому ж рядку бейджів. Колір бейджа — детермінований за текстом
   лейбла (стабільний між рендерами). Порожній масив не рендерить нічого.
   При >3 лейблах показуй 3 + "+N" з тултипом на повний список.
3. Board.tsx: додай фільтр за лейблом у шапку борду — стан + список унікальних
   лейблів з board.tasks + застосування ДО розкладання по колонках (byColumn) +
   синхронізація з URL через useSearchParams (?label=). Скидання фільтра має бути
   очевидним. Колонка Archived і сортування done не змінюють поведінки.
4. NewTaskModal.tsx: додай поле лейблів (чипи або введення через кому), яке
   потрапляє в тіло POST /api/board/tasks.
5. Онови демо-фікстури борду так, щоб принаймні одна картка мала
   labels: ['jira-ticket'] — інакше бейдж і фільтр не перевірити в VITE_MOCK.

Перевірка:
  cd /Volumes/Work/swarmery/tools/swarmery/web
  npm run build      # включає tsc --noEmit — має бути зелено
  cd /Volumes/Work/swarmery/tools/swarmery && make build
  Далі візуально: запусти make dev, відкрий борд проєкту, переконайся що
  (а) картка з лейблом показує бейдж, (б) фільтр звужує всі колонки,
  (в) ?label=jira-ticket в URL відновлює стан фільтра після перезавантаження,
  (г) картки без лейблів виглядають як раніше.

Обмеження:
- Go-код у цій фазі не змінюється.
- Стейдж лише явні шляхи. Ніякого git add -A.

Звіт: перелік змінених файлів, вивід npm run build, скріншот або текстовий опис
борду з активним фільтром, і як саме обраний колір бейджа лишається стабільним.
```

## Acceptance criteria

- [x] `npm run build` у `tools/swarmery/web` зелений (включно з `tsc --noEmit`).
- [x] Картка з `labels: ["jira-ticket"]` показує бейдж; картка з порожнім масивом виглядає точно як до змін.
- [x] Понад 3 лейбли рендеряться як 3 + `+N` з тултипом, картка не розповзається.
- [x] Фільтр за лейблом у шапці борду звужує всі колонки одночасно і скидається однією дією.
- [x] Стан фільтра відображено в URL (`?label=…`) і відновлюється після перезавантаження сторінки.
- [x] `NewTaskModal` дозволяє задати лейбли при створенні картки вручну.
- [x] Демо-режим (`VITE_MOCK`) показує щонайменше одну картку з лейблом.
- [x] `make build` у `tools/swarmery` проходить (SPA вбудовується в бінарник).

## Completion Report

Commits: `fa05f05` feat(swarmery): surface board card labels in the dashboard;
`f13de6d` fix(swarmery): keep an orphaned label filter visible on the board
(review follow-up). Branch `swarm/plan-96`.

What shipped: `labels: string[]` on `BoardTask` and `labels?: string[]` on
`CreateBoardTaskInput`; `LabelBadge`/`LabelBadges` in TaskCard's existing badge row,
coloured by a pure hash of the label text (stable across renders, order-independent),
capped at 3 chips + a `+N` chip whose tooltip lists every label, rendering nothing for
an empty array; a label filter in the Board header built from the cards already loaded
and applied before `byColumn` splits them, round-tripped through `?label=` via
`useSearchParams`, resettable in one action, leaving the Archived branch and `done`
ordering untouched; a `labels` chip editor in NewTaskModal reusing the existing
`ChipEditor`; and mock fixtures carrying a `jira-ticket` card plus a 4-label card that
exercises the overflow chip. The pure parts (colour derivation, overflow slicing,
unique-label collection, filter predicate, filter-option assembly) live in
`boardModel.ts` with 13 unit tests.

Files: `web/src/api.ts`, `web/src/api/types.ts`, `web/src/mock/data.ts`,
`web/src/pages/Board.tsx`, `web/src/workspace/{TaskCard,NewTaskModal,boardModel}.tsx|ts`,
`web/src/workspace/boardModel.test.ts` (new).

Verification (re-run by the controller in the reconciled tree): `npm run build`
(`tsc --noEmit` + vite) green; `make build` green (SPA embedded, Go binary produced);
`npx vitest run src/workspace/boardModel.test.ts` → 13/13 pass.
Reviewer verdict: **SPEC APPROVED**; quality NEEDS CHANGES on one Important finding,
fixed in `f13de6d` and re-verified.

Deviations: `labels?: string[]` was added to `CreateBoardTaskInput` in `api.ts` rather
than at the `types.ts:~2250` the plan named — that line is `RoutineStep`, an unrelated
routines type, while `CreateBoardTaskInput` is what `createBoardTask` actually sends.
Reviewer confirmed the substitution is correct. The labels widget reuses the existing
`ChipEditor` instead of a bespoke comma input, matching `fileScope`/`dependencies`.

Review follow-up (`f13de6d`): a `?label=` value no longer carried by any card had no
matching `<option>`, so the dropdown read "any" while the filter still emptied every
column. Options are now built with live counts and always include the active filter,
showing an orphaned one as `<label> (no cards)`.

DEFERRED: the visual leg (`make dev`, opening the board, confirming badge/filter/URL
restore by eye). This is a headless run with no human and no live environment; every
visual criterion was instead verified by reading the code path and by unit tests over
the pure logic. Also DEFERRED: the plan's branch/push/PR leg — this run commits to
`swarm/plan-96` only.

Follow-up noted, not in scope here: `PatchBoardTaskInput` has no `labels` field, so from
the UI labels are currently write-once at creation even though the Go PATCH handler
already accepts them.
