# Phase 1 — `internal/provision` package (runner + actions + service)

**Repo:** `/Volumes/Work/swarmery/tools/swarmery` | **Branch:** `feat/auto-provision-on-toggle` | **Depends on:** Phase 0 (confirmed command forms) | **Estimate:** 1 d

**Objective:** A self-contained `provision` package: a mocked `Runner` (the only thing that touches the real `claude` binary), a `pack → GenerateAction` policy map, and a `Service` that enqueues single-flight jobs and runs the install→freshness→generate pipeline with durable status transitions. Everything is unit-tested against a stub `Runner` + temp `.git`/map fixtures.

**Read first:** `internal/improve/runner.go`, `internal/githead/githead.go` (+ its test for `.git` fixture helpers), and how `internal/advisor`/`internal/store` tests open a migrated temp SQLite DB (grep `internal/store` and `internal/advisor` for the helper that returns a `*sql.DB` with all migrations applied — reuse it; do not hand-roll migration loading).

> Phase 1 writes the `provision_jobs` INSERT/UPDATE/SELECT SQL, but the migration that creates the table lands in Phase 2. To let Phase 1 tests run, this phase's tests apply the migrations directory (which will include `0022_provision_jobs.sql` once Phase 2 adds it). **Implement Phase 2 Task 1 (the migration file) FIRST if the shared test-DB helper fails on a missing table** — the two phases are split for review clarity, not hard ordering; the migration is tiny and listed in Phase 2.

## Task 1: Runner

**Files:** Create `internal/provision/runner.go`; Test `internal/provision/runner_test.go`

- [ ] **Step 1: Write the runner** (mirrors `improve.ClaudeRunner`, generalized to arbitrary args + cwd + stdin):

```go
package provision

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// Runner executes the claude binary. It is the ONLY seam that touches a real
// process — every test injects a stub. Mirrors internal/improve.Runner.
type Runner interface {
	// Claude runs `claude <args...>` with cwd=dir (dir=="" inherits the daemon
	// cwd), feeding stdin (""=none), and returns trimmed stdout. A non-nil error
	// carries a stderr tail. The daemon's launchd PATH must contain `claude`
	// (already ensured for the serena/graphify tool dashboards).
	Claude(ctx context.Context, dir, stdin string, args ...string) (string, error)
}

const stderrTailBytes = 4096

// ClaudeRunner is the production Runner.
type ClaudeRunner struct{}

func (ClaudeRunner) Claude(ctx context.Context, dir, stdin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "claude", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	joined := "claude " + strings.Join(args, " ")
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "", fmt.Errorf("%s timed out; stderr: %s", joined, tail(errb.String(), stderrTailBytes))
		}
		return "", fmt.Errorf("%s: %w; stderr: %s", joined, err, tail(errb.String(), stderrTailBytes))
	}
	return strings.TrimSpace(out.String()), nil
}

func tail(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		s = s[len(s)-n:]
	}
	return s
}
```

- [ ] **Step 2: Test `tail`** (the only pure logic here; the exec path is covered end-to-end by the spike, not by unit tests):

```go
package provision

import "testing"

func TestTail(t *testing.T) {
	if got := tail("  hello  ", 100); got != "hello" {
		t.Fatalf("trim: %q", got)
	}
	if got := tail("abcdef", 3); got != "def" {
		t.Fatalf("cap: %q", got)
	}
}
```

- [ ] **Step 3:** `go test ./internal/provision -run TestTail` → PASS. Commit: `feat(swarmery): provision.Runner (headless claude seam)`

## Task 2: Actions policy

**Files:** Create `internal/provision/actions.go`; Test `internal/provision/actions_test.go`

