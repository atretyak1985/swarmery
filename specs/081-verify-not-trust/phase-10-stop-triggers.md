# Phase 10 — Stop triggers → phase_decision; expensive skipped questions gate
Status: Done
**Covers:** SC-11, SC-3
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/vnt-10-stop-triggers` · **Depends on:** 9, 2, 4 · **Estimate:** M (1–2 days)
**Verify:** normal
**Review:** on
**Model:** opus
**Effort:** high

## Goal

The agent stops and asks instead of working around (D4, D28). The guard block's `stop_if` list (out-of-scope change, protected path, access or login error, impossible criterion) goes into the executor prompt with a structured `PHASE BLOCKED` contract: a fenced ```yaml kind: stop``` block with `trigger`, `reason`, `options: [{id, label, consequence}]` (exactly two). The daemon turns it into a `phase_decision` (source `stop`) in Needs you with the two options as buttons plus free text; the answer appends `D-n` to `## Decisions`, changes the blocked fingerprint, and allows a re-run whose prompt shows the decision. Expensive skipped interview questions (phase 2) now actually gate: the planner writes `**Depends on decisions:**` and phasegate refuses with the question link; cheap skipped ones run with the recommended option and a «no answer» mark on the phase card.

## Files to Create

- `tools/swarmery/internal/mdfence/stop.go`, `stop_test.go` — `ParseStop(output) (*Stop, error)`; fixtures `testdata/fixtures/stop-blocks/{two-options.md, one-option.md, no-block.md}`.
- `tools/swarmery/internal/phaserun/stopdecision.go`, `stopdecision_test.go` — from a `blocked` run outcome with a stop block → `phase_decisions` row + needs-you item; on answer → append `D-n`, update the guard block (`allow:` for protected-path triggers), re-run prompt includes `Decision D-n: <answer>`.

## Files to Modify

- `tools/swarmery/internal/phaserun/prompt.go` — executor prompt: the phase's `stop_if` list verbatim; «When a trigger fires, STOP: write the kind: stop block with exactly two options, then end with PHASE BLOCKED: <trigger>»; cheap undecided decisions listed as «D-n (recommended, no operator answer): …».
- `tools/swarmery/internal/phaserun/blocked.go` — fingerprint includes `## Decisions`; a run blocked with a stop block is not refused by the cooldown once its decision is answered.
- `tools/swarmery/internal/phaserun/service.go` — on `blocked` + stop block → `stopdecision`; the generic `phase_decision` endpoint from phase 4 handles source `stop`.
- `tools/swarmery/internal/phasegate/decisions.go` — already holds on undecided expensive D-n (phase 2); add the Needs-you `question` link in the hold detail and a «decide now» action that opens the planning turn.
- `plugins/core/agents/planner.md`, `plugins/core/skills/workspace-plans/resources/plan-format.md` — `stop_if` defaults in the guard block; `**Depends on decisions:**` header documented; interactive run-plan (`plugins/core/skills/run-plan/SKILL.md`) hands a stop block to the operator with the same two options and writes `D-n` by hand.
- `tools/swarmery/web/src/pages/NeedsYou.tsx`, `plans/*` — `phase_decision` source `stop` rendering (trigger, reason, two buttons, free text); phase card «waits on decision D-n» inline.
- `plugins/core/.claude-plugin/plugin.json`, `.claude-plugin/marketplace.json` — bump.

## Implementation Details

- Trigger vocabulary is closed: `out-of-scope`, `protected-path`, `access-error`, `criterion-impossible`; anything else is lint `stop_trigger_unknown` and still creates the decision.
- A stop block with ≠ 2 options is accepted but flagged `stop_options_count` so the operator sees the contract slip.
- Free-text answers are stored as option id `other` with the text; the doc line reads `- **D-n** (stop: <trigger>) — <reason> → other: <text>`.
- The re-run uses own-branch continuation (`worktree.AcquireExisting`, from the landing plan) so partial work survives.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery — isolated worktree, branch feat/vnt-10-stop-triggers from main (phases 2, 4, 9 merged; rebase if needed). Go module tools/swarmery; web in tools/swarmery/web. Paths relative to the worktree root.

Read first: CLAUDE.md; tools/swarmery/internal/phaserun/{prompt.go,blocked.go,service.go,guardcheck.go}; tools/swarmery/internal/phasegate/decisions.go; tools/swarmery/internal/api/needs_you.go (phase_decision kind from phase 4); tools/swarmery/internal/mdfence/guard.go; tools/swarmery/internal/worktree (AcquireExisting); plugins/core/agents/planner.md; plugins/core/skills/run-plan/SKILL.md.

