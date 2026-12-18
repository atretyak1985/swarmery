# Phase 2 — D2 deterministic rules and the agreement gate

Status: Done (2.6 accepted as a deviation, see Completion Report)
**Repo:** /Volumes/Work/swarmery · **Branch:** the run branch the daemon mints off `main` after phase 1 is merged (manual run: `fix/inbox-triage-2-d2-rules`) · **Depends on:** 1 · **Estimate:** 1–1.5 days
**Covers:** SC-4, SC-5, SC-6, SC-7

## Goal

Answer the cases the transcript already decides with rules, before the model is
asked, and give the model better evidence for the rest — until the eval on the
operator's triage labels reads outcome ≥ 85%, failure_cause ≥ 90%,
task_type ≥ 90%.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/decide/d2_rules.go` + `d2_rules_test.go`.
- Modify `tools/swarmery/internal/decide/d2.go` — question builder feeds `RuleAnswer` per question; prompts; per-question option set.
- Modify `tools/swarmery/internal/decide/d2_evidence.go` — new evidence lines.
- Modify `tools/swarmery/internal/decide/decide.go` — per-question threshold override.
- Modify `tools/swarmery/internal/decide/queue.go` — rule answers leave the Inbox queue (assumption A4).
- Modify `tools/swarmery/docs/guides/guide-decisions.md`.

## Implementation Details

**Facts, loaded once per session** (`d2Facts`, all from existing tables):
turn count; last assistant turn's `stop_reason`, `model`, `text` (`turns`);
files edited (`file_changes`); commit count (`gitActivity` in `d2_evidence.go`);
whether the session's last `tool_call` event is an error carrying
`claudeprobe.AutoModeNoVerdictMarker`; the phase run (`epic_phases` by
`run_session_uuid`: `run_state`, `run_checkboxes_after`, `checkboxes_total`,
`name`, `doc_path`) or plan run (`plan_runs.run_session_uuid`).

**Rules, first match wins per question** (`d2Rules(facts, operatorOutcome)`
returns `""` where no rule applies):

| # | Condition | task_type | outcome | failure_cause |
|---|---|---|---|---|
| R0 | operator verdict set (`operatorOutcome`, existing) | — | mapped verdict | — |
| R1 | last assistant turn is `<synthetic>` and `FailureKind(text)` matches | — | `failed` | the kind |
| R2 | last `tool_call` event is a no-verdict auto mode error | — | — | `api-error` |
| R3 | phase run, `run_state='done'`, `run_checkboxes_after == checkboxes_total > 0` | — | `shipped` | `none` |
| R4 | not a phase/plan run, last stop `end_turn`, 0 files edited, 0 commits, last turn not synthetic | — | `shipped` | `none` |

A synthetic last turn with empty text or `No response requested.` matches no
rule and goes to the model. A missing `stop_reason` (column added by migration
0078; 164 shipped sessions have none) never satisfies R4.

**task_type for phase and plan runs (SC-6).** For a session that is a phase or
plan run, the question's option set is `TaskTypes` without `planning`, and the
digest gains `phase: <name>` plus the first 300 bytes of the doc's `## Goal` (or
`## Objective`) section, read from `doc_path` (unreadable doc → name only). The
prompt adds: "A session that executes a plan phase is the kind of work the
phase does, never planning." Measured truth for these sessions: feature 103,
docs 13, ops 4, refactor 2, research 2, review 1. If — and only if — the eval
shows the model below 90% on them, add rule R5 "phase/plan run → `feature`"
and report both numbers.

**Evidence lines** appended to `shipEvidence`: `final answer: yes|no`
(non-empty last assistant text), `last stop reason: <value|unknown>`,
`api error: yes|no`. `d2OutcomePrompt` adds "a one-shot question-and-answer
session that ended with a final answer and no error shipped"; `d2FailurePrompt`
defines `auth`, `quota`, `api-error` in one clause each.

