# Phase 2 — Static per-session floor trim

Repo: `/Volumes/Work/swarmery` (Task 3 only; Tasks 1–2 are machine-local files)
Branch: `dev` (checkout directly, commit only your own files)
Depends on: —
Estimate: 1.5 h

## Objective

Every session on this machine starts with ~15k tokens of always-loaded index
material before the first prompt. Measured contributors and targets:

| Item | Now | Target | Kind |
|---|---|---|---|
| `~/.claude/projects/-Volumes-Work-swarmery/memory/MEMORY.md` | 9.5 KB (content dump) | ≤2.5 KB (true index) | machine file |
| Global plugins figma (5.4 KB skill descs) + atlassian (2.5 KB) + claude-code-setup (0.4 KB) | always loaded | per-project opt-in | machine settings |
| `plugins/core` skill descriptions (29 skills) | 10,778 B | ≤7,000 B | repo commit |
| `plugins/core` agent descriptions (41 agents) | 6,015 B | leave (already ~147 B avg) | — |

This trims cache-write on every session start AND removes noise the model re-reads
on every turn of every session.

## Task 1 — MEMORY.md compression (machine file, no repo commit)

File: `/Users/dev/.claude/projects/-Volumes-Work-swarmery/memory/MEMORY.md`

Rules:
- Each line becomes `- [Title](file.md) — <hook ≤160 chars>`: current status + the
  one fact needed to decide whether to open the file. Everything else lives in the
  per-memory file.
