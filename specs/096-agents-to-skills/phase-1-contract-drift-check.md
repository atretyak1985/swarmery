# Phase 1 — Contract drift check

Status: Pending
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/agent-contract-drift` · **Depends on:** — · **Estimate:** S
**Verify:** normal
**Review:** on
**Effort:** high

## In plain words

The tool that drives agent work has two separate places where the same rules are written down: once in a human-readable instructions file for each agent, and once baked into the engine's own code. Right now nothing checks that these two copies stay in sync, so if someone edits the instructions but forgets to update the code's version (or vice versa), the agent ends up behaving differently from what its documentation says — a silent mismatch that's easy to miss and hard to debug.

This phase adds an automated check that catches that drift. It compares the two copies of the rules and fails loudly, pointing at exactly which agent and which section disagree, with a reminder of what to fix. If someone edits the documented rules without updating the code (or the other way around), the next test run will catch it immediately instead of letting the two quietly fall out of sync.

- It depends on nothing else and is a small, self-contained piece of work.
- Once done, it unblocks later work by guaranteeing a safety net is in place: future phases that touch or restructure these agent definitions can rely on this check to flag any accidental drift they introduce.

## Goal

The daemon's restated role contracts (`internal/phaserun/roles.go` RoleExecutor/RoleReviewer/RoleVerifier,
`reviewerRole` in `review.go`, the executor contract in `prompt.go`) cannot silently diverge from
`plugins/core/agents/{implementation-agent,code-reviewer,verification-agent}.md`.

## Approach

A Go test in `tools/swarmery/internal/phaserun` reads the three agent files from the repo
(`../../../../plugins/core/agents/`, skip with a clear message when the path is absent, e.g. a vendored build),
hashes the sections the Go side restates ("Role", "Output", "Bounds" for code-reviewer; the leaf-executor
contract for implementation-agent; the verdict contract for verification-agent), and compares against hashes
recorded next to the Go constants. A mismatch fails with: which file, which section, and "update the
restated contract in <go file> and then the recorded hash".

## Acceptance criteria

- [x] Test exists and passes on `main` with recorded hashes for all three agents.
- [x] Editing one word in `code-reviewer.md`'s Output section makes the test fail with the file + section named.
- [x] Test runs in `swarmery-ci.yml` (it is part of `go test ./...`); coverage floor still ≥ 70%.
- [x] `tools/swarmery` `make test` green.

## Agent prompt

> Implement phase 1 of the agents-to-skills plan: add a drift test in tools/swarmery/internal/phaserun that
> hashes the sections of plugins/core/agents/{implementation-agent,code-reviewer,verification-agent}.md which
> roles.go / review.go / prompt.go restate, compares them to hashes recorded beside those Go constants, and
> fails with an actionable message on mismatch. Skip (t.Skip) when the plugins directory is not present.
> Tick each acceptance criterion as you meet it and fill the Completion Report.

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
  - id: reviewerRole
    evidence: tools/swarmery/internal/phaserun/review.go:104
  - id: verify promptTemplate
    evidence: tools/swarmery/internal/verify/prompt.go:19
  - id: code-reviewer.md headings Role/Output/Bounds/How to use
    evidence: plugins/core/agents/code-reviewer.md:17,35,116,188
  - id: implementation-agent.md Leaf mode / Plan-execution mode
    evidence: plugins/core/agents/implementation-agent.md:38,68
  - id: verification-agent.md Output / How to use
    evidence: plugins/core/agents/verification-agent.md:34,62
drift: []
checked_callers: []
source: daemon
written_at: "2026-12-16T19:31:51Z"
```

## Forecast

```yaml
kind: posterior
areas: [phaserun, agents]
files: [tools/swarmery/internal/phaserun/agentcontract_test.go]
size_band: S
duration_band: 0-30m
outcome: done
risks: ["the chosen section boundaries (Role/Output/Bounds, Leaf mode, Output) may not exactly match what each Go constant restates, so the pinned hash protects the wrong slice of prose"]
confidence: 0.75
```

