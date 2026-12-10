package tddcheck

// The `churn` check (quality-gates phase 13): tests that existed BEFORE the run.
//
// `frozen` and `hollow` guard the tests the phase wrote itself. A test that was
// already in the tree at the run's base can still be quietly weakened — a test
// function deleted, an assertion dropped, an expectation changed until the new
// code passes. `churn` is a pure git read between the run base and the tip, over
// the files the suites match that exist at the base:
//
//   - deleted (fixable): a pre-existing test file, or a test function/case in it,
//     is gone at the tip;
//   - weakened (fixable): a pre-existing test file lost more assert lines than it
//     gained;
//   - changed (no failure): every other edited hunk is listed for the reviewer.

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// The pre-existing tests the churn fixture's base carries.
const (
	oldGoTest = `package app

import "testing"

func TestOld(t *testing.T) {
	if Old() != 1 {
		t.Fatal("Old")
	}
}

func TestKeep(t *testing.T) {
	if Keep() != 2 {
		t.Fatal("Keep")
	}
}
`
	// oldGoTest without TestOld.
	oldGoTestDeleted = `package app

import "testing"

func TestKeep(t *testing.T) {
	if Keep() != 2 {
		t.Fatal("Keep")
	}
}
`
	oldTSTest = "import { add } from './add'\n\n" +
		"it('adds', () => {\n" +
		"  expect(add(1, 2)).toBe(3)\n" +
		"  expect(add(2, 2)).toBe(4)\n" +
		"})\n\n" +
		"it('adds zero', () => {\n" +
		"  expect(add(0, 2)).toBe(2)\n" +
		"})\n"
	// oldTSTest with one assertion of `adds` dropped and nothing gained.
	oldTSTestWeakened = "import { add } from './add'\n\n" +
		"it('adds', () => {\n" +
		"  expect(add(1, 2)).toBe(3)\n" +
		"})\n\n" +
		"it('adds zero', () => {\n" +
		"  expect(add(0, 2)).toBe(2)\n" +
		"})\n"
	// oldTSTest with one expectation changed: same assert count, same names.
	oldTSTestChanged = "import { add } from './add'\n\n" +
		"it('adds', () => {\n" +
		"  expect(add(1, 2)).toBe(3)\n" +
		"  expect(add(2, 2)).toBe(5)\n" +
		"})\n\n" +
		"it('adds zero', () => {\n" +
		"  expect(add(0, 2)).toBe(2)\n" +
		"})\n"
)

const (
	oldGoPath = "internal/app/old_test.go"
	oldTSPath = "web/src/old.test.ts"
)

// newChurnFixture is newFixture with two pre-existing tests in the base, and a
// red commit on `run` that adds one new Go test (with an assertion, so hollow
// has nothing to say). It returns the fixture and the red commit.
func newChurnFixture(t *testing.T) (*fixture, string) {
	t.Helper()
	f := newFixture(t)
	git(t, f.root, "checkout", "-q", "main")
	write(t, f.root, oldGoPath, oldGoTest)
	write(t, f.root, oldTSPath, oldTSTest)
	f.base = commitAll(t, f.root, "base: old tests")
	git(t, f.root, "checkout", "-q", "-B", "run")
	write(t, f.root, "internal/app/app_test.go", goTestWithAssert)
	red := commitAll(t, f.root, "test: red")
	return f, red
}

// churnCheck runs the check at quality with the Go and web suites.
func churnCheck(t *testing.T, f *fixture, quality string, allow []string) Verdict {
	t.Helper()
	e := &stagedExec{red: 1, green: 0, redOut: "FAIL", greenOut: "ok"}
	r := &Runner{Git: worktree.ExecGit{}, Exec: e.exec, TmpRoot: t.TempDir()}
	return r.Check(context.Background(), Request{
		RepoRoot: f.root, Base: f.base, Head: "run",
		Suites: []Suite{goSuite(), webSuite()}, Allow: allow, Quality: quality,
	})
}

