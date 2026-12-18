# Memory-engineering gaps — stale-fact lint, correction ledger, weekly review

**Started:** 2026-10-07 · **Status:** active

Task-id: `2026-10-07-memory-engineering-gaps` (derived from the path). Repo: `/Volumes/Work/swarmery`,
all work under `tools/swarmery/` (Go daemon + React SPA). No `plugins/**` change, so no plugin semver bump.

## Objective

Close the three gaps the 2026-10-05 "Memory Engineering (Full Course)" guide exposes when mapped onto
swarmery (the other four layers shipped in `archive/2026/09/18/agent-memory-layers`):

1. remembered facts are never checked against reality (three auto-memory notes in this repo claimed
   merged PRs were open on 2026-10-07);
2. operator corrections — lesson rewrites, triage undos, revision rejects, ground-truth disagreements —
   are never counted as a learning signal;
3. nothing prompts a weekly memory review, so `swarmery memory consolidate` went unused.

`plan/spec.md` carries SC-1…SC-8; every phase declares what it covers.

## Architecture decisions (grounded in the code)

- **D1 — The lint is git-backed and deterministic, no LLM, no network.** New package
  `tools/swarmery/internal/memlint` parses the auto-memory root resolved by
  `memconsolidate.AutoMemoryDirIn` (`internal/memconsolidate/consolidate.go:94`) — the same resolver R10,
  the Memory page and the CLI share, so the three can never disagree about the directory. A *claim* is a
  line holding both a PR ref `#<n>` and an open marker. Verification runs
  `git -C <project> log --all --format=%H%x09%cI --grep=<pattern>` once per PR with a fixed-string
  pattern (`Merge pull request #<n>` | `(#<n>)`) and `--end-of-options` discipline as in #354. Both
  shapes are real in this repo: `21512428 Merge pull request #366 …` and `c08241b2 … (#499)`. `gh` is
  deliberately NOT used: the daemon must lint offline and without an account.
- **D2 — One finder, three surfaces.** `memlint.Lint(projectPath, claudeDir) (Report, error)` feeds the
  CLI verb (`cmd/swarmery/main.go:947 cmdMemory` grows `lint`, mirroring `cmdMemoryConsolidate`'s
  no-DB rule), the API route `GET /api/projects/{id}/memory/lint` (`internal/api/memory.go`, beside
  `consolidateMemory`), and advisor rule R13 in a new `internal/advisor/rules_memlint.go` modelled on
  `rules_memory.go` (R10): `targetKind: "memory"`, listed in `selfCheckingRules` (`advisor.go:204`) so a
  fixed index resolves the row. R13/R14 are free ids (grep confirms; R12 is the highest).
- **D3 — Corrections are recorded at the operator endpoint, never inside the domain function.**
  `lessons.Retire` is also called by the verifier's auto-retire (`internal/lessons/retire.go:459,561`), so
  a recorder inside `Retire` would count the daemon correcting itself. The recorder
  `corrections.Record(db, Correction)` (new `internal/corrections`) is called from
  `internal/api/lessons.go` (`editLesson`, `dismissLesson`, `retireLesson`), `internal/api/triage.go:185`
  (`undoTriageVerdict`), `internal/api/revisions.go:248` (`rejectRevision`) and
  `internal/api/decisions.go:78` (`postDecisionTruth`, only when the operator's value differs from the
  agent's answer). Migration **0102** (`0101_friction_mutes.sql` is the highest) — no foreign keys to hot
  tables, per the 0073 prune-wedge lesson. `norm_key` = `wsingest.NormalizeLessonTitle` over the reason
  (or the after-text when no reason), the same identity R11 already folds on.
- **D4 — R14 routes like R11.** `target_kind = skill`, so the improve loop's skill-proposal path
  (agent-memory phase 5, migration 0074) picks it up unchanged; the recommendation is the human gate the
  guide asks for. Threshold: ≥2 corrections with the same `norm_key` from ≥2 distinct refs in the window.
- **D5 — The weekly ritual is a seeded routine, not a new scheduler.** `config/routines/memory-review.json`
  next to `inbox-triage.json`, installed with the documented `swarmery routine seed --from …`
  (`README.md:413`); two `command` steps (`internal/routines/step.go` `StepCommand`). The lint also needs
  `--all` (every non-archived project from the DB — the only verb path that opens the DB, read-only).
- **D6 — UI is additive.** `web/src/pages/Memory.tsx` (555 lines) gains a `StaleFactsPanel` component in
  its own file with a vitest test; types in `web/src/api/types.ts` beside `MemoryConsolidatePlan`
  (line 1455); client in `web/src/api/index.ts` beside `consolidateMemory`.

## Phase sequencing

| # | Phase | Doc | Depends on | Repo | Parallel |
|---|-------|-----|------------|------|----------|
| 1 | Stale-fact lint: package, CLI, API, R13 | `phase-1-memory-staleness-lint.md` | — | swarmery (daemon) | A |
| 2 | Memory page: Stale facts panel | `phase-2-memory-page-stale-facts.md` | 1 | swarmery (web) | — |
| 3 | Correction ledger + R14 | `phase-3-correction-ledger.md` | — | swarmery (daemon) | A |
| 4 | Weekly memory-review routine | `phase-4-weekly-memory-review.md` | 1 | swarmery (daemon + docs) | — |
| 5 | Quality gate | `phase-5-quality-gate.md` | 1,2,3,4 | swarmery | — |

Critical path: 1 → 2 → 5. Phases 1 and 3 run in parallel in separate worktrees off `main`; 4 is small and
follows 1 (it calls the new CLI verb).

## Cross-cutting risks

- **Shared checkout.** Other agents commit in `/Volumes/Work/swarmery`; every phase works in its own
  worktree (`git worktree add /Volumes/Work/swarmery-wt/<branch> -b <branch> main`) and stages explicit paths.
- **Migration slot.** Only phase 3 adds a migration (0102). If `main` gains 0102 before merge, renumber
  (0052→0053 precedent) — the executor checks `ls internal/store/migrations | tail -1` first.
- **Go coverage floor 70 %** is gated on PRs into `main`; every new package ships with tests. `make test`
  can be load-flaky locally — run the touched packages directly.
- **False positives in the lint.** `#12` inside a URL fragment, an issue number, or a line like
  "PR #340 … MERGED; #341 open" must not fire. The marker check is per LINE and the regex requires
  `#<n>` to be preceded by `PR `, `#` at a word boundary and followed by a non-digit; a line carrying a
  closed marker for the same PR number is excluded. Fixtures cover each.
- **Git cost.** One `git log` per distinct PR per project, bounded by `--max-count=1`; results are cached
  per advisor pass. A project without `.git` lints zero claims rather than erroring.
- **Neutrality ratchet.** `bash scripts/scan-flavor.sh` covers `plugins/**` only; untouched here, still run.

## Definition of Done

- SC-1…SC-8 ticked in `spec.md` with evidence; every phase doc's Completion Report filled; `plan/SUMMARY.md` written.
- `swarmery memory lint --project /Volumes/Work/swarmery` on the live machine reports the real stale
  lines (or zero after the operator fixes them), and the Memory page shows the same list.
- R13 and R14 rows appear in `recommendations` after one advisor pass on a fixture DB (test) and the
  Retro rules table in `docs/retro.md` names both.
- `swarmery routine seed --from config/routines/memory-review.json` creates `memory-review-weekly`.
