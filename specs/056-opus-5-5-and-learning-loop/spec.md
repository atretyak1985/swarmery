# Spec — Swarmery on Opus 5.5 + predictive learning loop

## WHAT

One plan, three tracks, built in order:

- **Track A — Opus 5.5 readiness (phases 1–8).** Bring prompts in `plugins/**`, the `tools/swarmery` control plane and `evals/` in line with how Claude Opus 5.5 behaves, on top of commit `1b16529` (model ids, pricing row, `[1m]` fix): honest cost, explicit effort and model, evidence-based run completion, visible safeguard fallbacks, prompts tuned for a model that thinks every turn and follows named stops.
- **Track B — local decision classifier (phase 9).** The "System One" pattern Jev popularised, without Jev: a cheap local classifier that answers typed questions around Claude runs (how a run ended, session labels), never inside them.
- **Track C — predictive learning loop (phases 10–17).** Agents forecast what a phase will do; swarmery measures what happened, scores surprise, directs attention there, turns understood surprises into area-scoped lessons, feeds them into future runs in the same area, and keeps or retires each lesson by whether surprise goes down. Learning across sessions without touching model weights.

## WHY

### Track A

Opus 5.5 (2026-09-22) changes behaviour, not just price:

- Default effort is `medium` (Opus 5: `high`), and at a given effort it thinks
  more per turn. Every effort setting we carry was tuned for Opus 5.
- It runs long multi-step work better, but on unattended runs it tends to end a
  turn with a report (summary + "next step", offer to continue, non-blocking
  decision list). Our headless engines treat exit 0 as "done".
- New safeguards (bio, cyber, `reasoning_extraction`) can silently move a
  Claude Code session to an older model. We drop that signal at ingest and our
  hooks misfire on it.
- Claude Code writes cache with the 1h TTL (`ephemeral_1h_input_tokens` in our
  own fixture docs), which costs $8/M on 5.5, and we bill it at the 5m rate
  ($5/M). Fast-mode turns are billed at the standard rate. Dashboard cost
  numbers are low.
- Prompt patterns from older models (`<thinking>` blocks in agent prompts,
  "explain every step" templates, all-caps preflights) now cost latency, invite
  `reasoning_extraction` refusals, and get over-applied.

### Track B

Several control-plane decisions are small typed questions (did this run stop early or finish? what kind of session was this?). Rules answer most of them; the rest currently go either unanswered or to an expensive Opus run. A local classifier answers them cheaply, keeps data on the machine, and is measurable in shadow mode before it acts. The operator decided on 2026-09-23 not to adopt Jev itself until it matures.

### Track C

- A green test suite says the code works; it does not say the agent understood
  the task. A run that touched three unexpected modules and took 4× longer than
  its own forecast is a signal worth attention even when it passed.
- Claude's weights are frozen. What swarmery learns today is lost unless it is
  written somewhere future runs read. Today lessons exist (retro lessons, R11)
  but are written by hand after the fact and reach future runs only through
  always-loaded memory, which has a hard budget (R10).
- Prediction error is a cheap, objective trigger for both attention and
  learning, and it needs no LLM to compute.

## Acceptance criteria

### Track A — Opus 5.5 readiness (SC-1 … SC-16) and Track B — classifier (SC-17, SC-18)

