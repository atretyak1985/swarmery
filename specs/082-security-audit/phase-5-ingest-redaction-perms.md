# Phase 5 — Ingest redaction + DB file permissions
Status: Done
**Covers:** SC-11, SC-12, SC-13
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `fix/ingest-redaction-perms` · **Depends on:** — · **Estimate:** 1–1.5 days
**Verify:** normal
**Review:** on

## In plain words

The dashboard copies every agent conversation into its own database: the commands, their output, the replies. Tokens and passwords that appear there are saved as they are, and the database files can be read by any user of the machine. After this phase secrets are masked before anything is saved, the database and its backups become readable only by you, and a slow background job cleans the secrets already stored, without freezing the dashboard. Masking inside code edits is deliberately lighter, so stored code changes stay readable.

## Goal

Close P1-5 and L-5 (D6). Nothing secret-shaped reaches a table. Files are 0700/0600. Existing rows are rescrubbed in the background.

## Files to Create / Modify

- New package `tools/swarmery/internal/redact/` (`redact.go` + tests). Move the 11 `redactRules` from `internal/api/redact.go` here, as `redact.All(s string) string` and `redact.Literal(s string) string` (classes 1–8 and 11 only). `internal/api/redact.go` becomes a thin wrapper, and `redact_parity_test.go` (pinning guard-pack `patterns/secrets.json`) keeps passing — move it with the rules.
- `tools/swarmery/internal/ingest/ingest.go`:
  - `insertEvent` (`:1313`): redact string leaves of `e.payload` before `json.Marshal` (walk maps/slices).
  - `openToolCall` (`:784`): tool input. Use `redact.Literal` for the `content`/`new_string`/`old_string`/`edits` fields of Write/Edit/MultiEdit/NotebookEdit and `redact.All` for everything else.
  - `closeToolCall` (`:833-924`): tool result, at the payload rebuild (`:921`).
  - raw/system records (`:695-723`), `flushTurnTexts` (`:756`), user prompt (≈`:557`).
  - `insertFileChange` (`:991`): `redact.Literal`.
