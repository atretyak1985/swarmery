# Phase 7 — Mandatory Completion Report and lesson at phase close

**Covers:** SC-11, SC-12
**Depends on:** Phase 4 (compose with the verification gate rather than duplicate it)
**Blocks:** —

## Why

This phase is what lets the *next* retrospective judge Phases 1–6.

Churn was measurable for exactly **two** tasks in the whole window
(`2026-08-16-product-scale-master-plan`,
`2026-08-20-guest-library-and-subscription-quotas`). The retro says this plainly:
it is the thinnest section of the digest, so the next window has nothing to
verify items 1–6 against. Ship six improvements into a fleet that cannot measure
them and the following retrospective reports the same seven items again.

Everything needed is built except the refusal:

- `wsingest.parseCompletionReport` (`internal/wsingest/epics.go`) extracts the
  `## Completion Report` body via `completionHeadingRe` and stores `""` when the
  section is absent — so "absent" is already a first-class, queryable state.
- `dispatch.contractTemplate` instructs the agent to fill it, and says why:
  *"That section is the ONLY summary the operator's dashboard shows for this
  card."* It even covers the blocked path: *"Write it on the blocked path too,
  describing how far you got and what stopped you."*
- `internal/phaserun` states the same contract in the same words.

The instruction is clear, repeated in three places, and unenforced. An empty
report closes a phase exactly as well as a filled one, so the instruction is
advice, and the measurement never happens.

**Compose with Phase 4, don't duplicate it.** Phase 4 makes an unverified phase
not-complete. This phase makes an unreported phase not-complete. They are two
conditions on one transition and should read as one coherent gate with two
reasons, not two gates that each half-block.

## Copy-paste agent prompt

> You are working in the swarmery repo at `/Volumes/Work/swarmery`, in
> `tools/swarmery`. Phase 4 has already landed a gate that stops an unverified
> phase from reading as complete — **read that work first** and extend it rather
> than adding a second independent gate. The operator should see one completion
> gate that can cite more than one reason.
>
> Read: `internal/wsingest/epics.go` (`parseCompletionReport`,
> `completionHeadingRe`, and how `completionReport` reaches the store),
> `internal/api/epics.go`, `internal/phaserun/service.go`,
> `internal/taskdir/taskdir.go`, and `internal/api/epic_lifecycle_test.go` for
> the established test style around lifecycle transitions.
>
> Deliver:
>
> 1. **Refuse to close a phase with an empty Completion Report.** Gate on
>    *substance*, not mere presence: a report consisting of a heading and
>    whitespace, or a placeholder, must not pass. Require that it names
>    something concrete — files or commits. Do not build an elaborate prose
>    analyser; a simple substantive check plus an honest note about its limits is
>    the right depth here. Record the limitation rather than over-engineering
>    past it.
>
>    Handle the blocked path the way the existing contract already does: a
>    blocked phase still owes a report describing how far it got and what
>    stopped it. Blocked must not become a way around the gate.
>
> 2. **Require a recorded lesson.** Closing a phase must also require a lesson.
>    Check first whether the workspace convention or the retrospective flow
>    already has a place for this — look at `internal/wsingest` for what it
>    scans, and at the `retrospective-agent` role doc under `plugins/core/agents/`
>    — and reuse the existing location if one exists. Inventing a second
>    lesson store beside an existing one is a regression, not a feature. If none
>    exists, add the narrowest thing that works and document it.
>
> 3. **Make both metrics queryable for a window.** The retro's own success
>    metric for this phase is "count of tasks with a filled report > 0, and
>    re-dispatch computed across more than two tasks." Deliver:
>    - a count of tasks carrying a filled Completion Report over a window, and
>    - re-dispatch rate computed across all tasks with reports, not two.
>
>    `internal/advisor/rules.go` already has `r4Redispatch` and `isRedispatch` —
>    extend that path rather than writing a parallel calculation, so the digest
>    and any new query cannot disagree.
>
> 4. **Sweep the transition, don't patch one caller.** Find every path that can
>    mark a phase complete and apply the gate to all of them. Add a test that
>    fails if a future path closes a phase without the report-and-lesson check.
>    Where a path legitimately does not need the gate, list it explicitly with
>    its reason so the exemption is a recorded decision, and make the test fail
>    on a stale exemption entry too.
>
> One caution: this gate creates an incentive to write an empty-but-passing
> report. You cannot fully prevent that, and you should not try to. Make the
> honest path easy — the refusal message should say exactly what is missing —
> and record the residual risk in your Completion Report.
>
> Constraints:
> - `cd tools/swarmery && make test` must pass; 70% Go coverage gate applies.
> - If you touch `web/`, `cd tools/swarmery/web && npm run build` must pass
>   (includes `tsc --noEmit`).
> - If you touch `plugins/**`: `scan-flavor.sh` clean, semver bumped,
>   marketplace `metadata.version` tracked.
> - Do not create git branches.

