# Phase 1 — Schema, Skill, Validator, Dogfood JSON

**Repo:** `/Volumes/Work/swarmery` | **Branch:** `feat/architecture-map-skill` (from fresh `main`) | **Depends on:** — | **Estimate:** 0.5 d

**Objective:** Ship the project-local `/architecture-map` skill: a frozen JSON contract (`architecture-map.schema.json`), a zero-dependency validator, the SKILL.md generation playbook (graphify-grounded, incremental, flows-first), and the first dogfooded `architecture-out/architecture-map.json` for swarmery itself.

**Read first:** root `CLAUDE.md` (self-hosting section), `.claude/project.json`, `plugins/graphify-pack/skills/graphify/skill.md`, `graphify-out/GRAPH_REPORT.md` (skim communities), `docs/EXTENDING.md` (graduation rule).

---

## Task 1: JSON contract

**Files:**
- Create: `.claude/skills/architecture-map/schema/architecture-map.schema.json`
- Modify: `.gitignore` (repo root)

- [ ] **Step 1: Write the schema**

```json
{
  "$schema": "http://json-schema.org/draft-07/schema#",
  "$id": "architecture-map.schema.json",
  "title": "Architecture Map",
  "description": "Repo-wide architecture contract consumed by AI agents and rendered by the architecture-map HTML viewer.",
  "type": "object",
  "required": ["schemaVersion", "analyzedAt", "analyzedAtCommit", "project", "layers", "modules", "flows"],
  "additionalProperties": false,
  "properties": {
    "schemaVersion": { "const": 1 },
    "analyzedAt": { "type": "string", "description": "ISO date of analysis" },
    "analyzedAtCommit": { "type": "string", "minLength": 7, "description": "git rev-parse HEAD at analysis time" },
    "project": {
      "type": "object",
      "required": ["name", "description", "techStack", "entryPoints"],
      "additionalProperties": false,
      "properties": {
        "name": { "type": "string" },
        "description": { "type": "string" },
        "techStack": { "type": "array", "items": { "type": "string" } },
        "entryPoints": { "type": "array", "items": { "type": "string" }, "description": "real file paths" }
      }
    },
    "layers": {
      "type": "array",
      "minItems": 2,
      "items": {
        "type": "object",
        "required": ["id", "name", "order"],
        "additionalProperties": false,
        "properties": {
          "id": { "type": "string", "pattern": "^[a-z0-9-]+$" },
          "name": { "type": "string" },
          "description": { "type": "string" },
          "order": { "type": "integer", "description": "left-to-right column order in the viewer" }
        }
      }
    },
    "modules": {
      "type": "array",
      "minItems": 5,
      "items": {
        "type": "object",
        "required": ["id", "name", "path", "layer", "responsibility"],
        "additionalProperties": false,
        "properties": {
          "id": { "type": "string", "pattern": "^[a-z0-9-]+$" },
          "name": { "type": "string" },
          "path": { "type": "string", "description": "repo-relative directory or file" },
          "layer": { "type": "string", "description": "ref layers[].id" },
          "responsibility": { "type": "string" },
          "dependencies": { "type": "array", "items": { "type": "string" }, "description": "refs modules[].id" },
          "exports": { "type": "array", "items": { "type": "string" } },
          "keyFiles": { "type": "array", "items": { "type": "string" } },
          "relatedModules": { "type": "array", "items": { "type": "string" }, "description": "refs modules[].id" }
        }
      }
    },
    "flows": {
      "type": "array",
      "minItems": 3,
      "items": {
        "type": "object",
        "required": ["id", "name", "description", "steps"],
        "additionalProperties": false,
        "properties": {
          "id": { "type": "string", "pattern": "^[a-z0-9-]+$" },
          "name": { "type": "string" },
          "description": { "type": "string" },
          "steps": {
            "type": "array",
            "minItems": 2,
            "items": {
              "type": "object",
              "required": ["from", "to", "action"],
              "additionalProperties": false,
              "properties": {
                "from": { "type": "string", "description": "ref modules[].id" },
                "to": { "type": "string", "description": "ref modules[].id" },
                "action": { "type": "string", "description": "what happens on this hop" },
                "file": { "type": "string", "description": "real file anchoring this step" },
                "payload": { "type": "string", "description": "what data crosses the hop" }
              }
            }
          }
        }
      }
    },
    "apis": {
      "type": "array",
      "items": {
        "type": "object",
        "required": ["method", "path"],
        "additionalProperties": false,
        "properties": {
          "method": { "type": "string" },
          "path": { "type": "string" },
          "handlerFile": { "type": "string" },
          "description": { "type": "string" }
        }
      }
    },
    "database": {
      "type": "object",
      "additionalProperties": false,
      "properties": {
        "engine": { "type": "string" },
        "migrationsPath": { "type": "string" },
        "tables": {
          "type": "array",
          "items": {
            "type": "object",
            "required": ["name"],
            "additionalProperties": false,
            "properties": { "name": { "type": "string" }, "purpose": { "type": "string" } }
          }
        }
      }
    },
    "externalServices": {
      "type": "array",
      "items": {
        "type": "object",
        "required": ["name", "purpose"],
        "additionalProperties": false,
        "properties": {
          "name": { "type": "string" },
          "purpose": { "type": "string" },
          "usedBy": { "type": "array", "items": { "type": "string" }, "description": "refs modules[].id" }
        }
      }
    },
    "conventions": {
      "type": "object",
      "additionalProperties": false,
      "properties": {
        "naming": { "type": "string" },
        "folderStructure": { "type": "string" },
        "patternsUsed": { "type": "array", "items": { "type": "string" } }
      }
    },
    "importantNotes": { "type": "array", "items": { "type": "string" } }
  }
}
```

