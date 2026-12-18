# Verification Contour v2 — Phase 2: LLM-judge trajectory rubric — Design Spec

**Task ID:** `2026-07-25-verification-contour-v2-phase-2`
**Date:** 2026-07-25
**Repo:** `swarmery` (`tools/swarmery` control plane)
**Status:** Design approved (brainstorming) — pending implementation plan (`writing-plans`)
**Builds on:** Verification Contour v2 MVP (merged to `dev`, `effdd32`) — `[[verification-contour-v2]]` memory. This is the deferred "phase 2" from that work.

## Origin & decisions

The MVP shipped a deterministic trajectory layer (`internal/trajeval`: `search-loop`/`verify-skip` detectors, first-pass proxy, `trajectory_scores`/`trajectory_findings`) and deferred the LLM-judge. Deep-research (2026-07-25) established the target: an LLM-as-judge over a multi-dimension rubric (AgentLens: EndResult/InstructionCompliance/Pitfalls/ToolCalls, dropping user-facing "Pleasantness"), with Krippendorff α ≥ 0.80 as the bar before a judge is trusted to gate.

Three decisions locked in brainstorming:
1. **Execution:** headless `claude -p` from the daemon, reusing the `Runner` pattern in `internal/improve` (real `claude -p` impl + mock for tests) — no new infra.
2. **Trigger/scope:** trajectories flagged by the deterministic layer **plus a small random sample** of clean ones, with a hard per-tick cap `capN` to bound token cost.
3. **Role:** **advisory-only** — judge scores inform Retro (and optionally advisor); they never gate a merge. The Krippendorff-α label harness is explicitly a **separate Phase 2b** (building a labeling UI + α without any labels yet is speculative). An advisory judge stands alone: a human reads its written review, not a blind gate.

This removes the α chicken-and-egg entirely from this phase.

## Objective

Add an LLM-judge that post-hoc scores real agent trajectories on a 4-dimension rubric and surfaces the scores + written review in Retro. Advisory-only, cost-bounded, best-effort.

**Non-goals (explicit boundaries):** any merge-gating power for the judge; the label harness + Krippendorff-α computation (Phase 2b); re-judging trajectories that already have a judgment (this phase judges each once).

## Architecture

New Go package `internal/trajjudge`, mirroring the headless-claude pattern already in `internal/improve` (`Runner` interface, real `claude -p` implementation, mock runner in tests). Runs on the daemon tick immediately after `trajeval.Compute` has produced `trajectory_scores`/`trajectory_findings`.

Flow per tick:
1. **Select candidates** (≤ `capN`): sessions with ≥1 `trajectory_findings` row in-window and no existing judgment (priority), plus a bounded random sample of sessions with no findings and no judgment.
2. **Score each candidate:** summarize the session's `events`/`turns` into a compact call-tree dump (tool_call / file_change / test_run / error, in order, with turn ids) → build a rubric prompt → `claude -p` returns strict JSON → parse → persist.
3. **Advisory surfacing:** scores feed a Retro judgment panel (and optionally a future advisor rule). No gate.

`trajectory_scores`/`trajectory_findings` (deterministic axis) are untouched; `trajectory_judgments` is the subjective axis, linked by `session_id` + `agent`.

## Components & interfaces

### `internal/trajjudge/trajjudge.go`
- `Runner` interface: `Run(ctx context.Context, prompt string) (string, error)`. Real impl shells out to `claude -p` (mirror `internal/improve/runner.go`); a mock returns canned output in tests.
- `Score(db *sql.DB, runner Runner, now time.Time, capN int) error` — candidate selection → per-candidate scoring → persist. Best-effort: one candidate's failure (runner error, unparseable output) is logged and skipped, never aborts the tick.
- Candidate selection is deterministic given a seed derived from `now` (reproducible in tests): flagged-first, then sample fills the remaining budget.

### `internal/trajjudge/prompt.go`
- `summarizeTrajectory(events []event) string` — compact ordered call-tree dump with turn ids.
- `buildRubricPrompt(summary string) string` — 4-dimension rubric instruction (EndResult / InstructionCompliance / Pitfalls / ToolCalls, each 1–5, higher = better; Pitfalls: higher = fewer pitfalls) + a strict-JSON output contract + a request for evidence lines referencing turn ids.
- `parseJudgment(raw string) (judgment, error)` — tolerant parse (like `evals.go`): non-JSON, missing dimension, or a score outside 1–5 → error (candidate skipped, not partially persisted).

