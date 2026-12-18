# Verification Contour v2 — Design Spec

**Task ID:** `2026-07-25-verification-contour-v2`
**Date:** 2026-07-25
**Repo:** `swarmery` (`tools/swarmery` control plane + `evals/` + `.github/workflows/swarmery-ci.yml`)
**Status:** Design approved (brainstorming) — pending implementation plan (`writing-plans`)

## Origin

Grew out of a review of Google's "The New SDLC With Vibe Coding" (Day 1, `Temp/Day_1_v3.pdf`) whose central thesis is *"generation is solved — verification, judgment and direction are the new craft."* A gap analysis against swarmery's real code found the harness already strong or ahead on model routing (52/52 agents carry `model:`), hooks, observability, and cost/economics — but weak on the **verification contour**.

A `deep-research` run (2026-07-25, 22 sources, 13/25 claims confirmed) validated the direction and supplied concrete, adoptable patterns. See `[[verification-contour-v2]]` memory for the condensed findings. Key confirmed evidence:

- Trajectory evaluation (scoring the full action chain) beats output-only: Agent-as-a-Judge on DevAI diverged from the human majority ~0.3% vs ~31% for an output-only LLM judge (best-case cell — directional, not a uniform average).
- Deterministic tool-call match modes `strict/unordered/subset/superset` (LangSmith `agentevals`) are a non-LLM scoring layer.
- **AgentLens** 5-dim rubric (`EndResult/InstructionCompliance/Pitfalls/Pleasantness/ToolCalls`) — drop `Pleasantness` for headless subagents → 4-dim.
- **AdaRubric** — Krippendorff α ≥ 0.80 as the deployment bar before an LLM judge is trusted to gate.
- Promptfoo CI mechanics: CLI → JSON → `jq` pass-rate → shell gate. **No native `--fail-on-error`** (refuted) — the jq+shell threshold is the real mechanism.
- Rule-based anti-pattern detectors (**TraceProbe**: `search loops`, `verification skips`) — promising, verification-abstained due to API rate-limiting, adopted as deterministic MVP detectors.

## Objective

Ship a **thin vertical slice of a two-pipeline verification contour**, deterministic-only in this iteration, that:

