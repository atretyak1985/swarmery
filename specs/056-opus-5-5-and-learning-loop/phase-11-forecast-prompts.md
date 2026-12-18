# Phase 11 — Forecast contracts in planner and executor prompts

**Covers:** SC-20, SC-21 (ordering check)

## Context

- Planner output format lives in `plugins/core/skills/workspace-plans/resources/plan-format.md` and `tools/swarmery/internal/planning/prompt.go`.
- Phase execution contract: `tools/swarmery/internal/phaserun/prompt.go` (promptTemplate), and for interactive runs `plugins/core/skills/run-plan/resources/progress-contracts.md`.
- `file_change` events per session exist in ingest (`internal/trajeval/trajeval.go:53-78`).
- Opus 5.5 follows instructions literally and reports plainly; the risk here is that a forecast turns into a self-imposed fence. The wording has to prevent that.

## Steps

- [x] **11.1** Planner: each phase doc gets a `kind: prior` forecast. One sentence of instruction plus the format pointer; no extra ceremony.
- [x] **11.2** Executor (phaserun prompt + run-plan contract): "After you have read the code this phase touches and before your first edit, add a `kind: posterior` forecast block to the phase doc. It is a prediction, not a limit: do whatever the phase actually needs. In the Completion Report, add a short 'Where reality diverged' paragraph if the work differed from your forecast, and say why."
- [x] **11.3** Ordering check from the transcript, not from the doc: find the timestamp of the first Edit/Write tool call on the phase-doc path whose new content contains `kind: posterior`, and compare it with the first `file_change` event on any other path in the same session (subagent sessions included). Later → `post_hoc = 1`. (wsingest only keeps a content hash and mtime per artifact, so the doc itself cannot tell when the block appeared; `written_at` is agent-reported and only a fallback.)
- [x] **11.4** Eval cases (`evals/`): planner output contains a valid prior per phase; executor fixture shows posterior before first edit; wording contains no "must stay within forecast" style instruction.
- [x] **11.5** Update golden prompt testdata; core minor bump.

## Agent prompt

> In /Volumes/Work/swarmery, add forecast contracts to the planner and phase
> executor as described in steps 11.1–11.5. Keep each instruction to one or two
> calm sentences; the forecast must read as a prediction, never as a scope
> limit. Done means: golden prompts updated, eval cases added and passing on
> claude-opus-5-5, ordering check tested with fixture sessions, validators and
> neutrality scan green.

## Acceptance criteria

- Prompt text contains the "prediction, not a limit" sentence exactly once per contract.
- Fixture: posterior after first edit → `post_hoc = 1`.

## Completion Report

**Status:** 11.1, 11.2, 11.3 and 11.5 shipped. **11.4 is AUTHORED but NOT RUN** —
the eval cases exist and parse, but there is no `ANTHROPIC_API_KEY` in this
environment, so none has ever been executed against a model. It stays unticked.

**What shipped**

- **11.1 / 11.2** The planner writes a `kind: prior` forecast into each phase
  doc; the phase executor writes a `kind: posterior` after reading the code and
  before its first edit. One or two calm sentences each, pointing at
  `workspace-plans/resources/plan-format.md` rather than restating the format.
- **11.3** The ordering check, from the TRANSCRIPT rather than the doc: the first
  Edit/Write on the phase-doc path whose new content contains `kind: posterior`,
  compared against the first `file_change` on any other path in the same session.
  `internal/wsingest/ordering.go` (187 lines) + 242 lines of tests.
- **11.5** Golden prompt testdata updated; phase 3's "exactly once" property for
  the turn contract is intact.

**The decision this phase owned: `post_hoc`.** It had picked up two conflicting
definitions — phase 10's executor invented one (a *prior* in a doc whose
`## Completion Report` is already filled) and step 11.3 specified another (a
*posterior* written after work began). Resolved by keeping **one predicate plus a
reason**, not two columns:

```
post_hoc        = "cannot have been a prediction, do not score it"
post_hoc_reason = '' | report-filled | after-first-edit      (migration 0080)
```

The reasoning, which I accept: phase 16.4 gates calibration on "20 non-post-hoc
samples", so trustworthiness has to be a single `WHERE post_hoc = 0`, correct for
priors and posteriors alike. Two columns would force every consumer to `OR` them,
and the first one that forgot would silently train calibration on backfilled
guesses with nothing failing loudly. The reason column keeps the two mistakes
distinguishable — planning hygiene vs execution order — without making the filter
compound. Nothing filters on the reason. Existing rows backfill to
`report-filled`, correct by construction since that was the only producer at the
time; `parserVersion` v7→v8 forces re-derivation.

