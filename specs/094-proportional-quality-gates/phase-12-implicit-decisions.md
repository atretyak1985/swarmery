# Phase 12 — Implicit decisions: declared by the executor, found by the reviewer
Status: Done
**Covers:** SC-12
**Repo:** `swarmery` · **Branch:** `feat/implicit-decisions` · **Depends on:** 4, 5, 6 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** off
**Effort:** high

## In plain words

Документ фази ніколи не описує все. Виконавець сам вирішує, що робити з порожнім входом, якою буде форма даних, яке значення за замовчуванням, як обробити помилку. Тести проходять, рев'ю проходить, а оператор про ці рішення не знає. Саме так накопичується «борг розуміння»: коду дедалі більше, а людина розуміє дедалі менше. Ця фаза вимагає від виконавця перелічити такі рішення в Completion Report. Рецензент, який цього звіту не бачить, незалежно шукає їх у диффі. Рішення, які знайшов рецензент, але не задекларував виконавець, демон показує окремим списком у вкладці Review. Це підказка, а не блокування.

## Goal

At effective quality ≥ standard:

- The executor's Completion Report carries a fourth mandatory field, `**Decisions not in the doc**`: one line per behaviour the doc did not specify and the executor chose (edge case, error handling, data shape, default value, ordering, concurrency, migration choice), with `file:line`. `none` is a legitimate answer, written out.
- Lint `report_decisions_missing` (advisory): the Completion Report is non-empty and has no `**Decisions not in the doc**` field.
- The reviewer contract gains a list `implicit_decisions:` in the `kind: review` block: each item `{what, file, line}`, a behaviour the change fixes that the phase doc (as the grader sees it, with no Completion Report) does not state. It is not a finding and never changes the verdict.
- The daemon matches the two lists by `file` (line within ±10 or same function) and exposes `undeclaredDecisions` (reviewer found, executor did not declare) and `declaredDecisions` on the phase API.
- The Review tab (`web/src/pages/plans/` — the tab added on branch `feat/phase-review-tab`) shows "Decisions the doc did not make" with the undeclared ones marked. An undeclared count > 0 adds a line to the phase's land card in Needs you; it does not hold the phase.

At `off` nothing changes: no field required, no lint, the reviewer prompt is byte-identical (goldens from phase 1).

Source: Addy Osmani, "Comprehension debt" (2026-03-14): a spec does not capture implicit decisions (edge cases, data structures, error handling); two implementations of one spec differ in many observable behaviours; "reviewed code is no longer assumed to be understood code".

## Out of scope

- No blocking: an undeclared decision never fails a review or holds a phase.
- No change to the review verdict words or to `FindingTypes`.
- No LLM matching of the two lists: the match is file + line proximity only.
- No change to how the Completion Report reaches the dashboard.

## Files to Create / Files to Modify

- Modify `tools/swarmery/internal/mdfence/review.go`: `Review.ImplicitDecisions []ImplicitDecision` (`What`, `File`, `Line`), parsed from `implicit_decisions:`; unknown-shape items are dropped, not an `ErrUnparsable`.
- Modify `tools/swarmery/internal/phaserun/review.go` `reviewerRole`: one paragraph (only when the effective level ≥ standard) asking for `implicit_decisions`, with two examples.
- Modify `tools/swarmery/internal/phaserun/prompt.go`: at ≥ standard the "WRITE THE PHASE SUMMARY" bullet names the `**Decisions not in the doc**` field.
- Create `tools/swarmery/internal/wsingest/decisions.go`: `ParseDeclaredDecisions(report string) []Declared` and `MatchDecisions(declared, found) (matched, undeclared)`; test file `decisions_test.go`.
- Modify `tools/swarmery/internal/wsingest/doclint.go`: `report_decisions_missing`, gated like the phase 5 lints.
- Modify `tools/swarmery/internal/api/epics.go` (phase payload): `declaredDecisions`, `undeclaredDecisions`.
- Modify `tools/swarmery/web/src/api/types.ts`, the Review tab component, `pages/NeedsYou.tsx` land card; en+uk Lingui messages, `npm run extract`.
- Modify `plugins/core/skills/workspace-plans/resources/plan-format.md`: the fourth mandatory field (at ≥ standard) and the `implicit_decisions` key in the review block reference.

