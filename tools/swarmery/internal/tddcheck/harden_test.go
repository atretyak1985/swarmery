package tddcheck

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// ── D-1: targeted commands ───────────────────────────────────────────────────

// `{dirs}` and `{files}` turn a suite's command into "the tests this phase
// wrote": the red commit's files of that suite, relative to the suite's cwd.
// Without them a suite runs the whole repository, and any test that fails for a
// reason of its own makes `red` vacuous and `green` unreachable.
func TestExpandCommandPlaceholders(t *testing.T) {
	cases := []struct {
		name, cmd, cwd string
		files          []string
		want           string
	}{
		{
			name: "dirs are unique package paths relative to cwd",
			cmd:  "go test -count=1 {dirs}", cwd: "tools/swarmery",
			files: []string{
				"tools/swarmery/internal/b/x_test.go",
				"tools/swarmery/internal/a/a_test.go",
				"tools/swarmery/internal/a/b_test.go",
			},
			want: "go test -count=1 ./internal/b ./internal/a",
		},
		{
			name: "files are relative to cwd and quoted when they hold a space",
			cmd:  "npm test -- {files}", cwd: "web",
			files: []string{"web/src/a b.test.ts", "web/src/c.test.ts"},
			want:  `npm test -- "src/a b.test.ts" src/c.test.ts`,
		},
		{
			name: "a file at the cwd root is the dot package",
			cmd:  "go test {dirs}", cwd: "",
			files: []string{"x_test.go"},
			want:  "go test .",
		},
		{
			name: "a command without placeholders is left alone",
			cmd:  "make test", cwd: "tools/swarmery",
			files: []string{"tools/swarmery/internal/a/a_test.go"},
			want:  "make test",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ExpandCommand(c.cmd, c.cwd, c.files); got != c.want {
				t.Fatalf("ExpandCommand(%q) = %q, want %q", c.cmd, got, c.want)
			}
		})
	}
}

// The expanded command must survive SplitArgs as the same argv: a quoted path
// stays one argument.
func TestExpandCommandRoundTripsThroughSplitArgs(t *testing.T) {
	got, err := SplitArgs(ExpandCommand("vitest run {files}", "", []string{"src/a b.test.ts", "src/c.test.ts"}))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"vitest", "run", "src/a b.test.ts", "src/c.test.ts"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("argv = %q, want %q", got, want)
	}
}

// commandRecorder is an Exec that records the command each call received and
// answers per stage (red/green, read off the fixture's GREEN marker) and per
// command prefix.
type commandRecorder struct {
	commands []string
	exit     func(cmd, stage string) (string, int)
}

func (r *commandRecorder) exec(_ context.Context, dir string, s Suite, _ time.Duration) (string, int) {
	stage := "red"
	for d, i := dir, 0; i < 6; d, i = filepath.Dir(d), i+1 {
		if _, err := os.Stat(filepath.Join(d, "GREEN")); err == nil {
			stage = "green"
			break
		}
	}
	r.commands = append(r.commands, stage+": "+s.Command)
	return r.exit(s.Command, stage)
}

// The runner hands the suite the expanded command, at both checkouts.
func TestCheckRunsTheExpandedCommand(t *testing.T) {
	f := newFixture(t)
	write(t, f.root, "internal/app/app_test.go", "package app\n")
	commitAll(t, f.root, "failing tests")
	write(t, f.root, "GREEN", "")
	commitAll(t, f.root, "make them pass")

	rec := &commandRecorder{exit: func(_, stage string) (string, int) {
		if stage == "red" {
			return "FAIL", 1
		}
		return "ok", 0
	}}
	r := &Runner{Git: worktree.ExecGit{}, Exec: rec.exec, TmpRoot: t.TempDir()}
	suite := Suite{Name: "go", Globs: []string{"**/*_test.go"}, Command: "go test -count=1 {dirs}"}
	v := r.Check(context.Background(), Request{RepoRoot: f.root, Base: f.base, Head: "run", Suites: []Suite{suite}})
	if !v.Pass {
		t.Fatalf("verdict = %+v, want pass", v)
	}
	want := []string{"red: go test -count=1 ./internal/app", "green: go test -count=1 ./internal/app"}
	if !reflect.DeepEqual(rec.commands, want) {
		t.Fatalf("commands = %q, want %q", rec.commands, want)
	}
}

// ── D-2: a suite that did not run is not evidence ────────────────────────────

func redOnlyFixture(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	write(t, f.root, "internal/app/app_test.go", "package app\n")
	commitAll(t, f.root, "failing tests")
	write(t, f.root, "GREEN", "")
	commitAll(t, f.root, "make them pass")
	return f
}

func checkWith(t *testing.T, f *fixture, suite Suite, exit func(cmd, stage string) (string, int)) (Verdict, *commandRecorder) {
	t.Helper()
	rec := &commandRecorder{exit: exit}
	r := &Runner{Git: worktree.ExecGit{}, Exec: rec.exec, TmpRoot: t.TempDir()}
	return r.Check(context.Background(), Request{RepoRoot: f.root, Base: f.base, Head: "run", Suites: []Suite{suite}}), rec
}

// `npm test` in a checkout without node_modules exits 127 ("not found"). That
// is the suite never reaching the tests, so it must not count as the red the
// phase owes — it is a check that could not run.
func TestCheckNotFoundAtRedIsAnErrorNotARedPass(t *testing.T) {
	v, _ := checkWith(t, redOnlyFixture(t), goSuite(), func(_, stage string) (string, int) {
		if stage == "red" {
			return "sh: vitest: command not found", 127
		}
		return "ok", 0
	})
	if v.Pass || v.Verdict != VerdictError || v.Class != ClassBlocked {
		t.Fatalf("verdict = %+v, want error/blocked", v)
	}
	if !strings.Contains(v.Reason, "could not run") {
		t.Fatalf("reason = %q, want it to say the suite could not run", v.Reason)
	}
	if !strings.Contains(v.Output, "command not found") {
		t.Fatalf("output = %q, want the suite's own words", v.Output)
	}
}

