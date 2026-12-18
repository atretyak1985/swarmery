# SUMMARY — memory-engineering gaps: stale-fact lint, correction ledger, weekly review

Task-id: `2026-10-07-memory-engineering-gaps`. Repo: `/Volumes/Work/swarmery` (daemon only,
`tools/swarmery/`; no `plugins/**` change, no plugin semver bump). Closed 2026-10-07.

## Objective

Close the three gaps the "Memory Engineering" guide exposed in swarmery's memory layers:
(1) remembered facts were never checked against reality (auto-memory notes called merged PRs open),
(2) operator corrections were never counted as a learning signal, (3) nothing prompted a weekly memory
review. All five phases are Done; SC-1…SC-8 are ticked in `spec.md` with evidence.

## What shipped per phase

Integration branch: **`feat/memory-gaps-integration` @ `cb91dfcb`** (local, unpushed), built from the four
feature branches (all local, unpushed):

| Phase | Branch @ sha | Files |
|---|---|---|
| 1 — Stale-fact lint (package, CLI, API, R13) | `feat/memory-stale-lint` @ `64b4b389` (from main) | `internal/memlint/{memlint.go,memlint_test.go,memlinttest/,testdata/}`, `cmd/swarmery/memory_lint_cli.go`, `cmd/swarmery/main.go`, `internal/api/{memory_lint.go,memory_lint_test.go,routes.go}`, `internal/advisor/{advisor.go,rules_memlint.go,rules_memlint_test.go}`, `docs/retro.md` (18 files, +1314) |
| 2 — Memory page: Stale facts panel | `feat/memory-stale-ui` @ `aa115fac` (on phase 1) | `web/src/pages/memory/{StaleFactsPanel.tsx,StaleFactsPanel.test.tsx}`, `web/src/pages/{Memory.tsx,Memory.test.tsx}`, `web/src/api.ts`, `web/src/api/types.ts`, `web/src/mock/data.ts` (7 files, +377) |
| 3 — Correction ledger + R14 | `feat/correction-ledger` @ `8274b788` (from main) | `internal/store/migrations/0102_operator_corrections.sql`, `internal/store/migrate_operator_corrections_test.go`, `internal/corrections/{corrections.go,corrections_test.go}`, `internal/api/{corrections.go,corrections_test.go,lessons.go,triage.go,revisions.go,decisions.go,routes.go}`, `internal/advisor/{advisor.go,rules_corrections.go,rules_corrections_test.go}`, `internal/lessons/retire_ledger_test.go`, `docs/retro.md` (16 files, +1257) |
| 4 — Weekly memory-review routine | `feat/memory-review-routine` @ `dc8445a2` (on phase 1) | `config/routines/memory-review.json`, `internal/routines/memory_review_seed_test.go`, `cmd/swarmery/main.go` (`consolidate --all`, dry-run only), `README.md` (4 files, +186) |
| 5 — Quality gate | merges `3188241b`, `735c35bc`, `cb91dfcb` | conflict resolution in `internal/advisor/advisor.go` (R13 before R14, both `metricValue` cases, `selfCheckingRules` = R13 only) and `docs/retro.md` (header/NOTE name both rules; both rows and subsections kept, R13 first); `routes.go` auto-merged |

Migration slot check: `ls internal/store/migrations | tail -3` → `0100_triage.sql 0101_friction_mutes.sql
0102_operator_corrections.sql` (0102 exactly once; main has not taken the slot).

## Verification results (integration branch, 2026-10-07)

| Gate | Result |
|---|---|
| `go vet -C tools/swarmery ./...` | silent (clean) |
| `go build -C tools/swarmery ./cmd/swarmery/` | ok, binary 30.7 MB |
| `go test -C tools/swarmery ./...` | 97 packages ok; **1 red under load**: `internal/usage TestReadKeychainCreds` (5.15 s, ran concurrently with npm ci + vite + vitest); re-run alone → `ok internal/usage 1.582s`; the branch does not touch `internal/usage` |
| `npm ci` + `npm run build` (web) | `✓ built in 5.48s` (pre-existing >500 kB chunk warning only) |
| `npm test -- --run` (vitest) | `Test Files 64 passed (64)`, `Tests 798 passed (798)` |
| `bash scripts/scan-flavor.sh` | `✓ clean — no project/domain tokens remain` |
| `bash scripts/tests/protect-sensitive-files.test.sh` | `55 passed, 0 failed` |
| `swarmery memory lint --project /Volumes/Work/swarmery` | `memory lint /Volumes/Work/swarmery  (64 files, 1 claim, 0 stale)` |
| `swarmery memory lint --all` | 11 projects, 0 stale: ProjectC 51 files/1 claim, ProjectD 12/0, ProjectA 66/0, projectb 125/5, swarmery 64/1, WorkCo 4/0, project-e 8/0; ProjectF, ProjectG, Fusion, `~/.swarmery` have no auto-memory |
| `swarmery memory consolidate --all` (dry-run only) | swarmery: `index 10.1 KB, 18/62 lines closed (29%)`, would move 4 (`opus5-prompting-alignment`, `spec-driven-planning`, `landing-and-docs-guides-plan`, `plan-revision-plan`) to `memory/closed`, 8 kept because an open memory `[[links]]` them; `nothing was written — re-run with --project … --yes to move these 4` |

Spec evidence (per criterion) lives in `spec.md`; the key test names are `TestMemlintLintDirFixture`,
`TestMemoryLintReportsStaleClaims`, `TestR13FiresOnStaleClaims`/`TestR13IsAbsentOnceTheLinesAreFixed`,
`StaleFactsPanel.test.tsx`, `TestMigrateOperatorCorrectionsOnPopulatedDB`, `TestCorrectionLedger*`,
`TestAutoRetireWritesNoOperatorCorrection`, `TestR14FiresOnTwoRefs`, `TestCorrectionsEndpoint`,
`TestMemoryReviewSeedFile`.

## Follow-ups for the operator

1. **Merge to `main`** — either `feat/memory-gaps-integration` (@ `cb91dfcb`, conflicts already resolved)
   or the four branches in order 1 → 2 → 4 → 3 (3 conflicts with 1 in `advisor.go` and `docs/retro.md`).
   Nothing is pushed and no PR is open. Re-check `ls internal/store/migrations | tail -1` is still 0102
   right before merging; renumber phase 3's file + header comment if main took the slot.
2. **`make install`** in `tools/swarmery` after merge (migration 0102 runs on the live DB; no FKs to hot tables).
3. **Seed the weekly routine** on the live daemon: `swarmery routine seed --from config/routines/memory-review.json`
   → creates `memory-review-weekly` (`0 9 * * 5`; two command steps, output kept in `routine_runs.detail`).
4. **Stale memory lines — already done.** The operator hand-fixed the 12 stale lines on 2026-10-07, so the
   live lint reports 0 stale for this repo; R13 will therefore not fire for `swarmery` after install.
5. Optional: `swarmery memory consolidate --project /Volumes/Work/swarmery --yes` moves the 4 closed
   memories the dry-run listed (29 % closed is under R10's 50 % trigger, so this is housekeeping, not a finding).

## Unverified

- `routine_runs.detail` capture for the new routine was not exercised live (seeding is an operator step);
  it relies on the existing `StepCommand` path, covered by the routines package tests.
- The Memory page panel was verified by vitest, not in a browser against the live daemon.
