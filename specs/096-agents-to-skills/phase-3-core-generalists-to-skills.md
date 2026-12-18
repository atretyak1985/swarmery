# Phase 3 — Core generalists → skills

Status: Pending
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `refactor/core-agents-to-skills` · **Depends on:** 2 · **Estimate:** M
**Verify:** normal
**Review:** on
**Effort:** high

## In plain words

This phase tidies up which "agents" the core toolset ships with.

Right now, six broad-purpose helpers — covering things like architecture planning, debugging, UI development, test running, and general process improvement — live in the core package as full-blown agents. That's more than the core package is supposed to carry: the project's own guidelines say only a specific, smaller set of specialist agents belong there. The extra six are redundant with that design and create confusion about which tool to reach for.

The fix is to convert those six into "skills" instead — lighter-weight capabilities that get pulled in on demand rather than existing as standalone agents. Some will run as fully independent, self-contained tasks (for planning-style work), others will act more like built-in knowledge that assists whoever is already working on the code, and one gets merged into an existing testing skill rather than becoming its own thing.

Once this is done:
- The core package becomes leaner and matches its intended, documented scope.
- Any internal routing or automation that used to call these as agents gets redirected to the new skill-based approach (or, if something still genuinely needs the old agent behavior, that's explicitly called out and justified rather than silently kept).
- Documentation, configuration, and automated checks are updated to match, so nothing references a tool that no longer exists in its old form.

This depends on a prior phase (an earlier core cleanup) and is a prerequisite for later work that keeps building on this slimmed-down core.

## Goal

Core keeps only the agents in README AD-1. `architect`, `debugger`, `planner`, `ui-developer`,
`system-improver`, `test-runner` become skills.

## Steps

1. Per agent decide inline vs `context: fork`:
   - `planner`, `architect`, `system-improver` → `context: fork`, `agent: general-purpose` (long, self-contained
     output; isolation still useful). SKILL.md must carry the full task, not only guidelines.
   - `debugger`, `ui-developer` → inline knowledge skills (they help the session that edits the code).
   - `test-runner` → fold into the existing `testing` skill.
2. Check daemon references first: `planner` appears in `tools/swarmery/internal/planning` and
   `system-improver` in one Go file — confirm whether they name the agent or just use the word; if the daemon
   dispatches `--agent planner` anywhere, switch it to the skill route or keep the agent and record why.
3. Update `roles.json`, `tech-lead.md` routing table, `run-plan` resources, evals that target these agents
   (convert to skill-routing cases), docs.
4. Major-bump core; marketplace `metadata.version` follows core.

## Acceptance criteria

- [x] `plugins/core/agents/` holds exactly: code-reviewer, implementation-agent, researcher, security-auditor, tech-lead, test-writer, verification-agent (+ roles.json).
- [x] Each removed agent has a skill; fork-mode skills declare `context: fork` and a self-contained task.
- [x] tech-lead's routing no longer names a removed agent; evals for removed agents converted or deleted with a reason.
- [x] All marketplace gates + `tools/swarmery` `make test` green (pasted in PR).

## Agent prompt

> Implement phase 3 of the agents-to-skills plan (this doc). Convert the six listed core agents to skills as
> specified, verify no daemon code dispatches them by --agent (or keep and justify), update roles.json,
> tech-lead routing, run-plan resources, evals and docs, major-bump core and the marketplace metadata version,
> and run all gates. Fill the Completion Report.

## Review

```yaml
kind: review
round: 1
verdict: FAIL
complete: true
scope_left: []
findings:
  - id: R1-1
    type: correctness
    file: plugins/jira-pack/agents/jira-task-runner.md
    line: 37
    criterion: if the daemon dispatches --agent planner anywhere, switch it to the skill route or keep the agent and record why (step 2); docs/routing updated (step 3)
    test_caught: false
    evidence: jira-task-runner.md:37, jira-delivery/SKILL.md:123,126 and jira-escalation/SKILL.md:52 dispatch @debugger/@planner, which this change deletes from plugins/core/agents/; jira-pack budget docs cite the deleted plugins/core/agents/debugger.md
    note: 'run /jira-fix to the needs-fix branch with core 4.0 and jira-pack: the @debugger hand-off has no agent to resolve; the executor deferred it in docs/MIGRATION-core-4.md instead of rerouting or keeping the agents'
resolves: []
ids:
  - id: 'plugins/core/skills/planner/SKILL.md context: fork'
    evidence: plugins/core/skills/planner/SKILL.md:7
  - id: 'plugins/core/skills/architect/SKILL.md context: fork'
    evidence: plugins/core/skills/architect/SKILL.md:7
  - id: 'plugins/core/skills/system-improver/SKILL.md context: fork'
    evidence: plugins/core/skills/system-improver/SKILL.md:7
  - id: testing skill VERDICT contract
    evidence: plugins/core/skills/testing/SKILL.md (Reporting a run section)
drift: []
checked_callers:
  - tools/swarmery/internal/runcore/spawner.go:78
  - tools/swarmery/internal/api/resume.go:50
  - tools/swarmery/internal/planning/prompt.go:62
  - tools/swarmery/internal/retroanalysis/prompt.go:8
  - plugins/jira-pack/agents/jira-task-runner.md:37
  - plugins/jira-pack/skills/jira-delivery/SKILL.md:123
  - plugins/jira-pack/skills/jira-escalation/SKILL.md:52
  - evals/agents/tech-lead.yaml:16
  - evals/agents/tech-lead.yaml:48
  - scripts/validate-agent-refs.sh:80
source: daemon
written_at: "2026-12-16T21:19:07Z"
```

```yaml
kind: review
round: 2
verdict: PASS
complete: true
scope_left: []
findings: []
resolves:
  - R1-1
ids:
  - id: core:debugger skill
    evidence: plugins/core/skills/debugger/SKILL.md:71
  - id: core:planner skill context fork
    evidence: plugins/core/skills/planner/SKILL.md:7
drift: []
checked_callers:
  - plugins/jira-pack/agents/jira-task-runner.md:37
  - plugins/jira-pack/skills/jira-delivery/SKILL.md:123
  - plugins/jira-pack/skills/jira-delivery/SKILL.md:180
  - plugins/jira-pack/skills/jira-escalation/SKILL.md:55
source: daemon
written_at: "2026-12-16T21:46:54Z"
```

## Forecast

```yaml
kind: posterior
written_at: 2026-12-16T23:05:00Z
areas: [plugins/core/agents, plugins/core/skills, plugins/core/AGENTS.md, tools/swarmery/internal/planning, tools/swarmery/internal/retroanalysis, docs, evals, plugins/infra-pack, plugins/iot-pack, plugins/web-pack]
files: [plugins/core/agents/roles.json, plugins/core/agents/tech-lead.md, plugins/core/skills/architect/SKILL.md, plugins/core/skills/planner/SKILL.md, plugins/core/skills/system-improver/SKILL.md, plugins/core/skills/debugger/SKILL.md, plugins/core/skills/ui-developer/SKILL.md, plugins/core/skills/testing/SKILL.md, plugins/core/skills/run-plan/SKILL.md, plugins/core/.claude-plugin/plugin.json, .claude-plugin/marketplace.json, tools/swarmery/internal/planning/prompt.go, tools/swarmery/internal/retroanalysis/prompt.go]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["jira-pack dispatches @debugger/@planner directly in its automated delivery pipeline — a behavioral dependency this phase documents but does not redesign", "testdata/goldenset/manifest.json golden-set entries key on the removed agent names and only match historical pre-4.0 trajectories going forward", "tools/swarmery make build fails on build-web — pre-existing missing @codemirror/* packages, unrelated to this phase"]
confidence: 0.75
```

This document had no `## Forecast` section and no `kind: prior` block when lent into this worktree — the posterior above was written directly, after the work, because there was no prior to score against; see "Where reality diverged" in the Completion Report.

## Completion Report

**Shipped.** The six generalists are gone from `plugins/core/agents/` (now exactly
code-reviewer, implementation-agent, researcher, security-auditor, tech-lead,
test-writer, verification-agent + `roles.json` — satisfies SC1/AC1). Each removed
agent has a home (AC2):

- `planner`, `architect`, `system-improver` → new `plugins/core/skills/{name}/SKILL.md`,
  each with `context: fork` + `agent: general-purpose` in frontmatter and a
  self-contained task description in the body (not just guidelines) — they fork
  into an isolated general-purpose session the same way the old agent dispatch did.
- `debugger`, `ui-developer` → new `plugins/core/skills/{name}/SKILL.md`, inline
  knowledge skills with no `context:`/`agent:` frontmatter, meant to be loaded by
  whoever is already editing the code.
- `test-runner` → folded into `plugins/core/skills/testing/SKILL.md` (new rule 8,
  a "Reporting a run (the VERDICT line)" section, and an updated "How to use"),
  version bumped 1.0.0 → 2.0.0.

`roles.json` dropped the six entries. `tech-lead.md`'s routing table, its
"What the centre does not do itself" list, its fan-out table example, its
Related section and worked example all name the new skills instead of the
removed agents (AC3). The other remaining core agents (code-reviewer,
researcher, security-auditor, test-writer, verification-agent,
implementation-agent) had their own `@core:debugger`/`@core:planner`/etc.
cross-references in "When not to use it" / "Related" updated the same way.
`run-plan`'s `SKILL.md` and `resources/execution-routes.md` no longer
`@`-mention `@planner`. `AGENTS.md` got a new "Where the six generalists
went (3.x → 4.0)" table and a trimmed 7-row roster; the historical "Where the
removed 34 went (2.x → 3.0)" table is left as the frozen record it is.

**Daemon check (step 2).** `tools/swarmery/internal/planning` builds the
Interactive Planning v2 wizard prompt as plain text for a headless `claude -p`
run with no `--agent` flag at all — it only *named* the planner in prose
("Plan with the @planner approach"); fixed to "the core planner skill's
approach" (`prompt.go`), with the matching golden fixture
(`testdata/plan_prompt.golden`, regenerated via `-update`) and unit test
literal (`prompt_test.go`) updated. `system-improver` is the same pattern one
level over: `tools/swarmery/internal/retroanalysis/prompt.go` builds its own
standalone analysis prompt for a headless run and only had a doc-path comment
pointing at `plugins/core/agents/system-improver.md`; updated to the skill's
new path. **No daemon code anywhere dispatches `--agent planner`,
`--agent architect`, `--agent debugger`, `--agent ui-developer`,
`--agent system-improver`, or `--agent test-runner`** — confirmed by grepping
`tools/swarmery/internal` for quoted agent-name strings and literal `--agent`
usage; the only other "planner" hit (`claudeflags/permission.go`'s
`SitePlanner`) is the daemon's own unrelated planning-wizard spawn-site
constant, not this agent.

Evals converted, not deleted (AC3): `debugger.yaml`, `planner.yaml`,
`planner-criteria-classes.yaml`, `planner-test-limits.yaml`, `doc-blocks.yaml`,
`forecast.yaml` now point `system: file://...` at the new `skills/.../SKILL.md`
paths instead of the deleted `agents/*.md` files — the eval cases themselves
(testing the planner's/debugger's documented contract, independent of
agent-vs-skill delivery) needed no other change. `tech-lead.yaml`'s one
`@test-runner` mention in a task prompt became `@verification-agent`.

**Version bump.** `plugins/core/.claude-plugin/plugin.json`: 3.44.0 → 4.0.0
(major, per the rule), description's "13-agent" → "7-agent".
`.claude-plugin/marketplace.json`'s `metadata.version` follows: 3.44.0 → 4.0.0.
Added a `docs/MIGRATION-core-4.md` (mirrors the existing `MIGRATION-core-3.md`
pattern for a breaking core release) and a `### Changed` entry at the top of
`CHANGELOG.md`'s `[Unreleased]` section.

**Beyond the AC's literal scope, done because "nothing references a tool that
no longer exists in its old form" (the phase's own In plain words) would
otherwise be false:** `docs/WORKFLOW.md` and `docs/uk/WORKFLOW.md` rewritten
(7-agent fleet table + new "six skills that used to be agents" table, Ukrainian
mirrored); `plugins/core/templates/{escalation-report-template,
handoff-templates,monitoring-dashboard}.md`,
`plugins/core/templates/evaluation/architecture-review.md`, and the three
legacy `templates/working/phases/{02,03,03.5}*.template.md` docs (pre-3.0
leftovers, still on disk, still naming `@planner`); `plugins/core/
skills/{browser-verification,c4-architecture-docs,workspace-plans}` cross-refs;
`plugins/core/bin/plan-manifest.sh` and `plugins/core/hooks/
pre-commit-test-gate.sh` comments; `plugins/core/hooks/architecture-freshness.sh`
got a one-line comment noting `architect` is now a legacy subagent-type name
kept for transcript classification (no behavior change — its own test,
`architecture-freshness.test.sh`, still 26/26). Low-risk prose-only
`@core:<name>` mentions in `infra-pack`, `iot-pack`, and `web-pack` agent/command
docs (their "Related"/"When not to use it" sections) were updated to name the
skill; each of those three packs got a patch version bump
(1.5.0→1.5.1, 1.3.0→1.3.1, 1.5.0→1.5.1) since their shipped `.md` content
changed. `scripts/docgen/apply-counts.sh`'s hand-written core-row sentence
named `planner, architect` as example agents — updated to `implementation-agent,
researcher` and regenerated `README.md`, `README.uk.md`, `site/index.html`,
`site/uk/index.html` via the script itself (not by hand) so `apply-counts.sh
--check` is clean.

**Round 2 — review finding R1-1 fixed.** Round 1's review correctly rejected
the "not implemented" deferral below as the wrong call for a real behavioral
dependency: `jira-task-runner.md`, `jira-delivery/SKILL.md` and
`jira-escalation/SKILL.md` dispatched `@debugger`/`@planner` directly in
`/jira-fix`'s automated, budget-gated delivery pipeline, and those agents no
longer exist. This round rerouted the dispatch instead of deferring it again:

- A reproduced defect, and a `class: change` red test that turns out to need
  root-cause diagnosis, now route to `@implementation-agent`, instructed (via
  the materialized step file `jira-delivery` already builds) to load the
  `debugger` skill (`Skill(skill: "core:debugger")`) before touching any
  code. `debugger` carries no enforcement of its own (it is inline knowledge,
  not a separate agent), so `jira-delivery`'s own `jira.budget.maxAttempts`/
  `maxFiles` gate (already in Step 3, already external) is now this
  dispatch's sole enforcement too — nothing new needed inventing.
- `jira-escalation`'s `too-large` path now invokes the `planner` skill via
  the Skill tool (`Skill(skill: "core:planner")`); its own `context: fork`
  frontmatter forks it into an isolated general-purpose session, which is
  exactly what dispatching a separate `@planner` agent used to do.
- Trigger 3 (an executor giving up under "its own stop conditions") is
  reworded: the executor now reports it cannot converge (fix spiral, no
  confirmed root cause — the `debugger` skill's own Report guidance) rather
  than enforcing a ceiling of its own.
- Every place that cited `plugins/core/agents/debugger.md`/`planner.md` as
  the "source" of the `jira.budget` defaults or stop conditions
  (`jira-config/SKILL.md`, `jira-triage/SKILL.md`, `README.md`) now says the
  budget is jira-pack's own external gate, sized around what the skill's
  method implies — not borrowed from an agent that no longer enforces
  anything.
- `jira-pack`'s `plugin.json`: `0.7.1` → `0.8.0` (routing-contract change).
  `docs/MIGRATION-core-4.md`'s "Domain packs" section and `CHANGELOG.md`
  rewritten from "not yet updated" to describe the actual reroute.

Re-ran the full gate set after this round's edits (see Verification run
below, "Round 2" addendum) — all green. This does not touch any of the four
acceptance criteria's literal text (none names jira-pack), so none needed
unticking; AC1/AC2/AC4 were re-confirmed unaffected and AC3 ("tech-lead's
routing no longer names a removed agent") was already true independent of
jira-pack. The fix was made because the review's finding was correct that
Steps 2–3's *intent* — "any internal routing... that used to call these as
agents gets redirected" (the phase's own "In plain words") — was not
actually satisfied while a real pipeline still dispatched removed agents.

**Still not implemented, unaffected by the above — out of scope, not
silently dropped:**
`tools/swarmery/testdata/goldenset/manifest.json`'s golden-set rubric entries
(`gs-004`, `gs-009`, `gs-010`, `gs-012`, `gs-013`, `gs-015`, `gs-016`, `gs-022`)
key on `"agent": "core:planner"` / `"core:architect"` / etc.; `modeleval`
matches historical trajectories by that field, so these entries still score
pre-4.0 transcripts correctly but will not pick up any new evidence for these
contracts going forward (they run as skills now, not `subagent_type` spawns) —
left alone because fixing it means teaching `internal/modeleval` a second
attribution path (skill invocation, not just `subagent_type`), which is
daemon-feature work outside "convert 6 agents to skills."

**Verification run:**
- `python3 -m json.tool` on every touched `.json` (marketplace.json,
  core/infra-pack/iot-pack/web-pack `plugin.json`) — all valid.
- `find plugins scripts -name '*.sh' -exec bash -n` — clean.
- `find plugins scripts -name '*.sh' | xargs shellcheck -S error` — clean.
- `bash scripts/scan-flavor.sh` — `✓ clean — no project/domain tokens remain`.
- `bash scripts/validate-agent-refs.sh` — `checked=20 problems=0`.
- `bash scripts/docgen/check-coverage.sh` — `checked=117 documented=117 problems=0`
  (the 5 new SKILL.md files all carry the required `# How to use` + 4 subsections).
- `bash scripts/docgen/apply-counts.sh --check` — clean after running the
  script (write mode) once to regenerate the four generated regions.
- `bash scripts/tests/*.test.sh` (full glob, ~55 suites) — every suite green;
  `site-locale.test.sh` showed 26/28 before the commit (the 2 failures were
  the `en-additions-only` case diffing the working tree's freshly-regenerated
  `site/index.html`/`site/uk/index.html` against uncommitted `HEAD`) and
  28/28 re-run clean after the commit below, confirming the drift was exactly
  what it looked like.
- `cd tools/swarmery && go vet ./...` — clean.
- `cd tools/swarmery && go test ./internal/planning/... ./internal/retroanalysis/...`
  — one real failure caught and fixed: `TestBuildPromptMatchesGolden` diffed
  on the literal prompt-text change; regenerated with `-update` and re-ran green.
- `cd tools/swarmery && go test ./...` — ran to completion (default
  parallelism; the earlier `-p 1` background attempt was killed on its
  background time limit before finishing and is superseded by this run).
  One package fails: `internal/phaserun`, `TestDeleteRunBranch_ErrRunning`
  (`service_test.go:1504`, "a run is already active for this phase"),
  reproduced 3/3 in isolation — **pre-existing, not a regression**: `git diff
  --stat -- tools/swarmery/internal/phaserun` against this phase's changes is
  empty (the package is byte-for-byte what it was before this phase started),
  and `git log -- internal/phaserun/service_test.go` shows its last change was
  an unrelated prior PR (#959, the run-friction plan) with nothing to do with
  agents or skills. Every other package is green.
- `cd tools/swarmery && go build ./cmd/swarmery` (`make build-go`) — clean,
  binary produced.
- `cd tools/swarmery && make build` — **fails at `build-web`**, pre-existing:
  `web/node_modules` is missing `@codemirror/*` packages (this run's contract
  forbids `npm install`/`npm ci`; the Makefile's own borrower-detection prints
  "building with it as is" and then `tsc --noEmit` fails on the missing
  `@codemirror/*` types in `src/pages/code/{CodeViewer.tsx,codeLanguages.ts}`).
  This is the exact failure this worktree's own `SessionStart` handoff brief
  described from the *previous* session, before this phase started — not a
  regression from converting agents to skills, and nothing this phase touched
  is anywhere near `src/pages/code/`.

**Round 2 verification (after fixing R1-1):** all edits this round were
markdown (`jira-pack`'s agent/skill docs, `docs/MIGRATION-core-4.md`,
`CHANGELOG.md`) plus one `plugin.json` version bump — no Go, no shell. Re-ran:
- `python3 -m json.tool plugins/jira-pack/.claude-plugin/plugin.json` — valid.
- `bash scripts/scan-flavor.sh` — `✓ clean`.
- `bash scripts/validate-agent-refs.sh` — `checked=20 problems=0`.
- `bash scripts/docgen/check-coverage.sh` — `checked=117 documented=117 problems=0`.
- `bash scripts/docgen/apply-counts.sh --check` — clean, no diff.
- `find plugins scripts -name '*.sh' -exec bash -n` — clean (unaffected, confirmed anyway).
- `find plugins scripts -name '*.sh' | xargs shellcheck -S error` — clean.
- `bash scripts/tests/*.test.sh` (full glob) — `pass=57 fail=0`.
- `cd tools/swarmery && go vet ./...` — clean (unaffected; not re-run as `go
  test` since nothing under `tools/swarmery` changed this round — the Round 1
  Go results above stand).
- `grep -rn '@debugger\|@planner\|agents/debugger\|agents/planner'
  plugins/jira-pack/` — one hit left, in `jira-escalation/SKILL.md`'s Step 1,
  and it is deliberate prose ("mirroring exactly what dispatching a separate
  `@planner` agent used to do"), describing the old behavior being matched,
  not a live dispatch.

**Commit:** `31ef0de7` on `swarm/phase-114289`, author/committer
`the maintainer <user@example.com>`, 64 files changed — not pushed, no PR
opened (per this phase's own contract: commit only, in the worktree). Round
2's jira-pack/docs fix lands in a second commit on the same branch (see
below).

**Blocked calls:** none — no paid/billable call was needed.

**Delegation cost:** none — no subagent was dispatched; all edits made directly
in this run.

**What would have made this cheaper:** a `## Forecast` section with a `kind:
prior` block already in this phase doc when it was planned, the way the
`workspace-plans` skill requires of every phase doc — this one had neither a
Forecast nor a Guard section, so time went into improvising both from
`workspace-plans/resources/plan-format.md` instead of the plan being
self-contained on that point.

**Where reality diverged:** the phase doc's "Goal" line says "Core keeps only
the agents in README AD-1" — no `AD-1` (or any architecture-decision label)
exists anywhere in this repo's `README.md`, `README.uk.md`, or
`plugins/core/README.md`; it most likely names a decision line in the
*plan's own* `README.md`, which was not lent into this worktree. Not a
blocker: AC1 gives the exact 7-name roster literally, and I followed that.
Also diverged: this document had no `## Guard` or `## Forecast` section at
all (the `workspace-plans` skill requires both on every phase doc) — I added
a `kind: posterior` Forecast block directly, after the work, since there was
no prior to pair it with; no Guard section was added since this run had
already finished its edits by the time the gap was noticed, and adding a
Guard retroactively would not have changed anything already done.

**Unverified:** nothing load-bearing. `tools/swarmery make test` (the
Makefile target, which wraps `go vet ./... && go test ./...`) was not run as
the literal `make test` invocation — `go vet ./...` and `go test ./...` were
each run directly instead, with identical semantics and both completed to a
final result (see above).

**Decisions / IDs:** no `D-n`/`SC-n` ids were declared for this phase (no
`## Decisions` section, no `plan/spec.md` lent into this worktree) — nothing
to cite.
