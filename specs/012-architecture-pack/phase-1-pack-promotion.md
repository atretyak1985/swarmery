# Phase 1 — Pack promotion: `architecture-pack`

**Repo:** `/Volumes/Work/swarmery` | **Branch:** `feat/architecture-pack` (fresh main) | **Depends on:** — | **Estimate:** 0.5 d

**Objective:** Move the skill into a new opt-in marketplace pack, delete the donor copy, enable the pack for swarmery itself, register it in the marketplace + docs. Promotion = de-flavor → move → register → delete donor (docs/EXTENDING.md).

**Read first:** `docs/EXTENDING.md` (graduation rule), `plugins/graphify-pack/.claude-plugin/plugin.json` (reference manifest), `.claude-plugin/marketplace.json`, `.claude/skills/architecture-map/SKILL.md` (donor — note the three command paths), `docs/PLUGINS.md` (per-pack reference sections shown in the dashboard Docs page).

## Task 1: Move skill into the pack

**Files:**
- Create: `plugins/architecture-pack/.claude-plugin/plugin.json`
- Move: `.claude/skills/architecture-map/**` → `plugins/architecture-pack/skills/architecture-map/**` (git mv; SKILL.md, schema/, scripts/{validate.mjs,build.sh,test.sh}, templates/map.html.tpl, examples/fixture.json)
- Modify: `plugins/architecture-pack/skills/architecture-map/SKILL.md` (paths only)

- [ ] **Step 1: plugin.json**

```json
{
  "name": "architecture-pack",
  "description": "Architecture-map pack: the /architecture-map skill — generate a repo-wide architecture map as architecture-out/architecture-map.json (machine contract with layers, modules, and file-anchored flows for AI agents) plus a self-contained architecture-map.html viewer. Freshness-stamped per commit with incremental refresh; grounded in the graphify knowledge graph when present, falls back to direct exploration without it. Opt-in; the swarmery dashboard serves the artifacts on its Architecture page.",
  "version": "1.0.0",
  "author": {"name": "atretyak", "email": "user@example.com"}
}
```

- [ ] **Step 2: `git mv .claude/skills/architecture-map plugins/architecture-pack/skills/architecture-map`**
- [ ] **Step 3: Path adaptation in SKILL.md.** Exactly three command references change from `.claude/skills/architecture-map/...` to `${CLAUDE_PLUGIN_ROOT}/skills/architecture-map/...`:
  - section 5's `node .claude/skills/architecture-map/scripts/validate.mjs …` → `node "${CLAUDE_PLUGIN_ROOT}/skills/architecture-map/scripts/validate.mjs" …`
  - section 5's `bash .claude/skills/architecture-map/scripts/build.sh --json … --out …` → `bash "${CLAUDE_PLUGIN_ROOT}/skills/architecture-map/scripts/build.sh" …`
  - Add one sentence under the heading: `Bundled files (schema, validator, renderer) live under ${CLAUDE_PLUGIN_ROOT}/skills/architecture-map/ — never copy them into the project.`
  Nothing else in SKILL.md changes. `build.sh` needs NO change (it resolves the template via its own `SCRIPT_DIR`), same for `test.sh`.
- [ ] **Step 4: Smoke from the new location**

```bash
bash plugins/architecture-pack/skills/architecture-map/scripts/test.sh
# Expected: wrote …/map.html / payload round-trip OK / PASS
node plugins/architecture-pack/skills/architecture-map/scripts/validate.mjs plugins/architecture-pack/skills/architecture-map/examples/fixture.json
# Expected: ✓ valid — 5 modules, 3 layers, 3 flows
```

- [ ] **Step 5: Commit** — `feat(architecture-pack): promote /architecture-map skill from project-local to marketplace pack`

## Task 2: Register in marketplace + docs

**Files:**
- Modify: `.claude-plugin/marketplace.json` (append plugin entry; metadata.version stays 2.1.0 — it tracks core, bumped in Phase 4)
- Modify: `docs/PLUGINS.md` (new architecture-pack section, mirroring the graphify-pack section's structure: what it is, requirements, artifacts, dashboard integration)
- Modify: `CLAUDE.md` (repo root — the "What this repo is" pack list gains `architecture-pack`)

- [ ] **Step 1: marketplace.json** — append after the graphify-pack entry:

```json
    {
      "name": "architecture-pack",
      "source": "./plugins/architecture-pack",
      "description": "Repo-wide architecture map: /architecture-map generates a machine-readable JSON contract (layers, modules, file-anchored flows) + self-contained HTML viewer, freshness-stamped per commit; the swarmery dashboard serves both on its Architecture page."
    }
```

- [ ] **Step 2: docs/PLUGINS.md + CLAUDE.md pack-list mention.** Keep PLUGINS.md section ≤ 25 lines, cover: opt-in toggle, `/architecture-map` trigger, artifacts in gitignored `architecture-out/`, freshness/incremental behavior, dashboard page, relation to graphify (data source, optional).
- [ ] **Step 3: Validate + commit**

```bash
node -e "JSON.parse(require('fs').readFileSync('.claude-plugin/marketplace.json'))"
git commit -m "feat(marketplace): register architecture-pack (9th plugin) + docs"
```

## Task 3: Swarmery enables the pack (self-hosting)

**Files:**
- Modify: `.claude/settings.json` — `enabledPlugins` gains `"architecture-pack@swarmery": true`

- [ ] **Step 1: Edit settings.json** (keep existing keys; JSON stays valid).
- [ ] **Step 2: Verify the donor is gone** — `test ! -e .claude/skills/architecture-map && echo donor-removed`.
- [ ] **Step 3: Full gate**

```bash
bash scripts/scan-flavor.sh                       # ✓ clean (pack content is now under plugins/**)
find plugins scripts -name '*.sh' -exec bash -n {} \;
find plugins scripts -name '*.sh' -print0 | xargs -0 shellcheck -S error
```

- [ ] **Step 4: Commit** — `chore(claude): enable architecture-pack for self-hosted swarmery`

## Copy-paste agent prompt

```text
Repo /Volumes/Work/swarmery, branch feat/architecture-pack (already checked out).
Read first: docs/EXTENDING.md, plugins/graphify-pack/.claude-plugin/plugin.json,
.claude-plugin/marketplace.json, .claude/skills/architecture-map/SKILL.md, docs/PLUGINS.md.
Execute Tasks 1–3 of swarmery-workspace/swarmery/workspace/working/2026/07/23/architecture-pack/plan/phase-1-pack-promotion.md verbatim (contents specified there).
Constraints: git mv (preserve history); only the three specified path lines change inside SKILL.md; do NOT touch tools/swarmery/**.
Report: status, 3 commit SHAs, test.sh + validate.mjs + scan-flavor outputs, `git status` clean, confirmation that .claude/skills/architecture-map no longer exists.
```

## Acceptance criteria

- [ ] `plugins/architecture-pack/` complete; skill smoke passes from new location; donor deleted; marketplace lists 9 plugins; PLUGINS.md + CLAUDE.md updated; `architecture-pack@swarmery: true` in settings.json; scan-flavor ✓ clean; 3 commits.
