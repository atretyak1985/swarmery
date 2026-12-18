# Phase 6 — (Optional) LLM task extraction from a session

**Repo:** /Volumes/Work/swarmery
**Branch:** `feat/board-capture-llm-extract` (off `dev`, after phases 3–4 merge)
**Depends on:** phases 3 and 4 (taskcap package, capture provenance, lifecycle sync)
**Estimate:** 0.5 day
**Status:** OPTIONAL — build only after 1–5 are deployed and the deterministic capture proves too coarse in practice.

## Objective

An on-demand, user-triggered extraction pass for sessions where deterministic capture missed the substance: a button on the session detail page runs a headless `claude` over a transcript digest and turns the returned JSON into suggested Triage cards (`origin='llm'`). Advisory and manual-trigger only — no automatic LLM pass on every session.

## Design

- **Endpoint:** `POST /api/sessions/{id}/extract-tasks` (requireLocalOrigin, async 202 like `POST /api/tasks/{id}/verify` — see `internal/api/verify.go` for the shape). Single-flight per session via an in-memory map (the verify service's guard pattern).
- **Runner:** new `internal/extract` package modeled directly on `internal/improve/runner.go` (l.26 `defaultModel`, l.43 `Run(ctx, prompt)` — stdin prompt, `--output-format text`, PATH-resolved `claude`). Model pin: `claude-opus-5` (matches the improve/provision/planning/verify convention). Timeout 5 min.
- **Prompt contract:** feed a digest (first user prompt + last N assistant text turns, ≤16KB) and require a fenced JSON array: `[{"title": "...", "prompt": "..."}]`, max 10 items, empty array allowed. Parse defensively (extract the first fenced block; on parse failure return 502-style error detail to the caller, insert nothing).
- **Insertion:** `taskcap.InsertCapturedTask` with `origin='llm'`, `capture_key = "llm:" + sessionUUID + ":" + sha1(normalizedTitle)[:12]` — idempotent re-runs; each real insert publishes `task_updated`. Phase 4's lifecycle sync applies automatically via `origin != 'manual'` + `origin_session_id`.
- **UI:** "Extract tasks" action on `web/src/pages/SessionDetail.tsx` (header action row, near the OutcomePicker) → calls the endpoint → toast with "N tasks suggested" (response returns inserted count) → cards appear on the Board via WS.
- Skip rules from phase 3 apply at the endpoint (dispatched/System sessions → 409 with reason).

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery. Create branch feat/board-capture-llm-extract off dev (phases 3–4 merged — internal/taskcap and capture.go exist). Work only under tools/swarmery/.

Read first:
- tools/swarmery/internal/improve/runner.go (headless claude runner pattern to copy)
- tools/swarmery/internal/api/verify.go (async 202 endpoint + single-flight pattern)
- tools/swarmery/internal/taskcap (InsertCapturedTask), internal/ingest/capture.go (skip rules — reuse, do not duplicate: export the predicate if needed)
- tools/swarmery/web/src/pages/SessionDetail.tsx (header action row)

Tasks:
1. internal/extract: Runner (claude-opus-5 pin, 5-min timeout, stdin prompt, --output-format text) + Service.ExtractTasks(ctx, sessionID) that builds the transcript digest, runs the model, parses the fenced JSON array (max 10, defensive), inserts via taskcap with origin='llm' and capture_key 'llm:<uuid>:<sha1-12 of normalized title>', publishes task_updated per real insert, returns inserted count.
2. POST /api/sessions/{id}/extract-tasks in internal/api (requireLocalOrigin, 202 + {status, inserted} on completion — follow verify.go's sync/async split as closely as its pattern allows; single-flight per session; 409 for dispatched/System sessions).
3. SessionDetail: 'Extract tasks' button + result toast.
4. Tests with a fake runner: valid JSON → N cards, idempotent re-run → 0 new; garbage output → error, 0 cards; dispatched session → 409.

Verify:
- cd tools/swarmery && make test
- cd tools/swarmery/web && npm run build
- git status in your worktree before finishing; conventional commit (feat(swarmery): ...).

Report back: endpoint shape, prompt contract used, test names.
```

## TICK CONTRACT

Whoever executes this phase (agent **or** human in a manual session) MUST tick the acceptance-criteria checkboxes below in THIS file (`- [ ]` → `- [x]`) as each criterion is verified, in the same commit/session as the work. Do not report completion without ticking.

## Acceptance criteria

- [x] "Extract tasks" on a session yields ≤10 suggested Triage cards with `origin='llm'`; re-running extracts is idempotent (0 duplicates).
- [x] Malformed model output inserts nothing and surfaces an error to the UI; dispatched/System sessions get 409.
- [x] Extracted cards participate in phase-4 lifecycle sync (accepted card auto-moves to In Review on session end — one test).
- [x] Model pinned to `claude-opus-5`; single-flight per session enforced.
- [x] `make test` and `npm run build` green; coverage floor met.

## Completion Report

**Status:** DONE — all 5 acceptance criteria ticked and verified.
**Commit:** `d6b9acf` feat(swarmery): extract board tasks from a session with an on-demand model pass
**Branch:** `swarm/phase-429` (see the *Base branch deviation* note below — this is NOT `feat/board-capture-llm-extract` off `dev`).

### What shipped

An operator-triggered model pass that turns one session into suggested Triage cards. Deterministic capture (phase 3) reads what a session *wrote down* — its TodoWrite list — so a session that did real work without ever writing a todo produces one coarse fallback card. This is the optional complement: it reads what the session *said* and asks a model to name the leftovers. Manual trigger only — no ticker, no automatic pass, nothing runs unless a human presses the button.

**New package `tools/swarmery/internal/extract/`**

| File | What it owns |
|---|---|
| `runner.go` | `ClaudeRunner` — `claude -p --model claude-opus-5 --output-format text --setting-sources project,local`, prompt on stdin, PATH-resolved binary, 5-min timeout, cwd `~/.swarmery`. Modeled on `internal/improve/runner.go`. |
| `digest.go` | `Digest(db, sessionID)` — built from the DB, never the transcript file (same discipline as `internal/handoff.Digest`: re-reading a 400k-token JSONL to ask a question about it would cost as much as the session did). Session header + opening `user_prompt` event + last 20 assistant turns, hard-capped at 16KB. Plus `buildPrompt`. |
| `parse.go` | `parseTasks` — first fenced block wins, bare array accepted, non-array is an **error** (a prose answer must not read as "0 tasks"), malformed *items* dropped not fatal, ≤10 enforced, titles clipped to 120. `ErrBadOutput` carries the detail. |
| `extract.go` | `Service` — in-memory single-flight per session, `Eligible` pre-flight, `ExtractTasks` (digest → run → parse → idempotent insert → `Notify` per real insert → return inserted count). `CaptureKey`, `ErrSkipped`, `ErrAlreadyRunning`, `ErrSessionNotFound`. |

**Insertion contract.** `taskcap.InsertCapturedTask` with `origin='llm'`, `origin_session_id`, and `capture_key = "llm:" + sessionUUID + ":" + sha1(normalizedTitle)[:12]` — exactly as specced. Title normalization is lowercase + whitespace-collapse, so a re-run whose model re-words a title only in case or spacing converges on the same key. Phase-4 lifecycle sync then applies for free (it keys on `origin != 'manual'` + `origin_session_id`, both of which taskcap sets here) — asserted head-on rather than assumed, since nothing in `internal/ingest` knows this package exists.

**Skip rules are reused, not duplicated.** `internal/ingest/capture.go` gained one exported predicate, `CaptureSkipReason(db, sessionID) (reason, skip)`, wrapping the same `isSystemProjectPath` + `hasExplicitDispatchLink` checks the live hooks use. Both paths ask it; `TestDispatchedSessionIsRefused` exists to fail the day someone re-implements it locally. The refusal happens **before** the model runs (asserted: the fake runner records zero calls).

**Endpoint** — `POST /api/sessions/{id}/extract-tasks` (`internal/api/extract.go`, route in `routes.go`, `requireLocalOrigin`), wired at the composition root via `api.AttachExtract(extract.NewService(db))` in `cmd/swarmery/main.go`.

- `202 {"status":"extracted","sessionId":N,"inserted":N}`
- `409` session cannot mint cards (dispatched run / System project, reason included) **or** a run is already in flight
- `502` model output unusable / run failed — detail surfaced verbatim
- `404` unknown session · `503` service not attached · `403` cross-origin

**UI** — `web/src/api.ts` gains `extractSessionTasks(id)` (MOCK-mode no-op so a demo can never spend tokens). `web/src/pages/SessionDetail.tsx` gets an `extract tasks` button in the header facts row next to the `OutcomePicker`, with a real pending state (`extracting…`, disabled) and a dismissable inline status note: green `"N tasks suggested on the board."` / `"No new tasks — this session had nothing left to suggest."`, red with the server's own detail on failure.

### Verification output

```
$ cd tools/swarmery && make test
(go vet ./... && go test ./...)  →  exit 0, all packages ok

$ go test -coverprofile=coverage.out ./... && \
  grep -vE '/(cmd/swarmery|web|internal/docsfs)/' coverage.out > coverage.gated.out && \
  go tool cover -func=coverage.gated.out | awk '/^total:/ {print $3}'
80.2%          # CI floor is 70.0% — met
               # internal/extract itself: 73.2% (the untestable drag is
               # ClaudeRunner, which cannot run without spawning claude —
               # same shape as internal/improve's runner)

$ cd tools/swarmery/web && npm run build
(tsc --noEmit && vite build)  →  ✓ built in 286ms
```

**Test names.** `internal/extract` — `TestExtractInsertsSuggestedCards`, `TestExtractIsIdempotent`, `TestExtractDedupesTitlesDifferingOnlyInCaseAndSpacing`, `TestExtractCapsAtTenTasks`, `TestExtractAcceptsEmptyArray`, `TestGarbageOutputInsertsNothingAndErrors` (4 subtests: prose / object-not-array / truncated fence / empty), `TestMalformedItemsAreDroppedNotFatal`, `TestRunnerErrorSurfaces`, `TestDispatchedSessionIsRefused`, `TestUnknownSessionIsNotFound`, `TestSingleFlightPerSession`, `TestSingleFlightIsPerSession`, `TestDigestCarriesIntentAndWork`, `TestDigestIsBounded`, `TestAcceptedExtractedCardMovesToReviewOnSessionEnd`, `TestUnacceptedExtractedCardIsNotSwept`, `TestModelPin`, `TestCaptureKeyShape`. `internal/api` — `TestExtractEndpointInsertsAndReportsCount`, `TestExtractEndpointGarbageOutputIs502`, `TestExtractEndpointDispatchedSessionIs409AndCostsNothing`, `TestExtractEndpointUnknownSessionIs404`, `TestExtractEndpointUnattachedIs503`, `TestExtractEndpointRejectsCrossOrigin`, `TestAttachExtractWiresNotify`, `TestExtractSkipErrorMapsTo409`. Every one runs against a fake `Runner`; no test spawns a real `claude`.

### Deviations

1. **Base branch — the significant one.** The doc specifies `feat/board-capture-llm-extract` off `dev`, "after phases 3–4 merge". Phases 1–4 are **not merged into `dev`**; they live unmerged on `swarm/plan-67` (`b7c441d`, `9c35d54`, `eb81a43`, `00d4bc5`, `07ddd1f`), which is a descendant of `dev`. The executor worktree was created at `dev`, where `internal/taskcap` and `internal/ingest/capture.go` do not exist — the phase's stated premises. Rather than block, I reset the worktree branch onto `swarm/plan-67`, which satisfies the premise in substance (the dependencies are present and are this plan's own lineage). **Consequence for the operator:** commit `d6b9acf` sits on top of phases 1–4, so it cannot be merged to `dev` before them. Merge `swarm/plan-67` (or its PR) first; git will dedupe the shared commits.
2. **Response is awaited, not fire-and-forget.** The doc's Design line says "async 202 like `POST /api/tasks/{id}/verify`", while the same doc's UI line and acceptance criterion 2 require the response to carry the inserted count *and* surface a malformed-output error to the UI. Those cannot both hold with a true fire-and-forget 202 — a 202 has no count yet and a parse failure has no row to land on, so it would vanish into the daemon log. I followed the acceptance criteria: the cheap gates (404/409) are still pre-flighted synchronously exactly as `verify.go` splits them, but the run itself is awaited and its result is the response body. The **202 status code is kept** as specced. The request is bounded by the runner's own 5-minute timeout, and the UI shows a pending state for the duration. This is called out in the endpoint's file header comment.
3. **Phase gating condition not met (deliberate, operator's call).** The doc marks this phase OPTIONAL — "build only after 1–5 are deployed and the deterministic capture proves too coarse in practice". Phases 1–4 are not merged, phase 5 is not on `swarm/plan-67`, and nothing is deployed, so that judgment call cannot have been made. The phase was nonetheless explicitly dispatched for execution, which I treated as the decision to build it. Flagging it because the feature is advisory polish over a capture path that has not yet met real sessions — its prompt contract may want tuning once it has.
4. **`truncate` counts its ellipsis inside the budget**, unlike `internal/ingest.clip` which appends `…` past `n`. Here `n` is a real ceiling (16KB is a cost bound, 120 is a column width), so "≤ n runes" has to hold for the returned string. Documented at the function.

### Notes for the operator

- **No migration.** This phase adds no schema: `origin='llm'` was already in migration 0048's closed provenance set and `taskcap.ValidOrigin` already accepted it.
- **`internal/toolproc` flake seen once**, not caused by this work: `TestStartParsesDashboardURL` timed out (3s budget waiting on an external process spawn) during one loaded full-suite run. It passes in isolation both with my changes and with them stashed at the base commit, and passes on a clean `make test` (exit 0). Unrelated to anything this phase touches — worth a separate look if it recurs in CI.
- **Not verified end-to-end against a live daemon.** The plan README's Definition of Done lists an E2E smoke after `make install`; the button has not been clicked against a real session with a real `claude`, only against fake runners. Worth one manual pass before this ships, particularly to see whether the prompt contract produces useful tasks rather than merely well-formed ones.
