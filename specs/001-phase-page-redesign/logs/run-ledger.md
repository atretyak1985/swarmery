# Run ledger — plan 1280 (001-phase-page-redesign)

## 2026-12-18 orchestrate run (route D, autopilot on), started 07:53Z

| Phase | State | Run outcome | Gates | PR | Branch deleted |
|---|---|---|---|---|---|
| 1 — Pipeline strip (116480) | pr_open, 5/6 (only `[LAND]` open) | partial (07:54–08:17Z) | TDD pass · review R1 PASS (complete, 0 findings) · verify pass | https://github.com/atretyak1985/swarmery/pull/1011 — **merge conflict (DIRTY), no CI ran** | no (unmerged) |
| 2 — Tabs + Overview (116481) | waiting | — | POST run → 409 `deps-unmet` [1] | — | — |
| 3–6 | waiting on 2 | — | — | — | — |
| 7 — Quality gate | waiting on 3–6 (also has a [MANUAL] box) | — | — | — | — |

Autopilot answers: none (no decision was raised).

Blocker: PR 1007 (`e1ab20d8`, "slims the running state") merged into main at 08:17Z while Phase 1 ran (cut from `6f8806f5`). It edits the same files: `PhaseStateBlock.tsx`, `PhaseStateBlock.test.tsx`, `PhaseDetailPanel.tsx`, `locales/{en,uk}/plans.po`. Not returned through the API, because the local `refs/heads/swarm/phase-116480` no longer exists (only `origin/…`) and local `main` is stale at `e5fbf5da`. A returned run would be cut from stale main without the PR's work.

## 2026-12-18 orchestrate run #2 (route D, autopilot on), started 08:58Z

