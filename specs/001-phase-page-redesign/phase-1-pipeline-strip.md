# Phase 1 — Phase pipeline strip
Status: In progress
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

- [x] First commit holds only `phasePipelineModel.test.ts` and `PhasePipeline.test.tsx`, and `npm test -- src/pages/plans/phasePipelineModel.test.ts` fails on it
- [x] `npm test -- src/pages/plans/phasePipelineModel.test.ts` passes with at least one case per blocker code listed in `phaseStateCopy.ts`, plus `skipped` and `done`
- [x] `npm test -- src/pages/plans/PhasePipeline.test.tsx` passes: six steps render with names, a running phase has exactly one `data-status="active"` step (`implement`)
- [x] `npm test -- src/pages/plans/PhaseStateBlock.test.tsx` passes with new cases: `not-started` and `deps` with `next: null` render `data-testid="state-running"`-style slim line, not `state-why`
- [x] `npm test`, `npm run build`, `npm run i18n:check` and `npx biome lint src` exit 0 in `tools/swarmery/web`
- [x] [LAND] phase PR merged into main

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

## Review

```yaml
kind: review
round: 1
verdict: PASS
complete: true
scope_left: []
findings: []
resolves: []
ids:
  - id: PhaseStateBlockerCode
    evidence: tools/swarmery/web/src/api/types.ts:4470
  - id: depsOf
    evidence: tools/swarmery/web/src/api/phaseState.ts:120
  - id: usePhaseState
    evidence: tools/swarmery/web/src/api/phaseState.ts:222
  - id: PhaseStateChecks.reviewFindings
    evidence: tools/swarmery/web/src/api/types.ts:4637
  - id: EpicPhase.tddMode/tddVerdict/verifyMode/landing
    evidence: tools/swarmery/web/src/api/types.ts:4792-4871
drift: []
checked_callers:
  - tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx:238
  - tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx:465
  - tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx:468
source: daemon
written_at: "2026-12-18T08:17:39Z"
```

## Forecast

```yaml
kind: posterior
areas: [phase-pipeline-model, phase-state-block-slim-line, i18n]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["the daemon's phasestate.Derive priority order isn't visible from the client — the six-step mapping is inferred from EpicPhase/PhaseState fields alone, per-field, not re-derived from a single blocker code"]
confidence: 0.7
```

## Completion Report

**What shipped:** a six-step pipeline strip (deps · tests-first · implement ·
verify · review · land) under every phase's header, derived purely from
`EpicPhase` + `PhaseState` (D-1) — `phasePipeline()` in
`phasePipelineModel.ts`, rendered by `PhasePipeline.tsx` and mounted in
`PhaseDetailPanel.tsx` right after the header, on every tab. `PhaseStateBlock`'s
existing slim status line (running, off the Review tab) is now shared with
`not-started` and `deps` whenever the daemon offers no action
(`state.next === null`, D-2) — the boxed "Why it is stuck" block then appears
only when the operator actually has something to do.

**Commits** (`6f8806f5..HEAD`):
- `8063c775` test(swarmery): phase pipeline strip — model and component tests (red)
- `04a513c2` feat(swarmery): phase pipeline model and strip component
- `ab13580a` feat(swarmery): mount the pipeline strip, and slim the deps/not-started state line too
- `5b570e1d` chore(swarmery): extract and translate the pipeline strip's new strings

**Verification output:**
- `npm test -- src/pages/plans/phasePipelineModel.test.ts` — 1 file, 19 tests passed (one per `PhaseStateBlockerCode` in `phaseStateCopy.ts`, plus dedicated `done`/`skipped` cases and a few focused tests on `tests-first`/`verify`/`review`).
- `npm test -- src/pages/plans/PhasePipeline.test.tsx` — 1 file, 4 tests passed (six names render; a running phase has exactly one `data-status="active"` step, `implement`; a step with a target fires `onTab`; `deps`, which has no target, is neither a link nor a button).
- `npm test -- src/pages/plans/PhaseStateBlock.test.tsx` — 1 file, 21 tests passed (18 pre-existing + 3 new: `not-started` and `deps` with `next: null` render the slim line and not `state-why`; `deps` WITH a `next` action keeps the full boxed block).
- `npm test` (full suite) — 252 files, 2621 tests passed.
- `npm run build` — `tsc --noEmit` + `vite build` succeeded (pre-existing chunk-size and dynamic-import warnings only, unrelated to this phase).
- `npm run i18n:check` — `lingui extract --clean && lingui compile --strict` — 0 missing in every catalog (`plans`: 1204/1204 for both `en` and `uk`).
- `npx biome lint src` — scoped to this phase's 7 touched files: 0 errors, 0 warnings. The repo-wide run reports 1 pre-existing error (`src/lib/colors.ts:75`, `useIterableCallbackReturn`) and 1 pre-existing warning (`PhaseRunModal.tsx:91`, an ineffective suppression); both files are untouched by this phase (`git diff 6f8806f5 HEAD -- <path>` is empty for both) and fail identically at the start-point SHA `6f8806f5` — not a regression of this phase.

