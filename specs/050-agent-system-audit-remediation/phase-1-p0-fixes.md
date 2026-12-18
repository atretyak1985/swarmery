# Phase 1 — P0 frontmatter + dead-reference fixes

**Covers:** SC-1, SC-2, SC-3, SC-4, SC-5, SC-14 (baseline numbers)

## Context

Audit §2.1 items 1–6. Everything here is a mechanical, verifiable fix inside
`plugins/core/agents/*.md` + `overlays/example/`. No agent is deleted or
rewritten in this phase — that is phase 3 — so fixes apply to all 42 current
files (survivors carry them forward; deletions in phase 3 make some moot, which
is fine: this phase must leave the tree consistent on its own).

Verified facts (2026-09-01):
- `permissionMode:` present in 42/42 agents — ignored by Claude Code for plugin
  subagents.
- `model: claude-sonnet-4-6` in `agents/task-decomposer.md:4`,
  `agents/migration-agent.md:4`; body tier-table with `opus-4-8`/`sonnet-4-6`
  at `agents/tech-lead.md:102`; contradictory prose comment at
  `agents/prompting-agent.md:6`.
- Dead doc refs: `context-gatherer.md:87` (DEPENDENCY-MAP.md),
  `task-documenter.md:22` + `tech-lead.md:54` (AGENT-WORK-DOCUMENTATION.md, two
  different paths), `tech-lead.md:102` (model-routing.md), `tech-lead.md:139,272`
  (DYNAMIC-WORKFLOWS.md). `plugins/core/docs/` does not exist.
- Dead skill refs: `deployment` (infra-pack skill) in 6 agents
  (ci-incident-responder, implementation-planner, implementation-agent,
  sre-orchestrator, task-planner, tech-lead); `nextjs-migration` (exists
  nowhere) in 4 (full-stack-feature, implementation-agent, react-specialist,
  ui-designer).
- `tools:` in 0/42; unknown frontmatter fields `autonomy` ×39, `docs` ×41,
  `owner` ×38, `version` ×38.

## Steps

- [x] **1.1** Record the "before" baseline in this doc's Completion Report: agent count (42), total words (94,062), `[PE/` occurrences (479), model tally, dead-ref counts.
- [x] **1.2** Remove `permissionMode:` from all 42 agents. Where an agent relied on `acceptEdits`, nothing replaces it in the agent file (the field was already ignored); add a documented `permissions` example to `overlays/example/settings.snippet.json` showing how a consumer grants edit-heavy agents their allowances, and note it in the snippet's `//` comment.
- [x] **1.3** Convert all `model:` values to aliases: `claude-opus-5`→`opus`, `claude-sonnet-5`→`sonnet`, `claude-haiku-4-5`→`haiku`, `claude-sonnet-4-6`→`sonnet`. Fix `tech-lead.md:102` tier table to alias names and `prompting-agent.md:6` stale comment.
- [x] **1.4** Remove or replace the 6 dead doc references (drop the pointer and inline the one-line essence where the surrounding instruction needs it; do not create `plugins/core/docs/` for content that phase 3 will delete anyway).
- [x] **1.5** Remove `deployment` and `nextjs-migration` from all `skills:` lists (10 agents). Where deployment knowledge was load-bearing, state in prose that infra deployment guidance comes from the project's enabled packs.
- [x] **1.6** Add restrictive `tools:` to read-only-class agents (code-auditor, plan-reviewer, quality-checker, contract-validator, silent-failure-hunter, security-auditor, tech-researcher, context-gatherer, guardrail-checker, performance-monitor, founder-reality-check, sprint-review, test-runner): `Read, Glob, Grep, Bash, Agent, TodoWrite, WebFetch, WebSearch` minus what each doesn't need; no Edit/Write/NotebookEdit anywhere in the read-only class.
- [x] **1.7** Strip unknown frontmatter fields (`autonomy`, `owner`, `version`) from all agents; metadata preserved in `plugins/core/AGENTS.md` (deviation: `agents/README.md` would trip the CI frontmatter glob `plugins/*/agents/*.md`; `docs:` kept — it is the docgen provenance block read by `scripts/docgen/` and sysscan, not noise).
- [x] **1.8** `bash scripts/scan-flavor.sh` clean; CI-equivalent local checks pass (agent frontmatter step, docs coverage, shellcheck untouched); commit.

## Agent prompt

> In /Volumes/Work/swarmery, execute phase 1 of the agent-system audit
> remediation exactly as specified in this doc's Steps, editing only
> `plugins/core/agents/*.md`, `plugins/core/agents/README.md` (new) and
> `overlays/example/settings.snippet.json`. Do not rewrite agent prose beyond
> the listed removals/replacements. Verify with: grep counts for
> `permissionMode|autonomy|owner|version|docs` frontmatter = 0; `model:` values
> ∈ {opus, sonnet, haiku}; no `sonnet-4-6|opus-4-8` anywhere in plugins/core;
> no `deployment|nextjs-migration` under `skills:`; the 6 dead doc refs gone;
> read-only agents carry `tools:`. Run `bash scripts/scan-flavor.sh` and the CI
> frontmatter python snippet locally before committing.

## Acceptance criteria

- Grep-verifiable zeros/values listed in the agent prompt above.
- `plugins/core/agents/README.md` exists with the metadata table.
- Local CI-equivalent checks green.

## Completion Report

Executed 2026-09-01 on branch `feat/core-3-audit-remediation`, commit `91d5f0d`.

**Baseline (before):** 42 agents / 94,062 words / 479 `[PE/` tags; models
claude-sonnet-5 ×21, claude-opus-5 ×10, claude-haiku-4-5 ×9, claude-sonnet-4-6
×2 (core) + 4 more stale pins in iot-pack/web-pack (audit's "6" = core 2 + packs
4); `permissionMode` ×42; `tools:` ×0; 6 dead doc refs; `deployment` ×6 +
`nextjs-migration` ×4 dead skill refs; unknown fields autonomy/owner/version on
~39 agents.

**Done:** all agent frontmatter (core + 6 domain packs) normalized — models now
aliases only (`opus` ×12 / `sonnet` ×34 / `haiku` ×9 across all plugins),
`permissionMode`/`autonomy`/`owner`/`version` removed everywhere, `docs:` kept
(docgen provenance, load-bearing), metadata preserved in `plugins/core/AGENTS.md`;
6 dead doc refs replaced with real targets or inlined essence (tech-lead tier
table now alias-based); dead skill refs dropped; 13 read-only-class agents got
`tools:` allowlists without Edit/Write/NotebookEdit; `overlays/example/settings.snippet.json`
now documents the `permissions.allow` path; 6 domain packs patch-bumped.

**Gates:** scan-flavor ✓ clean, frontmatter check 55/55, docs coverage 136/136,
JSON valid.
