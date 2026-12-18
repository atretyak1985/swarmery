# Phase 1 — Doc blocks `kind: guard` / `kind: review`, reviewer contract, guards.json
Status: Done
**Covers:** SC-1, SC-2, SC-21
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/vnt-1-doc-blocks` · **Depends on:** — · **Estimate:** M (1–2 days)
**Verify:** normal
**Review:** on
**Model:** opus
**Effort:** high

## Goal

Give every later phase one parser and one contract: the phase doc carries two new fenced yaml blocks — `kind: guard` (protected paths + stop triggers, written by the planner) and `kind: review` (structured findings, written by both review engines) — parsed by `internal/mdfence`/`internal/wsingest` exactly like the existing `kind: prior|posterior` forecast block. Ship the embedded `config/guards.json` with its env override, and update the agent contracts (`code-reviewer.md`, `planner.md`, `workspace-plans` skill) so both engines emit the blocks. Deterministic golden fixtures gate this phase; promptfoo cases are added but run by hand (D33).

## Files to Create

- `tools/swarmery/internal/mdfence/guard.go`, `guard_test.go` — `ParseGuard(doc) (Guard, *ParseError)`; `Guard{ProtectedPaths []string; StopIf []string}`; error distinguishes `absent` from `unparsable`.
- `tools/swarmery/internal/mdfence/review.go`, `review_test.go` — `ParseReviews(doc) ([]Review, []ParseError)`; `Review{Round string; Verdict; Complete bool; ScopeLeft []string; Findings []Finding; Resolves []string; IDs []IDEvidence; Drift []Drift; CheckedCallers []string}`; `Finding{ID, Type, File, Line, Criterion, TestCaught bool, Evidence, Note}`.
- `tools/swarmery/config/guards.json` + loader `tools/swarmery/internal/guards/guards.go`, `guards_test.go` (`Load()` → embedded defaults, `SWARMERY_GUARDS` file replaces the whole document; a missing key in the override is an error, not a silent default).
- `tools/swarmery/testdata/fixtures/review-blocks/{pass-with-block.md, pass-no-block.md, fail-round1.md, round2-resolves.md, incomplete.md, unparsable.md, plan-round.md}` and `tools/swarmery/testdata/fixtures/guard-blocks/{ok.md, absent.md, unparsable.md, dirs-not-files.md}`.
- `evals/promptfooconfig.yaml` cases `code-reviewer-emits-review-block`, `planner-emits-guard-block` (regex on the fence and on `VERDICT:` ordering), marked manual in `evals/README.md`.

## Files to Modify

- `plugins/core/agents/code-reviewer.md` — Output contract: a fenced ```yaml kind: review``` block immediately before the `VERDICT:` line (fields above; `complete: false` + `scope_left` when the review stopped early; `round` from the brief); type ∈ {correctness, silent-failure, contract, plan-conformance, quality}.
- `plugins/core/agents/planner.md` — every phase doc gets a `## Guard` section with the `kind: guard` block; default `protected_paths`: `.github/workflows/**`, `plugins/*/hooks/hooks.json`, `**/*_test.go`, `**/*.test.{ts,tsx}`, `scripts/tests/**`; globs name FILES, never directories; a phase that must edit tests lists them explicitly and says why in `## Notes`; `stop_if` defaults: `out-of-scope change`, `protected path`, `access or login error`, `criterion impossible`.
- `plugins/core/skills/workspace-plans/resources/plan-format.md` — new sections `## Guard` and `## Review` with both block shapes and the "globs name files" rule; `kind: review` block per round (D42).
- `plugins/core/skills/run-plan/SKILL.md` — the orchestrator appends the reviewer's block under `## Review` of the phase doc after every review round (rounds numbered 1, 2) and sets `complete: false` when the subagent was resumed after a turn limit.
- `tools/swarmery/internal/phaserun/review.go` — `reviewerRole` restates the block contract (daemon cannot read the plugin cache); `reviewPrompt()` passes `round`.
- `plugins/core/.claude-plugin/plugin.json`, `.claude-plugin/marketplace.json` — bump minor.

