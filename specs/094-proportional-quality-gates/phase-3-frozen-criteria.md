# Phase 3 — Frozen criteria at copy-back
Status: Done — the red-commit fixture defect (D-9) was fixed on main by #890 (8293b89b); TestCopyBack* pass on origin/main
**Covers:** SC-4
**Repo:** `swarmery` · **Branch:** `feat/frozen-criteria` · **Depends on:** 1 · **Estimate:** S
**Verify:** normal
**Review:** on
**TDD:** off
**Effort:** high

## In plain words

Виконавець отримує копію документа фази і ставить у ній галочки. Нічого не заважає йому заодно переписати сам критерій, щоб той став правдою. Ця фаза робить так, що після прогону демон повертає критеріям їхній початковий текст і лишає виконавцю лише право ставити галочки. Подію записано, і рецензент її бачить. Так зроблено в харнесі Anthropic: агент може змінювати лише позначку «пройдено».

## Goal

At every copy-back of a lent phase doc, when the phase's effective quality level is ≥ standard:
- compare the lent copy's acceptance-criteria labels with the labels of the doc as it was lent;
- for each criterion whose label text changed, restore the lent label and keep the lent copy's tick state;
- leave criteria the executor added unticked and flag them; a deleted criterion is restored unticked;
- record the event (`criteria_tampered` with the before/after labels) on the run, and tell the reviewer about it in its brief.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/wsingest/criteria_freeze.go` and `criteria_freeze_test.go`: `FreezeCriteria(lent, returned string) (out string, events []CriterionEdit)`. It uses `ListCriteria` (`wsingest/classes.go:114`) and the tick parser. It operates only inside `## Acceptance Criteria` and touches no other section.
- Modify `tools/swarmery/internal/worktree/plandoc.go`: `ReturnPlanDoc` gains an optional transform hook (`ReturnOpts{Transform func(string) string}`), or add a sibling `ReturnPlanDocWith`. Keep `ReturnPlanDoc`'s signature for other callers.
- Modify `tools/swarmery/internal/phaserun/service.go` `returnDocNow` (~line 1348):
  - keep the lent snapshot captured at lend time (find where the doc is lent: `grep -n LendPlanDoc internal/phaserun/*.go`);
  - apply `FreezeCriteria` when `quality.AtLeast(level, quality.Standard)`;
  - persist events (a new column `phase_runs.criteria_edits_json` via migration `NNNN_criteria_edits.sql`, numbered at landing, or the existing run detail JSON if one fits; choose and document it).
- Modify `tools/swarmery/internal/phaserun/review.go`: the reviewer brief lists the tamper events when present ("the executor tried to reword these criteria; judge against the original").

## Implementation Details

- Criteria are matched by position and by normalized label: trim, collapse spaces, strip the class marker.
- A pure reorder is not an edit. Match by label first, then by position.
- The `[LAND]`/`[MANUAL]` markers are part of the label. The daemon itself ticks `[LAND]` in the workspace doc, never in the lent copy, so there is no conflict.
- **Extends:** none.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery (tools/swarmery). Isolated worktree, run branch.
Read first: tools/swarmery/internal/wsingest/{classes.go,epics.go (CountCheckboxes, criterionLabel),section.go};
tools/swarmery/internal/worktree/plandoc.go; tools/swarmery/internal/phaserun/service.go lines 1300-1420 (returnDocNow);
tools/swarmery/internal/phaserun/doclock.go; internal/quality/level.go.
Tasks:
1. TDD: first commit ONLY tests: wsingest/criteria_freeze_test.go (reworded label ⇒ restored, tick kept; added criterion ⇒
   kept unticked + event; deleted ⇒ restored unticked; reorder ⇒ no event; edits outside Acceptance Criteria untouched) and
   one phaserun test proving copy-back at quality standard restores the label and at off does not. Commit.
2. Implement FreezeCriteria, the plandoc transform hook, the returnDocNow wiring, persistence of events, reviewer brief line.
Verify:
  cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/wsingest/... ./internal/worktree/... -count=1
  cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/phaserun/... -count=1 -timeout 30m
