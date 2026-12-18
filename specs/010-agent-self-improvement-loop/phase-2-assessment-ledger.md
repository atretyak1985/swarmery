# Phase 2 — Assessment ledger (tech-lead evaluates subagents; retro consumes it)

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/assessment-ledger` (worktree from fresh `main`) · **Depends on:** nothing (∥ with phase 1) · **Estimate:** 0.5–1 d

## Objective

Tech-lead records a structured first-person assessment of every subagent delegation; the retrospective must cite it; the control plane ingests it into `task_delegations`. This is the rewriter's primary evidence (user requirement from brainstorming).

## Design

### 2a. Prompt contracts (`plugins/core`)

**`plugins/core/agents/tech-lead.md`** — Delegation Patterns item 5 (line 219) becomes:

```
5. Append one row to `{task-id}/logs/agents.md` after each delegation:
   `agent | phase | verdict | loops | quality | mistakes | artifact path`
   - loops: re-dispatch rounds for THIS delegation (0 = accepted first try)
   - quality: your 1–5 score of the work product (5 = accepted as-is, exemplary;
     3 = accepted after corrections; 1 = unusable, re-dispatched)
   - mistakes: concrete observed mistakes, comma-separated ("ignored AC#3",
     "3× write-before-read", "heredoc broke bash"); `-` if none.
   Score honestly — these rows feed the fleet's self-improvement loop; a
   flattering 5 with real mistakes poisons the training signal.
```

Also update the line-52 mention ("delegation log lives at `{task-id}/logs/agents.md`") to name the 7-cell format.

**`plugins/core/agents/retrospective-agent.md`** — add to its mandatory inputs: read `{task-id}/logs/agents.md`; the "What Didn't Go Well" and "Improvement Recommendations" sections MUST cite per-agent `quality`/`mistakes` rows as evidence (`Agent: @X — quality 2, "ignored AC#3" → recommend sharpening acceptance-criteria echo in brief`). Constraint at line 18 (writes only the retro artifact, never agent definitions) stays verbatim.

**Semver:** `plugins/core/.claude-plugin/plugin.json` `2.1.0 → 2.2.0`; `.claude-plugin/marketplace.json` `metadata.version` follows core (repo convention, CLAUDE.md).

### 2b. Eval contract (`evals/`)

Add a promptfoo case for tech-lead (read `evals/promptfooconfig.yaml` + `evals/prompts/` for the house pattern): scenario "delegation completed, log the ledger row", assert with `regex` that the output row has 7 pipe-separated cells and cell 5 matches `^[1-5]$`. Convention per repo CLAUDE.md: hard contracts use `contains`/`regex`. Evals are NOT in CI — run locally once (`npx promptfoo@latest eval`), needs `ANTHROPIC_API_KEY`.

### 2c. Ingestion (`tools/swarmery`)

**Migration `internal/store/migrations/0020_delegation_assessment.sql`:**

```sql
-- 7-cell assessment ledger (tech-lead ≥ core 2.2.0):
--   agent | phase | verdict | loops | quality | mistakes | artifact
ALTER TABLE task_delegations ADD COLUMN loops    INTEGER;
ALTER TABLE task_delegations ADD COLUMN quality  INTEGER;  -- 1..5, NULL = legacy row
ALTER TABLE task_delegations ADD COLUMN mistakes TEXT;
```

**`internal/wsingest/artifacts.go`** — `delegation` struct (line 369) gains `loops, quality *int; mistakes string`. `parseLedger` (line 386): after `tableCells`, branch on `len(cells) >= 7` → new layout `agent|phase|verdict|loops|quality|mistakes|artifact` (artifact = cells[6]; loops/quality via `strconv.Atoi`, out-of-range quality (<1 or >5) → nil; `mistakes` of `-`/empty → ""); `len(cells) >= 4` → legacy layout unchanged. Header-row skip must also recognize the new header (`first == "агент" || first == "agent"` already covers it). `applyDelegations` (line 413) inserts the three new columns.

## Copy-paste agent prompt

```
Repo /Volumes/Work/swarmery, worktree branch feat/assessment-ledger from fresh main
(git fetch origin && git worktree add ../swarmery-p2 origin/main -b feat/assessment-ledger).
Work only inside the worktree.

