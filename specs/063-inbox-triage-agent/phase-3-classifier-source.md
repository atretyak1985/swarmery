# Phase 3 — Classifier source: agent labels, audit sample, undo
Status: Done
**Covers:** SC-8, SC-9, SC-11
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/inbox-triage-p3-classifier` off `main` (after phases 1 and 2 merged) · **Depends on:** 1, 2 · **Estimate:** 1 day

## Goal

A triage run labels the classifier queue: one judge call per session, each answer written as an `agent` label, up to 5 sessions per run kept back as an audit sample, every agent label undoable.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/triage/source_classifier.go`, `source_classifier_test.go`
- Create `tools/swarmery/internal/decide/evidence_export.go` (+ test): exported evidence and the agent-label undo
- Modify `tools/swarmery/internal/api/triage.go` (+ test): `GET /api/triage/audit`; `routes.go`
- Modify `tools/swarmery/cmd/swarmery/main.go`: register the source after `triage.NewService` (added in phase 2)

## Implementation Details

`internal/decide/evidence_export.go`:
```go
// SessionEvidence is the text the D2 classifier was shown about a session: the
// opening line plus the digest (d2Digest, d2.go:215). Read-only.
func SessionEvidence(db *sql.DB, sessionUUID string) (string, error)

// ClearAgentTruth removes a label a triage run wrote. It never touches an
// operator or observed label.
func ClearAgentTruth(db *sql.DB, id int64) error
//  UPDATE decisions SET ground_truth=NULL, ground_truth_at=NULL, ground_truth_source=''
//   WHERE id=? AND ground_truth_source='agent'   → sql.ErrNoRows when nothing matched
```
Build `SessionEvidence` from the existing unexported pieces (`loadD2Facts` `d2_rules.go:336`, `openingLine`, `d2Digest`); do not duplicate their logic.

`source_classifier.go` — `type ClassifierSource struct{ DB *sql.DB; SystemPath string; now func() time.Time }`:
- `Kind()` = `"classifier"`, class `""`.
- `Collect`: `decide.LabelQueue(db, decide.QueueOptions{Limit: -1, ProjectID: sc.ProjectID, SystemPath: s.SystemPath})`, grouped by `SessionUUID`, oldest group first (a non-zero `limit` caps the sessions; the engine passes 0). Decisions with an empty `SessionUUID` (run subjects) are skipped — there is no transcript to judge. One `Item` per session: `Key` = session uuid, `Title` = session title or the uuid's first 8 chars, `WaitingSince` = oldest `CreatedAt`, `ProjectID` from the session; one `Part` per decision: `Ref` = decision id as text, `Label` = question id, `Allowed` = `QueueItem.Options`.
- `Collect` is a cheap listing (one `LabelQueue` query, no evidence); the engine passes limit 0 and applies the cap itself after filtering blocked items. The source implements `triage.Preparer`: `Prepare` fills `Instruction` and `Evidence` only for the sessions that will be judged *(amended 2026-10-06 with the phase 2 engine contract)*.
- `Evidence` (built in `Prepare`): `decide.SessionEvidence` + a transcript excerpt from `turns` for the main thread (`agent_name IS NULL`): the first `role='user'` turn's `text` cut to 2,000 bytes, then the last 4 turns as `<role>: <text cut to 1,500 bytes>`. Cut on a rune boundary (`tail`, `internal/decide/decide.go:435`, is unexported — write a local helper).
- `Instruction`: "For each question pick the answer that describes what actually happened in this session. The local model's guess is shown for reference and is often wrong. Answer `skip` for a question the evidence cannot settle — a wrong answer is worse than none." Each part line shows the question id, the local model's `Answer` and the allowed values.
- `Apply`: `decide.ValidateTruth(db, id, value)` then `decide.RecordGroundTruth(db, id, value, decide.TruthAgent, now)`. `ErrAlreadyLabelled` (the operator answered meanwhile) is returned as an error; the engine stores that part as `failed`. `Prior` = `{}`.
- `Undo`: `decide.ClearAgentTruth(db, id)`; the question returns to the queue.
- `Open(ref)`: true while the decision's `ground_truth IS NULL`.

Audit sample (engine behaviour from phase 2, `policy["classifier"].SampleMax = 5`): sampled sessions get verdicts in state `sample`, `Apply` is not called, so the questions stay in the queue. When the operator answers one through the existing `POST /api/decisions/{id}/ground-truth`, `SweepOpen` moves its verdict to `audited`.

