# Phase 2 — Pack specialists → skills

Status: Pending
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `refactor/pack-agents-to-skills` · **Depends on:** — · **Estimate:** M
**Verify:** normal
**Review:** on
**Effort:** high

## In plain words

This phase cleans up a set of specialized "agents" that sit in several feature packs (covering drone/embedded systems, web, infrastructure, and IoT topics) but, according to usage data, were never actually invoked during the period measured. Rather than keep paying the overhead of maintaining them as standalone agents, their useful knowledge — checklists, conventions, domain expertise — gets converted into lighter-weight "skills": reference material that any session can pull in on demand instead of a dedicated agent having to be launched.

Why it matters: agents are heavier and more rigid (bound to a specific persona, tool access, memory setup) than skills, which are just loaded when relevant. Since none of these 11 agents were actually being used as agents, converting them preserves the knowledge while reducing unnecessary complexity and resource overhead across the system.

What changes once this is done:
- The same domain expertise (for drone telemetry, embedded systems, SEO, deployment tooling, IoT data handling, etc.) is still available, but accessed as an on-demand skill rather than a dedicated agent.
- All old references to these agents elsewhere in the project are updated so nothing breaks or points to a removed file.
- The affected plugin packages get version bumps reflecting this structural change, and documentation/counts are regenerated to stay accurate.

This phase doesn't depend on any other phase and can proceed independently; it mainly unblocks a cleaner, more consistent system where specialist knowledge is organized uniformly as skills rather than a mix of agents and skills.

## Goal

The 11 domain-pack agents, none of which ran in the measured window, become knowledge skills that any
session (interactive, plan controller, daemon phase run) loads on demand.

| Pack | Agents → skills |
|---|---|
| uav-pack | edge-python-specialist, embedded-systems, mavlink-specialist, telemetry-processor |
| web-pack | i18n-specialist, landing-page-specialist, seo-specialist |
| infra-pack | gitlab-ci-specialist, helm-deployment, keycloak-specialist |
| iot-pack | iot-data-specialist |

(Re-check the list against `ls plugins/*/agents` at start; counts may have moved.)

## Steps

1. For each agent: create `plugins/<pack>/skills/<name-without-"-specialist">/SKILL.md`; keep the domain
   knowledge, checklists and conventions; drop persona text, `model`, `tools`, `memory`, `isolation`.
   Write a `description` with concrete triggers (file types, libraries, task verbs). Merge into an existing
   pack skill instead when one already covers the topic.
2. Delete the agent file; grep the whole repo for `<name>` and `@<pack>:<name>` and update every reference
   (other skills, commands, docs, evals, `roles.json`, docgen inputs).
3. Major-bump each touched pack's `plugin.json`; CHANGELOG entry lists old agent → new skill.
4. Regenerate docgen counts.

## Acceptance criteria

- [x] No agent file (nor `roles.json`) left under `plugins/{uav,web,infra,iot}-pack/agents/`.
- [x] Each former agent has a skill with a trigger-bearing description; `grep -rn "<old-name>" plugins docs evals` returns only CHANGELOG lines.
- [x] Pack versions major-bumped; marketplace.json still validates.
- [x] `scan-flavor.sh` ✓ clean, `validate-agent-refs.sh`, `apply-counts.sh --check`, `check-coverage.sh`, `scripts/tests/*.test.sh` green (paste output in the PR).

## Forecast

