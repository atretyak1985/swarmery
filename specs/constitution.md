# Constitution

The project's hard rules. Every plan checks itself against these articles in
its README's `## Constitution check` section (one line per article: complies,
or a deviation with its justification); `swarmery plan-check --constitution
specs/constitution.md` warns when that section is missing.

### C-1 — Vendor neutrality (docs/NEUTRALITY.md)

- **Brand tokens** (company/product names, internal repo names, env aliases, cloud regions) are forbidden **everywhere** in `plugins/**`.
- **Domain vocabulary** (drones, wearables, …) is legitimate only inside its own domain pack, forbidden in `core`.
- Scripts and hooks read flavor from `${CLAUDE_PROJECT_DIR}/.claude/project.json` at runtime; never hard-code paths or project names.
- Prose examples use neutral placeholders (`apps/<mainApp>`, `<device>`, `<envAlias>`) or neutral example domains (`orders/line-items`).
- Agent frontmatter identity is `swarmery-core`.
- `scripts/scan-flavor.sh` is the ratchet: the count must stay at zero.

### C-2 — Graduation rule: flow goes UP only (docs/EXTENDING.md)

New components are born project-local (in a consumer's `.claude/`). When a second project needs one, promote it to a domain pack; when every project needs it, promote to `core`. Never copy framework files downward into projects. Promotion = de-flavor it → move into pack/core → bump that plugin's semver → delete the donor's local copy.

On a name collision, a consumer's project-local component overrides the plugin's — that's the intended override mechanism, not forking.

### C-3 — Template resolution

Agents look in `${CLAUDE_PROJECT_DIR}/.claude/templates/` first, then fall back to `${CLAUDE_PLUGIN_ROOT}/templates/`. Generic templates ship with core; project-specific ones stay with the project.

### C-4 — Plugin semver on every change

Every change to a plugin bumps the explicit semver in its `plugins/<name>/.claude-plugin/plugin.json`, so consumers adopt it via `/plugin update`; the marketplace `metadata.version` in `.claude-plugin/marketplace.json` tracks the `core` version.

### C-5 — Operator gates

Commits, pushes, PRs/MRs, merges, migrations and deploys are the operator's call. An agent keeps going through work that does not need the operator, but never through one of these gates, and permission prompts stay on. Anything destructive — deleting data, force-pushing, rewriting history, or changing something outside this repository — waits for the operator.

### C-6 — Work artifacts live outside this repo

All new plans, specs and design docs — including ones for `tools/swarmery` — are written to the private workspace repo inside the task dir: `<workspace>/swarmery/workspace/working/{YYYY}/{MM}/{DD}/{slug}/plan/` (the workspace root defaults to `$HOME/swarmery-workspace`, overridable via `AGENT_WORKSPACE_ROOT` / `SWARMERY_WORKSPACE_ROOT`). The in-repo `tools/swarmery/docs/plan/` tree is a frozen record of shipped phases; never add planning artifacts to it or anywhere else in this repo. `CLAUDE.md` ("Work artifacts (hard rule)") carries the full layout.
