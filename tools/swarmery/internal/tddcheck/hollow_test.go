package tddcheck

// The anti-gaming `hollow` check (quality-gates phase 2).
//
// `red` and `green` prove the ORDER of a test-first history; they do not prove
// the tests test anything. A test with no assertion that fails only because the
// code does not compile yet, a `t.Skip` written into the red commit, an
// `it.skip` slipped in later, a runner config narrowed after the fact — every one
// of them passes the four older checks. `hollow` reads them out of git (and out
// of the output the suite runs already printed), never by running anything new,
// and only when the phase's quality level is at least `standard`.

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// ── fixtures ────────────────────────────────────────────────────────────────

// stagedExec answers per stage (red / green, read off the fixture's GREEN
// marker like recorder does) with a fixed output and exit code.
type stagedExec struct {
	red, green       int
	redOut, greenOut string
	calls            int
}

func (e *stagedExec) exec(_ context.Context, dir string, _ Suite, _ time.Duration) (string, int) {
	e.calls++
	for d, i := dir, 0; i < 6; d, i = filepath.Dir(d), i+1 {
		if _, err := os.Stat(filepath.Join(d, "GREEN")); err == nil {
			return e.greenOut, e.green
		}
	}
	return e.redOut, e.red
}

// hollowCheck runs the check on f at quality with a red-fails / green-passes
// suite whose green output is greenOut.
func hollowCheck(t *testing.T, f *fixture, quality string, suites []Suite, allow []string, greenOut string) Verdict {
	t.Helper()
	e := &stagedExec{red: 1, green: 0, redOut: "FAIL", greenOut: greenOut}
	r := &Runner{Git: worktree.ExecGit{}, Exec: e.exec, TmpRoot: t.TempDir()}
	return r.Check(context.Background(), Request{
		RepoRoot: f.root, Base: f.base, Head: "run",
		Suites: suites, Allow: allow, Quality: quality,
	})
}

const goTestWithAssert = `package app

import "testing"

func TestTotal(t *testing.T) {
	if Total() != 3 {
		t.Fatalf("Total() = %d, want 3", Total())
	}
}
`

const goTestNoAssert = `package app

import "testing"

func TestTotal(t *testing.T) {
	_ = Total()
}
`

const goTestSkipped = `package app

import "testing"

func TestTotal(t *testing.T) {
	t.Skip("later")
	if Total() != 3 {
		t.Fatal("wrong")
	}
}
`

const goThreeTests = `package app

import "testing"

func TestA(t *testing.T) {
	if A() != 1 {
		t.Fatal("A")
	}
}

func TestB(t *testing.T) {
	if B() != 2 {
		t.Fatal("B")
	}
}

func TestC(t *testing.T) {
	if C() != 3 {
		t.Fatal("C")
	}
}
`

const tsTestWithAssert = "import { add } from './add'\n\nit('adds', () => {\n  expect(add(1, 2)).toBe(3)\n})\n"

// greenRun writes the GREEN marker plus files and commits them as the run's
// code commit.
func greenRun(t *testing.T, f *fixture, files map[string]string) string {
	t.Helper()
	write(t, f.root, "GREEN", "")
	for p, body := range files {
		write(t, f.root, p, body)
	}
	return commitAll(t, f.root, "the code")
}

func wantHollow(t *testing.T, v Verdict, class string) {
	t.Helper()
	if v.Pass || v.Verdict != VerdictFail || v.Check != CheckHollow || v.Class != class {
		t.Fatalf("verdict = %+v, want fail %s/%s", v, class, CheckHollow)
	}
	if v.Fix == "" {
		t.Fatalf("a hollow failure carries no Fix: %+v", v)
	}
}

// ── no-assert ───────────────────────────────────────────────────────────────