// The same at the tip: a fix round cannot write its way out of a missing tool,
// so it must not be sent one.
func TestCheckNotFoundAtGreenIsAnErrorNotFixable(t *testing.T) {
	v, _ := checkWith(t, redOnlyFixture(t), goSuite(), func(_, stage string) (string, int) {
		if stage == "red" {
			return "FAIL", 1
		}
		return "sh: vitest: command not found", 127
	})
	if v.Pass || v.Verdict != VerdictError || v.Class != ClassBlocked {
		t.Fatalf("verdict = %+v, want error/blocked", v)
	}
}

// A suite that ran out of time at the first commit proved nothing about the
// tests either.
func TestCheckTimeoutAtRedIsAnError(t *testing.T) {
	v, _ := checkWith(t, redOnlyFixture(t), goSuite(), func(_, stage string) (string, int) {
		if stage == "red" {
			return "timeout after 1s", 124
		}
		return "ok", 0
	})
	if v.Pass || v.Verdict != VerdictError || v.Class != ClassBlocked {
		t.Fatalf("verdict = %+v, want error/blocked", v)
	}
}

// ExecCommand reports a command that could not start the way a shell does.
func TestExecCommandUnstartableIs127(t *testing.T) {
	_, exit := ExecCommand(context.Background(), t.TempDir(), Suite{Command: "swarmery-no-such-binary"}, 10*time.Second)
	if exit != ExitNotFound {
		t.Fatalf("exit = %d, want %d", exit, ExitNotFound)
	}
}

// ── D-3: setup ────────────────────────────────────────────────────────────────

// A suite's setup runs in the checkout before its command, at both checkouts.
func TestCheckRunsSetupBeforeTheCommand(t *testing.T) {
	suite := goSuite()
	suite.Setup = "npm ci"
	v, rec := checkWith(t, redOnlyFixture(t), suite, func(cmd, stage string) (string, int) {
		if cmd == "npm ci" || stage == "green" {
			return "ok", 0
		}
		return "FAIL", 1
	})
	if !v.Pass {
		t.Fatalf("verdict = %+v, want pass", v)
	}
	want := []string{"red: npm ci", "red: " + suite.Command, "green: npm ci", "green: " + suite.Command}
	if !reflect.DeepEqual(rec.commands, want) {
		t.Fatalf("commands = %q, want %q", rec.commands, want)
	}
}

// A failed setup is the check not reaching the tests: an error naming the
// setup, and the suite command is never run (its failure would read as red).
func TestCheckFailedSetupIsAnError(t *testing.T) {
	suite := goSuite()
	suite.Setup = "npm ci"
	v, rec := checkWith(t, redOnlyFixture(t), suite, func(cmd, _ string) (string, int) {
		if cmd == "npm ci" {
			return "npm ERR! network", 1
		}
		return "FAIL", 1
	})
	if v.Pass || v.Verdict != VerdictError || v.Class != ClassBlocked {
		t.Fatalf("verdict = %+v, want error/blocked", v)
	}
	if !strings.Contains(v.Reason, "setup") {
		t.Fatalf("reason = %q, want it to name the setup", v.Reason)
	}
	if !reflect.DeepEqual(rec.commands, []string{"red: npm ci"}) {
		t.Fatalf("commands = %q, want the setup only", rec.commands)
	}
}

// ── D-4: environment ──────────────────────────────────────────────────────────

// The daemon's own settings do not belong in a project's test run: the live
// daemon carries SWARMERY_ROUTE_* and friends, and a suite that reads them
// fails for a reason that is the daemon's, not the phase's.
func TestSuiteEnvDropsTheDaemonsOwnVariables(t *testing.T) {
	got := SuiteEnv([]string{"PATH=/bin", "SWARMERY_ROUTE_POLICY=x", "HOME=/h", "SWARMERY_TEST_WORKERS=3", "CI=0"})
	want := []string{"PATH=/bin", "HOME=/h", "CI=1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("SuiteEnv = %q, want %q", got, want)
	}
}

// ExecCommandEnv runs the suite in exactly the env it is handed.
func TestExecCommandEnvUsesTheGivenEnv(t *testing.T) {
	env := append(SuiteEnv(os.Environ()), "TDD_PROBE=yes")
	run := ExecCommandEnv(env)
	if out, exit := run(context.Background(), t.TempDir(), Suite{Command: `sh -c 'test "$TDD_PROBE" = yes'`}, 10*time.Second); exit != 0 {
		t.Fatalf("exit = %d (%q), want the probe variable to reach the suite", exit, out)
	}
	t.Setenv("SWARMERY_ROUTE_POLICY", "leak")
	run = ExecCommandEnv(nil)
	if out, exit := run(context.Background(), t.TempDir(), Suite{Command: `sh -c 'test -z "$SWARMERY_ROUTE_POLICY"'`}, 10*time.Second); exit != 0 {
		t.Fatalf("exit = %d (%q), want the default env scrubbed of SWARMERY_*", exit, out)
	}
	if slices.Contains(SuiteEnv(os.Environ()), "SWARMERY_ROUTE_POLICY=leak") {
		t.Fatal("SuiteEnv kept a SWARMERY_ variable")
	}
}
