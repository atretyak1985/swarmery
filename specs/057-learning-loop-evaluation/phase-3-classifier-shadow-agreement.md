# Phase 3: classifier shadow agreement

**Repo:** `/Volumes/Work/swarmery` (config only, unless promoting a question) · **Branch:** `main` · **Depends on:** — · **Estimate:** 1 h of analysis, plus the operator's labelling over weeks
**Moved from:** opus-5-5-and-learning-loop 9.6, 9.7 and the phase-9 agreement criterion (SC-18)
**Revised:** 2026-10-01, by inbox-triage-fixes phase 8 (criterion 8.7). D2 is now measured by `swarmery decide eval` instead of the stored-answer SQL, and the sample gate now applies per question. Edited directly in markdown, at the operator's instruction, rather than through the dashboard revise wizard. The pre-revision copy is in that plan's `reports/`.

## Objective

Decide, per classifier question (D1 run end; D2 task type, outcome and failure; D3
divergence cause), whether it stays in `shadow` or goes `active`. Measure what it
paid for.

## Design

- **Collection.** Live since 2026-09-24. `SWARMERY_DECIDE_URL=http://localhost:1234/v1`
  and `SWARMERY_DECIDE_MODEL=qwen/qwen3-14b` are set in
  `~/Library/LaunchAgents/com.swarmery.daemon.plist`. D1 runs at a 0.85 threshold,
  D2 and D3 at 0.60, all in shadow.
- **Ground truth.** The operator labels the right answer per decision on the
  dashboard's Decisions page, which writes `decisions.ground_truth`. Only labels
  written on or after 2026-09-29 are the operator's own triage. The 2026-09-26
  bulk labels came from an unidentified client (see the fifth dispatch below),
  so D2 is **gated on `--truth-since 2026-09-29T00:00:00Z`**. The full label set
  is reported beside it, but it does not gate anything.
- **D2 agreement: `swarmery decide eval`.** Labelled sessions are never re-asked,
  so the stored `answer = ground_truth` comparison keeps old answers forever and
  cannot move after a classifier fix. The eval re-asks the current classifier
  (rules first, then the model) over the latest label per (subject, question).
  It counts `failure_cause` agreement through the parent map (`auth` ↔
  `blocked-on-operator`, `api-error` ↔ `tool-error`, either ↔ `other`). It is
  read-only:

  ```bash
  SWARMERY_DECIDE_URL=http://localhost:1234/v1 SWARMERY_DECIDE_MODEL=qwen/qwen3-14b \
  SWARMERY_DECIDE_SCHEMA=off SWARMERY_DECIDE_USER_SUFFIX=/no_think SWARMERY_DECIDE_TIMEOUT=30s \
    swarmery decide eval --db ~/.swarmery/swarmery.db --llm --truth-since 2026-09-29T00:00:00Z
  swarmery decide eval --db ~/.swarmery/swarmery.db --llm          # all labels, reported only
  ```

  Per question it reports agreement, a rules/model split with precision, top
  confusions and confidence buckets. Read the per-question thresholds off the
  buckets: the lowest bucket that is ≥ 90% accurate, or `1.01` when no bucket
  reaches it (the model answer then never auto-applies).
- **D1 and D3 agreement: the SQL below** (clean window). Neither has an eval
  replay:

  ```sql
  SELECT question_id, count(*) AS n, sum(ground_truth IS NOT NULL) AS labelled,
         sum(ground_truth IS NOT NULL AND answer = ground_truth) AS agree,
         sum(error IS NOT NULL AND error <> '') AS errors
    FROM decisions GROUP BY 1;
  ```

- **Promotion rule (from phase 9, unchanged; applied per question):** `active`
  only with ≥ 50 labelled samples, ≥ 90% agreement, and no `done` → `report`
  misfire for D1 that would have started a wrong continuation. A question below
  50 labelled is recorded as `keep-shadow (no data)` and **does not block the
  others**. A promotion is proposed, never applied by the executor; it goes
  into the report as `SWARMERY_DECIDE_<Q>=active`, plus a
  `SWARMERY_DECIDE_THRESHOLDS` line taken from the eval's buckets.
- **Payoff (9.7):**
  - D1: early stops recovered and wrong continuations, from `run_events` next to
    the D1 decisions.
  - D2: retro-analysis tokens before and after, for the same window length.
- **Known issue.** LM Studio does not enforce `json_schema` for the MLX Qwen3 build.
  Off-list answers (`report-step`) are recorded as errors. If `errors / n > 20%`,
  switch to a GGUF build before counting.

## Agent prompt

