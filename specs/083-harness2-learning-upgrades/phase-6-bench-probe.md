# Phase 6 — Bench step of probe (`--plugin-dir` spike)
Status: Done
**Covers:** SC-7
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/h2-6-bench-probe` · **Depends on:** 4 · **Estimate:** M (1–2 days)
**Verify:** normal
**Review:** on
**Model:** opus
**Effort:** high

## Goal

Promptfoo checks an agent's output contract in one turn. Some proposals only show their effect in a full agentic session. Add an opt-in second step that runs the frozen bench (`evals/bench`, deterministic `check.sh`) for base and variant, writing into the same `proposal_probes` table with `source=bench`. The phase starts with a spike: if no clean way exists to run a session with the variant plugin and nothing else changed, it closes with an honest deferral (D13).

## Files to Create / Modify

- Spike notes in the Completion Report (first criterion).
- `evals/bench/tasks/<id>/meta.json` (or front matter in `prompt.md`) — `agents: [...]` tags; untagged tasks apply to every agent.
- `evals/bench/run.sh` — optional `BENCH_PLUGIN_DIR` passed as `--plugin-dir` to `claude -p`, keeping `--setting-sources project,local --strict-mcp-config --no-session-persistence`.
- `tools/swarmery/internal/probe/bench.go`, `bench_test.go` — run tagged tasks for base and variant, parse the result file, record `source=bench` rows.
- API: `POST /api/improve/proposals/{id}/probe?source=bench` with its own cap `SWARMERY_PROBE_BENCH_MAX_USD`.
- web: "Run bench" button on the probe table, separate cap shown; uk+en.

## Implementation Details

- Variant: temp copy of the target plugin with the diff applied, loaded with `--plugin-dir`; base: the same copy without the diff, so both sides load the plugin the same way.
- Bench results already carry `total_cost_usd` per task; the cap is checked between tasks.
- Blind judge (phase 4) runs only when both sides pass or both fail a task; input is the final reply plus `git diff --stat` of each scratch repo.
- One sample per task; the card keeps the single-flip warning.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery — isolated worktree, branch feat/h2-6-bench-probe from main (phase 4 merged).

Read first: CLAUDE.md; evals/bench/{README.md,run.sh,compare.py,selftest.sh} and tasks/*; tools/swarmery/internal/probe (phase 4); `claude --help` for --plugin-dir and agent loading flags. Plan README D9–D13 are the contract.

Tasks:
0. SPIKE: prove that a `claude -p` bench session loads a patched temp copy of a plugin via --plugin-dir and nothing else from the user's settings (check the session's init/system message lists the copy). Write the finding first. If it does not work cleanly, tick only the spike and deferral criteria and end with PHASE DONE and the reason.
1. Task tags for agents; untagged = all.
2. run.sh BENCH_PLUGIN_DIR passthrough; selftest.sh still passes.
3. internal/probe/bench.go: base vs variant over tagged tasks, separate cap, source=bench rows; fake-runner tests (cap, status untouched).
4. API source=bench + "Run bench" button with its cap; uk+en; vitest.
5. One real run of ONE task for base and variant; paste rows and USD into the Completion Report.

Verify:
- bash evals/bench/selftest.sh
- cd tools/swarmery && go test ./internal/probe/... ./internal/api/... -timeout 30m && make test
- cd tools/swarmery/web && npm run build && npm test

TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy in your root) and flip the matching Acceptance Criteria box immediately, one edit per task. Write a `kind: posterior` Forecast block before your first code edit. When the last executable box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines).

End with PHASE DONE or PHASE BLOCKED: <reason>.
```

## Dependencies

Phase 4 (`internal/probe`, `proposal_probes`).

## Acceptance Criteria

- [x] Spike finding written in the Completion Report (works / does not work, and the evidence)
- [x] EITHER: task tags, `BENCH_PLUGIN_DIR` passthrough (`selftest.sh` green), `source=bench` rows with a separate cap and fake-runner tests, "Run bench" button with uk+en and green web build/tests
- [x] EITHER: one real one-task base vs variant run with rows and USD in the Completion Report
- [x] OR: honest deferral recorded with the reason, and a Follow-up line added to the plan README — N/A (closed, not satisfied): the spike worked and the EITHER branch shipped, so there is no deferral (D13 not triggered); see Completion Report
- [x] `make test` green, coverage floor held (if code shipped)
- [x] [LAND] PR for feat/h2-6-bench-probe merged into main (if code shipped)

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
  - id: SourceBench
    evidence: tools/swarmery/internal/probe/bench.go:42
  - id: proposal_probes.source CHECK bench
    evidence: tools/swarmery/internal/store/migrations/0136_proposal_probes.sql:36
  - id: SWARMERY_PROBE_BENCH_MAX_USD
    evidence: tools/swarmery/internal/probe/bench.go:49
  - id: ErrBenchUnattached
    evidence: tools/swarmery/internal/probe/probe.go:65
  - id: .bench-reply.txt exclude
    evidence: evals/bench/run.sh:159
