package worktree

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ReturnPlanDocWith runs the lent copy through Transform before it compares and
// writes: what reaches the workspace document is the transformed text.
func TestReturnPlanDocWithAppliesTheTransform(t *testing.T) {
	wt := t.TempDir()
	doc := filepath.Join(t.TempDir(), "phase-1-thing.md")
	writeFile(t, doc, "# Phase 1\n\n- [ ] a criterion\n")
	rel, err := LendPlanDoc(wt, doc)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(wt, rel), "# Phase 1\n\n- [x] a criterion, reworded\n")

	var seen string
	wrote, err := ReturnPlanDocWith(wt, rel, doc, ReturnOpts{Transform: func(s string) string {
		seen = s
		return strings.Replace(s, "a criterion, reworded", "a criterion", 1)
	}})
	if err != nil || !wrote {
		t.Fatalf("ReturnPlanDocWith = (%v, %v), want (true, nil)", wrote, err)
	}
	if !strings.Contains(seen, "reworded") {
		t.Errorf("Transform was handed %q, want the lent copy", seen)
	}
	if got := readFile(t, doc); got != "# Phase 1\n\n- [x] a criterion\n" {
		t.Errorf("workspace doc = %q, want the transformed text", got)
	}
	// The worktree's copy is the executor's and is left as it wrote it.
	if got := readFile(t, filepath.Join(wt, rel)); !strings.Contains(got, "reworded") {
		t.Errorf("the lent copy was rewritten: %q", got)
	}
}

// A transform whose output equals the workspace doc writes nothing: the
// untouched-doc rule holds after the transform, not before it.
func TestReturnPlanDocWithComparesTheTransformedText(t *testing.T) {
	wt := t.TempDir()
	doc := filepath.Join(t.TempDir(), "phase-1-thing.md")
	writeFile(t, doc, "# Phase 1\n\n- [ ] a criterion\n")
	rel, err := LendPlanDoc(wt, doc)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(wt, rel), "# Phase 1\n\n- [ ] a criterion, reworded\n")
	before, err := os.Stat(doc)
	if err != nil {
		t.Fatal(err)
	}
	wrote, err := ReturnPlanDocWith(wt, rel, doc, ReturnOpts{Transform: func(s string) string {
		return strings.Replace(s, ", reworded", "", 1)
	}})
	if err != nil || wrote {
		t.Fatalf("ReturnPlanDocWith = (%v, %v), want (false, nil)", wrote, err)
	}
	after, err := os.Stat(doc)
	if err != nil {
		t.Fatal(err)
	}
	if !after.ModTime().Equal(before.ModTime()) {
		t.Error("the workspace doc was rewritten although the transformed text equals it")
	}
}

// No transform is ReturnPlanDoc exactly.
func TestReturnPlanDocWithoutATransformIsReturnPlanDoc(t *testing.T) {
	wt := t.TempDir()
	doc := filepath.Join(t.TempDir(), "phase-1-thing.md")
	writeFile(t, doc, "# Phase 1\n\n- [ ] a criterion\n")
	rel, err := LendPlanDoc(wt, doc)
	if err != nil {
		t.Fatal(err)
	}
	edited := "# Phase 1\n\n- [x] a criterion, reworded\n"
	writeFile(t, filepath.Join(wt, rel), edited)
	if wrote, err := ReturnPlanDocWith(wt, rel, doc, ReturnOpts{}); err != nil || !wrote {
		t.Fatalf("ReturnPlanDocWith = (%v, %v), want (true, nil)", wrote, err)
	}
	if got := readFile(t, doc); got != edited {
		t.Errorf("workspace doc = %q, want the lent copy byte for byte", got)
	}
}