> Measure the swarmery decision classifier's shadow agreement.
> Read first: this doc; the archived `phase-9-decision-classifier.md` (promotion
> rule and the 2026-09-24 setup note); `tools/swarmery/internal/decide/decide.go`
> (`ConfigFromEnv`, question ids).
>
> 1. Run the agreement SQL with `sqlite3 -readonly ~/.swarmery/swarmery.db` for
>    D1 and D3. Then run the two `swarmery decide eval` commands from Design for
>    D2 (LM Studio must answer on :1234; if it doesn't, report rules-only numbers
>    and stop). If a question has fewer than 50 labelled samples, record
>    `keep-shadow (no data)` for it and continue with the others. Do not label
>    samples yourself.
> 2. Per question, report n, labelled, agreement %, error %, and for D1 any
>    `done` → `report` disagreements. For D2, report the gated table, the
>    all-labels table, the rules/model split and the thresholds read off the
>    buckets.
> 3. For each question that meets the rule, propose `active` by setting
>    `SWARMERY_DECIDE_<Q>=active` in the plist, together with its
>    `SWARMERY_DECIDE_THRESHOLDS` entry. That change needs the operator's
>    approval: propose it, never apply it.
> 4. Compute the 9.7 payoff numbers.
> 5. Report back with the tables and a keep-shadow / promote / cut decision per
>    question.

## Acceptance criteria

- [x] **3.1** The agreement table (n, labelled, agreement %, error %) is recorded
  for every question. D2 comes from `swarmery decide eval` (gated on labels since
  2026-09-29, with the all-labels table beside it). A question with fewer than
  50 labelled samples is recorded as `keep-shadow (no data)`. *(Revised
  2026-10-01: the gate was "≥ 50 per question, else stop".)*
- [x] **3.2** No question goes `active` below 90% agreement or with a D1 `done` →
  `report` misfire. Each question's decision is recorded with its numbers.
- [x] **3.3** Payoff is recorded as **not measurable while no question is `active`**, with the reason and where it gets measured.
  D1 has 1 decision and no continuation to attribute. D2 in shadow writes no `session_labels` (`internal/decide/d2.go:323`), and `retro_analyses` has no token source, so "retro-analysis tokens before and after" has no "after".
  The payoff is measured in phase 4 (4.3 already covers the token overhead), or after the first promotion.
  *(Accepted deviation, 2026-10-02. The original wording, "D1 early stops recovered and wrong continuations, and D2 retro-analysis tokens before and after for the same window", could never be met in shadow, and it blocked phase 4, which depends on phase 3.)*

## Forecast

The doc had no `kind: prior` block to mirror; the posterior below uses the
standard shape.

```yaml
kind: posterior
areas: [swarmery.db decisions (read-only), swarmery.db run_events (read-only), internal/decide]
size_band: xs          # analysis only; no code or plist change
duration_band: "<30m"
outcome: blocked       # step 1 gate: 0 labelled samples on every question (needs >= 50)
risks:
  - no ground truth yet: the operator has not labelled any decision
  - D1 and D3 have 0 rows, so their agreement is undefined
  - D2 error rate is 50% overall, above the 20% gate, and the cause is truncation, not the known off-list issue
confidence: 0.9
```

Third dispatch, 2026-09-24T18:08Z, after the #384 fix:

```yaml
kind: posterior
areas: [swarmery.db decisions (read-only, created_at >= 17:57:51Z), internal/decide/local.go]
size_band: xs          # analysis only; no code or plist change
duration_band: "<30m"
outcome: blocked       # 1 clean row in 10 min, 0 labelled; gate needs >= 50 labelled per question
risks:
  - the clean window is 10 minutes old, so there is no ground truth yet
  - the only clean row is a 5 s timeout; LocalTimeout is a hard-coded const with no env knob
confidence: 0.95
```

Fourth dispatch, 2026-09-26T19:13Z, two days into the clean window:

```yaml
kind: posterior
areas: [swarmery.db decisions + run_events + epic_phases + session_labels (read-only), internal/decide/d2.go, internal/decide/d1.go]
size_band: xs          # analysis only; no code or plist change
duration_band: "<30m"
outcome: blocked       # D2 now has >= 50 labelled each, but D1 and D3 still have 0 rows, so the step-1 gate stops the phase
risks:
  - D2 agreement is far below 90% on all three questions, so nothing can be promoted
  - labels are arriving in bulk (~300/min) during the run, so the numbers move between queries
  - the D2 payoff has no "after": in shadow mode session_labels stays empty, and retro_analyses stores no token counts
confidence: 0.9
```

## Completion Report

### Latest: sixth dispatch, 2026-10-01 ~13:00 local, after the revision (inbox-triage-fixes 8.7)

**Status: decided per question, nothing applied.** This is the first dispatch under the revised gate. D2 was replayed by `swarmery decide eval` (binary `e01563ee`, qwen/qwen3-14b on LM Studio). The plist and `decide_modes` are untouched and nothing was labelled. Reports: `…/2026/09/30/inbox-triage-fixes/reports/shadow-agreement-eval-llm-{since,all}-2026-10-01.txt`.

