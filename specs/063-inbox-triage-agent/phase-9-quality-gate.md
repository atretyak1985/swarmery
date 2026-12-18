# Phase 9 — Quality gate + first live run
Status: Done
**Covers:** SC-24, SC-25
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `main` (all phase PRs merged; no feature branch) · **Depends on:** 6, 8 · **Estimate:** 0.5 day, plus the operator's steps

## Goal

Prove the whole plan on merged `main`, deploy it to the live daemon, run the first triage with a small cap to measure cost, then the full run, and confirm with `swarmery triage check` that the Inbox holds only what the run could not decide.

## Files to Create / Files to Modify

- Create `plan/SUMMARY.md` in this plan dir (objective, what shipped per phase, verification results, follow-ups)
- Tick SC-1 … SC-25 in `plan/spec.md` as each is verified, and the Definition of Done in `plan/README.md`
- No source changes. A defect found here goes back to its phase as a fix PR; this phase does not patch code.

## Implementation Details

Automated leg (the executor runs these on a clean worktree of merged `main`):

| # | Check | Command |
|---|---|---|
| 1 | Go build, vet, tests | `make -C <wt>/tools/swarmery test` |
| 2 | Coverage floor 70% (the gate CI enforces) | the coverage step of `.github/workflows/swarmery-ci.yml`, run as written there |
| 3 | Web types, bundle, lint, tests | `npm --prefix <wt>/tools/swarmery/web run build`, `run lint`, `test` |
| 4 | Neutrality (plugins untouched) | `bash <wt>/scripts/scan-flavor.sh` → `✓ clean` |
| 5 | Glossary drift | `go -C <wt>/tools/swarmery test ./internal/docsfs` |
| 6 | Migration ledger | `go -C <wt>/tools/swarmery test ./internal/store -run Migrate` |
| 7 | Seed file | `python3 -m json.tool <wt>/tools/swarmery/config/routines/inbox-triage.json` |
| 8 | No leftover of the old promise | `git -C <wt> grep -n "will not do without you" -- tools/swarmery/web/src docs tools/swarmery/docs` → no match |

Never pipe `make test` through `tail` or `head`: the pipe's exit code hides a failure. Capture to a file and `grep -n '^FAIL' <file>`.

Spec coverage leg: for each SC-1 … SC-24, name the test that proves it (package + test name) in the Completion Report, taken from the phase docs' ticked criteria. An SC with no named test is a finding, not a tick.

Manual leg — every step is the operator's; the executor prepares the commands and reads the results:

1. **[MANUAL] Deploy.** `make -C tools/swarmery install` from a clean checkout of `main` (clean `web/dist/assets` first if the binary has grown; the install swaps the service-managed binary and restarts it). Confirm `curl -s localhost:7777/api/health` reports the new version and the three migrations.
2. **[MANUAL] Accounts.** At least one account must be runnable. If `workco` and `default` are still paused, sign in and press "probe & resume" in the Inbox first — a run on a paused fleet records failures and writes nothing.
3. **[MANUAL] Seed the nightly routine.** `swarmery routine seed --from tools/swarmery/config/routines/inbox-triage.json`, then check it appears on the Routines page with tomorrow's `nextRunAt`.
4. **[MANUAL] Pilot run, 20 items.** `swarmery triage run --kinds classifier --cap 20 --wait`. Record the summary line. Cost per session = cost ÷ items; projected full-run cost = that × the remaining queue (`GET /api/decisions/queue?limit=all`, grouped by session). **Stop and ask the operator if the projection exceeds $25.**
5. **[MANUAL] Spot-check the pilot.** Open the Inbox `handled by agent` tab, read five labels against their sessions, undo any that is wrong. Three or more wrong out of five → stop; the judge prompt goes back to phase 3.
6. **[MANUAL] Full run.** Press `run triage` on the fleet-wide Inbox banner. Watch the progress line reach the total.
7. **Check.** `swarmery triage check --strict-leftovers` → exit 0 (the full run has no cap, so an unexplained queued session is a real miss; the flag makes it fail). Paste its output — the four leftover buckets included. Known limit (phase 6 Completion Report): a session ingested only after the run started, whose decision existed before it, is listed as unexplained although the run could not reach it. If the strict check lists sessions, start one more fleet-wide run and check that run instead; a session that is still unexplained after the second run is a real miss.
8. **[MANUAL] Read the result.** In the Inbox: the classifier tab holds only items showing an agent answer or a skip; lessons, retirements and recommendations carry suggestions; the two account alerts (if still open), approvals and proposals are untouched. On Health → Friction, every group has a state and the tab count equals the untriaged groups.
9. **[MANUAL] Decide on the suggestions.** Accept or override them; this is the operator's judgment and is not part of the gate.

