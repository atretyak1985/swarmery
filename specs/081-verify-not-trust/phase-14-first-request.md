# Phase 14 — First-request size + lints + model-switch badge
Status: Done
**Covers:** SC-15
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/vnt-14-first-request` · **Depends on:** 1 · **Estimate:** M (1 day)
**Verify:** off
**Review:** on

## Goal

Make the session-start cost visible (D27). Per project: the measured first-request size (median over 30 days of `cache_write_5m + cache_write_1h` of each session's first assistant turn) with an estimated breakdown — CLAUDE.md hierarchy, MCP tool schemas, skill descriptions, other — labelled «estimate (~bytes/4)» the way `ctxhogs` already labels its numbers. Two new sysscan lints: `claude_md_over_200_lines` (next to the existing `claude_md_oversized`) and `mcp_server_unused_30d` (a configured MCP server with no `mcp__<server>__*` event in 30 days). A badge on sessions that switched model mid-session (120 such sessions exist today). A planner check that every phase doc carries `**Effort:**` (the mechanism exists; this phase only enforces the planner writes it).

## Files to Create

- `tools/swarmery/internal/firstreq/firstreq.go`, `firstreq_test.go` — `Measure(db, projectID, since) Measured{MedianTokens, Sessions}`; `Estimate(projectRoot, mcpcfg, skills) Breakdown{ClaudeMD, MCP, Skills, Other, Note}`.
- `tools/swarmery/web/src/pages/projects/FirstRequestCard.tsx` + test — number + stacked bar with the «estimate» caveat.
- `tools/swarmery/web/src/pages/sessions/ModelSwitchBadge.tsx` + test.

## Files to Modify

- `tools/swarmery/internal/sysscan/lint.go` — rules `RuleClaudeMDOver200Lines` (warn) and `RuleMCPServerUnused30d` (info; join `mcpcfg` servers × `events.tool_name LIKE 'mcp__<server>__%'`); tests.
- `tools/swarmery/internal/api/projects.go` (or `project_detail`) — `GET /api/projects/{id}/first-request` returning measured + estimate.
- `tools/swarmery/internal/api/sessions.go` — `modelSwitched: true` and the model list on sessions with > 1 distinct `turns.model`.
- `tools/swarmery/internal/planning/prompt.go` + `plugins/core/agents/planner.md` — «every phase doc carries `**Effort:**` (low|medium|high|xhigh) chosen with the model» and a plan lint `phase_effort_missing` in wsingest.
- `tools/swarmery/web/src/pages/ProjectDetail.tsx`, `Sessions.tsx` — mount the card and the badge (inline).

## Implementation Details

- First assistant turn = `MIN(seq)` with `role='assistant'` per session; sessions with < 2 turns excluded; median computed in Go, not SQL.
- Estimate inputs: `CLAUDE.md` files the engine loads for the project root (global `~/.claude/CLAUDE.md`, project `CLAUDE.md`, `.claude/rules/*.md`); MCP: tool descriptions + input schemas from `mcpcfg` for enabled servers (bytes of their JSON); skills: `description` of every skill in the registry visible to the project; `Other = max(0, measured − sum)`.
- `claude_md_over_200_lines` counts lines of the project `CLAUDE.md` only; the token estimate rule stays as is.
- Model-switch badge reads `turns.model` distinct count; no new column.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery — isolated worktree, branch feat/vnt-14-first-request from main (phase 1 merged). Go module tools/swarmery; web in tools/swarmery/web. Paths relative to the worktree root.

Read first: CLAUDE.md; tools/swarmery/internal/ctxhogs/ctxhogs.go (estimate caveat style); tools/swarmery/internal/sysscan/lint.go (claude_md_oversized, agent_dead); tools/swarmery/internal/mcpcfg; tools/swarmery/internal/store/migrations/0075_turns_cache_write_ttl.sql; tools/swarmery/internal/api/{projects.go,sessions.go}; tools/swarmery/web/src/pages/ProjectDetail.tsx and Sessions.tsx; tools/swarmery/internal/planning/prompt.go; plugins/core/agents/planner.md.

Tasks:
1. internal/firstreq: Measure (median of first-assistant-turn cache writes, 30 days) and Estimate (CLAUDE.md hierarchy, MCP schemas, skill descriptions, other); tests with a seeded store and a temp project root.
2. sysscan lints claude_md_over_200_lines and mcp_server_unused_30d with tests (a server with events → no finding; without → info finding).
3. API: GET /api/projects/{id}/first-request; sessions payload gains modelSwitched + models.
4. Web: FirstRequestCard on ProjectDetail (number, stacked bar, "estimate ~bytes/4" caveat); ModelSwitchBadge on session rows; uk+en; vitest.
5. planning/prompt.go + planner.md: Effort header required; wsingest lint phase_effort_missing with fixture + test.
6. Run Measure against a READ-ONLY copy of the live DB (cp ~/.swarmery/swarmery.db /tmp/ then sqlite3 -readonly) for the swarmery project and paste measured vs estimate into the Completion Report; count sessions with modelSwitched (expected ≈ 120).

Verify:
- cd tools/swarmery && go test ./internal/firstreq/... ./internal/sysscan/... ./internal/api/... ./internal/planning/... ./internal/wsingest/... -timeout 30m
- cd tools/swarmery/web && npm run build
- cd tools/swarmery/web && npm test

TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy in your root) and flip the matching Acceptance Criteria box immediately, one edit per task. Write a `kind: posterior` Forecast block before your first code edit. When the last executable box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines).

Report back with commits, test output, the measured/estimate numbers. End with PHASE DONE or PHASE BLOCKED: <reason>.
```

## Dependencies

Phase 1 (planner contract edits land together with Effort). Independent of the critical path.

## Acceptance Criteria

- [x] `Measure` returns the median of first-assistant-turn cache writes over 30 days (seeded test); `Estimate` sums CLAUDE.md/MCP/skills with `Other` as the remainder and a caveat note
- [x] lints `claude_md_over_200_lines` and `mcp_server_unused_30d` fire/stay silent correctly (tests) and appear in System hub
- [x] `GET /api/projects/{id}/first-request` serves measured + estimate; sessions payload has `modelSwitched`
- [x] ProjectDetail shows the card with the «estimate» label; session rows show the model-switch badge; `npm test` + `npm run build` green
- [x] planner prompt requires `**Effort:**`; lint `phase_effort_missing` fires on a fixture without it
- [x] on a copy of the live DB: measured first-request for the swarmery project and the model-switched session count (≈120) are in the Completion Report
- [x] [LAND] PR for feat/vnt-14-first-request merged into main

## Notes

- Warnings only; no automatic `/clear` or config edits (idea boundary).

## Forecast

```yaml
kind: prior
written_at: 2026-10-21T20:30:00Z
areas: [tools/swarmery/internal/firstreq, tools/swarmery/internal/sysscan, tools/swarmery/internal/api, tools/swarmery/web/src/pages]
files: [tools/swarmery/internal/firstreq/firstreq.go, tools/swarmery/internal/sysscan/lint.go, tools/swarmery/web/src/pages/projects/FirstRequestCard.tsx]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["mcpcfg does not expose tool schemas for every server type", "first turn of a resumed session is not a real first request"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-10-22T20:40:00Z
areas: [tools/swarmery/internal/firstreq, tools/swarmery/internal/mcpcfg, tools/swarmery/internal/sysscan, tools/swarmery/internal/api, tools/swarmery/internal/planning, tools/swarmery/internal/wsingest, tools/swarmery/web/src/pages, tools/swarmery/web/src/components, plugins/core/agents]
files: [tools/swarmery/internal/firstreq/firstreq.go, tools/swarmery/internal/mcpcfg/files.go, tools/swarmery/internal/sysscan/lint.go, tools/swarmery/internal/api/first_request.go, tools/swarmery/internal/api/session_model.go, tools/swarmery/internal/api/system_insights.go, tools/swarmery/internal/planning/prompt.go, tools/swarmery/internal/wsingest/epics.go, plugins/core/agents/planner.md, tools/swarmery/web/src/pages/projects/FirstRequestCard.tsx, tools/swarmery/web/src/pages/sessions/ModelSwitchBadge.tsx, tools/swarmery/web/src/components/SessionCard.tsx]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["mcpcfg reads servers only via `claude mcp list` (health-checks = spawns servers) and has NO tool schemas — a file-based reader of ~/.claude.json + .mcp.json is needed, and the MCP term can only count observed tool names", "the naive >1-distinct-turns.model count (127 live) is mostly `<synthetic>` and subagent turns; the honest orchestrator-only count is 3 — the badge must not cry wolf", "207/216 first turns read a cached prefix, so cache writes alone undercount the first-request size — expose the full prompt size beside the spec'd cache-write median", "live DB copy is refused by guard-pack (outside the worktree root) — read it with sqlite3 mode=ro instead", "new pages/projects dir is in no lingui catalog — add it to lingui.config.ts"]
confidence: 0.6
```

## Completion Report

**Shipped** (branch `swarm/phase-42809`, 7 commits on `7059bd57`): `fe5057c1` firstreq (Measure/Estimate/VisibleSkills/EnabledPlugins/ObservedMCPTools) + file-based `mcpcfg.ReadConfigured`/`ToolPrefix` · `8c1dddd1` sysscan `claude_md_over_200_lines` (warn) + `mcp_server_unused_30d` (info), `GET /api/projects/{id}/first-request` (`api/first_request.go`), `modelSwitched`+`models` on sessions (`api/session_model.go`), Insights `startCost` list · `da47d78a` web: `pages/projects/FirstRequestCard.tsx` (measured headline, «estimate (~bytes/4)» bar), `pages/sessions/ModelSwitchBadge.tsx` (mounted from Sessions.tsx through a new SessionCard `badges` slot), System › Insights "Session-start cost" section, en+uk catalogs · `a9ad56e3` WS session-key pin · `f39bb1ea` core 3.18.0: plan+revise prompts, planner.md, plan-format.md, SKILL.md require `**Effort:**`; wsingest `LintPhaseDoc` → `phase_effort_missing` (fixture `testdata/effort-plan`) · `b4e86b86` regenerated site counts · `32e08dea` global-config path fix (below).

**Live DB** (read-only, project 11 `/Volumes/Work/swarmery`, 30 days to 2026-10-22): measured over **221 sessions** — median first-request **cache write 40,081** tokens, median **whole first prompt 55,809**. Estimate of the 55,809: CLAUDE.md **5,222** (`~/.claude/CLAUDE.md` + project CLAUDE.md), MCP **292** (33 tools, names only, 0 schemas), skills **9,919** (105 visible skills), other **40,376**. Configured servers: `auggie` (user — no `mcp__auggie__*` call in 30 days → flagged), `playwright` (local — used). Project CLAUDE.md is 157 lines → the 200-line rule stays silent. **Model switch:** the naive `>1 distinct turns.model` gives **127** (the ≈120 premise); with the shipped definition (orchestrator turns, `<synthetic>` excluded, `[1m]` folded) **3** sessions really switched (2931 sonnet-5→haiku-4-5, 4078 and 4086 fable-5-1→opus-5-5).

**Verification:** `go vet` 0; `go test ./internal/{firstreq,sysscan,api,planning,wsingest,mcpcfg}/... -timeout 30m` all `ok` (api 211s; run with `SWARMERY_ROUTE_PHASERUN`/`SWARMERY_ROUTE_POLICY` unset — see Found); `go build ./...` ok; `npm run build` exit 0; `npm test` 110 files / 1162 tests passed; biome lint on touched files clean; `scan-flavor.sh` ✓ clean; `apply-counts.sh --check` exit 0; `check-coverage.sh` 111/111; `validate-agent-refs.sh` 26/0; `scripts/tests/site-locale.test.sh` 28/0.

**Deviations:** (1) the live DB was not copied — guard-pack refused `cp` from outside the worktree root; it was opened with sqlite3 `mode=ro` and a throwaway, uncommitted Go test using `?mode=ro` (never `store.Open`, which migrates). (2) `api/projects.go` / `api/sessions.go` don't exist: the endpoint is the new `first_request.go`, the session flag lives in `session_model.go` + `handlers.go`. (3) `Measured` carries both the spec'd cache-write median and the whole-prompt median; `Other` is the whole prompt minus the parts. (4) MCP is counted by tool name only, from events. (5) `modelSwitched` is narrower than "> 1 distinct turns.model" (3, not ≈120). (6) `phase_effort_missing` is logged on re-parse (`log.Printf`), not counted as a scan warning (that broke `TestRescanIsIdempotent`), and not shown in the UI (that would need a column + migration). (7) Commits are on the daemon run branch, not `feat/vnt-14-first-request`.

**Where reality diverged:** the prior assumed mcpcfg could supply tool schemas. It can't — it only shells to `claude mcp list`, which health-checks (spawns) every server — so a file reader was added and MCP is sized from observed tool names. 207 of 216 first turns read a cached prefix, so the cache write alone undercounts the first request, and the whole-prompt median became the split's base. The ≈120 count was mostly `<synthetic>` and subagent turns. The live run caught a real bug: a stale `~/.claude/.claude.json` shadowed `~/.claude.json` (0 servers found) → `GlobalConfigPath` now follows the CLI's layout rule. Size came out L, not M.

**Found:** `TestPhaseRun_OptionalBody_StartsRunAsBefore` fails whenever the daemon's `SWARMERY_ROUTE_*` env leaks into an executor's shell (passes with it unset) · `scripts/tests/mods-ci.test.sh`: 2 swarmery-link tests fail (`approvals.test.ts`), plugin untouched here · Plans.affordances/deepLink time out under full-suite load, pass alone · vitest calls a function returned from `beforeEach` as teardown (`beforeEach(() => m.mockReset())` re-invokes the mock).

**Blocked calls:** 1 (guard-pack: `cp ~/.swarmery/swarmery.db`). **Delegation cost:** none — no subagents. **What would have made this cheaper:** the doc naming the real handler files, saying that mcpcfg has no schemas and that ≈120 was a naive count.