#### D2: gated on the operator's labels (since 2026-09-29, 348 subjects; exit 1 on the task_type floor, as expected)

| question | labelled | replayed | agree | agreement | rules n / precision | model n / precision | bucket 0.9 (model) |
|---|---|---|---|---|---|---|---|
| `d2.task_type` | 337 | 332 | 287 | **86.4%** | 0 / — | 332 / 86.4% | 275/307 = 89.6% |
| `d2.outcome` | 338 | 333 | 299 | **89.8%** | 68 / 97.1% (R1 92.9%, R3 100%, R4 100%) | 265 / 87.9% | 233/258 = 90.3% |
| `d2.failure_cause` | 346 | 341 | 311 | **91.2%** | 68 / 100% | 273 / 89.0% | 241/264 = 91.3% |

5 subjects per question were skipped as zero-turn sessions. The stored-answer SQL gives 71.2%, 26.0% and 75.7% on the same labels; that is the gap the revision exists for. Top confusions: task_type `planning → feature` ×5; outcome `abandoned → failed` ×9 and `shipped → partial` ×8; failure_cause `none → blocked-on-operator` ×9 and `none → other` ×8.

#### D2: all labels (reported, not gated)

1001 subjects; exit 0 (no floors given).

| question | labelled | replayed | agree | agreement | rules n / precision | model n / precision | bucket 0.9 (model) |
|---|---|---|---|---|---|---|---|
| `d2.task_type` | 988 | 981 | 861 | 87.8% | 0 / — | 981 / 87.8% | 834/909 = 91.7% |
| `d2.outcome` | 968 | 961 | 827 | 86.1% | 550 / 96.5% | 411 / 72.0% | 292/396 = 73.7% |
| `d2.failure_cause` | 976 | 969 | 839 | 86.6% | 550 / 97.5% | 419 / 72.3% | 298/396 = 75.3% |

**The model leg diverges between the two label sets.** On the operator's labels the model scores 87.9% on outcome and 89.0% on failure_cause. On all labels it scores 72%, because the 2026-09-26 bulk labels (unidentified labeller, see the fifth dispatch) disagree with it. The rule answers hold on both sets (96.5–100%). Task type goes the other way: 91.7% in the 0.9 bucket on all labels, against 89.6% on the operator's.

#### D1 and D3 (SQL, clean window, snapshot 2026-10-01 ~12:50 local)

| question | n | labelled | agree | errors |
|---|---|---|---|---|
| `d1.run_end` | 1 | 1 | 0 | 0 |
| `d3.divergence_cause` | 6 | 0 | 0 | 1 |

D3 is no longer starved. Its first 5 answers came on 2026-10-01 (`code-differs` ×2, `spec-wrong` ×3); `phase_surprise` now has 32 runs, 1 of them ≥ 0.6. D1's only row is still decision 3316 (`report-with-next-step` vs `blocked`), which is not a `done` → `report` misfire.

#### Decisions (3.2)

| question | decision | numbers |
|---|---|---|
| `d1.run_end` | keep-shadow (no data) | 1 labelled of 50; 0/1; no misfire |
| `d2.task_type` | keep-shadow | 86.4% < 90%; no bucket reaches 90%, so threshold `1.01` |
| `d2.outcome` | keep-shadow | 89.8%, 0.2 pt short. In active mode with threshold 0.9 the answers that would apply (rules plus model ≥ 0.9) are 299/326 = 91.7%, but the rule gates on overall agreement |
| `d2.failure_cause` | **promote: proposed, not applied** | 91.2% of 341 on the gated set, with ≥ 50 labelled. Threshold 0.9 (91.3% bucket). The promotion has **no effect on its own**: `session_labels` is written only when `d2.outcome` is active (`internal/decide/d2.go:323`). So apply it together with outcome, once outcome clears 90%. Caution: on all labels the model's 0.9 bucket is 75.3%. Before applying, confirm the gated-set result holds on more of the operator's labels |
| `d3.divergence_cause` | keep-shadow (no data) | 6 rows, 0 labelled |

**Proposal for the operator (not applied).** When `d2.outcome` qualifies, promote D2 with `SWARMERY_DECIDE_THRESHOLDS=d2.outcome=0.9,d2.failure_cause=0.9,d2.task_type=1.01`. Modes are per family in env (`SWARMERY_DECIDE_D2=active` turns on all three D2 questions). The task_type threshold `1.01` then keeps its model answers out, so they write `unknown`. A per-question mode is a `decide_modes` row, not an env var; the doc's `SWARMERY_DECIDE_<Q>` wording means the family.

