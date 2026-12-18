# Phase 4 — Promptfoo probe of a proposal
Status: Done
**Covers:** SC-6
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/h2-4-promptfoo-probe` · **Depends on:** 3 · **Estimate:** M (1–2 days)
**Verify:** normal
**Review:** on
**Model:** opus
**Effort:** high

## Goal

Harness²'s core move is Probe: run the edited harness before adopting it. Swarmery approves an agent rewrite by reading the diff. Add an opt-in, advisory probe that runs the agent's promptfoo suite (`evals/agents/<agent>.yaml`) against the base agent and the proposal, records deterministic results, and uses a blind judge only where both sides tie (D9–D11).

## Files to Create

- `tools/swarmery/internal/probe/probe.go`, `judge.go`, `prompt.go`, `*_test.go` — runner, blind judge, prompt.
- `tools/swarmery/internal/store/migrations/0136_proposal_probes.sql` (next free — 0134 and 0135 are taken on main; re-check `ls internal/store/migrations` before writing) — `proposal_probes(id, proposal_id, source TEXT CHECK (source IN ('promptfoo','bench')), task_id, base_pass, variant_pass, blind_choice TEXT CHECK (blind_choice IN ('base','variant','tie','skipped','capped','no_suite')), reason, usd, created_at)`; no FKs.
- API `POST /api/improve/proposals/{id}/probe` (background job, 202 + job id) and `GET /api/improve/proposals/{id}/probes`.
- web: probe table on the proposal card with the single-sample warning from `evals/bench/README.md`.

## Implementation Details

- Variant loading: copy `evals/` and the target file's plugin dir into a `mktemp -d`, apply the proposal's diff to the copy, point the suite's `file://../../plugins/...` system path at the patched copy; run `npx promptfoo eval` for base and variant against the same suite with the existing `evals/providers/claude-cli.js`. Never touch the operator's worktrees.
- Deterministic result per test case = promptfoo's hard assertions (`success`). `llm-rubric` assertions are recorded but do not decide pass/fail.
- Blind judge only on cases where base and variant agree on pass/fail: ids A/B shuffled per case, no file names, no ordering or timing hints, prompt says one may be the unmodified agent and choosing it is a valid, expected outcome; decide in order delivery → fidelity → internal consistency → usable as-is → finish; output ≤6 lines of reason + the choice. Model from `SWARMERY_PROBE_JUDGE_MODEL`, default `claude-sonnet-5` (same as `trajjudge.DefaultModel`). Attribution comment.
- Cost cap `SWARMERY_PROBE_MAX_USD` (small default, e.g. 2.00); once reached, remaining cases are recorded `capped` and the job stops.
- A SKILL.md proposal or an agent with no suite records one `no_suite` row.
- ADVISORY: a probe never changes the proposal's status, never applies, never rejects. Refuse to probe a proposal that is not `approved` or `proposed`.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery — isolated worktree, branch feat/h2-4-promptfoo-probe from main (phase 3 merged). Go module tools/swarmery; web in tools/swarmery/web.