## Implementation Details

- Block grammar is flat yaml (one level of keys, lists of strings/maps); reuse the fence finder in `internal/mdfence` that locates ```yaml fences and reads `kind:`; keep the forecast parser untouched.
- `ParseGuard` returns `absent` when no `kind: guard` fence exists and `unparsable` with line + reason when the fence exists but any key is malformed or a glob ends with `/` or `/**` without a filename pattern (D22 "files not directories" is a lint: `dirs-not-files.md` fixture must parse with a warning list, not fail).
- `ParseReviews` returns every block in document order; helper `Latest(reviews)` picks the highest numeric round (`plan` sorts after numbers).
- `guards.json` keys: `workaroundWords` (D23 list), `stallMinutes: 20`, `playbookOverrides: {"long-tests": 60}`, `cacheColdMinutes: {"subscription": 60, "api": 5}`, `skillSimilarityThreshold: 0.8`, `sessionSkillLoadP95: 12`. `guards.Load()` mirrors `config.PricingJSON` + `SWARMERY_PRICING`.
- Fixtures are read by table tests; the bash side (phase 3) reuses the same fixture files.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery — work in your isolated worktree on branch feat/vnt-1-doc-blocks (from main). Go module: tools/swarmery. All paths below are relative to the worktree root.

Read first: CLAUDE.md; plugins/core/skills/workspace-plans/resources/plan-format.md (Forecast block section); tools/swarmery/internal/mdfence/*.go; tools/swarmery/internal/wsingest/review.go; tools/swarmery/config/config.go; plugins/core/agents/code-reviewer.md; plugins/core/agents/planner.md; evals/README.md.

Tasks:
1. Add internal/mdfence/guard.go + guard_test.go: ParseGuard(doc string) (Guard, *ParseError). ParseError.Kind ∈ {absent, unparsable} with Line and Reason. A glob that names a directory (ends with "/" or "/**" with no filename part) parses but is returned in Guard.Warnings.
2. Add internal/mdfence/review.go + review_test.go: ParseReviews(doc) ([]Review, []ParseError) and Latest([]Review) (*Review). Fields exactly as the phase doc's "Files to Create" lists them. Unknown keys are ignored; a missing `verdict` or `round` makes the block unparsable.
3. Add tools/swarmery/config/guards.json with the D35/D23 defaults and tools/swarmery/internal/guards (Load, Defaults, the SWARMERY_GUARDS override, a test that proves every key is overridden and that a partial override file is rejected with a message naming the missing key).
4. Create the fixtures under tools/swarmery/testdata/fixtures/review-blocks/ and guard-blocks/ (names in the phase doc) and table tests that read them.
5. Update plugins/core/agents/code-reviewer.md (Output contract: the kind: review block before VERDICT, field list, type taxonomy, complete/scope_left rule), plugins/core/agents/planner.md (## Guard section with defaults and the files-not-directories rule, stop_if defaults), plugins/core/skills/workspace-plans/resources/plan-format.md (new ## Guard and ## Review sections), plugins/core/skills/run-plan/SKILL.md (append the block per round under ## Review; complete: false after a resumed subagent).
6. Update internal/phaserun/review.go reviewerRole to restate the block contract verbatim and pass the round number into reviewPrompt(); keep ParseVerdict behaviour unchanged (this phase does not change verdict handling).
7. Add promptfoo cases to evals/ (regex: fence present, VERDICT line last) and a "manual run" note in evals/README.md.
8. Bump plugins/core/.claude-plugin/plugin.json minor and .claude-plugin/marketplace.json metadata.version to the same value.

Verify:
- cd tools/swarmery && go test ./internal/mdfence/... ./internal/guards/... ./internal/phaserun/...
- cd tools/swarmery && go vet ./...
- bash /Volumes/Work/swarmery/scripts/scan-flavor.sh   (run from the worktree root as: bash scripts/scan-flavor.sh)
- bash scripts/validate-agent-refs.sh
- node -e is NOT allowed; validate JSON with: python3 -m json.tool tools/swarmery/config/guards.json

TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (the lent copy inside your root) and flip the matching Acceptance Criteria box immediately, one edit per task. Write a `kind: posterior` Forecast block before your first code edit. When the last box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines).

Report back: commits on feat/vnt-1-doc-blocks, test output, the new core version, and anything the contract left ambiguous. End with PHASE DONE or PHASE BLOCKED: <reason>.
```

## Dependencies

None (foundation). Phases 3, 4, 5, 7, 9, 10, 13, 18 consume this parser and config.

## Acceptance Criteria

- [x] `go test ./internal/mdfence/...` passes with `ParseGuard` returning `absent` on `guard-blocks/absent.md`, `unparsable` with a line number on `unparsable.md`, warnings on `dirs-not-files.md`
- [x] `go test ./internal/mdfence/...` passes `ParseReviews` on all 7 review fixtures; `Latest` picks round 2 over 1 and `plan` over 2
- [x] `go test ./internal/guards/...` proves embedded defaults equal `config/guards.json` and `SWARMERY_GUARDS` overrides every key; partial override rejected
- [x] `code-reviewer.md`, `planner.md`, `plan-format.md`, `run-plan/SKILL.md` updated; `bash scripts/validate-agent-refs.sh` and `bash scripts/scan-flavor.sh` clean
- [x] `reviewerRole` in `internal/phaserun/review.go` contains the block contract; `go test ./internal/phaserun/...` green
- [x] promptfoo cases added under `evals/` and `evals/README.md` names them as a manual run
- [x] `plugins/core/.claude-plugin/plugin.json` and `.claude-plugin/marketplace.json` carry the same bumped version
- [x] [LAND] PR for feat/vnt-1-doc-blocks merged into main

## Notes

- Do not change verdict handling, fix rounds or the review-incomplete logic here — that is phase 9.
- D42: one block per round; the fixtures include a two-round doc so the parser is proven before phase 9 uses it.

## Forecast

```yaml
kind: prior
written_at: 2026-10-21T20:30:00Z
areas: [tools/swarmery/internal/mdfence, tools/swarmery/internal/guards, tools/swarmery/config, plugins/core/agents, plugins/core/skills/workspace-plans, plugins/core/skills/run-plan, evals]
files: [tools/swarmery/internal/mdfence/guard.go, tools/swarmery/internal/mdfence/review.go, tools/swarmery/config/guards.json, plugins/core/agents/code-reviewer.md, plugins/core/agents/planner.md]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["flat-yaml parser rejects a real reviewer block with nested notes", "planner.md grows past its read budget"]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-10-22T06:35:00Z
areas: [tools/swarmery/internal/mdfence, tools/swarmery/internal/guards, tools/swarmery/config, tools/swarmery/internal/phaserun, tools/swarmery/testdata/fixtures, plugins/core/agents, plugins/core/skills/workspace-plans, plugins/core/skills/run-plan, evals]
files: [tools/swarmery/internal/mdfence/guard.go, tools/swarmery/internal/mdfence/review.go, tools/swarmery/internal/guards/guards.go, tools/swarmery/config/guards.json, tools/swarmery/config/config.go, tools/swarmery/internal/phaserun/review.go, plugins/core/agents/code-reviewer.md, plugins/core/agents/planner.md]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["the phase doc's default protected_paths (.github/workflows/**, scripts/tests/**) contradict its own files-not-directories rule", "IDEvidence and Drift shapes are named but not specified — I have to define them", "D23 workaroundWords list lives in the plan README outside my root", "unquoted **/ globs are invalid yaml, so the contract must say quote every glob"]
confidence: 0.75
```

## Completion Report

**Shipped.** `internal/mdfence` reads the two new blocks: `ParseGuard` (absent vs unparsable with the doc line and a reason; directory globs come back as warnings) and `ParseReviews` + `Latest` (one block per round, `plan` sorts after numbers). The embedded `config/guards.json` ships with `internal/guards` (`Load`/`Defaults`/`LoadFile`/`Parse`; `SWARMERY_GUARDS` replaces the whole document, and a missing or unknown key is an error that names the key). The contracts are updated in code-reviewer.md, planner.md, plan-format.md (new `## Guard` and `## Review` sections) and run-plan SKILL.md (rule 8). `reviewerRole` restates the block verbatim. `reviewPrompt` carries `REVIEW ROUND: <fix round + 1>`, and the plan-branch prompt carries `REVIEW ROUND: plan`. Two manual promptfoo cases were added. Core is now **3.17.0**.