#### Payoff (3.3)

Still not computable. `session_labels` has 0 rows (D2 is in shadow, outcome is not active), D1 has 1 decision and no continuation to attribute, and `retro_analyses` has no token source. 3.3 stays open.

**Delegation cost:** none; run inline by the controller. Two eval replays against the local model, with no API spend.
**What would have made this cheaper:** knowing up front that the eval prints progress every 50 sessions to stderr; I redirected stderr to a file and waited blind. The all-labels replay took ~70 min.


### Fifth dispatch, 2026-09-27T21:07Z UTC — still BLOCKED at step 1; label provenance checked

**Status: BLOCKED at step 1.** D1 has 1 row and D3 has 0, against a gate of
≥ 50 labelled per question. The D2 verdicts from the fourth dispatch hold on
roughly 2.8× the labels. Nothing is promoted, the plist is untouched, nothing is
labelled, and there is no code change. 3.1–3.3 stay unticked.

#### Agreement table (3.1), clean window (`created_at >= '2026-09-24T17:57:51Z'`)

`sqlite3 -readonly ~/.swarmery/swarmery.db`, snapshot 2026-09-27T21:07:40Z.

| question | n | labelled | agree | agreement % | errors | error % | labelled ≥ 0.60 | agree ≥ 0.60 |
|---|---|---|---|---|---|---|---|---|
| `d1.run_end` | 1 | 1 | 0 | 0.0% | 0 | 0.0% | 1 | 0 |
| `d2.task_type` | 1208 | 690 | 359 | **52.0%** | 8 | 0.7% | 667 | 355 (53.2%) |
| `d2.outcome` | 1200 | 627 | 93 | **14.8%** | 93 | 7.8% | 595 | 84 (14.1%) |
| `d2.failure_cause` | 1107 | 624 | 298 | **47.8%** | 4 | 0.4% | 593 | 294 (49.6%) |
| `d3.divergence_cause` | 0 | 0 | 0 | n/a | 0 | n/a | 0 | n/a |

- **D1's only row** is decision 3316 (`phaserun:26681`, 2026-09-27T19:11Z):
  answer `report-with-next-step`, ground truth `blocked`, confidence 0.61. It is
  a disagreement but not a `done` → `report` misfire.
- **`run_events` since the cutoff:** 8 `blocked` and 1 `continuation`.
  `session_labels` still has 0 rows.
- **No new D2 labels since 2026-09-26T19:18Z,** while the question keeps
  collecting. The labelled share is now ~52–57% and falling.

#### Label provenance (the fourth dispatch's open question)

- **Two writers exist** for `decisions.ground_truth`:
  - `internal/decide/d1.go:177`, the automatic D1 labeller, which writes what
    the run actually did. It wrote D1's 1 row.
  - `POST /api/decisions/{id}/truth` (`internal/api/decisions.go:100`), which
    only accepts one of the question's own options (`ValidateTruth`). It wrote
    every D2 label.
- **The D2 labels are bulk writes, not clicks.** All 1,947 were written between
  2026-09-26T18:07:52Z and 19:18Z, up to 498 in a single minute. The Decisions
  page (`web/src/pages/Decisions.tsx`) labels one row per click and has no bulk
  control.
- **The client is not identified.**
  - No Claude Code transcript under `~/.claude/projects` or
    `~/.claude-work/projects` contains a POST to the truth endpoint in that
    window.
  - The daemon logs (`~/.swarmery/logs/swarmery.{out,err}.log`) carry no
    timestamps and don't log HTTP requests.
- **The labels are not copies of the classifier.** Agreement with the model's
  answer is 49%, 15% and 48%, and no rules baseline exists (`rule_value` is
  empty on every labelled D2 row).
  - So an agent echoing the model is ruled out.
  - An independent heuristic or another model is not ruled out.
  - The distribution fits both a person and a heuristic: outcome `shipped`
    441/634, failure `none` 437/626, task `docs` 250/697.
- **Consequence:** until the operator confirms the labeller, D2 agreement is
  "agreement with an unknown labeller". It doesn't matter for this dispatch,
  because every D2 question is below 90% under any labeller. It does matter
  before any future promotion.

#### Decisions (3.2): unchanged from the fourth dispatch

| question | decision | numbers |
|---|---|---|
| `d1.run_end` | keep-shadow | 1 labelled of 50; 0/1 agree; no `done` → `report` misfire |
| `d2.task_type` | keep-shadow; fix the digest | 52.0% of 690 |
| `d2.outcome` | cut, or redesign the input (add evidence of whether the work shipped) | 14.8% of 627; 7.8% off-list |
| `d2.failure_cause` | keep-shadow; fix with outcome | 47.8% of 624 |
| `d3.divergence_cause` | keep-shadow; wired, but gated out (see below) | 0 rows ever |