TICK CONTRACT: Status: In progress at start; tick each criterion in THIS doc (lent copy) right after its check passes —
and do NOT reword any criterion (this phase is the one that enforces it); [LAND] not yours; fill ## Completion Report incl.
Blocked calls, Delegation cost, What would have made this cheaper.
Report back: commits, test tails, deviations.
```

## Dependencies

Phase 1.

## Acceptance Criteria

- [x] `go test ./internal/wsingest/... -count=1` passes with the five FreezeCriteria cases
- [x] tamper events are persisted on the run and appear in the reviewer brief (phaserun test asserting the brief text)
- [x] `go test ./internal/quality/ -run TestNoChange -count=1` passes with phase 1's goldens untouched
- [x] [LAND] phase PR merged into main

## Out of scope

- Sections other than `## Acceptance Criteria` are never rewritten (Completion Report, Status, live-check notes stay the executor's).
- The adopt path (no lent snapshot) and the workspace-doc revision race are not changed.
- The run is not failed on tampering (D-3).

## Risks

- Blast radius: `worktree.ReturnPlanDoc` callers: `phaserun/service.go`, `phaserun/adopt.go`, `api/phase_decision_answer.go` (sources: rg "copy-back")
- An operator revision during a run edits the workspace doc. Copy-back already overwrites it, so that is a pre-existing race. Do not widen it, and note it in the report.

## Notes

The adopt path (`adopt.go`) has no lent snapshot. Leave it untransformed and say so in a comment.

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

## Forecast

```yaml
kind: prior
written_at: 2026-12-09T14:00:00Z
areas: [internal/wsingest, internal/worktree, internal/phaserun]
files: [tools/swarmery/internal/wsingest/criteria_freeze.go, tools/swarmery/internal/worktree/plandoc.go, tools/swarmery/internal/phaserun/service.go]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["lend snapshot location", "copy-back race"]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-12-09T19:20:00Z
areas: [internal/wsingest, internal/worktree, internal/phaserun]
files: [tools/swarmery/internal/wsingest/criteria_freeze.go, tools/swarmery/internal/worktree/plandoc.go, tools/swarmery/internal/phaserun/service.go, tools/swarmery/internal/phaserun/review.go, tools/swarmery/internal/phaserun/criteria_freeze.go]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["the lend snapshot already exists (phaseInfo.LentDoc) but the quality level is not on phaseInfo yet", "an operator revision re-lends the doc mid-run (RelendPlanDoc), so freezing against the start snapshot alone would revert it", "events re-computed at every copy-back of the completion loop must not duplicate"]
confidence: 0.75
```

## Decisions

- **D-9** (stop: criterion-impossible) — TestCopyBackAtStandardRestoresARewordedCriterion and TestCopyBackAtOffReturnsTheLentCopyUntouched in the red commit's internal/phaserun/criteria_freeze_test.go compare the doc after the review stage adds its → split-off: phase-11 (2 пункти)

## Completion Report

**Outcome: blocked on one decision.** The freeze is implemented and works. Two tests in my own red commit have a fixture defect, and the TDD rule stops me from fixing them without a `**TDD allow:**` row. Criteria 1, 3 and 5 are ticked. Criteria 2 and 4 stay open until that decision.

### What shipped (branch `swarm/phase-92788`)
- `945692d1` test: the red commit (tests only; it fails to build at that commit). Files: `internal/wsingest/criteria_freeze_test.go`, `internal/worktree/plandoc_transform_test.go`, `internal/phaserun/criteria_freeze_test.go`.
- `e6780861` feat: the implementation.
  - `internal/wsingest/criteria_freeze.go`: `FreezeCriteria(lent, returned) (string, []CriterionEdit)` and `SameCriteria`. It works only inside `## Acceptance Criteria` (fence-aware, on `ListCriteria`). Criteria are matched by normalized label first (trim, collapse spaces, class marker stripped), then by position among the leftovers. A changed class marker counts as a rewording. Reworded ⇒ lent label restored, returned tick kept. Added ⇒ kept, forced unticked. Deleted ⇒ restored unticked next to its old neighbour. A dropped section is restored before `## Completion Report`. A pure reorder is not an edit, and with no edits the output is byte-identical.
  - `internal/worktree/plandoc.go`: `ReturnOpts{Transform}` plus `ReturnPlanDocWith` and `ReturnPlanDocLoggedWith`. `ReturnPlanDoc` and `ReturnPlanDocLogged` keep their signatures and delegate with zero opts, so `api/phase_decision_answer.go`, `dispatch` and `adopt.go` are unchanged.
  - `internal/phaserun/criteria_freeze.go` + `service.go`: `phaseInfo.QualityLevel` is set from the level Start resolves. `returnDocNow` applies the freeze when `quality.AtLeast(level, quality.Standard)` and the lent snapshot (`info.LentDoc`, which already existed) is present. The edits are merged across the completion loop's repeated copy-backs and recorded only when the set grows.
  - Persistence (decided here, as the doc asked): there is no `phase_runs` table. Events go into the existing `run_events` timeline (migration 0077, no CHECK on `kind`) as kind `criteria_tampered`, with detail `{"edits":[{kind,before,after}]}`. Every Start clears it, so no migration and no reset column were needed.
  - `internal/phaserun/review.go`: the reviewer brief adds a `CRITERIA TAMPERED: the executor tried to reword these criteria; judge against the original …` section, one line per edit. It sits next to the guard summary and covers both review rounds.
  - `internal/phaserun/adopt.go`: a comment explains why the adopt path stays untransformed (it has no lent snapshot).