- [ ] **Step 1: Write the actions map + architecture freshness** (uses `githead` from #93):

```go
package provision

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/githead"
)

// GenerateAction is a pack's optional post-install artifact step.
type GenerateAction struct {
	Prompt  string                 // fed to `claude -p`
	Timeout time.Duration          // generate cap
	Fresh   func(dir string) bool  // true → artifact already current, skip generate
}

// archMapPrompt is the exact wording confirmed by the Phase 0 spike.
const archMapPrompt = "Use the architecture-map skill to generate or refresh this repository's architecture map (architecture-out/architecture-map.json and .html). Run non-interactively and do not ask for confirmation."

// defaultActions is the pack→action policy. MVP: architecture-pack only; every
// other pack is install-only.
func defaultActions() map[string]GenerateAction {
	return map[string]GenerateAction{
		"architecture-pack": {
			Prompt:  archMapPrompt,
			Timeout: 40 * time.Minute,
			Fresh:   architectureFresh,
		},
	}
}

// architectureFresh reports HEAD == analyzedAtCommit for the repo at dir.
// Any missing/unreadable/mismatch → not fresh (regenerate).
func architectureFresh(dir string) bool {
	head, ok := githead.Resolve(dir)
	if !ok {
		return false
	}
	raw, err := os.ReadFile(filepath.Join(dir, "architecture-out", "architecture-map.json"))
	if err != nil {
		return false
	}
	var m struct {
		AnalyzedAtCommit string `json:"analyzedAtCommit"`
	}
	if json.Unmarshal(raw, &m) != nil {
		return false
	}
	return m.AnalyzedAtCommit != "" && m.AnalyzedAtCommit == head
}
```

- [ ] **Step 2: Test freshness** (reuse the `.git` fixture idiom from `internal/githead/githead_test.go` — a temp dir with `.git/HEAD` → loose ref → sha, plus a written map JSON):

```go
package provision

import (
	"os"
	"path/filepath"
	"testing"
)

// writeGitHead lays down a minimal loose-ref .git resolving HEAD to sha.
func writeGitHead(t *testing.T, dir, sha string) {
	t.Helper()
	must := func(p, c string) {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	must(filepath.Join(dir, ".git", "HEAD"), "ref: refs/heads/main\n")
	must(filepath.Join(dir, ".git", "refs", "heads", "main"), sha+"\n")
}

func TestArchitectureFresh(t *testing.T) {
	sha := "1111111111111111111111111111111111111111"
	dir := t.TempDir()
	writeGitHead(t, dir, sha)

	if architectureFresh(dir) {
		t.Fatal("no map yet → must be stale")
	}
	mapDir := filepath.Join(dir, "architecture-out")
	if err := os.MkdirAll(mapDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeMap := func(commit string) {
		if err := os.WriteFile(filepath.Join(mapDir, "architecture-map.json"),
			[]byte(`{"analyzedAtCommit":"`+commit+`"}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeMap("2222222222222222222222222222222222222222")
	if architectureFresh(dir) {
		t.Fatal("commit mismatch → stale")
	}
	writeMap(sha)
	if !architectureFresh(dir) {
		t.Fatal("commit match → fresh")
	}
}
```

- [ ] **Step 3:** `go test ./internal/provision -run TestArchitectureFresh` → PASS. Commit: `feat(swarmery): provision actions policy + architecture freshness gate`

## Task 3: Service (enqueue, pipeline, heal)

**Files:** Create `internal/provision/service.go`; Test `internal/provision/service_test.go`

- [ ] **Step 1: Write the service:**

```go
package provision

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Service owns provision jobs: single-flight enqueue, the install→freshness→
// generate pipeline, durable status, and startup self-heal. Async execution is
// the caller's job (api.spawnProvision), mirroring internal/improve.
type Service struct {
	DB      *sql.DB
	Runner  Runner
	Actions map[string]GenerateAction
	sem     chan struct{}    // global concurrency cap
	now     func() time.Time // test seam
}

// Job is the DTO-facing snapshot of a provision_jobs row.
type Job struct {
	ID       int64
	Status   string
	LastLine string
	Error    string
}

const maxConcurrent = 2

func NewService(db *sql.DB, r Runner) *Service {
	return &Service{
		DB: db, Runner: r, Actions: defaultActions(),
		sem: make(chan struct{}, maxConcurrent), now: time.Now,
	}
}

func (s *Service) ts() string { return s.now().UTC().Format(time.RFC3339) }

// Enqueue creates a pending job for (projectID, pack) unless a non-terminal one
// already exists (single-flight). started=false means an existing job was
// returned (or the caller should not spawn a new goroutine).
func (s *Service) Enqueue(projectID int64, pack string) (id int64, started bool, err error) {
	var existing int64
	e := s.DB.QueryRow(
		`SELECT id FROM provision_jobs WHERE project_id=? AND pack=? AND status IN ('pending','installing','generating') LIMIT 1`,
		projectID, pack).Scan(&existing)
	if e == nil {
		return existing, false, nil
	}
	if !errors.Is(e, sql.ErrNoRows) {
		return 0, false, e
	}
	res, e := s.DB.Exec(
		`INSERT INTO provision_jobs(project_id, pack, status, started_at) VALUES(?,?,'pending',?)`,
		projectID, pack, s.ts())
	if e != nil {
		return 0, false, e
	}
	id, _ = res.LastInsertId()
	return id, true, nil
}

