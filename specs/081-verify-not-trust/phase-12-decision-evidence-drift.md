# Phase 12 — Decision evidence table, Remaining in PR, drift in plan review
Status: Done
**Covers:** SC-13
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/vnt-12-decision-evidence` · **Depends on:** 9, 2 · **Estimate:** M (1–2 days)
**Verify:** normal
**Review:** on
**Model:** opus
**Effort:** high

## Goal

Every decision and criterion has to survive to proof (D19). Phase reports cite `D-n`/`SC-n`; the plan page shows a decision → phase → evidence table built from `phase_decisions`, `spec_criteria` and the Completion Reports; `phasePRBody()` adds a `Remaining` section listing IDs that have no evidence; the plan branch review (`plan_review.go`, which already runs when the last phase settles) receives the decision table and returns `ids[]` (id → evidence or missing) and `drift[]` (where the code departed from a decision, with file and how) inside a `kind: review` block with `round: plan`; an INCONCLUSIVE plan review renders «not verified» rather than an empty table. Old plans are not rewritten (idea boundary).

## Files to Create

- `tools/swarmery/internal/wsingest/evidence.go`, `evidence_test.go` — scan Completion Reports and PR bodies for `D-n`/`SC-n` mentions → `decision_evidence(workspace_task_id, id, phase_id, kind TEXT CHECK(kind IN ('report','pr','review')), excerpt, created_at)`; fixtures with a report citing D-2 and SC-4, and one intentionally un-implemented D-5 marked `not implemented: <reason>`.
- `tools/swarmery/internal/store/migrations/NNNN_decision_evidence.sql`.
- `tools/swarmery/web/src/pages/plans/DecisionTable.tsx` + test — decision → phase → evidence, status chips (evidence / remaining / not-implemented / not-verified), inline in the plan tab.

## Files to Modify

- `tools/swarmery/internal/phaserun/plan_review.go` — `planReviewPrompt` gains a «Decisions and criteria» table (id, text, status, phases that claim it) and the contract: a `kind: review` block with `round: plan`, `ids: [{id, evidence: phase/commit | missing}]`, `drift: [{id, where, how}]`; `recordReview` stores it; wsingest ingests `round: plan` blocks into `review_findings` (drift as `plan-conformance` findings) and `decision_evidence` (kind `review`).
- `tools/swarmery/internal/api/phase_landing_body.go` — `phasePRBody()` appends `## Remaining` (IDs declared in spec/decisions, claimed by this phase's `**Covers:**`/`**Depends on decisions:**`, with no evidence yet) and `## Decisions honoured` (IDs with evidence); golden test updated.
- `tools/swarmery/internal/phaserun/prompt.go` — executor prompt: «Cite the IDs you satisfy (D-n, SC-n) in the Completion Report; a decision you deliberately do not implement is written as `not implemented: D-n — <why>`».
- `plugins/core/agents/planner.md`, `plugins/core/skills/run-plan/SKILL.md` — the same citation rule for interactive runs; the orchestrator runs the plan-level drift review with the decision table at plan end.
- `tools/swarmery/internal/api/epics.go` — `GET /api/epics/{taskId}/evidence` and the table in the epic payload.
- `plugins/core/.claude-plugin/plugin.json`, `.claude-plugin/marketplace.json` — bump.

## Implementation Details

- Evidence regex: `\b(D-\d+|SC-\d+)\b` within `## Completion Report` and in PR bodies stored by landing; `not implemented:` lines produce status `not-implemented` with the reason, never `remaining`.
- `Remaining` in the PR body is per phase; the plan-level table on the dashboard is the union.
- INCONCLUSIVE plan review → `plan_review_status = not-verified` on the epic payload; the table shows the chip and the reason class.
- No backfill of old plans; the table is empty for plans without `## Decisions`/spec.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery — isolated worktree, branch feat/vnt-12-decision-evidence from main (phases 2 and 9 merged; rebase). Go module tools/swarmery; web in tools/swarmery/web. Paths relative to the worktree root.

Read first: CLAUDE.md; tools/swarmery/internal/phaserun/{plan_review.go,plan_review_test.go,prompt.go}; tools/swarmery/internal/api/phase_landing_body.go and its golden test; tools/swarmery/internal/wsingest/{decisions.go,review_blocks.go} and the spec_criteria ingest; tools/swarmery/internal/api/epics.go; tools/swarmery/web/src/pages/Plans.tsx (plan tab layout; details inline in the centre column, never an overlay drawer).