## Copy-paste Agent Prompt

```
You are running phase 9 (quality gate) of the inbox-triage-agent plan in /Volumes/Work/swarmery.
Phases 1-8 are merged on main. You change NO source code in this phase.
Clean worktree of main: git worktree add /Volumes/Work/swarmery-triage-p9 main --detach

READ FIRST: the plan README and spec.md in this plan dir; every phase doc's Acceptance Criteria and Completion
Report; .github/workflows/swarmery-ci.yml (the coverage step); tools/swarmery/Makefile (install target).

TASKS
1. Run the automated leg, checks 1-8 of this doc, in order. Capture make test output to a file in your scratch
   dir and grep it for ^FAIL; never pipe it through tail/head.
2. Spec coverage leg: for SC-1..SC-24 list the proving test (package + name). Tick each SC in spec.md only after
   you have seen that test pass in check 1 or 3.
3. Manual leg: do NOT deploy, seed, or start a run yourself unless the operator tells you to in this session.
   Print the exact commands for steps 1-6, wait for the operator, then run step 7 (swarmery triage check --strict-leftovers) and
   read the results of step 8 through the API:
     curl -s localhost:7777/api/triage/runs?limit=3
     curl -s "localhost:7777/api/triage/verdicts?state=applied,suggested,sample&limit=500"
     curl -s "localhost:7777/api/retro/friction?days=14"
4. Tick SC-25 only when triage check --strict-leftovers exits 0 on the operator's full run.
5. Write plan/SUMMARY.md and tick the README's Definition of Done lines that are true.

STOP AND ASK when: any automated check fails (report it; the fix belongs to its phase); the pilot's projected
full-run cost exceeds $25; three of five spot-checked labels are wrong; no account is runnable.

VERIFY:
  make -C /Volumes/Work/swarmery-triage-p9/tools/swarmery test
  npm --prefix /Volumes/Work/swarmery-triage-p9/tools/swarmery/web run build
  npm --prefix /Volumes/Work/swarmery-triage-p9/tools/swarmery/web test
  bash /Volumes/Work/swarmery-triage-p9/scripts/scan-flavor.sh
  swarmery triage check --strict-leftovers

TICK CONTRACT: flip `Status:` to `In progress`; add a `kind: posterior` block in `## Forecast` before the first edit;
tick each satisfied box in THIS doc right after its verification passes (one edit per task); when the last box is
ticked fill `## Completion Report` (≤50 lines) with the mandatory **Blocked calls**, **Delegation cost**,
**What would have made this cheaper** fields (wording: /Users/dev/.claude/plugins/cache/swarmery/core/3.10.0/skills/workspace-plans/resources/plan-format.md),
each written out even when empty. This is the plan's final phase: also write plan/SUMMARY.md.