#### Why D3 has 0 rows: wired, but no run has reached its threshold

- **Wiring is correct.** `cmd/swarmery/main.go:2202` builds
  `lessons.CauseClassifier` and hooks it into `scorer.Scored` next to the lesson
  generator.
- **The call is gated in `internal/lessons/cause.go` `AfterScore`:**
  - the source is not a backfill;
  - the engine is configured and D3's mode is not `off`;
  - `Threshold` is set and `surprise_index >= Threshold`;
  - the doc's Completion Report has a "Where reality diverged" paragraph
    (`LoadInput`, `internal/lessons/prompt.go:100`).
- **The threshold is the surprise-notification threshold.**
  - `main.go:2168` passes `surpriseCfg.NotifyAt` to lessons.
  - The default is `DefaultNotifyAt = 0.6` (`internal/surprise/config.go:29`).
  - The plist does not set `SWARMERY_SURPRISE_NOTIFY`.
- **Live data** (read-only, 2026-09-27T21:10Z UTC):
  - `phase_surprise` has 20 scored runs over 11 phases, all `run-end` or
    `run-end-settled`, with no backfills.
  - The highest `surprise_index` is **0.44**, and 0 runs are ≥ 0.6. By bucket:
    0.0×2, 0.1×1, 0.2×9, 0.3×4, 0.4×4.
  - 7 of those 11 phases already have a "Where reality diverged" paragraph, so
    the index is the only gate that fails.
- **Same gate, same effect on lessons:** `lesson_generations`,
  `surprise_lessons` and `lesson_uses` all have **0 rows**.
- **D3 is not broken; it is starved.** It fills only if a run scores ≥ 0.6, or
  if the operator lowers the threshold. Lowering it means setting
  `SWARMERY_SURPRISE_NOTIFY` in the plist, for example to `0.4`. That also
  changes when notifications fire and makes more runs eligible for lesson
  generation (tokens). It is the operator's call.

#### Payoff (3.3)

Still not computable, for the reasons in the fourth dispatch. There is 1 D1
decision and no D1 continuations to attribute. D2 in shadow writes no
`session_labels`, and `retro_analyses` has no token source.

### Fourth dispatch, 2026-09-26T19:14Z — still BLOCKED at step 1, but D2 now has real numbers

**Status: BLOCKED at step 1.** D1 (`d1.run_end`) and D3 (`d3.divergence_cause`)
still have **0 rows** in the clean window, so the "≥ 50 labelled per question"
gate cannot be met. All three D2 questions pass the sample-size gate, and all
three fail the 90% agreement gate by a wide margin. **Nothing is proposed for
`active`.** I left the plist untouched, labelled nothing, and made no code
change.

#### Agreement table (3.1): D2 recorded, D1 and D3 empty

Clean window only (`created_at >= '2026-09-24T17:57:51Z'`),
`sqlite3 -readonly ~/.swarmery/swarmery.db`, snapshot at 2026-09-26T19:14:39Z.
The last two columns cover labelled rows that are calibrated with confidence
≥ 0.60, which are the only answers `active` mode would write.

| question | n | labelled | agree | agreement % | errors | error % | labelled ≥ 0.60 | agree ≥ 0.60 |
|---|---|---|---|---|---|---|---|---|
| `d1.run_end` | 0 | 0 | 0 | n/a | 0 | n/a | 0 | n/a |
| `d2.task_type` | 694 | 245 | 114 | **46.5%** | 4 | 0.6% | 236 | 111 (47.0%) |
| `d2.outcome` | 690 | 211 | 33 | **15.6%** | 63 | 9.1% | 203 | 32 (15.8%) |
| `d2.failure_cause` | 627 | 208 | 106 | **51.0%** | 3 | 0.5% | 198 | 105 (53.0%) |
| `d3.divergence_cause` | 0 | 0 | 0 | n/a | 0 | n/a | 0 | n/a |

Every D2 error rate is under the 20% gate, so no GGUF swap is needed. The #384
fix (`schema=off` plus `/no_think`) held: truncations are gone. What remains
is 4 timeouts at 5 s, 63 off-list `ended` answers, and 3 off-list
`process-violation` answers.

**Labels were moving during the run.** Label writes by minute were 95 at
18:07, 100 at 18:41, 168 at 19:13 and 301 at 19:14 (UTC, 2026-09-26). An
earlier snapshot, at about 19:13Z, showed 132, 117 and 114 labelled with
agreement of 50.0%, 13.7% and 50.0%. Both snapshots give the same verdicts.

#### Where each question goes wrong (top confusions, answer → label)

