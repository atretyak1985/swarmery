# Step 06 — repo-wide verification, live smoke, PR

- **Repo:** /Volumes/Work/swarmery, branch `feat/tech-lead-triage-orchestration`
- **Depends on:** steps 01–05 committed
- **Estimate:** 30 min

**Files:** none modified (verification only + PR)

**Objective:** Prove CI-equivalents pass locally, smoke-test the new tech-lead behavior in a live session, open the PR.

## Steps

- [ ] **Step 1: CI-equivalent gates**

```bash
cd /Volumes/Work/swarmery
bash scripts/scan-flavor.sh                    # Expected: ✓ clean
node -e "JSON.parse(require('fs').readFileSync('plugins/core/.claude-plugin/plugin.json'))" \
  && node -e "JSON.parse(require('fs').readFileSync('.claude-plugin/marketplace.json'))" && echo JSON-OK
find plugins scripts -name '*.sh' -exec bash -n {} \; && echo SH-OK   # unchanged, sanity only
# frontmatter rule for all touched agents:
for f in plugins/core/agents/tech-lead.md plugins/core/agents/verification-agent.md plugins/core/agents/summary-generator.md; do
  head -1 "$f" | grep -q '^---$' && head -15 "$f" | grep -q '^name:' && head -15 "$f" | grep -q '^description:' && echo "FM-OK $f"
done
```
Expected: `✓ clean`, `JSON-OK`, `SH-OK`, three `FM-OK` lines.

- [ ] **Step 2: Live smoke with uncommitted-cache-safe loading**

Installed plugins run from cache, so test from source:

```bash
cd /Volumes/Work/swarmery && claude --plugin-dir plugins/core
```

In the session, prompt:
`@tech-lead Users report the CSV export button broke after the last release (TypeError in console). Fix it.`

Observe (do not let it run to completion — stop after Phase 1/first dispatch):
1. A `TRIAGE | type: bug | mode: … | rationale: …` line appears before mode routing.
2. `ORCHESTRATION.md` is created in the task workspace dir BEFORE any subagent dispatch.
3. First dispatched agent is `@debugger`, not a planner.

- [ ] **Step 3: Optional paid eval run** (see step-05, Step 4)

- [ ] **Step 4: Push + PR**

```bash
git push -u origin feat/tech-lead-triage-orchestration
gh pr create --title "feat(core): tech-lead v1.2 — task-type triage, orchestration plan, workspace screenshots" --body "$(cat <<'EOF'
## Summary
- Phase 0 task-type triage (feature/bug/design/mixed) before size-based mode routing; bug → @debugger RCA before any planner; design → mandatory Phase 3.5 @architecture-designer
- Mandatory `{task-id}/ORCHESTRATION.md`: planned subagents + verification strategy before first dispatch; `Loop N — corrected instructions` appended before every re-dispatch
- Screenshot convention `{task-id}/screenshots/NN-phase{X}-{slug}.png` wired through @verification-agent (`screenshots_dir` input) and @summary-generator (SUMMARY.md cites screenshots + orchestration deviations)
- core 1.9.1 → 1.10.0; 3 new promptfoo golden tests

## Risk notes
- Prompt-only change; no scripts/hooks touched. Rollback = revert + patch bump.
- Eval run is manual (API cost); triage contract locked by contains/regex asserts.

## Verification
- scan-flavor.sh ✓ clean; JSON manifests parse; agent frontmatter rule holds
- Live smoke via --plugin-dir: TRIAGE line + ORCHESTRATION.md before first dispatch + debugger-first on bug input
EOF
)"
```

- [ ] **Step 5: After merge (not in PR):** run `scripts/sync-cache.sh` or `/plugin update` so the local installed cache picks up 1.10.0.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/tech-lead-triage-orchestration (steps 01–05 already committed).
Task: run the CI-equivalent gate block from step-06-verify-and-pr.md (plan dir: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/20/tech-lead-v12-triage/plan/) and report each result verbatim. Do NOT push or open the PR — report readiness; the human (or orchestrator) triggers Step 2 live smoke and Step 4 PR.
Report back: scan-flavor output, JSON-OK/SH-OK/FM-OK lines, git log --oneline main..HEAD.
```

## Acceptance criteria

- [ ] `scan-flavor.sh` → "✓ clean"
- [ ] JSON + frontmatter + shell gates all pass
- [ ] Live smoke shows: TRIAGE line, ORCHESTRATION.md before first dispatch, debugger-first on bug input
- [ ] PR open with conventional-commit history (4-5 commits: steps 01, 02, 03, 04, 05)
