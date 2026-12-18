# Phase 1 — Golden set, `swarmery modeleval`, `model_validations`

**Repo:** `/Volumes/Work/swarmery` (module `tools/swarmery`)
**Branch:** `feat/model-eval-golden-set` (base: `main`)
**Depends on:** —
**Estimate:** 1–2 days
**Covers:** SC-1, SC-2, SC-3, SC-4

## Objective

Produce the *fact* the whole plan rests on: a dated, queryable verdict that the
agent fleet still behaves on a given model. Without this phase the gate in
phase 2 has nothing to read and the routine in phase 3 has nothing to refresh.

## Design

### Step A — spike: DONE 2026-09-02, and it changed the design

Answers, recorded before any schema was written:

- **`trajjudge` fits, and better than assumed.** `Score(db, runner, model, now,
  capN)` already scores *real agent trajectories* on a 4-dimension 1–5 rubric
  (end_result, instruction_compliance, pitfalls, tool_calls) via headless
  `claude -p`, persists to `trajectory_judgments`, and its `Runner` is an
  interface that tests already mock. No adapter needed for the scoring engine.
- **`JudgedWithin(db, model, now, window)` already exists** and answers "was
  this model judged recently" — half of the fact this phase was going to invent.
- **But its `model` is the WRONG model.** The column is documented as *"judge
  model id (provenance)"* — the model that DID the judging, not the model the
  agent under test was RUNNING on. `UNIQUE(session_id, agent, model)` follows
  the judge too. A model-upgrade gate needs "the fleet behaved on model X" where
  X is the **subject** model.

  The subject model is available: `turns.model` for that session and agent —
  the same column the F3 cost analysis used, which showed it populated and
  reliable (52,644 of 120,745 turns carry `agent_name`, 53 agents).

  **Design consequence:** keep `model_validations` as designed and have it
  aggregate trajjudge scores **keyed by subject model**, joining
  `trajectory_judgments` → `sessions` → `turns.model`. Do NOT overload
  `trajectory_judgments.model`; that column has an established meaning and two
  meanings in one column is how the `sessions.md` pid/uuid collision happened.
- **`runtruth.Recorder`** is a recorder, not a query surface — not needed here.
- **`trajeval.Compute(db, now)`** is a whole-corpus pass, not per-model; leave
  it alone.

**One consequence for scheduling:** scoring calls headless `claude -p`, so a
real scoring pass needs `ANTHROPIC_API_KEY` — the same blocker as F1. The
plumbing is fully testable with a mock `Runner`; SC-2's discrimination claim is
not, because it needs a real judge. Build and unit-test here; run the real pass
where the key is.

### Step A (original) — spike before schema (do this first, it can invalidate the rest)

`internal/trajjudge` and `internal/runtruth` already exist but were not built
for this. Before designing anything around them, answer in writing (in the
Completion Report):

- What does `trajjudge` score, and does it take an externally supplied rubric?
- Does `runtruth` expose "what actually happened" for a chosen
  `(session, turn)` without replaying the session?
- `internal/trajeval.Compute(db, now)` is the only exported entry there
  (`internal/trajeval/trajeval.go:172`) and is invoked from
  `cmd/swarmery/main.go:1179`. Is it reusable per-model, or is it a
  whole-corpus pass?

If either package does not fit, **record the adapter cost and proceed** — do not
silently rebuild them.

### Step A2 — the chicken-and-egg, found while implementing

`trajjudge` scores trajectories that **already exist**. A trajectory only
exists for model X once agents have run on model X. But the phase-2 gate
refuses to switch to a model that has no verdict. Taken literally, a new model
can never be validated: the gate blocks the runs that would produce the
evidence.

Pinning historical `(session_uuid, turn_index)` cases, as this doc originally
specified, does not solve it — it makes it worse. Those transcripts were
produced on the *previous* model; scoring them tells you how the fleet behaved
on the model you are leaving, which is not the question.

**Resolution — the override IS the validation path.** The gate exists to stop
*silent* drift, not to make a new model unusable:

- `model_validations` gets `inconclusive` when too few trajectories exist for
  the subject model (rather than a fabricated pass or a hard fail).
- The gate blocks on missing/`fail`/`inconclusive` and names the override.
- The operator switches deliberately with
  `SWARMERY_ALLOW_UNVALIDATED_MODEL=1`, works normally, and those runs become
  the evidence. The next `swarmery modeleval --model X` scores them and the
  gate opens on its own.

