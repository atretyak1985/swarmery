package planfiles

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// SC-7: List returns nested files with their dirs, dirs first, no dot-dirs.
func TestList_SC7_NestedDirsFirstNoBackups(t *testing.T) {
	root := t.TempDir()
	write(t, root, "README.md", "# r\n")
	write(t, root, "spec.md", "# s\n")
	write(t, root, "contracts/a.md", "# a\n")
	write(t, root, "checklists/requirements.md", "# req\n")
	write(t, root, ".backups/x/README.md", "old\n")

	entries, truncated, err := List(root)
	if err != nil {
		t.Fatal(err)
	}
	if truncated {
		t.Error("truncated = true for a small dir")
	}
	want := []struct{ path, typ string }{
		{"checklists", "dir"},
		{"checklists/requirements.md", "file"},
		{"contracts", "dir"},
		{"contracts/a.md", "file"},
		{"README.md", "file"},
		{"spec.md", "file"},
	}
	if len(entries) != len(want) {
		t.Fatalf("entries = %+v, want %d", entries, len(want))
	}
	for i, w := range want {
		if entries[i].Path != w.path || entries[i].Type != w.typ {
			t.Errorf("entries[%d] = %s %s, want %s %s", i, entries[i].Type, entries[i].Path, w.typ, w.path)
		}
	}
	if !entries[1].Editable || entries[0].Editable {
		t.Errorf("editable flags wrong: %+v", entries[:2])
	}
	if entries[4].Size != int64(len("# r\n")) {
		t.Errorf("README size = %d", entries[4].Size)
	}
}

// SC-7: a symlink is listed as a file of size 0 and never followed.
func TestList_SC7_SymlinkNotFollowed(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	write(t, outside, "big/a.md", "outside\n")
	if err := os.Symlink(filepath.Join(outside, "big"), filepath.Join(root, "link")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	entries, _, err := List(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Path != "link" || entries[0].Type != "file" || entries[0].Size != 0 {
		t.Errorf("entries = %+v", entries)
	}
}

// SC-7: more than MaxEntries entries are cut short and reported.
func TestList_SC7_TruncatesAtMaxEntries(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < MaxEntries+10; i++ {
		write(t, root, fmt.Sprintf("f%04d.md", i), "x")
	}
	entries, truncated, err := List(root)
	if err != nil {
		t.Fatal(err)
	}
	if !truncated || len(entries) != MaxEntries {
		t.Errorf("len = %d truncated = %v, want %d true", len(entries), truncated, MaxEntries)
	}
}

// SC-7: a tree deeper than MaxDepth is cut short and reported.
func TestList_SC7_TruncatesAtMaxDepth(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a/b/c/d/e/deep.md", "x")
	entries, truncated, err := List(root)
	if err != nil {
		t.Fatal(err)
	}
	if !truncated {
		t.Error("truncated = false for a tree deeper than MaxDepth")
	}
	for _, e := range entries {
		if e.Path == "a/b/c/d/e/deep.md" {
			t.Errorf("listed %s beyond MaxDepth", e.Path)
		}
	}
}

// SC-7: Resolve refuses traversal, absolute paths, symlink escapes and
// unsupported kinds; it accepts a nested readable file.
func TestResolve_SC7_Confinement(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	write(t, root, "contracts/a.md", "a")
	write(t, root, "data.json", "{}")
	write(t, outside, "secret.md", "s")
	if err := os.Symlink(filepath.Join(outside, "secret.md"), filepath.Join(root, "leak.md")); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		rel  string
		want error
	}{
		{"../x.md", ErrEscape},
		{"/etc/passwd", ErrAbsolute},
		{"a/../../x.md", ErrEscape},
		{"contracts/../a.md", ErrEscape},
		{"leak.md", ErrEscape},
		{"notes.exe", ErrKind},
	}
	for _, c := range cases {
		if _, err := Resolve(root, c.rel); !errors.Is(err, c.want) {
			t.Errorf("Resolve(%q) err = %v, want %v", c.rel, err, c.want)
		}
	}
	realRoot, _ := filepath.EvalSymlinks(root)
	for _, rel := range []string{"contracts/a.md", "data.json"} {
		got, err := Resolve(root, rel)
		if err != nil {
			t.Errorf("Resolve(%q) err = %v", rel, err)
			continue
		}
		if want := filepath.Join(realRoot, filepath.FromSlash(rel)); got != want {
			t.Errorf("Resolve(%q) = %s, want %s", rel, got, want)
		}
	}
	got, err := Resolve(root, "contracts/new.md")
	if !errors.Is(err, fs.ErrNotExist) || got != filepath.Join(realRoot, "contracts", "new.md") {
		t.Errorf("missing file: got %q err %v", got, err)
	}
	if _, err := Resolve(root, "nodir/new.md"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing parent: err %v, want fs.ErrNotExist", err)
	}
}

func TestReadable_SC7(t *testing.T) {
	for rel, want := range map[string]bool{"a.md": true, "b.JSON": true, "c.yaml": true, "d.yml": true, "e.txt": true, "f.exe": false, "g": false} {
		if Readable(rel) != want {
			t.Errorf("Readable(%q) = %v", rel, !want)
		}
	}
}