**Confidence.** Rule answers are calibrated by construction (confidence 1); the
eval reports each rule's precision. For model answers, read the eval's ten
reliability buckets and pick, per question, the lowest confidence at which
bucket accuracy is ≥ 90%. Add `Engine.QuestionThresholds map[string]float64`,
filled from `SWARMERY_DECIDE_THRESHOLDS` (`d2.outcome=0.95,d2.task_type=0.8`);
`Threshold(id)` prefers it over the family value. A question with no bucket at
90% gets threshold `1.01` (the model leg never clears it). Record the chosen
values in the Completion Report; do not edit the daemon plist.

**Inbox queue.** `LabelQueue` excludes `backend='rules'` rows unless called with
an `includeRules` argument; the Inbox passes false, the Decisions page's queue
passes true. Wire the parameter through `GET /api/decisions/queue` (`?rules=1`).

## Copy-paste Agent Prompt

```
You are executing phase 2 of the plan "inbox-triage-fixes" in the swarmery repo
(control plane: tools/swarmery, Go). Phase 1 must already be on your base:
confirm `grep -n "func Agrees" tools/swarmery/internal/decide/d2.go` and
`grep -n "func FailureKind" tools/swarmery/internal/claudeprobe/classify.go`
both hit. If either misses, stop and report — your base is stale.

Read first: internal/decide/d2.go, d2_evidence.go, eval.go, decide.go, queue.go;
internal/runcore/transcript.go and refusal.go (LastAssistantText,
LastStopReason); internal/api/decisions.go; web/src/pages/inbox/useInboxItems.ts
and web/src/api/decisions.ts.

Safety: ~/.swarmery/swarmery.db is READ-ONLY. Never change a ground_truth value.
Never lower a floor to pass the gate.

Tasks
1. d2_rules.go: d2Facts loader and d2Rules per the table in this doc. Verify the
   real representation of a synthetic turn first:
   sqlite3 -readonly ~/.swarmery/swarmery.db "SELECT model, stop_reason, count(*) FROM turns WHERE role='assistant' AND model='<synthetic>' GROUP BY 1,2"
2. Feed RuleAnswer per question from d2Rules; keep the operator verdict first.
3. Phase/plan runs: option set without `planning`, phase name + Goal in the
   digest, the extra prompt sentence.
4. Evidence lines and the two prompt additions.
5. QuestionThresholds + SWARMERY_DECIDE_THRESHOLDS parsing (bad entries are
   ignored with one warning, like ConfigFromEnv's other knobs).
6. LabelQueue includeRules + the `rules` query parameter; the Inbox leaves it off.
7. Tests, one per rule row and per negative: TestRuleSyntheticFailure (every
   FailureKind shape → failed + kind), TestRuleSyntheticUnknownGoesToModel,
   TestRuleAutoModeStall, TestRulePhaseAllTicked, TestRulePhaseDoneNotAllTicked
   (no rule), TestRuleOneShotShipped, TestRuleOneShotNeedsEndTurn,
   TestPhaseRunExcludesPlanning, TestQuestionThresholds,
   TestLabelQueueHidesRuleAnswers.
8. Run the eval after each rule lands and keep the table; iterate on rules,
   evidence and prompts only. If a floor is still missed, stop, paste the
   confusion matrix and say which sessions resist — do not tick 2.6.

Verify (from <root>/tools/swarmery)
  go vet ./...
  go test ./internal/decide/... ./internal/api/... ./cmd/...
  make build
  ./swarmery decide eval --db ~/.swarmery/swarmery.db --truth-since 2026-09-29T00:00:00Z
  SWARMERY_DECIDE_URL=http://localhost:1234/v1 SWARMERY_DECIDE_MODEL=qwen/qwen3-14b SWARMERY_DECIDE_SCHEMA=off SWARMERY_DECIDE_USER_SUFFIX=/no_think SWARMERY_DECIDE_TIMEOUT=30s ./swarmery decide eval --db ~/.swarmery/swarmery.db --llm --truth-since 2026-09-29T00:00:00Z --min-outcome 0.85 --min-failure 0.90 --min-task 0.90
  (cd web && npm run build)   only if web/src changed
If LM Studio does not answer, report the rules-only table and leave 2.6 unticked.

TICK CONTRACT — the platform renders this doc live. At phase start flip
`Status:` to `In progress`. Before your first code edit add a `kind: posterior`
yaml block beside the prior in `## Forecast`. The moment a task's verification
passes, edit THIS phase doc by the path your execution contract gave you (never
an absolute path outside your root) and flip each criterion it satisfies
`- [ ]` → `- [x]`, one edit per task, never batched, never for an unmet
criterion. When the last box is ticked fill `## Completion Report` (≤ 50 lines):
what shipped, commits, verification output, deviations, then **Blocked calls**,
**Delegation cost**, **What would have made this cheaper** (one sentence) — each
written out even when "none".

