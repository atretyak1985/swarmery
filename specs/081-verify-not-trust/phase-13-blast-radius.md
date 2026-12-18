# Phase 13 — Blast radius in the planner
Status: Done
**Covers:** SC-14
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/vnt-13-blast-radius` · **Depends on:** 1 · **Estimate:** S (half a day)
**Verify:** off
**Review:** on

## Goal

Before a phase runs, the planner knows who calls what the phase changes (D10). No new tool: the planner's PHASE B gets a mandatory step — for each symbol/file in the phase's `Forecast.files`, run the existing `/impact` chain (Graft → Graphify → ripgrep sweep) and, when lsp-pack is enabled in the project, Serena `find_referencing_symbols` — and write a `Blast radius` entry into the phase doc's `## Risks` (≤ 20 callers listed with file:line; otherwise the count and the packages) plus `checked_callers` in the reviewer's `kind: review` block so the reviewer confirms it looked at them. Validation: for one phase of this plan the list matches Serena/IDE references.

## Files to Create

- `plugins/core/skills/workspace-plans/resources/blast-radius.md` — the procedure (impact chain, Serena when available, cap 20, the Risks line format `Blast radius: <N> callers in <pkgs> — <file:line, …>`), copied into planner prompts by reference.
- `tools/swarmery/testdata/fixtures/blast-radius/phase-with-risk.md` — fixture for the wsingest lint.

## Files to Modify

- `plugins/core/agents/planner.md` — PHASE B step «Blast radius» before writing `## Risks`; the phase doc template gains the line; the `kind: review` contract (code-reviewer.md) gains `checked_callers: [file:line…]` (from phase 1's field list — confirm it is parsed).
- `tools/swarmery/internal/planning/prompt.go` — the headless planner prompt includes the same step (the planner session has Bash and can run `/impact` via the skill's script path; when the chain is unavailable it writes `Blast radius: not computed — <reason>`).
- `tools/swarmery/internal/wsingest/lint.go` (or the plan lint location) — lint `blast_radius_missing` on a phase doc whose Forecast lists files but whose Risks has no `Blast radius:` line; shown on the phase, never enforced.
- `tools/swarmery/internal/phaserun/review.go` — the reviewer brief repeats the Blast radius line so `checked_callers` can be filled.
- `plugins/core/.claude-plugin/plugin.json`, `.claude-plugin/marketplace.json` — bump.

## Implementation Details

- `/impact` is a command (`plugins/core/commands/impact.md`); a headless planner cannot type slash commands, so `blast-radius.md` gives the equivalent shell: `graft callers <sym> --depth 2` when `<repo>/graft/.graph/wiring.json` exists, else `graphify query` when `graphify-out/graph.json` exists, always `rg -n "<sym>\b" --type go --type ts` as the sweep.
- Serena: `find_referencing_symbols` through MCP when `lsp-pack` is in the project's `enabledPlugins`; otherwise skip and say so.
- The cap of 20 is a display cap; the count is always exact for ripgrep and approximate (`≥`) for graph tools.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery — isolated worktree, branch feat/vnt-13-blast-radius from main (phase 1 merged). Go module tools/swarmery. Paths relative to the worktree root.

Read first: CLAUDE.md; plugins/core/commands/impact.md; plugins/core/agents/planner.md; plugins/core/agents/code-reviewer.md (kind: review field list); tools/swarmery/internal/planning/prompt.go; tools/swarmery/internal/wsingest (where plan lints like forecast lint are produced); plugins/lsp-pack/README.md.

Tasks:
1. Write plugins/core/skills/workspace-plans/resources/blast-radius.md with the procedure and the exact Risks line format; reference it from planner.md's PHASE B and from plan-format.md.
2. planning/prompt.go: add the Blast radius step to the headless planner prompt (golden test).
3. wsingest lint blast_radius_missing (fixture + test); surfaced on the phase like the forecast lints.
4. review.go: reviewer brief repeats the Blast radius line; confirm mdfence parses checked_callers (add a fixture case if phase 1 missed it).
5. Validation on this plan: pick phase 9 of verify-not-trust (files: internal/phaserun/review.go); run the procedure (graft/graphify if present, else rg; Serena if lsp-pack is enabled in /Volumes/Work/swarmery/.claude/settings.json) and write the resulting Blast radius line into /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/21/verify-not-trust/plan/phase-9-second-round.md under ## Notes; paste the list and the Serena/IDE comparison into this phase's Completion Report.
6. Bump core plugin.json + marketplace metadata.version.

Verify:
- cd tools/swarmery && go test ./internal/planning/... ./internal/wsingest/... ./internal/phaserun/... ./internal/mdfence/...
- bash scripts/validate-agent-refs.sh
- bash scripts/scan-flavor.sh

TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy in your root) and flip the matching Acceptance Criteria box immediately, one edit per task. Write a `kind: posterior` Forecast block before your first code edit. When the last executable box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines).

