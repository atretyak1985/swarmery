# Phase 9 — review-incomplete + second round
Status: Done
**Covers:** SC-10, SC-21
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/vnt-9-second-round` · **Depends on:** 7 · **Estimate:** M (1–2 days)
**Verify:** normal
**Review:** on
**Model:** opus
**Effort:** high

## Goal

A review that stopped early is «incomplete», never «passed» (D20), and the fix round is followed by a second review that looks only at the findings, `scope_left` and the new diff (D42). `review-incomplete` = `reviewer-timed-out` ∪ `reviewer-produced-no-verdict` ∪ block missing/unparsable ∪ `complete: false` ∪ PASS without a block. At most two automatic rounds; an incomplete or still-failing review opens a `phase_decision` «repeat review / accept as is» (source `review`) and the phase cannot reach done until the operator answers. The interactive `core:run-plan` skill applies the same rules and sets `complete: false` when its reviewer subagent was resumed after a turn limit. Closes wave 2: `### Post material` (Devinarayanan, Ulin, Millan).

## Files to Create

- `tools/swarmery/internal/phaserun/incomplete.go`, `incomplete_test.go` — `ClassifyReview(out reviewOutcome, blocks []mdfence.Review) (class string, incomplete bool)`; new class constant `ClassReviewIncomplete = "review-incomplete"` with sub-reason in detail.
- `tools/swarmery/internal/phaserun/round2.go`, `round2_test.go` — builds the round-2 brief: findings of round 1 (from `review_findings`), `scope_left`, and `git diff <tree_after_r1>..<tree_now>`; the reviewer must output `round: 2` with `resolves: [ids]`; a finding of round 1 neither in `resolves` nor re-reported is a `plan-conformance` finding «unaddressed F<id>» added by the daemon, not the model.
- `tools/swarmery/testdata/fixtures/review-rounds/{partial-fix.md, full-fix.md, timeout.md, pass-no-block.md}`.

## Files to Modify

- `tools/swarmery/internal/phaserun/review.go` — after `recordReview`: classify; on `review-incomplete` → phase_decisions row (source `review`, options `repeat-review` / `accept-as-is`) + needs-you `phase_decision`; on FAIL with `fix_round == 0` → fix re-run as today; after the fix run → round-2 review with the round-2 brief; on FAIL/incomplete after round 2 → phase_decision; `setReviewFixRound` bounded at 2.
- `tools/swarmery/internal/phasegate/phasegate.go` — a phase with an open `review` decision or whose latest review block is incomplete does not complete (`review-incomplete` hold with the reason).
- `tools/swarmery/internal/phaserun/service.go` — answering `repeat-review` queues a fresh review round (counts as manual, not automatic); `accept-as-is` writes `D-n` and clears the hold.
- `tools/swarmery/internal/wsingest/review_blocks.go` — `resolved_by` filled from round-2 `resolves`.
- `plugins/core/skills/run-plan/SKILL.md` — round-2 brief rule; `complete: false` on resumed reviewer; at most 2 automatic rounds; hand over to the operator with the same two options; cite the daemon API when present.
- `plugins/core/agents/code-reviewer.md` — round 2 contract (`round: 2`, `resolves`, only the given findings + new diff).
- `tools/swarmery/web/src/pages/plans/*` — Review tab shows rounds, «incomplete» badge, and the `phase_decision` actions inline.
- `plugins/core/.claude-plugin/plugin.json`, `.claude-plugin/marketplace.json` — bump.

## Implementation Details

- Classification order: timed-out → no-verdict → no block / unparsable → `complete:false` → PASS-without-block (all `incomplete`); otherwise verdict from the block (`ParseVerdict` must agree with the block's `verdict`; disagreement → incomplete, detail `verdict-mismatch`).
- Round-2 diff base: `phase_reviews.tree_after` of round 1; if missing → full diff and detail `round2-full-diff`.
- Legacy docs (D21) are excluded from the incomplete rule.
- The phase_decision for `review` reuses phase 4's needs-you kind and endpoint; `D-n` continues the sequence from phase 2.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery — isolated worktree, branch feat/vnt-9-second-round from main (phase 7 merged; rebase on phase 4's needs-you kind). Go module tools/swarmery; web in tools/swarmery/web. Paths relative to the worktree root.

Read first: CLAUDE.md; tools/swarmery/internal/phaserun/{review.go,review_test.go,service.go,reverify.go}; tools/swarmery/internal/verify (ParseVerdict, VerdictInconclusive); tools/swarmery/internal/phasegate/phasegate.go; tools/swarmery/internal/wsingest/review_blocks.go; tools/swarmery/internal/mdfence/review.go; plugins/core/skills/run-plan/SKILL.md; plugins/core/agents/code-reviewer.md; the Completion Report of /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/09/phase-landing-repo-provider/plan/phase-5-plans-review-ui.md (the real incomplete case).