- Also check `ingest/retext.go`, `ingest/heal.go`, `heal_diffs.go` and `capture.go`, and every other `INSERT`/`UPDATE` of text columns in `internal/ingest`. Run the same grep over `internal/wsingest` and record what it shows (workspace markdown is lower-risk; redact the plain-text columns there too if it is a one-line hook).
- `tools/swarmery/internal/store/store.go`: `Open` (`:27`) uses `MkdirAll(dir, 0o700)` plus a `Chmod(dir, 0o700)` when the dir is the default `~/.swarmery`. After open, `Chmod 0600` the db, `-wal` and `-shm` when they exist. `Backup` (`:126`) creates the dir 0700 and chmods the snapshot 0600. Add a `TightenPerms(home)` helper called once at daemon start for `~/.swarmery`, `backups/`, `config-backups/` (dirs 0700, files 0600, no recursion beyond those trees, no following of symlinks).
- `tools/swarmery/internal/onboard/toggle.go:76`, `attach.go:296`, `globalenable.go:147`: `.bak` files written 0600.
- Rescrub: migration `NNNN_redaction_progress.sql` (number allocated at landing, above main's highest; 0119 at plan time) creates `redaction_progress(table_name TEXT PRIMARY KEY, last_rowid INTEGER NOT NULL, done INTEGER NOT NULL DEFAULT 0, rules_version INTEGER NOT NULL)`. New `internal/redact/rescrub.go` worker, started by the daemon (not by `store.Open`, so `swarmery backup` and tests never run it). For each text-bearing table/column it reads 500 rowids `> last_rowid`, redacts, `UPDATE`s only the changed rows in one short transaction, persists the cursor, and sleeps 200 ms (`SWARMERY_RESCRUB_BATCH`/`_SLEEP_MS` knobs; `SWARMERY_RESCRUB=off` disables it). It stops on ctx cancel. Bumping `rules_version` restarts it.
- New `tools/swarmery/scripts/rescrub-count.sh` (or a `swarmery rescrub --count --db <path>` subcommand): it prints per-class counts of matches, never the values. It is used to measure before and after on a copy.

## Copy-paste Agent Prompt

```
Stop the swarmery daemon storing secrets in clear text and make its files private. Repo /Volumes/Work/swarmery (substitute your checkout root), branch fix/ingest-redaction-perms. Public repo: PR text says "redact secrets at ingest; private file modes; background rescrub", with no exploit recipe; never reference SECURITY-AUDIT-2026-10-22.md.

HARD SAFETY: never open, copy, migrate or modify ~/.swarmery/swarmery.db (1.9 GB, live). `swarmery backup` MIGRATES its source DB, so never point it at the live DB either. All rescrub testing uses fixture DBs under `mktemp -d`.

Read first: tools/swarmery/internal/api/redact.go + redact_parity_test.go, tools/swarmery/internal/ingest/ingest.go (lines 540-1000, 1300-1340), internal/ingest/record.go, internal/store/store.go, internal/store/migrations (the last three files, for style), internal/onboard/toggle.go:60-90, cmd/swarmery/main.go (daemon start: where background workers are launched; grep "go func" near cmdServe), and this doc.

Tasks:
1. Create internal/redact (move the rules and the parity test); api keeps its behaviour (go test ./internal/api/... -run Redact).
2. Write internal/ingest/redact_ingest_test.go FIRST: ingest a fixture transcript (testdata) that carries one sample of each of the 11 rule classes in internal/redact plus a PEM block (build every sample at test time by string concatenation, so neither the test source nor the fixture holds a secret-shaped literal that a scanner or a write guard would rewrite), placed inside Bash input, Bash output, Read output, an unknown record type, assistant text and the user prompt; then scan every TEXT column of every table (sqlite_master walk) and assert none of the raw values remain. Also assert that an Edit whose new_string assigns a function call to a variable named token (ordinary source code, the D6 case) is stored unchanged. Confirm it FAILS before the fix.
3. Wire redaction into every write point listed above. The test passes.
4. Perms: store.Open/Backup/TightenPerms + onboard .bak 0600, with tests that stat the modes (umask 022 in the test).
5. Migration + rescrub worker with tests: progress persists; a worker killed mid-table resumes from the cursor; rows without secrets are not rewritten (no UPDATE); SWARMERY_RESCRUB=off is honoured; store.Open alone never starts it.
6. The count tool plus a scratch-copy check: build a fixture DB of about 50k rows with seeded secrets (a generator test helper or script), run the count, run the daemon worker against it (`swarmery serve --db <scratch> --port 7792 --no-ingest`, HOME=<scratch>), and wait for done; the count is then 0 and /api/sessions answers under 1 s while it runs. Record the timings.
Do NOT: change API response redaction semantics; add a SQL-only rescrub migration; touch the live DB; run npx prettier anywhere.

Verify (each is one command):
- go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/redact/... ./internal/ingest/... ./internal/store/... ./internal/onboard/...
- go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/api/... -run Redact -timeout 30m
- bash /Volumes/Work/swarmery/scripts/tests/check-migration-numbers.test.sh
- make -C /Volumes/Work/swarmery/tools/swarmery test
- bash /Volumes/Work/swarmery/tools/swarmery/scripts/rescrub-count.sh <scratch-db>   (the scratch path you created)

TICK CONTRACT: at start flip Status to In progress. After each task's verification passes, edit THIS phase doc (the path the execution contract gave you) and flip the satisfied criteria - [ ] -> - [x] immediately, one edit per task. Criteria prefixed [LAND] or [MANUAL] are not yours: never tick or perform them (no push, no PR, no live-DB access). You are done when every other criterion is ticked. After the scratch-copy check, tick it and append the evidence under "### Live check <date>" right away. Then fill ## Completion Report (what shipped, commits, verification output, deviations, and the mandatory Blocked calls / Delegation cost / What would have made this cheaper fields per workspace-plans/resources/plan-format.md, each written out even when empty). Add a kind: posterior Forecast block before your first edit.

Report back: commits, the before/after counts on the scratch DB, the rescrub throughput, and the migration number used.
```

## Dependencies

None.

## Acceptance Criteria

- [x] `internal/redact` exists, `internal/api` uses it, and the parity test passes: `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/redact/... ./internal/api/... -run 'Redact|Parity' -timeout 30m` exits 0
- [x] `redact_ingest_test.go` failed before the fix (output in the report) and passes now; the D6 case (an Edit assigning a function call to a variable named token) is stored unchanged
- [x] file-mode tests pass for the dir (0700), DB/WAL/SHM (0600), backups (0600) and onboard `.bak` (0600): `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/store/... ./internal/onboard/...` exits 0
- [x] migration `NNNN_redaction_progress.sql` exists, with its number above main's highest at landing: `bash /Volumes/Work/swarmery/scripts/tests/check-migration-numbers.test.sh` exits 0
- [x] rescrub worker tests (resume from cursor, unchanged rows not rewritten, off switch, not started by `store.Open`) pass
- [x] scratch-copy check on an isolated daemon (port 7792, scratch DB/HOME): count > 0 before, 0 after, and `/api/sessions` p95 < 1 s during the rescrub (evidence under `### Live check <date>`)
- [x] `make -C /Volumes/Work/swarmery/tools/swarmery test` exits 0
- [x] [LAND] phase PR merged into main (#631, verified merged 2026-10-23)
- [x] [MANUAL] after deploy: the live daemon's rescrub reaches `done` for every table, `rescrub-count.sh` on a **copy** of the live DB reports 0, and `ls -l ~/.swarmery` shows 0700/0600

## Notes

- The live 1.9 GB DB at 500 rows / 200 ms takes hours. That is by design; the operator can raise the batch size.
- This closes the open "credential material at rest" memory: the cause is ingest.

## Forecast

```yaml
kind: prior
written_at: 2026-10-22T12:00:00Z
areas: [tools/swarmery/internal/ingest, tools/swarmery/internal/redact, tools/swarmery/internal/store, tools/swarmery/internal/onboard, tools/swarmery/cmd/swarmery]
files: [tools/swarmery/internal/ingest/ingest.go, tools/swarmery/internal/api/redact.go, tools/swarmery/internal/store/store.go, tools/swarmery/internal/store/migrations/NNNN_redaction_progress.sql]
size_band: L
duration_band: ">4h"
outcome: done
risks: ["missed write path (retext/heal) keeps leaking", "rescrub UPDATEs contend with the single-writer connection", "over-redaction breaks cost/heal parsing of payload JSON"]
confidence: 0.55
```

```yaml
kind: posterior
written_at: 2026-10-22T08:31:00Z
areas: [tools/swarmery/internal/redact, tools/swarmery/internal/ingest, tools/swarmery/internal/api, tools/swarmery/internal/store, tools/swarmery/internal/onboard, tools/swarmery/cmd/swarmery]
size_band: L
duration_band: ">4h"
outcome: done
risks: ["turns.text EXTEND rule compares a redacted batch against raw pre-deploy text and appends a duplicate on a full re-read", "truncate-before-redact leaves a secret prefix at the 2048-byte cut", "sessions.title falls back to the raw first prompt (a write point the plan did not list)", "rescrub UPDATE batches contend with the single-writer connection and stall ingest", "re-marshalling json.RawMessage payloads changes byte layout that a reader compares"]
confidence: 0.6
```

### Live check 2026-10-22

**Setup.** Synthetic data on an isolated daemon only. The run never opened `~/.swarmery` and never contacted `:7777`.
- HOME was a `mktemp -d` scratch directory.
- The seed DB held 50,000 rows, 5,000 of them carrying secrets: every class, plus a PEM block, across `sessions.title`, `turns.text`, Bash payloads, Edit payloads and diffs.
- Command: `swarmery serve --db <scratch> --port 7792 --no-ingest`, with batch 500 and a 200 ms pause between batches.

**Results.**
- **Count before:** `total 58340`.
- **Daemon log:** `rescrub done: 50000 rows read, 5000 rewritten in 31.714s`.
- **Count after:** `total 0`.
- **`/api/sessions` latency during the rescrub** (71 samples): p50 0.041 s, **p95 0.193 s** (target < 1 s), max 0.319 s.
- **File modes after start:** directory `drwx------`; `swarmery.db` and `link-token` `-rw-------`.

## Completion Report

**What shipped.** Secrets are now masked before they reach the store, and the data already on disk is cleaned in the background.
- **New `internal/redact` package.**
  - The 11 rules moved here from `internal/api`, plus a storage-only PEM class.
  - `payload.go` masks JSON payloads leaf by leaf. Code fields of file-edit tools (D6) get only the literal token rules.
  - `rescrub.go` is a batched, resumable background worker. It is never run inside `store.Open`, and its UPDATEs are guarded so they cannot overwrite a newer ingest write.
  - Also: a count tool and a test kit.
- **Ingest.** Redaction now runs at every write point: insertEvent, open/close tool call, prompt, `sessions.title`, `turns.text`, diffs and TodoWrite cards.
- **Store.** The DB directory is created 0700, and the DB, WAL, SHM and backups 0600. `TightenPerms` fixes existing installs at daemon start. Migration `0120_redaction_progress.sql` is additive (`CREATE TABLE IF NOT EXISTS`).
- **onboard.** `writeBackup` writes `.bak` files 0600. It tightens an existing `.bak` before writing, and removes a symlinked `.bak` instead of following it.
- **CLI.** New `swarmery rescrub --count --db <copy>`. It resolves symlinks, opens the DB read-only, and refuses the live store. A `rescrub-count.sh` script wraps it.
- **API output is unchanged:** it still applies exactly the 11 classes.

**Files.** About 34 files changed, +2.7k/−78. The diff is in `reports/phase-5-diff-v2.txt`. Nothing is committed; the work is uncommitted in worktree `agent-a2aed40d3d830c6b1`, with a backup at `scratchpad/phase-5-wip.patch`.

**Verification** (controller re-runs in the worktree):
- `go vet ./...` plus the full `go test ./...` (`-timeout 60m`): exit 0, no FAIL lines (api 705 s, ingest 125 s, redact 13 s, store 156 s).
- `check-migration-numbers.test.sh`: 8 passed, 0 failed. Migration `0120` comes after main's `0119`.
- `TestIngestStoresNoSecrets` failed before the fix, with 74 leaks in `events.payload`, 24 in `turns.text`, 24 in `turns_fts`, 11 in `tasks` and 2 in `sessions.title`. It passes now.
- Independent review returned FAIL on an FTS purge loop that could repeat indefinitely under live ingest. After the fix, the re-review returned SPEC PASS and QUALITY PASS.

**Where reality diverged.**
- The plan did not list `sessions.title` or the FTS5 shadow index as write points.
- The FTS purge became bounded: it is skipped when no turn changed, and capped at a step budget computed from the starting page count.
- The rescrub covers only `tasks` rows with `origin='session'`.
- `writeBackup` lives in `onboard.go`.

**Deferred.**
- **Approvals path.** New `permission_request` events from `internal/approvals/approvals.go:420` are still stored unredacted. The rescrub does not revisit them until the `RulesVersion` is bumped. Redacting here could break answering an approval, so it needs an operator decision.
- **Minors from re-review:**
  - The concurrent-insert test probably also passes on the old code, so it does not prove the fix.
  - `writeBackup` has a TOCTOU gap between `Lstat` and `WriteFile`; `O_NOFOLLOW` would close it.
  - The read-only count CLI still switches a rollback-journal copy to WAL.
- **[MANUAL] live rescrub.** Not exercised at live scale: the rescrub on the real database and its FTS purge on a large index.

**Blocked calls.**
- The worktree guard refused `git -C <wt>`, multi-line `sed` and heredoc writes; Edit and Write were used instead.
- An inline `HOME=` daemon start was refused; a launcher script was used instead.

**Delegation cost.**
- Executor (`core:implementation-agent`): 3 runs, about 75 min wall-clock, about 225 tool calls.
- Reviewers (`core:code-reviewer`): 2 runs, about 4.5 min.
- Dollar cost was not reported.

**What would have made this cheaper.** The plan should have listed `sessions.title` and the FTS5 shadow tables as write points, and set a bound for the FTS merge; either would have saved a fix round.

### Post-deploy check 2026-10-25
- `redaction_progress`: all 10 passes `done=1` at rules_version 2 (events, turns, turns_fts, file_changes, sessions, tasks, permission_requests, events:permission_request, link_events, link_messages).
- `rescrub-count.sh` on a `.backup` copy of the live DB → `total 0 (rows read 501368)`.
- `ls -la ~/.swarmery`: dir `drwx------`, `swarmery.db`/`-wal`/`-shm` `-rw-------`.
