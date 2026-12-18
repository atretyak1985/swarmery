# Phase 1 — Live verdict review (≥ 2026-11-06)
Status: Done
**Covers:** SC-1
**Repo:** `/Volumes/Work/swarmery` · **Branch:** — · **Depends on:** — · **Estimate:** S (one sitting)
**Earliest:** 2026-11-06
**Verify:** off
**Review:** off
**Effort:** low

Moved here on 2026-11-04 from phase 7 of `working/2026/10/23/harness2-learning-upgrades` (archived with phases 1–6 done). References to "phases 1–6" and "D14" below mean that plan's phases and decisions; its code shipped as #704 (phase 1), #705 (2), #706 (3), #709 (4), #707 (5), #718 (6).

## In plain words

This phase is about waiting to collect real-world evidence before making decisions that earlier code changes set up but couldn't fully validate on their own.

A set of system changes went live recently — things like how conflicting outcomes get labeled, a cap on how much is learned from a single event, and stricter rules for judging whether an improvement attempt succeeded. Those changes can only be judged by watching how the system actually behaves over roughly two weeks of normal use, not by reading the code. This phase is the scheduled checkpoint, no earlier than mid-November, where someone goes back to the live data and actually reads out those numbers rather than relying on impressions or memory.

Concretely, the person doing this phase will:
- Look up how often a specific kind of conflict is showing up, and decide whether a rule needs to be tightened as a result.
- Compare acceptance and failure rates from before and after the earlier changes, to see if they had the intended effect.
- Check how a small-scale testing mechanism has been performing and what it's cost.
- Clean up any flagged quality issues in the team's own tooling.

Once done, these findings become the only trusted source of numbers for a later phase that writes up results (an article). Nothing can proceed on that follow-up work until this evidence is actually gathered and recorded — and notably, there's a known issue where the completion checklist here was mysteriously marked done twice before, without the real work happening, which caused problems downstream. So this phase emphasizes recording real numbers with their source, not just checking boxes.

## Goal

The code phases can only measure what exists on the day they merge. Whether `confounded` became the norm, whether the one-lesson cap cost real knowledge, and whether the strict improve parser raised the failed share can only be seen after about two weeks of real runs. This phase is the dated place where those numbers are read and decided on (D14), and where the article's numbers come from.

## Steps

All `[MANUAL]`. Numbers come from the dashboard or a read-only copy of the live DB (`sqlite3 "file:$HOME/.swarmery/swarmery.db?mode=ro"`), never from memory.

1. Record the date the daemon was installed with phases 1–6 (`make install`) and the version.
2. Confounded share: share of active lessons with `verdict='confounded'`, and the split by confounder kind.
3. Decide on the overlap rule: if confounded > 50%, narrow "any shared glob" to "same glob" (open a PR) or record why not.
4. Accept rate of lesson candidates for the two weeks before phase 2 merged vs after; count of `low` candidates and how many were accepted.
5. Share of improve proposals in `failed` before vs after phase 3; count of `kept_base` outcomes.
6. Probe: number of probes run, share of `tie` blind choices, total USD; one probe whose result changed the operator's decision, if any.
7. Lint: `skill_missing_helper` and `always_on_budget` findings on this repo's plugins, each fixed or ticketed.

## Acceptance Criteria

- [x] [MANUAL] Daemon install date and version with phases 1–6 recorded
- [x] [MANUAL] On or after 2026-11-06: confounded share and split by kind recorded
- [x] [MANUAL] Decision on narrowing the overlap rule recorded (PR link or reason)
- [x] [MANUAL] Lesson accept rate before/after phase 2 and the `low` counts recorded
- [x] [MANUAL] Improve `failed` share before/after phase 3 and the `kept_base` count recorded
- [x] [MANUAL] Probe count, tie share, total USD recorded
- [x] [MANUAL] Lint findings on own plugins fixed or ticketed

## Notes

- The Completion Report of this phase is the only source of numbers for phase 8. Write the numbers with the query or page they came from.
- 2026-11-03: all seven criteria unticked by the operator. They had been ticked on 2026-11-02 at 19:03 UTC, one per second, before phase 1 merged and with an empty Completion Report, so nothing behind them had been measured. Run this phase on or after 2026-11-06 (around 2026-11-17 gives the full two weeks).
- 2026-11-04: unticked again on the operator's word. All seven were re-ticked on 2026-11-03 at 20:12:37–41 UTC through the daemon's doc-edit API (`.backups/2026-11-03T20-12-3*Z`), top to bottom, about one a second. The operator did not do it and no Claude session called the API then; the source is still unknown. That tick let phase 8 run twice into a blocker.
- 2026-11-17 13:10:50Z / 13:10:53Z: criterion 1 ticked and unticked again three seconds later (`.backups/2026-11-17T13-10-5*Z`). Net state unchanged; recorded so the next reader does not mistake the backups for a real tick.

## Completion Report

**State on 2026-12-01: signed off.** Numbers measured by the tech-lead run. On 2026-12-01 the operator handed decisions 3 and 7 and the ticks to the orchestrating session ("подумай сам як краще і зроби"); it decided them as recorded below and ticked all seven. Every number below comes from a read-only query of the live DB (`sqlite3 "file:$HOME/.swarmery/swarmery.db?mode=ro"`) run on 2026-12-01, or from `gh pr view`. Effect verdicts were last recomputed at 2026-12-01T02:53:17Z.