REPORT BACK: the output of every check, the pilot's cost per session, the full run's summary line, the
triage check output, and any SC left unticked with the reason.
```

## Dependencies

Phases 6 and 8 merged — and through them every other phase.

## Acceptance Criteria

- [x] `make -C tools/swarmery test` exits 0 on merged `main` with no `^FAIL` line, and the CI coverage step reports ≥ 70%.
- [x] `npm run build`, `npm run lint` and `npm test` exit 0 in `tools/swarmery/web`.
- [x] `bash scripts/scan-flavor.sh` prints `✓ clean`, `go test ./internal/docsfs` passes, and the old header sentence is gone from web sources and guides.
- [x] Each of SC-1 … SC-24 has a named passing test listed in the Completion Report and is ticked in `spec.md`.
- [x] [MANUAL] The daemon runs the merged build and the nightly routine is seeded and enabled on the Routines page.
- [x] [MANUAL] The pilot run (cap 20) completed, its cost per session is recorded, and the spot-check of five labels passed.
- [x] `swarmery triage check --strict-leftovers` exits 0 on the operator's full fleet-wide run, its output is pasted in the Completion Report, and SC-25 is ticked.
- [x] `plan/SUMMARY.md` exists and the README's Definition of Done is ticked where true.

## Notes

Known gap to watch in the pilot (found by the phase 3 review, 2026-10-06): the classifier judge is shown the bare option labels (`partial`, `abandoned`, …) but not the definitions the local model gets (`internal/decide/d2.go:285-298`). If the spot-check in step 5 shows the agent confusing neighbouring labels, add those definitions to `ClassifierSource`'s Instruction (fixed text, not session text) as a fix PR before the full run.

The first full run is where the real cost and the real label quality appear; both numbers go into SUMMARY.md, because the nightly cap (60) and the judge model were chosen without them. A week after this phase, compare `GET /api/triage/audit` (agent vs operator on the audit sample) with the local model's agreement: if the agent is not clearly better than the local model, the agent labels are not worth their tokens and the routine should be disabled.

## Forecast

```yaml
kind: prior
written_at: 2026-10-06T07:10:00Z
areas: [tools/swarmery, tools/swarmery/web, plan]
files: [plan/SUMMARY.md, plan/spec.md, plan/README.md]
size_band: XS
duration_band: 90m-4h
outcome: partial
risks: ["no runnable account for the live run", "pilot cost projection above the stop line", "full make test is slow or flaky on this machine", "operator steps not done in the same session"]
confidence: 0.5
```

```yaml
kind: posterior
written_at: 2026-10-06T20:35:00Z
note: written after the pre-merge dry run (reports/phase-9-dry-run.md) and before the run on merged main d4f5ba24
files: [plan/SUMMARY.md, plan/spec.md, plan/README.md]
size_band: XS
duration_band: 30-90m
outcome: partial
risks: ["the manual leg (deploy, seed, pilot, full run) is the operator's and may not happen in this session", "load-flaky Go tests need a second full run", "local go1.22.3 has no covdata tool for the CI coverage step"]
```

## Completion Report

**What shipped.** No code. Merged `main` d4f5ba24 (phases 1–8, PRs #472 #477 #481 #482 #490 #491 #492 #494, all green on `swarmery-ci`) verified, deployed to the live daemon, and exercised by the first two triage runs. `plan/SUMMARY.md` written; SC-1 … SC-25 ticked in `spec.md`.

**Automated leg on d4f5ba24** (clean detached worktree `/Volumes/Work/swarmery-triage-p9`): `make test` → exit 0, 96 packages ok, no `FAIL`; CI coverage step → `gated coverage (excl. entrypoint & embed): 84.2%` (locally the step exits 1 on `go: no such tool "covdata"` for the test-less `web` package under go1.22.3 — the gate was computed from the profile it wrote; CI runs it unchanged); web `npm run build` built, `npm run lint` 299 files clean, `npm test` 60 files / 761 tests; `scan-flavor.sh` → `✓ clean`; `go test ./internal/docsfs` ok; `./internal/store -run Migrate` ok (0098, 0100, 0101 present); seed file valid JSON; `git grep "will not do without you"` → no match; `apply-counts.sh --check` clean.

**Proving test per SC** (package · test): SC-1 decide·TestLabelQueueHidesSystemSessions · SC-2 store·TestMigrateTruthSourceBackfill, decide·TestRecordGroundTruthSource · SC-3 decide·TestEvalAndSummarySkipAgentLabels · SC-4 triage·TestRunRecordsCountersCostSessions, api·TestTriageAPIRunLifecycle · SC-5 triage·TestRunBusyAndHealStale · SC-6 triage·TestDeniedKindsRejected · SC-7 triage·TestRunJudgeFailureWritesNothing · SC-8 triage·TestClassifierRunLabelsAndRejectsOffList · SC-9 triage·TestClassifierSampleHoldsFive, api·TestTriageAuditCounts · SC-10 api·TestTriageAdvisorSourceInformationalAppliedAndUndone · SC-11 triage·TestUndoExactlyOnceAndSweepOpen, api·TestTriageFrictionNoiseMutesAndUndo · SC-12 triage·TestLessonRunSuggestsOnceThenSweepsStale · SC-13 api·TestTriageAcceptAll, web Inbox "accept all …" · SC-14 api·TestTriageAcceptFixCard · SC-15 api·TestTriageAcceptStaleAndRefusals · SC-16 web Inbox "offers a run …" · SC-17 web TriageBanner progress/summary · SC-18 routines·TestInboxTriageSeedFile · SC-19 api·TestFrictionTriage*, web healthModel triage · SC-20 triage·TestMuteExpiresAfterMuteDays, api·TestFrictionUnmute · SC-21 api·TestTriageFrictionFixableFilesOnce · SC-22 api·TestTriageAgentSourceFilesAndUndo · SC-23 web Inbox "drops the old header sentence", docsfs·TestGlossaryAndConceptsAgree · SC-24 checks above · SC-25 the live audit below. Full table: `reports/phase-9-dry-run.md`.

**Manual leg** (operator: "do steps 1, 3 and 4 yourself", then "labels ok", "start the full run from the CLI"): `make install` → `restarted com.swarmery.daemon on the new binary (0.2.1-176-gd4f5ba24)`, health `migrationVersion: 101`. `routine seed` → `inbox-triage-nightly created (id R-u3uz3o, cron "30 3 * * *", 1 steps)`, enabled. Pilot `triage run --kinds classifier --cap 20 --wait` → `ok · applied 43 · suggested 15 · skipped 0 · failed 0 · $1.15` (2 min 12 s; $0.058/session; projection $11.6 < $25). Spot-check of five sessions: accepted by the operator. Full run `triage run --cap 1000 --wait` → `ok · applied 628 · suggested 46 · skipped 38 · failed 2 · $14.89` (293 items, 31 min).

**`swarmery triage check --strict-leftovers` → exit 0:**
```
triage run 2
  ok       status: ok (want ok)
  ok       applied: run says 628, rows 628 · suggested: 46, rows 46 · skipped: 38, rows 38 · failed: 2, rows 2 · rejected: 0, rows 0
  info     queued sessions covered by this run: 6 · held by an earlier run: 5 · arrived after the run started: 0
  ok       queued sessions unexplained: 0
  info     queue decisions with no session: 0 · whose session is not ingested: 0
```
After the run: classifier queue 659 decisions / 221 sessions → 31 / 11 (two audit samples + one skipped session). Health → Friction: 10 groups, 3 tracked, 3 fix proposed, 2 muted, 2 untriaged. Agents: 4 T2 recommendations. Advisor: 6 dismissed by rule, 31 suggestions open.

**Deviations.** The "full run" was started from the CLI with `--cap 1000`, not from the banner: a run without a cap gets `DefaultCap` 50 (follow-up 1 in SUMMARY.md). The dry run before the merges is in `reports/phase-9-dry-run.md`.

**Where reality diverged.** Forecast XS / partial: the manual leg did happen in the same session on the operator's word, so the phase closed fully; the local toolchain lacked `covdata`.

**Blocked calls.** none.

**Delegation cost.** No executor; the controller ran every check and the live steps itself (about 60 tool calls, three full `make test` runs, two triage runs costing $16.04 in model calls).

**What would have made this cheaper.** Reading `DefaultCap` before promising a one-click full run, and a `covdata`-capable Go toolchain on this machine.
