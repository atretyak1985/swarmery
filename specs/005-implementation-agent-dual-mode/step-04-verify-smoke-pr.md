# Step 04 — gates, live end-to-end smoke, PR

- **Repo:** /Volumes/Work/swarmery, branch `feat/implementation-agent-plan-execution`
- **Depends on:** steps 01–03 committed
- **Estimate:** 40 min

**Files:** none in the repo (smoke fixtures live in the workspace)

## Steps

- [ ] **Step 1: CI-equivalent gates**

```bash
cd /Volumes/Work/swarmery
bash scripts/scan-flavor.sh                                   # ✓ clean
node -e "JSON.parse(require('fs').readFileSync('plugins/core/.claude-plugin/plugin.json'))" && node -e "JSON.parse(require('fs').readFileSync('.claude-plugin/marketplace.json'))" && echo JSON-OK
python3 -c "import yaml; yaml.safe_load(open('evals/promptfooconfig.yaml')); print('YAML-OK')"
for f in plugins/core/agents/implementation-agent.md plugins/core/agents/tech-lead.md; do
  head -1 "$f" | grep -q '^---$' && head -15 "$f" | grep -q '^name:' && head -15 "$f" | grep -q '^description:' && echo "FM-OK $f"
done
git status --porcelain   # empty
```

- [ ] **Step 2: Live end-to-end smoke.** Create a tiny 1-step fixture plan in the workspace, then run the real agent headlessly:

Fixture (write these two files):
`/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/21/smoke-plan-exec/plan/README.md`:
```markdown
# Smoke plan — one trivial step
| Step | Doc | Depends on |
|---|---|---|
| 01 | step-01-hello-file.md | — |
```
`/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/21/smoke-plan-exec/plan/step-01-hello-file.md`:
```markdown
# Step 01 — create hello.txt
## Copy-paste agent prompt
```
Create the file /tmp/swarmery-smoke-hello.txt containing exactly the line: hello from plan-execution smoke
Report back: the file path and its content.
```
## Acceptance criteria
- [ ] `/tmp/swarmery-smoke-hello.txt` exists and contains exactly `hello from plan-execution smoke`
```

Run:
```bash
cd /Volumes/Work/swarmery
claude -p "@implementation-agent task_dir=/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/21/smoke-plan-exec — execute this plan in Plan-execution mode end-to-end including SUMMARY.md and archiving." \
  --plugin-dir plugins/core --permission-mode acceptEdits \
  --add-dir /Volumes/Work/swarmery-workspace --add-dir /tmp --max-turns 25
```

Observe / verify afterwards:
```bash
cat /tmp/swarmery-smoke-hello.txt                              # exact content
ARCH=/Volumes/Work/swarmery-workspace/swarmery/workspace/archive/2026/07/21
ls "$ARCH"                                                      # smoke task dir moved here
ls "$ARCH"/*smoke-plan-exec*/ 2>/dev/null                       # ORCHESTRATION.md + SUMMARY.md present
```
Expected: ORCHESTRATION.md written before dispatch (check its content mentions the planned subagent), step checkbox ticked, SUMMARY.md present, dir under archive/. Preserve evidence: copy ORCHESTRATION.md + SUMMARY.md into the CURRENT task's dir (`…/2026/07/21/implementation-agent-dual-mode/smoke-evidence/`), then delete the archived smoke dir and `/tmp/swarmery-smoke-hello.txt`.

- [ ] **Step 3: Push + PR**

```bash
git push -u origin feat/implementation-agent-plan-execution
gh pr create --title "feat(core): implementation-agent dual-mode — plan-execution orchestration" --body "<summary per DESIGN.md: dual-mode by input shape; per-step dispatch with step-doc prompts; independent acceptance-criteria verification; Loop N corrected-instructions (max 3/step); SUMMARY + agent-work.sh complete archive; tech-lead step_file-only guard; core 1.11.0; 2 promptfoo cases; live e2e smoke PASSED>"
```

## Acceptance criteria

- [ ] All gates pass (flavor clean, JSON-OK, YAML-OK, FM-OK ×2, clean tree)
- [ ] Smoke: hello file correct; ORCHESTRATION.md before dispatch; SUMMARY.md written; dir archived; evidence preserved; fixtures cleaned up
- [ ] PR open