func (s *Service) set(id int64, status, lastLine, errMsg string, done bool) {
	if done {
		_, _ = s.DB.Exec(
			`UPDATE provision_jobs SET status=?, last_line=?, error=NULLIF(?, ''), finished_at=? WHERE id=?`,
			status, lastLine, errMsg, s.ts(), id)
		return
	}
	_, _ = s.DB.Exec(
		`UPDATE provision_jobs SET status=?, last_line=? WHERE id=?`, status, lastLine, id)
}

// Run executes the pipeline for jobID against projectPath. Blocks — the caller
// runs it in a goroutine. All failures are captured on the row (status='failed')
// and also returned for logging.
func (s *Service) Run(ctx context.Context, jobID int64, projectPath, pack string) error {
	s.sem <- struct{}{}
	defer func() { <-s.sem }()

	s.set(jobID, "installing", "updating marketplace index", "", false)
	if _, err := s.Runner.Claude(ctx, "", "", "plugin", "marketplace", "update", "swarmery"); err != nil {
		s.set(jobID, "failed", "", err.Error(), true)
		return err
	}
	if _, err := s.Runner.Claude(ctx, "", "", "plugin", "install", pack+"@swarmery"); err != nil {
		s.set(jobID, "failed", "", err.Error(), true)
		return err
	}

	act, has := s.Actions[pack]
	if !has {
		s.set(jobID, "installed", "installed", "", true)
		return nil
	}
	if act.Fresh != nil && act.Fresh(projectPath) {
		s.set(jobID, "skipped", "artifact already current", "", true)
		return nil
	}

	s.set(jobID, "generating", "running "+pack+" generator", "", false)
	gctx, cancel := context.WithTimeout(ctx, act.Timeout)
	defer cancel()
	if _, err := s.Runner.Claude(gctx, projectPath, act.Prompt, "-p", "--output-format", "text"); err != nil {
		s.set(jobID, "failed", "", err.Error(), true)
		return err
	}
	s.set(jobID, "done", "generated", "", true)
	return nil
}

// HealStale marks non-terminal rows (from a crashed/restarted daemon) failed.
func (s *Service) HealStale() error {
	_, err := s.DB.Exec(
		`UPDATE provision_jobs SET status='failed', error='interrupted by daemon restart', finished_at=? WHERE status IN ('pending','installing','generating')`,
		s.ts())
	return err
}

// Latest returns the newest job for (projectID, pack) for the DTO.
func (s *Service) Latest(projectID int64, pack string) (Job, bool, error) {
	var j Job
	var lastLine, errStr sql.NullString
	err := s.DB.QueryRow(
		`SELECT id, status, COALESCE(last_line,''), COALESCE(error,'') FROM provision_jobs
		   WHERE project_id=? AND pack=? ORDER BY id DESC LIMIT 1`, projectID, pack).
		Scan(&j.ID, &j.Status, &lastLine, &errStr)
	if errors.Is(err, sql.ErrNoRows) {
		return Job{}, false, nil
	}
	if err != nil {
		return Job{}, false, err
	}
	j.LastLine, j.Error = lastLine.String, errStr.String
	return j, true, nil
}
```

- [ ] **Step 2: Write the service tests** with a stub Runner + a migrated temp DB (use the SAME helper the store/advisor tests use to get a `*sql.DB` with all migrations applied — this requires Phase 2's `0022_provision_jobs.sql` to exist; add it first if the helper errors on the missing table):

```go
package provision

import (
	"context"
	"strings"
	"testing"
)

type stubRunner struct {
	calls   [][]string
	failOn  string // fail when the args-join has this prefix
	failErr error
}

func (s *stubRunner) Claude(_ context.Context, _, _ string, args ...string) (string, error) {
	s.calls = append(s.calls, args)
	if s.failOn != "" && strings.HasPrefix(strings.Join(args, " "), s.failOn) {
		return "", s.failErr
	}
	return "", nil
}

func (s *stubRunner) generateCalls() int {
	n := 0
	for _, c := range s.calls {
		if len(c) > 0 && c[0] == "-p" {
			n++
		}
	}
	return n
}