- [ ] **Step 2: Gitignore the artifact dir** — append to repo-root `.gitignore`:

```gitignore
architecture-out/
```

- [ ] **Step 3: Commit**

```bash
git add .claude/skills/architecture-map/schema/architecture-map.schema.json .gitignore
git commit -m "feat(claude): add architecture-map JSON contract (project-local skill, phase 1)"
```

## Task 2: Zero-dep validator

**Files:**
- Create: `.claude/skills/architecture-map/scripts/validate.mjs`

The validator is the real gate (the schema file documents the contract; we deliberately avoid an ajv dependency). It checks structure **and** referential integrity the schema can't express.

- [ ] **Step 1: Write the validator**

```js
#!/usr/bin/env node
// validate.mjs — structural + referential validation for architecture-map.json.
// Zero dependencies. Exit 0 = valid, 1 = invalid (errors listed), 2 = usage.
import { readFileSync } from 'node:fs';

const file = process.argv[2];
if (!file) {
  console.error('usage: validate.mjs <architecture-map.json>');
  process.exit(2);
}

let map;
try {
  map = JSON.parse(readFileSync(file, 'utf8'));
} catch (e) {
  console.error(`unreadable or invalid JSON: ${e.message}`);
  process.exit(1);
}

const errors = [];
const isStr = (v) => typeof v === 'string' && v.length > 0;
const isArr = Array.isArray;
const slug = /^[a-z0-9-]+$/;

// --- structure ---
if (map.schemaVersion !== 1) errors.push('schemaVersion must be 1');
if (!isStr(map.analyzedAt)) errors.push('analyzedAt missing');
if (!isStr(map.analyzedAtCommit) || map.analyzedAtCommit.length < 7)
  errors.push('analyzedAtCommit missing or shorter than 7 chars');
const p = map.project ?? {};
if (!isStr(p.name)) errors.push('project.name missing');
if (!isStr(p.description)) errors.push('project.description missing');
if (!isArr(p.techStack)) errors.push('project.techStack must be an array');
if (!isArr(p.entryPoints)) errors.push('project.entryPoints must be an array');

if (!isArr(map.layers) || map.layers.length < 2) errors.push('layers: need >= 2');
if (!isArr(map.modules) || map.modules.length < 5) errors.push('modules: need >= 5');
if (!isArr(map.flows) || map.flows.length < 3) errors.push('flows: need >= 3');
if (errors.length) {
  errors.forEach((e) => console.error(`✗ ${e}`));
  process.exit(1);
}

// --- id uniqueness ---
const dupes = (list, ctx) => {
  const seen = new Set();
  for (const item of list) {
    if (!isStr(item.id) || !slug.test(item.id)) errors.push(`${ctx}: bad id "${item.id}"`);
    else if (seen.has(item.id)) errors.push(`${ctx}: duplicate id "${item.id}"`);
    seen.add(item.id);
  }
  return seen;
};
const layerIds = dupes(map.layers, 'layers');
const moduleIds = dupes(map.modules, 'modules');
dupes(map.flows, 'flows');

// --- modules: required fields + refs ---
for (const m of map.modules) {
  const ctx = `module "${m.id}"`;
  if (!isStr(m.name)) errors.push(`${ctx}: name missing`);
  if (!isStr(m.path)) errors.push(`${ctx}: path missing`);
  if (!isStr(m.responsibility)) errors.push(`${ctx}: responsibility missing`);
  if (!layerIds.has(m.layer)) errors.push(`${ctx}: unknown layer "${m.layer}"`);
  for (const d of m.dependencies ?? [])
    if (!moduleIds.has(d)) errors.push(`${ctx}: unknown dependency "${d}"`);
  for (const r of m.relatedModules ?? [])
    if (!moduleIds.has(r)) errors.push(`${ctx}: unknown relatedModule "${r}"`);
}

// --- flows: step refs + anchors ---
for (const f of map.flows) {
  const ctx = `flow "${f.id}"`;
  if (!isStr(f.name)) errors.push(`${ctx}: name missing`);
  if (!isStr(f.description)) errors.push(`${ctx}: description missing`);
  if (!isArr(f.steps) || f.steps.length < 2) {
    errors.push(`${ctx}: needs >= 2 steps`);
    continue;
  }
  f.steps.forEach((s, i) => {
    if (!moduleIds.has(s.from)) errors.push(`${ctx} step ${i + 1}: unknown from "${s.from}"`);
    if (!moduleIds.has(s.to)) errors.push(`${ctx} step ${i + 1}: unknown to "${s.to}"`);
    if (!isStr(s.action)) errors.push(`${ctx} step ${i + 1}: action missing`);
  });
  if (!f.steps.some((s) => isStr(s.file)))
    errors.push(`${ctx}: no step is anchored to a file — add "file" to at least one step`);
}

// --- externalServices.usedBy refs ---
for (const svc of map.externalServices ?? [])
  for (const u of svc.usedBy ?? [])
    if (!moduleIds.has(u)) errors.push(`externalService "${svc.name}": unknown usedBy "${u}"`);

if (errors.length) {
  errors.forEach((e) => console.error(`✗ ${e}`));
  console.error(`\n${errors.length} error(s)`);
  process.exit(1);
}
console.log(`✓ valid — ${map.modules.length} modules, ${map.layers.length} layers, ${map.flows.length} flows`);
```