- **`d2.outcome`**
  - `abandoned` → `shipped`: 135 of 211.
  - `abandoned` → `failed`: 21.
  - The classifier says `abandoned` for almost everything, while the labels
    are mostly `shipped` (171 of 211).
  - The mean confidence is 0.914, so the classifier is confidently wrong.
    Raising the threshold would not help.
  - Likely cause, from reading `internal/decide/d2.go:135-155` (not
    verified):
    - The prompt is "How did the session end?".
    - The digest holds only the title, the start and end timestamps, and a
      1500-byte tail of the last message.
    - The digest also has a bare `ended: <ts>` line, which fits the 63 `ended`
      answers.
    - Nothing in the digest shows whether the work shipped, so the model reads
      "stopped" as `abandoned`.
  - The rules answer (`operatorOutcome[sessions.outcome]`) is empty for every
    labelled row, so there is no rules baseline to compare with.
- **`d2.task_type`**
  - `feature` → `docs`: 61.
  - `bugfix` → `docs`: 24.
  - `planning` → `docs`: 11.
  - `docs` is the most common label (115 of 245), but the classifier almost
    never answers it.
  - `review` is reliable: 86 of 87.
- **`d2.failure_cause`**
  - `tool-error` → `none`: 30.
  - `none` → `other`: 24.
  - `context-exhausted` → `none` and `scope-misread` → `none`: 10 each.
  - The classifier invents failure causes for sessions that the labels say
    shipped cleanly.

#### Per-question decision (3.2): nothing promoted, criterion left open

| question | decision | numbers |
|---|---|---|
| `d1.run_end` | keep-shadow (no data) | 0 rows. In the clean window `run_events` has 1 `blocked` event and 0 `continuation` events, and 1 phase run ended (`blocked`). D1 is only asked on the rules' `continue` branch (`d1.go` `Ambiguous`: `end_turn` with unticked criteria), and no run reached that branch. There are no `done` → `report` misfires, because there are no rows. |
| `d2.task_type` | keep-shadow; fix the digest before re-measuring | 46.5% of 245 is below 90%. The `docs` class is effectively never predicted. |
| `d2.outcome` | **cut, or redesign the input** | 15.6% of 211, with 9.1% off-list answers and confidence ≥ 0.9 while wrong. The input carries no signal about outcome. Keep it in shadow only if the digest gains that signal (commits, ticked criteria, PR state). |
| `d2.failure_cause` | keep-shadow; fix together with outcome | 51.0% of 208. It depends on the same missing outcome signal, since `none` only means something once "did it ship" is known. |
| `d3.divergence_cause` | keep-shadow (no data) | 0 rows. No scored divergence was classified in two days. |

The negative half of 3.2 holds, because no question goes `active`. I still
left the checkbox unticked: D1 and D3 have no numbers to decide on, and the
criterion asks for a decision backed by numbers for every question.

#### Payoff (3.3): not computable, and structurally so for D2

- **D1:** 0 decisions, so there are no early stops recovered and no wrong
  continuations. The only `continuation` event ever recorded (2026-09-24
  09:07:04Z) predates D1 collection.
- **D2:** in shadow mode the labeler never writes `session_labels`
  (`d2.go:157` returns unless the outcome question is `active`), and the table
  has **0 rows**. Retro therefore consumed nothing from D2, so there is no
  "after". `retro_analyses` also has no token columns
  (`id, window_from, window_to, scope, digest_sha256, markdown, citations,
  status, error, …`). Even after promotion, "retro-analysis tokens before and
  after" needs a token source, such as the retro session's own usage through
  `planning_session_uuid`, which this phase has not defined.

#### Found

- **Label provenance.** Labels arrive at up to about 300 per minute. That is
  bulk writing through `POST /api/decisions/:id` (`internal/api/decisions.go`,
  the only D2 ground-truth writer), not clicks on the Decisions page. If an
  automated labeller wrote them, the table measures agreement between two
  models, not agreement with ground truth. The operator should confirm who or
  what labelled these rows before any promotion rests on them.
- **Label skew.** `d2.task_type` has 115 of 245 labels as `docs`, which is
  plausible for this repo, since many sessions edit plan and markdown docs.
  The taxonomy's `docs` class may still need a clearer definition in the
  prompt.

#### To unblock

1. **D2:** add outcome evidence to the digest, for example commits in the
   window, `checkboxes_done/total`, a PR opened or merged, or the operator's
   `sessions.outcome` when set. Then re-measure on a fresh window. This is a
   code change, and the operator decides.
2. **D1:** it needs phase runs that end with `end_turn` and unticked criteria
   but no blocked line. At the current phase-run rate (one settled run in two
   days) it will take weeks to collect 50. Either accept that pace or seed
   runs.
3. **D3:** confirm that the D3 caller is wired and reachable; it has 0 rows
   ever.
4. **3.3:** define the token source for "retro-analysis tokens" before D2
   promotion, or the payoff stays unmeasurable.

