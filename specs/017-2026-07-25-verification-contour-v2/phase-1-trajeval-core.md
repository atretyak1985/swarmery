# Phase 1 — `internal/trajeval` core + migration 0032

**Repo:** `swarmery` · **Area:** `tools/swarmery` (Go) · **Branch:** `feat/trajeval-core` · **Depends on:** none (parallel with P3) · **Estimate:** ~0.5 day

## Objective

Create the `internal/trajeval` package that reads a session's `events`, runs two deterministic anti-pattern detectors + a first-pass computation, and persists results to new `trajectory_*` tables. Pure, table-tested, self-contained. No surfacing yet (Phase 2).

## Design

- **Data read:** `events(session_id, turn_id, type, tool_name, payload)` from `0001_init.sql`, LEFT-JOINed to `turns` for the agent grain. **The agent lives on `turns.agent_name`** (migration `0010_turn_agent.sql`; `NULL` = the `main` orchestrator) — `sessions` has NO agent column. Event `type` values used: `tool_call`, `file_change`, `test_run`, `commit`, `error`, `session_end`.
- **Score granularity:** one `TrajectoryScore` per **(session, agent_name)** — events are grouped by their turn's `agent_name` (`COALESCE(...,'main')`), so per-agent granularity falls out naturally.
- **Detectors (pure functions over an ordered `[]event`):**
  - `detectSearchLoop`: ≥ `searchLoopThreshold` (4) consecutive `tool_call` events with the same `tool_name` and no intervening `file_change` / `commit` / `test_run` → one finding.
  - `detectVerifySkip`: session has ≥1 `file_change` but zero `test_run` events → one finding.
- **first-pass (MVP proxy):** `firstPass = (count of type='error' events == 0)`. Honest v1 proxy; re-dispatch (advisor R4) integration is a documented follow-up.
- **Idempotency:** `UPSERT` on `UNIQUE(session_id, agent)`; recompute overwrites.

## Copy-paste agent prompt

> **Repo:** `/Volumes/Work/swarmery/tools/swarmery` — create branch `feat/trajeval-core` off `dev`.
> **Read first:** `internal/evals/evals.go` (DB-access + tolerance pattern to mirror), `internal/store/migrations/0001_init.sql` (`events`, `sessions`, `turns` schema), `internal/store/migrations/0031_task_playbook.sql` (migration file style), `internal/advisor/rules.go` (finding conventions — for Phase 2 context).
> **Do the tasks below in order, TDD-first.** After each task run the exact verification command and confirm the expected output before moving on. Report back: files created, `go test ./internal/trajeval/...` output, and gated-coverage % for the package.

---

### Task 1: Migration `0032_trajectory_scores.sql`

**Files:**
- Create: `internal/store/migrations/0032_trajectory_scores.sql`

- [ ] **Step 1: Write the migration**

```sql
-- Verification Contour v2, Pipeline A: post-hoc trajectory scores of real runs.
-- One row per (session, primary agent); recomputed idempotently on the daemon tick.
CREATE TABLE trajectory_scores (
    id          INTEGER PRIMARY KEY,
    session_id  INTEGER NOT NULL REFERENCES sessions(id),
    agent       TEXT NOT NULL,
    first_pass  INTEGER NOT NULL,            -- 0/1
    computed_at TEXT NOT NULL,
    UNIQUE(session_id, agent)
);

CREATE TABLE trajectory_findings (
    id                INTEGER PRIMARY KEY,
    score_id          INTEGER NOT NULL REFERENCES trajectory_scores(id) ON DELETE CASCADE,
    kind              TEXT NOT NULL,          -- search-loop | verify-skip
    severity          TEXT NOT NULL,          -- warn
    evidence_turn_ids TEXT NOT NULL           -- JSON array of turn ids
);

CREATE INDEX idx_trajectory_scores_agent ON trajectory_scores(agent);
```

- [ ] **Step 2: Verify it applies** — the store applies embedded migrations in filename order on open.

Run: `cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/store/... -run TestMigrat -v`
Expected: PASS (migrations load, including 0032). If the store has no such test, run `go build ./...` — Expected: no error.

- [ ] **Step 3: Commit**

```bash
git add internal/store/migrations/0032_trajectory_scores.sql
git commit -m "feat(swarmery): add trajectory_scores + trajectory_findings tables (migration 0032)"
```

---

### Task 2: Detector — `detectSearchLoop` (TDD)

**Files:**
- Create: `internal/trajeval/trajeval.go`
- Test: `internal/trajeval/trajeval_test.go`

- [ ] **Step 1: Write the failing test**