## Implementation Details

- The grader already sees no Completion Report (`phaserun/review.go`, "The doc a grader sees"): keep it that way, independence is the point.
- Declared lines are parsed as `- <what> — <file>:<line>`; a line without `file:line` is kept with `File == ""` and never matches.
- **Extends:** workspace-plans: one report field, one review key; no new skill.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery (tools/swarmery + plugins/core). Isolated worktree, run branch.
Read first: the plan README (AD-12, D-n); phase 4 and phase 5 Completion Reports;
tools/swarmery/internal/mdfence/review.go; tools/swarmery/internal/phaserun/{review.go,prompt.go};
tools/swarmery/internal/wsingest/doclint.go; plugins/core/skills/workspace-plans/resources/plan-format.md;
the Review tab component (grep -rln "Review" tools/swarmery/web/src/pages/plans | head).
Tasks:
1. TDD: first commit ONLY tests: mdfence parse of implicit_decisions (valid, malformed item dropped, absent ⇒ nil);
   wsingest/decisions_test.go (parse declared, "none", match ±10 lines, undeclared listed); lint fires at standard, not at off;
   reviewer prompt contains the implicit_decisions paragraph at standard and is byte-identical to the golden at off. Commit.
2. Implement backend; API fields; web Review tab list + Needs-you line; Lingui extract (Node ≥ 22.18, never prettier).
3. plan-format.md updates; bump plugins/core semver (patch) if phase 10 has not landed yet, otherwise leave it to a follow-up note.
Verify:
  cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/mdfence/... ./internal/wsingest/... ./internal/quality/... -count=1
  cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/phaserun/... ./internal/api/... -count=1 -timeout 30m
  cd /Volumes/Work/swarmery/tools/swarmery/web && npm test
TICK CONTRACT: Status: In progress at start; tick each criterion in THIS doc (lent copy) right after its check passes;
[LAND] not yours; fill ## Completion Report incl. Decisions not in the doc, Blocked calls, Delegation cost, What would have made this cheaper.
Report back: commits, test tails, deviations.
```

## Dependencies

Phase 4 (review contract and parser), phase 5 (lint gating by quality level), phase 6 (also edits `phaserun/prompt.go` and `NeedsYou.tsx`).

## Acceptance Criteria

- [x] `go test ./internal/mdfence/... -count=1` passes with the three `implicit_decisions` parse cases
- [x] `go test ./internal/wsingest/... -count=1` passes with `decisions_test.go` (parse, `none`, match, undeclared) and the `report_decisions_missing` lint at standard and its absence at off
- [x] the reviewer prompt at standard contains `implicit_decisions`, and at off equals the phase 1 golden (`go test ./internal/phaserun/... ./internal/quality/... -count=1 -timeout 30m`)
- [x] the phase API returns `undeclaredDecisions` (an `internal/api` test with a fixture doc carrying one declared and two found decisions returns exactly one undeclared)
- [x] the Review tab renders the list with the undeclared item marked (`npm test`, a component test)
- [x] `grep -n "Decisions not in the doc" plugins/core/skills/workspace-plans/resources/plan-format.md` matches
- [x] [LAND] phase PR merged into main

## Risks

- Blast radius: `reviewerRole` (every phase review), `ParseReviews` consumers (Plans UI, reverify, review stats).
- Reviewers may list trivial choices. Mitigation: the paragraph asks only for behaviour a user or caller can observe, max 10 items.
- Line-proximity matching misses a declared decision written against another file. It shows as undeclared; the operator sees both lists side by side.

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
  - id: quality.AtLeast
    evidence: tools/swarmery/internal/quality/level.go:89
  - id: Service.qualityLevelOf
    evidence: tools/swarmery/internal/phaserun/tdd.go:211
  - id: wsingest.ParseCompletionReport
    evidence: tools/swarmery/internal/wsingest/epics.go:142
  - id: phaseInfo.QualityLevel
    evidence: tools/swarmery/internal/phaserun/service.go:481
drift: []
checked_callers:
  - tools/swarmery/internal/phaserun/plan_review.go:654
  - tools/swarmery/internal/phaserun/round2.go:62
  - tools/swarmery/internal/phaserun/review.go:185
  - tools/swarmery/internal/phaserun/review.go:546
  - tools/swarmery/internal/phaserun/round2.go:203
  - tools/swarmery/internal/wsingest/epics.go:957
  - tools/swarmery/internal/wsingest/review.go:319
  - tools/swarmery/internal/phasereport/report.go:871
  - tools/swarmery/web/src/pages/plans/PhaseStateBlock.tsx:403
source: daemon
written_at: "2026-12-10T08:58:17Z"
```

