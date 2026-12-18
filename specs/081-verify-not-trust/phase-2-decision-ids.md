# Phase 2 — Decision IDs D-n/SC-n, phase_decisions, costToChange
Status: Done
**Covers:** SC-3
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/vnt-2-decision-ids` · **Depends on:** — · **Estimate:** M (1–2 days)
**Verify:** normal
**Review:** on
**Model:** opus
**Effort:** high

## Goal

Every interview decision becomes a stable, machine-readable ID. The planner marks each question `costToChange: cheap|expensive` with a `costReason`; the dashboard lets the operator flip it before PROCEED; at PROCEED every question (answered or skipped) is written as `D-n` into `## Decisions` of `plan/README.md`, skipped expensive ones as `undecided`. A new `phase_decisions` table stores them (and, from phase 10, stop-trigger decisions). A phase doc may declare `**Depends on decisions:** D-n`; phasegate refuses to start it while any listed D-n is undecided and expensive, linking the question. Spec criteria already have SC-n (`spec_criteria` table).

## Files to Create

- `tools/swarmery/internal/store/migrations/NNNN_phase_decisions.sql` — `phase_decisions(id, workspace_task_id, decision_id TEXT 'D-3', source TEXT CHECK(source IN ('interview','stop','review')), question_id, question, cost TEXT CHECK(cost IN ('cheap','expensive')), cost_reason, status TEXT CHECK(status IN ('decided','undecided','recommended')), answer, option_ids_json, phase_id NULL, created_at, decided_at)`; unique `(workspace_task_id, decision_id)`.
- `tools/swarmery/internal/wsingest/decisions.go`, `decisions_test.go` — parse `## Decisions` lines `- **D-3** (expensive, undecided) — <question> → <answer|undecided> (reason: …)` and `**Depends on decisions:** D-1, D-3` header lines; upsert into `phase_decisions`; `fixtures/decisions/{basic.md, undecided.md}`.
- `tools/swarmery/internal/phasegate/decisions.go`, `decisions_test.go` — `HoldsForDecisions(phaseID) (hold bool, reason string)`.
- `tools/swarmery/web/src/pages/planning/CostBadge.tsx` + test — badge «cheap/expensive to change» with a toggle that PATCHes the stored question.

## Files to Modify

- `tools/swarmery/internal/planning/protocol.go` — `PlanningQuestion` gains `CostToChange string` + `CostReason string` (validate ∈ {cheap, expensive}; missing → `cheap` with lint `question_cost_missing`).
- `tools/swarmery/internal/planning/prompt.go` — PHASE A rule 3 requires `costToChange` + `costReason`; PHASE B rule: write `## Decisions` into README with one `D-n` per question in interview order, skipped cheap = recommended option + «(без відповіді, рекомендований)», skipped expensive = `undecided`; phase docs that depend on a D-n carry `**Depends on decisions:**`.
- `tools/swarmery/internal/planning/service.go` — PROCEED path: persist every turn's decision row (source `interview`) before the planner runs; `PATCH /api/planning/sessions/{id}/turns/{seq}/cost` toggles cost on an unanswered or answered question.
- `tools/swarmery/internal/api/routes.go`, `api/planning.go` — the PATCH route + `GET /api/epics/{taskId}/decisions`.
- `tools/swarmery/internal/phasegate/phasegate.go` — compose the new hold into the existing gate order (after deps-unmerged, before model gate); hold detail `decision-undecided: D-3 (<question>)`.
- `tools/swarmery/web/src/pages/plans/*` — phase card shows «waits on D-3» hold with a link to the planning session turn (inline in the centre column, never an overlay drawer).
- `plugins/core/agents/planner.md` — the interactive planner writes the same `## Decisions` section and `Depends on decisions` header (so run-plan plans get IDs too).
- `plugins/core/.claude-plugin/plugin.json`, `.claude-plugin/marketplace.json` — bump.

## Implementation Details

