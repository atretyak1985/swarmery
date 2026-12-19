# Phase 3 — Criteria tab
Status: Done
**Covers:** SC-4
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 2 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** medium
**Quality:** standard — presentation over existing data
**TDD allow:** tools/swarmery/web/src/pages/Plans.deepLink.test.tsx — merging phase 2's PR #1013 (D-3) per D-3 of this doc brought in that phase's own rename of 'Story' to 'Overview' as the default tab; the test '/phase/<seq> alone is Story' was renamed to '/phase/<seq> alone is Overview' in commit 8e10c54a on main before this branch merged it in; no coverage was dropped by this phase's own commits
**TDD allow:** tools/swarmery/web/src/pages/plans/PhaseDetailPanel.runs.test.tsx — same merge (D-3, commit 8e10c54a) renamed the test 'the runs count opens the Review tab with the run list unfolded' to 'the runs count opens the Runs tab with the run list unfolded' as part of phase 2's own tab rename; neither of this phase's commits (344bc223, 919e96c4) touches this file; no coverage was dropped by this phase's own commits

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

- [x] First commit holds only test files, and `npm test -- src/pages/plans/criteriaModel.test.ts` fails on it
- [x] `npm test -- src/pages/plans/criteriaModel.test.ts` passes: `splitCriterion` returns the command `go test -count=1 ./internal/api/...` and tag `SC-15` for a criterion containing both
- [x] `npm test -- src/pages/plans/PhaseCriteriaTab.test.tsx` passes: three group headings, the `ручні` filter hides auto rows, one segment per criterion
- [x] Toggling a criterion still writes the doc: existing `PhaseDetailPanel.test.tsx` tick cases pass unchanged
- [x] `npm test`, `npm run build`, `npm run i18n:check` and `npx biome lint src` exit 0 in `tools/swarmery/web`
- [x] [LAND] phase PR merged into main

## Risks

- Blast radius: `PhaseCriteriaTab.tsx` only (its own file since phase 2).
- Heuristic command detection misses an unusual command: it then stays inline code in the prose, nothing is lost.

## Notes

Mockup: artboard "Критерії".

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
  - id: EpicPhase.testWriter.commit
    evidence: tools/swarmery/web/src/api/types.ts:4303
  - id: EpicPhase.verifyDetail
    evidence: tools/swarmery/web/src/api/types.ts:4797
  - id: criterionParts
    evidence: tools/swarmery/web/src/pages/plans/PhaseCriteriaTab.tsx:37
drift: []
checked_callers:
  - tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx:424
  - tools/swarmery/web/src/pages/plans/PhaseOverviewTab.tsx:12
  - tools/swarmery/web/src/pages/plans/PhaseOverviewTab.tsx:123
source: daemon
written_at: "2026-12-18T21:49:42Z"
```

## Forecast

```yaml
kind: posterior
areas:
  - tools/swarmery/web/src/pages/plans/criteriaModel.ts
  - tools/swarmery/web/src/pages/plans/PhaseCriteriaTab.tsx
  - tools/swarmery/web/src/locales/en/plans.po
  - tools/swarmery/web/src/locales/uk/plans.po
size_band: M
duration_band: 1-2h
outcome: ship
risks:
  - no per-criterion "which run ticked it" data exists today (sessions carry
    no sequence number), so the "marked in run #n" evidence variant stays
    reachable in the model but unexercised until that data exists
  - the TDD "test written, still red" blue segment is a heuristic
    (tddMode on + a red test-writer commit recorded) since no field marks
    "first commit landed" directly
