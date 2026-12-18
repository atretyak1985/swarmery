# Phase 16 — Calibration, lesson verification, forgetting

**Covers:** SC-28, SC-29

## Context

A memory that only grows becomes noise. Hawkins' cortex keeps what keeps predicting well; swarmery keeps a lesson only while its area's surprise stays lower than before it existed. The advisor lifecycle already has adoption → verification (`internal/advisor/advisor.go`); lessons reuse it.

## Steps

- [x] **16.1** Lesson effectiveness: median surprise index of runs in the lesson's area in the N runs before activation vs after (min 5 each side); plus "relied on" rate from phase 15. Store per lesson.
- [x] **16.2** Retirement proposals (operator confirms, or auto-retire after 14 days without response): ineffective (no drop after ≥ 5 runs), stale (area churn since `activated_at` > configurable share of lines, via git), unused 60 days, superseded (merged).
- [x] **16.3** Advisor rule for the lesson store's own size (R10-style budget: active lessons per area, total).
- [x] **16.4** Calibration view: per agent / model / effort / project — area hit rate, band accuracy, outcome accuracy, confidence calibration curve; hidden below 20 non-post-hoc samples per group.
- [x] **16.5** Feed into the monthly `model-upgrade` routine: calibration and mean surprise by model/effort as one more comparison column (after phase 4 fixes the routine).
- [x] **16.6** Tests for effectiveness math, churn detection, sample-size gating.

## Agent prompt

> In /Volumes/Work/swarmery/tools/swarmery, add lesson verification and
> forgetting plus the calibration view, per steps 16.1–16.6, reusing the advisor
> lifecycle. Retirement is proposed, not silent, except the documented
> auto-retire after 14 days. Done means: tests pass, calibration view hides
> small groups, routine shows the new column, `make test` and `npm run build`
> green.

## Acceptance criteria

- [x] A lesson with no measured drop after 5 runs appears in the retirement queue.
- [x] Calibration groups under 20 samples are not rendered.

## Forecast

```yaml
kind: posterior
written_at: 2026-09-23T14:05:00Z
areas: [tools/swarmery/internal/lessons, tools/swarmery/internal/calibration, tools/swarmery/internal/advisor, tools/swarmery/internal/api, tools/swarmery/internal/store/migrations, tools/swarmery/internal/phaserun, tools/swarmery/cmd/swarmery, tools/swarmery/config/routines, tools/swarmery/web/src]
files: [tools/swarmery/internal/store/migrations/0086_lesson_verification.sql, tools/swarmery/internal/lessons/effectiveness.go, tools/swarmery/internal/lessons/retire.go, tools/swarmery/internal/calibration/calibration.go, tools/swarmery/internal/advisor/rules_lesson_budget.go, tools/swarmery/internal/api/lessons.go, tools/swarmery/internal/api/calibration.go, tools/swarmery/internal/api/routes.go, tools/swarmery/cmd/swarmery/main.go, tools/swarmery/config/routines/model-upgrade.json, tools/swarmery/web/src/pages/Lessons.tsx, tools/swarmery/web/src/api/lessons.ts]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["effort is not persisted per phase run today: needs a new epic_phases.run_effort column stamped at start, so historical runs group as unknown", "no agent is pinned for phase runs: agent grouping derives from turns and may be coarse", "docgen route counts must be regenerated for new REST routes", "stale churn needs a git baseline commit before activated_at; shallow or rewritten history degrades to unknown"]
confidence: 0.6
```

## Completion Report

All six steps and both acceptance criteria shipped in commit `c46eda5` on `swarm/plan-546` (built from `d554187`, reconciled 3-way onto `7848d65` with no conflicts).

