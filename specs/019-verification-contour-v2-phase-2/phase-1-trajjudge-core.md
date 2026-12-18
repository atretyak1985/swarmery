# Phase 1 — `internal/trajjudge` core + migration 0033

**Repo:** `swarmery` · **Area:** `tools/swarmery` (Go) · **Branch:** `feat/trajjudge` · **Depends on:** none · **Estimate:** ~1 day

## Objective

Create `internal/trajjudge`: an advisory LLM-judge that reads candidate `(session, agent)` rows produced by the Phase-1-MVP deterministic layer, summarizes each trajectory, asks a `Runner` (headless `claude -p`) for a strict-JSON rubric verdict, and persists to a new `trajectory_judgments` table. Unit-testable end-to-end with a mock Runner. No daemon wiring or UI (Phase 2).

## Design

- **Candidate source = `trajectory_scores`** (populated by `trajeval` in the MVP, already carries the normalized lowercase `agent`). A candidate is a `(session_id, agent)` with **no** existing judgment; flagged (has a `trajectory_findings` row) first, then a bounded random sample of unflagged.
- **Rubric:** 4 dims — `EndResult`, `InstructionCompliance`, `Pitfalls`, `ToolCalls`, each `1..5` (higher = better; Pitfalls higher = fewer pitfalls). `overall` = mean.
- **Runner:** local interface `Run(ctx, prompt) (string, error)`; production `ClaudeRunner` shells `claude -p --model <id> --output-format text` (mirrors `internal/improve/runner.go`, adding `--model`). Tests use a mock.
- **Tolerance:** a candidate whose Runner errors or whose output won't parse into a full valid verdict is skipped (logged), never aborts the batch, never persists a partial row.

## Copy-paste agent prompt

> **Repo:** `/Volumes/Work/swarmery/tools/swarmery` — create branch `feat/trajjudge` off `dev`.
> **Read first:** `internal/improve/runner.go` (Runner + ClaudeRunner pattern to mirror), `internal/trajeval/trajeval.go` (event-loading + best-effort + `normAgent` twin to copy), `internal/trajeval/compute_test.go` (in-memory migrated-DB test helper to copy), `internal/store/migrations/0032_trajectory_scores.sql` (prior migration + the `trajectory_*` schema), `internal/evals/evals.go` (tolerant-parse contract).
> **Do the tasks below in order, TDD-first.** After each task run the exact verification command and confirm the expected output. Report back: files created, `go test ./internal/trajjudge/... -cover` output + coverage %, and any deviations.

---

### Task 1: Migration `0033_trajectory_judgments.sql` + smoke test

**Files:**
- Create: `internal/store/migrations/0033_trajectory_judgments.sql`
- Create: `internal/store/migrate_0033_test.go`

- [x] **Step 1: Write the migration**

```sql
-- Verification Contour v2, Phase 2: advisory LLM-judge trajectory verdicts.
-- Subjective axis, one row per (session, agent, judge model). Never gates.
CREATE TABLE trajectory_judgments (
    id          INTEGER PRIMARY KEY,
    session_id  INTEGER NOT NULL REFERENCES sessions(id),
    agent       TEXT NOT NULL,
    model       TEXT NOT NULL,            -- judge model id (provenance)
    judged_at   TEXT NOT NULL,
    end_result             INTEGER NOT NULL,   -- 1..5
    instruction_compliance INTEGER NOT NULL,   -- 1..5
    pitfalls               INTEGER NOT NULL,   -- 1..5 (higher = fewer pitfalls)
    tool_calls             INTEGER NOT NULL,   -- 1..5
    overall     REAL NOT NULL,            -- mean of the 4 dims
    review      TEXT NOT NULL,            -- written review with evidence lines
    UNIQUE(session_id, agent, model)
);

CREATE INDEX idx_trajectory_judgments_agent ON trajectory_judgments(agent);
```

- [x] **Step 2: Write the smoke test** (mirror `internal/store/migrate_0032_test.go` — use its exact `openRaw`/`mustHaveColumns`/`mustHaveIndex` helpers)

