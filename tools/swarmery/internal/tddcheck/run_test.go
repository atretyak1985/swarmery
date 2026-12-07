package tddcheck

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// ── the fixture repo ────────────────────────────────────────────────────────

// git runs one git command in dir with a hermetic environment: no global or
// system config, a fixed identity, and no hooks (the real runner passes the
// same -c core.hooksPath=/dev/null, because a temp worktree inherits them).
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, dir, rel, body string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func commitAll(t *testing.T, dir, msg string) string {
	t.Helper()
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", msg)
	return git(t, dir, "rev-parse", "HEAD")
}

// fixture is a repo with a base commit on `main` and a `run` branch for the
// phase's own commits.
type fixture struct {
	root string
	base string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	root := t.TempDir()
	git(t, root, "init", "-q", "-b", "main")
	write(t, root, "README.md", "fixture\n")
	write(t, root, "internal/app/app.go", "package app\n")
	base := commitAll(t, root, "base")
	git(t, root, "checkout", "-q", "-b", "run")
	return &fixture{root: root, base: base}
}

// ── the recording runner ────────────────────────────────────────────────────

// recorder is the Exec seam as the tests use it: it records every call and
// answers from a per-(suite, commit) table of exit codes.
type recorder struct {
	exits map[string]int // "<suite>@<short commit>" → exit code
	calls []SuiteRun
}

func (r *recorder) exec(_ context.Context, dir string, s Suite, _ time.Duration) (string, int) {
	// Exec is not handed the commit (it does not need it), so the stage is read
	// off the fixture's own marker: every "green" commit adds a GREEN file at the
	// worktree root. dir may be a suite's cwd below that root, so the lookup walks
	// up — bounded, because a worktree root is never more than a few levels above
	// a declared cwd.
	stage := "red"
	for d, i := dir, 0; i < 6; d, i = filepath.Dir(d), i+1 {
		if _, err := os.Stat(filepath.Join(d, "GREEN")); err == nil {
			stage = "green"
			break
		}
	}
	exit := r.exits[s.Name+"@"+stage]
	r.calls = append(r.calls, SuiteRun{Suite: s.Name, Dir: dir, Exit: exit})
	return s.Name + " at " + stage, exit
}

func newRunner(t *testing.T, rec *recorder) *Runner {
	t.Helper()
	return &Runner{
		Git:     worktree.ExecGit{},
		Exec:    rec.exec,
		TmpRoot: t.TempDir(),
	}
}

// suiteNames is the call log's suite column, in call order.
func suiteNames(calls []SuiteRun) []string {
	var out []string
	for _, c := range calls {
		out = append(out, c.Suite)
	}
	return out
}

// ── the verdicts ────────────────────────────────────────────────────────────

// A first commit carrying a non-test file cannot be made test-first by any
// later edit, so the class is history and the offending paths are named.
func TestCheckMixedFirstCommitIsHistoryTestsOnly(t *testing.T) {
	f := newFixture(t)
	write(t, f.root, "internal/app/app_test.go", "package app\n")
	write(t, f.root, "internal/app/app.go", "package app // changed\n")
	commitAll(t, f.root, "tests and code together")

	rec := &recorder{}
	v := newRunner(t, rec).Check(context.Background(), Request{
		RepoRoot: f.root, Base: f.base, Head: "run", Suites: []Suite{goSuite()},
	})
	if v.Pass || v.Class != ClassHistory || v.Check != CheckTestsOnly {
		t.Fatalf("verdict = %+v, want history/tests-only", v)
	}
	if !reflect.DeepEqual(v.Files, []string{"internal/app/app.go"}) {
		t.Fatalf("Files = %v, want the non-test path", v.Files)
	}
	if len(rec.calls) != 0 {
		t.Fatalf("a tests-only failure must not run a suite, ran %v", suiteNames(rec.calls))
	}
}

// A run with no commits at all has no red commit to judge, which is a history
// failure and never a pass.
func TestCheckNoCommitsIsHistoryTestsOnly(t *testing.T) {
	f := newFixture(t)
	rec := &recorder{}
	v := newRunner(t, rec).Check(context.Background(), Request{
		RepoRoot: f.root, Base: f.base, Head: "run", Suites: []Suite{goSuite()},
	})
	if v.Pass || v.Class != ClassHistory || v.Check != CheckTestsOnly {
		t.Fatalf("verdict = %+v, want history/tests-only", v)
	}
}

