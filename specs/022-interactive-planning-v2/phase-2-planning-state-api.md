# Phase 2 — Planning state machine & API

Status: Done

Repo: `/Volumes/Work/swarmery` · Branch: `feat/interactive-planning-v2`
Depends on: phase 1 · Estimate: 1–1.5 days
Packages touched: `tools/swarmery/internal/planning`, `tools/swarmery/internal/api`

## Objective

Make the planning service durable and interactive: persist sessions/turns, parse
agent turns off the ingest bus, and expose `answer` / `refine` / `proceed`
endpoints plus an extended status DTO. After this phase the whole wizard works via
curl; the UI (phase 3) is rendering only.

## Design

### 1. Resume-spawn helper — factor out of `internal/api/session_message.go`

Extract the spawn body (`session_message.go:171-193,227-245`) into a reusable
function in the same package (new file `internal/api/resume.go`):

```go
// startResume spawns `claude -r <uuid> -p <text>` in cwd with single-flight per
// session uuid (msgInFlight), sessionMessageTimeout, and session_updated edges.
// onExit (nil ok) runs after the process exits, before the slot is released —
// the planning endpoints use it to roll status back to awaiting_answer on error.
// Returns false when a resume is already in flight for uuid.
func startResume(sessionID int64, sessionUUID, cwd, text string, onExit func(err error)) (started bool, err error)
```

`PostSessionMessage` keeps its validation (live-process gate, cwd check) and calls
`startResume`. Planning endpoints call it too — same map, so a wizard answer and a
composer message can never race the same transcript. `claudeBin()` reuse as-is.

### 2. Durable session lifecycle — `internal/planning/service.go` + new `internal/planning/state.go`

`Service` gains `Ingest ParsedTurnSource` — but concretely (KISS, matching how
`api.AttachPlanning` wires Notify today): the api layer already receives ingest
notifications; add a hook instead of a new bus subscription:

- `Service.Start` (service.go:129): after taking the slot, INSERT into
  `planning_sessions (project_id, session_uuid, status='generating', idea,
  created_at, updated_at)`.
- New `Service.OnSessionTurns(sessionUUID string)` — called by the api layer's
  existing ingest fan-out (see §4) whenever new turns land for a session. It:
  1. Looks up the `planning_sessions` row by uuid (miss ⇒ return — not a planner).
  2. Loads the LAST assistant turn text + thinking for that session
     (`turns` table via `h.DB`; same query shape as dispatch's
     `lastAssistantText`, `internal/dispatch/service.go:822`).
  3. If status is `proceeding` and the text contains `PLAN SAVED:` → extract the
     absolute path, set `status='done', plan_dir=…`. (Also tolerate `PLAN SAVED:`
     arriving while `generating` — model may skip ahead.)
  4. Else `ParseTurn(text)`:
     - Question found → UPDATE `current_question`, `running_plan`
       (from `question.runningPlan`), `raw_reply=NULL`, `status='awaiting_answer'`;
       INSERT the question into `planning_turns (seq=next, question, reasoning)`.
     - No question → `current_question=NULL`, `raw_reply=text`,
       `status='awaiting_answer'` (raw fallback).
  5. Fire `Notify(projectID)`.
  Idempotency: recompute from the latest assistant turn only; if the newest
  `planning_turns.question` has the same `id` as the parsed one, update its row
  instead of inserting (re-ingest safe).
- `Service.Answer(projectID, questionID, selected []string, otherText string)`:
  validates row exists + `status='awaiting_answer'` + `current_question.id ==
  questionID` (when current_question set; raw-fallback mode accepts free text via
  `otherText` with `questionID=""`), stamps the answer JSON onto the newest
  `planning_turns` row, sets `status='generating'`, returns the resume text from
  `BuildAnswerMessage` (or raw `otherText` in fallback mode). Sentinels:
  `ErrNotAwaiting`, `ErrWrongQuestion`, `ErrNoSession`.
- `Service.Refine(projectID, instructions)` — same admission, answer JSON
  `{kind:'refine', instructions}`, text from `BuildRefineMessage`.
- `Service.Proceed(projectID)` — requires `awaiting_answer`, sets
  `status='proceeding'`, text from `BuildProceedMessage`.
