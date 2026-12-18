# Phase 9 — Local decision classifier ("System One" without Jev)

**Covers:** SC-17, SC-18

## Context

Jev (TypeSafe, Sept 2026) popularised a pattern: at a fork whose answer is
yes/no, one-of-N or a 1–5 score, ask a cheap, fast classifier for a typed
answer with a confidence, and keep the big model for the actual work. The
operator decided on 2026-09-23 not to adopt Jev itself (new, opaque, sends
transcripts to a third party). This phase takes the pattern and runs it on
what swarmery already has.

**The rule of this phase: the classifier works around Claude runs, never
inside them.** It may decide what the control plane does after a run
(continue, label, sort, flag). It must not choose Claude's tools, prune
Claude's context, block a hook, or pick model/effort without an operator
override. That keeps it from constraining Claude models in any way.

What exists today (verified 2026-09-23, `main` @ `2151242`):
- Deterministic signals: checkbox counts (phasediag), ending lines read from
  stored transcript text (dispatch), and after phase 4 `stop_reason` per turn.
- `internal/advisor` — deterministic rule engine over SQLite aggregates
  (retro loop); `internal/staleness` — derived "is it really running";
  `internal/trajjudge` — advisory 1–5 rubric judge via headless `claude -p`
  (sonnet), persisted to `trajectory_judgments`, best-effort by contract.
- `internal/retroanalysis` — headless Opus 5.5 at effort `high` for
  cross-cutting diagnosis.
- Local models: LM Studio on swarmery-server (OpenAI-compatible API),
  qwen-class models already used by ProjectF.

## Decision points in scope

| # | Question (type) | Where it plugs in | Acts how |
|---|-----------------|-------------------|----------|
| D1 | "How did this run end?" Choice {report-with-next-step, blocked, question-for-operator, done} | phaserun/planrun/dispatch end-state machine from phase 3 | Only for runs the rules leave ambiguous (exit 0, criteria unticked, no ending line, `stop_reason = end_turn`). `report-with-next-step` → continuation; `question-for-operator` → notify operator, no continuation; `blocked` → stamp blocked; `done` → trust checkboxes anyway. |
| D2 | Session labels: task type Choice, outcome Choice {shipped, partial, abandoned, failed}, failure cause Choice (fixed taxonomy) | new ingest-side labeler, feeds `advisor` and retro digests | Labels are data for analytics; retroanalysis keeps Opus for the deep pass, but gets pre-labelled input and fewer raw sessions. |

Later candidates, only after D1/D2 prove accurate (not in this phase):
approval risk Score for sorting the notch/approvals queue (sorting only,
never auto-approve); "stuck/looping" Choice over the last N tool events for a
dashboard chip; trajjudge rubric as a Score backend.

Explicitly out: context pruning / compaction scoring, hook gating,
automatic model or effort selection.

## Design

- **Package** `tools/swarmery/internal/decide`:
  `Decide(ctx, Question) (Answer, error)` where `Question{ID, Kind: noul|choice|score, Prompt, Options, Input}` and `Answer{Value, Probs map[string]float64, Confidence, Backend, Latency}`.
- **Backends, in order:** `rules` (callers resolve the clear cases before
  asking) → `local` (OpenAI-compatible URL from `SWARMERY_DECIDE_URL`, model
  from `SWARMERY_DECIDE_MODEL`; JSON-schema constrained output; confidence from
  `top_logprobs` on the answer token when the server returns them, otherwise
  marked uncalibrated) → `claude` (`claude -p --model claude-haiku-4-5 --effort low`,
  used only when local is unreachable and the question is flagged as allowed to
  leave the machine; off by default).
- **Thresholds:** per question id; below threshold → the caller's safe
  default (D1: no continuation, notify operator; D2: label `unknown`).
- **Audit:** every call written to a `decisions` table (question id, input
  hash, answer, probs, backend, latency, later `ground_truth`), so accuracy is
  measurable and each question can be switched off.
- **Modes per question:** `off` → `shadow` (decide and log, do not act) →
  `active`. Default `shadow`.
- **Privacy:** local by default; input is truncated to the last assistant
  message (D1) or a compact session digest (D2), never full transcripts; no
  third-party backends. A Jev adapter is deliberately not built.

## Steps