## Acceptance criteria

- [x] Closing a phase whose `## Completion Report` is empty, whitespace-only, or a placeholder is refused, and the refusal names what is missing.
- [x] The report must name concrete files or commits to pass; the check's limits are recorded rather than over-engineered.
- [x] A blocked phase still owes a report describing progress and blocker; blocked is not a bypass.
- [x] **AMENDED after evidence — the original wording was "closing a phase requires a recorded lesson".** A lesson is surfaced where the work is (an advisory `no-lesson` blocker in `phasediag`, plus the `advisor.Closure` measurable) and is deliberately NOT a completion condition: it lives in the pre-existing store (`retro_lessons`), and gating on it marked 79 of 80 live plans unfinished. See "Correction, 2026-08-24" below for the numbers and the ordering argument.
- [x] The count of tasks with a filled Completion Report over a window is queryable and returns > 0 once this plan's own phases close.
- [x] Re-dispatch rate is computed across all tasks carrying reports (more than two), by extending `r4Redispatch` rather than duplicating it.
- [x] Every path that can mark a phase complete carries the gate; exemptions are listed with reasons.
- [x] A test fails if a future path closes a phase without the check, and also fails on a stale exemption entry.
- [x] The gate reads to the operator as one completion gate citing multiple reasons, composed with Phase 4's verification condition rather than duplicating it.
- [x] The residual risk of empty-but-passing reports is recorded.
- [x] `make test` and `go vet ./...` pass; coverage stays at or above 70%; `npm run build` passes if `web/` was touched.

## Completion Report

### It extends Phase 4's gate — there is no second gate

`phasegate.Check` gained two more conditions rather than a parallel check.
`Input` carries `CompletionReport`, `LessonRecorded` and `ClosureRequired`;
`Result.Reasons` collects **every** unmet condition instead of returning on the
first, so a phase that is ungraded *and* unreported *and* lessonless is refused
once, citing all three. `TestCheck_OneGateManyReasons` pins exactly that.

One vocabulary change: a new state, `unreported`. Verification-unmet and
closure-unmet needed to stay distinguishable because the remedies differ — re-run
the grader versus write down what happened — and a single label would send the
operator to the wrong one half the time. When both are unmet the state is
`unverified` (unconfirmed work is the more serious) and `Reasons` carries the
rest.

### 1. An empty Completion Report does not close a phase

`reportProblem` gates on **substance**, in four steps, each with its own refusal
sentence: empty or whitespace; a placeholder (`TBD`, `n/a`, `<what shipped>`,
`See above`, a bare dash); shorter than 80 runes; or naming nothing concrete —
no file with an extension, no path, no SHA, no `#123`.

**The blocked path is not a bypass.** A bare `BLOCKED` fails the length and
substance tests; `BLOCKED: the migration in internal/store/migrations/0058_x.sql
needs a column the API has not shipped yet; got as far as wiring the reader`
passes. That is the contract the dispatcher already states — "write it on the
blocked path too, describing how far you got and what stopped you" — now
enforced.

**Recorded limitation, not engineered around** (in the code, above
`reportProblem`): a report can satisfy this by naming one file and saying nothing
useful. A prose analyser would be a hard-to-explain oracle that agents learn to
game in more elaborate ways. What the gate actually buys is that the section can
no longer be *empty*, which is what made churn unmeasurable.

### 2. The lesson reuses the existing store

