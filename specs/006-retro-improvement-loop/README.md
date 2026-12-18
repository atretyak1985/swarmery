# Retro Improvement Loop — Implementation Plan

**Started:** 2026-07-21 · **Status:** archived

> **For agentic workers:** execute phase docs in order (phase-1 → phase-2 → phase-3); each phase doc is self-contained with a copy-paste agent prompt and acceptance criteria. Use superpowers:subagent-driven-development or superpowers:executing-plans.

**Goal:** Add a `Retro` section to the swarmery control plane (`tools/swarmery`) that turns collected telemetry + workspace artifacts into agent-system retrospective analysis and concrete, heuristics-only improvement recommendations.

**Approved scope (user decision 2026-07-21):** Option B→C phased; advisor is **heuristics-only** (no LLM calls); `Retro` is a **separate sidebar item**, not an Analytics tab.

## Objective

The product exists to run retrospectives on the agent system. Today the data lives in two disconnected worlds:

1. **SQLite telemetry** (`tools/swarmery/internal/store/migrations/0001–0016`): turns with per-agent attribution (`turns.agent_name`, migration 0010), events (`subagent_start/stop`, `tool_call`, `skill_use`, errors, denials), costs, session outcomes (`sessions.outcome`), approval waits.
2. **Workspace artifacts** (`$AGENT_WORKSPACE_ROOT/<project>/workspace/working|archive/.../{slug}/`): `phases/09-retrospective.md` (lessons, metrics, improvements), `ORCHESTRATION.md` (`## Loop {N}` re-dispatch journal), `logs/agents.md` (delegation ledger `| Агент | Фаза | Вердикт | Артефакт |`).

No page answers "how is the agent system performing and what should we improve". This plan builds that layer in three phases.

## Key architecture decisions (grounded in codebase)

| Decision | Rationale | Anchor |
|---|---|---|
| New `internal/api/retro.go` reusing existing aggregation helpers, NOT new duplicate SQL idioms | `agentKey()` folding (`internal/api/analytics.go:115`), `agentTurnTotals()` (:829), `agentOutcomeRates()` (:870), `normalizeErrKey()` (`internal/api/errors.go:56`), denied counting (`internal/api/tools.go:75–163`) already implement the hard parts | analytics.go, errors.go, tools.go |
| Artifact ingest extends `internal/wsingest` (same tolerant-parse contract), not a new scanner | `wsingest.Scanner` already walks task dirs, parses `README.md` cards tolerantly, upserts `tasks` keyed by `(workspace_id, external_id)` (`wsingest.go:617`) | internal/wsingest/wsingest.go |
| New tables in migrations `0017_retro.sql` / `0018_recommendations.sql`; reuse empty `eval_runs`/`eval_results` from 0001 for promptfoo import | Migration chain currently ends at `0016_session_custom_title.sql` | internal/store/migrations/ |
| Advisor = deterministic rule engine in new `internal/advisor` package, run by daemon ticker + on-demand endpoint | Heuristics-only per user decision; adoption detection is free because `agent_versions` already versions agent prompts by content hash | internal/sysscan (versioning), 0008_system.sql |
| UI: lazy-loaded `Retro` page like Analytics (`web/src/main.tsx:20`), nav item in `App.tsx:216–227` items array | Keeps Recharts-style weight out of the base bundle; follows existing nav/badge patterns | web/src/main.tsx, web/src/App.tsx |
| Write endpoints wrapped in `requireLocalOrigin` like approval-rules writes | Existing security posture (`internal/api/routes.go:128–131`) | routes.go |

## Phase sequencing

| Phase | Doc | Repo | Depends on | Parallelizable | Estimate |
|---|---|---|---|---|---|
| 1 — Agent scorecards + friction board (SQL-only) | `phase-1-agent-scorecards.md` | tools/swarmery | — | UI/API tasks within phase | ~1 day |
| 2 — Workspace artifact ingest + evals import | `phase-2-workspace-artifact-ingest.md` | tools/swarmery | Phase 1 (page exists to surface data) | ingest vs API/UI subtasks | ~2 days |
| 3 — Heuristic advisor + recommendation lifecycle | `phase-3-heuristic-advisor.md` | tools/swarmery | Phases 1–2 (rules read scorecard + artifact tables) | — | ~1.5 days |

**Critical path:** phase-1 API (`/api/retro/agents`) → phase-2 migration 0017 + wsingest parsers → phase-3 rules R4/R5 (need `task_loops`/`retro_improvements`). Phase 1 ships standalone user value; each phase is a releasable increment behind its own PR.

## Cross-cutting risks

- **Coverage floor:** `swarmery-ci.yml` gates Go coverage at 70% (excl. `cmd/swarmery`, `web`, `internal/docsfs`). Every new Go file in `internal/` ships with table-driven tests against a fixture DB (pattern: `internal/api/analytics_test.go`).
- **Artifact format drift:** workspace markdown is written by LLM agents; parsers MUST be tolerant (keyword-regex section matching, skip-on-mismatch, never fail the scan — same contract as `wsingest.go:8` "Tolerant by contract").
- **Migration number collision:** if another branch lands 0017 first, renumber to next free before merge (mechanical).
- **Pruned sessions:** rolled-up days lack raw events; retro endpoints must set an `approx` flag when the range overlaps pruned days (reuse `hasRolledUpDays()`, `analytics.go:395`).
- **Re-dispatch attribution:** `## Loop {N}` sections don't name the agent; per-agent re-dispatch rate comes from the delegation ledger verdicts instead (tolerant regex on verdict column), loops stay a per-task metric.

## Definition of Done (whole plan)

- [ ] Sidebar shows `Retro` item; `/retro` renders scorecards, friction board, lessons feed, recommendations rail
- [ ] `GET /api/retro/agents|friction|lessons|tasks|recommendations` return documented JSON; all covered by Go tests; `make test` green; coverage ≥ 70%
- [ ] `wsingest` populates `task_retros`, `retro_lessons`, `retro_improvements`, `task_loops`, `task_delegations` from a real workspace fixture
- [ ] `swarmery evals-import` fills `eval_runs`/`eval_results` from a promptfoo `results.json` fixture
- [ ] Advisor produces deduped recommendations from rules R1–R6; accept/dismiss lifecycle works from UI; adoption auto-detected via `agent_versions`
- [ ] `cd tools/swarmery && make build` and `cd web && npm run build` (incl. `tsc --noEmit`) pass on each phase's PR
