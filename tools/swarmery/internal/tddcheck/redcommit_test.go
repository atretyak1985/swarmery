package tddcheck

// SC-7: the verdict carries the red commit and its files, so the SC ↔ test
// trace (internal/sctrace) reads the tags from exactly the commit the check
// judged, on a pass and on a later failure alike.

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func TestVerdictCarriesTheRedCommitOnAPass(t *testing.T) {
	f := newFixture(t)
	write(t, f.root, "internal/app/app_test.go", "package app // SC-1\n")
	red := commitAll(t, f.root, "failing tests")
	write(t, f.root, "GREEN", "")
	commitAll(t, f.root, "the code")

	rec := &recorder{exits: map[string]int{"go@red": 1, "go@green": 0}}
	v := newRunner(t, rec).Check(context.Background(), Request{
		RepoRoot: f.root, Base: f.base, Head: "run", Suites: []Suite{goSuite()},
	})
	if !v.Pass || v.Verdict != VerdictPass {
		t.Fatalf("verdict = %+v, want pass", v)
	}
	if strings.TrimSpace(v.RedCommit) != strings.TrimSpace(red) {
		t.Fatalf("RedCommit = %q, want %q", v.RedCommit, red)
	}
	if !reflect.DeepEqual(v.RedFiles, []string{"internal/app/app_test.go"}) {
		t.Fatalf("RedFiles = %v, want the red commit's test file", v.RedFiles)
	}
}

func TestVerdictCarriesTheRedCommitOnAFail(t *testing.T) {
	f := newFixture(t)
	write(t, f.root, "internal/app/app_test.go", "package app // SC-1\n")
	red := commitAll(t, f.root, "failing tests")
	write(t, f.root, "GREEN", "")
	commitAll(t, f.root, "the code, still red")

	rec := &recorder{exits: map[string]int{"go@red": 1, "go@green": 1}}
	v := newRunner(t, rec).Check(context.Background(), Request{
		RepoRoot: f.root, Base: f.base, Head: "run", Suites: []Suite{goSuite()},
	})
	if v.Pass || v.Check != CheckGreen {
		t.Fatalf("verdict = %+v, want fixable/green", v)
	}
	if strings.TrimSpace(v.RedCommit) != strings.TrimSpace(red) {
		t.Fatalf("RedCommit = %q, want %q", v.RedCommit, red)
	}
	if !reflect.DeepEqual(v.RedFiles, []string{"internal/app/app_test.go"}) {
		t.Fatalf("RedFiles = %v, want the red commit's test file", v.RedFiles)
	}
}
