# Phase 3 — Memory consolidation (deterministic Dreams)
Status: Done (6/6 criteria)
**Covers:** SC-4, SC-5
Repo: `/Volumes/Work/swarmery` · Branch: `feat/memory-p3-consolidation` (worktree off `main` after Phase 2 merges) · Depends on: 2 · Estimate: 1 day

## Goal
Measure and shrink the always-loaded auto-memory index without an LLM: R10 tells the operator
when the index is over budget or dominated by closed items; `swarmery memory consolidate` moves
closed entries out of the index under a backup and an explicit confirmation.

## Files to Create
- `tools/swarmery/internal/memconsolidate/consolidate.go` + `_test.go` — index parser, closed-line classifier, plan (dry-run) and apply.
- `tools/swarmery/internal/store/migrations/0071_recommendation_kind_memory.sql` — only if the `recommendations.kind` CHECK/enum needs a `memory` value (inspect `internal/advisor/advisor.go` and the recommendations migration first; skip the file if kind is free text).
- `tools/swarmery/web/src/pages/Memory.tsx` — "Consolidate" panel: dry-run table → Apply button.

## Files to Modify
- `tools/swarmery/internal/advisor/rules.go` — add `r10MemoryIndex(db, win)` and register it in `advisor.go:134-142` as `{"R10", …}`; `rule: "R10", targetKind: "memory", target: <project slug>`.
- `tools/swarmery/internal/api/memory.go` — new handlers `POST /api/memory/consolidate?path=&dry_run=1|0` reusing the backup path (lines 364-407) and root fencing (19-21); `routes.go` registration.
- `tools/swarmery/cmd/swarmery/main.go` — subcommand `swarmery memory consolidate --project <path> [--dry-run]` (usage text at lines 185-225).
- `plugins/core/commands/land.md:142-149` — step 6 gains: run the dry-run and paste its summary line into the landing report as `Memory consolidation: N closed / M total (dry-run)`.
- `tools/swarmery/docs/retro.md` — R10 paragraph. core `plugin.json` minor bump + marketplace version.

## Implementation Details
- Index line shape: `- [Title](file.md) — hook`. A line is **closed** when the hook matches `\b(DONE|MERGED|CLOSED|SHIPPED|RESOLVED|LIVE)\b` **and** does not match `\b(OPEN|open:|tail\s*=|impl open|awaits|OPEN:)\b`. Lines with both markers stay (they carry an open tail). Encode the two ambiguous shapes from this repo's index as fixtures: `MERGED … OPEN: flip …` (keep) and `FULLY CLOSED …; no open tail` (close).
- R10 fires when `len(MEMORY.md) > 6144` bytes **or** closed share > 0.5 with ≥10 index lines. `detail`: `index 8.1 KB, 28/53 lines closed (53%)`; `metricValue` = closed share. Dedup key `R10:<project>` follows `advisor.go:42-49`. Project roots come from the same resolver `internal/api/memory.go:8-12,147-152` uses for `auto-memory`.
- Consolidate plan: for each closed line, move `memory/<file>.md` → `memory/closed/<file>.md`, append `closed_at: <today>` and `status: closed` to its frontmatter, remove the line from `MEMORY.md`, append it to `memory/closed/INDEX.md`. Files referenced by `[[name]]` links from an open memory are **kept open** (dependency guard). Dry-run returns the plan as JSON; apply writes through the existing backup+atomic path and returns the backup id.
- The Memory page shows the dry-run table (title, hook, reason) and an Apply button that posts `dry_run=0`; disabled until a dry-run ran this page load.
- No LLM merge in this phase. Duplicate detection beyond exact closed markers is deferred (README risks).