- Phase 1: merged (#1011); DELETE branch → `deleted:false` (already gone).
- Phase 2 (116481): POST run → running, session b32fc992 (09:0xZ).
- Phase 2 run 1 ended 10:14Z `partial` 5/7 ("adopted after daemon restart; not continued"), so no TDD, verify or review verdict. Commits b2adf9b6 (tests) and f55c3512. Open: the rg criterion, whose remaining hits are the pre-existing PlanDetailTab/PhaseRunHow `'plain'` and the run's own OverviewLang. Biome's error at colors.ts:75 is also on main (I checked).
- Phase 2 returned once (round 2, session 532ea354): rename its own OverviewLang; on the pre-existing literals, raise a criterion-impossible stop (narrow-criterion / rename-unrelated).
- Phase 2 round 2 ended 10:27Z `blocked` (criterion-impossible, 4/7). It honestly unticked the gate box because of the pre-existing biome error.
- AUTOPILOT: phase 2 (116481), D-1 → `narrow-criterion`. Why: the remaining rg hits are pre-existing PlanDetailTab/PhaseRunHow `'plain'`, which I confirmed on main and which are not PhaseTab slugs, so the D-3/SC-2 intent holds. The note also tells the run to fix the main-branch biome error at colors.ts:75 (one line, no behaviour change) so the gate box can pass honestly. Rerun f5c20681 started by the daemon.
- Phase 2 round 3 (D-1 rerun f5c20681) → 6/7. The daemon's TDD fix rounds b157bd7b (frozen) and c44a7297 (churn) followed. c44a7297 added a `**TDD allow:**` row, but the check ran before it was ingested, so D-2 (tdd) was raised. D-2's only autopilot-allowed option is `relaunch`, which discards every commit; `accept` and `tdd-off` are refused. NOT answered; left open.
- Phase 2 daemon review R1 FAIL (complete): R1-1, PhaseDetailPanel.tsx:439 drops `onDocChanged()`. The verify that started 11:46Z never concluded: the host kept maintenance-sleeping on battery, with load up to 78.
- Phase 2 returned (route D, review FAIL → return once) at 16:58Z, session 5ab87af4: fix R1-1, plus a complete comma-safe `TDD allow` row and restoring renamed tests. Two earlier return attempts were refused (409 phase-running, then no-free-run-slot).
- Phase 2 fix run 5ab87af4 ended 17:08Z: R1-1 fixed with a regression test (first failing, then green); the `TDD allow` row now lists 5 files with comma-free reasons, ingested as `tdd_allow` = 5 paths. Review R2 **PASS**; verify **pass** (17:12Z). The TDD check ran again at settle before the new row was ingested, so it failed on the next file (`PhaseDetailPanel.runs.test.tsx:234`, already in the allow list) and D-2 was refreshed. tddVerdict is still `fail`.
- D-2 (tdd): autopilot may only `relaunch` (discards every commit); `accept` and `tdd-off` are refused for autopilot and `other` is not allowed. Left open, so phase 2 is HELD for the operator. Not landed, so no PR was opened.

### Summary at end of run #2 (17:20Z)

| Phase | State | Run outcome | Gates | PR | Branch deleted |
|---|---|---|---|---|---|
| 1 (116480) | complete, merged | partial | TDD pass · R1 PASS · verify pass | #1011 merged | daemon says already gone |
| 2 (116481) | HELD on D-2 (tdd), 6/7 (only [LAND] open) | noop (fix round) | TDD **fail**, stale: the allow row was ingested after the check · R1 FAIL → R2 PASS · verify pass | not landed | no |
| 3–6 | waiting on 2 | — | — | — | — |
| 7 | waiting on 3–6 (has a [MANUAL] box) | — | — | — | — |

Autopilot answers: phase 2 D-1 → narrow-criterion (see above). D-2 not answered.

## 2026-12-18 orchestrate run #3 (route D, autopilot on), started 19:01Z

- Phase 2: merged (#1013, after the operator resolved D-2); DELETE branch → `deleted:false` (already gone).
- 19:02Z started phases 3 (a68aeba9), 4 (e0b1de29), 5 (617cb9f7) and 6 (55e7ab76) in parallel.
- 19:02–19:04Z phases 3, 4 and 6 ended `blocked` (criterion-impossible): their branches were cut from local `22c272d5`, on top of `84393db0`, one minute after phase 2's merge `8e10c54a` (#1013, 19:00:24Z), so phase 2's tab files are missing. Phase 5 (617cb9f7) carries on on the same stale base (backend part first).
- AUTOPILOT: phase 3 (116482), D-3 → `other`. Why: phase 2 did land, so the stop is about the run's base, not the plan. The note tells the run to `git fetch origin main && git merge origin/main` (no reset or rebase), check that 8e10c54a is an ancestor, then do phase 3 as written. Rerun 8a9e5a28.
- AUTOPILOT: phase 6 (116485), D-4 → `other`. Same reason and instruction. Rerun 79cc8d7a.
- AUTOPILOT: phase 4 (116483), D-5 → `other`. Same reason and instruction, plus: do not redo phase 2 plumbing (the refused `bundle-phase-2-prereqs` is not what this asks). Rerun e5e5e922.
- ~21:50Z phase 3 (116482) settled at 5/6 (only [LAND] open): review R1 PASS (complete, 0 findings), verify still running. TDD **fail** (churn): `PhaseDetailPanel.runs.test.tsx:234` "the runs count opens the Review tab…" counts as deleted. That test was renamed by phase 2 (#1013), and this run merged it from origin/main; the run's pinned start point `22c272d5` predates phase 2, so the churn check flags phase 2's renames. D-6 (tdd) is NOT answered: autopilot may only use `rerun-check` (same doc → same failure) or `relaunch` (discards reviewed work and recuts from local `main`, still stale at `84393db0` → same stop). `accept`/`tdd-off` are refused (they waive a gate). HELD.
- ~21:50Z phase 4 (116483) stopped at 4/5, criterion-impossible (D-7): the same churn false positive, `Plans.deepLink.test.tsx:357` "/phase/<seq> alone is Story", renamed by phase 2. D-7 is NOT answered: `clear-churn-flag` would waive the TDD gate, and `add-tdd-allow` was refused, so any `other` instruction to the same effect is off-limits. HELD.
- Phase 3: the operator resolved D-6; landed and merged as #1014 (21:53Z), verify pass, 6/6. Branch DELETE requested.
- Phase 6 (116485): 5/5, PR #1015 opened (not by this orchestrator), verify running. D-8 (tdd) is the same phase-2 rename churn false positive (`PhaseDetailPanel.runs.test.tsx:234`). NOT answered by autopilot, for the same reason as D-6. Left for the operator.
- Phase 6: the operator resolved D-8; merged as #1015, verify pass. Branch DELETE → `deleted:false` (already gone).
- Phase 5 (116484) run ~22:00Z: 6/7, TDD pass, review R1 **FAIL** (complete): R1-1, PhaseDetailPanel.tsx:519, forecast columns and lints are lost when surprise is null; R1-2, PhaseForecastTab.tsx:126, `files.reason` is never shown and fetch errors are silent. Verify inconclusive (interrupted by a daemon restart). Returned once (round 2, session 05dcfcb1) with both findings, plus: merge origin/main (phases 2/3/6) onto the five-tab structure before fixing. The branch was cut before phase 2.
- Phase 4 still HELD on D-7 (the operator's call; same churn false positive the operator cleared for D-6 and D-8).
- Phase 4: the operator resolved D-7; merged as #1017 (5/5, completionState `unverified`: verify never ran). Branch DELETE requested.
- Phase 5 round 2 (05dcfcb1): R2 **PASS** (complete, resolves R1-1 and R1-2), TDD pass, verify pass, 6/7 (only [LAND]). PR **#1019** is open (not opened by this orchestrator). CI `validate` **FAILS** on "Counts are current": the new `/files` route makes 322 REST routes, and site/index.html and site/uk/index.html still say 321. Fix: `bash scripts/docgen/apply-counts.sh` on the branch, then commit. Main CI is green (43c9f255), so the drift comes from this phase. Not returned: phase 5 already had its one return (no third round).
- Phase 7: POST run → 409 `deps-unmet` [4, 5]. Phase 4 is merged but `unverified` (verify never ran) with TDD `fail` still recorded; phase 5 is not merged. Requested phase 4 "Verify again" (POST …/verify).
- Phase 4 re-verify → **pass**. The only blocker left is TDD `fail` (the same phase-2 rename churn false positive) with no open decision. That is the operator's call: accept the TDD verdict, as was done for phases 3 and 6.

### Summary at end of run #3 (2026-12-19)

| Phase | State | Run outcome | Gates | PR | Branch deleted |
|---|---|---|---|---|---|
| 1 (116480) | complete, merged | partial | TDD pass · R1 PASS · verify pass | #1011 merged | yes (already gone) |
| 2 (116481) | complete, merged | noop | R2 PASS · verify pass · D-2 by the operator | #1013 merged | yes (already gone) |
| 3 (116482) | complete, merged | noop | R1 PASS · verify pass · TDD churn false positive (D-6, decided by the operator) | #1014 merged | yes (already gone) |
| 4 (116483) | merged, completion **unverified → TDD fail** | noop | verify pass (re-verified) · TDD fail (phase-2 rename churn) · D-7 decided by the operator | #1017 merged | yes (already gone) |
| 5 (116484) | 6/7, only [LAND] | noop (round 2) | R1 FAIL → R2 PASS · TDD pass · verify pass | #1019 **open, CI `validate` red** (REST route count 321→322, run apply-counts.sh) | no (unmerged) |
| 6 (116485) | complete, merged | noop | verify pass · D-8 decided by the operator | #1015 merged | yes (already gone) |
| 7 (116486) | waiting on 4 and 5 (`deps-unmet`) | — | — | — | — |

Autopilot answers this run: D-3, D-4, D-5 → `other` (merge origin/main; the base predated phase 2). D-6, D-7, D-8 were left for the operator (only gate waivers or commit-discarding options fit).

### Run #4 (2026-12-19, phase 7 only)

- Phase 7 (116486): POST run → 409 `deps-unmet` [4]. Phases 3, 5 and 6 are complete and merged (5 merged as #1019). Phase 4 (116483) is merged (#1017) with verify pass, but completionState is `unverified` because its recorded TDD verdict is `fail` (the same phase-2 rename churn false positive the operator accepted for phases 3 and 6). There is no open decision. Not started; dependencies are not mine to touch in this run. PLAN BLOCKED at phase 7.

### Run #5 (2026-12-19, phase 7 only)

- Phase 7 (116486): POST run → 409 `deps-unmet` [4]. Nothing changed since run #4. Phase 4 (116483) is merged (#1017) with verify pass, but completionState is still `unverified` because of its recorded TDD verdict `fail` (the phase-2 rename churn false positive). It has no open decision. Phases 1, 2, 3, 5 and 6 are complete and merged. Phase 7 was not started. The operator has to accept phase 4's TDD verdict, as they did for phases 3 and 6.
- Phase 7 (116486) run #6: POST run → 200, running (session b814c2a8), at 2026-12-19T20:10:29Z.
- Phase 7 run #6 settled ~20:30Z: outcome `partial`, 5/7 (only [MANUAL] and [LAND] left), verify **pass**, review off, decisionHold none. Its own work is one commit, f4a1c0c3 (`tools/swarmery/docs/landing.md`, +8/−6: Review tab → Runs/Criteria tab). Landed with `land pr` → **PR #1022** (pr_open).
- PR #1022 is **DIRTY** (conflicts with main) and has no CI. The run branch was cut from the old local branch `fix/tdd-allow-recheck`, not from main: the PR carries 22c272d5, e73981ec and 37aec7b3 (already squash-merged into main as #1016) and touches 9 `internal/phaserun/*.go` files. Compare main...swarm/phase-116486: diverged, ahead 4, behind 8, merge-base 8e10c54a. The 8 missing commits include **phases 3, 4, 5 and 6** (195ee724, 8cd95a93, 43c9f255, 70dab3f7). So phase 7's gate output and its verify pass were measured on a tree WITHOUT the new tabs, and they do not prove SC-8 for this plan. Not returned: a return rebuilds from an unpredictable base, and fixing the conflicts in phaserun/*.go is outside phase 7's scope. Operator: close #1022, or reset `swarm/phase-116486` to origin/main + cherry-pick f4a1c0c3, then re-run the phase 7 gates (or relaunch phase 7 on a fresh branch from origin/main; main's 9e8a54ef "fetches the default branch when the base lacks it" should prevent a repeat once the daemon runs it). Branch not deleted (unmerged).

### Run #6 (2026-12-19, phase 8 only)

- Phase 8 (118092): POST run → 200, running (session 3d6f415d), at ~20:55Z. Phase 7 merged (#1022); dependency satisfied.
- Phase 8 run settled ~21:11Z: outcome `noop` (runError "1 [LAND] criteria left for landing"), 4/5 ticked, branch tip 3711ce4a. Review and verify not run yet (reviewBlocks 0, verifyVerdict null). TDD verdict `fail` (churn: PhaseDetailPanel.runs.test.tsx:235 "the runs count opens the Runs tab…" deleted, plus 7 changed lines in Plans.*.test.tsx, PhasePanel.test.tsx and cmd/swarmery/stored_switch_test.go, none of which are phase 8's files).
- Guard stop **D-10** (kind guard): protectedChanged = `tools/swarmery/internal/store/migrations/0155_plan_prs.sql`, guard base 37aec7b3. This is base drift, not phase 8's work. 0155 reached main in e86921f4 (#1018, another plan, 2026-12-19T19:40Z). The run was cut from the primary checkout's branch `fix/tdd-allow-recheck` (= 37aec7b3, already squash-merged as #1016; compare main...37aec7b3 is ahead 3, behind 9; local `main` is stale at 84393db0, origin main is f3262e7a). The executor then merged origin/main as its prompt says, which brought in 0155 and the other test changes the churn check lists. Phase 7 had the same cause.
- Autopilot: D-10 left OPEN. Allowed = `reject` only (`allow-add-to-scope` refused: "only the operator opens a protected path"; no `other`). Reject discards a run that ticked 4/5, and the next run would be cut from the same stale checkout branch, giving the same false positive. No allowed answer fits. Not landed: the branch would carry the 3 foreign commits 22c272d5, e73981ec and 37aec7b3, like PR #1022.
- Operator: (1) switch the primary checkout to an up-to-date `main` (`git checkout main && git pull`), so later runs are not cut from fix/tdd-allow-recheck; (2) answer D-10: `allow-add-to-scope` keeps the branch (0155 is main's own file), then accept the TDD churn as a base-drift false positive (as for phases 3, 4 and 6) and let review and verify run before `land pr`; or `reject` to relaunch phase 8 on a fresh branch from the updated main. Branch swarm/phase-118092 not deleted (unmerged).
