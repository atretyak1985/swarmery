package srctree

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// deletedFixture is a project that is no repository, with a link to a
// repository outside it and one to a repository inside it. Both repositories
// have README.md deleted from disk.
func deletedFixture(t *testing.T) string {
	t.Helper()
	proj, outside := realDir(t), filepath.Join(realDir(t), "outside")
	inside := filepath.Join(proj, "inside")
	for _, repo := range []string{outside, inside} {
		gitInit(t, repo)
		if err := os.Remove(filepath.Join(repo, "README.md")); err != nil {
			t.Fatal(err)
		}
	}
	for name, target := range map[string]string{"out": outside, "in": inside} {
		if err := os.Symlink(target, filepath.Join(proj, name)); err != nil {
			t.Fatal(err)
		}
	}
	return proj
}

// A file missing behind a link out of the root is refused like an existing
// one, not diffed from the outside repository's HEAD.
func TestDiff_DeletedFileBehindLinkOut(t *testing.T) {
	root := newRoot(deletedFixture(t), "", "", KindProject, false)
	for _, rel := range []string{"out/README.md", "out/gone/deeper.md"} {
		patch, _, err := Diff(root, rel)
		if !errors.Is(err, ErrSymlinkEscape) || patch != "" {
			t.Errorf("Diff(%q) = %q, %v, want ErrSymlinkEscape", rel, patch, err)
		}
	}
	patch, _, err := Diff(root, "inside/README.md")
	if err != nil || !strings.Contains(patch, "-# repo") {
		t.Errorf("a deleted file inside the root lost its diff: %q, %v", patch, err)
	}
}

func TestResolveDeleted(t *testing.T) {
	proj := deletedFixture(t)
	for rel, want := range map[string]string{
		"inside/README.md": filepath.Join(proj, "inside", "README.md"),
		"in/a/b.md":        filepath.Join(proj, "inside", "a", "b.md"),
		"gone.md":          filepath.Join(proj, "gone.md"),
		"inside":           filepath.Join(proj, "inside"),
	} {
		if got, err := ResolveDeleted(proj, rel); err != nil || got != want {
			t.Errorf("ResolveDeleted(%q) = %q, %v, want %q", rel, got, err, want)
		}
	}
	for _, rel := range []string{"out/x", "../x", "inside/.git/x"} {
		if _, err := ResolveDeleted(proj, rel); !errors.Is(err, ErrEscape) {
			t.Errorf("ResolveDeleted(%q) err = %v, want ErrEscape", rel, err)
		}
	}
	if _, err := ResolveDeleted(filepath.Join(proj, "no-root"), "x"); err == nil {
		t.Error("a missing root resolved")
	}
}
