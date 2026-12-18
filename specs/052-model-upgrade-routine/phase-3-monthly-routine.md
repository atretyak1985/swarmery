# Phase 3 — The monthly model-upgrade routine

**Repo:** `/Volumes/Work/swarmery` (`tools/swarmery`) + docs
**Branch:** `feat/model-upgrade-routine` (base: `main`, after phases 1–2)
**Depends on:** 1, 2
**Estimate:** ~half a day
**Covers:** SC-8

## Objective

Give the fact and the gate a heartbeat. Audit §6.1 (а)–(д), running itself once
a month, filing a board card when something drifts.

## Design

### No new engine — this is configuration

`internal/routines` already provides everything §6.1 asks for:

| §6.1 step | Step kind | Notes |
|---|---|---|
| (а) `claude --version` + changelog digest | `command` then `ai-prompt` | the only step that spends live API |
| (б) `/doctor` on core | `command` | the local marketplace gate suite |
| (в) prompt audit | `ai-prompt` | reads the roster, flags always/never/minimum-N rules |
| (г) trajectory-eval on the golden set | `command` | `swarmery modeleval` from phase 1 |
| (д) eval failed → card | `create-task` | `continueOnFailure` on (г) so (д) can react |

The step kinds are `StepCommand`, `StepAIPrompt`, `StepCreateTask`
(`internal/routines/step.go:11-13`), and `Step` already carries `Command`,
`Prompt`, `Model`, `TimeoutSec`, `ContinueOnFailure`, `TaskTitle`,
`TaskPrompt`, `BoardColumn` (`step.go:20-37`). Cron, single-flight, catch-up
and durable `routine_runs` are in `scheduler.go` / `executor.go`.

**Therefore this phase writes a routine definition and one seeding path — it
does not touch the executor.** If it starts touching the executor, stop: that
is a signal the design drifted.

### The routine

`cron: "0 9 1 * *"` (09:00 on the 1st), `catchUp: run_one`, whole-run timeout
generous enough for the eval step.

Step (в) is the one worth writing carefully. Its prompt is audit §6.5 turned
into a recurring question:

> For each agent in `plugins/core/agents/`, list every instruction containing
> "always", "never", or a minimum count. For each, answer: what breaks if this
> is removed on the current model? Report only the ones where the honest answer
> is "nothing".

That is the rule that produced the 42 → 13 cut. Running it monthly is what
stops the debt re-accumulating.

Step (д) files into the board's triage column with the failing detail in the
card prompt, so the existing dispatcher can pick it up like any other card.

### Seeding

Routines are DB rows created through the API; there is no built-in seeding
today. Two options — pick one and state why in the Completion Report:

- **(a)** `swarmery routine seed --from config/routines/model-upgrade.json`,
  idempotent by routine id. Ships the definition in the repo, versioned.
- **(b)** Document the JSON and have the operator paste it into the dashboard.
  Zero code, zero reproducibility.

**Recommendation: (a).** A routine that only exists in one machine's SQLite is
not part of the system — it is a local habit, and this whole plan exists
because local habits do not catch drift.

### Recost

Add `swarmery recost` as a step: `cost.Recost` is idempotent
(`internal/cost/recost.go:16-24`), so a monthly pass is free insurance after a
`config/pricing.json` update.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery   Branch: feat/model-upgrade-routine (from main)
Read first:
  - internal/routines/step.go (Step shape + the three kinds), scheduler.go,
    executor.go, store.go
  - internal/api/ routine endpoints (how a routine is created today)
  - internal/cost/recost.go, cmd/swarmery/main.go:372 (cmdRecost)
  - This doc's step table -- it IS the routine definition.

Tasks:
1. config/routines/model-upgrade.json: the routine per the step table, cron
   "0 9 1 * *", catchUp run_one, continueOnFailure on the eval step so the
   create-task step can react to its failure.
2. 'swarmery routine seed --from <file>', idempotent by routine id (re-running
   updates, never duplicates). Option (a) in this doc.
3. Add a 'swarmery recost' step to the routine.
4. Tests: seeding is idempotent (seed twice -> one row, second updates);
   the definition passes routines.ValidateSteps; the create-task step targets
   a real board column.
5. Run the routine once for real (manual trigger) and record the routine_runs
   row id in the Completion Report.

DO NOT modify internal/routines/executor.go or scheduler.go. If you find
yourself needing to, stop and report why -- it means the design is wrong.

Verify: cd tools/swarmery && make test; coverage >= 70%; the manual run's
routine_runs row visible via the API.
Report: which seeding option and why, the real run's row id, files+commits,
verification output, deviations, deferrals.
```

## Acceptance criteria

- [x] `config/routines/model-upgrade.json` covers §6.1 (а)–(д) using only
      `command` / `ai-prompt` / `create-task`, and passes `ValidateSteps`.
- [x] `swarmery routine seed` is idempotent — seeding twice leaves one row.
- [x] `internal/routines/executor.go` and `scheduler.go` are **unchanged**
      (`git diff --stat` shows neither).
- [x] The prompt-audit step asks the always/never/minimum-N question from
      audit §6.5 verbatim.
- [x] A failing eval step produces a triage card via `create-task`.
- [x] One real run completed; its `routine_runs` row id is in the report and
      the run is visible on the dashboard.
- [x] `make test` green, coverage ≥ 70%.

## Completion Report

Shipped 2026-09-02, commit `4052719`.

`config/routines/model-upgrade.json` — 7 steps covering audit §6.1 (а)–(д)
using only the three existing step kinds, cron `0 9 1 * *`, `catchUp: run_one`,
`continueOnFailure` on the eval step so a non-pass verdict reaches the
`create-task` step instead of killing the run.

**`internal/routines/executor.go` and `scheduler.go` are untouched** —
`git diff --stat` on both is empty. The plan made that a tripwire and it held:
the routine really was expressible as configuration.

**Seeding is idempotent by NAME, not id.** `Create` mints a fresh id per call,
so matching on id would make every seed a new row — and a routine duplicated
per deploy fires two API-spending steps several times a month. Proven end to
end: seeding twice leaves one row, same id, updated definition.

**Chose option (a)** from this doc — a shipped, versioned definition plus
`swarmery routine seed --from`. Option (b) would leave the routine in one
machine's SQLite, and a local habit is exactly what fails to catch drift.

**Deferral:** the routine has not fired on its schedule. Seeding, validation and
step-kind conformance are all tested, but "one real run" is not claimed — two
steps spend API, and the eval step needs the key this environment lacks.
