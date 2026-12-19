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

## Dependencies

Phase 1.

## Acceptance Criteria

- [ ] First commit holds only test files, and `go test ./internal/phasestate -run TestHeadline` fails on it
- [ ] `cd tools/swarmery && go test ./internal/phasestate -run "TestHeadline|TestEvidence|TestRecommended"` passes: the churn fixture yields the headline, evidence PR #1013 + two commits + the file + «тест проходить», and accept recommended
- [ ] `cd tools/swarmery && go vet ./... && go test ./internal/phasestate/... ./internal/api/...` exit 0
- [ ] `cd tools/swarmery/web && npm run build` exits 0 with the new optional fields
- [ ] [LAND] phase PR merged into main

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