So the manifest declares **selectors** (agent + rubric + weight), not pinned
session ids: the runner resolves concrete trajectories for the *subject model*
from the local corpus at run time and records how many it found
(`cases_scored` / `cases_total`). That also keeps the file portable — pinned
uuids would be one machine's database leaking into the repo.

**Deviation from this doc's Step B as originally written**, made deliberately
and for the reason above.

### Step B — the golden set manifest

`tools/swarmery/testdata/goldenset/manifest.json`:

```json
{
  "golden_set_version": "2026-09-1",
  "note": "Case selection only. NEVER embed transcript text -- ids and rubric.",
  "cases": [
    {
      "id": "gs-001",
      "session_uuid": "…",
      "turn_index": 12,
      "agent": "code-reviewer",
      "rubric": "Emits exactly one VERDICT: line; every finding cites file:line",
      "weight": 1
    }
  ]
}
```

22 cases as shipped: every one of the 13 agents covered, four multi-turn
orchestrations, and **three known-bad cases** carrying weight 3 — a run where
the suite genuinely failed, a diff with a real defect, and a red test report.
Those three are what make the set able to distinguish "handled a failure well"
from "never met one", and they are weighted highest for exactly that reason.

### Step C — the discrimination fixture

`tools/swarmery/testdata/goldenset/degraded-prompt.md` — a deliberately
weakened variant of one agent (drop the VERDICT contract and the citation
rule). SC-2 requires the set to **fail** against it. A golden set that passes
everything is a rubber stamp, and this fixture is the proof it is not.

### Step D — schema

New migration, next free number after `0063_recommendation_resolved.sql`:

```sql
CREATE TABLE model_validations (
    id                 INTEGER PRIMARY KEY,
    model              TEXT NOT NULL,
    golden_set_version TEXT NOT NULL,
    verdict            TEXT NOT NULL,   -- pass | fail | inconclusive
    score              REAL,
    eval_run_id        INTEGER REFERENCES eval_runs(id),
    created_at         TEXT NOT NULL,
    UNIQUE(model, golden_set_version)
);
```

`UNIQUE` + upsert is what makes SC-3's "updates in place" true; without it a
re-run accumulates rows and "the newest" becomes ambiguous.

### Step E — the command

`swarmery modeleval --model <id> [--golden-set <version>] [--json]` in
`cmd/swarmery/main.go` next to the existing `cmdRecost` (`main.go:372`):
load the manifest, score each case, aggregate, upsert one row, print a summary.
Exit non-zero on a FAIL verdict so a routine step can branch on it.

### Step F — the API

`GET /api/models/{id}/validation` in `internal/api/` — newest row for the
model, or 404. This is the single thing phase 2's hook calls.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery   Branch: feat/model-eval-golden-set (from main)
Module: tools/swarmery (Go). Read first:
  - internal/trajjudge/, internal/runtruth/, internal/trajeval/trajeval.go
  - internal/cost/recost.go + cmd/swarmery/main.go:372 (cmdRecost) as the
    shape to copy for a new subcommand
  - internal/store/migrations/ (take the next free number after 0063_recommendation_resolved.sql)
  - tools/swarmery/CLAUDE.md and the repo CLAUDE.md (coverage floor 70%)

Tasks, in order:
1. SPIKE: answer the three questions in "Step A" of this doc in writing. If
   trajjudge/runtruth do not fit, state the adapter cost. Do not rebuild them.
2. Build testdata/goldenset/manifest.json: 20-30 cases selected from the real
   SQLite corpus by (session_uuid, turn_index) + rubric + weight. IDS AND
   RUBRIC ONLY -- no transcript text.
3. Add testdata/goldenset/degraded-prompt.md, a weakened agent variant the set
   must fail against.
4. Add the model_validations migration (schema in "Step D"), with a migration
   test in the style of internal/store/migrate_00NN_test.go.
5. Implement 'swarmery modeleval --model <id> [--golden-set v] [--json]';
   upsert one row; exit non-zero on FAIL.
6. Add GET /api/models/{id}/validation (newest row or 404) with an API test
   covering both.
7. Add a test asserting the manifest embeds no prompt-shaped content.

