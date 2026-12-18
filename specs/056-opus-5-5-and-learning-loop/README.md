# Swarmery on Opus 5.5 + predictive learning loop (Sept 2026 → Q4)

**Started:** 2026-09-23 · **Status:** archived

**Task-id:** 2026-09-23-opus-5-5-and-learning-loop
**Source:** 2026-09-23 audit of `main` @ `2151242` (after PR #366 model cutover; two parallel audits — prompt layer and control plane — key claims re-checked by hand), the operator's decision on Jev, and the operator's idea from Jeff Hawkins' *On Intelligence* (2004): intelligence is prediction; attention and learning happen where prediction fails.
**Repo:** `/Volumes/Work/swarmery` (`plugins/**`, `tools/swarmery`, `evals/`)

## Objective

Three tracks, one direction: make swarmery the part of the system that gets
smarter over time even though the model's weights do not.

- **A. Opus 5.5 readiness (phases 1–8).** PR #366 moved every model id to
  `claude-opus-5-5`. The rest: honest costs, effort and model chosen on purpose
  for every headless run, "done" decided by evidence instead of exit code,
  safeguard fallbacks made visible, and prompts retuned for a model that thinks
  on every turn and follows named stops. Ends in release checkpoint 1.
- **B. Local decision classifier (phase 9).** The "System One" pattern without
  Jev: cheap typed decisions around Claude runs, local by default, shadow first.
- **C. Predictive learning loop (phases 10–17).** Forecast → actuals → surprise
  → attention → lessons → targeted injection → verification and forgetting.
  Ends in release checkpoint 2 and a keep/cut evaluation.

## Track A — Opus 5.5 readiness

### Audit findings (verified 2026-09-23)

| # | Finding | Evidence | Sev |
|---|---------|----------|-----|
| A1 | 1h cache writes billed at 5m rate ($5 vs $8 on 5.5). Claude Code writes 1h cache, so this under-bills nearly every cache write by 37.5%. | `internal/ingest/record.go:45` reads only `cache_creation_input_tokens`; `config/pricing.json:7` claims 5m dominates; our own `docs/jsonl-format.md:225` shows `ephemeral_1h_input_tokens: 6935, ephemeral_5m: 0` | P0 |
| A2 | Fast-mode turns billed at standard rate. `-fast` price rows only match ids containing `-fast`; transcripts mark it as `usage.speed`. | `jsonl-format.md:228`; no Go reads `speed` | P1 |
| A3 | Most headless runs pass no `--effort` (planning, phaserun, planrun, dispatch, verify, provision, probe, routines, handoff, trajjudge, resume). Own tests say the CLI default then is xhigh, the level where 5.5 thinks most. The `Effort` fields on improve/extract/retroanalysis are never set. | `internal/runcore/*` has no effort; `extract_test.go:624`, `improve/runner_test.go:68` | P1 |
| A4 | Phaserun/planrun stamp `done` on exit 0; stdout discarded; `PHASE DONE/BLOCKED`, `PLAN DONE` never read; no continuation turn. 5.5 often ends unattended turns with a report. | `phaserun/service.go:626-629`, `planrun/service.go:479-482` | P1 |
| A5 | Default phase/plan run sends no `--model` → account default (Fable, ~2.5× cost). | `phaserun/service.go:310-330`, `Plans.tsx:418` | P1 |
| A6 | `model_refusal_fallback` system records dropped; no `stop_reason`; `sessions.model` = first model only, so "model the run actually used" is wrong after a fallback. | `ingest.go:656`, `record.go:33-39`, `api/epics.go:73` | P1 |
| A7 | `ModelFallback` fires on nearly every Agent dispatch (alias `opus` vs id `claude-opus-5-5` string compare); main-session downgrade never detected. | `hooks/post-tool-observe.sh:47,65-70` | P1 |
| A8 | `pre-model-switch.sh` can block a safeguard-initiated downgrade (exit 2 without a recorded pass verdict); post hook gives no warning. | `pre-model-switch.sh:60-79`, `post-model-switch.sh:98-126` | P1 |
| A9 | Session-budget hook tells the model in caps to CLOSE the session at 240k tokens. 5.5 obeys named stops, so long runs halt there. | `post-tool-observe.sh:97` | P1 |
| A10 | No stop/continue rule anywhere (CLAUDE.md, tech-lead, run-plan). tech-lead accepts subagent output on existence, not evidence; no closing table; no "Unverified" field. | `tech-lead.md:70-71,105-110` | P1 |
| A11 | 23 `<thinking>` tags in 9 pack agents; `templates/verbose-instructions.md` demands narrated plans ("CRITICAL: Always explain every step"). Duplicates reasoning, invites `reasoning_extraction` refusals, produces "announce next step, no tool call" turns. | e.g. `uav-pack/agents/edge-python-specialist.md:100`, `core/templates/verbose-instructions.md:3,11-27,120` | P1 |
| A12 | Effort `high` on 7 opus core agents + 2 pack agents; 5.5 medium ≈ Opus 5 high. code-reviewer asks for P2/P3 and has `Task, Agent` in tools. | `code-reviewer.md:5,7,38-39` | P1 |
| A13 | Ukrainian all-caps preflight copied into 5 agents with retro statistics; `[PE/` tags (≈97) and "Opus reserved for orchestration" notes survive in 7 pack agents. | `implementation-agent.md:14-48`, `tech-lead.md:79-103` | P1 |
| A14 | Evals run every agent on Haiku 4.5 (`max_tokens: 1024`); opus agents never tested on 5.5; no effort sweep. | `evals/promptfooconfig.yaml:12-14` | P2 |
| A15 | `model-upgrade` routine calls nonexistent `economics --current-model` (error hidden by `2>/dev/null`); modeleval matches `model = ?` exactly, so `claude-opus-5-5[1m]` rows miss. | `config/routines/model-upgrade.json:46`, `cmd/swarmery/main.go:555` | P2 |
| A16 | Stale labels: Plans picker "opus 5 — default", Fable "~2×"; statusline effort list lacks xhigh/max, thinking badge meaningless; `needsBackfill` fires on thinking-only turns. | `Plans.tsx:419,421`, `statusline.sh:31-34,451`, `Chat.tsx:320-324` | P2 |

**Checked and fine:** ingest selects content blocks by type (empty thinking
blocks are harmless); per-turn pricing uses `turns.model`; activity/idle status
is time + process based, not text based; no hard-coded context/output limits;
no Messages API calls besides OAuth usage, and evals send no `thinking` /
`tool_choice`, so none of 5.5's four API breaking changes apply; no "think
hard/ultrathink" lines anywhere; core agents have no all-caps walls.

### Track A decisions

1. **Cost truth first.** A1/A2 make every dashboard number and every modeleval
   comparison wrong, so they ship first and are followed by a full re-ingest
   (`recost` cannot fix them: the 5m/1h split is not stored today).
2. **Effort is a first-class run parameter**, resolved like model:
   request → phase doc `**Effort:**` → env `SWARMERY_<ENGINE>_EFFORT` → engine
   default. Phase 2 ships provisional defaults (probe/extract low, verify/dispatch
   medium, phaserun/planrun/planning high, improve/retro high); phase 7 replaces
   them with measured values.
3. **"Done" is decided by evidence, not exit code.** Engines already count
   acceptance checkboxes; combine that with the ending line read from the
   stored transcript (as dispatch does) and resume the same session with a
   targeted continuation (max 2). This follows Anthropic's harness guidance for
   5.5: treat a text-only end of turn as a report.
4. **Downgrades are events, not errors.** A safeguard fallback is the harness
   working as designed; we record and show it, never block it, and price each
   turn by its own model (already true).
5. **Prompt layer: named stops, evidence, less ceremony.** One stop/continue
   rule in CLAUDE.md, mirrored in tech-lead and run-plan; subagent claims
   checked against evidence; review = blockers only; no reasoning-in-output
   requests anywhere.
6. **Measure before locking.** Effort values in agent frontmatter and engine
   defaults are locked only after the phase-7 sweep on 5.5.

## Track B — local decision classifier

- `internal/decide`: rules → local OpenAI-compatible model on swarmery-server
  (LM Studio, schema-constrained output, logprob confidence) → optional Haiku,
  off by default. Every call persisted to `decisions`; per-question
  `off|shadow|active`, default shadow; promotion at ≥ 90% agreement on ≥ 50
  ground-truth samples.
- It acts only **around** Claude runs: D1 "how did this run end" (feeds phase 3's
  continuation logic), D2 session labels (feed advisor and retro). Never in
  hooks, context handling, tool choice or model/effort selection.
- Track C reuses it for one optional question: why a run diverged from its
  forecast (phase 14).

## Track C — predictive learning loop

### What already exists for Track C (reused, not rebuilt)

| Piece | Where | Role in this loop |
|-------|-------|-------------------|
| Phase docs with `**Covers:**`, `**Model:**`, checkboxes, `## Completion Report` parsed by wsingest | `internal/wsingest/epics.go:72-90,282-368` | Forecast block is parsed the same way |
| Run outcome vocabulary (completed/partial/noop/failed) | `internal/phasediag/outcome.go` | Actual outcome |
| Ingested events: `file_change`, `commit`, `test_run`, search-loop detector | `internal/trajeval/trajeval.go:53-95` | Ordering check (forecast before first edit), actual test behaviour |
| numstat diff parsing | `internal/improve/apply.go:256-278` | Actual files and size (extract to shared helper) |
| Retro lessons with cross-task identity; R11 "lesson re-learned" | `internal/advisor/rules_lesson.go`, migration 0070 | Lessons from surprise land here, and R11 already detects lessons that did not stick |
| Recommendation lifecycle proposed → accepted → adopted → verified | `internal/advisor/advisor.go` | Lesson lifecycle reuses it |
| Auto-memory budget (R10) + deterministic consolidation | `internal/advisor/rules_memory.go`, `internal/memconsolidate` | Reason lessons are NOT dumped into always-loaded MEMORY.md |
| Headless runs resolve canonical project memory | `internal/worktree/memory.go` | Lessons reach worktree runs |
| Deterministic, cited retro digest | `internal/retrodigest` | Surprise evidence cited as `[E:phase:<id>]` |

### Track C decisions

1. **Forecasts are data, not scope.** A `## Forecast` section with a small
   fenced YAML block (areas, files-or-globs, size band, risks, duration band,
   confidence). The prompt says plainly that it is a prediction, not a limit;
   the agent may do whatever the phase needs and explains divergence in the
   Completion Report. Nothing is gated on it — this must not constrain Claude.
2. **Two forecasts per phase.** The planner writes a *prior* when it writes the
   phase doc; the executor writes a *posterior* after reading the code and
   before its first edit. Their difference is itself a signal (how much reading
   the code changed the expectation), and the posterior is what calibration is
   scored on.
3. **Honesty check by ordering, not trust.** A posterior written after the
   first `file_change` event is stamped `post-hoc` and excluded from calibration.
4. **Actuals are deterministic.** Git numstat of the run branch, ingested
   events, phasediag outcome, verify verdict, duration, cost (accurate after
   phase 1). No LLM in measurement.
5. **Surprise is a vector with a headline.** Components: unexpected areas,
   missed areas, size ratio, duration ratio, outcome mismatch, unexpected test
   failures, confidence-weighted error. Headline index 0–1 for sorting; the UI
   always shows which component drove it.
6. **Attention is advisory.** High surprise → verify run queued (configurable),
   Plans chip, notch notice. Never blocks a merge (same posture as trajjudge).
7. **Lessons are area-scoped, cited, and budgeted.** A lesson = one sentence of
   guidance + area glob + evidence ids + status. Injection happens at spawn
   time into phase/plan prompts, only for lessons whose area overlaps the
   phase's forecast areas, under a hard token budget, with lesson ids cited so
   usage is traceable. Durable lessons graduate upward (nested CLAUDE.md in the
   consumer repo, then pack/core) by the existing graduation rule — flow goes
   up only, operator approves every promotion.
8. **Forgetting is a feature.** A lesson is retired when surprise in its area
   does not drop after adoption, when the area's code has churned past a
   threshold since the lesson was written, or when the operator dismisses it.
9. **Everything local.** No new external services; the optional "why did it
   diverge" classifier is a question on phase 9's `internal/decide`.

## How the tracks connect

- Phase 1 (cost accuracy) makes Track C's actual cost trustworthy.
- Phase 3 (continuation loop) defines what "done" means; phase 9 sharpens its
  ambiguous cases; phase 12 records continuations as part of actuals.
- Phase 4 (fallback visibility) gives actuals the model that really ran.
- Phases 5 and 11 both edit the planner/executor contracts; 11 goes after 5 so
  the forecast instruction lands in the already-retuned prompts.
- Phase 7's effort sweep and phase 16's calibration both feed the monthly
  `model-upgrade` routine (fixed in phase 4): one compares models by eval
  score, the other by how well agents on each model understand the work.

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Cost accuracy: 1h cache + fast mode + re-ingest | `phase-1-cost-accuracy.md` | — |
| 2 | Headless effort + model pinning | `phase-2-headless-effort-and-model.md` | — |
| 3 | Run completion loop (continuation, verify retry, time budget) | `phase-3-run-completion-loop.md` | 2 |
| 4 | Fallback & refusal visibility (ingest, hooks, routine, labels) | `phase-4-fallback-visibility.md` | 1 |
| 5 | Core prompt layer for 5.5 | `phase-5-core-prompts.md` | — |
| 6 | Pack prompts cleanup | `phase-6-pack-prompts.md` | 5 |
| 7 | Evals on 5.5 + effort sweep, lock defaults | `phase-7-evals-effort-sweep.md` | 2, 5 |
| 8 | Release checkpoint 1 (Track A) | `phase-8-release.md` | 1–7 |
| 9 | Local decision classifier (Track B) | `phase-9-decision-classifier.md` | 3, 4 |
| 10 | Forecast format + ingest | `phase-10-forecast-format.md` | 8 |
| 11 | Forecast contracts in planner + executor prompts | `phase-11-forecast-prompts.md` | 10, 5 |
| 12 | Actuals extraction | `phase-12-actuals.md` | 10, 1, 3, 4 |
| 13 | Surprise scoring + attention | `phase-13-surprise-attention.md` | 11, 12 |
| 14 | Lessons from surprise | `phase-14-lessons.md` | 13 (9 optional) |
| 15 | Area-scoped lesson injection + graduation | `phase-15-injection.md` | 14 |
| 16 | Calibration, lesson verification, forgetting | `phase-16-calibration-forgetting.md` | 15 |
| 17 | Release checkpoint 2 + evaluate (keep / reduce / cut) | `phase-17-evaluate.md` | 9, 16 (+ ≥ 30 forecast phases) |

**Critical path:** 2 → 3 → 7 → 8 → 10 → 11 → 13 → 14 → 15 → 16 → 17.

**Parallel lanes:**
- Start immediately and together: 1 (control plane, ingest/cost), 2 (control
  plane, runcore), 5 (plugins). No shared files.
- 4 after 1 (both touch ingest); 6 after 5; 9 any time after 3 and 4, and in
  parallel with Track C (it ships in shadow and never blocks).
- 12 in parallel with 11.

**Checkpoints:** release 1 after phase 8 (Track A usable on its own); release 2
at the start of phase 17; the phase-17 evaluation runs once ≥ 30 phases carry
valid forecasts and lessons have ≥ 4 weeks of history.

## Risks

### Track A
- **Continuation loops.** A resume that keeps "continuing" burns tokens. Hard
  cap 2 continuations, only when unticked criteria exist and no BLOCKED line;
  log every continuation as a run event.
- **Stop/continue rule vs safety.** "Keep going" must not weaken confirmation
  for destructive actions; the rule text explicitly keeps them, and permission
  prompts stay on.
- **Re-ingest cost/time.** Full rebuild of the SQLite index; run once, record
  before/after total cost in phase 1's report.
- **Effort too low.** Provisional defaults may drop quality; phase 7 is the
  guard, and every default is env-overridable.
- **Eval spend.** Opus 5.5 suites + sweep cost real tokens; run once per
  release, not in CI.
- **Neutrality ratchet.** `scan-flavor.sh` before every commit touching `plugins/**`.

### Track B
- **Wrong continuation.** A misclassified "report" on a finished run would
  trigger a pointless resume. Mitigation: rules first, shadow mode, promotion
  gate, and the 2-continuation cap from phase 3.
- **Local model availability.** swarmery-server down → classifier returns the
  caller's safe default; behaviour equals phase 3.

### Track C
- **Forecast becomes a scope fence.** Agents may bend work to match their own
  forecast. Mitigation: prompt wording (forecast ≠ limit), no gating, and phase 17
  checks whether quality dropped on high-divergence-but-correct runs.
- **Gaming / post-hoc forecasts.** Ordering check (decision 3).
- **Noise.** Small phases give noisy ratios. Size and duration use bands, not
  point estimates; calibration needs ≥ 20 samples per group before it is shown.
- **Lesson bloat.** Hard injection budget, area scoping, retirement rules, R10-style
  budget rule for the lesson store itself.
- **Bad lessons.** A wrong lesson injected into many runs is worse than none.
  Every lesson needs operator approval to become active, carries evidence, and is
  auto-retired if its area's surprise does not fall.
- **Overhead.** Forecast adds a few hundred tokens per phase; measured in phase 17.

## Jev (TypeSafe decision model): pattern adopted, service deferred

Evaluated whether to add a Jev integration or a `jev-pack`. **Operator
decision (2026-09-23): not now — wait until it matures and there is more
real-world feedback.** Every place it would help swarmery (is a session stuck, should a run be
continued, auto-approve or escalate, which model/effort for a task, which
tool results to drop at compaction) requires sending transcript excerpts to a
third-party API, which conflicts with swarmery's local-first positioning and
with client code in consumer repos. The model is days old, opaque (a number,
no rationale), and the decisions in this plan are made better by deterministic
signals (checkbox counts, ending lines, `stop_reason`). The *pattern* is
adopted without the service: phase 9 builds a local decision classifier
(`internal/decide`, LM Studio on swarmery-server by default) that only acts
around Claude runs (how a run ended, analytics labels), never inside them.
Revisit Jev itself when it has matured and has real-world feedback; if it
ever earns a place, it would be one more backend behind `internal/decide`,
not a pack in `plugins/**`.

## Out of scope

- Fast mode as a UI toggle; per-message effort (API beta, not exposed by the CLI).
- Moving agents' "# How to use" sections out of agent bodies (docgen task).
- Any weight update of Claude models (not possible, not needed).
- Plan-level (hierarchical) forecasts — the natural next step after phase-level
  calibration exists (Hawkins' hierarchy: plan → phase → step).
- Retraining the local classifier on accumulated `decisions` ground truth — the
  one place real weight-level continual learning is possible here; separate
  task once enough labelled data exists.
- The blog post about this work (separate task; phase 17 records its material).

## Deferred follow-ups: moved (2026-09-24)

The criteria that waited on data, not code, moved to the follow-up plan
`2026-09-24-learning-loop-evaluation` (`working/2026/09/24/learning-loop-evaluation/plan/`):
- 3.7 and 7.4 → its phase 1
- 8.4 → phase 2
- 9.6 / 9.7 and SC-18 → phase 3
- 17.1–17.5 and SC-30 → phase 4

Each moved criterion is marked `➜ … (moved …)` in its phase doc. Everything else
in this plan shipped and is ticked. See `../SUMMARY.md`.

## Definition of Done

All SC-1…SC-31 in `spec.md` ticked (SC-18 promotions and the phase-17
evaluation may land weeks after release 2); marketplace CI and swarmery CI
green at both checkpoints; every phase doc has a filled Completion Report with
before/after numbers; phase 17 records a keep / reduce / cut decision per
component.