`GET /api/triage/audit` → `{"answered": n, "agree": m, "byQuestion": [{"questionId","answered","agree"}]}`:
```sql
SELECT d.question_id, COUNT(*), SUM(LOWER(v.value) = LOWER(d.ground_truth))
  FROM triage_verdicts v JOIN decisions d ON d.id = CAST(v.ref AS INTEGER)
 WHERE v.kind = 'classifier' AND v.state IN ('sample','audited')
   AND d.ground_truth IS NOT NULL AND d.ground_truth_source = 'operator'
 GROUP BY d.question_id
```
Compare with `decide.Agrees` (`d2.go`, used at `:513`) instead of the raw `LOWER` equality if it is exported for the question — legacy `failure_cause` labels have parent/child agreement rules.

Registration in `main.go`, right after `triage.NewService`:
```go
triageSvc.Register(&triage.ClassifierSource{DB: db, SystemPath: ingest.SystemDir()})
```

## Copy-paste Agent Prompt

```
You are implementing phase 3 of the inbox-triage-agent plan in /Volumes/Work/swarmery (tools/swarmery).
Phases 1 (decide.RecordGroundTruth with a source, LabelQueue(QueueOptions); the System path is ingest.SystemDir()) and
2 (internal/triage engine, /api/triage routes) are merged on main.
Fresh worktree: git worktree add /Volumes/Work/swarmery-triage-p3 -b feat/inbox-triage-p3-classifier main

READ FIRST: tools/swarmery/internal/triage/types.go, policy.go, service.go and service_test.go (the fake source
is your template); tools/swarmery/internal/decide/queue.go, decide.go (RecordGroundTruth, ValidateTruth),
d2.go lines 200-340 (d2Digest, openingLine, d2Questions), d2_rules.go (loadD2Facts), d2_evidence.go;
tools/swarmery/internal/api/triage.go. Design: this phase doc, Implementation Details.

TASKS
1. decide.SessionEvidence + decide.ClearAgentTruth with tests (evidence equals what d2Questions builds for the
   same session; ClearAgentTruth clears an agent label, returns sql.ErrNoRows on an operator label and leaves it).
2. ClassifierSource with tests on a seeded DB and a stub judge: three questions of one session → one item with
   three parts; a System session is not collected; a decision without a session is not collected; Apply writes
   ground_truth with source 'agent' and the question leaves LabelQueue; a value outside the options is rejected
   by the engine and the question stays; Apply on a decision the operator already labelled fails and the
   operator label is intact; Undo returns the question to the queue; evidence contains the opening user turn
   and is bounded.
3. Audit sample end to end: a run over 8 sessions with SampleMax 5 leaves 5 sessions unlabelled with 'sample'
   verdicts and labels 3; an operator answer on a sampled decision turns its verdict 'audited' on the next
   SweepOpen; GET /api/triage/audit reports answered and agree.
4. Register the source in main.go.

DO NOT: call claude in a test; label a decision that already has ground truth; change LabelQueue's filters;
touch web/.

VERIFY:
  go -C /Volumes/Work/swarmery-triage-p3/tools/swarmery build ./...
  go -C /Volumes/Work/swarmery-triage-p3/tools/swarmery test ./internal/triage ./internal/decide ./internal/api
  make -C /Volumes/Work/swarmery-triage-p3/tools/swarmery test

TICK CONTRACT: flip `Status:` to `In progress`; add a `kind: posterior` block in `## Forecast` before the first edit;
tick each satisfied box in THIS doc right after its verification passes (one edit per task); when the last box is
ticked fill `## Completion Report` (≤50 lines) with the mandatory **Blocked calls**, **Delegation cost**,
**What would have made this cheaper** fields (wording: /Users/dev/.claude/plugins/cache/swarmery/core/3.10.0/skills/workspace-plans/resources/plan-format.md),
each written out even when empty.