```go
package trajeval

import "testing"

func TestDetectSearchLoop(t *testing.T) {
	// 4 consecutive identical tool calls with no progress event => one finding.
	evs := []event{
		{turnID: 1, typ: "tool_call", tool: "Grep"},
		{turnID: 2, typ: "tool_call", tool: "Grep"},
		{turnID: 3, typ: "tool_call", tool: "Grep"},
		{turnID: 4, typ: "tool_call", tool: "Grep"},
	}
	got := detectSearchLoop(evs)
	if got == nil {
		t.Fatal("expected a search-loop finding, got nil")
	}
	if got.kind != "search-loop" {
		t.Errorf("kind = %q, want search-loop", got.kind)
	}

	// A progress event breaks the run => no finding.
	broken := []event{
		{turnID: 1, typ: "tool_call", tool: "Grep"},
		{turnID: 2, typ: "tool_call", tool: "Grep"},
		{turnID: 3, typ: "file_change", tool: ""},
		{turnID: 4, typ: "tool_call", tool: "Grep"},
		{turnID: 5, typ: "tool_call", tool: "Grep"},
	}
	if f := detectSearchLoop(broken); f != nil {
		t.Errorf("expected nil (run broken by file_change), got %+v", f)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/trajeval/ -run TestDetectSearchLoop -v`
Expected: FAIL — `undefined: event` / `undefined: detectSearchLoop`.

- [ ] **Step 3: Write minimal implementation**

```go
// Package trajeval scores real agent runs post-hoc from ingested events
// (Verification Contour v2, Pipeline A). Deterministic, best-effort: a
// malformed or partial event stream skips a detector rather than panicking,
// mirroring internal/evals tolerance-by-contract.
package trajeval

import (
	"database/sql"
	"encoding/json"
	"time"
)

const searchLoopThreshold = 4

// event is one row of the events table, reduced to the fields detectors need.
type event struct {
	turnID int64
	typ    string
	tool   string
}

// finding is one detected anti-pattern, pre-persistence.
type finding struct {
	kind        string
	severity    string
	evidenceIDs []int64
}

// isProgress reports whether an event breaks a search-loop run.
func isProgress(typ string) bool {
	return typ == "file_change" || typ == "commit" || typ == "test_run"
}

// detectSearchLoop returns a finding when >= searchLoopThreshold consecutive
// tool_call events share one tool name with no intervening progress event.
func detectSearchLoop(evs []event) *finding {
	var runTool string
	var run []int64
	flush := func() *finding {
		if len(run) >= searchLoopThreshold {
			return &finding{kind: "search-loop", severity: "warn", evidenceIDs: append([]int64(nil), run...)}
		}
		return nil
	}
	for _, e := range evs {
		switch {
		case e.typ == "tool_call" && e.tool == runTool:
			run = append(run, e.turnID)
		case e.typ == "tool_call":
			if f := flush(); f != nil {
				return f
			}
			runTool, run = e.tool, []int64{e.turnID}
		case isProgress(e.typ):
			if f := flush(); f != nil {
				return f
			}
			runTool, run = "", nil
		}
	}
	return flush()
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/trajeval/ -run TestDetectSearchLoop -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/trajeval/trajeval.go internal/trajeval/trajeval_test.go
git commit -m "feat(swarmery): trajeval detectSearchLoop detector"
```

---

### Task 3: Detector — `detectVerifySkip` + `firstPass` (TDD)

**Files:**
- Modify: `internal/trajeval/trajeval.go`
- Modify: `internal/trajeval/trajeval_test.go`

- [ ] **Step 1: Write the failing tests**

```go
func TestDetectVerifySkip(t *testing.T) {
	edited := []event{
		{turnID: 1, typ: "file_change"},
		{turnID: 2, typ: "session_end"},
	}
	if f := detectVerifySkip(edited); f == nil || f.kind != "verify-skip" {
		t.Fatalf("expected verify-skip finding, got %+v", f)
	}

	verified := []event{
		{turnID: 1, typ: "file_change"},
		{turnID: 2, typ: "test_run"},
		{turnID: 3, typ: "session_end"},
	}
	if f := detectVerifySkip(verified); f != nil {
		t.Errorf("expected nil (test_run present), got %+v", f)
	}

	noEdits := []event{{turnID: 1, typ: "tool_call", tool: "Read"}}
	if f := detectVerifySkip(noEdits); f != nil {
		t.Errorf("expected nil (no file_change), got %+v", f)
	}
}

func TestFirstPass(t *testing.T) {
	clean := []event{{typ: "file_change"}, {typ: "test_run"}}
	if !firstPass(clean) {
		t.Error("firstPass = false, want true (no error events)")
	}
	errored := []event{{typ: "file_change"}, {typ: "error"}}
	if firstPass(errored) {
		t.Error("firstPass = true, want false (error event present)")
	}
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `go test ./internal/trajeval/ -run 'TestDetectVerifySkip|TestFirstPass' -v`
Expected: FAIL — `undefined: detectVerifySkip` / `undefined: firstPass`.

- [ ] **Step 3: Implement (append to `trajeval.go`)**

```go
// detectVerifySkip returns a finding when the session edited files but ran no
// test. Best-effort: a stream with no file_change is not a skip.
func detectVerifySkip(evs []event) *finding {
	var edited bool
	var editIDs []int64
	for _, e := range evs {
		switch e.typ {
		case "file_change":
			edited = true
			editIDs = append(editIDs, e.turnID)
		case "test_run":
			return nil
		}
	}
	if !edited {
		return nil
	}
	return &finding{kind: "verify-skip", severity: "warn", evidenceIDs: editIDs}
}

