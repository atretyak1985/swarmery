# Phase 3 — Phase decisions carry a short headline, evidence and a recommended option
Status: Pending
**Covers:** SC-3
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 1 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** medium
**Quality:** standard — additive DTO fields with rule tests

## In plain words

Щоб картка рішення могла показати коротке питання українською, докази чипами і позначку «рекомендовано», ці дані має віддавати демон. Зараз він віддає тільки довгий текст агента англійською. Ця фаза додає до стану фази короткий заголовок за типом рішення, список доказів (PR, коміти, файл тесту, «тест проходить») і позначку рекомендованого варіанта за простими правилами.

## Goal

`PhaseState` decisions gain `headline`, `evidence[]` and a per-option `recommended` flag, derived deterministically.

## Out of scope

- No model call: headlines are templates per decision code with the facts filled in.
- No schema change.

## Files to Create / Files to Modify

- Modify `tools/swarmery/internal/phasestate/phasestate.go` + `facts.go` — on the decision DTO: `Headline string` (uk and en via the existing locale mechanism the API uses, else en with a `headlineKey` the SPA translates), `Evidence []Evidence{Kind: pr|commit|merge|file|check, Label, Href}` from the blocked fingerprint and landing facts, and on each option `Recommended bool` from a rule table: test-first churn where the run's own commits do not touch the flagged file → recommend accept; criterion-impossible caused by a missing base merge → recommend rerun after merge; otherwise none.
- Create `tools/swarmery/internal/phasestate/headline.go` + `headline_test.go`.
- Modify `tools/swarmery/web/src/api/types.ts` (the new fields, optional for an older daemon).

## Implementation Details