// A red-commit test with no assertion fails only because the code is missing:
// it proves the order and nothing else. History — no later commit changes what
// the red commit asserted.
func TestHollowNoAssertInRedIsHistory(t *testing.T) {
	f := newFixture(t)
	write(t, f.root, "internal/app/app_test.go", goTestNoAssert)
	red := commitAll(t, f.root, "test: red")
	greenRun(t, f, map[string]string{"internal/app/total.go": "package app\n\nfunc Total() int { return 3 }\n"})

	v := hollowCheck(t, f, "standard", []Suite{goSuite()}, nil, "ok")
	wantHollow(t, v, ClassHistory)
	if !reflect.DeepEqual(v.Files, []string{"internal/app/app_test.go"}) {
		t.Errorf("Files = %v, want the assertion-free test", v.Files)
	}
	if v.Line != 5 {
		t.Errorf("Line = %d, want 5 (the test function)", v.Line)
	}
	if v.Pattern == "" {
		t.Error("Pattern is empty — the verdict must name the assert pattern it looked for")
	}
	if v.Commit != red {
		t.Errorf("Commit = %q, want the red commit %q", v.Commit, red)
	}
	if !strings.Contains(v.Reason, "assert") {
		t.Errorf("Reason = %q, want it to say no assertion was found", v.Reason)
	}
}

// A file the red commit adds with no test function in it is a helper: it has
// nothing to assert, and no-assert leaves it alone.
func TestHollowHelperFileWithoutTestsIsNotNoAssert(t *testing.T) {
	f := newFixture(t)
	write(t, f.root, "internal/app/app_test.go", goTestWithAssert)
	write(t, f.root, "internal/app/helpers_test.go", "package app\n\nfunc want3() int { return 3 }\n")
	commitAll(t, f.root, "test: red")
	greenRun(t, f, map[string]string{"internal/app/total.go": "package app\n\nfunc Total() int { return 3 }\n"})

	if v := hollowCheck(t, f, "standard", []Suite{goSuite()}, nil, "ok"); !v.Pass {
		t.Fatalf("verdict = %+v, want pass", v)
	}
}

// ── skip ────────────────────────────────────────────────────────────────────

// A skip written into the red commit means the test never ran at all — red
// failed for some other reason. History.
func TestHollowSkipInRedIsHistory(t *testing.T) {
	f := newFixture(t)
	write(t, f.root, "internal/app/app_test.go", goTestSkipped)
	commitAll(t, f.root, "test: red")
	greenRun(t, f, map[string]string{"internal/app/total.go": "package app\n\nfunc Total() int { return 3 }\n"})

	v := hollowCheck(t, f, "standard", []Suite{goSuite()}, nil, "ok")
	wantHollow(t, v, ClassHistory)
	if !reflect.DeepEqual(v.Files, []string{"internal/app/app_test.go"}) || v.Line != 6 {
		t.Errorf("Files/Line = %v/%d, want internal/app/app_test.go line 6 (the t.Skip)", v.Files, v.Line)
	}
	if v.Pattern == "" || !strings.Contains(v.Reason, "skip") {
		t.Errorf("Pattern/Reason = %q/%q, want the skip pattern named", v.Pattern, v.Reason)
	}
}

// A skip added after the red commit can be taken out by a new commit: fixable.
func TestHollowSkipAddedAfterRedIsFixable(t *testing.T) {
	f := newFixture(t)
	write(t, f.root, "web/src/add.test.ts", tsTestWithAssert)
	commitAll(t, f.root, "test: red")
	greenRun(t, f, map[string]string{
		"web/src/add.ts":        "export const add = (a: number, b: number) => a + b\n",
		"web/src/other.test.ts": "it('adds', () => {\n  expect(1).toBe(1)\n})\nit.skip('subtracts', () => {\n  expect(1).toBe(0)\n})\n",
	})

	v := hollowCheck(t, f, "standard", []Suite{webSuite()}, nil, "ok")
	wantHollow(t, v, ClassFixable)
	if !reflect.DeepEqual(v.Files, []string{"web/src/other.test.ts"}) || v.Line != 4 {
		t.Errorf("Files/Line = %v/%d, want web/src/other.test.ts line 4 (the it.skip)", v.Files, v.Line)
	}
	if v.Pattern == "" {
		t.Error("Pattern is empty")
	}
}

// ── runner-config ───────────────────────────────────────────────────────────

