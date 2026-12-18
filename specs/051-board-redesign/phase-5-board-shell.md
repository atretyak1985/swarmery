# Phase 5 — Board shell: фільтри needsMe / running / stale, порожні стани

**Depends on:** 1, 2
**Covers:** DoD 9

## Goal

Борд відповідає на три реальні питання людини: «що чекає мене», «що біжить», «що протухло». Зараз єдиний фільтр — label (`Board.tsx:102`).

## Files to modify

- `web/src/workspace/boardModel.ts` — `BOARD_FILTERS = ['needsMe','running','stale']`, предикати на основі `attentionSignal` (фаза 1) і `isStale`; `filterTasks(tasks, f, now)`.
- `web/src/pages/Board.tsx` — чіпи фільтрів поряд із label-фільтром, стан в URL `?f=`, спільно з існуючим `?label=`; view (board/graph) також в URL `?view=graph` замість локального стану (`Board.tsx:91`).
- Порожні стани лейнів — одне речення про те, що сюди потрапляє (Inbox: «сюди падають задачі з сесій і рутин; Run / Plan / Dismiss»; Working: «диспетчер бере звідси за пріоритетом»; Review: «тут з'являються задачі з verdict — Land / Re-run / Discard»).
- Amnesty-банер (`boardModel.ts:205`) рахує кандидатів через `isStale`, а не через власну константу (видалено у фазі 1).

## Copy-paste agent prompt

```
Context: Board.tsx рендерить три лейни (Inbox / Working / Review) і history-стрічку; єдиний фільтр — label у URL (?label=). Картки (фаза 1) вже мають attentionSignal і isStale у boardModel.ts; модалка (фаза 2) переписана. Перемикач board/graph — локальний state.

Objective: (1) Три чіпи-фільтри над бордом: needsMe (attentionSignal != null), running (board_column in_progress), stale (isStale); стан в URL ?f=, сумісно з ?label=. (2) view=graph в URL. (3) Порожній стан кожного лейну — одне речення. (4) Amnesty-банер рахує кандидатів через isStale.

Boundaries: Не міняти API. Не додавати лейнів чи колонок. Drag-and-drop незмінний. Тільки core Tailwind-класи.

Validation: тести boardModel на кожен фільтр і на комбінацію з label; npm run build зелений; візуально — фільтр needsMe показує лише картки з сигналом уваги; перезавантаження сторінки з ?f=stale&view=graph відновлює стан.
```

## Предикат `needsMe`

План обіцяв фільтр «чекають мене», не визначивши його. Визначення:

```
needsMe(task) =
     task.lane === 'review'                       // чекає рішення людини за визначенням лейна
  || task.verdict === 'FAIL'                      // верифікація впала — далі без людини не піде
  || task.dispatchError != null                   // диспетч не стартував
  || task.pendingApprovalCount > 0                // агент стоїть на permission-запиті
```

Перші три диз'юнкти беруться з полів, які DTO вже має. Четвертий потребує
одного нового поля — і він **реалізовний**, попри те що `permission_requests`
не має `task_id`: звʼязок іде через сесію.

```sql
-- pendingApprovalCount у boardTaskDTO
SELECT COUNT(*) FROM permission_requests pr
 WHERE pr.session_id = t.session_id
   AND pr.status = 'pending'
```

`tasks.session_id` — це саме сесія запуску (її пре-генерує диспетчер і
звіряє в `task_sessions(link_source='explicit')`, `0025_dispatch_state.sql`),
на відміну від `origin_session_id`, який є провенансом захоплення і для цього
НЕ годиться. Стейджеві сесії живуть у `task_sessions`; якщо картка може мати
кілька активних сесій, рахувати треба через `task_sessions`, а не лише
`tasks.session_id` — визначити на етапі реалізації і покрити тестом.

Якщо на реалізації виявиться, що поле дороге (запит на кожну картку борда),
допустимий компроміс — обмежити `needsMe` першими трьома диз'юнктами і
винести approvals окремим пунктом у «Що лишилось». Але мовчки звузити фільтр
до `review` не можна: тоді чіп бреше про свою назву.

## Acceptance criteria (Steps)

- [x] Три чіпи-фільтри; стан у URL `?f=`, сумісний з `?label=` (тест роутингу).
- [x] **`needsMe` реалізує саме предикат нижче** (тест на кожен диз'юнкт окремо + на картку, що не підпадає під жоден).
- [x] `?view=graph` відновлюється після перезавантаження.
- [x] Порожні лейни мають підпис одним реченням, не порожню рамку.
- [x] Amnesty-банер і фільтр `stale` користуються одним предикатом `isStale`.
- [x] Тести фільтрів зелені; `npm run build` зелений.

## Completion Report

**Status:** done — 6/6 criteria ticked. Branch `feat/board-phase-5-board-shell` (from `origin/feat/board-phase-2-task-modal`; `origin/main` merged twice, as phase 3 and then phase 2 landed), 3 local commits, not pushed:

- `f0dc0ee feat(swarmery): board DTO carries the card's unanswered approval count`
- `6ba8a34 feat(swarmery): board filters for needs-me, running and stale, with view and filter state in the URL`
- `8921c20 test(swarmery): cover each board filter, the label combination and the URL state`

### The `needsMe` / `pendingApprovalCount` decision

All four disjuncts shipped — **not** the documented three-disjunct compromise. The fourth was neither expensive nor ambiguous once the right join was found.

`permission_requests` has no `task_id`, so the link runs through the session. The doc's sketch (`pr.session_id = t.session_id`) is wrong twice, and both failures are covered by tests:

1. `tasks.session_id` is stamped `COALESCE(session_id, ?)` (`runcore/link.go:93`) — first stage wins forever, so an approval raised in stage 3 of a playbook is invisible. It is also redundant: it is only ever written *after* an explicit `task_sessions` upsert, so the explicit-link set is a strict superset of it.
2. Neither column covers a **live** run. `dispatch.linkSession` runs after the stage process *exits*, and an agent blocked on a permission prompt has not exited — during the block the only link is the uuid the dispatcher parks before spawning. Counting through links alone would have made the field ~always 0.

Shipped shape — one query for the whole board (`api/tasks_board.go` `pendingApprovalPairs`), joined in Go exactly like `annotateStaleness`:

```sql
SELECT ts.task_id, pr.id FROM permission_requests pr
  JOIN task_sessions ts ON ts.session_id = pr.session_id AND ts.link_source = 'explicit'
 WHERE pr.status = 'pending'
UNION                                    -- dedupe: stage 1 satisfies both arms
SELECT t.id, pr.id FROM permission_requests pr
  JOIN sessions s ON s.id = pr.session_id
  JOIN tasks t ON t.dispatch_session_uuid = s.session_uuid
 WHERE pr.status = 'pending'
```

`link_source='explicit'` only — 96.3% of live links are heuristic cwd/time guesses (`staleness.go:41`) and would charge a stranger's approval to this card. The outer filter is `status='pending'` against `idx_pr_pending`, so the scan is over the handful of unanswered requests, never over the cards. `boardTaskByID` runs the same predicate for one row, because the POST/PATCH response and the `task_updated` WS payload replace the client's row wholesale.

### What shipped

- **`internal/api/tasks_board.go`** — `pendingApprovalCount` on `boardTaskDTO` (int, never null), `pendingApprovalPairs`, `annotatePendingApprovals` (list) and `pendingApprovalCount` (single row), both best-effort. `boardTaskKeys` +1.
- **`web/src/workspace/boardModel.ts`** — `BoardFilter` / `BOARD_FILTERS` / labels / tips, `needsMe`, `matchesBoardFilter`, `filterTasks`, `parseBoardFilter`, `parseBoardView`, `BoardView` (moved out of Board.tsx), `LANE_EMPTY` + `laneEmptyNote`. Two shared predicates extracted so the chip and the card cannot disagree: `hasFailedVerdict`, `dispatchErrorText` (`attentionSignal` now calls both). `isExpired` added next to `isStale`.
- **`web/src/pages/Board.tsx`** — one `setParam` for `?f=` / `?view=` / `?label=` (empty ⇒ delete the key), chips between the view toggle and the label select with live counts, per-lane `LaneEmpty` sentences, the graph fed the filtered list, `amnestyNow` → one shared frozen `nowMs`.
- **`web/src/api/types.ts`**, **`mock/data.ts`** — the new field; mock card `T-j1k2l3` gets `pendingApprovalCount: 2` so the demo board carries a card matching `needsMe` through the fourth disjunct *only*.
- **`web/src/workspace/TaskGraph.tsx`** — `tasks: BoardTask[]` → `readonly BoardTask[]` (type only).

### Verification (as run)

```
tools/swarmery:      go vet ./...                                   → exit 0
                     go test ./internal/api/... ./internal/store/... → ok api 90.4s, ok store 4.9s
tools/swarmery/web:  npx tsc --noEmit                               → exit 0
                     npm run lint            → Checked 202 files. No fixes applied.
                     npx vitest run          → 18 files, 304 tests passed (was 16 / 258)
                     npm run build           → ✓ built in 346ms
```

Tests added: `internal/api/tasks_board_approvals_test.go` (3 tests, 11 cases — each join arm, the stage-2 case that rules out `tasks.session_id`, heuristic links ignored, resolved requests ignored, `origin_session_id` ignored, UNION dedupe, list ≡ single-row read); `boardModel.test.ts` +30 (69 → 99: each `needsMe` disjunct peeled off a card satisfying all four, plus the card matching none; `filterTasks` per filter; label composition in both orders; parse tolerance; `isExpired ⊂ isStale`); `pages/Board.test.tsx` new (13 cases — mount on `?f=stale&view=graph`, chip toggles, `?f=`+`?label=` mutual preservation, lane sentences, chip counts).

**Measured in real Chrome** (`playwright-core`, `channel: 'chrome'`, headless, 1440×900, against `VITE_MOCK=1 vite`) — the reload claim a jsdom test can only argue by analogy:

| step | URL after | view | chips | lanes |
|---|---|---|---|---|
| navigate `?f=stale&view=graph` | `?f=stale&view=graph` | ⋈ Graph | `stale [ON]` | — |
| **browser reload** | `?f=stale&view=graph` | **⋈ Graph** | **`stale [ON]`** | — |
| `?f=needsMe&label=jira-ticket`, reload | both preserved | ▤ Board | `needs me 1 [ON]` | Inbox 0 / Working 1 / Review 0, both empties captioned |
| click `needs me` on a plain board | `?scope=swarmery&f=needsMe` | ▤ Board | counts 4 / 2 / 1 | Inbox “Nothing in Inbox matches “needs me”.” |
| `?f=stale` | `?f=stale` | ▤ Board | `stale [ON]` | Inbox 1 card; Working and Review captioned |

The `needs me 1` under `label=jira-ticket` is mock card `T-j1k2l3` — running, no error, no verdict, matched **only** by `pendingApprovalCount`. The measurement script was a one-off in `web/` and was deleted after the run.

### Deviations / notes

- **Criterion 5, read precisely.** The banner counts `isExpired`, not `isStale`. Both derive from the one private `staleAfterMs`, and `isExpired ⇒ isStale` by construction — so there is one predicate and no second constant, which is what the criterion contrasts against (“не через власну константу”, deleted in phase 1). They must not share the *set*: the server's write predicate is `idleSince < now − TTL`, i.e. exactly `staleAfter < now`, so counting the 3-day warn window in the banner would put a number in the pitch that the server then declines to act on — the drift phase 1 removed. Ticked on that reading; say so if you want it literal.
- **A dependency-blocked card matches `needsMe`**, through the third disjunct — the dispatcher writes dep-blocks into `dispatch_error` (`DEP_BLOCK_PREFIX`). Arguably it waits on another *card*, not a person. Kept literal because the plan defines that disjunct as any dispatch error and narrowing it silently is what the doc forbids; pinned by a test that names the behaviour. Worth a follow-up decision.
- **`?f=` is one-of-three, not a facet set.** The three readings are not orthogonal and intersecting them would mostly yield empty lanes; `?label=` *is* orthogonal and composes with all three.
- **Two files outside the doc's list**, both forced: `api/types.ts` + `mock/data.ts` (the new DTO field — without them `tsc` fails and the demo board cannot show the fourth disjunct), and a one-token `readonly` widening in `TaskGraph.tsx` so the filtered list reaches the graph without copying the array on every render. `TaskCard.tsx`, `TaskModal.tsx`, `task/*`, `NewTaskModal.tsx`, `AgentPicker` untouched; five sibling test files gained only the new fixture field.
- **Chip counts are scoped** to the live lanes (`laneOf(...) !== null`) and to the label filter already applied, so a chip never promises cards a click cannot reveal.
- **The count converges on the 60s reconcile, not instantly:** an approval landing or being answered emits no `task_updated` frame. Documented on the field in `types.ts`. Good enough for a filter, not a live counter.
- `package.json` / `package-lock.json` unmodified — the runner was fetched with `npm i --no-save vitest jsdom @testing-library/react @testing-library/dom`, as in phases 1–3. `web/tsconfig.json` still excludes `*.test.ts(x)`, so `npm run build` does not type-check the suites.
- `[VERIFY]` — the approval count was measured against fixtures and a mock board, never against a daemon with a real agent parked on a live permission prompt; that end-to-end path is untested here.


**Merged 2026-09-06 as PR #302.**
