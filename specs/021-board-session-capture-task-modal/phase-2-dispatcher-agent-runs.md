# Phase 2 — Dispatcher: agent-aware headless runs

**Repo:** /Volumes/Work/swarmery
**Branch:** `feat/board-capture-dispatch-agent` (off `dev`, after phase 1 merges)
**Depends on:** phase 1 (`tasks.agent` column + DTO)
**Estimate:** 0.5 day

## Objective

When a board task has `agent` set, the dispatcher's headless run must route the work to that registry agent by prefixing the prompt with `@<agent>: ` — the exact convention Agent Hub "Run now" already composes (`web/src/pages/agent-hub/RunNow.tsx` builds `@<agentName>:` for the board `?compose=` deep-link). The sentinel/exit routing contract must be unaffected.

## Design

- `internal/dispatch/runner.go`:
  - `RunSpec` (l.12) gains `Agent string`.
  - In `ClaudeRunner.Start` (l.54) — do NOT touch flag handling; the prefix is applied to the prompt before spawn (see service change below), so the runner itself only needs the struct field for logging/tests. Alternative (preferred for testability): apply the prefix inside `Start` — `prompt := spec.Prompt; if spec.Agent != "" { prompt = "@" + spec.Agent + ": " + prompt }` — so the service stays a pure field-mapper. Pick one place; do not prefix twice.
- `internal/dispatch/service.go`:
  - Candidate SELECT (l.284–340) and the admission flow (l.427–486) read `t.agent` and thread it into `RunSpec` alongside `Model` (RunSpec build ~l.573).
  - No changes to sentinel parsing (`classifyLastTurn` l.806–850), retry, or worktree logic.
- Guard: agent names come from the registry (validated at POST/PATCH time in phase 1); the dispatcher trusts the column but must handle a since-deleted agent gracefully — the `@unknown:` mention simply won't route in Claude Code and the run proceeds as a plain prompt; no dispatcher-side validation needed. Note this in a code comment only if the existing style has similar notes.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery. Create branch feat/board-capture-dispatch-agent off dev (phase 1 must already be merged — verify tasks.agent exists in the latest migration). Work only under tools/swarmery/.