**What shipped**
- **16.1 Effectiveness** (`internal/lessons/effectiveness.go`). Compares the median surprise index of up to 10 area runs before activation with up to 10 after. Needs at least 5 on each side; otherwise the value is null ("not enough data"). Post-hoc forecasts are excluded, and area matching reuses the injection matcher. The relied-on rate comes from `lesson_uses`. Results are stored in `lesson_effectiveness` (migration `0086`), and phase 15's `Effectiveness` ranking hook now reads them.
- **16.2 Retirement** (`internal/lessons/retire.go`). A daemon pass every 6 hours proposes retirement for one of four reasons, in priority order: ineffective (drop ≤ 0 after at least 5 runs), stale (git churn above 50% of the area's lines since activation), unused for 60 days, or superseded.
  - Proposals go into a `lesson_retirements` queue with at most one open per lesson.
  - **Confirm** retires the lesson with the proposal's `retire_reason`. **Keep** closes the proposal and blocks the same reason for 30 days.
  - A proposal left unanswered auto-retires after 14 days (`SWARMERY_LESSON_AUTO_RETIRE_DAYS`) and is logged.
  - The UI adds a "Proposed retirements" queue on the Lessons page, plus `GET /api/lessons/retirements`, `POST …/{id}/confirm` and `POST …/{id}/keep`.
- **16.3 Advisor rule R12** (`rules_lesson_budget.go`). Fires above 40 active lessons in total or above 8 per area. Registered as self-checking, with an `active_lessons` metric.
- **16.4 Calibration** (`internal/calibration`, `GET /api/calibration?by=agent|model|effort|project`, and a panel on the Lessons page). Reports area hit rate, band accuracy, outcome accuracy, mean surprise and confidence buckets. A group with fewer than 20 non-post-hoc samples is omitted from the server response; only `hiddenGroups`/`hiddenRuns` counts are returned. The UI re-checks the same rule.
- **16.5 Model-upgrade routine.** A new `swarmery calibration [--by] [--json]` command, and `config/routines/model-upgrade.json` gains a "calibration by model/effort" step and a fourth card question.
- **16.6 Tests.** Cover the effectiveness math, the retirement-pass lifecycle, churn detection, R12 and the sample-size gate.

**Verification (the controller re-ran everything)**
- `go build`, `go vet` and `go test ./...` all passed. Gated coverage is **82.8%**.
- `npm run build` ✓; `npm run lint` checked 219 files and found nothing.
- `apply-counts.sh --check` exit 0; the routine JSON parses.
- Acceptance: `TestNoDropAfterFiveRunsIsProposedIneffective` PASS, `TestCalibrationHidesGroupsUnderTwentySamples` (API) PASS and `TestBuildHidesGroupsUnderTheGate` PASS.

**Where reality diverged**
- Phase runs never stored their effort. A small edit to `phaserun/service.go` now records `epic_phases.run_effort` at run start. Older runs show as "unknown".
- 16.5 is a new routine step, not a new column inside `economics`.
- The docgen regeneration updated `site/index.html`.

**[LOW-CONFIDENCE]**
- The "agent" grouping is the most frequent `turns.agent_name` in the run, falling back to "main", because phase runs pass no `--agent`.
- "Superseded" is read as "a newer active lesson with the same `norm_title` exists".
- Ineffective requires a measured drop ≤ 0, so a lesson with too little data is never proposed.
- The stale check was tested only against a fake git.
- The calibration panel has not been viewed in a browser.

**Blocked calls:** 2 executor calls were refused by the worktree guard (`git -C` and a long heredoc edit) and redone without `-C` / with Edit.

**Delegation cost:** 1 implementer (255k tokens, 112 tool calls, ~17 min), plus 1 reviewer (see ledger).

**What would have made this cheaper:** phase 2 recording `run_effort` on the phase row when it pinned effort, so calibration by effort did not need a retrofit here.

**Review:** SHIP=YES, with 1 P2 that the controller fixed in `6a2d61e`. `autoRetire` retired the lesson *before* claiming its proposal, so an operator Keep that arrived after the pass had read its due list was overruled. The pass now claims the proposal first and skips it if the operator got there first. The regression test is `TestKeepDuringTheAutoRetirePassWins`, which uses a nil-by-default test seam. The reviewer also noted, without blocking, that areas are cut to 2 segments across all projects. That makes the before/after windows coarse, so "ineffective" proposals may be noisy until `learning.areaDepth` is set per project.