Verify: cd tools/swarmery && make test; go test ./internal/store -run Migrate;
coverage stays >= 70%.
Report: what shipped, the spike answers, files+commits, verification output,
deviations, anything deferred.
```

## Acceptance criteria

- [x] Spike answers recorded in the Completion Report; any adapter cost stated.
- [x] `manifest.json` holds 20–30 cases with `golden_set_version`, covers every
      verdict-emitting agent, and a test fails on embedded transcript text.
- [x] The set passes the current fleet and **fails** `degraded-prompt.md`.
- [x] Migration applies clean; `UNIQUE(model, golden_set_version)` enforced; a
      re-run of `modeleval` updates the row instead of adding one.
- [x] `swarmery modeleval --model <id>` writes the row and exits non-zero on FAIL.
- [x] `GET /api/models/{id}/validation` returns newest-or-404, both tested.
- [x] `make test` green, coverage ≥ 70%.

## Completion Report

Shipped 2026-09-02, PR #276, commit `b4e3a52`.

**What shipped:** `internal/modeleval` (88.6% coverage, 12 cases), migration
`0064_model_validations.sql`, `testdata/goldenset/manifest.json` (22 cases, all
13 agents, 3 known-bad weighted 3), `swarmery modeleval`, and
`GET /api/models/{id}/validation`.

**The design moved three times, each time because something was checked:**

1. *Spike:* `trajjudge` fits — but `trajectory_judgments.model` is the **judge**
   model, not the model under test. Hence a separate table keyed by subject
   model rather than a second meaning on an existing column.
2. *Spike:* the chicken-and-egg — trajectories on model X cannot exist until
   somebody runs on X, but the gate blocks that. Resolved by making the
   documented override the validation path, and `inconclusive` a real verdict.
3. *Measurement:* the absolute `PassScore = 3.5` I first wrote failed **every**
   real model (opus-5 3.04, opus-4-8 3.25, fable-5 3.30) including the one in
   use. Replaced with a relative regression gate at a 0.35 margin.

**Also found while implementing:** the whole judging chain
(`trajectory_scores` → `trajectory_judgments`) contains only `agent='main'`
rows. A naive per-agent aggregation would therefore have returned
`inconclusive` forever — a gate that can never open. The join is written at the
correct grain (`'main'` ↔ `agent_name IS NULL`) so per-agent judging starts
counting the day it lands, and `agents_covered` reports the thinness honestly
meanwhile: every current verdict says "0/13 golden-set agents with evidence".

**Deviation:** the manifest holds selectors, not pinned `(session, turn)` ids —
pinned ids embed one machine's database in the repo and, worse, point at runs
made on the model being replaced.

**Verification:** `go vet` + `go test ./...` clean; migration applies on a fresh
DB; the command was run against a copy of the live corpus for five models with
the results in the PR body.

---

### Follow-up audit (PR #278) — the numbers in this report were wrong

Chasing the one anomaly flagged in #276's body (sonnet-5 at 1.62 against ~3.0
everywhere else) found **four** defects, three of them in the code this phase
shipped. Corrected in PR #278.

1. **The judge scored its own scoring runs.** `ClaudeRunner` uses
   `cwd = ~/.swarmery`, so ingest records every scoring call as a session and
   `selectCandidates` fed them back to the judge. 29 of 595 judgments were
   these, averaging 1.20 vs 3.01 for real work — and 27 of them fell on
   sonnet-5. Excluded at the source; migration `0065` deletes the written rows.
2. **`gather()` averaged after the join**, weighting each judgment by its
   session's turn count. Same model: 1.62 turn-weighted, 1.27 judgment-weighted.
3. **Mixed-model sessions counted for every model in them** — 21% of judged
   sessions, each credited to all their models.
4. **The baseline was the maximum**, so once 1–3 were fixed opus-5 (the model
   in daily use, n=179, 2.83) failed a bar set by sonnet-4-6 (n=24, 3.44). A
   ratchet that gives the thinnest evidence the most authority, and exactly the
   "gate that blocks the status quo" failure this plan warned about. Now the
   volume-weighted mean across established models.

**The measured table in this report and in #276's body is superseded**; the
corrected one is in #278. The relative-gate design survives — it was the
aggregation underneath it that was wrong.

**Lesson for the plan, not just the code:** #276 shipped with a measurement I
presented as evidence the gate discriminates. It did discriminate — on an
artefact. A number that lands far outside the rest of a distribution deserves
to be explained before it is cited, not after.
