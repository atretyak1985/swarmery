# Phase 5 — Planning-time lint: falsifiable criteria + out-of-scope block
Status: Done
**Covers:** SC-6
**Repo:** `swarmery` · **Branch:** `feat/criteria-lint` · **Depends on:** 1 · **Estimate:** S
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** medium

## In plain words

Найдешевше місце, щоб упіймати поганий критерій, це сам план, ще до коду. Ця фаза вчить демон помічати критерії без перевірного стану провалу, наприклад «працює коректно». Також кожна фаза отримує розділ «Поза обсягом»: що не чіпати. Виконавець бачить цей розділ у своєму промпті й перечитує його перед кожним комітом, бо такі правила найчастіше губляться, коли агент стискає контекст. Лінти лише підказують і нічого не блокують.

## Goal

- Lint `criterion_vague` (effective quality ≥ standard): an unmarked criterion contains a vague word and has neither a backtick code span nor a digit.
  - English vague words: works, properly, correctly, good, nice, robust, appropriate, as expected, user-friendly, clean, fast, should.
  - Ukrainian vague words: коректно, правильно, добре, зручно, швидко, як очікується.
- Lint `out_of_scope_missing` (≥ standard): the phase doc has no `## Out of scope` section.
- The phase-run prompt carries the `## Out of scope` section verbatim, under a heading telling the executor to re-read it before every commit. This happens at every level when the section exists.
- The planner prompt (`internal/planning/prompt.go`, PHASE B list) requires an `## Out of scope` section in every phase doc and a falsifiable check in every criterion.

## Files to Create / Files to Modify

- Modify `tools/swarmery/internal/wsingest/doclint.go`: add `LintCriteriaVague(md string) []ForecastLint` and `LintOutOfScope(md string) []ForecastLint`. Call them from the place the other phase lints are collected, gated by the phase's quality header or project level. Find that place with `grep -n "LintOperatorUnmarked(" internal/wsingest/*.go`.
- Create `tools/swarmery/internal/wsingest/criteria_lint_test.go`.
- Modify `tools/swarmery/internal/phaserun/prompt.go` `BuildPromptRun`: extract `## Out of scope` (reuse the section helper in `wsingest/section.go`) and append it as a "SCOPE — re-read before each commit" block.
- Modify `tools/swarmery/internal/planning/prompt.go`: two bullets in PHASE B, covering `## Out of scope` (what the phase must not touch, one line each) and "every criterion names its check: a command, a file, a number or an exact string".
- Modify `plugins/core/skills/workspace-plans/resources/plan-format.md`: add `## Out of scope` to the section order after `## Goal`, plus a short `criterion_vague` note under Acceptance Criteria.
- Modify `plugins/core/agents/planner.md` only if it restates the section order (check with `grep -n "## Goal" plugins/core/agents/planner.md`).

## Implementation Details

- Criteria inside fenced blocks are ignored (use `ListCriteria`).
- Word match is whole-word and case-insensitive.
- **Extends:** workspace-plans: one new section and one lint note, no new skill.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery (tools/swarmery + plugins/core). Isolated worktree, run branch.
Read first: tools/swarmery/internal/wsingest/{doclint.go,classes.go,section.go}; tools/swarmery/internal/phaserun/prompt.go;
tools/swarmery/internal/planning/prompt.go (PHASE B); plugins/core/skills/workspace-plans/resources/plan-format.md.
Tasks:
1. TDD: first commit ONLY tests: wsingest/criteria_lint_test.go (vague without code/digit ⇒ lint; vague with `cmd` ⇒ none;
   [LAND] criterion ⇒ none; fenced ⇒ none; missing Out of scope at standard ⇒ lint; at off ⇒ no lints) and a phaserun
   prompt test (Out of scope section appears verbatim in the run prompt). Commit.
