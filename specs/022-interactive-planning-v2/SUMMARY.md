# Interactive Planning v2 — Summary

**Status: shipped.** 6/6 phases, 34/34 acceptance criteria, 2026-07-27. Branch
`feat/interactive-planning-v2` (22 commits off `dev`, HEAD `af99d43`), worktree
`/Volumes/Work/swarmery-worktrees/interactive-planning-v2`. Awaiting merge into `dev`.

## What shipped

**Part 1 — the Planning page became a Fusion-style interactive wizard.** The planner
agent researches the repo, then asks exactly one structured question per turn (2–4
options with descriptions/pros/cons + "Other"), rebuilding a running plan after every
answer. Visible per-turn AI reasoning, a Q&A history drawer, refinement instructions,
and "proceed" → the plan lands in the private workspace via the existing `PLAN SAVED:`
contract. Under the hood: a fenced-JSON reply protocol with a repairing parser
(`internal/planning/protocol.go`), durable `planning_sessions`/`planning_turns` state
(migration 0034), `answer`/`refine`/`proceed` endpoints over the factored `claude -r`
resume spawn, and a full two-pane wizard UI with raw-text fallback.

**Part 2 — Plans decoupled from Board, phases run directly.** The activate-phase→board
path is deleted (legacy chips stay readable). A plan phase now executes straight from
its doc: new `internal/phaserun` service runs headless claude in an isolated worktree
(no `tasks` row), with a three-path dependency gate, Cancel, boot-time HealStale, and
run state on `epic_phases`. The Plans UI grew Run/Retry/Cancel controls, a live
`Running · elapsed` chip with session link, and a 5s reconcile poll.

## Per-phase

| # | Phase | Commits | Highlights |
|---|-------|---------|-----------|
| 1 | Protocol, prompt & migration | `8389dbc` `439c567` `b2ec34f` (+2 fixes) | ParseTurn + 3-strategy JSON repair; wizard prompt; migration 0034 |
| 2 | State machine & API | `5a93e40` `4c94510` `9f9f208` `2c7301c` | durable lifecycle, OnSessionTurns, endpoints, TOCTOU hardening |
| 3 | Wizard UI | `f59bcfe` `b5d84cf` `27f48df` `44512aa` `658a7e1` | QuestionCard/RunningPlanPanel/HistoryDrawer/RefineModal; Activate deleted |
| 4 | Decouple Plans↔Board | `0f6b05b` `d9eff9e` `8346e25` | activate route/UI removed, 404-tested; legacy chips kept |
| 5 | Phase-run backend | `699f21d` `bbe458c` `caaf999` | phaserun service + deps gate + API + wiring; coverage 87.4% |
| 6 | Phase-run UI | `f67b147` `af99d43` | Run/Cancel/chips/session link; four states verified in browser |

## Verification

- `make test` (vet + full suite): 38 packages green at HEAD; coverage floor ≥70% holds.
- `npm run build` (tsc + vite): clean; `make build` embeds the SPA.
- Mock UI pass (Playwright, `VITE_MOCK=1`): all four run states render.

## Execution notes

- Executors: the "Enhance task planning…" session drove phases 1–4 and started 5; it
  stalled twice (15:28, 17:30) — the supervising session picked up and finished 5–6.
- The live tick-contract (checkboxes + `Status:` markers in these docs) was introduced
  mid-plan and drove the dashboard's real-time progress from phase 2 onward.
- Gotcha: web mock mode is `VITE_MOCK=1`, not `=true`.

## Follow-ups

1. Merge `feat/interactive-planning-v2` → `dev`: expected conflicts in
   `internal/api/epics.go` and `web/src/{pages/Plans.tsx,api/types.ts}` — dev carries
   docStatus/docUpdatedAt/completionReport + summary modal, the branch carries run
   fields + run controls; keep both sides.
2. `make install`, then live smoke of a real phase run (Run button → worktree →
   checkbox ticks → done) — skipped pre-merge because the deployed daemon predates
   phaserun.