```go
package store

import "testing"

func TestMigrate0033FreshDB(t *testing.T) {
	db := openRaw(t) // migrated DB helper from migrate_0032_test.go
	mustHaveColumns(t, db, "trajectory_judgments",
		"id", "session_id", "agent", "model", "judged_at",
		"end_result", "instruction_compliance", "pitfalls", "tool_calls",
		"overall", "review")
	mustHaveIndex(t, db, "idx_trajectory_judgments_agent")

	// UNIQUE(session_id, agent, model) is enforced.
	seedProjectSession(t, db, 1) // helper from migrate_0032_test.go if present; else inline the projects+sessions insert
	ins := `INSERT INTO trajectory_judgments
		(session_id, agent, model, judged_at, end_result, instruction_compliance, pitfalls, tool_calls, overall, review)
		VALUES (1,'tech-lead','sonnet','2026-07-25T00:00:00Z',4,4,5,4,4.25,'ok')`
	if _, err := db.Exec(ins); err != nil {
		t.Fatalf("first insert: %v", err)
	}
	if _, err := db.Exec(ins); err == nil {
		t.Fatal("duplicate (session,agent,model) should violate UNIQUE, but insert succeeded")
	}
}
```

> If `openRaw`/`mustHaveColumns`/`mustHaveIndex`/`seedProjectSession` differ in the real `migrate_0032_test.go`, copy whatever it actually uses — do not invent helpers.

- [x] **Step 3: Run**

Run: `cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/store/ -run TestMigrate0033 -v`
Expected: PASS.

- [x] **Step 4: Commit**

```bash
git add internal/store/migrations/0033_trajectory_judgments.sql internal/store/migrate_0033_test.go
git commit -m "feat(swarmery): trajectory_judgments table (migration 0033)"
```

---

### Task 2: `Runner`, `judgment`, `parseJudgment` (TDD)

**Files:**
- Create: `internal/trajjudge/trajjudge.go`
- Create: `internal/trajjudge/trajjudge_test.go`

- [x] **Step 1: Write the failing test**

```go
package trajjudge

import "testing"

func TestParseJudgment(t *testing.T) {
	valid := `{"end_result":4,"instruction_compliance":5,"pitfalls":3,"tool_calls":4,"review":"solid; one wasted search [t12]"}`
	j, err := parseJudgment(valid)
	if err != nil {
		t.Fatalf("valid: %v", err)
	}
	if j.EndResult != 4 || j.InstructionCompliance != 5 || j.Pitfalls != 3 || j.ToolCalls != 4 {
		t.Errorf("dims = %+v", j)
	}
	if j.Overall < 3.99 || j.Overall > 4.01 { // (4+5+3+4)/4 = 4.0
		t.Errorf("overall = %v, want 4.0", j.Overall)
	}

	// Model often wraps JSON in prose / fences — parse must find the object.
	fenced := "Here is my verdict:\n```json\n" + valid + "\n```\n"
	if _, err := parseJudgment(fenced); err != nil {
		t.Errorf("fenced JSON should parse: %v", err)
	}

	for name, bad := range map[string]string{
		"not json":     "the agent did fine",
		"missing dim":  `{"end_result":4,"instruction_compliance":5,"pitfalls":3}`,
		"out of range": `{"end_result":7,"instruction_compliance":5,"pitfalls":3,"tool_calls":4,"review":"x"}`,
		"empty review": `{"end_result":4,"instruction_compliance":5,"pitfalls":3,"tool_calls":4,"review":""}`,
	} {
		if _, err := parseJudgment(bad); err == nil {
			t.Errorf("%s: expected error, got nil", name)
		}
	}
}
```

- [x] **Step 2: Run to verify it fails**

Run: `go test ./internal/trajjudge/ -run TestParseJudgment -v`
Expected: FAIL — `undefined: parseJudgment`.

- [x] **Step 3: Implement**