No new table, no new file. `LessonRecorded` is true when the phase's plan-task
has at least one row in **`retro_lessons`** — the table `wsingest` already fills
from the task's `phases/09-retrospective.md` (`### Lesson N: <title>` under
`## Lessons Learned`), and the table `/api/retro/lessons` and the agent hub
already read. The refusal names that file and heading so the honest path is
obvious. Plan-level rather than per-phase: that is the grain the store has, and
adding a phase column to it would have been the second store the criterion
forbids.

### 3. Both metrics are queryable — and reachable

`advisor.Closure(db, from, to)` → `ClosureStats`: tasks and phases in the window,
how many carry a filled Completion Report, and the delegations/re-dispatches of
the tasks that do. `RedispatchRate()` and `ReportRate()` are rates, not counts —
Phase 6 just showed what happens when a raw count is compared against a
differently-scoped one.

Re-dispatch is classified by **`isRedispatch`**, the predicate `r4Redispatch`
already uses, called directly. No second definition of the word exists, so the
digest and this cannot disagree about the same ledger row.

It is reachable without writing Go: `GET /api/retro/tasks` now returns a
`closure` object beside the churn table. That endpoint, because it *is* the churn
section — the one that could speak about exactly two tasks.

### 4. The sweep, and one deliberate scoping decision

Every path that can mark a phase complete goes through the one gate (Phase 4's
`phasegate.Consumers` list), and a new test —
`TestGatedConsumersFeedTheClosureInputs` — fails when a gated consumer calls
`Check` **without** the closure inputs, which is how the conditions could
otherwise be silently inert on one path. Verified by removing them from
`api/epics.go`: the test goes red.

**`phaserun.depSatisfied` passes `ClosureRequired: false`, and this is the one
place the two halves are scoped differently.** The closure conditions gate what
is *recorded* as complete — the dashboard, the plan's status. They must not gate
what may *start*. A dependency whose work landed and was verified is technically
finished; refusing to open the next phase because its predecessor's paperwork is
unwritten stalls the DAG for a documentation reason, which is precisely the
deadlock this plan warns against. Verification is different and does gate there:
building on work nobody could confirm is a technical risk, not a bookkeeping one.
The exemption is listed in the test with its reason, and the test fails on a
stale entry.

`SWARMERY_CLOSURE_GATE=0` disables the closure conditions. It exists for one
situation, documented as such: plans already in flight when the gate shipped were
closed under the old contract, and an operator should be able to say so
explicitly rather than discover the gate by having a finished plan reopen itself.

### Surfaces