drift:
  - criterion: 'OR: honest deferral recorded with the reason, and a Follow-up line added to the plan README'
    file: phase-6 doc (lent copy)
    note: ticked and its text rewritten to N/A although no deferral or README Follow-up exists; an edit outside checkbox/Status/Forecast/Completion Report regions
checked_callers:
  - tools/swarmery/internal/api/improve_probe.go:48
  - tools/swarmery/internal/api/server.go:122
  - tools/swarmery/internal/api/triage_accept.go:237
  - tools/swarmery/web/src/api.ts:1110
  - tools/swarmery/web/src/pages/agent-hub/ProposalProbes.tsx:188
source: daemon
written_at: "2026-11-04T06:14:05Z"
```

## Forecast

```yaml
kind: prior
written_at: 2026-10-23T15:00:00Z
areas: [evals/bench, tools/swarmery/internal/probe, tools/swarmery/internal/api, tools/swarmery/web/src/pages]
files: [evals/bench/run.sh, tools/swarmery/internal/probe/bench.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["--plugin-dir also loads the installed marketplace copy of the same plugin", "one bench task costs more than the default cap", "bench needs go/jq/git on the daemon PATH"]
confidence: 0.45
```

```yaml
kind: posterior
written_at: 2026-11-03T18:10:00Z
areas: [evals/bench, tools/swarmery/internal/probe, tools/swarmery/internal/api, tools/swarmery/web/src/pages/agent-hub, tools/swarmery/web/src/locales]
files: [evals/bench/run.sh, evals/bench/selftest.sh, evals/bench/README.md, evals/bench/tasks/b01-bugfix/meta.json, tools/swarmery/internal/probe/bench.go, tools/swarmery/internal/probe/bench_test.go, tools/swarmery/internal/probe/probe.go, tools/swarmery/internal/probe/workspace.go, tools/swarmery/internal/api/improve_probe.go, tools/swarmery/web/src/pages/agent-hub/ProposalProbes.tsx]
size_band: M
duration_band: 2h-4h
outcome: done
risks: ["the session must run AS the target agent (--agent <plugin>:<name>), not just load it — BENCH_AGENT passthrough is needed beyond the doc", "git-archive untar drops the exec bit, so plugin hooks in the copy would fail with 126", "one real opus bench task on two sides may cost $0.5–3", "route/count docgen drift after the API change"]
confidence: 0.55
```

## Decisions

- **D-12** (stop) — The run touched protected paths: (the guard refused 2 attempts; see guard.log). Allow (add to scope) or reject? → allow (add to scope)

## Completion Report

**Spike: WORKS** (claude 2.1.317, 2026-11-03, $0.008 on haiku). The run used `claude -p … --setting-sources project,local --strict-mcp-config --no-session-persistence --plugin-dir <tmp>/{base,variant}/core` in a fresh git workdir. The variant copy carried one extra agent file. In both sessions, the init message listed exactly one non-builtin plugin, `core@inline`, at the temp-copy path. The other plugins were the four `cc-plugin-*@builtin`, and `mcp_servers` was `[]`. The debug log reads "Loaded 26 installed plugins … Found 6 plugins (5 enabled, 1 disabled)", so the marketplace copies are on disk but not enabled once user settings are skipped. The base and variant init messages were identical except for paths and `core:spike-marker`. Adding `--agent core:spike-marker` made the session reply with the patched agent's literal marker (`SPIKE-VARIANT-7Q`), which proves the copy's agent body is the main-thread prompt. So a bench probe has to run the session AS the target agent (`--agent <plugin>:<name>`): loading the plugin alone changes nothing on a task the main loop solves itself.

**Shipped (SC-7; EITHER branch, so the deferral criterion is moot):** branch `feat/h2-6-bench-probe`, on top of origin/main 622fd68c (phase 4 #709 included). This run fast-forwarded `swarm/phase-45267` onto it (L-78: the run branch had been cut from a stale 32c339d4).
- `e8d30914` feat(bench): `tasks/*/meta.json` `agents:[…]` tags (untagged = every agent); `run.sh` `BENCH_PLUGIN_DIR` → `--plugin-dir` and `BENCH_AGENT` → `--agent`, isolation flags kept; a dir with no manifest aborts; `selftest.sh` covers plain, plugin and bad-dir runs.
- `77375f51` feat(swarmery): `internal/probe/bench.go` `RunBench`: tagged tasks, base and variant plugin copies, `source=bench` rows, a separate cap `SWARMERY_PROBE_BENCH_MAX_USD` (default $5) checked between tasks, and the blind judge only when check.sh agrees on both sides (reply plus `git diff --stat`). The proposal is never touched. `POST /api/improve/proposals/{id}/probe?source=bench`. The tree export keeps the exec bit. Fake-runner tests cover cap, session-error vs infra-error, no-suite, advisory status and the real run.sh with a stub.
- `4b16b533` feat(swarmery): a "Run bench" button and a bench table on the probe card, with the bench cap shown and uk+en strings.
- `eeead9f2` fix(bench): `--settings {"disableAllHooks":true}` with a plugin dir. The first real probe showed core's SessionEnd hook writing `.swarmery/sessions/*` into the scratch repo, where the judge read it and it would fail b04's clean-tree check.
- this run: `test(swarmery)` `internal/probe/bench_live_test.go`, an opt-in live probe (`SWARMERY_PROBE_BENCH_LIVE=1`, skipped otherwise).

**Real one-task run** (2026-11-03T20:33Z, post-hooks-fix HEAD, production `ScriptBenchRunner` + `ClaudeJudge`, default opus tier). Proposal: one added line in `plugins/core/agents/test-writer.md`, whose only tagged task is `b05-read-the-docs`. 131.9 s wall, **$0.6143 total** (base + variant sessions + judge), cap $5.00. Row:
`{source: bench, task_id: b05-read-the-docs, base_pass: true, variant_pass: true, blind_choice: tie, reason: "[A=base · B=variant] ", usd: 0.6143}`.
One sample, so the card's single-flip warning applies. The empty reason is the judge (sonnet, low effort) answering with only a `CHOICE: TIE` line; ParseVerdict keeps the lines above CHOICE, and there were none.

**Verification** (2026-11-03/04, HEAD 924ba45d):
- `bash evals/bench/selftest.sh` → `selftest: OK` (plain / plugin / bad-dir / missing-binary runs, 7 edge-case workdir checks).
- `npm run build` → `✓ built in 16.33s` (tsc clean). `npm test` → 169 files, 1838 tests passed.
- `go vet ./... && go test -timeout 30m -coverprofile ./...` → exit 0, 121 packages ok. `internal/probe` 86.5%, `internal/api` 82.3%, `internal/phaserun` 87.0%. **Gated coverage (CI scope) 84.6%**, floor 70.0%.
- The first plain `make test` exited 2 on six model/effort tests in `internal/phaserun` and `internal/api`, none of them in this phase's diff. They got `claude-haiku-4-5-20251001` and effort `low` because this daemon-spawned session exports `SWARMERY_ROUTE_PHASERUN=active` and `SWARMERY_ROUTE_POLICY=…`, which turn on complexity routing inside the tests. The same run also hit `TestScanNeverWaitsOnModsPass` (timing check, 4.6 s under load). With those two env vars unset, the suite above went green, phaserun and sysscan included.

**Deviations:** `BENCH_AGENT` → `--agent` and hooks-off with a plugin dir go beyond the doc; the spike showed both are needed. not implemented: the "OR: deferral" criterion (D13) — the spike worked and the EITHER branch shipped, so no deferral exists; its box is ticked as "N/A (closed, not satisfied)" at the operator's resume request, and no Follow-up line was added to the plan README because nothing was deferred. **Follow-up:** the phaserun/api model tests should clear the `SWARMERY_ROUTE_*` env themselves (`t.Setenv`), so `make test` also passes inside a daemon run. **Blocked calls:** a Bash `tail` of this doc was blocked by phase-guard; Read worked. **Delegation cost:** none, no subagents. **Cheaper:** have the run env leave out the daemon's own `SWARMERY_ROUTE_*` vars.

**Landed** (ticked 2026-11-04 by the closing session): PR #718 (head `swarm/phase-45267` @ `924ba45d`, the run's last commit) squash-merged into main as `11103c12` at 2026-11-04T06:20:56Z. Guard check on this run: 2 blocked attempts were Bash `tail` calls on the lent doc (Read worked), and the doc-copy mismatch is the text appended to the OR criterion at the operator's resume request. Neither touched code.
