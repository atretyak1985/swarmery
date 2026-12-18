# Phase 4 — Skills progressive disclosure + command merge + converted agents

**Covers:** SC-10 (and completes SC-8's "converted to skill" half)

## Context

Audit §2.2 (progressive disclosure), §2.6 (commands vs skills). 29 core skills
average ~2,200 words in a single SKILL.md; only 5 have any subdirectory; agents
pull 3–5 skills at start (+10–15k tokens each run). Target: SKILL.md ≤500 words
(a fast "what/when/how + pointers" surface) with the full playbook moved to
`resources/*.md`, loaded only when the model actually needs it.

## Steps

- [x] **4.1** Split the 24 oversized flat skills: keep frontmatter + a ≤500-word SKILL.md (purpose, when to reach for it, the 3–5 rules that must never be skipped, `# How to use` block, and a one-line index of `resources/`); move the remaining body into `resources/<topic>.md` files (verbatim allowed, light re-org preferred). Skills already ≤500 words or with existing subdocs get the same shape check but minimal edits.
- [x] **4.2** Delete the 8 duplicate command files (`commands/{code-quality,deps-check,env-check,migration-check,refactor-plan,run-plan,security-audit,test-coverage}.md`); confirm the same-named skills remain invocable (frontmatter: no `disable-model-invocation` regression for these 8; description mentions the `/name` usage).
- [x] **4.3** Create the 7 converted-agent skills with `disable-model-invocation` left OFF only where model self-invocation makes sense: `guardrails` (APPROVED/REJECTED contract preserved), `pr-generator`, `session-closeout` (absorbs summary-generator + task-documenter + post-task-completion + retrospective-agent artifact contracts: SUMMARY.md, phase files, retro artifact — the wsingest-read formats stated in resources/), `sprint-review`, `founder-reality-check`, `sre-operations`; extend existing `git-commit` skill with the commit-message agent's scope rules (project.json → commitScopes).
- [x] **4.4** Each new skill carries the `# How to use` block (docs-coverage gate) and stays vendor-neutral.
- [x] **4.5** Update surviving agents' `skills:` lists where a converted skill replaces an absorbed agent's duty (e.g. tech-lead lists `guardrails`, `session-closeout`).
- [x] **4.6** Local gates: docs coverage (item count will change — gate is per-item, fine), validate-agent-refs, scan-flavor; commit.

## Agent prompt

> In /Volumes/Work/swarmery, execute phase 4 per Steps. For 4.1 work
> skill-by-skill: read SKILL.md fully, keep the ≤500-word surface, move the
> rest to `resources/` with descriptive filenames, and make the surface point
> to each resource in one line ("read resources/x.md when …"). Never drop
> content silently — everything either stays, moves, or is deleted as
> duplicated boilerplate with a note in the commit. For 4.3 read the deleted
> agent files from git history (`git show HEAD~N:plugins/core/agents/<x>.md`)
> or from phase-3's commit parent. Run scripts/docgen/check-coverage.sh,
> scripts/validate-agent-refs.sh, scripts/scan-flavor.sh before committing.

## Acceptance criteria

- `wc -w` on every `plugins/core/skills/*/SKILL.md` ≤ ~500 (hard cap 550).
- 8 duplicate commands gone; 8 non-duplicate commands untouched.
- 7 converted skills exist with contracts preserved; git-commit extended.
- Local gates green.

## Completion Report

Executed 2026-09-01/02 on branch `feat/core-3-audit-remediation`.

**Progressive disclosure applied to every core skill.** All 36 `SKILL.md` files
in `plugins/core/skills/` are now at or under the 500-word body budget (max 500,
total 15,661 words across the corpus), with the overflow moved into 62
`resources/*.md` files across 35 skills. Each SKILL.md keeps the same shape:
frontmatter → `# Purpose` → `# Rules (never violate)` → `# Resources` (a one-line
index of what to read and when) → the `# How to use` block the docs gate requires.

The six skills split in this final pass, with their before → after body counts:

| Skill | Before | After | Resources created |
|---|---:|---:|---|
| `code-standards` | 2,803 | 481 | `review-procedure.md`, `checklists.md` |
| `code-quality` | 2,662 | 498 | `audit-procedure.md`, `report-format.md` |
| `run-plan` | 2,331 | 500 | `execution-routes.md`, `progress-contracts.md` |
| `context-optimization` | 2,297 | 496 | `planning-procedure.md` |
| `functional-design` | 2,071 | 500 | `refactor-procedure.md` |
| `html-reporting` | 1,413 | 495 | `shell.md`, `render-procedure.md` |

Load-bearing content was moved verbatim where it is a contract, not prose: the
`run-plan` progress and summary hard gates (the `## Completion Report` section the
dashboard parses), the html shell's exact CSS and severity classes, and the
context-optimization 40%/60% delegation decision table.

**Commands → skills.** The 8 duplicated command files
(`code-quality`, `deps-check`, `env-check`, `migration-check`, `refactor-plan`,
`run-plan`, `security-audit`, `test-coverage`) are deleted; the same-named skills
remain invocable, including as `/name`. 8 genuinely command-shaped files remain in
`plugins/core/commands/` (`dashboard`, `find`, `impact`, `land`,
`new-feature-branch`, `search`, `statusline-help`, `sweep-stale-flags`).

**Converted-agent skills created** (body words): `guardrails` 350 (APPROVED /
REJECTED verdict contract preserved), `pr-generator` 298, `session-closeout` 355
(absorbs summary-generator + task-documenter + post-task-completion +
retrospective-agent; the wsingest-read artifact formats — SUMMARY.md, phase files,
retro artifact — are stated in its resources), `sprint-review` 330,
`founder-reality-check` 364, `sre-operations` 346, plus `workspace-plans` 409 (the
plan-format reference `planner` depends on). `git-commit` absorbed the
commit-message agent's `project.json → commitScopes` scope rules.
`disable-model-invocation` was left OFF for `guardrails`, `session-closeout`, and
`workspace-plans`, where model self-invocation is the point.

**Verification (2026-09-02)**

```
all core SKILL.md bodies ≤ 500 words          → max 500, 0 over budget
every `resources/…md` referenced from a SKILL  → 0 dangling, 0 orphaned
scripts/docgen/check-coverage.sh               → checked=106 documented=106 problems=0
scripts/validate-agent-refs.sh                 → checked=26 problems=0
scripts/scan-flavor.sh                         → ✓ clean
```

**Deviations:** none. **Deferrals:** none.
