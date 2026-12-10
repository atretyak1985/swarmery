package worktree

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

// lendForMerge lends a doc and returns the worktree, the lent path and the doc
// path, with the doc as base.
func lendForMerge(t *testing.T, base string) (wt, rel, doc string) {
	t.Helper()
	wt = t.TempDir()
	doc = filepath.Join(t.TempDir(), "phase-1-thing.md")
	writeFile(t, doc, base)
	rel, err := LendPlanDoc(wt, doc)
	if err != nil {
		t.Fatal(err)
	}
	return wt, rel, doc
}

// A workspace doc edited since the lend and a merge that refuses: the copy-back
// returns ErrDocConflict and the workspace doc is left byte for byte.
func TestReturnPlanDocWithMergeConflictWritesNothing(t *testing.T) {
	const base = "# Phase 1\n\n## Goal\n\nold\n"
	wt, rel, doc := lendForMerge(t, base)
	writeFile(t, filepath.Join(wt, rel), "# Phase 1\n\n## Goal\n\nexecutor\n")
	const ws = "# Phase 1\n\n## Goal\n\noperator\n"
	writeFile(t, doc, ws)

	var got [3]string
	wrote, err := ReturnPlanDocWith(wt, rel, doc, ReturnOpts{Base: base, Merge: func(b, w, r string) (string, bool) {
		got = [3]string{b, w, r}
		return "", false
	}})
	if !errors.Is(err, ErrDocConflict) || wrote {
		t.Fatalf("ReturnPlanDocWith = (%v, %v), want (false, ErrDocConflict)", wrote, err)
	}
	if got[0] != base || got[1] != ws || !strings.Contains(got[2], "executor") {
		t.Errorf("Merge was handed %q, want (base, workspace, returned)", got)
	}
	if b := readFile(t, doc); b != ws {
		t.Errorf("workspace doc = %q, want it untouched", b)
	}
}

// A merge that succeeds: its text is what reaches the workspace doc.
func TestReturnPlanDocWithMergeWritesTheMergedText(t *testing.T) {
	const base = "# Phase 1\n\n- [ ] a\n"
	wt, rel, doc := lendForMerge(t, base)
	writeFile(t, filepath.Join(wt, rel), "# Phase 1\n\n- [x] a\n")
	writeFile(t, doc, "# Phase 1\n\n- [ ] a\n\nD-1\n")

	wrote, err := ReturnPlanDocWith(wt, rel, doc, ReturnOpts{Base: base, Merge: func(b, w, r string) (string, bool) {
		return "merged\n", true
	}})
	if err != nil || !wrote {
		t.Fatalf("ReturnPlanDocWith = (%v, %v), want (true, nil)", wrote, err)
	}
	if b := readFile(t, doc); b != "merged\n" {
		t.Errorf("workspace doc = %q, want the merged text", b)
	}
}

// The workspace equal to Base is today's copy-back: Merge is never called.
func TestReturnPlanDocWithMergeSkippedWhenWorkspaceIsBase(t *testing.T) {
	const base = "# Phase 1\n\n- [ ] a\n"
	wt, rel, doc := lendForMerge(t, base)
	writeFile(t, filepath.Join(wt, rel), "# Phase 1\n\n- [x] a\n")

	wrote, err := ReturnPlanDocWith(wt, rel, doc, ReturnOpts{Base: base, Merge: func(b, w, r string) (string, bool) {
		t.Error("Merge called although the workspace doc equals Base")
		return "", false
	}})
	if err != nil || !wrote {
		t.Fatalf("ReturnPlanDocWith = (%v, %v), want (true, nil)", wrote, err)
	}
	if b := readFile(t, doc); b != "# Phase 1\n\n- [x] a\n" {
		t.Errorf("workspace doc = %q, want the lent copy", b)
	}
}

// No Base (an adopted run): today's copy-back, whatever the workspace holds.
func TestReturnPlanDocWithoutBaseOverwritesAsBefore(t *testing.T) {
	const base = "# Phase 1\n\n- [ ] a\n"
	wt, rel, doc := lendForMerge(t, base)
	writeFile(t, filepath.Join(wt, rel), "# Phase 1\n\n- [x] a\n")
	writeFile(t, doc, "# Phase 1\n\n- [ ] a\n\noperator\n")

	wrote, err := ReturnPlanDocWith(wt, rel, doc, ReturnOpts{Merge: func(b, w, r string) (string, bool) {
		t.Error("Merge called without a Base")
		return "", false
	}})
	if err != nil || !wrote {
		t.Fatalf("ReturnPlanDocWith = (%v, %v), want (true, nil)", wrote, err)
	}
	if b := readFile(t, doc); b != "# Phase 1\n\n- [x] a\n" {
		t.Errorf("workspace doc = %q, want the lent copy", b)
	}
}