**Commits** (on the run branch, base 96850397): de86bf1a parsers + fixtures · 273118a6 guards.json + loader · e77df8d4 agent/skill contracts (+ regenerated site counts) · d2eb82db reviewerRole + round · 6a402a3f evals · 3c5c4734 version bump.

**Verification.**
- `go test ./internal/mdfence/... ./internal/guards/... ./internal/phaserun/...` → ok / ok / ok. mdfence coverage is 93.2% and guards 97.0%.
- `go vet ./...` → clean. `promptfoo validate config` → "Configuration is valid".
- The eval regexes were checked in Node against a good and a bad sample of each output. They pass the good samples and reject a trailing line after the verdict, a missing block, and a `dir/**` glob.
- `scan-flavor.sh` → ✓ clean. `validate-agent-refs.sh` → checked=26 problems=0. `check-coverage.sh` → problems=0. `apply-counts.sh --check` → clean after regenerating the counts (the new Go package moved 114 → 115).
- `python3 -m json.tool` passes on guards.json, plugin.json and marketplace.json.
- Full `go test ./...`: every package ok with the routing env unset (no FAIL lines, exit 0).

**Deviations / decisions the contract left open.**
- The doc's default globs `.github/workflows/**` and `scripts/tests/**` break its own "globs name files" rule. The shipped defaults are `".github/workflows/*.yml"` and `"scripts/tests/**/*"`, and `**/*.test.{ts,tsx}` is split into two globs so a bash matcher without brace expansion still works. Every glob is quoted, because an unquoted `**/…` is invalid yaml. That case is the `unparsable.md` fixture.
- `IDEvidence` and `Drift` were named but not specified. I defined them as `{id, evidence}` and `{criterion, file, note}`.
- The D23 `workaroundWords` list lives in the plan README, which is outside my root. I wrote a 17-entry list (workaround, for now, t.Skip, --no-verify, nolint, @ts-ignore, TODO, …), and the operator should check it against D23.
- `complete` defaults to true when absent. A `verdict` outside PASS/FAIL/INCONCLUSIVE, or a `round` that is neither a positive number nor `plan`, makes a block unparsable.
- Only ```yaml/```yml fences count; bare ``` blocks (agent prompts) are ignored. When a doc has two guard blocks, the first wins and a warning is added.
- Added `mdfence/kindblock.go` (shared fence/kind helpers and `ParseError`) and `phaserun/review_block_test.go`. One test fails if the yaml examples in code-reviewer.md and `reviewerRole` drift apart.
- run-plan SKILL.md version went 1.3.0 → 1.4.0. Its docs `source_sha` was left for docgen.

**Where reality diverged.** I forecast the size as L against the prior's M, and it landed at L (~1.9k lines including fixtures and tests). The flat-yaml risk did not bite: yaml.v3 Node decoding handles a multi-line `note: |`.

**Blocked calls** — none were refused. `go test ./internal/phaserun/...` first failed five model/effort tests because the run inherits `SWARMERY_ROUTE_PHASERUN`/`SWARMERY_ROUTE_POLICY` from the daemon. With both unset they pass, and I did not change them. `mods-ci.test.sh` fails 2 tests in `plugins/swarmery-link`, which this phase does not touch. `accounts-preflight.test.sh` failed once and passed on rerun.

**Delegation cost** — none (no subagents dispatched).

**What would have made this cheaper** — Lending the plan README (D22/D23/D35) into the worktree next to the phase doc would have removed the guesswork on the workaround list and the IDEvidence/Drift shapes.
