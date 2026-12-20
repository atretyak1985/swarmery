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

**Autopilot landing exception (D-1, plan 099).** On a plan whose autopilot switch is on, the swarmery daemon itself pushes the phase's run branch `swarm/phase-<id>`, opens its change request and merges it — only once the phase's verification, review and test-first check are each passed or switched off for that phase, and the change request's CI is green or absent. It merges at the head those gates judged, never forced, and records the merge in the phase doc. A failing gate is never waived by the autopilot: it reruns, fixes or opens a follow-up phase, and what exhausts its bounded attempts reaches the operator. Every other gate in this article — commits and pushes outside a phase run, merges of any other branch, migrations, deploys — and every destructive action stays the operator's. An agent session (an executor, the orchestrator) never merges; the daemon does.

### C-6 — Plans live in `specs/NNN-<slug>/`

All new plans, specs and design docs — including ones for `tools/swarmery` — are written to this repo's `specs/NNN-<slug>/`: a flat dir directly under `specs/`, its number one past the largest already taken on disk, on the default branch or on an unmerged `plan/*` branch, its slug without a date prefix, and its `README.md` opening with the `**Started:** YYYY-MM-DD · **Status:** active` row under the H1. A plan is written in three reviewed stages (`spec`, `plan`, `phases`) and is `local`, `pr-open` (under review on `plan/NNN-<slug>`; its phases do not start) or `merged`. Once merged, nobody writes it straight into the default branch: a phase run edits its own document on its run branch (`branch` mode; a phase in another repository is lent a copy — `lend` mode), and every other edit goes through the plan's record branch `plan/NNN-<slug>-record` and its one PR. Service data stays in the gitignored `.swarmery/workspace/`, never in `specs/`. The old private workspace tree (`…/workspace/working/{YYYY}/{MM}/{DD}/{slug}/plan/`) is frozen history until `swarmery migrate-plans` carries its plans over, and the in-repo `tools/swarmery/docs/plan/` tree stays a frozen record of shipped phases; never add planning artifacts to either. `CLAUDE.md` ("Work artifacts (hard rule)") carries the full layout.