- [ ] **Step 2: Negative + positive smoke**

```bash
node .claude/skills/architecture-map/scripts/validate.mjs /dev/null; echo "exit=$?"
# Expected: "unreadable or invalid JSON: …", exit=1
printf '{"schemaVersion":1}' > /tmp/am-bad.json
node .claude/skills/architecture-map/scripts/validate.mjs /tmp/am-bad.json; echo "exit=$?"
# Expected: lists analyzedAt/project/layers/modules/flows errors, exit=1
```

- [ ] **Step 3: Commit**

```bash
git add .claude/skills/architecture-map/scripts/validate.mjs
git commit -m "feat(claude): architecture-map referential validator (zero-dep)"
```

## Task 3: SKILL.md — the generation playbook

**Files:**
- Create: `.claude/skills/architecture-map/SKILL.md`

- [ ] **Step 1: Write the skill**

```markdown
---
name: architecture-map
description: Generate or refresh the repo-wide architecture map — architecture-out/architecture-map.json (machine contract with named flows) + architecture-map.html (self-contained viewer). Use when the user asks for an architecture map, repo map, "/architecture-map", or when an agent needs a fresh machine-readable architecture overview. NOT for per-epic C4 deep-dives (use c4-architecture-docs) and NOT for building the knowledge graph itself (use /graphify).
---

# Architecture Map

Produce `<repo>/architecture-out/architecture-map.json` + `.html`. The JSON is the
source of truth; the HTML is rendered from it by `scripts/build.sh` — never write
HTML by hand.

## 0. Freshness gate (always first)

```bash
HEAD=$(git rev-parse HEAD)
LAST=$(node -e "try{console.log(JSON.parse(require('fs').readFileSync('architecture-out/architecture-map.json')).analyzedAtCommit)}catch{console.log('')}")
```

- `LAST == HEAD` → report "architecture map is up to date (commit <short>)" and STOP.
- `LAST` non-empty → **incremental mode**: `git diff --name-only $LAST..HEAD` →
  map changed paths onto existing `modules[].path` prefixes; re-describe ONLY
  touched modules, re-check only flows whose steps reference them; keep the rest.
- `LAST` empty → full analysis.

## 1. Inventory (ground truth, no invention)

- `.claude/project.json` — name, repos, stack, domainTerms.
- Root `CLAUDE.md` — layout section, commands, hard rules → `conventions` + `importantNotes`.
- `graphify-out/graph.json` if present (nodes have `community`/`community_name`,
  top-level `built_at_commit`): communities are *candidate* module groupings,
  god nodes are *candidate* hubs. Curate — target 15–40 modules, never 1:1 with
  communities. If graphify's `built_at_commit` trails HEAD, note it in
  `importantNotes` and lean on direct exploration instead.
- Manifests (`package.json`, `go.mod`, `plugin.json`, workflow YAML) → techStack,
  entryPoints, externalServices.

## 2. Layers

Pick 3–7 layers that fit THIS repo (do not force presentation/domain/infra onto
a repo that is a plugin marketplace or a CLI). `order` = left-to-right viewer
columns, upstream (actors/entrypoints) first.

## 3. Modules (fan out)

Dispatch parallel read-only subagents, one per layer (or per module group for
big layers). Each returns, per module: `responsibility` (1–2 sentences),
`keyFiles` (3–7 real paths — verify each exists), `exports` (public surface:
commands, endpoints, functions), `dependencies` (ids of modules it imports/calls).
Real paths only — a file that does not exist is a hard failure.

## 4. Flows (the point of the map)

5–10 named end-to-end scenarios a developer actually asks about ("what happens
when X"). Each step: `from`/`to` module ids, `action`, `file` anchor (at least
one per flow), `payload` where meaningful. Prefer flows crossing ≥ 3 modules.

## 5. Synthesize + validate + render

Assemble the full JSON (`schemaVersion: 1`, `analyzedAt` = today,
`analyzedAtCommit` = HEAD). Then:

```bash
mkdir -p architecture-out
node .claude/skills/architecture-map/scripts/validate.mjs architecture-out/architecture-map.json
bash .claude/skills/architecture-map/scripts/build.sh \
  --json architecture-out/architecture-map.json \
  --out  architecture-out/architecture-map.html