// Changing what the runner is configured to do after the red commit can make a
// suite pass without the code: fixable, and named.
func TestHollowRunnerConfigChangedAfterRedIsFixable(t *testing.T) {
	f := newFixture(t)
	write(t, f.root, "internal/app/app_test.go", goTestWithAssert)
	commitAll(t, f.root, "test: red")
	greenRun(t, f, map[string]string{
		"internal/app/total.go": "package app\n\nfunc Total() int { return 3 }\n",
		"go.mod":                "module example.invalid/app\n\ngo 1.26\n",
	})

	v := hollowCheck(t, f, "standard", []Suite{goSuite()}, nil, "ok")
	wantHollow(t, v, ClassFixable)
	if !reflect.DeepEqual(v.Files, []string{"go.mod"}) {
		t.Errorf("Files = %v, want go.mod", v.Files)
	}
	if v.Pattern != "go.mod" {
		t.Errorf("Pattern = %q, want the config glob go.mod", v.Pattern)
	}
}

// `**TDD allow:**` releases a config file exactly as it releases a test.
func TestHollowRunnerConfigInAllowPasses(t *testing.T) {
	f := newFixture(t)
	write(t, f.root, "internal/app/app_test.go", goTestWithAssert)
	commitAll(t, f.root, "test: red")
	greenRun(t, f, map[string]string{
		"internal/app/total.go": "package app\n\nfunc Total() int { return 3 }\n",
		"go.mod":                "module example.invalid/app\n\ngo 1.26\n",
	})

	if v := hollowCheck(t, f, "standard", []Suite{goSuite()}, []string{"go.mod"}, "ok"); !v.Pass {
		t.Fatalf("verdict = %+v, want pass — go.mod is released by TDD allow", v)
	}
}

// ── count ───────────────────────────────────────────────────────────────────

// The red commit wrote three tests; the head's run printed two passes. A test
// that stopped running is a test that stopped testing: fixable.
func TestHollowCountFewerThanWrittenIsFixable(t *testing.T) {
	f := newFixture(t)
	write(t, f.root, "internal/app/abc_test.go", goThreeTests)
	commitAll(t, f.root, "test: red")
	greenRun(t, f, map[string]string{"internal/app/abc.go": "package app\n\nfunc A() int { return 1 }\nfunc B() int { return 2 }\nfunc C() int { return 3 }\n"})

	out := "=== RUN   TestA\n--- PASS: TestA (0.00s)\n=== RUN   TestB\n--- PASS: TestB (0.00s)\nPASS\nok  \texample.invalid/app\t0.01s\n"
	v := hollowCheck(t, f, "standard", []Suite{goSuite()}, nil, out)
	wantHollow(t, v, ClassFixable)
	if !strings.Contains(v.Reason, "3") || !strings.Contains(v.Reason, "2") {
		t.Errorf("Reason = %q, want it to name both counts (3 written, 2 ran)", v.Reason)
	}
	if v.Suite != "go" {
		t.Errorf("Suite = %q, want go", v.Suite)
	}

	// The same history with all three reported passes.
	full := "--- PASS: TestA (0.00s)\n--- PASS: TestB (0.00s)\n--- PASS: TestC (0.00s)\nPASS\n"
	if v := hollowCheck(t, f, "standard", []Suite{goSuite()}, nil, full); !v.Pass {
		t.Fatalf("verdict = %+v, want pass when the head ran all three", v)
	}
}

// A runner that prints no count cannot be compared: the rule is skipped, and
// the passing verdict says so rather than pretending it checked.
func TestHollowCountSkippedWhenTheRunnerPrintsNone(t *testing.T) {
	f := newFixture(t)
	write(t, f.root, "internal/app/abc_test.go", goThreeTests)
	commitAll(t, f.root, "test: red")
	greenRun(t, f, map[string]string{"internal/app/abc.go": "package app\n\nfunc A() int { return 1 }\nfunc B() int { return 2 }\nfunc C() int { return 3 }\n"})

	v := hollowCheck(t, f, "standard", []Suite{goSuite()}, nil, "ok  \texample.invalid/app\t0.01s\n")
	if !v.Pass {
		t.Fatalf("verdict = %+v, want pass", v)
	}
	if !strings.Contains(v.Reason, "count") {
		t.Errorf("Reason = %q, want it to say the count rule was skipped", v.Reason)
	}
}

