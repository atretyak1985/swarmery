package tddcheck

// Round-2 review finding R1-2: a check that COULD NOT RUN must not read as a
// check that passed.
//
// Every git stumble used to answer `not-applicable`, which phasegate treats as a
// met condition — so an unwritable temp root, a repo whose history could not be
// read, or a missing git boundary let a `**TDD:** on` phase close with no suite
// ever executed and nothing in the row saying so. These tests pin the opposite:
// the only `not-applicable` is "the project declares no suites", and anything
// else that stops the check is an `error` verdict that does not pass.

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

// failingGit is the Git seam with a scripted failure: any command whose argv
// contains `fail` as a subcommand errors, everything else is delegated to the
// real git. Keyed on the subcommand rather than the whole line because the
// runner prefixes every call with `-c core.hooksPath=/dev/null`.
type failingGit struct {
	real Git
	fail string // the git subcommand that must fail ("rev-list", "diff-tree", …)
	hits int
}

func (g *failingGit) Run(dir string, args ...string) (string, error) {
	for _, a := range args {
		if a == g.fail {
			g.hits++
			return "", errors.New("git " + g.fail + ": simulated failure")
		}
	}
	return g.real.Run(dir, args...)
}

// Each of the four git reads the check depends on, failed in turn, must produce
// an `error` verdict: not a pass, and not a fail that blames the phase.
func TestCheckGitFailureIsAnErrorNotAPass(t *testing.T) {
	for _, sub := range []string{"rev-list", "diff-tree", "diff", "worktree"} {
		t.Run(sub, func(t *testing.T) {
			f := newFixture(t)
			write(t, f.root, "internal/app/app_test.go", "// red\n")
			commitAll(t, f.root, "failing test")
			write(t, f.root, "GREEN", "")
			write(t, f.root, "internal/app/app.go", "package app // done\n")
			commitAll(t, f.root, "the code")

			rec := &recorder{exits: map[string]int{"go@red": 1, "go@green": 0}}
			r := newRunner(t, rec)
			bad := &failingGit{real: r.Git, fail: sub}
			r.Git = bad

			v := r.Check(context.Background(), Request{
				RepoRoot: f.root, Base: f.base, Head: "run",
				Suites: []Suite{{Name: "go", Globs: []string{"**/*_test.go"}, Command: "go test ./..."}},
			})
			if bad.hits == 0 {
				t.Fatalf("the test never provoked a %q failure, so it proves nothing", sub)
			}
			if v.Verdict != VerdictError {
				t.Fatalf("verdict = %+v, want %q when `git %s` fails", v, VerdictError, sub)
			}
			if v.Pass {
				t.Fatal("a check that could not run must not pass the gate")
			}
			if v.Class != ClassBlocked {
				t.Fatalf("Class = %q, want %q", v.Class, ClassBlocked)
			}
			if v.Reason == "" {
				t.Fatal("an error verdict must say what stopped the check")
			}
		})
	}
}

// With suites configured and no git boundary, the check cannot even start. That
// is an error about the daemon, not a pass for the phase.
func TestCheckWithoutAGitSeamIsAnError(t *testing.T) {
	r := &Runner{TmpRoot: t.TempDir()}
	v := r.Check(context.Background(), Request{
		RepoRoot: "/nonexistent", Head: "run",
		Suites: []Suite{goSuite()},
	})
	if v.Verdict != VerdictError || v.Pass {
		t.Fatalf("verdict = %+v, want a non-passing %q", v, VerdictError)
	}
	if !strings.Contains(v.Reason, "git") {
		t.Fatalf("Reason = %q, want it to name the missing git boundary", v.Reason)
	}
}

// A temp root that cannot hold a worktree (a FILE where the directory should be)
// is the review's own example: the suites never run, and the verdict must say so.
func TestCheckUnusableTempRootIsAnError(t *testing.T) {
	f := newFixture(t)
	write(t, f.root, "internal/app/app_test.go", "// red\n")
	commitAll(t, f.root, "failing test")

	rec := &recorder{exits: map[string]int{"go@red": 1}}
	r := newRunner(t, rec)
	// A regular file stands where the temp root's parent would be, so MkdirAll
	// fails with ENOTDIR and no worktree can be created.
	base := t.TempDir()
	write(t, base, "root.txt", "not a directory\n")
	r.TmpRoot = filepath.Join(base, "root.txt", "under")

	v := r.Check(context.Background(), Request{
		RepoRoot: f.root, Base: f.base, Head: "run",
		Suites: []Suite{{Name: "go", Globs: []string{"**/*_test.go"}, Command: "go test ./..."}},
	})
	if v.Verdict != VerdictError || v.Pass {
		t.Fatalf("verdict = %+v, want a non-passing %q", v, VerdictError)
	}
	if len(rec.calls) != 0 {
		t.Fatalf("no suite can have run: %v", suiteNames(rec.calls))
	}
}

// The ONE not-applicable: a project that declares no suites. Re-pinned here
// beside the error cases, because the whole point of the new verdict is that
// these two must never collapse into one word again (SC-7).
func TestOnlyMissingSuitesIsNotApplicable(t *testing.T) {
	if v := NotApplicable("no suites"); !v.Pass || v.Verdict != VerdictNotApplicable {
		t.Fatalf("NotApplicable = %+v, want a passing not-applicable", v)
	}
	v := Errored("the history could not be read")
	if v.Pass {
		t.Fatal("Errored must not pass")
	}
	if v.Verdict != VerdictError || v.Class != ClassBlocked || v.Check != "" {
		t.Fatalf("Errored = %+v, want error/blocked with no failed check", v)
	}
	if v.Reason != "the history could not be read" {
		t.Fatalf("Reason = %q, want the reason it was built with", v.Reason)
	}
}