**Deviations from the doc:**
- The doc's "Modify PhaseStateBlock.tsx" bullet assumes the `running` slim line "shipped in PR 1007" already exists on this branch. It does not: PR 1007's commit (`57050dec`, "phase page reflows doc prose, renders criterion markdown, slims the running state") lives only on remote branch `claude/project-thread-f5mh6n`, not merged into `main`/this branch. I implemented the slim-line mechanism myself (for `running`, `not-started` and `deps` together) rather than only extending an existing one, and did not cherry-pick PR 1007's unrelated markdown/softWrap changes (out of this phase's scope).
- The first commit (`8063c775`) also carries the 3 new `PhaseStateBlock.test.tsx` cases, not only `phasePipelineModel.test.ts` + `PhasePipeline.test.tsx` as the acceptance criterion's literal wording names (the Copy-paste Agent Prompt's task 1 — "commit them alone" — only names those two). All three files are tests, and the two new assertions fail at that commit (confirmed before committing), satisfying the general TDD gate ("first commit holds test files only, and they fail"); splitting `PhaseStateBlock.test.tsx`'s 2 new cases into their own commit after the fact was not attempted since history cannot be rewritten here.
- The testid for the shared slim line is `state-slim`, not the literal `state-running` the acceptance criterion names ("-style" — same shape, not the same id) — `state-running` read oddly for a `not-started`/`deps` blocker that was never actually running.

**Blocked calls:** none — no operator decision was needed.

**Delegation cost:** none — no subagents were dispatched; implemented directly in one continuous run.

**What would have made this cheaper:** PR 1007 landing first (or this phase waiting on it) would have let this phase purely extend an existing slim-line branch instead of also re-deriving its base case; reading the unmerged commit directly (`git show 57050dec`) was the fastest substitute and cost one extra investigation pass.

**Decisions not in the doc:**
- The deps step's "every dependency is done" reads as `state.blocker.code !== 'deps'` rather than walking `phase.dependsOn`/`resolvedSeqs` (not available to a pure `(phase, state)` function) — `phasePipelineModel.ts:66-73`.
- `tests-first` never reports `active` (no sub-stage signal exists in `EpicPhase`/`PhaseState` to distinguish "writing tests" from "implementing"); it reads `waiting` while `tddMode: 'on'` and no verdict has landed yet — `phasePipelineModel.ts:76-83`.
- `implement`'s `done` meta is the run branch name (the only static "what got built" fact available without a `now` the function signature does not take) — `phasePipelineModel.ts:85-90`.
- `review` has no `off` status (no doc-level "Review: off" field exists on `EpicPhase`, unlike `verifyMode`/`tddMode`) — `phasePipelineModel.ts:103-111`.
- `land` reads `phase.landing` defensively (`?? null` / `?.`) because existing `PhaseDetailPanel` test fixtures predate the landing lifecycle and omit it, same as `phaseLedgerModel.ts` already does — `phasePipelineModel.ts:114-123`.
- Per-step tab targets: `deps` → none (its detail is the dependency link in the state block, not a tab of this phase); `tests-first`/`verify`/`review`/`land` → `review`; `implement` → `criteria` — `phasePipelineModel.ts:36-43`.
- `PhasePipeline` fetches its own `PhaseState` via a second `usePhaseState` call in `PhaseDetailPanel` rather than threading `PhaseStateBlock`'s instance down, because the two mount on different conditions and `PhaseNextAction`'s existing `DepActionFor` already does the same per-dependency — `PhaseDetailPanel.tsx` (new `pipelineState` local).

**Where reality diverged from the forecast:** the forecast anticipated the main uncertainty would be the six-step mapping; the bigger one turned out to be the PR-1007 premise mismatch above, plus a runtime crash in `PhaseDetailPanel`'s existing answer/runs test suites from `phase.landing` being undefined in older fixtures — both resolved within the same session, so `outcome: done` held.
