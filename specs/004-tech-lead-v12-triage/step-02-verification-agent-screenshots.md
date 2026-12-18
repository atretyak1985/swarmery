# Step 02 — verification-agent.md: optional `screenshots_dir` input

- **Repo:** /Volumes/Work/swarmery, branch `feat/tech-lead-triage-orchestration`
- **Depends on:** — (parallel with steps 01/03/05; same branch)
- **Estimate:** 15 min

**Files:**
- Modify: `plugins/core/agents/verification-agent.md`

**Objective:** When tech-lead passes `screenshots_dir`, browser-smoke evidence is saved there with the `NN-phase{X}-{slug}.png` naming, so screenshots land in the task workspace instead of being discarded.

## Steps

- [ ] **Step 1: Frontmatter version bump**

Replace `version: 1.1.0` with `version: 1.2.0`.

- [ ] **Step 2: Add input**

Replace:

```
## Inputs (from upstream)
- `scope: string` -- which repos/files to check (or "auto-detect from changed files")
```

with:

```
## Inputs (from upstream)
- `scope: string` -- which repos/files to check (or "auto-detect from changed files")
- `screenshots_dir: string` (optional) -- task workspace dir (`{task-id}/screenshots/`); when provided, save browser-smoke screenshots there as `NN-phase5-{slug}.png` and list the saved paths in the verdict artifact
```

- [ ] **Step 3: Wire into browser verification section**

Find the browser-verification section (search `browser` in the file, below the triage matrix) and append this sentence to its first paragraph:

```
When the brief includes `screenshots_dir`, save every captured screenshot to that directory using `NN-phase5-{slug}.png` numbering and reference the file paths in `05-verification.md`; if the directory does not exist, create it.
```

- [ ] **Step 4: Verify + commit**

```bash
cd /Volumes/Work/swarmery
grep -n "screenshots_dir" plugins/core/agents/verification-agent.md   # expect 2+ hits: Inputs + browser section
git add plugins/core/agents/verification-agent.md
git commit -m "feat(core): verification-agent saves browser evidence to task screenshots dir"
```

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/tech-lead-triage-orchestration.
Read first: plugins/core/agents/verification-agent.md (whole file).
Task: apply the 3 edits in step-02-verification-agent-screenshots.md (plan dir: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/20/tech-lead-v12-triage/plan/): version 1.1.0→1.2.0, add optional screenshots_dir input, wire it into the browser-verification section with NN-phase5-{slug}.png naming.
Constraints: vendor-neutral prose; agent stays read-only for source files (writing screenshots/artifacts to the workspace is already its allowed output path).
Report back: grep -n "screenshots_dir" output + diff stat.
```

## Acceptance criteria

- [ ] `grep -c "screenshots_dir" plugins/core/agents/verification-agent.md` ≥ 2
- [ ] `grep -n "version: 1.2.0" plugins/core/agents/verification-agent.md` in frontmatter
- [ ] Frontmatter rule holds (name/description within first 15 lines)
- [ ] Commit exists
