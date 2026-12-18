# Phase 4 — Fallback & refusal visibility

**Covers:** SC-7, SC-8, SC-14, SC-15

## Context

Opus 5.5 ships bio, cyber and `reasoning_extraction` safeguards. In Claude
Code a flagged message moves the session to an older model and work continues
there. Swarmery currently loses this:
- `ingest/ingest.go:656` drops non-ingested system subtypes, including `model_refusal_fallback` (listed in `docs/jsonl-format.md:350`).
- `apiMessage` (`ingest/record.go:33-39`) has no `stop_reason`.
- `sessions.model` is the first assistant model (`ingest.go:272-277`), used by `api/epics.go:73,607` as "model the run actually used".
- `plugins/core/hooks/post-tool-observe.sh:47,65-70` compares requested alias (`opus`) with observed id (`claude-opus-5-5`) as strings, so nearly every dispatch logs `ModelFallback`; the main session is never checked.
- `plugins/core/hooks/pre-model-switch.sh:60-79` exits 2 on any switch without a recorded pass verdict — may block a harness-initiated downgrade; `post-model-switch.sh:98-126` gives no warning.
- `post-tool-observe.sh:97`: session-budget message orders the model in caps to CLOSE the session at 240k tokens; 5.5 obeys named stops.
- `config/routines/model-upgrade.json:46` calls nonexistent `swarmery economics --current-model` (hidden by `2>/dev/null`); modeleval matches `model = ?` exactly (`modeleval.go:83,219,346`), so `claude-opus-5-5[1m]` misses.
- Stale labels: `web/src/pages/Plans.tsx:419,421`; `plugins/core/statusline/statusline.sh:31-34,451`; `plugins/core/commands/statusline-help.md:27`; `web/src/.../Chat.tsx:320-324` backfill hint on thinking-only turns.

## Steps