1. Scores real agent runs post-hoc from already-ingested call trees (Pipeline A → gap #2, #3).
2. Gates agent changes pre-merge on golden evals with a hybrid strict/soft policy (Pipeline B → gap #1).
3. Surfaces **first-pass success rate** as the north-star metric across both axes (gap #3).

Non-goals this iteration (explicit boundaries, not debt): LLM-judge trajectory rubric + α≥0.80 validation (phase 2); full 52-agent eval coverage (incremental); hard-block on soft/llm-rubric asserts; **gap #4 static-context token budgeting** (separate research + design).

## Architecture

Two independent pipelines sharing one scoring vocabulary (EndResult / InstructionCompliance / Pitfalls / ToolCalls). MVP uses only the **deterministic subset** of that vocabulary; the LLM-judge over the same dimensions is phase 2.

### Pipeline A — Post-hoc scoring of real runs (gap #2, #3)

New Go package `internal/trajeval` reads ingested `turns` (call trees) and computes deterministic per-session/agent signals:

- **Anti-pattern detectors** (rule-based, from TraceProbe):
  - `search-loop` — repeated similar tool calls without progress.
  - `verify-skip` — an edit followed by task completion with no intervening test/verification.
- **first-pass success** — task completed without re-dispatch / human correction, derived from `turns` + attribution and existing re-dispatch data (advisor R4).
- Persisted to new `trajectory_*` tables → Retro scorecards + Analytics first-pass tile + new advisor rule **R8** (notification, not a block).

### Pipeline B — Pre-merge golden eval → CI gate (gap #1)

- Expand the promptfoo corpus from 3 to a **seed set** of the highest-traffic / highest-risk agents: `tech-lead` (exists) + `verification-agent`, `implementation-agent`, `security-auditor`, `commit-message`, `guardrail-checker`. One suite per agent at `evals/agents/<agent>.yaml`. Remaining agents added incrementally in later iterations.
- Assertions are split by class: **deterministic** (contains / regex / tool-match / neutrality) = **hard**; **llm-rubric** (4-dim) = **soft-warn**.
- `swarmery-ci`: promptfoo → `results.json` → `jq` pass-rate → hybrid gate script (`exit 1` only on deterministic failures; annotation on soft) → import into existing `eval_*` tables (`internal/evals` already does this) → Retro chips.

## Components & Interfaces

### `internal/trajeval` (Pipeline A)

- **Input:** `[]Turn` for one session (from `store`). **Output:** `TrajectoryScore{ Agent, Session, FirstPass bool, AntiPatterns []Finding }`, `Finding{ Kind, Severity, EvidenceTurnIDs }`.
- Detectors are pure functions (`detectSearchLoop`, `detectVerifySkip`), each tested in isolation. Depends only on `store` types, never on `api`.
- Best-effort on partially-broken call trees (contract mirrors `evals.go`): missing fields → skip the detector, never panic.
- Can someone understand it without reading internals? Yes — a scorer that turns a turn-sequence into a score + findings. Can internals change without breaking consumers? Yes — consumers see only `TrajectoryScore`.

### Data model — new migration `00NN_trajectory_scores.sql`

```sql
CREATE TABLE trajectory_scores(
  id INTEGER PRIMARY KEY,
  session_id TEXT NOT NULL,
  agent TEXT NOT NULL,
  first_pass INTEGER NOT NULL,      -- 0/1
  computed_at TEXT NOT NULL,
  UNIQUE(session_id, agent)          -- idempotent recompute
);
CREATE TABLE trajectory_findings(
  id INTEGER PRIMARY KEY,
  score_id INTEGER NOT NULL REFERENCES trajectory_scores(id),
  kind TEXT NOT NULL,               -- search-loop | verify-skip
  severity TEXT NOT NULL,
  evidence_turn_ids TEXT NOT NULL   -- JSON array
);
```

`eval_*` tables are untouched. Two independent axes: `eval_*` = golden pre-merge output eval; `trajectory_*` = post-hoc real-run trajectory.

**Compute trigger:** batch on ingest completion for a session (where attribution is already built) — not a separate daemon loop. Idempotent by `session_id` (like the evals import).

### `scripts/eval-gate.sh` (Pipeline B)

- Pure shell/jq, no Go.
- **Input:** `results.json` + threshold + assert-class map. **Output:** exit code + CI annotations.
- `exit 1` only when a **deterministic** assert failed or the deterministic pass-rate < threshold; soft/llm-rubric failures → `::warning::` annotation, `exit 0`.
- Assert class comes from the suite itself (convention: a `metric:` tag `hard`/`soft` on each assert).
- Missing/invalid `results.json` → fail loud (CI error), never a silent pass.

### `evals/agents/<agent>.yaml`

One suite per agent; shared `defaultTest` + judge provider inherited from the root `promptfooconfig.yaml`.

## Data Flow

- **Real run:** session → ingest → `turns` → `trajeval` (batch) → `trajectory_*` → advisor R8 + Retro + Analytics first-pass tile.
- **PR** touching `plugins/*/agents/*.md` → swarmery-ci → promptfoo → `results.json` → `eval-gate.sh` (hard/soft) + import into `eval_*` → Retro chips.

## North-star metric (gap #3)

`first-pass rate = successes / (successes + failures)` — the same formula on both axes: promptfoo pass-rate (Pipeline B) and share of sessions without re-dispatch (Pipeline A). One per-agent tile in Analytics, trended in Retro. This is the number that proves the payoff of harness/context investment.

## Error Handling

- `trajeval` best-effort, tolerant of partial call trees (skip detector, no panic) — contract as in `evals.go`.
- Gate script fail-loud on missing/invalid `results.json`; `eval_*` import stays an idempotent no-op on duplicates.

## Testing

- `trajeval` detectors — Go table-tests with fixture turn-sequences: `search-loop` present/absent, `verify-skip` present/absent, first-pass true/false. Each detector its own test set.
- `eval-gate.sh` — shell test with synthetic `results.json`: deterministic fail → `exit 1`; soft-only fail → `exit 0` + annotation; missing `results.json` → loud CI fail.
- promptfoo suites are themselves the tests; added to the existing `evals/` run.

## Deferred by design (boundary, not debt)

- LLM-judge trajectory rubric (4-dim) + Krippendorff α ≥ 0.80 validation — needed only when a subjective scorer is introduced (phase 2); the deterministic MVP scorer is objective, so no reliability gate is required yet.
- Full 52-agent eval coverage — incremental.
- Hard-block on soft/llm-rubric asserts.
- Gap #4 static-context token budgeting — separate deep-research + design (unaddressed by surviving research evidence).

## Definition of Done

- [ ] `internal/trajeval` package with `detectSearchLoop` + `detectVerifySkip` + first-pass computation, table-tested; ≥70% coverage (swarmery-ci floor).
- [ ] Migration `00NN_trajectory_scores.sql` + `trajectory_findings`, applied.
- [ ] Batch compute wired into ingest-completion, idempotent by `session_id`.
- [ ] Advisor rule **R8** emits anti-pattern findings (notification).
- [ ] Analytics first-pass-rate tile per agent + Retro trajectory chips.
- [ ] `evals/agents/<agent>.yaml` for the 6 seed agents with hard/soft-tagged asserts.
- [ ] `scripts/eval-gate.sh` with hybrid policy + shell test.
- [ ] swarmery-ci step runs promptfoo → gate → import; hard fail blocks PR only on deterministic asserts.
- [ ] `make test` green; neutrality scan clean; plugin semver bumped if `plugins/**` touched.