2. Implement; update planning prompt + plan-format.md (+ planner.md if it lists sections). Run the planning prompt golden
   tests if any (grep -rn "PHASE B" internal/planning/*_test.go) and update goldens only for the two new bullets.
Verify:
  cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/wsingest/... ./internal/planning/... -count=1
  cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/phaserun/... -count=1 -timeout 30m
  bash /Volumes/Work/swarmery/scripts/validate-agent-refs.sh
TICK CONTRACT: Status: In progress at start; tick each criterion in THIS doc (lent copy) right after its check passes;
[LAND] not yours; fill ## Completion Report incl. Blocked calls, Delegation cost, What would have made this cheaper.
Report back: commits, test tails, deviations.
```

## Dependencies

Phase 1.

## Acceptance Criteria

- [x] `go test ./internal/wsingest/... -count=1` passes with the six lint cases
- [x] the phase-run prompt contains the doc's `## Out of scope` body verbatim (phaserun test)
- [x] the planning prompt contains the `## Out of scope` and named-check bullets, and `go test ./internal/planning/... -count=1` passes
- [x] `plan-format.md` lists `## Out of scope` in the section order: `grep -n "## Out of scope" plugins/core/skills/workspace-plans/resources/plan-format.md` matches
- [x] [LAND] phase PR merged into main

## Out of scope

- No blocking: lints never refuse a run.
- No change to `[LAND]`/`[MANUAL]` lint behaviour.

## Risks

- Blast radius: `BuildPromptRun` (all phase runs); `LintPhaseDoc` consumers in the Plans UI (sources: rg)
- A false `criterion_vague` adds noise. It is advisory, and the word list is in one place.

## Notes

This doc dogfoods the new section.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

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
  - id: wsingest.Section
    evidence: tools/swarmery/internal/wsingest/section.go:19
  - id: wsingest.ListCriteria
    evidence: tools/swarmery/internal/wsingest/classes.go:114
  - id: quality.Effective
    evidence: tools/swarmery/internal/quality/level.go:164
  - id: quality.ProjectLevel
    evidence: tools/swarmery/internal/quality/level.go:205
  - id: quality.AtLeast
    evidence: tools/swarmery/internal/quality/level.go:87
  - id: lintCodes
    evidence: tools/swarmery/internal/wsingest/doclint_operator_test.go:9
drift: []
checked_callers:
  - tools/swarmery/internal/phaserun/prompt.go:153
  - tools/swarmery/internal/phaserun/prompt.go:207
  - tools/swarmery/internal/api/epics.go:1174
  - tools/swarmery/internal/api/epics.go:1212
  - tools/swarmery/internal/wsingest/epics.go:944
  - tools/swarmery/internal/quality/nochange_test.go:106
  - tools/swarmery/internal/phaserun/quality.go:24
source: daemon
written_at: "2026-12-09T19:46:55Z"
```

## Forecast

```yaml
kind: prior
written_at: 2026-12-09T14:00:00Z
areas: [internal/wsingest, internal/phaserun, internal/planning, plugins/core]
files: [tools/swarmery/internal/wsingest/doclint.go, tools/swarmery/internal/phaserun/prompt.go, tools/swarmery/internal/planning/prompt.go]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["prompt golden tests"]
confidence: 0.75
```

```yaml
kind: posterior
written_at: 2026-12-09T19:25:00Z
areas: [internal/wsingest, internal/phaserun, internal/planning, internal/api, plugins/core]
files: [tools/swarmery/internal/wsingest/doclint.go, tools/swarmery/internal/phaserun/prompt.go, tools/swarmery/internal/planning/prompt.go, tools/swarmery/internal/api/epics.go, tools/swarmery/internal/api/tdd_suites.go, plugins/core/skills/workspace-plans/resources/plan-format.md]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["planning prompt golden", "api lint gating needs the project quality level per plan", "core plugin semver bump for plan-format.md"]
confidence: 0.8
```

## Completion Report

**Shipped (SC-6).** Every criterion except `[LAND]` is ticked.

- `wsingest.LintCriteriaVague` (`criterion_vague`): flags an open, unmarked criterion that uses a vague word (the en + uk list from Goal, kept in one place as `vagueWords`) and has no backtick span and no digit. The match is whole-word, case-insensitive and Unicode-aware, because Go's `\b` is ASCII-only and would never bound a Cyrillic word. It reads criteria through `ListCriteria`, so fenced criteria are skipped. Ticked, `[LAND]` and `[MANUAL]` criteria are skipped too.
- `wsingest.LintOutOfScope` (`out_of_scope_missing`): flags a doc with no `## Out of scope` section, or an empty one. It reads the doc through `Section`.
- `wsingest.LintPlanQuality(md, level)`: the level gate. It runs both lints at `standard` and above and returns nothing at `off`. Every one of these lints skips a doc whose Completion Report is filled, because that doc is history.
- API (`internal/api/epics.go`): the epic payload now appends `LintPlanQuality` to `forecastLints`, next to the other plan lints. The level comes from `quality.Effective`, the resolver the next run uses: the project's `quality.level` (new `planProjectQuality`, which shares a refactored `planProjectJSONPaths` with `planDeclaresTDDSuites`), the doc's `**Quality:**` row, the latest prior forecast's band (`priorBand`) and the kill switch.
- `phaserun`: a new `scopeNote` adds the doc's `## Out of scope` body, verbatim, under `ScopeHeading` ("SCOPE — re-read before each commit…"). It sits ahead of the stop triggers and the phase document. It renders at every level whenever the section exists, and adds nothing when the section is absent, so prompts for docs without the section are byte-identical.
- Planning prompt, PHASE B: two new bullets, one for `## Out of scope` and one for "every acceptance criterion names its check". The golden changed by exactly those two lines.
- `plan-format.md`: `## Out of scope` added to the section order after `## Goal`, plus a short paragraph on each of the two lints. `planner.md` does not restate the section order (`grep -n "## Goal"` finds nothing), so it is unchanged.

**Commits**
- `7bc58004` test(swarmery): pin the criteria and out-of-scope lints and the scope prompt block. Tests only. They failed at this commit with undefined `LintCriteriaVague`, `ScopeHeading` and `scopeNote`.
- `2985c75a` feat(swarmery): lint vague criteria and a missing Out of scope section, carry the section into the run prompt. Includes the new API test `epics_quality_lint_test.go`.
- `9531357f` feat(core): ask planners for an Out of scope section and a named check per criterion. Covers the planning prompt, the golden, `prompt_scope_test.go`, `plan-format.md`, and core 3.41.0 → 3.42.0 in `plugin.json` and `marketplace.json`.

**Verification**
- `go test ./internal/wsingest/... ./internal/planning/... -count=1`: `ok wsingest 28.2s`, `ok planning 43.3s`.
- `go test ./internal/phaserun/... ./internal/api/... -count=1 -timeout 30m`, run with `SWARMERY_ROUTE_*` unset: `ok phaserun 434.4s`, `ok api 707.1s`.
- `scripts/validate-agent-refs.sh`: `checked=26 problems=0`.
- `scripts/scan-flavor.sh`: `✓ clean`.

**Deviations**
- Gating is done by a new wrapper, `LintPlanQuality(md, level)`. The two spec'd functions keep their `(md string) []ForecastLint` signatures. With the wrapper, the "at off ⇒ no lints" case can be tested inside wsingest.
- Additions the doc did not list: the API wiring and its test, the `tdd_suites.go` refactor, and the core semver bump (the repo convention for any plugin change).
- Unrelated local finding: `gofmt -l` with the local Go 1.27 flags `internal/planning/revise_prompt_test.go` and `internal/repoprovider/push_test.go`. Both files are pre-existing and untouched here; this is the known local-toolchain-vs-CI mismatch.

**Where reality diverged.** The prior forecast did not include `internal/api`. "Gated by the phase's quality header or project level" needs the project's `quality.level`, and only the API handler, which reads the plan's project.json, has it. That added `epics.go` and `tdd_suites.go`. Size and duration stayed in their bands.

**Blocked calls.** One. The `phase-guard` hook refused a Bash `tail` of this lent doc, so I edited the doc with Read/Edit instead.

**Delegation cost.** None. No subagents.

**What would have made this cheaper.** The doc could have named `internal/api/epics.go:1200` as the place the plan lints are collected. The `grep LintOperatorUnmarked(` hint points there, but the doc does not say the level gate needs API-side project reading.