Tasks:
1. incomplete.go: ClassifyReview with the order in the phase doc; table tests on the review-rounds fixtures and on the existing inconclusive classes (reviewer-timed-out, reviewer-produced-no-verdict, reviewer-mutated-tree stays inconclusive, not incomplete).
2. round2.go: build the round-2 brief (findings from review_findings, scope_left, diff since tree_after of round 1); after the reviewer returns, add daemon-generated "unaddressed F<id>" findings for round-1 findings neither resolved nor re-reported; tests: partial-fix.md → FAIL with an unaddressed finding; full-fix.md → PASS.
3. review.go/service.go: wire classification, the bound of 2 automatic rounds, the phase_decision (source review, options repeat-review / accept-as-is) on incomplete or still-failing; answering repeat-review queues one more review; accept-as-is appends D-n and clears the hold.
4. phasegate: review-incomplete hold; tests (incomplete → hold; accepted → no hold; legacy → no hold).
5. wsingest: resolved_by from resolves; test.
6. run-plan/SKILL.md + code-reviewer.md: round-2 contract and the complete:false rule after a resumed subagent; bump core plugin.json + marketplace metadata.version.
7. Web: Review tab rounds + incomplete badge + decision actions inline (centre column, never a drawer); uk+en; vitest.
8. Completion Report: include `### Post material` — 3–5 facts/quotes (the reference plan's phase 5 partial review, how many rounds the daemon now bounds, what the unaddressed-finding rule caught in tests), what worked / what did not, authors: Shivanath Devinarayanan, Michael Ulin, Johannes Millan.

Verify:
- cd tools/swarmery && go test ./internal/phaserun/... ./internal/phasegate/... ./internal/wsingest/... ./internal/api/... -timeout 30m
- cd tools/swarmery/web && npm run build
- cd tools/swarmery/web && npm test
- bash scripts/validate-agent-refs.sh
- cd tools/swarmery && make build

TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy in your root) and flip the matching Acceptance Criteria box immediately, one edit per task. Write a `kind: posterior` Forecast block before your first code edit. When the last executable box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines) including ### Post material.

Report back with commits, test output, core version. End with PHASE DONE or PHASE BLOCKED: <reason>.
```

## Dependencies

Phase 7 (blocks + findings); phase 4's `phase_decision` kind (merged earlier on the critical path).

## Acceptance Criteria

- [x] `ClassifyReview` tests: timeout, no verdict, missing block, unparsable block, `complete:false`, PASS without block → `review-incomplete`; mutated tree stays inconclusive; verdict mismatch → incomplete
- [x] round-2 brief contains only round-1 findings + `scope_left` + the diff since `tree_after`; `partial-fix.md` ends FAIL with a daemon-added «unaddressed F<id>»; `full-fix.md` ends PASS (tests)
- [x] automatic rounds bounded at 2; third review only via `repeat-review` answer (service test)
- [x] incomplete or still-failing review creates a `phase_decisions` row (source `review`) and a needs-you item; phasegate holds until answered; `accept-as-is` appends `D-n` and clears the hold (tests)
- [x] `resolved_by` filled in `review_findings` from round-2 `resolves` (test)
- [x] run-plan skill and code-reviewer.md carry the round-2 and `complete:false` rules; core version bumped
- [x] Review tab shows rounds, incomplete badge and decision actions inline; `npm test` + `npm run build` + `make build` green
- [x] Completion Report contains `### Post material` with the three credited authors
- [x] [LAND] PR for feat/vnt-9-second-round merged into main

## Notes

- `reviewer-mutated-tree` remains INCONCLUSIVE (the reviewer broke the contract, not ran out of scope).
- Phases 10 and 12 rebase on this branch (shared `review.go`, `needs_you.go`).

## Forecast

```yaml
kind: prior
written_at: 2026-10-21T20:30:00Z
areas: [tools/swarmery/internal/phaserun, tools/swarmery/internal/phasegate, tools/swarmery/internal/wsingest, plugins/core/skills/run-plan, plugins/core/agents, tools/swarmery/web/src/pages/plans]
files: [tools/swarmery/internal/phaserun/review.go, tools/swarmery/internal/phaserun/incomplete.go, tools/swarmery/internal/phaserun/round2.go, tools/swarmery/internal/phasegate/phasegate.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["existing review_test golden outputs change broadly", "round-2 diff base missing on reverified phases"]
confidence: 0.6
```