- Numbering: `D-n` is the question sequence (`planning_turns.seq`) for interview decisions; stop-trigger decisions (phase 10) continue the sequence from `MAX(n)+1` per task.
- wsingest is the source of truth for README-born rows; API-born rows (toggle, phase 10 answers) write the DB first and append to the doc; the next scan must not duplicate (upsert on `(workspace_task_id, decision_id)`).
- Legacy plans without `## Decisions` produce zero rows and no lint.
- Migration number allocated at landing (plan-format rule).

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery — isolated worktree, branch feat/vnt-2-decision-ids from main. Go module tools/swarmery; web in tools/swarmery/web. Paths relative to the worktree root.

Read first: CLAUDE.md; tools/swarmery/internal/planning/{protocol.go,prompt.go,service.go}; tools/swarmery/internal/phasegate/phasegate.go and consumers.go; tools/swarmery/internal/wsingest/epics.go (header parsing) and spec_criteria handling; tools/swarmery/internal/store/migrations/0106_phase_reviews.sql (migration style); tools/swarmery/web/src/pages/PlanningMode.tsx; plugins/core/agents/planner.md.

Tasks:
1. Migration NNNN_phase_decisions.sql (schema in the phase doc) + store accessors; number it as the next free migration at the time you rebase for landing.
2. protocol.go: CostToChange + CostReason on PlanningQuestion with validation; prompt.go: require them in PHASE A and the ## Decisions output in PHASE B; add a golden test that the rendered prompt contains both rules.
3. service.go: on PROCEED persist one phase_decisions row per turn (answered → decided; unanswered cheap → recommended; unanswered expensive → undecided); add PATCH /api/planning/sessions/{id}/turns/{seq}/cost and GET /api/epics/{taskId}/decisions.
4. wsingest/decisions.go: parse ## Decisions and **Depends on decisions:**; upsert; fixtures + tests, including an idempotency test (two scans → same rows).
5. phasegate/decisions.go: HoldsForDecisions; wire into the gate order; tests for decided/undecided/cheap-undecided (cheap never holds).
6. Web: CostBadge with toggle in PlanningMode; phase card hold text «waits on D-n» linking to the planning turn; vitest for both. Follow the glossary/i18n rules of web/ (uk + en strings; never run prettier, biome only).
7. planner.md: interactive planner writes ## Decisions and Depends on decisions the same way.
8. Bump core plugin.json + marketplace metadata.version.

Verify:
- cd tools/swarmery && go test ./internal/planning/... ./internal/wsingest/... ./internal/phasegate/... ./internal/api/... -timeout 30m
- cd tools/swarmery/web && npm run build
- cd tools/swarmery/web && npm test
- bash scripts/scan-flavor.sh
- bash scripts/validate-agent-refs.sh

TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy in your root) and flip the matching Acceptance Criteria box immediately, one edit per task. Write a `kind: posterior` Forecast block before your first code edit. When the last executable box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines).

Report back with commits, test output, migration number, core version. End with PHASE DONE or PHASE BLOCKED: <reason>.
```

## Dependencies

None. Phases 10, 12, 19 consume `phase_decisions`.

## Acceptance Criteria

- [x] Migration `NNNN_phase_decisions.sql` applies on a fresh and on a copied live DB (`go test ./internal/store/...`)
- [x] `PlanningQuestion` validates `costToChange`; prompt golden test shows the PHASE A/B rules
- [x] PROCEED persists one row per turn with the right status for answered / skipped-cheap / skipped-expensive (service test)
- [x] `PATCH …/turns/{seq}/cost` flips cost and is reflected by `GET /api/epics/{taskId}/decisions`
- [x] wsingest parses `## Decisions` and `**Depends on decisions:**` from fixtures idempotently
- [x] phasegate holds a phase whose listed D-n is undecided+expensive with detail `decision-undecided: D-n (…)`; cheap undecided never holds
- [x] Web: CostBadge toggle and phase-card hold render inline; `npm test` and `npm run build` green
- [x] `planner.md` writes `## Decisions` + `Depends on decisions`; core version bumped in both manifests
- [x] [LAND] PR for feat/vnt-2-decision-ids merged into main