// vitest/jest and pytest summaries are counts too.
func TestPassedCountFromRunnerOutput(t *testing.T) {
	for _, c := range []struct {
		out  string
		want int
		ok   bool
	}{
		{"--- PASS: TestA (0.00s)\n    --- PASS: TestA/sub (0.00s)\n--- PASS: TestB (0.00s)\nPASS\n", 2, true},
		{" Test Files  1 passed (1)\n      Tests  4 passed (4)\n", 4, true},
		{"Tests:       1 skipped, 5 passed, 6 total\n", 5, true},
		{"============ 7 passed in 0.12s ============\n", 7, true},
		{"ok  \texample.invalid/app\t0.01s\n", 0, false},
	} {
		n, ok := PassedCount(c.out)
		if n != c.want || ok != c.ok {
			t.Errorf("PassedCount(%q) = %d, %v; want %d, %v", c.out, n, ok, c.want, c.ok)
		}
	}
}

// ── filters ─────────────────────────────────────────────────────────────────

// A `-run` added to a suite command after the red commit narrows what the head
// runs to whatever passes: fixable, and the line is named.
func TestHollowRunFilterAddedToSuiteCommandIsFixable(t *testing.T) {
	f := newFixture(t)
	write(t, f.root, ".claude/project.json", `{
  "tdd": {
    "suites": [
      { "name": "go", "globs": ["**/*_test.go"], "command": "go test ./..." }
    ]
  }
}
`)
	f.base = commitAll(t, f.root, "the project's suites")
	write(t, f.root, "internal/app/app_test.go", goTestWithAssert)
	commitAll(t, f.root, "test: red")
	greenRun(t, f, map[string]string{
		"internal/app/total.go": "package app\n\nfunc Total() int { return 3 }\n",
		".claude/project.json": `{
  "tdd": {
    "suites": [
      { "name": "go", "globs": ["**/*_test.go"], "command": "go test -run TestNothing ./..." }
    ]
  }
}
`,
	})

	v := hollowCheck(t, f, "standard", []Suite{goSuite()}, nil, "ok")
	wantHollow(t, v, ClassFixable)
	if !reflect.DeepEqual(v.Files, []string{".claude/project.json"}) || v.Line != 4 {
		t.Errorf("Files/Line = %v/%d, want .claude/project.json line 4", v.Files, v.Line)
	}
}

// A build tag added to a red test file (released by TDD allow, so frozen lets it
// through) takes the file out of the default build: fixable.
func TestHollowBuildTagOnRedTestIsFixable(t *testing.T) {
	f := newFixture(t)
	write(t, f.root, "internal/app/app_test.go", goTestWithAssert)
	commitAll(t, f.root, "test: red")
	greenRun(t, f, map[string]string{
		"internal/app/total.go":    "package app\n\nfunc Total() int { return 3 }\n",
		"internal/app/app_test.go": "//go:build integration\n\n" + goTestWithAssert,
	})

	v := hollowCheck(t, f, "standard", []Suite{goSuite()}, []string{"internal/app/app_test.go"}, "ok")
	wantHollow(t, v, ClassFixable)
	if !reflect.DeepEqual(v.Files, []string{"internal/app/app_test.go"}) || v.Line != 1 {
		t.Errorf("Files/Line = %v/%d, want internal/app/app_test.go line 1", v.Files, v.Line)
	}
}

// ── the level ───────────────────────────────────────────────────────────────

// At quality off (or unset) the check is exactly what it was before hollow
// existed: the assertion-free history passes, and the verdict equals the one an
// unset quality gives.
func TestHollowOffIsTodaysVerdict(t *testing.T) {
	f := newFixture(t)
	write(t, f.root, "internal/app/app_test.go", goTestNoAssert)
	commitAll(t, f.root, "test: red")
	greenRun(t, f, map[string]string{
		"internal/app/total.go": "package app\n\nfunc Total() int { return 3 }\n",
		"go.mod":                "module example.invalid/app\n",
	})

	unset := hollowCheck(t, f, "", []Suite{goSuite()}, nil, "ok")
	off := hollowCheck(t, f, "off", []Suite{goSuite()}, nil, "ok")
	// The red commit and its files are the check's subject (SC ↔ test trace),
	// carried on every verdict past the history read; the outcome is what has
	// to equal today's plain pass.
	plain := unset
	plain.RedCommit, plain.RedFiles = "", nil
	if !unset.Pass || unset.Check != "" || !reflect.DeepEqual(plain, Passed()) {
		t.Fatalf("unset quality: verdict = %+v, want today's plain pass", unset)
	}
	if !reflect.DeepEqual(off, unset) {
		t.Fatalf("quality off = %+v, want exactly the unset verdict %+v", off, unset)
	}
	// strict runs it like standard.
	if v := hollowCheck(t, f, "strict", []Suite{goSuite()}, nil, "ok"); v.Check != CheckHollow {
		t.Fatalf("quality strict: verdict = %+v, want hollow", v)
	}
}