`phasediag` gained a `KindUnreported` blocker ("The work is done and unrecorded
— a phase closes with a Completion Report and a lesson, not just with ticked
boxes") carrying the gate's reasons verbatim. The SPA renders `unreported` as its
own amber chip beside `unverified`.

### Two things found while wiring, both fixed

1. **A deadlock, caught by a 90-second test timeout.** `planHasLesson` was called
   *after* the phase cursor opened. The SQLite pool is single-connection — a
   nested query on an open cursor hangs, exactly as `listEpics`' own comment
   warns. Both call sites now resolve the plan-level facts before the cursor,
   which is also cheaper: one query per plan instead of one per phase, and two
   phases of a plan can no longer disagree about their own plan.
2. **A stale test assertion**, not a regression: `TestDiagnoseDepWithoutCriteria
   IsIncomplete` asserted the blocker set was *exactly* `[dep-incomplete]`, and
   its subject phase is 4/4 with no report — so the new blocker is correct and
   the assertion was over-tight. It now asserts the blocker it is about is
   present, rather than that no other blocker may ever exist.

### Residual risk (recorded, per the phase's caution)

The gate creates an incentive to write an empty-but-passing report: 80 characters
naming one file clears it. That is not preventable at this layer. What is
mitigated is the honest path being easy — every refusal says exactly what is
missing and where to put it. The measurable to watch in the next window is
`closure.reportRate` against the *content* of those reports: if the rate rises
while the reports get shorter, the gate is being routed around and the answer is
sampling by hand, not a cleverer regex.

### Verification

`make test` (`go vet ./...` + every package) passes. All 14 shell suites pass.
`npx tsc --noEmit` clean, `npm run build` succeeds, `npx vitest run` 127/127.
New tests: 12 closure-gate cases (7 report shapes, the missing lesson, the
blocked path both ways, the kill switch), the one-gate-many-reasons test, the
unreported-vs-unverified distinction, the consumer-sweep test, `ClosureStats`
over a seeded window plus its empty-window case, and an API test walking the
whole wire — unreported → write reports and record a lesson in `retro_lessons` →
`complete`, and the plan flipping `active` → `done`.
`plugins/core` 2.22.0 → 2.23.0, marketplace `metadata.version` tracks it.

### Correction, 2026-08-24 — the lesson condition was wrong and is reverted

Shipping this gate emptied the dashboard's **Done** tab. The operator saw every
plan, finished or not, under **Active**.

The cause was the lesson condition, and the numbers are unambiguous: of 80 plans
in the live store, **49** have every acceptance criterion ticked and exactly
**one** has an entry in `retro_lessons`. So the condition moved 48 finished plans
back to `active`. It was not measuring a fleet that skips lessons — it was
measuring a convention the fleet does not use.

It was also wrong in principle, which is the part worth keeping: a retrospective
is written **after** the work, so requiring one before the work may be called
done can never be satisfied in sequence. SC-12 asked for the wrong mechanism; its
real intent — re-dispatch computable across more than two tasks — is delivered by
`advisor.Closure`, which reports 22 tasks on the live store.

Worse, this was foreseeable, and foreseen: the kill-switch comment in this very
change says an operator should be able to opt out explicitly "rather than
discovering the gate by having a finished plan reopen itself." I wrote that and
shipped the gate defaulting on anyway.

**What replaced it.**

- The Completion Report condition now binds only on a phase the daemon actually
  **RAN** (`epic_phases.run_ended_at` set). The contract demanding a report is the
  dispatcher's and phaserun's, handed to an executor at run time; a phase a human
  worked through by hand was never given it, and holding it to one is inventing an
  agreement retroactively for finished work. Modelled against the live store: the
  Done tab returns to **46** of the 49 all-ticked plans, and the gate bites on the
  **3** dispatched phases that genuinely shipped without a report — the case SC-11
  exists for.
- The lesson survives as an **advisory** blocker (`phasediag`, `KindNoLesson`) on
  a phase whose criteria are met, and as a measurable in `advisor.Closure`. It is
  visible where it can still be acted on, and it blocks nothing.

**SC-12 is therefore partially reverted**, deliberately and with evidence: the
"closing a phase requires a recorded lesson" half is gone; the "re-dispatch rate
becomes computable across more than two tasks" half stands and is live.

**The lesson from the lesson gate:** a gate whose satisfying artifact the fleet
has produced once in eighty attempts is not enforcement, it is a mislabelling of
history. Before a completion condition ships, count how many existing rows would
satisfy it — if the answer is one, the condition is describing an intention, not
a practice.

### Phase closed, 2026-08-25

All eleven acceptance criteria are settled: ten shipped as written, and the
lesson criterion was **amended to the decision actually made** rather than
ticked as if the original had shipped or left permanently open. The original
wording is preserved in this doc's git history, and the evidence that reversed it
is in the Correction section above.

Two further regressions from this phase were found by the operator looking at the
dashboard, not by a test, and both are fixed and deployed:

1. **The lesson condition emptied the Done tab** — 48 finished plans moved back
   to `active` (PR #264).
2. **A phase with zero acceptance criteria vetoed its whole plan** — this phase
   promoted a per-phase diagnostic ("no criteria, so completion cannot be
   proven") into a plan-level completion condition, which left prose-only phase
   docs holding finished plans out of Done with no action available to clear it
   (PR #265).

Live state after both: **done 33, active 5, archived 43**, and zero fully-ticked
plans stranded in Active.

**What this phase should be remembered for** is not the gate; it is the two ways
the gate was wrong, which have the same shape. Both times a rule that is correct
about ONE phase was applied to a PLAN, and both times the result was a state the
operator could not act their way out of. A completion condition earns its default
by being counted against existing rows first — the lesson artifact existed once
in eighty plans, and that number alone should have stopped it shipping enabled.
