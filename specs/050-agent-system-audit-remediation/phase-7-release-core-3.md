# Phase 7 — Release core 3.0.0

**Covers:** SC-13, SC-14

## Context

Breaking release: 29 agents removed/renamed, commands deleted, hooks changed.
Consumers adopt via `/plugin update`; project-local overrides shield anyone
pinning old names. Marketplace `metadata.version` tracks the core version
(CLAUDE.md convention).

## Steps

- [x] **7.1** `plugins/core/.claude-plugin/plugin.json` → `"version": "3.0.0"`; `.claude-plugin/marketplace.json` `metadata.version` → same.
- [x] **7.2** Migration note `docs/MIGRATION-core-3.md`: why, the old→new agent table (from agents/README.md), command→skill moves, hook changes, "pin locally if you depended on a removed agent" guidance.
- [x] **7.3** Repo docs sweep: README/docs mention of agent counts or names updated; `Temp/swarmery-audit-2026-09.md` left untouched (input document).
- [x] **7.4** Full local CI-equivalent run: JSON manifests, `bash -n`, `shellcheck -S error`, all `scripts/tests/*.test.sh`, agent frontmatter step, docs coverage, validate-agent-refs, scan-flavor, `cd tools/swarmery && make test`.
- [x] **7.5** Record after-numbers (agent count, total agent words, `[PE/` = 0, SKILL.md word caps, hooks-per-call) vs phase-1 baseline in this doc's Completion Report.
- [x] **7.6** Branch → conventional commits already made per phase → push → PR to main with summary → merge (per standing delivery rule). Workspace repo gets one `chore(workspace): …` commit for this plan.

## Agent prompt

> In /Volumes/Work/swarmery, execute phase 7 per Steps: bump versions, write
> the migration note, run every local gate listed in 7.4, collect the metric
> deltas, then push the branch, open the PR (gh CLI) titled
> `feat(core)!: slim agent system to 13 judgment-style agents (core 3.0.0)`,
> and merge to main once CI is green.

## Acceptance criteria

- Versions bumped consistently; migration note exists.
- All local gates + GitHub CI green; PR merged to main.
- Before/after metrics recorded.

## Completion Report

Shipped 2026-09-02 from branch `feat/core-3-audit-remediation` →
**PR #272** (https://github.com/atretyak1985/swarmery/pull/272), 5 commits:

| Commit | Phase |
|---|---|
| `91d5f0d` | 1 — P0 frontmatter + dead-reference fixes |
| `93becf2` | 2 — reference-integrity CI gate |
| `c2645f3` | 3 — agent consolidation 42 → 13 |
| `b3e11c8` | 4 — skills progressive disclosure + command merge |
| `275b38b` | 5 — hooks slimdown |
| `3a9f70c` | 6 — evals refresh |
| `0aabd45` | 7 — release core 3.0.0 |

**Versions.** `plugins/core/.claude-plugin/plugin.json` → `3.0.0` (description
rewritten to the 13-agent shape); `.claude-plugin/marketplace.json`
`metadata.version` → `3.0.0`. Two incidental defects were caught and fixed while
bumping: `marketplace.json` had been rewritten with `\uXXXX`-escaped em-dashes
(valid JSON, unreadable diff) and `plugin.json` had lost its trailing newline —
both restored, so the release diff is one line per file.

**Migration note.** `docs/MIGRATION-core-3.md`: why the release is breaking, the
old→new table for all 34 removed agents, the command→skill moves, the contract
changes (verdict grammar, frontmatter, plan format, the retro-heading bug
`session-closeout` fixes), hook changes, and the escape hatch — copy a removed
agent from the `2.23.2` tag into `.claude/agents/`, since project-local
components override plugin ones by design.

**Docs sweep.** `docs/index.html` core box reads *13 agents · 36 skills ·
8 commands · 16 hooks* (16 wired entries in `hooks.json` plus the 2 documented
opt-ins = the 18 files on disk), and its `commitScopes` row now points at the
`git-commit` / `pr-generator` **skills** instead of the agents they replaced.
`README.md`, `docs/PLUGINS.md`, `docs/WORKFLOW.md` updated to the new roster.
`Temp/swarmery-audit-2026-09.md` left untouched — it is the input document.

**After-numbers vs the phase-1 baseline**

| Metric | Before (2.23.2) | After (3.0.0) |
|---|---:|---:|
| Core agents | 42 | **13** |
| Agent prose | 94,062 w | **8,369 w** (−91%) |
| `[PE/` tags in `plugins/core` | 479 | **0** |
| Largest `SKILL.md` body | 2,803 w | **500 w** (all 36 within budget) |
| Skill `resources/` files | 0 | **62** across 35 skills |
| Duplicate commands | 8 | **0** (8 command-shaped files remain) |
| Hook processes per tool call | 2 | **1** |
| Wired hooks / opt-in hooks | 15 / 0 | **16 / 2 documented** |
| Read-only agents with `tools:` allowlists | 0 | **6** |

**Full local CI-equivalent run (2026-09-02, on the committed tree)**

```
JSON manifests (12 plugin.json + marketplace + requirements + hooks + overlays) → ok
pack requirements in sync with the overlay schema                               → ok
bash -n over every plugins/ + scripts/ *.sh                                     → clean
shellcheck -S error over the same set                                           → clean
scripts/tests/*.test.sh — 14 suites, auto-discovered                            → 14 pass, 0 fail
agent frontmatter (name + description)          → checked=26 problems=0
component reference integrity                   → checked=26 problems=0
system item docs coverage                       → checked=106 documented=106 problems=0
flavor scan (neutrality ratchet)                → ✓ clean
tools/swarmery: go vet ./... && go test ./...   → vet clean, all packages ok
```

**Deviations:** the plan's `agents/README.md` became `plugins/core/AGENTS.md`
(CI's frontmatter step globs `plugins/*/agents/*.md` and would scan a README as
an agent) — full rationale in phase 3's report.

**Merged.** The operator approved the merge on 2026-09-02; PR #272 landed on
`main` as merge commit `8f4d5c2` at 08:25 UTC with every check green
(validate, agent-evals, secret-scan, build ×2, CodeQL Analyze go /
javascript-typescript / python / actions). Local `main` fast-forwarded and
re-verified after the merge: 13 agents, core `3.0.0`, marketplace
`metadata.version` `3.0.0`, `validate-agent-refs` 26/0, docs coverage 106/106,
neutrality scan clean. Core 3.0.0 is now the version consumers pick up via
`/plugin update`.

**Deferrals:**
1. **A live `npx promptfoo eval` pass** — no `ANTHROPIC_API_KEY` in this
   environment. Contracts are static-checked and `eval-gate.test.sh` is green;
   CI's eval job skips cleanly without the secret.
3. The audit's P2 / §3 items stay out of scope as recorded in the plan README
   (subagent-transcript cost ingest, `claude agents --json` source,
   `docs/NATIVE-OVERLAP.md`, hook-shim shared token, license decision, README
   repositioning, the monthly model-upgrade routine).