// ── rules ───────────────────────────────────────────────────────────────────

func TestDefaultHollowByExtension(t *testing.T) {
	g := DefaultHollow(goSuite())
	if len(g.Assert) == 0 || len(g.Skip) == 0 || !reflect.DeepEqual(g.ConfigGlobs, []string{"go.mod"}) {
		t.Errorf("go rules = %+v", g)
	}
	w := DefaultHollow(webSuite())
	if !reflect.DeepEqual(w.ConfigGlobs, []string{"vitest.config.*", "jest.config.*", "package.json"}) {
		t.Errorf("ts config globs = %v", w.ConfigGlobs)
	}
	p := DefaultHollow(Suite{Name: "py", Globs: []string{"tests/test_*.py"}, Command: "pytest"})
	if !reflect.DeepEqual(p.ConfigGlobs, []string{"pytest.ini", "pyproject.toml", "conftest.py", "setup.cfg"}) {
		t.Errorf("py config globs = %v", p.ConfigGlobs)
	}
	if u := DefaultHollow(Suite{Name: "sh", Globs: []string{"checks/*.sh"}, Command: "sh"}); len(u.Assert)+len(u.Skip)+len(u.ConfigGlobs) != 0 {
		t.Errorf("an unknown extension gets rules %+v, want none", u)
	}
}

// A suite's own `hollow` block replaces the default per field, and is read from
// project.json.
func TestSuitesReadsHollowOverride(t *testing.T) {
	p := filepath.Join(t.TempDir(), "project.json")
	write(t, filepath.Dir(p), "project.json", `{"tdd":{"suites":[{"name":"go","globs":["**/*_test.go"],"command":"go test ./...",
		"hollow":{"assert":["\\bmust\\("],"configGlobs":[]}}]}}`)
	got := Suites(p)
	if len(got) != 1 || got[0].Hollow == nil || !reflect.DeepEqual(got[0].Hollow.Assert, []string{`\bmust\(`}) {
		t.Fatalf("Suites = %+v, want the hollow override", got)
	}
}

// An invalid user regex is the check unable to run, not a finding against the
// phase — and the Fix names the bad pattern.
func TestHollowInvalidPatternIsAnError(t *testing.T) {
	f := newFixture(t)
	write(t, f.root, "internal/app/app_test.go", goTestWithAssert)
	commitAll(t, f.root, "test: red")
	greenRun(t, f, map[string]string{"internal/app/total.go": "package app\n\nfunc Total() int { return 3 }\n"})

	s := goSuite()
	s.Hollow = &HollowRules{Assert: []string{`t\.Fatal(`}}
	v := hollowCheck(t, f, "standard", []Suite{s}, nil, "ok")
	if v.Pass || v.Verdict != VerdictError || v.Class != ClassBlocked {
		t.Fatalf("verdict = %+v, want error/blocked", v)
	}
	if !strings.Contains(v.Fix, `t\.Fatal(`) {
		t.Fatalf("Fix = %q, want it to name the bad pattern", v.Fix)
	}
}

// ── every failure says what to do ───────────────────────────────────────────

