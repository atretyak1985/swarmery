# Phase 4 — Advisor, lesson and retirement sources + accept
Status: Done
**Covers:** SC-10, SC-11, SC-12, SC-13, SC-14, SC-15
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/inbox-triage-p4-decisions` off `main` (after phase 2 merged) · **Depends on:** 2 · **Estimate:** 1.5 days

## Goal

A run dismisses informational recommendations on its own, leaves a verdict with reasoning on every lesson candidate, retirement proposal and other recommendation, and the operator can accept one suggestion or all of them through the code path the manual buttons already use.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/triage/source_lesson.go`, `source_retire.go`, `advisor_class.go` (+ tests)
- Create `tools/swarmery/internal/api/triage_advisor.go`, `triage_accept.go` (+ tests)
- Modify `tools/swarmery/internal/api/retro.go` (`patchRecommendation`, `:1440` — extract the status change), `improve.go` (`improveRecommendation`, `:116` — extract the start), `server.go` (`NewServer`, `:45` — register the advisor source), `routes.go`
- Modify `tools/swarmery/internal/triage/service.go`, `store.go` (`Verdict(id)`, `MarkAccepted`, `MarkStale`)
- Modify `tools/swarmery/cmd/swarmery/main.go` (register lesson and retirement sources)

## Implementation Details

`advisor_class.go` — the closed table (SC-10: "the list is closed and lives in code"):
```go
const (ClassInformational = "informational"; ClassCard = "card"; ClassImprove = "improve"; ClassPlain = "plain")
var informationalRules = map[string]bool{"R9": true}
var cardRules          = map[string]bool{"R3": true, "R7": true, "R10": true, "T1": true}
var improveRules       = map[string]bool{"R2": true, "R4": true, "R8": true, "R11": true, "T2": true}
// AdvisorClass: card needs a project to put the card in; improve needs a target the
// improve flow can rewrite. Either missing → plain.
func AdvisorClass(rule string, hasProject, improvable bool) string
```
Sources (all: one `Part`, `Ref` = row id as text, `Apply`/`Undo` return an error unless stated):

| Source | Collect | Allowed | Open |
|---|---|---|---|
| `LessonSource{DB}` | `lessons.List(db, "candidate")` (`internal/lessons/review.go:145`) | `accept`, `not-useful` | status `candidate` |
| `RetireSource{DB, Cfg}` | `lessons.ListProposals(db, cfg, false)` (`retire.go:501`) | `stop`, `keep` | state `proposed` |
| `advisorSource{h}` (api) | `recommendations` in status `proposed`, narrowed to the scope with the attribution `buildRetroRecommendations` uses (`internal/api/retro.go:1245-1300`) | by class | status `proposed` |

Lessons and retirements are fleet-wide: they are collected for every scope, as the Inbox shows them under every project.