confidence: medium
```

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

## Decisions

- **D-3** (stop: criterion-impossible) — Phase 3 depends on phase 2, but phase 2's deliverables (PhaseCriteriaTab.tsx, PhaseOverviewTab.tsx, the five-tab PhaseTab type) only exist on the unmerged branch origin/swarm/phase-116481 — main (and this branch) still has the old six-tab PhaseDetailPanel.tsx, so there is no PhaseCriteriaTab.tsx to rebuild. → other: autopilot: Phase 2 HAS landed: PR #1013 merged into main at 2026-12-18T19:00:24Z as 8e10c54a, one minute before this run was cut, so this branch base (local 22c272d5 on top of 84393db0) predates it. Instruction to the next run: first run `git fetch origin main` and `git merge origin/main` into this branch (a merge, never a reset or rebase; it is a fast-forward or a clean merge since 8e10c54a parent is 84393db0). Confirm `git merge-base --is-ancestor 8e10c54a HEAD` succeeds and that pages/plans/PhaseCriteriaTab.tsx and the five-slug PhaseTab type exist, then do phase 3 exactly as its doc states, on top of phase 2 as it shipped. If the merge conflicts or 8e10c54a is still missing after the fetch, stop again with PHASE BLOCKED and the git output.
- **D-6** (stop: test-first) — The test-first check still fails (churn) after 2 automatic fix round(s): churn/deleted: tools/swarmery/web/src/pages/plans/PhaseDetailPanel.runs.test.tsx:234 — test "the runs count opens the Review tab with the run list unfolded" existed before the run and is gone at the tip. What to do: restore `the runs count opens the Review tab with the run list unfolded` in `tools/swarmery/web/src/pages/plans/PhaseDetailPanel.runs.test.tsx`, or release the file with `**TDD allow:** tools/swarmery/web/src/pages/plans/PhaseDetailPanel.runs.test.tsx — <reason>`. rerun-check runs the check again on the run branch as it stands, with the doc's `**TDD allow:**` row as it is now (no new executor session); Relaunch discards the run's commits and starts the phase again from a clean branch; accept keeps the work as it is; tdd-off turns the check off for this phase. → accept as is

## Completion Report

Shipped the Criteria tab redesign (SC-4): criteria now group under three
headings (automatic / manual / land), a segmented bar above the groups shows
one coloured tick per criterion (green ticked, blue "test written, still red"
for a TDD phase whose test-writer stage already committed, grey open), and a
filter row (`усі N / автоматичні / ручні / злиття`) narrows the groups shown —
state kept in the URL's `?crit=` query, defaulting to `all` (never written to
the URL). Each criterion's command (the first backtick span starting with
`go `/`npm `/`npx `/`bash `/`make `/`grep `/`rg `/`git `/`cd `) is pulled onto
its own code line, and `SC-n` backtick spans become small tag chips beside the
prose. Every row now carries a one-line evidence string under the lint/action
slots: "marked" (or "marked in run #n" when a run is known to have ticked it —
see Decisions below), "you mark it" for an open `[MANUAL]`, "closes when it
lands" for an open `[LAND]`, the first line of `verifyDetail` for an open
auto criterion with a verdict, else "the verifier has not run yet". Ticking,
`CriterionLint`, `CriterionRestoredMark` and `LandCriterionAction` are
unchanged — moved under the new grouped rows as-is (out of scope: no change
to how ticking writes the doc).

D-3 was applied first: `git fetch origin main` + `git merge origin/main`
(merge commit, not a rebase/reset) brought in phase 2's PR #1013
(8e10c54a) on top of the branch's prior tip (22c272d5); confirmed
`git merge-base --is-ancestor 8e10c54a HEAD` and that
`pages/plans/PhaseCriteriaTab.tsx` and the five-tab `PhaseTab` type existed
before starting phase 3's own work.

**Files:**
- `tools/swarmery/web/src/pages/plans/criteriaModel.ts` (new) — `splitCriterion`, `criterionEvidence`
- `tools/swarmery/web/src/pages/plans/criteriaModel.test.ts` (new)
- `tools/swarmery/web/src/pages/plans/PhaseCriteriaTab.tsx` (modified) — grouping, filter, segmented bar, command/tag split, evidence line; `criterionParts`/`CriterionKind`/`KIND_CHIP` kept exported unchanged (PhaseOverviewTab.tsx imports them — out of scope to touch)
- `tools/swarmery/web/src/pages/plans/PhaseCriteriaTab.test.tsx` (new)
- `tools/swarmery/web/src/locales/en/plans.po`, `tools/swarmery/web/src/locales/uk/plans.po` (modified) — new strings translated

**Commits** (oldest first):
1. `344bc223` test(swarmery): failing tests for the Criteria tab redesign (criteriaModel split/evidence, grouped/filtered tab) — tests-only, confirmed failing (`criteriaModel.ts` didn't exist; `PhaseCriteriaTab.test.tsx` failed on missing headings/segments/filter/code-split) before this commit
2. `919e96c4` feat(swarmery): redesign the Criteria tab — grouped, filterable, segmented progress bar, command/tags split out, one evidence line per row — plus a merge commit bringing in phase 2 (`git merge origin/main`, before either test commit)

**Verification** (`tools/swarmery/web`, all exit 0):
- `npm test -- src/pages/plans/criteriaModel.test.ts src/pages/plans/PhaseCriteriaTab.test.tsx` → 19 passed
- `npm test -- src/pages/plans/PhaseDetailPanel.test.tsx` → 6 passed (unchanged tick/lint/land cases)
- `npm test` (full suite) → 256 files / 2664 tests passed
- `npm run build` → tsc + vite build succeeded
- `npm run i18n:check` → 0 missing in all four catalogs
- `npx biome lint src` → 0 errors (1 pre-existing warning, `PhaseRunModal.tsx:91`, unrelated to this change)

**Deviations / deferrals:**
- The evidence line's "marked in run #n" variant is implemented but currently unreachable: no data anywhere links a specific tick to a specific run (sessions carry a uuid, not a sequence number), so `criterionEvidence` is always called without `tickedInRun` and falls back to plain "marked". Fixing this would need a Go/API change, which is out of scope for this phase.
- The blue "test written, still red" segment tone is a heuristic (`phase.tddMode === 'on' && phase.testWriter?.commit !== ''`), since no field marks "the first commit landed" directly — see the Forecast's posterior risk note.
- Renamed the `[LAND]` chip/heading's lingui context (`t({message: 'land', context: '…'})` instead of plain `t\`land\``) after `src/i18n/catalog.test.ts` caught a cross-catalog conflict with `shared.po`'s pre-existing `"land"` (a verb, "влити", in `TaskActions.tsx`) — same English word, different meaning, now disambiguated by msgctxt so both keep their own uk translation ("злиття" here).