// newSvc builds a Service on a migrated temp DB with the given actions.
// openMigratedTestDB is the existing store test helper — substitute its real
// name (grep internal/store / internal/advisor *_test.go).
func newSvc(t *testing.T, r Runner, actions map[string]GenerateAction) *Service {
	t.Helper()
	db := openMigratedTestDB(t)
	// seed a project row so FK holds (mirror how other tests insert projects)
	if _, err := db.Exec(`INSERT INTO projects(id, path, slug, first_seen) VALUES(1,'/tmp/p','p','2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	s := NewService(db, r)
	if actions != nil {
		s.Actions = actions
	}
	return s
}

func TestEnqueueSingleFlight(t *testing.T) {
	s := newSvc(t, &stubRunner{}, map[string]GenerateAction{})
	id1, started1, err := s.Enqueue(1, "architecture-pack")
	if err != nil || !started1 {
		t.Fatalf("first enqueue: started=%v err=%v", started1, err)
	}
	id2, started2, err := s.Enqueue(1, "architecture-pack")
	if err != nil || started2 || id2 != id1 {
		t.Fatalf("second enqueue must reuse: id=%d started=%v err=%v", id2, started2, err)
	}
}

func TestRunInstallOnlyPack(t *testing.T) {
	r := &stubRunner{}
	s := newSvc(t, r, map[string]GenerateAction{}) // no action for any pack
	id, _, _ := s.Enqueue(1, "graphify-pack")
	if err := s.Run(context.Background(), id, "/tmp/p", "graphify-pack"); err != nil {
		t.Fatal(err)
	}
	if r.generateCalls() != 0 {
		t.Fatal("install-only pack must not generate")
	}
	if got := status(t, s, id); got != "installed" {
		t.Fatalf("status=%s", got)
	}
}

func TestRunSkipsWhenFresh(t *testing.T) {
	r := &stubRunner{}
	acts := map[string]GenerateAction{"architecture-pack": {Prompt: "x", Timeout: time.Minute, Fresh: func(string) bool { return true }}}
	s := newSvc(t, r, acts)
	id, _, _ := s.Enqueue(1, "architecture-pack")
	if err := s.Run(context.Background(), id, "/tmp/p", "architecture-pack"); err != nil {
		t.Fatal(err)
	}
	if r.generateCalls() != 0 {
		t.Fatal("fresh → no generate spawn")
	}
	if got := status(t, s, id); got != "skipped" {
		t.Fatalf("status=%s", got)
	}
}

func TestRunGeneratesWhenStale(t *testing.T) {
	r := &stubRunner{}
	acts := map[string]GenerateAction{"architecture-pack": {Prompt: "x", Timeout: time.Minute, Fresh: func(string) bool { return false }}}
	s := newSvc(t, r, acts)
	id, _, _ := s.Enqueue(1, "architecture-pack")
	if err := s.Run(context.Background(), id, "/tmp/p", "architecture-pack"); err != nil {
		t.Fatal(err)
	}
	if r.generateCalls() != 1 {
		t.Fatalf("stale → exactly one generate, got %d", r.generateCalls())
	}
	if got := status(t, s, id); got != "done" {
		t.Fatalf("status=%s", got)
	}
}

func TestRunFailsOnInstallError(t *testing.T) {
	r := &stubRunner{failOn: "plugin install", failErr: errors.New("boom")}
	s := newSvc(t, r, map[string]GenerateAction{})
	id, _, _ := s.Enqueue(1, "architecture-pack")
	if err := s.Run(context.Background(), id, "/tmp/p", "architecture-pack"); err == nil {
		t.Fatal("expected error")
	}
	j, _, _ := s.Latest(1, "architecture-pack")
	if j.Status != "failed" || !strings.Contains(j.Error, "boom") {
		t.Fatalf("job=%+v", j)
	}
}

func TestHealStale(t *testing.T) {
	s := newSvc(t, &stubRunner{}, map[string]GenerateAction{})
	id, _, _ := s.Enqueue(1, "architecture-pack") // pending
	if err := s.HealStale(); err != nil {
		t.Fatal(err)
	}
	if got := status(t, s, id); got != "failed" {
		t.Fatalf("status=%s", got)
	}
}

func status(t *testing.T, s *Service, id int64) string {
	t.Helper()
	var st string
	if err := s.DB.QueryRow(`SELECT status FROM provision_jobs WHERE id=?`, id).Scan(&st); err != nil {
		t.Fatal(err)
	}
	return st
}
```

Add the missing imports (`errors`, `time`) to the test file.

- [ ] **Step 3:** `go test ./internal/provision -v` → all PASS. Commit: `feat(swarmery): provision.Service — single-flight enqueue, install/freshness/generate pipeline, heal`

## Acceptance criteria

- [ ] `provision` package: Runner (mocked), actions policy (architecture freshness), Service (enqueue single-flight, pipeline with correct status transitions, HealStale, Latest).
- [ ] Tests prove: no generate spawn for install-only packs and for fresh maps (stub records 0 `-p` calls); exactly one generate when stale; failed status carries the error; heal flips non-terminal → failed.
- [ ] `go test ./internal/provision` green; package coverage well above the 70% floor.
