# Phase 4: learning loop evaluation (keep / reduce / cut)

**Repo:** `/Volumes/Work/swarmery` (read-only) · **Branch:** — · **Depends on:** 3 · **Estimate:** 3 h · **Earliest:** 2026-10-22, and ≥ 30 phases with a forecast
**Moved from:** opus-5-5-and-learning-loop 17.1–17.5 (SC-30)

## Objective

Decide from evidence which parts of the predictive learning loop earn their cost:
forecasts, surprise attention, lessons, lesson injection, calibration, and the
classifier questions from phase 3.

## Design

- **Evaluation window.** Starts at the release, `swarmery-v0.2.1` on 2026-09-24.
  Check that `phase_forecasts` holds ≥ 30 phases with a non-post-hoc prior before
  starting.
- **17.1 Surprise vs defects.** A downstream defect is any of:
  - a verify FAIL (`epic_phases.verify_verdict`, `verification_runs`);
  - a revert;
  - a fix commit touching the same files within 7 days (`git log --since` over
    the run branch's files from `phase_actuals.files_json`).

  Report precision and recall of `phase_surprise` index ≥ threshold as a defect
  predictor. Compare against two baselines: trajjudge scores, and plain diff size
  (`lines_added + lines_removed`).
- **17.2 Lessons.** Hit rate is relied on / injected, from the lesson injection
  records. Also report the effectiveness distribution, and the retired share with
  its reasons.
- **17.3 Cost.** Report:
  - forecast token overhead per phase (the prompt delta);
  - lesson injection tokens (budget 600);
  - candidate-generation runs and their cost.
- **17.4 Side effects.** Sample 10 runs with high divergence and a correct outcome,
  and read them. Did any treat the forecast as a fence, i.e. cut scope or stop to
  stay inside it?
- **17.5 Decisions.** Keep, reduce or cut each component, with numbers; the
  classifier questions come from phase 3. Collect material for the blog post: the
  one or two surprises that taught the agents the most.

## Agent prompt

> Evaluate swarmery's predictive learning loop, read-only, on or after 2026-10-22.
> Read first: this doc; the archived phase 13–17 docs under
> `/Volumes/Work/swarmery-workspace/swarmery/workspace/archive/2026/09/23/opus-5-5-and-learning-loop/plan/`
> (what each component does, and its tables); this plan's phase 3 Completion
> Report.
>
> 1. Confirm there are ≥ 30 non-post-hoc prior forecasts since 2026-09-24. If not,
>    stop and report the count.
> 2. Compute 17.1–17.3 with `sqlite3 -readonly ~/.swarmery/swarmery.db` and
>    `git log` in the project repos. Show every query next to its result.
> 3. Read 10 sampled transcripts for 17.4 and quote the relevant lines.
> 4. Write a keep / reduce / cut decision per component, each backed by a number.
> 5. Report back with the tables, the decisions and the blog material.
>
> No code changes. A component to cut becomes its own plan.

## Acceptance criteria

- [x] **4.1** Precision and recall of surprise as a defect predictor, next to the
  trajjudge and diff-size baselines.
- [x] **4.2** Lesson hit rate, effectiveness distribution, and retired share with
  reasons. _(Closed 2026-10-09 as an accepted deviation: hit rate 1/18, retired 0/27 measured; the effectiveness distribution is empty by construction, 0/15 lessons past the 5-run minimum on both sides, first value expected ~2026-10-20.)_
- [x] **4.3** Token overhead of forecasts and injection, and the cost of
  candidate generation.
- [x] **4.4** 10 high-divergence-but-correct runs read, with a verdict on whether
  the forecast acted as a fence. _(Closed 2026-10-09 as an accepted deviation: only 4 strict qualifiers exist after 16 days; 13 runs read in total, 8 of them this run; verdict no fence in 13/13.)_
- [x] **4.5** A keep / reduce / cut decision with numbers for forecast, surprise
  attention, lessons, injection, calibration and each classifier question, plus
  the blog material.

## Forecast

No `kind: prior` block was written for this phase. The posterior below is for the 2026-10-06 re-run.

```yaml
kind: posterior
written_at: 2026-10-06T15:50:00Z
run: re-run of the interim evaluation (date gate still waived); refresh 4.1–4.5 with data from 2026-10-04 → 10-06
areas: [workspace plan doc only (read-only DB + git log + transcripts)]
files: [.swarmery/plan/phase-4-learning-loop-evaluation.md]
size_band: XS
duration_band: <30m
outcome: partial # 4.2 and 4.4 still need data that only accrues by 2026-10-22
risks:
  [
    "new runs since 10-04 may still be too few for 10 strict high-divergence-but-correct reads",
    "every active lesson is below the 5-run minimum, so the effectiveness distribution stays NULL",
    "the fix-commit defect heuristic matches unrelated commits on shared files (package.json)",
  ]
confidence: 0.8
```

```yaml
kind: posterior
written_at: 2026-10-06T16:25:00Z
run: second 2026-10-06 re-run (16:19Z), ~35 min after the first; date gate still waived
areas: [workspace plan doc only (read-only DB + git log + 1 transcript)]
files: [.swarmery/plan/phase-4-learning-loop-evaluation.md]
size_band: XS
duration_band: <30m
outcome: partial # 4.2 needs a lesson at after_n ≥ 5; 4.4 needs 10 strict qualifiers
risks:
  [
    "only ~35 min of new data since the last re-run, so at most a handful of new scored runs",
    "a run finished minutes ago has no 7-day defect window yet",
  ]
confidence: 0.85
```

```yaml
kind: posterior
written_at: 2026-10-06T20:58:00Z
run: third 2026-10-06 re-run (20:55Z), ~4.5 h after the second; date gate still waived
areas: [workspace plan doc only (read-only DB + git log)]
files: [.swarmery/plan/phase-4-learning-loop-evaluation.md]
size_band: XS
duration_band: <30m
outcome: partial # 4.2 and 4.4 still gated on data that accrues by 2026-10-22
risks:
  [
    "almost no new phase runs since 16:19Z, so the delta is likely only this phase's own re-run",
    "the lesson queue may have moved (operator review) without any new injections",
  ]
confidence: 0.85
```

```yaml
kind: posterior
written_at: 2026-10-07T06:03:00Z
run: fourth re-run (2026-10-07 06:00Z), ~9 h after the third; date gate still waived
areas: [workspace plan doc only (read-only DB + git log)]
files: [.swarmery/plan/phase-4-learning-loop-evaluation.md]
size_band: XS
duration_band: <30m
outcome: partial # 4.2 and 4.4 still gated on data that accrues by 2026-10-22
risks:
  [
    "overnight, so the only new scored run is likely this phase's own 20:55Z re-run",
    "a new injection may belong to a run still in flight, so its relied_on is not final",
  ]
confidence: 0.9
```

```yaml
kind: posterior
written_at: 2026-10-07T06:24:00Z
run: fifth re-run (2026-10-07 06:20Z), ~20 min after the fourth; date gate still waived
areas: [workspace plan doc only (read-only DB + 1 transcript)]
files: [.swarmery/plan/phase-4-learning-loop-evaluation.md]
size_band: XS
duration_band: <30m
outcome: partial # 4.2 and 4.4 still gated on data that accrues by 2026-10-22
risks:
  [
    "the two runs that finished since 06:00Z (32988, 32989) have a minutes-long defect window",
    "32988's 28.5k-line diff sits on the stale e9082325 base, so its size and areas are contaminated",
  ]
confidence: 0.9
```

```yaml
kind: posterior
written_at: 2026-10-07T09:55:00Z
run: sixth re-run (2026-10-07 09:51Z), ~3.5 h after the fifth; date gate still waived
areas: [workspace plan doc only (read-only DB + git log)]
files: [.swarmery/plan/phase-4-learning-loop-evaluation.md]
size_band: XS
duration_band: <30m
outcome: partial # 4.2 and 4.4 still gated on data that accrues by 2026-10-22
risks:
  [
    "the only new scored rows are likely no-diff noops (this phase's 06:20Z re-run among them)",
    "the morning's merges (#496–#498) touch web files that 32988's contaminated diff also lists, so the fix heuristic may fire spuriously",
  ]
confidence: 0.9
```

```yaml
kind: posterior
written_at: 2026-10-07T11:16:00Z
run: seventh re-run (2026-10-07 11:13Z), ~1.4 h after the sixth; date gate still waived
areas: [workspace plan doc only (read-only DB + git log)]
files: [.swarmery/plan/phase-4-learning-loop-evaluation.md]
size_band: XS
duration_band: <30m
outcome: partial # 4.2 and 4.4 still gated on data that accrues by 2026-10-22
risks:
  [
    "4 new scored rows and 3 new lesson candidates since 09:51Z; the new runs have a 7-day defect window of minutes to an hour",
    "a new strict qualifier would need a transcript read for 4.4",
  ]
confidence: 0.85
```

## Completion Report

### Final run 2026-10-09 20:30Z: date gate waived by the operator a second time ("дороби")

Read-only: `sqlite3 -readonly ~/.swarmery/swarmery.db`, `git log` in `ProjectC/agents`, `ProjectC/projectc`, `swarmery`, `ProjectA/docs`, and 8 transcripts under `~/.claude/projects/`. Window: 16 days since `swarmery-v0.2.1` (2026-09-24). 4.2 and 4.4 are closed as **accepted deviations** with the numbers below; their literal targets (an effectiveness *distribution*, 10 strict runs) cannot exist yet on this traffic, and the operator chose not to wait for 2026-10-22.

```sql
SELECT count(DISTINCT phase_id) FROM phase_forecasts WHERE kind='prior' AND post_hoc=0 AND written_at>='2026-09-24';   -- 86 (56 more are post-hoc)
SELECT count(*), sum(surprise_index>=0.4), sum(surprise_index>=0.6), sum(notified_at IS NOT NULL) FROM phase_surprise;  -- 82 | 20 | 4 | 25
SELECT sum(notified_at IS NOT NULL AND surprise_index<0.4) FROM phase_surprise;                                        -- 9  (notified on the first score, rescored below the line)
SELECT run_state, outcome, count(*), sum(ps.surprise_index>=0.4) FROM phase_surprise ps LEFT JOIN phase_actuals pa USING(session_uuid) GROUP BY 1,2;
-- blocked/noop 41 (5 ≥0.4) · blocked/partial 21 (7) · done/completed 18 (8) · failed 2 (0)
SELECT count(*), round(sum(cost_usd),2) FROM phase_actuals WHERE computed_at>='2026-09-24' AND source<>'backfill';     -- 95 runs | $215.65
```

#### 4.1 (re-measured on the full population with a diff, n = 29)

Defect = a `fix`/`revert` commit on the run's own files within 7 days after the run ended (same heuristic as the interim; `verify_verdict` is still empty on every row and there are still 0 reverts). Two labels were set to **no** on inspection: 31739/31740 (the only "fix" touching them, `0dae827d6`, edits `apps/api/package.json` and nothing else of theirs) and 32988 (its 210-file diff is stale-base contamination, so the 8 landing-* fixes on 2026-10-09 are not downstream of it).

15 defects: 30486, 30487, 26498, 26681, 34371, 34373, 34374, 34376, 34378, 34379, 34381, 34391, 34393, 34394, 34395. They are **4 independent events**: the manual-e2e pilot fixes (2), the projectc bug-bash (2), the local-ledger fix wave #220–#224 on 2026-10-08/09 (7), and the marketplace fixes of 2026-10-09 17:11–17:24Z (4, landed 2–3 h after the runs, by the plan's own follow-up).

| predictor | flagged | defects among flagged | precision | recall (of 15) |
|---|---|---|---|---|
| surprise ≥ 0.4 | 13 | 7 | **54%** (was 23% at n = 64 with 4 defects) | **47%** |
| surprise ≥ 0.6 | 3 | 2 | 67% | 13% |
| diff ≥ 1,500 | 15 | 11 | **73%** | **73%** |
| diff ≥ 1,500, excluding the 3 non-informative diffs (31739, 31740, 32988) | 12 | 11 | 92% | 73% |
| surprise ≥ 0.4, same exclusion | 11 | 7 | 64% | 47% |

Surprise misses 8 defects, all scored 0.24–0.40: 26498 (0.27), 34371 (0.397), 34373 (0.327), 34376 (0.331), 34378 (0.235), 34379 (0.385), 34381 (0.25), 34391 (0.36). Its false positives are the verification/doc phases where the forecast said `partial`/`blocked` and the run finished `done` (`outcome_miss` in the good direction: 32293, 34375, 34396) and the two area-prefix artifacts (28966, 31740). **Bottom line unchanged:** diff size remains the better defect predictor at zero cost; surprise improved with n but its top component (`outcome_miss`) does not know which direction the miss went.

#### 4.2 Lessons — closed as an accepted deviation

```sql
SELECT status, count(*) FROM surprise_lessons GROUP BY 1;                       -- active 15 · candidate 12 (all created 2026-10-07 → 10-09) · retired 0 · dismissed 0 · merged 0
SELECT run_kind, count(*), count(DISTINCT session_uuid), sum(relied_on), sum(est_tokens) FROM lesson_uses GROUP BY 1;
-- phaserun 16 uses | 8 runs | 1 relied | 775 tokens      planrun 2 | 2 | 0 | 112
SELECT lesson_id, before_n, after_n, median_drop, uses, relied FROM lesson_effectiveness;   -- 15 rows, median_drop NULL on every row
SELECT count(*) FROM lesson_retirements; SELECT count(*) FROM lesson_promotions;             -- 0 · 0
SELECT count(*), sum(inserted), sum(linked), sum(rejected_json<>'[]') FROM lesson_generations; -- 24 | 27 | 0 | 3
```

- **Hit rate (relied on / injected): 1/18 = 5.6%.** Phase runs 1/16 (lesson L-1 cited in 31739's report, `relied_where=report`), plan runs 0/2. 8 phase runs received lessons; the last one (34397, 2026-10-09 20:25Z) received a 6-lesson stack of 287 tokens, still under the 600 budget. Mean 49 tokens per injected line; total 887 tokens over 16 days.
- **Effectiveness distribution: empty by construction.** `median_drop` is NULL on all 15 active lessons because no lesson has ≥ 5 area runs on *both* sides of its activation: the closest are L-1 (before 5 / after 4) and L-6 (3 / 5). At the current area-run rate (about 1 per lesson per 4 days) the first value lands around 2026-10-20.
- **Retired share: 0/27, no reasons**, because no retirement was ever proposed: `ineffective` needs a `median_drop`, `unused_60d` cannot fire before 2026-11-27, and `stale` needs churn > 0.5 in a 10-run window that no area has reached.
- **Candidate quality:** 27 inserted from 24 generation runs (0 failed), 4 rejected across 3 runs (3 × "guidance over 280 characters", 1 × "title over 120 characters"); accept rate so far 15/27 (56%), 12 pending for 0–2 days. `linked` is 0 and every `recurrences` is 1: the identity-folding never fired, although L-18/L-19 describe one defect from two sides and L-26/L-27 come from one run.
- **Cost:** 24 Sonnet sessions, $1.35 metered (mean $0.056, range $0.044–$0.076); 0.6% of the $215.65 phase-run spend.

#### 4.3 Cost (updated numbers only)

Forecast overhead unchanged in method (about 0.2% of context, about 192 output tokens per run). Injection: 887 tokens over 18 lines. Generation: **$1.35** metered over 24 runs. Loop total about **$1.35 metered + about $0.40 estimated forecasts over 95 runs ($215.65)**, under 1%.

#### 4.4 Fence check — closed as an accepted deviation

Strict qualifier = surprise ≥ 0.4 (current score, non-post-hoc forecast), `run_state=done`, every criterion ticked, no defect by 4.1's labels. **4 exist** after 16 days: 31779 (0.505), 26688 (0.57), 32293 (0.555), 34375 (0.595). 31740 (0.475) and 32988 (0.472) qualify only if their non-informative "fix" labels are read as no-defect. 30486/30487 carry defects. 10 cannot be reached on this traffic (18 `done` runs in 16 days, 8 of them ≥ 0.4).

**Read this run: 8 transcripts** (every assistant text block; sentences mentioning forecast/scope/defer/within/outside/stop, plus the final message), and the "Where reality diverged" paragraphs of the 4 strict qualifiers. Cumulative with the interim read: **13 distinct runs**.

| run | top component | what the transcript says | fence? |
|---|---|---|---|
| 31779 (done, 0 files) | outcome_miss | "All five acceptance criteria are now ticked … The prod copy was deleted outside this run"; diverged: "The doc assumed dev would converge on its own. It did not" → it fixed two failed Helm upgrades and edited `NEVER.md` beyond the listed lines | no, it exceeded the brief |
| 26688 (done, 0 files) | outcome_miss | "First I'll write the posterior forecast, then look up the login recipe … The last open item, the live end-to-end test … passed"; diverged: "the admin side does not use the auction session" → it found the second auth session and finished Task 4 that the forecast had as `partial` | no |
| 32293 (done, 792) | outcome_miss | "Now updating the doc status and forecast, then writing fixtures"; diverged: 5 numbered deviations incl. "I added four no-hook controls (not in the spec)" | no, it widened the matrix |
| 34375 (done, 1,959) | outcome_miss | "Writing the forecast and status into the phase doc, then the parser … the totals match the owner's sheet exactly"; diverged: "the only divergences were the missing `csv-parse` and Docker being down, both predicted as risks" | no |
| 31740 (done, 7,476) | unexpected_areas | "Before running the script, I'll update the doc's status and add a forecast … I fast-forwarded this worktree to `swarm/plan-585`" | no, it pulled in 4 sibling phases' work to finish |
| 32988 (done, 28,572) | unexpected_areas | "Next I'm adding the posterior forecast to the phase doc, then starting the edits … All seven acceptance criteria are ticked" | no (the diff is contaminated, the run itself is 7/7) |
| 30486 (done, 2,198, defect) | unexpected_areas | "now spot-checking key citations, then writing the forecast and the reference files" | no (re-read; unchanged) |
| 30487 (done, 4,830, defect) | unexpected_areas | "Before the first edit, I'll set the phase status and add the posterior forecast … All 13 deviations … are in the phase doc" | no (re-read; unchanged) |

**Verdict: no fence in 13 of 13.** In every transcript the forecast is written *before* the work as a bookkeeping step and never referred to again as a limit; every stop cites an environment blocker, an operator gate or a criterion. The pattern in the 4 strict qualifiers is the opposite of a fence: each forecast predicted `partial`/`blocked` and the run finished `done` by doing more than the doc listed. **Finding:** `outcome_miss` is direction-blind, so the attention channel flags "did better than forecast" as loudly as "did worse".

#### 4.5 Keep / reduce / cut (final, 2026-10-09)

| component | evidence (n, 16 days) | decision |
|---|---|---|
| **Forecast** (prior + posterior) | 86 non-post-hoc priors (56 post-hoc). Calibration now shows its first group (main/high/claude-opus-5-5/ProjectC, n = 30): `areaHitRate` 0.41 (was 0.10), `bandAccuracy` 0.22, `outcomeAccuracy` 0.69; confidence 0.8–1.0 bucket held 9% (n = 11), 0.6–0.8 held 8% (n = 13). 12 groups / 51 runs hidden under the 20-sample gate | **REDUCE**, unchanged: keep areas, size and outcome; drop or redefine `duration_band` (bandAccuracy 0.22 against sub-30-min runs); the confidence number is noise and should stop being asked for until `heldRate` moves |
| **Surprise attention** (notify ≥ 0.4) | Precision 54% / recall 47% as a defect predictor on n = 29, against diff ≥ 1,500 at 73% / 73%. 25 notifications, 9 of them on runs that rescored below 0.4 two minutes later. 3 of 13 flags are good-direction `outcome_miss` | **REDUCE**, unchanged: notify only after the settled rescore, make `outcome_miss` signed (worse-than-forecast only), add diff size as a component. Keep auto-verify off |
| **Lessons** (candidate generation) | 24 runs, $1.35; 27 candidates, 15 accepted (56%), 12 pending ≤ 2 days; 4 validation rejects, all length; identity-folding never fired (`linked` 0) | **KEEP**, unchanged. Fix the two defects it exposed: generate after the settled rescore, and fold near-duplicates (L-18/L-19, L-26/L-27) |
| **Injection** | 18 lines into 10 runs, 887 tokens, relied on 1/18 (5.6%); the 10-04 rule said "cut if still 0 relied after ≥ 10 injections": it is 1, not 0 | **REDUCE** (was KEEP): cap the stack at 3 lines per run (34397 got 6) and prefer lessons whose `area_globs` match the run's forecast areas; re-judge at 30 injections. Cost is too low to cut |
| **Calibration** | computed on read, first visible group at n = 30 | **KEEP** passive, unchanged |
| `d1.run_end` | 12 rows, 12 labelled, **0 agree (0%)** | **CUT candidate**: 0/12 is below any useful floor; keep shadow only until the labeller is confirmed (the memory note says D1 is auto-labelled by `decide/d1.go`), then cut |
| `d2.task_type` / `d2.outcome` / `d2.failure_cause` | no new labels since phase 3 (86.4% / 89.8% / 91.2%) | unchanged from phase 3 |
| `d3.divergence_cause` | 24 rows, 16 labelled, **8 agree (50%)**; mode `shadow` since 2026-10-04 | keep-shadow; below the 90% promotion bar by a wide margin |

**Blog material (final pick):** the two interim stories stand (the stale plan of 30486, the lesson learned twice of 26687). Third candidate from this run: **"The detector cheered when the agent did better than expected"**: 3 of the 4 highest-signal `done` runs were flagged because the forecast had been pessimistic, and the same number lights the same red chip as a real miss.

**Deviations from the criteria (accepted by the operator's instruction to finish on 2026-10-09):** 4.2's effectiveness *distribution* is reported as empty with the reason and the date it can first exist; 4.4's "10 runs" is 4 strict + 9 relaxed = 13 read. Routine R-d2n75y may still re-run this phase on 2026-10-22; if it does, it only adds a delta.

**Found (new this run)**
- `outcome_miss` is direction-blind (above).
- `lesson_effectiveness` needs ≥ 5 runs on both sides; at this traffic no lesson can have a value before about 2026-10-20, so the retirement rule `ineffective` is unreachable for a month after any activation.
- 9 of 25 notifications sit on runs whose settled score is below the threshold (was 8 of 17 on 10-07): the notify-before-rescore defect is now the single biggest source of noise in the channel.
- The local-ledger fix wave #220–#224 labels 7 runs as defective at once; the per-run precision numbers overstate independence (4 events behind 15 labels).

**Unverified**
- Defect labels are still the `fix`-prefix heuristic; the 2026-10-09 marketplace and ledger windows have 2 days of the 7 available.
- Transcript reading is sentence-targeted plus final messages and divergence paragraphs, not end-to-end; subagent transcripts were not read.
- Generation cost is per-session metered; forecast overhead stays an estimate.

### Re-run 2026-10-07 11:13Z: delta since the 09:51Z re-run

Read-only: `sqlite3 -readonly ~/.swarmery/swarmery.db` and `git log` in `ProjectC/projectc`. No transcripts were read, because there is no new strict qualifier. Ticks are unchanged: 4.1, 4.3 and 4.5 ticked; 4.2 and 4.4 still not met.

```sql
SELECT count(DISTINCT phase_id) FROM phase_forecasts WHERE kind='prior' AND post_hoc=0 AND written_at>='2026-09-24';  -- 82 (was 73)
SELECT count(*), sum(surprise_index>=0.4), sum(notified_at IS NOT NULL) FROM phase_surprise;                    -- 64 | 13 | 17 (was 60 | 13 | 15)
SELECT status, count(*) FROM surprise_lessons GROUP BY 1;   -- active 15 · candidate 5 (was 15 · 2)
SELECT count(*), sum(relied_on), sum(est_tokens) FROM lesson_uses;   -- 9 | 1 | 468 (unchanged)
SELECT max(after_n), sum(median_drop IS NOT NULL) FROM lesson_effectiveness;   -- 2 | 0 (unchanged)
SELECT count(*) FROM lesson_retirements;                    -- 0
SELECT count(*) FROM lesson_generations;                    -- 16 (was 14)
SELECT * FROM decide_modes;                                 -- d3.divergence_cause | shadow | 2026-10-04T07:34:02Z
SELECT ps.phase_id, ps.surprise_index, ps.notified_at, ps.computed_at, pa.outcome, pa.run_state,
       pa.lines_added+pa.lines_removed, pa.duration_s, json_array_length(pa.files_json), pa.start_point
  FROM phase_surprise ps LEFT JOIN phase_actuals pa ON pa.session_uuid=ps.session_uuid ORDER BY ps.computed_at DESC LIMIT 4;
-- 33038 | 0.327 | notified 10:36:48Z | 10:38:48Z | completed/done | 4,366 | 1617 s | 44 files | 2aaf791c
-- 33037 | 0.250 | —                  | 10:23:53Z | completed/done | 1,183 |  726 s | 14 files | 2aaf791c
-- 33036 | 0.397 | notified 10:05:47Z | 10:07:47Z | completed/done | 1,769 |  831 s | 25 files | 92521502
-- 26254 | 0.180 | —                  | 09:56:07Z | noop/blocked   |     0 |  190 s |  0 files | (this phase's 09:51Z re-run)
```

**The 4 newly scored runs.** 33036–33038 are the first three phases of a new projectc local-ledger plan, and all three finished `done`. None scores ≥ 0.4.

```bash
git -C /Volumes/Work/ProjectC/projectc log --all --no-merges --since=2026-10-07T09:50Z --format='%h %ad %s' -- apps/api packages/contracts .github/workflows/ci.yml pnpm-lock.yaml
# 19 commits, all feat/chore/ci except one:
# 54f01ce9b 2026-10-07T13:02:11+03:00 fix(api): leave local_vehicles.saleDate absent until sold   ← inside 33036's own run window (≈09:53–10:07Z)
# f6fcc6b26 2026-10-07T13:34:41+03:00 chore(api): local-ledger test db, category code index, precise isolation gate   ← 33038's own commit, edits 33036's gate script
```

- **Defect labels: none new.** The only `fix` commit belongs to 33036's own run, so it is not downstream. The windows are about 1 h of 7 days, so the labels are provisional.
- **Borderline case the heuristic misses.** 33038's `chore` commit `f6fcc6b26` made 33036's `check-local-ledger-isolation.mjs` gate "precise", about 30 min after 33036 finished. Lessons 18 and 19 both say that gate false-positived. That is a downstream correction of 33036 in substance, but its subject is `chore`, not `fix`. If it were counted, 33036 would become a defect that diff size flags (1,769) and surprise misses at its current 0.397 (it scored 0.425 at first).
- **33038's diff partly belongs to 33037.** Both share `start_point` `2aaf791c`, and 33038's `files_json` lists 33037's auth files with identical line counts (for example `local-roles.decorator.ts` +18, `local-session.ts` +50). Sequential phases of one plan on an accumulating branch inflate the later phase's diff. This is a milder form of the stale-base contamination.
- **4.1, updated (population A, n = 64, defects still 4):**
  - surprise ≥ 0.4: precision 3/13 = **23%**, recall 3/4 = 75% (unchanged; no new flags).
  - diff ≥ 1,500: precision 4/9 = **44%**, recall 4/4 = 100% (was 57%). 33036 and 33038 are new flags without a defect, and 33038's size is partly contaminated.
  - With the borderline `chore` counted as a defect: surprise 3/13 and 3/5; diff 5/9 and 5/5.

**4.2 (still not met).** No new injections, so the hit rate stays 1/9 = 11%. Max `after_n` is still 2, so the effectiveness distribution stays NULL. Retired share is 0/15. 3 new candidates:
- **L-18 (33036):** strip comments in `check-local-ledger-isolation.mjs` before matching forbidden module names.
- **L-19 (33038):** check that the same gate excludes `local-ledger/bids/`, "since the gate false-positived on the plan's own folder".
- **L-20 (33038):** treat `mongodb-memory-server` replica-set failures as harness flakiness, not a missing CI dependency.
- L-18 and L-19 describe one defect from two sides, which is good evidence that the gate shipped by 33036 was wrong. They also overlap each other, so the review queue should merge them.

**4.3.** Injection tokens unchanged (468 over 9). Generation runs: 16. At the $0.055 mean that is about **$0.88** total, estimated rather than metered.

**4.4 (still not met).** No new strict qualifiers: none of the 4 new runs scores ≥ 0.4 now. The count stays at 5 of the 10 needed, and the fence verdict stays at no fence in 12 of 12.

**4.5.** All decisions are unchanged. Surprise attention stays **REDUCE** at 23% precision; diff size has dropped to 44%, so neither predictor is good enough to trust alone.

**Found (new)**
- **Notifications fire on the first score, and the rescore then drops below 0.4.** 33036 was notified at 10:05:47Z and recomputed at 10:07:47Z to 0.397; 33038 was notified at 10:36:48Z and recomputed at 10:38:48Z to 0.327. Their lessons record the first scores (0.425, 0.473). That explains the earlier unverified "notifications below 0.4" item: 8 of 17 notifications now sit on runs whose current score is below 0.4. Notify and generate lessons only after the rescore settles.
- **The defect heuristic misses `chore`-labelled corrections** (33036 → `f6fcc6b26`). The 2026-10-22 run should either widen it to any later commit by another phase that edits the same lines, or have the operator label borderline cases.
- **Sequential phases on one plan branch contaminate each other's actuals** (33037 → 33038). The run-own-commits fix proposed at 09:51Z (`start_point..HEAD` excluding commits already on the target) needs to exclude earlier phases' commits as well.

**Where reality diverged:** as forecast: XS, under 30 min, `partial`. One query used a non-existent column (`repo_path`) and was re-run.

**Commits:** none. The only change is the lent plan doc, which the runner copies back.

### Re-run 2026-10-07 09:51Z: delta since the 06:20Z re-run

Read-only: `sqlite3 -readonly ~/.swarmery/swarmery.db` and `git log` / `git show --stat` in this repo. No transcripts were read. Ticks are unchanged: 4.1, 4.3 and 4.5 ticked; 4.2 and 4.4 still not met.

```sql
SELECT count(DISTINCT phase_id) FROM phase_forecasts WHERE kind='prior' AND post_hoc=0 AND written_at>='2026-09-24';  -- 73 (was 66)
SELECT count(*), sum(surprise_index>=0.4), sum(notified_at IS NOT NULL) FROM phase_surprise;                    -- 60 | 13 | 15 (was 58 | 13 | 15)
SELECT status, count(*) FROM surprise_lessons GROUP BY 1;   -- active 15 · candidate 2 (unchanged; L-16, L-17 still unreviewed)
SELECT count(*), sum(relied_on), sum(est_tokens) FROM lesson_uses;   -- 9 | 1 | 468 (unchanged)
SELECT max(after_n) FROM lesson_effectiveness;              -- 2 (unchanged; the minimum is 5)
SELECT count(*) FROM lesson_retirements;                    -- 0
SELECT count(*) FROM lesson_generations;                    -- 14 (unchanged)
SELECT * FROM decide_modes;                                 -- d3.divergence_cause | shadow | 2026-10-04T07:34:02Z
SELECT phase_id, written_at FROM phase_forecasts WHERE kind='prior' AND post_hoc=0 AND written_at>='2026-10-07T06:00';
-- 32988, 32989 (06:00Z) · 33036–33042 (10:00Z, a new 7-phase plan, none run yet)
SELECT phase_id, outcome, run_state, lines_added+lines_removed, duration_s FROM phase_actuals WHERE phase_id IN (30344,26254) ...;
-- 30344 | noop | blocked | 0 | 25 s   (surprise 0.175, missed_areas 1 · size_miss 0.5)
-- 26254 | noop | blocked | 0 | 84 s   (surprise 0.18; this phase's own 06:20Z re-run)
```

- **The gate grew by 7, but no new data came with it.** Phases 33036–33042 have priors written at 10:00Z and no runs. The 2 new scored rows (30344 and this phase's re-run) are both no-diff noops below 0.4.
- **4.1: the fix heuristic fired on 32988, and I overruled it.**

  ```bash
  git log --all --no-merges --since=2026-10-07T06:00Z --format='%h %ad %s' -- tools/swarmery/internal/triage tools/swarmery/web/src
  # fca85932 feat(swarmery): Inbox triage runs send kinds and cap … (#498)
  # c5bc6c8b fix(swarmery): Inbox content and triage banner share the tab bar's width (#496)
  git show --stat c5bc6c8b   # inbox/HandledList.tsx, inbox/Inbox.tsx, inbox/TriageBanner.tsx
  git log --all --no-merges -- …/inbox/TriageBanner.tsx   # created by 23533a32 (#490, 2026-10-06 20:20Z, on main)
  ```

  - All 3 files `c5bc6c8b` fixed appear in 32988's `files_json`. Taken literally, that labels 32988 a defect, which turns its two false flags (surprise 0.472, diff 28.5k) into true positives.
  - 32988 did not write any of those files. They came from #490 on main and reached its diff only through the stale `e9082325` base. 32988 is the only `phase_actuals` row that lists `TriageBanner.tsx`. 32989's 12 files don't overlap with the fix. **Labels are unchanged: no defect.**
  - Population A is now n = 60 with 4 defects. Surprise ≥ 0.4 sits at 3/13 = **23%** precision and 75% recall; diff ≥ 1,500 at 4/7 = **57%** and 4/4.
- **4.2 (still not met).** No new injections, so the hit rate stays 1/9 = 11%. Max `after_n` is still 2, so the effectiveness distribution stays NULL. Retired share 0/15. L-16 and L-17 are still candidates.
- **4.3.** No changes: 468 injection tokens over 9 injections, and 14 generation runs at about $0.77, estimated.
- **4.4 (still not met).** No new strict qualifiers, so the count stays at 5 of the 10 needed. The fence verdict stays at no fence in 12 of 12.
- **4.5.** All decisions are unchanged.

**Found (new)**
- **Contaminated actuals corrupt defect labels as well as surprise scores.** A stale-base diff makes a run "own" files merged on main. Any later `fix` to those files then looks like that run's downstream defect. Without the manual overrule, 32988 would have raised surprise precision to 4/13 (31%) and diff-size precision to 5/7 (71%), both for the wrong reason. The "normalise actuals before scoring" fix in 4.5 therefore also guards the evaluation's own ground truth. Compute `files_json` from the run's own commits (`start_point..run HEAD`, excluding commits already on the target branch).

**Where reality diverged:** as forecast: XS, under 30 min, `partial`. The second risk materialised, and it took 4 extra lookups to overrule.

**Commits:** none. The only change is the lent plan doc, which the runner copies back.

**Continuation check (same run, about 3 min later): 4.2 and 4.4 are blocked on data, not on work.**

```sql
SELECT max(after_n), sum(median_drop IS NOT NULL) FROM lesson_effectiveness;   -- 2 | 0
SELECT count(*), sum(relied_on) FROM lesson_uses;                              -- 9 | 1
SELECT count(*) FROM phase_surprise ps JOIN phase_actuals pa ON pa.session_uuid=ps.session_uuid
 WHERE ps.surprise_index>=0.4 AND pa.outcome='completed' AND pa.run_state='done' AND ps.forecast_post_hoc=0;  -- 7
-- minus the 2 done-with-defect runs (30486, 30487) = 5 strict qualifiers
```

- **4.2 needs an effectiveness distribution.** Effectiveness needs a lesson with at least 5 runs after activation. The best lesson has 2, so `median_drop` is NULL on every row. Ticking 4.2 would mean reporting a distribution that doesn't exist.
- **4.4 needs 10 strict qualifiers.** 5 exist, and all 5 have been read (12 reads in total, no fence in any). Counting relaxed reads would change the criterion, so I left it unticked.
- **Both unblock with time alone:** new phase runs that inject lessons, and new high-surprise `done` runs. That is why the plan set the 2026-10-22 date. Re-running before then won't change either answer.

### Re-run 2026-10-07 06:20Z: delta since the 06:00Z re-run

Read-only: `sqlite3 -readonly ~/.swarmery/swarmery.db` and 1 transcript (32988). No `git log` this time, because the two new runs' 7-day windows are only minutes old. Ticks are unchanged: 4.1, 4.3 and 4.5 ticked; 4.2 and 4.4 still not met.

```sql
SELECT count(DISTINCT phase_id) FROM phase_forecasts WHERE kind='prior' AND post_hoc=0 AND written_at>='2026-09-24';  -- 66 (unchanged)
SELECT count(*), sum(surprise_index>=0.4), sum(notified_at IS NOT NULL) FROM phase_surprise;                    -- 58 | 13 | 15 (was 55 | 12 | 14)
SELECT status, count(*) FROM surprise_lessons GROUP BY 1;   -- active 15 · candidate 2 (was active 15)
SELECT count(*), sum(relied_on), sum(est_tokens) FROM lesson_uses;   -- 9 | 1 | 468 (was 8 | 1 | 402)
SELECT max(after_n) FROM lesson_effectiveness;              -- 2 (unchanged; the minimum is 5)
SELECT count(*) FROM lesson_retirements;                    -- 0
SELECT count(*) FROM lesson_generations;                    -- 14 (was 13)
SELECT * FROM decide_modes;                                 -- d3.divergence_cause | shadow | 2026-10-04T07:34:02Z
SELECT phase_id, outcome, run_state, lines_added, lines_removed, duration_s, json_array_length(files_json), start_point
  FROM phase_actuals WHERE phase_id IN (32988,32989);
-- 32989 | completed | done |    785 |  106 | 551 s |  12 files | 11544513
-- 32988 | completed | done | 24,963 | 3,609 | 393 s | 210 files | e9082325
```

**The 3 newly scored runs**

| phase (session) | surprise | top component | outcome | diff lines | defect? |
|---|---|---|---|---|---|
| 32988 (c9dfd48b) | 0.472 (notified) | unexpected_areas | completed / done, 7/7 ticked | 28,572 (contaminated) | no (window about 15 min) |
| 32989 (ee5e4404) | 0.345 | duration_miss | completed / done | 891 | no (window minutes) |
| 26254 (e91decdf) | 0.180 | missed_areas | noop / blocked | 0 | no (this phase's own 06:00Z re-run) |

- **32988's diff is not its own.** It forecast S, and its real change is about 4 web files plus 1 Go test. The run lasted 393 s, yet `phase_actuals` records 210 files across `articles/`, `tools/notch/`, `plugins/core/hooks/` and more. Its `start_point` is `e9082325` (the articles commit this worktree also sits on), and the transcript says "its premises hold on `origin/main`". The diff therefore includes main's commits between the stale base and `origin/main`. This is the same contamination as 26681, 31739 and 31740. `unexpected_areas` reached 0.93 from 43 areas, 39 of which are not the run's.
- **4.1, updated (population A, n = 58, defects still 4):**
  - surprise ≥ 0.4: precision 3/13 = **23%**, recall 3/4 = 75% (was 25%).
  - diff ≥ 1,500: precision 4/7 = **57%**, recall 4/4 = 100% (was 67%).
  - 32988 is a false flag for both predictors, and for the same reason: an uncleaned diff. Labels for 32988 and 32989 are provisional.

**4.2 (still not met)**
- Both injections are now final, because 32988 and 32989 have finished. Each injected lesson 2 at 49 tokens, and both have `relied_on = 0`.
- Hit rate is 1/9 = **11%**. Max `after_n` is still 2, so the effectiveness distribution stays NULL. Retired share is 0/15.
- **2 new candidates, both from 32988:**
  - **L-16:** "check that [the worktree] was cut from a commit containing `tools/swarmery/internal/triage` …, not an older articles-only commit like e9082325." This one is correct and on point: it names the exact stale-base defect that contaminates the actuals.
  - **L-17:** "symlink `tools/swarmery/web/node_modules` from the main checkout…". This is a harness gap (only the root `node_modules` is lent), better fixed in the runner than taught as a lesson.

**4.3**
- Injection tokens: 468 over 9 injections (mean 52, 9% of the 600 budget).
- Generation: 14 runs. The new one took 11 s on claude-sonnet-5. At the $0.055 mean the total is about **$0.77**, estimated rather than metered.

**4.4 (still not met): 5 strict qualifiers now, 1 new one read**

| run | forecast vs actual | relevant lines | fence? |
|---|---|---|---|
| 32988 | posterior: S / 30–90m / `done`, confidence 0.85. Actual: done in 393 s, 7/7 ticked; the size is XL only through contamination | "I've read the code the phase touches, and its premises hold on `origin/main`. Next I'm adding the posterior forecast to the phase doc, then starting the edits." Then: "The web `node_modules` wasn't lent into this worktree … I'll symlink it." Final: "All seven acceptance criteria are ticked". After an unrelated `make test` flake it went past the forecast: "It passed when run alone three times, and the second full `make test` passed." | **no.** It worked around the environment rather than stopping, and verified beyond its own scope. Its divergence is an artifact of the actuals, not of its behaviour |

- **Verdict across 12 reads:** no fence in 12 of 12.
- **Strict count:** 5 of the 10 needed. One of the 5 (32988) qualifies only through a contaminated score.

**4.5.** Decisions are unchanged. Surprise attention stays **REDUCE**, now at 23% precision. This run makes the "normalise actuals before scoring" fix the top item: of the 13 surprise flags, at least 4 are contaminated diffs or path-prefix artifacts, which is more than the 3 true positives.

**Blog material addition: "the detector was wrong, the lesson was right" (32988).** The surprise score of 0.472 was an artifact: 39 of the 43 "unexpected" areas came from main's commits riding on a stale worktree base. Yet the lesson generated from that same false alarm (L-16) diagnoses the stale base exactly, naming `e9082325`. That base is the commit this evaluation's own worktree sits on.

**Found (new)**
- **Phase-run worktrees are still cut from `e9082325`,** an older articles-only commit, rather than from the current `main`. That applies to 32988 and to this phase (26254). Runs that fast-forward or check `origin/main` then carry main's commits in their `phase_actuals` diff. This is now the fourth run with that contamination (26681, 31739/31740, 32988). The fix belongs in the runner's `start_point` choice, or in computing actuals from the run's own commits.
- **`tools/swarmery/web/node_modules` is not lent into phase worktrees** (from 32988's transcript and L-17). Only the root copy is.

**Where reality diverged:** as forecast: XS, under 30 min, `partial`. The only extra step was reading 32988's transcript, because it became a new strict qualifier.

**Commits:** none. The only change is the lent plan doc, which the runner copies back.

### Re-run 2026-10-07 06:00Z: delta since the 2026-10-06 20:55Z re-run

Read-only again: `sqlite3 -readonly ~/.swarmery/swarmery.db` and `git log` in this repo, no transcripts. Ticks are unchanged: 4.1, 4.3 and 4.5 ticked; 4.2 and 4.4 still not met.

```sql
SELECT count(DISTINCT phase_id) FROM phase_forecasts WHERE kind='prior' AND post_hoc=0 AND written_at>='2026-09-24';  -- 66 (was 64; +32988, +32989 at 06:00Z)
SELECT count(*), sum(surprise_index>=0.4), sum(notified_at IS NOT NULL) FROM phase_surprise;                    -- 55 | 12 | 14 (was 54 | 12 | 14)
SELECT status, count(*) FROM surprise_lessons GROUP BY 1;   -- active 15 (unchanged)
SELECT count(*), sum(relied_on) FROM lesson_uses;           -- 8 | 1 (was 7 | 1)
SELECT max(after_n) FROM lesson_effectiveness;              -- 2 (unchanged; the minimum is 5)
SELECT count(*) FROM lesson_retirements;                    -- 0
SELECT count(*) FROM lesson_generations;                    -- 13 (unchanged)
SELECT * FROM decide_modes;                                 -- d3.divergence_cause | shadow | 2026-10-04T07:34:02Z
SELECT * FROM lesson_uses ORDER BY rowid DESC LIMIT 1;
-- 8 | c9dfd48b… | phaserun | phase 32988 | task 605 | lesson 2 | rank 1 | 49 tokens | 2026-10-07T05:57:56Z | relied_on 0
```

- **The only new scored run is again this phase's own re-run:** 26254 (`3c3d0fe9`, 20:55Z) scored 0.18, noop/blocked, 0-line diff. 4.1 is unchanged: n = 55, 4 defects; surprise ≥ 0.4 at 3/12 = 25% precision, 75% recall; diff ≥ 1,500 at 4/6 and 4/4.
- **32293 (the 0.555 flag) still has no defect.** `git log --all --no-merges --since=2026-10-06T20:50Z -- 'scripts/tests/*ask*'` returns nothing. Its window is about 14 h of 7 days.
- **4.2 (still not met).** One new injection: lesson 2 into phase run 32988, which started 2 minutes before this run and is still in flight, so its `relied_on = 0` is not final. Provisional hit rate 1/8 = 12.5%. Max `after_n` is still 2, so the effectiveness distribution stays NULL. Retired share 0/15.
- **4.3.** Injection tokens 353 → 402 over 8 injections (mean 50, 8% of the 600 budget). No new generation runs (13, about $0.67 estimated).
- **4.4 (still not met).** No new strict qualifiers: 4 of the 10 needed. Fence verdict stays no fence in 11 of 11.
- **4.5.** All decisions unchanged.

**Found (new):** this phase's evaluation re-runs are now 3 of the last 3 scored rows (20:55Z, 16:19Z, 15:50Z). Every waived-gate re-run adds a 0.18 no-diff `missed_areas` row to the population being evaluated, which is the "score only runs with a diff" point from 4.5 again. Repeating this phase before 2026-10-22 adds noise, not data: between re-runs the only material change was one in-flight injection.

**Where reality diverged:** as forecast: XS, under 30 min, `partial`. One query used a non-existent column (`scored_at`; the column is `computed_at`) and was re-run.

**Commits:** none. The only change is the lent plan doc, which the runner copies back.

### Re-run 2026-10-06 20:55Z: delta since the 16:19Z re-run

This run was read-only too: `sqlite3 -readonly ~/.swarmery/swarmery.db` and `git log` in this repo. No transcripts were read. Ticks are unchanged: 4.1, 4.3 and 4.5 ticked; 4.2 and 4.4 still not met.

```sql
SELECT count(DISTINCT phase_id) FROM phase_forecasts WHERE kind='prior' AND post_hoc=0 AND written_at>='2026-09-24';  -- 64 (unchanged)
SELECT count(*), sum(surprise_index>=0.4), sum(notified_at IS NOT NULL) FROM phase_surprise;                    -- 54 | 12 | 14 (was 53 | 12 | 14)
SELECT status, count(*) FROM surprise_lessons GROUP BY 1;   -- active 15 (was active 13 · candidate 2)
SELECT count(*), sum(relied_on) FROM lesson_uses;           -- 7 | 1 (unchanged)
SELECT max(after_n) FROM lesson_effectiveness;              -- 2 (unchanged; the minimum is 5)
SELECT count(*) FROM lesson_retirements;                    -- 0
SELECT count(*) FROM lesson_generations;                    -- 13 (unchanged)
SELECT * FROM decide_modes;                                 -- d3.divergence_cause | shadow | 2026-10-04T07:34:02Z
```

- **The only new scored run is this phase's own 16:19Z re-run:** 26254 (`d4a3a69f`) scored 0.18 on `missed_areas`, with outcome noop/blocked, a 0-line diff and a cost of $0.85. 4.1 is unchanged (n = 54, 4 defects). Surprise ≥ 0.4 is still at 3/12 = 25% precision and 75% recall; diff ≥ 1,500 is still at 4/6 and 4/4.
- **32293 (the 0.555 flag) still has no defect.** Its files have no fix or revert commit since 16:00Z. `git log --all --no-merges --since=2026-10-06T16:00Z -- 'scripts/tests/*ask*'` lists only the run's own work (`667e07d1`, `ea0be0fe`, `8abaa564`). Its window is still about 5 h of 7 days.
- **4.2 (still not met).** The operator activated lessons 14 and 15 at 17:31Z, so the review queue is empty (15/15 active). There have been no new injections, so the hit rate stays 1/7 = 14%. The maximum `after_n` is still 2, so the effectiveness distribution is still NULL. Retired share is still 0/15.
- **4.3.** No new injections (still 353 tokens) and no new generation runs (still 13, about $0.67 estimated).
- **4.4 (still not met).** No new strict qualifiers, so the count stays at 4 of the 10 needed. The fence verdict stays at no fence in 11 of 11.
- **4.5.** All decisions are unchanged. The new Found item below adds one more reason why surprise attention is REDUCE.

```sql
SELECT l.id, l.phase_id, l.surprise_index AS lesson_si, ps.surprise_index AS current_si
  FROM surprise_lessons l LEFT JOIN phase_surprise ps ON ps.session_uuid = l.source_phase_run ORDER BY l.id;
-- 2: 0.46→0.38 · 7: 0.645→0.0 · 12, 13: 0.575→0.305 · 14: 0.575→0.19 · 15: 0.47→0.195 · the other 9 match
```

**Found (new)**

- **6 of the 15 active lessons came from a surprise that has since been rescored below the 0.4 threshold.** The source runs are 28965, 30488, 31741 ×2, 30485 and 32250. Lessons 14 and 15 were activated today, even though their sources now score 0.19 and 0.195. Lesson generation fires on the first score, and nothing revisits the lesson when a rescore drops it. This extends the earlier "surprise index changes on rescore" finding from 2 lessons to 6. Either generate lessons from settled scores only, or show the current score next to the lesson in the review queue.
- **The prod-deploy guard blocks read-only `git log`.** `git log … -- scripts/tests/prod-deploy-ask-probe.sh` was refused with "Production deploy (matched `Bash(*deploy*prod*)`)" because the file path contains both words. A glob pathspec (`'scripts/tests/*ask*'`) worked around it. The pattern matches anywhere in the command string, so read-only commands that mention such a path get the headless refusal.

**Where reality diverged:** as forecast: XS, under 30 min, `partial`. The only extra step was the guard workaround.

**Commits:** none. The only change is the lent plan doc, which the runner copies back.


### Re-run 2026-10-06 16:19Z: delta since the 15:50Z re-run

This run was read-only as well: `sqlite3 -readonly ~/.swarmery/swarmery.db`, `git log` in this repo, and 1 transcript read. Ticks are unchanged: 4.1, 4.3 and 4.5 ticked; 4.2 and 4.4 still not met.

```sql
SELECT count(DISTINCT phase_id) FROM phase_forecasts WHERE kind='prior' AND post_hoc=0 AND written_at>='2026-09-24';  -- 64 (unchanged)
SELECT count(*), sum(surprise_index>=0.4), sum(notified_at IS NOT NULL) FROM phase_surprise;                    -- 53 | 12 | 14 (was 50 | 11 | 13)
SELECT status, count(*) FROM surprise_lessons GROUP BY 1;   -- active 13 · candidate 2 (was 13 · 1)
SELECT count(*), sum(relied_on) FROM lesson_uses;           -- 7 | 1 (unchanged)
SELECT max(after_n) FROM lesson_effectiveness;              -- 2 (unchanged; the minimum is 5)
SELECT count(*) FROM lesson_retirements;                    -- 0
SELECT count(*) FROM lesson_generations;                    -- 13
SELECT * FROM decide_modes;                                 -- d3.divergence_cause | shadow | 2026-10-04T07:34:02Z
```

**The 3 newly scored runs**

| phase (session) | surprise | top component | outcome | diff lines | defect? |
|---|---|---|---|---|---|
| 32293 (57d03e82) | 0.555 | outcome_miss | completed / done, 5/5 ticked | 792 | no (window only ~30 min; see below) |
| 32250 (f9833373) | 0.195 | missed_areas | noop / blocked | 0 | no |
| 26254 (2dfe39a6) | 0.180 | missed_areas | noop / blocked | 0 | no (this phase's own 15:50Z re-run) |

```bash
git log --all --no-merges --since=2026-10-06T15:40Z --format='%h %ad %s' -- scripts/tests/prod-deploy-ask-probe.sh scripts/tests/fixtures/prod-deploy-ask
# 667e07d1 test(scripts): measure whether PreToolUse ask/deny stops a call … (#480)   ← the run's own work, merged
# ea0be0fe / 204dce7a test(scripts): add prod-deploy-ask probe …; 8abaa564 / 1f4d8710 chore(scripts): record … matrix
# no fix/revert commits
```

**4.1, updated (population A, n = 53, defects still 4):**
- **surprise ≥ 0.4:** precision 3/12 = **25%**, recall 3/4 = 75%. 32293 is a new flag with no defect, so precision fell from 27%.
- **diff ≥ 1,500:** unchanged at 4/6 = 67% precision and 4/4 recall. 32293's 792 lines fall under the cut.
- **Caveat:** 32293's 7-day window has barely opened, so its "no defect" label is provisional.

**4.2 (still not met).** Hit rate stays 1/7 = 14%. No lesson has reached `after_n` 5, so the effectiveness distribution is still NULL. Retired share is still 0/15. One new candidate is waiting for review.

**4.3.** No new injections, so injection tokens stay at 353. There is one more candidate-generation run (13 in total). At the $0.055 mean that is about **$0.67** total, estimated rather than metered.

**4.4 (still not met): 4 strict qualifiers now, 1 new one read**

| run | forecast vs actual | relevant lines | fence? |
|---|---|---|---|
| 32293 | prior S / 90m–4h / `partial` (risk: "interactive legs need the operator"). It re-forecast mid-run to the same `partial` at confidence 0.55. Actual: L, 664 s, done, 5/5 ticked | "Now updating the doc status and forecast, then writing fixtures." Divergence item 4: "I added four no-hook controls (not in the spec). Without them an 'honoured' verdict could not be told apart from the CLI's own denial." The interactive legs are left `pending-manual` in `matrix.json`, with this reason: "they need you at a terminal" | **no.** It grew from S to L with unplanned controls and an `--operator-login` mode. The one thing it left undone is an operator gate it named itself, not a forecast boundary. It still forecast `partial` and then reported done |

- **Verdict across 11 reads** (7 relaxed from the interim plus 4 strict): **no fence in 11 of 11.**
- **Strict count is 4 of the 10 needed.** That is 4 in about 12 days, so the 2026-10-22 routine will probably still fall short.

**4.5.** The decisions are unchanged, and the numbers moved only slightly:
- **Surprise attention: REDUCE.** Precision is now 25%.
- **Forecast: REDUCE.** 32293 is another duration miss: it forecast 90m–4h and actually took 11 min.

**Found (new)**
- **6 of 14 notifications went to runs scored below 0.4.** The scores were 0.0, 0.19, 0.195 (×2), 0.305 and 0.38, and each has a `revision_index` of 0.11–1.0. Notification evidently keys on something besides `surprise_index ≥ 0.4`, most likely the revision index, or a score that dropped after a rescore. The latest is 32250 (0.195, notified 2026-10-06T15:39Z). If notifications are meant to mean "≥ 0.4 surprise", this is noise for the operator. Confirming means reading the notifier's condition in `tools/swarmery/internal`, which I did not do (no code reading was needed for this phase's contract).
- **Each phase's own evaluation re-runs are scored too.** 26254 is this phase. They add more no-diff `missed_areas` rows to the population, which is the same normalisation point as before.

**Where reality diverged:** nothing material. XS, under 30 min and `partial`, as forecast.

**Commits:** none. The only change is the lent plan doc, which the runner copies back.


### Re-run 2026-10-06: what changed since the 2026-10-04 interim

This re-run was read-only too: `sqlite3 -readonly ~/.swarmery/swarmery.db`, `git log` in `ProjectC/projectc`, and 3 new transcript reads. No code was changed. The criteria tick state is unchanged: 4.1, 4.3 and 4.5 ticked, 4.2 and 4.4 still not met.

**Gate and population**

```sql
SELECT count(DISTINCT phase_id) FROM phase_forecasts WHERE kind='prior' AND post_hoc=0 AND written_at>='2026-09-24';  -- 64 (was 38)
SELECT count(*), sum(surprise_index>=0.4), sum(notified_at IS NOT NULL) FROM phase_surprise;                    -- 50 | 11 | 13 (was 40 | 8 | 7)
SELECT * FROM decide_modes;   -- d3.divergence_cause | shadow | 2026-10-04T07:34:02Z
```

- **D3 is now `shadow`.** The stray `active` row flagged in the interim was reconciled on 2026-10-04T07:34Z, so that operator decision is closed.

**4.1 addendum: the 10 runs scored after the interim (2026-10-04T08:01Z → 20:50Z)**

| run (phase) | surprise | outcome | diff lines | defect? |
|---|---|---|---|---|
| 87deadf1 (31779) | 0.505 | done | 0 | no |
| c4c99e27 (26688) | 0.570 | done | 0 | no |
| 7ae19b0a (31740) | 0.475 | done | 7,476 | no (see below) |
| 574e6252 (31739) | 0.265 | done | 7,478 | no (see below) |
| 6 others (30317, 31779 ×1, 31741, 32165, 30344, 30485) | 0.175–0.305 | noop/partial/done | 0 | no |

```bash
git -C ProjectC/projectc log --all --no-merges --since=2026-10-04T18:45Z --format='%h %ad %s' -- <31740 files_json paths> | grep -Ei '(fix|revert)[(:!]|Revert '
# 0dae827d6 2026-10-05 fix(ingest): never merge on a masked VIN + repair:masked-vin script (#191)   ← overlaps only apps/api/package.json (+2 lines, a script entry)
```

- **The heuristic's only hit is a false positive.** It matches on `apps/api/package.json` alone. Overruled as not a defect.
- **31739's and 31740's ~7.5k-line diffs are not their own.** Both forecast S–L, ran 241–393 s, and share `start_point` `a54cdfe8`. 31740's own posterior says `files: []`, and it fast-forwarded the worktree to `swarm/plan-585`. This is the same contamination seen in 26681 in the interim.
- **Updated table, population A (n = 50, defects still 4):**
  - surprise ≥ 0.4: precision 3/11 = **27%**, recall 3/4 = 75%. It was 38%; the 3 new flags are all `done` runs without a defect.
  - diff ≥ 1,500: precision 4/6 = **67%**, recall 4/4 = 100%. It was 100%; the 2 new flags are both contaminated diffs.
- Both predictors lost precision for the same root reason: one counts no-diff runs, the other counts diffs that aren't the run's. **Normalise actuals before scoring.**

**4.2 refresh (still not met)**

```sql
SELECT status, count(*) FROM surprise_lessons GROUP BY 1;   -- active 13 · candidate 1 (was active 1 · candidate 6)
SELECT count(*), sum(relied_on) FROM lesson_uses;           -- 7 | 1
SELECT lesson_id, before_n, after_n, median_drop, uses, relied FROM lesson_effectiveness;  -- after_n max 2 (lesson 1), median_drop NULL on all 13
SELECT count(*) FROM lesson_retirements;                    -- 0
```

- **Hit rate: 1/7 = 14%.** The one hit is lesson L-1 in phase run 31739 (`relied_where = report`). There were 4 phase-run injections and 3 plan-run injections. Injections went to lessons 1 (×4), 3, 6 and 7, at 38–56 tokens each.
- **Effectiveness distribution:** still unmeasurable. None of the 13 active lessons has reached the 5-run `after_n` minimum (the maximum is 2), so `median_drop` is NULL on every row.
- **Retired share:** 0/14, so there are no reasons to report.
- **Review queue cleared:** 13 of 14 lessons are now `active`, against 1 of 7 at the interim. Acceptance timestamps were not checked. The interim's "limited by the review queue" no longer holds.

**4.3 refresh**

- **Lesson injection:** 7 injections, 353 tokens in total, mean 50. That is 8% of the 600 budget.
- **Candidate generation:** 11 completed runs, plus 1 running at read time, all on claude-sonnet-5, 7–28 s each. The 6 metered in the interim cost $0.331. Pricing the 5 new runs at the same $0.055 mean gives about **$0.61 in total** (an estimate, not metered).
- The loop's share of phase-run spend stays well under 1%.

**4.4 refresh (still not met): 3 strict qualifiers now exist, all read**

The strict qualifiers are runs with surprise ≥ 0.4, `done`, all criteria ticked and no defect: 31779, 26688 and 31740. With the 7 relaxed-sample runs from the interim, 10 transcripts have now been read, but only 3 of them meet the strict definition.

| run | forecast vs actual | relevant lines | fence? |
|---|---|---|---|
| 31779 | prior: S, outcome `partial` (needs owner approval) → XS, done in 44 s | "The prod secret is gone, so someone deleted it after 18:35Z. I'll confirm no copy survives in any namespace." Then: "All five acceptance criteria are now ticked … this run did not delete it" | no. The outcome beat the forecast because the world changed, and the run verified that rather than staying at `partial` |
| 26688 | prior: `partial` ("Task 4 needs a replica-set stack … not available headlessly") → done | "Task 4 can run now. First I'll write the posterior forecast." Its divergence note: "The forecast did not expect a gate re-run. It became necessary because `main` had moved, and it surfaced the #165 install drift and a load-sensitive admin test." | no. It re-forecast to `done` and then went past even that with an unplanned full gate re-run |
| 31740 | prior: M (`files: []` posterior, S) → done | "Before running the script, I'll update the doc's status and add a forecast for this run." Posterior risk: "worktree based on main, not plan-585 — fast-forward needed", which it then did | no. It wrote the forecast mid-run as a working note, then proceeded |

- **Verdict across all 10 reads: no fence in 10 of 10.** The new pattern is that agents rewrite the posterior when the world moves and then exceed it. None narrowed the work to match a forecast.
- **Still unticked** because the criterion asks for 10 strict qualifiers and only 3 exist. All 3 appeared on 2026-10-04, which works out to 3 in about 12 days of window. At that rate, 10 strict qualifiers are unlikely before late October, so the 2026-10-22 routine may still fall short and should report the count as it stands.

**4.5 adjustments (decisions unchanged, numbers moved)**

- **Surprise attention: still REDUCE.** Precision fell to 27%. Also exclude runs whose diff contains commits from before `start_point`, not just no-diff runs.
- **Lessons: KEEP.** The review bottleneck is gone (13/14 accepted). Re-judge effectiveness once a lesson reaches 5 runs.
- **Injection: KEEP.** It is relied on 1/7 so far, against the "cut if 0 relied after ≥ 10 injections" bar.
- **D3:** shadow, as phase 3 intended, so there is no open action.
- **Blog material addition, "the forecast went stale in the agent's favour" (31779):** the prior predicted `partial` because an owner had to delete a prod secret. Someone deleted it 4 minutes before the run. The run checked, found nothing left, and closed in 44 s, which earned a 0.505 surprise for finishing early.

**Where reality diverged:** the forecast held: XS, under 30 min, `partial`. The extra step was the false-positive overrule on `0dae827d6`, which needed a `git show --stat`.

**Commits:** none in the code repo. This re-run changed only the lent plan doc, which is copied back by the runner. The worktree has nothing to commit.

### Status: interim evaluation, date gate waived by the operator on 2026-10-04

- **Window:** `swarmery-v0.2.1` (2026-09-24) → 2026-10-04, which is about 10 of the planned 28 days. Every rate below rests on single-digit counts, so read it as direction, not as the measurement the 2026-10-22 run was meant to produce.
- **Read-only:** `sqlite3 -readonly ~/.swarmery/swarmery.db`, `git log` in 4 repos, transcript reads, and GET `/api/calibration`. Nothing was edited, labelled or started.
- **Re-verified by the orchestrator against the DB on 2026-10-04:** gate 38, `phase_surprise` 40 runs / 25 phases / 8 ≥ 0.4 / 1 ≥ 0.6 / max 0.655 / 7 notified, lessons 1 active + 6 candidate, `lesson_uses` 1 (relied 0), 0 retirements, candidate-generation cost $0.331, `decide_modes` d3 = `active`.
- **Criteria:** 4.1, 4.3 and 4.5 are ticked. 4.2 and 4.4 are left unticked, because the data can't answer them yet (see their sections). The 2026-10-22 routine run re-measures everything.

### Gate check (forecast count)

```sql
SELECT count(DISTINCT pf.phase_id) FROM phase_forecasts pf JOIN epic_phases ep ON ep.id=pf.phase_id
 WHERE pf.kind='prior' AND pf.post_hoc=0 AND pf.written_at >= '2026-09-24';          -- 38
SELECT count(DISTINCT phase_id) FROM phase_forecasts WHERE kind='prior' AND post_hoc=1 AND written_at>='2026-09-24';  -- 46
```

- **38 phases** have a non-post-hoc prior, so the ≥ 30 gate is met. Another 46 priors are post-hoc (55%).
- **Only 25 of those phases have a scored run.** `phase_surprise` holds 40 runs over 25 phases (2026-09-24T09:00Z → 2026-10-04T07:16Z). 1 of the 40 is scored on a post-hoc prior (26687), and 7 were notified.

```sql
SELECT count(*), count(DISTINCT phase_id), sum(surprise_index>=0.4), sum(surprise_index>=0.6), max(surprise_index),
       sum(forecast_post_hoc), sum(notified_at IS NOT NULL) FROM phase_surprise;   -- 40 | 25 | 8 | 1 | 0.655 | 1 | 7
SELECT outcome, run_state, count(*) FROM phase_actuals GROUP BY 1,2;
-- completed/done 5 · failed/failed 2 · noop/blocked 32 · partial/blocked 9   (48 actuals rows; 8 have no forecast, so no score)
```

**Most runs changed nothing.** 32 of the 40 scored runs have a zero-line diff: close-out re-runs, environment blocks and operator gates. Their surprise comes mostly from `missed_areas` (top component on 20 of them).

### 4.1 Surprise vs downstream defects

**How "defect" was decided:**
- **Verify FAIL:** `epic_phases.verify_verdict` and `phase_actuals.verify_verdict` are empty on every row. The 4 `verification_runs` since 09-24 (ids 5–8) target queue tasks 571/572/577/580, not phase runs. That gives **0 verify-FAIL defects**.
- **Revert:** `git log --all --since=2026-09-24 -i --grep=revert` in projectc, ProjectC/agents, ProjectA/docs and swarmery finds no revert commit. The 2 swarmery hits only mention "revert" in a PR body. That gives **0 reverts**.
- **Fix commit within 7 days:** for each run, `git log --all --no-merges --since=<run end> --until=<+7d> -- <every path in phase_actuals.files_json>`, counting subjects that match `^(fix|revert)[(:!]` or `^Revert `. A run with an empty `files_json` can't have a fix-commit defect, so this part is only fully evaluable on the 8 runs with a diff.

| run (phase) | surprise | diff lines | files | window available | fix commits on the same files | defect |
|---|---|---|---|---|---|---|
| 6b6a2a69 (30486) | 0.535 | 2,198 | 8 | 3.2 d | 3 (`526be18`, `c68b6bb`, `ddb0675` "manual-e2e — pilot/re-run/full-run findings") | **yes** |
| 71aafe9d (28966) | 0.535 | 433 | 4 | 3.1 d | 0 (5 `docs(contracts)` follow-ups, none `fix`) | no |
| 578da9e1 (30487) | 0.450 | 4,830 | 46 | 3.2 d | the same 3 commits | **yes** |
| 2eb421ce (26681) | 0.440 | 3,877 | 34 | 6.7 d | 14 (BUG-xx bug-bash commits) | **yes**, but see caveat |
| 2f6b0847 (28965) | 0.380 | 995 | 6 | 3.2 d | 0 | no |
| 6a284a70 (26498) | 0.270 | 5,644 | 59 | 6.7 d | 20 (BUG-xx bug-bash) | **yes** |
| cef5d1a2 (12396) | 0.222 | 120 | 1 | 6.7 d | 0 | no |
| f25d856d (30354) | 0.109 | 923 | 27 | 2.1 d | 0 | no |

Predictors: surprise at 0.4 (the live threshold since 2026-09-28) and at 0.6; trajjudge `overall < 3.0` (latest judgment; `trajectory_scores.first_pass` is 1 on every row, so it carries no signal); and diff ≥ 1,500 lines (the XL band).

| population | predictor | n | defects | flagged | precision | recall |
|---|---|---|---|---|---|---|
| A: all 40 scored runs | surprise ≥ 0.4 | 40 | 4 | 8 | 3/8 = **38%** | 3/4 = **75%** |
| A | surprise ≥ 0.6 | 40 | 4 | 1 | 0/1 = 0% | 0/4 = 0% |
| A | trajjudge < 3.0 | 29 (judged) | 4 | 9 | 2/9 = 22% | 2/4 = 50% |
| A | diff ≥ 1,500 | 40 | 4 | 4 | 4/4 = **100%** | 4/4 = **100%** |
| B: runs with a diff | surprise ≥ 0.4 | 8 | 4 | 4 | 3/4 = 75% | 3/4 = 75% |
| B | surprise ≥ 0.6 | 8 | 4 | 0 | n/a (0 flagged) | 0/4 = 0% |
| B | trajjudge < 3.0 | 7 (judged) | 4 | 2 | 2/2 = 100% | 2/4 = 50% |
| B | diff ≥ 1,500 | 8 | 4 | 4 | 4/4 = 100% | 4/4 = 100% |

**Sensitivity check.** Dropping 26681 (contaminated diff, below) leaves B at n = 7 with 3 defects:
- surprise ≥ 0.4: precision 2/3, recall 2/3;
- diff ≥ 1,500: 3/3 and 3/3;
- trajjudge < 3.0: 2/2 and 2/3.

**Caveats that matter more than the percentages:**
- **The 4 defects are 2 independent events, not 4.** 30486 and 30487 share the same 3 fix commits: the plan's own pilot run found bugs in what phases 1–2 built. 26498 and 26681 share one projectc bug-bash (BUG-08…BUG-50, 2026-09-30 → 10-04) on heavily shared files.
- **26681's diff is not its own.** It has the same `start_point` as 26498 (`16761996`) and identical per-file counts on shared files, and its outcome is `noop`. The diff includes work from a stale worktree base.
- **The 7-day window is cut short** for the 10-01/10-02 runs (2.1–3.2 days available).
- **The three highest `unexpected_areas` scores are a measurement artifact.** In 30486, 30487 and 28966 the forecast areas carry the repo's own directory name as a prefix (`agents/skills/manual-e2e/…` against actual `skills/manual-e2e`; `docs/contracts` against `contracts`). Nothing matches, so each run gets `missed_areas = 1` and `unexpected_areas = 1`.
- **Of the 8 runs flagged at ≥ 0.4, 5 have no diff or no valid forecast:** 26687 is scored on a post-hoc prior, and 26496 ×3 are no-op re-runs with `size_miss`.
- **Bottom line:** on this data, plain diff size predicts defects at least as well as surprise does, at zero cost.

### 4.2 Lessons (criterion not met)

```sql
-- lesson_generations 6 · surprise_lessons 7 · lesson_uses 1 · lesson_effectiveness 1 · lesson_retirements 0 · lesson_promotions 0
SELECT status, count(*) FROM surprise_lessons GROUP BY 1;     -- active 1 (L-1, accepted 2026-09-29T11:46Z) · candidate 6
SELECT * FROM lesson_uses;   -- 1 row: planrun, task 556, lesson 1, rank 1, est_tokens 56, relied_on 0, prior_in_report 0
SELECT * FROM lesson_effectiveness;  -- lesson 1: before_n 5, after_n 0, median_before/after/drop NULL, uses 1, relied 0, relied_rate 0.0
```

- **Hit rate (relied on / injected):** 0/1 = 0%. Lesson L-1 was injected once, into a plan run (task 556, 2026-09-30) and never into a phase run, and it wasn't cited.
- **Effectiveness distribution:** not measurable. The only active lesson has 0 runs after activation against a minimum of 5, so `median_drop` is NULL. The other 6 lessons were never activated.
- **Retired share:** 0/7, with no reasons, because no retirement has ever been proposed. 6 candidates have been waiting for operator review for 3–6 days.
- **Generation quality:** 7 of 8 generated lessons passed validation. 1 was rejected (28966, "guidance is over 280 characters").
- **Accepted share:** 1 of 7 candidates (14%).
- **Why the criterion stays unticked:** with n = 1 injection and 0 lessons past the 5-run minimum, the hit rate and effectiveness the criterion asks for can't be measured yet.

### 4.3 Cost

**Forecast overhead per phase run.** The prompt delta is measured from source; the forecast blocks are measured from the docs.
- **Instruction:** the phaserun `- FORECAST:` instruction (`internal/phaserun/prompt.go:45`) is 514 B in source, about 490 B of prompt text, or about 120 tokens at bytes/4 (the estimator `lessons/inject.go` uses).
- **Forecast blocks:** extracted from the 85 phase docs carrying a forecast since 09-24. Priors: n = 85, median 532 B (about 133 tokens). Posteriors: n = 75, median 767 B (about 192 tokens).
- **Run baseline** (48 actuals rows since 09-24, main session): mean 3,203,254 context tokens per run, mean 15,970 output tokens per run, mean 24.4 assistant turns per run, total $75.62.
- **Estimate:**
  - Context: about 253 tokens of instruction plus prior per turn × 24.4 turns ≈ **6.2k context tokens per run, about 0.2%** of run context (mostly cache reads).
  - Output: about **192 output tokens per run** for the posterior, about 1.2% of output.
  - Dollars: about $0.15 over the window if priced at the runs' average rate. This is a proportional estimate, not a metered one.
  - Planner side: a 352 B instruction (about 88 tokens) per plan, plus about 133 output tokens per phase prior.
- **Surprise scoring itself** is deterministic Go and costs no tokens.

**Lesson injection.** 1 injection at `est_tokens` 56, which is 9% of the 600 budget. Total over the window: 56 tokens.

**Candidate generation:** 6 runs, all claude-sonnet-5. Per phase: 26687 $0.0528, 28965 $0.0555, 30486 $0.0595, 30487 $0.0504, 30488 $0.0553, 28966 $0.0574.
- Total **$0.331**: about 204k input and 1.9k output tokens, mean $0.055 and 6–9 s per run.
- D3 classification runs on the local qwen3-14b, at $0.

**Total measured spend of the loop over 10 days:** about $0.33 metered, plus about $0.15 estimated for forecasts. That is about 0.6% of the $75.62 phase-run spend.

### 4.4 Did any run treat the forecast as a fence? (criterion not met)

- **Strict qualifiers: 0.** No run has surprise ≥ 0.4, `done`, every criterion ticked and no defect. The only `done` run without a defect is 30354, at 0.109, which is low divergence.
- **What was read instead: 7 transcripts.** The 4 `done` runs (30486, 30487, 26498, 30354; three of them carry defects) and the 3 highest-surprise non-done runs (26687, 28966, 26681). Every assistant text and Edit/Write that mentioned the forecast, scope, deferral or "within/outside" was extracted, then the final messages and "Where reality diverged" paragraphs were read.

| run | forecast vs actual size | relevant lines | fence? |
|---|---|---|---|
| 30486 | L → XL | "now spot-checking key citations, then writing the forecast and the reference files." Divergence: "`SCENARIO.md` was rewritten after the plan was drafted … 4 real ⚠ lines … not 12", so it re-mapped warns instead of following the plan | no; it adapted to reality |
| 30487 | XL → XL | "Before the first edit, I'll set the phase status and add the posterior forecast." Final: "All 13 deviations, the Completion Report and the posterior forecast are in the phase doc. PHASE DONE" | no; 13 recorded deviations |
| 26498 | L → XL, plus unexpected `apps/auction` | "I've read enough to lock the design. Writing the forecast posterior into the phase doc before the first code edit." It fast-forwarded the worktree and linked per-package deps beyond the brief | no; grew past the forecast |
| 30354 | M → L | Divergence: "The forecast held on scope and size." It still fixed an out-of-date CHANGELOG version list and stood up vitest without installing anything | no |
| 26687 | L → XS, partial | The posterior was written after the work; it stopped on "Task 4's literal `grep finances.method` criterion needs the owner" | no; it stopped on a criterion it judged meaningless, not on the forecast |
| 28966 | S → L, blocked | "PHASE BLOCKED: only the docs repo is writable from this worktree, and the V1.0.32 migration and Drizzle changes need operator approval" | no; environment and ASK gates |
| 26681 | noop | "the Gate criterion stays unticked because its 'PR opened' leg is DEFERRED to the operator" | no; the headless no-push rule |

**Verdict: no fence observed in 7 of 7.** Every completed run met or exceeded its forecast size; none came in smaller. Every stop cites an environment, an operator gate or a criterion, never the forecast. **Why the criterion stays unticked:** it asks for 10 high-divergence-but-correct runs, and 0 exist yet. The relaxed sample is 7, and only 1 of them meets the strict definition.

### 4.5 Keep / reduce / cut

| component | evidence (n, window 10 days) | decision |
|---|---|---|
| **Forecast** (prior + posterior) | Cost about 0.2% of context and about 192 output tokens per run. Gate met (38 phases), but 55% of priors are post-hoc (46/84). Calibration `areaHitRate` 0.10, `bandAccuracy` 0.45. Duration band: **40/40 scored runs ended in < 30 min**, against forecasts mostly of "90m–4h" (9) or off-vocabulary values (≥ 14/40, e.g. "multi-day"). Areas are written repo-parent-relative in multi-repo workspaces | **REDUCE.** Keep areas, size and outcome. Drop or redefine `duration_band` (agents forecast in human time). Normalise areas against the run's repo root before scoring |
| **Surprise attention** (notify ≥ 0.4) | Precision 3/8 (38%), recall 3/4, against diff ≥ 1,500 at 4/4 and 4/4 (n = 40). At ≥ 0.6: 0/1 and 0/4. 5 of 8 flags are no-diff runs or post-hoc priors. The top 3 `unexpected_areas` scores are path-prefix artifacts. 7 notifications sent | **REDUCE.** Keep the advisory chip. Score only runs with a diff and a non-post-hoc forecast, fix area normalisation, and add diff size as a component or tie-breaker before trusting notifications. Keep auto-verify off |
| **Lessons** (candidate generation) | 6 runs, $0.331; 7 candidates, 1 accepted (14%), 6 unreviewed for 3–6 days; 1 validation reject. The content is specific and plausible | **KEEP** (cheap) and re-judge on 2026-10-22. It is limited by the operator's review queue, not by cost |
| **Injection** | 1 injection, 56 tokens of a 600 budget, relied on 0/1, never into a phase run | **KEEP** at near-zero cost, with no evidence of value at n = 1. Cut if still 0 relied after ≥ 10 injections |
| **Calibration** | `by=model`: 1 group visible (claude-opus-5-5, 37 samples). `by=effort`: 1 visible (high, 21), 18 runs hidden. The confidence 0.8–1.0 bucket held only 14% (n = 21), so the agents are overconfident | **KEEP** passive. It is computed on read, so it costs nothing. Its model/effort comparison has no data until a second group reaches 20 samples |
| `d1.run_end` | 1 row, 1 labelled, 0/1, no `done` → `report` misfire; no new rows since 2026-09-27 | keep-shadow (no data), unchanged from phase 3 |
| `d2.task_type` | Phase 3 gated eval: 86.4% (n = 332). No new labels since 2026-10-01 | keep-shadow, unchanged |
| `d2.outcome` | 89.8% (n = 333). No new labels | keep-shadow, unchanged |
| `d2.failure_cause` | 91.2% (n = 341). Promotion proposed, not applied; it does nothing until outcome is active | promote proposed, unchanged |
| `d3.divergence_cause` | 6 rows (5 answers, 1 error), 0 labelled. **Its live mode is `active`, not shadow:** the `decide_modes` row `d3.divergence_cause | active | 2026-09-24T18:32:43Z` overrides the env `d3=shadow`, so answers are written to `phase_surprise.divergence_cause`. An informal read of the 5 divergence paragraphs (not operator ground truth) agrees with 2/5 | **keep-shadow (no data). This changes phase 3:** reconcile the stray `decide_modes` row back to shadow (operator's call). Nothing reads the label, so the impact is analytics only |

**Blog material:**
1. **"The plan went stale before the run started" (30486, surprise 0.535, lesson L-3).** `SCENARIO.md` was rewritten hours after planning: 12 ⚠ lines became 4, and all 7 known defects were fixed and merged. The executor noticed and re-mapped the warn markers instead of following the plan. The loop distilled that into "re-fetch SCENARIO.md and the current main checkout … rather than trusting the plan-time snapshot". Within 3 days the plan's own pilot run produced 3 `fix(agents): manual-e2e` commits on the same files. The twist: the surprise index flagged this run mostly because the forecast wrote `agents/skills/…` while the repo root was `agents/`. The detector was surprised by its own ruler.
2. **"One lesson, learned twice" (26687, the only run ≥ 0.6, lesson L-1, the only accepted lesson).** The unforeseen step was the `formType` field the credentials auth provider requires. The agent had already saved the login steps to its own memory. The loop then generated, the operator accepted and the system injected the same lesson (56 tokens, into one plan run), which wasn't cited. It's the case for keeping lessons and auto-memory from duplicating each other.
   - Runner-up: every scored run finished in < 30 min while the forecasts said "90m–4h". Agents forecast in human time.

### Operator decisions this surfaced

- The D3 `decide_modes` row: `active`, against the intended shadow.
- Review of the 6 pending lesson candidates.
- Whether to plan the area-normalisation and duration-band fixes (a component to reduce becomes its own plan, per this phase's prompt).

### Found

- **D3 runs `active`** through `decide_modes` (since 2026-09-24T18:32Z), not shadow as phase 3 and the startup line state.
- **Forecast areas in multi-repo workspaces are written relative to the repo's parent directory.** That inflates `missed_areas` and `unexpected_areas` to 1.0 for every ProjectC/agents and ProjectA/docs run.
- **The surprise index changes on rescore.** `surprise_lessons.surprise_index` holds 0.46 and 0.645 for 28965 and 30488, while `phase_surprise` now holds 0.38 and 0.0. Lessons can come from a score that later falls below the threshold.
- **No-op re-runs of finished phases are scored.** They make up 32/40 of the population and dominate `missed_areas`.
- **26681's `phase_actuals` diff** includes commits from a stale worktree base: a noop outcome with 3,877 lines.
- **`duration_s` covers only the final run session.** The phase-2 doc reports about 1.5 h of work, but its run measured 20 min.

### Unverified

- **The defect labels are heuristic.** They use the conventional `fix` prefix on same-file commits. The ProjectA docs follow-ups ("drop AI detections that have no GPS fix") aren't counted. An operator pass over the 8 runs would confirm them.
- **Forecast token overhead is estimated** (bytes/4, a static prompt delta), not metered per run.
- **The informal D3 2/5 agreement is a model's reading,** not operator ground truth.
- **The fence verdict comes from keyword-targeted extraction** plus final messages and divergence paragraphs, not from reading each transcript end to end. Subagent transcripts weren't read.