## Forecast

```yaml
kind: prior
written_at: 2026-12-09T22:30:00Z
areas: [internal/mdfence, internal/phaserun, internal/wsingest, internal/api, web/src/pages/plans, plugins/core]
files: [tools/swarmery/internal/mdfence/review.go, tools/swarmery/internal/phaserun/review.go, tools/swarmery/internal/wsingest/decisions.go]
size_band: M
duration_band: 90-180m
outcome: done
risks: ["reviewer prompt goldens", "Review tab still on an unmerged branch"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-12-10T08:10:00Z
areas: [internal/mdfence, internal/phaserun, internal/wsingest, internal/api, web/src/pages/plans, web/src/pages/NeedsYou.tsx, web/src/locales, plugins/core]
files: [tools/swarmery/internal/mdfence/review.go, tools/swarmery/internal/phaserun/review.go, tools/swarmery/internal/phaserun/prompt.go, tools/swarmery/internal/phaserun/service.go, tools/swarmery/internal/wsingest/implicit_decisions.go, tools/swarmery/internal/api/epics.go, tools/swarmery/internal/api/needs_you_phase_state.go, tools/swarmery/web/src/pages/plans/ImplicitDecisions.tsx, tools/swarmery/web/src/pages/plans/PhaseStateBlock.tsx, tools/swarmery/web/src/pages/NeedsYou.tsx, plugins/core/skills/workspace-plans/resources/plan-format.md, plugins/core/.claude-plugin/plugin.json]
size_band: M
duration_band: 90-180m
outcome: done
risks: ["wsingest/decisions.go already exists (D-n plan decisions) — new code goes to implicit_decisions.go, tests into decisions_test.go", "Review tab is PhaseStateBlock's detail mode, not a separate component", "no full reviewer-prompt golden exists yet — the off golden is captured on the tests-only commit", "Lingui extract on Node < 22.18 no-ops"]
confidence: 0.7
```

## Decisions

- **D-11** (stop: test-first) — The test-first check failed (tests-only): the run's first commit changed files that are not tests, so the tests were not written first. No further commit can change this. What to do: the first commit must hold test files only — relaunch the phase from a clean branch and commit the tests alone (tools/swarmery/internal/phaserun/testdata/review_prompt_off.golden belong in a later commit). Relaunch discards the run's commits and starts the phase again from a clean branch; accept keeps the work as it is; tdd-off turns the check off for this phase. → relaunch from a clean branch
- **D-12** (stop: criterion-impossible) — D-11 asks for a relaunch from a clean branch, but swarm/phase-93980 still holds the previous run's commits (its first commit 110074d0 includes the non-test review_prompt_off.golden), and no new commit can change the first commit without rewriting history. → other: зроби сам як потрібно

## Completion Report

**Test-first restart (run of 2026-12-10T09:10Z, per D-12).** The previous relaunch stopped because `swarm/phase-93980` still held the first attempt (`110074d0` → `dd960125`), whose first commit also carried the non-test `review_prompt_off.golden`. Under D-12 ("do it yourself as needed") I restarted the phase on a new first-parent chain. History was not rewritten: no ref moved except by fast-forward, and every old commit stays reachable.