Tasks:
1. Migration NNNN_decision_evidence.sql; wsingest/evidence.go scanning Completion Reports (and landing PR bodies when stored) for D-n/SC-n and `not implemented:` lines; fixtures + idempotency test.
2. plan_review.go: decision table in the prompt; parse the round: plan block; store; wsingest maps ids[] → decision_evidence(kind review) and drift[] → review_findings(type plan-conformance); tests with a fixture reviewer output; INCONCLUSIVE → not-verified status on the epic payload.
3. phase_landing_body.go: ## Remaining and ## Decisions honoured sections; update the golden; test with a phase that covers SC-3 (evidence) and SC-4 (none).
4. prompt.go + planner.md + run-plan/SKILL.md: the citation rule and the plan-end drift review for interactive runs; bump core plugin.json + marketplace metadata.version.
5. API GET …/evidence + payload; web DecisionTable with chips (evidence / remaining / not-implemented / not-verified) inline in the plan tab; uk+en; vitest.

Verify:
- cd tools/swarmery && go test ./internal/wsingest/... ./internal/phaserun/... ./internal/api/... -timeout 30m
- cd tools/swarmery/web && npm run build
- cd tools/swarmery/web && npm test
- bash scripts/validate-agent-refs.sh

TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy in your root) and flip the matching Acceptance Criteria box immediately, one edit per task. Write a `kind: posterior` Forecast block before your first code edit. When the last executable box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines) — and cite the SC-13 id in it, as this phase requires of others.

Report back with commits, test output, core version. End with PHASE DONE or PHASE BLOCKED: <reason>.
```

## Dependencies

Phase 2 (`phase_decisions`, `## Decisions`), phase 9 (`kind: review` rounds, shared `plan_review.go` state).

## Acceptance Criteria

- [x] `decision_evidence` rows from report fixtures: D-2 and SC-4 → `evidence`; `not implemented: D-5` → `not-implemented` with reason; second scan idempotent
- [x] `planReviewPrompt` contains the decision table; a fixture `round: plan` block maps to `decision_evidence` (kind review) and drift → `plan-conformance` findings; INCONCLUSIVE → `not-verified` (tests)
- [x] `phasePRBody()` emits `## Remaining` and `## Decisions honoured` (golden updated; SC-3 with evidence, SC-4 remaining)
- [x] executor prompt, planner.md and run-plan skill carry the citation + drift-review rules; core version bumped
- [x] plan tab shows the decision table inline with the four chips; `npm test` + `npm run build` green
- [x] on this plan's own epic (after phases 2 and 9 ran), `GET /api/epics/{taskId}/evidence` lists D-1…D-42 and SC-1…SC-21 with evidence/remaining chips (paste the counts into the Completion Report)
- [x] [LAND] PR for feat/vnt-12-decision-evidence merged into main

## Notes

- Old plans are not rewritten (idea boundary); the table is simply empty for them.
- This plan is its own first customer: its README carries no `## Decisions` section in the new machine shape yet — the interactive planner must append one (the D1–D42 table above is the source) before the table fills; note that as a follow-up card.

## Forecast

```yaml
kind: prior
written_at: 2026-10-21T20:30:00Z
areas: [tools/swarmery/internal/wsingest, tools/swarmery/internal/phaserun, tools/swarmery/internal/api, tools/swarmery/web/src/pages/plans]
files: [tools/swarmery/internal/wsingest/evidence.go, tools/swarmery/internal/phaserun/plan_review.go, tools/swarmery/internal/api/phase_landing_body.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["plan review prompt exceeds the argv bound with a 60-row decision table (truncate with a marker)", "golden PR body test is shared with landing features"]
confidence: 0.6
```

## Completion Report

**Landing version.** Two implementations exist. The daemon ran this phase on its own at 05:56Z (`swarm/phase-42807`, commits b1cf1bfa…6d7c1238, migration 0131, never reviewed). That run ended "partial, adopted after daemon restart, not continued", ticked criteria 1–5, and wrote an earlier report here. In parallel the tech-lead built `feat/vnt-12-decision-evidence`, stacked on phase 10's `feat/vnt-10-stop-triggers`. On 2026-10-23 the operator chose to land the tech-lead branches. Criteria 1–5 were re-checked against this branch's tests (below), not taken from the daemon run.

**Shipped (`feat/vnt-12-decision-evidence`, core 3.26.0, migration `0132_decision_evidence.sql`):**
- `64dc9240` + `d3d822b4` — `decision_evidence` from Completion Reports and from `round: plan` review blocks. A later phase's evidence overtakes a not-implemented deferral. Criterion 1: `TestScanEvidence`, `TestApplyEvidenceFromReport`, `TestApplyEvidenceFromPlanRoundBlock`, `TestMigrate0132DecisionEvidence`.
- `5ef10f32` + `9e466353` — the plan review prompt carries the decision table; it stores the `round: plan` ids, and each drift entry becomes a `plan-conformance` finding. INCONCLUSIVE → not-verified, and a transient failure no longer flips a settled PASS. Criterion 2: `TestPlanReviewDecisionTableAndBlock`, `TestPlanReviewInconclusiveIsNotVerified`, `TestPlanReviewTransientFailureKeepsSettledVerdict`, `TestParseReviewPlanDriftAliases`, `TestApplyPlanReview`.
- `b3ff575a` — the phase PR body gets `## Remaining` and `## Decisions honoured`. Criterion 3: `TestPhasePRBodyIDSections` and `TestPhasePRBodyGolden`.
- `55a6fb39` + `2ddd7b30` — the executor prompt carries the citation rule; planner.md and run-plan rules 12–13 add the citation and plan-end drift review; core 3.26.0. Criterion 4: `TestPromptCarriesCitationRule`, `TestRouteOffGolden` re-pinned, stop golden updated in `a8fb8cbf`.
- `6ece8fc2` + `69be8c2e` — `GET /api/epics/{taskId}/evidence` and the decision table inline on the plan's Plan tab, with four chips, en + uk. Criterion 5: `TestEpicEvidenceEndpoint`, `DecisionTable.test.tsx`, `Plans.decisionTable.test.tsx`.
- `de6c2c3c` (orchestrator, after review) — `parserVersion` v13 → v14. Without it an already-indexed plan keeps zero evidence rows until some byte of it changes, so criterion 6 could never be checked on this plan.