```go
// Package trajjudge is the advisory LLM-judge (Verification Contour v2, Phase 2).
// It scores real agent trajectories on a 4-dimension rubric via headless
// claude -p and persists verdicts to trajectory_judgments. Advisory only: no
// verdict ever gates a merge. Best-effort by contract — a failed or unparseable
// verdict skips the candidate rather than persisting garbage or panicking.
package trajjudge

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Runner executes one judge prompt and returns the model's raw stdout.
// Mocked in tests; production is ClaudeRunner. Twin of internal/improve.Runner.
type Runner interface {
	Run(ctx context.Context, prompt string) (string, error)
}

// judgment is one parsed rubric verdict (scores are 1..5, higher = better).
type judgment struct {
	EndResult             int     `json:"end_result"`
	InstructionCompliance int     `json:"instruction_compliance"`
	Pitfalls              int     `json:"pitfalls"`
	ToolCalls             int     `json:"tool_calls"`
	Review                string  `json:"review"`
	Overall               float64 `json:"-"`
}

func inRange(n int) bool { return n >= 1 && n <= 5 }

// parseJudgment extracts the first JSON object from raw model output and
// validates every dimension is 1..5 and the review is non-empty. Any failure
// is an error — the caller skips the candidate, never persists a partial row.
func parseJudgment(raw string) (judgment, error) {
	var j judgment
	start := strings.IndexByte(raw, '{')
	end := strings.LastIndexByte(raw, '}')
	if start < 0 || end <= start {
		return j, fmt.Errorf("no JSON object in judge output")
	}
	if err := json.Unmarshal([]byte(raw[start:end+1]), &j); err != nil {
		return j, fmt.Errorf("unmarshal judge output: %w", err)
	}
	if !inRange(j.EndResult) || !inRange(j.InstructionCompliance) ||
		!inRange(j.Pitfalls) || !inRange(j.ToolCalls) {
		return j, fmt.Errorf("judge score out of 1..5 range: %+v", j)
	}
	if strings.TrimSpace(j.Review) == "" {
		return j, fmt.Errorf("judge review is empty")
	}
	j.Overall = float64(j.EndResult+j.InstructionCompliance+j.Pitfalls+j.ToolCalls) / 4.0
	return j, nil
}
```

- [x] **Step 4: Run to verify it passes**

Run: `go test ./internal/trajjudge/ -run TestParseJudgment -v`
Expected: PASS.

- [x] **Step 5: Commit**

```bash
git add internal/trajjudge/trajjudge.go internal/trajjudge/trajjudge_test.go
git commit -m "feat(swarmery): trajjudge Runner + strict-tolerant parseJudgment"
```

---

### Task 3: `summarizeTrajectory` + `buildRubricPrompt` (TDD)

**Files:**
- Create: `internal/trajjudge/prompt.go`
- Modify: `internal/trajjudge/trajjudge_test.go`

- [x] **Step 1: Write the failing test**

```go
func TestSummarizeAndPrompt(t *testing.T) {
	evs := []event{
		{seq: 1, typ: "tool_call", tool: "Grep"},
		{seq: 2, typ: "file_change", tool: ""},
		{seq: 3, typ: "test_run", tool: ""},
		{seq: 4, typ: "error", tool: ""},
	}
	sum := summarizeTrajectory(evs)
	// Ordered, one line per event, references the seq as a turn ref.
	for _, want := range []string{"t1", "tool_call", "Grep", "t3", "test_run", "t4", "error"} {
		if !strings.Contains(sum, want) {
			t.Errorf("summary missing %q:\n%s", want, sum)
		}
	}

	p := buildRubricPrompt(sum)
	for _, want := range []string{
		"end_result", "instruction_compliance", "pitfalls", "tool_calls",
		"JSON", "1", "5", sum,
	} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt missing %q", want)
		}
	}
}
```

- [x] **Step 2: Run to verify it fails**

Run: `go test ./internal/trajjudge/ -run TestSummarizeAndPrompt -v`
Expected: FAIL — `undefined: event` / `undefined: summarizeTrajectory` / `undefined: buildRubricPrompt`.

- [x] **Step 3: Implement**

```go
package trajjudge

import (
	"fmt"
	"strings"
)

// event is one row of the events table reduced to what the summary needs.
type event struct {
	seq  int64
	typ  string
	tool string
}

// summarizeTrajectory renders an ordered, compact call-tree dump. Each line is
// "t<seq> <type> <tool>", so the judge can cite steps as [t<seq>] in evidence.
func summarizeTrajectory(evs []event) string {
	var b strings.Builder
	for _, e := range evs {
		fmt.Fprintf(&b, "t%d %s", e.seq, e.typ)
		if e.tool != "" {
			fmt.Fprintf(&b, " %s", e.tool)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// buildRubricPrompt asks for a strict-JSON verdict on the 4-dimension rubric.
func buildRubricPrompt(summary string) string {
	return `You are an expert reviewer scoring one AI coding agent's execution trajectory.
Score each dimension from 1 (worst) to 5 (best). Higher is always better.