## Notes

- Stop-trigger decisions (source `stop`) are phase 10; the review-incomplete decision (source `review`) is phase 9 — both reuse this table and the `D-n` sequence.
- Do not touch `internal/decide` or the `decisions` table (that is the routing decide-engine, unrelated).

## Forecast

```yaml
kind: prior
written_at: 2026-10-21T20:30:00Z
areas: [tools/swarmery/internal/planning, tools/swarmery/internal/wsingest, tools/swarmery/internal/phasegate, tools/swarmery/internal/store/migrations, tools/swarmery/web/src/pages/planning]
files: [tools/swarmery/internal/planning/protocol.go, tools/swarmery/internal/planning/service.go, tools/swarmery/internal/phasegate/phasegate.go, tools/swarmery/internal/wsingest/decisions.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["phasegate order change breaks gate_order_test", "README ## Decisions parsing collides with the plan table parser"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-10-22T06:45:00Z
areas: [tools/swarmery/internal/store/migrations, tools/swarmery/internal/store, tools/swarmery/internal/planning, tools/swarmery/internal/wsingest, tools/swarmery/internal/phasegate, tools/swarmery/internal/phaserun, tools/swarmery/internal/api, tools/swarmery/web/src/pages/planning, tools/swarmery/web/src/pages/plans, plugins/core]
files: [tools/swarmery/internal/store/migrations/0120_phase_decisions.sql, tools/swarmery/internal/store/decisions.go, tools/swarmery/internal/planning/protocol.go, tools/swarmery/internal/planning/prompt.go, tools/swarmery/internal/planning/decisions.go, tools/swarmery/internal/wsingest/decisions.go, tools/swarmery/internal/wsingest/epics.go, tools/swarmery/internal/phasegate/decisions.go, tools/swarmery/internal/phaserun/service.go, tools/swarmery/internal/api/planning.go, tools/swarmery/internal/api/epics.go, tools/swarmery/web/src/pages/planning/CostBadge.tsx, tools/swarmery/web/src/pages/plans/PhaseCard.tsx, plugins/core/agents/planner.md]
size_band: L
duration_band: 2h-4h
outcome: done
risks: ["PROCEED runs before the plan dir (and so the workspace task id) exists — rows must key on planning_session_id and be adopted by wsingest once the plan is scanned", "phasegate is documented PURE (no DB) and is a completion gate, while the start gates live in phaserun.StartWith with the model gate BEFORE deps — the hold has to be a pure evaluator in phasegate wired into phaserun after deps-unmerged, not 'before model gate'", "PhaseUpsertSQL has a fixed 17-arg shape pinned by three migration tests — decision deps go in a separate doc-owned UPDATE", "lingui extract --clean rewrites every catalog; uk strings must be filled or catalog.test fails"]
confidence: 0.55
```

## Completion Report