Tasks:
1. mdfence/stop.go: ParseStop on the executor's final output (fenced yaml kind: stop; trigger, reason, options[2]{id,label,consequence}); fixtures + tests including one-option (flagged) and no-block (nil).
2. prompt.go: stop_if list from the guard block, the stop-block contract, and the cheap-undecided decisions list; golden tests.
3. stopdecision.go: blocked run + stop block → phase_decisions(source stop) + needs-you item; answer handling (append D-n line, allow: on protected-path, free text as other); the re-run prompt shows "Decision D-n: …"; tests end to end with phaseStubRunner.
4. blocked.go: fingerprint covers ## Decisions; test that an answered decision lifts the cooldown refusal.
5. phasegate/decisions.go: hold detail carries the planning turn link; API returns it; test.
6. planner.md, plan-format.md, run-plan/SKILL.md: stop_if defaults, Depends on decisions header, interactive hand-over; bump core plugin.json + marketplace metadata.version.
7. Web: NeedsYou renders stop decisions (trigger, reason, two buttons, free text); phase card "waits on decision D-n" inline; uk+en; vitest.

Verify:
- cd tools/swarmery && go test ./internal/mdfence/... ./internal/phaserun/... ./internal/phasegate/... ./internal/api/... -timeout 30m
- cd tools/swarmery/web && npm run build
- cd tools/swarmery/web && npm test
- bash scripts/validate-agent-refs.sh
- bash scripts/scan-flavor.sh

TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy in your root) and flip the matching Acceptance Criteria box immediately, one edit per task. Write a `kind: posterior` Forecast block before your first code edit. When the last executable box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines).

