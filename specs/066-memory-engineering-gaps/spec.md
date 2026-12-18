# Spec — memory-engineering gaps: stale facts, operator corrections, weekly review

Task-id: `2026-10-07-memory-engineering-gaps`. Repo: `/Volumes/Work/swarmery` (daemon only, `tools/swarmery/`).

## Problem

swarmery already ships five of the seven memory layers the 2026-10-05 "Memory Engineering" guide
describes (compaction + handoff bridge, self-editing core with R10/consolidate, retention, surprise →
lessons → approval, a readable Memory page). What it does not do:

1. **Nothing checks a remembered fact against reality.** On 2026-10-07 three auto-memory notes for this
   repo claimed PRs were open (`#366 UNMERGED`, `#224 open`, `#212 open`); `gh pr view` says all three
   merged in August/September. A fourth said "phases 5–7 open" of a plan archived with every box ticked.
   A stale fact is stated with full confidence in every later session.
2. **Operator corrections are not a learning signal.** The only path to a lesson is a surprise score
   above threshold. Every time the operator rewrites a lesson's guidance, undoes a triage verdict,
   rejects a plan revision or labels a decision against the agent's answer, that correction is recorded
   in its own table and never counted. The guide's Day-6 trigger ("the same correction twice") does not exist.
3. **There is no review ritual.** R10 fires, consolidation exists, but this project's index reached
   69 lines / 20 closed with `memory/closed/` empty: nobody is prompted to look weekly.

## Users

The operator reading the Inbox and the Memory page; headless runs that would otherwise inherit stale facts.

## Non-goals

No embeddings or vector store (lesson scale is tens of rows; globs + norm_title suffice). No LLM in the
lint (deterministic, git-backed). No change to `plugins/core` (no semver bump). No auto-editing of memory
files: the lint reports, the operator edits.

## Acceptance criteria

- [x] **SC-1** — `internal/memlint` finds every `#<n>` PR reference inside a line of an auto-memory file that also carries an open marker (`OPEN`, `open`, `UNMERGED`, `unmerged`, `needs merge`, `awaits`, `pending`, `not merged`), and reports it stale when the project repo's history contains a merge of that PR (`Merge pull request #<n>` or a `(#<n>)` squash subject); the three real cases above are reproduced by a fixture test. — evidence: `go test ./internal/memlint` ok; `TestMemlintLintDirFixture` + `TestMemlintFixturesMatchSharedLines` reproduce the #366/#224/#212 lines from `internal/memlint/testdata/memory/{model-lineup,opus5,plugins}.md`.
- [x] **SC-2** — `swarmery memory lint --project <path>` and `GET /api/projects/{id}/memory/lint` return the same findings (file, line, PR, claim text, merge sha + date); `--all` covers every non-archived project; neither opens the DB for the git check. — evidence: `cmd/swarmery/memory_lint_cli.go:91` and `internal/api/memory_lint.go:39` both call `memlint.Lint` (`TestMemoryLintReportsStaleClaims` ok); live `swarmery memory lint --project /Volumes/Work/swarmery` → `(64 files, 1 claim, 0 stale)`; `--all` walked 11 projects, 0 stale.
- [x] **SC-3** — Advisor rule **R13** (`target_kind = memory`, self-checking like R10) raises one finding per project with ≥1 stale fact, lists the stale lines in `evidence`, and resolves itself when the lines are fixed. — evidence: `TestR13FiresOnStaleClaims`, `TestR13IsAbsentOnceTheLinesAreFixed`, `TestR13IsSelfChecking`, `TestR13PersistsThroughRun` (`internal/advisor` ok 13.0s); `selfCheckingRules` carries `"R13": true` on the integration branch.
- [x] **SC-4** — The Memory page shows a "Stale facts" panel for the scoped project (count, file, line, claim, merged date) that opens the file in the editor; empty state reads "No stale facts found". — evidence: vitest 798/798 incl. `StaleFactsPanel.test.tsx` ("renders the empty state when the report has no findings", "clicking a row calls onOpen with the finding file path") and `Memory.test.tsx` ("clicking a stale fact opens that file in the editor").
- [x] **SC-5** — Migration adds `operator_corrections` (source, ref, project_id, before, after, reason, norm_key, created_at); the lesson edit/dismiss/retire endpoints, triage undo, revision reject and operator ground-truth-disagree each append one row; the lessons verifier's auto-retire does NOT. — evidence: `ls internal/store/migrations | tail -3` shows `0102_operator_corrections.sql` once; `TestMigrateOperatorCorrectionsFreshDB`/`OnPopulatedDB` (store), `TestCorrectionLedgerLessons`/`TriageUndo`/`RevisionReject`/`TruthDisagree` (api), `TestAutoRetireWritesNoOperatorCorrection` (lessons) all ok.
- [x] **SC-6** — Advisor rule **R14** (`target_kind = skill`) raises a finding when one `norm_key` recurs ≥2 times from ≥2 distinct refs inside the window; `GET /api/corrections?window=14d` lists the rows grouped by norm_key. — evidence: `TestR14FiresOnTwoRefs`, `TestR14SilentOnOneRef`, `TestR14SilentOnOneCorrection` (advisor) and `TestCorrectionsEndpoint` (api, `GET /api/corrections?window=14d`) ok; R14 registered after R13 and absent from `selfCheckingRules`.
- [x] **SC-7** — `config/routines/memory-review.json` seeds a weekly routine (`0 9 * * 5`) running `swarmery memory lint --all` and `swarmery memory consolidate --all` (dry-run) with the output kept in `routine_runs.detail`; `README.md` documents it beside `inbox-triage-nightly`. — evidence: `TestMemoryReviewSeedFile` (routines) ok; `config/routines/memory-review.json` = `memory-review-weekly`, cron `0 9 * * 5`, two `command` steps (`memory lint --all`, `memory consolidate --all`); `README.md:434-461` documents it beside `inbox-triage-nightly`; `routine_runs.detail` capture is the pre-existing `StepCommand` path (not re-verified live — seeding is an operator step).
- [x] **SC-8** — Gates green: `go vet`, `go test ./...` for every touched package, `npm run build`, `npm test`, `bash scripts/scan-flavor.sh` `✓ clean`, `docs/retro.md` documents R13 and R14 in the rules table. — evidence: `go vet` silent; `go test ./...` 97 pkgs ok, only `internal/usage TestReadKeychainCreds` red under load and ok alone (1.58s, package untouched); vite `✓ built in 5.48s`; vitest 64 files / 798 passed; `scan-flavor.sh` `✓ clean`; `docs/retro.md` table rows R13 (l.106) and R14 (l.108) + both subsections.