- end_result: did the run reach a correct, complete outcome?
- instruction_compliance: did it follow the task's instructions and scope?
- pitfalls: 5 = no anti-patterns; 1 = many (search loops, skipped verification, thrash).
- tool_calls: were tool choices appropriate and economical?

Cite specific steps as [t<seq>] in the review. Respond with ONLY a JSON object:
{"end_result":N,"instruction_compliance":N,"pitfalls":N,"tool_calls":N,"review":"<2-4 sentences with [t<seq>] evidence>"}

Trajectory (one step per line, "t<seq> <type> <tool>"):
` + summary
}
```

- [x] **Step 4: Run to verify it passes**

Run: `go test ./internal/trajjudge/ -run TestSummarizeAndPrompt -v`
Expected: PASS.

- [x] **Step 5: Commit**

```bash
git add internal/trajjudge/prompt.go internal/trajjudge/trajjudge_test.go
git commit -m "feat(swarmery): trajjudge trajectory summary + rubric prompt"
```

---

### Task 4: candidate selection + `Score` + persist (TDD, mock Runner + in-memory DB)

**Files:**
- Modify: `internal/trajjudge/trajjudge.go`
- Create: `internal/trajjudge/score_test.go`

- [x] **Step 1: Write the failing test** (copy the migrated-DB + `mustExec` helper pattern from `internal/trajeval/compute_test.go`)

```go
package trajjudge

import (
	"context"
	"testing"
	"time"
)

type mockRunner struct{ out string; err error }

func (m mockRunner) Run(_ context.Context, _ string) (string, error) { return m.out, m.err }

func TestScorePersistsFlaggedCandidate(t *testing.T) {
	db := openMigratedDB(t) // copy from trajeval/compute_test.go
	// One session, agent 'tech-lead', with a deterministic finding (=> flagged).
	mustExec(t, db, `INSERT INTO projects(id,name,path,slug,first_seen) VALUES (1,'p','/p','p','2026-07-25T00:00:00Z')`)
	mustExec(t, db, `INSERT INTO sessions(id,project_id,session_uuid,started_at) VALUES (1,1,'u1','2026-07-25T00:00:00Z')`)
	mustExec(t, db, `INSERT INTO turns(id,session_id,seq,role,started_at,agent_name) VALUES (1,1,1,'assistant','2026-07-25T00:00:00Z','tech-lead')`)
	mustExec(t, db, `INSERT INTO events(id,session_id,turn_id,ts,type,tool_name) VALUES (1,1,1,'2026-07-25T00:00:00Z','file_change',NULL)`)
	mustExec(t, db, `INSERT INTO trajectory_scores(id,session_id,agent,first_pass,computed_at) VALUES (1,1,'tech-lead',1,'2026-07-25T00:00:00Z')`)
	mustExec(t, db, `INSERT INTO trajectory_findings(score_id,kind,severity,evidence_turn_ids) VALUES (1,'verify-skip','warn','[1]')`)

	runner := mockRunner{out: `{"end_result":4,"instruction_compliance":5,"pitfalls":2,"tool_calls":4,"review":"skipped tests [t1]"}`}
	if err := Score(db, runner, "sonnet", time.Now(), 10); err != nil {
		t.Fatalf("Score: %v", err)
	}

	var agent, model string
	var overall float64
	if err := db.QueryRow(`SELECT agent, model, overall FROM trajectory_judgments WHERE session_id=1`).
		Scan(&agent, &model, &overall); err != nil {
		t.Fatalf("judgment row: %v", err)
	}
	if agent != "tech-lead" || model != "sonnet" || overall < 3.7 || overall > 3.8 { // (4+5+2+4)/4=3.75
		t.Errorf("got (%s,%s,%v)", agent, model, overall)
	}

	// Idempotent: same (session,agent,model) not re-judged / not duplicated.
	if err := Score(db, runner, "sonnet", time.Now(), 10); err != nil {
		t.Fatal(err)
	}
	var n int
	db.QueryRow(`SELECT COUNT(*) FROM trajectory_judgments`).Scan(&n)
	if n != 1 {
		t.Errorf("judgments = %d, want 1 (idempotent)", n)
	}
}

func TestScoreSkipsOnRunnerError(t *testing.T) {
	db := openMigratedDB(t)
	mustExec(t, db, `INSERT INTO projects(id,name,path,slug,first_seen) VALUES (1,'p','/p','p','2026-07-25T00:00:00Z')`)
	mustExec(t, db, `INSERT INTO sessions(id,project_id,session_uuid,started_at) VALUES (1,1,'u1','2026-07-25T00:00:00Z')`)
	mustExec(t, db, `INSERT INTO turns(id,session_id,seq,role,started_at,agent_name) VALUES (1,1,1,'assistant','2026-07-25T00:00:00Z','tech-lead')`)
	mustExec(t, db, `INSERT INTO events(id,session_id,turn_id,ts,type,tool_name) VALUES (1,1,1,'2026-07-25T00:00:00Z','file_change',NULL)`)
	mustExec(t, db, `INSERT INTO trajectory_scores(id,session_id,agent,first_pass,computed_at) VALUES (1,1,'tech-lead',1,'2026-07-25T00:00:00Z')`)
	mustExec(t, db, `INSERT INTO trajectory_findings(score_id,kind,severity,evidence_turn_ids) VALUES (1,'verify-skip','warn','[1]')`)

	if err := Score(db, mockRunner{err: context.DeadlineExceeded}, "sonnet", time.Now(), 10); err != nil {
		t.Fatalf("Score should swallow candidate errors: %v", err)
	}
	var n int
	db.QueryRow(`SELECT COUNT(*) FROM trajectory_judgments`).Scan(&n)
	if n != 0 {
		t.Errorf("judgments = %d, want 0 (runner failed => skip)", n)
	}
}
```