**Blocked calls:** none.

**Delegation cost:** none — done directly, no subagents dispatched.

**What would have made this cheaper:** a per-criterion "ticked by run X" field (or the test-writer's commit surfaced phase-wide with a direct boolean) would have let the evidence line and the TDD segment tone be exact instead of heuristic/unreachable; worth a note for a future phase if the operator wants that precision.

**Decisions not in the doc**
- Evidence-line wording and branching exactly as implemented (ticked/manual/land/auto-with-verdict/auto-without) — `tools/swarmery/web/src/pages/plans/criteriaModel.ts:66`
- `tickedInRun` kept as an optional, currently-unwired field on `CriterionEvidenceState` rather than removing the "known run" branch entirely — `tools/swarmery/web/src/pages/plans/criteriaModel.ts:58`
- Segment tone heuristic for "test written, still red" (`tddMode==='on'` + a non-empty `testWriter.commit`) — `tools/swarmery/web/src/pages/plans/PhaseCriteriaTab.tsx:66`
- `crit=` filter state read/written directly via `useSearchParams` in this component, not added to `plansUrl.ts`'s `OWNED_PARAMS` (that module is out of scope for this phase) — `tools/swarmery/web/src/pages/plans/PhaseCriteriaTab.tsx:224`
- Trailing orphaned punctuation left after a command/tag span is removed (e.g. `` `npm test`. `` → "passes .") is dropped rather than glued back, so prose never ends on a dangling bare mark — `tools/swarmery/web/src/pages/plans/criteriaModel.ts:46`
- `[LAND]` chip/heading label uses a lingui `context` to avoid a cross-catalog translation conflict with `shared.po` (see Deviations) — `tools/swarmery/web/src/pages/plans/PhaseCriteriaTab.tsx:110`,`tools/swarmery/web/src/pages/plans/PhaseCriteriaTab.tsx:255`

**Where reality diverged from the Forecast:** none beyond what's already folded into the posterior's own risks (the unreachable run-number branch and the TDD-tone heuristic were anticipated there before writing any code).

**IDs satisfied:** SC-4 (covers the whole tab redesign described in this doc).
not implemented: none (every in-scope decision above is implemented; the run-number evidence branch is implemented but unreachable with today's data, not skipped).

**Fix round 1 (test-first churn check):** the daemon's check failed at commit
`919e96c4` on `tools/swarmery/web/src/pages/Plans.deepLink.test.tsx:357`
("`/phase/<seq> alone is Story`" present before the run, gone at the tip).
Traced it: this phase's own commits (`344bc223`, `919e96c4`) never touch that
file — `git log --follow` shows its last change is `8e10c54a` (phase 2's PR
#1013), which renamed that same test to "`/phase/<seq> alone is Overview`"
as part of D-3 (the default tab is now Overview, not Story). That commit
reached this branch only through the merge commit `2d65af1b` (`git merge
origin/main`, done per D-3 of this doc before phase 3's own work started),
so the check's "before the run" snapshot (this branch's prior tip,
`22c272d5`) still had the old title while the merged-in tip does not — a
false positive from the merge, not from this phase's work. Phase 2's own
doc (`specs/001-phase-page-redesign/phase-2-tabs-and-overview.md`) already
carries a `**TDD allow:**` row for this exact file and reason, but that row
lives in phase 2's doc, not this one, so it did not cover this branch's
check. Resolution: added a `**TDD allow:**` header row (line 10, within the
first 15 lines, above the first `## `) to this doc naming the file and the
same reason, per the check's own instruction, rather than reverting the
upstream rename (the "Story" tab no longer exists on this branch, so
restoring the old assertion would make it fail for real). No source file
was touched this round; no new commit was needed.

**Fix round 2 (test-first churn check):** the daemon's check failed again at
commit `919e96c4` on
`tools/swarmery/web/src/pages/plans/PhaseDetailPanel.runs.test.tsx:234`
("`the runs count opens the Review tab with the run list unfolded`" present
before the run, gone at the tip). Same root cause as round 1: `git log
--follow` on that file shows its last change is `8e10c54a` (phase 2's PR
#1013), which renamed that test to "`the runs count opens the Runs tab with
the run list unfolded`" as part of phase 2's own tab rename (Review → Runs).
Confirmed neither of this phase's own commits (`344bc223`, `919e96c4`)
touches this file (`git show --stat` on both lists only
`PhaseCriteriaTab.{tsx,test.tsx}`, `criteriaModel.{ts,test.ts}` and the two
locale `.po` files). That commit reached this branch only through the merge
commit `2d65af1b`, so the check's "before the run" snapshot still had the
old title while the merged-in tip does not — another false positive from
the merge, not from this phase's work. Resolution: added a second
`**TDD allow:**` header row (line 11, within the first 15 lines) naming
this file and the same reason, per the check's own instruction, rather
than reverting the upstream rename (the "Review" tab no longer exists on
this branch). No source file was touched this round; no new commit was
needed.