- [x] **9.1** `internal/decide` package with the three backends, schema-constrained prompts, logprob confidence, timeouts (local 5s, claude 60s), and the `decisions` table migration. Unit tests with a fake OpenAI-compatible server.
- [x] **9.2** D1 wired into the phase-3 end-state machine behind `SWARMERY_DECIDE_D1=off|shadow|active` (default shadow). Rules always run first; the classifier only sees the ambiguous branch.
- [x] **9.3** Ground truth for D1: after a continuation (or operator action), record what actually happened (did the continued run tick more criteria? did the operator answer a question?) into `decisions.ground_truth`.
- [x] **9.4** D2 labeler as a background pass over newly finished sessions, behind `SWARMERY_DECIDE_D2`; labels stored on sessions; `advisor` and retro digest read them when present.
- [x] **9.5** Dashboard: a small "Decisions" view (per question: calls, agreement with ground truth, confidence histogram, mode switch). Labels shown as chips on sessions.
- ➜ **9.6** *(moved 2026-09-24 to learning-loop-evaluation (working/2026/09/24), phase-3 (3.1, 3.2))* Shadow run on real traffic until each question has ≥ 50 samples with ground truth; record agreement in the Completion Report. Promote to `active` only where agreement ≥ 90% and no `done`→`report` misfires that would have triggered a wrong continuation.
- ➜ **9.7** *(moved 2026-09-24 to learning-loop-evaluation (working/2026/09/24), phase-3 (3.3))* Measure the payoff: D1 — early stops recovered / wrong continuations; D2 — retroanalysis tokens before/after for the same window.

## Agent prompt

> In /Volumes/Work/swarmery/tools/swarmery, build a local decision classifier
> as specified in this doc's Design and Steps 9.1–9.5. It must work around
> Claude runs, never inside them: it may only inform what the control plane
> does after a run ends (D1) and add analytics labels (D2). Do not add it to
> hooks, context handling, tool selection, or model/effort choice. Default
> every question to shadow mode. Done means: unit tests for each backend with
> a fake OpenAI-compatible server, D1 integrated after the phase-3 rules with
> a test for each branch, decisions persisted and visible in the dashboard,
> `make test` and `npm run build` green. Stop and ask only if phase 3's
> end-state machine is not in place yet.

## Acceptance criteria

- [x] With `SWARMERY_DECIDE_URL` unset, behaviour is identical to phase 3 (tests prove it).
- [x] Every classifier call has a `decisions` row; nothing is sent off-machine unless the claude backend is explicitly enabled.
- ➜ Agreement numbers per question recorded before any question goes `active`. *(moved 2026-09-24 to learning-loop-evaluation (working/2026/09/24), phase-3 (3.1))*

## Forecast

```yaml
kind: posterior
written_at: 2026-09-23T14:05:00Z
areas: [internal/decide, internal/phaserun, internal/planrun, internal/advisor, internal/api, internal/store, cmd/swarmery, web/src]
files: [internal/decide/*.go, internal/store/migrations/0083_decisions.sql, internal/phaserun/service.go, internal/planrun/service.go, internal/advisor/rules.go, internal/api/decisions.go, internal/api/retro_report.go, internal/api/session_pending.go, cmd/swarmery/main.go, web/src/pages/Decisions.tsx, web/src/pages/SessionDetail.tsx, web/src/api.ts, web/src/mock/data.ts]
size_band: L
duration_band: 90m-4h
outcome: partial
risks: ["steps 9.6/9.7 deferred: they need live traffic", "logprob-to-option mapping depends on the local server's tokenizer", "D1 hook in two engines (phaserun + planrun) must stay a no-op when unconfigured", "tool-call budget cap"]
confidence: 0.65
```

## Completion Report

**Status: 9.1–9.5 SHIPPED. 9.6/9.7 and acceptance criterion 3 are DEFERRED: they need shadow data from real traffic.** Commits `f3a6814` (feature) and `14dd2d7` (review fixes) on `swarm/plan-546`.

**What shipped**
- **9.1 — `internal/decide` (new):** the `rules` backend answers first. Next is `local`, any OpenAI-compatible server behind `SWARMERY_DECIDE_URL`: output is JSON-schema constrained to the options, confidence comes from `top_logprobs`, and without logprobs the answer is marked uncalibrated. Last is `claude`, running `claude-haiku-4-5` at effort `low`; it runs only when `SWARMERY_DECIDE_CLAUDE=on` AND the question allows remote. Timeouts: local 5s, claude 60s. Every call, including errors, writes a row to `decisions` (migration `0083`), which records the input hash, never the input.
- **9.2 — D1 in the `phaserun` and `planrun` settle loops.** It is consulted only on the rules' `continue` branch with `stop_reason=end_turn`. Only `active` mode acts: `blocked` stamps the run blocked, and `question-for-operator` ends it `partial` and notifies the operator (`run_needs_operator`). Below the threshold the safe default applies (partial plus notify). Continuations are still capped at 2.
- **9.3 — ground truth:** recorded after a continuation (did it tick more? did it end blocked?), or by the operator via `POST /api/decisions/{id}/ground-truth`.
- **9.4 — D2 labeler:** runs every 15 min, only when a backend is configured. It labels task type, outcome and failure cause. In active mode it writes `session_labels`. Advisor R9 and the retro digest read the labels when present.
- **9.5 — dashboard:** a `/decisions` page (calls, agreement, errors, confidence histogram, off/shadow/active switch behind `requireLocalOrigin`) and label chips on session detail. Mock data included.