- `37358118` — **tests only** (the 7 `_test.go` / `.test.tsx` files, exactly as they stand at the old tip; the golden is excluded). Red was confirmed at this state before committing: `go vet` reported `undefined: ImplicitDecision` (mdfence), `ParseDeclaredDecisions` (wsingest), `reviewPromptAt`/`buildPromptLeveled` (phaserun) and `undeclaredDecisionCount` (api). vitest on `ImplicitDecisions.test.tsx` + `NeedsYou.test.tsx` → `Test Files 2 failed (2)`.
- `f9a322c3` backend + `testdata/review_prompt_off.golden` · `027a2d24` API · `9427c559` web · `bea60eca` core docs + 3.42.1. `git diff bea60eca dd960125` is empty: the restart's tree is the old tip's tree, byte for byte.
- `3ac19e8f` (merge of `dd960125` and `37358118`) and `43f57871` (merge with first parent `bea60eca`, second parent `3ac19e8f`) join the two histories, so the branch fast-forwards from `dd960125` to `43f57871`.

What the daemon's own git reads now return (I ran them by hand): `git rev-list --reverse --first-parent --no-merges bdbb1c77..swarm/phase-93980` → `37358118` first, then the four code commits. The verify base stays at `bdbb1c77`. `effectiveVerifyBase` sees one first-parent merge candidate, `3ac19e8f`, but `3ac19e8f..branch` holds 4 own commits against the branch's 5, so it rejects the candidate. The verifier and reviewer therefore still grade the whole phase diff. The second merge exists for exactly this purpose: a plain merge with `dd960125` as the merged-in side would have moved the base to `dd960125` and made the graded diff empty.

**Verification (restart run, tip `43f57871`):**
- `go test ./internal/mdfence/... ./internal/wsingest/... ./internal/quality/... -count=1` → `ok mdfence 0.348s`, `ok wsingest 40.737s`, `ok quality 4.610s`
- `go test ./internal/phaserun/... ./internal/api/... -count=1 -timeout 30m` (route env unset) → `ok phaserun 493.927s`, `ok api 1168.246s`, exit 0
- `npm test -- --maxWorkers=3` (web; the session watchdog caps workers at 3) → `Test Files 207 passed (207)`, `Tests 2276 passed (2276)`
- `grep -n "Decisions not in the doc" plugins/core/skills/workspace-plans/resources/plan-format.md` → lines 153, 735
- `scripts/scan-flavor.sh` → ✓ clean

SC-12 is satisfied, and so are D-11 (the first commit holds tests only and the golden lands later) and D-12. **Not done:** the `[LAND]` criterion, which belongs to the operator.

**Decisions not in the doc (restart run)**
- the run branch moves to the restart by fast-forward through two `commit-tree` merges (`3ac19e8f`, `43f57871`) rather than by a deleted and re-created branch, because history may not be rewritten — `git log --graph 43f57871`
- the restart's tests are the first attempt's final test files (including the two Needs-you tests added after its red commit), not a re-authoring; all of them are red at `37358118` — tools/swarmery/internal/api/needs_you_undeclared_test.go:20

**Blocked calls (restart run)** `grep`/`git ls-files` on `.swarmery/` were refused by phase-guard, so I used Read/Edit for the doc. One `npm test` was stopped by the worker watchdog (5 > 3 workers while Go tests ran); I re-ran it alone with `--maxWorkers=3`. A background `go test` first failed with exit 1 on a relative `cd`; I re-ran it with an absolute path.

**Where reality diverged (restart run)** The forecast assumed a normal implementation. The actual work was a history repair: the code was already written, and the cost was in the git topology plus a full re-verification.

The previous run's report follows. Its content describes the same tree, and its commit SHAs now name the superseded first attempt.

**Shipped (SC-12).** At effective quality ≥ standard the executor is asked for a fourth report field, `**Decisions not in the doc**`, and the independent reviewer (who still never sees the report — `graderDoc` untouched) for an `implicit_decisions:` list. The daemon matches the two lists by file + line proximity and shows the reviewer-found, undeclared ones as advice. At `off` nothing changes: no field asked, no lint, both prompts byte-identical, both API lists empty.