// Tests that already pass at the red commit never failed for the right reason,
// so the history is not test-first.
func TestCheckTestsPassingAtRedIsHistoryRed(t *testing.T) {
	f := newFixture(t)
	write(t, f.root, "internal/app/app_test.go", "package app\n")
	red := commitAll(t, f.root, "failing tests")
	write(t, f.root, "GREEN", "")
	commitAll(t, f.root, "make them pass")

	rec := &recorder{exits: map[string]int{"go@red": 0, "go@green": 0}}
	v := newRunner(t, rec).Check(context.Background(), Request{
		RepoRoot: f.root, Base: f.base, Head: "run", Suites: []Suite{goSuite()},
	})
	if v.Pass || v.Class != ClassHistory || v.Check != CheckRed {
		t.Fatalf("verdict = %+v, want history/red", v)
	}
	if v.Commit != red {
		t.Fatalf("Commit = %q, want the red commit %q", v.Commit, red)
	}
	if v.Output == "" {
		t.Fatal("a failed check must carry the command's output")
	}
	if got := suiteNames(rec.calls); !reflect.DeepEqual(got, []string{"go"}) {
		t.Fatalf("calls = %v, want the red run only", got)
	}
}

// Tests still failing at the branch tip are a fixable state: write the code.
func TestCheckHeadStillRedIsFixableGreen(t *testing.T) {
	f := newFixture(t)
	write(t, f.root, "internal/app/app_test.go", "package app\n")
	commitAll(t, f.root, "failing tests")
	write(t, f.root, "GREEN", "")
	head := commitAll(t, f.root, "a half-written fix")

	rec := &recorder{exits: map[string]int{"go@red": 1, "go@green": 2}}
	v := newRunner(t, rec).Check(context.Background(), Request{
		RepoRoot: f.root, Base: f.base, Head: "run", Suites: []Suite{goSuite()},
	})
	if v.Pass || v.Class != ClassFixable || v.Check != CheckGreen {
		t.Fatalf("verdict = %+v, want fixable/green", v)
	}
	if v.Commit != head {
		t.Fatalf("Commit = %q, want the head commit %q", v.Commit, head)
	}
	if got := suiteNames(rec.calls); !reflect.DeepEqual(got, []string{"go", "go"}) {
		t.Fatalf("calls = %v, want the red run then the head run", got)
	}
}

// Editing a red-commit test after the fact is the move the whole check exists to
// refuse: the test was bent to the code.
func TestCheckFrozenTestChangedIsFixableFrozen(t *testing.T) {
	f := newFixture(t)
	write(t, f.root, "internal/app/app_test.go", "package app // v1\n")
	red := commitAll(t, f.root, "failing tests")
	write(t, f.root, "GREEN", "")
	write(t, f.root, "internal/app/app_test.go", "package app // v2, softened\n")
	commitAll(t, f.root, "fix plus a softened test")

	rec := &recorder{exits: map[string]int{"go@red": 1, "go@green": 0}}
	v := newRunner(t, rec).Check(context.Background(), Request{
		RepoRoot: f.root, Base: f.base, Head: "run", Suites: []Suite{goSuite()},
	})
	if v.Pass || v.Class != ClassFixable || v.Check != CheckFrozen {
		t.Fatalf("verdict = %+v, want fixable/frozen", v)
	}
	if !reflect.DeepEqual(v.Files, []string{"internal/app/app_test.go"}) {
		t.Fatalf("Files = %v, want the edited test", v.Files)
	}
	if v.Commit != red {
		t.Fatalf("Commit = %q, want the red commit %q", v.Commit, red)
	}
}