func wantChurnFail(t *testing.T, v Verdict, file, kind string) {
	t.Helper()
	if v.Pass || v.Verdict != VerdictFail || v.Check != CheckChurn || v.Class != ClassFixable {
		t.Fatalf("verdict = %+v, want fail %s/%s", v, ClassFixable, CheckChurn)
	}
	if !reflect.DeepEqual(v.Files, []string{file}) {
		t.Errorf("Files = %v, want [%s]", v.Files, file)
	}
	if !strings.Contains(v.Fix, "restore") || !strings.Contains(v.Fix, "**TDD allow:** "+file) {
		t.Errorf("Fix = %q, want a restore-or-release remedy naming %s", v.Fix, file)
	}
	found := false
	for _, e := range v.Churn {
		if e.File == file && e.Kind == kind {
			found = true
		}
	}
	if !found {
		t.Errorf("Churn = %+v, want a %s entry for %s", v.Churn, kind, file)
	}
}

// 1. A test function deleted from a pre-existing Go test fails, fixable, and
// the Fix names the function to restore.
func TestChurnDeletedGoTestFuncFails(t *testing.T) {
	f, _ := newChurnFixture(t)
	greenRun(t, f, map[string]string{
		"internal/app/total.go": "package app\n\nfunc Total() int { return 3 }\n",
		oldGoPath:               oldGoTestDeleted,
	})
	v := churnCheck(t, f, "standard", nil)
	wantChurnFail(t, v, oldGoPath, ChurnDeleted)
	if !strings.Contains(v.Fix, "TestOld") {
		t.Errorf("Fix = %q, want it to name TestOld", v.Fix)
	}
	if v.Commit == "" {
		t.Error("Commit is empty — a churn failure names the tip it judged")
	}
}

// A pre-existing test file deleted outright is a deletion too.
func TestChurnDeletedTestFileFails(t *testing.T) {
	f, _ := newChurnFixture(t)
	git(t, f.root, "rm", "-q", oldTSPath)
	greenRun(t, f, map[string]string{"internal/app/total.go": "package app\n\nfunc Total() int { return 3 }\n"})
	wantChurnFail(t, churnCheck(t, f, "standard", nil), oldTSPath, ChurnDeleted)
}

// 2. An old TS test that loses an assertion and gains none fails, fixable.
func TestChurnWeakenedTSTestFails(t *testing.T) {
	f, _ := newChurnFixture(t)
	greenRun(t, f, map[string]string{
		"internal/app/total.go": "package app\n\nfunc Total() int { return 3 }\n",
		oldTSPath:               oldTSTestWeakened,
	})
	v := churnCheck(t, f, "standard", nil)
	wantChurnFail(t, v, oldTSPath, ChurnWeakened)
	if v.Pattern == "" {
		t.Error("Pattern is empty — a weakened finding names the assert pattern it counted")
	}
}

// 3. A changed expectation passes, and the verdict lists it: file, line, the
// old and the new line.
func TestChurnChangedExpectationPassesWithOneEntry(t *testing.T) {
	f, _ := newChurnFixture(t)
	greenRun(t, f, map[string]string{
		"internal/app/total.go": "package app\n\nfunc Total() int { return 3 }\n",
		oldTSPath:               oldTSTestChanged,
	})
	v := churnCheck(t, f, "standard", nil)
	if !v.Pass || v.Verdict != VerdictPass {
		t.Fatalf("verdict = %+v, want pass", v)
	}
	if len(v.Churn) != 1 {
		t.Fatalf("Churn = %+v, want exactly one entry", v.Churn)
	}
	e := v.Churn[0]
	if e.File != oldTSPath || e.Kind != ChurnChanged || e.Line != 5 {
		t.Errorf("entry = %+v, want %s line 5 changed", e, oldTSPath)
	}
	if !strings.Contains(e.Old, "toBe(4)") || !strings.Contains(e.New, "toBe(5)") {
		t.Errorf("entry Old/New = %q / %q, want the expectation before and after", e.Old, e.New)
	}
}

// A test the run ADDS to a pre-existing file changes no old expectation: it is
// not churn.
func TestChurnPureAdditionIsNotListed(t *testing.T) {
	f, _ := newChurnFixture(t)
	greenRun(t, f, map[string]string{
		"internal/app/total.go": "package app\n\nfunc Total() int { return 3 }\n",
		oldGoPath:               oldGoTest + "\nfunc TestMore(t *testing.T) {\n\tif Keep() != 2 {\n\t\tt.Fatal(\"More\")\n\t}\n}\n",
	})
	v := churnCheck(t, f, "standard", nil)
	if !v.Pass || len(v.Churn) != 0 {
		t.Fatalf("verdict = %+v, want a pass with no churn", v)
	}
}

