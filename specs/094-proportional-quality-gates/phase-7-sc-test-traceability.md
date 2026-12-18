# Phase 7 — SC ↔ test traceability (Verified / Partial / No coverage)
Status: Done
**Covers:** SC-7
**Repo:** `swarmery` · **Branch:** `feat/sc-trace` · **Depends on:** 2, 5, 6 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** off — operator, 2026-12-10: adopted fix-round run skipped the re-check; suite green at 8bc6c49b (PR #910)
**Effort:** high

## In plain words

Зараз «критерій покрито» означає лише, що якась фаза пообіцяла його виконати. Ця фаза зв'язує кожен критерій специфікації з конкретними тестами. Тест, написаний першим комітом, позначається міткою критерію. Якщо фаза пройшла перевірку «спершу тести», критерій стає «Підтверджено». Якщо тест є, але перевірка не пройшла, стан «Частково». Без тесту стан «Немає покриття». На вкладці специфікації видно стан і шлях до тесту. Подібне трасування вимога → тест → код робить Code Sa.

## Goal

- Tag convention: a test file in the red commit mentions `SC-<n>` in a comment or in a test name. Use a word-boundary match on `\bSC-\d+\b`.
- After the TDD check, for each SC the phase `**Covers:**`, the daemon computes:
  - `verified`: a tagged test exists in the red commit and the TDD verdict is `pass`;
  - `partial`: a tagged test exists but the verdict is not `pass`, or `**TDD:**` is off and a tagged test file changed in the run;
  - `none`: no tagged test.
- Results are stored per (plan, SC), with backing test paths and the phase id.
- The Spec tab shows state, test paths and the phase for each SC. The existing "claimed by phase" chips stay as they are; the test state is a separate chip beside them, never merged into the ✓, so a phase's claim never reads as a verified test.
- Active only at effective quality ≥ standard. At `off` nothing is computed or shown, and the Spec tab is unchanged.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/sctrace/sctrace.go` and `sctrace_test.go`: `Tags(repoRoot, commit string, files []string, git Git) map[string][]string` (SC id → files) and `State(tagged bool, verdict string, tddOn bool) string`.
- Create migration `NNNN_spec_trace.sql` (numbered at landing): table `spec_trace(task_id, sc_id, state, tests_json, phase_id, updated_at, PRIMARY KEY(task_id, sc_id))`.
- Modify `tools/swarmery/internal/phaserun/tdd.go`: after the verdict is stamped, compute the tags from the red commit's files (the red commit and its file list are already known to the check, so expose them on `Verdict` as `RedCommit`/`RedFiles`, or recompute with `tddcheck.RedCommit`), then upsert `spec_trace`.
- Modify `tools/swarmery/internal/api`: the spec endpoint that serves `epic_spec` criteria (find it with `grep -rn "spec" internal/api/routes.go`) joins `spec_trace`.
- Modify `tools/swarmery/web/src`: the Spec tab component (find it with `grep -rln "SC-" web/src/pages web/src/components | head`) renders a state chip and test paths. Add an en+uk Lingui message and run `npm run extract` (Node ≥ 22.18). Never run prettier, because biome is the formatter.
- Modify `tools/swarmery/internal/planning/prompt.go`: one bullet saying that a phase's first-commit tests carry the `SC-n` ids they prove.

## Implementation Details

- A later phase can upgrade a state, from `partial` to `verified`. It never downgrades a `verified` set by another phase. Keep the best state, and keep the union of test paths.
- **Extends:** none.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery (tools/swarmery). Isolated worktree, run branch.
Read first: tools/swarmery/internal/phaserun/tdd.go; tools/swarmery/internal/tddcheck/run.go (redCommit, commitFiles);
tools/swarmery/internal/wsingest/epics.go (ParseSpecCriteria, applySpec, ParseCovers); internal/quality/level.go;
the web Spec tab component; CLAUDE.md (biome, Lingui notes).
Tasks:
1. TDD: first commit ONLY tests: internal/sctrace/sctrace_test.go (tag parse; state table incl. never-downgrade) and a
   phaserun test (tagged red commit + pass ⇒ verified row; quality off ⇒ no row); a web test for the chip. Commit.
2. Implement package, migration, phaserun wiring, API join, web chip + i18n, planning bullet.
Verify:
  cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/sctrace/... ./internal/store/... ./internal/planning/... -count=1
  cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/phaserun/... ./internal/api/... -count=1 -timeout 30m
  cd /Volumes/Work/swarmery/tools/swarmery/web && npm test -- --run --maxWorkers=${SWARMERY_TEST_WORKERS:-2}
  cd /Volumes/Work/swarmery/tools/swarmery/web && npm run build
TICK CONTRACT: Status: In progress at start; tick each criterion in THIS doc (lent copy) right after its check passes;
[LAND] not yours; fill ## Completion Report incl. Blocked calls, Delegation cost, What would have made this cheaper.
Report back: commits, test tails, deviations.
```

## Dependencies

Phase 2 (verdict carries red-commit info), phases 5 and 6 (planner bullets in the same prompt file, so land after them).

## Acceptance Criteria

- [x] `go test ./internal/sctrace/... -count=1` passes (tag parse, state table, never-downgrade)
- [x] a phaserun test shows that a tagged red commit plus a TDD `pass` writes a `verified` row, and that quality `off` writes no row
- [x] the spec API returns `state` and `tests` per SC (api test)
- [x] the web Spec tab shows the state chip (vitest) and `npm run build` exits 0
- [x] [LAND] phase PR merged into main

## Out of scope

- No coverage-tool integration: line coverage is not part of this phase.
- No retroactive scan of archived plans.

## Risks

- Blast radius: spec API consumers (Plans Spec tab); `phaserun/tdd.go` stamp path (sources: rg)
- Tag spoofing: an untested comment `// SC-3`. A tag counts only in a red-commit test file whose suite failed red and passed green, so the TDD proof backs it.

## Notes

The web locale tests fail in daemon phase worktrees (known issue). If so, run them in a fresh worktree with `npm ci` and record it in the report.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Forecast

```yaml
kind: prior
written_at: 2026-12-09T14:00:00Z
areas: [internal/sctrace, internal/phaserun, internal/api, internal/store, web/src]
files: [tools/swarmery/internal/sctrace/sctrace.go, tools/swarmery/internal/phaserun/tdd.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["web locale tests in phase worktrees", "migration renumber"]
confidence: 0.6
```

```yaml
kind: posterior
written_at: 2026-12-10T08:20:00Z
areas: [internal/sctrace, internal/tddcheck, internal/phaserun, internal/api, internal/store, internal/planning, web/src]
files: [tools/swarmery/internal/sctrace/sctrace.go, tools/swarmery/internal/tddcheck/run.go, tools/swarmery/internal/tddcheck/tddcheck.go, tools/swarmery/internal/phaserun/tdd.go, tools/swarmery/internal/phaserun/spectrace.go, tools/swarmery/internal/store/migrations/0147_spec_trace.sql, tools/swarmery/internal/api/epics.go, tools/swarmery/web/src/pages/plans/PlanDetailPanel.tsx, tools/swarmery/web/src/pages/plans/SpecTraceChip.tsx, tools/swarmery/internal/planning/prompt.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["Verdict does not carry the red commit yet (phase 2 premise) — adding RedCommit/RedFiles to tddcheck.Verdict", "TDD-off partial path needs its own test-file filter and a hook outside tddCheck", "web locale tests in phase worktrees", "migration renumber at landing"]
confidence: 0.65
```

## Completion Report

**Satisfies:** SC-7 (spec criterion ↔ test traceability: verified / partial / none, stored per (plan, SC), shown on the Spec tab beside the phase-claim chips).

### What shipped
- **`internal/sctrace`** (new): `IDs` (word-boundary `\bSC-\d+\b`, uppercase only), `Tags(repoRoot, commit, files, git)` (reads each file with `git show <commit>:<path>`, SC id → sorted files; unreadable files skipped), `State(tagged, verdict, tddOn)`, `Merge` (best state wins and keeps its phase, union of test paths, so a later phase never downgrades a `verified`), `Upsert`/`Load` over `spec_trace`, `LooksLikeTest` (fallback test-file filter for projects without `tdd.suites`).
- **Migration `0147_spec_trace.sql`**: `spec_trace(task_id, sc_id, state CHECK in verified|partial|none, tests_json, phase_id, updated_at, PK(task_id, sc_id))`. Renumber at landing if main has moved.
- **`tddcheck.Verdict`** gains `RedCommit` / `RedFiles`. They are set on every verdict reached after the history was read, so on a pass and on any later fail. `Runner.Check` now wraps `check`, which records them.
- **`phaserun/spectrace.go`** (new):
  - `specTraceTested` is called from `tddCheck` right after `stampTDD`, so a rerun-check refreshes it too. It filters the red files by suite globs, reads the tags at the red commit and upserts one row per `**Covers:**` id.
  - `specTraceUntested` is called from `runAndHandle` when the TDD stage did not run. For a finished `**TDD:** off` run, the test files it changed (`base..branch`), read at the branch, give `partial` or `none`.
  - Both are no-ops below effective quality `standard`, without a git seam, without Covers, or (tested path) without a red commit.
- **API** (`internal/api/epics.go`, `specCriteriaByTask`): each criterion now has `state` (null when not computed), `tests` (never null) and `testPhase` (seq of the proving phase, null otherwise), through LEFT JOINs on `spec_trace` and `epic_phases`. `coveredBy` is unchanged.
- **Web**:
  - New `SpecTraceChip.tsx`, rendered in `PlanDetailPanel`'s Spec rail after the P{seq} claim chips. It is a separate chip and never folded into the ✓. It renders nothing when `state` is null or absent (quality off, or an older daemon).
  - `types.ts` gains optional `state`/`tests`/`testPhase` and `SpecTraceState`. The mock data was updated.
  - en+uk Lingui messages were extracted with `npm run i18n:extract`; 5 new uk strings were translated and 0 are missing.
- **Planner** (`internal/planning/prompt.go` + regenerated `testdata/plan_prompt.golden`): one bullet after the Covers bullet saying a phase's first-commit tests carry the `SC-n` ids they prove.

### Commits (branch of this run, on top of bdbb1c77)
- `5eca0061` test: failing tests first (sctrace_test.go, tddcheck/redcommit_test.go, phaserun/spectrace_test.go, api/spectrace_test.go, web SpecTraceChip.test.tsx). Before any code, they failed with compile errors / `no such table: spec_trace` / a missing module.
- `e7fb27f5` feat: sctrace + migration + Verdict red commit + phaserun wiring
- `035e7c4f` feat: spec API join
- `f479bf9a` feat: planner bullet + golden
- `2cd5e27d` feat: web chip + i18n

### Verification
- `go test ./internal/sctrace/... ./internal/store/... ./internal/planning/... ./internal/tddcheck/... -count=1 -p 1` → all `ok` (sctrace 0.5s, store 66s, planning 42s, tddcheck 26s); `go test ./internal/quality/...` ok
- `go test ./internal/phaserun/... ./internal/api/... -count=1 -timeout 30m` (route env unset) → `ok phaserun 265s`, `ok api 472s`
- `go vet` on the touched packages → clean
- `npm test -- --run --maxWorkers=2` → `Test Files 207 passed (207)`, `Tests 2275 passed (2275)`. The locale tests passed in this worktree, so the known worktree issue did not appear.
- `npm run build` → exit 0

### Deviations
- **Existing test edited:** `internal/tddcheck/hollow_test.go` `TestHollowOffIsTodaysVerdict` compared a whole pass verdict to `Passed()` with DeepEqual. It now clears `RedCommit`/`RedFiles` before comparing, because they are the check's subject, not its outcome. The test still pins the same thing: at quality off, the outcome is a plain pass. This file is not from this run's first commit.
- **API field name:** the proving phase is exposed as `testPhase` (a seq), not as a raw phase id. Seqs are what the UI shows, and the id churns when a doc is renamed.
- **TDD-off test-file filter:** without declared suites, the filter falls back to the `sctrace.LooksLikeTest` naming heuristic. The phase doc did not say what a "test file" is on that path.
- The tested trace skips a verdict without a red commit (no suites, git error, no commits). Those cases write no rows, rather than `none` rows that would claim knowledge the check never had.

### Deferrals
- [LAND] PR merge: not mine.
- Not implemented, by design: a retroactive scan of archived plans and coverage-tool integration (both are out of scope).

### Where reality diverged
The phase doc lists phase 2 as "verdict carries red-commit info", but `tddcheck.Verdict` did not carry it: `Commit` is set only on failures. I added `RedCommit`/`RedFiles` to the Verdict, which is the doc's first named option. The TDD-off `partial` path also needed its own hook in `runAndHandle`, because `tddCheck` never runs for those phases. The size and duration stayed within the prior's bands.

### Blocked calls
- One `go test` invocation (5 packages in parallel) was killed by the swarmery watchdog for its worker budget (5 observed / 3 allowed). It was re-run at `-p 1` and passed.
- A Bash read of the lent doc was refused by phase-guard. The doc was edited with the Edit tool instead.

### Delegation cost
None. All the work was done inline, with no subagents.

### What would have made this cheaper
- The phase-2 premise ("verdict carries red-commit info") should have been checked against `tddcheck.Verdict` before planning.
- A note in the doc that `/api/epics` is the spec endpoint (there is no separate spec route) would have saved a search.

### Fix round 1 (TDD check `green` failed in suite `go` at 2cd5e27d)

**Diagnosis.** No assertion failed. `internal/api` hit Go's default 10-minute test-binary timeout. The run ended at 600.75s with a goroutine dump inside `store.Migrate`, under `TestLandWithoutOriginIs422`. The suite command `go test -count=1 {dirs}` sets no `-timeout`, so each package gets the default 10m. The `timeoutSeconds: 1800` only bounds the whole command. `phaserun`, `sctrace` and `tddcheck` passed in the same run.

The cause is cost, not a hang. Every `store.Open` on a new file replayed all 141 migrations, one transaction each, in pure-Go SQLite. That is about 350 ms of CPU per fresh store, and about 270 ms even in memory, so fsync is not the cost. `internal/api` opens hundreds of fresh stores, so it took 472s on a quiet run, and with four packages running in parallel on a loaded machine it crossed 600s. This phase's migration 0147 adds only one more replay step. The package was already near the bound (memory note: "internal/api needs -timeout 30m under load").

**Fix (code, not tests).** The first commit's tests were not touched.
- New `tools/swarmery/internal/store/template.go`. `store.Open` now gives a fresh file (0 bytes, no `-wal` sidecar holding frames) a byte-exact copy of a template, built once per process by running exactly `Migrate` on a scratch file. There is no VACUUM, so rowids and AUTOINCREMENT counters are kept.
- After the copy, every `schema_migrations.applied_at` is re-stamped to this Open's time, because 0123's `applied_at` is read as a cutoff.
- `Migrate` then runs as before and finds every version applied.
- Existing databases are never seeded. A template build failure falls back to the replay.
- New `template_test.go` pins three things: the seeded schema matches a full replay (`sqlite_master` and `schema_migrations`) with `applied_at` equal to this Open's time and the mode WAL/0600; an existing DB is never re-stamped; and `isFreshFile` behaves correctly.

**Commit:** `8bc6c49b` perf(store): seed a fresh database from a migrated template (SC-7)

**Branch note.** This run's branch was created at main `d441311e`, which already contains PR #904 (this phase's five commits). The fix commit sits on top of it.