## Copy-paste Agent Prompt
```
Repo /Volumes/Work/swarmery. Worktree + branch feat/memory-p3-consolidation off main (after
Phase 2 merged). Read first: CLAUDE.md, tools/swarmery/internal/advisor/advisor.go (lines 30-60,
120-150), internal/advisor/rules.go (R7 and R9 as templates), internal/api/memory.go,
internal/api/routes.go, web/src/pages/Memory.tsx, plugins/core/commands/land.md lines 130-165,
tools/swarmery/docs/retro.md. Fixture for tests: copy the shape of
~/.claude/projects/-Volumes-Work-swarmery/memory/MEMORY.md into testdata with neutral titles.

Tasks:
1. internal/memconsolidate: ParseIndex, IsClosed (regexes above), Plan (with the [[link]] guard),
   Apply (moves + frontmatter + INDEX.md). Table tests incl. the two ambiguous fixtures and the
   link guard.
2. advisor R10 per Implementation Details; test fires/doesn't on three fixture indexes.
3. API: POST /api/memory/consolidate with dry_run; backup before apply; fenced to auto-memory
   roots. Handler tests: dry-run is read-only (dir hash unchanged), apply creates backup + moves.
4. CLI: swarmery memory consolidate --project <path> [--dry-run]; prints the plan table.
5. Memory.tsx panel; `cd web && npm run build` must pass (tsc included). Never run prettier in web/.
6. land.md step 6 line; docs; core minor bump + marketplace version. Conventional commits,
   explicit paths, PR to main.

Verify:
  go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/memconsolidate/ ./internal/advisor/ ./internal/api/
  npm --prefix /Volumes/Work/swarmery/tools/swarmery/web run build
  bash /Volumes/Work/swarmery/scripts/scan-flavor.sh
  /Volumes/Work/swarmery/tools/swarmery/swarmery memory consolidate --project /Volumes/Work/swarmery --dry-run

TICK CONTRACT: the platform renders this doc live. Flip Status: to In progress at start. The
moment a task's verification passes, edit THIS phase doc (the path the execution contract gave
you) and flip the matching Acceptance Criteria box - [ ] → - [x], one edit per task, never
batched. When the last box is ticked, fill ## Completion Report (what shipped, commits,
verification output, deviations, Blocked calls, Delegation cost, and the one-sentence
"What would have made this cheaper"; ≤50 lines).

Report back: PR URL, go test + npm build tails, the real dry-run table for this repo.
```

## Dependencies
Phase 2 (shares `cmd/swarmery/main.go` edits and the prune/maintenance shape).

## Acceptance Criteria
- [x] `go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/memconsolidate/` green, including both ambiguous fixtures and the `[[link]]` guard.
- [x] R10 registered and `go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/advisor/ -run R10` green; `docs/retro.md` documents it.
- [x] `POST /api/memory/consolidate` dry-run leaves the directory hash unchanged and apply creates a backup — `go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/api/ -run Consolidate` green.
- [x] The built binary's `memory consolidate --dry-run` against this repo prints a plan whose closed count is pasted into the Completion Report.
- [x] `npm --prefix /Volumes/Work/swarmery/tools/swarmery/web run build` passes with the Memory page panel.
- [x] `land.md` step 6 updated; core `plugin.json` minor bumped; marketplace version matches; `scan-flavor.sh` `✓ clean`.

## Notes
The harness loads `MEMORY.md` as the index and topic files on demand, so moving closed files
out of `memory/` (not just out of the index) is what removes them from recall candidates.

## Completion Report

**Status: shipped, 6/6 criteria. Commit `d70d2b2` on `swarm/plan-530`.**

### What shipped
- `internal/memconsolidate/consolidate.go` — index parser, closed/open classifier, `BuildPlan` (dry-run) and `Apply`. The `[[link]]` dependency guard iterates to a **fixed point**, so an entry held back for any reason also protects its own link targets.
- `internal/advisor/rules_memory.go` — **R10**, fires at `>6144` bytes or `>0.5` closed share with ≥10 lines; `detail` carries the measured values. Registered, self-checking, documented in `docs/retro.md`.
- `internal/api/memory.go` — `POST /api/memory/consolidate?path=&dry_run=`, fenced by path **equality** against a registered auto-memory root (after `Clean` + `EvalSymlinks`), backup before any mutation.
- `cmd/swarmery/main.go` — `swarmery memory consolidate --project <path> [--yes] [--dry-run]`.
- `web/src/pages/Memory.tsx` — dry-run table → Apply, plus `migrations/0071` and `land.md` step 6. Core 3.4.0 → **3.5.0**.

### Two design decisions the plan did not anticipate
1. **The plan's regex had dead branches.** `\b(OPEN|open:|tail\s*=|...)\b` — a trailing `\b` cannot hold after `:` or `=`, so the `open:`, `OPEN:` and `tail\s*=` alternatives never matched anything real, and every `SHIPPED …; tail = …` line would have been wrongly closed. Four such lines exist in the live index. Each alternative is now anchored only where an anchor holds; `tail:` and a counted-phrase rule (`N deferrals open`) were added for two more live shapes. **Reviewer-ratified as an executor-corrected defect in the plan text, not scope drift.** Live classification went 18 → **16** closed as a result.
2. **Planning is the default everywhere.** The CLI shipped with apply as its default — one missing flag between planning and moving a user's memory. Now `--yes` is required, `--dry-run --yes` is refused rather than resolved, and the API keeps its existing "a malformed parameter must never mean apply" stance.

