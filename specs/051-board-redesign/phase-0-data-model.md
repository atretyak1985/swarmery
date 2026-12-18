# Phase 0 — Provenance, staleAfter, один конструктор (backend)

**Depends on:** —
**Covers:** DoD 1, 2, 3

## Goal

Дати фронту дані, яких йому бракує, щоб відповісти «що за задача / звідки / чи протухла», і закрити клас багів «картка без title/prompt». Без змін у `web/`.

## Files to create / modify

- `internal/store/migrations/00NN_task_provenance.sql` — наступний вільний номер після `0063` (перевірити `ls internal/store/migrations | tail -1`). Колонки: `origin_turn_uuid TEXT`, `origin_quote TEXT`, `origin_files TEXT` (JSON array), `dispatched_prompt TEXT`. Backfill `origin_quote` для `origin IN ('session','llm')` з `prompt` за маркером `That session opened with:`.
- `internal/store/board_tasks.go` (новий) — `type BoardTaskInput struct{ProjectID, Title, Prompt, Priority, Column, Origin, OriginSessionID, OriginTurnUUID, OriginQuote, OriginFiles, Source, CaptureKey, Labels…}` і `InsertBoardTask(tx, in) (int64, error)`: відмова на порожніх title/prompt, `ValidOrigin`, невідомій колонці.
- `internal/taskcap/taskcap.go` — `ValidOrigin` включає `verify-fix`; `Input` отримує `OriginTurnUUID`, `OriginQuote`, `OriginFiles`; `Create` викликає `store.InsertBoardTask`.
- `internal/ingest/capture.go` — цитата і файли ходу передаються в `Input`, а не дописуються прозою в `prompt`.
- Переведення call sites на конструктор: `internal/api/tasks_board.go:627`, `internal/api/routines_taskcreator.go:48`, `internal/verify/service.go:772`, `internal/taskcap/taskcap.go:132`. Виняток: `internal/wsingest/wsingest.go:806` (`source='workspace'`, проекція плану, не board-картка) — записаний у тест-сканері з причиною.
- `internal/store/insert_sites_test.go` (новий) — сканує `internal/**/*.go` (без `_test.go`) на `INSERT INTO tasks`; дозволений список = `store/board_tasks.go` + `wsingest/wsingest.go`; падає на новому місці **і** на застарілому записі в списку.
- `internal/taskcap/sweep.go` — `StaleAfter(t BoardTaskRow, ttl time.Duration) *time.Time`: той самий предикат, що в `SweepStaleInbox` (`source='queue' AND board_column='triage' AND origin IN ('session','llm') AND worktree_path IS NULL`), інакше `nil`.
- `internal/api/tasks_board.go` `boardTaskDTO` — додати `source {sessionId, turnUuid, quote, files}` (nullable), `staleAfter` (RFC3339 або null), `dispatchedPrompt`. TTL береться з того ж місця, що й у `main.go:1749` (`SWARMERY_INBOX_TTL`), передається в handler через конфіг.
- `docs/jsonl-format.md` / API-опис — нові поля DTO.

## Copy-paste agent prompt

```
Context: Go control plane у tools/swarmery (modernc sqlite, без CGO; міграції append-only, остання 0063, номер 0030 пропущений — не використовувати). Board-картки лежать у таблиці tasks. Захоплені з сесій картки (internal/taskcap, internal/ingest/capture.go) зберігають лише origin і origin_session_id, а цитата ходу дописується прозою у prompt після маркера "That session opened with:". Sweeper (internal/taskcap/sweep.go) архівує такі картки через SWARMERY_INBOX_TTL (14 д), але DTO (internal/api/tasks_board.go boardTaskDTO) не віддає дату. INSERT INTO tasks робиться у 5 місцях; routines_taskcreator.go не валідує title/prompt; verify/service.go пише origin 'verify-fix', якого немає в taskcap.ValidOrigin.

Objective: (1) Міграція: origin_turn_uuid, origin_quote, origin_files (JSON), dispatched_prompt; backfill origin_quote з prompt лише для origin IN ('session','llm') за точним маркером. (2) Один конструктор store.InsertBoardTask з валідацією; перевести 4 call sites; wsingest — записаний виняток. (3) Тест-сканер над "INSERT INTO tasks" з allowlist, що падає і на новому місці, і на застарілому записі. (4) ValidOrigin += verify-fix. (5) capture.go передає цитату (≤400 символів) і файли ходу окремими полями, prompt більше не носить цитату. (6) taskcap.StaleAfter з тим самим предикатом, що SweepStaleInbox; DTO віддає source, staleAfter, dispatchedPrompt.

Boundaries: Не чіпати web/. Не міняти порядок диспетчу і wire-значення board_column/status. Не видаляти колонки. Працювати в окремому worktree; git add лише явних шляхів під tools/swarmery/.

Validation: go vet ./... і go test ./internal/store/... ./internal/taskcap/... ./internal/api/... ./internal/ingest/... ./internal/verify/... зелені; coverage на gated наборі ≥ 70%; тест backfill на фікстурі з ручним prompt (не змінюється) і сесійним (цитата витягнута, prompt без маркера); curl /api/board/tasks?projectId=… показує source/staleAfter для захопленої картки і null для ручної.
```