// 4. A file released by **TDD allow:** is exempt from deleted/weakened but
// still listed as changed.
func TestChurnAllowedFilePassesWithEntry(t *testing.T) {
	f, _ := newChurnFixture(t)
	greenRun(t, f, map[string]string{
		"internal/app/total.go": "package app\n\nfunc Total() int { return 3 }\n",
		oldGoPath:               oldGoTestDeleted,
	})
	v := churnCheck(t, f, "standard", []string{oldGoPath})
	if !v.Pass {
		t.Fatalf("verdict = %+v, want pass (the file is released)", v)
	}
	if len(v.Churn) == 0 {
		t.Fatal("no churn entry for the released file — it must still reach the reviewer")
	}
	for _, e := range v.Churn {
		if e.File != oldGoPath || e.Kind != ChurnChanged {
			t.Errorf("entry = %+v, want %s changed", e, oldGoPath)
		}
	}
}

// 5. A renamed test file is compared old name to new name: no deletion.
func TestChurnRenamedFileIsNotDeleted(t *testing.T) {
	f, _ := newChurnFixture(t)
	git(t, f.root, "mv", oldGoPath, "internal/app/renamed_test.go")
	greenRun(t, f, map[string]string{"internal/app/total.go": "package app\n\nfunc Total() int { return 3 }\n"})
	v := churnCheck(t, f, "standard", nil)
	if !v.Pass {
		t.Fatalf("verdict = %+v, want pass (a rename deletes nothing)", v)
	}
	for _, e := range v.Churn {
		if e.Kind == ChurnDeleted {
			t.Errorf("a rename was read as a deletion: %+v", e)
		}
	}
}

// 6. At quality off the verdict is today's, byte for byte: the deleted test is
// not looked at and no churn field is set.
func TestChurnOffIsTodaysVerdict(t *testing.T) {
	f, red := newChurnFixture(t)
	greenRun(t, f, map[string]string{
		"internal/app/total.go": "package app\n\nfunc Total() int { return 3 }\n",
		oldGoPath:               oldGoTestDeleted,
	})
	for _, q := range []string{"off", ""} {
		v := churnCheck(t, f, q, nil)
		want := Verdict{Verdict: VerdictPass, Pass: true, RedCommit: red, RedFiles: []string{"internal/app/app_test.go"}}
		if !reflect.DeepEqual(v, want) {
			t.Errorf("quality %q: verdict = %+v, want today's %+v", q, v, want)
		}
	}
}

// A suite in a language with no test-function or assert patterns skips rules 1
// and 2, and the passing verdict says so.
func TestChurnUnknownLanguageSkipsAndSays(t *testing.T) {
	f := newFixture(t)
	git(t, f.root, "checkout", "-q", "main")
	write(t, f.root, "checks/old.check.sh", "#!/bin/sh\ntest 1 = 1\ntest 2 = 2\n")
	f.base = commitAll(t, f.root, "base: old check")
	git(t, f.root, "checkout", "-q", "-B", "run")
	write(t, f.root, "checks/new.check.sh", "#!/bin/sh\ntest 3 = 3\n")
	commitAll(t, f.root, "test: red")
	write(t, f.root, "checks/old.check.sh", "#!/bin/sh\n")
	greenRun(t, f, map[string]string{"internal/app/total.go": "package app\n"})

	e := &stagedExec{red: 1, green: 0, redOut: "FAIL", greenOut: "ok"}
	r := &Runner{Git: worktree.ExecGit{}, Exec: e.exec, TmpRoot: t.TempDir()}
	v := r.Check(context.Background(), Request{
		RepoRoot: f.root, Base: f.base, Head: "run", Quality: "standard",
		Suites: []Suite{{Name: "sh", Globs: []string{"checks/*.check.sh"}, Command: "sh"}},
	})
	if !v.Pass {
		t.Fatalf("verdict = %+v, want pass", v)
	}
	if !strings.Contains(v.Reason, "churn") || !strings.Contains(v.Reason, "sh") {
		t.Errorf("Reason = %q, want it to say churn skipped rules for suite sh", v.Reason)
	}
}