Read first:
- plugins/core/agents/tech-lead.md lines 45-60 and 200-235 (ledger contract + delegation patterns)
- plugins/core/agents/retrospective-agent.md (whole file, it is short; note the line-18 constraint)
- tools/swarmery/internal/wsingest/artifacts.go lines 360-435 (delegation/parseLedger/applyDelegations)
- tools/swarmery/internal/store/migrations/0018_retro.sql lines 50-70 (task_delegations)
- tools/swarmery/internal/store/migrate.go (how migrations register — follow the pattern for 0020)
- evals/promptfooconfig.yaml + evals/prompts/ (house eval pattern)
- workspace plan: phase-2-assessment-ledger.md (this file) — prompt texts and SQL are normative

Tasks (TDD for Go, commit after each green step):
1. Go first (independent of prompt wording): add fixture tests in internal/wsingest for parseLedger —
   (a) existing 4-cell fixture rows still parse identically (pin current behavior BEFORE touching code);
   (b) 7-cell rows fill loops/quality/mistakes; (c) malformed 7-cell (quality "high", loops "-") →
   nil ints, row still ingested; (d) mixed 4- and 7-cell rows in one doc. Run
   cd tools/swarmery && go test ./internal/wsingest — expect FAIL on (b)-(d).
2. Migration 0020 exactly as in the design; parseLedger/applyDelegations per design. Tests green.
   go test ./internal/store ./internal/wsingest. Commit "feat(swarmery): ingest 7-cell assessment ledger (migration 0020)".
3. tech-lead.md: replace item 5 with the design text verbatim; update the line-52 mention. Commit
   "feat(core): assessment ledger contract in tech-lead".
4. retrospective-agent.md: add the mandatory ledger input + citation requirement per design; do not
   touch the line-18 constraint. Commit "feat(core): retrospective cites ledger assessments".
5. Bump plugins/core/.claude-plugin/plugin.json to 2.2.0 and marketplace metadata.version to match.
   Validate: node -e "JSON.parse(require('fs').readFileSync('plugins/core/.claude-plugin/plugin.json'))"
   and same for .claude-plugin/marketplace.json. Commit "chore(core): 2.2.0 — assessment ledger".
6. Add the promptfoo regex case per design 2b. Do NOT run the eval suite unless ANTHROPIC_API_KEY is
   already exported in the environment; if absent, note it in the report instead. Commit "test(evals): tech-lead 7-cell ledger contract".
7. Gates: cd tools/swarmery && make test; bash /Volumes/Work/swarmery/scripts/scan-flavor.sh → "✓ clean"
   (run from repo root of the WORKTREE); find plugins -name '*.md' unchanged except the two agents.

Brief hygiene: return findings as text; Read before Edit; never retry a policy-blocked command verbatim;
no heredocs with embedded quotes — use the Write tool.

Report back: commit SHAs, go test tails, scan-flavor output, and whether the eval ran.
```

## Acceptance criteria

- [ ] Pinning test proves 4-cell parsing byte-identical before/after; 7-cell fixtures fill `loops/quality/mistakes`; malformed cells degrade to NULL without dropping the row.
- [ ] Migration 0020 applies cleanly on a fresh DB and on a DB with existing 0019 data (`go test ./internal/store`).
- [ ] tech-lead.md and retrospective-agent.md updated; frontmatter untouched (CI rule: name/description in first 15 lines); `scan-flavor.sh` ✓ clean.
- [ ] core 2.2.0 + marketplace version bumped; both JSONs parse.
- [ ] promptfoo case exists asserting 7 cells + quality `^[1-5]$`.
- [ ] PR opened against `main`; no edits outside `plugins/core`, `evals`, `tools/swarmery/internal/{store,wsingest}`, `.claude-plugin/marketplace.json`.