```

Fix every validator error before rendering. Finish by reporting: module/flow
counts, commit stamp, and the two artifact paths.
```

- [ ] **Step 2: Commit**

```bash
git add .claude/skills/architecture-map/SKILL.md
git commit -m "feat(claude): /architecture-map generation playbook (graphify-grounded, incremental)"
```

## Task 4: Dogfood — swarmery's own JSON

Run after Task 3 (and ideally after Phase 2 lands, so `build.sh` exists; JSON part does not need it).

- [ ] **Step 1: Generate.** In a live session at `/Volumes/Work/swarmery`, invoke `/architecture-map` and let the skill run the full pipeline. Candidate flows to consider (verify against code, don't copy blindly): session transcript → `internal/ingest` → SQLite → SPA; permission-request hook → `internal/approvals` → auto-approve rule → notification; plugin toggle PUT → `projectscan`; `/plugin update` distribution from `marketplace.json`; serena start → `toolproc` → reverse proxy.
- [ ] **Step 2: Validate.**

```bash
node .claude/skills/architecture-map/scripts/validate.mjs architecture-out/architecture-map.json
# Expected: "✓ valid — N modules, M layers, K flows" with N in 15–40, K >= 5
```

- [ ] **Step 3: Freshness no-op check.** Re-invoke `/architecture-map` with no new commits. Expected: "up to date" and no file writes.
- [ ] **Step 4: Nothing to commit** (`architecture-out/` is gitignored) — confirm `git status` clean apart from intended skill files.

## Copy-paste agent prompt (Tasks 1–3)

```text
Repo: /Volumes/Work/swarmery, branch feat/architecture-map-skill (create from fresh main).
Read first: CLAUDE.md (self-hosting + layout), .claude/project.json, docs/EXTENDING.md,
plugins/core/skills/mermaid-viewer/scripts/build.sh (house sentinel idiom, context only).

Tasks (all content is fully specified in
swarmery-workspace/swarmery/workspace/working/2026/07/23/architecture-map/plan/phase-1-schema-and-skill.md — follow it verbatim):
1. Create .claude/skills/architecture-map/schema/architecture-map.schema.json (Task 1 Step 1) and append "architecture-out/" to .gitignore. Commit.
2. Create .claude/skills/architecture-map/scripts/validate.mjs (Task 2 Step 1). Run the negative smokes in Task 2 Step 2 and paste their output. Commit.
3. Create .claude/skills/architecture-map/SKILL.md (Task 3 Step 1). Commit.

Verification to report back: the three commit SHAs, validator smoke output,
`bash scripts/scan-flavor.sh` output (must stay "✓ clean"),
`git status` (only intended files).
Do NOT touch plugins/**, tools/swarmery/**, or generate the dogfood JSON — that is Task 4, run separately.
```

## Acceptance criteria

- [ ] `.claude/skills/architecture-map/{SKILL.md,schema/architecture-map.schema.json,scripts/validate.mjs}` exist on the branch; `architecture-out/` gitignored.
- [ ] Validator: invalid input → exit 1 with itemized errors; valid dogfood map → exit 0.
- [ ] Dogfood JSON: 15–40 modules, ≥ 5 flows, every flow file-anchored, `analyzedAtCommit` = generation HEAD.
- [ ] Re-run on unchanged HEAD is a reported no-op.
- [ ] `scripts/scan-flavor.sh` → "✓ clean".