---

### Earlier dispatches (2026-09-24)

**Status: BLOCKED at step 1.** There are 0 labelled samples for every question,
and the gate needs ≥ 50. Per the agent prompt, I stopped and am reporting the
counts. I labelled nothing, changed nothing in the plist, and made no commits:
this phase is analysis only and touched no tracked repo file.

### Agreement table (3.1): not met

`sqlite3 -readonly ~/.swarmery/swarmery.db`, 2026-09-24, around 11:55Z.
Collection window: 09:15:33Z to 11:36:14Z (about 2 h 20 min).

| question | n | labelled | agree | agreement % | errors | error % |
|---|---|---|---|---|---|---|
| `d1.run_end` | 0 | 0 | 0 | n/a | 0 | n/a |
| `d2.task_type` | 12 | 0 | 0 | n/a | 7 | 58% |
| `d2.outcome` | 5 | 0 | 0 | n/a | 0 | 0% |
| `d2.failure_cause` | 5 | 0 | 0 | n/a | 4 | 80% |
| `d3.divergence_cause` | 0 | 0 | 0 | n/a | 0 | n/a |
| **all** | 22 | 0 | 0 | n/a | 11 | 50% |

D1 `done` → `report` disagreements: none are possible yet, because there are no
D1 rows.

**Re-run, 2026-09-24 around 12:00Z (second dispatch).** The gate is unchanged:
still 0 labelled on every question. Collection now runs to 11:51:24Z, with 6 new
D2 rows from one more retro pass. D1 and D3 are still at 0 rows.

| question | n | labelled | agree | errors | error % |
|---|---|---|---|---|---|
| `d2.task_type` | 14 | 0 | 0 | 7 | 50% |
| `d2.outcome` | 7 | 0 | 0 | 0 | 0% |
| `d2.failure_cause` | 7 | 0 | 0 | 5 | 71% |
| **all** | 28 | 0 | 0 | 12 | 43% |

The one new error is the same off-list `"blocked-operator` truncation described
below. The new successful answers (`ops`, `planning`, `abandoned`, `none`) are
all single-token options, so the bias finding still holds.

### Per-question decision (3.2): all stay in shadow, criterion left open

No question was proposed for `active`. The plist is untouched and every question
is still in shadow. I left 3.2 unticked because none of these decisions rests on
labelled agreement numbers.

| question | decision | why |
|---|---|---|
| `d1.run_end` | keep-shadow | 0 rows. D1 only fires on the rules' `continue` branch (`internal/phaserun/service.go:1052`, `internal/planrun/service.go:619`). The only `continuation` event in `run_events` is at 09:07:04Z, 8 minutes before collection started. The 5 `blocked` events since then end the run before D1 is asked. |
| `d2.task_type` | keep-shadow, fix errors before counting | 58% errors: 4 truncations and 3 timeouts at 5 s |
| `d2.outcome` | keep-shadow | 0% errors, but 0 labelled out of 5 |
| `d2.failure_cause` | keep-shadow, fix errors before counting | 80% errors |
| `d3.divergence_cause` | keep-shadow | 0 rows: no scored divergence was classified in the window |

### Payoff (3.3): not computable

- **D1:** 0 decisions, so there are no early stops recovered and no wrong
  continuations to attribute.
- **D2 retro-analysis tokens, before and after:** the "after" window is about
  2 h 20 min old and nothing in it is labelled, so a same-length comparison
  would say nothing. Measure again once 3.1 is met.

### Finding: the D2 errors are truncated replies, not the documented off-list issue

The Design section expects off-list answers from the unenforced `json_schema`
and prescribes a GGUF build as the fix. The error rows show something else:

- `no JSON object in reply " \"ref"` (3×), `" \"bug"`, `" \"tool"` (2×). These
  are the first token of the multi-token options `refactor`, `bugfix` and
  `tool-error`, with no closing quote. Every successful answer is a single-token
  option (`planning`, `review`, `other`, `partial`, `abandoned`, `none`).
- Likely cause: `max_tokens: 64` (`internal/decide/local.go:118`) is spent on
  Qwen3's hidden thinking, and LM Studio's reasoning parser strips that thinking
  out of `content`. The reply then gets cut off right after the answer's first
  token. The 3 timeouts at the 5 s `LocalTimeout` (`local.go:18`) fit the same
  cause.
- Only 1 error is a true off-list answer: `"blocked-operator` (2×, for
  `blocked-on-operator`).
- **Consequence:** the collected data is biased. Multi-token answers are dropped
  systematically, so labelled agreement would overstate accuracy on
  single-token classes. Swapping to a GGUF build may not fix this. Disabling
  thinking would fix it, for example with `/no_think` or
  `chat_template_kwargs.enable_thinking=false`. A larger `max_tokens` or timeout
  would also fix it. This is a code or config change outside this phase's scope,
  so the operator decides.