- `Service.WizardSnapshot(projectID)` — extended DTO (§3), joining the newest
  `planning_sessions` row + its `planning_turns`. Reconcile: if
  `status='generating'` and `updated_at` older than 16 min (resume timeout + 1)
  and no resume in flight, flip to `awaiting_answer` (daemon-restart heal).
- `Cancel` also sets `status='cancelled'` on the open row. `runAndHandle` exit with
  non-zero/timeout while status is `generating` ⇒ `status='failed'`.

Statuses (closed set): `generating | awaiting_answer | proceeding | done | failed |
cancelled`. The in-memory single-flight map stays authoritative for "a claude
process is alive"; DB status is authoritative for the wizard state.

### 3. API — extend `internal/api/planning.go`

Routes (add in `internal/api/routes.go` next to the existing planning routes; all
mutating ones wrapped `requireLocalOrigin` like `startPlanning`):

- `GET /api/projects/{id}/planning` — replace payload with the wizard DTO:

```jsonc
{
  "active": true, "sessionUuid": "…", "sessionId": 123, "startedAt": "…", // unchanged
  "status": "awaiting_answer",
  "currentQuestion": { /* PlanningQuestion */ },
  "runningPlan": { /* PlanningSummary */ },
  "rawReply": null,                    // string when parse failed
  "history": [ { "seq": 1, "question": {...}, "answer": {...} | null, "reasoning": "…" } ],
  "planDir": null                      // string when done
}
```

  Field names must match `web/src/api/types.ts` additions in phase 3 verbatim.
  When no `planning_sessions` row exists for the project, return the legacy shape
  (`active:false`, nulls) — the page treats it as idle.
- `POST /api/projects/{id}/planning/answer` — body
  `{questionId: string, selectedOptionIds: string[], otherText?: string}`.
  Flow: `planningSvc.Answer(...)` → resolve session row (`sessions` by uuid; 409
  if not yet minted) → `startResume(sessionID, uuid, cwd, text, onExit)` where
  onExit with err ⇒ status back to `awaiting_answer` (retryable). 202 `{status:
  "generating"}`. Errors: 400 bad body; 404 no session; 409 not awaiting / wrong
  question / resume busy.
- `POST /api/projects/{id}/planning/refine` — body `{instructions: string}`
  (trimmed non-empty, ≤4000 chars). Same spawn flow. 202.
- `POST /api/projects/{id}/planning/proceed` — no body. Same spawn flow with
  `BuildProceedMessage()`. 202 `{status:"proceeding"}`.
- Ingest hook (§2): in the api layer where session turn notifications already fan
  out to WS (`internal/api/ws.go` / the ingest bus consumer), add: on
  `NoteEventAppended`/`NoteSessionUpdated`, if `planningSvc != nil`, call
  `planningSvc.OnSessionTurns(sessionUUID)` async via the service's spawn seam.
  Keep it cheap: OnSessionTurns early-returns on non-planner sessions with one
  indexed SELECT.

### 4. Tests (`internal/planning/service_test.go`, `internal/api/planning_test.go`)

Service tests (sqlite temp DB, fake Runner, `Go: func(f){f()}` sync seam — existing
pattern in `service_test.go`):
- Start inserts a `planning_sessions` row (status generating).
- OnSessionTurns with a question turn → awaiting_answer + turn row + running plan.
- OnSessionTurns idempotent on re-ingest (same question id → no duplicate row).
- OnSessionTurns with prose only → raw_reply set, current_question NULL.
- Answer happy path → status generating, answer JSON stamped, message text
  contains selected ids; wrong question id → ErrWrongQuestion; when not awaiting →
  ErrNotAwaiting.
- Proceed → proceeding; then OnSessionTurns with `PLAN SAVED: /x/y/plan` → done +
  plan_dir.
- Stale-generating reconcile flips to awaiting_answer.