```yaml
kind: posterior
written_at: 2026-10-22T18:45:00Z
areas: [tools/swarmery/internal/phaserun, tools/swarmery/internal/phasegate, tools/swarmery/internal/api, tools/swarmery/internal/phasediag, tools/swarmery/internal/wsingest, plugins/core/skills/run-plan, plugins/core/agents, tools/swarmery/web/src/pages/plans]
files: [tools/swarmery/internal/phaserun/incomplete.go, tools/swarmery/internal/phaserun/round2.go, tools/swarmery/internal/phaserun/review.go, tools/swarmery/internal/phasegate/phasegate.go, tools/swarmery/internal/api/epics.go, tools/swarmery/internal/wsingest/review_blocks.go]
size_band: M
duration_band: 90m-4h
outcome: partial
risks: ["phase 4's needs-you phase_decision kind/endpoint and phase 2's phase_decisions table (branch swarm/phase-42797) are NOT in this stack — the decision row, repeat-review/accept-as-is answering and D-n cannot be wired here", "prose-only FAIL now classifies as review-incomplete, so existing fix-re-run tests change", "round-2 diff base is a worktree fingerprint, not always a resolvable tree"]
confidence: 0.55
```

## Completion Report

**Outcome: done.** Every executable criterion is met; only `[LAND]` stays open. The first run stopped short because phase 4's needs-you `phase_decision` kind was on no branch. On the continuation, `swarm/phase-42799` carried phase 4, which itself merges phase 2's `phase_decisions`, so it was merged into this branch (the phase prompt's "rebase on phase 4's needs-you kind"). The review decision was then built on it.

**Shipped (branch `swarm/phase-42804`, stacked on phase 7 `swarm/phase-42802`, now also containing `swarm/phase-42799`):**
- `fa5c0d1c` — `internal/phaserun/incomplete.go`: `ClassifyReview` + `ClassReviewIncomplete`. Checks run in this order: timed-out, no-verdict, unparsable, no-block, complete-false, pass-without-block, verdict-mismatch. `reviewer-mutated-tree`, `did-not-start` and `could-not-conclude` stay INCONCLUSIVE.
- `fa5c0d1c` — `round2.go`: the round-2 brief carries only round 1's open findings (from `review_findings`, falling back to the doc), round 1's `scope_left`, and `git diff <tree_after r1> <tree now>`; when that base is unknown it carries the full diff, marked `round2-full-diff`. The daemon adds an `R<n>-U<k>` plan-conformance finding «unaddressed <id>» for each round-1 finding round 2 neither resolves nor re-reports.
- `fa5c0d1c` — `review.go` `reviewCycle`: every incomplete round is written as a `complete: false` block with its reason. At most 2 automatic rounds, then `handOverReview`. `AdmitRepeatReview` is the manual round 3, reusing the reverify run-branch admission (`admitOnRunBranch`). Fixtures: `testdata/fixtures/review-rounds/{partial-fix,full-fix,timeout,pass-no-block}.md`.
- `4dd6ff79` — phasegate `ReviewHold` / `ReviewHoldSQL` (latest numbered `review_blocks` round), wired into all four gate callers. The payload gains `reviewHold`.
- `8d22dfcb` — run-plan rule 9 and the round-2 / incomplete-is-never-passed text in `code-reviewer.md`. **core 3.17.0 → 3.20.0**, skipping 3.18.0 and 3.19.0, which in-flight branches claim. The merge resolved 3.19.0 vs 3.20.0 to 3.20.0.
- `3ca00beb` — Review tab: «review incomplete» badge, hold banner, round count (en + uk).
- `f488abaf` — merge of phase 4, plus the review decision built on it:
  - `store.UpsertReviewDecision` (source `review`, one open per phase, next `D-n`), raised by `handOverReview` by default.
  - `phaserun.AnswerReviewDecision` appends `- **D-n** (review) — … → accept as is | repeat the review` to the doc's `## Decisions`.
  - `POST …/decisions/{id}` dispatches review decisions. repeat-review is admitted before the answer is recorded (`AdmitRepeatReviewAbortable`), so a refused review leaves the decision open.
  - needs-you lists review decisions («Repeat the review» / «Accept as is»), and the payload carries `reviewDecision`.
  - phasegate gains `ReviewDecisionOpen` (an open decision holds the phase) and `ReviewAccepted` (accept-as-is lifts the hold), read via `ReviewDecisionSQL` in all four callers.
  - Review tab: `ReviewDecisionActions` inline (no drawer).
  - Merge resolution: `GuardResult` is threaded through `reviewCycle` (round 2 included); wsingest `parserVersion` goes to v12, because both branches had claimed v11.

**Verification (final tree):**
- `go test ./internal/phaserun/... ./internal/phasegate/... ./internal/store/... ./internal/wsingest/... ./internal/phasediag/... -timeout 30m`: all `ok` (phaserun 632s, phasegate 7.5s, store 166s, wsingest 120s, phasediag 89s).
- `go test ./internal/api/... -timeout 30m`: `ok` (1373s, exit 0).
- `cd web && npm run build`: ✓ built.
- `npm test` (with `--experimental.fsModuleCachePath` set to a private dir, see Found): 112/112 files, 1173/1173 tests.
- `make build`: ok (`swarmery-v0.2.2-87-gf488abaf`).
- `scripts/validate-agent-refs.sh`: `checked=26 problems=0`. `scan-flavor.sh`: ✓ clean.
- New tests:
  - phaserun: ClassifyReview (10 cases); the Round2* set; Unaddressed; ReviewProseFailIsIncomplete; ThirdRoundOnlyViaRepeatReview; AdmitRepeatReviewRefusals; DepSatisfiedHeldByAnIncompleteReview; ReviewDecisionRaisedHeldAndAccepted; ReviewDecisionAcceptLiftsIncompleteHold.
  - phasegate: ReviewIncompleteHold; ReviewDecisionOpenHolds.
  - wsingest: Round2ResolvesFillResolvedBy; RenderReviewBlockIncomplete.
  - api: EpicPayloadCarriesReviewHold; ReviewDecisionNeedsYouAndAnswer; EpicPayloadReviewDecisionHoldsUntilAccepted.
  - web: ReviewFindings (hold, inline accept, refused repeat).

**Found:**
- The 14 i18n test failures in the first run were **not** environmental, and not caused by this phase's code. Vitest 5's filesystem module cache lives at `web/node_modules/.vitest-cache`, i.e. inside the main checkout's lent `node_modules`, shared by every worktree. A bare `npx vitest` that ran before `lingui compile` in this fresh worktree cached `src/i18n/index.ts` with an empty catalog map. That entry is keyed by path + content, so `touch` does not refresh it.
  - Proof: the same tests pass at `f1fc4e6d` and `3ca00beb` in a throwaway worktree, and pass here with the cache disabled.
  - I did not clear the shared cache. This worktree path stays poisoned until that cache is cleared; other paths are unaffected.
- Phase 4's `TestReviewPromptStartsWithTheGuardSummary` used a prose-only PASS, which D20 now reads as incomplete. It now uses a block-carrying PASS.
- `Plans.reverify.test.tsx` "Verify again … in flight" failed once under load and passed 10/10 on its own.

**Deviations:**
- `wsingest/review_blocks.go` needed no change: phase 7 already derives `resolved_by` from `resolves` (a test for round 2 was added).
- The repeat review is a full review, not the round-2 brief.
- The merge commit also carries the review-decision feature, because the two touch the same files.

**Blocked calls:** none denied.
**Delegation cost:** none — no subagents dispatched.
**What would have made this cheaper:** stacking phase 9 on the phase 4 branch from the start; that would have saved the blocked first run and the hand-resolved merge.

### Post material
- The reference case (phase 5 of the phase-landing-repo-provider plan) was a review that covered only part of its scope, yet read like a finished one. Its Completion Report sits outside this run's root, so it was not re-read here; the Review-tab fixtures model it as a round whose `scope_left` names unread areas.
- "A review that stopped early is incomplete, never passed": seven ways a reviewer can come back early (timeout, no verdict, no or unparsable block, `complete: false`, PASS without a block, a block/VERDICT mismatch) now land in one class, and none of them starts a fix re-run.
- The daemon now runs at most **2** automatic review rounds per cycle. A third exists only as the operator's «repeat the review» answer (`TestReviewThirdRoundOnlyViaRepeatReview`); «accept as is» becomes a `D-n (review)` line in the phase doc.
- The unaddressed-finding rule caught a reviewer that confirmed one of two fixes and stayed silent on the other. `partial-fix.md` says `VERDICT: PASS` with `resolves: [R1-1]`; the daemon added «unaddressed R1-2» and the round ended FAIL (`TestRound2PartialFixFailsOnAnUnaddressedFinding`).
- What worked: keeping md the truth. An incomplete round is a `complete: false` block, so the gate holds the phase even before any decision exists. What did not: a shared test cache quietly made a green suite look red. A cache that crosses checkouts needs the same isolation as the code.
- Credits: Shivanath Devinarayanan, Michael Ulin, Johannes Millan.

### Where reality diverged
The posterior forecast predicted `partial`, because phase 4 was missing. The continuation found phase 4 on `swarm/phase-42799` and finished the phase, so the outcome is done, at the cost of a merge with 8 conflicted files. Size stayed at M. More time than planned went into the merge and into diagnosing the Vitest cache.
