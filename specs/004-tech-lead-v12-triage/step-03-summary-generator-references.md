# Step 03 — summary-generator.md: SUMMARY.md cites screenshots + orchestration deviations

- **Repo:** /Volumes/Work/swarmery, branch `feat/tech-lead-triage-orchestration`
- **Depends on:** — (parallel with steps 01/02/05; same branch)
- **Estimate:** 15 min

**Files:**
- Modify: `plugins/core/agents/summary-generator.md`

**Objective:** The canonical Phase 8 `SUMMARY.md` must reference screenshots from `{task-id}/screenshots/` (when present) and compare planned vs actual orchestration against `ORCHESTRATION.md`.

## Steps

- [ ] **Step 1: Frontmatter version bump**

Replace `version: 1.0.0` with `version: 1.1.0`.

- [ ] **Step 2: Success criteria — extend sections list**

Replace:

```
  - `SUMMARY.md` exists at the task root with sections: Результат, Змінені файли, Агенти, Сесії, Відхилення від плану, Follow-ups
```

with:

```
  - `SUMMARY.md` exists at the task root with sections: Результат, Змінені файли, Агенти, Сесії, Відхилення від плану, Скріншоти, Follow-ups
  - `Відхилення від плану` compares actual agents/loops against `{task-id}/ORCHESTRATION.md` (planned subagents table + Loop sections), not only against `plan/`
  - `Скріншоти` lists every file in `{task-id}/screenshots/` with a one-line caption, or states "None captured" when the dir is absent or empty
```

- [ ] **Step 3: SUMMARY.md structure template — add section**

In the SUMMARY.md structure code block, replace:

```
  ## Відхилення від плану
  (deviations from plan/ with rationale; "None" if plan followed)
```

with:

```
  ## Відхилення від плану
  (deviations from plan/ AND from ORCHESTRATION.md — planned vs actual subagents and re-dispatch loops — with rationale; "None" if followed)

  ## Скріншоти
  (each file in screenshots/ with a one-line caption; "None captured" if absent)
```

- [ ] **Step 4: Verify + commit**

```bash
cd /Volumes/Work/swarmery
grep -n "Скріншоти\|ORCHESTRATION.md" plugins/core/agents/summary-generator.md
git add plugins/core/agents/summary-generator.md
git commit -m "feat(core): summary-generator cites screenshots and orchestration-plan deviations"
```

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/tech-lead-triage-orchestration.
Read first: plugins/core/agents/summary-generator.md (whole file).
Task: apply the 3 edits in step-03-summary-generator-references.md (plan dir: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/20/tech-lead-v12-triage/plan/): version 1.0.0→1.1.0, extend success criteria with Скріншоти section + ORCHESTRATION.md comparison, add the Скріншоти section to the SUMMARY.md template block.
Constraints: keep existing section names and Ukrainian headings exactly; vendor-neutral prose.
Report back: grep output + diff stat.
```

## Acceptance criteria

- [ ] `grep -c "ORCHESTRATION.md" plugins/core/agents/summary-generator.md` ≥ 2
- [ ] `grep -c "Скріншоти" plugins/core/agents/summary-generator.md` ≥ 2 (criteria + template)
- [ ] `grep -n "version: 1.1.0" plugins/core/agents/summary-generator.md` in frontmatter
- [ ] Commit exists
