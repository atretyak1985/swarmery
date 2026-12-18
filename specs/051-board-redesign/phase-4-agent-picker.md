# Phase 4 — Agent picker

**Depends on:** 0
**External prerequisite:** план `agent-system-audit-remediation`, крок «agent consolidation» (скорочення core до ≤14 агентів) — без нього список подвоюється.
**Covers:** DoD 8

## Goal

Список агентів згрупований за роллю, показує лише агентів з паків, увімкнених у проєкті, перший пункт чесно пояснює режим без агента. Суфікс `· global` зникає.

## Files to modify

**Revised 2026-10-02.** The plan README (decision table, remark 4) moved the source of truth for roles into the plugin, and this doc still said "a role map in the daemon". Revised to match. The external prerequisite is met: core 3.0, 13 agents.

- `plugins/<pack>/agents/roles.json`, new in **every** pack that has `agents/*.md` (core, iot-pack, jira-pack, uav-pack, web-pack, design-pack — check with `ls plugins/*/agents/*.md`). Shape: `{"<agent-name>": "<role>"}`, where role ∈ `orchestrate | implement | review | research | ops | domain`. One entry per agent in that pack, no extras. Agent frontmatter is not edited.
- `plugins/<pack>/.claude-plugin/plugin.json` — semver bump (minor) for every pack that gains `roles.json`. `.claude-plugin/marketplace.json` `metadata.version` follows core. `CHANGELOG.md` gets an entry.
- `scripts/tests/agent-roles.test.sh`, new: every `plugins/*/agents/*.md` has a valid role in its pack's `roles.json`, and `roles.json` names no agent that doesn't exist. This makes drift a CI failure instead of a silent `domain`.
- `tools/swarmery/internal/api/agent_hub.go` (reader only) — the roster DTO gains:
  - `role`: read from `roles.json` in the directory of the agent's file (`Path`). That covers plugin agents and a project's own `.claude/agents/roles.json`. A missing file, entry or unknown value means `domain`. Cache per directory by mtime; never hard-code names in the daemon.
  - `enabledInProject bool`: `PluginName` against the project's effective `enabledPlugins` (`.claude/settings.json` plus `settings.local.json`, the same effective set the Projects → Plugins view already computes). A project-local agent (`origin = local`) is always `true`.
  - API tests: a fixture with only core enabled, and a fixture like this repo with several packs.
- `tools/swarmery/web/src/workspace/AgentPicker.tsx`:
  - first option `Без агента — лише стейджі playbook` (value `""`, as before);
  - then `<optgroup>` per role, in a fixed order (orchestrate, implement, review, research, ops, domain), showing only `enabledInProject`;
  - a `project override` badge for an agent overridden by the project's `.claude/agents/`;
  - the `· global` suffix removed;
  - a search box once there are more than 12 agents;
  - component test.
- `tools/swarmery/web/src/api/types.ts` — `role` and `enabledInProject` on `AgentRosterRow`.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery — work in your own worktree on a branch off main.

Read first: the plan README (…/2026/09/01/board-redesign/plan/README.md: the AgentPicker row of the decision table and remark 4 — the role source of truth is the PLUGIN, the daemon only reads), this doc, CLAUDE.md (semver + marketplace rules), tools/swarmery/web/src/workspace/AgentPicker.tsx, tools/swarmery/internal/api/agent_hub.go (registryAgentRow, rosterRowFrom), tools/swarmery/web/src/api/agentHub.ts.

Context: AgentPicker shows every agent as a flat "@name · global|project" list filtered only by scope, and its first option "none (plain run)" is unclear. The dispatcher never picks an agent: "" means "playbook stages, no persona". The roster API returns Origin, PluginName and Path, but neither a role nor whether the pack is enabled in the project.

Tasks:
1. Add plugins/<pack>/agents/roles.json to every pack with agents (role ∈ orchestrate|implement|review|research|ops|domain; one entry per agent). Do not edit agent frontmatter. Bump each touched pack's plugin.json (minor), marketplace metadata.version with core, and add a CHANGELOG entry.
2. Add scripts/tests/agent-roles.test.sh: every agent has a valid role; roles.json names no missing agent.
3. agent_hub.go: role from roles.json next to the agent file (missing/unknown → domain, per-dir mtime cache, no hard-coded names); enabledInProject from the project's effective enabledPlugins (settings.json + settings.local.json); local agents always true. API tests for the two fixtures.
4. AgentPicker: first option "Без агента — лише стейджі playbook" (value ""), optgroups by role in fixed order, only enabledInProject, "project override" badge, no "· global" suffix, search at > 12 agents. Component test. Don't touch dispatch logic or the RunSpec.Agent format.