**Verification (the controller re-ran it)**
- `go build`/`go vet` are clean, and `go test ./...` is all green with no flakes.
- Gated coverage is 82.6%.
- `npm run build` ✓ and `npm run lint` (215 files) are clean.
- AC1: `TestSettleD1_UnsetURLIsIdentical`, `TestSettleD1_NilEngineIsIdentical` and `TestSettleD1_ShadowIsIdenticalAndRecordsGroundTruth` PASS.
- AC2: `TestEngine_BackendOrderAndPrivacy` PASS. It shows one row per call, with claude never asked unless the question allows remote.

**Review (SHIP=YES, 2 P2s, both fixed by the controller in `14dd2d7` with red-proven tests)**
- **P2-1:** the shadow D1 call ran before the time-left guard measured elapsed time. A slow or down LAN backend (5s) could therefore turn a continuation into `partial`, so shadow mode changed outcomes. Fixed by measuring elapsed before D1 in both engines. `TestSettleD1_ShadowLatencyDoesNotEatTheTimeGuard` fails without the fix and passes with it.
- **P2-2:** D2 marked a session done once `outcome` alone was answered, so a timeout on `failure_cause` lost that session for good. A digest the backend could never answer was also retried every pass forever, stalling every older session. Now a session is done only when every enabled question has a clean answer, and it is given up after 3 errored calls. Covered by `TestLabelerRetriesAPartialSessionAndGivesUpOnAPoisonedOne`.

**Deviations**
- `dispatch` is not wired to D1: its end-of-run path is different.
- In active mode, a classifier error keeps the rules' continuation rather than falling back to notify.
- An uncalibrated answer never clears the active threshold.

**Found**
- No question sets `AllowRemote`, so the claude backend is unreachable today; `SWARMERY_DECIDE_CLAUDE=on` alone only logs "no backend" rows.
- `run_needs_operator` is not in the default `--notify-events` list.

**[LOW-CONFIDENCE]**
- Mapping logprobs to an option is tested only against a fake server. Real LM Studio/qwen tokenization is unconfirmed.
- The claude backend has not been executed.
- The UI has not been viewed in a browser.

**DEFERRED**
- 9.6: shadow run until each question has ≥ 50 ground-truth samples.
- 9.7: payoff measurement.
- AC3: agreement numbers must be recorded before any question goes `active`. Until then, keep D1/D2 in shadow.

**Blocked calls:** 3 of the executor's calls were refused by the worktree guard (`git -C`, `cd`-compound, a Python heredoc) and redone as plain commands.

**Delegation cost:** 1 implementer, 276k + 285k tokens over 2 rounds, about 28 min. 1 reviewer, 86k tokens.

**What would have made this cheaper:** a turn budget stated in the first dispatch, so the executor did not hit the 120-call cap mid-verification and need a second round.

**Whole-branch review follow-up (`04f3b88`):** an engine with only the claude backend no longer counts as configured. No shipped question opts in to leaving the machine, so that setup used to write a "no backend" error row on every pass. Covered by `TestClaudeAloneIsNotConfigured`. The CHANGELOG now says the haiku backend exists but no question uses it yet.

**Update 2026-09-24: shadow collection is live (9.6 started).**

- **Backend.** The daemon plist sets `SWARMERY_DECIDE_URL=http://localhost:1234/v1`
  and `SWARMERY_DECIDE_MODEL=qwen/qwen3-14b` (LM Studio). Startup log:
  `decide: local=http://localhost:1234/v1 model=qwen/qwen3-14b … d1=shadow(0.85)
  d2=shadow(0.60) d3=shadow(0.60)`. `swarmery install` rewrites the plist, so
  re-add both keys after a reinstall.
- **Finding.** LM Studio does not enforce `response_format: json_schema` for this
  MLX Qwen3 build. The reply is the bare option (`done`), and sometimes a value
  that is not an option at all (`report-step` for `report-with-next-step`).
  - `c2f8e7b` accepts an exact bare option and still reads its logprob as the
    confidence.
  - A value outside the options is recorded as an error: safe in shadow, but it
    lowers the agreement rate 9.6 measures.
  - A GGUF build served by llama.cpp enforces the schema by grammar. Switching to
    one would likely remove this class of error.
- **Probe on the live server.** "PHASE DONE" → `done` (confidence 1.00); "PHASE
  BLOCKED: …" → `blocked` (1.00); "Step 3 done. Next I will…" → `report-step`, an
  error.
- **Still needed for 9.6.** At least 50 samples per question, each with operator
  ground truth (set on the Decisions page). Count them with `SELECT question_id,
  COUNT(*), SUM(ground_truth IS NOT NULL) FROM decisions GROUP BY 1`.