**Review.** Round 1 FAIL, 1 P1. After the fix, round 2 PASS from an independent code-reviewer (tech-lead run). The orchestrator's later integration adds three things on top of that review: the phase-10 merge resolving run-plan SKILL.md, where phase 10's rule 11 is kept and this phase's rules 12–13 follow it; the parser bump; and a re-pinned golden. These were not re-reviewed.

**Verification** (HEAD `de6c2c3c`, which contains feat/vnt-10 `790fdb8e` and origin/main `be0c39f7`):
- `make build` ok (`swarmery-v0.2.2-118`).
- `go vet` clean; `go test -timeout 30m ./...` all ok; `go test ./internal/wsingest` ok again after the bump; `gofmt` empty.
- vitest `Tests 1262 passed (1262)`. On the first full run, `Plans.reverify.test.tsx` failed once under load; it passed when run alone twice and in the full re-run.
- `npm run build` ✓; biome lint clean.
- scan-flavor `✓ clean`; validate-agent-refs `checked=26 problems=0`; check-coverage `problems=0`; apply-counts `--check` exit 0.
- Migrations: 1 added, all above 0131. Plugin versions consistent.
- scripts/tests: all pass except the `mods-ci` baseline (3/1). It fails identically on a clean origin/main.

**Open.**
- Criterion 6 needs the deployed daemon to re-index this plan; see below.
- Phase 12 doc criterion 6 assumes a machine-shaped `## Decisions` section. This plan's README keeps D1–D42 in a table without that heading, so the D-n rows may come back empty. If they do, add the section and re-scan.

**Blocked calls:** the subagent guard refused direct edits of workspace phase docs, so ticks and reports were applied by helpers. **Delegation cost:** tech-lead plus executors and reviewers, plus a duplicate daemon run of the whole phase. **What would have made this cheaper:** not letting the daemon auto-start phases 10 and 12 while an interactive orchestrator was already building them.

**Orchestrator re-verification (2026-10-23, close-out session).** The rest of Implementation Details, the agent prompt, Dependencies, Acceptance Criteria, Notes and Forecast had been destroyed by a first-match edit on "## Completion Report". They were restored from the pre-run brief (backup in `.backups/2026-10-23T16-00-00Z-pre-restore/`). Criteria 1–5 were re-ticked after an independent verification-agent run at `de6c2c3c`. All of these passed: `TestScanEvidence`, `TestApplyEvidenceFromReport`, `TestApplyEvidenceFromPlanRoundBlock`, `TestApplyPlanReview`, `TestParseReviewPlanDriftAliases`, `TestMigrate0132DecisionEvidence`, the 3 plan-review tests, `TestPhasePRBodyIDSections`/`Golden`, `TestEpicEvidenceEndpoint`, `DecisionTable.test.tsx` 6/6 and `Plans.decisionTable.test.tsx` 2/2. Gates: scan-flavor clean, apply-counts exit 0, check-coverage problems=0, validate-agent-refs problems=0. scripts/tests: 59/60 pass; the one failure is the mods-ci baseline, and this branch touches no mods path. Core and marketplace are both 3.26.0. Criterion 6 stays open: it needs the installed daemon. `[LAND]` stays open: PR #662 is not merged.

### Close-out 2026-10-25
- [LAND]: PR #662 merged 2026-10-23T17:09Z.
- Evidence table on epic 705: the README had no machine-shaped `## Decisions` section, so the D-rows were empty (as noted above). I backfilled 42 `- **D-n** (cheap, decided|recommended) — …` lines from the D1–D42 table; cost is a placeholder, because the interview recorded none. After the rescan, `GET /api/epics/705/evidence` → rows D:42, SC:21; counts `{evidence: 3, remaining: 60, notImplemented: 0, notVerified: 0}`.
- Follow-up: "remaining" is high because most SC rows carry no evidence links yet. The chips report this honestly; it does not block.
