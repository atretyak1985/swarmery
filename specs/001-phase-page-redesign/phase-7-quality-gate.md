# Phase 7 — Quality gate
Status: Pending
**Covers:** SC-8
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 3, 4, 5, 6 · **Estimate:** S
**Verify:** normal
**Review:** off
**TDD:** off — gate commands and docs only
**Effort:** medium

## In plain words

Завершальна перевірка: зібрати демон із новою сторінкою фази, прогнати всі тести й перевірки репозиторію і переконатися, що кожен новий текст має український переклад. Наприкінці ви самі відкриваєте кілька справжніх фаз на дашборді й підтверджуєте, що сторінка відповідає макету.

## Goal

Close the plan (`kind: quality-gate`): every gate green on the combined branch, docs that name the old tabs updated.

## Out of scope

- No code change except what a failing gate requires, and then only in files phases 1–6 touched.

## Files to Create / Files to Modify

- Modify docs that name the old phase tabs: `rg -ln "Story tab|Plain words tab|Review tab|Report tab|«Розповідь»|«Рев'ю»" tools/swarmery/docs docs`.

## Implementation Details

Run the gates, fix only what they flag, update the docs found by the `rg` above to the five new tab names, then write `plan/SUMMARY.md`.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, branch swarm/phase-<id>.
Read first: CLAUDE.md (Commands, PR template Gates), this plan's README.md and spec.md.
Tasks: run every command below; fix only what fails, inside files phases 1-6 touched; update the docs named in this doc.
Verify:
  cd tools/swarmery && make build
  cd tools/swarmery && make test
  cd tools/swarmery/web && npm test && npm run i18n:check
  bash scripts/scan-flavor.sh
  bash scripts/docgen/apply-counts.sh --check
  bash scripts/docgen/check-coverage.sh
  bash scripts/validate-agent-refs.sh
TICK CONTRACT: at start flip Status to In progress. Tick each box in THIS doc the moment its check passes. Never tick [LAND] or [MANUAL]. When the last executable box is ticked, fill ## Completion Report with the pasted gate output, Blocked calls, Delegation cost, What would have made this cheaper, Decisions not in the doc; then write plan/SUMMARY.md (with Write, never Bash).
Report back: the gate output.
```

## Dependencies

Phases 3, 4, 5 and 6.

## Acceptance Criteria

- [ ] `cd tools/swarmery && make build && make test` exits 0
- [ ] `cd tools/swarmery/web && npm test && npm run i18n:check` exits 0
- [ ] `bash scripts/scan-flavor.sh` prints `✓ clean`
- [ ] `bash scripts/docgen/apply-counts.sh --check`, `bash scripts/docgen/check-coverage.sh`, `bash scripts/validate-agent-refs.sh` exit 0
- [ ] `rg -ln "Story tab|Plain words tab|Report tab" tools/swarmery/docs docs` prints nothing
- [ ] [MANUAL] the operator opens a running, a blocked and a done phase on the local dashboard and confirms the pipeline, the five tabs and their bodies match the mockup
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: not computed — gate commands and docs only.

## Notes

`plan/SUMMARY.md` is written when this phase lands.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
stop_if:
  - out-of-scope change
  - protected path
  - criterion impossible
```

## Completion Report
