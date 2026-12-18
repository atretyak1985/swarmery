# Phase 1 — Label source + System sessions out of the queue
Status: Done
**Covers:** SC-1, SC-2, SC-3
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/inbox-triage-p1-label-source` off `main` · **Depends on:** — · **Estimate:** 0.5 day

## Goal

Every ground-truth label records who wrote it, no reader that feeds a threshold counts an agent's label, and System-project sessions stop appearing in the labelling queue.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/store/migrations/0098_decision_truth_source.sql` and a migration test beside the existing `migrate_00NN_test.go` files (match the migration by name, as `0093_projects_slug_unique.sql`'s header requires)
- Modify `tools/swarmery/internal/decide/decide.go` (`RecordGroundTruth`, `:388`), `d1.go:177`, `queue.go` (`LabelQueue`, `:59`), `eval.go` (`evalTruthSet` `:252`, `EvalQuestion`, `RenderEval` `:501`), `d2.go` (`newCausesInUseSince` `:91`, `Summary` `:490`)
- Modify `tools/swarmery/internal/api/decisions.go` (`postDecisionTruth` `:77`, `decisionsQueue` `:110`)
- Modify tests that call the changed signatures: `internal/decide/decide_test.go:421,424`, `d2_taxonomy_test.go:228`, `d2_rules_test.go:750,783`

## Implementation Details

Migration (one file = one transaction, `internal/store/migrate.go:91`):
```sql
ALTER TABLE decisions ADD COLUMN ground_truth_source TEXT NOT NULL DEFAULT '';
UPDATE decisions
   SET ground_truth_source = CASE WHEN question_id = 'd1.run_end' THEN 'observed' ELSE 'operator' END
 WHERE ground_truth IS NOT NULL;
```
`decide.go`:
```go
const (
	TruthOperator = "operator" // a person answered in the dashboard
	TruthAgent    = "agent"    // a triage run answered
	TruthObserved = "observed" // the daemon recorded what a run did (D1)
)
var ErrAlreadyLabelled = errors.New("decide: decision already has ground truth")

// RecordGroundTruth stores what actually happened for one decision and who said so.
// An agent never overwrites a label; operator and observed labels always win.
func RecordGroundTruth(db *sql.DB, id int64, truth, source string, now time.Time) error
```
- `source` outside the three constants → error. For `TruthAgent` the UPDATE adds `AND ground_truth IS NULL`; zero rows on an existing id → `ErrAlreadyLabelled` (tell the two apart with a `SELECT 1` on the id).
- Callers: `d1.go:177` passes `TruthObserved`; `postDecisionTruth` passes `TruthOperator`.

`queue.go` — replace the positional signature (four callers) with options:
```go
type QueueOptions struct {
	Limit        int    // <0 all; 0 or >500 → 100 (unchanged rule)
	Since        string
	ProjectID    int64
	IncludeRules bool
	// SystemPath is projects.path of the System project. Its sessions are left
	// out unless IncludeSystem: they are the daemon's own utility runs.
	SystemPath    string
	IncludeSystem bool
}
func LabelQueue(db *sql.DB, o QueueOptions) ([]QueueItem, error)
```
Add `LEFT JOIN projects p ON p.id = s.project_id` and `AND (? = 1 OR ? = '' OR p.path IS NULL OR p.path <> ?)`. A decision with no session row keeps appearing (unchanged invariant, `queue.go:50-52`).

System path: the existing `ingest.SystemDir()` (`internal/ingest/ingest.go:1433`); `internal/api` already imports `internal/ingest`. *(Amended 2026-10-06 after review: the plan first asked for a new `SystemProjectPath()` export, which duplicated `SystemDir()`.)*

`decisionsQueue`: pass `SystemPath: ingest.SystemDir()`; `?system=1` sets `IncludeSystem` (parsed like `rules=`).

Subject order in `evalTruthSet` *(amended 2026-10-06 after review)*: the sort key that `EvalOptions.Limit` cuts on comes from non-agent labels only; subjects with only agent labels sort after every operator-labelled subject, so an agent label can never push an operator label out of the replayed window.

Readers — an agent row never feeds a threshold:
- `evalTruthSet`: select `ground_truth_source`; build the truth set from rows where source `<> 'agent'` (headline `Labelled/Agree/Agreement`, `MissedFloors` unchanged in meaning). Agent rows go into a second set replayed the same way and reported as `Sources []EvalSource` on `EvalQuestion`:
  ```go
  type EvalSource struct {
  	Source    string   `json:"source"` // "operator" (incl. observed) | "agent"
  	Labelled  int      `json:"labelled"`
  	Replayed  int      `json:"replayed"`
  	Agree     int      `json:"agree"`
  	Agreement *float64 `json:"agreement"`
  }
  ```
  `RenderEval` prints one extra line per source under each question.
- `Summary`: `WithTruth`/`Agreed` count rows with source `<> 'agent'`; add `AgentTruth`, `AgentAgreed int` to `QuestionStats` (JSON `agentTruth`, `agentAgreed`).
- `newCausesInUseSince`: add `AND ground_truth_source <> 'agent'`.

These five statements are every non-test reader or writer of `ground_truth` in the module.

## Copy-paste Agent Prompt

```
You are implementing phase 1 of the inbox-triage-agent plan in /Volumes/Work/swarmery (tools/swarmery).
Fresh worktree: git worktree add /Volumes/Work/swarmery-triage-p1 -b feat/inbox-triage-p1-label-source main

READ FIRST: tools/swarmery/internal/decide/decide.go (RecordGroundTruth), queue.go (whole file), eval.go
(evalTruthSet, EvalQuestion, RenderEval), d2.go (newCausesInUseSince, Summary), d1.go around line 177,
tools/swarmery/internal/api/decisions.go, tools/swarmery/internal/ingest/ingest.go around line 1392,
tools/swarmery/internal/store/migrate.go, the newest tools/swarmery/internal/store/migrate_00NN_test.go.
Design: this phase doc, Implementation Details.

TASKS
1. Migration 0098 + its test: a pre-migration DB with one d1.run_end label, one d2.outcome label and one
   unlabelled row → sources 'observed', 'operator', ''; ground_truth and ground_truth_at byte-identical.
   Before committing, re-check the number is free (ls the migrations dir on main; git ls-tree each open
   origin branch) and take the next free one if not.
2. RecordGroundTruth with a source + ErrAlreadyLabelled; update d1.go, postDecisionTruth and the tests.
   Tests: source stored; unknown source rejected; agent cannot overwrite an operator label nor an agent label;
   operator overwrites an agent label and the source becomes 'operator'.
3. LabelQueue(QueueOptions) + ingest.SystemProjectPath + ?system=1. Tests: a System session is hidden;
   visible with IncludeSystem; a non-System session and a decision with no session row are unaffected;
   existing callers migrated.
4. Eval, Summary and newCausesInUseSince skip agent rows; Eval reports Sources. Tests: with operator and
   agent labels on different sessions the headline agreement equals the operator-only number and Sources
   carries both; Summary's Agreed ignores agent rows.

DO NOT: change any existing ground_truth value; stop the D2 labeler from classifying System sessions;
touch web/; add the triage package (phase 2).

VERIFY:
  go -C /Volumes/Work/swarmery-triage-p1/tools/swarmery build ./...
  go -C /Volumes/Work/swarmery-triage-p1/tools/swarmery test ./internal/decide ./internal/store ./internal/api ./internal/ingest
  make -C /Volumes/Work/swarmery-triage-p1/tools/swarmery test

TICK CONTRACT: flip `Status:` to `In progress`; add a `kind: posterior` block in `## Forecast` before the first edit;
tick each satisfied box in THIS doc right after its verification passes (one edit per task); when the last box is
ticked fill `## Completion Report` (≤50 lines) with the mandatory **Blocked calls**, **Delegation cost**,
**What would have made this cheaper** fields (wording: /Users/dev/.claude/plugins/cache/swarmery/core/3.10.0/skills/workspace-plans/resources/plan-format.md),
each written out even when empty.

REPORT BACK: branch, SHAs, the migration number used, test counts per package. No push/PR unless told.
```

## Dependencies

None. Can merge and deploy alone.

## Acceptance Criteria

- [x] Migration test passes: existing labels read `observed` for `d1.run_end` and `operator` otherwise, and no `ground_truth` / `ground_truth_at` value differs after the migration (`go test ./internal/store -run TruthSource`).
- [x] `RecordGroundTruth` takes a source; an agent label on an already-labelled decision returns `ErrAlreadyLabelled`; an operator label replaces an agent label (`go test ./internal/decide -run GroundTruth`).
- [x] A System-project session is absent from `LabelQueue` and from `GET /api/decisions/queue`, present with `IncludeSystem` / `?system=1` (`go test ./internal/decide ./internal/api -run 'LabelQueue|DecisionsQueue'`).
- [x] `Eval` headline agreement and `Summary.Agreed` ignore agent-labelled rows, and `EvalQuestion.Sources` reports operator and agent separately (`go test ./internal/decide -run 'Eval|Summary'`).
- [x] `grep -rn "ground_truth" tools/swarmery/internal --include=*.go --exclude=*_test.go` shows no reader or writer other than the five statements named above and the migration helper.
- [x] `make -C tools/swarmery test` exits 0 in the phase worktree.

## Notes

After deploy, the fleet-wide Inbox classifier count drops from about 1,071 sessions to about 215 with no token spend. The D2 labeler still writes `decisions` rows for System sessions; only the queue hides them.

## Forecast

```yaml
kind: prior
written_at: 2026-10-06T07:10:00Z
areas: [internal/decide, internal/store, internal/api, internal/ingest]
files: [internal/store/migrations/0098_decision_truth_source.sql, internal/decide/decide.go, internal/decide/queue.go, internal/decide/eval.go, internal/decide/d2.go, internal/api/decisions.go]
size_band: M
duration_band: 30-90m
outcome: done
risks: ["migration number taken by an open branch", "eval replay code paths assume one truth set", "LabelQueue test callers need the System path seam"]
confidence: 0.75
```

```yaml
kind: posterior
written_at: 2026-10-06T08:00:00Z
areas: [internal/decide, internal/store, internal/api, internal/ingest]
files: [internal/store/migrations/0098_decision_truth_source.sql, internal/store/migrate_0098_test.go, internal/decide/decide.go, internal/decide/d1.go, internal/decide/queue.go, internal/decide/eval.go, internal/decide/d2.go, internal/ingest/ingest.go, internal/api/decisions.go, internal/decide/decide_test.go, internal/decide/d2_taxonomy_test.go, internal/decide/d2_rules_test.go]
size_band: M
duration_band: 30-90m
outcome: done
risks: ["eval replay refactor to two truth sets larger than expected", "token budget ~100k tight for 4 tasks + tests"]
confidence: 0.7
```

## Completion Report

**What shipped.** Every ground-truth label now records its source (`operator` | `agent` | `observed`). An agent label never overwrites an existing label (one guarded `UPDATE … AND ground_truth IS NULL`); operator and observed labels always win. Readers that feed a threshold skip agent rows: `Eval`'s headline and `MissedFloors`, `Summary`, `newCausesInUseSince`; `Eval` reports agreement per source. `decide.LabelQueue` takes `QueueOptions` and drops System-project sessions unless asked; `GET /api/decisions/queue?system=1` includes them.

**Commit.** `b32ed3ce` on `feat/inbox-triage-p1-label-source` (worktree `/Volumes/Work/swarmery-triage-p1`, base `aeb4ae64`), 13 files, +639 / −71. Pushed; PR #472 (https://github.com/atretyak1985/swarmery/pull/472) merged into `main` as `57b17701` on 2026-10-06. Migration `0098_decision_truth_source.sql`.

**Verification.**
- `make -C tools/swarmery test` on the committed tree: exit 0, 94 packages `ok`, no `FAIL` line.
- `go vet ./...` clean.
- Mutation check: with the old subject ordering restored, `TestEvalLimitRanksOperatorLabelsFirst` fails (headline 0/0, floor "not met"); with the fix it passes. File restored byte-identical before the commit.
- Independent review, two rounds: round 1 SPEC FAIL / QUALITY PASS, round 2 SPEC PASS / QUALITY PASS with no new findings.

**Where reality diverged.**
- Review round 1 found that agent labels still steered which subjects `Eval` replays under `--limit` (the sort key took the newest label of either source), so SC-3 did not hold. Fixed: the key comes from non-agent labels only and agent-only subjects sort last. The plan's design had not specified the ordering; amended above.
- The plan asked for a new `ingest.SystemProjectPath()`; `ingest.SystemDir()` already existed. The duplicate was removed, `internal/ingest` is unchanged from base, and phases 1 and 3 were amended.
- `Eval` replays each session once and compares the one answer against the operator and the agent label, instead of replaying a second set.
- Tests went into three new files rather than existing ones.

**Deferred.** The web app does not show the new `agentTruth` / `agentAgreed` / `sources` fields; no phase of this plan needs them before phase 5.

**Found.** The full Go suite is load-flaky on this machine: four full runs today gave `internal/dispatch` `TestRunPlaybook_ResolvesTheProjectsAccountAndEstate` failing twice (phase 1 v1 tree, phase 2 tree), `internal/api` `TestSerenaProxyNonLoopbackBlocked` failing once on clean `main`, and one clean run (this phase's final tree). Both tests pass alone. Neither package is touched here.

**Blocked calls** — none for the executor. The controller's first full `make test` exited 2 on the flaky dispatch test; it was re-run on the final tree when the machine was quieter.

**Delegation cost** — executor (implementation + fix round): 2 runs, 586 s + 167 s, about 154k tokens; reviewer round 1: 144 s, about 81k tokens; reviewer round 2: 57 s, about 59k tokens. Dollar cost not reported by the platform.

**What would have made this cheaper** — Checking `internal/ingest` for an existing System-path export and stating the `Limit` ordering rule in the plan would have removed the whole fix round.
