package srctree

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// SC-5: a file the worktree committed on its branch diffs against the
// merge-base with main.
func TestDiff_WorktreeCommittedFile_SC5(t *testing.T) {
	f := newWorktreeFixture(t)
	patch, truncated, err := Diff(f.root, "a.go")
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}
	if truncated {
		t.Error("small patch reported truncated")
	}
	if !strings.HasPrefix(patch, "diff --git") {
		t.Fatalf("patch does not start with diff --git:\n%s", patch)
	}
	if !strings.Contains(patch, "+func A() {}") {
		t.Errorf("patch misses the committed line:\n%s", patch)
	}

	// The uncommitted edit diffs against the merge-base too.
	patch, _, err = Diff(f.root, "b.go")
	if err != nil {
		t.Fatalf("Diff(b.go): %v", err)
	}
	if !strings.HasPrefix(patch, "diff --git") || !strings.Contains(patch, "+var B = 1") {
		t.Errorf("b.go patch:\n%s", patch)
	}
}

func TestDiff_Untracked_SC5(t *testing.T) {
	f := newWorktreeFixture(t)
	writeFile(t, filepath.Join(f.wt, "notes", "u.txt"), "one\ntwo\n")
	for _, root := range []Root{f.root, newRoot(f.wt, f.wt, "swarm/x", KindCheckout, false)} {
		patch, _, err := Diff(root, "notes/u.txt")
		if err != nil {
			t.Fatalf("Diff(%s untracked): %v", root.Kind, err)
		}
		if !strings.HasPrefix(patch, "diff --git") || !strings.Contains(patch, "+one") || !strings.Contains(patch, "+two") {
			t.Errorf("%s untracked patch:\n%s", root.Kind, patch)
		}
	}
}

func TestDiff_CheckoutAgainstHEAD(t *testing.T) {
	f := newWorktreeFixture(t)
	writeFile(t, filepath.Join(f.repo, "dir", "c.go"), "package dir\n\nvar C = 2\n")
	if err := os.Remove(filepath.Join(f.repo, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	root := newRoot(f.repo, f.repo, "main", KindCheckout, true)

	patch, _, err := Diff(root, "dir/c.go")
	if err != nil || !strings.Contains(patch, "+var C = 2") {
		t.Errorf("Diff(dir/c.go) = %q, %v", patch, err)
	}
	// A deleted file has no path on disk any more, but still has a diff.
	patch, _, err = Diff(root, "gone.txt")
	if err != nil || !strings.Contains(patch, "-bye") {
		t.Errorf("Diff(gone.txt) = %q, %v", patch, err)
	}
	// An unchanged file diffs to nothing.
	patch, _, err = Diff(root, "README.md")
	if err != nil || patch != "" {
		t.Errorf("Diff(README.md) = %q, %v, want empty", patch, err)
	}
}

func TestDiff_ProjectRootFindsNestedRepo(t *testing.T) {
	proj := realDir(t)
	a := filepath.Join(proj, "repoA")
	gitInit(t, a)
	writeFile(t, filepath.Join(a, "README.md"), "# edited\n")
	patch, _, err := Diff(newRoot(proj, "", "", KindProject, false), "repoA/README.md")
	if err != nil || !strings.Contains(patch, "+# edited") {
		t.Errorf("Diff(project, repoA/README.md) = %q, %v", patch, err)
	}
}

func TestDiff_Truncated(t *testing.T) {
	f := newWorktreeFixture(t)
	var b strings.Builder
	for i := 0; b.Len() <= MaxDiffBytes+10<<10; i++ {
		fmt.Fprintf(&b, "line %06d of a file well past the diff cap\n", i)
	}
	writeFile(t, filepath.Join(f.wt, "big.txt"), b.String())
	gitCommitAll(t, f.wt, "big")

	patch, truncated, err := Diff(f.root, "big.txt")
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}
	if !truncated {
		t.Error("a patch over MaxDiffBytes must report truncated")
	}
	if len(patch) > MaxDiffBytes {
		t.Errorf("patch is %d bytes, cap is %d", len(patch), MaxDiffBytes)
	}
	if !strings.HasPrefix(patch, "diff --git") {
		t.Error("truncated patch lost its head")
	}
}

func TestDiff_RejectsEscapes(t *testing.T) {
	f := newWorktreeFixture(t)
	for _, rel := range []string{"../x", "/etc/passwd", ".git/config"} {
		if _, _, err := Diff(f.root, rel); !errors.Is(err, ErrEscape) && !errors.Is(err, ErrAbsolute) {
			t.Errorf("Diff(%q) err = %v, want ErrEscape/ErrAbsolute", rel, err)
		}
	}
	if _, _, err := Diff(f.root, ""); err == nil {
		t.Error("Diff of the root itself must fail")
	}
}

func TestDiff_NeverFetches(t *testing.T) {
	r := newRemoteFixture(t)
	rec := recordGit(t)
	patch, _, err := Diff(r.root, "w.go")
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}
	if !strings.HasPrefix(patch, "diff --git") {
		t.Errorf("patch:\n%s", patch)
	}
	if rec.ran("fetch") {
		t.Errorf("Diff ran git fetch: %v", rec.calls)
	}
	if got := r.originMain(t); got != r.seenMain {
		t.Errorf("origin/main moved to %s without a refresh", got)
	}
}

// A directory has no single patch: `git diff -- <dir>` would carry every file
// below it, secrets included, past a caller that only vetted the dir's name.
func TestDiff_RefusesDirectories(t *testing.T) {
	f := newWorktreeFixture(t)
	writeFile(t, filepath.Join(f.wt, "apps", "x", ".env"), "TOKEN=hunter2\n")
	writeFile(t, filepath.Join(f.wt, "apps", "x", "main.go"), "package x\n")
	gitCommitAll(t, f.wt, "apps")
	checkout := newRoot(f.wt, f.wt, "swarm/x", KindCheckout, false)

	for _, root := range []Root{f.root, checkout} {
		for _, rel := range []string{"apps", "apps/x"} {
			patch, _, err := Diff(root, rel)
			if !errors.Is(err, ErrNotFile) {
				t.Errorf("Diff(%s, %q) err = %v, want ErrNotFile", root.Kind, rel, err)
			}
			if strings.Contains(patch, "hunter2") {
				t.Errorf("Diff(%s, %q) leaked a file below the dir:\n%s", root.Kind, rel, patch)
			}
		}
	}

	// A directory gone from disk but still in HEAD is a directory in git's
	// eyes: its deletion patch would print every file it held.
	if err := os.RemoveAll(filepath.Join(f.wt, "apps")); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"apps", "apps/x"} {
		patch, _, err := Diff(checkout, rel)
		if !errors.Is(err, ErrNotFile) {
			t.Errorf("Diff(deleted dir %q) err = %v, want ErrNotFile", rel, err)
		}
		if strings.Contains(patch, "hunter2") {
			t.Errorf("Diff(deleted dir %q) leaked:\n%s", rel, patch)
		}
	}
}
