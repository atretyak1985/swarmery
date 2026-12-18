# Step 02 — tech-lead guard sentence + semver bumps

- **Repo:** /Volumes/Work/swarmery, branch `feat/implementation-agent-plan-execution`
- **Depends on:** step 01 (same branch)
- **Estimate:** 15 min

**Files:**
- Modify: `plugins/core/agents/tech-lead.md` (guard + version 1.2.0→1.2.1)
- Modify: `plugins/core/.claude-plugin/plugin.json` (`"version": "1.10.0"` → `"1.11.0"`)
- Modify: `.claude-plugin/marketplace.json` (metadata `"version": "1.10.0"` → `"1.11.0"`)

## Steps

- [ ] **Step 1: tech-lead guard.** In `plugins/core/agents/tech-lead.md`, in the Delegation Patterns section, replace:

```
**Delegation depth is 1.**
```
with:
```
**Delegation depth is 1.** Dispatch @implementation-agent with a single `step_file` only — never pass a `task_dir`; its Plan-execution mode is a user entry point, not a subordinate mode.
```
(The replaced text is the bold lead-in of the existing paragraph; keep the rest of that paragraph intact after the inserted sentence.)

Then replace frontmatter `version: 1.2.0` with `version: 1.2.1`.

- [ ] **Step 2: semver.** In `plugins/core/.claude-plugin/plugin.json` replace `"version": "1.10.0"` with `"version": "1.11.0"`. In `.claude-plugin/marketplace.json` replace `"version": "1.10.0"` with `"version": "1.11.0"`.

- [ ] **Step 3: Verify + commit**

```bash
cd /Volumes/Work/swarmery
node -e "JSON.parse(require('fs').readFileSync('plugins/core/.claude-plugin/plugin.json'))" && node -e "JSON.parse(require('fs').readFileSync('.claude-plugin/marketplace.json'))" && echo JSON-OK
grep -n '"version": "1.11.0"' plugins/core/.claude-plugin/plugin.json .claude-plugin/marketplace.json   # 2 hits
grep -n "never pass a \`task_dir\`" plugins/core/agents/tech-lead.md
git add plugins/core/agents/tech-lead.md plugins/core/.claude-plugin/plugin.json .claude-plugin/marketplace.json
git commit -m "chore(core): tech-lead step_file-only guard for implementation-agent; bump core to 1.11.0"
```

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/implementation-agent-plan-execution.
Task: apply the 2 edits + semver bumps in step-02-tech-lead-guard-and-semver.md (plan dir: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/21/implementation-agent-dual-mode/plan/). Anchored replacements; BLOCKED on anchor mismatch.
Report back: grep outputs, JSON-OK, commit SHA.
```

## Acceptance criteria

- [ ] Guard sentence present in Delegation Patterns; rest of the paragraph intact
- [ ] tech-lead frontmatter `version: 1.2.1`
- [ ] Both JSON files parse and show 1.11.0
- [ ] Commit exists; exactly 3 files in diff