API tests (httptest, `planningSvc` attached with fake runner; follow
`planning_test.go`'s existing hermetic style): route wiring, status codes for
400/404/409 paths of answer/refine/proceed, DTO field names snapshot.

## Copy-paste agent prompt

```
You are implementing Phase 2 of "Interactive Planning v2" in the repo /Volumes/Work/swarmery.
Branch feat/interactive-planning-v2 (phase 1 must already be merged into it — verify internal/planning/protocol.go exists before starting; if absent, STOP and report).

READ FIRST:
1. /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/27/interactive-planning-v2/spec.md
2. This phase doc (plan/phase-2-planning-state-api.md) — Design is the contract.
3. tools/swarmery/internal/planning/{service.go,protocol.go,prompt.go,runner.go} and service_test.go
4. tools/swarmery/internal/api/{planning.go,session_message.go,routes.go,ws.go}
5. tools/swarmery/internal/dispatch/service.go lines 810-841 (lastAssistantText query pattern)

TASKS (TDD, one conventional commit per task):
1. Factor the claude -r spawn out of internal/api/session_message.go into internal/api/resume.go startResume(...) per Design §1; PostSessionMessage behavior unchanged (existing session_message tests must stay green untouched).
2. internal/planning/state.go + service.go changes per Design §2 (durable rows, OnSessionTurns, Answer/Refine/Proceed, WizardSnapshot, status transitions incl. failed/cancelled/stale-reconcile). Write the service tests from Design §4 FIRST, then implement.
3. internal/api/planning.go: extended GET DTO + answer/refine/proceed handlers + route wiring in routes.go + ingest hook calling OnSessionTurns per Design §3. Write the API tests from Design §4 first.
4. Verify: cd tools/swarmery && make test (all green, coverage floor holds). Manual smoke (daemon running locally): curl the GET endpoint for a project with no session → legacy idle shape.

DO NOT: change the prompt template, ParseTurn, migrations (phase 1 owns them), or anything under web/ (phase 3). Do not add WS message types.

TICK CONTRACT (live progress — do this DURING the work, not at the end): the dashboard renders this doc's checkboxes live. The moment a numbered task's verification passes, edit /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/27/interactive-planning-v2/plan/phase-2-planning-state-api.md and flip every acceptance-criteria checkbox that task satisfies from "- [ ]" to "- [x]". One edit per completed task, immediately after its tests go green — never batched at the end.

REPORT BACK: commits, make test output, and the exact GET DTO JSON produced by your test snapshot (phase 3 will mirror it in TypeScript).
```

## Acceptance criteria

- [x] `startResume` helper exists; `PostSessionMessage` uses it; pre-existing session_message tests pass unmodified
- [x] `planning_sessions` row inserted on Start; `OnSessionTurns` drives generating→awaiting_answer with question+reasoning persisted, raw-fallback path sets `raw_reply`, re-ingest is idempotent
- [x] `Answer`/`Refine`/`Proceed` enforce the status machine (sentinel errors mapped to 409s) and produce resume messages via the phase-1 builders
- [x] `PLAN SAVED:` detection sets `status='done'` + `plan_dir`; runner failure/timeout sets `failed`; stale `generating` reconciles to `awaiting_answer`
- [x] `GET /api/projects/{id}/planning` returns the extended DTO exactly as Design §3 (snapshot-tested); answer/refine/proceed routes wired with requireLocalOrigin
- [x] Full wizard loop passes in service tests without a claude binary (fake runner); `make test` green with coverage floor ≥70%

## Completion Report

The wizard is now durable and drivable via curl: `claude -r` resume spawn factored into
`api/resume.go` `startResume` (shared single-flight with the composer), planning state machine
(`generating → awaiting_answer → proceeding → done` + failed/cancelled + stale-generating heal)
persisted in `planning_sessions`/`planning_turns`, `OnSessionTurns` parsing off the ingest
fan-out, and `answer`/`refine`/`proceed` endpoints with the extended GET DTO.

- Commits: `5a93e40` (resume factoring), `4c94510` (state machine), `9f9f208` (endpoints+DTO),
  `2c7301c` (TOCTOU hardening: CAS status writes, uuid-keyed revert)
- Verification: full wizard loop passes in service tests with a fake runner; status-code matrix
  (400/404/409) covered; `make test` green, session_message tests untouched
- Deviations: extra hardening commit beyond the doc (TOCTOU holes found during testing)