### Data-safety work forced by review (this code rewrites irreplaceable, un-versioned files)
- **Critical, caught in review:** `Apply` renamed over an existing `closed/<file>.md`, and that destination was never in the backup set. Scenario: a memory is consolidated, the harness (which cannot see `closed/`) later recreates the same name, it closes again — and the original was destroyed with no copy anywhere. Now refused at three gates, with the destination added to the backup set.
- The index rewrite dropped lines **by ordinal** against a re-read file; a concurrent harness edit shifted every ordinal and would delete an **open** memory's line. Now each line is matched verbatim and a mismatch **aborts** with `MEMORY.md` byte-identical. This race is not hypothetical — `MEMORY.md` was edited on disk by the harness during the fix session.
- Migration 0071's safety comment was false: `PRAGMA foreign_keys` is a no-op inside `migrate.go`'s transaction, so `DROP TABLE recommendations` would have fired `ON DELETE SET NULL` over live `agent_change_proposals` rows. Now captures and restores that column, with a test that fails against the old shape.
- Partial-apply now reports its backup id and moved list instead of discarding them; `os.Lstat` replaces `os.Stat`; `INDEX.md`/`index.md` are reserved names.

### Verification (controller-run, reconciled tree)
```
go test ./internal/memconsolidate/ ./internal/api/ ./internal/advisor/ ./internal/store/ ./cmd/swarmery/ -count=1
  ok memconsolidate 0.466s | api 67.918s | advisor 5.553s | store 6.241s | cmd/swarmery 3.450s
go vet ./... ; go build ./...    -> clean
npm --prefix tools/swarmery/web run build -> ✓ built in 317ms
scan-flavor.sh -> clean ; core + marketplace both 3.5.0
```
**Live dry-run against this repo** (`index 8.3 KB, 16/55 lines closed (29%)`): 8 would move, 10 held back by the `[[link]]` guard. R10 fires here on the byte trigger, not the share trigger.
**Read-only proof, run twice by the controller:** 57-file `shasum` snapshot of `~/.claude/projects/-Volumes-Work-swarmery/memory/` before and after the live dry-run — `diff` exit **0** both times. Apply never ran outside `t.TempDir()`.

### Deviations
- Migration **0071**, not 0069/0070 (reserved by Phases 4–5). Confirmed NEEDED: `0063` pins `kind` to a CHECK list that lacks `memory`, so the advisor pass would have failed outright on R10's first finding.
- `ReasonMissingFile` reworded (constant name kept — tests and operator habit reference it).

### DEFERRED
- The `base_hash` guard on the Memory page's confirm dialog (the server re-plans on apply, so the reviewed count can go stale). Reviewer agreed the deferral is correct: the data-loss half is closed by the verbatim-line abort; what remains is a stale count. Needs a plan-DTO hash, client round-trip, query param, 409 path and TS types — 4 files, 2 languages.
- `glossary.ts` / `concepts.md` still say "R1–R9" (outside this phase's file list).
- `openTailPhraseRe` is an allowlist of observed shapes; `4 deferrals still open`, `tail — deploy` (em dash) and `follow-up open` still classify closed. Documented in the package doc.

### Blocked calls
- The isolation guard refused `git -C` against the controller worktree for every executor in this phase; all three wrote files directly and the controller ran all git operations. The first executor was force-isolated to a pre-Phase-1 base and wrote to the controller tree directly rather than to its own sandbox.
- The first executor hit the 120-turn limit mid-task and was resumed via SendMessage with a narrowed budget.
- `tools/swarmery/web/node_modules` was **not** lent into this worktree as the run contract promised, so `npm run build` could not run. The controller symlinked it from the main checkout — a read-only borrow, not an install, and it does not mutate the shared tree.
- One controller-side code edit: the final `strings.EqualFold` one-liner (case-insensitive-filesystem variant of the reserved-name guard). Delegating a fourth agent for a two-token change with the exact fix already written out cost more than the work; recorded here rather than hidden.

### Delegation cost
- `@core:implementation-agent` (implement) — 20m15s + 9m00s resume, 516,822 tokens, 201 tool uses.
- `@core:code-reviewer` (review 1) — 7m07s, 139,140 tokens, 32 tool uses.
- `@core:implementation-agent` (fix round 1, 8 findings) — 14m59s, 174,442 tokens, 101 tool uses.
- `@core:code-reviewer` (re-review 1) — 5m14s, 106,135 tokens, 20 tool uses.
- `@core:implementation-agent` (fix round 2, 3 P3s) — 7m01s, 90,033 tokens, 40 tool uses.
- `@core:code-reviewer` (re-review 2, resumed same agent) — 1m18s, 123,794 tokens, 9 tool uses.

### What would have made this cheaper
Stating in the phase doc that this code rewrites irreplaceable un-versioned files — so plan-before-apply, no-clobber and verbatim-line matching were requirements rather than review findings — would have collapsed two fix rounds into the first implementation.