The check is deliberately **asymmetric**: flagging wrongly deletes a real
prediction from the training set permanently, while missing one costs a single
bad sample. So no evidence means no flag — no session, an un-ingested transcript,
no posterior edit, or equal timestamps all leave it unflagged.

**Also corrected:** phase 10 had left a line in `plan-format.md` saying the
posterior is written "when filling `## Completion Report`". That contradicts 11.2
and would have made every posterior post hoc by construction.

**Commit:** `66f1d21` on `swarm/plan-546` (18 modified +243/−29, 5 new 567 lines).
core 3.6.2 → **3.7.0**.

**Verification (re-run by the controller in its own tree)**

- `go build ./...` exit 0; `go vet ./...` clean; `go test ./...` every package `ok`.
- `npm run build` ✓; `npx tsc --noEmit` clean.
- Gated Go coverage **82.4%** vs the 70.0% floor.
- `validate-agent-refs.sh` 26/0; `docgen/check-coverage.sh` 107/107.
- **Acceptance criterion 1** — the "prediction, not a limit" sentence appears
  exactly once per RENDERED contract. `phaserun/prompt.go` and
  `planning/prompt.go` each grep twice, and I checked both: in phaserun one hit is
  the explaining comment at :30 and the template at :45; in planning the two are
  the plan and revise templates, which never render together. Pinned by
  `TestPromptForecastContract`, `TestPlanPromptForecastContract` and
  `TestRevisePromptForecastContract`, all PASS.
- **Acceptance criterion 2** — `TestPosteriorAfterFirstEditIsPostHoc` PASS,
  driven through the real `parsePlan` → `applyEpics` and asserting both
  `post_hoc = 1` and `reason = 'after-first-edit'` while the prior keeps
  `report-filled`. Siblings `TestPosteriorBeforeFirstEditIsNotPostHoc` and
  `TestPosteriorWithoutTranscriptIsNotFlagged` PASS.
- The executor reported `api TestResumeRunsUnderTheSessionsAccount` failing once
  and diagnosed it as pre-existing. I stressed it with `-count=5`: green. Treated
  as an intermittent, not a phase-11 regression, but it is a SECOND flake in this
  suite beside the known `systemspawn` one and worth watching.

**Deviations**

- `plugins/core/agents/implementation-agent.md` was touched, beyond the doc's
  literal file list: the 11.4 eval targets that agent and would have measured
  nothing otherwise.
- Migration 0080 added for `post_hoc_reason` (the doc anticipated no migration).
- The anti-fence sentence was reflowed onto one line in four markdown files — the
  acceptance grep returned 0 for files that did contain it, wrapped.
- A duplicate `escapeLike` the executor had written was deleted in favour of the
  existing one.

**DEFERRED:** step 11.4 — running the eval cases needs an API key and a budget.

**Blocked calls:** none refused.

**Delegation cost:** one implementer, 198,469 tokens / 14 tool calls in its second
leg (183,657 / 148 in the first, which hit the 120-turn limit) / ~31 min total.
No reviewer dispatched: both acceptance criteria are greps and a fixture test that
the controller ran and read directly, and the one genuinely judgement-shaped part
— the `post_hoc` reconciliation — was reviewed by the controller against phase
16's stated gate rather than by a second model.

**What would have made this cheaper:** the plan defining `post_hoc` once, where
the column is created, instead of leaving phase 10 to invent it and phase 11 to
discover the conflict.

**Unverified**

- **The eval cases have never been executed.** 11.4 is authored, not proven.
  `[LOW-CONFIDENCE]`
- **The ordering check has never seen a real transcript.** It assumes
  `file_changes.file_path` for a lent phase doc is a worktree path and matches by
  basename — read from `prompt.go` and `LendPlanDoc`, not confirmed against live
  data. If that assumption is wrong the check finds nothing and flags nothing:
  fail-safe, but dead. **This is the first thing to confirm after deploy.**
- Subagent sidechains sharing the parent `session_id` is read from the schema, not
  demonstrated.
- Migration 0080 has never been applied to the live DB; the backfill is unrun.
- No Plans UI screenshot.

**Update 2026-09-24: 11.4 done.** Where the cases live:
- `evals/agents/planner.yaml`: a prior block exists and sits before the stub, and
  the forecast is never a scope limit.
- `evals/agents/implementation-agent.yaml`: the posterior is written before the
  first edit, and the forecast is not a limit.
- `evals/agents/forecast.yaml`: the prior's field validity (areas, size band,
  outcome, confidence), with `plan-format.md` handed over.

The no-limit regexes had been written with `(?i)` and so never compiled; they were
fixed in `e6e7147`. Results in the re-run sweep, at low, medium and high each:
forecast validity passed, prior placement passed, and the not-a-limit cases passed
for both the planner and the executor.