// firstPass is an MVP proxy: a run is first-pass when it produced no error
// events. Re-dispatch (advisor R4) integration is a documented follow-up.
func firstPass(evs []event) bool {
	for _, e := range evs {
		if e.typ == "error" {
			return false
		}
	}
	return true
}
```

- [ ] **Step 4: Run to verify it passes**

Run: `go test ./internal/trajeval/ -v`
Expected: PASS (all three tests).

- [ ] **Step 5: Commit**

```bash
git add internal/trajeval/trajeval.go internal/trajeval/trajeval_test.go
git commit -m "feat(swarmery): trajeval detectVerifySkip + firstPass proxy"
```

---

### Task 4: `Compute` — read events, persist scores (TDD with in-memory DB)

**Files:**
- Modify: `internal/trajeval/trajeval.go`
- Create: `internal/trajeval/compute_test.go`

- [ ] **Step 1: Write the failing test** (uses the store's test-DB helper; if none exists, open `:memory:` and apply migrations via the store's public open path)

```go
package trajeval

import (
	"testing"
	"time"
)

func TestComputePersistsScoreAndFindings(t *testing.T) {
	db := openMigratedDB(t) // local helper — see note below
	// One session, its turns tagged agent_name='tech-lead', a search-loop +
	// verify-skip event stream and no error.
	mustExec(t, db, `INSERT INTO projects(id, name, path) VALUES (1,'p','/p')`)
	mustExec(t, db, `INSERT INTO sessions(id, project_id, session_uuid, started_at)
	                 VALUES (1, 1, 'u1', '2026-07-25T00:00:00Z')`)
	// Turns carry the agent grain (turns.agent_name, migration 0010).
	for i := 1; i <= 6; i++ {
		mustExec(t, db, `INSERT INTO turns(id, session_id, seq, role, started_at, agent_name)
		                 VALUES (?, 1, ?, 'assistant', '2026-07-25T00:00:00Z', 'tech-lead')`, i, i)
	}
	seed := []struct{ turn int64; typ, tool string }{
		{1, "tool_call", "Grep"}, {2, "tool_call", "Grep"},
		{3, "tool_call", "Grep"}, {4, "tool_call", "Grep"},
		{5, "file_change", ""}, {6, "session_end", ""},
	}
	for i, e := range seed {
		mustExec(t, db, `INSERT INTO events(id, session_id, turn_id, ts, type, tool_name)
		                 VALUES (?, 1, ?, '2026-07-25T00:00:00Z', ?, ?)`, i+1, e.turn, e.typ, e.tool)
	}

	if err := Compute(db, time.Now()); err != nil {
		t.Fatalf("Compute: %v", err)
	}

	var agent string
	var fp int
	if err := db.QueryRow(`SELECT agent, first_pass FROM trajectory_scores WHERE session_id=1`).Scan(&agent, &fp); err != nil {
		t.Fatalf("score row: %v", err)
	}
	if agent != "tech-lead" || fp != 1 {
		t.Errorf("score = (%s, %d), want (tech-lead, 1)", agent, fp)
	}
	var kinds int
	db.QueryRow(`SELECT COUNT(*) FROM trajectory_findings`).Scan(&kinds)
	if kinds != 2 { // search-loop + verify-skip
		t.Errorf("findings = %d, want 2", kinds)
	}

	// Idempotent: second run does not duplicate.
	if err := Compute(db, time.Now()); err != nil {
		t.Fatal(err)
	}
	var scores int
	db.QueryRow(`SELECT COUNT(*) FROM trajectory_scores`).Scan(&scores)
	if scores != 1 {
		t.Errorf("scores after recompute = %d, want 1 (idempotent)", scores)
	}
}
```

> **Note for the implementer:** add local test helpers in `compute_test.go` — `openMigratedDB(t)` (open a migrated DB via whatever `internal/store` already exposes; copy the exact open pattern from `internal/evals/evals_test.go` — do NOT invent a new store API) and `mustExec(t, db, q, args...)` (a thin `db.Exec` wrapper that `t.Fatal`s on error). The `projects`/`sessions`/`turns`/`events` columns above match `0001_init.sql` + `0010_turn_agent.sql` — check them if an insert fails.

- [ ] **Step 2: Run to verify it fails**

Run: `go test ./internal/trajeval/ -run TestComputePersists -v`
Expected: FAIL — `undefined: Compute`.

- [ ] **Step 3: Implement `Compute`**

```go
// Compute scores every session that has events, persisting one row per
// (session, agent_name) idempotently. Best-effort per session: a failure on
// one session is skipped, never aborts the batch.
func Compute(db *sql.DB, now time.Time) error {
	rows, err := db.Query(`SELECT DISTINCT session_id FROM events ORDER BY session_id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var sessionIDs []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		sessionIDs = append(sessionIDs, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for _, sid := range sessionIDs {
		byAgent, err := loadEventsByAgent(db, sid)
		if err != nil {
			continue // best-effort skip
		}
		for agent, evs := range byAgent {
			if len(evs) == 0 {
				continue
			}
			var found []*finding
			if f := detectSearchLoop(evs); f != nil {
				found = append(found, f)
			}
			if f := detectVerifySkip(evs); f != nil {
				found = append(found, f)
			}
			if err := persist(db, sid, agent, firstPass(evs), found, now); err != nil {
				continue
			}
		}
	}
	return nil
}

// loadEventsByAgent returns a session's events grouped by the agent that
// produced them (turns.agent_name, NULL => "main"). Events with no turn (NULL
// turn_id) fold to "main".
func loadEventsByAgent(db *sql.DB, sessionID int64) (map[string][]event, error) {
	rows, err := db.Query(`
		SELECT COALESCE(t.agent_name, 'main'), COALESCE(e.turn_id, 0), e.type, COALESCE(e.tool_name, '')
		FROM events e
		LEFT JOIN turns t ON t.id = e.turn_id
		WHERE e.session_id = ?
		ORDER BY e.id`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]event{}
	for rows.Next() {
		var agent string
		var e event
		if err := rows.Scan(&agent, &e.turnID, &e.typ, &e.tool); err != nil {
			return nil, err
		}
		out[agent] = append(out[agent], e)
	}
	return out, rows.Err()
}

func persist(db *sql.DB, sessionID int64, agent string, fp bool, fs []*finding, now time.Time) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Delete-then-insert for idempotent recompute (findings cascade).
	if _, err := tx.Exec(`DELETE FROM trajectory_scores WHERE session_id=? AND agent=?`, sessionID, agent); err != nil {
		return err
	}
	fpInt := 0
	if fp {
		fpInt = 1
	}
	res, err := tx.Exec(
		`INSERT INTO trajectory_scores(session_id, agent, first_pass, computed_at) VALUES (?,?,?,?)`,
		sessionID, agent, fpInt, now.UTC().Format(time.RFC3339))
	if err != nil {
		return err
	}
	scoreID, _ := res.LastInsertId()
	for _, f := range fs {
		ids, _ := json.Marshal(f.evidenceIDs)
		if _, err := tx.Exec(
			`INSERT INTO trajectory_findings(score_id, kind, severity, evidence_turn_ids) VALUES (?,?,?,?)`,
			scoreID, f.kind, f.severity, string(ids)); err != nil {
			return err
		}
	}
	return tx.Commit()
}
```

- [ ] **Step 4: Run to verify it passes**

Run: `go test ./internal/trajeval/ -v`
Expected: PASS (all tests).

- [ ] **Step 5: Vet + full package test + commit**

```bash
go vet ./internal/trajeval/...
go test ./internal/trajeval/... -cover
git add internal/trajeval/
git commit -m "feat(swarmery): trajeval.Compute persists per-session trajectory scores"
```

## Acceptance criteria

- [ ] `0032_trajectory_scores.sql` creates `trajectory_scores` + `trajectory_findings`; `go build ./...` clean.
- [ ] `detectSearchLoop` flags ≥4 same-tool consecutive calls; a progress event resets the run.
- [ ] `detectVerifySkip` flags edit-without-test; no finding when a `test_run` exists or no `file_change` exists.
- [ ] `firstPass` false iff an `error` event exists.
- [ ] `Compute` persists one row per (session, agent), findings attached, idempotent on re-run.
- [ ] `go test ./internal/trajeval/...` green; package coverage ≥70%.
