package srctree

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// SC-6: every way out of the root is refused before anything is read.
func TestResolve_RefusesEscape_SC6(t *testing.T) {
	root := realDir(t)
	outside := realDir(t)
	writeFile(t, filepath.Join(outside, "secret.txt"), "outside\n")
	writeFile(t, filepath.Join(root, "a", "b.txt"), "inside\n")
	mkdir(t, filepath.Join(root, ".git"))
	writeFile(t, filepath.Join(root, ".git", "config"), "[core]\n")
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(root, "link-out")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "dir-out")); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		rel  string
		want error
	}{
		{"../x", ErrEscape},
		{"a/../../x", ErrEscape},
		{"..", ErrEscape},
		{"/etc/passwd", ErrAbsolute},
		{".git/config", ErrEscape},
		{".git", ErrEscape},
		{"a/.git/config", ErrEscape},
		{"link-out", ErrEscape},
		{"dir-out/secret.txt", ErrEscape},
	}
	for _, c := range cases {
		got, err := Resolve(root, c.rel)
		if !errors.Is(err, c.want) {
			t.Errorf("Resolve(%q) = %q, %v; want error %v", c.rel, got, err, c.want)
		}
	}
}

// SC-6: a symlink that leaves the root is distinguishable from a textual
// escape (the API answers 403, not 400), and still IS an escape.
func TestResolve_SymlinkOutsideIsSymlinkEscape_SC6(t *testing.T) {
	root := realDir(t)
	outside := realDir(t)
	writeFile(t, filepath.Join(outside, "x"), "x")
	if err := os.Symlink(filepath.Join(outside, "x"), filepath.Join(root, "l")); err != nil {
		t.Fatal(err)
	}
	_, err := Resolve(root, "l")
	if !errors.Is(err, ErrSymlinkEscape) || !errors.Is(err, ErrEscape) {
		t.Fatalf("err = %v, want ErrSymlinkEscape wrapping ErrEscape", err)
	}
	if _, err := Resolve(root, "../l"); errors.Is(err, ErrSymlinkEscape) {
		t.Fatalf("textual ../ escape reported as a symlink escape: %v", err)
	}
}

func TestResolve_AcceptsInside(t *testing.T) {
	root := realDir(t)
	writeFile(t, filepath.Join(root, "a", "b.txt"), "inside\n")
	if err := os.Symlink(filepath.Join(root, "a", "b.txt"), filepath.Join(root, "link-in")); err != nil {
		t.Fatal(err)
	}

	for rel, want := range map[string]string{
		"":          root,
		".":         root,
		"a":         filepath.Join(root, "a"),
		"a/b.txt":   filepath.Join(root, "a", "b.txt"),
		"./a/b.txt": filepath.Join(root, "a", "b.txt"),
		"a/../a":    filepath.Join(root, "a"),
		"link-in":   filepath.Join(root, "a", "b.txt"),
	} {
		got, err := Resolve(root, rel)
		if err != nil || got != want {
			t.Errorf("Resolve(%q) = %q, %v; want %q", rel, got, err, want)
		}
	}
}

// macOS: t.TempDir() is under /var, a symlink to /private/var. A root given
// in its unresolved form must still accept its own children.
func TestResolve_UnresolvedRootStillWorks(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "f.txt"), "x")
	got, err := Resolve(root, "f.txt")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	real, _ := filepath.EvalSymlinks(filepath.Join(root, "f.txt"))
	if got != real {
		t.Fatalf("got %q, want %q", got, real)
	}
}

func TestResolve_MissingIsNotExist(t *testing.T) {
	root := realDir(t)
	_, err := Resolve(root, "nope.txt")
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("err = %v, want fs.ErrNotExist", err)
	}
}