REPORT BACK: branch, SHAs, one example judge prompt (from a test) and its size in bytes, test counts.
No push/PR unless told.
```

## Dependencies

Phase 1 (label source, queue options) and phase 2 (engine) merged.

## Acceptance Criteria

- [x] `decide.SessionEvidence` returns the classifier's own evidence for a session and `decide.ClearAgentTruth` clears only agent labels (`go test ./internal/decide -run 'SessionEvidence|ClearAgentTruth'`).
- [x] A run writes each answered question's label with source `agent` and the question leaves the queue; an answer outside the option set is rejected and the question stays (`go test ./internal/triage -run Classifier`).
- [x] With 8 eligible sessions and a sample of 5, exactly 5 sessions keep `ground_truth IS NULL` with `sample` verdicts (`go test ./internal/triage -run Sample`).
- [x] Undo on an applied classifier verdict clears the label and the question is back in `LabelQueue` (`go test ./internal/triage -run ClassifierUndo`).
- [x] `GET /api/triage/audit` reports answered and agreeing sample answers from operator-source labels only (`go test ./internal/api -run TriageAudit`).
- [x] `grep -n "ClassifierSource" tools/swarmery/cmd/swarmery/main.go` shows the registration.
- [x] `make -C tools/swarmery test` exits 0 in the phase worktree.

## Notes

One judge call covers all of a session's open questions. Expected prompt size is 6–10 KB; the report-back number is what phase 9 uses to estimate the first run's cost.

## Forecast

```yaml
kind: prior
written_at: 2026-10-06T07:10:00Z
areas: [internal/triage, internal/decide, internal/api, cmd/swarmery]
files: [internal/triage/source_classifier.go, internal/decide/evidence_export.go, internal/api/triage.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["d2 evidence helpers need a session struct the export has to rebuild", "turns.text empty for tool-only turns", "Agrees semantics for legacy failure_cause labels"]
confidence: 0.7
```

## Completion Report

**What shipped.** `triage.ClassifierSource`, the first real triage source: a run labels the classifier queue as the agent. One judge call per session covers all its open questions; each answer is validated against the question's options and written through `decide.RecordGroundTruth` with source `agent` (which cannot overwrite an existing label). `Collect` is one cheap listing; `Prepare` builds evidence only for sessions the run will judge. Up to 5 sessions per run stay unlabelled as the audit sample; `GET /api/triage/audit` reports how often the agent's answers match the operator's later labels. The source is registered in the daemon; nothing starts a run by itself.

**Commit.** `1f513382` on `feat/inbox-triage-p3-classifier` (worktree `/Volumes/Work/swarmery-triage-p3`), 11 files, +1,154 / −3. **Stacked on the phase-2 branch head `e40ecefd`** (PR #477 was still open): rebase onto `main` after #477 merges, before this phase's PR. **Update 2026-10-06:** after #477 merged, rebased onto `main` `667e07d1` as `fba43dca` (one conflict, the generated count in `site/index.html`, regenerated: REST routes 216 → 217); all PR-template gates re-run green on the rebased tree (`make build`, full `make test` exit 0 with 96 packages); pushed; PR #481 (https://github.com/atretyak1985/swarmery/pull/481) open against `main`.

**Verification.**
- `make -C tools/swarmery test` on the committed tree: exit 0, 95 packages `ok`, no `FAIL` line (second run; see Blocked calls). `internal/triage` coverage 89.1%.
- The tests each criterion names pass when run by name: `TestSessionEvidence*`, `TestClearAgentTruth`, `TestClassifier*` (collect, prepare bounds, run + off-list rejection, apply loses to operator, undo idempotent, sample holds five), `TestClassifierAudit*`, `TestTriageAudit*`.
- `apply-counts --check` clean (REST routes 216 → 217).
- Independent review, one round: SPEC PASS, QUALITY PASS, no Critical or Important. Confirmed: the only write is `RecordGroundTruth(…, TruthAgent, …)` behind `ValidateTruth`; session text reaches only the fenced evidence, never the instruction.

**Where reality diverged.**
- Split into two executor dispatches (3a: `decide` exports + source; 3b: audit, registration, counts) — the lesson from phase 2.
- `Collect` also drops sessions that have no `sessions` row yet (their `Prepare` could only fail); the plan only excluded decisions without a session.
- The audit lives in `triage.ClassifierAudit` (package function) with the API handler as a thin wrapper, and counts the newest sample verdict per decision.
- `triage` imports `internal/decide` as `dec` (`policy.go` has a function named `decide`); the clock seam is the exported field `Now`.
- No `kind: posterior` forecast: executors were told not to edit plan documents; the controller applied the ticks after re-running the named tests.

**Deferred / known.** The judge sees the option labels but not their definitions (`internal/decide/d2.go:285-298`) — recorded in phase 9 as a thing the pilot's spot-check must watch. `SessionEvidence` uses `context.Background()`, so cancelling a run does not interrupt a digest build (local reads). The last assistant message appears twice in the evidence (digest tail + last turns).

**Blocked calls** — the reviewer stopped at its 30-turn limit with no report and was resumed to deliver it. The first full `make test` exited 2 on `internal/toolproc` `TestProcessExitBecomesFailed` (3 s timeout under load, green 3/3 alone); the re-run on a quiet machine was clean.

**Delegation cost** — executor 3a 317 s (~126k tokens), executor 3b 256 s (~113k); reviewer 210 s incl. the resume (~88k). Dollar cost not reported by the platform.

**What would have made this cheaper** — Nothing much: two sized dispatches and one clean review; a reviewer brief with fewer lettered checks would have fit its turn limit.