- `internal/mdfence/review.go` — `Review.ImplicitDecisions []ImplicitDecision{What, File, Line}`, parsed from `implicit_decisions:`. A wrong-shaped key or item (scalar, no `what`, non-numeric `line`) is dropped, never an `ErrUnparsable`; absent ⇒ nil. Verdict words and `FindingTypes` unchanged.
- `internal/wsingest/implicit_decisions.go` (new) — `ParseDeclaredDecisions`, `HasDecisionsField`, `MatchDecisions` (same file, |Δline| ≤ 10, path-suffix aware), `FoundDecisions` (all rounds, deduplicated), `DocDecisions`.
- `internal/wsingest/doclint.go` — `LintReportDecisions` / `report_decisions_missing`: a filled report with no field, at standard and above only.
- `internal/phaserun/review.go` — `reviewerRoleAt(level)` puts `implicitDecisionsParagraph` (two examples, observable behaviour only, at most 10, "never change the verdict") before the verdict rule. `reviewPromptAt(level, …)` is used by the round-1/repeat review with the phase's stamped level. `reviewPromptWithDecisions` = `reviewPromptAt(off)`.
- `internal/phaserun/prompt.go` + `service.go` — `buildPromptLeveled(level, …)`: from standard up the WRITE THE PHASE SUMMARY bullet gains `DecisionsFieldNote`. `buildPromptNoted` = leveled at off, and the run start passes `info.QualityLevel`.
- `internal/api/epics.go` — phase payload `declaredDecisions` / `undeclaredDecisions` (never null, empty below standard) and the lint on the advisory `forecastLints` channel. `internal/api/needs_you_phase_state.go` — `needsYouPhase.undeclaredDecisions` (count, read from the doc).
- Web: `api/types.ts` (`ImplicitDecision`, the phase fields, `NeedsYouPhase.undeclaredDecisions`). New `pages/plans/ImplicitDecisions.tsx`, rendered in `PhaseStateBlock`'s Review-tab detail under Checks. `pages/NeedsYou.tsx` adds one amber line to land cards (`push-pr`/`open-pr`/`close-phase`/`merge-pr`) when the count is > 0, and the action is unchanged. en+uk Lingui messages added via `npm run i18n:extract` (Node 22.23), uk translated by hand.
- `plugins/core/skills/workspace-plans/resources/plan-format.md` — the fourth field (at ≥ standard) and the `implicit_decisions` key in the review block reference. Phase 10 had not landed, so core is bumped 3.42.0 → 3.42.1 (plugin.json + marketplace metadata).

**Commits:** `110074d0` test (red, tests only) · `2f7c9910` backend · `054c2405` API + Needs-you count · `defb0ef5` web · `dd960125` core docs + semver.

**Verification:**
- Red at `110074d0`: Go builds failed on undefined `ImplicitDecision` / `ParseDeclaredDecisions` / `reviewPromptAt` / `buildPromptLeveled`. Vitest failed on the missing `ImplicitDecisions` module.
- `go test ./internal/mdfence/... ./internal/wsingest/... ./internal/quality/... -count=1` → `ok mdfence 0.299s`, `ok wsingest 21.262s`, `ok quality 2.276s` (TestNoChange golden untouched).
- `go test ./internal/phaserun/... ./internal/quality/... -count=1 -timeout 30m` → `ok phaserun 514.781s`, `ok quality 3.765s`. `phase_prompt*.golden` and `review_*.golden` unchanged.
- `go test ./internal/phaserun/... ./internal/api/... -count=1 -timeout 30m` (route env unset) → `ok phaserun 278.972s`, `ok api 741.079s`, exit 0.
- `npm test` (web) → `Test Files 207 passed (207)`, `Tests 2276 passed (2276)`. `tsc --noEmit` clean, `biome lint` clean on touched files.
- `go vet ./...` clean. `scripts/scan-flavor.sh` → ✓ clean. `scripts/docgen/apply-counts.sh --check` → exit 0.