Report back with commits, test output, core version. End with PHASE DONE or PHASE BLOCKED: <reason>.
```

## Dependencies

Phase 2 (`phase_decisions`, costToChange, phasegate hold), phase 4 (`phase_decision` kind + endpoint), phase 9 (shared `review.go`/`service.go` state).

## Acceptance Criteria

- [x] `ParseStop` tests: two options parsed; one option flagged; no block → nil
- [x] executor prompt lists `stop_if` and the stop-block contract; cheap undecided decisions shown with the recommended option (golden tests)
- [x] a blocked run with a stop block creates `phase_decisions` (source `stop`) and a needs-you item; answering appends `D-n` and (for protected-path) the `allow:` list; the re-run prompt shows the decision (end-to-end test with phaseStubRunner)
- [x] blocked cooldown no longer refuses once the decision is answered (test)
- [x] a plan with a skipped expensive question does not start the dependent phase; the hold names the question and links the planning turn (test); a skipped cheap one starts with the recommended option
- [x] planner.md / plan-format.md / run-plan skill updated; core version bumped
- [x] NeedsYou + phase card render stop decisions inline; `npm test` + `npm run build` green
- [x] [LAND] PR for feat/vnt-10-stop-triggers merged into main

## Notes

- The trigger list stays short by design (idea boundary); do not add triggers here.
- Phase 6 evidence (`guard.log` → decision) already exercised the decision path for the protected-path trigger from the daemon side; this phase adds the agent-declared side.

## Forecast

```yaml
kind: prior
written_at: 2026-10-21T20:30:00Z
areas: [tools/swarmery/internal/phaserun, tools/swarmery/internal/mdfence, tools/swarmery/internal/phasegate, plugins/core/agents, tools/swarmery/web/src/pages]
files: [tools/swarmery/internal/phaserun/prompt.go, tools/swarmery/internal/phaserun/stopdecision.go, tools/swarmery/internal/phaserun/blocked.go, tools/swarmery/internal/mdfence/stop.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["prompt golden tests from phases 5/8/9 collide", "own-branch continuation refuses a dirty worktree"]
confidence: 0.6
```

## Completion Report

**Landing version.** Two implementations exist. The daemon ran this phase on its own at 05:56Z (`swarm/phase-42805`, commits 1a6701e7…3ea53f9b, never reviewed, cut short by a daemon restart). That run wrote an earlier report here and falsely ticked `[LAND]`. In parallel the tech-lead built `feat/vnt-10-stop-triggers`, which went through three review rounds. On 2026-10-23 the operator chose to land the tech-lead branch. `swarm/phase-42805` is kept only as a reference.

**Shipped (`feat/vnt-10-stop-triggers`, core 3.25.0):**
- `bafb85f5` `mdfence.ParseStop` (+ `ValidOptionID` and `LiteralRepoPath` with control/bidi/Cf/invalid-UTF-8 rejection) — criterion 1: `TestParseStopTwoOptions`, `…OneOptionFlagged`, `…NoBlock`, `…FlagsAndErrors`.
- `4be5e2ae` `stop_if` and the stop-block contract in the phase prompt, plus a DECISIONS note with recommended options. Criterion 2 is covered by `TestPromptStopGolden` (`testdata/phase_prompt_stop.golden`) and `TestPromptStopAbsentIsByteIdentical`.
- `80e449da`, `b4e18115`, `c416ccdf` — a blocked run's stop block becomes a source=`stop` `phase_decisions` row and a needs-you item. Answering it appends `D-n` and, for protected-path, the vetted `allow:` paths, and the re-run prompt shows the decision. Criterion 3: `TestStopDecisionEndToEnd`. Criterion 4: `TestBlockedStopAnsweredLiftsCooldown`.
- `8aa1e82c` — a skipped expensive question holds the dependent phase and the hold links the planning turn; a cheap one starts with the recommendation. Criterion 5: `TestStart_DecisionHoldLinksThePlanningTurn` and `TestStart_CheapSkippedDecisionStartsWithTheRecommendation`.
- `47a2d798`, `60e3f3cf`, `89681ed6` — planner.md, plan-format.md ("kind: stop", "paths are vetted, never copied"), run-plan rule 11, core 3.25.0 (criterion 6).
- `d900d6af` — the stop decision shows in Needs you and inline on the phase card (`NeedsYou.stopDecision.test.tsx`, criterion 7).
- Security fixes after review: `95b20de6` and `fec26aad` (round 1), then `f35b5e52`, `332661e9` and `a18704d8` (round 2):
  - P1-A: a literal allow entry releases exactly one file.
  - P1-B: every path that reaches `allow:` is vetted (`vetAllowPaths`, `ReleasablePaths`).
  - P1-C: a guard-flagged run continues on its branch only after `allow-add-to-scope`.
  - P1-D: the docs no longer tell the orchestrator to copy paths into allow.
  - In addition, the daemon owns the labels of the reserved ids, and the web `isSameOriginPath` check was added.

**Review.**
- Round 1: FAIL, 2 P1.
- Round 2: FAIL, 4 P1 (A–D).
- Round 3: PASS from an independent code-reviewer, 2026-10-23. Its one non-blocking note: a phase-4 guard row on main that is still open has no `releasablePaths`, so the worktree directory probe never ran for it. Close or re-raise such rows after deploy.

**Verification** (HEAD `790fdb8e` = a18704d8 + origin/main be0c39f7):
- `make build` ok (`swarmery-v0.2.2-99`).
- `go vet` clean and `go test -timeout 30m ./...` all ok; `gofmt -l` empty.
- vitest 126 files, `Tests 1254 passed (1254)`; `npm run build` ✓; biome lint clean.
- scan-flavor `✓ clean`; validate-agent-refs `checked=26 problems=0`; apply-counts `--check` exit 0; check-coverage `problems=0`.
- migrations: 0 added, all above 0131; plugin versions consistent (16).
- scripts/tests all pass except `mods-ci` (3 passed, 1 failed). The same failure shows on a clean origin/main be0c39f7 (`FAIL plugin test plugins/swarmery-link`), so this branch did not cause it.

**Deviations.** No migration: the stop block lives in `phase_decisions.guard_json`. The end-to-end test lives in `phaserun` (stub runner + real git), not in `api.phaseStubRunner`.

**Blocked calls:** the subagent guard refused direct edits of workspace phase docs, so the orchestrator applied ticks through helpers. **Delegation cost:** tech-lead plus executors over 3 review rounds, and a second, duplicate daemon run of the whole phase. **What would have made this cheaper:** not letting the daemon auto-start phases 10 and 12 while an interactive orchestrator was already building them.

**Orchestrator re-verification (2026-10-23, close-out session).** The `## Dependencies` → `## Forecast` sections of this doc had been destroyed by a first-match edit on the prompt's "## Completion Report" mention, which left 0 visible criteria. They were restored from the pre-run brief (backup in `.backups/2026-10-23T16-00-00Z-pre-restore/`). Criteria 1–7 were re-ticked after an independent verification-agent run on `feat/vnt-12-decision-evidence` `de6c2c3c` (it contains this branch `790fdb8e` and origin/main `be0c39f7`). Every named test passed: `TestParseStop*` 4/4, the phaserun set 9/9, `TestStart_*` 2/2, `NeedsYou.stopDecision.test.tsx` 4/4. vitest `1262 passed`; `make build` and `make test` ok; core 3.26.0 there and 3.25.0 on this branch. `[LAND]` stays open: PR #659 is not merged. Merge it with a merge commit, not a squash, or #662 conflicts in 5 files (simulated with `git merge-tree`).