### Verification
- `go test ./internal/wsingest/... ./internal/worktree/... -count=1` → `ok wsingest 29.0s`, `ok worktree 26.9s`
- `go test ./internal/quality/ -run TestNoChange -count=1` → `ok quality 2.1s`. `git diff 7dbaffdd HEAD -- internal/quality/` is empty, so the goldens are untouched.
- `go test ./internal/phaserun/... -count=1 -timeout 30m` (route env unset) → FAIL, and only these two: `TestCopyBackAtStandardRestoresARewordedCriterion` and `TestCopyBackAtOffReturnsTheLentCopyUntouched`. Every other phaserun test passes, including `TestTamperEventsArePersistedAndBriefed` and `TestFreezeBaselineFollowsAnOperatorRevision`.
- `go vet ./...` and `gofmt -l` are clean.

### Why the two tests fail (a test defect, not an implementation one)
Both tests compare the workspace doc after the whole run. With `**Review:** on`, the review stage then writes its `## Review` / `kind: review` block into that doc. The failure output shows the freeze worked: at standard, `- [x] the API answers 200 under load` was restored with its tick kept, and the only extra text is the `## Review` section. The fix is small: strip the `## Review` section before comparing in those two tests, or run them with review off and keep review on only for the brief test. But the file belongs to the red commit, and the doc has no `**TDD allow:**` row. Editing it would fail the frozen-test check, and leaving it fails the green check. So I stopped.

### IDs
- SC-4: implemented; full proof waits on the decision above.
- D-3: followed. Tampering never fails the run; the event and the brief are advisory.

### Deviations
- Fast-forwarded the worktree from `cdcf978f` to origin/main `7dbaffdd` before starting (L-93), because phase 1's `internal/quality` was not in the base yet. `git rev-list --first-parent --no-merges cdcf978f..HEAD` still starts at the red commit `945692d1`.
- `phase_runs.criteria_edits_json` was replaced by a `run_events` row (see Persistence above). No migration file.
- Added protection the doc did not ask for, so an operator revision is not reverted: if the workspace doc's criteria differ from both the start snapshot and the last copy-back's output, someone revised them mid-run (RelendPlanDoc), and the freeze uses the workspace doc as its baseline. This narrows the existing revision race; it does not widen it. The race itself (copy-back overwrites the workspace doc) is unchanged, as the doc required.
- No new `runcore` grader hint tag for the tamper section. The hint list is a fixed runcore vocabulary, and widening it is outside this phase.

### Found
- The web type `RunEvent.kind` (`web/src/api/types.ts:4155`) lists only `continuation|blocked|partial|done`. The UI filters by kind, so a `criteria_tampered` row is inert there today, but the type is now incomplete.

### Blocked calls / delegation cost / what would have made this cheaper
- Blocked calls: one Bash call that named `.swarmery/plan` was refused by phase-guard (I used Read instead). No delegation; everything ran in this session.
- What would have made this cheaper: the phase doc could have said that a `**Review:** on` run writes a `## Review` block into the workspace doc after copy-back, so "the returned doc" must be read at copy-back time, not after the run.

### Where reality diverged
The prior expected a migration and a lend-snapshot hunt. The snapshot already existed (`phaseInfo.LentDoc`, kept for the guard check), and `run_events` made the migration unnecessary. The divergence was my own test fixture. It ignored the review stage's write into the doc, and the TDD freeze turned that one-line fixture fix into an operator decision.