Report back with commits, test output, the Blast radius line for phase 9 and the comparison. End with PHASE DONE or PHASE BLOCKED: <reason>.
```

## Dependencies

Phase 1 (`kind: review` field list). Independent of the critical path.

## Acceptance Criteria

- [x] `blast-radius.md` exists and is referenced by `planner.md` and `plan-format.md`
- [x] headless planner prompt contains the Blast radius step (golden test)
- [x] lint `blast_radius_missing` fires on the fixture and not on a doc with the line (test)
- [x] reviewer brief repeats the Blast radius line; `checked_callers` parses (test)
- [x] phase 9 of this plan carries a `Blast radius:` line produced by the procedure, and the Completion Report shows the callers list equals the Serena/IDE references (or names the delta)
- [x] core version bumped; `scan-flavor.sh` and `validate-agent-refs.sh` clean
- [x] [LAND] PR for feat/vnt-13-blast-radius merged into main

## Notes

- Read-only by design; no knowledge graph is built here (idea boundary) — graph tools are used only if the operator already maintains them.

## Forecast

```yaml
kind: prior
written_at: 2026-10-21T20:30:00Z
areas: [plugins/core/skills/workspace-plans, plugins/core/agents, tools/swarmery/internal/planning, tools/swarmery/internal/wsingest]
files: [plugins/core/skills/workspace-plans/resources/blast-radius.md, plugins/core/agents/planner.md, tools/swarmery/internal/planning/prompt.go]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["Serena unavailable in the executor's session; validation falls back to rg only"]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-10-22T19:20:00Z
areas: [plugins/core/skills/workspace-plans, plugins/core/agents, tools/swarmery/internal/planning, tools/swarmery/internal/wsingest, tools/swarmery/internal/api, tools/swarmery/internal/phaserun, tools/swarmery/internal/store, tools/swarmery/testdata/fixtures, .claude-plugin]
files: [plugins/core/skills/workspace-plans/resources/blast-radius.md, plugins/core/skills/workspace-plans/resources/plan-format.md, plugins/core/agents/planner.md, plugins/core/agents/code-reviewer.md, tools/swarmery/internal/planning/prompt.go, tools/swarmery/internal/wsingest/blastradius.go, tools/swarmery/internal/wsingest/epics.go, tools/swarmery/internal/api/epics.go, tools/swarmery/internal/phaserun/review.go, tools/swarmery/internal/store/migrations/0120_phase_blast_radius.sql]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["the lint needs the doc's Blast radius line in the read path: a new epic_phases column + parserVersion bump, whose migration number may collide with other in-flight phases at landing", "review.go is also rewritten by in-flight phase 9 — merge conflict in reviewPrompt", "the phase-9 doc lives outside this worktree: the Notes edit may be refused or overwritten by phase 9's own run copy-back", "Serena may not be activated for this repo in a headless session"]
confidence: 0.65
```

## Completion Report

**Shipped.** The planner now records who calls what a phase changes. `plugins/core/skills/workspace-plans/resources/blast-radius.md` holds the procedure: the `/impact` chain as shell (Graft, then Graphify, always rg), Serena when lsp-pack is enabled, a 20-caller display cap, and the `Blast radius:` line format. `planner.md`, `plan-format.md` (the template gains `## Risks`) and `SKILL.md` cite it. The headless planner prompt carries the step in both the plan and revise templates through one shared `blastRadiusStep` constant; the golden file is updated. `wsingest.ParseBlastRadius` stores the doc's own line, ignoring fenced and inline-code quotes, in `epic_phases.blast_radius` (migration `0120`, doc-owned, `parserVersion` v11). The Plans API appends `blast_radius_missing` to `forecastLints`, so the existing forecast panel shows it with no web change; it is advisory only. The reviewer brief gets a `BLAST RADIUS:` line between the title and the doc, and `reviewerRole` plus `code-reviewer.md` tell the reviewer to list the call sites it read in `checked_callers`. Core is bumped 3.17.0 → 3.18.0.

**Commits:** `46efcf4d` (procedure, planner, prompt) · `9f6a4f58` (lint, migration, API) · `adc103ed` (reviewer brief) · `c3d68ded` (sweep fix found by the validation) · `9dcde075` (bump).

