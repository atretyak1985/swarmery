# Phase 3 — Correction ledger + R14
Status: Done
**Covers:** SC-5, SC-6
Repo: `/Volumes/Work/swarmery` · Branch: `feat/correction-ledger` · Depends on: — · Estimate: M (90m-4h)

## Goal

Every operator correction the dashboard already accepts becomes one row in `operator_corrections`, and a
correction that repeats becomes an advisor recommendation (R14) that the existing skill-proposal path can act on.

## Files to Create
- `tools/swarmery/internal/store/migrations/0102_operator_corrections.sql` (check `ls internal/store/migrations | tail -1` first; renumber if 0102 is taken).
- `tools/swarmery/internal/corrections/corrections.go` + `corrections_test.go` — `Correction`, `Record`, `Group`, `List`.
- `tools/swarmery/internal/advisor/rules_corrections.go` + `rules_corrections_test.go` — R14.
- `tools/swarmery/internal/api/corrections.go` + `corrections_test.go` — `GET /api/corrections`.

## Files to Modify
- `tools/swarmery/internal/api/lessons.go` — `editLesson` (line 119: capture `before` via `lessons.Get` first), `dismissLesson` (149), `retireLesson`.
- `tools/swarmery/internal/api/triage.go:185` — `undoTriageVerdict` (before = verdict value, after = prior, reason = "undo").
- `tools/swarmery/internal/api/revisions.go:248` — `rejectRevision` (reason = body.Note).
- `tools/swarmery/internal/api/decisions.go:78` — `postDecisionTruth`: record only when the decision's stored answer differs from `body.Value` (read it with the same query `decide.ValidateTruth` uses).
- `tools/swarmery/internal/advisor/advisor.go` — register R14 after R13 (or R12 if phase 1 is not merged yet); NOT self-checking (window-bound, same reasoning as R11).
- `tools/swarmery/internal/api/routes.go` — `GET /api/corrections`.
- `tools/swarmery/docs/retro.md` — R14 row + section.

## Implementation Details

```sql
-- 0102: operator corrections (memory-engineering gaps, phase 3). One row per time a person overrode
-- what an agent produced. No FKs to hot tables (0073). norm_key folds the reason/after text with
-- wsingest.NormalizeLessonTitle so R14 can count "the same correction" across sources.
CREATE TABLE operator_corrections (
  id         INTEGER PRIMARY KEY,
  source     TEXT NOT NULL CHECK (source IN ('lesson_edit','lesson_dismiss','lesson_retire','triage_undo','revision_reject','truth_disagree')),
  ref        TEXT NOT NULL,            -- 'lesson:12' | 'verdict:88' | 'revision:5' | 'decision:1947'
  project_id INTEGER,                  -- NULL when unknown
  before     TEXT NOT NULL DEFAULT '',
  after      TEXT NOT NULL DEFAULT '',
  reason     TEXT NOT NULL DEFAULT '',
  norm_key   TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE INDEX idx_operator_corrections_key ON operator_corrections(norm_key, created_at);
```

```go
type Correction struct{ Source, Ref string; ProjectID *int64; Before, After, Reason string }
func Record(db *sql.DB, c Correction, now time.Time) error // norm_key = NormalizeLessonTitle(reason) or (after) when reason == ""; never returns an error to the HTTP caller — log and continue (a failed ledger write must not fail the operator's action)
type Group struct{ NormKey string; Count int; Refs []string; Sources []string; Latest string; Sample string }
func Groups(db *sql.DB, since time.Time) ([]Group, error)
func List(db *sql.DB, since time.Time, limit int) ([]Row, error)
```

R14 (`rules_corrections.go`): `Groups(db, win.start)`; a finding when `Count >= 2 && len(distinct Refs) >= 2`;
`rule: "R14"`, `targetKind: "skill"`, `target: normKey`, `title: "Repeated operator correction: " + capRunes(sample, 80)`,
`detail: "\"<sample>\" was corrected <n> times across <refs>…"`, `evidence: {window, counts{corrections, refs}, refs, sources, norm_key}`.
Routing follows R11: `target_kind = skill` is what the improve loop's skill proposals (0074) key on.

API: `GET /api/corrections?window=14d&limit=200` → `{groups: Group[], rows: Row[]}`; read-only.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery — work ONLY in a fresh worktree:
  git worktree add /Volumes/Work/swarmery-wt/correction-ledger -b feat/correction-ledger main