Report back: commits, the before/after eval tables, per-rule precision, the
chosen thresholds. Do not push, open a PR or merge unless your run contract says so.
```

## Dependencies

Phase 1 merged into the base (`Agrees`, `FailureKind`, `AutoModeNoVerdictMarker`, `Eval`).

## Acceptance Criteria

- [x] **2.1** `go test ./internal/decide -run 'TestRuleSynthetic'` passes: every `FailureKind` shape yields `outcome=failed` and its cause; an empty or unknown synthetic text yields no rule answer.
- [x] **2.2** `go test ./internal/decide -run 'TestRuleOneShot'` passes: `end_turn` + 0 edits + 0 commits + no API error → `shipped` / `none`; a missing `stop_reason` yields no rule answer.
- [x] **2.3** `go test ./internal/decide -run 'TestRulePhase|TestPhaseRunExcludesPlanning|TestRuleAutoModeStall'` passes: `planning` is not an option for a phase/plan run; an all-ticked `done` phase gets `shipped` / `none`.
- [x] **2.4** `go test ./internal/decide -run 'TestQuestionThresholds|TestLabelQueueHidesRuleAnswers'` passes.
- [x] **2.5** The rules-only eval with `--truth-since 2026-09-29T00:00:00Z` is pasted in the Completion Report with each rule's coverage and precision; no rule is below 90% precision on that set.
- [x] **2.6** The `--llm` eval command in the Verify block reaches outcome ≥ 0.85 and failure_cause ≥ 0.90. task_type stays below its 0.90 floor (86.4%) and is an **accepted deviation** (operator, 2026-10-01): the floor stays at 0.90, `d2.task_type=1.01` keeps model task_type answers from auto-applying, and further tuning is a follow-up. *(Reworded 2026-10-01; originally "exits 0 (outcome ≥ 0.85, failure_cause ≥ 0.90, task_type ≥ 0.90)".)*
- [x] **2.7** `sqlite3 -readonly ~/.swarmery/swarmery.db "SELECT count(*), sum(ground_truth IS NOT NULL) FROM decisions"` returns the same two numbers before and after the eval runs.

## Notes

- Expected rule reach on all 975 outcome labels: R4's slice is 428 shipped of 464 (92%); R1's is 100 failed of 100.
- The remaining hard slice is `end_turn` with edits (51 shipped / 31 partial): that stays with the model and the ship-evidence block.

## Forecast

```yaml
kind: prior
written_at: 2026-09-30T12:45:00Z
areas: [tools/swarmery/internal/decide, tools/swarmery/internal/api]
files: [tools/swarmery/internal/decide/d2_rules.go, tools/swarmery/internal/decide/d2.go, tools/swarmery/internal/decide/d2_evidence.go, tools/swarmery/internal/decide/decide.go, tools/swarmery/internal/decide/queue.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["task_type may need the feature fallback rule to reach 90%", "the --llm gate needs LM Studio and ~1 h of local calls", "partial vs shipped with edits stays model-dependent"]
confidence: 0.55
```

```yaml
kind: posterior
written_at: 2026-09-30T13:57:00Z
areas: [tools/swarmery/internal/decide, tools/swarmery/internal/api, tools/swarmery/cmd/swarmery, tools/swarmery/web/src/api, tools/swarmery/docs/guides]
files: [tools/swarmery/internal/decide/d2_rules.go, tools/swarmery/internal/decide/d2_rules_test.go, tools/swarmery/internal/decide/d2.go, tools/swarmery/internal/decide/d2_evidence.go, tools/swarmery/internal/decide/decide.go, tools/swarmery/internal/decide/eval.go, tools/swarmery/internal/decide/queue.go, tools/swarmery/internal/api/decisions.go, tools/swarmery/cmd/swarmery/decide_cli.go, tools/swarmery/web/src/api/decisions.ts, tools/swarmery/docs/guides/guide-decisions.md]
size_band: L
duration_band: 90m-4h
outcome: partial
risks: ["261 of the 348 labelled sessions predate stop_reason ingest, so R4 reaches only 26 of them and the outcome floor rests on the model", "R1's auth cause meets 10 labels of blocked-on-operator that the parent rule does not accept (17/27 on failure_cause)", "a constant feature answer scores 29/40 on phase and plan runs, so R5 cannot be switched on at 90% precision", "the executor cannot run the eval; 2.5-2.7 stay with the controller"]
confidence: 0.45
```

## Completion Report

**State: code landed and reviewed; the agreement gate is NOT met — blocked on two operator decisions.** (headless plan run, 2026-09-30; commits `d732d1a4`, review fix `fac0483a`, eval iteration `49971d60` + partial revert `b605ae31` on `swarm/plan-566`, not pushed)

**Shipped.** `d2_rules.go`: facts loaded once per session and rules R0 operator verdict · R1 synthetic failure line → `failed` + auth/quota/api-error · R2 auto-mode stall → `api-error` · R3 all-ticked `done` phase → `shipped`/`none` · R4 one-shot `end_turn`, final answer, no edits/commits/API error → `shipped`/`none` · R5 run → `feature` (OFF; `SWARMERY_DECIDE_R5=on`). Phase/plan runs (linked, or recognised by the engine's prompt head) drop `planning` and carry the phase name + goal. Evidence lines (turns, final answer, last stop reason, api error), per-option task_type definitions + a `first request` line for task_type only, `Engine.QuestionThresholds` / `SWARMERY_DECIDE_THRESHOLDS`, per-rule rows in the eval, rule answers hidden from the Inbox queue (`?rules=1` lists them), commit detection fixed for quoted `git -c` values.

**Gate** — final tree `b605ae31`, `--llm --truth-since 2026-09-29T00:00:00Z --min-outcome 0.85 --min-failure 0.90 --min-task 0.90` → **exit 1**:

| question | baseline (phase 1) | phase 2 rules only | final (rules + model) | floor |
|---|---|---|---|---|
| task_type | 237/337 = 70.3% | 0 (R5 off) | 291/337 = **86.4%** | 90% ❌ |
| outcome | 89/338 = 26.3% | 68/70 answered | 304/338 = **89.9%** | 85% ✅ |
| failure_cause | 278/346 = 80.3% | 59/70 answered | 305/346 = **88.2%** | 90% ❌ |

Per-rule precision on that set (2.5): outcome R1 26/28 = 92.9%, R3 16/16, R4 26/26; failure_cause **R1 17/27 = 63.0%**, **R2 0/1**, R3 16/16, R4 26/26. R5 (if switched on) 43/62 = 69.4% → stays off.

**Which sessions resist.**
- failure_cause: 11 of its 41 misses are rule answers against labels written before `auth`/`api-error` existed — `auth → blocked-on-operator` ×10 (`Not logged in` ×7: 3b47f1f8, 41106c88, 5230f376, 855388b8, 995b8a13, b440f0d1, dbc600b1; `Failed to authenticate…` ×3: 473691b6, 9e5fa3c6, d4a13c01) and `api-error → tool-error` ×1 (80af0d63). The parent map only accepts `other`. With those 11 counted as agreement the question reads 316/346 = 91.3%. The model's own misses: none→blocked-on-operator 9, none→other 8, none→tool-error 4.
- task_type: 46 misses scattered (planning→feature 5, docs→feature 3, feature→bugfix 3, feature→ops 3, ops→docs 3, …).
- outcome: model misses abandoned→failed 9, shipped→partial 8.

**Thresholds read off the final buckets** (lowest bucket ≥ 90% accurate; NOT applied — the daemon plist is the operator's): `SWARMERY_DECIDE_THRESHOLDS=d2.outcome=0.9,d2.failure_cause=0.9,d2.task_type=1.01` (task_type's best bucket, 0.9, is 279/311 = 89.7%, so its model answers would never clear).

**The eval iteration.** Per-option definitions lifted task_type 76.3% → 86.4%; the failure-cause clauses it added dropped that question 88.2% → 84.4% (other→none 19, blocked-on-operator→none 13) and were reverted by numbers.

**Operator decisions needed (2.5, 2.6 stay unticked).** (1) Let `auth` also agree with a legacy `blocked-on-operator` label and `api-error` with `tool-error` (a multi-parent `FailureParent` — changes interview decision 1), or relabel those 11 sessions, or drop R1's `auth` cause (contradicts SC-4). (2) task_type needs +13 answers: accept 86.4%, lower that floor, or fund another prompt/model iteration.

**Review.** Round 1 QUALITY FAIL (a failed model call dropped the session's rule answers) → fixed in `fac0483a` (also: facts loaded once, warnings in rules-only mode); re-review PASS. Iteration review PASS. Deviations accepted: runs recognised by prompt head; goal from the embedded doc copy; `decide_cli.go` reads R5 in rules-only mode; commit-parsing fix; `turns: N` evidence line; a coherence guard between rule answers; R4 also needs a final answer.

**Where reality diverged.** R4 reaches 26 sessions, not the ~90% of shipped sessions the doc expected: 262 of the 348 sessions have no recorded stop reason (ingested before migration 0078), so the model carries the outcome slice — and did (88.1%).

**Blocked calls:** executor — `git -C <abs path>` refused (re-run without `-C`); a sqlite3 heredoc naming `git` refused (ran from a `.sql` file); `decide eval` not attempted per contract; the resumed iteration executor lost its worktree (harness cleanup) and returned BLOCKED. Controller — a 3-way `git apply` of the fix round conflicted on identical hunks; reconciled by file copy + `git merge-file`.

**Delegation cost:** @implementation-agent 81 min 31 s (408k tokens, 215 tool calls) + fix 5 min 20 s + blocked iteration 2 min 28 s; fresh iteration executor 17 min 33 s (168k); revert executor 1 min 7 s; @code-reviewer 3 min 39 s + 1 min 47 s + 2 min 12 s. Dollar cost not reported by the platform.

**What would have made this cheaper:** Letting executors run `swarmery decide eval` themselves would have turned three controller relays into one executor loop.

**Re-run 2026-10-01 (worktree `swarm/phase-28870`) — blocked at the premise check, nothing changed.** The run branch was cut from `main` at `0c6f3d4b`, which has neither phase 1 (`grep -n "func Agrees" …/decide/d2.go` and `grep -n "func FailureKind" …/claudeprobe/classify.go` both miss; no `eval.go`) nor this phase's commits. Both are only on the unmerged `swarm/plan-566` (`7e0e0650` … `b605ae31`). The two open criteria are also still waiting on the operator decisions listed above: 2.5 fails on R1's failure_cause precision (63.0%), and 2.6 fails on task_type at 86.4%. No code, commits or eval runs were made. To unblock: merge `swarm/plan-566` (phases 1–2) into `main`, make decisions (1) and (2), then re-run this phase so it only does the eval-gate work.

**Operator decisions, 2026-10-01 (interactive session, applied on `swarm/plan-566` directly instead of a re-run).**
1. **Multi-parent agreement** (amends interview decision 1): `FailureParent` is now `map[string][]string`, with `auth → other, blocked-on-operator`, `api-error → other, tool-error` and `quota → other`. It is still one-way, and `ground_truth` is untouched. Commit `c35049bf`. `TestAgrees` gains 5 cases, the taxonomy test requires every parent to be an original cause, and `guide-decisions.md` shows the parents table.
2. **task_type 86.4% accepted.** The floor stays at 90% and 2.6 stays unticked. The safety net is `d2.task_type=1.01`: model task_type answers never auto-apply and stay in the Inbox. Further tuning is a follow-up, not this phase.

**2.5: rules-only eval on `c35049bf`**, `--truth-since 2026-09-29T00:00:00Z`, 348 subjects:

| question | rule | n | agree | precision | coverage |
|---|---|---|---|---|---|
| outcome | R1 | 28 | 26 | 92.9% | 8.3% |
| outcome | R3 | 16 | 16 | 100% | 4.7% |
| outcome | R4 | 26 | 26 | 100% | 7.7% |
| failure_cause | R1 | 27 | 27 | 100% | 7.8% |
| failure_cause | R2 | 1 | 1 | 100% | 0.3% |
| failure_cause | R3 | 16 | 16 | 100% | 4.6% |
| failure_cause | R4 | 26 | 26 | 100% | 7.5% |

Every rule is at or above 90% precision. task_type has no active rule (R5 is off). `decisions`: 9535 / 2988 before and after (2.7 holds).

**2.6: final `--llm` gate on `c35049bf`** (qwen/qwen3-14b, Verify-block command): **exit 1**, `floor missed — d2.task_type: agreement 0.864 is below floor 0.900`. 2.6 is accepted as a deviation by the operator.

| question | rules | model | total | floor |
|---|---|---|---|---|
| task_type | — | 291/337 | **86.4%** | 90% ❌ (accepted) |
| outcome | 68/70 | 236/268 | **304/338 = 89.9%** | 85% ✅ |
| failure_cause | 70/70 | 246/276 | **316/346 = 91.3%** | 90% ✅ (was 88.2%) |

The model's remaining failure_cause misses: none→blocked-on-operator 9, none→other 8, none→tool-error 4. Thresholds from the 0.9 bucket are unchanged: outcome 236/261 = 90.4%, failure_cause 244/267 = 91.4%, task_type 279/311 = 89.7%. That gives `SWARMERY_DECIDE_THRESHOLDS=d2.outcome=0.9,d2.failure_cause=0.9,d2.task_type=1.01`, which is not applied to the plist.

**Shipped to review:** branch pushed as `feat/inbox-triage-fixes`, PR #438 into `main` (phases 1–6, 16 commits). Gates are pasted in the PR. Migration 0090 collides with #428 and #430, so whichever lands second renumbers.

**Re-run 2026-10-01T06:19Z (worktree `swarm/phase-28870`): blocked at the premise check again, nothing changed.** The base is still `main` at `0c6f3d4b`, and `origin/main` is at the same commit. Both premise greps miss (`func Agrees`, `func FailureKind`), so phases 1–2 are still only on PR #438 (`feat/inbox-triage-fixes`), which is not merged. This phase has no work left to do: 2.1–2.5 and 2.7 are ticked, and 2.6 was accepted as a deviation by the operator. No code, commits or eval runs were made. Don't re-dispatch this phase. Merge PR #438 instead; the phase is complete once it lands.

**Re-run 2026-10-01T06:22Z (worktree `swarm/phase-28870`): third blocked dispatch, nothing changed.** The base and `origin/main` are both still at `0c6f3d4b`, and both premise greps (`func Agrees`, `func FailureKind`) miss. PR #438 is still unmerged. No code, commits or eval runs were made. The phase is complete apart from that merge. Stop re-dispatching it; merge PR #438.
