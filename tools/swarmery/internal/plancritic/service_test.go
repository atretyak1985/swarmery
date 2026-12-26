package plancritic

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
)

// Interview text seeded on the wizard row: none of it may reach the prompt.
const (
	seedIdea     = "SEED-IDEA-a1b2"
	seedQuestion = "SEED-QUESTION-c3d4"
	seedAnswer   = "SEED-ANSWER-e5f6"
	seedSummary  = "SEED-SUMMARY-g7h8"
)

const goodReply = "The weakest point is X.\n```json\n" +
	`{"points":[{"what":"no rollback","evidence":["a.go:1"],"cost":"lost data","change":"add one","confidence":"high","file":"README.md"}],"not_checked":"the web tests"}` +
	"\n```\n"

// stubRunner records each spec and answers with a canned outcome. When gate is
// set it blocks until the gate closes (a late reply).
type stubRunner struct {
	mu    sync.Mutex
	specs []verify.RunSpec
	run   *verify.Run
	err   error
	panic bool
	gate  chan struct{}
	ctxs  []context.Context
}

func (r *stubRunner) Run(ctx context.Context, spec verify.RunSpec) (*verify.Run, error) {
	r.mu.Lock()
	r.specs = append(r.specs, spec)
	r.ctxs = append(r.ctxs, ctx)
	gate := r.gate
	r.mu.Unlock()
	if gate != nil {
		<-gate
	}
	if r.panic {
		panic("runner blew up")
	}
	return r.run, r.err
}

func (r *stubRunner) lastSpec(t *testing.T) verify.RunSpec {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.specs) == 0 {
		t.Fatal("runner never called")
	}
	return r.specs[len(r.specs)-1]
}

type fixture struct {
	db       *sql.DB
	svc      *Service
	runner   *stubRunner
	wg       *sync.WaitGroup
	planDir  string
	root     string
	wizardID int64
}