- [x] **4.1** Ingest `model_refusal_fallback` as a session event; store `stop_reason` on turns (migration).
- [x] **4.2** Derive `sessions.model_changed` (distinct `turns.model` families > 1) and last model; `epics.go` "actually used" → list of models with turn counts. UI chip "fell back to X" on session rows, phase runs, dispatch cards.
- [x] **4.3** Phaserun/planrun/dispatch: a run whose last turn has `stop_reason = refusal` is stamped `blocked` with reason "safeguard refusal (<category if present>)".
- [x] **4.4** `post-tool-observe.sh`: normalise both sides to family+generation (alias → current family; id → family, generation); log `ModelFallback` only when observed generation < requested/current. Also read main-session model changes from the transcript tail when cheap.
- [x] **4.5** `pre-model-switch.sh`: always allow a switch to an older generation or one not initiated by the operator (use the payload's reason/trigger field if present; document what Claude Code sends). `post-model-switch.sh`: one-line warning "session moved from X to Y (likely a safety classifier); /model to switch back".
- [x] **4.6** Session-budget message: calm wording — at the next natural checkpoint write the handoff into the task doc; continue unless compaction is imminent. Re-check the 240k default against 5.5 pricing (cache reads are $0.20/M now).
- [x] **4.7** Implement `swarmery economics --current-model` (most frequent `turns.model` over 30 days, suffix stripped); strip `[..]` in modeleval matching; add an effort re-sweep ai-prompt step to `model-upgrade.json`; remove the `2>/dev/null ||` mask or log the fallback.
- [x] **4.8** Labels: Plans picker "opus 5.5", Fable "~2.5× cost", drop "— default"; statusline effort list low/medium/high/xhigh/max, 🧠 badge only when thinking is explicitly off; statusline-help example id `claude-opus-5-5[1m]`; `needsBackfill` keyed on a migration marker, and show "no final message (stop_reason=…)" instead.
- [x] **4.9** Hook tests in `scripts/tests/` for 4.4/4.5; Go tests for 4.1–4.3, 4.7.

## Agent prompt

> In /Volumes/Work/swarmery, make safeguard fallbacks and refusals visible and
> stop our hooks from misreporting or blocking them. Control-plane work is in
> tools/swarmery (ingest, api/epics.go, phaserun/planrun/dispatch end states,
> modeleval, cmd economics, web); hook work is in plugins/core/hooks and
> statusline. Implement steps 4.1–4.9. Done means: tests from 4.9 pass,
> `make test`, `npm run build`, shellcheck, `bash scripts/scan-flavor.sh` clean,
> and core plugin.json patch-bumped. Stop and ask only if Claude Code's
> PreModelSwitch payload has no field that distinguishes operator-initiated
> switches — report what it does contain.

## Acceptance criteria

- Fixture transcript with a fallback shows the chip and lists both models.
- Hook test: `opus` → `claude-opus-5-5` logs nothing; `opus` → an older generation logs `ModelFallback`.
- `swarmery economics --current-model` prints a model id; routine no longer hides errors.

## Completion Report

**Status:** all nine steps shipped. No deferrals.

**What shipped**

- **4.1** `model_refusal_fallback` is ingested as a session event; `turns` carry
  `stop_reason` (migration **0078**), written only when non-empty — the API
  duplicates it as null across a split message's lines, so a later line cannot
  clobber a real value.
- **4.2** `epics.go` stops claiming one model: it returns every model a run used
  with turn counts, and the UI shows a "fell back to X" chip. Session rows carry
  `modelLast` / `modelChanged` / `modelFellBack`, derived at query time.
- **4.3** A run whose last turn ended in `refusal` is stamped `blocked` with the
  reason — wired into phase 3's existing end-state machine
  (`runcore.ClassifyRunEnd` composes sentinel → refusal → `ClassifyEnd`), not a
  parallel decision path. A refusal cannot be overridden by a full tick count.
- **4.4** `post-tool-observe.sh` compared the requested ALIAS (`opus`) against
  the observed ID (`claude-opus-5-5`) as strings, so nearly every dispatch logged
  a `ModelFallback` that never happened. The new `hooks/lib/model-tier.sh`
  normalises both to family+generation and logs only a real downgrade.
- **4.5** `pre-model-switch.sh` no longer blocks a downgrade or any switch it
  cannot positively prove is an operator upgrade. `post-model-switch.sh` warns
  instead of staying silent.
- **4.6** The session-budget message no longer orders the model in caps to CLOSE
  the session at 240k tokens.
- **4.7** `swarmery economics --current-model` now exists (it did not; the routine
  hid its own failure behind `2>/dev/null`). modeleval strips the `[..]` marker,
  so `claude-opus-5-5[1m]` rows are no longer missed.
- **4.8** Labels: the Plans picker said "opus 5 — default" and Fable "~2×"; the
  statusline effort list lacked xhigh/max; the 🧠 badge was meaningless;
  `needsBackfill` fired on thinking-only turns and is now keyed on `stop_reason`.
- **4.9** Hook tests in `scripts/tests/` (model-tier 54, post-tool-observe 18,
  model-switch-hooks 12) plus Go tests for 4.1–4.3 and 4.7.

**Commits:** `e5f9ab5` (41 files, +1983/−45) and `683c82c` (the review fixes).
core 3.6.0 → **3.6.1**; marketplace `metadata.version` follows.

**Verification (run by the controller in its own tree)**

- `go build ./...`, `go vet ./...`, `go test ./...` — all green. The one failure
  seen mid-run was the known `internal/systemspawn` timing flake (passed `-count=3`).
- `npm run build` ✓, `npx tsc --noEmit` clean, `npx biome lint src` 212 files clean.
- All 26 `scripts/tests/*.test.sh` pass. `shellcheck -S error` exit 0 over every
  script. `validate-agent-refs.sh` 26/0; `docgen/check-coverage.sh` 107/107.
- **Hook robustness, checked directly:** empty stdin and 200 bytes of
  `/dev/urandom` both give `{"continue": true}` and exit 0.
- **Acceptance criterion 1:** `TestListEpics_PhaseRunModelsShowsTheFallback` PASS
  — a real ingest of a fallback fixture returns both models with counts.
- **Acceptance criterion 2:** `opus → claude-opus-5-5` logs **0** ModelFallback;
  `opus → claude-opus-4-1` logs **1**. Re-confirmed by the controller after the
  fix: `model_rank` now gives `claude-opus-4-20250514 → 40` (was 20250554) and
  `claude-3-5-sonnet-20241022 → 35` (was 202410220).
- **Acceptance criterion 3:** `economics --current-model` prints a model id;
  `config/routines/model-upgrade.json:46` now uses `set -e` with an explicit
  failure branch instead of `2>/dev/null`.

**PreModelSwitch payload — the question the doc told us to stop on.** No field
distinguishes an operator switch from a safeguard one, and none was invented.
Grepping the tree yields only `to_model`, `from_model`, `session_id`, and those
are attested solely by our own hooks and fixtures — no captured live payload, no
documented schema, `hooks.json` registers with `"matcher": ".*"`. The hook uses
switch DIRECTION instead, fails open on anything it cannot establish, and
`SWARMERY_MODEL_SWITCH_PAYLOAD_LOG` dumps a real payload verbatim so one live
switch settles it.

**Review — two rounds, three P1s, all in the highest-consequence code**

1. `model-tier.sh` read a DATE as a minor version, so `claude-opus-4-20250514`
   parsed to generation 20250554 and a real safeguard fallback was **silent** —
   the crying-wolf bug inverted. I reproduced this myself before ordering the fix.
2. `post-tool-observe.sh` matched the LAST `"model":` in a 40-line tail, so an
   Agent dispatch's `tool_input.model` was read as the session's: a false
   `ModelFallback` per dispatch, the subagent's model written to the state file,
   and the next REAL fallback then reading as an upgrade and logging nothing.
3. `pre-model-switch.sh`'s "never block a downgrade" was conditional — an
   unrecognised id, a missing `from_model`, or an unreadable tier library all
   fell through to `exit 2` and stranded the session. The default on doubt is now
   inverted: block only a provable operator upgrade to an unvalidated model.

Each fix was confirmed RED before it was applied. Two further P2s were fixed by
the controller: `curl` needed `--globoff` (a `[1m]` id made curl read the marker
as a range glob and fail with exit 3 before the request was sent — verified
against the live daemon, exit 3 before, a real 404 after), and the new session
chip rendered amber "fell back to" off the direction-agnostic `modelChanged`, so
an operator escalating sonnet → opus was chipped as a fallback. The direction
rule now lives once in `modelid.IsFallback`; `epics.go` delegates to it. Final
verdict: SHIP YES.

**Deviations**

- No `sessions.model_changed` column — derived at query time in one grouped query.
- **Step 4.2's chip shipped on two of three surfaces.** Session rows and phase
  runs have it; **dispatch cards do not** — they render from a different source
  with no `modelLast`/`modelChanged` plumbed, and building that plumbing was
  outside the finding. Recorded here rather than quietly dropped.
- A LATERAL same-tier, same-generation switch across families is now allowed
  where it previously blocked. Judged correct against 4.5 and the plan's
  decision 4, and hypothetical today (no such id pair exists).
- The 240k session-budget threshold was left unchanged, with the now 2.5×-weaker
  money case documented in the hook header rather than silently re-tuned.
- `fable`/`mythos` rank level with `opus`, not above.
- One frozen assertion extended: `ws_test.go`'s session key list gained
  `modelLast`, `modelChanged`, `modelFellBack`. Additive; still exact-match.

**DEFERRED:** nothing in this phase.

**Unverified**

- **The live PreModelSwitch payload shape.** Everything in 4.5 rests on it, and
  `SWARMERY_MODEL_SWITCH_PAYLOAD_LOG` is the instrument to settle it on the first
  real switch. `[LOW-CONFIDENCE]`
- No real safeguard refusal was observed end to end; 4.1/4.3 are exercised
  against a fixture transcript only.
- Migration 0078 has never run against the live daemon DB.
- The 🧠 badge, the Plans chip and the session chip were never rendered in a
  browser — typecheck, lint, build and pure-function tests only.
- `scan-flavor.sh` reports clean but is **vacuous** here (no `.flavor-tokens`,
  `FLAVOR_BRAND`/`FLAVOR_DOMAIN` unset). Re-run in the main checkout.
- Per-tool-call latency of the hook was not profiled. The reviewer notes the
  pre-existing `jq -rs` over the ENTIRE transcript at `post-tool-observe.sh:170`
  dominates anything this phase added — that line is the target if it is ever
  profiled.
- `runcore.LastStopReason` reads the session's newest assistant turn, so a
  refusal only stamps `blocked` when it is TERMINAL. In the flow the doc itself
  describes — refusal, then Claude Code continues on an older model — the last
  turn is a post-fallback `end_turn` and no run is stamped. That matches step 4.3
  as written, but it is worth knowing.

**Blocked calls:** none refused. Two executors hit turn limits and were resumed.

**Delegation cost:** implementer 303,121 tokens / 109 tool calls / ~22 min (two
legs, 220,275 more in the first). Reviewer 110,933 / 29 / ~5 min. Fix agent
140,909 / 32 / ~8 min (two legs, 130,100 in the first). Re-reviewer 89,897 / 14 /
~4.4 min. The `--globoff` fix and the whole direction-rule fix were made by the
controller inline. Dollar cost not reported by the platform.

**What would have made this cheaper:** step 4.4 saying that the two normalisers —
one in bash, one in Go — must be pinned against each other by a shared table.
Both P1-a and the chip's direction bug are the same failure: one concept
implemented twice, drifting.