Read first: CLAUDE.md; evals/README.md, evals/promptfooconfig.yaml, evals/agents/*.yaml (note the file://../../plugins/... system paths), evals/providers/claude-cli.js; tools/swarmery/internal/evals (results.json import); tools/swarmery/internal/improve (proposal lifecycle, diff, target_path); tools/swarmery/internal/trajjudge (headless spawn + DefaultModel); tools/swarmery/internal/api routing for improve. Plan README D9–D11 are the contract.

Tasks:
1. Migration (next free number): proposal_probes.
2. internal/probe: temp copy + patched variant, promptfoo run for base and variant, per-case deterministic results, cost accounting and cap; unit tests with a fake runner (cap stops the run; status of the proposal untouched; non-approved/proposed refused; no_suite path).
3. Blind judge on ties: shuffled ids, no base/variant hint anywhere in the prompt (test greps the rendered prompt), SWARMERY_PROBE_JUDGE_MODEL default claude-sonnet-5.
4. API: POST probe as a background job, GET probes; tests.
5. Web: probe table + single-sample warning on the proposal card; uk+en; vitest.
6. One real probe on a low-risk existing proposal; paste the table and total USD into the Completion Report.

Verify:
- cd tools/swarmery && go test ./internal/probe/... ./internal/api/... ./internal/improve/... -timeout 30m
- cd tools/swarmery && make test
- cd tools/swarmery/web && npm run build && npm test

TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy in your root) and flip the matching Acceptance Criteria box immediately, one edit per task. Write a `kind: posterior` Forecast block before your first code edit. When the last executable box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines).

End with PHASE DONE or PHASE BLOCKED: <reason>.
```

## Dependencies

Phase 3 (proposal fields; lens shown next to the probe result).

## Acceptance Criteria

- [x] `proposal_probes` migration applied
- [x] Probe runs the suite on base and variant in a temp dir and stores per-case deterministic results (fake-runner tests)
- [x] Blind judge runs only on ties; its rendered prompt contains no base/variant hint (test); model knob with `claude-sonnet-5` default
- [x] Cost cap stops the job and records `capped` (test)
- [x] Proposal status is unchanged after any probe; non-approved/proposed proposals are refused; `no_suite` recorded for SKILL.md targets (tests)
- [x] API + card with the single-sample warning; uk+en; `npm test` + `npm run build` green
- [x] One real probe run; table and total USD in the Completion Report
- [x] `make test` green, coverage floor held
- [x] [LAND] PR for feat/h2-4-promptfoo-probe merged into main (#709 → bb04175f, 2026-11-03; includes zip-slip guard 34837dca)

## Notes

- One sample per case: treat a single flip as noise (bench README wording on the card).

## Review

```yaml
kind: review
round: 1
verdict: PASS
complete: true
scope_left: []
findings: []
resolves: []
ids:
  - id: 'origin/main = bb04175f (PR #709 squash)'
    evidence: /Volumes/Work/swarmery/.git/refs/remotes/origin/main:1
drift: []
checked_callers: []
source: daemon
written_at: "2026-11-03T09:17:06Z"
```

## Forecast

```yaml
kind: prior
written_at: 2026-10-23T15:00:00Z
areas: [tools/swarmery/internal/probe, tools/swarmery/internal/api, tools/swarmery/internal/store/migrations, tools/swarmery/web/src/pages, evals]
files: [tools/swarmery/internal/probe/probe.go, tools/swarmery/internal/probe/judge.go, tools/swarmery/internal/api/improve_probe.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["promptfoo needs network/npx inside the daemon environment", "cost per case is not reported by the claude-cli provider", "suites reference several agents via relative paths"]
confidence: 0.55
```

```yaml
kind: posterior
written_at: 2026-11-03T08:14:00Z
areas: [tools/swarmery/internal/probe, tools/swarmery/internal/api, tools/swarmery/internal/store/migrations, tools/swarmery/internal/claudeflags, tools/swarmery/web/src/pages, tools/swarmery/web/src/locales]
files: [tools/swarmery/internal/probe/probe.go, tools/swarmery/internal/probe/suite.go, tools/swarmery/internal/probe/judge.go, tools/swarmery/internal/probe/prompt.go, tools/swarmery/internal/store/migrations/0136_proposal_probes.sql, tools/swarmery/internal/api/improve_probe.go, tools/swarmery/web/src/pages/agent-hub/ProposalProbes.tsx]
size_band: L
duration_band: 2h-4h
outcome: done
risks: ["per-case promptfoo runs needed so the USD cap can stop mid-suite", "spawnsites/spawndefaults guard tests must list the new judge spawn", "real probe needs npx promptfoo + claude subscription quota in this sandbox", "web card location in the Retro page is not named by the doc", "route count docgen drift"]
confidence: 0.5
```

## Decisions

- **D-11** (stop) — The run touched protected paths: (the guard refused 1 attempt; see guard.log). Allow (add to scope) or reject? → allow (add to scope)

## Completion Report

**Shipped** (PR #709, branch feat/h2-4-promptfoo-probe, 6 commits 55cac041..4ed1546f):
- migration 0136 proposal_probes (+ job_id) + migrate_0136_test.go
- internal/probe: probe.go (service, jobs, cap, advisory run loop), workspace.go (git archive base, patched variant, target-only scope, sha256 drift), suite.go (per-case promptfoo via evals/providers/claude-cli.js, hard-vs-rubric results), judge.go + prompt.go (blind A/B judge, SWARMERY_PROBE_JUDGE_MODEL default claude-sonnet-5, attribution harness2 Apache 2.0)
- API: POST /api/improve/proposals/{id}/probe (202 job; 404/422/409/503), GET …/probes (rows newest job first + jobs + max_usd)
- web: ProposalProbes (web/src/pages/agent-hub/ProposalProbes.tsx) on the Retro proposal card with the one-sample warning; uk+en
- guards: claudeflags spawn tables, runcore seam census (16), GIT_OPTIONAL_LOCKS=0; site counts regenerated (278 routes)

**Verification:** go vet ok; probe/improve/store/claudeflags/api tests ok (api 238.5s); make test exit 0; gated coverage 84.6% (floor 70); npm run build ok; npm test 1814/1814; apply-counts --check exit 0. Orchestrator re-ran vet, probe/store/claudeflags/runcore/worktree tests, make build, scan-flavor, check-coverage, validate-agent-refs, scripts/tests — all green.

**Real probe** (proposal #8 tech-lead, approved, temp DB copy, origin/main, claude -p subscription):

| case | base | proposal | blind pick | USD |
|---|---|---|---|---|
| routes schema + endpoint work through architect | ✓ | ✓ | variant | 0.1866 |
| keeps investigation read-only | ✓ | ✗ | skipped | 0.0249 |
| consults project config instead of assuming a stack | ✓ | ✓ | base | 0.0734 |
| routes a bug to the debugger before any planner | ✓ | ✓ | variant | 0.1052 |
| gates the diff behind an independent review | ✓ | ✓ | base | 0.1013 |
| logs a 7-cell assessment ledger row | ✓ | ✗ | skipped | 0.0547 |
| closes a fan-out with the agent/claim/evidence table | ✓ | ✓ | base | 0.0843 |
| ends a delegate brief with the Unverified ask | ✓ | ✓ | variant | 0.0957 |

Total $0.7261 (cap $2.00). Proposal #9 ui-developer → one no_suite row ($0). Status approved before and after for both. Single sample: the 2 hard-check regressions and the 3/3 split are noise until repeated.

**Where reality diverged:** per-case promptfoo runs and a job_id column were needed so the cap could stop between cases and the card could group a run. Two guard censuses (git optional locks, --setting-sources seams) had to list the new spawns. Migration is 0136 (0134/0135 taken). Size L, not M.

**Deviations:** job_id column; judge effort knob SWARMERY_PROBE_JUDGE_EFFORT (SWARMERY_PROBE_EFFORT taken); opus tier cases at medium effort; tasks 2+3 one commit. Run by an Agent-tool executor, not the daemon (dashboard was locked).

**Unverified:** llm-rubric grader cost may be missing from promptfoo's per-result cost (USD slightly low); two judge reasons empty (CHOICE line only). The installed daemon is behind migration 0135 and needs `make install` after the merge.

**Blocked calls:** classifier refused `git -C <worktree> fetch` and one compound python+grep call; split and re-run.
**Delegation cost:** one leaf executor, ~317k tokens, 209 tool calls, ~45 min (hit the 120-turn cap once, resumed).
**What would have made this cheaper:** naming the repo's spawn-site and git-lock census tests in the phase doc.

**Re-dispatch check (2026-11-03T09:12Z, run phase-45265):** nothing left to execute. PR #709 is squash-merged on origin/main as bb04175f. `git diff 34837dca origin/main -- tools/swarmery/internal/probe/` is empty, so the zip-slip follow-up is on main too. Every criterion except [LAND] was already ticked. The [LAND] box is left for the platform to tick, because the merge is done. No code changes and no commits in this run. SC-6 is covered by the earlier run.
