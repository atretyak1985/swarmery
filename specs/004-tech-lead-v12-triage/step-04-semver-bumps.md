# Step 04 — semver bumps: core 1.9.1 → 1.10.0

- **Repo:** /Volumes/Work/swarmery, branch `feat/tech-lead-triage-orchestration`
- **Depends on:** steps 01–03 committed (bump covers their changes)
- **Estimate:** 10 min

**Files:**
- Modify: `plugins/core/.claude-plugin/plugin.json` (`"version": "1.9.1"` → `"1.10.0"`)
- Modify: `.claude-plugin/marketplace.json` (line ~9: `"version": "1.9.1"` → `"1.10.0"` — metadata.version tracks core)

**Objective:** Consumers adopt v1.2 tech-lead behavior via `/plugin update` (minor bump: new behavior, backward-compatible).

## Steps

- [ ] **Step 1: Bump both versions**

In `plugins/core/.claude-plugin/plugin.json` replace `"version": "1.9.1"` with `"version": "1.10.0"`.
In `.claude-plugin/marketplace.json` replace `"version": "1.9.1"` with `"version": "1.10.0"`.

- [ ] **Step 2: Validate JSON**

```bash
cd /Volumes/Work/swarmery
node -e "JSON.parse(require('fs').readFileSync('plugins/core/.claude-plugin/plugin.json'))" && \
node -e "JSON.parse(require('fs').readFileSync('.claude-plugin/marketplace.json'))" && echo OK
```
Expected: `OK`

- [ ] **Step 3: Commit**

```bash
git add plugins/core/.claude-plugin/plugin.json .claude-plugin/marketplace.json
git commit -m "chore(core): bump to 1.10.0 for tech-lead v1.2 triage/orchestration-plan"
```

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/tech-lead-triage-orchestration.
Task: bump core plugin semver 1.9.1 → 1.10.0 in plugins/core/.claude-plugin/plugin.json AND .claude-plugin/marketplace.json (metadata.version), validate both with node JSON.parse, commit with the message from step-04-semver-bumps.md.
Report back: both new version strings + JSON validation output.
```

## Acceptance criteria

- [ ] `grep '"version": "1.10.0"' plugins/core/.claude-plugin/plugin.json .claude-plugin/marketplace.json` — 2 hits
- [ ] Both files parse as JSON
- [ ] Commit exists