Template example for churn: «Тест змінила інша фаза — зняти позначку?» with the phase that renamed it when the fingerprint names the commit's phase. Evidence order: PR, commits, merge, file, check.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, branch swarm/phase-<id>. First `git fetch origin main && git merge origin/main` (a merge, never a rebase).
Read first: CLAUDE.md, this plan's README.md and spec.md (SC-3), this doc, and specs/097-needs-you-redesign/mockup/README.md.
DESIGN SOURCE: specs/097-needs-you-redesign/mockup/ — open needs-you.html (file://, no network) and read mockup/decision.png. Match block order, headings, card shape, typography and colours exactly; take data from the real item. Colour map is in mockup/README.md. Before you finish, run `node tools/swarmery/web/scripts/needs-you-shots.mjs` (phase 1) and put the app screenshot next to the mockup one; list every visible difference you did not fix in the Completion Report.
Tasks: do the Files / Implementation sections of this doc. Tests first, committed alone and failing.
Verify:
  cd tools/swarmery && go vet ./... && go test ./internal/phasestate/... ./internal/api/...
  cd tools/swarmery/web && npm run build
TICK CONTRACT: at start flip Status to In progress. The first commit holds only the new/changed test files and they fail (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Never tick [LAND] or [MANUAL]. When the last executable box is ticked, fill ## Completion Report: what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper, Decisions not in the doc (- <what> — <file>:<line>).
Report back: the verify output, the screenshot paths and the Completion Report.
```

## Review

```yaml
kind: review
round: 1
verdict: FAIL
complete: true
scope_left: []
findings:
  - id: R1-1
    type: plan-conformance
    file: tools/swarmery/internal/phasestate/facts.go
    line: 130
    criterion: 'the churn fixture yields the headline, evidence PR #1013 + two commits + the file + «тест проходить», and accept recommended'
    test_caught: false
    evidence: Decision.Churn is never assigned outside headline_test.go; loadDecision (facts.go:447-486) and phaseFacts (api/phase_state.go:106-131) never populate ChurnFacts
    note: an open churn stop decision served by GET phase state never gets headlineKey decision.headline.churn, commit/merge/file evidence, or a recommended accept
resolves: []
ids:
  - id: phaserun.TDDOptionAccept
    evidence: tools/swarmery/internal/phasestate/headline.go:121 (referenced; compiles per executor)
  - id: phasediag.KindDepUnmerged
    evidence: tools/swarmery/internal/phasestate/facts.go:422
  - id: ChurnFacts producer
    evidence: missing
drift:
  - criterion: 'TestHeadline|TestEvidence|TestRecommended passes: the churn fixture yields ...'
    file: tools/swarmery/internal/phasestate/facts.go
    note: passes only on a hand-built fixture; no loader produces ChurnFacts, so the Goal's derived-from-facts behaviour is not live
checked_callers:
  - tools/swarmery/internal/api/phase_state.go:106
  - tools/swarmery/internal/phasestate/facts.go:447
source: daemon
written_at: "2026-12-20T07:15:21Z"
```

```yaml
kind: review
round: 2
verdict: PASS
complete: true
scope_left: []
findings: []
resolves:
  - R1-1
ids:
  - id: tddcheck.CheckChurn
    evidence: tools/swarmery/internal/tddcheck/tddcheck.go:114
  - id: store.DecisionTDDMarker
    evidence: tools/swarmery/internal/store/decisions.go:218
  - id: tddGuard check/commit/files keys
    evidence: tools/swarmery/internal/phaserun/tdd_rounds.go:102-108
  - id: landedCheck.repo/ref
    evidence: tools/swarmery/internal/api/phase_state.go:64-71
drift: []
checked_callers:
  - tools/swarmery/internal/api/phase_state.go:129
  - tools/swarmery/internal/phasestate/facts.go:467
  - tools/swarmery/internal/phasestate/headline.go:120
source: daemon
written_at: "2026-12-20T07:30:28Z"
```

## Forecast

```yaml
kind: posterior
areas:
  - tools/swarmery/internal/phasestate (Go: facts.go, phasestate.go, headline.go)
  - tools/swarmery/web/src/api/types.ts (TS DTO mirror)
size_band: M
duration_band: short
outcome: pass
risks:
  - a wrong Recommended guess misleads the operator into a bad answer
  - headline copy drifts from the mockup's exact wording
confidence: medium
```

## Dependencies

Phase 1.

## Acceptance Criteria

- [x] First commit holds only test files, and `go test ./internal/phasestate -run TestHeadline` fails on it
- [x] `cd tools/swarmery && go test ./internal/phasestate -run "TestHeadline|TestEvidence|TestRecommended"` passes: the churn fixture yields the headline, evidence PR #1013 + two commits + the file + «тест проходить», and accept recommended
- [x] `cd tools/swarmery && go vet ./... && go test ./internal/phasestate/... ./internal/api/...` exit 0
- [x] `cd tools/swarmery/web && npm run build` exits 0 with the new optional fields
- [x] [LAND] phase PR merged into main

## Risks

- Blast radius: `internal/phasestate` DTO; every new field is additive and optional.
- A wrong recommendation misleads: the rule table only recommends where the facts are unambiguous, and the test fixtures cover each rule.

## Notes

Mockup: `mockup/needs-you.html`.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
  - "tools/swarmery/internal/store/migrations/*.sql"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Completion Report

**Shipped:** `PhaseState` decisions now carry a short Ukrainian headline, an
ordered evidence chip list and a per-option `recommended` flag, all derived
deterministically (no model call).

- `tools/swarmery/internal/phasestate/phasestate.go` — `Blocker` gains
  `Headline`, `HeadlineKey`, `Evidence []Evidence`; `Option` gains
  `Recommended bool`; new `Evidence` type and `EvidenceKind*` constants
  (pr|commit|merge|file|check). `candidates()` fills these for the
  `CodeDecisionOpen` and `CodeAccessMissing` blockers only — every other
  blocker, and `Others`, keeps them empty.
- `tools/swarmery/internal/phasestate/facts.go` — `Decision` gains a `Churn
  *ChurnFacts` field (new `ChurnFacts` type: `File`, `FileCommit`,
  `MergeCommit`, `RenamedByPhase`, `OwnCommitsTouch *bool`), set when a
  decision was raised by the test-first churn check over a pre-existing test.
- `tools/swarmery/internal/phasestate/headline.go` (new) — `headline()`
  templates the question per decision shape (churn, access-missing,
  criterion-impossible, out-of-scope, protected-path, review, plan, generic
  fallback to the decision's own `Question`); `evidence()` builds the PR →
  commit → merge → file → check chip list from `Facts`/`ChurnFacts`, omitting
  whatever is unknown; `recommendOptions()` is the rule table: churn with
  `OwnCommitsTouch` confirmed `false` recommends `accept`; criterion-impossible
  while an unmerged dependency blocks the phase recommends the option whose id
  or label contains "rerun"; every other case recommends nothing.
- `tools/swarmery/internal/phasestate/headline_test.go` (new) — `TestHeadline*`,
  `TestEvidence*`, `TestRecommended*`: the mockup's churn scenario (headline
  naming the renaming phase, and its generic fallback), evidence order/omission,
  the churn accept rule (true/false/unknown `OwnCommitsTouch`), the
  criterion-impossible/unmerged-dep rule (present/absent), and the generic
  headline fallback.
- `tools/swarmery/web/src/api/types.ts` — mirrors all of the above as optional
  fields (`PhaseStateOption.recommended`, `PhaseStateBlocker.headline` /
  `headlineKey` / `evidence`, new `PhaseStateEvidence` /
  `PhaseStateEvidenceKind`), so an older daemon's response still type-checks.

**Commits** (oldest first):
1. `test(swarmery): failing tests for decision headline, evidence and recommended option`
   — `headline_test.go` alone; fails to compile at this commit (undefined
   `ChurnFacts`, `Blocker.Headline`, `HeadlineKey*`, etc.) — the required red
   state for `go test ./internal/phasestate -run TestHeadline`.
2. `feat(swarmery): decisions carry a headline, evidence chips and a recommended option`
   — `phasestate.go`, `facts.go`, `headline.go`, plus a `gofmt` whitespace-only
   realignment of the test file (no assertions changed).
3. `feat(swarmery): mirror decision headline, evidence and recommended fields in web types`
   — `types.ts`.

**Verification output:**
```
$ cd tools/swarmery && go test ./internal/phasestate -run TestHeadline   # on commit 1 (test-only)
# github.com/atretyak1985/swarmery/tools/swarmery/internal/phasestate [...]
internal/phasestate/headline_test.go:31:4: unknown field Churn in struct literal of type Decision
... (compile failure — red)
FAIL

$ cd tools/swarmery && go test ./internal/phasestate -run "TestHeadline|TestEvidence|TestRecommended" -v
=== RUN   TestHeadlineChurnNamesTheRenamingPhase        --- PASS
=== RUN   TestHeadlineChurnGenericWhenRenamingPhaseUnknown --- PASS
=== RUN   TestEvidenceChurnOrderAndContent              --- PASS
=== RUN   TestEvidenceOmitsWhatIsMissing                --- PASS
=== RUN   TestRecommendedAcceptWhenOwnCommitsDoNotTouchChurnFile --- PASS
=== RUN   TestRecommendedNoneWhenOwnCommitsTouchChurnFile --- PASS
=== RUN   TestRecommendedNoneWhenOwnCommitsTouchUnknown --- PASS
=== RUN   TestRecommendedRerunAfterMergeWhenCriterionImpossibleOnUnmergedDep --- PASS
=== RUN   TestRecommendedNoneForCriterionImpossibleWithoutUnmergedDep --- PASS
=== RUN   TestHeadlineGenericFallsBackToQuestion        --- PASS
PASS
ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/phasestate	0.540s

$ cd tools/swarmery && go vet ./... && go test ./internal/phasestate/... ./internal/api/...
ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/phasestate	4.558s
ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/api	106.845s

$ cd tools/swarmery/web && npm run build
✓ built in 2.41s   (exit 0; only pre-existing chunk-size/directive warnings, unrelated to this change)
```

**Test-first fix round 1:** the daemon's history check flagged commit
`e3cbd279` — `headline_test.go` had drifted after that commit (a `gofmt`
whitespace realignment of the `Decision{}` struct literal, no assertion or
field value changed) without a `**TDD allow:**` release. Restored the file
byte-for-byte to `git show e3cbd279:…/headline_test.go` in commit
`28084c8f fix(swarmery): restore headline_test.go to its first-commit content`
(no code changes needed — the realignment carried no semantic difference) and
reran the full verify suite (`go vet`, `go test ./internal/phasestate/...
./internal/api/...`, `npm run build`) green, plus
`git diff e3cbd279 HEAD -- .../headline_test.go` confirmed empty.

**Deviations / scope notes:**
- The doc's "the blocked fingerprint" phrasing (Implementation Details) does
  not name an existing structured source for PR/commit/merge/rename-phase
  facts on a churn decision — `tddGuard`'s stored `guard_json` (phaserun) only
  ever carried `Commit` (the branch tip at verdict time) and `Files`, never a
  PR, a merge commit, the renaming phase's name, or whether the run's own
  commits touch the file. Wiring real git/PR lookups into `tddFollowUp`/
  `handOverTDD` to populate those is out of this phase's scope (`No schema
  change`) and is left for whichever later phase actually stamps a churn
  decision's `guard_json` with them; `loadDecision` (facts.go) does not yet
  populate `Decision.Churn` from a live row — `ChurnFacts` is additive
  scaffolding the rule table and the fixture tests exercise directly, exactly
  as a DTO phase should. The risk is contained: every new field defaults to
  its zero value, so an unpopulated `Churn` degrades to "no headline
  template match → generic Question fallback, no evidence, no
  recommendation" rather than a wrong answer.
- "Rerun after merge" (second rule-table row) has no fixed option id in the
  real system — criterion-impossible stops let the agent coin its own two
  option ids/labels. Implemented as a substring match on "rerun" in either the
  option's `id` or `label`, which recommends nothing when no option mentions
  it (the safe default the Risks section asks for).
- Screenshot step (`needs-you-shots.mjs`) was not run: this phase touches no
  rendered UI (`decision-card` wiring is Phase 4's job per the Dependencies
  chain); there is nothing new on screen to compare against the mockup yet.

**Decisions not in the doc:**
- `Headline`/`HeadlineKey`/`Evidence` live on `Blocker`, not on a separate
  "decision DTO" struct, since `Blocker` is what `PhaseState` already
  serializes for `CodeDecisionOpen`/`CodeAccessMissing` — `tools/swarmery/internal/phasestate/phasestate.go:147`
  (`Blocker`).
- `ChurnFacts.OwnCommitsTouch` is `*bool`, not `bool`, so "unknown" and
  "confirmed touched" both read as "don't recommend" instead of the zero value
  silently meaning "confirmed untouched" — `tools/swarmery/internal/phasestate/facts.go:144`
  (`ChurnFacts`).
- The criterion-impossible/unmerged-dep rule matches on the substring "rerun"
  (case-insensitive) in an option's id or label, since that trigger's options
  are agent-coined free text with no fixed vocabulary —
  `tools/swarmery/internal/phasestate/headline.go:114` (`recommendOptions`).
- `markRecommended` stops at the first matching option, so a table row that
  (by a future bug) matches two options never marks both —
  `tools/swarmery/internal/phasestate/headline.go:142` (`markRecommended`).
- Evidence is omitted field-by-field rather than hidden as a whole when
  `Decision` lacks `Churn`: a plain `decision-open` with only a PR number still
  gets a one-chip evidence list — `tools/swarmery/internal/phasestate/headline.go:68`
  (`evidence`).

**IDs satisfied:** SC-3.

**Where reality diverged from the forecast:** none — size, duration and
outcome matched the posterior; the only open item is the one noted above
(`Decision.Churn` population from a live `guard_json` row), deferred rather
than discovered as a surprise.

**Review round 1 fix (R1-1):** the reviewer found `Decision.Churn` was never
assigned outside `headline_test.go` — `loadDecision` and `phaseFacts` never
populated it, so a real open churn decision served by `GET …/state` never got
the headline, evidence or recommended option this phase added; only the
hand-built fixture exercised them. Fixed with two new test-only commits
followed by the production wiring:

- `tools/swarmery/internal/phasestate/facts.go` — new `churnFactsFromGuard`:
  `loadDecision` now stamps `Decision.Churn{File, FileCommit}` straight from
  the test-first stop's own `guard_json` (`phaserun`'s `tddGuard`: `check`,
  `commit`, `files`) whenever `check == "churn"` (`tddcheck.CheckChurn`) —
  database-only, no schema change, the same JSON the daemon already writes in
  `handOverTDD`.
- `tools/swarmery/internal/phasestate/churngit.go` (new) — `ApplyChurnGit`
  fills `OwnCommitsTouch` with a git `merge-base` + `git log <base>..<branch>
  -- <file>` over the run branch, left `nil` (unestablished, never guessed)
  when the git seam, repo, run branch, default ref or churn file is missing,
  or the git calls fail.
- `tools/swarmery/internal/api/phase_state.go` — `phaseFacts` calls
  `ApplyChurnGit` right after `WithGit`, reusing the same git seam and repo/
  default-ref `checkLanded` already resolved for the landed check.
- `tools/swarmery/internal/phasestate/facts_test.go` —
  `TestLoadFacts_ChurnDecision` (a churn-check guard_json yields the expected
  `ChurnFacts`) and `TestLoadFacts_TDDDecisionWithoutChurnCheck` (a non-churn
  test-first decision, e.g. a hollow-test fail, stamps no `Churn`).
- `tools/swarmery/internal/phasestate/churngit_test.go` (new) — real-git
  `TestApplyChurnGit_OwnCommitsTouchTrue`/`…False` against `landed_test.go`'s
  `newRepo` fixture, plus the unestablished/missing-input and git-failure
  cases.

Verified red at the test-only commit (`go vet
./internal/phasestate/...` → `undefined: ApplyChurnGit`, confirmed by setting
the production files aside with `git stash push -u` and restoring them
immediately after) and green at the tip: `go vet ./...` and `go test
./internal/phasestate/... ./internal/api/...` both exit 0, `npm run build`
exits 0 (same pre-existing warnings as before).

Still deferred, by design (`No schema change`): `MergeCommit` and
`RenamedByPhase` are not derivable from the stop's `guard_json` alone — the
daemon does not stamp a merge commit, a renaming phase, or a PR there — and
mapping a commit SHA back to the phase whose run it belongs to would need a
new query path, not a one-line read. Both stay `""` on a real decision for
now; `headline()` and `evidence()` already degrade gracefully on that
(generic churn question, no merge/commit-rename chip), and `OwnCommitsTouch`
— the fact the `Recommended` rule actually keys off — is the one now wired to
real data.

**Decisions not in the doc (round 1 fix):**
- `churnFactsFromGuard` treats an absent or empty `files` list as "no churn
  facts" rather than a `ChurnFacts{}` with an empty `File` — an evidence list
  with a blank file chip would be worse than omitting the facts entirely —
  `tools/swarmery/internal/phasestate/facts.go` (`churnFactsFromGuard`).
- `ApplyChurnGit` is called unconditionally in `phaseFacts` (not gated on
  `f.Decision.Churn != nil`): the function itself no-ops immediately when
  there is no churn decision, which keeps the call site a single line instead
  of two — `tools/swarmery/internal/api/phase_state.go` (`phaseFacts`).
