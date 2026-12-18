# Phase 18 — Skill audit lints + weekly routine
Status: Done
**Covers:** SC-19
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/vnt-18-skill-audit` · **Depends on:** 1 · **Estimate:** M (1 day)
**Verify:** off
**Review:** on

## Goal

Keep the system from growing back to 42 agents (D16, D35). sysscan already lints `agent_dead` (0 event mentions in 30 days; 94 findings today). Add three deterministic lints — `skill_dead` (no `Skill` event with this `skill_id` in 30 days), `skill_desc_similar` (a pair of skill descriptions with token Jaccard ≥ `skillSimilarityThreshold`), `session_skill_load_high` (a project whose p95 of distinct skills loaded per session over 30 days exceeds `sessionSkillLoadP95`) — into `config_lint_findings`, visible in System hub next to `agent_dead`. A seeded weekly Haiku routine reads the findings through the API and writes `workspace/retro/skill-audit-<date>.md` with a «before proposing a new agent, check these skills to extend» section. The first report is compared with what the operator already knows is unused.

## Files to Create

- `tools/swarmery/internal/sysscan/skillaudit.go`, `skillaudit_test.go` — the three rules; Jaccard over lower-cased description tokens minus a small stopword list; p95 over `events` grouped by session.
- `tools/swarmery/config/routines/skill-audit.json` — weekly (Monday 09:00 local), steps: `command` `swarmery skill-audit --json` → `ai-prompt` (haiku) producing the markdown → `command` that writes it to `<workspace>/retro/skill-audit-<date>.md` (the executor passes the previous step's output as a file path; follow the memory-review routine's pattern).
- `tools/swarmery/testdata/fixtures/skillaudit/{events.sql, skills.sql}`.

## Files to Modify

- `tools/swarmery/internal/sysscan/lint.go` — rule constants + registration in the lint sync (per-rule sync so other writers are untouched).
- `tools/swarmery/cmd/swarmery` — `skill-audit [--json]` printing the current findings and the per-project p95 table.
- `tools/swarmery/internal/routines/seed.go` — register the routine (model `haiku`).
- `tools/swarmery/web/src/pages/system/*` — the three rules render with the existing severity chips; a «skills to extend first» hint on the Agents tab linking to the latest audit report.
- `plugins/core/agents/planner.md` and `plugins/core/skills/workspace-plans/resources/plan-format.md` — «before a phase proposes a new agent or skill, name the existing skill it extends or why none fits»; `plugins/core/.claude-plugin/plugin.json` + marketplace bump.

## Implementation Details

- `skill_dead` severity `info` (advisory, like `agent_dead`); `skill_desc_similar` `warn` with both skill names in the message; `session_skill_load_high` `warn` per project.
- Similarity pairs are reported once (ordered by name); the threshold comes from `guards.Load()`.
- The routine writes into the workspace `retro/` dir of the `swarmery` project only (System project), not per consumer project.
- The lints never delete or merge anything (idea boundary).

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery — isolated worktree, branch feat/vnt-18-skill-audit from main (phase 1 merged). Go module tools/swarmery; web in tools/swarmery/web. Paths relative to the worktree root.

Read first: CLAUDE.md; tools/swarmery/internal/sysscan/lint.go (agent_dead, claude_md_oversized, per-rule sync); tools/swarmery/internal/findings/findings.go; tools/swarmery/internal/guards/guards.go; tools/swarmery/config/routines/memory-review.json and internal/routines/memory_review_seed_test.go; tools/swarmery/internal/routines/{step.go,executor.go}; tools/swarmery/web/src/pages/system/ (lint rendering).

Tasks:
1. sysscan/skillaudit.go: skill_dead, skill_desc_similar (Jaccard, stopwords, threshold from guards), session_skill_load_high (p95 from events per session, threshold from guards); fixtures + tests (a skill with a Skill event → not dead; two near-identical descriptions → one pair finding; p95 above threshold → finding).
2. Register the rules in the lint sync; System hub renders them (vitest for the chip/labels; uk+en).
3. cmd/swarmery skill-audit [--json].
4. Seed routine config/routines/skill-audit.json (weekly, haiku) + seed registration + test; the markdown lands at <workspace>/retro/skill-audit-<date>.md with sections: Unused agents (from agent_dead), Unused skills, Similar descriptions, Skills per session, "Before a new agent, extend one of these".
5. planner.md + plan-format.md: the "extend an existing skill first" rule; bump core plugin.json + marketplace metadata.version.
6. Run `swarmery skill-audit --json` against a READ-ONLY copy of the live DB (cp ~/.swarmery/swarmery.db /tmp/vnt18.db) and paste the unused skills list, the similar pairs count at threshold 0.8 (and at 0.7/0.9 for calibration) and the per-project p95 into the Completion Report.

Verify:
- cd tools/swarmery && go test ./internal/sysscan/... ./internal/routines/... -timeout 30m
- cd tools/swarmery/web && npm run build
- cd tools/swarmery/web && npm test
- python3 -m json.tool tools/swarmery/config/routines/skill-audit.json
- bash scripts/validate-agent-refs.sh

TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy in your root) and flip the matching Acceptance Criteria box immediately, one edit per task. Write a `kind: posterior` Forecast block before your first code edit. When the last executable box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines).

Report back with commits, test output, the first audit numbers. End with PHASE DONE or PHASE BLOCKED: <reason>.
```

## Dependencies

Phase 1 (`guards.json`). Must merge before phase 8 (D11).

## Acceptance Criteria

- [x] three lint rules with tests: a skill with a Skill event is not `skill_dead`; near-identical descriptions produce one `skill_desc_similar` pair; p95 above threshold produces `session_skill_load_high`
- [x] rules appear in System hub with severity chips; `npm test` + `npm run build` green
- [x] `swarmery skill-audit --json` prints findings + p95 table; seeded weekly routine valid and registered (seed test)
- [x] routine output lands at `<workspace>/retro/skill-audit-<date>.md` with the five sections (executor test with a temp workspace)
- [x] planner.md and plan-format.md carry the «extend an existing skill first» rule; core version bumped
- [x] first audit on the live copy: unused skills list, similar-pair counts at 0.7/0.8/0.9, per-project p95 in the Completion Report
- [x] [MANUAL] the operator confirms the first report matches their known unused set (note under `### Live check <date>`)
- [x] [LAND] PR for feat/vnt-18-skill-audit merged into main

## Notes

- Report and advice only; nothing is deleted or merged (idea boundary).

## Forecast

```yaml
kind: prior
written_at: 2026-10-21T20:30:00Z
areas: [tools/swarmery/internal/sysscan, tools/swarmery/internal/routines, tools/swarmery/config/routines, plugins/core/agents, tools/swarmery/web/src/pages/system]
files: [tools/swarmery/internal/sysscan/skillaudit.go, tools/swarmery/config/routines/skill-audit.json, plugins/core/agents/planner.md]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["events.skill_id sparse for older sessions → many false skill_dead; state the window in the message", "routine command step cannot pass the ai-prompt output as a file without executor support"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-10-23T00:20:00Z
areas: [tools/swarmery/internal/sysscan, tools/swarmery/internal/routines, tools/swarmery/config/routines, tools/swarmery/cmd/swarmery, tools/swarmery/internal/api, tools/swarmery/web/src/pages/system, plugins/core/agents, plugins/core/skills/workspace-plans]
files: [tools/swarmery/internal/sysscan/skillaudit.go, tools/swarmery/internal/sysscan/lint.go, tools/swarmery/internal/routines/executor.go, tools/swarmery/config/routines/skill-audit.json, tools/swarmery/cmd/swarmery/skill_audit_cli.go, tools/swarmery/internal/api/system_insights.go, tools/swarmery/web/src/pages/system/InsightsTab.tsx, plugins/core/agents/planner.md]
size_band: L
duration_band: 2h-4h
outcome: done
risks: ["events.skill_id AND events.agent_id are never populated by the ingester (0 of 291 skill_use rows carry skill_id; 94 of 94 live agents are agent_dead) — usage must be matched by the payload NAME, the same attribution the System hub already uses; agent_dead gets the same name match or the audit's 'Unused agents' section lists every agent", "the executor has no way to hand one step's output to the next — needs SWARMERY_PREV_OUTPUT (file path) for command steps and a {{prev_output}} placeholder for ai-prompt steps", "Haiku may drop items or a section from long lists — the write step must check the five headings and fail loudly", "no API serves a workspace retro file, so the Agents-tab hint needs a small read-only endpoint for the latest report", "new info findings change System hub headline counts that api tests may pin"]
confidence: 0.6
```

## Completion Report

**Shipped.** sysscan `skillaudit.go` computes one audit that the linter files into `config_lint_findings`: `agent_dead` + `skill_dead` (info), `skill_desc_similar` (warn; target `skill_pair:<a>:<b>`, both names in the message, one row per folded-name pair), and `session_skill_load_high` (warn; target `project:<id>`). Thresholds come from `guards.Load()`. A broken `SWARMERY_GUARDS` skips the two threshold rules for that pass: it is logged, their rows are left untouched, and nothing falls back to a default. New `swarmery skill-audit [--json] [--similarity] [--p95] [--window]` command, read-only (`OpenNoMigrate` + `query_only`). New `config/routines/skill-audit.json` routine, `skill-audit-weekly`: Monday 09:00, audit JSON → `haiku` prompt → save to `<root>/swarmery/workspace/retro/skill-audit-<date>.md`; the save step checks the five headings. `seed.go` now has a `ShippedSeedFiles` list. API: the dead list carries skills, plus new `insights.skillAudit` / `skillAuditReport` fields and `GET /api/system/skill-audit/report`. Web: an Insights "Skill audit" section with `SeverityChip`, and an Agents-tab «skills to extend first» hint linking to `#skill-audit`, in en and uk. core 3.18.0: planner "Extend before adding" plus a plan-format `**Extends:**` line.

**Commits** (branch `swarm/phase-42813`): `9b7c9501` lints · `bb3ef8a7` CLI + routine + executor hand-over · `cb93a6dd` System hub API + web · `5fa6ec4d` core 3.18.0 · `716bfe4d` frontmatter-preload attribution.

**Verification.** `go test ./internal/sysscan/... ./internal/routines/... -timeout 30m` → ok sysscan 7.9s, ok routines 18.5s · `go test ./cmd/swarmery -run SkillAudit` ok · `go test ./internal/api -run 'SkillAudit|Insights|TestComputeInsights|TestSystem'` ok 42.6s · full `go test ./internal/api/ -timeout 30m` (597s, under load) → one failure, `TestPhaseRun_OptionalBody_StartsRunAsBefore` (model = haiku), which is the daemon leaking `SWARMERY_ROUTE_PHASERUN`/`SWARMERY_ROUTE_POLICY` into this shell — with `env -u` on both, `-run TestPhaseRun_` → ok 44.4s · `npm run build` exit 0 · `npm test` 109 files / 1160 tests passed · `biome lint` clean · `python3 -m json.tool …/skill-audit.json` ok · `validate-agent-refs.sh` checked=26 problems=0 · `scan-flavor.sh` ✓ clean · `apply-counts.sh --check` clean after regenerating (REST routes 262→263) · `check-coverage.sh` 111/111.

### First audit — live copy
Snapshot `VACUUM INTO /tmp/vnt18.db` from `~/.swarmery/swarmery.db` (opened `mode=ro`), window 2026-09-22T21:21Z → 2026-10-22T21:21Z.
- **Unused agents:** 71 of 94 live. Before this phase the agent_id-only `agent_dead` flagged 94 of 94.
- **Unused skills:** 143 rows (141 distinct names) of 204 live; 19 used (run-plan 36 sessions, workspace-plans 23, systematic-debugging 14, workco-go-standards 11, sk-commit 10, brainstorming 9, session-closeout 8, architecture-map 5, …).
  - core (18): api-contract, area-lessons, automation, c4-architecture-docs, docker-build, founder-reality-check, git-commit, html-reporting, jira-tasks, mermaid-viewer, migration-check, monitoring, monorepo-coordination, pr-generator, refactor-plan, sprint-review, sre-operations, supply-chain-security
  - superpowers (12): diagnosing-superpowers, dispatching-parallel-agents, executing-plans, finishing-a-development-branch, receiving-code-review, requesting-code-review, subagent-driven-development, test-driven-development, using-git-worktrees, using-superpowers, verification-before-completion, writing-plans
  - infra-pack (10): aws-cicd-auth, gcp-cicd-auth, github-actions-cicd, gitlab-ci-cd, gitops-promotion, helm-chart-expert, infrastructure-as-code, keycloak, kubernetes-deployment, release-promotion
  - jira-pack (6): jira-access-preflight, jira-config, jira-delivery, jira-escalation, jira-triage, jira-writeback · uav-pack (2): embedded-systems, mavlink-integration · graphify-pack: graphify · graft-pack: graft · architecture-pack: visual-explainer · claude-eng-pack (5): all · figma (16): all · atlassian (6): all · claude-code-setup, claude-md-management, frontend-design: 1 each
  - global local (21): algorithmic-art, brand-guidelines, built-in-browser, canvas-design, chrome-browser, computer-use, deep-research, docs, docx, google-workspace, import-memory, internal-comms, mcp-builder, morning, pdf, pptx, skill-creator, slack-gif-creator, theme-factory, web-artifacts-builder, xlsx
  - project-local (39): api-contract, automation, devnext-operations, docker-build, embedded-systems, gcp-cicd-auth, git-commit, gitlab-ci-cd, gitnexus-{cli,debugging,exploring,guide,impact-analysis,refactoring,projecta}, gitops-promotion, helm-chart-expert, html-reporting, infrastructure-as-code, jira-tasks, keycloak, kubernetes-deployment, mavlink-integration, migration-check, monitoring, multi-repo-coordination, nanhub-handler, workco-{angular-ui,architecture-nav,event,martini-handler,migration,wire-contract}, projectd-docs-site, refactor-plan, release-promotion, projecta-mermaid-viewer, skylab-bench-power, supply-chain-security
- **Similar pairs:** 0.7 → 2 · 0.8 → 2 · 0.9 → 1. The two pairs are `core:mermaid-viewer ~ projecta-mermaid-viewer` at 1.00 (a project copy of a core skill under another name) and `figma:figma-use-figjam ~ figma:figma-use-slides` at 0.85.
- **Per-project p95 (distinct skills per skill-loading session):** ProjectA 6 (17 sessions, max 6) · ProjectC 3 (45, max 3) · swarmery 3 (37, max 5) · WorkCo 2 (11, max 2) · project-e 2 (5, max 2). The limit is 12, so there are no `session_skill_load_high` findings today.

**Deviations.**
1. The ingester never fills `events.skill_id` or `events.agent_id` (0 of 291 `skill_use` rows have one). Usage is therefore matched by name — the Skill tool's `input.skill`, a slash prompt's `<command-name>`, `subagent_type`, or a skill preloaded in the frontmatter of an agent that ran — and the FK columns still count when set. `agent_dead` moved to the same match.
2. The executor had no step-to-step hand-over, so I added one: `$SWARMERY_PREV_OUTPUT` (a temp file) for command steps and `{{prev_output}}` for ai-prompt steps.
3. "Reads the findings through the API" became `swarmery skill-audit --json`, which reads the DB through the same code the linter uses.
4. `internal/api` was not in the file list: I added the endpoint and `AttachWorkspaceRoot`.
5. p95 counts only sessions that loaded at least one skill.

**Deferrals and limits.** Skills injected by a hook (`superpowers:using-superpowers`) leave no event, so they read as unused. The routine is not seeded on the live daemon yet. The p95 limit of 12 is twice the highest p95 observed (6); worth recalibrating to about 8.

**Where reality diverged.** The prior said M/90m–4h and five areas. The work was L: it also touched the routine executor, `internal/api`, `cmd/swarmery` and the site counts, because both prior risks came true (the FK columns are empty, and the executor had no hand-over).

**Blocked calls:** none. **Delegation cost:** none — no subagents. **What would have made this cheaper:** a phase doc that said `events.*_id` are never populated and that routine steps cannot pass output to each other.