// Deleting a red-commit test is the same move with the evidence removed.
func TestCheckFrozenTestDeletedIsFixableFrozen(t *testing.T) {
	f := newFixture(t)
	write(t, f.root, "internal/app/app_test.go", "package app // v1\n")
	commitAll(t, f.root, "failing tests")
	if err := os.Remove(filepath.Join(f.root, "internal/app/app_test.go")); err != nil {
		t.Fatal(err)
	}
	write(t, f.root, "GREEN", "")
	commitAll(t, f.root, "delete the test instead")

	rec := &recorder{exits: map[string]int{"go@red": 1, "go@green": 0}}
	v := newRunner(t, rec).Check(context.Background(), Request{
		RepoRoot: f.root, Base: f.base, Head: "run", Suites: []Suite{goSuite()},
	})
	if v.Pass || v.Check != CheckFrozen {
		t.Fatalf("verdict = %+v, want fixable/frozen", v)
	}
}

// A path the doc released with `**TDD allow:**` may change, and the whole check
// then passes.
func TestCheckAllowedPathChangedPasses(t *testing.T) {
	f := newFixture(t)
	write(t, f.root, "internal/app/app_test.go", "package app // v1\n")
	commitAll(t, f.root, "failing tests")
	write(t, f.root, "GREEN", "")
	write(t, f.root, "internal/app/app_test.go", "package app // v2, compile fix\n")
	commitAll(t, f.root, "fix plus the allowed test edit")

	rec := &recorder{exits: map[string]int{"go@red": 1, "go@green": 0}}
	v := newRunner(t, rec).Check(context.Background(), Request{
		RepoRoot: f.root, Base: f.base, Head: "run",
		Suites:   []Suite{goSuite()},
		Allow:    []string{"internal/app/app_test.go"},
	})
	if !v.Pass || v.Verdict != VerdictPass {
		t.Fatalf("verdict = %+v, want pass", v)
	}
	if v.Class != "" || v.Check != "" {
		t.Fatalf("a pass carries no failed check: %+v", v)
	}
}

// A project that configures no suites is not checked at all — the gate must read
// that as "nothing to prove", never as a failure (SC-7).
func TestCheckWithoutSuitesIsNotApplicable(t *testing.T) {
	f := newFixture(t)
	write(t, f.root, "internal/app/app_test.go", "package app\n")
	commitAll(t, f.root, "tests")

	rec := &recorder{}
	v := newRunner(t, rec).Check(context.Background(), Request{
		RepoRoot: f.root, Base: f.base, Head: "run",
	})
	if v.Verdict != VerdictNotApplicable || !v.Pass {
		t.Fatalf("verdict = %+v, want a passing not-applicable", v)
	}
	if len(rec.calls) != 0 {
		t.Fatalf("nothing to check must run nothing, ran %v", suiteNames(rec.calls))
	}
}

// Only the suites the red commit actually touched are run: a Go suite the commit
// never touched costs nothing.
func TestCheckRunsOnlyTheTouchedSuite(t *testing.T) {
	f := newFixture(t)
	write(t, f.root, "web/src/widget.test.tsx", "// red\n")
	commitAll(t, f.root, "failing web test")
	write(t, f.root, "GREEN", "")
	write(t, f.root, "web/src/widget.tsx", "// the widget\n")
	commitAll(t, f.root, "the widget")

	rec := &recorder{exits: map[string]int{"web@red": 1, "web@green": 0}}
	v := newRunner(t, rec).Check(context.Background(), Request{
		RepoRoot: f.root, Base: f.base, Head: "run",
		Suites: []Suite{goSuite(), webSuite()},
	})
	if !v.Pass {
		t.Fatalf("verdict = %+v, want pass", v)
	}
	if got := suiteNames(rec.calls); !reflect.DeepEqual(got, []string{"web", "web"}) {
		t.Fatalf("calls = %v, want the web suite twice and the go suite never", got)
	}
}