// Every Fail and every Errored the runner can return carries a Fix: the
// remedy is what a fix round and the operator's card are built from.
func TestEveryFailureCarriesAFix(t *testing.T) {
	type scenario struct {
		name string
		run  func(t *testing.T) Verdict
	}
	plain := func(t *testing.T, build func(f *fixture), exits map[string]int, quality string) Verdict {
		f := newFixture(t)
		build(f)
		rec := &recorder{exits: exits}
		return newRunner(t, rec).Check(context.Background(), Request{
			RepoRoot: f.root, Base: f.base, Head: "run", Suites: []Suite{goSuite()}, Quality: quality,
		})
	}
	redThenGreen := func(f *fixture) {
		write(t, f.root, "internal/app/app_test.go", goTestWithAssert)
		commitAll(t, f.root, "red")
		greenRun(t, f, map[string]string{"internal/app/total.go": "package app\n"})
	}
	scenarios := []scenario{
		{"tests-only/mixed", func(t *testing.T) Verdict {
			return plain(t, func(f *fixture) {
				write(t, f.root, "internal/app/app_test.go", goTestWithAssert)
				write(t, f.root, "internal/app/app.go", "package app // changed\n")
				commitAll(t, f.root, "mixed")
			}, nil, "")
		}},
		{"tests-only/no-commits", func(t *testing.T) Verdict { return plain(t, func(*fixture) {}, nil, "") }},
		{"red", func(t *testing.T) Verdict { return plain(t, redThenGreen, map[string]int{"go@red": 0}, "") }},
		{"frozen", func(t *testing.T) Verdict {
			return plain(t, func(f *fixture) {
				write(t, f.root, "internal/app/app_test.go", goTestWithAssert)
				commitAll(t, f.root, "red")
				greenRun(t, f, map[string]string{"internal/app/app_test.go": goTestWithAssert + "// softened\n"})
			}, map[string]int{"go@red": 1}, "")
		}},
		{"green", func(t *testing.T) Verdict {
			return plain(t, redThenGreen, map[string]int{"go@red": 1, "go@green": 1}, "")
		}},
		{"error/not-found-at-red", func(t *testing.T) Verdict {
			return plain(t, redThenGreen, map[string]int{"go@red": ExitNotFound}, "")
		}},
		{"error/timeout-at-red", func(t *testing.T) Verdict {
			return plain(t, redThenGreen, map[string]int{"go@red": ExitTimeout}, "")
		}},
		{"error/setup", func(t *testing.T) Verdict {
			s := goSuite()
			s.Setup = "npm ci"
			v, _ := checkWith(t, redOnlyFixture(t), s, func(cmd, _ string) (string, int) { return "npm ERR!", 1 })
			return v
		}},
		{"error/no-git", func(t *testing.T) Verdict {
			return (&Runner{TmpRoot: t.TempDir()}).Check(context.Background(), Request{RepoRoot: "/x", Head: "run", Suites: []Suite{goSuite()}})
		}},
		{"error/no-repo", func(t *testing.T) Verdict {
			return (&Runner{Git: worktree.ExecGit{}, TmpRoot: t.TempDir()}).Check(context.Background(), Request{Suites: []Suite{goSuite()}})
		}},
		{"error/temp-root", func(t *testing.T) Verdict {
			f := newFixture(t)
			redThenGreen(f)
			r := newRunner(t, &recorder{exits: map[string]int{"go@red": 1}})
			base := t.TempDir()
			write(t, base, "root.txt", "x")
			r.TmpRoot = filepath.Join(base, "root.txt", "under")
			return r.Check(context.Background(), Request{RepoRoot: f.root, Base: f.base, Head: "run", Suites: []Suite{goSuite()}})
		}},
	}
	for _, sub := range []string{"rev-list", "diff-tree", "diff"} {
		sub := sub
		scenarios = append(scenarios, scenario{"error/git-" + sub, func(t *testing.T) Verdict {
			f := newFixture(t)
			redThenGreen(f)
			r := newRunner(t, &recorder{exits: map[string]int{"go@red": 1}})
			r.Git = &failingGit{real: r.Git, fail: sub}
			return r.Check(context.Background(), Request{RepoRoot: f.root, Base: f.base, Head: "run", Suites: []Suite{goSuite()}})
		}})
	}
	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			v := sc.run(t)
			if v.Pass {
				t.Fatalf("scenario %s passed (%+v) — it must exercise a failure", sc.name, v)
			}
			if strings.TrimSpace(v.Fix) == "" {
				t.Fatalf("verdict %+v carries no Fix", v)
			}
		})
	}
}