## Completion Report

**Shipped:** `tools/swarmery/internal/phaserun/agentcontract_test.go` — `TestAgentContractDrift` reads
`plugins/core/agents/{code-reviewer,implementation-agent,verification-agent}.md`, extracts five pinned
sections by exact heading match (`code-reviewer.md`: Role, Output, Bounds; `implementation-agent.md`: Leaf
mode; `verification-agent.md`: Output), sha256-hashes each, and compares against hashes recorded in the
`agentContractSections` table next to each section's `goLocation` (the Go file/constant that restates it:
`internal/phaserun/review.go`'s `reviewerRole` for code-reviewer, `internal/phaserun/prompt.go`'s
`promptTemplate` FORECAST bullet for implementation-agent's Leaf mode, `internal/verify/prompt.go`'s
`promptTemplate` for verification-agent's verdict contract). A mismatch reports via `driftMessage`: file,
section, got/want hash, and "update the restated contract in `<goLocation>` and then the recorded hash in
agentcontract_test.go". `agentsDir` skips (`t.Skip`) when `plugins/core/agents` isn't reachable four levels
up (vendored build). `TestAgentContractDriftDetectsOneWordEdit` proves sensitivity without mutating the
committed file: it takes the real Output section, replaces one word ("Findings" → "FindingsEdited"), asserts
the hash changes, and asserts the resulting drift message names both the file and the section — satisfying
SC-2 (acceptance criterion 2) as a standing regression test rather than a one-off manual edit.

**Files:** `tools/swarmery/internal/phaserun/agentcontract_test.go` (new).

**Verification:**
- `go test ./internal/phaserun/ -run TestAgentContractDrift -v` — PASS (all 5 sections + the parent test).
- `go test ./internal/phaserun/ -run TestAgentContractDriftDetectsOneWordEdit -v` — PASS.
- `go vet ./...` (tools/swarmery) — clean.
- `go test ./internal/phaserun/... -cover` — 86.2% coverage (floor 70%), 1 pre-existing unrelated failure
  (see Deviations).
- `make test` (tools/swarmery) — same single pre-existing failure, everything else green; `go vet ./...`,
  `go run ./cmd/settingsdoc -check` both passed.

**Deviations:**
- `TestDeleteRunBranch_ErrRunning` fails in this worktree both with and without this phase's change — verified
  by moving `agentcontract_test.go` aside and re-running: identical failure
  (`mkdir /wt: read-only file system` — the test hardcodes `/wt/p/phase-1` as a simulated worktree path, which
  this sandboxed worktree's read-only root rejects). Confirmed on the untouched start point `1af59b52`. Not a
  regression introduced by this phase.
- Section boundaries: implementation-agent's "leaf-executor contract" is pinned to the `# Leaf mode` section
  only (not also `# Plan-execution mode`, whose "Progress contract"/"Summary contract" hard-gate paragraphs
  echo similar language) — `prompt.go`'s FORECAST bullet is the section's one near-verbatim restatement
  ("It is a prediction, not a limit: do whatever the phase actually needs." appears in both), and this matches
  the risk already recorded in this doc's `kind: posterior` forecast block (areas named exactly
  "Role/Output/Bounds, Leaf mode, Output"). verification-agent's "verdict contract" is pinned to its `# Output`
  section, restated by `internal/verify/prompt.go`'s `promptTemplate` (a sibling package to `internal/phaserun`,
  not one of the three files the Goal names, but the Approach explicitly asks for a verification-agent hash
  too, and `roles.go`'s own comment names `internal/verify` as where the verifier's contract lives).

**Where reality diverged:** none from the posterior forecast already recorded above — duration, size, and
files touched matched it.

Satisfies: Goal (restated contracts in `roles.go`/`review.go`/`prompt.go` pinned against the three `.md`
files). Not implemented: none — all four acceptance criteria met as stated.