Verify:
  bash scripts/tests/agent-roles.test.sh
  bash scripts/scan-flavor.sh && bash scripts/docgen/apply-counts.sh --check && bash scripts/validate-agent-refs.sh
  for t in scripts/tests/*.test.sh; do bash "$t" || echo FAIL "$t"; done
  cd tools/swarmery && go vet ./... && go test ./internal/api/... && (cd web && npm run build && npx vitest run src/workspace)
  grep -rn "· global" tools/swarmery/web/src   → no output

TICK CONTRACT: tick each criterion below the moment its check passes (one edit per criterion), and fill "## Completion Report" when the last one is ticked (what shipped, commits, verification output, deviations).
Report back: commits, the role assigned to each agent, verification output. Do not merge.
```

## Acceptance criteria (Steps)

- [x] Every pack with agents has `agents/roles.json`, one valid role per agent, and `scripts/tests/agent-roles.test.sh` passes (and fails on a missing entry).
- [x] The roster API returns `role` (read from the plugin, `domain` by default) and `enabledInProject`; the API test passes for both fixtures (only core enabled; several packs).
- [x] The first option is `Без агента — лише стейджі playbook`; groups by role via `<optgroup>`; agents from packs disabled in the project are not shown (component test).
- [x] The `· global` suffix is gone (`grep -rn "· global" tools/swarmery/web/src` is empty); a badge appears only for a project override.
- [x] Semver bumped for every touched pack plus marketplace `metadata.version`; `scan-flavor`, `apply-counts --check`, `validate-agent-refs` and `scripts/tests/*.test.sh` are green; `npm run build` and `go test ./internal/api/...` are green.

## Forecast

The doc carried no `## Forecast` section and no `kind: prior` block, so this section was added with the posterior only.

```yaml
kind: posterior
areas: [plugins/*/agents/roles.json, plugins/*/.claude-plugin/plugin.json, .claude-plugin/marketplace.json, CHANGELOG.md, scripts/tests, tools/swarmery/internal/api, tools/swarmery/web/src/workspace, tools/swarmery/web/src/api]
size_band: M
duration_band: 1-2h
outcome: done
risks:
  - infra-pack also has agents (the doc's list omits it) — 7 packs get roles.json, not 6
  - the scoped roster already drops disabled-pack rows via effectiveScope, so enabledInProject is mostly a redundant-but-explicit flag; fleet mode has no project and reports true
  - plugin agents are namespaced (core:x), so a "project override" must compare bare names, not exact names
  - making role/enabledInProject required on AgentRosterRow breaks mock + test fixtures until updated
confidence: 0.75
```

## Completion Report


**Shipped** on branch `swarm/phase-30243`, in two commits (not pushed, not merged):

- `efe5e8cd` feat(plugins): `agents/roles.json` in all 7 packs that have agents, minor semver bumps, CHANGELOG, `scripts/tests/agent-roles.test.sh`, and CI JSON validation now covers `plugins/*/agents/roles.json`.
- `156bf6ac` feat(swarmery): the roster DTO gains `role` and `enabledInProject`; the AgentPicker rewrite; API and component tests.

**Roles assigned (26 agents):**

| Pack | Agent → role |
|---|---|
| core 3.10.0 | tech-lead, planner → orchestrate · implementation-agent, ui-developer, test-writer, debugger → implement · code-reviewer, security-auditor, verification-agent → review · researcher, architect → research · test-runner, system-improver → ops |
| infra-pack 1.5.0 | gitlab-ci-specialist, helm-deployment, keycloak-specialist → ops |
| jira-pack 0.7.0 | jira-task-runner → orchestrate |
| design-pack 0.5.0 | design-implementer → implement |
| iot-pack 1.3.0 / uav-pack 1.4.0 / web-pack 1.4.0 | all 8 agents → domain |

`marketplace.json` `metadata.version` is now 3.10.0, matching core. The CHANGELOG has an Unreleased/Added entry, and its "Current:" version list is refreshed. That list was stale: it showed architecture-pack 1.5.0 and jira-pack 0.6.2, against 1.6.0 and 0.6.3 in the manifests.

**Daemon** (`tools/swarmery/internal/api/`):
- `agent_roles.go` (new): `agentRoleCache.roleOf(name, path)` reads `roles.json` from the agent file's directory. It caches each directory and re-reads the file when its mtime or size changes. It tries the bare name first (`core:tech-lead` → `tech-lead`), then the file's basename. A missing file, missing entry, unknown value or malformed JSON all give `domain`. No agent names are hard-coded. `effectiveScope.enabledIn(origin, pluginName)` returns true for local agents and in fleet mode. For plugin agents it returns true only when the pack is in `effectiveScope.packs`, which already merges `settings.json`, `settings.local.json` and declared overlays.
- `agent_hub.go`: `Role` and `EnabledInProject` on `agentRosterRow`; `rosterRowFrom` takes the scope. The profile endpoint `/api/agents/{id}/hub` now resolves the same scope.
- `agent_roles_test.go`: `TestAgentsHubRolesOnlyCore` and `TestAgentsHubRolesSeveralPacks` (core + web-pack in settings.json, iot-pack only in settings.local.json, uav-pack explicitly off), plus `TestAgentRoleCacheRereadsOnChange` and `TestEffectiveScopeEnabledIn`.

**Web:**
- `types.ts`: `AgentRole` union; `role` and `enabledInProject` on `AgentRosterRow`.
- `AgentPicker.tsx`:
  - first option `Без агента — лише стейджі playbook` (value `""`);
  - one `<optgroup>` per role in `ROLE_ORDER`;
  - `selectableAgents` drops `enabledInProject=false` rows and marks `projectOverride` (a project-scoped agent whose bare name matches an inherited one); the override shows as an `(project override)` suffix on the option and a `project override` chip in `AgentHint`, and no other agent gets a chip;
  - the scope suffix and the scope chip are removed;
  - a filter box appears past 12 agents, and the selected option always stays listed.
- `RunConfig.tsx` props now use `PickerAgent`. The mock roster and the `NewTaskModal.test.tsx` fixture carry the new fields.
- `AgentPicker.test.tsx` (new): 8 tests.

Dispatch logic and the `RunSpec.Agent` format are untouched.

**Verification output:**
- `bash scripts/tests/agent-roles.test.sh` → `agent-roles: 7 passed, 0 failed`. The live repo passes, and seeded fixtures for a missing entry, missing roles.json, stale entry, unknown role and malformed JSON each fail with a pointed PROBLEM line.
- `scan-flavor.sh` → `✓ clean`. `apply-counts.sh --check` → exit 0. `validate-agent-refs.sh` → `checked=26 problems=0`.
- `for t in scripts/tests/*.test.sh` → no FAIL lines.
- `go vet ./...` → exit 0. `go test ./internal/api/...` → `ok … 181.481s`, including the 4 new tests and the existing `TestAgentsHub*` / `TestAgentHub*`.
- `npm run build` (tsc --noEmit + vite) → `✓ built`. `biome lint` on the changed files → clean.
- vitest over `src/workspace` → `Test Files 10 passed (10), Tests 218 passed (218)`, of which `AgentPicker.test.tsx` is 8/8.
- `grep -rn "· global" tools/swarmery/web/src` → no output (exit 1).

**Deviations:**
- **infra-pack** also has agents. The doc's list left it out, but its own "check with ls" rule includes it, so 7 packs got `roles.json`, not 6.
- **The role reader lives in `agent_roles.go`**, a new file next to `agent_hub.go`, rather than inside `agent_hub.go`. It is still read-only.
- **`enabledInProject` is mostly redundant when the roster is scoped.** The scoped roster already drops disabled-pack rows through `effectiveScope.predicate`, so the flag is false only in unit-level cases. The picker filters on it anyway, as the contract asks. In fleet mode it is always true because there is no project to check against.
- **The badge is plain text.** A native `<option>` cannot hold markup, so the override shows as an `(project override)` suffix inside the `<select>` and as a real chip in `AgentHint` below it.
- **CI's JSON validation now covers `plugins/*/agents/roles.json`.** This was not in the doc.
- **vitest ran without an install.** The web app has no committed test runner, and this worktree had no `web/node_modules`. I temporarily symlinked `web/node_modules` to the main checkout's copy, read-only, for the build. For vitest I used the cached npx bundle `~/.npm/_npx/a79f99b2b37dbb80` (vitest 5.0.2, jsdom, @testing-library/react), with a throwaway config that points React at the app's single copy. Both the symlink and the config were removed afterwards, and nothing was installed.

**Found:**
- The repo's post-commit hook (`scripts/sync-cache.sh`) rsynced this worktree's `plugins/**` into the installed plugin caches under `~/.claude` and `~/.claude-work` on commit. Those caches now hold unmerged 3.10.0 content under older version labels until `claude plugin update` runs or main is re-synced.
- The CHANGELOG "Current:" version line had drifted (see above).

### Where reality diverged

The forecast held on scope and size. The one real surprise was the missing web test toolchain: about 15 minutes went into getting vitest to run against a single React copy without installing anything.