## Acceptance criteria (Steps)

- [x] Міграція додає 4 колонки; backfill покритий тестом на двох фікстурах (ручна / сесійна).
- [x] `grep -rn "INSERT INTO tasks" internal/ --include=*.go | grep -v _test` дає рівно два місця: `store/board_tasks.go` і `wsingest/wsingest.go`.
- [x] Тест-сканер падає на штучно доданому інсерті і на зайвому записі в allowlist (обидва кейси — у тесті).
- [x] `routines_taskcreator` з порожнім title або prompt повертає помилку (тест).
- [x] `taskcap.ValidOrigin("verify-fix") == true`; тест на кожен origin.
- [x] Захоплена через ingest картка має непорожні `source.turnUuid`, `source.quote`; `prompt` без маркера `That session opened with:`.
- [x] **Backfill переносить, а не копіює**: на фікстурі зі *старим* `prompt`, що містить `That session opened with: …`, після міграції `origin_quote` = цитата, а `prompt` цитати вже НЕ містить (тест на самій міграції).
- [x] **Немає подвоєння при диспетчі**: для тієї ж backfill-нутої картки зібраний `dispatchedPrompt` містить цитату рівно один раз (`strings.Count(dispatched, quote) == 1`). Це той самий тест-контур, що й вище, але з боку `dispatch` — без нього перенесення можна зламати, не поламавши жодного тесту.
- [x] `staleAfter` = `created_at + TTL` для картки, що підпадає під предикат sweeper, і `null` інакше (тест на 4 комбінації).
- [x] `go vet ./...` + цільові тести зелені, coverage ≥ 70%.

## Completion Report

**Status:** done — all 10 criteria ticked; **merged to `main` 2026-09-04 via PR #292** (one commit on `swarm/phase-14101` in `tools/swarmery/`): `a165dc1 feat(swarmery): card provenance columns, one board-task constructor, staleAfter in the board DTO`.

### What shipped

