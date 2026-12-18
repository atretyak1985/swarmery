# Phase 1 — Phase pipeline strip
Status: Pending
**Covers:** SC-1
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** — · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** high
**Quality:** standard — UI logic over existing state, covered by component tests

## In plain words

Зараз, щоб зрозуміти, де фаза, треба прочитати блок «Чому застрягло» і окремо список перевірок на вкладці «Рев'ю». Після цієї фази під заголовком з'явиться смуга з шести кроків: залежності, тести спершу, реалізація, перевірка, рев'ю, злиття. На кожному видно, чи він пройдений, іде, заблокований чи ще попереду, а великий блок з кнопками лишиться тільки тоді, коли фаза справді чекає на вашу дію.

## Goal

Add a pipeline strip under the phase header, derived on the client from `EpicPhase` + `PhaseState` (D-1), and show the boxed state block only when `state.next` offers the operator an action (D-2).

## Out of scope

- No change to tab slugs or tab bodies (phase 2 onward).
- No API or Go change.
- No change to what `PhaseNextAction` offers or posts.

## Files to Create / Files to Modify

- Create `tools/swarmery/web/src/pages/plans/phasePipelineModel.ts` — `phasePipeline(phase: EpicPhase, state: PhaseState): PipelineStep[]`, six steps `deps | tests-first | implement | verify | review | land`, status `done | active | blocked | waiting | skipped | off`, plus a one-line `meta` (e.g. commit, duration, PR).
- Create `tools/swarmery/web/src/pages/plans/phasePipelineModel.test.ts` — table test over blocker codes.
- Create `tools/swarmery/web/src/pages/plans/PhasePipeline.tsx` + `PhasePipeline.test.tsx` — the strip (grid of six; a 6 px bar, mark, name, meta per step; the active step's bar half-filled; a step with a target links to its tab).
- Modify `tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx` — render `<PhasePipeline>` between the header and the tabs.
- Modify `tools/swarmery/web/src/pages/plans/PhaseStateBlock.tsx` — off the Review tab, return the slim line (shipped in PR 1007 for `running`) also for `not-started` and `deps` when `state.next` is null.
- Modify `tools/swarmery/web/src/locales/{en,uk}/plans.po`.

## Implementation Details

Mapping (first match wins): `deps` done when every dependency is done, blocked when `blocker.code === 'deps'`; `tests-first` off when the doc's TDD row is off, done when `phase.tddVerdict` passed, blocked on a TDD failure blocker; `implement` active while `runState === 'running'`, done when the run ended done; `verify` from `checks.verifyVerdict` (`''` waiting, `pass` done, `fail` blocked, `inconclusive` blocked) and off when the doc's Verify row is off; `review` from `checks.reviewVerdict` + `reviewFindings`; `land` done when the phase is landed, active while a PR is open, blocked on `branch-conflict` / land failure. A skipped phase marks every not-done step `skipped`. Read the exact field names from `api/types.ts` (`EpicPhase`, `PhaseState`) and `phaseStateCopy.ts`; never add a field.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, branch swarm/phase-<id>.
Read first: CLAUDE.md, this plan's README.md (D-1, D-2) and spec.md (SC-1), then
tools/swarmery/web/src/pages/plans/{PhaseDetailPanel,PhaseStateBlock,PhaseNextAction,phaseStateCopy}.tsx/ts and api/types.ts (EpicPhase, PhaseState*).
Tasks:
  1. Write phasePipelineModel.test.ts and PhasePipeline.test.tsx first (one case per blocker code in phaseStateCopy, plus skipped and done); commit them alone, failing.
  2. Implement phasePipelineModel.ts and PhasePipeline.tsx; mount it in PhaseDetailPanel under the header.
  3. Extend the slim state line in PhaseStateBlock to not-started and deps when state.next is null.
  4. Translate every new string in locales/uk/plans.po.
Verify:
  cd tools/swarmery/web && npm test
  cd tools/swarmery/web && npm run build
  cd tools/swarmery/web && npm run i18n:check
  cd tools/swarmery/web && npx biome lint src
TICK CONTRACT: at start flip Status to In progress. The first commit holds only the new/changed test files and they fail (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Never tick [LAND] or [MANUAL]. When the last executable box is ticked, fill ## Completion Report: what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper, Decisions not in the doc (- <what> — <file>:<line>).
Report back: the verify output and the Completion Report.
```

## Dependencies

None.

## Acceptance Criteria

- [ ] First commit holds only `phasePipelineModel.test.ts` and `PhasePipeline.test.tsx`, and `npm test -- src/pages/plans/phasePipelineModel.test.ts` fails on it
- [ ] `npm test -- src/pages/plans/phasePipelineModel.test.ts` passes with at least one case per blocker code listed in `phaseStateCopy.ts`, plus `skipped` and `done`
- [ ] `npm test -- src/pages/plans/PhasePipeline.test.tsx` passes: six steps render with names, a running phase has exactly one `data-status="active"` step (`implement`)
- [ ] `npm test -- src/pages/plans/PhaseStateBlock.test.tsx` passes with new cases: `not-started` and `deps` with `next: null` render `data-testid="state-running"`-style slim line, not `state-why`
- [ ] `npm test`, `npm run build`, `npm run i18n:check` and `npx biome lint src` exit 0 in `tools/swarmery/web`
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: 1 caller — `PhaseDetailPanel.tsx` mounts the new component; `PhaseStateBlock.tsx` is rendered only there and in its tests (sources: rg).
- Mapping drift: a new blocker code added later falls to `waiting`; the model test enumerates `phaseStateCopy` codes so a new code fails it.

## Notes

The mockup's strip: artboard "Огляд" of "Макет сторінки фази".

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