Judge instructions (in each source's `Instruction`):
- lesson — "`accept` when the sentence is a general rule a future run in these areas can act on. `not-useful` when it names one plan, phase or ticket, restates the obvious, or cannot be acted on." Evidence: title, guidance, cause or source paragraph, area globs, recurrences, off-plan index.
- retirement — "`stop` when the evidence shows the lesson no longer helps; `keep` when it is still plausibly useful and the reason is only low traffic." Evidence: guidance, reason, detail, effectiveness numbers.
- advisor/card — "`fix-card` when an agent can fix this with one task in the project's repository; payload `{\"title\": ≤80 chars, \"prompt\": a self-contained task: what is wrong, the evidence, what done looks like, how to verify}`. Otherwise `dismiss`."
- advisor/improve — "`improve` when the evidence points at the agent's or skill's own instructions; otherwise `dismiss`."
- advisor/plain — "`track` when the operator should commit to fixing it; `dismiss` when it is noise or already handled."

`advisorSource` is also a `triage.Decider`: class `informational` returns `dismiss` with the reason "Informational: the session it describes is over, so nothing in it can change. The advice applies to future sessions." — no model call. Its `Apply` handles only that value:
```sql
UPDATE recommendations SET status='dismissed', updated_at=? WHERE id=? AND status='proposed'   -- prior {"status":"proposed"}
-- Undo:
UPDATE recommendations SET status='proposed',  updated_at=? WHERE id=? AND status='dismissed'
```
Undo writes SQL directly: `dismissed → proposed` is not a legal PATCH transition (`legalRecTransition`, `retro.go:1426`) and must stay illegal for the operator's endpoint. `improvable` = `target_kind='skill'` or (`target_kind='agent'` and `h.Improve.AgentInRegistry(advisor.NormAgent(target))`).

Refactors (behaviour unchanged, existing handler tests must stay green):
```go
// from patchRecommendation: validation, BaselineFor on accept, the guarded UPDATE, the re-select.
func (h *Handler) setRecommendationStatus(id int64, status string) (recommendationDTO, int, error)
// from improveRecommendation: the accepted check, skill/agent routing, open-proposal 409, async Generate.
func (h *Handler) startImprove(recID int64) (code int, body map[string]any)
```
`triage_accept.go`:
- `POST /api/triage/verdicts/{id}/accept` (`requireLocalOrigin`). Verdict must be `suggested`, else 409. `Source.Open(ref)` false → `MarkStale`, 409 `{"error":"the item changed","state":"stale"}`. Then by kind/value:

| Kind / value | Call |
|---|---|
| lesson `accept` / `not-useful` | `lessons.Accept(db, id, now)` / `lessons.Dismiss(db, id, verdict.Reason, now)` |
| retire `stop` / `keep` | `lessons.ConfirmRetirement(db, lessonVerifyCfg, id, now)` / `lessons.KeepLesson(...)` |
| advisor `dismiss` / `track` | `setRecommendationStatus(id, "dismissed" / "accepted")` |
| advisor `fix-card` | `setRecommendationStatus(id, "accepted")`, then `NewRoutinesTaskCreator(h.DB).CreateTask(projectID, title, prompt, "todo")` |
| advisor `improve` | `setRecommendationStatus(id, "accepted")`, then `startImprove(id)` |

  The judge's payload is untrusted *(amended 2026-10-06)*: take only `title` (cut to 80 runes) and `prompt` (cut to 8,000 bytes) from it, both required non-empty strings, else the accept fails with 422; the card's project is the verdict's `project_id` (stored by the engine from the item), never a value from the payload.
  The card prompt is the judge's prompt plus a footer line `Recommendation #<id> (<rule>): <title>`. An improve 409 (a proposal is already open) still counts as success.

  **Order and retry (amended 2026-10-06 after review — this replaces the earlier "retry-safe" sentence, which contradicted the advisor source's `Open` = status `proposed`).** The handler is claim-first: validate → `MarkAccepted` (guarded `suggested → accepted`) → act → on failure `ReopenSuggestion`. That alone makes a second card impossible; nothing reads a `cardId` from the payload (it is model output). After a successful `CreateTask` the stored payload is rewritten as `{title, prompt, cardId}` with the real card id. When `fix-card` or `improve` fails after this request moved the recommendation to `accepted`, the request puts it back to `proposed` (guarded direct SQL, baseline cleared) before reopening the verdict, so the item is open again and a retry works. Advisor `dismiss` / `track` act only while the recommendation is still `proposed`; otherwise the suggestion is stale. `accept-all` works oldest-first in pages and reports `remaining`.
- `POST /api/triage/verdicts/accept-all` body `{"project"?}` → applies every `suggested` verdict in scope in id order and returns `{"accepted":[…],"stale":[…],"failed":[{"id","error"}]}`. `sample` verdicts are never included — those need the operator's own answer.

## Copy-paste Agent Prompt

```
You are implementing phase 4 of the inbox-triage-agent plan in /Volumes/Work/swarmery (tools/swarmery).
Phase 2 (internal/triage engine, policy table with advisor/lesson/retire rules, /api/triage routes) is merged on main.
Fresh worktree: git worktree add /Volumes/Work/swarmery-triage-p4 -b feat/inbox-triage-p4-decisions main

READ FIRST: tools/swarmery/internal/triage/{types,policy,service}.go and service_test.go;
tools/swarmery/internal/lessons/review.go (List, Accept, Dismiss), retire.go (ListProposals, ConfirmRetirement,
KeepLesson, Proposal); tools/swarmery/internal/api/retro.go lines 1190-1300 and 1420-1500, improve.go lines 80-200,
lessons.go, lesson_verify.go, routines_taskcreator.go, server.go lines 40-70; tools/swarmery/internal/advisor/advisor.go
lines 204-360 (sweep, upsert, dismiss suppression). Design: this phase doc, Implementation Details.

TASKS
1. advisor_class.go + table test over every rule id R1..R12, T1, T2 with hasProject/improvable on and off.
2. LessonSource and RetireSource with tests (collect only open rows; Open flips when the row is decided).
3. Extract setRecommendationStatus and startImprove; the existing patchRecommendation / improveRecommendation
   tests pass unchanged.
4. advisorSource: scope attribution, classes, Decider for informational, Apply/Undo for the dismiss. Tests: an R9
   row is dismissed by a run with no judge call and its verdict carries the reason; an R3 row is never dismissed
   by a run even when the stub judge answers dismiss (it becomes a suggestion); Undo reopens the R9 row; a card
   rule with no attributable project is classed plain.
5. Accept + accept-all with tests: each row of the table above reaches its function; fix-card creates exactly one
   card in column todo with the footer, sets the recommendation accepted, and a second accept creates none;
   improve on a registry agent returns generating; a suggestion whose item was decided elsewhere becomes stale
   and nothing is applied; accept-all continues past one failing verdict and reports it; sample verdicts are skipped.
6. Register: lesson and retirement sources in main.go; the advisor source in NewServer when triage is attached
   (confirm AttachTriage runs before NewServer; if not, register lazily on first use).

DO NOT: let a run accept a lesson, confirm a retirement, accept a recommendation, create a card or start improve —
those happen only inside the accept handlers; change legalRecTransition; touch web/; call claude in a test.

VERIFY:
  go -C /Volumes/Work/swarmery-triage-p4/tools/swarmery build ./...
  go -C /Volumes/Work/swarmery-triage-p4/tools/swarmery test ./internal/triage ./internal/api ./internal/lessons ./internal/advisor
  make -C /Volumes/Work/swarmery-triage-p4/tools/swarmery test

TICK CONTRACT: flip `Status:` to `In progress`; add a `kind: posterior` block in `## Forecast` before the first edit;
tick each satisfied box in THIS doc right after its verification passes (one edit per task); when the last box is
ticked fill `## Completion Report` (≤50 lines) with the mandatory **Blocked calls**, **Delegation cost**,
**What would have made this cheaper** fields (wording: /Users/dev/.claude/plugins/cache/swarmery/core/3.10.0/skills/workspace-plans/resources/plan-format.md),
each written out even when empty.

REPORT BACK: branch, SHAs, how recommendations are attributed to a project (function + file:line you reused),
test counts. No push/PR unless told.
```

## Dependencies

Phase 2 merged. Independent of phases 1 and 3.

## Acceptance Criteria

- [x] `AdvisorClass` table test passes for every rule id and both flags (`go test ./internal/triage -run AdvisorClass`).
- [x] A run stores a `suggested` verdict with a reason on a lesson candidate and on a retirement proposal and changes neither row (`go test ./internal/triage -run 'Lesson|Retire'`).
- [x] A run dismisses an R9 recommendation with a readable reason and no judge call, never dismisses another rule, and undo reopens it (`go test ./internal/api -run TriageAdvisor`).
- [x] `patchRecommendation` and `improveRecommendation` tests pass unchanged after the extraction (`go test ./internal/api -run 'Recommendation|Improve'`).
- [x] Accepting a `fix-card` suggestion creates exactly one `todo` card with the prompt and footer and sets the recommendation `accepted`; a repeat creates none; accepting `improve` starts the improve flow (`go test ./internal/api -run TriageAccept`).
- [x] A suggestion whose item changed is marked `stale` and not applied; accept-all reports accepted, stale and failed ids and does not stop at a failure (`go test ./internal/api -run 'TriageStale|TriageAcceptAll'`).
- [x] `make -C tools/swarmery test` exits 0 in the phase worktree.

## Notes

The advisor refreshes `updated_at` on every pass for open rows (`advisor.go:311-320`), so `Open` compares status only, never timestamps. A dismissed row stays suppressed for `DismissSuppressDays` and reopens by itself if the rule keeps firing (`advisor.go:324-337`) — that is what makes the R9 auto-dismiss reversible without anyone's action.

## Forecast

```yaml
kind: prior
written_at: 2026-10-06T07:10:00Z
areas: [internal/triage, internal/api, cmd/swarmery]
files: [internal/api/triage_advisor.go, internal/api/triage_accept.go, internal/api/retro.go, internal/api/improve.go, internal/triage/source_lesson.go, internal/triage/source_retire.go, internal/triage/advisor_class.go]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["project attribution of a recommendation is not a reusable function", "handler extraction changes status codes", "AttachTriage runs after NewServer"]
confidence: 0.6
```

## Completion Report

**What shipped.** Three triage sources and the only two endpoints that carry a suggestion out.
- Advisor recommendations: an informational rule (`R9`, a closed list in code) is dismissed by the run itself — by rule, no model call, undoable; every other rule only gets a suggestion by class (`fix-card` with a task prompt, `improve`, `track`, `dismiss`).
- Lesson candidates and lesson retirements: suggest-only; their sources refuse to apply anything.
- `POST /api/triage/verdicts/{id}/accept` and `/accept-all` perform a suggestion through the functions the manual buttons use (`lessons.Accept` / `Dismiss` / `ConfirmRetirement` / `KeepLesson`, the extracted `setRecommendationStatus` and `startImprove`). `fix-card` creates one board card in column `todo` in the verdict's project.

**Commit.** `eaef11df` on `feat/inbox-triage-p4-decisions` (worktree `/Volumes/Work/swarmery-triage-p4`), 19 files, +2,839 / −70. **Stacked on the phase-2 branch head `e40ecefd`** (PR #477 still open): rebase onto `main` after #477 merges; expect small conflicts with phase 3 in `main.go`, `routes.go` and the generated count in `site/index.html` (regenerate with `scripts/docgen/apply-counts.sh`). **Update 2026-10-06:** after #477 merged, rebased onto `main` `667e07d1` as `8e24907f` (one conflict, the generated count, regenerated: REST routes 216 → 218); all PR-template gates re-run green on the rebased tree (`make build`, full `make test` exit 0 with 96 packages); pushed; PR #482 (https://github.com/atretyak1985/swarmery/pull/482) open against `main`. It and #481 touch the same places; the second to merge needs a rebase.

**Verification.**
- `make -C tools/swarmery test` on the committed tree: exit 0, 95 packages `ok`, no `FAIL` line. `internal/triage` coverage 90.8%.
- The tests the criteria name pass when run by name (61 PASS across `internal/triage` and `internal/api`); the pre-existing `patchRecommendation` / `improveRecommendation` test files are not in the diff and pass unchanged.
- `apply-counts --check` clean (REST routes 216 → 218).
- Independent review, two rounds: round 1 SPEC FAIL / QUALITY FAIL (2 Important), round 2 SPEC PASS / QUALITY PASS with no Critical or Important. Both rounds confirmed: no action without an accept request; no second card on any path.

**Where reality diverged.**
- Split into three executor dispatches (4a classes + lesson/retire sources + mark helpers; 4b handler extraction + advisor source; 4c accept endpoints) plus one fix round.
- Review round 1 found two real defects, both now fixed: a `cardId` in the model's payload suppressed card creation; and a failed `fix-card` / `improve` left the recommendation `accepted` and the suggestion unretryable — the plan's own contradiction ("already accepted is not an error" vs the advisor source's `Open` = status `proposed`), amended above. The handler now compensates: it puts the recommendation back to `proposed` when the action fails after this request accepted it.
- The retire source registers in `NewServer` with `lessonVerifyCfg`, not in `main.go` with the default config: `main.go` attaches the env-derived config only after it builds the triage service (controller fix before review, with a test).
- New test seam `Handler.triageAcceptHook` (nil in production), in the style of `recPatchHook`.
- Additional helpers in `internal/triage`: `VerdictOpen`, `ReopenSuggestion`, `SetVerdictPayload`, `ListSuggestedAfter`, `CountSuggested`.
- No `kind: posterior` forecast: executors were told not to edit plan documents.

**Deferred (Minor, from review round 2 — for the next change that touches `triage_accept.go`).**
1. The "still `proposed`" re-check for `dismiss` / `track` and the status write are two queries; a guarded `UPDATE … WHERE status='proposed'` would close the remaining millisecond window.
2. When the operator dismisses the recommendation between this request's accept and a failed action, the 500 text says it "was left accepted" though it is `dismissed`.
3. If `ReopenSuggestion` itself fails on the item-changed path, `accept-all` files the verdict under `stale` instead of `failed`.
4. After `CreateTask` succeeds but `SetVerdictPayload` fails, the stored payload is still the model's original.
Known and accepted: the advisor source reads the improve registry once per collect, which runs `git fetch` (bounded, best-effort); a crash between accepting the recommendation and the action leaves both `accepted` with nothing done.

**Blocked calls** — none refused. One background `make test` was stopped twice by the controller because the tree was about to change (the retire fix, then the fix round).

**Delegation cost** — executors: 4a 299 s (~129k tokens), 4b 576 s (~137k), 4c 393 s (~141k), fix round 361 s (~125k); reviewers: 187 s (~100k), 89 s (~54k). About 690k subagent tokens. Dollar cost not reported by the platform.

**What would have made this cheaper** — Stating the retry rule once, consistently with the source's `Open`, in the plan would have avoided the fix round.