- **Before** trimming a line, open its memory file and verify the dense content
  being cut from the index already exists in the file body; if not, move it there
  first (append, don't rewrite history).
- Fully-shipped closed topics (e.g. `fusion-orchestration-plan`, `plans-page-lifecycle`,
  `graphify-replaces-gitnexus`, `tool-dashboards-sidebar`, `project-plugin-toggles-plan`,
  `retro-improvement-loop-plan`) get one-line "DONE <date>, see file" hooks — the
  detail is archival.
- Verify: `wc -c MEMORY.md` ≤ 2560 bytes; every `[Title](file.md)` link resolves
  (`ls` each referenced file).

## Task 2 — global plugin diet (machine settings, no repo commit)

File: `~/.claude/settings.json` → `enabledPlugins`.

Set to `false` (do not delete the keys — keeps intent visible):
- `"figma@claude-plugins-official": false` (10 skills, 5.4 KB descriptions + MCP tool names — used occasionally, not daily)
- `"atlassian@claude-plugins-official": false` (5 skills, 2.5 KB — Jira work is project-specific)
- `"claude-code-setup@claude-plugins-official": false` (1 skill, invoked rarely and explicitly)
- `"lsp-pack@swarmery": false` globally, then add `"lsp-pack@swarmery": true` to
  `/Volumes/Work/swarmery/.claude/settings.json` → `enabledPlugins`. Rationale
  (measured): the Serena MCP server runs in EVERY session on every project — its
  instructions block + 25 deferred tool names + a live process — yet the events
  table shows **0 serena tool calls in the DB's entire history**. Phase 5 adds
  routing so it gets used where it pays (Go/TS refactors in swarmery); other
  projects opt in per-repo when needed.

Keep enabled: superpowers, code-review, context7, claude-md-management,
typescript-lsp, commit-commands, frontend-design, architecture-pack@swarmery.

Re-enable path (put this line in the report so the user sees it): per-project via
that project's `.claude/settings.json` → `"enabledPlugins": {"figma@claude-plugins-official": true}`,
or globally back to `true` when a figma/jira work period starts.

Verify: JSON parses (`python3 -c "import json;json.load(open('$HOME/.claude/settings.json'))"`).
A NEW session (not this one) will show the reduced skill list.

## Task 3 — core plugin description trim (repo commit)

Files: `plugins/core/skills/*/SKILL.md` (29 files), `plugins/core/.claude-plugin/plugin.json`,
`.claude-plugin/marketplace.json`.

1. Rank offenders: `for f in plugins/core/skills/*/SKILL.md; do echo "$(awk '/^description:/' $f | wc -c) $f"; done | sort -rn | head -12`.
2. Rewrite the longest descriptions to ≤200 B each, preserving: the trigger phrase(s)
   the model matches on, and the single most confusable NOT-for redirect (e.g.
   `monitoring` ↔ `observability` mutual redirects survive; multi-sentence NOT-for
   essays do not). Descriptions are routing signatures, not documentation — the body
   of the skill still carries the full contract.
3. Add `disable-model-invocation: true` frontmatter to user-ritual skills that are
   only ever invoked as `/name` and should cost zero index tokens:
   `land`, `new-feature-branch`, `statusline-help`, `dashboard`.
   Do NOT add it to anything the tech-lead/orchestrator auto-invokes (`run-plan`,
   `impact`, `search`, `find`, domain skills).
4. Bump `plugins/core/.claude-plugin/plugin.json` minor **from the version on disk
   when you execute** (2.7.0 → 2.8.0 as of plan-writing; the file carries unrelated
   uncommitted edits — preserve them). Update `.claude-plugin/marketplace.json`
   `metadata.version` to match.
5. Verify:
   - `find plugins/core/skills -name SKILL.md -exec awk '/^description:/{print}' {} \; | wc -c` ≤ 7000
   - `bash scripts/scan-flavor.sh` → "✓ clean"
   - `node -e "JSON.parse(require('fs').readFileSync('plugins/core/.claude-plugin/plugin.json'))"` and same for `marketplace.json`
   - CI frontmatter rule: every SKILL.md still has `name:`/`description:` in the first 15 lines starting with `---`.
6. Commit: `refactor(core): trim skill descriptions to routing signatures, slash-only rituals cost zero index tokens (2.8.0)` — only `plugins/core/**` + `marketplace.json`.
7. `bash scripts/sync-cache.sh` so installed sessions pick up the trim without waiting for `/plugin update`.

## TICK CONTRACT

Whoever executes this phase (agent **or** human in a manual session) MUST tick the acceptance-criteria checkboxes below in THIS file (`- [ ]` → `- [x]`) as each criterion is verified, in the same commit/session as the work. Do not report completion without ticking.

## Acceptance criteria

- [x] `MEMORY.md` ≤ 2560 bytes; all links resolve; no fact was deleted without first confirming/moving it into its per-memory file.
- [x] `~/.claude/settings.json` parses; figma/atlassian/claude-code-setup set to `false`; report includes the re-enable instructions.
- [~] Core skill descriptions total ≤ 7000 bytes (**MET: 6740 B**, 20 descriptions rewritten to routing signatures; no auto-invoked skill was disabled). **DEVIATION on the `disable-model-invocation` sub-item:** `land`, `new-feature-branch`, `statusline-help`, `dashboard` exist ONLY as commands (`plugins/core/commands/*.md`), not as skills — there is no SKILL.md frontmatter to attach the key to. Commands are already `/name`-only and never enter the model's always-loaded skill index, so the intent (zero index tokens for these rituals) is already satisfied. No meaningful edit possible; escalated, not silently patched.
- [x] `scan-flavor.sh` clean; both JSON manifests parse; core at 2.8.0 in plugin.json AND marketplace metadata.
- [x] Committed (repo files only) and `sync-cache.sh` run.

## Copy-paste agent prompt

```
You are working in /Volumes/Work/swarmery on branch dev (no worktree; the checkout
has unrelated uncommitted files — commit ONLY plugins/core/** and
.claude-plugin/marketplace.json). Tasks 1-2 edit machine-local files outside the
repo (allowed, explicitly in scope): ~/.claude/projects/-Volumes-Work-swarmery/memory/MEMORY.md
and ~/.claude/settings.json — do NOT commit those anywhere.

Read first:
- workspace plan doc: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/27/token-cost-optimization/plan/phase-2-static-floor-trim.md (THIS file — execute Tasks 1-3 exactly, including every Verify block)
- /Volumes/Work/swarmery/CLAUDE.md (marketplace conventions: semver bump rule, neutrality scan, sync-cache)
- 3-4 of the longest plugins/core/skills/*/SKILL.md descriptions before rewriting, to learn the house trigger-phrase style

Summary: (1) compress MEMORY.md into a true index (≤2.5 KB, move any content not
already in per-memory files into them first); (2) disable figma/atlassian/
claude-code-setup in global enabledPlugins; (3) trim core skill descriptions to
≤7 KB total, add disable-model-invocation to land/new-feature-branch/statusline-help/
dashboard, bump core to 2.8.0 + marketplace metadata, scan-flavor clean, commit,
sync-cache.sh.

Verification commands are inline in each task. Report back: byte counts before/after
for each of the three items, list of rewritten skill descriptions, commit hash.
Tick the acceptance checkboxes in the plan doc as you verify each.
```