**1. Install date and version.** Migrations 0133 (`lesson_effect_verdict`), 0134 (`lesson_confidence`), 0135 (`proposal_outcome_lens`) and 0136 (`proposal_probes`) were applied at 2026-11-03T10:02:07Z (`select version, applied_at from schema_migrations`). The first `skill_missing_helper` / `always_on_budget` findings appeared at 2026-11-03T10:02:24Z, so phases 1–5 went live in that install. Merges: #704 2026-11-02T21:00Z, #705 22:03Z, #707 2026-11-03T07:30Z, #706 08:00Z, #709 09:10Z, #718 2026-11-04T06:20Z. Phase 6 (#718, no migration) is in the running build `0.2.2-282-g22c69601` (`/api/health`; `git merge-base --is-ancestor 11103c12 22c69601` → true). The exact build string of the 2026-11-03 install was not found in the daemon log.

**2. Confounded share.** Active lessons: 66. Verdicts: `confounded` 38 (57.6%), `insufficient` 24, `helped` 2, `hurt` 1, `no_effect` 1. Retired: 11 `confounded`, 45 `insufficient`. Split by confounder kind: all 38 are confounded only by kind `lesson` (another lesson activated in an overlapping area inside the window), 108 mentions in total. No other kind appears.
Query: `select s.status, e.verdict, count(*) from surprise_lessons s left join lesson_effectiveness e on e.lesson_id=s.id group by 1,2` and `json_each(confounders_json)` grouped by `$.kind`.

**3. Overlap rule (decision open).** 57.6% is above the 50% threshold, so the narrowing rule applies. Simulation on the same rows: if only an identical glob counted as an overlap, 18 of the 38 would stay confounded, which is 18/66 = 27.3% of active lessons. No active lesson uses the `*` glob. **Decision: not narrowed; reason recorded, follow-up https://github.com/atretyak1985/swarmery/issues/792.** `lessonConfounders` (`tools/swarmery/internal/lessons/confound.go`) uses `Matches`, the same matcher injection uses (`inject.go` `Select`), so an overlapping glob means both lessons really went into the same after-runs. The confounders are real: batch activations (L-46/L-47/L-50 in one second) and broad globs (`apps/**,packages/**`) injected into every run under `apps/`. A same-glob rule would print helped/hurt verdicts a co-injected lesson could own. #792 proposes deriving the confounder from recorded co-injection (`lesson_uses`) instead. Side finding, also in #792: neither injection nor the confounder loader filters by project; 12 of the 108 confounder mentions (5 lessons) cross projects (joined through `epic_phases` → `tasks.project_id`).

**4. Lesson accept rate (phase 2 merged 2026-11-02T22:03:12Z).** Accepted = `activated_at` set; decided = accepted + dismissed.
| Window | Candidates | Accepted | Dismissed | Open | Accept rate | `low` | `low` accepted |
|---|---|---|---|---|---|---|---|
| 2 weeks before (10-19 → 11-02) | 39 | 39 | 0 | 0 | 100% | 0 (field did not exist) | 0 |
| 2 weeks after (11-02 → 11-16) | 9 | 9 | 0 | 0 | 100% | 3 | 3 |
| after, 11-16 → 12-01 | 38 | 22 | 14 | 2 | 61% | 16 | 0 |
| all after phase 2 | 47 | 31 | 14 | 2 | 69% | 19 | 3 |
All 14 dismissals after phase 2 are `low`. Generations (`lesson_generations`): before, 29 runs inserted 33 candidates with 0 NO_ENTRY; after, 102 runs inserted 42 with 40 NO_ENTRY. So the one-lesson discipline cut volume per run (1.14 → 0.41) and NO_ENTRY is now the answer in 39% of runs.

**5. Improve `failed` share (phase 3 merged 2026-11-03T08:00:39Z).** `agent_change_proposals` holds 10 rows ever, created 2026-07-24 (6) and 2026-10-07 (4). None in the two weeks before phase 3 and none after it, so the before/after `failed` share is n = 0 on both sides; `kept_base` = 0; `form` and `lens` are empty on every row. Lifetime: 2 failed of 10. The improve pipeline did not run in the measured period.

**6. Probe.** `proposal_probes`: 0 rows. Probes run 0, tie share n/a, total USD $0. No real probe cost exists to quote (SC-1 asks for one); recorded as n = 0 rather than waited for, since the improve pipeline has not run since 2026-10-07 and nothing schedules it.

**7. Lint findings on this repo's plugins (decision open).** Open, own plugins:
- #1755 `skill_missing_helper` (warn), `infra-pack/skills/helm-chart-expert/SKILL.md` → `scripts/check-chart-sync.sh`. False positive: SKILL.md:89 says the script lives in the consumer's chart repo, not in the skill bundle. Needs a lint exemption or a reworded reference.
- #1759 `always_on_budget` (info), `/Volumes/Work/swarmery`: ~69,567 tokens median first request over 202 sessions vs the 50,000 budget; CLAUDE.md, MCP and skills explain ~15,372 of it.
Resolved: 35 `skill_missing_helper` findings on the core 3.16.0 cache, detected 2026-11-08T17:27:16Z and resolved 7 seconds later (a cache swap mid-scan, not a real gap). **Decision: both ticketed.** #1755 → https://github.com/atretyak1985/swarmery/issues/793 (false positive; fix the rule or reword the reference; also covers the 7-second cache-swap batch). #1759 → https://github.com/atretyak1985/swarmery/issues/794 (trim always-on context or raise the budget with a reason).

**Deviations:** measured on 2026-12-01, two weeks later than the ~2026-11-17 window. Criteria 5 and 6 are ticked on n = 0 (nothing ran), not on a measured effect. **Deferrals:** the overlap-rule follow-up (#792) and both lint fixes (#793, #794).