- **Migration `internal/store/migrations/0066_task_provenance.sql`** — adds `origin_turn_uuid`, `origin_quote`, `origin_files` (JSON array), `dispatched_prompt`. Backfill is a **move**: for `origin IN ('session','llm')` rows whose `prompt` carries the exact marker `\n\nThat session opened with:\n`, the text after it becomes `origin_quote` and the marker + quote are cut out of `prompt` (trailing newlines trimmed). Manual rows are untouched even if they contain the phrase. Numbered 0066 because 0064/0065 already existed (the doc's "after 0063" was stale).
- **One constructor `internal/store/board_tasks.go`** — `store.InsertBoardTask(db, BoardTaskInput) (id int64, inserted bool, err error)`: rejects blank title/prompt, unknown column, unknown origin; defaults priority/column/origin/external id/clock; writes source='queue', status='queued', `column_moved_at` only off-triage; capture-key upsert (`ON CONFLICT … DO NOTHING`) with replay → `inserted=false` + existing id. `store.ValidColumn`, `store.ValidOrigin` (now includes `verify-fix`), `store.NewExternalID`, `store.BoardTSFormat`, `store.NormalPriority` are the single sources; `taskcap` and `api` delegate to them.
- **Call sites moved** — `api/tasks_board.go` (POST), `api/routines_taskcreator.go`, `verify/service.go` (`createFixTask`, origin `verify-fix`, file scope decoded from the root's JSON), `taskcap.InsertCapturedTask` (validates capture-only origins `session|llm`, then calls the constructor). `wsingest/wsingest.go:806` stays raw (`source='workspace'` upsert, disk-owned projection) and is named in the scanner allowlist with the reason.
- **Scanner `internal/store/insert_sites_test.go`** — walks `internal/**/*.go` (non-test) for `(?i)INSERT\s+INTO\s+tasks\b`; allowlist = `store/board_tasks.go` + `wsingest/wsingest.go`; `TestTaskInsertSitesAuditCatchesBothDrifts` proves a synthetic new site AND a synthetic stale entry each fail.
- **Capture (`internal/ingest/capture.go`)** — `captureTodos` now receives the assistant record uuid; cards get `OriginTurnUUID`, `OriginQuote` (opening prompt clipped to `taskcap.QuoteLimit = 400` runes), `OriginFiles` (distinct `file_changes` paths of the session so far, ≤20). `captureFooter` is now only `Captured from session <uuid>`; the prompt never carries the quote. Session cards (hook B) get turn = the opening user record, quote = clipped opener, files = session files.
- **`taskcap.StaleAfter(BoardTaskRow, ttl) *time.Time`** — same four conjuncts as `StaleInboxWhere`, same clock as `InboxIdleSince` (`column_moved_at` else `created_at`), nil when ttl ≤ 0 / ineligible / unparseable stamp. For an untouched captured card this is `created_at + TTL`.
- **Board DTO (`internal/api/tasks_board.go`)** — new `source {sessionId, turnUuid, quote, files}` (null for manual and verify-fix cards; `files` never null inside), `staleAfter` (RFC3339 or null), `dispatchedPrompt`. TTL flows from `envInboxTTL()` in `main.go` via `api.AttachInboxTTL()` → `Handler.InboxTTL` (NewServer's signature was left alone: ~80 test callers). `origin` may now read `verify-fix`.
- **Dispatch (`internal/dispatch/service.go`)** — `candidates()` reads `origin_quote`/`origin_files`; `candidate.body()` = prompt + `provenanceBlock(quote, files)` and feeds both the `{task_prompt}` var and the no-registry implicit stage; the first-stage prompt is recorded to `tasks.dispatched_prompt` (`recordDispatchedPrompt`, best-effort). Block wording deliberately differs from the old marker.
- **Docs** — `docs/ws-protocol.md` gains a "BoardTask provenance fields" section (`jsonl-format.md` documents transcripts, not the DTO, so the API description went next to the `task_updated` payload docs).
- `store.MigrateUpTo(db, maxVersion)` exported (test seam) so the dispatch test can build a pre-0066 database, seed an old-style card, migrate, and dispatch it.

### Tests added / changed

`store`: `migrate_0066_test.go` (fresh + populated: captured fixture moved, manual fixture byte-identical, marker-less session card untouched, re-run idempotent), `board_tasks_test.go` (defaults, explicit fields, replay, validation, origin/column sets), `insert_sites_test.go`. `taskcap`: per-origin `TestValidOrigin`, `TestInsertCapturedTaskStoresProvenance`, capture rejects `manual`/`verify-fix`, `stale_after_test.go` (eligible session/llm → created+TTL; manual / todo / worktree-owned / workspace / verify-fix / ttl=0 → nil; moved-card clock; RFC3339; bad stamp). `api`: `tasks_board_provenance_test.go` (`RoutinesTaskCreator` rejects blank title/prompt, no row left; DTO source/staleAfter/dispatchedPrompt for captured vs manual, null with sweep off), `boardTaskKeys` +3. `ingest`: todo cards assert `origin_turn_uuid` = TodoWrite record uuid, `origin_quote` = opener, prompt has no marker/excerpt; session card asserts turn/quote columns. `dispatch`: `provenance_test.go` — pre-0066 card with the marker → migrate → Schedule → runner prompt has the quote **exactly once** (`strings.Count == 1`), no old marker, `dispatched_prompt` recorded verbatim; manual card gets no block.

### Verification

```
go vet ./...                                  → clean
go test ./internal/store/ ./internal/taskcap/ ./internal/ingest/ ./internal/dispatch/
        ./internal/verify/ ./internal/api/ ./internal/extract/ ./internal/wsingest/   → all ok
go test -coverprofile … ./... ; gated (excl. cmd/swarmery, web, internal/docsfs)
        total: 81.7%  (floor 70%)
grep -rn "INSERT INTO tasks" internal/ --include=*.go | grep -v _test
        internal/wsingest/wsingest.go:806
        internal/store/board_tasks.go:209
```
Full-suite run had one failure outside this phase, `internal/usage TestReadKeychainCreds` (macOS keychain, 5 s bound); it passes when run alone (`ok 1.409s`) — a parallel-run timing flake, not touched by this change.

### Deviations / notes

- Constructor signature is `(int64, bool, error)`, not the doc's `(int64, error)`: capture replay needs the `inserted` flag (callers publish `task_updated` only on a real insert).
- The closed origin/column sets and external-id minting live in `store` (taskcap delegates) — taskcap now imports store, store cannot import taskcap. `taskcap.InsertCapturedTask` still accepts only `session|llm` even though `ValidOrigin("verify-fix")` is true.
- Backfilled `origin_quote` keeps the full old excerpt (up to 2000 chars) — truncating to 400 in SQL would lose data; the 400 cap applies to new captures. Documented in `ws-protocol.md`.
- The doc's `curl /api/board/tasks` check was done through the httptest server in `TestBoardTaskExposesProvenanceAndExpiry` (no daemon in this sandbox) — same endpoint, same assertions (source/staleAfter set for the captured card, null for the manual one).
- `dispatched_prompt` records the **first** stage's prompt only (the stage that carries the task body).
- `web/` untouched; `boardTaskKeys` (the WS shape pin) lists the three new keys with a note that `types.ts` catches up in the web phase.
- Local only, not committed: `tools/swarmery/web/dist/.gitkeep` had to be created so `go:embed all:dist` compiles in a fresh worktree (embed.go's comment expects a committed .gitkeep that HEAD does not have). Worth committing separately.
- Pre-existing, untouched: `internal/ingest/phantom_session_test.go` is not gofmt-clean on `main`.

**Merge note (2026-09-04):** the `web/dist/.gitkeep` gap called out under Deviations was fixed separately in PR #296; fresh clones now pass `go vet ./...` without `make build`.