### Where reality diverged

The plan assumed data had been collected over weeks and that only the analysis
was left. In reality collection is 2 h old, nothing is labelled, and D1 and D3
have never fired. The 20% error gate is breached for a different reason than
the one the plan documents.

### To unblock

1. Fix the truncation described above. Until then, every multi-token D2 answer
   is lost.
2. Let collection run until each question has ≥ 50 rows. D1 needs phase runs
   that reach the `continue` branch.
3. Label them on the dashboard's Decisions page, then re-run this phase.

### Update 2026-09-24T17:57:51Z: truncation fixed, clean collection starts now

The truncation above had a different cause from the one diagnosed here, which
was verified against the live LM Studio:
- **With the enum schema,** the reply ends at the option's first unique prefix
  (`"ref`) with `finish=stop` after 8 tokens, even with `max_tokens=512`.
- **Without the schema,** Qwen3 spends the whole budget on hidden thinking and
  returns nothing. `chat_template_kwargs.enable_thinking=false` is ignored,
  and `json_object` mode is rejected with a 400.

The fix, #384 (merged as `51cf427a`), adds two opt-in knobs:
`SWARMERY_DECIDE_SCHEMA=off` and `SWARMERY_DECIDE_USER_SUFFIX=/no_think`.
Both are now set in the daemon plist. Startup line:
`decide: local=… schema=off suffix="/no_think" …`. Live probe: 7 of 7 correct,
including every multi-token option that failed (`report-with-next-step`,
`question-for-operator`, `refactor`, `bugfix`).

**Count agreement only for rows with `created_at >= '2026-09-24T17:57:51Z'`.** Earlier rows are
biased: multi-token classes were dropped as errors. Adjusted query:

```sql
SELECT question_id, count(*) n, sum(ground_truth IS NOT NULL) labelled,
       sum(ground_truth IS NOT NULL AND answer = ground_truth) agree,
       sum(error IS NOT NULL AND error <> '') errors
  FROM decisions WHERE created_at >= '2026-09-24T17:57:51Z' GROUP BY 1;
```

### Re-run 2026-09-24T18:08Z (third dispatch): still blocked, clean window only 10 minutes old

This run used the adjusted query with `created_at >= '2026-09-24T17:57:51Z'`
(`sqlite3 -readonly ~/.swarmery/swarmery.db`).

| question | n | labelled | agree | errors | error % |
|---|---|---|---|---|---|
| `d2.task_type` | 1 | 0 | 0 | 1 | 100% |
| `d1.run_end`, `d2.outcome`, `d2.failure_cause`, `d3.divergence_cause` | 0 | 0 | 0 | 0 | n/a |

- **3.1 is not met.** There is 1 clean row and 0 labelled. The gate needs
  ≥ 50 labelled per question. I labelled nothing.
- **3.2: every question stays in shadow.** I proposed nothing and left the
  plist untouched. The criterion stays unticked, because none of these
  decisions rests on labelled agreement numbers.
- **3.3 is not computable.** D1 has no rows, and D2's "after" window is
  10 minutes long.
- **The one clean row is not a truncation.** Row 36 (18:01:54Z) is
  `local: Post ".../chat/completions": context deadline exceeded`, which is the
  5 s `LocalTimeout` (`tools/swarmery/internal/decide/local.go:18`). Row 35
  (17:57:28Z, just before the cutoff) failed the same way.
  - LM Studio is up and lists `qwen/qwen3-14b`.
  - The `decisions` table does not store the prompt, so I can't tell a cold
    model load from a long retro-digest prefill.
  - `LocalTimeout` is a const with no env override. `Local.Timeout` exists
    (`local.go:31`), but `ConfigFromEnv` never sets it.
  - If D2 timeouts keep showing up in the clean window, they will push the
    error rate past 20%, and the operator will need a
    `SWARMERY_DECIDE_TIMEOUT` knob (a code change, outside this phase).
- **No commits.** This phase is analysis only, and the worktree has no tracked
  changes.

**To unblock (unchanged):** let the clean window collect ≥ 50 rows per
question, then label them on the Decisions page, then re-run this phase. Watch
the D2 timeout rate in the meantime.

**Phase closed 2026-10-02.** 3.1 and 3.2 were ticked on 2026-10-01 (sixth dispatch, after the revision). 3.3 is reworded as an accepted deviation: payoff can't be measured in shadow, and that wording blocked phase 4 indefinitely. Decisions stand: `d2.task_type` / `d2.outcome` keep-shadow; `d2.failure_cause` promotion proposed but not applied (no effect until `d2.outcome` is active); D1 / D3 keep-shadow (no data).