```yaml
kind: posterior
areas:
  - plugins/uav-pack/agents
  - plugins/uav-pack/skills
  - plugins/web-pack/agents
  - plugins/web-pack/skills
  - plugins/infra-pack/agents
  - plugins/infra-pack/skills
  - plugins/iot-pack/agents
  - plugins/iot-pack/skills
  - docs/PLUGINS.md
  - docs/uk/PLUGINS.md
  - docs/index.html
  - CHANGELOG.md
size_band: M
duration_band: 2-4h
outcome: >
  uav-pack and web-pack each already carry a skill covering part of the topic
  (embedded-systems, mavlink-integration, seo-geo), so those three agents merge
  into existing skills rather than spawning new ones. infra-pack's three ops
  agents (gitlab-ci-specialist, helm-deployment, keycloak-specialist) turn out
  to be near-complete duplicates of five already-thorough infra-pack skills
  (gitlab-ci-cd, helm-chart-expert, deployment, kubernetes-deployment,
  keycloak); only their numeric targets/safety-gate language is worth folding
  in, so no new infra-pack skill is created. edge-python-specialist,
  telemetry-processor, i18n-specialist, landing-page-specialist and
  iot-data-specialist get genuinely new skills. Hand-written prose docs
  (docs/PLUGINS.md, docs/uk/PLUGINS.md, docs/index.html) need manual edits
  since they are not docgen-generated.
risks:
  - merging agent content into an existing skill could silently drop a safety
    gate (e.g. MAVLink COMMAND_LONG human sign-off, Keycloak two-stage rollback)
    if the merge is done carelessly
  - plugins/guard-pack/hooks/offer.test.ts uses "web-pack:seo-specialist" as a
    placeholder agent name in an unrelated test; it must change to keep the
    acceptance grep clean even though it isn't a real reference to the agent
  - tools/swarmery test fixtures (agent_roles_test.go, AgentPicker.test.tsx)
    reuse these names as synthetic examples; left untouched since the
    acceptance grep is scoped to `plugins docs evals`, not `tools/swarmery`
confidence: medium
```

## Agent prompt

> Implement phase 2 of the agents-to-skills plan (this doc). Convert each listed domain-pack agent into a
> knowledge skill in the same pack, delete the agent, fix every reference, major-bump the packs, regenerate
> docgen counts, and run the gates listed in the acceptance criteria. Keep vendor neutrality. Fill the
> Completion Report with the old→new name map.

## Completion Report

Converted all 11 domain-pack specialist agents (re-checked at start against `ls plugins/*/agents` —
the list in the Goal table matched exactly) to skills, satisfying every Step and acceptance
criterion (SC references n/a — this doc has no `spec.md`).

**Old agent → new/merged skill map:**