- [x] **SC-1** — Cache writes are priced by TTL: ingest reads `usage.cache_creation.ephemeral_{5m,1h}_input_tokens`, turns store both counts, `pricing.json` carries a `cache_write_1h` rate per model (Opus 5.5 = $8/M), and a fixture test proves a 1h-only turn is priced at the 1h rate.
- [x] **SC-2** — Fast mode is priced correctly: ingest reads `usage.speed`, turns store it, and `cost.EnrichTurn` + `swarmery recost` look up `<model>-fast` when `speed == "fast"`; pinned by a test.
- [x] **SC-3** — Every headless spawn site passes an explicit `--effort`: `runcore.Spec` gains `Effort`, `runcore.Args` emits it, each engine has a default and an env override (`SWARMERY_<ENGINE>_EFFORT`), phase docs may declare `**Effort:**` like `**Model:**`, and a table-driven test pins every site's default.
- [x] **SC-4** — No headless run silently uses the account default model: phaserun and planrun fall back to `planning.DefaultModel`; composer resume reuses `sessions.model` and the original run's `--setting-sources`/`--agent` flags.
- [x] **SC-5** — Phaserun and planrun distinguish "stopped early" from "done": after exit 0 with unticked criteria and no `PHASE BLOCKED`/`PLAN DONE` line, the engine resumes the session with a continuation message (max 2), and only then stamps `done`, `partial` or `blocked`. Verify gets one resume when `VERDICT:` is missing.
- [x] **SC-6** — Headless prompts carry the standing "how turns end" instruction and a time budget line (`Budget: <timeout>; started <ts>`).
- [x] **SC-7** — Fallbacks and refusals are visible: ingest stores `model_refusal_fallback` system events and `stop_reason` per turn; sessions and phase runs whose `turns.model` changes mid-run show a "fell back to X" chip; a run ending in `refusal` is stamped blocked, not done.
- [x] **SC-8** — `post-tool-observe.sh` only logs `ModelFallback` for a real downgrade (alias normalised to family + generation), `pre-model-switch.sh` never blocks a downgrade or non-operator switch, and `post-model-switch.sh` prints a one-line downgrade warning; covered by hook tests.
- [x] **SC-9** — Root `CLAUDE.md`, `tech-lead`, `implementation-agent` and `run-plan` carry an explicit stop/continue rule; `tech-lead` checks subagent evidence (not just existence) and ends fan-outs with one table; delegate briefs and completion templates carry an "Unverified" field.
- [x] **SC-10** — `code-reviewer` reports merge-blockers only (file:line, why, how to show it fails) and cannot spawn write-capable agents.
- [x] **SC-11** — Zero `<thinking>` tags in `plugins/**` agent prompts; `templates/verbose-instructions.md` deleted; the Ukrainian preflight block exists once (skill/resource), calmly worded, not copied into 5 agents.
- [x] **SC-12** — Agent `effort:` values re-tuned for 5.5 from measured eval results, and `validate-agent-refs.sh` validates effort ∈ {low, medium, high, xhigh, max}.
- [x] **SC-13** — Evals run opus-tier agent suites on `claude-opus-5-5` (not Haiku) at the effort each agent declares, and an effort sweep (low/medium/high) is recorded for tech-lead, planner, code-reviewer, implementation-agent.
- [x] **SC-14** — `model-upgrade` routine works: `swarmery economics --current-model` exists, modeleval strips `[..]` context suffixes before matching, and the routine includes an effort re-sweep step.
- [x] **SC-15** — Stale UI/labels fixed (Plans picker "opus 5.5", Fable "~2.5×", statusline effort list incl. xhigh/max, thinking badge only when thinking is off, `needsBackfill` not triggered by thinking-only turns).
- [x] **SC-16** — core plugin + touched packs semver-bumped, control plane tagged, before/after numbers (cost delta from SC-1/2, early-stop rate, eval scores) recorded in Completion Reports.
- [x] **SC-17** — `internal/decide` exists with rules → local (OpenAI-compatible, schema-constrained, logprob confidence) → optional claude/Haiku backends, per-question `off|shadow|active` modes (default shadow), and every call persisted to a `decisions` table; with no local URL configured, behaviour equals phase 3.
- ➜ **SC-18** *(moved 2026-09-24 to learning-loop-evaluation (working/2026/09/24))* — D1 (how a run ended) and D2 (session labels) run in shadow on real traffic until ≥ 50 ground-truth samples each; agreement recorded; a question goes `active` only at ≥ 90% agreement. The classifier is never used in hooks, context handling, tool choice, or model/effort selection.

### Track C — predictive learning loop (SC-19 … SC-31)

- [x] **SC-19** — The `## Forecast` section format (fenced YAML: `areas`, `files`, `size_band`, `risks`, `duration_band`, `outcome`, `confidence`) is documented in `plugins/core/skills/workspace-plans/resources/plan-format.md`, parsed by wsingest (prior and posterior variants) into a `phase_forecasts` table, and a malformed block produces a dashboard lint, not an ingest failure.
- [x] **SC-20** — The planner writes a prior forecast per phase; the phaserun prompt asks the executor to write a posterior after reading code and before its first edit, states that the forecast is not a scope limit, and asks for a "Where reality diverged" paragraph in the Completion Report.
- [x] **SC-21** — A posterior written after the run's first `file_change` event is stored with `post_hoc = 1` and excluded from calibration.
- [x] **SC-22** — For every finished phase run, `phase_actuals` holds: files and areas changed (git numstat of the run branch vs its base), added/removed lines, duration, cost, phasediag outcome, verify verdict, unexpected test failures, continuations and model fallbacks when known.
- [x] **SC-23** — A deterministic surprise vector and 0–1 headline index are computed per run, with unit tests over fixtures for each component.
- [x] **SC-24** — Runs above a configurable surprise threshold get a Plans chip naming the driving component, a notch/notify event, and (when `SWARMERY_SURPRISE_AUTOVERIFY=1`) a queued verify run. Nothing is ever blocked on surprise.
- [x] **SC-25** — High-surprise runs with a divergence explanation produce lesson candidates (one-sentence guidance, area glob, evidence ids, source run) in the retro lessons store, reviewable in the dashboard; nothing becomes active without operator approval.
- [x] **SC-26** — Phase and plan run prompts include active lessons whose area overlaps the phase's forecast areas, under a token budget (default 600), each cited by id; lessons used in a run are recorded.
- [x] **SC-27** — A lesson can be promoted by the operator to a nested `CLAUDE.md` in the consumer repo (area directory) or proposed for a pack/core via the graduation rule; promotion is logged.
- [x] **SC-28** — Lesson effectiveness is measured (surprise in the lesson's area before vs after adoption, R11 relearn events), and lessons are auto-proposed for retirement when ineffective, stale (area churn past threshold) or unused for 60 days.
- [x] **SC-29** — A calibration view shows, per agent / model / effort / project, forecast accuracy and confidence calibration once a group has ≥ 20 non-post-hoc samples.
- ➜ **SC-30** *(moved 2026-09-24 to learning-loop-evaluation (working/2026/09/24))* — Phase 8 report: correlation of surprise with downstream defects (verify FAIL, reverts, fix commits touching the same files within 7 days), lesson hit rate, token overhead, and an explicit keep / reduce / cut decision per component.
- [x] **SC-31** — Release checkpoint 2: core and touched packs semver-bumped for forecast contracts and lesson surfaces, control plane tagged, CHANGELOG updated, release date recorded as the start of the evaluation window.
