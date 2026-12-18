# Retro follow-ups: six small fixes from plan 546's retro and reviews

**Started:** 2026-09-24 · **Status:** archived

## Objective

Six self-contained code fixes found by the `opus-5-5-and-learning-loop`
retrospective and the 2026-09-24 reviews. Each phase is code-only and can reach
`done` without a deploy, hardware or a date. That is also why this plan exists
now: `learning-loop-evaluation` step 1.2 needs 3 comparable real phase runs per
effort level. So three phases run at `medium` and three at `high` (see the
Effort column).

## Key decisions

- **Every phase is independent**, so all six can run in parallel. Each runs in its
  own worktree, on branch `swarm/phase-<id>`. Merging is a separate, operator-gated
  step.
- **Forecasts are written up front** (a `kind: prior` block in each doc). They feed
  the learning loop and count toward `learning-loop-evaluation` phase 4.
- **Paths are real and cited per phase.** Sources:
  - `tools/swarmery/cmd/swarmery/main.go` (`defaultProjectsRoots`, `--notify-events`);
  - `tools/swarmery/internal/lessons/generate.go` (the `running` insert);
  - `tools/swarmery/internal/dispatch/service.go` (`runPlaybook`'s lend/return defer);
  - `.github/workflows/ci.yml` (the `agent-evals` job);
  - `tools/swarmery/internal/api/epics.go` (`runEventsOrEmpty`).

## Phase sequencing

| # | Phase | Doc | Depends on | Effort |
|---|---|---|---|---|
| 1 | CI compiles every eval regex assertion | `phase-1-ci-compile-eval-regexes.md` | — | medium |
| 2 | API test: DTO slices encode as [] never null | `phase-2-no-null-dto-slices.md` | — | high |
| 3 | Recover lesson_generations stuck in running after a restart | `phase-3-recover-stuck-lesson-generations.md` | — | medium |
| 4 | Notify run_needs_operator by default | `phase-4-notify-run-needs-operator-default.md` | — | high |
| 5 | Dispatch returns its lent plan doc when an orphaned run is adopted | `phase-5-dispatch-return-doc-on-adopt.md` | — | high |
| 6 | CLI backfill/recost read every account's projects root | `phase-6-cli-default-projects-roots-auto.md` | — | medium |

**Critical path:** none. The phases are parallel.

## Risks

- **Phase 5 may find that dispatch has no adopt path at all.** Then the phase
  grows to M/L; the executor reports that instead of improvising.
- **Parallel branches touch `cmd/swarmery/main.go`** (phases 3, 4 and 6), so the
  PRs are merged one at a time.

## Definition of Done

All six phases are ticked, each with a Completion Report carrying test output,
and each branch has a PR.
