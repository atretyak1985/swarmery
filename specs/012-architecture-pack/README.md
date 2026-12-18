# Architecture Pack — Implementation Plan

**Started:** 2026-07-23 · **Status:** archived

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax.

**Task-id:** `2026-07-23-architecture-pack`
**Goal:** Promote the project-local `/architecture-map` skill (shipped in `2026-07-23-architecture-map`, PRs #88/#89) into a marketplace pack **`architecture-pack`** toggleable per project like lsp-pack/graphify-pack; make the dashboard Architecture page pack-gated with a staleness badge; add a retro-advisor stale-map rule; wire `architecture-map.json` into core Phase-2 orchestration.

**Architecture:** Graduation rule executed early on explicit user request: skill moves `.claude/skills/architecture-map/` → `plugins/architecture-pack/skills/architecture-map/` (paths via `${CLAUDE_PLUGIN_ROOT}`), donor copy deleted, swarmery enables `architecture-pack@swarmery`. Dashboard gating becomes **pack ∪ artifact** (pack-enabled projects appear with honest empty state; artifact-only telemetry projects keep working). Staleness computed daemon-side with a pure-Go `.git/HEAD` reader (no `git` exec) + `analyzedAtCommit` parsed from the map JSON. Advisor gains R7 (map stale vs HEAD, aged > threshold). Core `context-gatherer`/`tech-lead` get an "architecture-map first" step + promptfoo case; core → 2.2.0, marketplace metadata → 2.2.0.

**Tech Stack:** JSON manifests + skill markdown (pack), Go `net/http`+SQLite daemon, React 19 SPA, promptfoo evals.

## Grounding (verified 2026-07-23)

- `.claude-plugin/marketplace.json`: 8 plugins, `metadata.version: "2.1.0"` (tracks core, currently 2.1.0).
- Daemon plugin catalog reads the **clone** at `~/.claude/plugins/marketplaces/swarmery/.claude-plugin/marketplace.json` (`internal/marketplace/marketplace.go:41-57`); toggles write `enabledPlugins["<pack>@swarmery"]` via `internal/api/project_plugins.go`.
- `tools_dash.go`: serena/graphify pack-gated via `slices.Contains(st.Packs, …)` (lines 40-45,164-166); architecture currently artifact-gated (lines 141-150, `architectureDTO` 211-226).
- Advisor: pure deterministic rules R1–R6 in `tools/swarmery/internal/advisor/rules.go`, emit `finding{rule,targetKind,target,title,detail,evidence}`; R5 (lines 656-720) is the closest pattern.
- Daemon never execs `git`; `.git/HEAD` reader must handle symbolic ref → loose ref file → `packed-refs` fallback.
- `context-gatherer.md` Process steps 1-6 (step 2 = dependency-map consult — the map slots in as step 2.5); `tech-lead.md` Phase 2 dispatch block at lines 145-150.
- Evals: single `evals/promptfooconfig.yaml`, tests reference agents via `system: file://../plugins/core/agents/<x>.md`.
- `scripts/sync-cache.sh` rsyncs only packs **already present** in `~/.claude/plugins/cache` — a brand-new pack needs `/plugin install architecture-pack@swarmery` once (deploy checklist).

## Phase sequencing

| Phase | Doc | Repo area | Branch | Depends on | Est. |
|---|---|---|---|---|---|
| 1. Pack promotion | `phase-1-pack-promotion.md` | `plugins/`, `.claude/`, `.claude-plugin/`, `docs/` | `feat/architecture-pack` | — | 0.5 d |
| 2. Dashboard v2: pack-gating + staleness | `phase-2-dashboard-staleness.md` | `tools/swarmery` | `feat/architecture-dashboard-v2` | ph.1 merged (pack name exists; code-wise independent) | 0.5 d |
| 3. Advisor rule R7 | `phase-3-advisor-stale-map.md` | `tools/swarmery` | `feat/architecture-dashboard-v2` (same PR) | ph.2 (shares githead helper) | 0.25 d |
| 4. Core wiring + eval | `phase-4-core-wiring.md` | `plugins/core`, `evals/`, manifests | `feat/core-architecture-wiring` | ph.1 merged (pack exists to reference) | 0.25 d |

**Critical path:** 1 → 2 → 3; 4 parallel to 2-3 after 1. Deploy checklist (post-merge, partly human-gated) at the end of this README.

## Risks

- **New pack ≠ in cache**: sync-cache skips unknown packs; without the one-time `/plugin install` the skill silently isn't loaded in sessions. Deploy checklist step, verified by the skill appearing in a fresh session.
- **Neutrality ratchet**: pack content enters `plugins/**` — `scan-flavor.sh` must stay "✓ clean" (skill text is tool-generic; verify anyway in every phase).
- **`.git/HEAD` edge cases**: detached HEAD (raw sha in HEAD), packed refs, worktrees (`.git` as file with `gitdir:` pointer). Reader must degrade to "unknown" (nil) — UI then omits the badge instead of lying.
- **Union gating regression**: telemetry-only project with artifact (test exists) must keep appearing after the gating change.
- **Marketplace clone drift**: toggles card won't show the new pack until the clone is updated post-merge (deploy checklist).

## Definition of Done

- [ ] `plugins/architecture-pack/` exists (plugin.json 1.0.0, skill with `${CLAUDE_PLUGIN_ROOT}` paths); donor `.claude/skills/architecture-map/` deleted; swarmery `settings.json` enables `architecture-pack@swarmery`; marketplace.json lists 9 plugins; `scan-flavor.sh` clean; skill smoke (`test.sh`) passes from the new location.
- [ ] `/api/tools` architecture section = pack ∪ artifact; DTO carries `analyzedAtCommit` + `headCommit`; Architecture page lists pack-enabled projects, shows "map @ <sha> · stale/current" badge, honest empty state for enabled-but-unbuilt.
- [ ] Advisor emits R7 for a stale aged map; `make test` green incl. new githead + R7 tests; coverage floor holds.
- [ ] `context-gatherer.md` step 2.5 + `tech-lead.md` brief updated; core 2.2.0; marketplace metadata 2.2.0; new promptfoo case passes locally (`npx promptfoo eval` — token cost, run once).
- [ ] Deploy checklist executed: clone updated, `/plugin install`, `make install` (human-gated), pack toggled on in ≥1 non-swarmery project, its map generated, both projects visible in the dashboard dropdown.

## Deploy checklist (post-merge; ⚠ = human-gated)

1. `cd ~/.claude/plugins/marketplaces/swarmery && git pull` (clone is a git checkout of this repo).
2. In any Claude Code session: `/plugin install architecture-pack@swarmery` (seeds the cache; afterwards `sync-cache.sh` keeps it fresh).
3. ⚠ `cd tools/swarmery && make install` — new daemon binary (pack-gating + staleness + R7).
4. Dashboard → target project → plugins card → enable `architecture-pack`; run `/architecture-map` in that repo; confirm it joins the Architecture dropdown.
5. Swarmery itself: re-run `/architecture-map` — first real **incremental** run (map currently 2 merge commits behind HEAD).