### Data model — migration `0033_trajectory_judgments.sql`
```sql
CREATE TABLE trajectory_judgments (
    id          INTEGER PRIMARY KEY,
    session_id  INTEGER NOT NULL REFERENCES sessions(id),
    agent       TEXT NOT NULL,
    model       TEXT NOT NULL,            -- judge model id (provenance)
    judged_at   TEXT NOT NULL,
    end_result             INTEGER NOT NULL,   -- 1..5
    instruction_compliance INTEGER NOT NULL,   -- 1..5
    pitfalls               INTEGER NOT NULL,   -- 1..5 (higher = fewer pitfalls)
    tool_calls             INTEGER NOT NULL,   -- 1..5
    overall     REAL NOT NULL,            -- mean of the 4 dims
    review      TEXT NOT NULL,            -- written review with evidence lines
    UNIQUE(session_id, agent, model)
);
```
Migration number: `0033` (latest is `0032_trajectory_scores.sql`). Idempotency: `UNIQUE(session_id, agent, model)` + this phase judges each candidate once (skip if a judgment row already exists for that session+agent+model).

### Daemon hook
`trajjudge.Score(db, realRunner, time.Now(), capN)` immediately after `trajeval.Compute` in `cmd/swarmery/main.go` (best-effort, log-on-error). Manual retro trigger (`internal/api/retro.go`) calls it in a background goroutine (matches the Phase-1 `trajeval.Compute` async pattern there).

### API + Web
`GET /api/analytics/trajectory-judgments?session=<id>` → the judgment row(s) for a session (4 dim scores + overall + review). Web: a Retro judgment panel (4 score bars + collapsible review text); minimally a "judged" chip + overall tooltip on the Retro scorecard.

## Configuration & cost

- `capN` (default 10) and judge `model` (default a sonnet-tier id) are configurable (env / the daemon's config package, following existing config patterns). `capN` × tick frequency = a predictable token ceiling.
- Random sample: a fraction (≈20%) of the remaining `capN` budget after flagged candidates, seeded deterministically from the tick timestamp so tests are reproducible.

## Error handling

- `Runner.Run` uses a `context` timeout (~60s/candidate); nonzero exit / timeout / empty output → skip candidate, log, continue.
- `parseJudgment` tolerant: non-JSON / missing field / out-of-range score → skip that candidate (no partial persist), log; never panic.
- `claude` absent from PATH → `Score` is a quiet no-op with one log line (the deterministic layer + Retro work without the judge).

## Testing (TDD-first, mock Runner — zero tokens)

- `Score` with a mock Runner returning valid JSON → a flagged session is scored, persisted correctly, idempotent (second tick does not duplicate).
- Candidate selection: a session with a finding is always selected; `capN` respected; already-judged sessions skipped.
- `parseJudgment`: valid JSON → judgment; malformed / score=7 / missing dim → error, no panic, no partial persist.
- `summarizeTrajectory`: fixture events → expected compact dump with turn ids.
- Mock Runner returning an error → candidate skipped, tick completes cleanly.
- Migration `0033` smoke test (like `0032`): table exists, `UNIQUE(session, agent, model)` enforced.
- Package clears the 70% gated coverage floor on its own.

## Definition of Done

- [ ] `internal/trajjudge` (`trajjudge.go` + `prompt.go`) with `Runner`, `Score`, `summarizeTrajectory`, `buildRubricPrompt`, `parseJudgment`, table-tested; ≥70% coverage.
- [ ] Migration `0033_trajectory_judgments.sql` + smoke test.
- [ ] Daemon tick + manual-retro hooks call `Score` (bounded `capN`), best-effort.
- [ ] `capN` + judge `model` configurable with sensible defaults.
- [ ] `GET /api/analytics/trajectory-judgments` endpoint + Retro judgment panel/chip.
- [ ] `make test` green; neutrality clean; no `plugins/**` touched (no semver bump).
- [ ] Advisory-only: no code path lets a judgment block a merge.

## Deferred to Phase 2b (documented, not built)

- Human label harness (`trajectory_labels` table + labeling UI/CLI).
- Krippendorff-α computation over (human, judge) pairs + a "judge reliability" surface.
- Unlocking judge-based gating once α ≥ 0.80.