// Every suite command runs inside a temp worktree under the runner's own root —
// never in the project's checkout — and the worktree is gone afterwards.
func TestCheckNeverRunsInTheMainCheckout(t *testing.T) {
	f := newFixture(t)
	write(t, f.root, "web/src/widget.test.tsx", "// red\n")
	commitAll(t, f.root, "failing web test")
	write(t, f.root, "GREEN", "")
	commitAll(t, f.root, "the widget")

	rec := &recorder{exits: map[string]int{"web@red": 1, "web@green": 0}}
	r := newRunner(t, rec)
	// Cwd is joined onto the temp worktree, so the recorded dir proves both.
	suite := webSuite()
	suite.Cwd = "web"
	v := r.Check(context.Background(), Request{
		RepoRoot: f.root, Base: f.base, Head: "run", Suites: []Suite{suite},
	})
	if !v.Pass {
		t.Fatalf("verdict = %+v, want pass", v)
	}
	if len(rec.calls) != 2 {
		t.Fatalf("calls = %v, want two", suiteNames(rec.calls))
	}
	root, err := filepath.EvalSymlinks(r.TmpRoot)
	if err != nil {
		t.Fatal(err)
	}
	sep := string(filepath.Separator)
	for _, c := range rec.calls {
		// The worktree is removed by the time the assertion runs, so the recorded
		// path can no longer be resolved; it is compared against both spellings of
		// the temp root (on macOS /var is a symlink to /private/var, and only the
		// root resolves).
		under := strings.HasPrefix(c.Dir, root+sep) || strings.HasPrefix(c.Dir, r.TmpRoot+sep)
		if !under {
			t.Fatalf("suite ran in %q, which is outside the runner's temp root %q", c.Dir, root)
		}
		if !strings.HasSuffix(filepath.ToSlash(c.Dir), "/web") {
			t.Fatalf("suite ran in %q, which does not honour the suite's cwd", c.Dir)
		}
	}
	// Nothing is left behind: no temp worktree, and git knows of none.
	entries, err := os.ReadDir(r.TmpRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("temp root still holds %d entr(ies) after the check", len(entries))
	}
	if out := git(t, f.root, "worktree", "list"); strings.Count(out, "\n") != 0 {
		t.Fatalf("git still lists a worktree:\n%s", out)
	}
}

// ── the production exec ─────────────────────────────────────────────────────

// The command is argv, not a shell line: quotes group words and nothing is
// expanded by a shell this runner did not start.
func TestExecCommandRunsArgvWithoutAShell(t *testing.T) {
	dir := t.TempDir()
	out, exit := ExecCommand(context.Background(), dir, Suite{Command: `sh -c "exit 3"`}, 10*time.Second)
	if exit != 3 {
		t.Fatalf("exit = %d (output %q), want 3", exit, out)
	}
	if _, exit := ExecCommand(context.Background(), dir, Suite{Command: "sh -c 'echo ok'"}, 10*time.Second); exit != 0 {
		t.Fatalf("exit = %d, want 0", exit)
	}
}

// A suite that outruns its bound is a FAILED run whose output says so, not an
// error that drops the verdict.
func TestExecCommandTimeoutSaysSo(t *testing.T) {
	dir := t.TempDir()
	out, exit := ExecCommand(context.Background(), dir, Suite{Command: "sleep 30"}, 150*time.Millisecond)
	if exit == 0 {
		t.Fatalf("exit = 0, want non-zero for a timed-out suite (output %q)", out)
	}
	if !strings.Contains(out, "timeout after") {
		t.Fatalf("output = %q, want it to carry \"timeout after\"", out)
	}
}

// An unrunnable command is a failed run too, with the reason in the output.
func TestExecCommandUnrunnableIsAFailedRun(t *testing.T) {
	dir := t.TempDir()
	out, exit := ExecCommand(context.Background(), dir, Suite{Command: "swarmery-no-such-binary"}, 10*time.Second)
	if exit == 0 {
		t.Fatalf("exit = 0, want non-zero (output %q)", out)
	}
	if out == "" {
		t.Fatal("an unrunnable command must say why")
	}
	if _, exit := ExecCommand(context.Background(), dir, Suite{Command: "   "}, time.Second); exit == 0 {
		t.Fatal("an empty command must not read as a passing suite")
	}
}

// The output a verdict carries is bounded: a suite that prints a megabyte must
// not put a megabyte on the phase row.
func TestRunOutputIsTailCapped(t *testing.T) {
	long := strings.Repeat("x", OutputTailBytes+4096)
	got := tailBytes(long, OutputTailBytes)
	if len(got) != OutputTailBytes {
		t.Fatalf("len = %d, want %d", len(got), OutputTailBytes)
	}
	if !strings.HasSuffix(long, got) {
		t.Fatal("the cap must keep the TAIL of the output, which is where a failure is")
	}
}
