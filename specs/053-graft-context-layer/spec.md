# Spec — Graft context layer for the agent system

## WHAT

Give agents working in swarmery-managed projects a structural context layer that is
deterministic, costs no tokens to refresh, and is offered at the moment the agent is
about to explore — instead of once at session start. Measure whether it works with a
metric the dashboard already has the data for (exploration share of tool calls), and
turn the Architecture page from an iframe into an instrument: branch blast radius,
freshness as a count of commits and touched modules, and a usage panel next to the map.

Source analysis: `plan/analysis.html` (Graft × swarmery, 2026-09-08), derived from
`https://github.com/trailhq/Graft` and the swarmery daemon database.

## WHY

- Measured over 14 days in the swarmery project: 59% of tool calls (2 480 of 4 169) are
  exploration — Read/Grep/Glob plus bash grep/cat/sed/find/ls. Only 19 calls touched
  graphify or the architecture map; Serena (lsp-pack) was called 0 times.
- Both existing context artifacts need an LLM run to refresh, so they age and lose the
  agent's trust: the architecture map trails HEAD by 130 commits, the graphify graph by
  651. Advisor rule R7 already states the causal chain in prose ("stale map → agent
  greps instead"); nothing closes it.
- Graft's differentiator is not its LLM pass (graphify already does that) but a
  tree-sitter structural graph refreshed in ~3 ms before every query, a per-prompt
  injection with a relevance gate, and a post-edit blast radius. Those three mechanics
  are what this plan adopts. Its "tokens saved" ritual, telemetry and `--deep` pass are
  explicitly not adopted.
- 4 of 6 projects on the Architecture page show no `headCommit` because they are
  multi-repo workspaces without a root `.git`; freshness is silently blind there.

## Acceptance criteria

- [x] **SC-1** — The daemon computes an **exploration share** per session and per project over a date range: exploration = tool_call events whose tool is Read/Grep/Glob, or Bash whose command's first token (after `cd … &&` / env prefixes) is one of grep/rg/ugrep/cat/sed/head/tail/find/ls/tree/wc. Exposed on `GET /api/analytics/exploration` (project filter + range, same `parseRange` contract as `statsTimeseries`) and covered by a store/api test with a fixture that pins the classifier on at least 12 command shapes.
- [x] **SC-2** — The Architecture page shows the project's exploration share for the last 14 days as a sparkline with the current value next to the map header, reading from SC-1.
- [x] **SC-3** — Freshness is a number, not a boolean: the architecture DTO carries `commitsBehind` (count of commits `analyzedAtCommit..HEAD`) and `touchedModules` (modules whose `path` prefix matches any file in `git diff --name-only analyzedAtCommit..HEAD`); the page renders "N commits behind · M of K modules touched" and the rebuild button label reflects incremental mode when `analyzedAtCommit` is set.
- [x] **SC-4** — **Branch blast radius** without an LLM: `GET /api/projects/{id}/architecture/blast` maps `git diff --name-only <base>...HEAD` (base = the repo's default branch, falling back to `main`) onto `modules[].path` and onto `flows[].steps[].file`; the Architecture page lists touched modules and flows above the map and highlights them in the viewer via `postMessage` (the viewer already accepts theme messages — extend the same channel).
- [x] **SC-5** — Multi-repo freshness: when a project root has no `.git` and `.claude/project.json` lists `repos`, `HeadCommit`/`commitsBehind` are resolved per repo and the DTO carries a `repos[]` array (name, head, ok); advisor R7 uses the same resolver so the dashboard and the advisor never disagree. Existing single-repo projects keep byte-identical DTO fields.
- [ ] **SC-6** — A two-week Graft pilot on one active project is recorded: `graft init` output (files written), the exploration share for the 14 days before and the 14 days during the pilot from SC-1, and a go/no-go decision written into the phase's Completion Report. No repo-committed graph (Graft's `graft/` stays gitignored; only `.claude/` wiring is committed in the pilot project).
- [ ] **SC-7** — `plugins/graft-pack` exists as an opt-in pack modelled on `graphify-pack` (skill that wraps the external CLI, `requirements.json`, semver `0.1.0`, marketplace entry), with a `hooks.json` providing (a) a `UserPromptSubmit` hook that injects `graft ask` locators only when the top hit's name-field coverage clears a floor, with at most two "no strong match" nudges per session, and (b) a `PostToolUse` hook on `Edit|Write` that prints the file's incoming dependents (blast radius, capped at 8). Both hooks fail open, drain stdin first, respect a kill switch env var, and have `scripts/tests/*.test.sh` coverage.
- [ ] **SC-8** — `/impact` prefers `graft callers <symbol> --depth 2` when a `graft/` dir exists, then graphify, then ripgrep — and the fallback order is stated in the command's `# How to use` block. `bash scripts/scan-flavor.sh` reports clean; marketplace CI is green.
- [ ] **SC-9** — Phase 4's read-out (due 2026-09-22) is recorded either way: on a go, graft-pack becomes the recommended default for new projects in `docs/`; on a no-go, the pack stays shipped but opt-in, is removed from the pilot project, and the measured numbers land in the phase-4 and phase-5 Completion Reports. *(Operator decision 2026-09-09: phase 5 is built ahead of the read-out so the pack is ready either way; SC-7/SC-8 are therefore unconditional.)*