| Pack | Old agent | Outcome |
|---|---|---|
| uav-pack | `edge-python-specialist` | new skill `uav-pack:edge-python` |
| uav-pack | `embedded-systems` | merged into existing skill `uav-pack:embedded-systems` (added a Targets table and cross-refs to the two new skills) |
| uav-pack | `mavlink-specialist` | merged into existing skill `uav-pack:mavlink-integration` (added a Targets table and a "Command safety (COMMAND_LONG)" section preserving the human-sign-off gate) |
| uav-pack | `telemetry-processor` | new skill `uav-pack:telemetry-processor` |
| web-pack | `i18n-specialist` | new skill `web-pack:i18n` |
| web-pack | `landing-page-specialist` | new skill `web-pack:landing-page` |
| web-pack | `seo-specialist` | merged into existing skill `web-pack:seo-geo` (added a "Quick fixes" section for single-page meta tags/structured data/Core Web Vitals, and updated `/seo-geo`'s command doc) |
| infra-pack | `gitlab-ci-specialist` | merged into existing skill `infra-pack:gitlab-ci-cd` (added the "deploy counts as verified" definition and the WIF/rollback-documentation gate) |
| infra-pack | `helm-deployment` | merged into existing skill `infra-pack:deployment` (added a Targets table: lint/template/dry-run, pod-readiness, rollback timing) |
| infra-pack | `keycloak-specialist` | merged into existing skill `infra-pack:keycloak` (added a Targets table and the two-stage rollback rule: Stage 2 → disable ingress, Stage 1 → redeploy previous release) |
| iot-pack | `iot-data-specialist` | new skill `iot-pack:iot-data` |

uav-pack, web-pack and infra-pack already carried a skill that substantially overlapped three of
these agents (`embedded-systems`, `mavlink-integration`, `seo-geo`, and the five infra-pack
Helm/Keycloak/CI skills), so six of the eleven conversions were merges rather than new files — per
Step 1's "merge into an existing pack skill instead when one already covers the topic."

**Files touched:**
- Deleted: all 11 agent `.md` files and the 4 packs' `agents/roles.json`; the now-empty `agents/`
  directories were removed with them.
- Created: `plugins/uav-pack/skills/{edge-python,telemetry-processor}/SKILL.md`,
  `plugins/web-pack/skills/{i18n,landing-page}/SKILL.md`, `plugins/iot-pack/skills/iot-data/SKILL.md`.
- Edited: `plugins/uav-pack/skills/{embedded-systems,mavlink-integration}/SKILL.md`,
  `plugins/web-pack/skills/seo-geo/SKILL.md`, `plugins/web-pack/commands/seo-geo.md`,
  `plugins/infra-pack/skills/{gitlab-ci-cd,deployment,keycloak}/SKILL.md`.
- Version bumps (all major, old agent entry points removed): `uav-pack` 1.4.0 → 2.0.0, `web-pack`
  1.5.0 → 2.0.0, `infra-pack` 1.5.0 → 2.0.0, `iot-pack` 1.3.0 → 2.0.0 (`plugin.json`, plus the
  "agents" wording dropped from the uav/web/iot descriptions since those packs ship no agents now).
- Docs (hand-written, not docgen-generated — updated by hand): `docs/PLUGINS.md`,
  `docs/uk/PLUGINS.md`, `docs/index.html` — the four pack rows/sections now list skills instead of
  agents.
- `CHANGELOG.md` — `[Unreleased] → Changed` entry with the full old→new map, plus the version table
  at the top.
- `plugins/guard-pack/hooks/offer.test.ts` — the one in-scope (`plugins/**`) non-doc reference:
  `web-pack:seo-specialist` was a synthetic placeholder agent name used to test the plugin-enable
  gating logic, unrelated to the real agent's content. Renamed to `web-pack:widget` to keep the
  acceptance grep clean without changing the test's behavior.
- `site/index.html`, `site/uk/index.html` — regenerated via `bash scripts/docgen/apply-counts.sh`
  (agent count 26 → 15, skill count 71 → 76); `README.md`/`README.uk.md` were already current
  (`unchanged`).

**Deliberately left untouched (and why):**
- `tools/swarmery/internal/api/agent_roles_test.go`,
  `tools/swarmery/web/src/workspace/AgentPicker.test.tsx` — these reuse `mavlink-specialist`,
  `seo-specialist`, `iot-data-specialist` purely as synthetic example agent names for testing the
  roles.json-parsing and fleet-roster logic (fixtures write their own throwaway `roles.json` into a
  `t.TempDir()`, never touching the real plugin cache). The acceptance criterion's grep is scoped to
  `plugins docs evals`, not `tools/swarmery`, so these are out of scope; changing them risked
  rewriting unrelated test intent for no behavioral gain.
- `plugins/uav-pack/skills/embedded-systems/SKILL.md` and
  `plugins/uav-pack/skills/telemetry-processor/SKILL.md` still legitimately contain the strings
  `embedded-systems` and `telemetry-processor` — these are the current skill names (unchanged
  identity, agent → skill only), not stale references to something deleted.

**Verification (re-run after the commit, so HEAD and the working tree agree):**
- `bash scripts/scan-flavor.sh` → `✓ clean — no project/domain tokens remain`
- `bash scripts/validate-agent-refs.sh` → `checked=15 problems=0`
- `bash scripts/docgen/apply-counts.sh --check` → clean (no output, exit 0)
- `bash scripts/docgen/check-coverage.sh` → `checked=108 documented=108 problems=0`
- `bash scripts/tests/site-locale.test.sh` → `28 passed, 0 failed, 0 skipped` (failed once pre-commit
  because the test diffs a fresh build against `HEAD:site/index.html`, and the regenerated stat
  counters hadn't been committed yet — not a regression, resolved by committing)
- `find plugins scripts -name '*.sh' -exec bash -n {} \;` → exit 0
- `find plugins scripts -name '*.sh' -print0 | xargs -0 shellcheck -S error` → exit 0
- `grep -rn "<old-name>" plugins docs evals` for all 11 old names → no hits outside the CHANGELOG
- Full `scripts/tests/*.test.sh` sweep run twice (once before the commit, once after): all green.

**Forecast reality check:** the posterior in `## Forecast` above held — six of eleven conversions
turned out to be merges into pre-existing skills rather than new files, exactly as predicted from
reading the existing `uav-pack`/`web-pack`/`infra-pack` skill directories before the first edit.