Read first:
- tools/swarmery/internal/dispatch/runner.go (RunSpec l.12, Start l.54, defaultModel l.45)
- tools/swarmery/internal/dispatch/service.go (candidate SELECT l.284–340, admission l.427–486, RunSpec build ~l.573, classifyLastTurn l.806–850)
- tools/swarmery/web/src/pages/agent-hub/RunNow.tsx (the existing '@<agent>:' compose convention)
- Existing dispatch tests (internal/dispatch/*_test.go) — follow their fake-runner pattern.

Tasks:
1. Add Agent string to RunSpec. Apply the prompt prefix '@<agent>: ' in exactly one place, ClaudeRunner.Start: if spec.Agent != "" the spawned claude -p prompt becomes "@" + Agent + ": " + Prompt. Model/session-id flags unchanged.
2. In service.go, select t.agent in the candidate query and thread it into the RunSpec during admission.
3. Tests (fake runner capturing RunSpec / spawned prompt):
   (a) task with agent='tech-lead' → runner receives prompt prefixed '@tech-lead: ' and Agent field set;
   (b) task without agent → prompt unchanged (no '@');
   (c) exit routing regression: an agent-prefixed run that lands with no sentinel still routes to in_review exactly as before (reuse the existing sentinel-routing test harness).

Verify:
- cd tools/swarmery && make test
- git status in your worktree before finishing; conventional commit (feat(swarmery): ...).

Report back: where the prefix is applied, test names, and confirmation the sentinel-routing tests pass unmodified.
```

## TICK CONTRACT

Whoever executes this phase (agent **or** human in a manual session) MUST tick the acceptance-criteria checkboxes below in THIS file (`- [ ]` → `- [x]`) as each criterion is verified, in the same commit/session as the work. Do not report completion without ticking.

## Acceptance criteria

- [x] `RunSpec` carries `Agent`; the spawned prompt is `@<agent>: <prompt>` iff `agent` is set, applied in exactly one code path (unit test asserts no double prefix). — `agentPrompt` (`runner.go:80`) is the only `"@"+agent` construction, called once at `runner.go:92`; `TestClaudeRunnerAgentPrefixesPromptOnce` asserts `strings.Count(...) == 1`.
- [x] Tasks without `agent` dispatch byte-identically to today (regression test). — `agentPrompt` returns `spec.Prompt` untouched when empty; argv order/flags unchanged; `TestClaudeRunnerNoAgentLeavesPromptUnchanged` + `TestDispatchWithoutAgentLeavesRunSpecAgentEmpty`.
- [x] Sentinel/exit routing tests pass unmodified with an agent-prefixed run (no-sentinel → `in_review`). — both dispatch test files show **0 deletions** in the diff; `classifyLastTurn`/`prompt.go` outside the diff entirely; `TestAgentRunWithoutSentinelStillRoutesToInReview` drives the real Schedule → admit → runPlaybook → finishReview path.
- [x] `make test` green; coverage floor met. — controller re-ran `go test ./...` on the reconciled tree: zero FAIL lines; gated coverage **80.2%** vs floor 70.0.

## Completion Report

**Status:** Done — spec ✅ / quality ✅ (independent review, both verdicts APPROVED, Minor findings only)
**Executed by:** @implementation-agent (leaf) → reconciled, re-verified and committed by the run-plan controller
**Date:** 2026-08-01
**Commit:** `eb81a43` — feat(swarmery): dispatch board tasks as their selected agent (branch `swarm/plan-67`)

### What shipped

The dispatcher is now agent-aware: a board card carrying `tasks.agent` runs AS that registry agent, via the `@<name>: ` prompt mention that Agent Hub's "Run now" already speaks.

| File | Change |
|---|---|
| `internal/dispatch/runner.go` | +29/−1 — `RunSpec.Agent`; `agentPrompt` helper, the single prefix site, consumed once in `ClaudeRunner.Start` |
| `internal/dispatch/service.go` | +8/−3 — `t.agent` in the candidate SELECT + scan; threaded into the one `RunSpec` literal in `runPlaybook` |
| `internal/dispatch/runner_test.go` | +69 — prefix-once, no-agent, and single-site table tests |
| `internal/dispatch/service_test.go` | +90 — spec threading + sentinel-routing regression under an agent run |

The prefix lives in the runner, not the service, so the service stays a pure field-mapper and **double-prefixing is not expressible**. Independently confirmed: `ClaudeRunner` is wired exactly once in production (`cmd/swarmery/main.go`), and the similarly-named `RunSpec`/`Start` types in `improve`, `provision`, `verify`, `planning`, `phaserun`, `planrun` are distinct package-local types sharing no code path.

### Verification (re-run by the controller on the reconciled tree)

- `go vet ./internal/dispatch` clean; `go test ./internal/dispatch` ok.
- Full `go test ./...` → zero FAIL lines. Gated coverage **80.2%** vs floor 70.0.
- Note: the implementer's isolate lacked phase 1 and had to *simulate* migration 0048 to test; all figures above were re-measured here against the real committed schema.

### Deviations from the plan's design

1. **Prefix applied in `ClaudeRunner.Start`.** Not truly a deviation — the doc itself offers this as the "preferred for testability" option and instructs picking exactly one site.
2. **`agentPrompt` extracted as a helper** rather than an inline `if`, making the single-site guarantee testable as a pure function. No behavioral difference.
3. **The doc's "admission flow threading (l.427–486)" does not exist.** There is exactly one `RunSpec{}` literal in the package (`runPlaybook`). Plan-doc line-number staleness, not an implementation defect — the whole line map in §Design predates ~26 commits of drift.

### Carried forward / deferred

- **Feeds phase 5 (actionable):** double-mention is structurally possible — a prompt seeded by a `?compose=@tech-lead:` deep-link already contains the mention, and a card that *also* sets `agent` to that name spawns `"@tech-lead: @tech-lead: ..."`. Harmless today (no UI sets both; both name the same agent, so routing is unaffected), but **phase 5's modal prefills the agent picker from exactly that deep-link and makes it reachable.** Documented in `agentPrompt`'s doc comment with the required fix location: dedupe where the modal fills the picker (strip the mention from the prompt text once the field owns it), NOT in `agentPrompt`, which must stay the one unconditional prefix site.
- A since-deleted agent is intentionally not validated at dispatch time: an unknown mention simply doesn't route and the run proceeds on the plain prompt — a degraded run beats a refused one.
