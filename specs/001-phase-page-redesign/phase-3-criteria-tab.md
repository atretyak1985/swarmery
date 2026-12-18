# Phase 3 — Criteria tab
Status: Pending
**Covers:** SC-4
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 2 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** medium
**Quality:** standard — presentation over existing data

## In plain words

Зараз критерії приймання — це довгий однаковий список, де команди перевірки змішані з текстом. Після цієї фази критерії будуть згруповані на автоматичні, ручні та ті, що закриваються під час злиття. Над ними буде смуга прогресу з кольором для кожного критерію і фільтр за групами. Команда перевірки стоїть окремим рядком як код, а під кожним критерієм видно короткий доказ: хто й коли його перевірив, або що перевірки ще не було.

## Goal

Rebuild `PhaseCriteriaTab.tsx` (created in phase 2) per the mockup artboard "Критерії".

## Out of scope

- No change to how ticking writes the doc (`ChecksList` toggle, `CriterionLint`, `LandCriterionAction` keep their behaviour).
- No API or Go change.

## Files to Create / Files to Modify

- Create `tools/swarmery/web/src/pages/plans/criteriaModel.ts` + `criteriaModel.test.ts` — `splitCriterion(text)` → `{ prose, command | null, tags: string[] }` (first backtick span that looks like a command — starts with `go `, `npm `, `npx `, `bash `, `make `, `grep `, `rg `, `git `, `cd ` — becomes `command`; `SC-n` spans become `tags`); `criterionEvidence(c, phase, state)` → one line.
- Modify `tools/swarmery/web/src/pages/plans/PhaseCriteriaTab.tsx` + create `PhaseCriteriaTab.test.tsx`.
- Modify `tools/swarmery/web/src/locales/{en,uk}/plans.po`.

## Implementation Details

Segmented bar: one segment per criterion in doc order — green ticked, blue "test written, still red" (TDD phase whose first commit landed and the criterion is unticked), grey open. Filter chips `усі N / автоматичні / ручні / злиття` (state in the URL query `crit=`). Evidence line: ticked → "позначено у запуску #n" when the run that ticked it is known, else "позначено"; `[MANUAL]` open → "позначаєте ви"; `[LAND]` open → "закриється під час злиття"; auto open with a verify verdict → `checks.verifyDetail` first line; else "верифікатор ще не запускався". Keep `CriterionLint`, `CriterionRestoredMark`, `LandCriterionAction` under each row.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, branch swarm/phase-<id>.
Read first: this plan's README.md and spec.md (SC-4), then pages/plans/{PhaseCriteriaTab,CriterionLint,LandCriterionAction,criterionParts}.tsx/ts.
Tasks:
  1. Tests first, committed alone and failing: criteriaModel.test.ts (command/prose/tags split on the 9 criteria of any real phase doc you find under specs/, evidence per class), PhaseCriteriaTab.test.tsx (groups, filter, segment colours).
  2. Implement criteriaModel.ts and the new tab body.
Verify:
  cd tools/swarmery/web && npm test
  cd tools/swarmery/web && npm run build
  cd tools/swarmery/web && npm run i18n:check
  cd tools/swarmery/web && npx biome lint src
TICK CONTRACT: at start flip Status to In progress. The first commit holds only the new/changed test files and they fail (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Never tick [LAND] or [MANUAL]. When the last executable box is ticked, fill ## Completion Report: what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper, Decisions not in the doc (- <what> — <file>:<line>).
Report back: the verify output and the Completion Report.
```

## Dependencies

Phase 2.

## Acceptance Criteria

- [ ] First commit holds only test files, and `npm test -- src/pages/plans/criteriaModel.test.ts` fails on it
- [ ] `npm test -- src/pages/plans/criteriaModel.test.ts` passes: `splitCriterion` returns the command `go test -count=1 ./internal/api/...` and tag `SC-15` for a criterion containing both
- [ ] `npm test -- src/pages/plans/PhaseCriteriaTab.test.tsx` passes: three group headings, the `ручні` filter hides auto rows, one segment per criterion
- [ ] Toggling a criterion still writes the doc: existing `PhaseDetailPanel.test.tsx` tick cases pass unchanged
- [ ] `npm test`, `npm run build`, `npm run i18n:check` and `npx biome lint src` exit 0 in `tools/swarmery/web`
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: `PhaseCriteriaTab.tsx` only (its own file since phase 2).
- Heuristic command detection misses an unusual command: it then stays inline code in the prose, nothing is lost.

## Notes

Mockup: artboard "Критерії".

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Completion Report