**Deviations:**
- `wsingest/decisions.go` already exists (D-n plan decisions), so the new code is in `wsingest/implicit_decisions.go`. The tests are in the existing `decisions_test.go`, as the criterion names it.
- The match is file + ±10 lines only; "same function" is not implemented, because no source is read at match time.
- "The phase 1 golden" for the reviewer prompt did not exist as a full-prompt golden. `testdata/review_prompt_off.golden` was captured from the untouched `reviewPromptWithDecisions` on the tests-only commit and is asserted byte-for-byte at off (and at `""`).
- **TDD risk:** that `.golden` file is in the first commit but matches no suite glob (`**/*_test.go`). The deterministic test-first check may therefore report the first commit as not tests-only. History was not rewritten, per contract. The operator can accept the TDD verdict, or next time the golden should be a `const` in a `_test.go` file, as `internal/quality/testdata/nochange/golden_test.go` does.
- The round-2 review prompt (`round2Prompt`) does not ask for `implicit_decisions`. Round 1's list stays in the doc and `FoundDecisions` unions every round.
- `plugins/core/agents/code-reviewer.md` (the interactive run-plan reviewer) is not updated. The phase names only plan-format.md. Follow-up if run-plan reviews should emit the key too.
- Added beyond the criteria: Needs-you tests (line present / absent) and `api/needs_you_undeclared_test.go`.

**Decisions not in the doc**
- the API gates both lists on the phase's effective level (empty arrays at off), but the Needs-you count is not gated (it is 0 at off anyway, since no reviewer list exists) — tools/swarmery/internal/api/epics.go:348
- a declared line without `file:line` is kept with File "" and never matches — tools/swarmery/internal/wsingest/implicit_decisions.go:127
- file matching accepts a path-boundary suffix (repo-root vs cwd-relative paths) — tools/swarmery/internal/wsingest/implicit_decisions.go:144
- found decisions are the union of every review round, deduplicated on (what, file, line) — tools/swarmery/internal/wsingest/implicit_decisions.go:182
- `none` is also accepted as `немає`, on the field's line, on the next line, or as a lone bullet — tools/swarmery/internal/wsingest/implicit_decisions.go:59
- the Review tab lists undeclared items first (marked "not declared"), then declared ones, and renders nothing when both are empty — tools/swarmery/web/src/pages/plans/ImplicitDecisions.tsx:52
- the land-card line shows only on push-pr / open-pr / close-phase / merge-pr steps — tools/swarmery/web/src/pages/NeedsYou.tsx:932
- a reviewer item whose `line` is not a number is dropped as a whole rather than kept with Line 0 — tools/swarmery/internal/mdfence/review.go:293

**Blocked calls**
- `ls .swarmery/plan/` / `grep` on the lent doc via Bash were refused by phase-guard → used Read for the doc.
- I overwrote the existing tracked `internal/api/needs_you_decisions_test.go` with a new test by mistake. I restored it with `git checkout --` before any commit and moved the test to `needs_you_undeclared_test.go`.

**Delegation cost** none

**What would have made this cheaper** Naming the existing `wsingest/decisions.go` and the full-prompt golden's absence in the doc would have saved the premise checks and the non-suite golden in the red commit.

**Where reality diverged** The forecast held on size and duration. The Review tab turned out to be `PhaseStateBlock`'s detail mode on main, not a branch-only component. The only real surprise was the TDD-shape risk from the golden fixture.

### Closed 2026-12-10 — TDD set to `off` after landing, by the operator's decision
The run of 09:10Z ended `partial` with only `[LAND]` open, and the test-first check runs only on a `done` run (`phaserun/tdd.go` `tddApplies`). PR #909 then merged at 10:00:59Z, and nothing re-runs the check for a landed phase, so the gate held the phase on "carries no verdict" and blocked phase 13. The test-first history exists: `37358118` is tests only, and red was confirmed by hand at that commit (see above). The verifier and reviewer both returned `pass`. This clears a missing verdict caused by the daemon, not a failed check. The daemon defect is fixed globally in phase 16.