func newFixture(t *testing.T, r *stubRunner) *fixture {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "critic.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	root := t.TempDir()
	planDir := filepath.Join(root, "specs", "007-widget")
	if err := os.MkdirAll(filepath.Join(planDir, "checklists"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"README.md":                  "# Widget\n\n## In plain words\n\nТекст.\n",
		"spec.md":                    "# Spec\n",
		"checklists/requirements.md": "- [ ] ok\n",
	} {
		if err := os.WriteFile(filepath.Join(planDir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO projects(id, path, slug, first_seen) VALUES(1, ?, 'p', '2026-01-01T00:00:00Z')`, root); err != nil {
		t.Fatal(err)
	}
	res, err := db.Exec(`INSERT INTO planning_sessions(project_id, session_uuid, status, idea, running_plan, current_question, plan_dir, created_at, updated_at)
		VALUES(1, 'planner-uuid', 'awaiting_review', ?, ?, ?, 'specs/007-widget', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
		seedIdea, `{"summary":"`+seedSummary+`"}`, `{"question":"`+seedQuestion+`"}`)
	if err != nil {
		t.Fatal(err)
	}
	wid, _ := res.LastInsertId()
	if _, err := db.Exec(`INSERT INTO planning_turns(planning_session_id, seq, question, answer, created_at)
		VALUES(?, 1, ?, ?, '2026-01-01T00:00:00Z')`, wid, `{"question":"`+seedQuestion+`"}`, `{"otherText":"`+seedAnswer+`"}`); err != nil {
		t.Fatal(err)
	}
	wg := &sync.WaitGroup{}
	n := 0
	svc := &Service{
		DB:         db,
		Run:        r,
		UUID:       func() string { n++; return "critic-uuid-" + string(rune('0'+n)) },
		Go:         func(fn func()) { wg.Add(1); go func() { defer wg.Done(); fn() }() },
		Now:        func() time.Time { return time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC) },
		DaemonPort: 7777,
	}
	return &fixture{db: db, svc: svc, runner: r, wg: wg, planDir: planDir, root: root, wizardID: wid}
}

func (f *fixture) latest(t *testing.T) *View {
	t.Helper()
	v, err := f.svc.Latest(f.wizardID)
	if err != nil {
		t.Fatalf("Latest: %v", err)
	}
	if v == nil {
		t.Fatal("Latest returned no critique")
	}
	return v
}

func (f *fixture) count(t *testing.T) int {
	t.Helper()
	var n int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM planning_critiques WHERE wizard_id = ?`, f.wizardID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// SC-2: a new read-only session whose prompt holds nothing of the interview.
func TestRunSpecReadOnly(t *testing.T) {
	r := &stubRunner{run: &verify.Run{Output: goodReply}}
	f := newFixture(t, r)
	if _, err := f.svc.Start(f.wizardID); err != nil {
		t.Fatalf("Start: %v", err)
	}
	f.wg.Wait()
	spec := r.lastSpec(t)

	if want := []string{"Read", "Grep", "Glob"}; !slices.Equal(spec.AllowedTools, want) {
		t.Errorf("AllowedTools = %v, want %v", spec.AllowedTools, want)
	}
	if !slices.Contains(spec.DisallowedTools, "Bash") {
		t.Errorf("DisallowedTools = %v, want Bash denied", spec.DisallowedTools)
	}
	for _, p := range verify.DaemonDenyPatterns(7777) {
		if !slices.Contains(spec.DisallowedTools, p) {
			t.Errorf("DisallowedTools lacks daemon rule %q", p)
		}
	}
	if spec.Resume {
		t.Error("Resume = true, want a new session")
	}
	if spec.SessionUUID == "" || spec.SessionUUID == "planner-uuid" {
		t.Errorf("SessionUUID = %q, want a fresh uuid", spec.SessionUUID)
	}
	if spec.PermissionEnv != verify.ReviewPermEnv {
		t.Errorf("PermissionEnv = %q", spec.PermissionEnv)
	}
	if spec.Model != verify.DefaultModel {
		t.Errorf("Model = %q", spec.Model)
	}
	if spec.Cwd != f.root {
		t.Errorf("Cwd = %q, want the project path %q", spec.Cwd, f.root)
	}
	if spec.Timeout != 10*time.Minute {
		t.Errorf("Timeout = %v, want 10m", spec.Timeout)
	}
	if spec.Writable {
		t.Error("Writable = true")
	}
	for _, s := range []string{seedIdea, seedQuestion, seedAnswer, seedSummary} {
		if strings.Contains(spec.Prompt, s) {
			t.Errorf("prompt leaks interview text %q", s)
		}
	}
	if !strings.Contains(spec.Prompt, f.planDir) {
		t.Errorf("prompt does not name the plan dir %q", f.planDir)
	}
}

// SC-3: every way a run ends leaves one honest row.
func TestOutcomes(t *testing.T) {
	t.Run("done", func(t *testing.T) {
		f := newFixture(t, &stubRunner{run: &verify.Run{Output: goodReply}})
		row, err := f.svc.Start(f.wizardID)
		if err != nil {
			t.Fatal(err)
		}
		if row.Status != StatusRunning || row.SessionUUID == "" {
			t.Errorf("start row = %+v", row)
		}
		f.wg.Wait()
		v := f.latest(t)
		if v.Status != StatusDone {
			t.Fatalf("status = %q (%s)", v.Status, v.Detail)
		}
		if len(v.Points) != 1 || v.Points[0].What != "no rollback" || v.NotChecked != "the web tests" {
			t.Errorf("critique = %+v", v.Row)
		}
		if v.FinishedAt == "" || v.PlanHash == "" || v.Stale {
			t.Errorf("finished=%q hash=%q stale=%v", v.FinishedAt, v.PlanHash, v.Stale)
		}
		if len(v.Taken) != 0 {
			t.Errorf("taken = %v, want empty", v.Taken)
		}
	})

	failed := func(t *testing.T, r *stubRunner, detail string) *View {
		t.Helper()
		f := newFixture(t, r)
		if _, err := f.svc.Start(f.wizardID); err != nil {
			t.Fatal(err)
		}
		f.wg.Wait()
		v := f.latest(t)
		if v.Status != StatusFailed {
			t.Fatalf("status = %q, want failed", v.Status)
		}
		if !strings.Contains(v.Detail, detail) {
			t.Errorf("detail = %q, want it to mention %q", v.Detail, detail)
		}
		if v.FinishedAt == "" {
			t.Error("finished_at not set")
		}
		return v
	}

	t.Run("unreadable reply", func(t *testing.T) {
		v := failed(t, &stubRunner{run: &verify.Run{Output: "no block here"}}, "unreadable")
		if v.RawReply != "no block here" {
			t.Errorf("raw_reply = %q, want the reply kept", v.RawReply)
		}
	})
	t.Run("timeout", func(t *testing.T) {
		failed(t, &stubRunner{run: &verify.Run{TimedOut: true, ExitCode: -1}}, "timed out")
	})
	t.Run("non-zero exit", func(t *testing.T) {
		failed(t, &stubRunner{run: &verify.Run{ExitCode: 3, Stderr: "boom"}}, "exited 3")
	})
	t.Run("runner error", func(t *testing.T) {
		failed(t, &stubRunner{err: errors.New("no claude on PATH")}, "no claude on PATH")
	})
	t.Run("panic", func(t *testing.T) {
		failed(t, &stubRunner{panic: true}, "panic")
	})

	t.Run("cancel before a late reply", func(t *testing.T) {
		r := &stubRunner{run: &verify.Run{Output: goodReply}, gate: make(chan struct{})}
		f := newFixture(t, r)
		if _, err := f.svc.Start(f.wizardID); err != nil {
			t.Fatal(err)
		}
		waitCalled(t, r)
		if !f.svc.Cancel(f.wizardID) {
			t.Error("Cancel reported nothing to cancel")
		}
		r.mu.Lock()
		ctx := r.ctxs[0]
		r.mu.Unlock()
		if ctx.Err() == nil {
			t.Error("the run's context was not cancelled")
		}
		close(r.gate)
		f.wg.Wait()
		v := f.latest(t)
		if v.Status != StatusCancelled {
			t.Errorf("status = %q, want cancelled to survive the late reply", v.Status)
		}
		if len(v.Points) != 0 {
			t.Errorf("points written over a cancelled critique: %+v", v.Points)
		}
		if f.svc.Cancel(f.wizardID) {
			t.Error("a second Cancel reported something cancelled")
		}
	})

	t.Run("interrupted by a restart", func(t *testing.T) {
		r := &stubRunner{run: &verify.Run{Output: goodReply}, gate: make(chan struct{})}
		f := newFixture(t, r)
		if _, err := f.svc.Start(f.wizardID); err != nil {
			t.Fatal(err)
		}
		waitCalled(t, r)
		n, err := f.svc.FailInterrupted()
		if err != nil || n != 1 {
			t.Fatalf("FailInterrupted = (%d, %v), want 1", n, err)
		}
		close(r.gate)
		f.wg.Wait()
		if v := f.latest(t); v.Status != StatusFailed || !strings.Contains(v.Detail, "restart") {
			t.Errorf("row = %+v", v.Row)
		}
	})
}

func waitCalled(t *testing.T, r *stubRunner) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		r.mu.Lock()
		n := len(r.specs)
		r.mu.Unlock()
		if n > 0 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("runner was never called")
}

// SC-7: a critique whose plan files changed after it started reads as stale.
func TestStale(t *testing.T) {
	cases := map[string]func(t *testing.T, dir string){
		"edit": func(t *testing.T, dir string) {
			if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# changed\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		},
		"add": func(t *testing.T, dir string) {
			if err := os.WriteFile(filepath.Join(dir, "phase-1-x.md"), []byte("# p1\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		},
		"delete": func(t *testing.T, dir string) {
			if err := os.Remove(filepath.Join(dir, "checklists", "requirements.md")); err != nil {
				t.Fatal(err)
			}
		},
		"dir gone": func(t *testing.T, dir string) {
			if err := os.RemoveAll(dir); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, &stubRunner{run: &verify.Run{Output: goodReply}})
			if _, err := f.svc.Start(f.wizardID); err != nil {
				t.Fatal(err)
			}
			f.wg.Wait()
			if v := f.latest(t); v.Stale {
				t.Fatal("stale before any change")
			}
			change(t, f.planDir)
			if v := f.latest(t); !v.Stale {
				t.Error("not stale after the change")
			}
		})
	}
}

// One critic at a time per wizard, enforced by the database.
func TestSecondStartRefused(t *testing.T) {
	r := &stubRunner{run: &verify.Run{Output: goodReply}, gate: make(chan struct{})}
	f := newFixture(t, r)
	if _, err := f.svc.Start(f.wizardID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Start(f.wizardID); !errors.Is(err, ErrRunning) {
		t.Errorf("second Start err = %v, want ErrRunning", err)
	}
	if n := f.count(t); n != 1 {
		t.Errorf("rows = %d, want 1", n)
	}
	// The database rule holds without the service, too.
	if _, err := f.db.Exec(`INSERT INTO planning_critiques(wizard_id, session_uuid, status, plan_hash, created_at)
		VALUES(?, 'x', 'running', '', '2026-01-01T00:00:00Z')`, f.wizardID); err == nil {
		t.Error("the database accepted a second running critique")
	}
	close(r.gate)
	f.wg.Wait()
	// Once the first is done a new one may start.
	r.mu.Lock()
	r.gate = nil
	r.mu.Unlock()
	if _, err := f.svc.Start(f.wizardID); err != nil {
		t.Errorf("Start after the first finished: %v", err)
	}
	f.wg.Wait()
	if n := f.count(t); n != 2 {
		t.Errorf("rows = %d, want 2", n)
	}
}

// Start refuses a wizard that does not exist or has no plan dir yet.
func TestStartRefusesWithoutPlan(t *testing.T) {
	f := newFixture(t, &stubRunner{run: &verify.Run{Output: goodReply}})
	if _, err := f.svc.Start(999); !errors.Is(err, ErrWizardNotFound) {
		t.Errorf("missing wizard err = %v", err)
	}
	if _, err := f.db.Exec(`UPDATE planning_sessions SET plan_dir = NULL WHERE id = ?`, f.wizardID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Start(f.wizardID); !errors.Is(err, ErrNoPlanDir) {
		t.Errorf("no plan dir err = %v", err)
	}
	if v, err := f.svc.Latest(f.wizardID); err != nil || v != nil {
		t.Errorf("Latest = (%v, %v), want none", v, err)
	}
}

// Taken numbers are recorded once and read back in order.
func TestMarkTaken(t *testing.T) {
	f := newFixture(t, &stubRunner{run: &verify.Run{Output: goodReply}})
	row, err := f.svc.Start(f.wizardID)
	if err != nil {
		t.Fatal(err)
	}
	f.wg.Wait()
	if err := MarkTaken(f.db, row.ID, []int{3, 1, 3}); err != nil {
		t.Fatal(err)
	}
	if got := f.latest(t).Taken; !slices.Equal(got, []int{1, 3}) {
		t.Errorf("taken = %v, want [1 3]", got)
	}
}
