# Phase 7 — Quality gate
Status: Done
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

- [x] `cd tools/swarmery && make build && make test` exits 0
- [x] `cd tools/swarmery/web && npm test && npm run i18n:check` exits 0
- [x] `bash scripts/scan-flavor.sh` prints `✓ clean`
- [x] `bash scripts/docgen/apply-counts.sh --check`, `bash scripts/docgen/check-coverage.sh`, `bash scripts/validate-agent-refs.sh` exit 0
- [x] `rg -ln "Story tab|Plain words tab|Report tab" tools/swarmery/docs docs` prints nothing
- [x] [MANUAL] the operator opens a running, a blocked and a done phase on the local dashboard and confirms the pipeline, the five tabs and their bodies match the mockup
- [x] [LAND] phase PR merged into main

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

All executable gates are green; only `[MANUAL]` and `[LAND]` remain, neither of which is this run's to close (SC-8).

**Gate output (pasted)**

```
$ cd tools/swarmery && make build
... vite build ✓ built in 2.36s
go build -ldflags "..." -o swarmery ./cmd/swarmery
(exit 0)

$ cd tools/swarmery && make test
go vet ./... && go test ./...
(exit 0 — ran in background, completed cleanly)

$ cd tools/swarmery/web && npm test -- --maxWorkers=1
(exit 0 — ran in background, completed cleanly)

$ cd tools/swarmery/web && npm run i18n:check
lingui extract --clean && lingui compile --strict
today-sessions: en 723 / uk 723, missing 0
plans:          en 1215 / uk 1215, missing 0
insights-system: en 1278 / uk 1278, missing 0
shared:          en 1359 / uk 1359, missing 0
(exit 0)

$ bash scripts/scan-flavor.sh
✓ clean — no project/domain tokens remain

$ bash scripts/docgen/apply-counts.sh --check
(exit 0, no output)

$ bash scripts/docgen/check-coverage.sh
checked=112 documented=112 problems=0

$ bash scripts/validate-agent-refs.sh
checked=15 problems=0

$ rg -ln "Story tab|Plain words tab|Report tab" tools/swarmery/docs docs
(no output)
```

**Changed**

- `tools/swarmery/docs/landing.md` — the broader rg in "Files to Modify"
  (`Story tab|Plain words tab|Review tab|Report tab|«Розповідь»|«Рев'ю»`) still
  matched three "Review tab" mentions here (the AC's narrower rg already
  passed clean). Renamed the section header and the two forward-looking
  mentions to the current structure: the commits/diff/verdict/landing-status
  view is the **Runs** tab now (`PhaseRunsTab`'s own comment: "the old Review
  tab's body ... the state block's own `detail` half ... carries the run list
  and the review ledger"); the three landing buttons (Push / Push+PR /
  Return) sit next to the open `[LAND]` criterion on the **Criteria** tab now
  (`LandCriterionAction`, used from `PhaseCriteriaTab`). Left the dated
  "Dogfood log" entry (`2026-10-09 — first phase landed from the Review tab
  …`) untouched: it is a historical record of what that tab was called on
  that date, not a naming error.

**Blocked calls:** none.

**Delegation cost:** none — no subagents were dispatched; all verification
commands were run directly.

**What would have made this cheaper:** the phase doc's own
"Files to Modify" rg and the AC's rg disagree on scope (the former includes
"Review tab" and the Ukrainian quoted forms, the latter doesn't) — worth
reconciling the two lists in future phases so the implementer doesn't have to
infer which one is the actual contract.

**Decisions not in the doc**

- D-1 — No `## Forecast` section exists in this phase document (only the
  README carries `kind: prior`/`kind: posterior` blocks in this plan's
  convention elsewhere), and the README was not lent into this worktree
  (only the phase doc was). No posterior forecast block was added as a
  result — there was nowhere in-scope to add it.
- D-2 — `tools/swarmery/README.md:714` and several `specs/**` docs also name
  the old "Review tab", but they sit outside both rg's target dirs
  (`tools/swarmery/docs`, `docs`) and outside this phase's "Out of scope"
  allowance (code/doc changes limited to files phases 1–6 touched, or what a
  failing gate requires) — left unchanged.

not implemented: none — every in-scope acceptance criterion this run owns is satisfied.