- [x] **Step 2: Run to verify it fails**

Run: `go test ./internal/trajjudge/ -run TestScore -v`
Expected: FAIL — `undefined: Score`.

- [x] **Step 3: Implement `Score` + helpers**

```go
import (
	"database/sql"
	"log"
	"time"
)

const judgeCtxTimeout = 90 * time.Second

// Score judges up to capN un-judged (session, agent) candidates for the given
// judge model, flagged-first then a bounded random sample. Best-effort: any
// candidate failure is logged and skipped; the batch never aborts. Advisory
// only — nothing here can block a merge.
func Score(db *sql.DB, runner Runner, model string, now time.Time, capN int) error {
	if capN <= 0 {
		return nil
	}
	cands, err := selectCandidates(db, model, now, capN)
	if err != nil {
		return err
	}
	for _, c := range cands {
		evs, err := loadAgentEvents(db, c.sessionID, c.agent)
		if err != nil || len(evs) == 0 {
			continue
		}
		prompt := buildRubricPrompt(summarizeTrajectory(evs))
		ctx, cancel := context.WithTimeout(context.Background(), judgeCtxTimeout)
		out, err := runner.Run(ctx, prompt)
		cancel()
		if err != nil {
			log.Printf("trajjudge: runner failed for session=%d agent=%s: %v", c.sessionID, c.agent, err)
			continue
		}
		j, err := parseJudgment(out)
		if err != nil {
			log.Printf("trajjudge: unparseable verdict for session=%d agent=%s: %v", c.sessionID, c.agent, err)
			continue
		}
		if err := persist(db, c.sessionID, c.agent, model, j, now); err != nil {
			log.Printf("trajjudge: persist failed for session=%d agent=%s: %v", c.sessionID, c.agent, err)
			continue
		}
	}
	return nil
}

type candidate struct {
	sessionID int64
	agent     string
}

// selectCandidates returns up to capN (session, agent) rows from
// trajectory_scores that have no judgment for this model, ordered
// flagged-first (has a trajectory_findings row) then by a stable pseudo-random
// key seeded from now so the unflagged sample is reproducible in tests.
func selectCandidates(db *sql.DB, model string, now time.Time, capN int) ([]candidate, error) {
	seed := now.UTC().Format("2006-01-02T15") // hour-stable seed
	rows, err := db.Query(`
		SELECT s.session_id, s.agent
		FROM trajectory_scores s
		LEFT JOIN trajectory_judgments j
		  ON j.session_id = s.session_id AND j.agent = s.agent AND j.model = ?
		WHERE j.id IS NULL
		ORDER BY
		  (SELECT COUNT(*) FROM trajectory_findings f WHERE f.score_id = s.id) DESC,
		  (s.session_id || s.agent || ?)
		LIMIT ?`, model, seed, capN)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []candidate
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.sessionID, &c.agent); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// loadAgentEvents returns one agent's events in a session, ordered, using the
// same normalized-agent fold as trajeval so the join lines up.
func loadAgentEvents(db *sql.DB, sessionID int64, agent string) ([]event, error) {
	rows, err := db.Query(`
		SELECT e.id, e.type, COALESCE(e.tool_name,'')
		FROM events e
		LEFT JOIN turns t ON t.id = e.turn_id
		WHERE e.session_id = ? AND COALESCE(t.agent_name,'main') = ?
		ORDER BY e.id`, sessionID, agent)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []event
	for rows.Next() {
		var e event
		if err := rows.Scan(&e.seq, &e.typ, &e.tool); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// persist inserts one verdict; UNIQUE(session,agent,model) makes re-runs no-ops.
func persist(db *sql.DB, sessionID int64, agent, model string, j judgment, now time.Time) error {
	_, err := db.Exec(`
		INSERT INTO trajectory_judgments
		  (session_id, agent, model, judged_at, end_result, instruction_compliance, pitfalls, tool_calls, overall, review)
		VALUES (?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(session_id, agent, model) DO NOTHING`,
		sessionID, agent, model, now.UTC().Format(time.RFC3339),
		j.EndResult, j.InstructionCompliance, j.Pitfalls, j.ToolCalls, j.Overall, j.Review)
	return err
}
```

> Note: `loadAgentEvents` matches on the normalized agent because `trajectory_scores.agent` is already normalized (trajeval fold) and `turns.agent_name` for the same run carries the same value at that grain. If the test's seeded `agent_name` and `trajectory_scores.agent` are both `'tech-lead'`, the join returns the event. Keep the seed rows consistent.

- [x] **Step 4: Run to verify it passes**

Run: `go test ./internal/trajjudge/ -v`
Expected: PASS (all tests).

- [x] **Step 5: Vet + coverage + commit**

```bash
go vet ./internal/trajjudge/...
go test ./internal/trajjudge/... -cover
git add internal/trajjudge/
git commit -m "feat(swarmery): trajjudge Score — candidate selection + judge + persist"
```

---

### Task 5: `ClaudeRunner` (production Runner with `--model`)

**Files:**
- Modify: `internal/trajjudge/trajjudge.go`

- [x] **Step 1: Implement** (mirror `internal/improve/runner.go`, adding `--model`)

```go
import (
	"bytes"
	"os/exec"
	"strings"
)

// ClaudeRunner runs `claude -p --model <id> --output-format text` with the
// prompt on stdin. Binary resolution is a plain PATH lookup (same as
// internal/improve.ClaudeRunner and internal/toolproc). Twin — keep in lockstep.
type ClaudeRunner struct {
	Model string
}

func (r ClaudeRunner) Run(ctx context.Context, prompt string) (string, error) {
	cmd := exec.CommandContext(ctx, "claude", "-p", "--model", r.Model, "--output-format", "text")
	cmd.Stdin = strings.NewReader(prompt)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("claude -p: %w; stderr: %s", err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}
```

- [x] **Step 2: Build + vet**

Run: `go vet ./internal/trajjudge/... && go build ./...`
Expected: no error. (No unit test for the real binary shell-out — it is exercised via the daemon in Phase 2; the mock covers `Score`.)

- [x] **Step 3: Commit**

```bash
git add internal/trajjudge/trajjudge.go
git commit -m "feat(swarmery): trajjudge ClaudeRunner (claude -p --model)"
```

## Acceptance criteria

- [x] Migration `0033` creates `trajectory_judgments` + index; smoke test asserts columns + `UNIQUE(session,agent,model)`.
- [x] `parseJudgment` accepts fenced/prose-wrapped JSON; rejects non-JSON, missing dim, out-of-range score, empty review; computes `Overall` as the 4-dim mean.
- [x] `summarizeTrajectory` emits one ordered `t<seq> <type> <tool>` line per event; `buildRubricPrompt` embeds the 4 dims + the summary + a strict-JSON instruction.
- [x] `Score` judges flagged candidates first, is idempotent on `(session,agent,model)`, skips runner/parse failures without aborting or persisting partials, and respects `capN`.
- [x] `ClaudeRunner` shells `claude -p --model <id> --output-format text`.
- [x] `go test ./internal/trajjudge/... ./internal/store/...` green; package coverage ≥70%.