Phase doc (tick it as you go): /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/07/memory-engineering-gaps/plan/phase-3-correction-ledger.md
Read first for conventions: tools/swarmery/internal/store/migrations/0100_triage.sql and 0101_friction_mutes.sql (comment style, no FKs),
tools/swarmery/internal/advisor/rules_lesson.go (R11 — the window-bound rule R14 copies), tools/swarmery/internal/api/lessons.go,
triage.go (undoTriageVerdict), revisions.go (rejectRevision), decisions.go (postDecisionTruth), tools/swarmery/internal/wsingest/normtitle.go.
Tasks:
1. Write the posterior forecast block into the phase doc before your first edit; confirm the free migration slot.
2. Migration + internal/corrections (Record/Groups/List) with tests on an in-memory store (use the store test helper the api tests use).
3. Hook the six operator endpoints. In editLesson, fetch the lesson BEFORE lessons.Edit to capture `before`; the ledger row
   is written only when title or guidance actually changed. In postDecisionTruth, write only when the stored answer != value.
   Never hook lessons.Retire itself (the verifier's auto-retire calls it).
4. R14 + test (two corrections same norm_key from two refs → finding; two from the same ref → none; one → none). Register in advisor.go.
5. GET /api/corrections + httptest test. Document R14 in docs/retro.md.
Verify (file-backed):
  go test -C /Volumes/Work/swarmery-wt/correction-ledger/tools/swarmery ./internal/corrections/ ./internal/advisor/ ./internal/api/ ./internal/store/ -run 'Correction|R14|Migrat'
  go vet -C /Volumes/Work/swarmery-wt/correction-ledger/tools/swarmery ./...
  go build -C /Volumes/Work/swarmery-wt/correction-ledger/tools/swarmery ./cmd/swarmery/
TICK CONTRACT: flip Status: to In progress at start; tick each checkbox the moment its verification passes
(one edit per task); when the last is ticked fill ## Completion Report (≤50 lines, with Blocked calls,
Delegation cost, What would have made this cheaper).
Report back: commit on the branch (no push, no PR); list files changed and test output tails.
```

## Dependencies
None (R14's registration order adapts to whether R13 exists on the branch).

## Acceptance Criteria
- [x] Migration applies on a fresh store and `operator_corrections` has the CHECK + index — `go test -C /Volumes/Work/swarmery-wt/correction-ledger/tools/swarmery ./internal/store/ -run Migrat`.
- [x] `corrections.Record/Groups/List` tests pass, including norm_key folding and the "reason empty → after text" rule — `go test -C /Volumes/Work/swarmery-wt/correction-ledger/tools/swarmery ./internal/corrections/`.
- [x] Each of the six endpoints writes exactly one row in its httptest (lesson edit with no textual change writes none; truth equal to the answer writes none) — `go test -C /Volumes/Work/swarmery-wt/correction-ledger/tools/swarmery ./internal/api/ -run Correction`.
- [x] Auto-retire path writes no row — assertion added to an existing `internal/lessons` retire test or a new one — `go test -C /Volumes/Work/swarmery-wt/correction-ledger/tools/swarmery ./internal/lessons/ -run 'Retire'`.
- [x] R14 fires/does not fire per the three cases; `GET /api/corrections` returns groups+rows — `go test -C /Volumes/Work/swarmery-wt/correction-ledger/tools/swarmery ./internal/advisor/ ./internal/api/ -run 'R14|Corrections'`.
- [x] `docs/retro.md` names R14; `go vet ./...` and `go build ./cmd/swarmery/` clean.

## Notes
No UI in this phase: R14 reaches the Inbox through the advisor tab already; `/api/corrections` is for a later page.

## Forecast

```yaml
kind: prior
written_at: 2026-10-07T10:30:00Z
areas: [tools/swarmery/internal/corrections, tools/swarmery/internal/advisor, tools/swarmery/internal/api, tools/swarmery/internal/store]
files: [tools/swarmery/internal/store/migrations/0102_operator_corrections.sql, tools/swarmery/internal/corrections/*.go, tools/swarmery/internal/advisor/rules_corrections.go, tools/swarmery/internal/api/corrections.go, tools/swarmery/internal/api/lessons.go, tools/swarmery/internal/api/triage.go, tools/swarmery/internal/api/revisions.go, tools/swarmery/internal/api/decisions.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["migration slot collision with a parallel PR", "triage undo handler needs the verdict's prior value which lives in triageSvc"]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-10-07T12:00:00Z
areas: [tools/swarmery/internal/corrections, tools/swarmery/internal/advisor, tools/swarmery/internal/api, tools/swarmery/internal/store, tools/swarmery/internal/lessons, tools/swarmery/docs]
files: [tools/swarmery/internal/store/migrations/0102_operator_corrections.sql, tools/swarmery/internal/corrections/corrections.go, tools/swarmery/internal/corrections/corrections_test.go, tools/swarmery/internal/advisor/rules_corrections.go, tools/swarmery/internal/advisor/rules_corrections_test.go, tools/swarmery/internal/advisor/advisor.go, tools/swarmery/internal/api/corrections.go, tools/swarmery/internal/api/corrections_test.go, tools/swarmery/internal/api/lessons.go, tools/swarmery/internal/api/triage.go, tools/swarmery/internal/api/revisions.go, tools/swarmery/internal/api/decisions.go, tools/swarmery/internal/api/routes.go, tools/swarmery/internal/lessons/retire_test.go, tools/swarmery/docs/retro.md]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["slot 0102 is free on main at start (0101 is the highest) but a parallel PR could still take it before merge", "undoTriageVerdict httptest needs a real triage.Service with a Source for the verdict kind — may need a stub source", "rejectRevision httptest requires planningSvc attached — may need the existing revisions test harness"]
confidence: 0.75
```

## Completion Report

**What shipped** (branch `feat/correction-ledger`, one commit, executor worktree `.claude/worktrees/agent-ae41f4cfbe7490754`):
- Migration `0102_operator_corrections.sql` — table per spec (source CHECK, no FKs, `idx_operator_corrections_key (norm_key, created_at)`) + `store/migrate_operator_corrections_test.go` (fresh + populated: CHECK, NOT NULL, index, zero FKs).
- `internal/corrections` — `Correction`, `Row`, `Group`, `NormKey`, `Record` (validates source/ref; logs AND returns the error, handlers discard it), `Groups(since)` (count desc, refs/sources distinct newest-first, sample = newest reason|after, `''` keys skipped), `List(since, limit)` (default 200, cap 1000); 3 tests.
- Six endpoints hooked at the handler: `editLesson` (Get before Edit; row only when title or guidance changed), `dismissLesson`, `retireLesson`, `undoTriageVerdict` (before = value, after = prior JSON, project from the verdict), `rejectRevision` (reason = note, before = rev.Reason), `postDecisionTruth` (row only when stored answer != value). `api/corrections_test.go` covers all six incl. both no-row cases and the 409 repeats.
- Advisor R14 `rules_corrections.go` (+4 tests): ≥2 corrections across ≥2 distinct refs; `skill`/norm_key; registered after R12; NOT self-checking; `metricValue` case `correction_count` (ok=false at zero rows).
- `GET /api/corrections?window=14d&limit=200` → `{groups, rows}` (`routes.go`, `api/corrections.go`, httptest incl. window/limit/bogus-window).
- `lessons/retire_ledger_test.go` proves auto-retire + a direct `Retire` write no ledger row.
- `docs/retro.md`: R14 table row, §4 section "R14 — the correction the operator keeps making", storage bullet for 0102.

**Verification**: `go test ./internal/corrections/ ./internal/store/ -run 'Correction|Migrat'` ok · `./internal/advisor/ ./internal/api/ -run 'R14|Correction'` ok · `./internal/lessons/ -run Retire` ok · full `./internal/corrections/ ./internal/advisor/ ./internal/api/` ok (api 117 s) · `go vet ./...` clean · `go build ./cmd/swarmery/` clean.

**Deviations**:
- `triage_undo` reason is `"undo <kind>/<value>"` (e.g. `undo friction/noise`), not the literal `"undo"` this doc wrote: a literal would fold EVERY undo under one norm_key and R14 would fire a meaningless "Repeated operator correction: undo" after any two undos. One-line revert in `api/triage.go` if the literal is wanted.
- `truth_disagree` reason is `"<question>: <answer> -> <truth>"` (left unspecified here) so the identity is the classifier mistake, not just the label.
- `project_id` is set only for `triage_undo` (the verdict carries it); the lessons/revisions/decisions handlers do not know it → NULL, as allowed.
- Slot 0102 was free (0101 highest); no renumber. Corrections tests were named `TestCorrection*` so the documented `-run 'Correction|Migrat'` filter matches them.

**Blocked calls**: none. **Delegation cost**: none — single executor, no subagents; the worktree guard refused `-C <worktree>` and compound heredoc commands twice (~2 turns lost, split into single commands + the Write tool).
**What would have made this cheaper**: naming the api fixtures to reuse (`serverWithTriage`, `serverWithPlanning`, `testServerWithDB`) and stating that test names must contain "Correction" for the documented run filter.