**Verification**
- A fresh `store.Open` dropped from about 348 ms to about 9.5 ms per op (throwaway benchmark, deleted before the commit).
- The check's suite was run as the check runs it, with no `-timeout` (default 10m) and the route env unset: `go test -count=1 -p 2 ./internal/store/ ./internal/sctrace/ ./internal/tddcheck/ ./internal/phaserun/ ./internal/api/`. Results: `ok store 94.6s`, `ok sctrace 2.1s`, `ok tddcheck 62.9s`, `ok phaserun 178.2s`, `ok api 139.6s` (was 472s), exit 0, wall 4m26s.
- `go vet ./internal/store/` → clean.
- Whole module, default timeout: `go test -count=1 -p 2 ./...` → 133 packages `ok`, no FAIL, exit 0 (wall 14m13s). Every package that opens a store now goes through the template, and all of them stay green.

**Deviation:** the fix is in `internal/store`, outside the doc's file list. It is the code the timeout pointed at, and it speeds up every package that opens a store; it changes no schema and no production behaviour for an existing database. not implemented: raising the suite's `-timeout` in `.claude/project.json`. That would hide the slowness, and the contract says to fix the code.

### Closure (2026-12-10, operator session)

- **Status → Done.** All five criteria are ticked; the phase's code shipped in PR #904 (merged into main 2026-12-10T08:37:54Z).
- **TDD verdict on record is stale.** It is `fail` (check `green`, suite `go`, commit `2cd5e27d`), and the cause was Go's default 10-minute test-binary timeout in `internal/api`, not a failed assertion. Fix round 1 removed it with `8bc6c49b` (store template seeding; `api` 472s → 140s, whole module green). No TDD re-check ran after that commit, so the dashboard still shows the old verdict.
- **Tail closed:** `8bc6c49b` is now on main through PR #910 (merge `8a9d34f8`; CI `build` passed). `make test` at `8bc6c49b` gave `ok internal/api 221.9s` and `ok internal/store 110.1s`.
- **TDD gate lifted by the operator (2026-12-10).** The fix-round run was adopted after a daemon restart. An adopted run skips the TDD re-check, so no decision opened and the API had no way to re-run the check. On the operator's instruction, `**TDD:**` is now `off` and the reason is in the header.