**What shipped.** Each interview question now gets a stable decision id `D-n` (n = the question's turn number). The planner gives every question a `costToChange` (cheap|expensive) and a `costReason`; a missing or unknown value is read as cheap, with lint `question_cost_missing` / `question_cost_invalid`. PROCEED (plan mode) writes one `phase_decisions` row per turn before the planner resumes: answered → `decided`, skipped cheap → `recommended` with "<option> (без відповіді, рекомендований)", skipped expensive → `undecided`. Those lines are passed to the planner in the PROCEED message, so the README `## Decisions` section matches what is stored. wsingest parses `## Decisions` and `**Depends on decisions:**`. It first moves the PROCEED rows (stored under the planning session) onto the workspace task once the plan is indexed, then upserts on `(workspace_task_id, decision_id)`. A phase run is refused with 409 `decision-undecided`, detail `decision-undecided: D-3 (<question>)`, while a decision it depends on is undecided and expensive. The phase card shows «waits on D-n» inline, linking to the planning turn, where CostBadge flips the cost.

**Files / commits** (branch `swarm/phase-42797`):
- `b6365b45` store: `internal/store/migrations/0120_phase_decisions.sql` (table + `epic_phases.decision_deps`), `internal/store/decisions.go`, `migrate_0120_test.go`. **Migration number: 0120.**
- `68e28825` wsingest: `internal/wsingest/decisions.go` (+ test, fixtures `testdata/decisions/{basic,undecided}.md`), `epics.go` (parserVersion v11, wiring).
- `fb251364` planning: `protocol.go`, `prompt.go`, `decisions.go` (`recordDecisions`, `SetTurnCost`, README line rewrite), `state.go` (Proceed, `planningSessionId` on the DTO), golden regenerated, `decisions_test.go`.
- `8e2b7e56` gate/api: `internal/phasegate/decisions.go` (pure `HoldsForDecisions`), `internal/phaserun/decisions.go` + StartWith wiring, `api/planning.go` (PATCH `/api/planning/sessions/{id}/turns/{seq}/cost`, GET `/api/epics/{taskId}/decisions`), `api/epics.go` (`decisionHold` on phases), `runconflict.go`/`phaserun.go` (409 code), `api/phase_decisions_test.go`.
- `02ce63d7` web: `pages/planning/CostBadge.tsx` (+ test), `PlanningMode.tsx` (badge on the current question, a `?planningSession=&turn=` linked-decision panel inline), `plans/PhaseCard.tsx` (`DecisionHoldNote`, + test), `Plans.tsx`, `api.ts`, `api/types.ts`, mock, en/uk catalogs.
- `e602839d` core: `planner.md`, `workspace-plans/resources/plan-format.md` (`## Decisions` section), **core 3.16.0 → 3.17.0** in `plugin.json` and the `marketplace.json` metadata, `site/{,uk/}index.html` REST-route count 262 → 264 (`apply-counts.sh`).

**Verification:** `go test ./internal/store/...` ok · `./internal/planning/...` ok · `./internal/wsingest/...` ok · `./internal/phasegate/...` ok · `./internal/api/... -timeout 30m` ok (195 s) · `./internal/phaserun/...` ok when run with `SWARMERY_ROUTE_PHASERUN`/`SWARMERY_ROUTE_POLICY` unset (see deviations). `npm run build` ✓ built. `npm test`: 109 files / 1157 tests passed. `scan-flavor.sh`: ✓ clean. `validate-agent-refs.sh`: checked=26 problems=0. `check-coverage.sh`: problems=0. gofmt clean; `go vet` ok on all touched packages.

**Where reality diverged.**
- PROCEED runs before any workspace task exists, so its rows are keyed by `planning_session_id` (a second UNIQUE). wsingest moves them onto the task when the wizard's `plan_dir` is scanned. The prior forecast did not anticipate this.
- `phasegate` is a pure completion gate, and the start-gate order lives in `phaserun.StartWith`, where the model gate runs *before* the deps gates. So `phasegate.HoldsForDecisions(deps, decisions)` is pure (signature differs from the doc's `(phaseID)`), the DB read is `phaserun.DecisionHold`, and the hold is checked right after deps-unmerged. "Before the model gate" cannot hold without reordering the model ladder. Force does not lift the hold.
- `decision_deps` is written by its own UPDATE, not `PhaseUpsertSQL`, because three migration tests pin that statement's 17 arguments.
- Revise-mode PROCEED records no decisions (its plan already has its own D-n).
- A toggle after the plan exists rewrites the README line, so the next scan keeps the operator's cost.
- A listed D-n with no row does not hold.
- Rows are never pruned when a line is removed from the README.
- Five phaserun model tests fail in this executor only because the daemon's `SWARMERY_ROUTE_PHASERUN` env leaks in and routes to haiku. They pass with it unset. This is not caused by this change.

**Deferrals:** stop/review decision sources (phases 9/10) only have the schema here. The linked-decision panel shows only when the link's session is the project's newest wizard; an older session's turn is not shown (no history overlay, per the inline-only preference).

**Blocked calls:** none. **Delegation cost:** none — no subagents. **What would have made this cheaper:** a phase doc that knew PROCEED has no task id yet, and that the start-gate order lives in phaserun rather than phasegate.