**Validation, phase 9.** Phase 9's Forecast files are `review.go`, `incomplete.go` (new), `round2.go` (new) and `phasegate.go`. The symbols it changes are `reviewRun`, `recordReview`, `setReviewFixRound`, `startReviewFix`, `review`, `reviewPrompt` and `phasegate.Check`. There is no graft or graphify index in the repo. lsp-pack is enabled, but Serena's Go server did not start (`gopls` is not on its PATH), so I ran the same server's CLI (`~/go/bin/gopls references`) as the IDE reference. gopls found 25 callers outside the phase's own files, on main:
- `reviewRun`: phaserun/review_test.go:175, :233, :262
- `startReviewFix`: phaserun/service.go:1106
- `reviewPrompt`: phaserun/review_block_test.go:69 (this branch adds review_blast_radius_test.go:27 and :43)
- `recordReview`, `setReviewFixRound`, `review`: no callers outside the file
- `phasegate.Check`: api/epic_lifecycle.go:331, api/epics.go:884 (891 on this branch), phasediag/phasediag.go:385, phaserun/service.go:1954, phasegate_test.go:95, 120, 121, 122, 172, 193, 212, 222, 227, 237, 246, 270, 272, holds_plan_test.go:49, 50, 57

How the sweep compares with gopls:
- **review.go symbols:** the call-form sweep matches gopls exactly (5 callers). The plain `-w` sweep added 4 false hits: an unrelated `reviewRun` var at api/tasks_diff.go:209 and :214, and two `t.Fatalf` strings at review_test.go:177 and :235.
- **`phasegate.Check`:** a qualified-only sweep found 4 of the 20 and missed the 16 bare in-package test calls. After the fix in `c3d68ded` the sweep equals gopls plus 2 string literals in consumers_test.go:41 and :50, which belong to the source-scan test that pins every `Check` consumer.

The line written into phase-9's `## Notes`, with a per-file breakdown under it:
`Blast radius: 25 callers in internal/phaserun, internal/api, internal/phasediag, internal/phasegate — over 20, not listed (sources: rg, gopls; Serena down — gopls not on its PATH; …)`

**Verification.**
- The verify set plus `api` and `store`, which this phase touched: `planning` ok (143 s), `wsingest` ok (90 s), `mdfence` ok, `store` ok (173 s).
- In that run `phaserun` failed 5 tests and `api` failed 1 (`TestPhaseRun_OptionalBody_StartsRunAsBefore`), all with `RunSpec.Model = claude-haiku…`. The cause is environmental: the executor inherits the daemon's `SWARMERY_ROUTE_PHASERUN=active` and `SWARMERY_ROUTE_POLICY`, which turn on active routing for the test runs.
- With `env -u SWARMERY_ROUTE_PHASERUN -u SWARMERY_ROUTE_POLICY`: full `go test ./internal/phaserun/...` ok (817 s); the failing `api` test plus `TestListEpics` ok. Every other `api` test passed in the first run.
- `go vet` on all six packages: exit 0. `gofmt -l`: clean.
- `scan-flavor.sh`: ✓ clean. `validate-agent-refs.sh`: `checked=26 problems=0`. `check-plugin-versions.sh`: ✓ 3.18.0 = core. `check-coverage.sh`: `problems=0`. `apply-counts.sh --check`: exit 0. `check-migration-numbers.sh --base main`: ✓ 1 added, above 0119.

**Where reality diverged.** The prior said S and 30–90 min; the work came out M at about 2 h.
- The read path has no doc text, so the lint needed a stored column: a migration, a parser bump, and edits to three existing store tests that call the exact upsert with positional arguments.
- The phase-doc template had no `## Risks` section, so I added one. The lint accepts the line in any section of the doc's own text, so phase 9's line under `## Notes` counts.
- I also touched `code-reviewer.md`, `SKILL.md`, `api/epics.go` and the store tests, none of which were in Files to Modify.
- I named the lint code `blast_radius_missing` exactly as the criterion does, although the existing forecast lint codes use kebab-case.

**Deferrals and risks.**
- Phase 9 is mid-run (`Status: In progress`). Its run's copy-back may overwrite the Notes edit; re-paste the line above if it is gone.
- `review.go` and migration `0120` may conflict with in-flight phases at landing.
- Older plans will show `blast_radius_missing` on every phase whose forecast lists files. That is advisory.
- Found, not fixed (out of scope): the phaserun and api model tests read `SWARMERY_ROUTE_PHASERUN` and `SWARMERY_ROUTE_POLICY` from the live environment, so they fail inside any daemon-spawned executor. They should clear both with `t.Setenv`.

**Blocked calls:** none refused. Serena `get_symbols_overview` errored (language server not initialised).
**Delegation cost:** none (no subagents).
**What would have made this cheaper:** the plan naming that the API lint needs the line stored (a column), and `gopls` on Serena's PATH.
